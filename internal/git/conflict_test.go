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
