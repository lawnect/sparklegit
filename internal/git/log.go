package git

import (
	"strconv"
	"strings"
	"time"
)

// Ref represents a git reference attached to a commit (branch, remote branch, or tag).
type Ref struct {
	Name     string
	FullName string
	Type     string // "branch", "remote", "tag"
	IsHead   bool
}

// Commit represents a single git commit in the repository log.
type Commit struct {
	Hash         string
	ShortHash    string
	Parents      []string
	Author       string
	Email        string
	Date         time.Time
	RelativeDate string
	Subject      string
	Body         string
	Refs         []Ref
	Unpushed     bool
	RemoteOnly   bool
}

// Log returns commits in topological order across all refs.
// If limit > 0, at most limit commits are returned.
// If filter != "", commits are filtered by matching subject, body, author, email, hash, or ref names (case-insensitive).
func (c *Client) Log(limit int, filter string) ([]Commit, error) {
	const format = "%x1e%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%aI%x1f%ar%x1f%D%x1f%s%x1f%b"
	args := []string{
		"log",
		"--all",
		"--topo-order",
		"--decorate=full",
		"--format=" + format,
	}
	if limit > 0 && filter == "" {
		args = append(args, "-n", strconv.Itoa(limit))
	}

	out, err := c.run(args...)
	if err != nil {
		// Unborn / empty repository has no commits yet.
		if strings.Contains(err.Error(), "does not have any commits yet") ||
			strings.Contains(err.Error(), "bad default revision") {
			return []Commit{}, nil
		}
		return nil, err
	}

	commits := parseLogOutput(out)
	unpushed := c.revListSet("rev-list", "@{u}..HEAD")
	remoteOnly := c.revListSet("rev-list", "--remotes", "--not", "--branches")
	if len(unpushed) > 0 || len(remoteOnly) > 0 {
		for i := range commits {
			if unpushed[commits[i].Hash] {
				commits[i].Unpushed = true
			}
			if remoteOnly[commits[i].Hash] {
				commits[i].RemoteOnly = true
			}
		}
	}
	if filter != "" {
		commits = filterCommits(commits, filter)
		if limit > 0 && len(commits) > limit {
			commits = commits[:limit]
		}
	}
	return commits, nil
}

// RecentHeadCommits returns up to limit recent commits reachable from HEAD,
// preferring non-merge commits so commit style inference reflects normal commits.
func (c *Client) RecentHeadCommits(limit int) ([]Commit, error) {
	if limit <= 0 {
		limit = 15
	}
	const format = "%x1e%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%aI%x1f%ar%x1f%D%x1f%s%x1f%b"
	for _, noMerges := range []bool{true, false} {
		args := []string{
			"log",
			"-n", strconv.Itoa(limit),
		}
		if noMerges {
			args = append(args, "--no-merges")
		}
		args = append(args, "--format="+format, "HEAD")
		out, err := c.run(args...)
		if err != nil {
			if strings.Contains(err.Error(), "does not have any commits yet") ||
				strings.Contains(err.Error(), "bad default revision") ||
				strings.Contains(err.Error(), "unknown revision") {
				return []Commit{}, nil
			}
			return nil, err
		}
		commits := parseLogOutput(out)
		if len(commits) > 0 || !noMerges {
			return commits, nil
		}
	}
	return []Commit{}, nil
}

func (c *Client) revListSet(args ...string) map[string]bool {
	out, err := c.run(args...)
	if err != nil {
		return nil
	}
	set := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		h := strings.TrimSpace(line)
		if h != "" {
			set[h] = true
		}
	}
	return set
}

func parseLogOutput(out string) []Commit {
	records := strings.Split(out, "\x1e")
	commits := make([]Commit, 0, len(records))

	for _, rec := range records {
		if rec == "" {
			continue
		}
		fields := strings.Split(rec, "\x1f")
		if len(fields) < 10 {
			continue
		}

		var parents []string
		if p := strings.TrimSpace(fields[2]); p != "" {
			parents = strings.Fields(p)
		}

		parsedDate, _ := time.Parse(time.RFC3339, strings.TrimSpace(fields[5]))

		commits = append(commits, Commit{
			Hash:         strings.TrimSpace(fields[0]),
			ShortHash:    strings.TrimSpace(fields[1]),
			Parents:      parents,
			Author:       fields[3],
			Email:        fields[4],
			Date:         parsedDate,
			RelativeDate: fields[6],
			Refs:         parseDecorations(fields[7]),
			Subject:      strings.TrimRight(fields[8], "\r\n"),
			Body:         strings.TrimRight(fields[9], "\r\n"),
		})
	}
	return commits
}

func parseDecorations(raw string) []Ref {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ", ")
	refs := make([]Ref, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		if strings.HasPrefix(part, "HEAD -> ") {
			full := strings.TrimPrefix(part, "HEAD -> ")
			name := strings.TrimPrefix(full, "refs/heads/")
			refs = append(refs, Ref{
				Name:     name,
				FullName: full,
				Type:     "branch",
				IsHead:   true,
			})
			continue
		}

		if part == "HEAD" {
			refs = append(refs, Ref{
				Name:     "HEAD",
				FullName: "HEAD",
				Type:     "branch",
				IsHead:   true,
			})
			continue
		}

		if strings.HasPrefix(part, "tag: ") {
			full := strings.TrimPrefix(part, "tag: ")
			name := strings.TrimPrefix(full, "refs/tags/")
			refs = append(refs, Ref{
				Name:     name,
				FullName: full,
				Type:     "tag",
			})
			continue
		}

		if strings.HasPrefix(part, "refs/heads/") {
			refs = append(refs, Ref{
				Name:     strings.TrimPrefix(part, "refs/heads/"),
				FullName: part,
				Type:     "branch",
			})
			continue
		}

		if strings.HasPrefix(part, "refs/remotes/") {
			if strings.HasSuffix(part, "/HEAD") {
				continue
			}
			refs = append(refs, Ref{
				Name:     strings.TrimPrefix(part, "refs/remotes/"),
				FullName: part,
				Type:     "remote",
			})
			continue
		}

		if strings.HasPrefix(part, "refs/tags/") {
			refs = append(refs, Ref{
				Name:     strings.TrimPrefix(part, "refs/tags/"),
				FullName: part,
				Type:     "tag",
			})
			continue
		}
	}

	return refs
}

func filterCommits(commits []Commit, filter string) []Commit {
	q := strings.ToLower(strings.TrimSpace(filter))
	if q == "" {
		return commits
	}

	matched := make([]Commit, 0, len(commits))
	for _, cm := range commits {
		if matchesCommit(cm, q) {
			matched = append(matched, cm)
		}
	}
	return matched
}

func matchesCommit(cm Commit, q string) bool {
	if strings.Contains(strings.ToLower(cm.Subject), q) ||
		strings.Contains(strings.ToLower(cm.Body), q) ||
		strings.Contains(strings.ToLower(cm.Author), q) ||
		strings.Contains(strings.ToLower(cm.Email), q) ||
		strings.Contains(strings.ToLower(cm.Hash), q) {
		return true
	}
	for _, ref := range cm.Refs {
		if strings.Contains(strings.ToLower(ref.Name), q) {
			return true
		}
	}
	return false
}
