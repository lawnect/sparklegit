package ai

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestExtractSuggestedGitCommands(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "extracts clean commands from git-cmd sh bash and bare fences",
			text: "Check status first:\n" +
				"```git-cmd\n" +
				"git status -sb\n" +
				"git commit -m \"feat: add chat helper\"\n" +
				"```\n\n" +
				"Or inspect recent commits:\n" +
				"```bash\n" +
				"git log --oneline -n 5\n" +
				"```\n\n" +
				"```sh\n" +
				"git diff --staged\n" +
				"```\n\n" +
				"```\n" +
				"git branch -a\n" +
				"```",
			want: []string{
				"git status -sb",
				"git commit -m \"feat: add chat helper\"",
				"git log --oneline -n 5",
				"git diff --staged",
				"git branch -a",
			},
		},
		{
			name: "rejects chained and dangerous shell commands",
			text: "```sh\n" +
				"git status; rm -rf /\n" +
				"git status && whoami\n" +
				"git status || echo fail\n" +
				"git log | head -n 5\n" +
				"git commit -m `date`\n" +
				"git commit -m \"$(whoami)\"\n" +
				"git status > out.txt\n" +
				"git apply < patch.diff\n" +
				"$ git status\n" +
				"echo not-git\n" +
				"git -c core.sshCommand=evil fetch\n" +
				"git clone ext::sh -c evil\n" +
				"git status --short\n" +
				"```",
			want: []string{
				"git status --short",
			},
		},
		{
			name: "ignores inline code and non-shell fences and deduplicates",
			text: "Run `git reset --hard` carefully.\n\n" +
				"```diff\n" +
				"git status\n" +
				"```\n\n" +
				"```git-cmd\n" +
				"git status\n" +
				"git status\n" +
				"# comment line\n" +
				"\n" +
				"git fetch --all\n" +
				"```",
			want: []string{
				"git status",
				"git fetch --all",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractSuggestedGitCommands(tc.text)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ExtractSuggestedGitCommands() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestSplitCommandArgs(t *testing.T) {
	tests := []struct {
		name    string
		cmdLine string
		want    []string
		wantErr bool
	}{
		{
			name:    "simple flags",
			cmdLine: "git status -sb",
			want:    []string{"git", "status", "-sb"},
		},
		{
			name:    "double quoted commit message with spaces and escaped quotes",
			cmdLine: `git commit -m "feat: support \"quoted\" messages"`,
			want:    []string{"git", "commit", "-m", `feat: support "quoted" messages`},
		},
		{
			name:    "single quoted commit message preserves literal characters",
			cmdLine: `git commit -m 'fix: keep $HOME and "quotes" literal'`,
			want:    []string{"git", "commit", "-m", `fix: keep $HOME and "quotes" literal`},
		},
		{
			name:    "empty quoted argument preserved",
			cmdLine: `git commit --allow-empty -m ""`,
			want:    []string{"git", "commit", "--allow-empty", "-m", ""},
		},
		{
			name:    "escaped space outside quotes",
			cmdLine: `git add my\ file.go`,
			want:    []string{"git", "add", "my file.go"},
		},
		{
			name:    "unterminated double quote",
			cmdLine: `git commit -m "oops`,
			wantErr: true,
		},
		{
			name:    "unterminated single quote",
			cmdLine: `git commit -m 'oops`,
			wantErr: true,
		},
		{
			name:    "trailing backslash",
			cmdLine: `git status \`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := splitCommandArgs(tc.cmdLine)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("splitCommandArgs(%q) expected error, got %#v", tc.cmdLine, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("splitCommandArgs(%q) unexpected error: %v", tc.cmdLine, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("splitCommandArgs(%q) = %#v, want %#v", tc.cmdLine, got, tc.want)
			}
		})
	}
}

func TestRunSuggestedGitCommandValidation(t *testing.T) {
	badCommands := []string{
		"",
		"   ",
		"rm -rf /",
		"sh -c 'git status'",
		"git",
		"git status\nrm -rf /",
		"git -c core.sshCommand=evil status",
		"git -ccore.fsmonitor=evil status",
		"git --config-env=GIT_SSH_COMMAND=EVIL status",
		"git --exec-path=/tmp/evil status",
		"git clone ext::sh -c evil",
		`git commit -m "unterminated`,
	}

	for _, cmdLine := range badCommands {
		if _, err := RunSuggestedGitCommand(context.Background(), t.TempDir(), cmdLine); err == nil {
			t.Errorf("RunSuggestedGitCommand(%q) expected error, got nil", cmdLine)
		}
	}
}

func TestRunSuggestedGitCommandMockGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}

	binDir := t.TempDir()
	repoDir := t.TempDir()
	logDir := t.TempDir()
	argsLog := filepath.Join(logDir, "git_args.txt")
	cwdLog := filepath.Join(logDir, "git_cwd.txt")
	envLog := filepath.Join(logDir, "git_lc_all.txt")

	fakeGit := filepath.Join(binDir, "git")
	script := `#!/bin/sh
pwd > "` + cwdLog + `"
printf '%s' "$LC_ALL" > "` + envLog + `"
printf '%s\n' "$@" > "` + argsLog + `"
echo "stdout: ok"
echo "stderr: note" >&2
`
	if err := os.WriteFile(fakeGit, []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(fakeGit) error: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	out, err := RunSuggestedGitCommand(context.Background(), repoDir, `git commit -m "feat: add \"safe\" chat"`)
	if err != nil {
		t.Fatalf("RunSuggestedGitCommand() unexpected error: %v\n%s", err, out)
	}
	if !strings.Contains(out, "stdout: ok") || !strings.Contains(out, "stderr: note") {
		t.Fatalf("combined output = %q, want both stdout and stderr", out)
	}

	rawArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("ReadFile(argsLog) error: %v", err)
	}
	gotArgs := strings.Split(strings.TrimSuffix(string(rawArgs), "\n"), "\n")
	wantArgs := []string{"commit", "-m", `feat: add "safe" chat`}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("git args = %#v, want %#v", gotArgs, wantArgs)
	}

	gotCwd, err := os.ReadFile(cwdLog)
	if err != nil {
		t.Fatalf("ReadFile(cwdLog) error: %v", err)
	}
	resolvedRepo, _ := filepath.EvalSymlinks(repoDir)
	resolvedCwd, _ := filepath.EvalSymlinks(strings.TrimSpace(string(gotCwd)))
	if resolvedCwd != resolvedRepo {
		t.Fatalf("git Dir = %q, want %q", resolvedCwd, resolvedRepo)
	}

	gotLCAll, err := os.ReadFile(envLog)
	if err != nil {
		t.Fatalf("ReadFile(envLog) error: %v", err)
	}
	if string(gotLCAll) != "C" {
		t.Fatalf("LC_ALL = %q, want %q", string(gotLCAll), "C")
	}

	// Non-zero exit should still return combined output alongside an error.
	failScript := "#!/bin/sh\necho 'out line'\necho 'err: bad ref' >&2\nexit 128\n"
	if err := os.WriteFile(fakeGit, []byte(failScript), 0o755); err != nil {
		t.Fatalf("WriteFile(failScript) error: %v", err)
	}
	badOut, err := RunSuggestedGitCommand(context.Background(), repoDir, "git rev-parse --verify missing")
	if err == nil {
		t.Fatalf("expected error on git exit 128, got output %q", badOut)
	}
	if !strings.Contains(badOut, "out line") || !strings.Contains(badOut, "err: bad ref") {
		t.Fatalf("combined output on failure = %q, want stdout and stderr", badOut)
	}
}

func TestSendChatTurnMockCLIMultiTurn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}

	binDir := t.TempDir()
	repoDir := t.TempDir()
	argsLog := filepath.Join(t.TempDir(), "captured_args.txt")

	fakeClaude := filepath.Join(binDir, "claude")
	script := `#!/bin/sh
printf '%s\n' "$@" > "` + argsLog + `"
echo "debug stderr line" >&2
cat <<'EOF'
You can stage the file and commit with a clear message:

` + "```git-cmd" + `
git add internal/ai/chat.go
git commit -m "feat(ai): add git helper chat"
git status; rm -rf /
` + "```" + `
EOF
`
	if err := os.WriteFile(fakeClaude, []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(fakeClaude) error: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Build 12 turns so we can verify only the last 10 turns are included.
	history := make([]ChatMessage, 0, 12)
	for i := 1; i <= 12; i++ {
		role := "user"
		if i%2 == 0 {
			role = "assistant"
		}
		history = append(history, ChatMessage{
			Role:    role,
			Content: fmt.Sprintf("turn-%02d message", i),
		})
	}

	longStatus := strings.Repeat("M file_가.go\n", 1000)
	longLog := strings.Repeat("abc1234 feat: log_가\n", 500)

	reply, err := SendChatTurn(
		context.Background(),
		"claude",
		"sonnet",
		repoDir,
		"feat/ai-chat",
		longStatus,
		longLog,
		"en",
		history,
	)
	if err != nil {
		t.Fatalf("SendChatTurn() unexpected error: %v", err)
	}

	wantCmds := []string{
		"git add internal/ai/chat.go",
		`git commit -m "feat(ai): add git helper chat"`,
	}
	if !reflect.DeepEqual(reply.SuggestedCmds, wantCmds) {
		t.Fatalf("SuggestedCmds = %#v, want %#v", reply.SuggestedCmds, wantCmds)
	}
	if !strings.Contains(reply.Text, "You can stage the file") {
		t.Fatalf("reply.Text = %q, expected explanation text", reply.Text)
	}

	rawArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("ReadFile(argsLog) error: %v", err)
	}
	captured := string(rawArgs)
	wantSeq := "--tools\nRead,Glob,Grep\n--permission-mode\nplan\n--model\nsonnet\n-p\n"
	if !strings.Contains(captured, wantSeq) {
		t.Fatalf("CLI args missing expected Safe Approval Mode --tools Read,Glob,Grep --permission-mode plan --model sonnet -p sequence:\n%s", captured)
	}
	if strings.Contains(captured, "--allowedTools") || strings.Contains(captured, "acceptEdits") {
		t.Fatalf("claude Safe Approval Mode args must not contain --allowedTools or acceptEdits:\n%s", captured)
	}
	if !utf8.ValidString(captured) {
		t.Fatal("captured prompt is not valid UTF-8")
	}
	if !strings.Contains(captured, "Current branch: feat/ai-chat") {
		t.Fatalf("prompt missing branch context:\n%s", captured)
	}
	if !strings.Contains(captured, "... (status truncated)") || !strings.Contains(captured, "... (log truncated)") {
		t.Fatalf("prompt missing truncation markers:\n%s", captured)
	}
	if strings.Contains(captured, "turn-01 message") || strings.Contains(captured, "turn-02 message") {
		t.Fatalf("prompt included turns older than the last 10:\n%s", captured)
	}
	if !strings.Contains(captured, "turn-03 message") || !strings.Contains(captured, "turn-12 message") {
		t.Fatalf("prompt missing expected recent history turns:\n%s", captured)
	}

	// Non-zero exit surfaces stderr in the returned error.
	failingScript := "#!/bin/sh\necho 'chat CLI failed' >&2\nexit 1\n"
	if err := os.WriteFile(fakeClaude, []byte(failingScript), 0o755); err != nil {
		t.Fatalf("WriteFile(failingScript) error: %v", err)
	}
	if _, err := SendChatTurn(context.Background(), "claude", "sonnet", repoDir, "main", "", "", "en", history); err == nil || !strings.Contains(err.Error(), "chat CLI failed") {
		t.Fatalf("SendChatTurn() error = %v, want stderr detail", err)
	}

	// Disabled agent fails cleanly.
	if _, err := SendChatTurn(context.Background(), "off", "", repoDir, "main", "", "", "en", history); err == nil {
		t.Fatal("SendChatTurn(\"off\") expected error")
	}
}

func TestSendChatInjectsUIContext(t *testing.T) {
	prompt := buildChatPrompt(ChatContext{
		Branch:    "main",
		UIContext: "Active view: ViewCommits\nSelected commit: abc1234 feat: ui context",
		Lang:      "ko",
	}, []ChatMessage{{Role: "user", Content: "지금 보고 있는 커밋 설명해줘"}})

	if !strings.Contains(prompt, "Live UI screen context:") {
		t.Fatalf("expected Live UI screen context header in prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Selected commit: abc1234 feat: ui context") {
		t.Fatalf("expected UIContext content in prompt:\n%s", prompt)
	}
}

func TestSendChatSessionResumeAndFallbackAllProviders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}

	type providerSpec struct {
		agent           string
		binary          string
		model           string
		sessionID       string
		turn1Output     string
		turn2Output     string
		fallbackOutput  string
		turn1ExpectArgs []string
		turn2ExpectArgs []string
	}

	providers := []providerSpec{
		{
			agent:          "claude",
			binary:         "claude",
			model:          "sonnet",
			sessionID:      "claude-sess-123",
			turn1Output:    `{"type":"result","subtype":"success","result":"First Claude reply\n` + "```git-cmd\\ngit status -sb\\n```" + `","session_id":"claude-sess-123"}`,
			turn2Output:    `{"type":"result","subtype":"success","result":"Follow-up Claude reply"}`,
			fallbackOutput: `Plain text fallback reply without session`,
			turn1ExpectArgs: []string{
				"--permission-mode", "acceptEdits", "--allowedTools", "Read,Edit,Write,Glob,Grep,Bash", "--model", "sonnet", "-p", "--output-format", "json",
			},
			turn2ExpectArgs: []string{
				"--permission-mode", "acceptEdits", "--allowedTools", "Read,Edit,Write,Glob,Grep,Bash", "--model", "sonnet", "-p", "--output-format", "json", "--resume", "claude-sess-123",
			},
		},
		{
			agent:          "agy",
			binary:         "agy",
			model:          "gemini-2.5-pro",
			sessionID:      "agy-conv-456",
			turn1Output:    `{"conversation_id":"agy-conv-456","response":"First Agy reply\n` + "```sh\\ngit diff --staged\\n```" + `"}`,
			turn2Output:    `{"conversationId":"agy-conv-456","result":"Follow-up Agy reply"}`,
			fallbackOutput: `{"text":"Fresh Agy stateless reply","session_id":"agy-fresh-999"}`,
			turn1ExpectArgs: []string{
				"--mode", "accept-edits", "--dangerously-skip-permissions", "-p", "--output-format", "json", "--model", "gemini-2.5-pro",
			},
			turn2ExpectArgs: []string{
				"--mode", "accept-edits", "--dangerously-skip-permissions", "-p", "--output-format", "json", "--conversation", "agy-conv-456", "--model", "gemini-2.5-pro",
			},
		},
		{
			agent:     "codex",
			binary:    "codex",
			model:     "gpt-5-codex",
			sessionID: "0195a2b3-thread-789",
			turn1Output: strings.Join([]string{
				`{"type":"thread.started","thread_id":"0195a2b3-thread-789"}`,
				`{"type":"turn.started"}`,
				`{"type":"item.completed","item":{"id":"item_1","type":"reasoning","text":"internal thoughts"}}`,
				`{"type":"item.completed","item":{"id":"item_2","type":"agent_message","text":"Intermediate note"}}`,
				`{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"First Codex reply\n` + "```git-cmd\\ngit log -n 3\\n```" + `"}}`,
				`{"type":"turn.completed"}`,
			}, "\n"),
			turn2Output: strings.Join([]string{
				`{"type":"thread.started","thread_id":"0195a2b3-thread-789"}`,
				`{"type":"item.completed","item":{"id":"item_4","type":"agent_message","text":"Follow-up Codex reply"}}`,
			}, "\n"),
			fallbackOutput: `Stateless Codex plain reply`,
			turn1ExpectArgs: []string{
				"exec", "--sandbox", "workspace-write", "--json", "--model", "gpt-5-codex",
			},
			turn2ExpectArgs: []string{
				"exec", "--sandbox", "workspace-write", "resume", "--json", "--model", "gpt-5-codex", "0195a2b3-thread-789",
			},
		},
		{
			agent:     "opencode",
			binary:    "opencode",
			model:     "anthropic/claude-sonnet-4-5",
			sessionID: "ses_opencode_321",
			turn1Output: strings.Join([]string{
				`{"type":"step_start","sessionID":"ses_opencode_321","part":{"type":"step-start"}}`,
				`{"type":"text","sessionID":"ses_opencode_321","part":{"type":"text","text":"First OpenCode reply"}}`,
				`{"type":"text","sessionID":"ses_opencode_321","part":{"type":"text","text":"` + "```git-cmd\\ngit branch -a\\n```" + `"}}`,
				`{"type":"step_finish","sessionID":"ses_opencode_321","part":{"type":"step-finish","reason":"stop"}}`,
			}, "\n"),
			turn2Output:    `{"session_id":"ses_opencode_321","part":{"type":"text","text":"Follow-up OpenCode reply"}}`,
			fallbackOutput: `{"sessionID":"ses_new_000","text":"Fresh OpenCode stateless reply"}`,
			turn1ExpectArgs: []string{
				"run", "--format", "json", "--model", "anthropic/claude-sonnet-4-5",
			},
			turn2ExpectArgs: []string{
				"run", "--format", "json", "--session", "ses_opencode_321", "--model", "anthropic/claude-sonnet-4-5",
			},
		},
	}

	for _, tc := range providers {
		t.Run(tc.agent, func(t *testing.T) {
			binDir := t.TempDir()
			repoDir := t.TempDir()
			logDir := t.TempDir()
			callCountFile := filepath.Join(logDir, "count.txt")
			argsFilePrefix := filepath.Join(logDir, "args_")

			turn1OutFile := filepath.Join(logDir, "turn1.out")
			turn2OutFile := filepath.Join(logDir, "turn2.out")
			fallbackOutFile := filepath.Join(logDir, "fallback.out")
			for path, data := range map[string]string{
				turn1OutFile:    tc.turn1Output,
				turn2OutFile:    tc.turn2Output,
				fallbackOutFile: tc.fallbackOutput,
			} {
				if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
					t.Fatalf("WriteFile(%s) error: %v", path, err)
				}
			}

			// Call 1 -> turn1Output
			// Call 2 -> turn2Output (resumed)
			// Call 3 -> fail with exit 1 (simulated expired session on resume)
			// Call 4 -> fallbackOutput (automatic stateless retry)
			// Call 5 -> plain text output directly
			plainFile := filepath.Join(logDir, "plain.out")
			if err := os.WriteFile(plainFile, []byte("Plain text response\n```git-cmd\ngit status\n```\n"), 0o600); err != nil {
				t.Fatalf("WriteFile(plain.out) error: %v", err)
			}

			script := `#!/bin/sh
count=0
if [ -f "` + callCountFile + `" ]; then
  count=$(cat "` + callCountFile + `")
fi
count=$((count + 1))
printf '%s' "$count" > "` + callCountFile + `"
printf '%s\0' "$@" > "` + argsFilePrefix + `${count}.bin"
case "$count" in
  1) cat "` + turn1OutFile + `" ;;
  2) cat "` + turn2OutFile + `" ;;
  3) echo "session expired" >&2; exit 1 ;;
  4) cat "` + fallbackOutFile + `" ;;
  *) cat "` + plainFile + `" ;;
esac
`
			binPath := filepath.Join(binDir, tc.binary)
			if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
				t.Fatalf("WriteFile(%s) error: %v", binPath, err)
			}
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			readArgs := func(call int) []string {
				raw, err := os.ReadFile(fmt.Sprintf("%s%d.bin", argsFilePrefix, call))
				if err != nil {
					t.Fatalf("ReadFile(call %d args) error: %v", call, err)
				}
				parts := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
				return parts
			}

			// Turn 1: stateless start, extracts SessionID and suggested commands.
			turn1History := []ChatMessage{
				{Role: "user", Content: "Turn 1 initial question"},
			}
			var resp1 ChatResponse
			resp1, err := SendChat(context.Background(), ChatContext{
				AgentSetting:  tc.agent,
				Model:         tc.model,
				RepoPath:      repoDir,
				Branch:        "feat/session-resume",
				StatusSummary: "M internal/ai/chat.go",
				RecentLog:     "abc1234 feat: initial commit",
				UIContext:     "Active view: ViewStatus",
				Lang:          "en",
				AutoMode:      true,
			}, turn1History)
			if err != nil {
				t.Fatalf("Turn 1 SendChat() error: %v", err)
			}
			if resp1.SessionID != tc.sessionID {
				t.Fatalf("Turn 1 SessionID = %q, want %q", resp1.SessionID, tc.sessionID)
			}
			if len(resp1.SuggestedCmds) != 1 {
				t.Fatalf("Turn 1 SuggestedCmds = %#v, want 1 command", resp1.SuggestedCmds)
			}
			if !strings.Contains(resp1.Text, "First ") {
				t.Fatalf("Turn 1 Text = %q, want first reply text", resp1.Text)
			}

			args1 := readArgs(1)
			prompt1 := args1[len(args1)-1]
			if tc.agent == "claude" || tc.agent == "agy" {
				// For -p <prompt>, find -p value
				for i := 0; i < len(args1)-1; i++ {
					if args1[i] == "-p" {
						prompt1 = args1[i+1]
						break
					}
				}
			}
			if !strings.Contains(prompt1, "You are a helpful Git assistant for SparkleGit.") ||
				!strings.Contains(prompt1, "full workspace file read/edit and bash/git tools available") ||
				!strings.Contains(prompt1, "ALWAYS ask for explicit user confirmation BEFORE executing destructive or irreversible git commands") ||
				!strings.Contains(prompt1, "Turn 1 initial question") ||
				!strings.Contains(prompt1, "M internal/ai/chat.go") {
				t.Fatalf("Turn 1 prompt missing full context:\n%s", prompt1)
			}
			assertArgsContainSequence(t, args1, tc.turn1ExpectArgs)
			if tc.agent == "claude" {
				for _, a := range args1 {
					if a == "--tools" {
						t.Fatalf("claude Turn 1 args must not contain --tools: %#v", args1)
					}
				}
			}

			// Turn 2: resume with SessionID -> lean follow-up prompt + resume flag, preserves SessionID even if omitted in output.
			turn2History := []ChatMessage{
				{Role: "user", Content: "Turn 1 initial question"},
				{Role: "assistant", Content: resp1.Text},
				{Role: "user", Content: "Turn 2 follow-up question"},
			}
			resp2, err := SendChat(context.Background(), ChatContext{
				AgentSetting:  tc.agent,
				Model:         tc.model,
				RepoPath:      repoDir,
				Branch:        "feat/session-resume",
				StatusSummary: "M internal/ai/chat.go",
				RecentLog:     "abc1234 feat: initial commit",
				UIContext:     "Active view: ViewDiff\nSelected file: internal/ai/chat.go",
				Lang:          "en",
				SessionID:     resp1.SessionID,
				AutoMode:      true,
			}, turn2History)
			if err != nil {
				t.Fatalf("Turn 2 SendChat() error: %v", err)
			}
			if resp2.SessionID != tc.sessionID {
				t.Fatalf("Turn 2 SessionID = %q, want preserved %q", resp2.SessionID, tc.sessionID)
			}
			if !strings.Contains(resp2.Text, "Follow-up ") {
				t.Fatalf("Turn 2 Text = %q, want follow-up reply", resp2.Text)
			}

			args2 := readArgs(2)
			assertArgsContainSequence(t, args2, tc.turn2ExpectArgs)
			if tc.agent == "claude" {
				for _, a := range args2 {
					if a == "--tools" {
						t.Fatalf("claude Turn 2 args must not contain --tools: %#v", args2)
					}
				}
			}
			prompt2 := extractPromptArg(tc.agent, args2)
			if !strings.Contains(prompt2, "Turn 2 follow-up question") {
				t.Fatalf("Turn 2 lean prompt missing latest user message:\n%s", prompt2)
			}
			if !strings.Contains(prompt2, "Selected file: internal/ai/chat.go") {
				t.Fatalf("Turn 2 lean prompt missing live UI context delta:\n%s", prompt2)
			}
			if strings.Contains(prompt2, "Turn 1 initial question") ||
				strings.Contains(prompt2, "You are a helpful Git assistant") ||
				strings.Contains(prompt2, "abc1234 feat: initial commit") {
				t.Fatalf("Turn 2 lean prompt duplicated old history or system prompt:\n%s", prompt2)
			}

			// Turn 3 (call 3 fails -> automatic stateless retry on call 4):
			turn3History := append(append([]ChatMessage{}, turn2History...),
				ChatMessage{Role: "assistant", Content: resp2.Text},
				ChatMessage{Role: "user", Content: "Turn 3 after session expiry"},
			)
			resp3, err := SendChat(context.Background(), ChatContext{
				AgentSetting:  tc.agent,
				Model:         tc.model,
				RepoPath:      repoDir,
				Branch:        "feat/session-resume",
				StatusSummary: "M internal/ai/chat.go",
				RecentLog:     "abc1234 feat: initial commit",
				UIContext:     "Active view: ViewStatus",
				Lang:          "en",
				SessionID:     resp2.SessionID,
				AutoMode:      true,
			}, turn3History)
			if err != nil {
				t.Fatalf("Turn 3 fallback SendChat() error: %v", err)
			}
			// Verify call 3 used resume flag and call 4 retried without resume flag + full prompt.
			args3 := readArgs(3)
			assertArgsContainSequence(t, args3, tc.turn2ExpectArgs)
			args4 := readArgs(4)
			assertArgsContainSequence(t, args4, tc.turn1ExpectArgs)
			for _, a := range args4 {
				if a == "--resume" || a == "--conversation" || a == "--session" || a == "resume" {
					t.Fatalf("Fallback call 4 unexpectedly included resume flag %q in %#v", a, args4)
				}
			}
			prompt4 := extractPromptArg(tc.agent, args4)
			if !strings.Contains(prompt4, "You are a helpful Git assistant") ||
				!strings.Contains(prompt4, "Turn 1 initial question") ||
				!strings.Contains(prompt4, "Turn 3 after session expiry") {
				t.Fatalf("Fallback call 4 prompt missing full history/system context:\n%s", prompt4)
			}
			// Expired SessionID must NOT be preserved after fallback: either cleared ("") or replaced by fresh output's new ID.
			if resp3.SessionID == tc.sessionID {
				t.Fatalf("Turn 3 fallback preserved expired SessionID %q", resp3.SessionID)
			}

			// Call 5: plain-text output works cleanly without JSON.
			resp5, err := SendChat(context.Background(), ChatContext{
				AgentSetting: tc.agent,
				Model:        tc.model,
				RepoPath:     repoDir,
				Branch:       "main",
				Lang:         "en",
			}, []ChatMessage{{Role: "user", Content: "plain check"}})
			if err != nil {
				t.Fatalf("Plain text SendChat() error: %v", err)
			}
			if !strings.Contains(resp5.Text, "Plain text response") {
				t.Fatalf("Plain text Text = %q, want Plain text response", resp5.Text)
			}
			if !reflect.DeepEqual(resp5.SuggestedCmds, []string{"git status"}) {
				t.Fatalf("Plain text SuggestedCmds = %#v, want [git status]", resp5.SuggestedCmds)
			}
			if resp5.SessionID != "" {
				t.Fatalf("Plain text SessionID = %q, want empty", resp5.SessionID)
			}
		})
	}
}

func assertArgsContainSequence(t *testing.T, got []string, wantNonPromptArgs []string) {
	t.Helper()
	gi := 0
	for _, w := range wantNonPromptArgs {
		found := false
		for gi < len(got) {
			if got[gi] == w {
				found = true
				gi++
				break
			}
			gi++
		}
		if !found {
			t.Fatalf("CLI args %#v missing expected ordered arg %q (from %#v)", got, w, wantNonPromptArgs)
		}
	}
}

func extractPromptArg(agent string, args []string) string {
	if agent == "claude" || agent == "agy" {
		for i := 0; i < len(args)-1; i++ {
			if args[i] == "-p" {
				return args[i+1]
			}
		}
	}
	if len(args) == 0 {
		return ""
	}
	return args[len(args)-1]
}

func TestParseAgentChatOutputVariants(t *testing.T) {
	tests := []struct {
		name     string
		agent    string
		raw      string
		wantText string
		wantSess string
	}{
		{
			name:     "claude sessionId and message content array",
			agent:    "claude",
			raw:      `{"sessionId":"cl_2","message":{"role":"assistant","content":[{"type":"text","text":"Hello from Claude"}]}}`,
			wantText: "Hello from Claude",
			wantSess: "cl_2",
		},
		{
			name:     "agy content and sessionId",
			agent:    "agy",
			raw:      `{"sessionId":"agy_2","content":"Agy content reply"}`,
			wantText: "Agy content reply",
			wantSess: "agy_2",
		},
		{
			name:  "agy event result envelope and nested conversation_id",
			agent: "agy",
			raw: strings.Join([]string{
				`{"event":"init","conversation_id":"agy-uuid-42","init":{}}`,
				`{"event":"step_update","step_update":{"conversation_id":"agy-uuid-42","step_index":1,"state":"DONE","step_type":"tool","tool_name":"run_command"}}`,
				`{"event":"result","result":{"conversation_id":"agy-uuid-42","status":"SUCCESS","response":"Final agy json reply"}}`,
			}, "\n"),
			wantText: "Final agy json reply",
			wantSess: "agy-uuid-42",
		},
		{
			name:  "codex ignores user message and reasoning, takes final agent_message",
			agent: "codex",
			raw: strings.Join([]string{
				`{"type":"thread.started","thread_id":"thr_x"}`,
				`{"type":"item.completed","item":{"type":"message","role":"user","content":"echoed prompt"}}`,
				`{"type":"item.completed","item":{"type":"reasoning","text":"hmm"}}`,
				`{"type":"item.completed","item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Final codex answer"}]}}`,
			}, "\n"),
			wantText: "Final codex answer",
			wantSess: "thr_x",
		},
		{
			name:     "opencode ignores reasoning part and uses part.text",
			agent:    "opencode",
			raw:      "{\"type\":\"reasoning\",\"sessionID\":\"ses_1\",\"part\":{\"type\":\"reasoning\",\"text\":\"secret\"}}\n{\"type\":\"text\",\"sessionID\":\"ses_1\",\"part\":{\"type\":\"text\",\"text\":\"Visible answer\"}}",
			wantText: "Visible answer",
			wantSess: "ses_1",
		},
		{
			name:     "plain text with inline JSON example falls back to raw text",
			agent:    "claude",
			raw:      "Here is an example payload:\n```json\n{\"foo\":\"bar\"}\n```\nDone.",
			wantText: "Here is an example payload:\n```json\n{\"foo\":\"bar\"}\n```\nDone.",
			wantSess: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotSess := parseAgentChatOutput(tc.agent, tc.raw)
			if gotText != tc.wantText {
				t.Fatalf("parseAgentChatOutput(%q) text = %q, want %q", tc.agent, gotText, tc.wantText)
			}
			if gotSess != tc.wantSess {
				t.Fatalf("parseAgentChatOutput(%q) sessionID = %q, want %q", tc.agent, gotSess, tc.wantSess)
			}
		})
	}
}

func TestBuildFollowUpPromptTrailingSystemMessages(t *testing.T) {
	history := []ChatMessage{
		{Role: "user", Content: "old turn 1"},
		{Role: "system", Content: "old command output"},
		{Role: "assistant", Content: "old reply 1"},
		{Role: "system", Content: "Ran `git status`:\nM main.go"},
		{Role: "user", Content: "what should I commit?"},
	}
	got := buildFollowUpPrompt(ChatContext{
		UIContext: "Active view: ViewStatus",
	}, history)

	if strings.Contains(got, "old turn 1") || strings.Contains(got, "old command output") || strings.Contains(got, "old reply 1") {
		t.Fatalf("buildFollowUpPrompt leaked old turns:\n%s", got)
	}
	if !strings.Contains(got, "Live UI screen context:\nActive view: ViewStatus") {
		t.Fatalf("buildFollowUpPrompt missing UIContext:\n%s", got)
	}
	if !strings.Contains(got, "System: Ran `git status`:\nM main.go") {
		t.Fatalf("buildFollowUpPrompt missing trailing system message:\n%s", got)
	}
	if !strings.Contains(got, "what should I commit?") {
		t.Fatalf("buildFollowUpPrompt missing latest user message:\n%s", got)
	}
}

func TestIsReadOnlyGitCommand(t *testing.T) {
	readOnly := []string{
		"git status",
		"git status --short",
		"git log -n 10 --oneline",
		"git diff HEAD~1",
		"git show fb391022",
		"git branch",
		"git branch -a",
		"git branch -vv",
		"git branch --show-current",
		"git branch --merged main",
		"git rev-parse --abbrev-ref HEAD",
		"git describe --tags",
		"git shortlog -sn",
		"git tag",
		"git tag -l 'v1.*'",
		"git stash list",
		"git remote -v",
	}
	for _, cmd := range readOnly {
		if !IsReadOnlyGitCommand(cmd) {
			t.Errorf("IsReadOnlyGitCommand(%q) = false, want true", cmd)
		}
	}

	mutating := []string{
		"git checkout main",
		"git checkout -b feat/new",
		"git switch -c feat/new",
		"git reset --hard HEAD~1",
		"git rebase main",
		"git merge feat/new",
		"git pull",
		"git push origin main",
		"git commit -m 'msg'",
		"git clean -fd",
		"git restore main.go",
		"git revert HEAD",
		"git cherry-pick abc123",
		"git stash pop",
		"git stash drop",
		"git stash apply",
		"git branch new-branch",
		"git branch -d old-branch",
		"git branch -D old-branch",
		"git tag v1.0.0",
		"git tag -d v1.0.0",
		"git remote add upstream https://example.com/repo.git",
		"git -c core.sshCommand=evil status",
	}
	for _, cmd := range mutating {
		if IsReadOnlyGitCommand(cmd) {
			t.Errorf("IsReadOnlyGitCommand(%q) = true, want false", cmd)
		}
	}
}

func TestSendChatStreamLiveEvents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}

	binDir := t.TempDir()
	repoDir := t.TempDir()
	argsLog := filepath.Join(t.TempDir(), "stream_args.txt")

	fakeClaude := filepath.Join(binDir, "claude")
	script := `#!/bin/sh
printf '%s\n' "$@" > "` + argsLog + `"
printf '%s\n' '{"type":"system","subtype":"init","session_id":"stream-sess-42"}'
sleep 0.03
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}}'
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Checking "}}}'
sleep 0.03
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"repository."}}}'
sleep 0.03
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tool_1","name":"Bash","input":{}}}}'
printf '%s\n' '{"type":"assistant","session_id":"stream-sess-42","message":{"role":"assistant","content":[{"type":"text","text":"Checking repository."},{"type":"tool_use","id":"tool_1","name":"Bash","input":{"command":"git status"}}]}}'
printf '%s\n' '{"type":"assistant","session_id":"stream-sess-42","message":{"role":"assistant","content":[{"type":"tool_use","id":"tool_1","name":"Bash","input":{"command":"git status"}}]}}'
sleep 0.03
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}}'
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Clean working tree.\n"}}}'
printf '%s\n' '{"type":"stream_event","session_id":"stream-sess-42","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"` + "```git-cmd\\ngit status -sb\\n```" + `"}}}'
printf '%s\n' '{"type":"result","subtype":"success","session_id":"stream-sess-42","result":"Clean working tree."}'
`
	if err := os.WriteFile(fakeClaude, []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(fakeClaude) error: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	type timedEvent struct {
		ev ChatStreamEvent
		at time.Time
	}
	var events []timedEvent
	start := time.Now()
	reply, err := SendChatStream(
		context.Background(),
		"claude",
		"sonnet",
		ChatContext{
			RepoPath: repoDir,
			Branch:   "main",
			Lang:     "en",
			AutoMode: true,
		},
		[]ChatMessage{{Role: "user", Content: "check repo status"}},
		func(ev ChatStreamEvent) {
			events = append(events, timedEvent{ev: ev, at: time.Now()})
		},
	)
	if err != nil {
		t.Fatalf("SendChatStream() unexpected error: %v", err)
	}

	rawArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("ReadFile(argsLog) error: %v", err)
	}
	capturedArgs := strings.Split(strings.TrimSuffix(string(rawArgs), "\n"), "\n")
	assertArgsContainSequence(t, capturedArgs, []string{
		"--permission-mode", "acceptEdits",
		"--allowedTools", "Read,Edit,Write,Glob,Grep,Bash",
		"--model", "sonnet",
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
	})

	var gotDeltas []string
	var gotTools []string
	var gotSession string
	var gotDone bool
	var firstDeltaAt, doneAt time.Time
	for _, te := range events {
		if te.ev.SessionID != "" {
			gotSession = te.ev.SessionID
		}
		if te.ev.ToolStatus != "" {
			gotTools = append(gotTools, te.ev.ToolStatus)
		}
		if te.ev.DeltaText != "" {
			if firstDeltaAt.IsZero() {
				firstDeltaAt = te.at
			}
			gotDeltas = append(gotDeltas, te.ev.DeltaText)
		}
		if te.ev.Done {
			gotDone = true
			doneAt = te.at
			if te.ev.Err != nil {
				t.Fatalf("Done event had unexpected Err: %v", te.ev.Err)
			}
		}
	}

	if gotSession != "stream-sess-42" {
		t.Fatalf("streamed SessionID = %q, want %q", gotSession, "stream-sess-42")
	}
	if len(gotTools) == 0 || gotTools[0] != "Bash" {
		t.Fatalf("streamed ToolStatus = %#v, want leading Bash", gotTools)
	}
	wantDeltas := []string{
		"Checking ",
		"repository.",
		"\n\n⚙ Bash: git status\n\n",
		"Clean working tree.\n",
		"```git-cmd\ngit status -sb\n```",
	}
	if !reflect.DeepEqual(gotDeltas, wantDeltas) {
		t.Fatalf("streamed DeltaText = %#v, want %#v", gotDeltas, wantDeltas)
	}
	if !gotDone {
		t.Fatal("expected Done=true stream event")
	}
	// First delta should arrive before the final Done event (confirming live streaming rather than buffered EOF).
	if !firstDeltaAt.Before(doneAt) || doneAt.Sub(start) < 60*time.Millisecond {
		t.Fatalf("expected incremental streaming timestamps before Done (first=%v done=%v elapsed=%v)", firstDeltaAt, doneAt, doneAt.Sub(start))
	}

	if reply.SessionID != "stream-sess-42" {
		t.Fatalf("reply.SessionID = %q, want %q", reply.SessionID, "stream-sess-42")
	}
	wantPrefix := "Checking repository.\n\n⚙ Bash: git status\n\nClean working tree."
	if !strings.Contains(reply.Text, wantPrefix) {
		t.Fatalf("reply.Text = %q, want prefix %q", reply.Text, wantPrefix)
	}
	if count := strings.Count(reply.Text, "⚙ Bash: git status"); count != 1 {
		t.Fatalf("expected ⚙ Bash: git status once in reply.Text, got %d:\n%s", count, reply.Text)
	}
	if !reflect.DeepEqual(reply.SuggestedCmds, []string{"git status -sb"}) {
		t.Fatalf("reply.SuggestedCmds = %#v, want [git status -sb]", reply.SuggestedCmds)
	}
}

func TestSendChatStreamProvidersAndFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}

	t.Run("agy stream-json and resume fallback", func(t *testing.T) {
		binDir := t.TempDir()
		repoDir := t.TempDir()
		logDir := t.TempDir()
		countFile := filepath.Join(logDir, "count.txt")
		argsPrefix := filepath.Join(logDir, "args_")

		fakeAgy := filepath.Join(binDir, "agy")
		script := `#!/bin/sh
c=0
if [ -f "` + countFile + `" ]; then c=$(cat "` + countFile + `"); fi
c=$((c + 1))
printf '%s' "$c" > "` + countFile + `"
printf '%s\0' "$@" > "` + argsPrefix + `${c}.bin"
if [ "$c" -eq 1 ]; then
  echo "expired agy conversation" >&2
  exit 1
fi
printf '%s\n' '{"conversation_id":"agy-new-1","delta":"Hello "}'
printf '%s\n' '{"conversation_id":"agy-new-1","delta":"from agy"}'
`
		if err := os.WriteFile(fakeAgy, []byte(script), 0o755); err != nil {
			t.Fatalf("WriteFile(fakeAgy) error: %v", err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

		var deltas []string
		reply, err := SendChatStream(
			context.Background(),
			"agy",
			"gemini-2.5-pro",
			ChatContext{
				RepoPath:  repoDir,
				Branch:    "main",
				SessionID: "agy-expired-0",
				AutoMode:  true,
			},
			[]ChatMessage{
				{Role: "user", Content: "old question"},
				{Role: "assistant", Content: "old answer"},
				{Role: "user", Content: "new question"},
			},
			func(ev ChatStreamEvent) {
				if ev.DeltaText != "" {
					deltas = append(deltas, ev.DeltaText)
				}
			},
		)
		if err != nil {
			t.Fatalf("SendChatStream(agy) unexpected error: %v", err)
		}
		if reply.SessionID != "agy-new-1" {
			t.Fatalf("reply.SessionID = %q, want agy-new-1", reply.SessionID)
		}
		if reply.Text != "Hello from agy" {
			t.Fatalf("reply.Text = %q, want %q", reply.Text, "Hello from agy")
		}
		if !reflect.DeepEqual(deltas, []string{"Hello ", "from agy"}) {
			t.Fatalf("deltas = %#v, want [Hello , from agy]", deltas)
		}

		raw1, _ := os.ReadFile(argsPrefix + "1.bin")
		args1 := strings.Split(strings.TrimSuffix(string(raw1), "\x00"), "\x00")
		assertArgsContainSequence(t, args1, []string{"--mode", "accept-edits", "--dangerously-skip-permissions", "-p", "--output-format", "stream-json", "--conversation", "agy-expired-0", "--model", "gemini-2.5-pro"})

		raw2, _ := os.ReadFile(argsPrefix + "2.bin")
		args2 := strings.Split(strings.TrimSuffix(string(raw2), "\x00"), "\x00")
		assertArgsContainSequence(t, args2, []string{"--mode", "accept-edits", "--dangerously-skip-permissions", "-p", "--output-format", "stream-json", "--model", "gemini-2.5-pro"})
		for _, a := range args2 {
			if a == "--conversation" {
				t.Fatalf("fallback args unexpectedly contained --conversation: %#v", args2)
			}
		}
	})

	t.Run("plain text fallback emits DeltaText per line", func(t *testing.T) {
		binDir := t.TempDir()
		fakeCodex := filepath.Join(binDir, "codex")
		script := "#!/bin/sh\necho 'Line one'\necho ''\necho 'Line two'\n"
		if err := os.WriteFile(fakeCodex, []byte(script), 0o755); err != nil {
			t.Fatalf("WriteFile(fakeCodex) error: %v", err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

		var buf strings.Builder
		reply, err := SendChatStream(context.Background(), "codex", "", ChatContext{RepoPath: t.TempDir()}, []ChatMessage{{Role: "user", Content: "hi"}}, func(ev ChatStreamEvent) {
			buf.WriteString(ev.DeltaText)
		})
		if err != nil {
			t.Fatalf("SendChatStream(plain) unexpected error: %v", err)
		}
		if reply.Text != "Line one\n\nLine two" {
			t.Fatalf("reply.Text = %q, want %q", reply.Text, "Line one\n\nLine two")
		}
		if buf.String() != "Line one\n\nLine two" {
			t.Fatalf("streamed buffer = %q, want %q", buf.String(), "Line one\n\nLine two")
		}
	})
}

func TestParseStreamLineEdgeCases(t *testing.T) {
	t.Run("claude assistant snapshot emits ReplaceAll when no delta stream", func(t *testing.T) {
		st := &streamState{}
		evs := parseStreamLine("claude", st, `{"type":"assistant","session_id":"s1","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit"},{"type":"text","text":"Updated file."}]}}`)
		if len(evs) < 2 {
			t.Fatalf("expected session/tool/replace events, got %#v", evs)
		}
		var sawTool, sawReplace string
		for _, ev := range evs {
			if ev.ToolStatus != "" {
				sawTool = ev.ToolStatus
			}
			if ev.ReplaceAll != "" {
				sawReplace = ev.ReplaceAll
			}
		}
		if sawTool != "Edit" || sawReplace != "Updated file." {
			t.Fatalf("got tool=%q replace=%q, want Edit / Updated file.", sawTool, sawReplace)
		}
	})

	t.Run("codex streams command_execution tool summary once and agent_message", func(t *testing.T) {
		st := &streamState{}
		e1 := parseStreamLine("codex", st, `{"type":"thread.started","thread_id":"thr-1"}`)
		e2 := parseStreamLine("codex", st, `{"type":"item.started","item":{"id":"cmd_1","type":"command_execution","command":"git status"}}`)
		e2b := parseStreamLine("codex", st, `{"type":"item.completed","item":{"id":"cmd_1","type":"command_execution","command":"git status"}}`)
		e3 := parseStreamLine("codex", st, `{"type":"item.completed","item":{"type":"reasoning","text":"hidden"}}`)
		e4 := parseStreamLine("codex", st, `{"type":"item.completed","item":{"type":"agent_message","text":"Clean tree"}}`)
		if e1[0].SessionID != "thr-1" || e2[0].ToolStatus != "Bash" || e2[0].DeltaText != "\n\n⚙ Bash: git status\n\n" || e2b[0].DeltaText != "" || len(e3) != 0 || e4[0].DeltaText != "Clean tree" {
			t.Fatalf("unexpected codex stream events: e1=%#v e2=%#v e2b=%#v e3=%#v e4=%#v", e1, e2, e2b, e3, e4)
		}
	})

	t.Run("opencode streams tool_use summary with input and part.text", func(t *testing.T) {
		st := &streamState{}
		e1 := parseStreamLine("opencode", st, `{"type":"tool_use","sessionID":"ses-9","part":{"callID":"c1","type":"tool","tool":"Read","state":{"input":{"file_path":"app.py"}}}}`)
		e2 := parseStreamLine("opencode", st, `{"type":"text","sessionID":"ses-9","part":{"type":"text","text":"All good"}}`)
		last1 := e1[len(e1)-1]
		if last1.ToolStatus != "Read" || last1.DeltaText != "\n\n⚙ Read: app.py\n\n" || e2[0].DeltaText != "All good" || st.sessionID != "ses-9" {
			t.Fatalf("unexpected opencode stream events: e1=%#v e2=%#v sess=%q", e1, e2, st.sessionID)
		}
	})

	t.Run("agy streams tool_use summary and truncates long commands", func(t *testing.T) {
		st := &streamState{}
		longCmd := "git log --oneline --graph --decorate --all -n 100 --grep=something-very-long"
		e1 := parseStreamLine("agy", st, fmt.Sprintf(`{"type":"tool_use","id":"agy_1","name":"Bash","input":{"command":%q}}`, longCmd))
		if len(e1) != 1 || e1[0].ToolStatus != "Bash" || !strings.HasPrefix(e1[0].DeltaText, "\n\n⚙ Bash: ") || !strings.HasSuffix(e1[0].DeltaText, "...\n\n") {
			t.Fatalf("unexpected agy tool summary event: %#v", e1)
		}
		line := strings.TrimSpace(e1[0].DeltaText)
		if strings.Contains(line, "\n") || len([]rune(strings.TrimPrefix(line, "⚙ Bash: "))) > maxToolSummaryDetailRunes {
			t.Fatalf("tool summary not single-line or exceeded max runes: %q", line)
		}
	})

	t.Run("agy real stream-json NDJSON transcript", func(t *testing.T) {
		st := &streamState{}
		lines := []string{
			`{"event":"init","conversation_id":"conv-uuid-123","init":{"model":"gemini-2.5-pro"}}`,
			`{"event":"step_update","step_update":{"conversation_id":"conv-uuid-123","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"git log -n 2 --oneline"}}}}`,
			`{"event":"step_update","step_update":{"conversation_id":"conv-uuid-123","step_index":2,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"git log -n 2 --oneline"}}}}`,
			`{"event":"step_update","step_update":{"conversation_id":"conv-uuid-123","step_index":5,"state":"ACTIVE","step_type":"agent_response","text_delta":"Recent "}}`,
			`{"event":"step_update","step_update":{"conversation_id":"conv-uuid-123","step_index":5,"state":"ACTIVE","step_type":"agent_response","text_delta":"commits look clean."}}`,
			`{"event":"step_update","step_update":{"conversation_id":"conv-uuid-123","step_index":5,"state":"DONE","step_type":"agent_response"}}`,
			`{"event":"result","result":{"conversation_id":"conv-uuid-123","status":"SUCCESS","response":"Recent commits look clean.","denied_actions":[]}}`,
		}

		var allEvents []ChatStreamEvent
		var streamed strings.Builder
		var textChunks []string
		for _, ln := range lines {
			evs := parseStreamLine("agy", st, ln)
			allEvents = append(allEvents, evs...)
			for _, ev := range evs {
				if ev.DeltaText != "" {
					streamed.WriteString(ev.DeltaText)
					if !strings.Contains(ev.DeltaText, "⚙ ") {
						textChunks = append(textChunks, ev.DeltaText)
					}
				}
			}
		}

		if st.sessionID != "conv-uuid-123" {
			t.Fatalf("sessionID = %q, want conv-uuid-123", st.sessionID)
		}
		if len(allEvents) == 0 || allEvents[0].SessionID != "conv-uuid-123" {
			t.Fatalf("expected init event with SessionID=conv-uuid-123, got %#v", allEvents)
		}
		if count := strings.Count(streamed.String(), "⚙ Bash: git log -n 2 --oneline"); count != 1 {
			t.Fatalf("expected tool pill once in streamed output, got %d in %q", count, streamed.String())
		}
		if !reflect.DeepEqual(textChunks, []string{"Recent ", "commits look clean."}) {
			t.Fatalf("textChunks = %#v, want [Recent , commits look clean.]", textChunks)
		}
		wantFull := "\n\n⚙ Bash: git log -n 2 --oneline\n\nRecent commits look clean."
		if streamed.String() != wantFull {
			t.Fatalf("streamed = %q, want %q", streamed.String(), wantFull)
		}
		if st.finalText() != wantFull {
			t.Fatalf("finalText() = %q, want %q", st.finalText(), wantFull)
		}

		// Verify extractAgyJSON on non-streaming result envelope
		gotText, gotSess := extractAgyJSON([]map[string]any{{
			"event": "result",
			"result": map[string]any{
				"conversation_id": "conv-uuid-999",
				"status":          "SUCCESS",
				"response":        "JSON mode response",
			},
		}})
		if gotText != "JSON mode response" || gotSess != "conv-uuid-999" {
			t.Fatalf("extractAgyJSON() = (%q, %q), want (%q, %q)", gotText, gotSess, "JSON mode response", "conv-uuid-999")
		}
	})

	t.Run("formatToolSummary supports agy tool names and PascalCase parameters", func(t *testing.T) {
		cases := []struct {
			tool  string
			input map[string]any
			want  string
		}{
			{
				tool:  "run_command",
				input: map[string]any{"CommandLine": "git status --short"},
				want:  "Bash: git status --short",
			},
			{
				tool:  "view_file",
				input: map[string]any{"AbsolutePath": "/repo/internal/ai/chat.go"},
				want:  "Read: /repo/internal/ai/chat.go",
			},
			{
				tool:  "write_to_file",
				input: map[string]any{"TargetFile": "notes.md"},
				want:  "Write: notes.md",
			},
			{
				tool:  "replace_file_content",
				input: map[string]any{"TargetFile": "internal/ai/chat.go"},
				want:  "Edit: internal/ai/chat.go",
			},
			{
				tool:  "grep_search",
				input: map[string]any{"Query": "parseAgyStreamObj", "SearchPath": "internal/ai"},
				want:  "Grep: parseAgyStreamObj",
			},
			{
				tool:  "find_by_name",
				input: map[string]any{"SearchDirectory": "internal/ai", "Pattern": "*.go"},
				want:  "Find: internal/ai",
			},
			{
				tool:  "list_dir",
				input: map[string]any{"DirectoryPath": "internal/ui"},
				want:  "List: internal/ui",
			},
		}
		for _, tc := range cases {
			if got := formatToolSummary(tc.tool, tc.input); got != tc.want {
				t.Errorf("formatToolSummary(%q) = %q, want %q", tc.tool, got, tc.want)
			}
		}
	})

	t.Run("claude inserts paragraph break between text blocks when tool ran without assistant line", func(t *testing.T) {
		st := &streamState{}
		parseStreamLine("claude", st, `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Step 1."}}}`)
		parseStreamLine("claude", st, `{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"t9","name":"Edit"}}}`)
		sepEvs := parseStreamLine("claude", st, `{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"text","text":""}}}`)
		parseStreamLine("claude", st, `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Step 2."}}}`)
		if len(sepEvs) != 1 || sepEvs[0].DeltaText != "\n\n" {
			t.Fatalf("expected \\n\\n separator after tool_use, got %#v", sepEvs)
		}
		if st.finalText() != "Step 1.\n\nStep 2." {
			t.Fatalf("finalText() = %q, want %q", st.finalText(), "Step 1.\\n\\nStep 2.")
		}
	})
}

func TestChatAutoModeFlagsAndPrompt(t *testing.T) {
	t.Run("buildChatArgsForMode AutoMode true vs false", func(t *testing.T) {
		for _, stream := range []bool{false, true} {
			// claude AutoMode=true
			cAuto, err := buildChatArgsForMode("claude", "sonnet", "s1", "hello", stream, true)
			if err != nil {
				t.Fatalf("claude auto error: %v", err)
			}
			assertArgsContainSequence(t, cAuto, []string{"--permission-mode", "acceptEdits", "--allowedTools", "Read,Edit,Write,Glob,Grep,Bash", "--model", "sonnet", "-p", "hello", "--resume", "s1"})

			// claude AutoMode=false (Safe Approval Mode)
			cSafe, err := buildChatArgsForMode("claude", "sonnet", "s1", "hello", stream, false)
			if err != nil {
				t.Fatalf("claude safe error: %v", err)
			}
			assertArgsContainSequence(t, cSafe, []string{"--tools", "Read,Glob,Grep", "--permission-mode", "plan", "--model", "sonnet", "-p", "hello", "--resume", "s1"})
			for _, a := range cSafe {
				if a == "--allowedTools" || a == "acceptEdits" || strings.Contains(a, "Bash") || strings.Contains(a, "Write") || strings.Contains(a, "Edit") {
					t.Fatalf("claude Safe Approval Mode unexpectedly included %q in %#v", a, cSafe)
				}
			}

			// agy AutoMode=true vs false
			aAuto, err := buildChatArgsForMode("agy", "gemini-2.5-pro", "c1", "hello", stream, true)
			if err != nil {
				t.Fatalf("agy auto error: %v", err)
			}
			assertArgsContainSequence(t, aAuto, []string{"--mode", "accept-edits", "--dangerously-skip-permissions", "-p", "hello", "--conversation", "c1", "--model", "gemini-2.5-pro"})

			aSafe, err := buildChatArgsForMode("agy", "gemini-2.5-pro", "c1", "hello", stream, false)
			if err != nil {
				t.Fatalf("agy safe error: %v", err)
			}
			assertArgsContainSequence(t, aSafe, []string{"--settings", agySafeReadOnlySettings, "-p", "hello", "--conversation", "c1", "--model", "gemini-2.5-pro"})
			for _, a := range aSafe {
				if a == "--mode" || a == "plan" || a == "--dangerously-skip-permissions" {
					t.Fatalf("agy Safe Approval Mode unexpectedly included %q in %#v", a, aSafe)
				}
			}

			// codex AutoMode=true vs false
			xAuto, err := buildChatArgsForMode("codex", "gpt-5-codex", "t1", "hello", stream, true)
			if err != nil {
				t.Fatalf("codex auto error: %v", err)
			}
			assertArgsContainSequence(t, xAuto, []string{"exec", "--sandbox", "workspace-write", "resume", "--json", "--model", "gpt-5-codex", "t1", "hello"})

			xSafe, err := buildChatArgsForMode("codex", "gpt-5-codex", "t1", "hello", stream, false)
			if err != nil {
				t.Fatalf("codex safe error: %v", err)
			}
			assertArgsContainSequence(t, xSafe, []string{"exec", "--sandbox", "read-only", "resume", "--json", "--model", "gpt-5-codex", "t1", "hello"})
		}
	})

	t.Run("buildChatPrompt AutoMode true vs false", func(t *testing.T) {
		history := []ChatMessage{{Role: "user", Content: "stage and commit"}}

		autoPrompt := buildChatPrompt(ChatContext{Branch: "main", AutoMode: true}, history)
		if !strings.Contains(autoPrompt, "full workspace file read/edit and bash/git tools available") ||
			!strings.Contains(autoPrompt, "ALWAYS ask for explicit user confirmation BEFORE executing destructive or irreversible git commands") {
			t.Fatalf("AutoMode=true prompt missing expected workspace tool instructions:\n%s", autoPrompt)
		}

		safePrompt := buildChatPrompt(ChatContext{Branch: "main", AutoMode: false}, history)
		if !strings.Contains(safePrompt, "Safe Approval Mode") ||
			!strings.Contains(safePrompt, "```git-cmd") ||
			!strings.Contains(safePrompt, "실행") ||
			!strings.Contains(safePrompt, "거부") {
			t.Fatalf("AutoMode=false prompt missing Safe Approval Mode instructions:\n%s", safePrompt)
		}
	})
}

func TestBuildChatPromptIncludesAppGuide(t *testing.T) {
	prompt := buildChatPrompt(ChatContext{Branch: "main"}, nil)
	for _, want := range []string{
		"<sparklegit_app_guide>",
		"</sparklegit_app_guide>",
		"Auto-run",
		"Settings",
		"⌘T",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("expected %q in buildChatPrompt output:\n%s", want, prompt)
		}
	}
}

func TestOpenCodeErrorEventParsing(t *testing.T) {
	st := &streamState{}
	parseStreamLine("opencode", st, `{"type":"error","sessionID":"ses_1","error":{"type":"provider.chatgpt-limit","message":"ChatGPT usage limit reached.","status":200,"response":{"body":"{\"error\":{\"message\":\"nested limit\"}}"}}}`)
	if st.lastError != "ChatGPT usage limit reached." {
		t.Fatalf("lastError = %q, want ChatGPT usage limit reached.", st.lastError)
	}
}

func TestOpenCodeErrorDetailSurfaced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script mock requires POSIX sh")
	}
	binDir := t.TempDir()
	script := `#!/bin/sh
cat <<'JSON'
{"type":"step_start","sessionID":"ses_err","part":{"type":"step-start"}}
{"type":"error","sessionID":"ses_err","error":{"type":"provider.chatgpt-limit","message":"ChatGPT usage limit reached. Check ChatGPT Settings.","status":200}}
JSON
exit 1
`
	if err := os.WriteFile(filepath.Join(binDir, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(opencode) error: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	repoDir := t.TempDir()
	history := []ChatMessage{{Role: "user", Content: "hi"}}

	if _, err := SendChat(context.Background(), ChatContext{AgentSetting: "opencode", RepoPath: repoDir}, history); err == nil || !strings.Contains(err.Error(), "ChatGPT usage limit reached.") {
		t.Fatalf("SendChat() error = %v, want OpenCode JSON error detail", err)
	}

	var events []ChatStreamEvent
	_, err := SendChatStream(context.Background(), "opencode", "", ChatContext{RepoPath: repoDir}, history, func(ev ChatStreamEvent) {
		events = append(events, ev)
	})
	if err == nil || !strings.Contains(err.Error(), "ChatGPT usage limit reached.") {
		t.Fatalf("SendChatStream() error = %v, want OpenCode JSON error detail", err)
	}
	doneWithErr := false
	for _, ev := range events {
		if ev.Done && ev.Err != nil && strings.Contains(ev.Err.Error(), "ChatGPT usage limit reached.") {
			doneWithErr = true
		}
	}
	if !doneWithErr {
		t.Fatalf("expected Done event with error detail, got %+v", events)
	}
}
