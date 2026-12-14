package github

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

func validateBrowserURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", errors.New("url is empty")
	}
	if strings.HasPrefix(rawURL, "-") {
		return "", fmt.Errorf("invalid url %q: must not start with '-'", rawURL)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid url %q: %w", rawURL, err)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("invalid url %q: http or https URL with host is required", rawURL)
	}
	return u.String(), nil
}

// OpenBrowser launches the system default web browser to open rawURL.
// Uses "open" on macOS and "xdg-open" on Linux.
func OpenBrowser(rawURL string) error {
	targetURL, err := validateBrowserURL(rawURL)
	if err != nil {
		return err
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", targetURL)
	case "linux":
		cmd = exec.Command("xdg-open", targetURL)
	default:
		return fmt.Errorf("unsupported platform %q for opening browser", runtime.GOOS)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open browser for %s: %w", targetURL, err)
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

// RepoURL returns the GitHub web URL for owner/repo.
func RepoURL(owner, repo string) string {
	return fmt.Sprintf("https://github.com/%s/%s", url.PathEscape(owner), url.PathEscape(repo))
}

// CommitURL returns the GitHub web URL for a specific commit SHA in owner/repo.
func CommitURL(owner, repo, sha string) string {
	return fmt.Sprintf("https://github.com/%s/%s/commit/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(sha))
}

// BranchURL returns the GitHub web URL for a branch in owner/repo.
func BranchURL(owner, repo, branch string) string {
	segments := strings.Split(branch, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return fmt.Sprintf("https://github.com/%s/%s/tree/%s", url.PathEscape(owner), url.PathEscape(repo), strings.Join(segments, "/"))
}
