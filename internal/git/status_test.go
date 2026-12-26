package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStageFilesAndUnstageFiles(t *testing.T) {
	dir := initTestRepo(t)
	c := NewClient(dir, "")

	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Unborn HEAD: stage & unstage batch
	write("a.txt", "1\n")
	write("dir/b.txt", "2\n")
	if err := c.StageFiles([]string{"a.txt", "dir/b.txt", "a.txt", ""}); err != nil {
		t.Fatalf("StageFiles unborn: %v", err)
	}
	st, err := c.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 || !st[0].Staged || !st[1].Staged {
		t.Fatalf("expected both staged on unborn HEAD, got %+v", st)
	}
	if err := c.UnstageFiles([]string{"a.txt", "dir/b.txt"}); err != nil {
		t.Fatalf("UnstageFiles unborn: %v", err)
	}
	st, err = c.Status()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range st {
		if f.Staged {
			t.Fatalf("expected unstaged after UnstageFiles on unborn HEAD, got %+v", f)
		}
	}

	// Commit base and verify StageFiles/UnstageFiles with HEAD
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("init", "", false); err != nil {
		t.Fatal(err)
	}

	write("a.txt", "1-mod\n")
	write("dir/b.txt", "2-mod\n")
	write("dir/sub/c.txt", "3-new\n")
	if err := c.StageFiles([]string{"dir/b.txt", "dir/sub/c.txt"}); err != nil {
		t.Fatalf("StageFiles: %v", err)
	}
	st, err = c.Status()
	if err != nil {
		t.Fatal(err)
	}
	stagedCount := 0
	for _, f := range st {
		if f.Staged {
			stagedCount++
		}
	}
	if stagedCount != 2 {
		t.Fatalf("expected 2 staged files, got %d (%+v)", stagedCount, st)
	}
	if err := c.UnstageFiles([]string{"dir/b.txt", "dir/sub/c.txt"}); err != nil {
		t.Fatalf("UnstageFiles: %v", err)
	}
	st, err = c.Status()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range st {
		if f.Staged {
			t.Fatalf("expected 0 staged files after UnstageFiles, got %+v", f)
		}
	}

	// RecentHeadCommits returns subject and body for non-merge commits.
	write("a.txt", "1-body\n")
	if err := c.StageFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("feat(core): add sample body", "- bullet one\n- bullet two", false); err != nil {
		t.Fatal(err)
	}
	recent, err := c.RecentHeadCommits(10)
	if err != nil {
		t.Fatalf("RecentHeadCommits: %v", err)
	}
	if len(recent) < 2 || recent[0].Subject != "feat(core): add sample body" || recent[0].Body != "- bullet one\n- bullet two" {
		t.Fatalf("unexpected RecentHeadCommits result: %+v", recent)
	}
}
