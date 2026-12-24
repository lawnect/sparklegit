package agent

import (
	"strings"
	"testing"
)

// testProfile proposes the `git ...` lines of fenced blocks.
var testProfile = Profile{
	Guide: func(c ChatContext) string {
		if c.AutoMode {
			return "Test assistant, auto mode. Branch " + c.Branch + "\n"
		}
		return "Test assistant, safe mode. Branch " + c.Branch + "\n"
	},
	Commands: func(text string) []string {
		var out []string
		fenced := false
		for _, l := range strings.Split(text, "\n") {
			switch {
			case strings.HasPrefix(l, "```"):
				fenced = !fenced
			case fenced && strings.HasPrefix(l, "git "):
				out = append(out, l)
			}
		}
		return out
	},
}

func TestNoLocalTools(t *testing.T) {
	claude, err := buildChatArgsForMode("claude", "", "", "hi", true, false, Profile{NoLocalTools: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(claude[:3], "|"); got != "--tools||--strict-mcp-config" {
		t.Fatalf("claude args %q", claude)
	}
	codex, err := buildChatArgsForMode("codex", "", "", "hi", true, false, Profile{NoLocalTools: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(codex, " "); !strings.Contains(got, "--sandbox read-only --skip-git-repo-check") {
		t.Fatalf("codex args %q", got)
	}
}
