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

// StageFiles stages multiple file paths in chunked git add invocations.
func (c *Client) StageFiles(paths []string) error {
	return c.runBatchedPaths(paths, func(chunk []string) error {
		args := make([]string, 0, 2+len(chunk))
		args = append(args, "add", "--")
		args = append(args, chunk...)
		_, err := c.run(args...)
		return err
	})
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

// UnstageFiles removes multiple file paths from the index in chunked git invocations.
func (c *Client) UnstageFiles(paths []string) error {
	return c.runBatchedPaths(paths, func(chunk []string) error {
		args := make([]string, 0, 3+len(chunk))
		args = append(args, "reset", "HEAD", "--")
		args = append(args, chunk...)
		_, err := c.run(args...)
		if err != nil && (strings.Contains(err.Error(), "ambiguous argument 'HEAD'") ||
			strings.Contains(err.Error(), "Failed to resolve 'HEAD'")) {
			rmArgs := make([]string, 0, 3+len(chunk))
			rmArgs = append(rmArgs, "rm", "--cached", "--")
			rmArgs = append(rmArgs, chunk...)
			_, err = c.run(rmArgs...)
		}
		return err
	})
}

func (c *Client) runBatchedPaths(paths []string, fn func([]string) error) error {
	const batchSize = 100
	clean := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		clean = append(clean, p)
	}
	for i := 0; i < len(clean); i += batchSize {
		end := i + batchSize
		if end > len(clean) {
			end = len(clean)
		}
		if err := fn(clean[i:end]); err != nil {
			return err
		}
	}
	return nil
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
