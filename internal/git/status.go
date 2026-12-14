package git

import (
	"fmt"
	"os"
	"strings"
)

// FileChange represents a working-tree or index change reported by git status.
type FileChange struct {
	Path        string
	OrigPath    string
	IndexStatus string
	WorkStatus  string
	Staged      bool
	Unstaged    bool
	Untracked   bool
}

// Status returns the working tree and index status using `git status --porcelain=v1 -uall -z`.
func (c *Client) Status() ([]FileChange, error) {
	out, err := c.run("status", "--porcelain=v1", "-uall", "-z")
	if err != nil {
		return nil, err
	}
	return parseStatusZ(out), nil
}

func parseStatusZ(out string) []FileChange {
	tokens := strings.Split(out, "\x00")
	changes := make([]FileChange, 0, len(tokens))

	for i := 0; i < len(tokens); i++ {
		rec := tokens[i]
		if len(rec) < 4 {
			continue
		}

		idx := string(rec[0])
		wrk := string(rec[1])
		path := rec[3:]

		var origPath string
		if idx == "R" || idx == "C" || wrk == "R" || wrk == "C" {
			if i+1 < len(tokens) {
				i++
				origPath = tokens[i]
			}
		}

		untracked := idx == "?" && wrk == "?"
		staged := !untracked && idx != " " && idx != "!"
		unstaged := !untracked && wrk != " " && wrk != "!"

		changes = append(changes, FileChange{
			Path:        path,
			OrigPath:    origPath,
			IndexStatus: idx,
			WorkStatus:  wrk,
			Staged:      staged,
			Unstaged:    unstaged,
			Untracked:   untracked,
		})
	}

	return changes
}

// StageFile stages a single file path.
func (c *Client) StageFile(path string) error {
	_, err := c.run("add", "--", path)
	return err
}

// UnstageFile removes a single file path from the index.
func (c *Client) UnstageFile(path string) error {
	_, err := c.run("reset", "HEAD", "--", path)
	if err != nil && (strings.Contains(err.Error(), "ambiguous argument 'HEAD'") ||
		strings.Contains(err.Error(), "Failed to resolve 'HEAD'")) {
		_, err = c.run("rm", "--cached", "--", path)
	}
	return err
}

// StageAll stages all tracked and untracked changes.
func (c *Client) StageAll() error {
	_, err := c.run("add", "-A")
	return err
}

// UnstageAll unstages all staged changes.
func (c *Client) UnstageAll() error {
	_, err := c.run("reset", "HEAD")
	if err != nil && (strings.Contains(err.Error(), "ambiguous argument 'HEAD'") ||
		strings.Contains(err.Error(), "Failed to resolve 'HEAD'")) {
		_, err = c.run("rm", "-rf", "--cached", "--ignore-unmatch", ".")
	}
	return err
}

// DiscardFile discards unstaged changes to a tracked file or removes an untracked file.
func (c *Client) DiscardFile(path string, untracked bool) error {
	if untracked {
		absPath, err := safeRepoPath(c.RepoPath, path)
		if err != nil {
			return fmt.Errorf("remove untracked %s: %w", path, err)
		}
		if err := os.RemoveAll(absPath); err != nil {
			return fmt.Errorf("remove untracked %s: %w", path, err)
		}
		return nil
	}
	_, err := c.run("checkout", "--", path)
	return err
}

// CommitChanges creates a new commit (or amends the current commit) with the given subject and optional body.
func (c *Client) CommitChanges(subject, body string, amend bool) error {
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	if subject == "" && !amend {
		return fmt.Errorf("commit subject cannot be empty")
	}

	msg := subject
	if body != "" {
		msg = subject + "\n\n" + body
	}

	args := []string{"commit"}
	if amend {
		args = append(args, "--amend")
	}
	if msg != "" {
		args = append(args, "-m", msg)
	} else {
		args = append(args, "--no-edit")
	}

	_, err := c.run(args...)
	return err
}
