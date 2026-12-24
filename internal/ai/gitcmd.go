package ai

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/lawnect/sparklegit/assistant/agent"
)

const gitCommandTimeout = 30 * time.Second

const agySafeReadOnlySettings = `{"permissions":{"allow":["command(git log*)","command(git status*)","command(git diff*)","command(git show*)","command(git branch*)","command(git rev-parse*)","command(git rev-list*)","command(git tag*)","command(git remote*)","command(git stash list*)","command(git blame*)","command(git shortlog*)","command(git ls-files*)","command(git describe*)","command(git config --list*)","command(git config --get*)"]}}`

// ExtractSuggestedGitCommands extracts single, safe `git ...` invocations from
// fenced markdown code blocks (such as ```git-cmd, ```sh, ```bash, or bare ```).
func ExtractSuggestedGitCommands(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	lines := strings.Split(normalized, "\n")

	var cmds []string
	seen := make(map[string]struct{})

	inFence := false
	inAllowedFence := false
	fenceLen := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inFence {
			if n, tag, ok := agent.ParseOpeningFence(trimmed); ok {
				inFence = true
				fenceLen = n
				inAllowedFence = isAllowedGitFenceTag(tag)
			}
			continue
		}

		if agent.IsClosingFence(trimmed, fenceLen) {
			inFence = false
			inAllowedFence = false
			fenceLen = 0
			continue
		}

		if !inAllowedFence {
			continue
		}

		if !isSafeSuggestedGitCommand(trimmed) {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		cmds = append(cmds, trimmed)
	}

	return cmds
}

func isAllowedGitFenceTag(tag string) bool {
	switch tag {
	case "", "git-cmd", "git", "sh", "bash", "shell", "zsh":
		return true
	default:
		return false
	}
}

func isSafeSuggestedGitCommand(cmd string) bool {
	if !strings.HasPrefix(cmd, "git ") {
		return false
	}
	if containsShellMetacharacters(cmd) {
		return false
	}
	args, err := splitCommandArgs(cmd)
	if err != nil {
		return false
	}
	return validateGitArgs(args) == nil
}

func containsShellMetacharacters(s string) bool {
	if strings.ContainsAny(s, ";|`><\n\r") {
		return true
	}
	return strings.Contains(s, "&&") || strings.Contains(s, "||") || strings.Contains(s, "$(")
}

// RunSuggestedGitCommand safely tokenizes cmdLine, verifies it is a direct
// `git` invocation without dangerous config or protocol overrides, and executes
// it inside repoPath with LC_ALL=C and a 30s timeout, returning combined output.
func RunSuggestedGitCommand(ctx context.Context, repoPath, cmdLine string) (string, error) {
	trimmed := strings.TrimSpace(cmdLine)
	if trimmed == "" {
		return "", errors.New("empty git command")
	}
	if strings.ContainsAny(trimmed, "\n\r") {
		return "", errors.New("git command must be a single line")
	}

	args, err := splitCommandArgs(trimmed)
	if err != nil {
		return "", err
	}
	if err := validateGitArgs(args); err != nil {
		return "", err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, gitCommandTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "git", args[1:]...)
	if strings.TrimSpace(repoPath) != "" {
		cmd.Dir = repoPath
	}
	cmd.Env = append(os.Environ(), "LC_ALL=C")

	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return string(out), fmt.Errorf("git command timed out after %s: %w", gitCommandTimeout, err)
		}
		return string(out), fmt.Errorf("git %s failed: %w", args[1], err)
	}
	return string(out), nil
}

func validateGitArgs(args []string) error {
	if len(args) == 0 || args[0] != "git" {
		return errors.New("command must invoke git")
	}
	if len(args) < 2 {
		return errors.New("git subcommand is required")
	}
	for _, arg := range args[1:] {
		if isDangerousGitArg(arg) {
			return fmt.Errorf("disallowed git argument %q", arg)
		}
	}
	return nil
}

// IsReadOnlyGitCommand reports whether cmdLine is a strictly read-only git
// inspection command that can safely run without mutating repository state.
// Any unrecognized or mutating command returns false so callers can prompt
// the user for confirmation.
func IsReadOnlyGitCommand(cmdLine string) bool {
	trimmed := strings.TrimSpace(cmdLine)
	if trimmed == "" || strings.ContainsAny(trimmed, "\n\r") {
		return false
	}
	args, err := splitCommandArgs(trimmed)
	if err != nil || validateGitArgs(args) != nil {
		return false
	}
	subIdx := 1
	for subIdx < len(args) && strings.HasPrefix(args[subIdx], "-") {
		switch args[subIdx] {
		case "--no-pager", "--bare", "--literal-pathspecs":
			subIdx++
		case "-C":
			subIdx += 2
		default:
			return false
		}
	}
	if subIdx >= len(args) {
		return false
	}
	sub := args[subIdx]
	rest := args[subIdx+1:]
	switch sub {
	case "status", "log", "diff", "show", "rev-parse", "describe", "shortlog":
		return true
	case "branch":
		hasListScope := false
		for _, a := range rest {
			switch a {
			case "-d", "-D", "-m", "-M", "-c", "-C", "-f", "-u",
				"--delete", "--move", "--copy", "--force", "--set-upstream-to", "--unset-upstream":
				return false
			}
			if strings.HasPrefix(a, "--set-upstream-to=") || strings.HasPrefix(a, "-u") {
				return false
			}
			switch a {
			case "-l", "--list", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at":
				hasListScope = true
			}
			if strings.HasPrefix(a, "--contains=") || strings.HasPrefix(a, "--merged=") || strings.HasPrefix(a, "--no-merged=") || strings.HasPrefix(a, "--points-at=") {
				hasListScope = true
			}
			if !strings.HasPrefix(a, "-") && !hasListScope {
				return false
			}
		}
		return true
	case "tag":
		hasListScope := false
		for _, a := range rest {
			switch a {
			case "-d", "-f", "-a", "-s", "-u", "-m", "-F",
				"--delete", "--force", "--annotate", "--sign", "--local-user", "--message", "--file":
				return false
			}
			if strings.HasPrefix(a, "-m") || strings.HasPrefix(a, "-F") || strings.HasPrefix(a, "-u") ||
				strings.HasPrefix(a, "--message=") || strings.HasPrefix(a, "--file=") || strings.HasPrefix(a, "--local-user=") {
				return false
			}
			switch a {
			case "-l", "--list", "-v", "--verify", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at":
				hasListScope = true
			}
			if strings.HasPrefix(a, "--contains=") || strings.HasPrefix(a, "--merged=") || strings.HasPrefix(a, "--no-merged=") || strings.HasPrefix(a, "--points-at=") {
				hasListScope = true
			}
			if !strings.HasPrefix(a, "-") && !hasListScope {
				return false
			}
		}
		return true
	case "stash":
		return len(rest) >= 1 && rest[0] == "list"
	case "remote":
		if len(rest) == 0 {
			return true
		}
		if rest[0] == "-v" || rest[0] == "--verbose" {
			return len(rest) == 1
		}
		return rest[0] == "show" || rest[0] == "get-url"
	default:
		return false
	}
}

func isDangerousGitArg(arg string) bool {
	if arg == "-c" || (strings.HasPrefix(arg, "-c") && !strings.HasPrefix(arg, "--")) {
		return true
	}
	if arg == "--config-env" || strings.HasPrefix(arg, "--config-env=") {
		return true
	}
	if arg == "--exec-path" || strings.HasPrefix(arg, "--exec-path=") {
		return true
	}
	return strings.Contains(strings.ToLower(arg), "ext::")
}

// splitCommandArgs splits a single command line into arguments, supporting
// single quotes, double quotes, and backslash escapes without invoking a shell.
func splitCommandArgs(cmdLine string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inToken := false
	var quote byte
	escaped := false

	for i := 0; i < len(cmdLine); i++ {
		c := cmdLine[i]

		if escaped {
			cur.WriteByte(c)
			escaped = false
			inToken = true
			continue
		}

		if quote == '\'' {
			if c == '\'' {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			inToken = true
			continue
		}

		if quote == '"' {
			switch c {
			case '\\':
				if i+1 < len(cmdLine) {
					next := cmdLine[i+1]
					if next == '"' || next == '\\' || next == '$' || next == '`' {
						cur.WriteByte(next)
						i++
						inToken = true
						continue
					}
				} else {
					return nil, errors.New("unterminated escape in command")
				}
				cur.WriteByte(c)
			case '"':
				quote = 0
			default:
				cur.WriteByte(c)
			}
			inToken = true
			continue
		}

		switch c {
		case ' ', '\t':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		case '\\':
			escaped = true
			inToken = true
		case '\'', '"':
			quote = c
			inToken = true
		default:
			cur.WriteByte(c)
			inToken = true
		}
	}

	if escaped {
		return nil, errors.New("unterminated escape in command")
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote in command")
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}
