package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

type aiChatEntry struct {
	Role          string            `json:"role"` // "user", "assistant", "command", "error"
	Content       string            `json:"content"`
	Command       string            `json:"command,omitempty"`
	SuggestedCmds []string          `json:"suggested_cmds,omitempty"`
	CmdStates     map[string]string `json:"cmd_states,omitempty"`
	CmdErrors     map[string]string `json:"cmd_errors,omitempty"`
	ElapsedMs     int64             `json:"elapsed_ms,omitempty"`
	CompletedAt   time.Time         `json:"completed_at,omitempty"`
}

type savedChatSession struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	UpdatedAt    time.Time     `json:"updated_at"`
	CLISessionID string        `json:"cli_session_id,omitempty"`
	Entries      []aiChatEntry `json:"entries"`
}

type aiCmdHit struct {
	Line    int
	X1      int
	X2      int
	MsgIdx  int
	CmdIdx  int
	Action  string // "approve", "reject", "starter"
	Command string
}

type aiNavChip struct {
	Kind    string // "commit", "issue", "pr", "file"
	Hash    string
	Short   string
	RelPath string
	Number  int
}

type aiNavHit struct {
	Line    int
	X1      int
	X2      int
	Kind    string // "commit", "issue", "pr", "file"
	Hash    string
	RelPath string
	Number  int
}

type aiBatchResult struct {
	Command string
	Status  string // "success", "error"
	Output  string
}

type aiHelperState struct {
	Entries          []aiChatEntry
	SuggestedCmds    []string
	Sessions         []savedChatSession
	CurrentSessionID string
	CLISessionID     string
	HistoryOpen      bool
	HistoryCursor    int
	HistoryOffset    int
	HistBoxX1        int
	HistBoxY1        int
	HistBoxX2        int
	HistBoxY2        int
	HistListY        int
	HistListH        int
	HistSBX          int
	Loading          bool
	RunningCmd       bool
	BatchMsgIdx      int
	BatchQueue       []int
	BatchResults     []aiBatchResult
	ExplicitNewChat  bool
	StreamText       string
	StreamTool       string
	StreamCh         chan aiStreamEventMsg
	Cancel           context.CancelFunc
	VP               viewport.Model
	Input            textinput.Model
	Gen              int
	VPTopY           int
	VPHeight         int
	SBRelX           int
	InputBoxY1       int
	InputBoxY2       int
	InputTextX1      int
	InputTextX2      int
	ScreenX          int
	ScreenY          int
	BoxX1            int
	BoxY1            int
	BoxX2            int
	BoxY2            int
	PaneW            int
	PaneH            int
	PaneRelHits      []modalHit
	VPCmdHits        []aiCmdHit
	VPNavHits        []aiNavHit
	VPStarterHits    []aiCmdHit
	LastNavClickKey  string
	LastNavClickTime time.Time
	LastWidth        int
	LastCount        int
	LastLoading      bool
	LastRunning      bool
	LastTheme        string
	LastTrans        bool
	LastLang         string
	LastWordWrap     bool
	LastAgentSetting string
	LastAgentBadge   string
	LastStarterSig   string
	LastSpinnerFrame string
	LastStreamLen    int
	LastStreamTool   string
	LastCmdSig       string
	LastAutoMode     bool
	LastCommitCount  int
	LastIssueCount   int
	LastPRCount      int
	ResolvedAgentID  string
	ContentDirty     bool
}

func newAIHelperState() aiHelperState {
	vp := viewport.New(66, 12)
	inp := newUnifiedTextInput()
	inp.CharLimit = 500
	inp.Width = 56
	return aiHelperState{
		VP:           vp,
		Input:        inp,
		ContentDirty: true,
	}
}

func (m *App) aiHelperText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "title":
			return "어시스턴트"
		case "new_chat":
			return "새 대화"
		case "send":
			return "전송"
		case "placeholder":
			return "Git 작업이나 저장소에 대해 물어보세요..."
		case "empty_hint":
			return "예: \"방금 커밋 메시지 바꾸려면?\", \"최근 변경 요약해줘\", \"충돌 해결 방법 알려줘\""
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
		case "auto_run":
			return "자동 실행"
		case "tooltip":
			return "어시스턴트 [A]"
		case "you":
			return "나"
		}
	case "ja":
		switch key {
		case "title":
			return "AI ヘルパー"
		case "new_chat":
			return "新しい会話"
		case "send":
			return "送信"
		case "placeholder":
			return "Git やリポジトリについて質問..."
		case "empty_hint":
			return "例: \"直前のコミットを修正するには?\", \"最近の変更を要約して\""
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
		case "tooltip":
			return "AI ヘルパー [A]"
		case "you":
			return "あなた"
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "title":
			return "AI 助手"
		case "new_chat":
			return "新对话"
		case "send":
			return "发送"
		case "placeholder":
			return "输入 Git 问题或操作请求..."
		case "empty_hint":
			return "示例：\"如何修改上次提交？\"、\"总结最近更改\""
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
		case "tooltip":
			return "AI 助手 [A]"
		case "you":
			return "我"
		}
	}
	switch key {
	case "title":
		return "Assistant"
	case "new_chat":
		return "New Chat"
	case "send":
		return "Send"
	case "placeholder":
		return "Ask anything about Git or this repo..."
	case "empty_hint":
		return "Try: \"How do I amend the last commit?\", \"Summarize recent changes\""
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
	case "auto_run":
		return "Auto-run"
	case "tooltip":
		return "Assistant [A]"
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
	m.aiChat.Input.Placeholder = m.aiHelperText("placeholder")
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
	m.aiChat.Gen++
	m.aiChat.ExplicitNewChat = true
	m.aiChat.CurrentSessionID = ""
	m.aiChat.CLISessionID = ""
	m.aiChat.HistoryOpen = false
	m.aiChat.Entries = nil
	m.aiChat.SuggestedCmds = nil
	m.aiChat.VPCmdHits = nil
	m.aiChat.VPNavHits = nil
	m.aiChat.VPStarterHits = nil
	m.aiChat.Loading = false
	m.aiChat.RunningCmd = false
	m.aiChat.BatchMsgIdx = -1
	m.aiChat.BatchQueue = nil
	m.aiChat.BatchResults = nil
	m.aiChat.StreamText = ""
	m.aiChat.StreamTool = ""
	m.aiChat.StreamCh = nil
	m.aiChat.ContentDirty = true
	m.aiChat.VP.SetContent("")
	m.aiChat.VP.GotoTop()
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

const maxSavedAIChatSessions = 50

func (m *App) saveCurrentAISession() {
	m.saveCurrentAISessionInto(&m.aiChat)
}

func (m *App) saveCurrentAISessionInto(st *aiHelperState) {
	if st == nil || len(st.Entries) == 0 {
		return
	}
	if st.CurrentSessionID == "" {
		st.CurrentSessionID = fmt.Sprintf("chat-%d", time.Now().UnixNano())
	}
	title := ""
	for _, e := range st.Entries {
		if e.Role == "user" && strings.TrimSpace(e.Content) != "" {
			title = strings.Join(strings.Fields(e.Content), " ")
			break
		}
	}
	if title == "" {
		title = m.aiHelperText("title")
	}
	title = truncateText(title, 64)

	entriesCopy := make([]aiChatEntry, len(st.Entries))
	for i, e := range st.Entries {
		cp := e
		if len(e.SuggestedCmds) > 0 {
			cp.SuggestedCmds = append([]string(nil), e.SuggestedCmds...)
		}
		if len(e.CmdStates) > 0 {
			cp.CmdStates = make(map[string]string, len(e.CmdStates))
			for k, v := range e.CmdStates {
				cp.CmdStates[k] = v
			}
		}
		if len(e.CmdErrors) > 0 {
			cp.CmdErrors = make(map[string]string, len(e.CmdErrors))
			for k, v := range e.CmdErrors {
				cp.CmdErrors[k] = v
			}
		}
		entriesCopy[i] = cp
	}
	sess := savedChatSession{
		ID:           st.CurrentSessionID,
		Title:        title,
		UpdatedAt:    time.Now(),
		CLISessionID: st.CLISessionID,
		Entries:      entriesCopy,
	}

	replaced := false
	for i := range st.Sessions {
		if st.Sessions[i].ID == sess.ID {
			st.Sessions[i] = sess
			replaced = true
			break
		}
	}
	if !replaced {
		st.Sessions = append([]savedChatSession{sess}, st.Sessions...)
	}
	sort.SliceStable(st.Sessions, func(i, j int) bool {
		return st.Sessions[i].UpdatedAt.After(st.Sessions[j].UpdatedAt)
	})
	if len(st.Sessions) > maxSavedAIChatSessions {
		st.Sessions = st.Sessions[:maxSavedAIChatSessions]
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
	if len(raw) == 0 || len(m.aiChat.Sessions) > 0 {
		return
	}
	var sessions []savedChatSession
	if err := json.Unmarshal(raw, &sessions); err != nil || len(sessions) == 0 {
		return
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
	if len(sessions) > maxSavedAIChatSessions {
		sessions = sessions[:maxSavedAIChatSessions]
	}
	m.aiChat.Sessions = sessions
	if len(m.aiChat.Entries) == 0 && !m.aiChat.Loading && !m.aiChat.RunningCmd && !m.aiChat.ExplicitNewChat {
		m.loadAISession(0)
	}
}

func (m *App) loadAISession(idx int) {
	if idx < 0 || idx >= len(m.aiChat.Sessions) {
		return
	}
	target := m.aiChat.Sessions[idx]
	if target.ID != m.aiChat.CurrentSessionID && len(m.aiChat.Entries) > 0 {
		m.saveCurrentAISession()
	}
	entriesCopy := make([]aiChatEntry, len(target.Entries))
	var lastCmds []string
	for i, e := range target.Entries {
		cp := e
		if len(e.SuggestedCmds) > 0 {
			cp.SuggestedCmds = append([]string(nil), e.SuggestedCmds...)
		}
		if len(e.CmdStates) > 0 {
			cp.CmdStates = make(map[string]string, len(e.CmdStates))
			for k, v := range e.CmdStates {
				cp.CmdStates[k] = v
			}
		}
		if len(e.CmdErrors) > 0 {
			cp.CmdErrors = make(map[string]string, len(e.CmdErrors))
			for k, v := range e.CmdErrors {
				cp.CmdErrors[k] = v
			}
		}
		if e.Role == "assistant" {
			lastCmds = cp.SuggestedCmds
		}
		entriesCopy[i] = cp
	}
	m.aiChat.Gen++
	m.aiChat.ExplicitNewChat = false
	m.aiChat.Loading = false
	m.aiChat.RunningCmd = false
	m.aiChat.BatchMsgIdx = -1
	m.aiChat.BatchQueue = nil
	m.aiChat.BatchResults = nil
	m.aiChat.StreamText = ""
	m.aiChat.StreamTool = ""
	m.aiChat.StreamCh = nil
	m.aiChat.CurrentSessionID = target.ID
	m.aiChat.CLISessionID = target.CLISessionID
	m.aiChat.Entries = entriesCopy
	m.aiChat.SuggestedCmds = lastCmds
	m.aiChat.HistoryOpen = false
	m.aiChat.ContentDirty = true
	m.aiChat.VP.GotoBottom()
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
	ko := m.tr.Lang == "ko"
	pick := func(koTxt, enTxt string) string {
		if ko {
			return koTxt
		}
		return enTxt
	}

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
			add(pick("충돌 파일 분석하고 해소 방법 알려줘", "Analyze & resolve merge conflicts"))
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
		add(pick("원격 받고 충돌 있으면 해소해줘", "Pull remote & resolve any conflicts"))
	}
	if curBranch != "" && curBranch != "main" && curBranch != "master" && curBranch != "HEAD" {
		add(pick("현재 브랜치를 main으로 모아줘", "Merge current branch into main"))
	}

	// 4. Recent commit has failed CI
	checkLim := min(len(m.commits), 10)
	for i := 0; i < checkLim; i++ {
		if cs, ok := m.commitChecks[m.commits[i].Hash]; ok && cs != nil && cs.State == "failure" {
			add(pick("최근 CI 실패 커밋 원인 확인해줘", "Investigate recent failed CI commit"))
			break
		}
	}

	// 5. Uncommitted local changes
	if len(m.statusFiles) > 0 {
		add(pick("현재 로컬 변경사항 요약하고 커밋 정리해줘", "Summarize local changes & plan commit"))
	}

	// 6. Has stashes
	if len(m.stashes) > 0 {
		add(pick("스태시 목록 확인하고 정리 방법 알려줘", "Review & clean up stashes"))
	}

	// 7. Has unpushed commits
	if ahead > 0 {
		add(pick("푸시 전 미푸시 커밋들 점검해줘", "Review unpushed commits before push"))
	}

	// 8. Fallback bank to always fill to 4 items
	fallbacks := []string{
		pick("원격 받고 충돌 있으면 해소해줘", "Pull remote & resolve any conflicts"),
		pick("브랜치를 main으로 모아줘", "Merge current branch into main"),
		pick("최근 변경사항과 커밋 요약해줘", "Summarize recent changes & commits"),
		pick("직전 커밋 되돌리거나 수정해줘", "How to undo or amend the last commit"),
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

func formatBatchContinuationNote(status string, results []aiBatchResult, rejectedCmds []string) string {
	var b strings.Builder
	if status == "rejected" {
		b.WriteString("<command_results status=\"rejected\">\n")
		for _, c := range rejectedCmds {
			fmt.Fprintf(&b, "<command>%s</command>\n", c)
		}
		b.WriteString("</command_results>\nThe user declined to run these commands. Acknowledge briefly or ask how they'd like to proceed.")
		return b.String()
	}
	b.WriteString("<command_results status=\"")
	b.WriteString(status)
	b.WriteString("\">\n")
	for _, r := range results {
		body := truncateUTF8Bytes(strings.TrimSpace(r.Output), 900)
		fmt.Fprintf(&b, "<result command=%q status=%q>%s</result>\n", r.Command, r.Status, body)
	}
	b.WriteString("</command_results>\n")
	if status == "error" {
		b.WriteString("Execution stopped due to an error. Briefly explain why or propose a fix.")
	} else {
		b.WriteString("All approved commands succeeded. Briefly confirm or continue to the next step.")
	}
	return b.String()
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
	entry := &m.aiChat.Entries[msgIdx]
	var pending []int
	for ci, cmdLine := range entry.SuggestedCmds {
		if strings.TrimSpace(cmdLine) == "" {
			continue
		}
		st := entry.CmdStates[strconv.Itoa(ci)]
		if st == "" || st == "pending" {
			pending = append(pending, ci)
		}
	}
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
	entry := &m.aiChat.Entries[msgIdx]
	if entry.CmdStates == nil {
		entry.CmdStates = make(map[string]string)
	}
	var rejectedCmds []string
	for ci, cmdLine := range entry.SuggestedCmds {
		k := strconv.Itoa(ci)
		if cur := entry.CmdStates[k]; cur == "" || cur == "pending" {
			entry.CmdStates[k] = "rejected"
			if trimmed := strings.TrimSpace(cmdLine); trimmed != "" {
				rejectedCmds = append(rejectedCmds, trimmed)
			}
		}
	}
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

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := 0
	for i := range s {
		if i > maxBytes {
			break
		}
		cut = i
	}
	if cut == 0 {
		return ""
	}
	return strings.TrimRight(s[:cut], " \t\n") + "\n... (truncated)"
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

func (m *App) renderAIHelperPaneHeader(width int) string {
	titleText := "✦ " + m.aiHelperText("title")
	histFg := ColorButtonFg
	if m.aiChat.HistoryOpen {
		histFg = ColorBlue
	}
	histPill := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(histFg).
		Bold(m.aiChat.HistoryOpen).
		Render(" ≡ ")
	btnSep := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorBorder).
		Render("│")
	clearPill := renderToolbarPill("+", m.aiHelperText("new_chat"), ColorButtonFg, false)
	closeBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorTextMuted).
		Render(" × ")

	sp := surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
	rightGroup := histPill + btnSep + clearPill + sp + closeBtn + sp
	rightW := lipgloss.Width(rightGroup)

	titleColor := ColorTextBright
	starColor := ColorPurple
	if m.focus == FocusAI {
		starColor = ColorBlue
	}
	maxTitleW := max(8, width-rightW-3)
	titleStr := surfaceStyle(starColor, ColorSidebarBg).Bold(true).Render("  ✦") +
		surfaceStyle(titleColor, ColorSidebarBg).Bold(true).Render(" "+truncateText(strings.TrimPrefix(titleText, "✦ "), max(4, maxTitleW-4)))
	leftGroup := titleStr
	leftW := lipgloss.Width(leftGroup)
	gapW := max(1, width-leftW-rightW)
	gap := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", gapW))

	histX := leftW + gapW
	histW := lipgloss.Width(histPill)
	clearX := histX + histW + lipgloss.Width(btnSep)
	clearW := lipgloss.Width(clearPill)
	closeX := clearX + clearW + 1
	closeW := lipgloss.Width(closeBtn)
	m.aiChat.PaneRelHits = append(m.aiChat.PaneRelHits,
		modalHit{X1: histX, X2: histX + histW, Y: 0, ID: "ai_helper:history"},
		modalHit{X1: clearX, X2: clearX + clearW, Y: 0, ID: "ai_helper:clear"},
		modalHit{X1: closeX, X2: closeX + closeW, Y: 0, ID: "ai_helper:close"},
	)
	return padSurface(leftGroup+gap+rightGroup, width, ColorSidebarBg)
}

func (m *App) renderAIHistoryDropdownOverlay(bgView string) string {
	maxBoxW := max(24, m.aiChat.PaneW-2)
	boxInnerW := clamp(m.aiChat.PaneW-4, 24, min(52, maxBoxW))
	maxShow := 8
	total := len(m.aiChat.Sessions)
	visRows := min(total, maxShow)
	if visRows == 0 {
		visRows = 1
	}

	rows := make([]string, 0, visRows)
	if total == 0 {
		emptyTxt := "No saved chats"
		if m.lang == "ko" {
			emptyTxt = "저장된 대화가 없습니다"
		}
		row := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  " + truncateText(emptyTxt, boxInnerW-2))
		rows = append(rows, padStyledRight(row, boxInnerW, ColorSidebarBg))
	} else {
		m.aiChat.HistoryCursor = clamp(m.aiChat.HistoryCursor, 0, total-1)
		maxOff := max(0, total-visRows)
		m.aiChat.HistoryOffset = clamp(m.aiChat.HistoryOffset, 0, maxOff)
		sb := renderScrollbarOn(visRows, total, m.aiChat.HistoryOffset, visRows, ColorSidebarBg)
		contentW := max(10, boxInnerW-1)
		for r := 0; r < visRows; r++ {
			idx := m.aiChat.HistoryOffset + r
			s := m.aiChat.Sessions[idx]
			isSel := idx == m.aiChat.HistoryCursor
			isCur := s.ID != "" && s.ID == m.aiChat.CurrentSessionID
			bg := ColorSidebarBg
			fg := ColorTextBright
			if isSel {
				bg = ColorSelectionDim
			}
			check := "  "
			checkFg := ColorTextMuted
			if isCur {
				check = "✓ "
				checkFg = ColorBlue
			}
			rel := formatCompactRelTime(s.UpdatedAt, m.lang)
			relW := lipgloss.Width(rel)
			titleW := max(6, contentW-2-relW-2)
			title := truncateText(s.Title, titleW)
			gapW := max(1, contentW-2-lipgloss.Width(title)-relW)
			rowStr := lipgloss.NewStyle().Background(bg).Foreground(checkFg).Bold(isCur).Render(check) +
				lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(title) +
				lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW)) +
				lipgloss.NewStyle().Background(bg).Foreground(ColorTextMuted).Render(rel)
			rows = append(rows, padStyledRight(rowStr, contentW, bg)+sb[r])
		}
	}

	boxSt := lipgloss.NewStyle().
		Background(ColorSidebarBg).
		Foreground(ColorText).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorderActive).
		BorderBackground(ColorSidebarBg).
		Padding(0, 1)
	box := boxSt.Render(strings.Join(rows, "\n"))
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
	if width <= 0 || height <= 0 {
		return ""
	}
	m.aiChat.PaneRelHits = m.aiChat.PaneRelHits[:0]
	m.aiChat.PaneW = width
	m.aiChat.PaneH = height

	lines := make([]string, 0, height)
	hdr := m.renderAIHelperPaneHeader(width)
	div := surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("╌", max(0, width)))
	lines = append(lines, hdr, div)

	// 2 (header+div) + 3 (rounded input+send row) + 1 (auto-run toggle footer)
	vpH := max(3, height-2-3-1)
	vpContentW := max(8, width-2)

	m.aiChat.VP.Width = vpContentW
	m.aiChat.VP.Height = vpH

	agentBadge := m.activeAIAgentBadge()
	var starters []string
	starterSig := ""
	if len(m.aiChat.Entries) == 0 && !m.aiChat.Loading && !m.aiChat.RunningCmd {
		starters = m.pickSmartAIPrompts()
		starterSig = strings.Join(starters, "\x00")
	}
	spinnerFrame := ""
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		spinnerFrame = m.spinner.View()
	}
	cmdSigBuilder := strings.Builder{}
	for idx, e := range m.aiChat.Entries {
		for ci := range e.SuggestedCmds {
			k := strconv.Itoa(ci)
			st := e.CmdStates[k]
			errS := e.CmdErrors[k]
			fmt.Fprintf(&cmdSigBuilder, "%d:%d=%s(%s);", idx, ci, st, errS)
		}
	}
	cmdSig := cmdSigBuilder.String()
	autoMode := m.cfg != nil && m.cfg.AIAutoMode
	needRebuild := m.aiChat.ContentDirty ||
		m.aiChat.LastWidth != vpContentW ||
		m.aiChat.LastCount != len(m.aiChat.Entries) ||
		m.aiChat.LastLoading != m.aiChat.Loading ||
		m.aiChat.LastRunning != m.aiChat.RunningCmd ||
		m.aiChat.LastTheme != m.theme.Name ||
		m.aiChat.LastTrans != m.transparent ||
		m.aiChat.LastLang != m.lang ||
		m.aiChat.LastWordWrap != m.wordWrap ||
		m.aiChat.LastAgentBadge != agentBadge ||
		m.aiChat.LastStarterSig != starterSig ||
		m.aiChat.LastSpinnerFrame != spinnerFrame ||
		m.aiChat.LastStreamLen != len(m.aiChat.StreamText) ||
		m.aiChat.LastStreamTool != m.aiChat.StreamTool ||
		m.aiChat.LastCmdSig != cmdSig ||
		m.aiChat.LastAutoMode != autoMode ||
		m.aiChat.LastCommitCount != len(m.commits) ||
		m.aiChat.LastIssueCount != len(m.issues) ||
		m.aiChat.LastPRCount != len(m.prs)

	if needRebuild {
		m.aiChat.VPCmdHits = m.aiChat.VPCmdHits[:0]
		m.aiChat.VPNavHits = m.aiChat.VPNavHits[:0]
		m.aiChat.VPStarterHits = m.aiChat.VPStarterHits[:0]
		var b strings.Builder
		curLineIdx := 0
		writeVPLine := func(ln string) {
			b.WriteString(ln)
			b.WriteByte('\n')
			curLineIdx++
		}
		if len(m.aiChat.Entries) == 0 && !m.aiChat.Loading && !m.aiChat.RunningCmd {
			maxShow := len(starters)
			// Centered block: title(1) + gap(1) + 4 starter pills separated by 1 blank line if room, else compact
			useGap := vpH >= 2+len(starters)*2-1
			pillStep := 1
			if useGap {
				pillStep = 2
			}
			blockRows := 2 + maxShow
			if useGap {
				blockRows = 2 + maxShow*2 - 1
			}
			for blockRows > vpH && maxShow > 1 {
				maxShow--
				blockRows = 2 + maxShow
				if useGap {
					blockRows = 2 + maxShow*2 - 1
				}
			}
			if blockRows > vpH && useGap {
				useGap = false
				pillStep = 1
				blockRows = 2 + maxShow
			}
			topPad := max(0, (vpH-blockRows)/2)
			for p := 0; p < topPad; p++ {
				writeVPLine(padSurface("", vpContentW, ColorSidebarBg))
			}
			titleBlock := surfaceStyle(ColorPurple, ColorSidebarBg).Bold(true).Render("✦") +
				surfaceStyle(ColorTextBright, ColorSidebarBg).Bold(true).Render(" "+truncateText(m.emptyStateText("ai_empty"), max(4, vpContentW-6)))
			writeVPLine(centerStyledOnBg(titleBlock, vpContentW, ColorSidebarBg))
			if curLineIdx < vpH {
				writeVPLine(padSurface("", vpContentW, ColorSidebarBg))
			}
			maxPillTxtW := max(8, vpContentW-6)
			for i := 0; i < maxShow && curLineIdx < vpH; i++ {
				pText := starters[i]
				pill := lipgloss.NewStyle().
					Background(ColorButtonBg).
					Foreground(ColorButtonFg).
					Render(" " + truncateText(pText, maxPillTxtW) + " ")
				pillW := lipgloss.Width(pill)
				x1 := max(0, (vpContentW-pillW)/2)
				m.aiChat.VPStarterHits = append(m.aiChat.VPStarterHits, aiCmdHit{
					Line:    curLineIdx,
					X1:      x1,
					X2:      x1 + pillW,
					Command: pText,
				})
				writeVPLine(centerStyledOnBg(pill, vpContentW, ColorSidebarBg))
				if pillStep == 2 && i < maxShow-1 && curLineIdx < vpH {
					writeVPLine(padSurface("", vpContentW, ColorSidebarBg))
				}
			}
			for curLineIdx < vpH {
				writeVPLine(padSurface("", vpContentW, ColorSidebarBg))
			}
		} else {
			aiWrapW := max(12, (vpContentW*88)/100)
			maxBubbleW := max(12, (vpContentW*75)/100)
			innerBubbleMaxW := max(6, maxBubbleW-2)
			for i, entry := range m.aiChat.Entries {
				if i > 0 {
					writeVPLine(padSurface("", vpContentW, ColorSidebarBg))
				}
				switch entry.Role {
				case "user":
					var wrapped []string
					bubbleContentW := 1
					for _, rawLn := range strings.Split(entry.Content, "\n") {
						for _, wl := range wrapPlainLines(rawLn, innerBubbleMaxW) {
							wrapped = append(wrapped, wl)
							if w := lipgloss.Width(wl); w > bubbleContentW {
								bubbleContentW = w
							}
						}
					}
					if len(wrapped) == 0 {
						wrapped = []string{""}
					}
					bubbleW := min(vpContentW-1, bubbleContentW+2)
					leftMargin := max(0, vpContentW-1-bubbleW)
					bubbleSt := lipgloss.NewStyle().Background(ColorDiffHunkBg).Foreground(ColorTextBright)
					leftSp := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", leftMargin))
					rightSp := surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
					for _, wl := range wrapped {
						writeVPLine(leftSp + bubbleSt.Render(" "+padRight(wl, bubbleContentW)+" ") + rightSp)
					}
				case "assistant":
					hdr := surfaceStyle(ColorPurple, ColorSidebarBg).Bold(true).Render("  ✦ " + agentBadge)
					writeVPLine(hdr)
					for _, ml := range renderMarkdownLinesWithBg(entry.Content, aiWrapW, m.wordWrap, nil, ColorSidebarBg) {
						writeVPLine(ml.Text)
					}
					if meta := formatAICompletedMeta(entry.CompletedAt, entry.ElapsedMs, time.Now()); meta != "" {
						writeVPLine(surfaceStyle(ColorTextDim, ColorSidebarBg).Render("  " + meta))
					}
					if len(entry.SuggestedCmds) > 0 {
						m.appendAICommandBatchCard(i, &m.aiChat.Entries[i], vpContentW, &curLineIdx, writeVPLine)
					}
					if navChips := extractAINavChips(entry.Content, m.activeRepoPath(), m.commits, m.issues, m.prs); len(navChips) > 0 {
						chipRow := surfaceStyle(ColorText, ColorSidebarBg).Render("  ")
						curX := 2
						maxChipLineW := max(16, vpContentW-1)
						for _, chip := range navChips {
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
							pw := lipgloss.Width(pill)
							if curX > 2 && curX+1+pw > maxChipLineW {
								writeVPLine(chipRow)
								chipRow = surfaceStyle(ColorText, ColorSidebarBg).Render("  ")
								curX = 2
							}
							if curX > 2 {
								chipRow += surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
								curX++
							}
							m.aiChat.VPNavHits = append(m.aiChat.VPNavHits, aiNavHit{
								Line:    curLineIdx,
								X1:      curX,
								X2:      curX + pw,
								Kind:    chip.Kind,
								Hash:    chip.Hash,
								RelPath: chip.RelPath,
								Number:  chip.Number,
							})
							chipRow += pill
							curX += pw
						}
						if curX > 2 {
							writeVPLine(chipRow)
						}
					}
				case "command":
					hdr := surfaceStyle(ColorCyan, ColorSidebarBg).Bold(true).Render("  $ " + truncateText(entry.Command, max(8, vpContentW-6)))
					writeVPLine(hdr)
					outText := strings.TrimSpace(entry.Content)
					if outText == "" {
						outText = m.aiHelperText("cmd_ok")
					}
					outSt := surfaceStyle(ColorTextMuted, ColorSidebarBg)
					for _, rawLn := range strings.Split(outText, "\n") {
						for _, wl := range wrapPlainLines(rawLn, max(8, aiWrapW-4)) {
							writeVPLine(outSt.Render("    " + wl))
						}
					}
				case "error":
					errSt := surfaceStyle(ColorRed, ColorSidebarBg).Bold(true)
					for _, rawLn := range strings.Split("✗ "+entry.Content, "\n") {
						for _, wl := range wrapPlainLines(rawLn, max(8, aiWrapW-4)) {
							writeVPLine(errSt.Render("  " + wl))
						}
					}
				}
			}
			if m.aiChat.Loading {
				if len(m.aiChat.Entries) > 0 {
					writeVPLine(padSurface("", vpContentW, ColorSidebarBg))
				}
				hdr := surfaceStyle(ColorPurple, ColorSidebarBg).Bold(true).Render("  ✦ " + agentBadge)
				if tool := strings.TrimSpace(m.aiChat.StreamTool); tool != "" {
					toolPill := lipgloss.NewStyle().
						Background(ColorPanelHeaderBg).
						Foreground(ColorTextMuted).
						Render(" ⚙ " + truncateText(tool, 24) + " ")
					hdr += surfaceStyle(ColorText, ColorSidebarBg).Render(" ") + toolPill
				}
				writeVPLine(hdr)
				spin := paintSolidBg(m.spinner.View(), ColorSidebarBg)
				if streamTxt := strings.TrimSpace(m.aiChat.StreamText); streamTxt != "" {
					mdLines := renderMarkdownLinesWithBg(streamTxt, aiWrapW, m.wordWrap, nil, ColorSidebarBg)
					if len(mdLines) > 0 {
						for j := 0; j < len(mdLines)-1; j++ {
							writeVPLine(mdLines[j].Text)
						}
						last := mdLines[len(mdLines)-1].Text
						if lipgloss.Width(last)+1+lipgloss.Width(spin) <= vpContentW {
							writeVPLine(last + surfaceStyle(ColorText, ColorSidebarBg).Render(" ") + spin)
						} else {
							writeVPLine(last)
							writeVPLine(surfaceStyle(ColorText, ColorSidebarBg).Render("  ") + spin)
						}
					} else {
						writeVPLine(surfaceStyle(ColorText, ColorSidebarBg).Render("  ") + spin)
					}
				} else {
					writeVPLine(surfaceStyle(ColorText, ColorSidebarBg).Render("  ") + spin)
				}
			}
		}
		wasDirty := m.aiChat.ContentDirty
		m.aiChat.VP.SetContent(strings.TrimSuffix(b.String(), "\n"))
		if wasDirty {
			m.aiChat.VP.GotoBottom()
		}
		m.aiChat.ContentDirty = false
		m.aiChat.LastWidth = vpContentW
		m.aiChat.LastCount = len(m.aiChat.Entries)
		m.aiChat.LastLoading = m.aiChat.Loading
		m.aiChat.LastRunning = m.aiChat.RunningCmd
		m.aiChat.LastTheme = m.theme.Name
		m.aiChat.LastTrans = m.transparent
		m.aiChat.LastLang = m.lang
		m.aiChat.LastWordWrap = m.wordWrap
		m.aiChat.LastAgentBadge = agentBadge
		m.aiChat.LastStarterSig = starterSig
		m.aiChat.LastSpinnerFrame = spinnerFrame
		m.aiChat.LastStreamLen = len(m.aiChat.StreamText)
		m.aiChat.LastStreamTool = m.aiChat.StreamTool
		m.aiChat.LastCmdSig = cmdSig
		m.aiChat.LastAutoMode = autoMode
		m.aiChat.LastCommitCount = len(m.commits)
		m.aiChat.LastIssueCount = len(m.issues)
		m.aiChat.LastPRCount = len(m.prs)
	}

	m.aiChat.VPTopY = len(lines)
	m.aiChat.VPHeight = vpH
	m.aiChat.SBRelX = width - 2
	total := m.aiChat.VP.TotalLineCount()
	var sb []string
	if len(m.aiChat.Entries) == 0 && !m.aiChat.Loading && !m.aiChat.RunningCmd {
		sb = make([]string, vpH)
		blankCell := padSurface(" ", 1, ColorSidebarBg)
		for i := range sb {
			sb[i] = blankCell
		}
	} else {
		sb = renderScrollbarOn(vpH, total, m.aiChat.VP.YOffset, vpH, ColorSidebarBg)
	}
	sbGap := padSurface(" ", 1, ColorSidebarBg)
	vpLines := strings.Split(m.aiChat.VP.View(), "\n")
	for i := 0; i < vpH; i++ {
		l := ""
		if i < len(vpLines) {
			l = vpLines[i]
		}
		if !TransparentMode {
			l = paintOpaqueBg(l, ColorSidebarBg)
		}
		lines = append(lines, padSurface(l, vpContentW, ColorSidebarBg)+sb[i]+sbGap)
	}

	isBusy := m.aiChat.Loading || m.aiChat.RunningCmd
	m.aiChat.Input.Placeholder = m.aiHelperText("placeholder")
	// Connected rounded input + send group box:
	//   ╭────...────┬───╮
	//   │ input...  │ ↵ │
	//   ╰────...────┴───╯
	// Outer left/right 1-col padding inside width => totalBoxW = max(16, width-2)
	// Fixed framing chars: "╭"(1) + inputInnerW + "┬"(1) + "───"(3) + "╮"(1)
	totalBoxW := max(16, width-2)
	inputInnerW := max(8, totalBoxW-6)

	inputBg := ColorPanelHeaderBg
	boxBorder := ColorBorder
	if !isBusy && m.focus == FocusAI {
		boxBorder = ColorBorderActive
	}
	if isBusy {
		m.aiChat.Input.Blur()
		m.aiChat.Input.PromptStyle = surfaceStyle(ColorTextDim, inputBg)
		m.aiChat.Input.TextStyle = surfaceStyle(ColorTextDim, inputBg)
		m.aiChat.Input.PlaceholderStyle = surfaceStyle(ColorTextDim, inputBg)
		m.aiChat.Input.Cursor.Style = surfaceStyle(ColorTextDim, inputBg)
	} else {
		m.aiChat.Input.PromptStyle = surfaceStyle(ColorBlue, inputBg).Bold(true)
		m.aiChat.Input.TextStyle = surfaceStyle(ColorTextBright, inputBg)
		m.aiChat.Input.PlaceholderStyle = surfaceStyle(ColorTextMuted, inputBg)
		m.aiChat.Input.Cursor.Style = surfaceStyle(ColorTextBright, inputBg)
	}
	m.aiChat.Input.Prompt = ""
	showInputClear := !isBusy && m.aiChat.Input.Value() != ""
	clearBtnW := 0
	clearBtn := ""
	if showInputClear {
		clearBtn = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextMuted).Render(" × ")
		clearBtnW = lipgloss.Width(clearBtn)
	}
	m.aiChat.Input.Width = max(4, inputInnerW-clearBtnW-2)

	inputInner := paintOpaqueBg(" "+m.aiChat.Input.View(), inputBg)
	if !TransparentMode {
		inputInner = padStyledRight(inputInner, max(1, inputInnerW-clearBtnW), inputBg)
	} else {
		inputInner = padStyledRight(inputInner, max(1, inputInnerW-clearBtnW), "")
	}
	if showInputClear {
		inputInner += clearBtn
	}

	var sendCell string
	rightHitID := "ai_helper:send"
	if m.aiChat.Loading {
		sendCell = surfaceStyle(ColorRed, ColorSidebarBg).Bold(true).Render(" ■ ")
		rightHitID = "ai_helper:stop"
	} else if m.aiChat.RunningCmd {
		spView := m.spinner.View()
		spCell := surfaceStyle(ColorBlue, ColorSidebarBg).Bold(true).Render(" " + spView + " ")
		if !TransparentMode {
			spCell = paintSolidBg(spCell, ColorSidebarBg)
		}
		sendCell = padStyledRight(spCell, 3, ColorSidebarBg)
	} else {
		sendCell = surfaceStyle(ColorBlue, ColorSidebarBg).Bold(true).Render(" ↵ ")
	}

	bSt := surfaceStyle(boxBorder, ColorSidebarBg)
	topRow := bSt.Render("╭" + strings.Repeat("─", inputInnerW) + "┬───╮")
	midRow := bSt.Render("│") + inputInner + bSt.Render("│") + sendCell + bSt.Render("│")
	botRow := bSt.Render("╰" + strings.Repeat("─", inputInnerW) + "┴───╯")
	groupRows := [3]string{topRow, midRow, botRow}

	leadPad := surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
	// Right compartment starts at leadPad(1) + leftBorder(1) + inputInnerW = 2 + inputInnerW, width = 5 ("┬───╮" / "│ ↵ │" / "┴───╯")
	sendX1 := 2 + inputInnerW
	sendX2 := sendX1 + 5
	m.aiChat.InputBoxY1 = len(lines)
	m.aiChat.InputBoxY2 = len(lines) + 2
	m.aiChat.InputTextX1 = 3
	m.aiChat.InputTextX2 = 2 + inputInnerW - clearBtnW
	for i := 0; i < 3; i++ {
		rowY := len(lines)
		if i == 1 && showInputClear {
			clearX1 := 2 + max(1, inputInnerW-clearBtnW)
			m.aiChat.PaneRelHits = append(m.aiChat.PaneRelHits, modalHit{
				X1: clearX1,
				X2: clearX1 + clearBtnW,
				Y:  rowY,
				ID: "ai_helper:clear_input",
			})
		}
		m.aiChat.PaneRelHits = append(m.aiChat.PaneRelHits, modalHit{
			X1: sendX1,
			X2: sendX2,
			Y:  rowY,
			ID: rightHitID,
		})
		lines = append(lines, padSurface(leadPad+groupRows[i], width, ColorSidebarBg))
	}

	autoOn := m.cfg != nil && m.cfg.AIAutoMode
	cbGlyph := "☐"
	cbFg := ColorTextMuted
	lblFg := ColorTextMuted
	if autoOn {
		cbGlyph = "☑"
		cbFg = ColorBlue
		lblFg = ColorTextBright
	}
	toggleBtn := surfaceStyle(cbFg, ColorSidebarBg).Bold(autoOn).Render(cbGlyph) +
		surfaceStyle(lblFg, ColorSidebarBg).Render(" "+m.aiHelperText("auto_run"))
	toggleW := lipgloss.Width(toggleBtn)
	toggleX1 := max(1, width-1-toggleW)
	footerY := len(lines)
	m.aiChat.PaneRelHits = append(m.aiChat.PaneRelHits, modalHit{
		X1: toggleX1,
		X2: toggleX1 + toggleW,
		Y:  footerY,
		ID: "ai_helper:toggle_auto",
	})
	availBadgeW := toggleX1 - 2
	footerPrefix := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", toggleX1))
	if availBadgeW >= 8 {
		badge := lipgloss.NewStyle().
			Background(ColorPanelHeaderBg).
			Foreground(ColorPurple).
			Render(" " + truncateText(m.activeAIAgentBadge(), max(4, availBadgeW-2)) + " ")
		badgeW := lipgloss.Width(badge)
		m.aiChat.PaneRelHits = append(m.aiChat.PaneRelHits, modalHit{
			X1: 1,
			X2: 1 + badgeW,
			Y:  footerY,
			ID: "ai_helper:provider",
		})
		gapW := max(0, toggleX1-1-badgeW)
		leadPad := surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
		gapStr := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", gapW))
		footerPrefix = leadPad + badge + gapStr
	}
	lines = append(lines, padSurface(footerPrefix+toggleBtn, width, ColorSidebarBg))
	return joinPaneLines(lines, width, height, ColorSidebarBg)
}

func (m *App) appendAICommandBatchCard(msgIdx int, entry *aiChatEntry, vpContentW int, curLineIdx *int, writeVPLine func(string)) {
	if entry == nil || len(entry.SuggestedCmds) == 0 {
		return
	}
	cardW := max(18, vpContentW-4)
	innerW := cardW - 2
	cardBg := ColorPanelHeaderBg
	indentPad := surfaceStyle(ColorText, ColorSidebarBg).Render("  ")
	bSt := surfaceStyle(ColorBorder, ColorSidebarBg)
	topBorder := indentPad + bSt.Render("╭"+strings.Repeat("─", innerW)+"╮")
	botBorder := indentPad + bSt.Render("╰"+strings.Repeat("─", innerW)+"╯")
	lWall := bSt.Render("│")
	rWall := bSt.Render("│")

	writeVPLine(topBorder)
	pendingCount := 0
	hasRunning := false
	for cmdIdx, cmdLine := range entry.SuggestedCmds {
		k := strconv.Itoa(cmdIdx)
		state := entry.CmdStates[k]
		errMsg := entry.CmdErrors[k]
		maxCmdW := max(4, innerW-4)
		switch state {
		case "running":
			hasRunning = true
			sp := paintSolidBg(m.spinner.View(), cardBg)
			row := lipgloss.NewStyle().Background(cardBg).Render(" ") +
				sp +
				lipgloss.NewStyle().Background(cardBg).Foreground(ColorTextBright).Bold(true).Render(" "+truncateText(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + padStyledRight(row, innerW, cardBg) + rWall)
		case "done":
			row := lipgloss.NewStyle().Background(cardBg).Foreground(ColorGreen).Bold(true).Render(" ✓ ") +
				lipgloss.NewStyle().Background(cardBg).Foreground(ColorTextMuted).Render(truncateText(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + padStyledRight(row, innerW, cardBg) + rWall)
		case "failed":
			row := lipgloss.NewStyle().Background(cardBg).Foreground(ColorRed).Bold(true).Render(" ✗ ") +
				lipgloss.NewStyle().Background(cardBg).Foreground(ColorText).Render(truncateText(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + padStyledRight(row, innerW, cardBg) + rWall)
			if strings.TrimSpace(errMsg) != "" {
				errRow := lipgloss.NewStyle().Background(cardBg).Foreground(ColorRed).Render("   " + truncateText(errMsg, maxCmdW))
				writeVPLine(indentPad + lWall + padStyledRight(errRow, innerW, cardBg) + rWall)
			}
		case "rejected":
			row := lipgloss.NewStyle().Background(cardBg).Foreground(ColorTextDim).Render(" ✕ " + truncateText(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + padStyledRight(row, innerW, cardBg) + rWall)
		default:
			pendingCount++
			row := lipgloss.NewStyle().Background(cardBg).Foreground(ColorCyan).Render(" ⚙ ") +
				lipgloss.NewStyle().Background(cardBg).Foreground(ColorTextBright).Render(truncateText(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + padStyledRight(row, innerW, cardBg) + rWall)
		}
	}

	if pendingCount > 0 && !hasRunning && !m.aiChat.RunningCmd {
		divInner := lipgloss.NewStyle().Background(cardBg).Foreground(ColorBorder).Render(strings.Repeat("╌", innerW))
		writeVPLine(indentPad + lWall + divInner + rWall)

		rejLbl := m.aiHelperText("reject")
		appLbl := m.aiHelperText("approve")
		if len(entry.SuggestedCmds) >= 2 {
			rejLbl = m.aiHelperText("reject_all")
			appLbl = m.aiHelperText("approve_all")
		}
		rejBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorTextMuted).Render(" " + rejLbl + " ")
		appBtn := lipgloss.NewStyle().Background(ColorSelectionBg).Foreground(ColorSelectionFg).Bold(true).Render(" " + appLbl + " ")
		rejW := lipgloss.Width(rejBtn)
		appW := lipgloss.Width(appBtn)
		rightPad := lipgloss.NewStyle().Background(cardBg).Render(" ")
		gapW := max(0, innerW-rejW-appW-1)
		gap := lipgloss.NewStyle().Background(cardBg).Render(strings.Repeat(" ", gapW))
		footerRow := gap + rejBtn + appBtn + rightPad

		btnLine := *curLineIdx
		rejX1 := 3 + gapW
		rejX2 := rejX1 + rejW
		appX1 := rejX2
		appX2 := appX1 + appW
		m.aiChat.VPCmdHits = append(m.aiChat.VPCmdHits,
			aiCmdHit{
				Line:   btnLine,
				X1:     rejX1,
				X2:     rejX2,
				MsgIdx: msgIdx,
				Action: "reject_all",
			},
			aiCmdHit{
				Line:   btnLine,
				X1:     appX1,
				X2:     appX2,
				MsgIdx: msgIdx,
				Action: "approve_all",
			},
		)
		writeVPLine(indentPad + lWall + padStyledRight(footerRow, innerW, cardBg) + rWall)
	}
	writeVPLine(botBorder)
}

func formatAICompletedMeta(completedAt time.Time, elapsedMs int64, now time.Time) string {
	var parts []string
	if !completedAt.IsZero() {
		localT := completedAt.Local()
		localNow := now.Local()
		if localT.Year() == localNow.Year() && localT.YearDay() == localNow.YearDay() {
			parts = append(parts, localT.Format("15:04"))
		} else {
			parts = append(parts, localT.Format("01-02 15:04"))
		}
	}
	if elapsedMs > 0 {
		parts = append(parts, formatAIElapsed(elapsedMs))
	}
	return strings.Join(parts, " · ")
}

func formatAIElapsed(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	if ms < 60_000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000.0)
	}
	totalSec := ms / 1000
	mins := totalSec / 60
	secs := totalSec % 60
	return fmt.Sprintf("%dm %02ds", mins, secs)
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
