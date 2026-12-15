package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConflictFilesStageCompleteAndAbort(t *testing.T) {
	dir := initTestRepo(t)
	c := NewClient(dir, "")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := runGit(context.Background(), dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	write("conflict.txt", "base\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("base", "", false); err != nil {
		t.Fatal(err)
	}
	run("checkout", "-b", "side")
	write("conflict.txt", "side\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("side", "", false); err != nil {
		t.Fatal(err)
	}
	run("checkout", "-")
	write("conflict.txt", "main\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("main", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(context.Background(), dir, "merge", "side"); err == nil {
		t.Fatal("expected conflict")
	}
	files, err := c.ConflictFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "conflict.txt" || !strings.Contains(files[0].Content, "<<<<<<<") {
		t.Fatalf("unexpected conflict details: %#v", files)
	}
	write("conflict.txt", "resolved\n")
	if err := c.StageFile(files[0].Path); err != nil {
		t.Fatal(err)
	}
	if err := c.CompleteMerge(); err != nil {
		t.Fatal(err)
	}
	files, err = c.ConflictFiles()
	if err != nil || len(files) != 0 {
		t.Fatalf("remaining conflicts=%v err=%v", files, err)
	}
	run("checkout", "side")
	write("conflict.txt", "side again\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("side again", "", false); err != nil {
		t.Fatal(err)
	}
	run("checkout", "-")
	write("conflict.txt", "main again\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("main again", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(context.Background(), dir, "merge", "side"); err == nil {
		t.Fatal("expected second conflict")
	}
	if err := c.AbortMerge(); err != nil {
		t.Fatal(err)
	}
}

func TestConflictFilesRejectsSymlinkEscape(t *testing.T) {
	dir := initTestRepo(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := safeRepoPath(dir, "escape/secret"); err == nil {
		t.Fatal("expected symlink escape rejection")
	}
}

func TestResolveConflictModesDiff3AndUnsafePath(t *testing.T) {
	setupConflict := func(t *testing.T) (string, *Client) {
		t.Helper()
		dir := initTestRepo(t)
		c := NewClient(dir, "")
		write := func(name, body string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		run := func(args ...string) {
			t.Helper()
			if _, err := runGit(context.Background(), dir, args...); err != nil {
				t.Fatalf("git %v: %v", args, err)
			}
		}
		write("app.txt", "header\nbase line\nfooter\n")
		if err := c.StageAll(); err != nil {
			t.Fatal(err)
		}
		if err := c.CommitChanges("base", "", false); err != nil {
			t.Fatal(err)
		}
		run("checkout", "-b", "incoming")
		write("app.txt", "header\nincoming line\nfooter\n")
		if err := c.StageAll(); err != nil {
			t.Fatal(err)
		}
		if err := c.CommitChanges("incoming", "", false); err != nil {
			t.Fatal(err)
		}
		run("checkout", "-")
		write("app.txt", "header\nours line\nfooter\n")
		if err := c.StageAll(); err != nil {
			t.Fatal(err)
		}
		if err := c.CommitChanges("ours", "", false); err != nil {
			t.Fatal(err)
		}
		if _, err := runGit(context.Background(), dir, "merge", "incoming"); err == nil {
			t.Fatal("expected merge conflict")
		}
		return dir, c
	}

	diff3Sample := strings.Join([]string{
		"top",
		"<<<<<<< HEAD",
		"ours-a",
		"ours-b",
		"||||||| merged common ancestors",
		"base-only",
		"=======",
		"theirs-a",
		">>>>>>> incoming",
		"mid",
		"<<<<<<< HEAD",
		"ours-2",
		"=======",
		"theirs-2",
		">>>>>>> incoming",
		"bottom",
		"",
	}, "\n")

	cases := []struct {
		mode string
		want string
	}{
		{
			mode: ResolveConflictOurs,
			want: "top\nours-a\nours-b\nmid\nours-2\nbottom\n",
		},
		{
			mode: ResolveConflictTheirs,
			want: "top\ntheirs-a\nmid\ntheirs-2\nbottom\n",
		},
		{
			mode: ResolveConflictBoth,
			want: "top\nours-a\nours-b\ntheirs-a\nmid\nours-2\ntheirs-2\nbottom\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			dir, c := setupConflict(t)
			abs := filepath.Join(dir, "app.txt")
			if err := os.WriteFile(abs, []byte(diff3Sample), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := c.ResolveConflict("app.txt", tc.mode); err != nil {
				t.Fatalf("ResolveConflict(%q): %v", tc.mode, err)
			}
			got, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("mode %s got:\n%q\nwant:\n%q", tc.mode, string(got), tc.want)
			}
			remaining, err := c.ConflictFiles()
			if err != nil {
				t.Fatal(err)
			}
			if len(remaining) != 0 {
				t.Fatalf("expected resolved file to be staged with 0 conflicts remaining, got %+v", remaining)
			}
			if err := c.CompleteMerge(); err != nil {
				t.Fatalf("CompleteMerge: %v", err)
			}
		})
	}

	t.Run("unsafe_and_invalid_mode", func(t *testing.T) {
		dir, c := setupConflict(t)
		if err := c.ResolveConflict("../escape.txt", ResolveConflictOurs); err == nil {
			t.Fatal("expected traversal path to be rejected")
		}
		if err := c.ResolveConflict("/etc/passwd", ResolveConflictOurs); err == nil {
			t.Fatal("expected absolute path to be rejected")
		}
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "ext.txt"), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "sym")); err == nil {
			if err := c.ResolveConflict("sym/ext.txt", ResolveConflictOurs); err == nil {
				t.Fatal("expected symlink escape path to be rejected")
			}
		}
		if err := c.ResolveConflict("app.txt", "invalid"); err == nil {
			t.Fatal("expected invalid mode to be rejected")
		}
	})
}

func TestResolveConflictHunksAndRepoChoices(t *testing.T) {
	sample := strings.Join([]string{
		"header",
		"<<<<<<< HEAD",
		"ours-1",
		"||||||| base",
		"base-1",
		"=======",
		"theirs-1",
		">>>>>>> incoming",
		"between-1-2",
		"<<<<<<< HEAD",
		"ours-2",
		"=======",
		"theirs-2a",
		"theirs-2b",
		">>>>>>> incoming",
		"between-2-3",
		"<<<<<<< HEAD",
		"ours-3",
		"=======",
		"theirs-3",
		">>>>>>> incoming",
		"footer",
		"",
	}, "\n")

	got, err := ResolveConflictHunks(sample, []ConflictHunkChoice{
		{UseOurs: true, UseTheirs: true},  // hunk #1: ours + theirs
		{UseOurs: false, UseTheirs: true}, // hunk #2: theirs only
		{UseOurs: true, UseTheirs: false}, // hunk #3: ours only
	})
	if err != nil {
		t.Fatalf("ResolveConflictHunks: %v", err)
	}
	want := strings.Join([]string{
		"header",
		"ours-1",
		"theirs-1",
		"between-1-2",
		"theirs-2a",
		"theirs-2b",
		"between-2-3",
		"ours-3",
		"footer",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("mixed hunk resolution mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}

	// Omitted hunk (!UseOurs && !UseTheirs) and CRLF preservation.
	crlfSample := "top\r\n<<<<<<< HEAD\r\nours\r\n=======\r\ntheirs\r\n>>>>>>> side\r\nbot\r\n"
	gotEmpty, err := ResolveConflictHunks(crlfSample, []ConflictHunkChoice{{UseOurs: false, UseTheirs: false}})
	if err != nil {
		t.Fatalf("ResolveConflictHunks empty: %v", err)
	}
	if gotEmpty != "top\r\nbot\r\n" {
		t.Fatalf("expected CRLF preserved with omitted hunk, got %q", gotEmpty)
	}

	// Validation errors: count mismatch & unterminated block.
	if _, err := ResolveConflictHunks(sample, []ConflictHunkChoice{{UseOurs: true}}); err == nil {
		t.Fatal("expected hunk count mismatch error")
	}
	if _, err := ResolveConflictHunks("<<<<<<< HEAD\nours\n", []ConflictHunkChoice{{UseOurs: true}}); err == nil {
		t.Fatal("expected unterminated conflict block error")
	}

	// End-to-end ResolveConflictWithHunkChoices in a real git repo.
	dir := initTestRepo(t)
	c := NewClient(dir, "")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := runGit(context.Background(), dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	write("multi.txt", "a\nbase1\nc1\nc2\nc3\nc4\nc5\nbase2\nc\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("base", "", false); err != nil {
		t.Fatal(err)
	}
	run("checkout", "-b", "branchB")
	write("multi.txt", "a\ntheirs1\nc1\nc2\nc3\nc4\nc5\ntheirs2\nc\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("branchB", "", false); err != nil {
		t.Fatal(err)
	}
	run("checkout", "-")
	write("multi.txt", "a\nours1\nc1\nc2\nc3\nc4\nc5\nours2\nc\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("main", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(context.Background(), dir, "merge", "branchB"); err == nil {
		t.Fatal("expected merge conflict")
	}

	if err := c.ResolveConflictWithHunkChoices("multi.txt", []ConflictHunkChoice{
		{UseOurs: true, UseTheirs: true},
		{UseOurs: false, UseTheirs: true},
	}); err != nil {
		t.Fatalf("ResolveConflictWithHunkChoices: %v", err)
	}
	disk, err := os.ReadFile(filepath.Join(dir, "multi.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != "a\nours1\ntheirs1\nc1\nc2\nc3\nc4\nc5\ntheirs2\nc\n" {
		t.Fatalf("unexpected resolved file on disk: %q", string(disk))
	}
	remaining, err := c.ConflictFiles()
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected file staged with 0 remaining conflicts, got %+v err=%v", remaining, err)
	}
	if err := c.CompleteMerge(); err != nil {
		t.Fatalf("CompleteMerge: %v", err)
	}
}

func TestStagedMergeFilesAndReopenConflictFile(t *testing.T) {
	dir := initTestRepo(t)
	c := NewClient(dir, "")
	write := func(name, body string) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := runGit(context.Background(), dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}

	write("a.txt", "base-a\n")
	write("sub/b.txt", "base-b\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("base", "", false); err != nil {
		t.Fatal(err)
	}

	run("checkout", "-b", "incoming")
	write("a.txt", "theirs-a\n")
	write("sub/b.txt", "theirs-b\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("incoming", "", false); err != nil {
		t.Fatal(err)
	}

	run("checkout", "-")
	write("a.txt", "ours-a\n")
	write("sub/b.txt", "ours-b\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("ours", "", false); err != nil {
		t.Fatal(err)
	}

	if _, err := runGit(context.Background(), dir, "merge", "incoming"); err == nil {
		t.Fatal("expected merge conflict")
	}

	// Initially both files are unmerged, so StagedMergeFiles is empty.
	staged, err := c.StagedMergeFiles()
	if err != nil {
		t.Fatalf("StagedMergeFiles initial: %v", err)
	}
	if len(staged) != 0 {
		t.Fatalf("expected 0 staged files initially, got %v", staged)
	}

	// Resolve both with "theirs" / "both" so staged blobs differ from HEAD.
	if err := c.ResolveConflict("sub/b.txt", ResolveConflictTheirs); err != nil {
		t.Fatal(err)
	}
	if err := c.ResolveConflict("a.txt", ResolveConflictBoth); err != nil {
		t.Fatal(err)
	}

	staged, err = c.StagedMergeFiles()
	if err != nil {
		t.Fatalf("StagedMergeFiles after resolve: %v", err)
	}
	if len(staged) != 2 || staged[0] != "a.txt" || staged[1] != "sub/b.txt" {
		t.Fatalf("expected sorted [a.txt sub/b.txt], got %v", staged)
	}

	conflicts, err := c.ConflictFiles()
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("expected 0 remaining conflicts, got %+v err=%v", conflicts, err)
	}

	// Reject unsafe paths on ReopenConflictFile.
	if err := c.ReopenConflictFile("../escape.txt"); err == nil {
		t.Fatal("expected path traversal rejection")
	}
	if err := c.ReopenConflictFile("/etc/passwd"); err == nil {
		t.Fatal("expected absolute path rejection")
	}

	// Reopen sub/b.txt and verify conflict markers and index state are restored.
	if err := c.ReopenConflictFile("sub/b.txt"); err != nil {
		t.Fatalf("ReopenConflictFile: %v", err)
	}

	conflicts, err = c.ConflictFiles()
	if err != nil {
		t.Fatalf("ConflictFiles after reopen: %v", err)
	}
	if len(conflicts) != 1 || conflicts[0].Path != "sub/b.txt" || !strings.Contains(conflicts[0].Content, "<<<<<<<") {
		t.Fatalf("expected sub/b.txt back in conflicts with markers, got %+v", conflicts)
	}

	staged, err = c.StagedMergeFiles()
	if err != nil {
		t.Fatalf("StagedMergeFiles after reopen: %v", err)
	}
	if len(staged) != 1 || staged[0] != "a.txt" {
		t.Fatalf("expected [a.txt] remaining staged, got %v", staged)
	}
}

func TestReopenConflictFileAfterResolveOurs(t *testing.T) {
	dir := initTestRepo(t)
	c := NewClient(dir, "")
	write := func(name, body string) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := runGit(context.Background(), dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}

	write("a.txt", "base-a\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("base", "", false); err != nil {
		t.Fatal(err)
	}

	run("checkout", "-b", "incoming")
	write("a.txt", "theirs-a\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("incoming", "", false); err != nil {
		t.Fatal(err)
	}

	run("checkout", "-")
	write("a.txt", "ours-a\n")
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("ours", "", false); err != nil {
		t.Fatal(err)
	}

	if _, err := runGit(context.Background(), dir, "merge", "incoming"); err == nil {
		t.Fatal("expected merge conflict")
	}

	// Resolve with "ours" (HEAD): staged content matches HEAD identically.
	if err := c.ResolveConflict("a.txt", ResolveConflictOurs); err != nil {
		t.Fatalf("ResolveConflict(ours): %v", err)
	}
	conflicts, err := c.ConflictFiles()
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("expected 0 remaining conflicts, got %+v err=%v", conflicts, err)
	}

	// Reopening must still restore conflict markers when MERGE_HEAD is present.
	if err := c.ReopenConflictFile("a.txt"); err != nil {
		t.Fatalf("ReopenConflictFile after ours: %v", err)
	}
	conflicts, err = c.ConflictFiles()
	if err != nil {
		t.Fatalf("ConflictFiles after reopen: %v", err)
	}
	if len(conflicts) != 1 || conflicts[0].Path != "a.txt" || !strings.Contains(conflicts[0].Content, "<<<<<<<") {
		t.Fatalf("expected a.txt back in conflicts with markers, got %+v", conflicts)
	}
}
