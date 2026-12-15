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

// ResolveConflictMode specifies how conflict markers in a file should be resolved.
type ResolveConflictMode = string

const (
	ResolveConflictOurs   ResolveConflictMode = "ours"
	ResolveConflictTheirs ResolveConflictMode = "theirs"
	ResolveConflictBoth   ResolveConflictMode = "both"
)

// ResolveConflict resolves all Git conflict marker blocks in path using mode
// ("ours", "theirs", or "both"), writes the result back, and stages the file.
func (c *Client) ResolveConflict(path, mode string) error {
	if mode != ResolveConflictOurs && mode != ResolveConflictTheirs && mode != ResolveConflictBoth {
		return fmt.Errorf("unsupported conflict resolution mode %q", mode)
	}
	abs, err := safeRepoPath(c.RepoPath, path)
	if err != nil {
		return fmt.Errorf("unsafe conflict path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("stat conflict %q: %w", path, err)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("read conflict %q: %w", path, err)
	}
	if strings.IndexByte(string(raw), 0) >= 0 {
		switch mode {
		case ResolveConflictOurs:
			if _, err := c.run("checkout", "--ours", "--", path); err != nil {
				return fmt.Errorf("checkout ours for binary %q: %w", path, err)
			}
			return c.StageFile(path)
		case ResolveConflictTheirs:
			if _, err := c.run("checkout", "--theirs", "--", path); err != nil {
				return fmt.Errorf("checkout theirs for binary %q: %w", path, err)
			}
			return c.StageFile(path)
		default:
			return fmt.Errorf("cannot apply both sides to binary conflict %q", path)
		}
	}
	resolved, err := resolveConflictMarkers(string(raw), mode)
	if err != nil {
		return fmt.Errorf("resolve conflict %q: %w", path, err)
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	if err := os.WriteFile(abs, []byte(resolved), perm); err != nil {
		return fmt.Errorf("write resolved conflict %q: %w", path, err)
	}
	return c.StageFile(path)
}

func resolveConflictMarkers(content, mode string) (string, error) {
	const (
		stateNormal = iota
		stateOurs
		stateBase
		stateTheirs
	)
	chunks := strings.SplitAfter(content, "\n")
	var out strings.Builder
	out.Grow(len(content))

	state := stateNormal
	var oursBuf, theirsBuf []string

	isSepMarker := func(trimmed string) bool {
		if len(trimmed) < 7 {
			return false
		}
		return strings.Trim(trimmed, "=") == "" || strings.HasPrefix(trimmed, "======= ") || strings.HasPrefix(trimmed, "=======\t")
	}

	for i, chunk := range chunks {
		if i == len(chunks)-1 && chunk == "" {
			continue
		}
		trimmed := strings.TrimRight(chunk, "\r\n")
		switch state {
		case stateNormal:
			if strings.HasPrefix(trimmed, "<<<<<<<") {
				state = stateOurs
				oursBuf = oursBuf[:0]
				theirsBuf = theirsBuf[:0]
			} else {
				out.WriteString(chunk)
			}
		case stateOurs:
			if strings.HasPrefix(trimmed, "|||||||") {
				state = stateBase
			} else if isSepMarker(trimmed) {
				state = stateTheirs
			} else {
				oursBuf = append(oursBuf, chunk)
			}
		case stateBase:
			if isSepMarker(trimmed) {
				state = stateTheirs
			}
		case stateTheirs:
			if strings.HasPrefix(trimmed, ">>>>>>>") {
				switch mode {
				case ResolveConflictOurs:
					for _, l := range oursBuf {
						out.WriteString(l)
					}
				case ResolveConflictTheirs:
					for _, l := range theirsBuf {
						out.WriteString(l)
					}
				case ResolveConflictBoth:
					for _, l := range oursBuf {
						out.WriteString(l)
					}
					for _, l := range theirsBuf {
						out.WriteString(l)
					}
				}
				state = stateNormal
				oursBuf = oursBuf[:0]
				theirsBuf = theirsBuf[:0]
			} else {
				theirsBuf = append(theirsBuf, chunk)
			}
		}
	}
	if state != stateNormal {
		return "", fmt.Errorf("unterminated conflict block")
	}
	return out.String(), nil
}

// AbortMerge asks Git to restore the pre-merge state.
func (c *Client) AbortMerge() error { _, err := c.run("merge", "--abort"); return err }
