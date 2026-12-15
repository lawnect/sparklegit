package git

import (
	"fmt"
	"os"
	"sort"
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

// ConflictHunkChoice specifies which side(s) of a single conflict hunk to keep.
type ConflictHunkChoice struct {
	UseOurs   bool
	UseTheirs bool
}

// ResolveConflictWithHunkChoices resolves each conflict hunk in relPath using
// choices, writes the result back, and stages the file.
func (c *Client) ResolveConflictWithHunkChoices(relPath string, choices []ConflictHunkChoice) error {
	abs, err := safeRepoPath(c.RepoPath, relPath)
	if err != nil {
		return fmt.Errorf("unsafe conflict path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("stat conflict %q: %w", relPath, err)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("read conflict %q: %w", relPath, err)
	}
	if strings.IndexByte(string(raw), 0) >= 0 {
		return fmt.Errorf("cannot apply per-hunk choices to binary conflict %q", relPath)
	}
	resolved, err := ResolveConflictHunks(string(raw), choices)
	if err != nil {
		return fmt.Errorf("resolve conflict %q: %w", relPath, err)
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	if err := os.WriteFile(abs, []byte(resolved), perm); err != nil {
		return fmt.Errorf("write resolved conflict %q: %w", relPath, err)
	}
	return c.StageFile(relPath)
}

type parsedConflictHunk struct {
	prefix string
	ours   []string
	theirs []string
}

func isConflictSepMarker(trimmed string) bool {
	if len(trimmed) < 7 {
		return false
	}
	return strings.Trim(trimmed, "=") == "" || strings.HasPrefix(trimmed, "======= ") || strings.HasPrefix(trimmed, "=======\t")
}

func parseConflictSections(content string) ([]parsedConflictHunk, string, error) {
	const (
		stateNormal = iota
		stateOurs
		stateBase
		stateTheirs
	)
	chunks := strings.SplitAfter(content, "\n")
	var hunks []parsedConflictHunk
	var normalBuf strings.Builder
	var oursBuf, theirsBuf []string
	state := stateNormal

	for i, chunk := range chunks {
		if i == len(chunks)-1 && chunk == "" {
			continue
		}
		trimmed := strings.TrimRight(chunk, "\r\n")
		switch state {
		case stateNormal:
			if strings.HasPrefix(trimmed, "<<<<<<<") {
				state = stateOurs
				oursBuf = nil
				theirsBuf = nil
			} else {
				normalBuf.WriteString(chunk)
			}
		case stateOurs:
			if strings.HasPrefix(trimmed, "|||||||") {
				state = stateBase
			} else if isConflictSepMarker(trimmed) {
				state = stateTheirs
			} else {
				oursBuf = append(oursBuf, chunk)
			}
		case stateBase:
			if isConflictSepMarker(trimmed) {
				state = stateTheirs
			}
		case stateTheirs:
			if strings.HasPrefix(trimmed, ">>>>>>>") {
				hunks = append(hunks, parsedConflictHunk{
					prefix: normalBuf.String(),
					ours:   oursBuf,
					theirs: theirsBuf,
				})
				normalBuf.Reset()
				oursBuf = nil
				theirsBuf = nil
				state = stateNormal
			} else {
				theirsBuf = append(theirsBuf, chunk)
			}
		}
	}
	if state != stateNormal {
		return nil, "", fmt.Errorf("unterminated conflict block")
	}
	return hunks, normalBuf.String(), nil
}

func applyConflictChoices(hunks []parsedConflictHunk, tail string, choices []ConflictHunkChoice) string {
	var out strings.Builder
	for i, h := range hunks {
		out.WriteString(h.prefix)
		ch := choices[i]
		if ch.UseOurs {
			for _, l := range h.ours {
				out.WriteString(l)
			}
		}
		if ch.UseTheirs {
			for _, l := range h.theirs {
				out.WriteString(l)
			}
		}
	}
	out.WriteString(tail)
	return out.String()
}

// ResolveConflictHunks resolves each conflict hunk in content according to choices.
func ResolveConflictHunks(content string, choices []ConflictHunkChoice) (string, error) {
	hunks, tail, err := parseConflictSections(content)
	if err != nil {
		return "", err
	}
	if len(choices) != len(hunks) {
		return "", fmt.Errorf("conflict hunk count mismatch: got %d choices for %d hunks", len(choices), len(hunks))
	}
	return applyConflictChoices(hunks, tail, choices), nil
}

func resolveConflictMarkers(content, mode string) (string, error) {
	hunks, tail, err := parseConflictSections(content)
	if err != nil {
		return "", err
	}
	var choice ConflictHunkChoice
	switch mode {
	case ResolveConflictOurs:
		choice = ConflictHunkChoice{UseOurs: true}
	case ResolveConflictTheirs:
		choice = ConflictHunkChoice{UseTheirs: true}
	case ResolveConflictBoth:
		choice = ConflictHunkChoice{UseOurs: true, UseTheirs: true}
	}
	choices := make([]ConflictHunkChoice, len(hunks))
	for i := range choices {
		choices[i] = choice
	}
	return applyConflictChoices(hunks, tail, choices), nil
}

// AbortMerge asks Git to restore the pre-merge state.
func (c *Client) AbortMerge() error { _, err := c.run("merge", "--abort"); return err }

// StagedMergeFiles returns staged file paths during a merge (excluding unmerged
// conflict paths), sorted alphabetically.
func (c *Client) StagedMergeFiles() ([]string, error) {
	out, err := c.run("diff", "--cached", "--name-only", "--diff-filter=ACMRD", "-z")
	if err != nil {
		return nil, err
	}
	raw := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	files := make([]string, 0, len(raw))
	for _, p := range raw {
		if p == "" {
			continue
		}
		files = append(files, p)
	}
	sort.Strings(files)
	return files, nil
}

// ReopenConflictFile restores conflict markers for a staged/resolved file and
// moves it back to unmerged/conflicted state in the index.
func (c *Client) ReopenConflictFile(relPath string) error {
	if _, err := safeRepoPath(c.RepoPath, relPath); err != nil {
		return fmt.Errorf("unsafe conflict path: %w", err)
	}
	if _, err := c.run("checkout", "-m", "--", relPath); err != nil {
		return fmt.Errorf("reopen conflict %q: %w", relPath, err)
	}
	return nil
}
