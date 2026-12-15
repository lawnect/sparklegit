package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Client executes git operations against a local repository.
type Client struct {
	RepoPath string
	Token    string
}

// RepoInfo describes high-level metadata about the active repository.
type RepoInfo struct {
	Name          string
	RootPath      string
	CurrentBranch string
	GitHubOwner   string
	GitHubRepo    string
}

// NewClient constructs a git Client for the given repository path and optional OAuth token.
func NewClient(repoPath, token string) *Client {
	return &Client{
		RepoPath: repoPath,
		Token:    token,
	}
}

// FindRepoRoot resolves the top-level directory of the git repository containing dir.
func FindRepoRoot(dir string) (string, error) {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	cmd.Env = buildGitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return "", fmt.Errorf("not a git repository: %w", err)
		}
		return "", fmt.Errorf("not a git repository: %s: %w", msg, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// InitRepo initializes a new git repository inside dir.
func InitRepo(dir string) error {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	_, err := runGit(context.Background(), dir, "init")
	return err
}

var skipDiscoverDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	"target":       true,
	"dist":         true,
	"build":        true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
}

func shouldSkipDiscoverDir(name string) bool {
	return strings.HasPrefix(name, ".") || skipDiscoverDirs[name]
}

// DiscoverRepos scans up to depth 2 under dir (e.g. dir/repo and dir/org/repo),
// stopping recursion into a directory as soon as a .git entry (file or directory) is found.
// Hidden directories and common build/vendor directories are skipped.
// Results are sorted alphabetically (case-insensitive) by relative path and capped at maxResults.
func DiscoverRepos(dir string, maxResults int) []string {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return nil
		}
	}

	var repos []string
	var scan func(current string, depth int)
	scan = func(current string, depth int) {
		entries, err := os.ReadDir(current)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() || shouldSkipDiscoverDir(entry.Name()) {
				continue
			}
			childPath := filepath.Join(current, entry.Name())
			if _, err := os.Stat(filepath.Join(childPath, ".git")); err == nil {
				repos = append(repos, childPath)
				// Stop recursion once .git is found in this directory.
				continue
			}
			if depth < 2 {
				scan(childPath, depth+1)
			}
		}
	}

	scan(dir, 1)

	sort.Slice(repos, func(i, j int) bool {
		relI, errI := filepath.Rel(dir, repos[i])
		if errI != nil {
			relI = repos[i]
		}
		relJ, errJ := filepath.Rel(dir, repos[j])
		if errJ != nil {
			relJ = repos[j]
		}
		lowI, lowJ := strings.ToLower(relI), strings.ToLower(relJ)
		if lowI != lowJ {
			return lowI < lowJ
		}
		return relI < relJ
	})

	if maxResults > 0 && len(repos) > maxResults {
		repos = repos[:maxResults]
	}
	return repos
}

// Info returns metadata about the repository, including current branch and parsed GitHub remote.
func (c *Client) Info() (RepoInfo, error) {
	root, err := FindRepoRoot(c.RepoPath)
	if err != nil {
		return RepoInfo{}, err
	}

	info := RepoInfo{
		Name:     filepath.Base(root),
		RootPath: root,
	}

	if branch, err := c.run("rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		b := strings.TrimSpace(branch)
		if b == "HEAD" {
			if sha, err := c.run("rev-parse", "--short", "HEAD"); err == nil {
				b = "detached@" + strings.TrimSpace(sha)
			}
		}
		info.CurrentBranch = b
	} else if sym, symErr := c.run("symbolic-ref", "--short", "HEAD"); symErr == nil {
		info.CurrentBranch = strings.TrimSpace(sym)
	}

	// Prefer origin remote, fall back to any GitHub remote.
	if originURL, err := c.run("remote", "get-url", "origin"); err == nil {
		if owner, repo, ok := ParseGitHubRemote(strings.TrimSpace(originURL)); ok {
			info.GitHubOwner = owner
			info.GitHubRepo = repo
			return info, nil
		}
	}

	if remotes, err := c.Remotes(); err == nil {
		for _, r := range remotes {
			if owner, repo, ok := ParseGitHubRemote(r.FetchURL); ok {
				info.GitHubOwner = owner
				info.GitHubRepo = repo
				break
			}
		}
	}

	return info, nil
}

// buildGitEnv constructs a clean environment for git subprocesses, stripping
// locale and prompt/askpass overrides before forcing LC_ALL=C and LANG=C.
func buildGitEnv(extra ...string) []string {
	strip := map[string]bool{
		"GIT_ASKPASS":          true,
		"GIT_TERMINAL_PROMPT":  true,
		"LC_ALL":               true,
		"LANG":                 true,
		"SPARKLEGIT_GIT_TOKEN": true,
	}
	for _, kv := range extra {
		if k, _, ok := strings.Cut(kv, "="); ok {
			strip[k] = true
		}
	}

	base := os.Environ()
	env := make([]string, 0, len(base)+2+len(extra))
	for _, entry := range base {
		k, _, ok := strings.Cut(entry, "=")
		if ok && strip[k] {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "LC_ALL=C", "LANG=C")
	env = append(env, extra...)
	return env
}

// validateGitRef rejects empty refs, refs starting with '-', or refs containing NUL bytes.
func validateGitRef(ref string) error {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" {
		return fmt.Errorf("git ref cannot be empty")
	}
	if strings.HasPrefix(trimmed, "-") {
		return fmt.Errorf("invalid git ref %q: cannot start with '-'", ref)
	}
	if strings.ContainsRune(ref, 0) {
		return fmt.Errorf("invalid git ref: contains NUL byte")
	}
	return nil
}

// safeRepoPath resolves relPath within repoRoot and rejects empty, absolute, or escaping paths.
func safeRepoPath(repoRoot, relPath string) (string, error) {
	if strings.TrimSpace(repoRoot) == "" {
		return "", fmt.Errorf("repository root cannot be empty")
	}
	if relPath == "" {
		return "", fmt.Errorf("path cannot be empty")
	}
	if strings.ContainsRune(relPath, 0) {
		return "", fmt.Errorf("invalid path: contains NUL byte")
	}
	if filepath.IsAbs(relPath) {
		return "", fmt.Errorf("invalid path %q: must be relative to repository", relPath)
	}

	cleanRoot := filepath.Clean(repoRoot)
	absPath := filepath.Clean(filepath.Join(cleanRoot, relPath))
	rel, err := filepath.Rel(cleanRoot, absPath)
	if err != nil {
		return "", fmt.Errorf("resolve relative path %q: %w", relPath, err)
	}
	if rel == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("path %q escapes repository root", relPath)
	}
	rootAbs, err := filepath.Abs(cleanRoot)
	if err != nil {
		return "", err
	}
	resolvedRoot, rootErr := filepath.EvalSymlinks(rootAbs)
	if rootErr == nil {
		resolvedRoot, err = filepath.Abs(resolvedRoot)
		if err != nil {
			return "", err
		}
		ancestor := absPath
		for {
			resolved, evalErr := filepath.EvalSymlinks(ancestor)
			if evalErr == nil {
				resolvedAbs, absErr := filepath.Abs(resolved)
				if absErr != nil {
					return "", absErr
				}
				relResolved, relErr := filepath.Rel(resolvedRoot, resolvedAbs)
				if relErr != nil || relResolved == ".." || strings.HasPrefix(relResolved, ".."+string(filepath.Separator)) {
					return "", fmt.Errorf("path %q escapes repository through symlink", relPath)
				}
				break
			}
			parent := filepath.Dir(ancestor)
			if parent == ancestor {
				return "", evalErr
			}
			ancestor = parent
		}
	}
	return absPath, nil
}

// run executes a git command in c.RepoPath and returns stdout.
func (c *Client) run(args ...string) (string, error) {
	return runGit(context.Background(), c.RepoPath, args...)
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = buildGitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			return stdout.String(), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return stdout.String(), fmt.Errorf("git %s: %s: %w", strings.Join(args, " "), msg, err)
	}
	return stdout.String(), nil
}

const askpassScript = `#!/bin/sh
case "$1" in
  *github.com*)
    case "$1" in
      *Username*|*username*) printf '%s\n' 'x-access-token' ;;
      *) printf '%s\n' "$SPARKLEGIT_GIT_TOKEN" ;;
    esac
    ;;
  *)
    exit 1
    ;;
esac
`

// runWithAuth executes a remote git command (fetch, pull, push, clone).
// When token is non-empty, it configures a temporary GIT_ASKPASS helper script
// (mode 0700, removed on return) with GIT_TERMINAL_PROMPT=0 so HTTPS GitHub
// authentication works seamlessly without placing credentials on the command line.
func runWithAuth(ctx context.Context, dir, token string, args ...string) (string, error) {
	return runWithAuthEnv(ctx, dir, token, nil, args...)
}

func runWithAuthEnv(ctx context.Context, dir, token string, extraEnv []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}

	envExtras := make([]string, 0, 1+len(extraEnv)+2)
	envExtras = append(envExtras, "GIT_TERMINAL_PROMPT=0")
	envExtras = append(envExtras, extraEnv...)

	if token != "" {
		askpassFile, err := os.CreateTemp("", "sparklegit-askpass-*.sh")
		if err != nil {
			return "", fmt.Errorf("create askpass script: %w", err)
		}
		askpassPath := askpassFile.Name()
		defer os.Remove(askpassPath)

		if _, err := askpassFile.WriteString(askpassScript); err != nil {
			askpassFile.Close()
			return "", fmt.Errorf("write askpass script: %w", err)
		}
		if err := askpassFile.Chmod(0o700); err != nil {
			askpassFile.Close()
			return "", fmt.Errorf("chmod askpass script: %w", err)
		}
		if err := askpassFile.Close(); err != nil {
			return "", fmt.Errorf("close askpass script: %w", err)
		}

		envExtras = append(envExtras,
			"GIT_ASKPASS="+askpassPath,
			"SPARKLEGIT_GIT_TOKEN="+token,
		)
	}

	cmd.Env = buildGitEnv(envExtras...)
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(combined.String())
		cmdName := strings.Join(args, " ")
		if len(args) > 0 {
			cmdName = args[0]
		}
		if msg == "" {
			return combined.String(), fmt.Errorf("git %s: %w", cmdName, err)
		}
		return combined.String(), fmt.Errorf("git %s: %s: %w", cmdName, msg, err)
	}
	return strings.TrimSpace(combined.String()), nil
}
