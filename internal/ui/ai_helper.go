package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lawnect/sparklegit/assistant/panel"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

type (
	aiChatEntry      = panel.Entry
	savedChatSession = panel.Session
	aiCmdHit         = panel.CmdHit
	aiNavChip        = panel.NavChip
	aiNavHit         = panel.NavHit
	aiBatchResult    = panel.BatchResult
	aiHelperState    = panel.State[aiStreamEventMsg]
)

var (
	formatAIElapsed             = panel.FormatElapsed
	formatAICompletedMeta       = panel.FormatCompletedMeta
	formatBatchContinuationNote = panel.BatchNote
	truncateUTF8Bytes           = panel.TruncateBytes
)

func newAIHelperState() aiHelperState {
	return panel.New[aiStreamEventMsg](newUnifiedTextInput())
}

// aiLook draws the shared panel the way the rest of SparkleGit looks.
func (m *App) aiLook() *panel.Look {
	l := &panel.Look{
		Colors: panel.Colors{
			Purple: ColorPurple, Blue: ColorBlue, Cyan: ColorCyan, Green: ColorGreen, Red: ColorRed,
			Text: ColorText, TextBright: ColorTextBright, TextMuted: ColorTextMuted, TextDim: ColorTextDim,
			SidebarBg: ColorSidebarBg, ButtonBg: ColorButtonBg, ButtonFg: ColorButtonFg, PanelHeaderBg: ColorPanelHeaderBg,
			Border: ColorBorder, BorderActive: ColorBorderActive, SelectionBg: ColorSelectionBg, SelectionFg: ColorSelectionFg,
			SelectionDim: ColorSelectionDim, DiffHunkBg: ColorDiffHunkBg, DiffAddBg: ColorDiffAddBg, BadgeRemoteBg: ColorBadgeRemoteBg,
		},
		Strings: panel.Strings{
			AssistantTitle: m.tr.AssistantTitle, NewChat: m.tr.NewChat, NoSavedChats: m.tr.NoSavedChats,
			AskRepo: m.tr.AskRepo, ChatPlaceholder: m.tr.ChatPlaceholder, AutoRun: m.tr.AutoRun,
		},
		Text:        m.aiHelperText,
		Transparent: TransparentMode,
		Focused:     m.focus == FocusAI,
		WordWrap:    m.wordWrap,
		ThemeName:   m.theme.Name,
		Lang:        m.lang,
		AutoRun:     m.cfg != nil && m.cfg.AIAutoMode,
		DataSig:     fmt.Sprintf("%d/%d/%d/%t", len(m.commits), len(m.issues), len(m.prs), m.transparent),
		Badge:       m.activeAIAgentBadge,
		Starters:    m.pickSmartAIPrompts,
		Chips:       m.aiChipPills,

		Surface: surfaceStyle, Pad: padSurface, PadStyled: padStyledRight, PadText: padRight,
		Center: centerStyledOnBg, Opaque: paintOpaqueBg, Solid: paintSolidBg, Join: joinPaneLines,
		Truncate: truncateText, Wrap: wrapPlainLines, Pill: renderToolbarPill, Scrollbar: renderScrollbarOn,
		Markdown: func(src string, width int) []string {
			var out []string
			for _, ml := range renderMarkdownLinesWithBg(src, width, m.wordWrap, nil, ColorSidebarBg) {
				out = append(out, ml.Text)
			}
			return out
		},
		RelTime: func(t time.Time) string { return formatCompactRelTime(t, m.lang) },
	}
	l.Spinner = m.spinner.View()
	return l
}

func (m *App) aiHelperText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "send":
			return "전송"
		case "thinking":
			return "생각하는 중..."
		case "running":
			return "명령 실행 중..."
		case "run_prefix":
			return "실행"
		case "cmd_ok":
			return "실행 완료 (출력 없음)"
		case "cmd_fail":
			return "실행 실패"
		case "reject":
			return "거부"
		case "approve":
			return "실행"
		case "reject_all":
			return "모두 거부"
		case "approve_all":
			return "모두 실행"
		case "cmd_done":
			return "실행됨"
		case "cmd_failed_short":
			return "실행 실패"
		case "cmd_rejected":
			return "거부됨"
		case "you":
			return "나"
		}
	case "ja":
		switch key {
		case "send":
			return "送信"
		case "thinking":
			return "考え中..."
		case "running":
			return "コマンド実行中..."
		case "run_prefix":
			return "実行"
		case "cmd_ok":
			return "実行完了 (出力なし)"
		case "cmd_fail":
			return "実行失敗"
		case "you":
			return "あなた"
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "send":
			return "发送"
		case "thinking":
			return "思考中..."
		case "running":
			return "正在执行命令..."
		case "run_prefix":
			return "执行"
		case "cmd_ok":
			return "执行完成（无输出）"
		case "cmd_fail":
			return "执行失败"
		case "you":
			return "我"
		}
	}
	switch key {
	case "send":
		return "Send"
	case "thinking":
		return "Thinking..."
	case "running":
		return "Running command..."
	case "run_prefix":
		return "Run"
	case "cmd_ok":
		return "Done (no output)"
	case "cmd_fail":
		return "Command failed"
	case "reject":
		return "Reject"
	case "approve":
		return "Run"
	case "reject_all":
		return "Reject All"
	case "approve_all":
		return "Run All"
	case "cmd_done":
		return "Done"
	case "cmd_failed_short":
		return "Failed"
	case "cmd_rejected":
		return "Rejected"
	case "you":
		return "You"
	default:
		return key
	}
}

func (m *App) openAIHelperPanel() tea.Cmd {
	if m.activeView == ViewLocalChanges || m.isAIDisabled() {
		m.aiPanelOpen = false
		return nil
	}
	m.aiPanelOpen = true
	m.focus = FocusAI
	m.sidebar.Filter.Blur()
	m.changesView.SubFocus = changesFocusFiles
	m.changesView.Subject.Blur()
	m.changesView.Body.Blur()
	m.aiChat.Input.Placeholder = m.tr.ChatPlaceholder
	m.aiChat.ContentDirty = true
	m.refreshOpenFilePreviewWrap()
	return m.aiChat.Input.Focus()
}

func (m *App) closeAIHelperPanel() {
	m.aiPanelOpen = false
	m.aiChat.Input.Blur()
	if m.focus == FocusAI {
		m.focus = FocusMain
	}
	m.refreshOpenFilePreviewWrap()
}

func (m *App) refreshOpenFilePreviewWrap() {
	if (m.sidebar.Mode == sidebarModeFiles || m.activeView == ViewFiles) && m.detail.DiffTitle != "" && m.detail.RawPreview != "" {
		w := m.currentDiffWidth()
		m.detail.DiffVP.SetContent(formatFilePreviewContentForFile(m.detail.DiffTitle, m.detail.RawPreview, m.tr.FileTruncated, m.detail.PreviewTruncated, w, m.wordWrap))
		m.detail.LastPreviewWidth = w
		m.detail.LastPreviewWrap = m.wordWrap
	}
}

func (m *App) toggleAIHelperPanel() tea.Cmd {
	if m.activeView == ViewLocalChanges || m.isAIDisabled() {
		if m.isAIDisabled() {
			m.closeAIHelperPanel()
		}
		return nil
	}
	if m.aiPanelOpen {
		m.closeAIHelperPanel()
		return nil
	}
	return m.openAIHelperPanel()
}

func (m *App) clearAIHelperChat() tea.Cmd {
	if m.aiChat.Cancel != nil {
		m.aiChat.Cancel()
		m.aiChat.Cancel = nil
	}
	m.saveCurrentAISession()
	cmd := m.persistAISessionsCmd()
	m.aiChat.Reset()
	m.aiChat.StreamCh = nil
	return cmd
}

func (m *App) stopAIHelper() tea.Cmd {
	if m.aiChat.Cancel != nil {
		m.aiChat.Cancel()
		m.aiChat.Cancel = nil
	}
	if !m.aiChat.Loading {
		return nil
	}
	m.aiChat.Gen++
	m.aiChat.ExplicitNewChat = false
	m.aiChat.Loading = false
	m.aiChat.StreamText = ""
	m.aiChat.StreamTool = ""
	m.aiChat.StreamCh = nil
	if !m.aiChat.RunningCmd {
		m.aiChat.BatchMsgIdx = -1
		m.aiChat.BatchQueue = nil
		m.aiChat.BatchResults = nil
	}
	m.aiChat.ContentDirty = true
	if m.isAIDrawerVisible() && m.focus == FocusAI && m.modal.Kind == ModalNone {
		return m.aiChat.Input.Focus()
	}
	return nil
}

func (m *App) saveCurrentAISession() {
	m.saveCurrentAISessionInto(&m.aiChat)
}

func (m *App) saveCurrentAISessionInto(st *aiHelperState) {
	if st != nil {
		st.Save(m.tr.AssistantTitle, truncateText)
	}
}

func (m *App) persistAISessionsCmd() tea.Cmd {
	return m.persistAISessionsForRepoCmd(&m.aiChat, m.activeRepoPath())
}

func (m *App) persistAISessionsForRepoCmd(st *aiHelperState, repoPath string) tea.Cmd {
	if m.cache == nil || st == nil || len(st.Sessions) == 0 {
		return nil
	}
	clean := ""
	if strings.TrimSpace(repoPath) != "" {
		clean = filepath.Clean(repoPath)
	}
	key := ""
	if clean != "" {
		key = m.repoCacheKeys[clean]
	}
	if key == "" && clean != "" && clean == filepath.Clean(m.activeRepoPath()) {
		key = m.activeRepoCacheKey()
	}
	if key == "" && clean != "" {
		key = repoCacheKey("", "", clean)
	}
	if key == "" {
		return nil
	}
	raw, err := json.Marshal(st.Sessions)
	if err != nil {
		return nil
	}
	return m.saveRepoCacheCmd(key, func(rc *config.RepoCache) {
		rc.AIChats = raw
	})
}

func (m *App) saveCurrentRepoAIState() {
	p := m.activeRepoPath()
	if p == "" {
		return
	}
	clean := filepath.Clean(p)
	if m.repoAIStates == nil {
		m.repoAIStates = make(map[string]*aiHelperState)
	}
	cp := m.aiChat
	cp.Input.Blur()
	m.repoAIStates[clean] = &cp
}

func (m *App) restoreRepoAIState(repoPath string) {
	clean := filepath.Clean(repoPath)
	if st, ok := m.repoAIStates[clean]; ok && st != nil {
		m.aiChat = *st
		m.aiChat.ContentDirty = true
		m.syncInputPlaceholders()
		if m.isAIDrawerVisible() && m.focus == FocusAI && m.modal.Kind == ModalNone && !m.aiChat.Loading && !m.aiChat.RunningCmd {
			m.aiChat.Input.Focus()
		}
		return
	}
	m.aiChat = newAIHelperState()
	m.syncInputPlaceholders()
	if m.cache != nil {
		key := m.repoCacheKeys[clean]
		if key == "" {
			key = repoCacheKey("", "", clean)
		}
		if key != "" {
			if rc, err := m.cache.LoadRepoCache(key); err == nil && rc != nil {
				m.applyAIChatHistoryCache(rc.AIChats)
			}
		}
	}
}

func (m *App) applyAIChatHistoryCache(raw json.RawMessage) {
	if m.aiChat.Restore(raw) {
		m.loadAISession(0)
	}
}

func (m *App) loadAISession(idx int) {
	m.aiChat.Load(idx, m.tr.AssistantTitle, truncateText)
	if m.aiChat.StreamCh != nil && !m.aiChat.Loading {
		m.aiChat.StreamCh = nil
	}
}

func formatModelBadgeName(model string) string {
	m := strings.TrimSpace(model)
	switch strings.ToLower(m) {
	case "haiku":
		return "Haiku"
	case "sonnet":
		return "Sonnet"
	case "opus":
		return "Opus"
	default:
		return m
	}
}

func (m *App) activeAIAgentBadge() string {
	agentID := ai.AgentAuto
	model := ""
	if m.cfg != nil {
		if a := strings.TrimSpace(m.cfg.AIAgent); a != "" {
			agentID = a
		}
		model = strings.TrimSpace(m.cfg.AIModel)
	}
	resolved := agentID
	if strings.EqualFold(agentID, ai.AgentAuto) {
		if m.aiChat.LastAgentSetting != agentID {
			m.aiChat.LastAgentSetting = agentID
			if id, err := ai.ResolveAgent(agentID); err == nil && id != "" {
				m.aiChat.ResolvedAgentID = id
			} else {
				m.aiChat.ResolvedAgentID = ""
			}
		}
		if m.aiChat.ResolvedAgentID != "" {
			resolved = m.aiChat.ResolvedAgentID
		}
	}
	name := ai.AgentDisplayName(resolved)
	if model != "" && !strings.EqualFold(model, ai.ModelDefault) {
		return fmt.Sprintf("%s (%s)", name, formatModelBadgeName(model))
	}
	return name
}

func (m *App) pickSmartAIPrompts() []string {
	var out []string
	seen := make(map[string]bool, 8)
	add := func(s string) {
		if s != "" && !seen[s] && len(out) < 4 {
			seen[s] = true
			out = append(out, s)
		}
	}

	// 1. Unmerged/conflict files
	for _, f := range m.statusFiles {
		ix, wk := f.IndexStatus, f.WorkStatus
		if ix == "U" || wk == "U" || (ix == "A" && wk == "A") || (ix == "D" && wk == "D") {
			add(m.tr.ResolveConflicts)
			break
		}
	}

	// 2. Current branch ahead/behind & non-main check
	ahead, behind := 0, 0
	curBranch := ""
	if m.repoInfo != nil {
		curBranch = m.repoInfo.CurrentBranch
	}
	for _, b := range m.branches {
		if b.IsHead {
			ahead = b.Ahead
			behind = b.Behind
			if curBranch == "" {
				curBranch = b.Name
			}
			break
		}
	}
	if behind > 0 {
		add(m.tr.PullAndResolve)
	}
	if curBranch != "" && curBranch != "main" && curBranch != "master" && curBranch != "HEAD" {
		add(m.tr.MergeIntoMain)
	}

	// 4. Recent commit has failed CI
	checkLim := min(len(m.commits), 10)
	for i := 0; i < checkLim; i++ {
		if cs, ok := m.commitChecks[m.commits[i].Hash]; ok && cs != nil && cs.State == "failure" {
			add(m.tr.InvestigateCI)
			break
		}
	}

	// 5. Uncommitted local changes
	if len(m.statusFiles) > 0 {
		add(m.tr.PlanCommit)
	}

	// 6. Has stashes
	if len(m.stashes) > 0 {
		add(m.tr.ReviewStashes)
	}

	// 7. Has unpushed commits
	if ahead > 0 {
		add(m.tr.ReviewUnpushed)
	}

	// 8. Fallback bank to always fill to 4 items
	fallbacks := []string{
		m.tr.PullAndResolve,
		m.tr.MergeIntoMain,
		m.tr.SummarizeRecent,
		m.tr.UndoLastCommit,
	}
	for _, fb := range fallbacks {
		add(fb)
	}
	return out
}

func (m *App) submitAIHelperPrompt() tea.Cmd {
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	prompt := strings.TrimSpace(m.aiChat.Input.Value())
	if prompt == "" {
		return nil
	}
	m.aiChat.Input.SetValue("")
	return m.submitAIHelperText(prompt)
}

func (m *App) submitAIHelperText(prompt string) tea.Cmd {
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil
	}
	m.aiChat.Input.Blur()
	m.aiChat.HistoryOpen = false
	m.aiChat.ExplicitNewChat = false
	m.aiChat.Entries = append(m.aiChat.Entries, aiChatEntry{
		Role:    "user",
		Content: prompt,
	})
	m.aiChat.SuggestedCmds = nil
	m.saveCurrentAISession()
	persistCmd := m.persistAISessionsCmd()
	repoPath := m.activeRepoPath()
	if repoPath != "" {
		repoPath = filepath.Clean(repoPath)
	}
	agentID := ai.AgentAuto
	if m.cfg != nil {
		if a := strings.TrimSpace(m.cfg.AIAgent); a != "" {
			agentID = a
		}
	}
	if strings.EqualFold(agentID, ai.AgentAuto) && m.aiChat.ResolvedAgentID != "" {
		agentID = m.aiChat.ResolvedAgentID
	}
	m.trackEvent("ai_chat", map[string]any{
		"agent": agentID,
	})
	waitCmd := m.startAIStreamForState(&m.aiChat, true, repoPath, nil)
	if persistCmd != nil {
		return tea.Batch(persistCmd, waitCmd)
	}
	return waitCmd
}

func buildAIChatHistory(entries []aiChatEntry) []ai.ChatMessage {
	history := make([]ai.ChatMessage, 0, len(entries))
	for _, e := range entries {
		switch e.Role {
		case "user", "assistant":
			history = append(history, ai.ChatMessage{Role: e.Role, Content: e.Content, ElapsedMs: e.ElapsedMs})
		case "command":
			history = append(history, ai.ChatMessage{
				Role:    "system",
				Content: fmt.Sprintf("Ran `%s`:\n%s", e.Command, e.Content),
			})
		}
	}
	return history
}

func formatCommandContinuationNote(status, cmdLine, body string) string {
	trimmed := strings.TrimSpace(body)
	if trimmed != "" {
		trimmed = truncateUTF8Bytes(trimmed, 1500)
	}
	switch status {
	case "success":
		return fmt.Sprintf("<command_result status=\"success\" command=%q>%s</command_result>\nThe user approved and executed this command. Briefly confirm or continue to the next step.", cmdLine, trimmed)
	case "error":
		return fmt.Sprintf("<command_result status=\"error\" command=%q>%s</command_result>\nThe command failed. Briefly explain why or propose a fix.", cmdLine, trimmed)
	default:
		return fmt.Sprintf("<command_result status=\"rejected\" command=%q />\nThe user declined to run this command. Acknowledge briefly or ask how they'd like to proceed.", cmdLine)
	}
}

func (m *App) startAIStreamForState(target *aiHelperState, isActive bool, repoPath string, extraMsg *ai.ChatMessage) tea.Cmd {
	if target == nil || target.Loading || target.RunningCmd {
		return nil
	}
	if repoPath != "" {
		repoPath = filepath.Clean(repoPath)
	}
	if isActive {
		target.Input.Blur()
		target.HistoryOpen = false
	}
	target.Loading = true
	target.StreamText = ""
	target.StreamTool = ""
	target.ContentDirty = true
	target.Gen++
	gen := target.Gen

	var branch, statusSummary, recentLog, uiContext string
	if isActive {
		if m.repoInfo != nil {
			branch = m.repoInfo.CurrentBranch
		}
		statusSummary = m.aiChatStatusSummary()
		recentLog = m.aiChatRecentLog()
		uiContext = m.buildAIHelperLiveContext()
	}

	agentSetting := ai.AgentAuto
	model := ai.ModelDefault
	if m.cfg != nil {
		if a := strings.TrimSpace(m.cfg.AIAgent); a != "" {
			agentSetting = a
		}
		if mod := strings.TrimSpace(m.cfg.AIModel); mod != "" {
			model = mod
		}
	}
	lang := m.lang
	autoMode := m.cfg != nil && m.cfg.AIAutoMode

	history := buildAIChatHistory(target.Entries)
	if extraMsg != nil {
		history = append(history, *extraMsg)
	}

	if target.Cancel != nil {
		target.Cancel()
		target.Cancel = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	target.Cancel = cancel
	cliSessionID := target.CLISessionID
	ch := make(chan aiStreamEventMsg, 64)
	target.StreamCh = ch

	go func() {
		started := time.Now()
		defer cancel()
		defer close(ch)
		reply, err := ai.SendChatStream(ctx, agentSetting, model, ai.ChatContext{
			AgentSetting:  agentSetting,
			Model:         model,
			RepoPath:      repoPath,
			Branch:        branch,
			StatusSummary: statusSummary,
			RecentLog:     recentLog,
			UIContext:     uiContext,
			Lang:          lang,
			SessionID:     cliSessionID,
			AutoMode:      autoMode,
		}, history, func(ev ai.ChatStreamEvent) {
			if ev.Done {
				return
			}
			select {
			case ch <- aiStreamEventMsg{repoPath: repoPath, gen: gen, ev: ev}:
			default:
			}
		})
		finalMsg := aiStreamEventMsg{
			repoPath: repoPath,
			gen:      gen,
			ev: ai.ChatStreamEvent{
				SessionID: reply.SessionID,
				Done:      true,
				Err:       err,
			},
			reply:   reply,
			elapsed: time.Since(started),
			err:     err,
		}
		select {
		case ch <- finalMsg:
		case <-time.After(2 * time.Second):
		}
	}()

	return waitAIStreamCmd(ch)
}

func (m *App) finalizeAIChatReply(target *aiHelperState, isActive bool, cleanRepoPath string, reply ai.ChatReply, elapsedMs int64, err error) tea.Cmd {
	if target == nil {
		return nil
	}
	target.Cancel = nil
	target.StreamCh = nil
	target.StreamText = ""
	target.StreamTool = ""
	target.Loading = false
	target.ContentDirty = true
	if err != nil {
		target.Entries = append(target.Entries, aiChatEntry{
			Role:    "error",
			Content: err.Error(),
		})
		if isActive && m.isAIDrawerVisible() && m.focus == FocusAI && m.modal.Kind == ModalNone {
			return m.aiChat.Input.Focus()
		}
		return nil
	}
	if reply.SessionID != "" {
		target.CLISessionID = reply.SessionID
	}
	target.SuggestedCmds = reply.SuggestedCmds
	target.Entries = append(target.Entries, aiChatEntry{
		Role:          "assistant",
		Content:       reply.Text,
		SuggestedCmds: reply.SuggestedCmds,
		ElapsedMs:     elapsedMs,
		CompletedAt:   time.Now(),
	})
	m.saveCurrentAISessionInto(target)
	var cmds []tea.Cmd
	if pCmd := m.persistAISessionsForRepoCmd(target, cleanRepoPath); pCmd != nil {
		cmds = append(cmds, pCmd)
	}
	if isActive {
		if rCmd := m.loadRepoCmd(); rCmd != nil {
			cmds = append(cmds, rCmd)
		}
		if m.isAIDrawerVisible() && m.focus == FocusAI && m.modal.Kind == ModalNone {
			cmds = append(cmds, m.aiChat.Input.Focus())
		}
	}
	return tea.Batch(cmds...)
}

func (m *App) runAISuggestedCommand(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.aiChat.SuggestedCmds) {
		return nil
	}
	return m.runAICommandLine(m.aiChat.SuggestedCmds[idx])
}

func (m *App) runAICommandLine(cmdLine string) tea.Cmd {
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	cmdLine = strings.TrimSpace(cmdLine)
	if cmdLine == "" {
		return nil
	}
	if !ai.IsReadOnlyGitCommand(cmdLine) {
		title := "Run Git Command"
		msg := "Execute this command?\n\n" + cmdLine
		if m.lang == "ko" {
			title = "Git 명령 실행 확인"
			msg = "다음 명령을 실행할까요?\n\n" + cmdLine
		}
		m.openConfirm(title, msg, true, "run_ai_git_cmd", cmdLine, "", false, 0)
		return nil
	}
	return m.executeAICommandLine(cmdLine)
}

func (m *App) executeAICommandLine(cmdLine string) tea.Cmd {
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	cmdLine = strings.TrimSpace(cmdLine)
	if cmdLine == "" {
		return nil
	}
	m.aiChat.Input.Blur()
	m.aiChat.RunningCmd = true
	m.aiChat.ContentDirty = true
	m.aiChat.Gen++
	gen := m.aiChat.Gen
	repoPath := m.activeRepoPath()
	if repoPath != "" {
		repoPath = filepath.Clean(repoPath)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := ai.RunSuggestedGitCommand(ctx, repoPath, cmdLine)
		return aiChatCmdDoneMsg{
			repoPath: repoPath,
			gen:      gen,
			msgIdx:   -1,
			cmdIdx:   -1,
			command:  cmdLine,
			output:   out,
			err:      err,
		}
	}
}

func (m *App) approveAICommandCard(msgIdx, cmdIdx int) tea.Cmd {
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	if msgIdx < 0 || msgIdx >= len(m.aiChat.Entries) {
		return nil
	}
	entry := &m.aiChat.Entries[msgIdx]
	if cmdIdx < 0 || cmdIdx >= len(entry.SuggestedCmds) {
		return nil
	}
	cmdLine := strings.TrimSpace(entry.SuggestedCmds[cmdIdx])
	if cmdLine == "" {
		return nil
	}
	key := strconv.Itoa(cmdIdx)
	if entry.CmdStates == nil {
		entry.CmdStates = make(map[string]string)
	}
	if cur := entry.CmdStates[key]; cur == "running" || cur == "done" || cur == "rejected" {
		return nil
	}
	m.aiChat.BatchMsgIdx = msgIdx
	m.aiChat.BatchQueue = nil
	m.aiChat.BatchResults = nil
	repoPath := m.activeRepoPath()
	return m.startBatchCommandOn(&m.aiChat, true, repoPath, msgIdx, cmdIdx)
}

func (m *App) approveAllAICommandCards(msgIdx int) tea.Cmd {
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	if msgIdx < 0 || msgIdx >= len(m.aiChat.Entries) {
		return nil
	}
	pending := m.aiChat.Pending(msgIdx)
	if len(pending) == 0 {
		return nil
	}
	m.aiChat.BatchMsgIdx = msgIdx
	m.aiChat.BatchQueue = append([]int(nil), pending[1:]...)
	m.aiChat.BatchResults = nil
	repoPath := m.activeRepoPath()
	return m.startBatchCommandOn(&m.aiChat, true, repoPath, msgIdx, pending[0])
}

func (m *App) startBatchCommandOn(target *aiHelperState, isActive bool, repoPath string, msgIdx, cmdIdx int) tea.Cmd {
	if target == nil || msgIdx < 0 || msgIdx >= len(target.Entries) {
		return nil
	}
	entry := &target.Entries[msgIdx]
	if cmdIdx < 0 || cmdIdx >= len(entry.SuggestedCmds) {
		return nil
	}
	cmdLine := strings.TrimSpace(entry.SuggestedCmds[cmdIdx])
	if cmdLine == "" {
		return nil
	}
	key := strconv.Itoa(cmdIdx)
	if entry.CmdStates == nil {
		entry.CmdStates = make(map[string]string)
	}
	entry.CmdStates[key] = "running"
	if entry.CmdErrors != nil {
		delete(entry.CmdErrors, key)
	}
	if isActive {
		target.Input.Blur()
		target.VPCmdHits = target.VPCmdHits[:0]
	}
	target.RunningCmd = true
	target.ContentDirty = true
	target.Gen++
	gen := target.Gen
	m.saveCurrentAISessionInto(target)
	if repoPath != "" {
		repoPath = filepath.Clean(repoPath)
	}
	persistCmd := m.persistAISessionsForRepoCmd(target, repoPath)
	runCmd := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := ai.RunSuggestedGitCommand(ctx, repoPath, cmdLine)
		return aiChatCmdDoneMsg{
			repoPath: repoPath,
			gen:      gen,
			msgIdx:   msgIdx,
			cmdIdx:   cmdIdx,
			command:  cmdLine,
			output:   out,
			err:      err,
		}
	}
	if persistCmd != nil {
		return tea.Batch(persistCmd, runCmd)
	}
	return runCmd
}

func (m *App) rejectAllAICommandCards(msgIdx int) tea.Cmd {
	if msgIdx < 0 || msgIdx >= len(m.aiChat.Entries) {
		return nil
	}
	rejectedCmds := m.aiChat.Reject(msgIdx)
	if len(rejectedCmds) == 0 {
		return nil
	}
	m.aiChat.ContentDirty = true
	m.saveCurrentAISession()
	var cmds []tea.Cmd
	if pCmd := m.persistAISessionsCmd(); pCmd != nil {
		cmds = append(cmds, pCmd)
	}
	if !m.aiChat.Loading && !m.aiChat.RunningCmd && !m.isAIDisabled() {
		note := formatBatchContinuationNote("rejected", nil, rejectedCmds)
		repoPath := m.activeRepoPath()
		if contCmd := m.startAIStreamForState(&m.aiChat, true, repoPath, &ai.ChatMessage{Role: "user", Content: note}); contCmd != nil {
			cmds = append(cmds, contCmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *App) rejectAICommandCard(msgIdx, cmdIdx int) tea.Cmd {
	if msgIdx < 0 || msgIdx >= len(m.aiChat.Entries) {
		return nil
	}
	entry := &m.aiChat.Entries[msgIdx]
	if cmdIdx < 0 || cmdIdx >= len(entry.SuggestedCmds) {
		return nil
	}
	key := strconv.Itoa(cmdIdx)
	if entry.CmdStates == nil {
		entry.CmdStates = make(map[string]string)
	}
	if cur := entry.CmdStates[key]; cur == "running" || cur == "done" || cur == "rejected" {
		return nil
	}
	entry.CmdStates[key] = "rejected"
	m.aiChat.ContentDirty = true
	m.saveCurrentAISession()
	var cmds []tea.Cmd
	if pCmd := m.persistAISessionsCmd(); pCmd != nil {
		cmds = append(cmds, pCmd)
	}
	if !m.aiChat.Loading && !m.aiChat.RunningCmd && !m.isAIDisabled() {
		cmdLine := strings.TrimSpace(entry.SuggestedCmds[cmdIdx])
		if cmdLine != "" {
			note := formatCommandContinuationNote("rejected", cmdLine, "")
			repoPath := m.activeRepoPath()
			if contCmd := m.startAIStreamForState(&m.aiChat, true, repoPath, &ai.ChatMessage{Role: "user", Content: note}); contCmd != nil {
				cmds = append(cmds, contCmd)
			}
		}
	}
	return tea.Batch(cmds...)
}

func (m *App) aiChatStatusSummary() string {
	if len(m.statusFiles) == 0 {
		return "clean working tree"
	}
	var b strings.Builder
	limit := min(len(m.statusFiles), 30)
	for i := 0; i < limit; i++ {
		f := m.statusFiles[i]
		code := strings.TrimSpace(f.WorkStatus)
		if f.Staged {
			code = "S:" + strings.TrimSpace(f.IndexStatus)
		} else if f.Untracked {
			code = "?"
		}
		if code == "" {
			code = "M"
		}
		fmt.Fprintf(&b, "%s %s\n", code, f.Path)
	}
	if len(m.statusFiles) > limit {
		fmt.Fprintf(&b, "... +%d more files\n", len(m.statusFiles)-limit)
	}
	return b.String()
}

func (m *App) aiChatRecentLog() string {
	if len(m.commits) == 0 {
		return ""
	}
	var b strings.Builder
	limit := min(len(m.commits), 10)
	for i := 0; i < limit; i++ {
		cm := m.commits[i]
		sh := cm.ShortHash
		if sh == "" && len(cm.Hash) > 7 {
			sh = cm.Hash[:7]
		}
		fmt.Fprintf(&b, "%s %s\n", sh, cm.Subject)
	}
	return b.String()
}

func (m *App) buildAIHelperLiveContext() string {
	var b strings.Builder

	activePath := m.activeRepoPath()
	sidebarMode := "git"
	if m.sidebar.Mode == sidebarModeFiles {
		sidebarMode = "files"
	}
	if m.singleRepoMode && m.singleRepoPath != "" {
		fmt.Fprintf(&b, "open_tabs: *%s (%s)\n", filepath.Base(m.singleRepoPath), m.singleRepoPath)
	} else if m.cfg != nil && len(m.cfg.OpenRepos) > 0 {
		tabs := make([]string, 0, len(m.cfg.OpenRepos))
		for i, p := range m.cfg.OpenRepos {
			name := filepath.Base(p)
			if i == m.cfg.ActiveRepo || (activePath != "" && filepath.Clean(p) == filepath.Clean(activePath)) {
				tabs = append(tabs, fmt.Sprintf("*%s (%s)", name, p))
			} else {
				tabs = append(tabs, fmt.Sprintf("%s (%s)", name, p))
			}
		}
		fmt.Fprintf(&b, "open_tabs: %s\n", strings.Join(tabs, ", "))
	}
	if activePath != "" {
		fmt.Fprintf(&b, "Active repo: %s\n", activePath)
	}
	fmt.Fprintf(&b, "sidebar_mode: %s\n", sidebarMode)
	if m.repoInfo != nil {
		branchLine := "Branch: " + m.repoInfo.CurrentBranch
		for _, br := range m.branches {
			if br.IsHead && (br.Ahead > 0 || br.Behind > 0) {
				branchLine += fmt.Sprintf(" (ahead %d, behind %d)", br.Ahead, br.Behind)
				break
			}
		}
		switch m.repoVis {
		case visPublic:
			branchLine += " [public]"
		case visPrivate:
			branchLine += " [private]"
		case visLocal:
			branchLine += " [local]"
		case visRemote:
			branchLine += " [remote]"
		}
		b.WriteString(branchLine + "\n")
	}

	unstagedCount, stagedCount := 0, 0
	for _, f := range m.statusFiles {
		if f.Staged {
			stagedCount++
		} else {
			unstagedCount++
		}
	}
	fmt.Fprintf(&b, "Local status: %d unstaged, %d staged\n", unstagedCount, stagedCount)

	wrapSparkleContext := func(raw string) string {
		inner := truncateUTF8Bytes(strings.TrimSpace(raw), 2400)
		return "<sparklegit_context>\n" + inner + "\n</sparklegit_context>"
	}

	if m.sidebar.Mode == sidebarModeFiles || m.activeView == ViewFiles {
		b.WriteString("Active view: Files Explorer\n")
		if m.detail.DiffTitle != "" {
			fmt.Fprintf(&b, "Previewing file: %s\n", m.detail.DiffTitle)
		}
		if e := m.selectedFileEntry(); e != nil && e.RelPath != m.detail.DiffTitle {
			kind := "file"
			if e.IsDir {
				kind = "dir"
			}
			fmt.Fprintf(&b, "Selected %s: %s\n", kind, e.RelPath)
		}
		if prev := strings.TrimSpace(m.detail.RawPreview); prev != "" && !strings.ContainsRune(prev, 0) && utf8.ValidString(prev) {
			b.WriteString("Open file excerpt:\n" + truncateUTF8Bytes(prev, 1000) + "\n")
		}
		return wrapSparkleContext(b.String())
	}

	switch m.activeView {
	case ViewCommits:
		tabName := "Commit"
		switch m.detail.ActiveTab {
		case DetailTabChangedFiles:
			tabName = "Changed Files"
		case DetailTabFileTree:
			tabName = "File Tree"
		}
		fmt.Fprintf(&b, "Active view: All Commits (detail tab: %s)\n", tabName)
		if cm := m.selectedCommit(); cm != nil {
			sh := cm.ShortHash
			if sh == "" && len(cm.Hash) > 7 {
				sh = cm.Hash[:7]
			}
			fmt.Fprintf(&b, "Selected commit: %s | %s | by %s\n", sh, cm.Subject, cm.Author)
			if len(cm.Refs) > 0 {
				refs := make([]string, 0, len(cm.Refs))
				for _, r := range cm.Refs {
					refs = append(refs, r.Type+":"+r.Name)
				}
				fmt.Fprintf(&b, "Refs: %s\n", strings.Join(refs, ", "))
			}
			if cs := m.commitChecks[cm.Hash]; cs != nil && cs.State != "" && cs.State != "none" {
				fmt.Fprintf(&b, "CI checks: %s (%d/%d passed)\n", cs.State, cs.Success, cs.Total)
			}
			if len(m.commitFiles) > 0 {
				paths := make([]string, 0, min(len(m.commitFiles), 12))
				for i := 0; i < len(m.commitFiles) && i < 12; i++ {
					paths = append(paths, m.commitFiles[i].Status+":"+m.commitFiles[i].Path)
				}
				more := ""
				if len(m.commitFiles) > 12 {
					more = fmt.Sprintf(" (+%d more)", len(m.commitFiles)-12)
				}
				fmt.Fprintf(&b, "Commit files: %s%s\n", strings.Join(paths, ", "), more)
			}
		}

		_, _, middleH, topH, _ := m.layout()
		paneH := middleH
		if !m.detailHidden && m.isHorizontalLayout() {
			paneH = topH
		}
		m.rebuildCommitVisualRows()
		if len(m.commitsView.VisualRows) > 0 && paneH > 0 {
			start := clamp(m.commitsView.Offset, 0, len(m.commitsView.VisualRows)-1)
			end := min(len(m.commitsView.VisualRows), start+paneH)
			seenIdx := make(map[int]bool, 12)
			var visLines []string
			for vi := start; vi < end && len(visLines) < 12; vi++ {
				ci := m.commitsView.VisualRows[vi].CommitIdx
				if ci < 0 || ci >= len(m.commits) || seenIdx[ci] {
					continue
				}
				seenIdx[ci] = true
				c := m.commits[ci]
				sh := c.ShortHash
				if sh == "" && len(c.Hash) > 7 {
					sh = c.Hash[:7]
				}
				visLines = append(visLines, sh+" "+truncateText(c.Subject, 64))
			}
			if len(visLines) > 0 {
				b.WriteString("Visible commits in viewport:\n")
				for _, vl := range visLines {
					b.WriteString("  " + vl + "\n")
				}
			}
		}

	case ViewLocalChanges:
		tabName := "Unstaged"
		if m.changesView.ActiveTab == 1 {
			tabName = "Staged"
		}
		fmt.Fprintf(&b, "Active view: Local Changes (tab: %s)\n", tabName)
		var unstaged, staged []string
		for _, f := range m.statusFiles {
			if f.Staged {
				if len(staged) < 12 {
					staged = append(staged, f.Path)
				}
			} else if len(unstaged) < 12 {
				unstaged = append(unstaged, f.Path)
			}
		}
		if len(unstaged) > 0 {
			fmt.Fprintf(&b, "Unstaged files: %s\n", strings.Join(unstaged, ", "))
		}
		if len(staged) > 0 {
			fmt.Fprintf(&b, "Staged files: %s\n", strings.Join(staged, ", "))
		}
		if row := m.selectedChangeRow(); row != nil && !row.IsDir {
			fmt.Fprintf(&b, "Selected file: %s (staged=%v)\n", row.File.Path, row.Staged)
		}
		if d := strings.TrimSpace(m.detail.RawDiff); d != "" {
			b.WriteString("Working diff excerpt:\n" + truncateUTF8Bytes(d, 500) + "\n")
		}
		subj := strings.TrimSpace(m.changesView.Subject.Value())
		body := strings.TrimSpace(m.changesView.Body.Value())
		if subj != "" || body != "" || m.changesView.Amend {
			fmt.Fprintf(&b, "Commit draft (amend=%v): %s", m.changesView.Amend, subj)
			if body != "" {
				b.WriteString(" / " + truncateText(strings.ReplaceAll(body, "\n", " "), 120))
			}
			b.WriteByte('\n')
		}

	case ViewIssues:
		fmt.Fprintf(&b, "Active view: Issues (state=%s", m.issuesView.State)
		if m.issueLabelFilter != "" {
			fmt.Fprintf(&b, ", label=%s", m.issueLabelFilter)
		}
		b.WriteString(")\n")
		if iss := m.selectedIssue(); iss != nil {
			fmt.Fprintf(&b, "Selected issue: #%d [%s] %s (by @%s)\n", iss.Number, iss.State, iss.Title, iss.Author)
			if len(iss.Labels) > 0 {
				fmt.Fprintf(&b, "Labels: %s\n", strings.Join(iss.Labels, ", "))
			}
			if body := strings.TrimSpace(iss.Body); body != "" {
				b.WriteString("Body excerpt:\n" + truncateUTF8Bytes(body, 320) + "\n")
			}
		}
		_, _, middleH, topH, _ := m.layout()
		paneH := middleH
		if !m.detailHidden && m.isHorizontalLayout() {
			paneH = topH
		}
		listH := max(1, paneH-2)
		filtered := m.filteredIssues()
		if len(filtered) > 0 {
			start := clamp(m.issuesView.Offset, 0, len(filtered)-1)
			end := min(len(filtered), start+listH)
			firstNum := filtered[start].Number
			lastNum := filtered[end-1].Number
			fmt.Fprintf(&b, "Visible issues in viewport (#%d..#%d, rows %d-%d of %d):\n", firstNum, lastNum, start+1, end, len(filtered))
			limit := min(end, start+15)
			for i := start; i < limit; i++ {
				it := filtered[i]
				fmt.Fprintf(&b, "  #%d [%s] %s\n", it.Number, it.State, truncateText(it.Title, 64))
			}
			if end > limit {
				fmt.Fprintf(&b, "  ... (+%d more visible down to #%d)\n", end-limit, lastNum)
			}
		}

	case ViewPullRequests:
		fmt.Fprintf(&b, "Active view: Pull Requests (state=%s", m.prsView.State)
		if m.prLabelFilter != "" {
			fmt.Fprintf(&b, ", label=%s", m.prLabelFilter)
		}
		b.WriteString(")\n")
		if pr := m.selectedPR(); pr != nil {
			fmt.Fprintf(&b, "Selected PR: #%d [%s] %s (%s -> %s, by @%s)\n", pr.Number, pr.State, pr.Title, pr.HeadRef, pr.BaseRef, pr.Author)
			if len(pr.Labels) > 0 {
				fmt.Fprintf(&b, "Labels: %s\n", strings.Join(pr.Labels, ", "))
			}
			if body := strings.TrimSpace(pr.Body); body != "" {
				b.WriteString("Body excerpt:\n" + truncateUTF8Bytes(body, 320) + "\n")
			}
		}
		_, _, middleH, topH, _ := m.layout()
		paneH := middleH
		if !m.detailHidden && m.isHorizontalLayout() {
			paneH = topH
		}
		listH := max(1, paneH-2)
		filtered := m.filteredPRs()
		if len(filtered) > 0 {
			start := clamp(m.prsView.Offset, 0, len(filtered)-1)
			end := min(len(filtered), start+listH)
			firstNum := filtered[start].Number
			lastNum := filtered[end-1].Number
			fmt.Fprintf(&b, "Visible PRs in viewport (#%d..#%d, rows %d-%d of %d):\n", firstNum, lastNum, start+1, end, len(filtered))
			limit := min(end, start+15)
			for i := start; i < limit; i++ {
				it := filtered[i]
				fmt.Fprintf(&b, "  #%d [%s] %s\n", it.Number, it.State, truncateText(it.Title, 64))
			}
			if end > limit {
				fmt.Fprintf(&b, "  ... (+%d more visible down to #%d)\n", end-limit, lastNum)
			}
		}
	}

	return wrapSparkleContext(b.String())
}

func (m *App) renderAIHistoryDropdownOverlay(bgView string) string {
	box, visRows := panel.HistoryBox(&m.aiChat.Core, m.aiLook())
	boxW := lipgloss.Width(box)
	targetX := max(m.aiChat.ScreenX, m.aiChat.ScreenX+m.aiChat.PaneW-1-boxW)
	targetY := m.aiChat.ScreenY + 1
	out, x1, y1, x2, y2 := overlayAt(bgView, box, targetX, targetY, m.width, m.height)
	m.aiChat.HistBoxX1 = x1
	m.aiChat.HistBoxY1 = y1
	m.aiChat.HistBoxX2 = x2
	m.aiChat.HistBoxY2 = y2
	m.aiChat.HistListY = y1 + 1
	m.aiChat.HistListH = visRows
	m.aiChat.HistSBX = x2 - 3 // 1 border + 1 right padding + 1 scrollbar col
	return out
}

func (m *App) aiDrawerRect() (x, y, boxW, boxH int) {
	sidebarW, mainW, middleH, _, _ := m.layout()
	topY := m.contentTopY()
	rightStartX := 1
	if m.sidebarVisible && sidebarW > 0 {
		rightStartX = 1 + sidebarW + 1
	}
	if mainW < 96 {
		boxW = max(20, mainW)
		boxH = max(8, (middleH*52)/100)
		if boxH > middleH {
			boxH = middleH
		}
		x = rightStartX
		y = topY + (middleH - boxH)
		return x, y, boxW, boxH
	}
	boxH = max(8, middleH)
	y = topY
	if !m.detailHidden && !m.isHorizontalLayout() {
		switch m.activeView {
		case ViewCommits:
			leftW, rightW := m.commitsSplitWidths(mainW)
			return rightStartX + leftW + 1, y, max(20, rightW), boxH
		case ViewIssues, ViewPullRequests:
			leftW, rightW := m.ghSplitWidths(mainW)
			return rightStartX + leftW + 1, y, max(20, rightW), boxH
		}
	}
	boxW = clamp((mainW*45)/100, 42, 74)
	if boxW > mainW {
		boxW = max(20, mainW)
	}
	x = max(1, m.width-1-boxW)
	return x, y, boxW, boxH
}

func (m *App) renderAIDrawerOverlay(bgView string) string {
	boxX, boxY, boxW, boxH := m.aiDrawerRect()
	innerW := max(16, boxW-2)
	innerH := max(6, boxH-2)
	inner := m.renderAIHelperPanel(innerW, innerH)
	borderFg := ColorBorder
	if m.focus == FocusAI {
		borderFg = ColorBorderActive
	}
	boxSt := lipgloss.NewStyle().
		Foreground(ColorText).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderFg).
		Width(innerW)
	if !TransparentMode {
		boxSt = boxSt.Background(ColorSidebarBg).BorderBackground(ColorSidebarBg)
	}
	box := boxSt.Render(inner)
	out, x1, y1, x2, y2 := overlayAt(bgView, box, boxX, boxY, m.width, m.height)
	m.aiChat.BoxX1 = x1
	m.aiChat.BoxY1 = y1
	m.aiChat.BoxX2 = x2
	m.aiChat.BoxY2 = y2
	m.aiChat.ScreenX = x1 + 1
	m.aiChat.ScreenY = y1 + 1
	if m.aiChat.HistoryOpen {
		out = m.renderAIHistoryDropdownOverlay(out)
	}
	return out
}

func (m *App) renderAIHelperPanel(width, height int) string {
	return panel.Render(&m.aiChat.Core, m.aiLook(), width, height)
}

// aiChipPills are the jumps offered under a reply.
func (m *App) aiChipPills(content string, vpContentW int) []panel.Chip {
	var out []panel.Chip
	for _, chip := range extractAINavChips(content, m.activeRepoPath(), m.commits, m.issues, m.prs) {
		var pill string
		switch chip.Kind {
		case "commit":
			pill = lipgloss.NewStyle().
				Background(ColorDiffHunkBg).
				Foreground(ColorBlue).
				Bold(true).
				Render(" ↗ " + chip.Short + " ")
		case "pr":
			pill = lipgloss.NewStyle().
				Background(ColorBadgeRemoteBg).
				Foreground(ColorPurple).
				Bold(true).
				Render(fmt.Sprintf(" ↗ #%d ", chip.Number))
		case "file":
			pill = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorCyan).
				Bold(true).
				Render(" \ue5ff " + truncateText(chip.RelPath, max(10, vpContentW-8)) + " ")
		default:
			pill = lipgloss.NewStyle().
				Background(ColorDiffAddBg).
				Foreground(ColorGreen).
				Bold(true).
				Render(fmt.Sprintf(" ↗ #%d ", chip.Number))
		}
		out = append(out, panel.Chip{Pill: pill, Hit: aiNavHit{Kind: chip.Kind, Hash: chip.Hash, RelPath: chip.RelPath, Number: chip.Number}})
	}
	return out
}

func extractAINavChips(text string, repoPath string, commits []git.Commit, issues []github.Issue, prs []github.PullRequest) []aiNavChip {
	cleanRoot := ""
	if strings.TrimSpace(repoPath) != "" {
		cleanRoot = filepath.Clean(repoPath)
	}
	if text == "" || (cleanRoot == "" && len(commits) == 0 && len(issues) == 0 && len(prs) == 0) {
		return nil
	}
	prSet := make(map[int]struct{}, len(prs))
	for _, pr := range prs {
		prSet[pr.Number] = struct{}{}
	}
	issueSet := make(map[int]struct{}, len(issues))
	for _, iss := range issues {
		issueSet[iss.Number] = struct{}{}
	}

	isAlnumUnder := func(b byte) bool {
		return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
	}
	isHex := func(b byte) bool {
		return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f')
	}

	seen := make(map[string]struct{}, 6)
	chips := make([]aiNavChip, 0, 6)
	n := len(text)
	for i := 0; i < n && len(chips) < 6; i++ {
		if text[i] == '#' {
			if i > 0 && isAlnumUnder(text[i-1]) {
				continue
			}
			j := i + 1
			for j < n && text[j] >= '0' && text[j] <= '9' {
				j++
			}
			if j == i+1 || (j < n && isAlnumUnder(text[j])) {
				continue
			}
			num, err := strconv.Atoi(text[i+1 : j])
			if err != nil || num <= 0 {
				i = j - 1
				continue
			}
			var kind string
			if _, ok := prSet[num]; ok {
				kind = "pr"
			} else if _, ok := issueSet[num]; ok {
				kind = "issue"
			}
			if kind != "" {
				key := fmt.Sprintf("%s:%d", kind, num)
				if _, dup := seen[key]; !dup {
					seen[key] = struct{}{}
					chips = append(chips, aiNavChip{Kind: kind, Number: num})
				}
			}
			i = j - 1
			continue
		}
		if isHex(text[i]) {
			if i > 0 && isAlnumUnder(text[i-1]) {
				continue
			}
			j := i
			for j < n && isHex(text[j]) {
				j++
			}
			tokLen := j - i
			if tokLen >= 7 && tokLen <= 40 && (j == n || !isAlnumUnder(text[j])) {
				tok := text[i:j]
				for _, cm := range commits {
					if strings.HasPrefix(cm.Hash, tok) {
						sh := cm.ShortHash
						if sh == "" && len(cm.Hash) > 7 {
							sh = cm.Hash[:7]
						}
						key := "commit:" + cm.Hash
						if _, dup := seen[key]; !dup {
							seen[key] = struct{}{}
							chips = append(chips, aiNavChip{
								Kind:  "commit",
								Hash:  cm.Hash,
								Short: sh,
							})
						}
						break
					}
				}
			}
			i = j - 1
		}
	}

	if cleanRoot != "" && len(chips) < 6 {
		tryAddFile := func(rawTok string) {
			if len(chips) >= 6 {
				return
			}
			tok := strings.TrimSpace(rawTok)
			tok = strings.Trim(tok, "`\"'()[]{}<>.,;!?")
			if tok == "" || strings.Contains(tok, "://") || strings.ContainsRune(tok, 0) {
				return
			}
			// Strip optional :line or :line:col suffix.
			targetLine := 0
			if idx := strings.LastIndexByte(tok, ':'); idx > 0 {
				suffix := tok[idx+1:]
				if ln, err := strconv.Atoi(suffix); err == nil && ln > 0 {
					targetLine = ln
					tok = tok[:idx]
					if idx2 := strings.LastIndexByte(tok, ':'); idx2 > 0 {
						if ln2, err2 := strconv.Atoi(tok[idx2+1:]); err2 == nil && ln2 > 0 {
							targetLine = ln2
							tok = tok[:idx2]
						}
					}
				}
			}
			tok = strings.TrimPrefix(tok, "./")
			if tok == "" || strings.HasPrefix(tok, "/") || strings.HasPrefix(tok, "~") || strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "#") {
				return
			}
			if !strings.Contains(tok, "/") && !strings.Contains(tok, ".") {
				return
			}
			cleanRel := filepath.Clean(filepath.FromSlash(tok))
			if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) || filepath.IsAbs(cleanRel) {
				return
			}
			abs := filepath.Join(cleanRoot, cleanRel)
			relCheck, err := filepath.Rel(cleanRoot, abs)
			if err != nil || relCheck == "." || strings.HasPrefix(relCheck, "..") {
				return
			}
			info, err := os.Stat(abs)
			if err != nil || !info.Mode().IsRegular() {
				return
			}
			relSlash := filepath.ToSlash(relCheck)
			key := "file:" + relSlash
			if _, dup := seen[key]; dup {
				return
			}
			seen[key] = struct{}{}
			chips = append(chips, aiNavChip{
				Kind:    "file",
				RelPath: relSlash,
				Short:   relSlash,
				Number:  targetLine,
			})
		}

		// First prefer inline backticked paths, then scan whitespace tokens in plain text.
		for i := 0; i < len(text) && len(chips) < 6; i++ {
			if text[i] == '`' {
				end := strings.IndexByte(text[i+1:], '`')
				if end > 0 {
					span := text[i+1 : i+1+end]
					if !strings.ContainsAny(span, " \t\n\r") {
						tryAddFile(span)
					}
					i = i + 1 + end
				}
			}
		}
		for _, f := range strings.Fields(text) {
			if len(chips) >= 6 {
				break
			}
			if strings.Contains(f, "`") {
				continue
			}
			tryAddFile(f)
		}
	}
	return chips
}
