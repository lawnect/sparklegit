package git

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Branch represents a local git branch.
type Branch struct {
	Name     string
	IsHead   bool
	Upstream string
	Ahead    int
	Behind   int
	LastHash string
}

// Remote represents a configured git remote and its known remote-tracking branches.
type Remote struct {
	Name     string
	FetchURL string
	PushURL  string
	Branches []string
}

// Tag represents a git tag and its target object hash.
type Tag struct {
	Name string
	Hash string
}

// Stash represents an entry in the git stash list.
type Stash struct {
	Ref     string
	Message string
	Index   int
}

// Submodule represents a git submodule entry.
type Submodule struct {
	Path   string
	Hash   string
	Status string
}

var (
	aheadRe  = regexp.MustCompile(`ahead (\d+)`)
	behindRe = regexp.MustCompile(`behind (\d+)`)
	stashRe  = regexp.MustCompile(`stash@\{(\d+)\}`)
)

// Branches returns all local branches with HEAD, upstream, ahead/behind counts, and tip hash.
func (c *Client) Branches() ([]Branch, error) {
	out, err := c.run(
		"for-each-ref",
		"--format=%(HEAD)%09%(refname:short)%09%(upstream:short)%09%(upstream:track)%09%(objectname:short)",
		"refs/heads",
	)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(out, "\n")
	branches := make([]Branch, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}

		track := parts[3]
		var ahead, behind int
		if m := aheadRe.FindStringSubmatch(track); len(m) == 2 {
			ahead, _ = strconv.Atoi(m[1])
		}
		if m := behindRe.FindStringSubmatch(track); len(m) == 2 {
			behind, _ = strconv.Atoi(m[1])
		}

		branches = append(branches, Branch{
			Name:     parts[1],
			IsHead:   strings.TrimSpace(parts[0]) == "*",
			Upstream: parts[2],
			Ahead:    ahead,
			Behind:   behind,
			LastHash: parts[4],
		})
	}

	return branches, nil
}

func parseRemotesOutput(out string) map[string]*Remote {
	remoteMap := make(map[string]*Remote)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		rest = strings.TrimSpace(rest)
		if name == "" || rest == "" {
			continue
		}

		var urlStr, kind string
		switch {
		case strings.HasSuffix(rest, " (fetch)"):
			urlStr = strings.TrimSpace(strings.TrimSuffix(rest, " (fetch)"))
			kind = "(fetch)"
		case strings.HasSuffix(rest, " (push)"):
			urlStr = strings.TrimSpace(strings.TrimSuffix(rest, " (push)"))
			kind = "(push)"
		default:
			continue
		}

		r, exists := remoteMap[name]
		if !exists {
			r = &Remote{Name: name}
			remoteMap[name] = r
		}
		switch kind {
		case "(fetch)":
			r.FetchURL = urlStr
		case "(push)":
			r.PushURL = urlStr
		}
	}
	return remoteMap
}

// Remotes returns configured remotes along with their fetch/push URLs and remote-tracking branches.
func (c *Client) Remotes() ([]Remote, error) {
	out, err := c.run("remote", "-v")
	if err != nil {
		return nil, err
	}

	remoteMap := parseRemotesOutput(out)

	if refOut, err := c.run("for-each-ref", "--format=%(refname:short)", "refs/remotes"); err == nil {
		for _, line := range strings.Split(refOut, "\n") {
			ref := strings.TrimSpace(line)
			if ref == "" || strings.HasSuffix(ref, "/HEAD") {
				continue
			}
			slash := strings.IndexByte(ref, '/')
			if slash <= 0 {
				continue
			}
			remoteName := ref[:slash]
			branchName := ref[slash+1:]
			if r, ok := remoteMap[remoteName]; ok {
				r.Branches = append(r.Branches, branchName)
			}
		}
	}

	names := make([]string, 0, len(remoteMap))
	for name := range remoteMap {
		names = append(names, name)
	}
	sort.Strings(names)

	remotes := make([]Remote, 0, len(names))
	for _, name := range names {
		r := remoteMap[name]
		sort.Strings(r.Branches)
		remotes = append(remotes, *r)
	}
	return remotes, nil
}

// Tags returns repository tags sorted by creator date (newest first), dereferencing
// annotated tags so Tag.Hash always holds the target commit SHA.
func (c *Client) Tags() ([]Tag, error) {
	out, err := c.run("tag", "-l", "--sort=-creatordate", "--format=%(refname:short)%09%(if)%(*objectname)%(then)%(*objectname)%(else)%(objectname)%(end)")
	if err != nil {
		return nil, err
	}

	lines := strings.Split(out, "\n")
	tags := make([]Tag, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		tag := Tag{Name: parts[0]}
		if len(parts) == 2 {
			tag.Hash = parts[1]
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// Stashes returns all entries from `git stash list`.
func (c *Client) Stashes() ([]Stash, error) {
	out, err := c.run("stash", "list", "--format=%gd%x09%gs")
	if err != nil {
		return nil, err
	}

	lines := strings.Split(out, "\n")
	stashes := make([]Stash, 0, len(lines))
	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		ref := parts[0]
		msg := ""
		if len(parts) == 2 {
			msg = parts[1]
		}
		idx := i
		if m := stashRe.FindStringSubmatch(ref); len(m) == 2 {
			if parsed, err := strconv.Atoi(m[1]); err == nil {
				idx = parsed
			}
		}
		stashes = append(stashes, Stash{
			Ref:     ref,
			Message: msg,
			Index:   idx,
		})
	}
	return stashes, nil
}

func parseSubmodulesOutput(out string) []Submodule {
	lines := strings.Split(out, "\n")
	submodules := make([]Submodule, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if len(line) < 2 {
			continue
		}
		statusChar := string(line[0])
		rest := strings.TrimLeft(line[1:], " ")
		hash, pathPart, ok := strings.Cut(rest, " ")
		if !ok || hash == "" || pathPart == "" {
			continue
		}
		if statusChar != "-" && strings.HasSuffix(pathPart, ")") {
			if idx := strings.LastIndex(pathPart, " ("); idx > 0 {
				pathPart = pathPart[:idx]
			}
		}

		status := "synced"
		switch statusChar {
		case "-":
			status = "uninitialized"
		case "+":
			status = "modified"
		case "U":
			status = "conflict"
		}

		submodules = append(submodules, Submodule{
			Hash:   hash,
			Path:   pathPart,
			Status: status,
		})
	}
	return submodules
}

// Submodules returns the status of configured submodules.
func (c *Client) Submodules() ([]Submodule, error) {
	out, err := c.run("submodule", "status")
	if err != nil {
		return nil, err
	}
	return parseSubmodulesOutput(out), nil
}

// Checkout switches HEAD to the given branch, tag, or commit ref.
func (c *Client) Checkout(ref string) error {
	if err := validateGitRef(ref); err != nil {
		return err
	}
	_, err := c.run("checkout", ref)
	return err
}

// CreateBranch creates and checks out a new branch, optionally starting at startPoint.
func (c *Client) CreateBranch(name, startPoint string) error {
	if err := validateGitRef(name); err != nil {
		return err
	}
	args := []string{"checkout", "-b", name}
	if strings.TrimSpace(startPoint) != "" {
		if err := validateGitRef(startPoint); err != nil {
			return err
		}
		args = append(args, startPoint)
	}
	_, err := c.run(args...)
	return err
}

// DeleteBranch deletes a local branch. When force is true, `-D` is used instead of `-d`.
func (c *Client) DeleteBranch(name string, force bool) error {
	if err := validateGitRef(name); err != nil {
		return err
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := c.run("branch", flag, "--", name)
	return err
}

// StashSave creates a new stash entry with an optional message.
func (c *Client) StashSave(message string) error {
	args := []string{"stash", "push"}
	if strings.TrimSpace(message) != "" {
		args = append(args, "-m", message)
	}
	_, err := c.run(args...)
	return err
}

// StashPop applies and removes the stash entry at index.
func (c *Client) StashPop(index int) error {
	_, err := c.run("stash", "pop", fmt.Sprintf("stash@{%d}", index))
	return err
}

// StashDrop removes the stash entry at index without applying it.
func (c *Client) StashDrop(index int) error {
	_, err := c.run("stash", "drop", fmt.Sprintf("stash@{%d}", index))
	return err
}

// CreateTag creates a lightweight or annotated tag (when message != ""), optionally targeting a commit/ref.
func (c *Client) CreateTag(name, target, message string) error {
	if err := validateGitRef(name); err != nil {
		return err
	}
	var args []string
	if strings.TrimSpace(message) != "" {
		args = []string{"tag", "-a", name, "-m", message}
	} else {
		args = []string{"tag", name}
	}
	if strings.TrimSpace(target) != "" {
		if err := validateGitRef(target); err != nil {
			return err
		}
		args = append(args, target)
	}
	_, err := c.run(args...)
	return err
}
