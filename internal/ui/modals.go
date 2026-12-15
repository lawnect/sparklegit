package ui

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
	"github.com/papership/sparklegit/internal/update"
)

type modalKind int

const (
	ModalNone modalKind = iota
	ModalGitHubAuth
	ModalQuickLaunch
	ModalCreateBranch
	ModalCreateTag
	ModalCreatePR
	ModalCreateIssue
	ModalComment
	ModalEditGHItem
	ModalStash
	ModalPush
	ModalSettings
	ModalThemePicker
	ModalLangPicker
	ModalAgentPicker
	ModalModelPicker
	ModalHelp
	ModalLicenses
	ModalAppFont
	ModalConfirm
	ModalSideBySideDiff
	ModalFilePreview
	ModalQuickPreview
	ModalGitError
	ModalMergeConflict
)

type modalHit struct {
	X1, X2 int // relative to modal content origin
	Y      int
	ID     string
}

type modalBtnSpec struct {
	ID       string
	Label    string
	Primary  bool
	Danger   bool
	Selected bool
}

type pushModalState struct {
	Mode           int // 0 = Normal Push, 1 = Push Tags Only
	ForceWithLease bool
	IncludeTags    bool
	Cursor         int // 0..3
}

type conflictModalSnapshot struct {
	Files          []git.ConflictFile
	Staged         []string
	TrackedPaths   map[string]bool
	Cursor         int
	Focus          int
	Scroll         int
	TreeOffset     int
	StagedOffset   int
	TreeExpanded   map[string]bool
	StagedExpanded map[string]bool
	HunkChoices    []git.ConflictHunkChoice
}

type confirmState struct {
	Title          string
	Message        string
	Danger         bool
	Action         string
	Payload        string
	Payload2       string
	Flag           bool
	Index          int
	Cursor         int // 0 = Confirm, 1 = Cancel
	ConflictFiles  []git.ConflictFile
	ConflictReturn *conflictModalSnapshot
}

type modalState struct {
	Kind                   modalKind
	Conflicts              []git.ConflictFile
	ConflictStaged         []string
	ConflictTrackedPaths   map[string]bool
	ConflictCursor         int
	ConflictFocus          int // 0 = file tree pane, 1 = diff body pane
	ConflictScroll         int
	ConflictTotal          int
	ConflictViewH          int
	ConflictTopY           int
	ConflictDiffX1         int
	ConflictSBRelX         int
	ConflictTreeOffset     int
	ConflictTreeTotal      int
	ConflictTreeH          int
	ConflictTreeW          int
	ConflictTreeExpanded   map[string]bool
	ConflictStagedOffset   int
	ConflictStagedTotal    int
	ConflictStagedTopY     int
	ConflictStagedH        int
	ConflictStagedExpanded map[string]bool
	ConflictHunkChoices    []git.ConflictHunkChoice

	// GitHub Auth modal (Quick Sign-In via gh CLI / PAT, or OAuth Device Flow)
	AuthTab       int // 0 = Quick Sign-In (gh CLI / Token), 1 = OAuth Device Flow
	AuthHasGHCLI  bool
	TokenInput    textinput.Model
	ClientIDInput textinput.Model
	DeviceCode    *github.DeviceCodeResponse
	AuthPolling   bool
	AuthError     string
	AuthCancel    context.CancelFunc

	// Quick Launch / Clone modal (with embedded interactive Folder Explorer)
	QLTab            int // 0 = Folder Explorer, 1 = Clone from GitHub
	QLPathInput      textinput.Model
	QLSearchInput    textinput.Model
	QLNewFolderMode  bool
	QLNewFolderInput textinput.Model
	QLBrowseDir      string
	QLBrowseEntries  []browseEntry
	QLBrowseCursor   int
	QLBrowseOffset   int
	QLLastBrowseIdx  int
	QLLastBrowseTime time.Time
	QLCursor         int
	QLOffset         int
	QLSnap           bool
	QLTopY           int
	QLViewH          int
	QLGHRepos        []github.Repo
	QLLoadingRepos   bool
	QLError          string

	// Create Branch modal
	BranchInput      textinput.Model
	BranchStartPoint string

	// Create Tag modal
	TagInput      textinput.Model
	TagMsgInput   textinput.Model
	TagTarget     string
	TagPushRemote bool
	TagFieldFocus int // 0=name, 1=message, 2=push checkbox

	// Create PR modal
	PRTitleInput textinput.Model
	PRBaseInput  textinput.Model
	PRBodyInput  textarea.Model
	PRDraft      bool
	PRFieldFocus int // 0=title, 1=base, 2=body

	// Create Issue modal
	IssueTitleInput textinput.Model
	IssueBodyInput  textarea.Model
	IssueFieldFocus int // 0=title, 1=body

	// Comment modal
	CommentTargetNumber int
	CommentTargetTitle  string
	CommentInput        textarea.Model

	// Edit Issue/PR modal
	EditTargetNumber int
	EditTargetIsPR   bool
	EditTitleInput   textinput.Model
	EditBodyInput    textarea.Model
	EditFieldFocus   int // 0=title, 1=body

	// Stash modal
	StashInput textinput.Model

	// Settings modal
	SettingsCursor int

	// Theme Picker modal
	ThemeCursor    int
	ThemeOffset    int
	ThemeSnap      bool
	ThemeTopY      int
	ThemeViewH     int
	ThemePrevName  string
	ThemePrevTrans bool

	// Language Picker modal
	LangCursor int
	LangOffset int
	LangSnap   bool
	LangTopY   int
	LangViewH  int

	// AI Agent Picker modal
	AgentCursor       int
	AgentSectionFocus int // 0=agents, 1=models
	AgentModelsGen    uint64
	Agents            []ai.AgentInfo

	// AI Model Picker modal
	ModelCursor   int
	ModelOffset   int
	ModelSnap     bool
	ModelTopY     int
	ModelViewH    int
	Models        []string
	ModelsLoading bool

	// Licenses modal
	LicensesOffset int
	LicensesTopY   int
	LicensesViewH  int
	LicensesTotal  int

	// App Font modal (standalone macOS app)
	FontNameInput  textinput.Model
	FontSizeInput  textinput.Model
	FontFieldFocus int // 0=name, 1=size

	// Push modal
	Push pushModalState

	// Confirm modal
	Confirm confirmState

	// Large Side-by-Side Diff, File Preview & Quick Preview modals
	SBSDiff      sideBySideDiffState
	FilePreview  filePreviewState
	QuickPreview quickPreviewState

	// Git Error modal
	ErrorTitle    string
	ErrorBody     string
	ErrorOffset   int
	ErrorTopY     int
	ErrorViewH    int
	ErrorTotal    int
	ErrorFocusBtn int // 0 = Fix with Assistant (when AI enabled), 1 = Close

	// Sub-modal navigation back to Settings / restoring hidden detail pane
	ReturnToSettings     bool
	RestoreDetailOnClose bool

	// Shared modal mouse hit regions (screen bounds & content-relative button hits)
	RelHits  []modalHit
	BoxX1    int
	BoxY1    int
	BoxX2    int
	BoxY2    int
	ContentX int
	ContentY int
}

func newModalState() modalState {
	tok := newUnifiedTextInput()
	tok.Placeholder = "ghp_... / github_pat_..."
	tok.EchoMode = textinput.EchoPassword
	tok.EchoCharacter = '•'
	tok.CharLimit = 200
	tok.Width = 46

	cid := newUnifiedTextInput()
	cid.Placeholder = "Ov23li... (GitHub OAuth App Client ID)"
	cid.CharLimit = 80
	cid.Width = 46

	qlPath := newUnifiedTextInput()
	qlPath.Prompt = "\ue5ff "
	qlPath.Placeholder = "/path/to/local/repo"
	qlPath.CharLimit = 256
	qlPath.Width = 54

	qlSearch := newUnifiedTextInput()
	qlSearch.Prompt = "⌕ "
	qlSearch.Placeholder = "Filter GitHub repositories..."
	qlSearch.CharLimit = 100
	qlSearch.Width = 54

	qlNewFolder := newUnifiedTextInput()
	qlNewFolder.Prompt = "+ "
	qlNewFolder.Placeholder = "New folder name..."
	qlNewFolder.CharLimit = 100
	qlNewFolder.Width = 54

	br := newUnifiedTextInput()
	br.Placeholder = "feature/my-new-branch"
	br.CharLimit = 120
	br.Width = 44

	tagName := newUnifiedTextInput()
	tagName.Placeholder = "v1.0.0"
	tagName.CharLimit = 120
	tagName.Width = 44

	tagMsg := newUnifiedTextInput()
	tagMsg.Placeholder = "Optional tag message..."
	tagMsg.CharLimit = 200
	tagMsg.Width = 44

	prTitle := newUnifiedTextInput()
	prTitle.Placeholder = "Pull request title"
	prTitle.CharLimit = 200
	prTitle.Width = 52

	prBase := newUnifiedTextInput()
	prBase.Placeholder = "main"
	prBase.CharLimit = 100
	prBase.Width = 52

	prBody := newUnifiedTextarea()
	prBody.Placeholder = "Describe your changes..."
	prBody.SetWidth(52)
	prBody.SetHeight(5)

	issueTitle := newUnifiedTextInput()
	issueTitle.Placeholder = "Issue title"
	issueTitle.CharLimit = 200
	issueTitle.Width = 52

	issueBody := newUnifiedTextarea()
	issueBody.Placeholder = "Describe the issue..."
	issueBody.SetWidth(52)
	issueBody.SetHeight(6)

	commentInput := newUnifiedTextarea()
	commentInput.Placeholder = "Write a comment..."
	commentInput.SetWidth(52)
	commentInput.SetHeight(5)

	editTitle := newUnifiedTextInput()
	editTitle.Placeholder = "Title"
	editTitle.CharLimit = 200
	editTitle.Width = 52

	editBody := newUnifiedTextarea()
	editBody.Placeholder = "Description..."
	editBody.SetWidth(52)
	editBody.SetHeight(6)

	stash := newUnifiedTextInput()
	stash.Placeholder = "Optional stash message..."
	stash.CharLimit = 120
	stash.Width = 44

	fontName := newUnifiedTextInput()
	fontName.Placeholder = "JetBrainsMono Nerd Font Mono"
	fontName.CharLimit = 120
	fontName.Width = 44

	fontSize := newUnifiedTextInput()
	fontSize.Placeholder = "13.5"
	fontSize.CharLimit = 10
	fontSize.Width = 16

	return modalState{
		Kind:             ModalNone,
		TokenInput:       tok,
		ClientIDInput:    cid,
		QLPathInput:      qlPath,
		QLSearchInput:    qlSearch,
		QLNewFolderInput: qlNewFolder,
		QLLastBrowseIdx:  -1,
		BranchInput:      br,
		TagInput:         tagName,
		TagMsgInput:      tagMsg,
		PRTitleInput:     prTitle,
		PRBaseInput:      prBase,
		PRBodyInput:      prBody,
		IssueTitleInput:  issueTitle,
		IssueBodyInput:   issueBody,
		CommentInput:     commentInput,
		EditTitleInput:   editTitle,
		EditBodyInput:    editBody,
		StashInput:       stash,
		FontNameInput:    fontName,
		FontSizeInput:    fontSize,
	}
}

func (m *App) closeModal() {
	if m.modal.AuthCancel != nil {
		m.modal.AuthCancel()
		m.modal.AuthCancel = nil
		m.authGen++
	} else if m.modal.AuthPolling || m.modal.Kind == ModalGitHubAuth {
		m.authGen++
	}
	m.modal.AuthPolling = false
	m.modal.DeviceCode = nil
	m.modal.AuthError = ""
	m.modal.QLError = ""
	m.modal.QLNewFolderMode = false
	m.modal.QLNewFolderInput.Blur()
	m.modal.QLLastBrowseIdx = -1
	m.modal.BranchStartPoint = ""
	m.modal.TagTarget = ""
	m.modal.TagPushRemote = false
	m.modal.TagFieldFocus = 0
	m.modal.LicensesOffset = 0
	m.modal.LicensesTopY = 0
	m.modal.LicensesViewH = 0
	m.modal.LicensesTotal = 0
	m.modal.FontFieldFocus = 0
	m.modal.ErrorTitle = ""
	m.modal.ErrorBody = ""
	m.modal.ErrorOffset = 0
	m.modal.ErrorTopY = 0
	m.modal.ErrorViewH = 0
	m.modal.ErrorTotal = 0
	m.modal.ErrorFocusBtn = 0
	m.modal.ConflictFocus = 0
	m.modal.ConflictScroll = 0
	m.modal.ConflictTotal = 0
	m.modal.ConflictViewH = 0
	m.modal.ConflictTopY = 0
	m.modal.ConflictDiffX1 = 0
	m.modal.ConflictSBRelX = 0
	m.modal.ConflictTreeOffset = 0
	m.modal.ConflictTreeTotal = 0
	m.modal.ConflictTreeH = 0
	m.modal.ConflictTreeW = 0
	m.modal.ConflictTreeExpanded = nil
	m.modal.ConflictStaged = nil
	m.modal.ConflictTrackedPaths = nil
	m.modal.ConflictStagedOffset = 0
	m.modal.ConflictStagedTotal = 0
	m.modal.ConflictStagedTopY = 0
	m.modal.ConflictStagedH = 0
	m.modal.ConflictStagedExpanded = nil
	m.modal.ConflictHunkChoices = nil
	m.modal.Confirm = confirmState{}
	m.modal.ReturnToSettings = false
	m.settingsAutoFetchOpen = false
	if m.modal.RestoreDetailOnClose {
		m.modal.RestoreDetailOnClose = false
		m.setDetailHidden(false)
	}
	m.modal.Kind = ModalNone
	m.hoverTooltip = tooltipState{}
	m.modal.TokenInput.Blur()
	m.modal.ClientIDInput.Blur()
	m.modal.QLPathInput.Blur()
	m.modal.QLSearchInput.Blur()
	m.modal.BranchInput.Blur()
	m.modal.TagInput.Blur()
	m.modal.TagMsgInput.Blur()
	m.modal.PRTitleInput.Blur()
	m.modal.PRBaseInput.Blur()
	m.modal.PRBodyInput.Blur()
	m.modal.IssueTitleInput.Blur()
	m.modal.IssueBodyInput.Blur()
	m.modal.CommentInput.Blur()
	m.modal.EditTitleInput.Blur()
	m.modal.EditBodyInput.Blur()
	m.modal.StashInput.Blur()
	m.modal.FontNameInput.Blur()
	m.modal.FontSizeInput.Blur()
	m.aiChat.Input.Blur()
}

func (m *App) resolvedGitHubClientID() string {
	if m.cfg != nil && strings.TrimSpace(m.cfg.GitHub.ClientID) != "" {
		return strings.TrimSpace(m.cfg.GitHub.ClientID)
	}
	return config.DefaultClientID()
}

func (m *App) loadQLBrowseDir(dir string) {
	resolved, entries := readBrowseDirEntries(dir)
	m.modal.QLBrowseDir = resolved
	m.modal.QLBrowseEntries = entries
	m.modal.QLBrowseCursor = 0
	m.modal.QLBrowseOffset = 0
}

// overlayAt composites overlay onto base at (startX, startY) using ANSI-aware slicing,
// leaving the surrounding workspace completely visible.
func overlayAt(base, overlay string, startX, startY, width, height int) (string, int, int, int, int) {
	if width <= 0 || height <= 0 {
		return base, 0, 0, 0, 0
	}
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < height {
		baseLines = append(baseLines, "")
	}
	overLines := strings.Split(overlay, "\n")
	overH := len(overLines)
	overW := lipgloss.Width(overlay)

	if startX+overW > width {
		startX = max(0, width-overW)
	}
	if startY+overH > height {
		startY = max(0, height-overH)
	}
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	for i, oLine := range overLines {
		y := startY + i
		if y < 0 || y >= len(baseLines) {
			continue
		}
		bLine := baseLines[y]
		oW := ansi.StringWidth(oLine)
		left := ansi.Truncate(ansi.Cut(bLine, 0, startX), startX, "")
		if lw := ansi.StringWidth(left); lw < startX {
			left += surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", startX-lw))
		}
		rightStart := startX + oW
		right := ansi.Cut(bLine, rightStart, width)
		wantRightW := max(0, width-rightStart)
		if rw := ansi.StringWidth(right); rw > wantRightW {
			right = ansi.Cut(bLine, rightStart+(rw-wantRightW), width)
			if rw2 := ansi.StringWidth(right); rw2 < wantRightW {
				right = surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", wantRightW-rw2)) + right
			}
		}
		baseLines[y] = left + "\x1b[0m" + oLine + "\x1b[0m" + right
	}
	return strings.Join(baseLines[:height], "\n"), startX, startY, startX + overW, startY + overH
}

func overlayCenter(base, overlay string, width, height int) (string, int, int, int, int) {
	overLines := strings.Split(overlay, "\n")
	overH := len(overLines)
	overW := lipgloss.Width(overlay)
	startY := max(0, (height-overH)/2)
	startX := max(0, (width-overW)/2)
	return overlayAt(base, overlay, startX, startY, width, height)
}

func (m *App) modalInnerWidthForKind() int {
	var boxW int
	switch m.modal.Kind {
	case ModalConfirm:
		want := lipgloss.Width(m.modal.Confirm.Title) + 12
		for _, ln := range strings.Split(m.modal.Confirm.Message, "\n") {
			if w := lipgloss.Width(ln) + 8; w > want {
				want = w
			}
		}
		boxW = clamp(want, 42, 54)
	case ModalCreateBranch, ModalCreateTag, ModalStash, ModalPush, ModalThemePicker, ModalLangPicker, ModalModelPicker, ModalSettings, ModalAppFont:
		boxW = clamp(m.width-6, 44, 52)
	case ModalAgentPicker:
		boxW = clamp(m.width-6, 56, 72)
	case ModalLicenses, ModalGitError:
		boxW = clamp(m.width-6, 56, 74)
	case ModalSideBySideDiff, ModalFilePreview, ModalQuickPreview:
		boxW = clamp((m.width*92)/100, 48, max(48, m.width-4))
	case ModalMergeConflict:
		boxW = clamp((m.width*92)/100, 72, max(72, m.width-4))
	default:
		// ModalGitHubAuth, ModalQuickLaunch, ModalCreatePR, ModalCreateIssue, ModalHelp
		boxW = clamp(m.width-6, 56, 66)
	}
	if boxW > m.width-4 {
		boxW = max(28, m.width-4)
	}
	return max(24, boxW-4) // 2 border + 2 horizontal Padding(0, 1)
}

func (m *App) modalCancelHitID() string {
	if m.modal.ReturnToSettings {
		return "modal:back"
	}
	return "modal:close"
}

func (m *App) renderModalBackBtn() (btn string, sep string, totalW int) {
	if !m.modal.ReturnToSettings {
		return "", "", 0
	}
	backBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorText).
		Bold(true).
		Render(" ← ")
	sepSp := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
	btnW := lipgloss.Width(backBtn)
	m.modal.RelHits = append(m.modal.RelHits, modalHit{
		X1: 0,
		X2: btnW,
		Y:  0,
		ID: "modal:back",
	})
	return backBtn, sepSp, btnW + lipgloss.Width(sepSp)
}

func (m *App) renderModalHeader(title string, titleStyle lipgloss.Style, innerW int) string {
	backBtn, backSep, backW := m.renderModalBackBtn()
	closeLbl := " ✕ "
	closeBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorTextMuted).
		Render(closeLbl)
	closeW := lipgloss.Width(closeBtn)
	maxT := max(8, innerW-backW-closeW-2)
	titleStr := titleStyle.Background(ColorSidebarBg).Render(truncateText(title, maxT))
	gapW := innerW - backW - lipgloss.Width(titleStr) - closeW
	if gapW < 1 {
		gapW = 1
	}
	gap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	m.modal.RelHits = append(m.modal.RelHits, modalHit{
		X1: innerW - closeW,
		X2: innerW,
		Y:  0,
		ID: "modal:close",
	})
	return backBtn + backSep + titleStr + gap + closeBtn
}

func (m *App) openConfirm(title, message string, danger bool, action, payload, payload2 string, flag bool, index int) {
	m.closeModal()
	cursor := 0
	if danger {
		cursor = 1
	}
	m.modal.Kind = ModalConfirm
	m.modal.Confirm = confirmState{
		Title:    title,
		Message:  message,
		Danger:   danger,
		Action:   action,
		Payload:  payload,
		Payload2: payload2,
		Flag:     flag,
		Index:    index,
		Cursor:   cursor,
	}
}

func (m *App) renderModalOverlay(bgView string) string {
	if m.modal.Kind == ModalNone {
		return bgView
	}
	if m.modal.Kind == ModalConfirm && m.modal.Confirm.ConflictReturn != nil {
		bgView = m.renderConflictSnapshotOverlay(bgView, m.modal.Confirm.ConflictReturn)
	}
	return m.renderSingleModalOverlay(bgView)
}

func (m *App) renderConflictSnapshotOverlay(bgView string, snap *conflictModalSnapshot) string {
	if snap == nil {
		return bgView
	}
	saved := m.modal
	m.modal.RelHits = nil
	m.applyConflictSnapshot(snap)
	out := m.renderSingleModalOverlay(bgView)
	m.modal = saved
	return out
}

func (m *App) renderSingleModalOverlay(bgView string) string {
	if m.modal.Kind == ModalNone {
		return bgView
	}

	m.modal.RelHits = m.modal.RelHits[:0]
	innerW := m.modalInnerWidthForKind()

	var content string
	switch m.modal.Kind {
	case ModalGitHubAuth:
		content = m.renderGitHubAuthModal(innerW)
	case ModalQuickLaunch:
		content = m.renderQuickLaunchModal(innerW)
	case ModalCreateBranch:
		content = m.renderCreateBranchModal(innerW)
	case ModalCreateTag:
		content = m.renderCreateTagModal(innerW)
	case ModalCreatePR:
		content = m.renderCreatePRModal(innerW)
	case ModalCreateIssue:
		content = m.renderCreateIssueModal(innerW)
	case ModalComment:
		content = m.renderCommentModal(innerW)
	case ModalEditGHItem:
		content = m.renderEditGHItemModal(innerW)
	case ModalStash:
		content = m.renderStashModal(innerW)
	case ModalPush:
		content = m.renderPushModal(innerW)
	case ModalSettings:
		content = m.renderSettingsModal(innerW)
	case ModalThemePicker:
		content = m.renderThemePickerModal(innerW)
	case ModalLangPicker:
		content = m.renderLangPickerModal(innerW)
	case ModalAgentPicker:
		content = m.renderAgentPickerModal(innerW)
	case ModalModelPicker:
		content = m.renderModelPickerModal(innerW)
	case ModalHelp:
		content = m.renderHelpModal(innerW)
	case ModalLicenses:
		content = m.renderLicensesModal(innerW)
	case ModalAppFont:
		content = m.renderAppFontModal(innerW)
	case ModalConfirm:
		content = m.renderConfirmModal(innerW)
	case ModalSideBySideDiff:
		innerH := clamp((m.height*86)/100-4, 12, max(12, m.height-6))
		content = m.renderSideBySideDiffModal(innerW, innerH)
	case ModalFilePreview:
		innerH := clamp((m.height*86)/100-4, 12, max(12, m.height-6))
		content = m.renderFilePreviewModal(innerW, innerH)
	case ModalQuickPreview:
		innerH := clamp((m.height*86)/100-4, 12, max(12, m.height-6))
		content = m.renderQuickPreviewModal(innerW, innerH)
	case ModalGitError:
		content = m.renderGitErrorModal(innerW)
	case ModalMergeConflict:
		boxH := clamp((m.height*86)/100, 18, max(18, m.height-4))
		if boxH > m.height-2 {
			boxH = max(8, m.height-2)
		}
		innerH := max(6, boxH-2)
		content = m.renderMergeConflictModal(innerW, innerH)
	}

	// Paint every line of modal content to exact solid ColorSidebarBg width so background never bleeds through.
	rawLines := strings.Split(content, "\n")
	contentW := innerW
	for _, l := range rawLines {
		if w := lipgloss.Width(l); w > contentW {
			contentW = w
		}
	}
	if contentW > m.width-4 {
		contentW = max(24, m.width-4)
	}
	solidLines := make([]string, len(rawLines))
	for i, l := range rawLines {
		solidLines[i] = padStyledRight(l, contentW, ColorSidebarBg)
	}
	solidContent := strings.Join(solidLines, "\n")

	borderFg := ColorBorderActive
	if (m.modal.Kind == ModalConfirm && m.modal.Confirm.Danger) ||
		(m.modal.Kind == ModalPush && m.modal.Push.Mode == 0 && m.modal.Push.ForceWithLease) ||
		m.modal.Kind == ModalGitError {
		borderFg = ColorRed
	}
	boxSt := lipgloss.NewStyle().
		Background(ColorSidebarBg).
		Foreground(ColorText).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderFg).
		BorderBackground(ColorSidebarBg).
		Padding(0, 1)

	box := boxSt.Render(solidContent)
	out, x1, y1, x2, y2 := overlayCenter(bgView, box, m.width, m.height)
	m.modal.BoxX1 = x1
	m.modal.BoxY1 = y1
	m.modal.BoxX2 = x2
	m.modal.BoxY2 = y2
	// 1-cell border + Padding(0, 1)
	m.modal.ContentX = x1 + 2
	m.modal.ContentY = y1 + 1
	if m.modal.Kind == ModalMergeConflict {
		m.modal.ConflictDiffX1 = m.modal.ContentX + m.modal.ConflictTreeW + 1
	}
	return out
}

func (m *App) modalDashDiv(innerW int) string {
	return lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render(strings.Repeat("╌", max(1, innerW)))
}

func renderModalScrollbar(viewH, total, offset int) []string {
	raw := renderScrollbarOn(viewH, total, offset, viewH, ColorSidebarBg)
	return raw
}

func renderModalInputBox(ti *textinput.Model, prompt, placeholder string, innerW int) []string {
	return renderModalInputBoxFocus(ti, prompt, placeholder, innerW, true)
}

func scrollTextarea(ta *textarea.Model, delta int) {
	if ta == nil || delta == 0 {
		return
	}
	steps := delta
	up := false
	if steps < 0 {
		steps = -steps
		up = true
	}
	for i := 0; i < steps; i++ {
		if up {
			ta.CursorUp()
		} else {
			ta.CursorDown()
		}
	}
}

func renderModalInputBoxFocus(ti *textinput.Model, prompt, placeholder string, innerW int, focused bool) []string {
	ti.Prompt = prompt
	if placeholder != "" {
		ti.Placeholder = placeholder
	}
	inputBg := ColorPanelHeaderBg
	ti.PromptStyle = surfaceStyle(ColorBlue, inputBg).Bold(true)
	ti.TextStyle = surfaceStyle(ColorTextBright, inputBg)
	ti.PlaceholderStyle = surfaceStyle(ColorTextMuted, inputBg)
	ti.Cursor.Style = surfaceStyle(ColorTextBright, inputBg)

	bColor := ColorBorder
	if focused {
		bColor = ColorBorderActive
	}
	boxInnerW := max(10, innerW-2)
	ti.Width = max(6, boxInnerW-lipgloss.Width(prompt)-3)
	inner := paintOpaqueBg(" "+ti.View(), inputBg)
	if !TransparentMode {
		inner = padStyledRight(inner, boxInnerW, inputBg)
	}
	boxSt := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(bColor).
		Width(boxInnerW)
	if !TransparentMode {
		boxSt = boxSt.Background(inputBg).BorderBackground(ColorSidebarBg)
	}
	box := boxSt.Render(inner)
	raw := strings.Split(box, "\n")
	out := make([]string, len(raw))
	for i, bl := range raw {
		out[i] = padStyledRight(bl, innerW, ColorSidebarBg)
	}
	return out
}

func renderModalTextareaBox(ta *textarea.Model, innerW int, focused bool) []string {
	bColor := ColorBorder
	if focused {
		bColor = ColorBorderActive
	}
	inputBg := ColorPanelHeaderBg
	boxInnerW := max(10, innerW-2)
	innerAreaW := max(8, boxInnerW-2)
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.SetWidth(innerAreaW)
	for _, st := range []*textarea.Style{&ta.FocusedStyle, &ta.BlurredStyle} {
		if TransparentMode {
			st.Base = lipgloss.NewStyle().Foreground(ColorText)
			st.Text = lipgloss.NewStyle().Foreground(ColorTextBright)
			st.Placeholder = lipgloss.NewStyle().Foreground(ColorTextMuted)
			st.CursorLine = lipgloss.NewStyle()
			st.EndOfBuffer = lipgloss.NewStyle()
			st.Prompt = lipgloss.NewStyle()
		} else {
			st.Base = lipgloss.NewStyle().Background(inputBg).Foreground(ColorText)
			st.Text = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextBright)
			st.Placeholder = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextMuted)
			st.CursorLine = lipgloss.NewStyle().Background(inputBg)
			st.EndOfBuffer = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextDim)
			st.Prompt = lipgloss.NewStyle().Background(inputBg)
		}
	}

	rawBody := paintOpaqueBg(ta.View(), inputBg)
	if !TransparentMode {
		bRawLines := strings.Split(rawBody, "\n")
		for bi, bl := range bRawLines {
			bRawLines[bi] = padStyledRight(bl, innerAreaW, inputBg)
		}
		rawBody = strings.Join(bRawLines, "\n")
	}
	boxSt := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(bColor).
		Width(boxInnerW).
		Padding(0, 1)
	if !TransparentMode {
		boxSt = boxSt.Background(inputBg).BorderBackground(ColorSidebarBg)
	}
	box := boxSt.Render(rawBody)
	raw := strings.Split(box, "\n")
	out := make([]string, len(raw))
	for i, bl := range raw {
		out[i] = padStyledRight(bl, innerW, ColorSidebarBg)
	}
	return out
}

func (m *App) appendModalFooterRight(lines *[]string, innerW int, leftBtn *modalBtnSpec, btns []modalBtnSpec) {
	*lines = append(*lines, m.modalDashDiv(innerW))
	rendered := make([]string, len(btns))
	widths := make([]int, len(btns))
	totalRightW := 0
	for i, btn := range btns {
		bg := ColorButtonBg
		fg := ColorButtonFg
		bold := false
		if btn.Selected || btn.Primary {
			bg = ColorSelectionBg
			fg = ColorSelectionFg
			bold = true
		}
		if btn.Danger {
			if btn.Selected || btn.Primary {
				bg = ColorRed
				fg = ColorSelectionFg
				bold = true
			} else {
				fg = ColorRed
			}
		}
		rendered[i] = lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(bold).Padding(0, 2).Render(btn.Label)
		widths[i] = lipgloss.Width(rendered[i])
		totalRightW += widths[i]
	}

	footerY := len(*lines)
	leftStr := ""
	leftW := 0
	if leftBtn != nil && leftBtn.Label != "" {
		bg := ColorButtonBg
		fg := ColorBlue
		if leftBtn.Primary {
			bg = ColorSelectionBg
			fg = ColorSelectionFg
		}
		leftStr = lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(true).Padding(0, 1).Render(leftBtn.Label)
		leftW = lipgloss.Width(leftStr)
		if leftBtn.ID != "" {
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: 0,
				X2: leftW,
				Y:  footerY,
				ID: leftBtn.ID,
			})
		}
	}

	gapW := max(1, innerW-leftW-totalRightW)
	gap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	curX := leftW + gapW
	var row strings.Builder
	row.WriteString(leftStr)
	row.WriteString(gap)
	for i, btn := range btns {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: curX,
			X2: curX + widths[i],
			Y:  footerY,
			ID: btn.ID,
		})
		row.WriteString(rendered[i])
		curX += widths[i]
	}
	*lines = append(*lines, padStyledRight(row.String(), innerW, ColorSidebarBg))
}

func (m *App) ghAuthText(key string) string {
	lang := m.tr.Lang
	switch lang {
	case "ko":
		switch key {
		case "tab_quick":
			return "⚡ 빠른 로그인"
		case "cli_btn":
			return "⚡ GitHub CLI (gh)에서 바로 로그인"
		case "cli_hint":
			return "이미 터미널에 gh가 로그인되어 있으면 클릭 한 번으로 완료됩니다."
		case "pat_label":
			return "또는 Personal Access Token 붙여넣기:"
		case "pat_create_btn":
			return "↗ 토큰 만들기 (github.com)"
		case "pat_login_btn":
			return "✓ 토큰으로 로그인"
		case "pat_empty":
			return "GitHub Personal Access Token을 입력하세요."
		case "tab_hint":
			return "[Tab] 로그인 방식 전환   [Enter] 로그인   [Esc] 취소"
		}
	case "ja":
		switch key {
		case "tab_quick":
			return "⚡ クイックログイン"
		case "cli_btn":
			return "⚡ GitHub CLI (gh) でそのままログイン"
		case "cli_hint":
			return "gh CLI でログイン済みならワンクリックで完了します。"
		case "pat_label":
			return "または Personal Access Token を貼り付け:"
		case "pat_create_btn":
			return "↗ トークン作成 (github.com)"
		case "pat_login_btn":
			return "✓ トークンでログイン"
		case "pat_empty":
			return "GitHub Personal Access Token を入力してください。"
		case "tab_hint":
			return "[Tab] 方式切替   [Enter] ログイン   [Esc] キャンセル"
		}
	case "zh-CN":
		switch key {
		case "tab_quick":
			return "⚡ 快速登录"
		case "cli_btn":
			return "⚡ 通过 GitHub CLI (gh) 一键登录"
		case "cli_hint":
			return "如果终端已登录 gh CLI，点击一次即可完成授权。"
		case "pat_label":
			return "或粘贴 Personal Access Token："
		case "pat_create_btn":
			return "↗ 创建令牌 (github.com)"
		case "pat_login_btn":
			return "✓ 使用令牌登录"
		case "pat_empty":
			return "请输入 GitHub Personal Access Token。"
		case "tab_hint":
			return "[Tab] 切换方式   [Enter] 登录   [Esc] 取消"
		}
	case "es":
		switch key {
		case "tab_quick":
			return "⚡ Acceso rápido"
		case "cli_btn":
			return "⚡ Iniciar sesión con GitHub CLI (gh)"
		case "cli_hint":
			return "Si ya iniciaste sesión con gh en la terminal, basta un clic."
		case "pat_label":
			return "O pega un Personal Access Token:"
		case "pat_create_btn":
			return "↗ Crear token (github.com)"
		case "pat_login_btn":
			return "✓ Iniciar sesión con token"
		case "pat_empty":
			return "Introduce un GitHub Personal Access Token."
		case "tab_hint":
			return "[Tab] Cambiar método   [Enter] Entrar   [Esc] Cancelar"
		}
	case "fr":
		switch key {
		case "tab_quick":
			return "⚡ Connexion rapide"
		case "cli_btn":
			return "⚡ Se connecter via GitHub CLI (gh)"
		case "cli_hint":
			return "Connexion en un clic si gh est déjà authentifié."
		case "pat_label":
			return "Ou collez un Personal Access Token :"
		case "pat_create_btn":
			return "↗ Créer un token (github.com)"
		case "pat_login_btn":
			return "✓ Connexion par token"
		case "pat_empty":
			return "Veuillez saisir un GitHub Personal Access Token."
		case "tab_hint":
			return "[Tab] Changer de mode   [Enter] Valider   [Esc] Annuler"
		}
	case "de":
		switch key {
		case "tab_quick":
			return "⚡ Schnellanmeldung"
		case "cli_btn":
			return "⚡ Mit GitHub CLI (gh) anmelden"
		case "cli_hint":
			return "Ein Klick genügt, wenn gh bereits angemeldet ist."
		case "pat_label":
			return "Oder Personal Access Token einfügen:"
		case "pat_create_btn":
			return "↗ Token erstellen (github.com)"
		case "pat_login_btn":
			return "✓ Mit Token anmelden"
		case "pat_empty":
			return "Bitte gib ein GitHub Personal Access Token ein."
		case "tab_hint":
			return "[Tab] Methode wechseln   [Enter] Anmelden   [Esc] Abbrechen"
		}
	}
	switch key {
	case "tab_quick":
		return "⚡ Quick Sign-In"
	case "cli_btn":
		return "⚡ Sign in via GitHub CLI (gh)"
	case "cli_hint":
		return "1-click sign-in using your active `gh auth login` session."
	case "pat_label":
		return "Or paste a Personal Access Token:"
	case "pat_create_btn":
		return "↗ Create Token (github.com)"
	case "pat_login_btn":
		return "✓ Sign in with Token"
	case "pat_empty":
		return "Please enter a GitHub Personal Access Token."
	case "tab_hint":
		return "[Tab] Switch Method   [Enter] Sign In   [Esc] Cancel"
	}
	return key
}

func (m *App) renderGitHubAuthModal(innerW int) string {
	lines := make([]string, 0, 20)

	appendBlank := func() {
		lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	}
	appendWrapped := func(text string, fg lipgloss.Color, bold bool) {
		for _, wl := range wrapPlainLines(text, max(16, innerW-4)) {
			st := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(fg).Bold(bold)
			lines = append(lines, padStyledRight(st.Render("  "+wl), innerW, ColorSidebarBg))
		}
	}
	appendFooterRight := func(leftBtn *modalBtnSpec, btns []modalBtnSpec) {
		m.appendModalFooterRight(&lines, innerW, leftBtn, btns)
	}

	if m.cfg != nil && m.cfg.GitHub.AccessToken != "" && m.cfg.GitHub.Username != "" {
		lines = append(lines, m.renderModalHeader("● "+m.tr.ModalGHTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
		appendBlank()
		appendWrapped(m.tr.ModalGHSignedIn, ColorGreen, true)
		appendBlank()
		appendWrapped("  @"+m.cfg.GitHub.Username, ColorTextBright, true)
		if m.cfg.GitHub.Name != "" {
			appendWrapped("  "+m.cfg.GitHub.Name, ColorText, false)
		}
		if m.cfg.GitHub.Email != "" {
			appendWrapped("  "+m.cfg.GitHub.Email, ColorTextMuted, false)
		}
		appendBlank()
		appendFooterRight(nil, []modalBtnSpec{
			{ID: "gh:signout", Label: m.tr.BtnSignOut, Danger: true},
			{ID: m.modalCancelHitID(), Label: m.tr.BtnClose, Primary: true},
		})
		return strings.Join(lines, "\n")
	}

	renderTab := func(label string, active bool) string {
		if active {
			return lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Padding(0, 1).
				Render(label)
		}
		return lipgloss.NewStyle().
			Background(ColorSidebarBg).
			Foreground(ColorTextMuted).
			Padding(0, 1).
			Render(label)
	}
	backBtn, backSep, backW := m.renderModalBackBtn()
	tab0 := renderTab(m.ghAuthText("tab_quick"), m.modal.AuthTab == 0)
	tab1 := renderTab("OAuth Device Flow", m.modal.AuthTab == 1)
	closeBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorTextMuted).
		Render(" ✕ ")
	t0W := lipgloss.Width(tab0)
	t1W := lipgloss.Width(tab1)
	closeW := lipgloss.Width(closeBtn)
	sepSp := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
	m.modal.RelHits = append(m.modal.RelHits,
		modalHit{X1: backW, X2: backW + t0W, Y: 0, ID: "gh:tab:0"},
		modalHit{X1: backW + t0W + 1, X2: backW + t0W + 1 + t1W, Y: 0, ID: "gh:tab:1"},
		modalHit{X1: innerW - closeW, X2: innerW, Y: 0, ID: "modal:close"},
	)
	hdrLeft := backBtn + backSep + tab0 + sepSp + tab1
	hdrGapW := max(1, innerW-lipgloss.Width(hdrLeft)-closeW)
	hdrRow := hdrLeft + lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", hdrGapW)) + closeBtn
	lines = append(lines, hdrRow, m.modalDashDiv(innerW))

	if m.modal.AuthError != "" {
		appendBlank()
		appendWrapped(m.modal.AuthError, ColorRed, false)
	}

	if m.modal.AuthTab == 0 {
		if m.modal.AuthPolling {
			appendBlank()
			pollLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(fmt.Sprintf("  %s %s", m.spinner.View(), m.tr.ModalGHWaiting))
			lines = append(lines, padStyledRight(pollLine, innerW, ColorSidebarBg))
			appendBlank()
			appendFooterRight(nil, []modalBtnSpec{
				{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
			})
			return strings.Join(lines, "\n")
		}

		if m.modal.AuthHasGHCLI {
			appendBlank()
			cliBtn := lipgloss.NewStyle().
				Background(ColorSelectionBg).
				Foreground(ColorSelectionFg).
				Bold(true).
				Padding(0, 2).
				Render(m.ghAuthText("cli_btn"))
			cliY := len(lines)
			cliW := lipgloss.Width(cliBtn)
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: 2,
				X2: 2 + cliW,
				Y:  cliY,
				ID: "gh:import_cli",
			})
			lines = append(lines, padStyledRight(lipgloss.NewStyle().Background(ColorSidebarBg).Render("  ")+cliBtn, innerW, ColorSidebarBg))
			appendWrapped(m.ghAuthText("cli_hint"), ColorTextDim, false)
			appendBlank()
			lines = append(lines, m.modalDashDiv(innerW))
		}

		appendBlank()
		appendWrapped(m.ghAuthText("pat_label"), ColorTextBright, true)
		lines = append(lines, renderModalInputBox(&m.modal.TokenInput, "⚿ ", "ghp_... / github_pat_...", innerW)...)
		appendBlank()
		appendWrapped(m.ghAuthText("tab_hint"), ColorTextDim, false)
		appendBlank()

		appendFooterRight(&modalBtnSpec{
			ID:    "gh:open_pat_url",
			Label: m.ghAuthText("pat_create_btn"),
		}, []modalBtnSpec{
			{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
			{ID: "gh:login_pat", Label: m.ghAuthText("pat_login_btn"), Primary: !m.modal.AuthHasGHCLI},
		})
		return strings.Join(lines, "\n")
	}

	if m.modal.DeviceCode != nil {
		appendBlank()
		appendWrapped(m.tr.ModalGHCodePrompt, ColorTextMuted, false)
		appendBlank()

		codeBox := lipgloss.NewStyle().
			Background(ColorSelectionBg).
			Foreground(ColorSelectionFg).
			Bold(true).
			Padding(0, 3).
			Render(m.modal.DeviceCode.UserCode)
		lines = append(lines, padStyledRight(lipgloss.NewStyle().Background(ColorSidebarBg).Render("    ")+codeBox, innerW, ColorSidebarBg))
		appendBlank()

		urlLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  URL: ") +
			lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Underline(true).Render(truncateText(m.modal.DeviceCode.VerificationURI, max(12, innerW-10)))
		lines = append(lines, padStyledRight(urlLine, innerW, ColorSidebarBg))

		if m.modal.AuthPolling {
			appendBlank()
			pollLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(fmt.Sprintf("  %s %s", m.spinner.View(), m.tr.ModalGHWaiting))
			lines = append(lines, padStyledRight(pollLine, innerW, ColorSidebarBg))
		}
		appendBlank()
		appendFooterRight(nil, []modalBtnSpec{
			{ID: "gh:copy_code", Label: m.tr.ModalGHCopyCode},
			{ID: "gh:open_device", Label: m.tr.ModalGHOpenDevice, Primary: true},
			{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		})
		return strings.Join(lines, "\n")
	}

	if m.modal.AuthPolling {
		appendBlank()
		pollLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(fmt.Sprintf("  %s %s", m.spinner.View(), m.tr.ModalGHWaiting))
		lines = append(lines, padStyledRight(pollLine, innerW, ColorSidebarBg))
		appendBlank()
		appendFooterRight(nil, []modalBtnSpec{
			{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		})
		return strings.Join(lines, "\n")
	}

	appendBlank()
	appendWrapped(m.tr.ModalGHNoClientID, ColorTextMuted, false)
	appendWrapped(m.tr.ModalGHClientHint1, ColorTextDim, false)
	appendWrapped(m.tr.ModalGHClientHint2, ColorTextDim, false)
	appendBlank()

	setupBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorBlue).
		Bold(true).
		Padding(0, 2).
		Render(m.tr.ModalGHOpenSetup)
	setupY := len(lines)
	setupW := lipgloss.Width(setupBtn)
	m.modal.RelHits = append(m.modal.RelHits, modalHit{
		X1: 2,
		X2: 2 + setupW,
		Y:  setupY,
		ID: "gh:open_dev_settings",
	})
	lines = append(lines, padStyledRight(lipgloss.NewStyle().Background(ColorSidebarBg).Render("  ")+setupBtn, innerW, ColorSidebarBg))
	appendBlank()

	appendWrapped(m.tr.ModalGHClientLabel, ColorTextBright, true)
	lines = append(lines, renderModalInputBox(&m.modal.ClientIDInput, "● ", "Ov23li...", innerW)...)
	appendBlank()

	appendFooterRight(nil, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		{ID: "gh:start", Label: m.tr.ModalGHStartLogin, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderQuickLaunchModal(innerW int) string {
	stripNumPrefix := func(s string) string {
		s = strings.TrimSpace(s)
		for _, pfx := range []string{"1. ", "2. "} {
			if strings.HasPrefix(s, pfx) {
				return strings.TrimSpace(strings.TrimPrefix(s, pfx))
			}
		}
		return s
	}

	localLbl := "\ue5ff " + stripNumPrefix(m.tr.ModalQLTabLocal)
	ghLbl := "☁ " + stripNumPrefix(m.tr.ModalQLTabGitHub)

	renderTab := func(label string, active bool) string {
		if active {
			return lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Padding(0, 1).
				Render(label)
		}
		return lipgloss.NewStyle().
			Background(ColorSidebarBg).
			Foreground(ColorTextMuted).
			Padding(0, 1).
			Render(label)
	}

	tab0 := renderTab(localLbl, m.modal.QLTab == 0)
	tab1 := renderTab(ghLbl, m.modal.QLTab == 1)
	closeBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorTextMuted).
		Render(" ✕ ")

	t0W := lipgloss.Width(tab0)
	t1W := lipgloss.Width(tab1)
	closeW := lipgloss.Width(closeBtn)
	sepSp := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")

	backBtn, backSep, backW := m.renderModalBackBtn()
	hdrLeft := backBtn + backSep + tab0 + sepSp + tab1
	m.modal.RelHits = append(m.modal.RelHits,
		modalHit{X1: backW, X2: backW + t0W, Y: 0, ID: "ql:tab0"},
		modalHit{X1: backW + t0W + 1, X2: backW + t0W + 1 + t1W, Y: 0, ID: "ql:tab1"},
		modalHit{X1: innerW - closeW, X2: innerW, Y: 0, ID: "modal:close"},
	)

	hdrGapW := max(1, innerW-lipgloss.Width(hdrLeft)-closeW)
	hdrRow := hdrLeft + lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", hdrGapW)) + closeBtn
	dashDiv := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render(strings.Repeat("╌", max(1, innerW)))

	lines := make([]string, 0, 20)
	lines = append(lines, hdrRow, dashDiv)

	if m.modal.QLError != "" {
		errLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorRed).Render("  " + truncateText(m.modal.QLError, max(12, innerW-4)))
		lines = append(lines, padStyledRight(errLine, innerW, ColorSidebarBg))
	}

	renderInputBox := func(ti *textinput.Model, prompt, placeholder string) {
		lines = append(lines, renderModalInputBox(ti, prompt, placeholder, innerW)...)
	}

	renderModalSB := renderModalScrollbar

	renderFooterBar := func(leftActionID, leftText, submitLabel string, showSubmit, showNewFolder bool) {
		lines = append(lines, dashDiv)
		cancelID := "modal:close"
		submitID := "ql:submit"
		if m.modal.QLNewFolderMode {
			cancelID = "ql:new_folder_cancel"
			submitID = "ql:new_folder_create"
		}
		cancelBtn := lipgloss.NewStyle().
			Background(ColorButtonBg).
			Foreground(ColorButtonFg).
			Padding(0, 2).
			Render(m.tr.ConfirmCancelBtn)
		cancelW := lipgloss.Width(cancelBtn)

		var submitBtn string
		submitW := 0
		if showSubmit {
			submitBtn = lipgloss.NewStyle().
				Background(ColorSelectionBg).
				Foreground(ColorSelectionFg).
				Bold(true).
				Padding(0, 2).
				Render(submitLabel)
			submitW = lipgloss.Width(submitBtn)
		}

		rightW := cancelW
		if showSubmit {
			rightW += submitW
		}

		var newFolderBtn string
		newFolderW := 0
		if showNewFolder {
			nfLbl := "+ New Folder"
			switch m.tr.Lang {
			case "ko":
				nfLbl = "+ 새 폴더"
			case "ja":
				nfLbl = "+ 新規フォルダ"
			case "zh-CN", "zh-TW":
				nfLbl = "+ 新建文件夹"
			}
			newFolderBtn = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorBlue).
				Bold(true).
				Padding(0, 1).
				Render(nfLbl)
			newFolderW = lipgloss.Width(newFolderBtn)
		}

		gapAfterLeft := 0
		if leftText != "" && newFolderW > 0 {
			gapAfterLeft = 1
		}
		leftMax := max(0, innerW-rightW-2-newFolderW-gapAfterLeft)
		leftRendered := ""
		if leftText != "" && leftMax >= 6 {
			leftFg := ColorTextMuted
			if leftActionID != "" {
				leftFg = ColorBlue
			}
			leftRendered = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(leftFg).Render(truncateText(leftText, leftMax))
		}
		leftW := lipgloss.Width(leftRendered)
		footerY := len(lines)

		if leftActionID != "" && leftW > 0 {
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: 0,
				X2: leftW,
				Y:  footerY,
				ID: leftActionID,
			})
		}
		leftTotalW := leftW
		row := leftRendered
		if showNewFolder && leftW+gapAfterLeft+newFolderW+1+rightW <= innerW {
			if leftW > 0 {
				row += lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
				leftTotalW++
			}
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: leftTotalW,
				X2: leftTotalW + newFolderW,
				Y:  footerY,
				ID: "ql:new_folder",
			})
			row += newFolderBtn
			leftTotalW += newFolderW
		}

		gapW := max(1, innerW-leftTotalW-rightW)
		gap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))

		curRightX := leftTotalW + gapW
		row += gap
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: curRightX,
			X2: curRightX + cancelW,
			Y:  footerY,
			ID: cancelID,
		})
		row += cancelBtn
		if showSubmit {
			submitX := curRightX + cancelW
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: submitX,
				X2: submitX + submitW,
				Y:  footerY,
				ID: submitID,
			})
			row += submitBtn
		}
		lines = append(lines, padStyledRight(row, innerW, ColorSidebarBg))
	}

	if m.modal.QLTab == 0 {
		if m.modal.QLNewFolderMode {
			nfPh := "New folder name..."
			nfPromptLbl := "Create folder in:"
			createLbl := "Create"
			switch m.tr.Lang {
			case "ko":
				nfPh = "새 폴더 이름..."
				nfPromptLbl = "생성 위치:"
				createLbl = "만들기"
			case "ja":
				nfPh = "新しいフォルダ名..."
				nfPromptLbl = "作成先:"
				createLbl = "作成"
			case "zh-CN", "zh-TW":
				nfPh = "新文件夹名称..."
				nfPromptLbl = "创建位置:"
				createLbl = "创建"
			}
			locLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).
				Render("  " + nfPromptLbl + " " + shortenHome(m.modal.QLBrowseDir))
			lines = append(lines, padStyledRight(locLine, innerW, ColorSidebarBg))
			renderInputBox(&m.modal.QLNewFolderInput, "+ ", nfPh)
			renderFooterBar("", "", createLbl, true, false)
			return strings.Join(lines, "\n")
		}
		curDirPlaceholder := shortenHome(m.modal.QLBrowseDir)
		if curDirPlaceholder == "" {
			curDirPlaceholder = m.tr.ModalQLPathPlaceh
		}
		renderInputBox(&m.modal.QLPathInput, "\ue5ff ", curDirPlaceholder)

		inputKind, typed := m.qlPathInputKind()
		submitLbl := m.tr.BtnQuick
		if inputKind == qlInputGitURL {
			submitLbl = m.tr.BtnClone
			dest := filepath.Join(m.defaultCloneBaseDir(), repoNameFromCloneURL(typed))
			hint := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Render(
				"  ☁ " + truncateText("→ "+shortenHome(dest), max(12, innerW-6)),
			)
			lines = append(lines, padStyledRight(hint, innerW, ColorSidebarBg))
		}

		maxShow := 9
		contentW := max(10, innerW-1)
		entries := m.filteredQLEntries()
		if len(entries) == 0 {
			lines = append(lines, padStyledRight(lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextDim).Render("  "+m.tr.WelcomeNoSubdirs), innerW, ColorSidebarBg))
		} else {
			m.modal.QLBrowseCursor = clamp(m.modal.QLBrowseCursor, 0, len(entries)-1)
			if m.modal.QLSnap {
				if m.modal.QLBrowseCursor < m.modal.QLBrowseOffset {
					m.modal.QLBrowseOffset = m.modal.QLBrowseCursor
				}
				if m.modal.QLBrowseCursor >= m.modal.QLBrowseOffset+maxShow {
					m.modal.QLBrowseOffset = m.modal.QLBrowseCursor - maxShow + 1
				}
				m.modal.QLSnap = false
			}
			maxOff := max(0, len(entries)-maxShow)
			m.modal.QLBrowseOffset = clamp(m.modal.QLBrowseOffset, 0, maxOff)
			m.modal.QLTopY = len(lines)
			m.modal.QLViewH = maxShow
			sb := renderModalSB(maxShow, len(entries), m.modal.QLBrowseOffset)

			openSet := make(map[string]bool)
			if m.cfg != nil {
				for _, p := range m.cfg.OpenRepos {
					if p != "" {
						openSet[filepath.Clean(p)] = true
					}
				}
			}

			for r := 0; r < maxShow; r++ {
				idx := m.modal.QLBrowseOffset + r
				if idx >= len(entries) {
					if len(entries) < maxShow && r >= len(entries) {
						break
					}
					lines = append(lines, padStyledRight("", contentW, ColorSidebarBg)+sb[r])
					continue
				}
				e := entries[idx]
				isSel := idx == m.modal.QLBrowseCursor
				isAlreadyOpen := e.IsGitRepo && openSet[filepath.Clean(e.Path)]
				bg := ColorSidebarBg
				fg := ColorText
				icon := "\ue5ff "
				iconFg := ColorBlue
				if e.IsParent {
					icon = "↩ "
					iconFg = ColorTextMuted
				} else if e.IsGitRepo {
					icon = "\ue725 "
					if isAlreadyOpen {
						iconFg = ColorTextDim
					} else {
						iconFg = ColorGreen
					}
				}
				if isAlreadyOpen {
					fg = ColorTextMuted
				}
				if isSel {
					bg = ColorSelectionDim
					if isAlreadyOpen {
						fg = ColorText
						iconFg = ColorTextMuted
					} else {
						fg = ColorTextBright
					}
				}

				gitTxt := ""
				gitW := 0
				if e.IsGitRepo {
					if isAlreadyOpen {
						openLbl := strings.TrimSpace(strings.TrimPrefix(m.welcomeOpenBadgeLabel(), "●"))
						if openLbl == "" {
							openLbl = "open"
						}
						gitTxt = lipgloss.NewStyle().Background(bg).Foreground(ColorTextMuted).Render(" " + openLbl + " ")
						gitW = lipgloss.Width(gitTxt)
					} else {
						gitFg := ColorTextMuted
						if isSel {
							gitFg = ColorGreen
						}
						gitTxt = lipgloss.NewStyle().Background(bg).Foreground(gitFg).Render(" git ")
						gitW = lipgloss.Width(gitTxt)
					}
				}

				lead := lipgloss.NewStyle().Background(bg).Render("  ")
				icStr := lipgloss.NewStyle().Background(bg).Foreground(iconFg).Bold(e.IsGitRepo && !isAlreadyOpen).Render(icon)
				nameAvail := max(6, contentW-2-lipgloss.Width(icStr)-gitW-1)
				nameSt := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel && !isAlreadyOpen)
				nameStr := nameSt.Render(padRight(e.Name, nameAvail))

				rowY := len(lines)
				m.modal.RelHits = append(m.modal.RelHits, modalHit{
					X1: 0,
					X2: contentW,
					Y:  rowY,
					ID: fmt.Sprintf("ql:browse:%d", idx),
				})
				lines = append(lines, padStyledRight(lead+icStr+nameStr+gitTxt, contentW, bg)+sb[r])
			}
		}

		if inputKind != qlInputGitURL && len(entries) > 0 {
			sel := entries[clamp(m.modal.QLBrowseCursor, 0, len(entries)-1)]
			if !sel.IsParent && !sel.IsGitRepo {
				if m.tr.Lang == "ko" {
					submitLbl = "Git 시작"
				} else {
					submitLbl = "Git Init"
				}
			}
		}
		setDevLbl := "\ue5ff " + m.qlSetDefaultLabel()
		renderFooterBar("ql:set_dev_dir", setDevLbl, submitLbl, true, true)
		return strings.Join(lines, "\n")
	}

	if m.ghClient == nil {
		lines = append(lines, renderEmptyState(innerW, 5, "●", m.tr.ModalQLNeedLogin, ColorSidebarBg)...)
		renderFooterBar("", "", m.tr.BtnClose, false, false)
		return strings.Join(lines, "\n")
	}

	renderInputBox(&m.modal.QLSearchInput, "⌕ ", m.tr.ModalQLSearchPlh)

	if m.modal.QLLoadingRepos {
		ld := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Render("  ") +
			paintSolidBg(m.spinner.View(), ColorSidebarBg)
		lines = append(lines, padStyledRight(ld, innerW, ColorSidebarBg))
	} else {
		filtered := m.filteredGHRepos()
		maxShow := 9
		contentW := max(10, innerW-1)
		if len(filtered) == 0 {
			lines = append(lines, renderEmptyState(innerW, 5, "\ue725", strings.TrimSpace(m.tr.ModalQLNoRepos), ColorSidebarBg)...)
		} else {
			m.modal.QLCursor = clamp(m.modal.QLCursor, 0, len(filtered)-1)
			if m.modal.QLSnap {
				if m.modal.QLCursor < m.modal.QLOffset {
					m.modal.QLOffset = m.modal.QLCursor
				}
				if m.modal.QLCursor >= m.modal.QLOffset+maxShow {
					m.modal.QLOffset = m.modal.QLCursor - maxShow + 1
				}
				m.modal.QLSnap = false
			}
			maxOff := max(0, len(filtered)-maxShow)
			m.modal.QLOffset = clamp(m.modal.QLOffset, 0, maxOff)
			m.modal.QLTopY = len(lines)
			m.modal.QLViewH = maxShow
			sb := renderModalSB(maxShow, len(filtered), m.modal.QLOffset)

			for r := 0; r < maxShow; r++ {
				idx := m.modal.QLOffset + r
				if idx >= len(filtered) {
					if len(filtered) < maxShow && r >= len(filtered) {
						break
					}
					lines = append(lines, padStyledRight("", contentW, ColorSidebarBg)+sb[r])
					continue
				}
				repo := filtered[idx]
				isSel := idx == m.modal.QLCursor
				bg := ColorSidebarBg
				fg := ColorText
				metaFg := ColorTextMuted
				if isSel {
					bg = ColorSelectionDim
					fg = ColorTextBright
					metaFg = ColorText
				}

				vis := "  "
				visFg := ColorGreen
				if repo.Private {
					vis = "• "
					visFg = ColorOrange
				}
				lead := lipgloss.NewStyle().Background(bg).Render("  ")
				visStr := lipgloss.NewStyle().Background(bg).Foreground(visFg).Render(vis)
				starStr := lipgloss.NewStyle().Background(bg).Foreground(ColorYellow).Render(fmt.Sprintf(" ★%-4d ", repo.Stars))
				nameAvail := clamp(contentW/2, 18, 30)
				nameStr := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(padRight(repo.FullName, nameAvail))
				descAvail := max(0, contentW-lipgloss.Width(lead)-lipgloss.Width(visStr)-nameAvail-lipgloss.Width(starStr)-1)
				descStr := ""
				if descAvail > 4 {
					descStr = lipgloss.NewStyle().Background(bg).Foreground(metaFg).Render(truncateText(repo.Description, descAvail))
				}

				rowY := len(lines)
				m.modal.RelHits = append(m.modal.RelHits, modalHit{
					X1: 0,
					X2: contentW,
					Y:  rowY,
					ID: fmt.Sprintf("ql:repo:%d", idx),
				})
				lines = append(lines, padStyledRight(lead+visStr+nameStr+starStr+descStr, contentW, bg)+sb[r])
			}
		}
	}

	destHint := "→ " + shortenHome(m.workspaceDir())
	renderFooterBar("", destHint, m.tr.BtnClone, true, false)
	return strings.Join(lines, "\n")
}

func (m *App) qlSetDefaultLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "기본 폴더로 설정"
	case "ja":
		return "デフォルトフォルダに設定"
	case "zh-CN":
		return "设为默认文件夹"
	case "zh-TW":
		return "設為預設資料夾"
	case "es":
		return "Carpeta predeterminada"
	case "fr":
		return "Dossier par défaut"
	case "de":
		return "Als Standardordner"
	default:
		return "Set as Default"
	}
}

func (m *App) filteredGHRepos() []github.Repo {
	q := strings.ToLower(strings.TrimSpace(m.modal.QLSearchInput.Value()))
	if q == "" {
		return m.modal.QLGHRepos
	}
	out := make([]github.Repo, 0, len(m.modal.QLGHRepos))
	for _, r := range m.modal.QLGHRepos {
		if strings.Contains(strings.ToLower(r.FullName), q) ||
			strings.Contains(strings.ToLower(r.Description), q) {
			out = append(out, r)
		}
	}
	return out
}

type qlInputKind int

const (
	qlInputEmpty qlInputKind = iota
	qlInputSearch
	qlInputLocalPath
	qlInputGitURL
)

func (m *App) qlPathInputKind() (qlInputKind, string) {
	v := strings.TrimSpace(m.modal.QLPathInput.Value())
	if v == "" {
		return qlInputEmpty, ""
	}
	low := strings.ToLower(v)
	if strings.HasPrefix(low, "https://") ||
		strings.HasPrefix(low, "http://") ||
		strings.HasPrefix(low, "git@") ||
		strings.HasPrefix(low, "ssh://") {
		return qlInputGitURL, v
	}
	if strings.HasPrefix(v, "/") ||
		strings.HasPrefix(v, "~") ||
		strings.HasPrefix(v, "./") ||
		strings.HasPrefix(v, "../") ||
		v == "." || v == ".." {
		return qlInputLocalPath, v
	}
	return qlInputSearch, v
}

func (m *App) filteredQLEntries() []browseEntry {
	kind, q := m.qlPathInputKind()
	if kind != qlInputSearch {
		return m.modal.QLBrowseEntries
	}
	low := strings.ToLower(q)
	out := make([]browseEntry, 0, len(m.modal.QLBrowseEntries))
	for _, e := range m.modal.QLBrowseEntries {
		if e.IsParent {
			continue
		}
		if strings.Contains(strings.ToLower(e.Name), low) {
			out = append(out, e)
		}
	}
	return out
}

func (m *App) defaultCloneBaseDir() string {
	if m.cfg != nil && strings.TrimSpace(m.cfg.DefaultCloneDir) != "" {
		return m.cfg.DefaultCloneDir
	}
	if ws := m.workspaceDir(); ws != "" {
		return ws
	}
	if m.modal.QLBrowseDir != "" {
		return m.modal.QLBrowseDir
	}
	return "."
}

func repoNameFromCloneURL(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, "/")
	s = strings.TrimSuffix(s, ".git")
	if idx := strings.LastIndex(s, ":"); idx >= 0 && !strings.Contains(s[idx:], "/") {
		// git@github.com:owner/repo (or git@host:repo)
		s = s[idx+1:]
	}
	base := path.Base(strings.ReplaceAll(s, "\\", "/"))
	if base == "" || base == "." || base == "/" {
		return "repo"
	}
	return base
}

func (m *App) renderCreateBranchModal(innerW int) string {
	lines := make([]string, 0, 12)
	lines = append(lines, m.renderModalHeader("+ "+m.tr.ModalBranchTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	if m.modal.BranchStartPoint != "" {
		short := m.modal.BranchStartPoint
		if len(short) > 7 {
			short = short[:7]
		}
		atLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorCyan).Bold(true).Render("  @ " + short)
		lines = append(lines, padStyledRight(atLine, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))
	}

	lbl := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).Render("  " + m.tr.ModalBranchLabel)
	lines = append(lines, padStyledRight(lbl, innerW, ColorSidebarBg))
	lines = append(lines, renderModalInputBoxFocus(&m.modal.BranchInput, "\ue725 ", "feature/my-new-branch", innerW, true)...)
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "branch:submit", Label: "+ " + m.tr.BtnCreate, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) tagModalText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "title":
			return "새 태그 만들기"
		case "name_label":
			return "태그 이름:"
		case "msg_label":
			return "메시지 (선택):"
		case "push_remote":
			return "원격에 푸시 (origin)"
		case "name_empty":
			return "태그 이름을 입력하세요."
		}
	case "ja":
		switch key {
		case "title":
			return "新しいタグを作成"
		case "name_label":
			return "タグ名:"
		case "msg_label":
			return "メッセージ (任意):"
		case "push_remote":
			return "リモートにプッシュ (origin)"
		case "name_empty":
			return "タグ名を入力してください。"
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "title":
			return "新建标签"
		case "name_label":
			return "标签名称："
		case "msg_label":
			return "说明 (可选)："
		case "push_remote":
			return "推送到远程 (origin)"
		case "name_empty":
			return "请输入标签名称。"
		}
	}
	switch key {
	case "title":
		return "Create New Tag"
	case "name_label":
		return "Tag Name:"
	case "msg_label":
		return "Message (optional):"
	case "push_remote":
		return "Push to Remote (origin)"
	case "name_empty":
		return "Tag name cannot be empty"
	default:
		return key
	}
}

func (m *App) renderCreateTagModal(innerW int) string {
	lines := make([]string, 0, 16)
	lines = append(lines, m.renderModalHeader("◇ "+m.tagModalText("title"), StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	targetLbl := "HEAD"
	if m.modal.TagTarget != "" {
		targetLbl = m.modal.TagTarget
		if len(targetLbl) > 7 {
			targetLbl = targetLbl[:7]
		}
	}
	atLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorCyan).Bold(true).Render("  @ " + targetLbl)
	lines = append(lines, padStyledRight(atLine, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))

	lblSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true)
	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tagModalText("name_label")), innerW, ColorSidebarBg))
	nStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.TagInput, "◇ ", "v1.0.0", innerW, m.modal.TagFieldFocus == 0)...)
	for y := nStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "tag:focus:0"})
	}

	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tagModalText("msg_label")), innerW, ColorSidebarBg))
	mStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.TagMsgInput, "", "", innerW, m.modal.TagFieldFocus == 1)...)
	for y := mStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "tag:focus:1"})
	}

	mark := "☐"
	fg := ColorTextMuted
	if m.modal.TagPushRemote {
		mark = "☑"
		fg = ColorBlue
	}
	pushLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(fg).Bold(m.modal.TagPushRemote || m.modal.TagFieldFocus == 2).Render("  " + mark + " " + m.tagModalText("push_remote"))
	pushY := len(lines)
	m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: lipgloss.Width(pushLine) + 2, Y: pushY, ID: "tag:toggle_push"})
	lines = append(lines, padStyledRight(pushLine, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "tag:submit", Label: "+ " + m.tr.BtnCreate, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderCreatePRModal(innerW int) string {
	lines := make([]string, 0, 22)
	lines = append(lines, m.renderModalHeader("⇄ "+m.tr.ModalPRTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))

	head := ""
	if m.repoInfo != nil {
		head = m.repoInfo.CurrentBranch
	}
	headLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  " + fmt.Sprintf(m.tr.ModalPRHead, head))
	lines = append(lines, padStyledRight(headLine, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))

	lblSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true)
	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalPRTitleLabel), innerW, ColorSidebarBg))
	tStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.PRTitleInput, "", "", innerW, m.modal.PRFieldFocus == 0)...)
	for y := tStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "pr:focus:0"})
	}

	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalPRBaseLabel), innerW, ColorSidebarBg))
	bStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.PRBaseInput, "\ue725 ", "main", innerW, m.modal.PRFieldFocus == 1)...)
	for y := bStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "pr:focus:1"})
	}

	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalPRBodyLabel), innerW, ColorSidebarBg))
	bodyStart := len(lines)
	lines = append(lines, renderModalTextareaBox(&m.modal.PRBodyInput, innerW, m.modal.PRFieldFocus == 2)...)
	for y := bodyStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "pr:focus:2"})
	}

	draftMark := "☐"
	draftFg := ColorTextMuted
	if m.modal.PRDraft {
		draftMark = "☑"
		draftFg = ColorBlue
	}
	draftLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(draftFg).Bold(m.modal.PRDraft).Render("  " + draftMark + " " + m.tr.ModalPRDraft)
	draftY := len(lines)
	m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: lipgloss.Width(draftLine) + 2, Y: draftY, ID: "pr:draft"})
	lines = append(lines, padStyledRight(draftLine, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, &modalBtnSpec{
		ID:    "pr:image_link",
		Label: m.tr.BtnImageLink,
	}, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "pr:submit", Label: "+ " + m.tr.BtnCreate, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderCreateIssueModal(innerW int) string {
	lines := make([]string, 0, 18)
	lines = append(lines, m.renderModalHeader("⊙ "+m.tr.ModalIssueTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	lblSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true)
	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalIssueTitleLabel), innerW, ColorSidebarBg))
	tStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.IssueTitleInput, "", "", innerW, m.modal.IssueFieldFocus == 0)...)
	for y := tStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "issue:focus:0"})
	}

	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalIssueBodyLabel), innerW, ColorSidebarBg))
	bodyStart := len(lines)
	lines = append(lines, renderModalTextareaBox(&m.modal.IssueBodyInput, innerW, m.modal.IssueFieldFocus == 1)...)
	for y := bodyStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "issue:focus:1"})
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, &modalBtnSpec{
		ID:    "issue:image_link",
		Label: m.tr.BtnImageLink,
	}, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "issue:submit", Label: "+ " + m.tr.BtnCreate, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) ghModalText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "comment_title":
			return "댓글 작성"
		case "comment_label":
			return "댓글 내용:"
		case "comment_placeholder":
			return "댓글을 입력하세요..."
		case "comment_submit":
			return "등록"
		case "comment_empty":
			return "댓글 내용을 입력하세요."
		case "edit_issue_title":
			return "이슈 편집"
		case "edit_pr_title":
			return "Pull Request 편집"
		}
	case "ja":
		switch key {
		case "comment_title":
			return "コメントを追加"
		case "comment_label":
			return "コメント:"
		case "comment_placeholder":
			return "コメントを入力..."
		case "comment_submit":
			return "投稿"
		case "comment_empty":
			return "コメントを入力してください。"
		case "edit_issue_title":
			return "Issue を編集"
		case "edit_pr_title":
			return "Pull Request を編集"
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "comment_title":
			return "发表评论"
		case "comment_label":
			return "评论内容："
		case "comment_placeholder":
			return "输入评论..."
		case "comment_submit":
			return "提交"
		case "comment_empty":
			return "请输入评论内容。"
		case "edit_issue_title":
			return "编辑 Issue"
		case "edit_pr_title":
			return "编辑 Pull Request"
		}
	}
	switch key {
	case "comment_title":
		return "Add Comment"
	case "comment_label":
		return "Comment:"
	case "comment_placeholder":
		return "Write a comment..."
	case "comment_submit":
		return "Submit"
	case "comment_empty":
		return "Comment cannot be empty"
	case "edit_issue_title":
		return "Edit Issue"
	case "edit_pr_title":
		return "Edit Pull Request"
	default:
		return key
	}
}

func (m *App) renderCommentModal(innerW int) string {
	lines := make([]string, 0, 14)
	title := fmt.Sprintf("▸ %s #%d", m.ghModalText("comment_title"), m.modal.CommentTargetNumber)
	lines = append(lines, m.renderModalHeader(title, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	if m.modal.CommentTargetTitle != "" {
		sub := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  " + truncateText(m.modal.CommentTargetTitle, max(12, innerW-4)))
		lines = append(lines, padStyledRight(sub, innerW, ColorSidebarBg))
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.modal.CommentInput.Placeholder = m.ghModalText("comment_placeholder")
	lblSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true)
	lines = append(lines, padStyledRight(lblSt.Render("  "+m.ghModalText("comment_label")), innerW, ColorSidebarBg))
	lines = append(lines, renderModalTextareaBox(&m.modal.CommentInput, innerW, true)...)
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, &modalBtnSpec{
		ID:    "comment:image_link",
		Label: m.tr.BtnImageLink,
	}, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "comment:submit", Label: m.ghModalText("comment_submit"), Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderEditGHItemModal(innerW int) string {
	lines := make([]string, 0, 18)
	hdr := m.ghModalText("edit_issue_title")
	if m.modal.EditTargetIsPR {
		hdr = m.ghModalText("edit_pr_title")
	}
	title := fmt.Sprintf("✎ %s #%d", hdr, m.modal.EditTargetNumber)
	lines = append(lines, m.renderModalHeader(title, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	lblSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true)
	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalIssueTitleLabel), innerW, ColorSidebarBg))
	tStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.EditTitleInput, "", "", innerW, m.modal.EditFieldFocus == 0)...)
	for y := tStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "editgh:focus:0"})
	}

	lines = append(lines, padStyledRight(lblSt.Render("  "+m.tr.ModalIssueBodyLabel), innerW, ColorSidebarBg))
	bodyStart := len(lines)
	lines = append(lines, renderModalTextareaBox(&m.modal.EditBodyInput, innerW, m.modal.EditFieldFocus == 1)...)
	for y := bodyStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "editgh:focus:1"})
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, &modalBtnSpec{
		ID:    "editgh:image_link",
		Label: m.tr.BtnImageLink,
	}, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "editgh:submit", Label: m.tr.BtnSave, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderStashModal(innerW int) string {
	lines := make([]string, 0, 10)
	lines = append(lines, m.renderModalHeader("◫ "+m.tr.ModalStashTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	lbl := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).Render("  " + m.tr.ModalStashLabel)
	lines = append(lines, padStyledRight(lbl, innerW, ColorSidebarBg))
	lines = append(lines, renderModalInputBoxFocus(&m.modal.StashInput, "◫ ", "", innerW, true)...)
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "stash:submit", Label: m.tr.BtnSave, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderPushModal(innerW int) string {
	p := m.modal.Push
	isDanger := p.Mode == 0 && p.ForceWithLease

	lines := make([]string, 0, 14)
	lines = append(lines, m.renderModalHeader("↗ "+m.tr.PushModalTitle, StyleModalTitle, innerW))
	dashDiv := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render(strings.Repeat("╌", max(1, innerW)))
	lines = append(lines, dashDiv)

	branch := "HEAD"
	if m.repoInfo != nil && m.repoInfo.CurrentBranch != "" {
		branch = m.repoInfo.CurrentBranch
	}
	remoteName := "origin"
	if len(m.remotes) > 0 && m.remotes[0].Name != "" {
		remoteName = m.remotes[0].Name
	}
	targetLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  "+m.tr.PushTargetLabel+" ") +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorCyan).Bold(true).Render(remoteName+" / "+branch)
	lines = append(lines, padStyledRight(targetLine, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))

	renderOptRow := func(rowIdx int, id, mark string, markFg lipgloss.Color, label string, danger bool) {
		isCur := p.Cursor == rowIdx
		bg := ColorSidebarBg
		fg := ColorText
		if danger {
			fg = ColorRed
		}
		if isCur {
			bg = ColorSelectionDim
			if !danger {
				fg = ColorTextBright
			}
		}
		lead := lipgloss.NewStyle().Background(bg).Render("  ")
		mStr := lipgloss.NewStyle().Background(bg).Foreground(markFg).Bold(true).Render(mark + " ")
		lblStr := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isCur).Render(truncateText(label, max(10, innerW-7)))

		y := len(lines)
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: 0,
			X2: innerW,
			Y:  y,
			ID: id,
		})
		lines = append(lines, padStyledRight(lead+mStr+lblStr, innerW, bg))
	}

	m0Mark, m0Fg := "(○)", ColorTextMuted
	if p.Mode == 0 {
		m0Mark, m0Fg = "(●)", ColorBlue
	}
	m1Mark, m1Fg := "(○)", ColorTextMuted
	if p.Mode == 1 {
		m1Mark, m1Fg = "(●)", ColorBlue
	}
	renderOptRow(0, "push:mode:0", m0Mark, m0Fg, m.tr.PushModeNormal, false)
	renderOptRow(1, "push:mode:1", m1Mark, m1Fg, m.tr.PushModeTagsOnly, false)

	if p.Mode == 0 {
		lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
		fMark, fFg := "☐", ColorTextMuted
		if p.ForceWithLease {
			fMark, fFg = "☑", ColorRed
		}
		tMark, tFg := "☐", ColorTextMuted
		if p.IncludeTags {
			tMark, tFg = "☑", ColorBlue
		}
		renderOptRow(2, "push:opt:force", "  "+fMark, fFg, m.tr.PushOptForce, p.ForceWithLease)
		renderOptRow(3, "push:opt:tags", "  "+tMark, tFg, m.tr.PushOptTags, false)
		if p.ForceWithLease {
			warn := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorRed).Bold(true).Render("  ⚠ " + truncateText(m.tr.PushForceWarn, max(12, innerW-6)))
			lines = append(lines, padStyledRight("", innerW, ColorSidebarBg), padStyledRight(warn, innerW, ColorSidebarBg))
		}
	}

	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.ConfirmCancelBtn},
		{ID: "push:submit", Label: "↗ " + m.tr.BtnPush, Primary: true, Danger: isDanger},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderSettingsModal(innerW int) string {
	dashDiv := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render(strings.Repeat("╌", max(1, innerW)))
	var lines []string
	lines = append(lines, m.renderModalHeader("⚙ "+m.tr.ModalSettingsTitle, StyleModalTitle, innerW))
	lines = append(lines, dashDiv)
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	settingsCheckbox := func(checked bool) (string, lipgloss.Color) {
		if checked {
			return "■", ColorGreen
		}
		return "□", ColorTextMuted
	}

	layoutVal := m.tr.LayoutVertical
	if m.layoutMode == "horizontal" {
		layoutVal = m.tr.LayoutHorizontal
	}
	bgVal, bgColor := settingsCheckbox(m.transparent)
	ghVal := m.tr.BtnLogin + " ›"
	ghColor := ColorBlue
	if m.cfg != nil && m.cfg.GitHub.AccessToken != "" && m.cfg.GitHub.Username != "" {
		ghVal = "@" + m.cfg.GitHub.Username + " ›"
		ghColor = ColorGreen
	}
	agentID := ai.AgentAuto
	modelID := ""
	if m.cfg != nil {
		if a := strings.TrimSpace(m.cfg.AIAgent); a != "" {
			agentID = strings.ToLower(a)
		}
		modelID = strings.TrimSpace(m.cfg.AIModel)
	}
	var agentVal string
	var agentColor lipgloss.Color
	switch agentID {
	case ai.AgentAuto:
		agentVal = "Auto"
		if modelID != "" && !strings.EqualFold(modelID, ai.ModelDefault) {
			agentVal += " (" + formatModelBadgeName(modelID) + ")"
		}
		agentVal += " ›"
		agentColor = ColorBlue
	case ai.AgentOff:
		agentVal = m.aiText("off") + " ›"
		agentColor = ColorTextMuted
	default:
		agentVal = ai.AgentDisplayName(agentID)
		if modelID != "" && !strings.EqualFold(modelID, ai.ModelDefault) {
			agentVal += " (" + formatModelBadgeName(modelID) + ")"
		}
		agentVal += " ›"
		agentColor = ColorGreen
	}

	dirVal := truncateText(shortenHome(m.workspaceDir()), max(10, innerW/2-2)) + " ›"

	restoreVal, restoreColor := settingsCheckbox(m.cfg != nil && m.cfg.RestoreLastSession)
	showWelcomeVal, showWelcomeColor := settingsCheckbox(m.cfg.IsShowWelcomeOnStartup())
	randomThemeVal, randomThemeColor := settingsCheckbox(m.cfg.IsRandomThemeOnStartup())
	compactVal, compactColor := settingsCheckbox(m.compactTags)
	wrapVal, wrapColor := settingsCheckbox(m.wordWrap)
	telemetryVal, telemetryColor := settingsCheckbox(m.cfg.IsTelemetryEnabled())
	licensesVal := "View ▸"
	if m.tr.Lang == "ko" {
		licensesVal = "보기 ▸"
	}
	autoUpdateVal, autoUpdateColor := settingsCheckbox(m.cfg.IsAutoUpdateCheckEnabled())
	autoFetchMins := m.cfg.GetAutoFetchMinutes()
	autoFetchVal := m.tr.SettingAutoFetchOff
	autoFetchColor := ColorTextMuted
	if autoFetchMins > 0 {
		autoFetchVal = fmt.Sprintf(m.tr.SettingAutoFetchEvery, autoFetchMins)
		autoFetchColor = ColorGreen
	}
	if m.settingsAutoFetchOpen {
		autoFetchVal += " ▴"
	} else {
		autoFetchVal += " ▾"
	}

	type settingRow struct {
		icon     string
		iconFg   lipgloss.Color
		label    string
		labelFg  lipgloss.Color
		value    string
		valFg    lipgloss.Color
		action   string
		indented bool
	}
	var updateRow settingRow
	switch {
	case m.updateInProgress:
		updateRow = settingRow{
			icon:    "⟳",
			iconFg:  ColorYellow,
			label:   m.tr.SettingUpdateBrewRunning,
			labelFg: ColorYellow,
		}
	case m.updateCompleted:
		ver := strings.TrimSpace(m.updatedVersion)
		if ver == "" {
			ver = strings.TrimSpace(m.latestVersion)
		}
		doneLbl := m.tr.SettingUpdateDoneNoVer
		if ver != "" {
			doneLbl = fmt.Sprintf(m.tr.SettingUpdateDone, ver)
		}
		updateRow = settingRow{
			icon:    "↻",
			iconFg:  ColorGreen,
			label:   doneLbl,
			labelFg: ColorGreen,
		}
	case m.brewInstall != update.BrewInstallNone:
		updateRow = settingRow{
			icon:    "↑",
			iconFg:  ColorRed,
			label:   fmt.Sprintf(m.tr.SettingUpdateBrew, m.latestVersion),
			labelFg: ColorRed,
		}
	default:
		updateRow = settingRow{
			icon:    "↑",
			iconFg:  ColorRed,
			label:   fmt.Sprintf(m.tr.SettingUpdateAvail, m.latestVersion),
			labelFg: ColorRed,
			value:   m.tr.SettingUpdateOpen,
			valFg:   ColorRed,
		}
	}

	makeAutoFetchOptRow := func(mins int) settingRow {
		lbl := m.tr.SettingAutoFetchOff
		if mins > 0 {
			lbl = fmt.Sprintf(m.tr.SettingAutoFetchEvery, mins)
		}
		row := settingRow{
			label:    lbl,
			indented: true,
		}
		if mins == autoFetchMins {
			row.labelFg = ColorGreen
			row.value = "✓"
			row.valFg = ColorGreen
		}
		return row
	}

	rowByID := map[settingsRowID]settingRow{
		settingsRowUpdate:         updateRow,
		settingsRowLayout:         {icon: "◫", label: m.tr.SettingLayout, value: layoutVal, valFg: ColorBlue},
		settingsRowTheme:          {icon: "◐", label: m.tr.BtnTheme, value: m.theme.DisplayName + " ›", valFg: ColorTextMuted},
		settingsRowTransparent:    {icon: "◌", label: m.tr.WelcomeTransparent, value: bgVal, valFg: bgColor},
		settingsRowLanguage:       {icon: "⇄", label: m.tr.WelcomeLanguage, value: LangNativeName(m.lang) + " ›", valFg: ColorTextMuted},
		settingsRowGitHub:         {icon: "●", label: m.tr.SettingGitHub, value: ghVal, valFg: ghColor},
		settingsRowAgent:          {icon: "✦", label: m.aiText("setting_agent"), value: agentVal, valFg: agentColor},
		settingsRowDefaultDir:     {icon: "\ue5ff", label: m.defaultFolderLabel(), value: dirVal, valFg: ColorTextMuted},
		settingsRowRestoreSession: {icon: "↺", label: m.restoreSessionLabel(), value: restoreVal, valFg: restoreColor},
		settingsRowCompactTags:    {icon: "◇", label: m.compactTagsLabel(), value: compactVal, valFg: compactColor},
		settingsRowWordWrap:       {icon: "↩", label: m.wordWrapLabel(), value: wrapVal, valFg: wrapColor},
		settingsRowTelemetry:      {icon: "◔", label: m.telemetryLabel(), value: telemetryVal, valFg: telemetryColor},
		settingsRowShowWelcome:    {icon: "✦", label: m.tr.SettingShowWelcome, value: showWelcomeVal, valFg: showWelcomeColor},
		settingsRowRandomTheme:    {icon: "◑", label: m.tr.SettingRandomTheme, value: randomThemeVal, valFg: randomThemeColor},
		settingsRowAppFont:        {icon: "Aa", label: m.appFontRowLabel(), value: m.appFontRowValue(max(10, innerW/2-4)), valFg: ColorTextMuted},
		settingsRowLicenses:       {icon: "§", label: m.licensesLabel(), value: licensesVal, valFg: ColorBlue},
		settingsRowAutoUpdate:     {icon: "↻", label: m.tr.SettingAutoUpdate, value: autoUpdateVal, valFg: autoUpdateColor},
		settingsRowAutoFetch:      {icon: "↓", label: m.tr.SettingAutoFetch, value: autoFetchVal, valFg: autoFetchColor},
		settingsRowAutoFetchOpt0:  makeAutoFetchOptRow(0),
		settingsRowAutoFetchOpt5:  makeAutoFetchOptRow(5),
		settingsRowAutoFetchOpt10: makeAutoFetchOptRow(10),
		settingsRowAutoFetchOpt15: makeAutoFetchOptRow(15),
		settingsRowAutoFetchOpt30: makeAutoFetchOptRow(30),
	}
	ids := m.settingsRowIDs()
	rows := make([]settingRow, 0, len(ids))
	for i, id := range ids {
		r := rowByID[id]
		r.action = fmt.Sprintf("settings:item:%d", i)
		rows = append(rows, r)
	}

	m.modal.SettingsCursor = clamp(m.modal.SettingsCursor, 0, len(rows)-1)
	for i, r := range rows {
		isSel := i == m.modal.SettingsCursor
		bg := ColorSidebarBg
		fg := ColorText
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
		}
		valSt := ""
		if r.value != "" {
			valSt = lipgloss.NewStyle().Background(bg).Foreground(r.valFg).Bold(r.valFg != ColorTextMuted).Render(r.value)
		}
		valW := lipgloss.Width(valSt)
		availLeft := max(8, innerW-valW-4)
		lblFg := r.labelFg
		if lblFg == "" {
			lblFg = fg
		}
		var leftTxt string
		if r.indented {
			leftTxt = lipgloss.NewStyle().Background(bg).Render("      ") +
				lipgloss.NewStyle().Background(bg).Foreground(lblFg).Bold(isSel || r.labelFg != "").Render(truncateText(r.label, max(4, availLeft-6)))
		} else {
			iconTrail := "  "
			if lipgloss.Width(r.icon) >= 2 {
				iconTrail = " "
			}
			icFg := r.iconFg
			if icFg == "" {
				icFg = ColorBlue
			}
			leftTxt = lipgloss.NewStyle().Background(bg).Foreground(icFg).Bold(r.iconFg != "").Render("  "+r.icon+iconTrail) +
				lipgloss.NewStyle().Background(bg).Foreground(lblFg).Bold(isSel || r.labelFg != "").Render(truncateText(r.label, max(4, availLeft-5)))
		}
		leftW := lipgloss.Width(leftTxt)
		gapW := max(1, innerW-leftW-valW-2)
		gap := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW))
		trail := lipgloss.NewStyle().Background(bg).Render("  ")

		y := len(lines)
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: 0,
			X2: innerW,
			Y:  y,
			ID: r.action,
		})
		lines = append(lines, padStyledRight(leftTxt+gap+valSt+trail, innerW, bg))
	}

	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg), dashDiv)

	closeBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorButtonFg).Bold(true).Padding(0, 2).Render(m.tr.BtnClose)
	cW := lipgloss.Width(closeBtn)
	gapW := max(1, innerW-cW)
	footerY := len(lines)
	m.modal.RelHits = append(m.modal.RelHits, modalHit{
		X1: gapW,
		X2: gapW + cW,
		Y:  footerY,
		ID: "modal:close",
	})
	gap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	lines = append(lines, padStyledRight(gap+closeBtn, innerW, ColorSidebarBg))
	return strings.Join(lines, "\n")
}

func (m *App) licensesLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "오픈소스 라이선스"
	case "ja":
		return "オープンソースライセンス"
	case "zh-CN":
		return "开源许可证"
	case "zh-TW":
		return "開源授權條款"
	default:
		return "Open Source Licenses"
	}
}

func (m *App) appFontRowLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "글꼴"
	case "ja":
		return "フォント"
	case "zh-CN":
		return "字体"
	case "zh-TW":
		return "字體"
	default:
		return "Font"
	}
}

func (m *App) appFontRowValue(maxW int) string {
	name := strings.TrimSpace(m.appFontName)
	if name == "" {
		if m.tr.Lang == "ko" {
			return "기본 (JetBrainsMono) ▸"
		}
		return "Default (JetBrainsMono) ▸"
	}
	return truncateText(name, max(6, maxW)) + " ▸"
}

func (m *App) appFontText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "title":
			return "앱 글꼴 설정"
		case "name_label":
			return "글꼴 이름:"
		case "name_hint":
			return "예: D2Coding, MesloLGS NF · 비워두면 기본 JetBrainsMono"
		case "size_label":
			return "글꼴 크기 (9–28):"
		case "reset":
			return "기본값"
		case "apply":
			return "적용"
		case "invalid_size":
			return "글꼴 크기는 9에서 28 사이의 숫자여야 합니다."
		case "updated":
			return "글꼴이 적용되었습니다"
		}
	case "ja":
		switch key {
		case "title":
			return "アプリフォント設定"
		case "name_label":
			return "フォント名:"
		case "name_hint":
			return "例: D2Coding, MesloLGS NF · 空欄で既定フォント"
		case "size_label":
			return "フォントサイズ (9–28):"
		case "reset":
			return "リセット"
		case "apply":
			return "適用"
		case "invalid_size":
			return "フォントサイズは 9〜28 の数値で指定してください。"
		case "updated":
			return "フォントを適用しました"
		}
	case "zh-CN":
		switch key {
		case "title":
			return "应用字体设置"
		case "name_label":
			return "字体名称："
		case "name_hint":
			return "如 D2Coding, MesloLGS NF · 留空使用内置 JetBrainsMono"
		case "size_label":
			return "字体大小 (9–28)："
		case "reset":
			return "恢复默认"
		case "apply":
			return "应用"
		case "invalid_size":
			return "字体大小必须是 9 到 28 之间的数字。"
		case "updated":
			return "字体已更新"
		}
	case "zh-TW":
		switch key {
		case "title":
			return "應用字體設定"
		case "name_label":
			return "字體名稱："
		case "name_hint":
			return "如 D2Coding, MesloLGS NF · 留空使用內建 JetBrainsMono"
		case "size_label":
			return "字體大小 (9–28)："
		case "reset":
			return "恢復預設"
		case "apply":
			return "套用"
		case "invalid_size":
			return "字體大小必須是 9 到 28 之間的數字。"
		case "updated":
			return "字體已套用"
		}
	}
	switch key {
	case "title":
		return "App Font"
	case "name_label":
		return "Font Name:"
	case "name_hint":
		return "e.g. D2Coding, MesloLGS NF · empty = JetBrainsMono"
	case "size_label":
		return "Font Size (9–28):"
	case "reset":
		return "Reset"
	case "apply":
		return "Apply"
	case "invalid_size":
		return "Font size must be a number between 9 and 28."
	case "updated":
		return "Font updated"
	default:
		return key
	}
}

func (m *App) renderAppFontModal(innerW int) string {
	lines := make([]string, 0, 16)
	lines = append(lines, m.renderModalHeader("Aa "+m.appFontText("title"), StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	lblSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true)
	lines = append(lines, padStyledRight(lblSt.Render("  "+m.appFontText("name_label")), innerW, ColorSidebarBg))
	nameStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.FontNameInput, "Aa ", "JetBrainsMono Nerd Font Mono", innerW, m.modal.FontFieldFocus == 0)...)
	for y := nameStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "font:focus:0"})
	}

	hintSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextDim)
	for _, wl := range wrapPlainLines(m.appFontText("name_hint"), max(16, innerW-4)) {
		lines = append(lines, padStyledRight(hintSt.Render("  "+wl), innerW, ColorSidebarBg))
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	lines = append(lines, padStyledRight(lblSt.Render("  "+m.appFontText("size_label")), innerW, ColorSidebarBg))
	sizeStart := len(lines)
	lines = append(lines, renderModalInputBoxFocus(&m.modal.FontSizeInput, "# ", "13.5", innerW, m.modal.FontFieldFocus == 1)...)
	for y := sizeStart; y < len(lines); y++ {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{X1: 0, X2: innerW, Y: y, ID: "font:focus:1"})
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	leftBtn := &modalBtnSpec{ID: "font:reset", Label: m.appFontText("reset")}
	m.appendModalFooterRight(&lines, innerW, leftBtn, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		{ID: "font:apply", Label: "✓ " + m.appFontText("apply"), Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) telemetryLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "익명 사용 통계"
	case "ja":
		return "匿名利用統計"
	case "zh-CN", "zh-TW":
		return "匿名使用统计"
	case "es":
		return "Estadísticas anónimas"
	case "fr":
		return "Statistiques anonymes"
	case "de":
		return "Anonyme Nutzungsstatistik"
	default:
		return "Anonymous Usage Stats"
	}
}

func (m *App) defaultFolderLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "기본 폴더"
	case "ja":
		return "デフォルトフォルダ"
	case "zh-CN":
		return "默认文件夹"
	case "zh-TW":
		return "預設資料夾"
	case "es":
		return "Carpeta predeterminada"
	case "fr":
		return "Dossier par défaut"
	case "de":
		return "Standardordner"
	default:
		return "Default Folder"
	}
}

func (m *App) renderThemePickerModal(innerW int) string {
	lines := make([]string, 0, 16)
	lines = append(lines, m.renderModalHeader("◐ "+m.tr.ModalThemeTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	if len(m.themes) == 0 {
		noTh := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  " + m.tr.NoThemes)
		lines = append(lines, padStyledRight(noTh, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))
		m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
			{ID: m.modalCancelHitID(), Label: m.tr.BtnClose, Primary: true},
		})
		return strings.Join(lines, "\n")
	}

	m.modal.ThemeCursor = clamp(m.modal.ThemeCursor, 0, len(m.themes)-1)
	viewH := clamp(m.height-12, 5, 10)
	if len(m.themes) < viewH {
		viewH = max(1, len(m.themes))
	}
	if m.modal.ThemeSnap {
		if m.modal.ThemeCursor < m.modal.ThemeOffset {
			m.modal.ThemeOffset = m.modal.ThemeCursor
		}
		if m.modal.ThemeCursor >= m.modal.ThemeOffset+viewH {
			m.modal.ThemeOffset = m.modal.ThemeCursor - viewH + 1
		}
		m.modal.ThemeSnap = false
	}
	maxOff := max(0, len(m.themes)-viewH)
	m.modal.ThemeOffset = clamp(m.modal.ThemeOffset, 0, maxOff)
	m.modal.ThemeTopY = len(lines)
	m.modal.ThemeViewH = viewH

	contentW := max(10, innerW-1)
	sb := renderModalScrollbar(viewH, len(m.themes), m.modal.ThemeOffset)

	for r := 0; r < viewH; r++ {
		i := m.modal.ThemeOffset + r
		if i >= len(m.themes) {
			lines = append(lines, padStyledRight("", contentW, ColorSidebarBg)+sb[r])
			continue
		}
		t := m.themes[i]
		isSel := i == m.modal.ThemeCursor
		bg := ColorSidebarBg
		fg := ColorText
		metaFg := ColorTextMuted
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
			metaFg = ColorText
		}

		swatches := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(t.Bg)).Render("█") +
			lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(t.SelectionBg)).Render("█") +
			lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(t.Accent)).Render("█") +
			lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(t.Success)).Render("█") +
			lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(t.Warning)).Render("█") +
			lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(t.Danger)).Render("█")

		marker := "  "
		markFg := ColorTextMuted
		if strings.EqualFold(t.Name, m.modal.ThemePrevName) {
			marker = "✓ "
			markFg = ColorGreen
		}
		markStr := lipgloss.NewStyle().Background(bg).Foreground(markFg).Bold(true).Render("  " + marker)
		swW := lipgloss.Width(swatches)
		nameW := clamp(contentW/2, 16, 26)
		nameStr := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(padRight(t.DisplayName, nameW))
		idAvail := max(0, contentW-lipgloss.Width(markStr)-nameW-swW-4)
		idStr := ""
		if idAvail > 4 {
			idStr = lipgloss.NewStyle().Background(bg).Foreground(metaFg).Render(padRight("("+t.Name+")", idAvail))
		}
		gapW := max(1, contentW-lipgloss.Width(markStr)-nameW-lipgloss.Width(idStr)-swW-2)
		gap := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW))

		y := len(lines)
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: 0,
			X2: contentW,
			Y:  y,
			ID: fmt.Sprintf("theme:pick:%d", i),
		})
		lines = append(lines, padStyledRight(markStr+nameStr+idStr+gap+swatches, contentW, bg)+sb[r])
	}

	if dir, err := config.ThemesDir(); err == nil {
		lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
		dirLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextDim).Render("  " + truncateText(m.tr.ModalThemeCustom+shortenHome(dir), max(12, innerW-4)))
		lines = append(lines, padStyledRight(dirLine, innerW, ColorSidebarBg))
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	bgState := "OFF"
	if m.transparent {
		bgState = "ON"
	}
	m.appendModalFooterRight(&lines, innerW, &modalBtnSpec{
		ID:    "theme:transparent",
		Label: "◌ " + m.tr.WelcomeTransparent + ": " + bgState,
	}, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		{ID: "theme:apply", Label: m.tr.BtnApply, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderLangPickerModal(innerW int) string {
	lines := make([]string, 0, 20)
	lines = append(lines, m.renderModalHeader("⇄ "+m.tr.ModalLangTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	langs := SupportedLanguages()
	m.modal.LangCursor = clamp(m.modal.LangCursor, 0, max(0, len(langs)-1))

	viewH := min(12, max(5, m.height-10))
	if m.height > 8 && viewH > m.height-8 {
		viewH = max(1, m.height-8)
	}
	if len(langs) < viewH {
		viewH = max(1, len(langs))
	}
	if m.modal.LangSnap {
		if m.modal.LangCursor < m.modal.LangOffset {
			m.modal.LangOffset = m.modal.LangCursor
		}
		if m.modal.LangCursor >= m.modal.LangOffset+viewH {
			m.modal.LangOffset = m.modal.LangCursor - viewH + 1
		}
		m.modal.LangSnap = false
	}
	maxOff := max(0, len(langs)-viewH)
	m.modal.LangOffset = clamp(m.modal.LangOffset, 0, maxOff)
	m.modal.LangTopY = len(lines)
	m.modal.LangViewH = viewH

	activeCode := "auto"
	if m.cfg != nil && strings.TrimSpace(m.cfg.Language) != "" {
		activeCode = strings.ToLower(strings.TrimSpace(m.cfg.Language))
	}

	contentW := max(10, innerW-1)
	sb := renderModalScrollbar(viewH, len(langs), m.modal.LangOffset)

	for r := 0; r < viewH; r++ {
		i := m.modal.LangOffset + r
		if i >= len(langs) {
			lines = append(lines, padStyledRight("", contentW, ColorSidebarBg)+sb[r])
			continue
		}
		opt := langs[i]
		isSel := i == m.modal.LangCursor
		bg := ColorSidebarBg
		fg := ColorText
		metaFg := ColorTextMuted
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
			metaFg = ColorText
		}
		marker := "  "
		markFg := ColorTextMuted
		if strings.ToLower(opt.Code) == activeCode {
			marker = "✓ "
			markFg = ColorGreen
		}
		markStr := lipgloss.NewStyle().Background(bg).Foreground(markFg).Bold(true).Render("  " + marker)
		codeCol := lipgloss.NewStyle().Background(bg).Foreground(metaFg).Render("(" + opt.Code + ")")
		codeW := lipgloss.Width(codeCol)
		nameAvail := max(12, contentW-lipgloss.Width(markStr)-codeW-2)
		nameCol := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(padRight(opt.NativeName, nameAvail))

		y := len(lines)
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: 0,
			X2: contentW,
			Y:  y,
			ID: fmt.Sprintf("lang:pick:%d", i),
		})
		lines = append(lines, padStyledRight(markStr+nameCol+codeCol, contentW, bg)+sb[r])
	}

	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		{ID: "lang:apply", Label: m.tr.BtnApply, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderAgentPickerModal(innerW int) string {
	lines := make([]string, 0, 18)
	lines = append(lines, m.renderModalHeader("✦ "+m.aiText("modal_agent"), StyleModalTitle, innerW), m.modalDashDiv(innerW))

	agents := m.modal.Agents
	if len(agents) == 0 {
		agents = ai.AvailableAgents()
	}
	m.modal.AgentCursor = clamp(m.modal.AgentCursor, 0, max(0, len(agents)-1))

	activeID := ai.AgentAuto
	if m.cfg != nil && strings.TrimSpace(m.cfg.AIAgent) != "" {
		activeID = strings.ToLower(strings.TrimSpace(m.cfg.AIAgent))
	}

	leftW := max(22, (innerW-1)/2)
	rightW := max(22, innerW-1-leftW)
	vDiv := surfaceStyle(ColorBorder, ColorSidebarBg).Render("│")

	agentHdrFg := ColorTextBright
	if m.modal.AgentSectionFocus == 0 {
		agentHdrFg = ColorBlue
	}
	modelHdrFg := ColorTextBright
	if m.modal.AgentSectionFocus == 1 {
		modelHdrFg = ColorBlue
	}
	leftHdr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(agentHdrFg).Bold(true).Render("  ✦ " + truncateText(m.aiText("settings_agent"), max(6, leftW-5)))
	rightHdr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(modelHdrFg).Bold(true).Render("  ◈ " + truncateText(m.aiText("modal_model"), max(6, rightW-5)))
	lines = append(lines, padStyledRight(leftHdr, leftW, ColorSidebarBg)+vDiv+padStyledRight(rightHdr, rightW, ColorSidebarBg))
	lines = append(lines,
		surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("╌", leftW)+"┼"+strings.Repeat("╌", rightW)),
	)

	var selectedAgentID string
	if len(agents) > 0 {
		selectedAgentID = agents[m.modal.AgentCursor].ID
	}

	viewH := clamp(m.height-14, max(len(agents), 6), 8)
	bodyStartY := len(lines)

	var models []string
	var activeModel string
	var sb []string
	rightContentW := max(8, rightW-1)
	if !strings.EqualFold(selectedAgentID, ai.AgentOff) && !m.modal.ModelsLoading {
		models = m.modal.Models
		if len(models) == 0 {
			models = []string{ai.ModelDefault}
		}
		m.modal.ModelCursor = clamp(m.modal.ModelCursor, 0, len(models)-1)
		activeModel = ai.ModelDefault
		if m.cfg != nil && strings.TrimSpace(m.cfg.AIModel) != "" {
			activeModel = strings.TrimSpace(m.cfg.AIModel)
		}
		if m.modal.ModelSnap {
			if m.modal.ModelCursor < m.modal.ModelOffset {
				m.modal.ModelOffset = m.modal.ModelCursor
			}
			if m.modal.ModelCursor >= m.modal.ModelOffset+viewH {
				m.modal.ModelOffset = m.modal.ModelCursor - viewH + 1
			}
			m.modal.ModelSnap = false
		}
		maxOff := max(0, len(models)-viewH)
		m.modal.ModelOffset = clamp(m.modal.ModelOffset, 0, maxOff)
		m.modal.ModelTopY = bodyStartY
		m.modal.ModelViewH = viewH
		sb = renderModalScrollbar(viewH, len(models), m.modal.ModelOffset)
	} else {
		m.modal.ModelTopY = -1
		m.modal.ModelViewH = 0
	}

	for r := 0; r < viewH; r++ {
		y := bodyStartY + r
		var leftCell string
		if r < len(agents) {
			ag := agents[r]
			isSel := r == m.modal.AgentCursor
			bg := ColorSidebarBg
			fg := ColorText
			if isSel {
				if m.modal.AgentSectionFocus == 0 {
					bg = ColorSelectionDim
				} else {
					bg = ColorPanelHeaderBg
				}
				fg = ColorTextBright
			}
			marker := "  "
			markFg := ColorTextMuted
			if strings.ToLower(ag.ID) == activeID {
				marker = "✓ "
				markFg = ColorGreen
			}
			markStr := lipgloss.NewStyle().Background(bg).Foreground(markFg).Bold(true).Render(" " + marker)

			displayName := ag.Name
			switch ag.ID {
			case ai.AgentAuto:
				displayName = m.aiText("auto")
			case ai.AgentOff:
				displayName = m.aiText("off")
			}

			badgeTxt := ""
			badgeFg := ColorTextDim
			if ag.ID != ai.AgentAuto && ag.ID != ai.AgentOff {
				if ag.Installed {
					badgeTxt = "✓"
					badgeFg = ColorGreen
				} else {
					badgeTxt = "–"
					badgeFg = ColorTextDim
					if !isSel {
						fg = ColorTextMuted
					}
				}
			}
			badgeStr := ""
			badgeW := 0
			if badgeTxt != "" {
				badgeStr = lipgloss.NewStyle().Background(bg).Foreground(badgeFg).Bold(ag.Installed).Render(badgeTxt + " ")
				badgeW = lipgloss.Width(badgeStr)
			}
			nameAvail := max(6, leftW-lipgloss.Width(markStr)-badgeW-1)
			nameStr := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(truncateText(displayName, nameAvail))
			gapW := max(1, leftW-lipgloss.Width(markStr)-lipgloss.Width(nameStr)-badgeW)
			gap := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW))
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: 0,
				X2: leftW,
				Y:  y,
				ID: fmt.Sprintf("agent:pick:%d", r),
			})
			leftCell = padStyledRight(markStr+nameStr+gap+badgeStr, leftW, bg)
		} else {
			leftCell = padStyledRight("", leftW, ColorSidebarBg)
		}

		var rightCell string
		switch {
		case strings.EqualFold(selectedAgentID, ai.AgentOff):
			if r == 0 {
				offNote := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  —")
				rightCell = padStyledRight(offNote, rightW, ColorSidebarBg)
			} else {
				rightCell = padStyledRight("", rightW, ColorSidebarBg)
			}
		case m.modal.ModelsLoading:
			if r == 0 {
				ld := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Render("  ") +
					paintSolidBg(m.spinner.View(), ColorSidebarBg)
				rightCell = padStyledRight(ld, rightW, ColorSidebarBg)
			} else {
				rightCell = padStyledRight("", rightW, ColorSidebarBg)
			}
		default:
			idx := m.modal.ModelOffset + r
			if idx >= len(models) {
				rightCell = padStyledRight("", rightContentW, ColorSidebarBg) + sb[r]
			} else {
				mod := models[idx]
				isSel := idx == m.modal.ModelCursor
				bg := ColorSidebarBg
				fg := ColorText
				if isSel {
					if m.modal.AgentSectionFocus == 1 {
						bg = ColorSelectionDim
					} else {
						bg = ColorPanelHeaderBg
					}
					fg = ColorTextBright
				}
				marker := "  "
				markFg := ColorTextMuted
				if strings.EqualFold(mod, activeModel) {
					marker = "✓ "
					markFg = ColorGreen
				}
				markStr := lipgloss.NewStyle().Background(bg).Foreground(markFg).Bold(true).Render(" " + marker)
				displayName := mod
				if mod == ai.ModelDefault {
					displayName = m.aiText("model_default")
				}
				nameAvail := max(6, rightContentW-lipgloss.Width(markStr)-1)
				nameStr := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(truncateText(displayName, nameAvail))
				m.modal.RelHits = append(m.modal.RelHits, modalHit{
					X1: leftW + 1,
					X2: leftW + 1 + rightContentW,
					Y:  y,
					ID: fmt.Sprintf("model:pick:%d", idx),
				})
				rightCell = padStyledRight(markStr+nameStr, rightContentW, bg) + sb[r]
			}
		}

		lines = append(lines, leftCell+vDiv+rightCell)
	}

	lines = append(lines, m.modalDashDiv(innerW))
	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		{ID: "agent:apply", Label: m.tr.BtnApply, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderModelPickerModal(innerW int) string {
	lines := make([]string, 0, 16)
	lines = append(lines, m.renderModalHeader("◈ "+m.aiText("modal_model"), StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	if m.modal.ModelsLoading {
		ld := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Render("  ") +
			paintSolidBg(m.spinner.View(), ColorSidebarBg)
		lines = append(lines, padStyledRight(ld, innerW, ColorSidebarBg), padStyledRight("", innerW, ColorSidebarBg))
		m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
			{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		})
		return strings.Join(lines, "\n")
	}

	models := m.modal.Models
	if len(models) == 0 {
		models = []string{ai.ModelDefault}
	}
	m.modal.ModelCursor = clamp(m.modal.ModelCursor, 0, len(models)-1)

	activeModel := ai.ModelDefault
	if m.cfg != nil && strings.TrimSpace(m.cfg.AIModel) != "" {
		activeModel = strings.TrimSpace(m.cfg.AIModel)
	}

	viewH := clamp(m.height-12, 6, 10)
	if len(models) < viewH {
		viewH = max(1, len(models))
	}
	if m.modal.ModelSnap {
		if m.modal.ModelCursor < m.modal.ModelOffset {
			m.modal.ModelOffset = m.modal.ModelCursor
		}
		if m.modal.ModelCursor >= m.modal.ModelOffset+viewH {
			m.modal.ModelOffset = m.modal.ModelCursor - viewH + 1
		}
		m.modal.ModelSnap = false
	}
	maxOff := max(0, len(models)-viewH)
	m.modal.ModelOffset = clamp(m.modal.ModelOffset, 0, maxOff)
	m.modal.ModelTopY = len(lines)
	m.modal.ModelViewH = viewH

	contentW := max(10, innerW-1)
	sb := renderModalScrollbar(viewH, len(models), m.modal.ModelOffset)

	for r := 0; r < viewH; r++ {
		i := m.modal.ModelOffset + r
		if i >= len(models) {
			lines = append(lines, padStyledRight("", contentW, ColorSidebarBg)+sb[r])
			continue
		}
		mod := models[i]
		isSel := i == m.modal.ModelCursor
		bg := ColorSidebarBg
		fg := ColorText
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
		}

		marker := "  "
		markFg := ColorTextMuted
		if strings.EqualFold(mod, activeModel) {
			marker = "✓ "
			markFg = ColorGreen
		}
		markStr := lipgloss.NewStyle().Background(bg).Foreground(markFg).Bold(true).Render("  " + marker)

		displayName := mod
		if mod == ai.ModelDefault {
			displayName = m.aiText("model_default") + " (default)"
		}
		nameAvail := max(8, contentW-lipgloss.Width(markStr)-2)
		nameStr := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(truncateText(displayName, nameAvail))

		y := len(lines)
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: 0,
			X2: contentW,
			Y:  y,
			ID: fmt.Sprintf("model:pick:%d", i),
		})
		lines = append(lines, padStyledRight(markStr+nameStr, contentW, bg)+sb[r])
	}

	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.ConfirmCancelBtn},
		{ID: "model:apply", Label: m.tr.BtnApply, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) aiText(key string) string {
	lang := m.tr.Lang
	switch lang {
	case "ko":
		switch key {
		case "setting_agent":
			return "AI 에이전트"
		case "modal_agent":
			return "AI 에이전트"
		case "setting_model":
			return "AI 모델"
		case "modal_model":
			return "AI 모델"
		case "model_default":
			return "기본값"
		case "models_loading":
			return "모델 목록 불러오는 중..."
		case "btn_generate":
			return "자동작성"
		case "auto":
			return "자동 (설치된 CLI 우선)"
		case "off":
			return "사용 안 함"
		case "installed":
			return "설치됨"
		case "not_found":
			return "미설치"
		case "generating":
			return "커밋 메시지 생성 중..."
		case "generated":
			return "커밋 메시지 생성 완료 (%s)"
		}
	case "ja":
		switch key {
		case "setting_agent":
			return "AI エージェント"
		case "modal_agent":
			return "AI エージェント"
		case "setting_model":
			return "AI モデル"
		case "modal_model":
			return "AI モデル"
		case "model_default":
			return "デフォルト"
		case "models_loading":
			return "モデル一覧を読み込み中..."
		case "btn_generate":
			return "自動作成"
		case "auto":
			return "自動 (検出されたCLI)"
		case "off":
			return "オフ"
		case "installed":
			return "導入済み"
		case "not_found":
			return "未導入"
		case "generating":
			return "コミットメッセージ生成中..."
		case "generated":
			return "コミットメッセージを生成しました (%s)"
		}
	case "zh-CN":
		switch key {
		case "setting_agent":
			return "AI 代理"
		case "modal_agent":
			return "AI 代理"
		case "setting_model":
			return "AI 模型"
		case "modal_model":
			return "AI 模型"
		case "model_default":
			return "默认"
		case "models_loading":
			return "正在加载模型..."
		case "btn_generate":
			return "自动编写"
		case "auto":
			return "自动 (优先已安装)"
		case "off":
			return "关闭"
		case "installed":
			return "已安装"
		case "not_found":
			return "未安装"
		case "generating":
			return "正在生成提交信息..."
		case "generated":
			return "已生成提交信息 (%s)"
		}
	case "es":
		switch key {
		case "setting_agent":
			return "Agente IA"
		case "modal_agent":
			return "Agente IA"
		case "setting_model":
			return "Modelo IA"
		case "modal_model":
			return "Modelo IA"
		case "model_default":
			return "Predeterminado"
		case "models_loading":
			return "Cargando modelos..."
		case "btn_generate":
			return "Redactar"
		case "auto":
			return "Auto (primero disponible)"
		case "off":
			return "Desactivado"
		case "installed":
			return "instalado"
		case "not_found":
			return "no instalado"
		case "generating":
			return "Generando mensaje de commit..."
		case "generated":
			return "Mensaje de commit generado (%s)"
		}
	case "fr":
		switch key {
		case "setting_agent":
			return "Agent IA"
		case "modal_agent":
			return "Agent IA"
		case "setting_model":
			return "Modèle IA"
		case "modal_model":
			return "Modèle IA"
		case "model_default":
			return "Par défaut"
		case "models_loading":
			return "Chargement des modèles..."
		case "btn_generate":
			return "Rédiger"
		case "auto":
			return "Auto (premier dispo)"
		case "off":
			return "Désactivé"
		case "installed":
			return "installé"
		case "not_found":
			return "non installé"
		case "generating":
			return "Génération du message de commit..."
		case "generated":
			return "Message de commit généré (%s)"
		}
	case "de":
		switch key {
		case "setting_agent":
			return "KI-Agent"
		case "modal_agent":
			return "KI-Agent"
		case "setting_model":
			return "KI-Modell"
		case "modal_model":
			return "KI-Modell"
		case "model_default":
			return "Standard"
		case "models_loading":
			return "Modelle werden geladen..."
		case "btn_generate":
			return "KI-Text"
		case "auto":
			return "Auto (zuerst verfügbar)"
		case "off":
			return "Aus"
		case "installed":
			return "installiert"
		case "not_found":
			return "nicht installiert"
		case "generating":
			return "Commit-Nachricht wird erstellt..."
		case "generated":
			return "Commit-Nachricht erstellt (%s)"
		}
	}
	switch key {
	case "setting_agent", "modal_agent":
		return "AI Agent"
	case "setting_model", "modal_model":
		return "AI Model"
	case "model_default":
		return "Default"
	case "models_loading":
		return "Loading models..."
	case "btn_generate":
		return "Auto Write"
	case "auto":
		return "Auto (First available)"
	case "off":
		return "Off"
	case "installed":
		return "installed"
	case "not_found":
		return "not installed"
	case "generating":
		return "Generating commit message..."
	case "generated":
		return "Generated commit message (%s)"
	}
	return key
}

func (m *App) renderHelpModal(innerW int) string {
	lines := make([]string, 0, 22)
	lines = append(lines, m.renderModalHeader("? "+m.tr.ModalHelpTitle, StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	var rows [][2]string
	if m.tr.Lang == "ko" {
		rows = [][2]string{
			{"W", "시작 화면(Welcome) 열기 / 돌아가기"},
			{"Ctrl+K / [+]", "폴더 탐색기 열기 / GitHub에서 클론"},
			{"Ctrl+B / \\", "사이드바 열기 / 닫기 토글"},
			{"[ / ] / 드래그", "사이드바 너비 조절 (경계선 마우스 드래그 가능)"},
			{", / T / B / G", "설정 / 테마 / 투명 배경 / 언어 선택"},
			{"L", "GitHub OAuth Device Flow 로그인 / 계정"},
			{"Tab / Shift+Tab", "패널 포커스 이동 (사이드바 → 메인 → 상세)"},
			{"1 / 2 / 3", "상세 탭 전환: 커밋 / 변경사항 / 파일 트리"},
			{"/", "사이드바 커밋 검색 필터 포커스"},
			{"f / p / U", "Fetch / Pull / Push"},
			{"b / S / P", "새 브랜치 / 스태시 저장 / Pull Request 생성"},
			{"o / r", "GitHub 브라우저에서 열기 / 새로고침"},
			{"Space / a / u / d", "로컬 변경: 스테이지, 전체, 해제, 되돌리기"},
			{"Ctrl+S / Alt+A", "커밋 실행 / Amend 토글"},
			{"? / q / Ctrl+C", "도움말 / 종료"},
		}
	} else {
		rows = [][2]string{
			{"W", "Open / Return from Welcome Launch Screen"},
			{"Ctrl+K / [+]", "Folder Explorer / Clone from GitHub"},
			{"Ctrl+B / \\", "Toggle Sidebar Show / Hide"},
			{"[ / ] / Drag", "Resize Sidebar (or drag divider with mouse)"},
			{", / T / B / G", "Settings / Theme / Transparent BG / Language"},
			{"L", "GitHub OAuth Device Flow Login / Account"},
			{"Tab / Shift+Tab", "Cycle focus: Sidebar → Main → Detail"},
			{"1 / 2 / 3", "Switch Detail Tab: Commit / Changes / File Tree"},
			{"/", "Focus Commit Filter in Sidebar"},
			{"f / p / U", "Fetch / Pull / Push"},
			{"b / S / P", "Create Branch / Save Stash / Create Pull Request"},
			{"o / r", "Open on GitHub in Browser / Refresh"},
			{"Space / a / u / d", "Local Changes: Stage/Unstage, All, Unstage All, Discard"},
			{"Ctrl+S / Alt+A", "Commit / Toggle Amend"},
			{"? / q / Ctrl+C", "Help / Quit"},
		}
	}
	for _, r := range rows {
		kStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Bold(true).Render("  " + padRight(r[0], 18))
		vAvail := max(10, innerW-22)
		vStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Render(truncateText(r[1], vAvail))
		lines = append(lines, padStyledRight(kStr+" "+vStr, innerW, ColorSidebarBg))
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "modal:close", Label: m.tr.BtnClose, Primary: true},
	})
	return strings.Join(lines, "\n")
}

type licenseEntry struct {
	name    string
	scope   string
	license string
	author  string
}

func (m *App) renderLicensesModal(innerW int) string {
	lines := make([]string, 0, 26)
	lines = append(lines, m.renderModalHeader("§ "+m.licensesLabel(), StyleModalTitle, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	entries := []licenseEntry{
		{
			name:    "SparkleGit",
			license: "MIT License",
			author:  "© 2026 Lawnect Inc. (github.com/lawnect/sparklegit)",
		},
		{
			name:    "Bubble Tea, Bubbles, Lip Gloss",
			license: "MIT License",
			author:  "Charmbracelet, Inc.",
		},
		{
			name:    "Termenv",
			license: "MIT License",
			author:  "Christian Muehlhaeuser",
		},
		{
			name:    "Chroma v2",
			license: "MIT License",
			author:  "Alec Thomas",
		},
		{
			name:    "go-runewidth",
			license: "MIT License",
			author:  "Yasuhiro Matsumoto",
		},
		{
			name:    "go-colorful",
			license: "MIT License",
			author:  "Lucas Beyer",
		},
		{
			name:    "SwiftTerm",
			scope:   "macOS App",
			license: "MIT License",
			author:  "Miguel de Icaza",
		},
		{
			name:    "JetBrainsMono Nerd Font",
			scope:   "macOS App",
			license: "SIL Open Font License 1.1",
			author:  "JetBrains s.r.o. & Nerd Fonts",
		},
	}

	contentW := max(10, innerW-1)
	wrapW := max(16, contentW-4)
	bodyLines := make([]string, 0, len(entries)*2)
	for _, e := range entries {
		title := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).Render("  • " + e.name)
		if e.scope != "" {
			title += lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(" (" + e.scope + ")")
		}
		bodyLines = append(bodyLines, padStyledRight(title, contentW, ColorSidebarBg))

		detailPlain := e.license + " · " + e.author
		wrapped := wrapPlainLines(detailPlain, wrapW)
		for wi, wl := range wrapped {
			var detail string
			if wi == 0 {
				if idx := strings.Index(wl, " · "); idx >= 0 {
					licPart := wl[:idx]
					restPart := wl[idx:]
					detail = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Render("    "+licPart) +
						lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(restPart)
				} else {
					detail = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Render("    " + wl)
				}
			} else {
				detail = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("    " + wl)
			}
			bodyLines = append(bodyLines, padStyledRight(detail, contentW, ColorSidebarBg))
		}
	}

	viewH := clamp(m.height-10, 6, 18)
	if len(bodyLines) < viewH {
		viewH = max(1, len(bodyLines))
	}
	maxOff := max(0, len(bodyLines)-viewH)
	m.modal.LicensesOffset = clamp(m.modal.LicensesOffset, 0, maxOff)
	m.modal.LicensesTopY = len(lines)
	m.modal.LicensesViewH = viewH
	m.modal.LicensesTotal = len(bodyLines)

	sb := renderModalScrollbar(viewH, len(bodyLines), m.modal.LicensesOffset)
	for r := 0; r < viewH; r++ {
		idx := m.modal.LicensesOffset + r
		if idx >= len(bodyLines) {
			lines = append(lines, padStyledRight("", contentW, ColorSidebarBg)+sb[r])
			continue
		}
		lines = append(lines, bodyLines[idx]+sb[r])
	}

	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	footerNote := "  Press [Esc] to close · [↑/↓] to scroll"
	if m.tr.Lang == "ko" {
		footerNote = "  [Esc] 닫기 · [↑/↓] 스크롤"
	}
	noteLine := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextDim).Render(truncateText(footerNote, max(10, innerW-2)))
	lines = append(lines, padStyledRight(noteLine, innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: m.modalCancelHitID(), Label: m.tr.BtnClose, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderConfirmModal(innerW int) string {
	c := &m.modal.Confirm

	titlePrefix := "◆ "
	titleSt := StyleModalTitle.Foreground(ColorBlue)
	if c.Danger {
		titlePrefix = "⚠ "
		titleSt = StyleModalTitle.Foreground(ColorRed)
	}
	lines := make([]string, 0, 12)
	lines = append(lines, m.renderModalHeader(titlePrefix+c.Title, titleSt, innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	for _, para := range strings.Split(c.Message, "\n") {
		if strings.TrimSpace(para) == "" {
			lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
			continue
		}
		for _, wl := range wrapPlainLines(para, max(16, innerW-4)) {
			line := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Render("  " + wl)
			lines = append(lines, padStyledRight(line, innerW, ColorSidebarBg))
		}
	}
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "confirm:confirm", Label: m.tr.ConfirmConfirmBtn, Selected: c.Cursor == 0, Danger: c.Danger},
		{ID: "confirm:cancel", Label: m.tr.ConfirmCancelBtn, Selected: c.Cursor == 1},
	})
	return strings.Join(lines, "\n")
}

func (m *App) renderGitErrorModal(innerW int) string {
	title := strings.TrimSpace(m.modal.ErrorTitle)
	if title == "" {
		if m.lang == "ko" {
			title = "Git 작업 실패"
		} else {
			title = "Git operation failed"
		}
	}

	lines := make([]string, 0, 20)
	lines = append(lines, m.renderModalHeader("✗ "+title, StyleModalTitle.Foreground(ColorRed), innerW), m.modalDashDiv(innerW))
	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))

	rawBody := strings.ReplaceAll(m.modal.ErrorBody, "\r\n", "\n")
	rawBody = strings.ReplaceAll(rawBody, "\r", "\n")
	rawBody = strings.ReplaceAll(rawBody, "\t", "    ")
	rawBody = strings.TrimSpace(rawBody)

	contentW := max(10, innerW-1)
	wrapW := max(12, contentW-2)
	var wrappedLines []string
	if rawBody == "" {
		wrappedLines = wrapPlainLines(title, wrapW)
	} else {
		for _, ln := range strings.Split(rawBody, "\n") {
			if ln == "" {
				wrappedLines = append(wrappedLines, "")
				continue
			}
			wrappedLines = append(wrappedLines, wrapPlainLines(ln, wrapW)...)
		}
	}
	if len(wrappedLines) == 0 {
		wrappedLines = []string{title}
	}

	maxViewH := clamp(m.height-12, 4, 14)
	viewH := min(maxViewH, max(1, len(wrappedLines)))
	maxOff := max(0, len(wrappedLines)-viewH)
	m.modal.ErrorOffset = clamp(m.modal.ErrorOffset, 0, maxOff)
	m.modal.ErrorTopY = len(lines)
	m.modal.ErrorViewH = viewH
	m.modal.ErrorTotal = len(wrappedLines)

	boxBg := ColorPanelHeaderBg
	sb := renderModalScrollbar(viewH, len(wrappedLines), m.modal.ErrorOffset)
	for r := 0; r < viewH; r++ {
		idx := m.modal.ErrorOffset + r
		if idx >= len(wrappedLines) {
			lines = append(lines, padStyledRight("", contentW, boxBg)+sb[r])
			continue
		}
		txt := wrappedLines[idx]
		trimmed := strings.ToLower(strings.TrimSpace(txt))
		fg := ColorText
		if strings.HasPrefix(trimmed, "fatal:") || strings.HasPrefix(trimmed, "error:") || strings.HasPrefix(trimmed, "!") {
			fg = ColorRed
		}
		styled := lipgloss.NewStyle().Background(boxBg).Foreground(fg).Render(" " + txt)
		lines = append(lines, padStyledRight(styled, contentW, boxBg)+sb[r])
	}

	lines = append(lines, padStyledRight("", innerW, ColorSidebarBg))
	lines = append(lines, m.modalDashDiv(innerW))

	footerY := len(lines)
	aiEnabled := !m.isAIDisabled()
	if !aiEnabled {
		m.modal.ErrorFocusBtn = 1
	} else {
		m.modal.ErrorFocusBtn = clamp(m.modal.ErrorFocusBtn, 0, 1)
	}

	type footerBtn struct {
		id     string
		render string
		width  int
	}
	var btns []footerBtn
	if aiEnabled {
		fixText := "Fix with Assistant"
		if m.lang == "ko" {
			fixText = "Assistant로 해결"
		}
		var fixBtn string
		if m.modal.ErrorFocusBtn == 0 {
			fixBtn = lipgloss.NewStyle().
				Background(ColorSelectionBg).
				Foreground(ColorSelectionFg).
				Bold(true).
				Padding(0, 2).
				Render("✦ " + fixText)
		} else {
			padBg := lipgloss.NewStyle().Background(ColorButtonBg).Render("  ")
			star := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorPurple).Bold(true).Render("✦ ")
			lbl := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorButtonFg).Render(fixText)
			fixBtn = padBg + star + lbl + padBg
		}
		btns = append(btns, footerBtn{id: "git_err:fix_ai", render: fixBtn, width: lipgloss.Width(fixBtn)})
	}

	closeFocused := !aiEnabled || m.modal.ErrorFocusBtn == 1
	closeSt := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorButtonFg).Padding(0, 2)
	if closeFocused {
		closeSt = lipgloss.NewStyle().Background(ColorSelectionBg).Foreground(ColorSelectionFg).Bold(true).Padding(0, 2)
	}
	closeBtn := closeSt.Render(m.tr.BtnClose)
	btns = append(btns, footerBtn{id: "git_err:close", render: closeBtn, width: lipgloss.Width(closeBtn)})

	totalBtnW := 0
	for i, b := range btns {
		if i > 0 {
			totalBtnW++ // 1-space gap between buttons
		}
		totalBtnW += b.width
	}

	leftStr := ""
	leftW := 0
	if len(wrappedLines) > viewH {
		hint := " ↑/↓ scroll"
		if m.lang == "ko" {
			hint = " ↑/↓ 스크롤"
		}
		availLeft := innerW - totalBtnW - 1
		if availLeft >= 4 {
			hint = truncateText(hint, availLeft)
			leftStr = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextDim).Render(hint)
			leftW = lipgloss.Width(leftStr)
		}
	}

	gapW := max(1, innerW-leftW-totalBtnW)
	gap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	btnGap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
	curX := leftW + gapW
	var row strings.Builder
	row.WriteString(leftStr)
	row.WriteString(gap)
	for i, b := range btns {
		if i > 0 {
			row.WriteString(btnGap)
			curX++
		}
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: curX,
			X2: curX + b.width,
			Y:  footerY,
			ID: b.id,
		})
		row.WriteString(b.render)
		curX += b.width
	}
	lines = append(lines, padStyledRight(row.String(), innerW, ColorSidebarBg))
	return strings.Join(lines, "\n")
}

type conflictTreeNode struct {
	Name        string
	FullPath    string
	IsDir       bool
	ConflictIdx int
	Children    []*conflictTreeNode
	childMap    map[string]*conflictTreeNode
}

type conflictTreeRow struct {
	IsDir       bool
	Name        string
	FullPath    string
	Depth       int
	TreePrefix  string
	ConflictIdx int
}

func buildConflictTreeRows(files []git.ConflictFile, expanded map[string]bool) []conflictTreeRow {
	if len(files) == 0 {
		return nil
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return buildModalFileTreeRows(paths, expanded)
}

func buildModalFileTreeRows(paths []string, expanded map[string]bool) []conflictTreeRow {
	if len(paths) == 0 {
		return nil
	}
	root := &conflictTreeNode{
		IsDir:       true,
		ConflictIdx: -1,
		childMap:    make(map[string]*conflictTreeNode),
	}
	for i, rawPath := range paths {
		p := filepath.ToSlash(strings.TrimSpace(rawPath))
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		cur := root
		var acc strings.Builder
		for idx, part := range parts {
			if part == "" {
				continue
			}
			if acc.Len() > 0 {
				acc.WriteByte('/')
			}
			acc.WriteString(part)
			full := acc.String()
			isLastPart := idx == len(parts)-1
			child, ok := cur.childMap[part]
			if !ok {
				child = &conflictTreeNode{
					Name:        part,
					FullPath:    full,
					IsDir:       !isLastPart,
					ConflictIdx: -1,
				}
				if !isLastPart {
					child.childMap = make(map[string]*conflictTreeNode)
					if expanded != nil {
						if _, seen := expanded[full]; !seen {
							expanded[full] = true
						}
					}
				} else {
					child.ConflictIdx = i
				}
				cur.childMap[part] = child
				cur.Children = append(cur.Children, child)
			} else if isLastPart {
				child.ConflictIdx = i
			}
			cur = child
		}
	}

	var sortNode func(n *conflictTreeNode)
	sortNode = func(n *conflictTreeNode) {
		sort.SliceStable(n.Children, func(i, j int) bool {
			a, b := n.Children[i], n.Children[j]
			if a.IsDir != b.IsDir {
				return a.IsDir
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		})
		for _, c := range n.Children {
			if c.IsDir {
				sortNode(c)
			}
		}
	}
	sortNode(root)

	out := make([]conflictTreeRow, 0, len(paths)*2)
	var walk func(n *conflictTreeNode, indent string, depth int)
	walk = func(n *conflictTreeNode, indent string, depth int) {
		for i, c := range n.Children {
			isLast := i == len(n.Children)-1
			prefix := ""
			nextIndent := ""
			if depth > 0 {
				branch := "├─ "
				nextIndent = indent + "│  "
				if isLast {
					branch = "└─ "
					nextIndent = indent + "   "
				}
				prefix = indent + branch
			}
			if c.IsDir {
				out = append(out, conflictTreeRow{
					IsDir:       true,
					Name:        c.Name,
					FullPath:    c.FullPath,
					Depth:       depth,
					TreePrefix:  prefix,
					ConflictIdx: -1,
				})
				if expanded == nil || expanded[c.FullPath] {
					walk(c, nextIndent, depth+1)
				}
			} else {
				out = append(out, conflictTreeRow{
					IsDir:       false,
					Name:        c.Name,
					FullPath:    c.FullPath,
					Depth:       depth,
					TreePrefix:  prefix,
					ConflictIdx: c.ConflictIdx,
				})
			}
		}
	}
	walk(root, "", 0)
	return out
}

type conflictSBSRow struct {
	IsHunk    bool
	HunkIdx   int
	HunkLabel string
	LeftNum   string
	LeftText  string
	LeftKind  sbsKind
	RightNum  string
	RightText string
	RightKind sbsKind
}

func parseConflictSideBySide(content string, isKo bool) []conflictSBSRow {
	rows, _ := parseConflictSideBySideWithCount(content, isKo)
	return rows
}

func countConflictHunks(content string) int {
	if content == "" {
		return 0
	}
	_, n := parseConflictSideBySideWithCount(content, false)
	return n
}

func parseConflictSideBySideWithCount(content string, isKo bool) ([]conflictSBSRow, int) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	rawLines := strings.Split(norm, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	const (
		stNormal = iota
		stOurs
		stBase
		stTheirs
	)
	isSepMarker := func(trimmed string) bool {
		if len(trimmed) < 7 {
			return false
		}
		return strings.Trim(trimmed, "=") == "" || strings.HasPrefix(trimmed, "======= ") || strings.HasPrefix(trimmed, "=======\t")
	}

	out := make([]conflictSBSRow, 0, len(rawLines))
	state := stNormal
	conflictNum := 0
	oursNum, theirsNum := 1, 1
	var oursBuf, theirsBuf []string

	flushConflict := func(hunkIdx int) {
		n := max(len(oursBuf), len(theirsBuf))
		for i := 0; i < n; i++ {
			var r conflictSBSRow
			r.HunkIdx = hunkIdx
			if i < len(oursBuf) {
				r.LeftNum = strconv.Itoa(oursNum)
				r.LeftText = oursBuf[i]
				r.LeftKind = sbsAdd
				oursNum++
			} else {
				r.LeftKind = sbsEmpty
			}
			if i < len(theirsBuf) {
				r.RightNum = strconv.Itoa(theirsNum)
				r.RightText = theirsBuf[i]
				r.RightKind = sbsDel
				theirsNum++
			} else {
				r.RightKind = sbsEmpty
			}
			out = append(out, r)
		}
		oursBuf = oursBuf[:0]
		theirsBuf = theirsBuf[:0]
	}

	for _, raw := range rawLines {
		trimmed := strings.TrimRight(raw, "\r")
		switch state {
		case stNormal:
			if strings.HasPrefix(trimmed, "<<<<<<<") {
				hunkIdx := conflictNum
				conflictNum++
				lbl := fmt.Sprintf("── Conflict #%d ──", conflictNum)
				if isKo {
					lbl = fmt.Sprintf("── 충돌 #%d ──", conflictNum)
				}
				out = append(out, conflictSBSRow{
					IsHunk:    true,
					HunkIdx:   hunkIdx,
					HunkLabel: lbl,
				})
				state = stOurs
				oursBuf = oursBuf[:0]
				theirsBuf = theirsBuf[:0]
			} else {
				txt := strings.ReplaceAll(trimmed, "\t", "    ")
				out = append(out, conflictSBSRow{
					HunkIdx:   -1,
					LeftNum:   strconv.Itoa(oursNum),
					LeftText:  txt,
					LeftKind:  sbsContext,
					RightNum:  strconv.Itoa(theirsNum),
					RightText: txt,
					RightKind: sbsContext,
				})
				oursNum++
				theirsNum++
			}
		case stOurs:
			if strings.HasPrefix(trimmed, "|||||||") {
				state = stBase
			} else if isSepMarker(trimmed) {
				state = stTheirs
			} else {
				oursBuf = append(oursBuf, strings.ReplaceAll(trimmed, "\t", "    "))
			}
		case stBase:
			if isSepMarker(trimmed) {
				state = stTheirs
			}
		case stTheirs:
			if strings.HasPrefix(trimmed, ">>>>>>>") {
				flushConflict(conflictNum - 1)
				state = stNormal
			} else {
				theirsBuf = append(theirsBuf, strings.ReplaceAll(trimmed, "\t", "    "))
			}
		}
	}
	if state != stNormal {
		flushConflict(conflictNum - 1)
	}
	return out, conflictNum
}

func renderConflictActionPill(icon, label string, fg, bg lipgloss.Color, bold bool) string {
	pad := lipgloss.NewStyle().Background(bg).Render(" ")
	lblSt := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(bold)
	if icon != "" {
		icSt := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(true)
		return pad + paintSolidBg(icSt.Render(icon), bg) + pad + lblSt.Render(label) + pad
	}
	return pad + lblSt.Render(label) + pad
}

func (m *App) renderMergeConflictModal(innerW, innerH int) string {
	isKo := m.tr.Lang == "ko"
	n := len(m.modal.Conflicts)
	idx := 0
	var selected *git.ConflictFile
	if n > 0 {
		idx = clamp(m.modal.ConflictCursor, 0, n-1)
		m.modal.ConflictCursor = idx
		selected = &m.modal.Conflicts[idx]
	} else {
		m.modal.ConflictCursor = 0
	}

	var parsed []conflictSBSRow
	var hunkCount int
	if selected != nil && !selected.Binary && selected.Content != "" {
		parsed, hunkCount = parseConflictSideBySideWithCount(selected.Content, isKo)
		if hunkCount > 0 {
			if len(m.modal.ConflictHunkChoices) != hunkCount {
				m.modal.ConflictHunkChoices = make([]git.ConflictHunkChoice, hunkCount)
			}
		} else {
			m.modal.ConflictHunkChoices = nil
		}
	} else {
		m.modal.ConflictHunkChoices = nil
	}

	// 1. Header Row (Y = 0)
	refreshLbl := "Refresh"
	titleText := fmt.Sprintf("⚠ Merge Conflicts (%d files)", n)
	if n == 1 {
		titleText = "⚠ Merge Conflicts (1 file)"
	}
	if isKo {
		refreshLbl = "새로고침"
		titleText = fmt.Sprintf("⚠ 병합 충돌 (%d개 파일)", n)
	}

	refreshBtn := renderToolbarPill("↻", refreshLbl, ColorBlue, false)
	closeBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorTextMuted).
		Render(" ✕ ")
	refreshW := lipgloss.Width(refreshBtn)
	closeW := lipgloss.Width(closeBtn)
	sp := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
	rightHdrW := refreshW + 1 + closeW
	if innerW < rightHdrW+16 {
		refreshBtn = renderToolbarPill("↻", "", ColorBlue, false)
		refreshW = lipgloss.Width(refreshBtn)
		rightHdrW = refreshW + 1 + closeW
	}
	m.modal.RelHits = append(m.modal.RelHits,
		modalHit{X1: innerW - rightHdrW, X2: innerW - closeW - 1, Y: 0, ID: "conflict:refresh"},
		modalHit{X1: innerW - closeW, X2: innerW, Y: 0, ID: "modal:close"},
	)

	availLeftHdr := max(8, innerW-rightHdrW-1)
	titleStr := StyleModalTitle.Foreground(ColorYellow).Background(ColorSidebarBg).Bold(true).
		Render(truncateText(titleText, availLeftHdr))
	leftHdr := titleStr
	if selected != nil {
		rem := availLeftHdr - lipgloss.Width(titleStr) - 2
		if rem >= 8 {
			badgeTxt := truncateText(selected.Path, rem-2)
			badge := lipgloss.NewStyle().
				Background(ColorPanelHeaderBg).
				Foreground(ColorCyan).
				Bold(true).
				Render(" " + badgeTxt + " ")
			leftHdr += lipgloss.NewStyle().Background(ColorSidebarBg).Render("  ") + badge
		}
	}
	hdrGapW := max(1, innerW-lipgloss.Width(leftHdr)-rightHdrW)
	hdrRow := leftHdr + lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", hdrGapW)) + refreshBtn + sp + closeBtn

	lines := make([]string, 0, innerH)
	lines = append(lines, padStyledRight(hdrRow, innerW, ColorSidebarBg), m.modalDashDiv(innerW))

	// 2. Prepare Footer Action Bar first so bodyH fits exact innerH
	type pillBtn struct {
		id       string
		render   string
		width    int
		joinPrev bool
	}
	makePill := func(id, render string) pillBtn {
		return pillBtn{id: id, render: render, width: lipgloss.Width(render)}
	}

	prevLbl, nextLbl := "← Prev", "Next →"
	fixLbl := "Fix with Assistant"
	oursLbl, theirsLbl, bothLbl := "Ours", "Theirs", "Apply Both"
	editorLbl, stageLbl, abortLbl, completeLbl := "Editor", "Stage", "Abort", "Complete"
	if isKo {
		prevLbl, nextLbl = "← 이전", "다음 →"
		fixLbl = "Assistant로 해결"
		oursLbl, theirsLbl, bothLbl = "현재 적용", "수신 적용", "둘 다 적용"
		editorLbl, stageLbl, abortLbl, completeLbl = "편집기", "스테이지", "병합 중단", "병합 완료"
	}

	canPrev := n > 1 && idx > 0
	canNext := n > 1 && idx < n-1
	prevFg := ColorButtonFg
	if !canPrev {
		prevFg = ColorTextMuted
	}
	nextFg := ColorButtonFg
	if !canNext {
		nextFg = ColorTextMuted
	}
	prevBtn := makePill("conflict:prev_file", renderConflictActionPill("", prevLbl, prevFg, ColorButtonBg, false))
	nextBtn := makePill("conflict:next_file", renderConflictActionPill("", nextLbl, nextFg, ColorButtonBg, false))

	var fixBtn pillBtn
	hasAI := !m.isAIDisabled()
	if hasAI {
		fixBtn = makePill("conflict:fix_ai", renderToolbarPill("✦", fixLbl, ColorPurple, false))
	}

	canChooseSide := selected != nil
	canBoth := selected != nil && !selected.Binary
	oursFg, theirsFg, bothFg := ColorGreen, ColorRed, ColorBlue
	if !canChooseSide {
		oursFg, theirsFg = ColorTextMuted, ColorTextMuted
	}
	if !canBoth {
		bothFg = ColorTextMuted
	}
	openFg, stageFg := ColorButtonFg, ColorCyan
	if selected == nil {
		openFg, stageFg = ColorTextMuted, ColorTextMuted
	}

	nextBtn.joinPrev = true
	isBinary := selected != nil && selected.Binary
	var resolveBtns []pillBtn
	if isBinary {
		oursBtn := makePill("conflict:ours", renderConflictActionPill("", oursLbl, oursFg, ColorButtonBg, canChooseSide))
		theirsBtn := makePill("conflict:theirs", renderConflictActionPill("", theirsLbl, theirsFg, ColorButtonBg, canChooseSide))
		theirsBtn.joinPrev = true
		resolveBtns = []pillBtn{oursBtn, theirsBtn}
	} else {
		bothBtn := makePill("conflict:both", renderConflictActionPill("", bothLbl, bothFg, ColorButtonBg, canBoth))
		resolveBtns = []pillBtn{bothBtn}
	}
	openBtn := makePill("conflict:open", renderConflictActionPill("", editorLbl, openFg, ColorButtonBg, false))
	stageIcon := "+"
	if selected != nil && !selected.Binary && len(m.modal.ConflictHunkChoices) > 0 {
		totalHunks := len(m.modal.ConflictHunkChoices)
		chosenCount := countChosenConflictHunks(m.modal.ConflictHunkChoices)
		if chosenCount > 0 {
			stageIcon = "✓"
			if isKo {
				stageLbl = fmt.Sprintf("선택 적용 (%d/%d)", chosenCount, totalHunks)
			} else {
				stageLbl = fmt.Sprintf("Apply (%d/%d)", chosenCount, totalHunks)
			}
			if chosenCount == totalHunks {
				stageFg = ColorGreen
			}
		}
	}
	stageBtn := makePill("conflict:stage", renderConflictActionPill(stageIcon, stageLbl, stageFg, ColorButtonBg, selected != nil))
	stageBtn.joinPrev = true
	abortBtn := makePill("conflict:abort", renderConflictActionPill("✕", abortLbl, ColorRed, ColorButtonBg, true))

	allResolved := n == 0
	compFg := ColorTextMuted
	if allResolved {
		compFg = ColorSelectionFg
	}
	completeBtn := makePill("conflict:complete", renderToolbarPill("✓", completeLbl, compFg, allResolved))
	completeBtn.joinPrev = true

	leftAll := []pillBtn{prevBtn, nextBtn}
	if hasAI {
		leftAll = append(leftAll, fixBtn)
	}
	rightAll := make([]pillBtn, 0, 4+len(resolveBtns))
	rightAll = append(rightAll, openBtn, stageBtn)
	rightAll = append(rightAll, resolveBtns...)
	rightAll = append(rightAll, abortBtn, completeBtn)

	measureGroup := func(bs []pillBtn) int {
		w := 0
		for i, b := range bs {
			if i > 0 {
				w++
			}
			w += b.width
		}
		return w
	}

	oneRowFooter := measureGroup(leftAll)+2+measureGroup(rightAll) <= innerW
	footerRows := 2
	if oneRowFooter {
		footerRows = 1
	}

	// 3. Column Sizing & Subheader (Y = 2, 3)
	treeW := clamp(innerW/4, 20, 30)
	if innerW-treeW-2 < 17 {
		treeW = max(12, innerW-19)
	}
	diffAreaW := max(10, innerW-treeW-2)
	leftPaneW := max(4, (diffAreaW-1)/2)
	rightPaneW := max(4, diffAreaW-1-leftPaneW)

	treeHdrLbl := "Conflicted Files"
	oursHdrLbl := "Current · HEAD"
	theirsHdrLbl := "Incoming · Theirs"
	if isKo {
		treeHdrLbl = "충돌 파일"
		oursHdrLbl = "현재 · HEAD"
		theirsHdrLbl = "수신 · Incoming"
	}

	vSep := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("│")
	sbBlank := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
	subHdrY := len(lines)
	pickLbl := "Select"
	if isKo {
		pickLbl = "선택"
	}
	treeFocused := m.modal.ConflictFocus == 0
	diffFocused := !treeFocused
	renderPaneSubHdr := func(label string, pillFg, lblFg lipgloss.Color, bold bool, paneW, paneStartX int, hitID string) string {
		if canChooseSide {
			pickPill := renderConflictActionPill("✓", pickLbl, pillFg, ColorButtonBg, true)
			pickW := lipgloss.Width(pickPill)
			if paneW >= pickW+8 {
				maxLblW := max(2, paneW-pickW-3)
				lblPart := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(lblFg).Bold(bold).
					Render(" " + truncateText(label, maxLblW))
				lblW := lipgloss.Width(lblPart)
				gapW := max(1, paneW-lblW-pickW-1)
				btnX := paneStartX + lblW + gapW
				m.modal.RelHits = append(m.modal.RelHits, modalHit{
					X1: btnX, X2: btnX + pickW, Y: subHdrY, ID: hitID,
				})
				gapPart := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
				tailSp := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
				return padStyledRight(lblPart+gapPart+pickPill+tailSp, paneW, ColorSidebarBg)
			}
		}
		return padStyledRight(
			lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(lblFg).Bold(bold).
				Render(" "+truncateText(label, max(2, paneW-2))),
			paneW, ColorSidebarBg,
		)
	}
	treeHdrFg := ColorTextMuted
	if treeFocused {
		treeHdrFg = ColorBorderActive
	}
	treeHdrCell := padStyledRight(
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(treeHdrFg).Bold(treeFocused).
			Render(" "+truncateText(treeHdrLbl, max(2, treeW-2))),
		treeW, ColorSidebarBg,
	)
	oursLblFg := ColorGreen
	theirsLblFg := ColorRed
	if diffFocused {
		oursLblFg = ColorBorderActive
		theirsLblFg = ColorBorderActive
	}
	oursHdrCell := renderPaneSubHdr(oursHdrLbl, ColorGreen, oursLblFg, diffFocused, leftPaneW, treeW+1, "conflict:ours")
	theirsHdrCell := renderPaneSubHdr(theirsHdrLbl, ColorRed, theirsLblFg, diffFocused, rightPaneW, treeW+1+leftPaneW+1, "conflict:theirs")
	lines = append(lines, treeHdrCell+vSep+oursHdrCell+vSep+theirsHdrCell+sbBlank)

	treeDivFg, treeDivCh := ColorBorder, "╌"
	diffDivFg, diffDivCh := ColorBorder, "╌"
	if treeFocused {
		treeDivFg, treeDivCh = ColorBorderActive, "━"
	} else {
		diffDivFg, diffDivCh = ColorBorderActive, "━"
	}
	subDiv := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(treeDivFg).Render(strings.Repeat(treeDivCh, treeW)) +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("┼") +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(diffDivFg).Render(strings.Repeat(diffDivCh, leftPaneW)) +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("┼") +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(diffDivFg).Render(strings.Repeat(diffDivCh, rightPaneW)) +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("╌")
	lines = append(lines, subDiv)

	// 4. Body Rows (3 Columns)
	bodyH := max(4, innerH-5-footerRows)
	bodyTopY := len(lines)
	m.modal.ConflictTopY = bodyTopY
	m.modal.ConflictViewH = bodyH
	m.modal.ConflictTreeW = treeW
	m.modal.ConflictDiffX1 = treeW + 1
	m.modal.ConflictSBRelX = innerW - 1

	hdrRows := 0
	stagedH := 0
	topTreeH := bodyH
	if bodyH >= 7 {
		hdrRows = 2 // 1 horizontal divider + 1 staged subheader
		avail := bodyH - hdrRows
		if len(m.modal.ConflictStaged) == 0 {
			stagedH = 1
			topTreeH = avail - stagedH
		} else if n == 0 {
			topTreeH = min(4, avail-1)
			stagedH = avail - topTreeH
		} else {
			topTreeH = max(4, (bodyH*60)/100)
			if topTreeH > avail-1 {
				topTreeH = avail - 1
			}
			stagedH = avail - topTreeH
		}
	}
	m.modal.ConflictTreeH = topTreeH

	if m.modal.ConflictTreeExpanded == nil {
		m.modal.ConflictTreeExpanded = make(map[string]bool)
	}
	treeRows := buildConflictTreeRows(m.modal.Conflicts, m.modal.ConflictTreeExpanded)
	m.modal.ConflictTreeTotal = len(treeRows)
	maxTreeOff := max(0, len(treeRows)-topTreeH)
	m.modal.ConflictTreeOffset = clamp(m.modal.ConflictTreeOffset, 0, maxTreeOff)

	hasTreeSB := len(treeRows) > topTreeH
	treeContentW := treeW
	var treeSB []string
	if hasTreeSB {
		treeContentW = max(6, treeW-1)
		treeSB = renderModalScrollbar(topTreeH, len(treeRows), m.modal.ConflictTreeOffset)
	}

	renderTreeDirRow := func(tr conflictTreeRow, expanded bool, contentW int) string {
		pfx := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render(" " + tr.TreePrefix)
		icon := "\ue5ff "
		if expanded {
			icon = "\ue5fe "
		}
		ic := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBlue).Bold(true).Render(icon)
		avail := max(2, contentW-lipgloss.Width(pfx)-lipgloss.Width(ic))
		name := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).
			Render(truncateText(tr.Name+"/", avail))
		return padStyledRight(pfx+ic+name, contentW, ColorSidebarBg)
	}

	treeLines := make([]string, bodyH)
	for r := 0; r < topTreeH; r++ {
		if n == 0 {
			if r == 0 {
				lbl := " ✓ All resolved"
				if isKo {
					lbl = " ✓ 모두 해결됨"
				}
				cell := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorGreen).Bold(true).
					Render(truncateText(lbl, treeW))
				treeLines[r] = padStyledRight(cell, treeW, ColorSidebarBg)
			} else {
				treeLines[r] = padStyledRight("", treeW, ColorSidebarBg)
			}
			continue
		}
		ti := m.modal.ConflictTreeOffset + r
		if ti >= len(treeRows) {
			if hasTreeSB {
				treeLines[r] = padStyledRight("", treeContentW, ColorSidebarBg) + treeSB[r]
			} else {
				treeLines[r] = padStyledRight("", treeW, ColorSidebarBg)
			}
			continue
		}
		tr := treeRows[ti]
		y := bodyTopY + r
		if tr.IsDir {
			cell := renderTreeDirRow(tr, m.modal.ConflictTreeExpanded[tr.FullPath], treeContentW)
			if hasTreeSB {
				cell += treeSB[r]
			}
			treeLines[r] = cell
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: 0, X2: treeContentW, Y: y, ID: "conflict:dir:" + tr.FullPath,
			})
		} else {
			isSel := selected != nil && tr.ConflictIdx == idx
			rowBg := ColorSidebarBg
			nameFg := ColorText
			pfxFg := ColorBorder
			if isSel {
				nameFg = ColorTextBright
				pfxFg = ColorTextMuted
				if treeFocused {
					rowBg = ColorSelectionDim
				} else {
					rowBg = ColorButtonBg
				}
			}
			pfx := lipgloss.NewStyle().Background(rowBg).Foreground(pfxFg).Render(" " + tr.TreePrefix)
			badge := statusBadgeStyle("U").Background(rowBg).Render("U")
			sp := lipgloss.NewStyle().Background(rowBg).Render(" ")
			avail := max(2, treeContentW-lipgloss.Width(pfx)-lipgloss.Width(badge)-1)
			name := lipgloss.NewStyle().Background(rowBg).Foreground(nameFg).Bold(isSel).
				Render(truncateText(tr.Name, avail))
			cell := padStyledRight(pfx+badge+sp+name, treeContentW, rowBg)
			if hasTreeSB {
				cell += treeSB[r]
			}
			treeLines[r] = cell
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: 0, X2: treeContentW, Y: y, ID: fmt.Sprintf("conflict:file:%d", tr.ConflictIdx),
			})
		}
	}

	if hdrRows == 2 {
		treeLines[topTreeH] = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).
			Render(strings.Repeat("╌", treeW))
		stagedCount := len(m.modal.ConflictStaged)
		stagedTitle := "Staged"
		if isKo {
			stagedTitle = "스테이지됨"
		}
		countStr := fmt.Sprintf(" (%d)", stagedCount)
		if stagedCount > 0 {
			icon := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorGreen).Bold(true).Render(" ✓ ")
			lblAvail := max(2, treeW-lipgloss.Width(icon)-lipgloss.Width(countStr)-1)
			lbl := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).
				Render(truncateText(stagedTitle, lblAvail))
			cnt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorGreen).Bold(true).Render(countStr)
			treeLines[topTreeH+1] = padStyledRight(icon+lbl+cnt, treeW, ColorSidebarBg)
		} else {
			lbl := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).
				Render(" " + truncateText(stagedTitle+countStr, max(2, treeW-2)))
			treeLines[topTreeH+1] = padStyledRight(lbl, treeW, ColorSidebarBg)
		}
	}

	stagedStartR := topTreeH + hdrRows
	m.modal.ConflictStagedTopY = bodyTopY + stagedStartR
	m.modal.ConflictStagedH = stagedH
	if stagedH > 0 {
		if len(m.modal.ConflictStaged) == 0 {
			m.modal.ConflictStagedTotal = 0
			m.modal.ConflictStagedOffset = 0
			emptyTxt := " (none)"
			if isKo {
				emptyTxt = " (없음)"
			}
			treeLines[stagedStartR] = padStyledRight(
				lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).
					Render(truncateText(emptyTxt, treeW)),
				treeW, ColorSidebarBg,
			)
			for sr := 1; sr < stagedH; sr++ {
				treeLines[stagedStartR+sr] = padStyledRight("", treeW, ColorSidebarBg)
			}
		} else {
			if m.modal.ConflictStagedExpanded == nil {
				m.modal.ConflictStagedExpanded = make(map[string]bool)
			}
			stagedRows := buildModalFileTreeRows(m.modal.ConflictStaged, m.modal.ConflictStagedExpanded)
			m.modal.ConflictStagedTotal = len(stagedRows)
			maxStagedOff := max(0, len(stagedRows)-stagedH)
			m.modal.ConflictStagedOffset = clamp(m.modal.ConflictStagedOffset, 0, maxStagedOff)

			hasStagedSB := len(stagedRows) > stagedH
			stagedContentW := treeW
			var stagedSB []string
			if hasStagedSB {
				stagedContentW = max(6, treeW-1)
				stagedSB = renderModalScrollbar(stagedH, len(stagedRows), m.modal.ConflictStagedOffset)
			}

			for sr := 0; sr < stagedH; sr++ {
				r := stagedStartR + sr
				y := bodyTopY + r
				si := m.modal.ConflictStagedOffset + sr
				if si >= len(stagedRows) {
					if hasStagedSB {
						treeLines[r] = padStyledRight("", stagedContentW, ColorSidebarBg) + stagedSB[sr]
					} else {
						treeLines[r] = padStyledRight("", treeW, ColorSidebarBg)
					}
					continue
				}
				tr := stagedRows[si]
				if tr.IsDir {
					cell := renderTreeDirRow(tr, m.modal.ConflictStagedExpanded[tr.FullPath], stagedContentW)
					if hasStagedSB {
						cell += stagedSB[sr]
					}
					treeLines[r] = cell
					m.modal.RelHits = append(m.modal.RelHits, modalHit{
						X1: 0, X2: stagedContentW, Y: y, ID: "conflict:staged_dir:" + tr.FullPath,
					})
				} else {
					pfx := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render(" " + tr.TreePrefix)
					chk := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorGreen).Bold(true).Render("✓ ")
					btnLbl := " ↺ "
					if stagedContentW < 14 {
						btnLbl = "↺"
					}
					reopenBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Bold(true).Render(btnLbl)
					btnW := lipgloss.Width(reopenBtn)
					pfxW := lipgloss.Width(pfx)
					chkW := lipgloss.Width(chk)
					nameAvail := max(0, stagedContentW-pfxW-chkW-btnW-1)
					nameStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorText).
						Render(truncateText(tr.Name, nameAvail))
					leftPart := pfx + chk + nameStr
					leftW := lipgloss.Width(leftPart)
					if maxLeft := max(0, stagedContentW-btnW); leftW > maxLeft {
						nameStr = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorText).
							Render(truncateText(tr.Name, max(0, maxLeft-pfxW-chkW)))
						leftPart = pfx + chk + nameStr
						leftW = lipgloss.Width(leftPart)
					}
					gapW := max(0, stagedContentW-leftW-btnW)
					gapPart := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
					cell := padStyledRight(leftPart+gapPart+reopenBtn, stagedContentW, ColorSidebarBg)
					if hasStagedSB {
						cell += stagedSB[sr]
					}
					treeLines[r] = cell
					btnX1 := leftW + gapW
					btnX2 := min(stagedContentW, btnX1+btnW)
					if btnX2 > btnX1 {
						m.modal.RelHits = append(m.modal.RelHits, modalHit{
							X1: btnX1, X2: btnX2, Y: y, ID: fmt.Sprintf("conflict:reopen:%d", tr.ConflictIdx),
						})
					}
				}
			}
		}
	}

	// Render right 2-pane diff area
	midSep := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("│")
	renderBlankDiffHalf := func(w int) string {
		return lipgloss.NewStyle().Background(ColorBg).Render(strings.Repeat(" ", max(0, w)))
	}

	type conflictVisRow struct {
		rendered    string
		hunkIdx     int
		oursBtnX1   int
		oursBtnX2   int
		theirsBtnX1 int
		theirsBtnX2 int
	}
	var diffRows []string
	var visMeta []conflictVisRow
	if n == 0 {
		msg := "✓ No unresolved conflicts remain. Press [Complete] or c to complete the merge."
		if isKo {
			msg = "✓ 해결되지 않은 충돌 파일이 없습니다. [병합 완료] 또는 c 키를 눌러 병합을 완료하세요."
		}
		m.modal.ConflictTotal = 0
		m.modal.ConflictScroll = 0
		wrapped := wrapPlainLines(msg, max(12, diffAreaW-4))
		for i := 0; i < bodyH; i++ {
			if i == 1 && len(wrapped) > 0 {
				txt := lipgloss.NewStyle().Background(ColorBg).Foreground(ColorGreen).Bold(true).Render("  " + wrapped[0])
				diffRows = append(diffRows, padStyledRight(txt, diffAreaW, ColorBg))
			} else if i >= 2 && i-1 < len(wrapped) {
				txt := lipgloss.NewStyle().Background(ColorBg).Foreground(ColorGreen).Bold(true).Render("  " + wrapped[i-1])
				diffRows = append(diffRows, padStyledRight(txt, diffAreaW, ColorBg))
			} else {
				diffRows = append(diffRows, padStyledRight("", diffAreaW, ColorBg))
			}
		}
	} else if selected != nil && selected.Binary {
		msg := "[Binary file: choose Ours/Theirs below, or resolve in an external editor and stage]"
		if isKo {
			msg = "[바이너리 파일: 하단의 '현재 적용' / '수신 적용'으로 선택하거나 외부 편집기에서 해결하세요]"
		}
		m.modal.ConflictTotal = 1
		m.modal.ConflictScroll = 0
		txt := lipgloss.NewStyle().Background(ColorBg).Foreground(ColorYellow).Bold(true).
			Render("  " + truncateText(msg, max(8, diffAreaW-4)))
		diffRows = append(diffRows, padStyledRight(txt, diffAreaW, ColorBg))
	} else if selected != nil && selected.Content == "" {
		msg := "[File is missing or empty: resolve or remove it, then stage]"
		if isKo {
			msg = "[파일이 없거나 비어 있습니다: 해결 또는 삭제 후 스테이지하세요]"
		}
		m.modal.ConflictTotal = 1
		m.modal.ConflictScroll = 0
		txt := lipgloss.NewStyle().Background(ColorBg).Foreground(ColorYellow).Bold(true).
			Render("  " + truncateText(msg, max(8, diffAreaW-4)))
		diffRows = append(diffRows, padStyledRight(txt, diffAreaW, ColorBg))
	} else if selected != nil {
		renderHalf := func(num, text string, kind sbsKind, w int, isRight bool, hunkIdx int) []string {
			if kind == sbsEmpty {
				return []string{renderBlankDiffHalf(w)}
			}
			bg := ColorBg
			numFg := ColorTextDim
			txtFg := ColorText
			txtBold := false
			prefix := " "
			pfxFg := ColorText
			pfxBold := false
			borderCh := ""
			borderFg := ColorTextDim
			borderBold := false

			hasChoice := hunkIdx >= 0 && hunkIdx < len(m.modal.ConflictHunkChoices)
			if hasChoice {
				ch := m.modal.ConflictHunkChoices[hunkIdx]
				if !isRight && kind == sbsAdd {
					if ch.UseOurs {
						bg = ColorDiffAddBg
						borderCh = "┃"
						borderFg = ColorGreen
						borderBold = true
						numFg = ColorGreen
						prefix = "+"
						pfxFg = ColorGreen
						pfxBold = true
						txtFg = ColorTextBright
						txtBold = true
					} else if ch.UseTheirs {
						bg = ColorBg
						borderCh = "│"
						borderFg = ColorTextDim
						numFg = ColorTextDim
						prefix = " "
						pfxFg = ColorTextDim
						txtFg = ColorTextDim
					} else {
						bg = ColorDiffAddBg
						borderCh = " "
						borderFg = ColorGreen
						numFg = ColorGreen
						prefix = "+"
						pfxFg = ColorGreen
						txtFg = ColorGreen
					}
				} else if isRight && kind == sbsDel {
					if ch.UseTheirs {
						bg = ColorDiffDelBg
						borderCh = "┃"
						borderFg = ColorRed
						borderBold = true
						numFg = ColorRed
						prefix = ">"
						pfxFg = ColorRed
						pfxBold = true
						txtFg = ColorTextBright
						txtBold = true
					} else if ch.UseOurs {
						bg = ColorBg
						borderCh = "│"
						borderFg = ColorTextDim
						numFg = ColorTextDim
						prefix = " "
						pfxFg = ColorTextDim
						txtFg = ColorTextDim
					} else {
						bg = ColorDiffDelBg
						borderCh = " "
						borderFg = ColorRed
						numFg = ColorRed
						prefix = ">"
						pfxFg = ColorRed
						txtFg = ColorRed
					}
				}
			} else {
				switch kind {
				case sbsAdd:
					bg = ColorDiffAddBg
					numFg = ColorGreen
					txtFg = ColorGreen
					prefix = "+"
					pfxFg = ColorGreen
				case sbsDel:
					bg = ColorDiffDelBg
					numFg = ColorRed
					txtFg = ColorRed
					pfxFg = ColorRed
					if isRight {
						prefix = ">"
					}
				}
			}

			borderW := 0
			if borderCh != "" {
				borderW = 1
			}
			numW := 5
			if w < 18 {
				numW = 0
			}
			txtAvail := max(4, w-numW-1-borderW)
			var sub []string
			if m.wordWrap {
				sub = wrapPlainLines(text, txtAvail)
			} else {
				sub = []string{truncateText(text, txtAvail)}
			}
			out := make([]string, len(sub))
			borderSt := lipgloss.NewStyle().Background(bg).Foreground(borderFg).Bold(borderBold)
			numSt := lipgloss.NewStyle().Background(bg).Foreground(numFg)
			pfxSt := lipgloss.NewStyle().Background(bg).Foreground(pfxFg).Bold(pfxBold)
			txtSt := lipgloss.NewStyle().Background(bg).Foreground(txtFg).Bold(txtBold)
			for si, sl := range sub {
				borderPart := ""
				if borderW > 0 {
					borderPart = borderSt.Render(borderCh)
				}
				numPart := ""
				if numW > 0 {
					if si == 0 {
						numPart = numSt.Render(padLeft(num, numW-1) + " ")
					} else {
						numPart = numSt.Render(strings.Repeat(" ", numW))
					}
				}
				pfx := " "
				if si == 0 {
					pfx = prefix
				}
				out[si] = padStyledRight(borderPart+numPart+pfxSt.Render(pfx)+txtSt.Render(sl), w, bg)
			}
			return out
		}

		renderHunkHeaderSide := func(label string, checked bool, checkColor lipgloss.Color, paneW int) (string, int, int) {
			btnText := "[ ] Select"
			if isKo {
				btnText = "[ ] 선택"
			}
			btnFg := ColorTextMuted
			if checked {
				btnText = "[✓] Select"
				if isKo {
					btnText = "[✓] 선택"
				}
				btnFg = checkColor
			}
			btnStr := paintSolidBg(
				lipgloss.NewStyle().Background(ColorButtonBg).Foreground(btnFg).Bold(checked).Render(" "+btnText+" "),
				ColorButtonBg,
			)
			btnW := lipgloss.Width(btnStr)
			if paneW >= btnW+5 {
				maxLblW := max(2, paneW-btnW-3)
				lblStr := lipgloss.NewStyle().Background(ColorDiffHunkBg).Foreground(ColorYellow).Bold(true).
					Render(" " + truncateText(label, maxLblW))
				lblW := lipgloss.Width(lblStr)
				gapW := max(1, paneW-lblW-btnW-1)
				gapPart := lipgloss.NewStyle().Background(ColorDiffHunkBg).Render(strings.Repeat(" ", gapW))
				tailSp := lipgloss.NewStyle().Background(ColorDiffHunkBg).Render(" ")
				btnRelX1 := lblW + gapW
				btnRelX2 := btnRelX1 + btnW
				return padStyledRight(lblStr+gapPart+btnStr+tailSp, paneW, ColorDiffHunkBg), btnRelX1, btnRelX2
			}
			compactBtn := paintSolidBg(
				lipgloss.NewStyle().Background(ColorButtonBg).Foreground(btnFg).Bold(checked).
					Render(truncateText(btnText, max(1, paneW-1))),
				ColorButtonBg,
			)
			cW := lipgloss.Width(compactBtn)
			tailW := 0
			if paneW > cW {
				tailW = 1
			}
			leadW := max(0, paneW-cW-tailW)
			leadPart := lipgloss.NewStyle().Background(ColorDiffHunkBg).Render(strings.Repeat(" ", leadW))
			tailPart := lipgloss.NewStyle().Background(ColorDiffHunkBg).Render(strings.Repeat(" ", tailW))
			return padStyledRight(leadPart+compactBtn+tailPart, paneW, ColorDiffHunkBg), leadW, leadW + cW
		}

		visMeta = make([]conflictVisRow, 0, len(parsed))
		for _, pr := range parsed {
			if pr.IsHunk {
				var ch git.ConflictHunkChoice
				if pr.HunkIdx >= 0 && pr.HunkIdx < len(m.modal.ConflictHunkChoices) {
					ch = m.modal.ConflictHunkChoices[pr.HunkIdx]
				}
				lHunk, lBtnX1, lBtnX2 := renderHunkHeaderSide(pr.HunkLabel, ch.UseOurs, ColorGreen, leftPaneW)
				rHunk, rBtnX1, rBtnX2 := renderHunkHeaderSide(pr.HunkLabel, ch.UseTheirs, ColorRed, rightPaneW)
				visMeta = append(visMeta, conflictVisRow{
					rendered:    lHunk + midSep + rHunk,
					hunkIdx:     pr.HunkIdx,
					oursBtnX1:   treeW + 1 + lBtnX1,
					oursBtnX2:   treeW + 1 + lBtnX2,
					theirsBtnX1: treeW + 1 + leftPaneW + 1 + rBtnX1,
					theirsBtnX2: treeW + 1 + leftPaneW + 1 + rBtnX2,
				})
				continue
			}
			lRows := renderHalf(pr.LeftNum, pr.LeftText, pr.LeftKind, leftPaneW, false, pr.HunkIdx)
			rRows := renderHalf(pr.RightNum, pr.RightText, pr.RightKind, rightPaneW, true, pr.HunkIdx)
			rowN := max(len(lRows), len(rRows))
			for k := 0; k < rowN; k++ {
				lStr := renderBlankDiffHalf(leftPaneW)
				if k < len(lRows) {
					lStr = lRows[k]
				}
				rStr := renderBlankDiffHalf(rightPaneW)
				if k < len(rRows) {
					rStr = rRows[k]
				}
				visMeta = append(visMeta, conflictVisRow{
					rendered: lStr + midSep + rStr,
					hunkIdx:  -1,
				})
			}
		}
		m.modal.ConflictTotal = len(visMeta)
		maxOff := max(0, len(visMeta)-bodyH)
		m.modal.ConflictScroll = clamp(m.modal.ConflictScroll, 0, maxOff)
		diffRows = make([]string, len(visMeta))
		for i, vm := range visMeta {
			diffRows[i] = vm.rendered
		}
	}

	totalDiffRows := m.modal.ConflictTotal
	sb := renderModalScrollbar(bodyH, totalDiffRows, m.modal.ConflictScroll)
	isSpecialEmpty := selected != nil && (selected.Binary || selected.Content == "")
	for r := 0; r < bodyH; r++ {
		var diffCell string
		if n == 0 {
			diffCell = diffRows[r]
		} else if isSpecialEmpty {
			if r == 0 {
				diffCell = diffRows[0]
			} else {
				diffCell = padStyledRight("", diffAreaW, ColorBg)
			}
		} else {
			di := m.modal.ConflictScroll + r
			if di < len(diffRows) {
				diffCell = diffRows[di]
				if di < len(visMeta) && visMeta[di].hunkIdx >= 0 {
					y := bodyTopY + r
					vm := visMeta[di]
					m.modal.RelHits = append(m.modal.RelHits,
						modalHit{
							X1: vm.oursBtnX1,
							X2: vm.oursBtnX2,
							Y:  y,
							ID: fmt.Sprintf("conflict:hunk_ours:%d", vm.hunkIdx),
						},
						modalHit{
							X1: vm.theirsBtnX1,
							X2: vm.theirsBtnX2,
							Y:  y,
							ID: fmt.Sprintf("conflict:hunk_theirs:%d", vm.hunkIdx),
						},
					)
				}
			} else {
				diffCell = renderBlankDiffHalf(leftPaneW) + midSep + renderBlankDiffHalf(rightPaneW)
			}
		}
		lines = append(lines, treeLines[r]+vSep+diffCell+sb[r])
	}

	// 5. Bottom Divider & Action Bar
	lines = append(lines, m.modalDashDiv(innerW))
	renderFooterRow := func(leftBtns, rightBtns []pillBtn, extraLeft string) {
		y := len(lines)
		gapBg := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
		groupSep := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBorder).Render("│")
		curX := 0
		var row strings.Builder
		for i, b := range leftBtns {
			if curX+b.width > innerW {
				break
			}
			if i > 0 {
				if curX+1+b.width > innerW {
					break
				}
				if b.joinPrev {
					row.WriteString(groupSep)
				} else {
					row.WriteString(gapBg)
				}
				curX++
			}
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: curX, X2: curX + b.width, Y: y, ID: b.id,
			})
			row.WriteString(b.render)
			curX += b.width
		}
		if extraLeft != "" {
			ew := lipgloss.Width(extraLeft)
			rw := measureGroup(rightBtns)
			if curX+ew+1+rw <= innerW {
				row.WriteString(extraLeft)
				curX += ew
			}
		}

		// Fit right buttons from the right edge (if tight, keep highest-priority right buttons without overflow)
		fitRight := rightBtns
		for len(fitRight) > 0 && curX+1+measureGroup(fitRight) > innerW {
			fitRight = fitRight[1:]
		}
		rightW := measureGroup(fitRight)
		gapW := max(1, innerW-curX-rightW)
		if curX+gapW+rightW > innerW {
			gapW = max(0, innerW-curX-rightW)
		}
		if gapW > 0 {
			row.WriteString(lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW)))
			curX += gapW
		}
		for i, b := range fitRight {
			if i > 0 {
				if b.joinPrev {
					row.WriteString(groupSep)
				} else {
					row.WriteString(gapBg)
				}
				curX++
			}
			m.modal.RelHits = append(m.modal.RelHits, modalHit{
				X1: curX, X2: curX + b.width, Y: y, ID: b.id,
			})
			row.WriteString(b.render)
			curX += b.width
		}
		lines = append(lines, padStyledRight(row.String(), innerW, ColorSidebarBg))
	}

	posStr := ""
	if n > 0 {
		posStr = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).
			Render(fmt.Sprintf(" %d/%d", idx+1, n))
	}
	if oneRowFooter {
		renderFooterRow(leftAll, rightAll, posStr)
	} else {
		row1Right := make([]pillBtn, 0, 2+len(resolveBtns))
		row1Right = append(row1Right, openBtn, stageBtn)
		row1Right = append(row1Right, resolveBtns...)
		renderFooterRow([]pillBtn{prevBtn, nextBtn}, row1Right, posStr)
		var row2Left []pillBtn
		if hasAI {
			row2Left = []pillBtn{fixBtn}
		}
		renderFooterRow(row2Left, []pillBtn{abortBtn, completeBtn}, "")
	}

	return strings.Join(lines, "\n")
}
