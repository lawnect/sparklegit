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
