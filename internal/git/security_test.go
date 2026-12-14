package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := runGit(context.Background(), dir, "init"); err != nil {
		t.Fatalf("git init: %v", err)
	}
	if _, err := runGit(context.Background(), dir, "config", "user.name", "Test User"); err != nil {
		t.Fatalf("git config user.name: %v", err)
	}
	if _, err := runGit(context.Background(), dir, "config", "user.email", "test@example.com"); err != nil {
		t.Fatalf("git config user.email: %v", err)
	}
	return dir
}

func TestSafeRepoPath(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "tmp", "repo")

	valid := []struct {
		rel  string
		want string
	}{
		{"file.txt", filepath.Join(root, "file.txt")},
		{"sub/dir/file.txt", filepath.Join(root, "sub", "dir", "file.txt")},
		{"..foo", filepath.Join(root, "..foo")},
		{"sub/../file.txt", filepath.Join(root, "file.txt")},
	}
	for _, tc := range valid {
		got, err := safeRepoPath(root, tc.rel)
		if err != nil {
			t.Errorf("safeRepoPath(%q, %q) unexpected error: %v", root, tc.rel, err)
			continue
		}
		if got != tc.want {
			t.Errorf("safeRepoPath(%q, %q) = %q, want %q", root, tc.rel, got, tc.want)
		}
	}

	invalid := []string{
		"",
		".",
		"./",
		"..",
		"../outside",
		"sub/../../outside",
		filepath.Join(string(filepath.Separator), "etc", "passwd"),
		"bad\x00path",
	}
	for _, rel := range invalid {
		if got, err := safeRepoPath(root, rel); err == nil {
			t.Errorf("safeRepoPath(%q, %q) = %q, want error", root, rel, got)
		}
	}

	if _, err := safeRepoPath("", "file.txt"); err == nil {
		t.Errorf("safeRepoPath with empty root should fail")
	}
}

func TestValidateGitRef(t *testing.T) {
	valid := []string{"main", "feature/foo-bar", "HEAD~1", "v1.2.3", "abc123def"}
	for _, ref := range valid {
		if err := validateGitRef(ref); err != nil {
			t.Errorf("validateGitRef(%q) unexpected error: %v", ref, err)
		}
	}

	invalid := []string{"", "   ", "-b", "--upload-pack=evil", " -f", "bad\x00ref"}
	for _, ref := range invalid {
		if err := validateGitRef(ref); err == nil {
			t.Errorf("validateGitRef(%q) expected error, got nil", ref)
		}
	}
}

func TestValidateCloneURL(t *testing.T) {
	valid := []string{
		"https://github.com/org/repo.git",
		"http://example.com/org/repo.git",
		"ssh://git@github.com/org/repo.git",
		"git://example.com/org/repo.git",
		"git@github.com:org/repo.git",
	}
	for _, u := range valid {
		if _, err := validateCloneURL(u); err != nil {
			t.Errorf("validateCloneURL(%q) unexpected error: %v", u, err)
		}
	}

	invalid := []string{
		"",
		"   ",
		"-u/evil",
		"--upload-pack=touch /tmp/pwn",
		"file:///etc/passwd",
		"/local/repo",
		"ext::sh -c id",
		"fd::0",
		"https:///missing-host",
		"git@github.com:",
		"git@bad host:repo.git",
		"git@github.com:-flag",
	}
	for _, u := range invalid {
		if got, err := validateCloneURL(u); err == nil {
			t.Errorf("validateCloneURL(%q) = %q, expected error", u, got)
		}
	}

	if _, err := Clone(context.Background(), "file:///tmp/repo", t.TempDir(), ""); err == nil {
		t.Errorf("Clone with file:// URL expected error, got nil")
	}
}

func TestBuildGitEnvStripsAndForcesCLocale(t *testing.T) {
	t.Setenv("GIT_ASKPASS", "/tmp/evil-askpass")
	t.Setenv("GIT_TERMINAL_PROMPT", "1")
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LANG", "ja_JP.UTF-8")
	t.Setenv("SPARKLEGIT_GIT_TOKEN", "leaked")

	env := buildGitEnv("GIT_TERMINAL_PROMPT=0")
	got := make(map[string][]string)
	for _, entry := range env {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			got[k] = append(got[k], v)
		}
	}

	if _, exists := got["GIT_ASKPASS"]; exists {
		t.Errorf("GIT_ASKPASS should be stripped, got %v", got["GIT_ASKPASS"])
	}
	if _, exists := got["SPARKLEGIT_GIT_TOKEN"]; exists {
		t.Errorf("SPARKLEGIT_GIT_TOKEN should be stripped, got %v", got["SPARKLEGIT_GIT_TOKEN"])
	}
	if !reflect.DeepEqual(got["LC_ALL"], []string{"C"}) {
		t.Errorf("LC_ALL = %v, want [C]", got["LC_ALL"])
	}
	if !reflect.DeepEqual(got["LANG"], []string{"C"}) {
		t.Errorf("LANG = %v, want [C]", got["LANG"])
	}
	if !reflect.DeepEqual(got["GIT_TERMINAL_PROMPT"], []string{"0"}) {
		t.Errorf("GIT_TERMINAL_PROMPT = %v, want [0]", got["GIT_TERMINAL_PROMPT"])
	}
}

func TestAskpassScriptScopedToGitHub(t *testing.T) {
	scriptPath := filepath.Join(t.TempDir(), "askpass.sh")
	if err := os.WriteFile(scriptPath, []byte(askpassScript), 0o700); err != nil {
		t.Fatal(err)
	}

	runPrompt := func(prompt string) (string, error) {
		cmd := exec.Command(scriptPath, prompt)
		cmd.Env = []string{"PATH=/bin:/usr/bin", "SPARKLEGIT_GIT_TOKEN=ghp_secret123"}
		out, err := cmd.Output()
		return strings.TrimRight(string(out), "\r\n"), err
	}

	if out, err := runPrompt("Username for 'https://github.com': "); err != nil || out != "x-access-token" {
		t.Fatalf("github username prompt = (%q, %v), want (x-access-token, nil)", out, err)
	}
	if out, err := runPrompt("Password for 'https://x-access-token@github.com': "); err != nil || out != "ghp_secret123" {
		t.Fatalf("github password prompt = (%q, %v), want (ghp_secret123, nil)", out, err)
	}

	for _, prompt := range []string{
		"Username for 'https://evil.com': ",
		"Password for 'https://evil.com': ",
		"Password for 'https://gitlab.com': ",
	} {
		out, err := runPrompt(prompt)
		if err == nil {
			t.Errorf("prompt %q succeeded with %q, want non-zero exit", prompt, out)
		}
		if out != "" {
			t.Errorf("prompt %q leaked output %q, want empty", prompt, out)
		}
	}
}

func TestParseStatusZ(t *testing.T) {
	raw := strings.Join([]string{
		"M  dir with spaces/a -> b.txt",
		"RM renamed -> café.txt",
		"old -> name.txt",
		"C  copied file.txt",
		"source file.txt",
		"?? untracked café.txt",
		"",
	}, "\x00")

	got := parseStatusZ(raw)
	want := []FileChange{
		{
			Path:        "dir with spaces/a -> b.txt",
			IndexStatus: "M",
			WorkStatus:  " ",
			Staged:      true,
		},
		{
			Path:        "renamed -> café.txt",
			OrigPath:    "old -> name.txt",
			IndexStatus: "R",
			WorkStatus:  "M",
			Staged:      true,
			Unstaged:    true,
		},
		{
			Path:        "copied file.txt",
			OrigPath:    "source file.txt",
			IndexStatus: "C",
			WorkStatus:  " ",
			Staged:      true,
		},
		{
			Path:        "untracked café.txt",
			IndexStatus: "?",
			WorkStatus:  "?",
			Untracked:   true,
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseStatusZ = %#v\nwant %#v", got, want)
	}
}

func TestParseCommitFilesZ(t *testing.T) {
	numstatRaw := "12\t3\tregular file.txt\x00" +
		"5\t2\t\x00old -> file.txt\x00new -> café.txt\x00" +
		"-\t-\tbinary.bin\x00"
	nameStatusRaw := "M\x00regular file.txt\x00" +
		"R085\x00old -> file.txt\x00new -> café.txt\x00" +
		"A\x00binary.bin\x00"

	stats := parseNumstatZ(numstatRaw)
	got := parseNameStatusZ(nameStatusRaw, stats)
	want := []CommitFile{
		{Path: "regular file.txt", Status: "M", Additions: 12, Deletions: 3},
		{Path: "new -> café.txt", Status: "R", Additions: 5, Deletions: 2},
		{Path: "binary.bin", Status: "A", Additions: 0, Deletions: 0},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseCommitFilesZ = %#v\nwant %#v", got, want)
	}
}

func TestParseNulPaths(t *testing.T) {
	got := parseNulPaths("a b.txt\x00dir/café -> z.txt\x00")
	want := []string{"a b.txt", "dir/café -> z.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseNulPaths = %#v, want %#v", got, want)
	}
}

func TestTrimUTF8Boundary(t *testing.T) {
	// 4-byte emoji U+1F600: F0 9F 98 80
	src := append([]byte("abc"), []byte("😀")...)
	if got := trimUTF8Boundary(src); !bytes.Equal(got, src) {
		t.Errorf("complete rune modified: got %x, want %x", got, src)
	}
	for cut := 1; cut <= 3; cut++ {
		truncated := src[:3+cut]
		got := trimUTF8Boundary(truncated)
		if !bytes.Equal(got, []byte("abc")) {
			t.Errorf("cut=%d: got %x, want %x", cut, got, []byte("abc"))
		}
		if !utf8.Valid(got) {
			t.Errorf("cut=%d: result is not valid UTF-8", cut)
		}
	}
}

func TestParseRemotesAndSubmodulesWithSpaces(t *testing.T) {
	remoteOut := "origin\t/Users/test/My Repos/app.git (fetch)\n" +
		"origin\t/Users/test/My Repos/app.git (push)\n"
	remotes := parseRemotesOutput(remoteOut)
	r, ok := remotes["origin"]
	if !ok {
		t.Fatalf("expected origin remote")
	}
	if r.FetchURL != "/Users/test/My Repos/app.git" || r.PushURL != "/Users/test/My Repos/app.git" {
		t.Errorf("unexpected remote URLs: %#v", r)
	}

	subOut := " e6bedb821e033b464fac3b2bf5ddf7f2173e2370 my sub/dir name (v1.0)\n" +
		"-1234567890abcdef1234567890abcdef12345678 another sub dir\n"
	subs := parseSubmodulesOutput(subOut)
	wantSubs := []Submodule{
		{Hash: "e6bedb821e033b464fac3b2bf5ddf7f2173e2370", Path: "my sub/dir name", Status: "synced"},
		{Hash: "1234567890abcdef1234567890abcdef12345678", Path: "another sub dir", Status: "uninitialized"},
	}
	if !reflect.DeepEqual(subs, wantSubs) {
		t.Errorf("parseSubmodulesOutput = %#v, want %#v", subs, wantSubs)
	}
}

func TestIntegrationGitOperationsAndSecurity(t *testing.T) {
	dir := initTestRepo(t)
	c := NewClient(dir, "")

	// Force non-English locale in test env to verify LC_ALL=C override works.
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LANG", "fr_FR.UTF-8")

	// Info() on unborn repo falls back to symbolic-ref --short HEAD.
	info, err := c.Info()
	if err != nil {
		t.Fatalf("Info() on unborn repo error: %v", err)
	}
	if info.CurrentBranch == "" {
		t.Errorf("Info().CurrentBranch is empty on unborn repo")
	}

	// Info() on invalid repo propagates error.
	badClient := NewClient(t.TempDir(), "")
	if _, err := badClient.Info(); err == nil {
		t.Errorf("Info() on non-git dir expected error, got nil")
	}

	// Stage and UnstageAll on unborn repo under forced LC_ALL=C.
	if err := os.WriteFile(filepath.Join(dir, "init.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.StageFile("init.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	if err := c.UnstageAll(); err != nil {
		t.Fatalf("UnstageAll on unborn repo: %v", err)
	}

	// Commit initial file, then test rename + non-ASCII + space + " -> " in CommitFiles, Status, FileTree.
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("initial", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.run("mv", "init.txt", "renamed -> café.txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "renamed -> café.txt"), []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitChanges("rename and edit", "", false); err != nil {
		t.Fatal(err)
	}

	files, err := c.CommitFiles("HEAD")
	if err != nil {
		t.Fatalf("CommitFiles: %v", err)
	}
	if len(files) != 1 || files[0].Path != "renamed -> café.txt" || files[0].Status != "R" || files[0].Additions != 1 {
		t.Fatalf("CommitFiles(HEAD) = %#v, want 1 renamed file with 1 addition", files)
	}

	tree, err := c.FileTree("HEAD")
	if err != nil {
		t.Fatalf("FileTree: %v", err)
	}
	if !reflect.DeepEqual(tree, []string{"renamed -> café.txt"}) {
		t.Fatalf("FileTree(HEAD) = %#v, want [renamed -> café.txt]", tree)
	}

	// Untracked file with spaces and " -> " in Status().
	untrackedName := "space -> café.txt"
	if err := os.WriteFile(filepath.Join(dir, untrackedName), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := c.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st) != 1 || st[0].Path != untrackedName || !st[0].Untracked {
		t.Fatalf("Status() = %#v, want 1 untracked %q", st, untrackedName)
	}

	// Path traversal guards in DiscardFile and WorkingDiff/formatUntrackedDiff.
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "keep.txt")
	if err := os.WriteFile(outsideFile, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	relOutside, err := filepath.Rel(dir, outsideFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DiscardFile(relOutside, true); err == nil {
		t.Errorf("DiscardFile(%q, true) expected error", relOutside)
	}
	if _, err := os.Stat(outsideFile); err != nil {
		t.Errorf("outside file was unexpectedly affected: %v", err)
	}
	if err := c.DiscardFile(".", true); err == nil {
		t.Errorf("DiscardFile('.', true) expected error")
	}
	if _, err := c.formatUntrackedDiff(relOutside); err == nil {
		t.Errorf("formatUntrackedDiff(%q) expected error", relOutside)
	}

	// Large untracked file truncation at valid UTF-8 boundary.
	largePath := filepath.Join(dir, "large.txt")
	const oneMiB = 1 << 20
	payload := bytes.Repeat([]byte("a"), oneMiB-1)
	payload = append(payload, []byte("éextra")...) // 2-byte UTF-8 rune straddling 1 MiB boundary
	if err := os.WriteFile(largePath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	diffOut, err := c.formatUntrackedDiff("large.txt")
	if err != nil {
		t.Fatalf("formatUntrackedDiff large: %v", err)
	}
	if !strings.Contains(diffOut, "+... (file truncated at 1 MiB)\n") {
		t.Errorf("expected truncation notice in diffOut")
	}
	if !utf8.ValidString(diffOut) {
		t.Errorf("truncated untracked diff is not valid UTF-8")
	}

	// Argument injection rejections.
	if err := c.Checkout("--help"); err == nil {
		t.Errorf("Checkout('--help') expected error")
	}
	if err := c.CreateBranch("-bad", ""); err == nil {
		t.Errorf("CreateBranch('-bad', '') expected error")
	}
	if err := c.CreateBranch("good", "--bad"); err == nil {
		t.Errorf("CreateBranch('good', '--bad') expected error")
	}
	if err := c.DeleteBranch("-D", false); err == nil {
		t.Errorf("DeleteBranch('-D', false) expected error")
	}
	if _, err := c.CommitFiles("--help"); err == nil {
		t.Errorf("CommitFiles('--help') expected error")
	}
	if _, err := c.CommitDiff("--help", ""); err == nil {
		t.Errorf("CommitDiff('--help', '') expected error")
	}
	if _, err := c.FileTree("--help"); err == nil {
		t.Errorf("FileTree('--help') expected error")
	}
	if _, err := c.ShowFileAtCommit("--help", "README.md"); err == nil {
		t.Errorf("ShowFileAtCommit('--help', 'README.md') expected error")
	}
	if _, err := c.ShowFileAtCommit("HEAD", "../escape.txt"); err == nil {
		t.Errorf("ShowFileAtCommit('HEAD', '../escape.txt') expected error")
	}
	if data, err := c.ShowFileAtCommit("HEAD", "renamed -> café.txt"); err != nil {
		t.Errorf("ShowFileAtCommit('HEAD', 'renamed -> café.txt') unexpected error: %v", err)
	} else if !strings.Contains(string(data), "hello") {
		t.Errorf("ShowFileAtCommit('HEAD', 'renamed -> café.txt') = %q, expected 'hello'", string(data))
	}

	// Tags() dereferences annotated tags to the target commit SHA (not tag object SHA).
	headOut, err := c.run("rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	headSHA := strings.TrimSpace(headOut)
	if err := c.CreateTag("v0.1-light", "HEAD", ""); err != nil {
		t.Fatalf("CreateTag lightweight: %v", err)
	}
	if err := c.CreateTag("v1.0-annot", "HEAD", "release notes"); err != nil {
		t.Fatalf("CreateTag annotated: %v", err)
	}
	tags, err := c.Tags()
	if err != nil {
		t.Fatalf("Tags(): %v", err)
	}
	seenTags := map[string]string{}
	for _, tg := range tags {
		seenTags[tg.Name] = tg.Hash
	}
	if seenTags["v0.1-light"] != headSHA {
		t.Errorf("lightweight tag Hash = %q, want %q", seenTags["v0.1-light"], headSHA)
	}
	if seenTags["v1.0-annot"] != headSHA {
		t.Errorf("annotated tag Hash = %q, want dereferenced commit SHA %q", seenTags["v1.0-annot"], headSHA)
	}

	// Error wrapping in runGit.
	_, err = c.run("rev-parse", "--verify", "nonexistent-ref-12345")
	if err == nil {
		t.Fatalf("expected error for nonexistent ref")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Errorf("expected wrapped *exec.ExitError, got %T: %v", err, err)
	}
}
