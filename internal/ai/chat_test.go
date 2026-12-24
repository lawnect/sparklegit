package ai

import (
	"context"
	"fmt"
	"github.com/lawnect/sparklegit/assistant/agent"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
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
	prompt := agent.BuildPrompt(ChatContext{
		Branch:    "main",
		UIContext: "Active view: ViewCommits\nSelected commit: abc1234 feat: ui context",
		Lang:      "ko",
	}.turn(), []ChatMessage{{Role: "user", Content: "지금 보고 있는 커밋 설명해줘"}})

	if !strings.Contains(prompt, "Live UI screen context:") {
		t.Fatalf("expected Live UI screen context header in prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Selected commit: abc1234 feat: ui context") {
		t.Fatalf("expected UIContext content in prompt:\n%s", prompt)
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

func TestBuildChatPromptIncludesAppGuide(t *testing.T) {
	prompt := agent.BuildPrompt(ChatContext{Branch: "main"}.turn(), nil)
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

func TestPromptPerMode(t *testing.T) {
	history := []ChatMessage{{Role: "user", Content: "stage and commit"}}
	auto := agent.BuildPrompt(ChatContext{Branch: "main", AutoMode: true}.turn(), history)
	if !strings.Contains(auto, "full workspace file read/edit and bash/git tools available") ||
		!strings.Contains(auto, "BEFORE executing destructive or irreversible git commands") {
		t.Fatalf("auto mode prompt:\n%s", auto)
	}
	safe := agent.BuildPrompt(ChatContext{Branch: "main"}.turn(), history)
	for _, want := range []string{"Safe Approval Mode", "```git-cmd", "실행", "거부"} {
		if !strings.Contains(safe, want) {
			t.Fatalf("safe mode prompt is missing %q:\n%s", want, safe)
		}
	}
}
