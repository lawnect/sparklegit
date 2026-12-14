package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseGitHubRemote(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		wantOwner string
		wantRepo  string
		wantOK    bool
	}{
		{
			name:      "https with .git",
			url:       "https://github.com/papership/sparklegit.git",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:      "https without .git",
			url:       "https://github.com/papership/sparklegit",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:      "https with trailing slash",
			url:       "https://github.com/papership/sparklegit/",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:      "https with username",
			url:       "https://x-access-token@github.com/octocat/hello-world.git",
			wantOwner: "octocat",
			wantRepo:  "hello-world",
			wantOK:    true,
		},
		{
			name:      "scp style git@ with .git",
			url:       "git@github.com:papership/sparklegit.git",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:      "scp style git@ without .git",
			url:       "git@github.com:papership/sparklegit",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:      "ssh scheme with .git",
			url:       "ssh://git@github.com/papership/sparklegit.git",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:      "ssh scheme without .git",
			url:       "ssh://git@github.com/papership/sparklegit",
			wantOwner: "papership",
			wantRepo:  "sparklegit",
			wantOK:    true,
		},
		{
			name:   "gitlab https",
			url:    "https://gitlab.com/papership/sparklegit.git",
			wantOK: false,
		},
		{
			name:   "bitbucket ssh",
			url:    "git@bitbucket.org:papership/sparklegit.git",
			wantOK: false,
		},
		{
			name:   "lookalike host",
			url:    "https://notgithub.com/papership/sparklegit.git",
			wantOK: false,
		},
		{
			name:   "missing repo segment",
			url:    "https://github.com/papership",
			wantOK: false,
		},
		{
			name:   "extra path segments",
			url:    "https://github.com/papership/sparklegit/pulls",
			wantOK: false,
		},
		{
			name:   "local path",
			url:    "/Users/papership/repos/sparklegit",
			wantOK: false,
		},
		{
			name:   "empty string",
			url:    "",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			owner, repo, ok := ParseGitHubRemote(tc.url)
			if ok != tc.wantOK {
				t.Fatalf("ParseGitHubRemote(%q): ok = %v, want %v", tc.url, ok, tc.wantOK)
			}
			if owner != tc.wantOwner || repo != tc.wantRepo {
				t.Fatalf("ParseGitHubRemote(%q) = (%q, %q), want (%q, %q)", tc.url, owner, repo, tc.wantOwner, tc.wantRepo)
			}
		})
	}
}

func TestDiscoverRepos(t *testing.T) {
	root := t.TempDir()

	mkDir := func(rel string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, rel), 0755); err != nil {
			t.Fatal(err)
		}
	}
	mkFile := func(rel string) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("gitdir: ../.git/worktrees/wt\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Depth 1 repos (dir and file .git), plus nested repo inside a repo that must be ignored
	mkDir("Zeta/.git")
	mkDir("Zeta/nested-ignored/.git")
	mkFile("alpha/.git")

	// Depth 2 repos under org folder
	mkDir("OrgA/Beta/.git")
	mkDir("orgb/gamma/.git")

	// Depth 3 repo (should be ignored)
	mkDir("a/b/too-deep/.git")

	// Hidden and noisy dirs (should be skipped)
	mkDir(".hidden/repo/.git")
	mkDir("node_modules/pkg/.git")
	mkDir("vendor/lib/.git")
	mkDir("target/debug/.git")
	mkDir("dist/app/.git")
	mkDir("build/out/.git")
	mkDir(".venv/pkg/.git")
	mkDir("venv/pkg/.git")
	mkDir("__pycache__/mod/.git")

	got := DiscoverRepos(root, 0)
	want := []string{
		filepath.Join(root, "alpha"),
		filepath.Join(root, "OrgA", "Beta"),
		filepath.Join(root, "orgb", "gamma"),
		filepath.Join(root, "Zeta"),
	}

	if len(got) != len(want) {
		t.Fatalf("DiscoverRepos returned %d repos (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("DiscoverRepos[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	// Verify maxResults cap preserves alphabetical order
	limited := DiscoverRepos(root, 2)
	if len(limited) != 2 || limited[0] != want[0] || limited[1] != want[1] {
		t.Fatalf("DiscoverRepos(maxResults=2) = %v, want %v", limited, want[:2])
	}
}
