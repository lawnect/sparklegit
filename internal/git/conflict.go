package git

import (
	"fmt"
	"os"
	"strings"
)

// ConflictFile describes an unmerged path and its current working-tree content.
type ConflictFile struct {
	Path    string
	Content string
	Binary  bool
}

// ConflictFilePath returns a conflict path after repository containment checks.
func (c *Client) ConflictFilePath(path string) (string, error) { return safeRepoPath(c.RepoPath, path) }

// ConflictFiles returns unmerged paths from the index and safely reads their worktree versions.
func (c *Client) ConflictFiles() ([]ConflictFile, error) {
	out, err := c.run("diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	paths := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	files := make([]ConflictFile, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		abs, err := safeRepoPath(c.RepoPath, p)
		if err != nil {
			return nil, fmt.Errorf("unsafe conflict path: %w", err)
		}
		b, err := os.ReadFile(abs)
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("read conflict %q: %w", p, err)
		}
		f := ConflictFile{Path: p}
		if strings.IndexByte(string(b), 0) >= 0 {
			f.Binary = true
		} else {
			const maxBytes = 256 * 1024
			if len(b) > maxBytes {
				b = b[:maxBytes]
				f.Content = string(b) + "\n… content truncated …"
			} else {
				f.Content = string(b)
			}
		}
		files = append(files, f)
	}
	return files, nil
}

// CompleteMerge creates the merge commit using Git's prepared message.
func (c *Client) CompleteMerge() error {
	if _, err := c.run("rev-parse", "--verify", "MERGE_HEAD"); err != nil {
		return fmt.Errorf("no merge is in progress: %w", err)
	}
	files, err := c.ConflictFiles()
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return fmt.Errorf("%d conflicted file(s) still need resolution", len(files))
	}
	_, err = c.run("commit", "--no-edit")
	return err
}

// AbortMerge asks Git to restore the pre-merge state.
func (c *Client) AbortMerge() error { _, err := c.run("merge", "--abort"); return err }
