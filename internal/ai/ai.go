// Package ai is SparkleGit's side of the shared assistant: what the agent is
// told about the app and the git commands it may propose.
package ai

import (
	"context"
	"strings"

	"github.com/lawnect/sparklegit/assistant/agent"
)

type (
	AgentInfo       = agent.AgentInfo
	ChatMessage     = agent.ChatMessage
	ChatReply       = agent.ChatReply
	ChatResponse    = agent.ChatReply
	ChatStreamEvent = agent.ChatStreamEvent
)

const (
	AgentAuto    = agent.AgentAuto
	AgentOff     = agent.AgentOff
	ModelDefault = agent.ModelDefault
)

var (
	AgentDisplayName = agent.AgentDisplayName
	AvailableAgents  = agent.AvailableAgents
	ResolveAgent     = agent.ResolveAgent
	BuildArgs        = agent.BuildArgs
	ListModels       = agent.ListModels
)

// ChatContext carries repository and live SparkleGit UI context for a chat turn.
type ChatContext struct {
	AgentSetting  string
	Model         string
	RepoPath      string
	Branch        string
	StatusSummary string
	RecentLog     string
	UIContext     string
	Lang          string
	SessionID     string
	AutoMode      bool
}

// Profile is how SparkleGit introduces itself to the agent.
func Profile() agent.Profile {
	return agent.Profile{Guide: guide, Commands: ExtractSuggestedGitCommands, AGYSettings: agySafeReadOnlySettings}
}

func (c ChatContext) turn() agent.ChatContext {
	return agent.ChatContext{
		AgentSetting: c.AgentSetting, Model: c.Model, Dir: c.RepoPath, Branch: c.Branch,
		Sections: []agent.Section{
			{Title: "Git status", Body: c.StatusSummary, MaxBytes: maxStatusBytes, Cut: "\n... (status truncated)"},
			{Title: "Recent commits", Body: c.RecentLog, MaxBytes: maxRecentLogBytes, Cut: "\n... (log truncated)"},
		},
		UIContext: c.UIContext, Lang: c.Lang, SessionID: c.SessionID, AutoMode: c.AutoMode,
		Profile: Profile(),
	}
}

// SendChat asks the agent about the repository.
func SendChat(ctx context.Context, c ChatContext, history []ChatMessage) (ChatReply, error) {
	return agent.SendChat(ctx, c.turn(), history)
}

// SendChatStream is SendChat with the reply arriving as it is written.
func SendChatStream(ctx context.Context, agentCfg, model string, c ChatContext, history []ChatMessage, onEvent func(ChatStreamEvent)) (ChatReply, error) {
	return agent.SendChatStream(ctx, agentCfg, model, c.turn(), history, onEvent)
}

// SendChatTurn is SendChat from plain values.
func SendChatTurn(ctx context.Context, agentSetting, model, repoPath, branch, statusSummary, recentLog, lang string, history []ChatMessage) (ChatReply, error) {
	return SendChat(ctx, ChatContext{
		AgentSetting: agentSetting, Model: model, RepoPath: repoPath, Branch: branch,
		StatusSummary: statusSummary, RecentLog: recentLog, Lang: lang,
	}, history)
}

// guide is the opening of a SparkleGit prompt.
func guide(chatCtx agent.ChatContext) string {
	var b strings.Builder

	b.WriteString("You are a helpful Git assistant for SparkleGit.\n")
	b.WriteString(agent.ChatLanguageInstruction(chatCtx.Lang))
	b.WriteByte('\n')
	if chatCtx.AutoMode {
		b.WriteString("You are running directly inside the repository directory with full workspace file read/edit and bash/git tools available, so you can directly inspect files, resolve merge conflicts, and run safe git operations when asked.\n")
		b.WriteString("ALWAYS ask for explicit user confirmation BEFORE executing destructive or irreversible git commands (such as `git push --force`, `git reset --hard`, `git clean -fd`, `git branch -D`, or remote deletions).\n")
		b.WriteString("When suggesting a Git command for the user to run via the UI rather than executing it yourself, wrap the exact `git ...` command(s) in a fenced ```git-cmd (or ```sh / ```bash) block — one `git ...` command per line, with no shell chaining (; && || |), subshells, or redirections.\n")
	} else {
		b.WriteString("You are running in Safe Approval Mode inside the repository directory: you may freely inspect files and read-only git status, diffs, and logs, and you MUST NOT modify files or execute state-changing git commands directly.\n")
		b.WriteString("Output any state-changing `git ...` command(s) inside fenced ```git-cmd (or ```sh / ```bash) blocks — one `git ...` command per line, with no shell chaining (; && || |), subshells, or redirections — so the user can approve (실행) or reject (거부) each command inline.\n")
	}

	b.WriteString("\n<sparklegit_app_guide>\n")
	b.WriteString("Use this reference when guiding users to SparkleGit controls or settings:\n")
	b.WriteString("- Toolbar: Left sidebar toggle (`◧`, `Ctrl+B`), Welcome/Home (`⌂`), Quick Open (`⌘ Open`), Repo info pill (visibility icon, double-click repo name to reveal in Finder, branch, `↗` GitHub link), Show Detail (`◨` when hidden), Assistant (`✦`), Settings (`⚙`).\n")
	b.WriteString("- Left Sidebar (`Git` tab): Local Changes, Commits/History, Stashes, Branches, Remotes, Tags, GitHub Issues & PRs, Fetch/Pull/Push.\n")
	b.WriteString("- Left Sidebar (`Files` tab): Filename & `rg`/`git grep` content search with Regex/Case/Hidden options dropdown; right-click Open / Reveal in Finder / Copy Path.\n")
	b.WriteString("- Commits & Detail Panel: Single-click commit for Detail Panel (`Commit`, `Changed Files` tree, `File Tree` preview, `CI` runs); double-click for full Quick Preview dialog.\n")
	b.WriteString("- Detail Panel Controls: Top-right has Horizontal/Vertical split toggle (`◫`/`⬓`) and Close (`×`).\n")
	b.WriteString("- Local Changes: Staged/Unstaged tree, Working Diff (double-click changed file for Side-by-Side Diff modal), Commit composer with `✦ Auto-write` AI commit message button and Amend toggle.\n")
	b.WriteString("- AI Assistant Header: Chat History (`≡`), `+ New Chat`, Close (`×`).\n")
	b.WriteString("- AI Assistant Input Footer: Bottom-left clickable AI Agent/Model badge (`Claude Code`, `Codex`, `Antigravity`, `OpenCode`); bottom-right `☐ Auto-run` checkbox.\n")
	b.WriteString("- `Auto-run` Modes: OFF = Safe Approval Mode with inline `[Reject All] [Run All]` cards; ON = automatic tool execution.\n")
	b.WriteString("- Settings (`⚙`) Layout & Look: Layout (Vertical/Horizontal), Themes (10 built-in + custom JSON), Transparent Background Mode, Compact Tags, Word Wrap.\n")
	b.WriteString("- Settings (`⚙`) Font & Menu: Font & Size (in standalone macOS `SparkleGit.app`, also `View → Change Font... (⌘T)` and `⌘+`/`⌘-`).\n")
	b.WriteString("- Settings (`⚙`) App & Accounts: Language (39 languages), GitHub Account (`gh` CLI / PAT / OAuth), AI Agent/Model, Default Folder, Restore Last Session, Anonymous Usage Stats, Open Source Licenses.\n")
	b.WriteString("- Git Errors: Failed Git ops (pull/push/fetch/merge/commit) open a scrollable error dialog with `[✦ Fix with Assistant]` to start a fresh chat diagnosing the error.\n")
	b.WriteString("</sparklegit_app_guide>\n")

	if br := strings.TrimSpace(chatCtx.Branch); br != "" {
		b.WriteString("\nCurrent branch: ")
		b.WriteString(br)
		b.WriteByte('\n')
	}
	return b.String()
}
