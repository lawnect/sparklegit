package git

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// CommitFile describes a file modified in a commit along with line statistics.
type CommitFile struct {
	Path      string
	Status    string
	Additions int
	Deletions int
}

type commitStat struct {
	add int
	del int
}

// CommitFiles returns the list of files changed by the given commit hash with status and line counts.
func (c *Client) CommitFiles(hash string) ([]CommitFile, error) {
	if err := validateGitRef(hash); err != nil {
		return nil, err
	}

	statusOut, err := c.run("show", "--format=", "--name-status", "-z", "-m", "--first-parent", hash, "--")
	if err != nil {
		return nil, err
	}

	numstatOut, err := c.run("show", "--format=", "--numstat", "-z", "-m", "--first-parent", hash, "--")
	if err != nil {
		return nil, err
	}

	statsByPath := parseNumstatZ(numstatOut)
	return parseNameStatusZ(statusOut, statsByPath), nil
}

func parseNumstatZ(numstatOut string) map[string]commitStat {
	statsByPath := make(map[string]commitStat)
	tokens := strings.Split(numstatOut, "\x00")
	for i := 0; i < len(tokens); i++ {
		rec := tokens[i]
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		addStr := strings.TrimSpace(parts[0])
		delStr := strings.TrimSpace(parts[1])
		var add, del int
		if addStr != "-" {
			add, _ = strconv.Atoi(addStr)
		}
		if delStr != "-" {
			del, _ = strconv.Atoi(delStr)
		}
		path := parts[2]
		if path == "" {
			if i+2 >= len(tokens) {
				break
			}
			// Renames/copies in `git show --numstat -z` emit `<add>\t<del>\t\x00<orig>\x00<new>\x00`.
			path = tokens[i+2]
			i += 2
		}
		statsByPath[path] = commitStat{add: add, del: del}
	}
	return statsByPath
}

func parseNameStatusZ(statusOut string, statsByPath map[string]commitStat) []CommitFile {
	tokens := strings.Split(statusOut, "\x00")
	files := make([]CommitFile, 0, len(tokens)/2)
	for i := 0; i < len(tokens); i++ {
		rawStatus := strings.TrimLeft(tokens[i], "\r\n")
		if rawStatus == "" {
			continue
		}
		status := rawStatus[:1]
		var path string
		if status == "R" || status == "C" {
			if i+2 >= len(tokens) {
				break
			}
			path = tokens[i+2]
			i += 2
		} else {
			if i+1 >= len(tokens) {
				break
			}
			path = tokens[i+1]
			i++
		}
		st := statsByPath[path]
		files = append(files, CommitFile{
			Path:      path,
			Status:    status,
			Additions: st.add,
			Deletions: st.del,
		})
	}
	return files
}

// CommitDiff returns the unified patch for a commit, optionally restricted to filePath.
func (c *Client) CommitDiff(hash, filePath string) (string, error) {
	if err := validateGitRef(hash); err != nil {
		return "", err
	}
	args := []string{"show", "--format=", "--patch", "-m", "--first-parent", hash, "--"}
	if filePath != "" {
		args = append(args, filePath)
	}
	return c.run(args...)
}

// FileTree returns all tracked file paths in the repository tree at hash.
func (c *Client) FileTree(hash string) ([]string, error) {
	if err := validateGitRef(hash); err != nil {
		return nil, err
	}
	out, err := c.run("ls-tree", "-r", "-z", "--name-only", hash, "--")
	if err != nil {
		return nil, err
	}
	return parseNulPaths(out), nil
}

// ShowFileAtCommit returns the raw contents of relPath at the given commit hash,
// capped at 2 MiB to prevent large binaries from exhausting memory.
func (c *Client) ShowFileAtCommit(hash, relPath string) ([]byte, error) {
	if err := validateGitRef(hash); err != nil {
		return nil, err
	}
	cleanRel := filepath.ToSlash(strings.TrimSpace(relPath))
	if cleanRel == "" || strings.ContainsRune(cleanRel, 0) || strings.HasPrefix(cleanRel, "/") || strings.HasPrefix(cleanRel, "-") {
		return nil, fmt.Errorf("invalid repository file path %q", relPath)
	}
	if c.RepoPath != "" {
		if _, err := safeRepoPath(c.RepoPath, cleanRel); err != nil {
			return nil, err
		}
	}

	const maxBytes = 2 * 1024 * 1024
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "show", hash+":"+cleanRel)
	if c.RepoPath != "" {
		cmd.Dir = c.RepoPath
	}
	cmd.Env = buildGitEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("git show stdout pipe: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("git show %s:%s: %w", hash, cleanRel, err)
	}

	data, readErr := io.ReadAll(io.LimitReader(stdout, maxBytes+1))
	_ = stdout.Close()
	if len(data) > maxBytes {
		data = data[:maxBytes]
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		return data, nil
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, fmt.Errorf("git show %s:%s: %w", hash, cleanRel, readErr)
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("git show %s:%s: %s: %w", hash, cleanRel, msg, waitErr)
		}
		return nil, fmt.Errorf("git show %s:%s: %w", hash, cleanRel, waitErr)
	}
	return data, nil
}

func parseNulPaths(out string) []string {
	parts := strings.Split(out, "\x00")
	files := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			files = append(files, p)
		}
	}
	return files
}

// WorkingDiff returns the unified diff for a file in the working tree or staging area.
// For untracked files (when staged is false), it reads the file and formats it as `+` lines.
func (c *Client) WorkingDiff(filePath string, staged bool) (string, error) {
	if staged {
		return c.run("diff", "--cached", "--", filePath)
	}

	out, err := c.run("diff", "--", filePath)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) != "" {
		return out, nil
	}

	// Check whether the file is untracked; if so, render its contents as an added file diff.
	if _, trackErr := c.run("ls-files", "--error-unmatch", "--", filePath); trackErr != nil {
		return c.formatUntrackedDiff(filePath)
	}

	return out, nil
}

func (c *Client) formatUntrackedDiff(filePath string) (string, error) {
	absPath, err := safeRepoPath(c.RepoPath, filePath)
	if err != nil {
		return "", err
	}
	f, err := os.Open(absPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", nil
	}

	const maxBytes = 1 << 20 // 1 MiB cap for diff preview
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return "", err
	}
	truncated := false
	if len(data) > maxBytes {
		data = trimUTF8Boundary(data[:maxBytes])
		truncated = true
	}

	// Binary check: look for NUL byte in prefix.
	sampleLen := len(data)
	if sampleLen > 8192 {
		sampleLen = 8192
	}
	if bytes.IndexByte(data[:sampleLen], 0) != -1 {
		return fmt.Sprintf("diff --git a/%s b/%s\nnew file mode 100644\nBinary file %s\n", filePath, filePath, filePath), nil
	}

	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n", filePath, filePath)
	fmt.Fprintf(&b, "new file mode 100644\n")
	fmt.Fprintf(&b, "--- /dev/null\n")
	fmt.Fprintf(&b, "+++ b/%s\n", filePath)
	fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if truncated {
		b.WriteString("+... (file truncated at 1 MiB)\n")
	}
	return b.String(), nil
}

// trimUTF8Boundary drops any incomplete trailing UTF-8 sequence when b was cut mid-rune.
func trimUTF8Boundary(b []byte) []byte {
	n := len(b)
	limit := n - utf8.UTFMax
	if limit < 0 {
		limit = 0
	}
	for i := n - 1; i >= limit; i-- {
		if utf8.RuneStart(b[i]) {
			if utf8.FullRune(b[i:]) {
				return b
			}
			return b[:i]
		}
	}
	return b
}
