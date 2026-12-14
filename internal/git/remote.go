package git

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// ParseGitHubRemote extracts (owner, repo, true) from GitHub HTTPS, SSH, or SCP-style remote URLs.
// Supported forms:
//   - https://github.com/owner/repo(.git)
//   - http://github.com/owner/repo(.git)
//   - git@github.com:owner/repo(.git)
//   - ssh://git@github.com/owner/repo(.git)
func ParseGitHubRemote(rawURL string) (owner, repo string, ok bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", "", false
	}

	var path string

	if strings.Contains(rawURL, "://") {
		u, err := url.Parse(rawURL)
		if err != nil {
			return "", "", false
		}
		if !strings.EqualFold(u.Hostname(), "github.com") {
			return "", "", false
		}
		path = u.Path
	} else if strings.HasPrefix(rawURL, "git@") {
		// SCP-like syntax: git@github.com:owner/repo(.git)
		rest := strings.TrimPrefix(rawURL, "git@")
		colonIdx := strings.IndexByte(rest, ':')
		if colonIdx <= 0 {
			return "", "", false
		}
		host := rest[:colonIdx]
		if !strings.EqualFold(host, "github.com") {
			return "", "", false
		}
		path = rest[colonIdx+1:]
	} else {
		return "", "", false
	}

	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// Fetch runs `git fetch --all --prune` with OAuth askpass authentication when a token is configured.
func (c *Client) Fetch() (string, error) {
	return runWithAuth(context.Background(), c.RepoPath, c.Token, "fetch", "--all", "--prune")
}

// Pull runs `git pull` with OAuth askpass authentication when a token is configured.
func (c *Client) Pull() (string, error) {
	return runWithAuth(context.Background(), c.RepoPath, c.Token, "pull")
}

// PushOptions configures how `git push` is invoked.
type PushOptions struct {
	ForceWithLease bool
	IncludeTags    bool
	TagsOnly       bool
	SetUpstream    bool
}

// Push runs `git push` with OAuth askpass authentication when a token is configured.
func (c *Client) Push() (string, error) {
	return c.PushWithOptions(PushOptions{})
}

// PushWithOptions runs `git push` with the requested options and OAuth askpass authentication.
func (c *Client) PushWithOptions(opts PushOptions) (string, error) {
	if opts.TagsOnly {
		return runWithAuth(context.Background(), c.RepoPath, c.Token, "push", "--tags")
	}
	args := []string{"push"}
	if opts.ForceWithLease {
		args = append(args, "--force-with-lease")
	}
	if opts.IncludeTags {
		args = append(args, "--tags")
	}
	if opts.SetUpstream {
		if brOut, err := c.run("rev-parse", "--abbrev-ref", "HEAD"); err == nil {
			br := strings.TrimSpace(brOut)
			if br != "" && br != "HEAD" {
				args = append(args, "-u", "origin", br)
			}
		}
	}
	return runWithAuth(context.Background(), c.RepoPath, c.Token, args...)
}

// PushTag pushes a single tag ref to origin with OAuth askpass authentication when configured.
func (c *Client) PushTag(name string) (string, error) {
	if err := validateGitRef(name); err != nil {
		return "", err
	}
	return runWithAuth(context.Background(), c.RepoPath, c.Token, "push", "origin", "refs/tags/"+name)
}

func validateCloneURL(rawURL string) (string, error) {
	cloneURL := strings.TrimSpace(rawURL)
	if cloneURL == "" {
		return "", fmt.Errorf("clone URL cannot be empty")
	}
	if strings.HasPrefix(cloneURL, "-") {
		return "", fmt.Errorf("invalid clone URL %q: cannot start with '-'", cloneURL)
	}
	if strings.ContainsRune(cloneURL, 0) || strings.ContainsAny(cloneURL, "\r\n") {
		return "", fmt.Errorf("invalid clone URL: contains control characters")
	}

	if strings.Contains(cloneURL, "://") {
		u, err := url.Parse(cloneURL)
		if err != nil {
			return "", fmt.Errorf("invalid clone URL %q: %w", cloneURL, err)
		}
		switch strings.ToLower(u.Scheme) {
		case "https", "http", "ssh", "git":
		default:
			return "", fmt.Errorf("unsupported clone URL scheme %q", u.Scheme)
		}
		if u.Host == "" {
			return "", fmt.Errorf("invalid clone URL %q: missing host", cloneURL)
		}
		return cloneURL, nil
	}

	if strings.HasPrefix(cloneURL, "git@") {
		rest := strings.TrimPrefix(cloneURL, "git@")
		host, path, ok := strings.Cut(rest, ":")
		if !ok || host == "" || path == "" || strings.ContainsAny(host, "/\\ \t") || strings.HasPrefix(path, "-") {
			return "", fmt.Errorf("invalid SCP clone URL %q", cloneURL)
		}
		return cloneURL, nil
	}

	return "", fmt.Errorf("unsupported clone URL %q: must use https://, http://, ssh://, git://, or git@host:path", cloneURL)
}

// Clone clones cloneURL into destDir using OAuth askpass authentication when token is non-empty.
func Clone(ctx context.Context, cloneURL, destDir, token string) (string, error) {
	validURL, err := validateCloneURL(cloneURL)
	if err != nil {
		return "", err
	}
	args := []string{"clone", "--", validURL}
	if strings.TrimSpace(destDir) != "" {
		args = append(args, destDir)
	}
	extraEnv := []string{
		"GIT_ALLOW_PROTOCOL=https:http:ssh:git",
		"GIT_PROTOCOL_FROM_USER=0",
	}
	return runWithAuthEnv(ctx, "", token, extraEnv, args...)
}
