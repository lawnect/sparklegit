package ai

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseCommitMessage(t *testing.T) {
	tests := []struct {
		name        string
		raw         string
		wantSubject string
		wantBody    string
	}{
		{
			name:        "plain single line",
			raw:         "feat(ai): add commit message generator\n",
			wantSubject: "feat(ai): add commit message generator",
			wantBody:    "",
		},
		{
			name:        "multi-line with blank line and bullets",
			raw:         "feat(ai): add commit generator\n\n- Support claude, codex, agy, opencode\n- Truncate large diffs safely\n",
			wantSubject: "feat(ai): add commit generator",
			wantBody:    "- Support claude, codex, agy, opencode\n- Truncate large diffs safely",
		},
		{
			name:        "markdown fenced without language",
			raw:         "```\nfix(ui): avoid nil pointer on empty repo\n```\n",
			wantSubject: "fix(ui): avoid nil pointer on empty repo",
			wantBody:    "",
		},
		{
			name:        "markdown fenced with language and multi-line body",
			raw:         "  \n```gitcommit\nrefactor(config): add ai_agent option\n\n- Default ai_agent to auto\n- Preserve backward compatibility\n```\n  ",
			wantSubject: "refactor(config): add ai_agent option",
			wantBody:    "- Default ai_agent to auto\n- Preserve backward compatibility",
		},
		{
			name:        "quoted single line",
			raw:         "\"chore: update dependencies\"\n",
			wantSubject: "chore: update dependencies",
			wantBody:    "",
		},
		{
			name:        "preserves inline backticks in subject",
			raw:         "fix `ParseCommitMessage` whitespace handling\n",
			wantSubject: "fix `ParseCommitMessage` whitespace handling",
			wantBody:    "",
		},
		{
			name:        "empty string",
			raw:         "",
			wantSubject: "",
			wantBody:    "",
		},
		{
			name:        "whitespace and empty fences only",
			raw:         "  \n```\n   \n```\n  ",
			wantSubject: "",
			wantBody:    "",
		},
		{
			name:        "short preamble before fenced block",
			raw:         "Here is your commit message:\n\n```gitcommit\nfeat(ai): extract fenced commit\n\n- Ignore preamble chatter\n```\n",
			wantSubject: "feat(ai): extract fenced commit",
			wantBody:    "- Ignore preamble chatter",
		},
		{
			name:        "two-line preamble without blank line before fence",
			raw:         "Sure!\nHere is the commit message:\n```\nfix: handle edge case\n```",
			wantSubject: "fix: handle edge case",
			wantBody:    "",
		},
		{
			name:        "preserves body code block after subject and blank line",
			raw:         "feat: add example helper\n\nUsage:\n```go\nfmt.Println(1)\n```",
			wantSubject: "feat: add example helper",
			wantBody:    "Usage:\n```go\nfmt.Println(1)\n```",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotSubject, gotBody := ParseCommitMessage(tc.raw)
			if gotSubject != tc.wantSubject {
				t.Fatalf("ParseCommitMessage() subject = %q, want %q", gotSubject, tc.wantSubject)
			}
			if gotBody != tc.wantBody {
				t.Fatalf("ParseCommitMessage() body = %q, want %q", gotBody, tc.wantBody)
			}
		})
	}
}

func TestGenerateCommitMessageEndToEndMockCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}

	binDir := t.TempDir()
	repoDir := t.TempDir()
	argsLog := filepath.Join(t.TempDir(), "captured_args.txt")

	fakeClaude := filepath.Join(binDir, "claude")
	script := `#!/bin/sh
printf '%s\n' "$@" > "` + argsLog + `"
echo "noisy debug output on stderr" >&2
cat <<'EOF'
` + "```" + `
feat(ai): wire model discovery and selection

- Add --model flag forwarding for supported CLIs
- Parse model lists while ignoring stderr noise
` + "```" + `
EOF
`
	if err := os.WriteFile(fakeClaude, []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(fakeClaude) error: %v", err)
	}

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	subject, body, err := GenerateCommitMessage(
		context.Background(),
		"claude",
		"sonnet",
		repoDir,
		"diff --git a/main.go b/main.go\n+fmt.Println(\"hi\")",
		"M main.go",
		"abc1234 feat: initial commit",
		"en",
	)
	if err != nil {
		t.Fatalf("GenerateCommitMessage() unexpected error: %v", err)
	}

	if subject != "feat(ai): wire model discovery and selection" {
		t.Fatalf("subject = %q, want %q", subject, "feat(ai): wire model discovery and selection")
	}
	wantBody := "- Add --model flag forwarding for supported CLIs\n- Parse model lists while ignoring stderr noise"
	if body != wantBody {
		t.Fatalf("body = %q, want %q", body, wantBody)
	}

	rawArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("ReadFile(argsLog) error: %v", err)
	}
	captured := string(rawArgs)
	if !strings.Contains(captured, "--tools\n\n--model\nsonnet\n-p\n") {
		t.Fatalf("CLI args missing expected --tools '' --model sonnet -p sequence:\n%s", captured)
	}
	if !strings.Contains(captured, "diff --git a/main.go b/main.go") {
		t.Fatalf("CLI prompt missing diff content:\n%s", captured)
	}

	// Verify non-zero exit surfaces stderr in the returned error.
	failingScript := "#!/bin/sh\necho 'invalid model requested' >&2\nexit 2\n"
	if err := os.WriteFile(fakeClaude, []byte(failingScript), 0o755); err != nil {
		t.Fatalf("WriteFile(failingScript) error: %v", err)
	}
	if _, _, err := GenerateCommitMessage(context.Background(), "claude", "bad-model", repoDir, "diff", "", "", "en"); err == nil || !strings.Contains(err.Error(), "invalid model requested") {
		t.Fatalf("GenerateCommitMessage() error = %v, want stderr detail", err)
	}
}

func TestBuildCommitPromptIncludesDraftAndRecentStyle(t *testing.T) {
	prompt := buildCommitPromptWithOptions(CommitMessageOptions{
		Diff:          "diff --git a/a.go b/a.go\n+ok",
		StatusSummary: "S M a.go",
		RecentLog:     "1. feat(ui): sample\n   - detail",
		DraftSubject:  "fix(ui): keep my title",
		DraftBody:     "- existing note",
		Lang:          "ko",
	})
	for _, want := range []string{
		"User draft subject (preserve intent):\nfix(ui): keep my title",
		"User draft body:\n- existing note",
		"Recent commits:\n1. feat(ui): sample\n   - detail",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestTruncateDiffUTF8Safe(t *testing.T) {
	// Construct a string > maxDiffBytes with multi-byte UTF-8 runes.
	chunk := strings.Repeat("가", 5000) // 15,000 bytes
	got := truncateDiff(chunk, maxDiffBytes)

	if !utf8.ValidString(got) {
		t.Fatal("truncateDiff produced invalid UTF-8")
	}
	if !strings.HasSuffix(got, "... (diff truncated)") {
		t.Fatalf("truncateDiff missing truncation suffix: %q", got[len(got)-30:])
	}
	if len(got) > maxDiffBytes+64 {
		t.Fatalf("truncateDiff len = %d, exceeded expected bound", len(got))
	}
}

func TestBuildCommitPromptBounds(t *testing.T) {
	longStatus := strings.Repeat("M file_가.go\n", 1000)
	longLog := strings.Repeat("abc1234 feat: commit_가\n", 500)

	prompt := buildCommitPrompt("diff", longStatus, longLog, "en")
	if !utf8.ValidString(prompt) {
		t.Fatal("buildCommitPrompt produced invalid UTF-8")
	}
	if !strings.Contains(prompt, "... (status truncated)") {
		t.Fatal("expected statusSummary to be truncated")
	}
	if !strings.Contains(prompt, "... (log truncated)") {
		t.Fatal("expected recentLog to be truncated")
	}

	_, statusAndRest, ok := strings.Cut(prompt, "\nGit status:\n")
	if !ok {
		t.Fatal("missing Git status section")
	}
	statusPart, rest, ok := strings.Cut(statusAndRest, "\n\nRecent commits:\n")
	if !ok {
		t.Fatal("missing Recent commits section")
	}
	logPart, _, ok := strings.Cut(rest, "\n\nDiff:\n")
	if !ok {
		t.Fatal("missing Diff section")
	}
	if len(statusPart) > maxStatusBytes {
		t.Fatalf("statusPart len = %d, want <= %d", len(statusPart), maxStatusBytes)
	}
	if len(logPart) > maxRecentLogBytes {
		t.Fatalf("logPart len = %d, want <= %d", len(logPart), maxRecentLogBytes)
	}
}
