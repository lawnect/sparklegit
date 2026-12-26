package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/analytics"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
	"github.com/papership/sparklegit/internal/update"
)

// MainViewKind selects which view is shown in the top-right main pane.
type MainViewKind int

const (
	ViewCommits MainViewKind = iota
	ViewLocalChanges
	ViewFiles
	ViewPullRequests
	ViewIssues
)

type repoTabViewState struct {
	ActiveView  MainViewKind
	SidebarMode sidebarMode
	NavCursor   int
	RefsTopTab  int
	RefsBotTab  int
}

// FocusPane tracks which panel currently owns keyboard navigation.
type FocusPane int

const (
	FocusSidebar FocusPane = iota
	FocusMain
	FocusDetail
	FocusGHComment
	FocusAI
)

type tooltipState struct {
	Active bool
	X      int
	Y      int
	Text   string
}

// App is the root Bubble Tea model for SparkleGit.
type App struct {
	width  int
	height int

	cfg             *config.Config
	cache           *config.CacheStore
	gitClient       *git.Client
	ghClient        *github.Client
	analytics       *analytics.Client
	lastTrackedView string

	activeView MainViewKind
	focus      FocusPane

	// Dynamic layout state (toggle & drag resize)
	layoutMode           string // "vertical" (default) or "horizontal"
	detailHidden         bool
	sidebarVisible       bool
	sidebarWidth         int
	detailPct            int
	changesLeftWidth     int
	commitsLeftWidth     int
	ghListWidth          int
	resizingSidebar      bool
	resizingSidebarSplit bool
	resizingDetail       bool
	resizingChangesSplit bool
	resizingCommitsSplit bool
	resizingGHSplit      bool
	aiPanelOpen          bool
	draggingScrollbar    string
	hoveredTabIdx        int
	singleRepoMode       bool
	singleRepoPath       string

	// Repository data
	repoInfo                  *git.RepoInfo
	repoVis                   repoVisibility
	repoVisCache              map[string]repoVisibility
	commits                   []git.Commit
	graphRows                 []git.GraphRow
	statusFiles               []git.FileChange
	branches                  []git.Branch
	remotes                   []git.Remote
	tags                      []git.Tag
	stashes                   []git.Stash
	submodules                []git.Submodule
	commitFiles               []git.CommitFile
	commitTree                []string
	commitChecks              map[string]*github.CheckSummary
	commitChecksInFlight      map[string]bool
	commitCheckRuns           map[string][]github.CheckRunDetail
	commitCheckRunsLoading    map[string]bool
	prs                       []github.PullRequest
	issues                    []github.Issue
	planningStatuses          []github.PlanningStatus
	ghComments                map[int][]github.Comment
	ghCommentsLoading         map[int]bool
	ghInlineCommentOpen       bool
	ghInlineCommentInput      textarea.Model
	ghInlineCommentTarget     int
	ghInlineCommentSubmitting bool
	detailImageCache          map[imageCacheKey]string
	detailImageLoading        map[imageCacheKey]bool
	imageModalGen             int

	// Theme, surface mode & i18n
	themes      []Theme
	theme       Theme
	styles      Styles
	transparent bool
	compactTags bool
	wordWrap    bool
	langChoice  string // Session selection, including "auto".
	lang        string // Resolved language used for rendering.
	tr          I18n

	// Standalone macOS app font state
	appFontName string
	appFontSize float64

	// Sub-component states
	welcome           welcomeState
	toolbar           toolbarState
	sidebar           sidebarState
	commitsView       commitsState
	changesView       changesState
	filesView         filesState
	prsView           prsState
	issuesView        issuesState
	issueLabelFilter  string
	prLabelFilter     string
	repoTabStates     map[string]repoTabViewState
	repoAIStates      map[string]*aiHelperState
	repoCacheKeys     map[string]string
	detail            detailState
	modal             modalState
	aiChat            aiHelperState
	contextMenu       contextMenuState
	starBanner        starBannerState
	sessionClicks     int
	hoverTooltip      tooltipState
	hoverSeq          uint64
	hoverDwellRow     int
	hoverDwellKey     string
	hoverDwellText    string
	hoverDwellReady   bool
	hoverMouseX       int
	hoverMouseY       int
	marqueeOffset     int
	marqueeGen        uint64
	marqueeLastCursor int
	marqueeLastHash   string
	marqueeActive     bool
	lastSelectedSubjW int
	spinner           spinner.Model

	// Status & async feedback
	busy              bool
	busyAction        string
	ghLoading         bool
	ghSwitchingFilter bool
	aiGenerating      bool
	lastAIRepoRefresh time.Time
	repoLoading       bool
	repoDataLoaded    bool
	showRepoSpinner   bool
	showGHSpinner     bool
	ghLoadSpinGen     int
	repoLoadGen       int
	commitDetailGen   int
	diffGen           int
	ghGen             int
	aiGen             int
	authGen           int
	nearbyGen         int
	statusMsg         string
	statusErr         string
	statusGen         uint64
	lastStatusSeen    string
	toastText         string
	toastGen          uint64

	// Automatic update check & Homebrew upgrade state
	updateAvailable       bool
	latestVersion         string
	latestReleaseURL      string
	brewInstall           update.BrewInstallKind
	updateChecking        bool
	updateInProgress      bool
	updateCompleted       bool
	updatedVersion        string
	restartRequested      bool
	brewUpgradeHook       func(context.Context, update.BrewInstallKind) (string, error)
	settingsAutoFetchOpen bool
	restartChipX1         int
	restartChipX2         int
	restartChipY          int

	// Silent background auto-fetch state
	autoFetchInFlight      map[string]bool
	autoFetchGen           int
	autoFetchTickScheduled bool
}

var (
	autoFetchRunHook     func(repoPath, token string) error
	autoFetchTickHook    func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd
	launchAppRestartHook func(appPath string) error
)

// --- Async tea.Msg types ---

type autoFetchTickMsg struct {
	gen int
}

type autoFetchDoneMsg struct {
	repoPath string
	err      error
}

type commitCheckRunsLoadedMsg struct {
	repoPath string
	gen      int
	sha      string
	runs     []github.CheckRunDetail
	err      error
}

type toastClearMsg struct {
	gen uint64
}

type statusClearMsg struct {
	gen uint64
}

type updateCheckResultMsg struct {
	result update.Result
	err    error
	manual bool
}

type brewUpgradeDoneMsg struct {
	version string
	output  string
	err     error
}

type repoLoadSpinnerMsg struct {
	gen int
}

type ghLoadSpinnerMsg struct {
	gen int
}

type marqueeTickMsg struct {
	gen uint64
}

type repoVisibility int

const (
	visUnknown repoVisibility = iota
	visLocal
	visRemote
	visPublic
	visPrivate
)

type repoVisibilityLoadedMsg struct {
	repoPath string
	gen      int
	vis      repoVisibility
}

type hoverDwellMsg struct {
	seq uint64
}

type aiCommitMsgLoadedMsg struct {
	repoPath string
	gen      int
	agent    string
	subject  string
	body     string
	err      error
}

type aiModelsLoadedMsg struct {
	gen    uint64
	models []string
}

type aiChatReplyMsg struct {
	repoPath  string
	gen       int
	reply     ai.ChatReply
	elapsedMs int64
	err       error
}

type aiStreamEventMsg struct {
	repoPath string
	gen      int
	ev       ai.ChatStreamEvent
	reply    ai.ChatReply
	elapsed  time.Duration
	err      error
}

func waitAIStreamCmd(ch <-chan aiStreamEventMsg) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

type aiChatCmdDoneMsg struct {
	repoPath string
	gen      int
	msgIdx   int
	cmdIdx   int
	command  string
	output   string
	err      error
}

type repoLoadedMsg struct {
	repoPath    string
	gen         int
	info        git.RepoInfo
	commits     []git.Commit
	graphRows   []git.GraphRow
	statusFiles []git.FileChange
	branches    []git.Branch
	remotes     []git.Remote
	tags        []git.Tag
	stashes     []git.Stash
	submodules  []git.Submodule
	err         error
}

type commitDetailLoadedMsg struct {
	repoPath string
	gen      int
	hash     string
	files    []git.CommitFile
	diff     string
	tree     []string
	err      error
}

type diffLoadedMsg struct {
	repoPath string
	gen      int
	title    string
	diff     string
	err      error
}

type fileAtCommitLoadedMsg struct {
	repoPath  string
	gen       int
	relPath   string
	hash      string
	rawText   string
	imageOut  string
	binaryMsg string
	truncated bool
	err       error
}

type diffModalLoadedMsg struct {
	repoPath   string
	gen        int
	title      string
	diff       string
	err        error
	source     string
	commitHash string
	staged     bool
	files      []string
	fileIdx    int
}

type sbsStageDoneMsg struct {
	repoPath string
	gen      int
	curPath  string
	nextPath string
	staged   bool
	files    []string
	fileIdx  int
	diff     string
	opErr    error
	diffErr  error
}

type gitOpDoneMsg struct {
	repoPath  string
	action    string
	message   string
	err       error
	reload    bool
	conflicts []git.ConflictFile
	staged    []string
}

type mergeConflictRefreshMsg struct {
	repoPath   string
	files      []git.ConflictFile
	staged     []string
	selectPath string
	err        error
}

type commitChecksLoadedMsg struct {
	repoPath string
	gen      int
	sha      string
	summary  *github.CheckSummary
	err      error
}

type bulkCommitChecksLoadedMsg struct {
	repoPath string
	gen      int
	checks   map[string]*github.CheckSummary
	err      error
}

type prsLoadedMsg struct {
	repoPath         string
	gen              int
	state            string
	prs              []github.PullRequest
	planningStatuses []github.PlanningStatus
	err              error
}

type prCreatedMsg struct {
	repoPath string
	gen      int
	pr       *github.PullRequest
	err      error
}

type issuesLoadedMsg struct {
	repoPath         string
	gen              int
	state            string
	issues           []github.Issue
	planningStatuses []github.PlanningStatus
	err              error
}

type issueCreatedMsg struct {
	repoPath string
	gen      int
	issue    *github.Issue
	err      error
}

type ghCommentsLoadedMsg struct {
	repoPath string
	gen      int
	number   int
	comments []github.Comment
	err      error
}

type ghCommentCreatedMsg struct {
	repoPath string
	gen      int
	number   int
	comment  *github.Comment
	err      error
}

type ghItemUpdatedMsg struct {
	repoPath string
	gen      int
	number   int
	isPR     bool
	issue    *github.Issue
	err      error
}

type ghPlanningStatusUpdatedMsg struct {
	repoPath string
	gen      int
	number   int
	isPR     bool
	issue    *github.Issue
	pr       *github.PullRequest
	err      error
	status   string
}

type imageRenderedMsg struct {
	url      string
	maxCols  int
	maxRows  int
	rendered string
	err      error
}

type modalImageRenderedMsg struct {
	gen      int
	url      string
	maxCols  int
	maxRows  int
	rendered string
	err      error
}

type deviceCodeMsg struct {
	gen  int
	resp *github.DeviceCodeResponse
	err  error
}

type oauthTokenMsg struct {
	gen   int
	token string
	err   error
}

type ghUserLoadedMsg struct {
	gen   int
	user  *github.User
	token string
	err   error
}

type ghReposLoadedMsg struct {
	repos []github.Repo
	err   error
}

type repoClonedMsg struct {
	destDir string
	err     error
}

// NewApp constructs the root SparkleGit TUI model.
func NewApp(cfg *config.Config, initialRepoPath string) *App {
	if cfg == nil {
		cfg = &config.Config{
			Theme:         "sparkle-dark",
			Language:      "auto",
			TransparentBg: true,
			CompactTags:   true,
			WordWrap:      true,
		}
	}
	restoredFromSession := false
	singleRepoMode := false
	singleRepoPath := ""
	if initialRepoPath != "" {
		singleRepoMode = true
		singleRepoPath = filepath.Clean(initialRepoPath)
		cfg.AddRecentRepo(singleRepoPath)
	} else if !cfg.IsShowWelcomeOnStartup() {
		if len(cfg.OpenRepos) > 0 {
			var prevActiveClean string
			if cfg.ActiveRepo >= 0 && cfg.ActiveRepo < len(cfg.OpenRepos) {
				prevActiveClean = filepath.Clean(cfg.OpenRepos[cfg.ActiveRepo])
			}
			valid := make([]string, 0, len(cfg.OpenRepos))
			newActive := 0
			pruned := false
			for _, p := range cfg.OpenRepos {
				clean := filepath.Clean(p)
				if info, err := os.Stat(clean); err == nil && info.IsDir() {
					if clean == prevActiveClean {
						newActive = len(valid)
					}
					valid = append(valid, clean)
				} else {
					pruned = true
				}
			}
			if pruned || len(valid) != len(cfg.OpenRepos) {
				cfg.OpenRepos = valid
				if len(cfg.OpenRepos) == 0 {
					cfg.ActiveRepo = 0
				} else {
					cfg.ActiveRepo = clamp(newActive, 0, len(cfg.OpenRepos)-1)
				}
				_ = config.Save(cfg)
			}
			if len(cfg.OpenRepos) > 0 {
				idx := clamp(cfg.ActiveRepo, 0, len(cfg.OpenRepos)-1)
				initialRepoPath = cfg.OpenRepos[idx]
				restoredFromSession = true
			}
		} else if cfg.ShowWelcomeOnStartup != nil && !*cfg.ShowWelcomeOnStartup && len(cfg.RecentRepos) > 0 {
			for _, p := range cfg.RecentRepos {
				clean := filepath.Clean(p)
				if info, err := os.Stat(clean); err == nil && info.IsDir() {
					initialRepoPath = clean
					cfg.OpenRepos = []string{clean}
					cfg.ActiveRepo = 0
					restoredFromSession = true
					break
				}
			}
		}
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(ColorBlue)

	layoutMode := "vertical"
	if strings.EqualFold(strings.TrimSpace(cfg.Layout), "horizontal") {
		layoutMode = "horizontal"
	}

	clientID := ""
	if cfg != nil {
		clientID = cfg.EnsureTelemetryClientID()
	}

	brewInstall := update.BrewInstallNone
	if !testing.Testing() {
		brewInstall = update.DetectBrewInstall()
	}

	app := &App{
		width:         120,
		height:        36,
		cfg:           cfg,
		cache:         config.NewCacheStore(""),
		analytics:     analytics.NewClient(clientID, AppVersion, cfg.IsTelemetryEnabled()),
		activeView:    ViewCommits,
		focus:         FocusMain,
		layoutMode:    layoutMode,
		hoveredTabIdx: -1,
		toolbar: toolbarState{
			CenterPillX1:  -1,
			CenterPillX2:  -1,
			StatusBrandX1: -1,
			StatusBrandX2: -1,
		},
		singleRepoMode:         singleRepoMode,
		singleRepoPath:         singleRepoPath,
		sidebarVisible:         true,
		sidebarWidth:           34,
		detailPct:              42,
		repoVisCache:           make(map[string]repoVisibility),
		commitChecks:           make(map[string]*github.CheckSummary),
		commitChecksInFlight:   make(map[string]bool),
		commitCheckRuns:        make(map[string][]github.CheckRunDetail),
		commitCheckRunsLoading: make(map[string]bool),
		ghComments:             make(map[int][]github.Comment),
		ghCommentsLoading:      make(map[int]bool),
		ghInlineCommentInput:   newUnifiedTextarea(),
		detailImageCache:       make(map[imageCacheKey]string),
		detailImageLoading:     make(map[imageCacheKey]bool),
		autoFetchInFlight:      make(map[string]bool),
		themes:                 LoadThemes(),
		transparent:            cfg.TransparentBg,
		compactTags:            cfg.CompactTags,
		wordWrap:               cfg.WordWrap,
		welcome:                newWelcomeState(),
		sidebar:                newSidebarState(),
		commitsView:            newCommitsState(),
		changesView:            newChangesState(),
		filesView:              newFilesState(),
		prsView:                newPRsState(),
		issuesView:             newIssuesState(),
		repoTabStates:          make(map[string]repoTabViewState),
		repoAIStates:           make(map[string]*aiHelperState),
		repoCacheKeys:          make(map[string]string),
		detail:                 newDetailState(),
		modal:                  newModalState(),
		aiChat:                 newAIHelperState(),
		hoverDwellRow:          -1,
		brewInstall:            brewInstall,
		restartChipX1:          -1,
		restartChipX2:          -1,
		restartChipY:           -1,
		spinner:                sp,
	}

	app.loadAppFontState()
	app.SetLanguage(cfg.Language)

	app.applyStartupTheme(time.Now(), !testing.Testing())

	if cfg.GitHub.AccessToken != "" {
		app.ghClient = github.NewClient(cfg.GitHub.AccessToken)
	}
	if initialRepoPath != "" {
		app.gitClient = git.NewClient(initialRepoPath, cfg.GitHub.AccessToken)
		if restoredFromSession {
			app.applySavedViewAndSidebarMode()
		} else if singleRepoMode {
			app.restoreRepoTabState(initialRepoPath)
		}
	} else {
		app.welcome.Active = true
	}
	app.lastTrackedView = app.activeViewCode()

	return app
}

func (m *App) trackEvent(eventName string, params map[string]any) {
	if m != nil && m.analytics != nil {
		m.analytics.Track(eventName, params)
	}
}

// SetShowWelcome explicitly toggles whether the Welcome / Intro launch screen is displayed.
func (m *App) SetShowWelcome(show bool) {
	m.welcome.Active = show
}

// SetTransparent sets transparent background mode for this session.
func (m *App) SetTransparent(transparent bool) {
	m.transparent = transparent
	m.applyTheme(m.theme)
}

// ToggleTransparent flips transparent background mode and optionally persists it to config.
func (m *App) ToggleTransparent(save bool) {
	m.SetTransparent(!m.transparent)
	if save && m.cfg != nil {
		m.cfg.TransparentBg = m.transparent
		_ = config.Save(m.cfg)
	}
}

func (m *App) mainAreaWidth() int {
	_, mainW, _, _, _ := m.layout()
	return mainW
}

func (m *App) isHorizontalLayout() bool {
	return m.layoutMode == "horizontal" || m.mainAreaWidth() < 96
}

func (m *App) isDetailPaneVisible() bool {
	switch m.activeView {
	case ViewCommits, ViewIssues, ViewPullRequests:
		return !m.detailHidden
	case ViewLocalChanges:
		return true
	default:
		return false
	}
}

func (m *App) setDetailHidden(hidden bool) {
	m.detailHidden = hidden
	if hidden {
		m.commitsView.LastClickFromHidden = false
		if m.focus == FocusDetail || m.focus == FocusGHComment {
			m.focus = FocusMain
			m.ghInlineCommentInput.Blur()
		}
		m.resizingDetail = false
		m.resizingCommitsSplit = false
		m.resizingGHSplit = false
	}
}

func (m *App) handleDetailHeaderControlAction(id string) bool {
	switch id {
	case "detail:toggle_layout":
		m.toggleLayoutMode(true)
		if m.layoutMode == "vertical" && m.mainAreaWidth() < 96 {
			if m.lang == "ko" {
				m.statusMsg = "터미널 폭이 좁아 가로 레이아웃을 유지합니다"
			} else {
				m.statusMsg = "Terminal too narrow for vertical split; keeping horizontal layout"
			}
		}
		return true
	case "detail:close":
		m.setDetailHidden(true)
		return true
	}
	return false
}

func (m *App) isAIDisabled() bool {
	if m.cfg == nil {
		return false
	}
	a := strings.ToLower(strings.TrimSpace(m.cfg.AIAgent))
	return a == ai.AgentOff || a == "none"
}

func (m *App) isAIDrawerVisible() bool {
	return m.aiPanelOpen && !m.isAIDisabled() && m.activeView != ViewLocalChanges && !m.isWelcomeVisible() && m.modal.Kind == ModalNone
}

func (m *App) toggleLayoutMode(save bool) {
	if m.layoutMode == "horizontal" {
		m.layoutMode = "vertical"
		m.statusMsg = m.tr.SettingLayout + ": " + m.tr.LayoutVertical
	} else {
		m.layoutMode = "horizontal"
		m.statusMsg = m.tr.SettingLayout + ": " + m.tr.LayoutHorizontal
	}
	if save && m.cfg != nil {
		m.cfg.Layout = m.layoutMode
		_ = config.Save(m.cfg)
	}
	if m.detail.RawDiff != "" {
		m.detail.setDiffContent(m.detail.DiffTitle, m.detail.RawDiff, m.currentDiffWidth(), m.wordWrap)
	}
	if m.detail.RawPreview != "" {
		m.detail.setFilePreview(m.detail.DiffTitle, m.detail.RawPreview, m.tr.FileTruncated, m.detail.PreviewTruncated, m.currentDiffWidth(), m.wordWrap)
	}
}

func (m *App) currentDiffWidth() int {
	_, mainW, _, _, _ := m.layout()
	diffW := mainW - 2
	switch m.activeView {
	case ViewLocalChanges:
		_, rightW := m.changesSplitWidths(mainW)
		diffW = rightW - 2
	case ViewCommits:
		if !m.detailHidden && !m.isHorizontalLayout() {
			_, rightW := m.commitsSplitWidths(mainW)
			diffW = rightW - 2
		}
	case ViewFiles:
		diffW = m.filesPreviewWidth(mainW) - 2
	}
	return max(8, diffW)
}

func (m *App) isFilesAISplit() bool {
	if !m.isAIDrawerVisible() || m.isHorizontalLayout() {
		return false
	}
	if m.sidebar.Mode != sidebarModeFiles && m.activeView != ViewFiles {
		return false
	}
	_, mainW, _, _, _ := m.layout()
	return mainW >= 80
}

func (m *App) filesPreviewWidth(mainW int) int {
	if m.isAIDrawerVisible() && !m.isHorizontalLayout() && (m.sidebar.Mode == sidebarModeFiles || m.activeView == ViewFiles) && mainW >= 80 {
		_, _, aiW, _ := m.aiDrawerRect()
		if mainW-aiW >= 24 {
			return mainW - aiW
		}
	}
	return mainW
}

// SetLanguage changes the current session. Only applying the picker saves a preference.
func (m *App) SetLanguage(lang string) {
	showReady := m.lang == "" || m.statusMsg == m.tr.StatusReady
	m.tr = GetI18n(lang)
	m.lang = m.tr.Lang
	m.langChoice = m.lang
	if choice := strings.TrimSpace(lang); choice == "" || strings.EqualFold(choice, "auto") {
		m.langChoice = "auto"
	}
	if showReady {
		m.statusMsg = m.tr.StatusReady
	}
	m.syncInputPlaceholders()
}

func (m *App) languageLabel() string {
	name := LangNativeName(m.lang)
	if m.langChoice == "auto" {
		return "Auto (" + name + ")"
	}
	return name
}

func (m *App) syncInputPlaceholders() {
	m.sidebar.Filter.Placeholder = m.tr.FilterTags
	m.aiChat.Input.Placeholder = m.tr.ChatPlaceholder
	m.changesView.Subject.Placeholder = m.tr.SubjectPlaceh
	m.changesView.Body.Placeholder = m.tr.BodyPlaceh
	m.modal.QLPathInput.Placeholder = m.tr.ModalQLPathPlaceh
	m.modal.QLSearchInput.Placeholder = m.tr.ModalQLSearchPlh
	m.modal.TokenInput.Placeholder = "ghp_... / github_pat_..."
	m.modal.ClientIDInput.Placeholder = "Ov23li..."
	m.modal.BranchInput.Placeholder = "feature/my-new-branch"
	m.modal.TagInput.Placeholder = "v1.0.0"
	m.modal.TagMsgInput.Placeholder = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(m.tagModalText("msg_label")), ":"), "：")
	m.modal.PRTitleInput.Placeholder = strings.TrimSuffix(strings.TrimSpace(m.tr.ModalPRTitleLabel), ":")
	m.modal.PRBaseInput.Placeholder = "main"
	m.modal.PRBodyInput.Placeholder = m.tr.BodyPlaceh
	m.modal.IssueTitleInput.Placeholder = strings.TrimSuffix(strings.TrimSpace(m.tr.ModalIssueTitleLabel), ":")
	m.modal.IssueBodyInput.Placeholder = m.tr.BodyPlaceh
	m.modal.CommentInput.Placeholder = m.ghModalText("comment_placeholder")
	m.ghInlineCommentInput.Placeholder = m.ghModalText("comment_placeholder")
	m.modal.EditTitleInput.Placeholder = strings.TrimSuffix(strings.TrimSpace(m.tr.ModalIssueTitleLabel), ":")
	m.modal.EditBodyInput.Placeholder = m.tr.BodyPlaceh
	m.modal.StashInput.Placeholder = strings.TrimSuffix(strings.TrimSpace(m.tr.ModalStashLabel), ":")
}

func (m *App) applyRandomThemeForTime(now time.Time) bool {
	if chosen, ok := PickRandomThemeForTime(m.themes, now, nil); ok {
		if isLightHex(chosen.Bg) && m.transparent {
			m.transparent = false
		}
		m.applyTheme(chosen)
		return true
	}
	return false
}

func (m *App) applyStartupTheme(now time.Time, allowRandom bool) {
	if allowRandom && m.cfg.IsRandomThemeOnStartup() && m.applyRandomThemeForTime(now) {
		return
	}
	themeName := ""
	if m.cfg != nil {
		themeName = m.cfg.Theme
	}
	if themeName == "" {
		themeName = "sparkle-dark"
	}
	if !m.SetTheme(themeName) && len(m.themes) > 0 {
		m.applyTheme(m.themes[0])
	}
}

// SetTheme switches the active theme by name (case-insensitive) and rebuilds styles.
func (m *App) SetTheme(name string) bool {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return false
	}
	for _, t := range m.themes {
		if strings.ToLower(t.Name) == target || strings.ToLower(t.DisplayName) == target {
			m.applyTheme(t)
			return true
		}
	}
	return false
}

func (m *App) applyTheme(t Theme) {
	m.theme = t
	m.styles = BuildStylesWithMode(t, m.transparent)
	applyThemeGlobals(t, m.styles, m.transparent)
	m.spinner.Style = lipgloss.NewStyle().Foreground(ColorBlue)
	if m.transparent {
		m.detail.DiffVP.Style = lipgloss.NewStyle()
		m.detail.CommitVP.Style = lipgloss.NewStyle()
	} else {
		vpSt := lipgloss.NewStyle().Background(ColorBg).Foreground(ColorText)
		m.detail.DiffVP.Style = vpSt
		m.detail.CommitVP.Style = vpSt
	}
	if m.detail.RawDiff != "" {
		m.detail.setDiffContent(m.detail.DiffTitle, m.detail.RawDiff, m.currentDiffWidth(), m.wordWrap)
	}
	if m.detail.RawPreview != "" {
		m.detail.setFilePreview(m.detail.DiffTitle, m.detail.RawPreview, m.tr.FileTruncated, m.detail.PreviewTruncated, m.currentDiffWidth(), m.wordWrap)
	}
}

func (m *App) isTabBarVisible() bool {
	return !m.singleRepoMode
}

func (m *App) contentTopY() int {
	if m.isTabBarVisible() {
		return 6
	}
	return 3
}

func (m *App) activeRepoPath() string {
	if m.gitClient != nil && m.gitClient.RepoPath != "" {
		return m.gitClient.RepoPath
	}
	if m.singleRepoMode && m.singleRepoPath != "" {
		return m.singleRepoPath
	}
	if m.cfg == nil || len(m.cfg.OpenRepos) == 0 {
		return ""
	}
	idx := clamp(m.cfg.ActiveRepo, 0, len(m.cfg.OpenRepos)-1)
	return m.cfg.OpenRepos[idx]
}

func (m *App) windowTitleCmd() tea.Cmd {
	title := "SparkleGit"
	if !m.isWelcomeVisible() {
		repoName := ""
		if m.repoInfo != nil && m.repoInfo.Name != "" {
			repoName = m.repoInfo.Name
		} else if repoPath := m.activeRepoPath(); repoPath != "" {
			base := filepath.Base(filepath.Clean(repoPath))
			if base != "" && base != "." && base != string(filepath.Separator) {
				repoName = base
			}
		}
		if repoName != "" {
			title = "SparkleGit · " + repoName
		}
	}
	return tea.SetWindowTitle(title)
}

func syncAppBackgroundCmd(t Theme) tea.Cmd {
	if os.Getenv("SPARKLEGIT_APP") != "1" {
		return nil
	}
	seq := "\x1b]111\x07"
	if hex := themeTerminalBackgroundHex(t); hex != "" {
		seq = "\x1b]11;" + hex + "\x07"
	}
	return func() tea.Msg {
		_, _ = io.WriteString(os.Stdout, seq)
		return nil
	}
}

func enableShiftMouseCmd() tea.Cmd {
	if testing.Testing() {
		return nil
	}
	return func() tea.Msg {
		_, _ = io.WriteString(os.Stdout, "\x1b[>1s")
		return nil
	}
}

// Init kicks off initial repository load, workspace repo discovery, and spinner tick.
func (m *App) Init() tea.Cmd {
	m.trackEvent("app_open", map[string]any{
		"lang":        m.lang,
		"theme":       m.theme.Name,
		"single_repo": m.singleRepoMode,
	})
	cmds := []tea.Cmd{
		m.spinner.Tick,
		m.windowTitleCmd(),
		syncAppBackgroundCmd(m.theme),
		enableShiftMouseCmd(),
		m.loadNearbyReposCmd(),
	}
	if m.cfg.IsAutoUpdateCheckEnabled() {
		if m.cfg != nil && !m.cfg.ShouldCheckUpdateNow(time.Now()) {
			if update.IsNewer(m.cfg.CachedLatestVersion, AppVersion) {
				m.updateAvailable = true
				m.latestVersion = strings.TrimSpace(m.cfg.CachedLatestVersion)
				m.latestReleaseURL = strings.TrimSpace(m.cfg.CachedReleaseURL)
				if m.latestReleaseURL == "" {
					m.latestReleaseURL = update.DefaultReleasesHTMLURL
				}
				m.toolbar.ShowUpdateBadge = m.shouldShowUpdateBadge()
			}
		} else if cmd := m.checkUpdateCmd(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if m.gitClient != nil {
		m.busy = true
		m.repoLoading = true
		m.showRepoSpinner = false
		loadCmd := m.loadRepoCmd()
		gen := m.repoLoadGen
		cmds = append(cmds,
			loadCmd,
			tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return repoLoadSpinnerMsg{gen: gen} }),
		)
		if m.cfg.IsAutoFetchEnabled() {
			if cmd := m.triggerAutoFetchCmd(m.activeRepoPath()); cmd != nil {
				cmds = append(cmds, cmd)
			}
			if cmd := m.scheduleAutoFetchTickCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	return tea.Batch(cmds...)
}

func verticalSplitWidths(totalW, savedW, pct, minL, minR int) (leftW, rightW int) {
	maxL := max(minL, totalW-minR-1)
	if savedW > 0 {
		leftW = clamp(savedW, minL, maxL)
	} else {
		leftW = (totalW * pct) / 100
		if leftW < minL {
			leftW = totalW / 2
		}
		leftW = clamp(leftW, minL, maxL)
	}
	rightW = totalW - leftW - 1
	if rightW < 10 {
		rightW = 10
		leftW = max(8, totalW-rightW-1)
	}
	return leftW, rightW
}

func (m *App) commitsSplitWidths(totalW int) (leftW, rightW int) {
	return verticalSplitWidths(totalW, m.commitsLeftWidth, 54, 24, 24)
}

func (m *App) ghSplitWidths(totalW int) (leftW, rightW int) {
	return verticalSplitWidths(totalW, m.ghListWidth, 42, 24, 26)
}

// Layout geometry helper.
// Rows: 0=top border, 1=toolbar, 2=gap, 3..5=connected 3-row tabs, 6..h-3=middleH, h-2=bottom border, h-1=footer.
func (m *App) layout() (sidebarW, mainW, middleH, topH, detailH int) {
	w := m.width
	h := m.height
	if w < 24 {
		w = 24
	}
	if h < 17 {
		h = 17
	}

	innerW := w - 2 // inside outer left & right frame borders
	if m.sidebarVisible {
		maxSB := max(24, (innerW*45)/100)
		sidebarW = clamp(m.sidebarWidth, 20, maxSB)
		if innerW-sidebarW-1 < 20 {
			sidebarW = max(14, innerW-21)
		}
		mainW = innerW - sidebarW - 1
	} else {
		sidebarW = 0
		mainW = innerW
	}
	if mainW < 14 {
		mainW = 14
	}

	chromeH := 8 // top border + toolbar + gap + 3 tab rows + bottom border + footer
	if !m.isTabBarVisible() {
		chromeH = 5 // top border + toolbar + divider + bottom border + footer (3 tab rows hidden)
	}
	middleH = h - chromeH
	if middleH < 9 {
		middleH = 9
	}
	pct := clamp(m.detailPct, 20, 70)
	detailH = (middleH * pct) / 100
	if detailH < 4 {
		detailH = 4
	}
	// Reserve 1 row at relY == topH for the horizontal hairline divider.
	topH = middleH - 1 - detailH
	if topH < 4 {
		topH = 4
		detailH = middleH - 1 - topH
		if detailH < 3 {
			detailH = 3
		}
	}
	return
}

// Update handles all Bubble Tea messages.
func (m *App) Update(msg tea.Msg) (model tea.Model, cmd tea.Cmd) {
	defer func() {
		if r := recover(); r != nil {
			m.statusErr = fmt.Sprintf("recovered UI update panic: %v", r)
			model = m
			cmd = nil
		}
	}()

	model, cmd = m.updateCore(msg)
	return model, m.withStatusAutoClear(cmd)
}

func (m *App) withStatusAutoClear(cmd tea.Cmd) tea.Cmd {
	if m.statusMsg == "" {
		m.lastStatusSeen = ""
		return cmd
	}
	if m.statusMsg == m.tr.StatusReady || m.statusMsg == m.lastStatusSeen {
		return cmd
	}
	m.lastStatusSeen = m.statusMsg
	m.statusGen++
	gen := m.statusGen
	tick := tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return statusClearMsg{gen: gen}
	})
	if cmd == nil {
		return tick
	}
	return tea.Batch(cmd, tick)
}

func (m *App) updateCore(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case statusClearMsg:
		if msg.gen == m.statusGen && !m.busy {
			m.statusMsg = ""
			m.lastStatusSeen = ""
		}
		return m, nil

	case toastClearMsg:
		if msg.gen == m.toastGen {
			m.toastText = ""
		}
		return m, nil

	case updateCheckResultMsg:
		m.updateChecking = false
		if msg.err == nil && m.cfg != nil {
			m.cfg.LastUpdateCheckUnix = time.Now().Unix()
			m.cfg.CachedLatestVersion = strings.TrimSpace(msg.result.LatestVersion)
			m.cfg.CachedReleaseURL = strings.TrimSpace(msg.result.ReleaseURL)
			m.saveConfig()
		}
		if m.updateCompleted || m.updateInProgress {
			return m, nil
		}
		if msg.err != nil {
			if msg.manual {
				m.statusMsg = ""
				m.statusErr = m.tr.StatusUpdateCheckFailed
			}
			return m, nil
		}
		if msg.manual || m.cfg.IsAutoUpdateCheckEnabled() {
			if msg.result.Available && msg.result.LatestVersion != "" {
				m.updateAvailable = true
				m.latestVersion = msg.result.LatestVersion
				m.latestReleaseURL = msg.result.ReleaseURL
				if m.latestReleaseURL == "" {
					m.latestReleaseURL = update.DefaultReleasesHTMLURL
				}
				if msg.manual {
					m.statusErr = ""
					m.statusMsg = fmt.Sprintf(m.tr.SettingUpdateAvail, msg.result.LatestVersion)
				}
			} else {
				m.updateAvailable = false
				m.latestVersion = ""
				m.latestReleaseURL = ""
				if msg.manual {
					m.statusErr = ""
					m.statusMsg = fmt.Sprintf(m.tr.StatusUpToDate, AppVersion)
				}
			}
			m.toolbar.ShowUpdateBadge = m.shouldShowUpdateBadge()
		}
		return m, nil

	case brewUpgradeDoneMsg:
		m.updateInProgress = false
		if msg.err != nil {
			m.openGitErrorModal("Homebrew Update", fmt.Sprintf("%v\n\n%s", msg.err, msg.output))
			return m, nil
		}
		ver := strings.TrimSpace(msg.version)
		if ver == "" {
			ver = strings.TrimSpace(m.latestVersion)
		}
		m.updateCompleted = true
		m.updatedVersion = ver
		m.updateAvailable = false
		m.toolbar.ShowUpdateBadge = false
		m.statusErr = ""
		if ver != "" {
			m.statusMsg = fmt.Sprintf(m.tr.StatusUpdateComplete, ver)
		} else {
			m.statusMsg = m.tr.StatusUpdateCompleteNoVer
		}
		return m, nil

	case autoFetchTickMsg:
		if msg.gen != m.autoFetchGen || !m.cfg.IsAutoFetchEnabled() {
			return m, nil
		}
		var cmds []tea.Cmd
		if tickCmd := m.scheduleAutoFetchTickCmd(); tickCmd != nil {
			cmds = append(cmds, tickCmd)
		}
		for _, repoPath := range m.openAutoFetchRepoPaths() {
			if fetchCmd := m.triggerAutoFetchCmd(repoPath); fetchCmd != nil {
				cmds = append(cmds, fetchCmd)
			}
		}
		if len(cmds) == 0 {
			return m, nil
		}
		return m, tea.Batch(cmds...)

	case autoFetchDoneMsg:
		cleanPath := filepath.Clean(msg.repoPath)
		if m.autoFetchInFlight != nil {
			delete(m.autoFetchInFlight, cleanPath)
		}
		if msg.err != nil {
			return m, nil
		}
		active := strings.TrimSpace(m.activeRepoPath())
		if active != "" && filepath.Clean(active) == cleanPath && m.gitClient != nil && m.busyAction == "" && m.modal.Kind != ModalMergeConflict {
			return m, m.loadRepoCmd()
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case marqueeTickMsg:
		if msg.gen != m.marqueeGen || m.isWelcomeVisible() || m.modal.Kind != ModalNone {
			m.marqueeActive = false
			return m, nil
		}
		_, title := m.activeMarqueeTarget()
		if title == "" || m.lastSelectedSubjW <= 0 || runewidth.StringWidth(title) <= m.lastSelectedSubjW {
			m.marqueeOffset = 0
			m.marqueeActive = false
			return m, nil
		}
		cycleW := runewidth.StringWidth(title) + 7
		m.marqueeOffset = (m.marqueeOffset + 1) % cycleW
		delay := 160 * time.Millisecond
		if m.marqueeOffset == 0 {
			delay = 500 * time.Millisecond
		}
		gen := m.marqueeGen
		m.marqueeActive = true
		return m, tea.Tick(delay, func(time.Time) tea.Msg {
			return marqueeTickMsg{gen: gen}
		})

	case hoverDwellMsg:
		if msg.seq == m.hoverSeq && m.hoverDwellText != "" &&
			!m.isWelcomeVisible() && m.modal.Kind == ModalNone && !m.contextMenu.Open &&
			(m.activeView == ViewCommits || m.activeView == ViewIssues || m.activeView == ViewPullRequests) {
			m.hoverDwellReady = true
			m.hoverTooltip = m.tooltipForPos(m.hoverMouseX, m.hoverMouseY)
		}
		return m, nil

	case nearbyReposLoadedMsg:
		if msg.gen != m.nearbyGen {
			return m, nil
		}
		m.welcome.WorkspaceRepos = msg.workspaceRepos
		m.welcome.NearbyRepos = msg.nearbyRepos
		m.welcome.RepoModTimes = msg.modTimes
		return m, nil

	case filePreviewLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.diffGen {
			return m, nil
		}
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		if msg.rawText != "" || msg.content == "" {
			m.detail.setFilePreview(msg.relPath, msg.rawText, m.tr.FileTruncated, msg.truncated, m.currentDiffWidth(), m.wordWrap)
			if msg.targetLine > 0 {
				maxOff := max(0, m.detail.DiffVP.TotalLineCount()-max(1, m.detail.DiffVP.Height))
				m.detail.DiffVP.SetYOffset(clamp(msg.targetLine-1, 0, maxOff))
			}
		} else {
			m.detail.DiffTitle = msg.relPath
			m.detail.RawDiff = ""
			m.detail.RawPreview = ""
			m.detail.PreviewTruncated = false
			m.detail.LastPreviewWidth = 0
			m.detail.DiffVP.SetContent(msg.content)
			m.detail.DiffVP.GotoTop()
		}
		return m, nil

	case fileSearchLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.filesView.SearchGen {
			return m, nil
		}
		m.filesView.SearchLoading = false
		m.filesView.SearchToolMissing = msg.toolMissing
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			m.filesView.SearchResults = nil
			return m, nil
		}
		m.filesView.SearchResults = msg.results
		m.filesView.SearchCursor = 0
		m.filesView.SearchOffset = 0
		m.filesView.SearchSnap = true
		return m, nil

	case fileAtCommitLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.diffGen {
			return m, nil
		}
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.openFilePreviewModal(msg.relPath, msg.hash, msg.rawText, msg.imageOut, msg.binaryMsg, msg.truncated)
		return m, nil

	case repoLoadSpinnerMsg:
		if m.repoLoading && msg.gen == m.repoLoadGen {
			m.showRepoSpinner = true
		}
		return m, nil

	case ghLoadSpinnerMsg:
		if m.ghLoading && msg.gen == m.ghLoadSpinGen {
			m.showGHSpinner = true
		}
		return m, nil

	case repoLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.repoLoadGen {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		m.repoLoading = false
		m.showRepoSpinner = false
		m.repoDataLoaded = true
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			m.invalidateSidebarItems()
			return m, nil
		}
		m.statusErr = ""
		info := msg.info
		m.repoInfo = &info
		m.commits = msg.commits
		m.graphRows = msg.graphRows
		m.invalidateCommitVisualRows()
		m.statusFiles = msg.statusFiles
		m.invalidateChangeRows()
		m.invalidateFileExplorer()
		m.invalidateSidebarItems()
		m.branches = msg.branches
		m.remotes = msg.remotes
		m.tags = msg.tags
		m.stashes = msg.stashes
		m.submodules = msg.submodules
		m.commitsView.Cursor = clamp(m.commitsView.Cursor, 0, max(0, len(m.commits)-1))
		m.statusMsg = fmt.Sprintf(m.tr.StatusLoaded, info.Name, len(m.commits), len(m.statusFiles))
		m.applyRepoCache(info.GitHubOwner, info.GitHubRepo, msg.repoPath)

		var cmds []tea.Cmd
		switch m.activeView {
		case ViewLocalChanges:
			m.rebuildChangeRows()
			if row := m.selectedChangeRow(); row != nil {
				cmds = append(cmds, m.loadWorkingDiffCmd(row.File.Path, row.Staged))
			} else {
				m.detail.DiffTitle = ""
				m.detail.RawDiff = ""
				m.detail.DiffVP.SetContent("")
			}
		case ViewCommits:
			if cm := m.selectedCommit(); cm != nil {
				cmds = append(cmds, m.loadCommitDetailCmd(cm.Hash))
				cmds = append(cmds, m.loadCommitCheckCmd(cm.Hash))
				cmds = append(cmds, m.resetMarqueeCmd())
			}
		case ViewFiles:
			m.invalidateFileExplorer()
			m.rebuildFileExplorer()
			if e := m.selectedFileEntry(); e != nil && !e.IsDir {
				cmds = append(cmds, m.loadFilePreviewCmd(*e))
			}
		default:
			if cm := m.selectedCommit(); cm != nil {
				cmds = append(cmds, m.loadCommitDetailCmd(cm.Hash))
				cmds = append(cmds, m.loadCommitCheckCmd(cm.Hash))
			}
		}
		if m.modal.Kind == ModalSideBySideDiff && m.modal.SBSDiff.Source == "working" {
			curPath := ""
			if m.modal.SBSDiff.FileIdx >= 0 && m.modal.SBSDiff.FileIdx < len(m.modal.SBSDiff.Files) {
				curPath = m.modal.SBSDiff.Files[m.modal.SBSDiff.FileIdx]
			}
			updatedFiles := m.workingDiffFilesOrdered(m.modal.SBSDiff.Staged)
			if len(updatedFiles) > 0 && curPath != "" {
				for i, p := range updatedFiles {
					if p == curPath {
						m.modal.SBSDiff.Files = updatedFiles
						m.modal.SBSDiff.FileIdx = i
						break
					}
				}
			}
		}
		if len(m.remotes) == 0 {
			m.repoVis = visLocal
			if p := m.activeRepoPath(); p != "" {
				m.repoVisCache[filepath.Clean(p)] = visLocal
			}
		} else if info.GitHubOwner != "" && info.GitHubRepo != "" {
			clean := filepath.Clean(m.activeRepoPath())
			if cached := m.repoVisCache[clean]; cached == visPublic || cached == visPrivate {
				m.repoVis = cached
			} else {
				m.repoVis = visRemote
			}
			cmds = append(cmds, m.fetchRepoVisibilityCmd(m.activeRepoPath(), info.GitHubOwner, info.GitHubRepo))
		} else {
			m.repoVis = visRemote
			if p := m.activeRepoPath(); p != "" {
				m.repoVisCache[filepath.Clean(p)] = visRemote
			}
		}
		if m.ghClient != nil && info.GitHubOwner != "" && info.GitHubRepo != "" {
			cmds = append(cmds, m.loadPRsCmd(), m.loadIssuesCmd(), m.loadRecentCommitChecksCmd())
			cmds = append(cmds, m.loadTagChecksCmds(25)...)
		}
		return m, tea.Batch(cmds...)

	case repoVisibilityLoadedMsg:
		if msg.vis != visUnknown && msg.repoPath != "" {
			if m.repoVisCache == nil {
				m.repoVisCache = make(map[string]repoVisibility)
			}
			m.repoVisCache[filepath.Clean(msg.repoPath)] = msg.vis
		}
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.repoLoadGen {
			return m, nil
		}
		if msg.vis != visUnknown {
			m.repoVis = msg.vis
			if msg.vis == visPublic || msg.vis == visPrivate {
				visStr := "public"
				if msg.vis == visPrivate {
					visStr = "private"
				}
				return m, m.saveRepoCacheCmd(m.activeRepoCacheKey(), func(rc *config.RepoCache) {
					rc.Visibility = visStr
				})
			}
		}
		return m, nil

	case commitDetailLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.commitDetailGen {
			return m, nil
		}
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.commitFiles = msg.files
		m.commitTree = msg.tree
		m.detail.FileCursor = 0
		m.detail.lastCommitVPValid = false
		m.detail.setCommitFiles(msg.files)
		m.detail.setFileTree(msg.tree, m.tr.NoTreeFiles)
		if m.modal.Kind == ModalQuickPreview && m.modal.QuickPreview.Kind == "commit" && m.modal.QuickPreview.Hash == msg.hash {
			m.modal.QuickPreview.Rendered = nil
		}
		return m, nil

	case diffLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.diffGen {
			return m, nil
		}
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.detail.setDiffContent(msg.title, msg.diff, m.currentDiffWidth(), m.wordWrap)
		return m, nil

	case diffModalLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.diffGen {
			return m, nil
		}
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.openSideBySideDiffModalWithContext(msg.title, msg.diff, msg.source, msg.commitHash, msg.staged, msg.files, msg.fileIdx)
		return m, nil

	case sbsStageDoneMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.diffGen {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		if msg.opErr != nil {
			m.statusErr = msg.opErr.Error()
			title := "Stage failed"
			if msg.staged {
				title = "Unstage failed"
			}
			m.openGitErrorModal(title, msg.opErr.Error())
			return m, nil
		}
		m.statusErr = ""
		if msg.staged {
			m.statusMsg = "Unstaged " + msg.curPath
		} else {
			m.statusMsg = "Staged " + msg.curPath
		}
		if m.modal.Kind == ModalSideBySideDiff && m.modal.SBSDiff.Source == "working" && msg.nextPath != "" {
			title := msg.nextPath
			if msg.staged {
				title = "[Staged] " + msg.nextPath
			}
			diff := msg.diff
			if msg.diffErr != nil && diff == "" {
				diff = msg.diffErr.Error()
			}
			m.openSideBySideDiffModalWithContext(title, diff, "working", "", msg.staged, msg.files, msg.fileIdx)
		}
		return m, m.loadRepoCmd()

	case gitOpDoneMsg:
		if msg.repoPath != m.activeRepoPath() {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		if msg.err != nil {
			if msg.action == "Pull" && len(msg.conflicts) > 0 {
				m.openConflictModalWithStaged(msg.conflicts, msg.staged)
				m.statusErr = "Pull paused for merge conflicts"
				return m, nil
			}
			m.statusErr = fmt.Sprintf("%s failed: %v", msg.action, msg.err)
			m.openGitErrorModal(msg.action+" failed", msg.err.Error())
			return m, nil
		}
		m.statusErr = ""
		if msg.action == "Merge" && m.modal.Kind == ModalMergeConflict {
			m.closeModal()
		}
		if msg.message != "" {
			m.statusMsg = msg.message
		} else {
			m.statusMsg = msg.action + " completed"
		}
		if msg.reload && m.gitClient != nil {
			m.busy = true
			return m, m.loadRepoCmd()
		}
		return m, nil

	case mergeConflictRefreshMsg:
		if msg.repoPath != m.activeRepoPath() {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		if msg.err != nil {
			m.openGitErrorModal("Merge resolution failed", msg.err.Error())
			return m, nil
		}
		prevPath := ""
		prevContent := ""
		if len(m.modal.Conflicts) > 0 {
			prev := m.modal.Conflicts[clamp(m.modal.ConflictCursor, 0, len(m.modal.Conflicts)-1)]
			prevPath = prev.Path
			prevContent = prev.Content
		}
		m.statusErr = ""
		wasConflict := m.modal.Kind == ModalMergeConflict
		m.modal.Kind = ModalMergeConflict
		if !wasConflict {
			m.modal.ConflictFocus = 0
		} else {
			m.modal.ConflictFocus = clamp(m.modal.ConflictFocus, 0, 1)
		}
		m.modal.Conflicts = msg.files
		m.modal.clearConflictCache()
		m.modal.ConflictTrackedPaths = recordTrackedConflictPaths(m.modal.ConflictTrackedPaths, msg.files)
		m.modal.ConflictStaged = mergeStagedList(msg.staged, m.modal.ConflictTrackedPaths, msg.files)
		if msg.selectPath != "" {
			wantPath := filepath.ToSlash(msg.selectPath)
			for i, f := range msg.files {
				if filepath.ToSlash(f.Path) == wantPath {
					m.modal.ConflictCursor = i
					break
				}
			}
		}
		m.modal.ConflictCursor = clamp(m.modal.ConflictCursor, 0, max(0, len(msg.files)-1))
		if len(msg.files) == 0 || msg.files[m.modal.ConflictCursor].Path != prevPath {
			m.modal.ConflictScroll = 0
		}
		if !wasConflict || len(msg.files) == 0 || msg.files[m.modal.ConflictCursor].Path != prevPath || msg.files[m.modal.ConflictCursor].Content != prevContent {
			m.initConflictHunkChoices()
		}
		if msg.selectPath != "" && len(msg.files) > 0 {
			m.selectConflictFile(m.modal.ConflictCursor)
		}
		return m, m.loadRepoCmd()

	case commitChecksLoadedMsg:
		delete(m.commitChecksInFlight, msg.sha)
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		if msg.err == nil && msg.summary != nil {
			if m.commitChecks == nil {
				m.commitChecks = make(map[string]*github.CheckSummary)
				m.commitChecksInFlight = make(map[string]bool)
			}
			m.commitChecks[msg.sha] = msg.summary
			m.invalidateCommitVisualRows()
			m.detail.lastCommitVPValid = false
			st := msg.summary.State
			if st == "success" || st == "failure" || st == "pending" {
				sha := msg.sha
				return m, m.saveRepoCacheCmd(m.activeRepoCacheKey(), func(rc *config.RepoCache) {
					if rc.CommitChecks == nil {
						rc.CommitChecks = make(map[string]string)
					}
					rc.CommitChecks[sha] = st
				})
			}
		}
		return m, nil

	case bulkCommitChecksLoadedMsg:
		if msg.err != nil || msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen || len(msg.checks) == 0 {
			return m, nil
		}
		if m.commitChecks == nil {
			m.commitChecks = make(map[string]*github.CheckSummary)
			m.commitChecksInFlight = make(map[string]bool)
		}
		updated := false
		var toPersist map[string]string
		for sha, summary := range msg.checks {
			if sha == "" || summary == nil {
				continue
			}
			st := summary.State
			if st != "success" && st != "failure" && st != "pending" {
				continue
			}
			existing, exists := m.commitChecks[sha]
			if !exists || existing == nil || existing.State == "" || existing.State == "none" || existing.State == "pending" || (existing.Total == 0 && len(existing.Checks) == 0) {
				m.commitChecks[sha] = summary
				updated = true
				if toPersist == nil {
					toPersist = make(map[string]string)
				}
				toPersist[sha] = st
			}
		}
		if updated {
			m.invalidateCommitVisualRows()
			m.detail.lastCommitVPValid = false
			m.invalidateSidebarItems()
		}
		if len(toPersist) > 0 {
			return m, m.saveRepoCacheCmd(m.activeRepoCacheKey(), func(rc *config.RepoCache) {
				if rc.CommitChecks == nil {
					rc.CommitChecks = make(map[string]string)
				}
				for sha, st := range toPersist {
					rc.CommitChecks[sha] = st
				}
			})
		}
		return m, nil

	case commitCheckRunsLoadedMsg:
		delete(m.commitCheckRunsLoading, msg.sha)
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		if msg.err != nil {
			m.statusErr = "CI checks: " + msg.err.Error()
			return m, nil
		}
		if m.commitCheckRuns == nil {
			m.commitCheckRuns = make(map[string][]github.CheckRunDetail)
		}
		m.commitCheckRuns[msg.sha] = msg.runs
		return m, nil

	case prsLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen || msg.state != m.prsView.State {
			return m, nil
		}
		m.ghLoading = false
		m.showGHSpinner = false
		m.ghSwitchingFilter = false
		if m.busyAction == "refresh_prs" {
			m.busy = false
			m.busyAction = ""
		}
		if msg.err != nil {
			m.statusErr = "PRs: " + msg.err.Error()
			return m, nil
		}
		m.prs = msg.prs
		if len(msg.planningStatuses) > 0 {
			m.planningStatuses = msg.planningStatuses
		}
		m.invalidateSidebarItems()
		m.detail.lastGHVPValid = false
		m.prsView.Cursor = clamp(m.prsView.Cursor, 0, max(0, len(m.filteredPRs())-1))
		var cmds []tea.Cmd
		if raw, err := json.Marshal(msg.prs); err == nil {
			prState := msg.state
			cmds = append(cmds, m.saveRepoCacheCmd(m.activeRepoCacheKey(), func(rc *config.RepoCache) {
				rc.PRs = raw
				rc.PRsState = prState
			}))
		}
		if m.activeView == ViewPullRequests {
			if cmd := m.maybeLoadGHDetailAssetsCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
			if cmd := m.resetMarqueeCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)

	case prCreatedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		if msg.err != nil {
			m.statusErr = "Create PR failed: " + msg.err.Error()
			return m, nil
		}
		m.statusErr = ""
		if msg.pr != nil {
			m.statusMsg = fmt.Sprintf("Created PR #%d: %s", msg.pr.Number, msg.pr.Title)
		}
		m.closeModal()
		m.sidebar.Mode = sidebarModeGit
		m.activeView = ViewPullRequests
		m.sidebar.NavCursor = 2
		m.persistActiveViewState(true)
		return m, m.loadPRsCmd()

	case issuesLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen || msg.state != m.issuesView.State {
			return m, nil
		}
		m.ghLoading = false
		m.showGHSpinner = false
		m.ghSwitchingFilter = false
		if m.busyAction == "refresh_issues" {
			m.busy = false
			m.busyAction = ""
		}
		if msg.err != nil {
			m.statusErr = "Issues: " + msg.err.Error()
			return m, nil
		}
		m.issues = msg.issues
		if len(msg.planningStatuses) > 0 {
			m.planningStatuses = msg.planningStatuses
		}
		m.invalidateSidebarItems()
		m.detail.lastGHVPValid = false
		m.issuesView.Cursor = clamp(m.issuesView.Cursor, 0, max(0, len(m.filteredIssues())-1))
		var cmds []tea.Cmd
		if raw, err := json.Marshal(msg.issues); err == nil {
			issState := msg.state
			cmds = append(cmds, m.saveRepoCacheCmd(m.activeRepoCacheKey(), func(rc *config.RepoCache) {
				rc.Issues = raw
				rc.IssuesState = issState
			}))
		}
		if m.activeView == ViewIssues {
			if cmd := m.maybeLoadGHDetailAssetsCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
			if cmd := m.resetMarqueeCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)

	case issueCreatedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		if msg.err != nil {
			m.statusErr = "Create Issue failed: " + msg.err.Error()
			return m, nil
		}
		m.statusErr = ""
		if msg.issue != nil {
			m.statusMsg = fmt.Sprintf("Created Issue #%d: %s", msg.issue.Number, msg.issue.Title)
		}
		m.closeModal()
		m.sidebar.Mode = sidebarModeGit
		m.activeView = ViewIssues
		m.sidebar.NavCursor = 3
		m.persistActiveViewState(true)
		return m, m.loadIssuesCmd()

	case ghCommentsLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		delete(m.ghCommentsLoading, msg.number)
		if msg.err == nil {
			if m.ghComments == nil {
				m.ghComments = make(map[int][]github.Comment)
			}
			m.ghComments[msg.number] = msg.comments
		}
		m.detail.lastGHVPValid = false
		if m.modal.Kind == ModalQuickPreview && m.modal.QuickPreview.Number == msg.number {
			m.modal.QuickPreview.Rendered = nil
		}
		return m, nil

	case ghCommentCreatedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		m.ghInlineCommentSubmitting = false
		if msg.err != nil {
			m.statusErr = "Comment failed: " + msg.err.Error()
			return m, nil
		}
		m.statusErr = ""
		m.statusMsg = fmt.Sprintf("Commented on #%d", msg.number)
		if msg.comment != nil {
			if m.ghComments == nil {
				m.ghComments = make(map[int][]github.Comment)
			}
			m.ghComments[msg.number] = append(m.ghComments[msg.number], *msg.comment)
		}
		m.detail.lastGHVPValid = false
		m.closeInlineGHComment(true)
		m.closeModal()
		return m, m.loadGHCommentsCmd(msg.number, true)

	case ghItemUpdatedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		m.busy = false
		m.busyAction = ""
		if msg.err != nil {
			m.statusErr = "Update failed: " + msg.err.Error()
			return m, nil
		}
		m.statusErr = ""
		if msg.issue != nil {
			if msg.isPR {
				for i := range m.prs {
					if m.prs[i].Number == msg.number {
						m.prs[i].Title = msg.issue.Title
						m.prs[i].Body = msg.issue.Body
						if msg.issue.State != "" {
							m.prs[i].State = msg.issue.State
						}
						break
					}
				}
			} else {
				for i := range m.issues {
					if m.issues[i].Number == msg.number {
						m.issues[i].Title = msg.issue.Title
						m.issues[i].Body = msg.issue.Body
						if msg.issue.State != "" {
							m.issues[i].State = msg.issue.State
						}
						break
					}
				}
			}
			m.statusMsg = fmt.Sprintf("Updated #%d: %s", msg.number, msg.issue.Title)
		}
		m.detail.lastGHVPValid = false
		m.closeModal()
		if msg.isPR {
			return m, m.loadPRsCmd()
		}
		return m, m.loadIssuesCmd()

	case ghPlanningStatusUpdatedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.ghGen {
			return m, nil
		}
		m.busy = false
		if msg.err != nil {
			m.statusErr = "Update failed: " + msg.err.Error()
			return m, nil
		}
		m.statusErr = ""
		if msg.isPR {
			if msg.pr != nil {
				for i := range m.prs {
					if m.prs[i].Number == msg.number {
						if msg.pr.State != "" {
							m.prs[i].State = msg.pr.State
						}
						m.prs[i].PlanningStatus = msg.pr.PlanningStatus
						break
					}
				}
			}
		} else if msg.issue != nil {
			for i := range m.issues {
				if m.issues[i].Number == msg.number {
					if msg.issue.State != "" {
						m.issues[i].State = msg.issue.State
					}
					m.issues[i].StateReason = msg.issue.StateReason
					m.issues[i].PlanningStatus = msg.issue.PlanningStatus
					break
				}
			}
		}
		if strings.TrimSpace(msg.status) != "" {
			m.statusMsg = fmt.Sprintf("Updated #%d: %s", msg.number, msg.status)
		} else {
			m.statusMsg = fmt.Sprintf("Updated #%d", msg.number)
		}
		m.detail.lastGHVPValid = false
		m.closeModal()
		if msg.isPR {
			return m, m.loadPRsCmd()
		}
		return m, m.loadIssuesCmd()

	case modalImageRenderedMsg:
		if m.modal.Kind != ModalImagePreview || m.modal.ImagePreview.RequestID != msg.gen {
			return m, nil
		}
		ip := &m.modal.ImagePreview
		ip.Loading = false
		ip.Rendered = msg.rendered
		ip.RenderedLines = nil
		ip.LastWidth = 0
		ip.Offset = 0
		if msg.err != nil {
			ip.Err = msg.err.Error()
		} else {
			ip.Err = ""
		}
		return m, nil

	case imageRenderedMsg:
		imgKey := imageCacheKey{url: msg.url, maxCols: msg.maxCols, maxRows: msg.maxRows}
		delete(m.detailImageLoading, imgKey)
		if msg.err == nil && msg.rendered != "" {
			if m.detailImageCache == nil {
				m.detailImageCache = make(map[imageCacheKey]string)
			}
			if _, exists := m.detailImageCache[imgKey]; !exists && len(m.detailImageCache) >= maxImageCacheEntries {
				for k := range m.detailImageCache {
					delete(m.detailImageCache, k)
					break
				}
			}
			m.detailImageCache[imgKey] = msg.rendered
		}
		m.detail.lastGHVPValid = false
		return m, nil

	case aiCommitMsgLoadedMsg:
		if msg.repoPath != m.activeRepoPath() || msg.gen != m.aiGen {
			return m, nil
		}
		m.aiGenerating = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.statusErr = ""
		existingSubj := strings.TrimSpace(m.changesView.Subject.Value())
		if existingSubj == "" {
			m.changesView.Subject.SetValue(msg.subject)
			m.changesView.Body.SetValue(msg.body)
		} else {
			bodyOut := strings.TrimSpace(msg.body)
			if bodyOut == "" {
				trimmedSubj := strings.TrimSpace(msg.subject)
				if strings.HasPrefix(trimmedSubj, "- ") || strings.HasPrefix(trimmedSubj, "* ") {
					bodyOut = trimmedSubj
				}
			}
			if bodyOut != "" {
				m.changesView.Body.SetValue(msg.body)
				if strings.TrimSpace(msg.body) == "" {
					m.changesView.Body.SetValue(bodyOut)
				}
			}
		}
		m.statusMsg = fmt.Sprintf(m.tr.StatusAIGenerated, msg.agent)
		if m.activeView == ViewLocalChanges && m.focus == FocusDetail && m.modal.Kind == ModalNone {
			if m.changesView.SubFocus == changesFocusBody {
				return m, m.changesView.Body.Focus()
			}
			m.changesView.SubFocus = changesFocusSubject
			return m, m.changesView.Subject.Focus()
		}
		return m, nil

	case aiModelsLoadedMsg:
		if (m.modal.Kind != ModalModelPicker && m.modal.Kind != ModalAgentPicker) || msg.gen != m.modal.AgentModelsGen {
			return m, nil
		}
		m.modal.ModelsLoading = false
		m.modal.Models = msg.models
		m.modal.ModelCursor = 0
		m.modal.ModelOffset = 0
		m.modal.ModelSnap = true
		activeModel := ai.ModelDefault
		if m.cfg != nil && strings.TrimSpace(m.cfg.AIModel) != "" {
			activeModel = strings.TrimSpace(m.cfg.AIModel)
		}
		for i, mod := range m.modal.Models {
			if strings.EqualFold(mod, activeModel) {
				m.modal.ModelCursor = i
				break
			}
		}
		return m, nil

	case aiStreamEventMsg:
		cleanMsg := ""
		if strings.TrimSpace(msg.repoPath) != "" {
			cleanMsg = filepath.Clean(msg.repoPath)
		}
		cleanActive := ""
		if cur := m.activeRepoPath(); cur != "" {
			cleanActive = filepath.Clean(cur)
		}
		isActive := cleanMsg != "" && cleanMsg == cleanActive
		target := &m.aiChat
		if !isActive {
			if cleanMsg == "" {
				return m, nil
			}
			target = m.repoAIStates[cleanMsg]
			if target == nil {
				return m, nil
			}
		}
		if msg.gen != target.Gen {
			return m, nil
		}
		if !msg.ev.Done {
			if msg.ev.ReplaceAll != "" {
				target.StreamText = msg.ev.ReplaceAll
			} else if msg.ev.DeltaText != "" {
				target.StreamText += msg.ev.DeltaText
			}
			if msg.ev.ToolStatus != "" {
				target.StreamTool = msg.ev.ToolStatus
			}
			if msg.ev.SessionID != "" {
				target.CLISessionID = msg.ev.SessionID
			}
			target.ContentDirty = true
			waitCmd := waitAIStreamCmd(target.StreamCh)
			if isActive {
				target.VP.GotoBottom()
				toolStatus := strings.TrimSpace(msg.ev.ToolStatus)
				hasMutatingTool := toolStatus == "Bash" || toolStatus == "Edit" || toolStatus == "Write" ||
					strings.Contains(msg.ev.DeltaText, "⚙ Bash:") ||
					strings.Contains(msg.ev.DeltaText, "⚙ Write:") ||
					strings.Contains(msg.ev.DeltaText, "⚙ Edit:") ||
					strings.Contains(msg.ev.ReplaceAll, "⚙ Bash:") ||
					strings.Contains(msg.ev.ReplaceAll, "⚙ Write:") ||
					strings.Contains(msg.ev.ReplaceAll, "⚙ Edit:")
				if hasMutatingTool && (m.lastAIRepoRefresh.IsZero() || time.Since(m.lastAIRepoRefresh) >= 2*time.Second) {
					m.lastAIRepoRefresh = time.Now()
					if rCmd := m.loadRepoCmd(); rCmd != nil {
						return m, tea.Batch(waitCmd, rCmd)
					}
				}
			}
			return m, waitCmd
		}
		return m, m.finalizeAIChatReply(target, isActive, cleanMsg, msg.reply, msg.elapsed.Milliseconds(), msg.err)

	case aiChatReplyMsg:
		cleanMsg := ""
		if strings.TrimSpace(msg.repoPath) != "" {
			cleanMsg = filepath.Clean(msg.repoPath)
		}
		cleanActive := ""
		if cur := m.activeRepoPath(); cur != "" {
			cleanActive = filepath.Clean(cur)
		}
		isActive := cleanMsg != "" && cleanMsg == cleanActive
		target := &m.aiChat
		if !isActive {
			if cleanMsg == "" {
				return m, nil
			}
			target = m.repoAIStates[cleanMsg]
			if target == nil {
				return m, nil
			}
		}
		if msg.gen != target.Gen {
			return m, nil
		}
		return m, m.finalizeAIChatReply(target, isActive, cleanMsg, msg.reply, msg.elapsedMs, msg.err)

	case aiChatCmdDoneMsg:
		cleanMsg := ""
		if strings.TrimSpace(msg.repoPath) != "" {
			cleanMsg = filepath.Clean(msg.repoPath)
		}
		cleanActive := ""
		if cur := m.activeRepoPath(); cur != "" {
			cleanActive = filepath.Clean(cur)
		}
		isActive := cleanMsg != "" && cleanMsg == cleanActive
		target := &m.aiChat
		if !isActive {
			if cleanMsg == "" {
				return m, nil
			}
			target = m.repoAIStates[cleanMsg]
			if target == nil {
				return m, nil
			}
		}
		if msg.gen != target.Gen {
			return m, nil
		}
		target.RunningCmd = false
		target.ContentDirty = true
		var cmds []tea.Cmd
		if msg.msgIdx >= 0 && msg.msgIdx < len(target.Entries) {
			entry := &target.Entries[msg.msgIdx]
			if entry.CmdStates == nil {
				entry.CmdStates = make(map[string]string)
			}
			k := strconv.Itoa(msg.cmdIdx)
			status := "success"
			body := strings.TrimSpace(msg.output)
			if msg.err != nil {
				status = "error"
				entry.CmdStates[k] = "failed"
				if entry.CmdErrors == nil {
					entry.CmdErrors = make(map[string]string)
				}
				errSummary := firstLine(strings.TrimSpace(msg.err.Error()), msg.err.Error())
				if body != "" {
					errSummary = firstLine(body, errSummary)
					body = body + "\n" + msg.err.Error()
				} else {
					body = msg.err.Error()
				}
				entry.CmdErrors[k] = errSummary
			} else {
				entry.CmdStates[k] = "done"
				if entry.CmdErrors != nil {
					delete(entry.CmdErrors, k)
				}
			}
			target.BatchResults = append(target.BatchResults, aiBatchResult{
				Command: msg.command,
				Status:  status,
				Output:  body,
			})
			m.saveCurrentAISessionInto(target)
			if pCmd := m.persistAISessionsForRepoCmd(target, cleanMsg); pCmd != nil {
				cmds = append(cmds, pCmd)
			}
			if isActive && m.gitClient != nil {
				m.busy = true
				cmds = append(cmds, m.loadRepoCmd())
			}
			if msg.err == nil && target.BatchMsgIdx == msg.msgIdx && len(target.BatchQueue) > 0 {
				nextIdx := target.BatchQueue[0]
				target.BatchQueue = target.BatchQueue[1:]
				if nextCmd := m.startBatchCommandOn(target, isActive, cleanMsg, msg.msgIdx, nextIdx); nextCmd != nil {
					cmds = append(cmds, nextCmd)
				}
				return m, tea.Batch(cmds...)
			}
			target.BatchQueue = nil
			target.BatchMsgIdx = -1
			resultsCopy := append([]aiBatchResult(nil), target.BatchResults...)
			target.BatchResults = nil
			if !target.Loading && !m.isAIDisabled() {
				note := formatBatchContinuationNote(status, resultsCopy, nil)
				if contCmd := m.startAIStreamForState(target, isActive, cleanMsg, &ai.ChatMessage{Role: "user", Content: note}); contCmd != nil {
					cmds = append(cmds, contCmd)
				}
			}
		} else {
			content := strings.TrimSpace(msg.output)
			if msg.err != nil {
				if content != "" {
					content += "\n"
				}
				content += m.aiHelperText("cmd_fail") + ": " + msg.err.Error()
			}
			target.Entries = append(target.Entries, aiChatEntry{
				Role:    "command",
				Command: msg.command,
				Content: content,
			})
			m.saveCurrentAISessionInto(target)
			if pCmd := m.persistAISessionsForRepoCmd(target, cleanMsg); pCmd != nil {
				cmds = append(cmds, pCmd)
			}
			if isActive && m.gitClient != nil {
				m.busy = true
				cmds = append(cmds, m.loadRepoCmd())
			}
		}
		if isActive && !target.Loading && m.aiPanelOpen && m.focus == FocusAI && m.modal.Kind == ModalNone {
			cmds = append(cmds, m.aiChat.Input.Focus())
		}
		return m, tea.Batch(cmds...)

	case deviceCodeMsg:
		if msg.gen != m.authGen || m.modal.Kind != ModalGitHubAuth {
			return m, nil
		}
		if msg.err != nil {
			m.modal.AuthPolling = false
			m.modal.AuthError = msg.err.Error()
			return m, nil
		}
		m.modal.DeviceCode = msg.resp
		m.modal.AuthError = ""
		m.modal.AuthPolling = true
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(max(msg.resp.ExpiresIn, 300))*time.Second)
		if m.modal.AuthCancel != nil {
			m.modal.AuthCancel()
		}
		m.modal.AuthCancel = cancel
		clientID := m.resolvedGitHubClientID()
		return m, m.pollAccessTokenCmd(ctx, clientID, msg.resp.DeviceCode, msg.resp.Interval, msg.gen)

	case oauthTokenMsg:
		if msg.gen != m.authGen || m.modal.Kind != ModalGitHubAuth {
			return m, nil
		}
		if msg.err != nil {
			m.modal.AuthPolling = false
			m.modal.AuthError = msg.err.Error()
			return m, nil
		}
		return m, m.fetchGHUserCmd(msg.token, msg.gen)

	case ghUserLoadedMsg:
		if msg.gen != m.authGen {
			return m, nil
		}
		m.modal.AuthPolling = false
		if msg.err != nil {
			m.modal.AuthError = msg.err.Error()
			return m, nil
		}
		if m.cfg != nil && msg.user != nil {
			m.cfg.GitHub.AccessToken = msg.token
			m.cfg.GitHub.Username = msg.user.Login
			m.cfg.GitHub.Name = msg.user.Name
			m.cfg.GitHub.Email = msg.user.Email
			m.cfg.GitHub.AvatarURL = msg.user.AvatarURL
			_ = config.Save(m.cfg)
		}
		m.ghClient = github.NewClient(msg.token)
		if m.gitClient != nil {
			m.gitClient = git.NewClient(m.gitClient.RepoPath, msg.token)
		}
		m.ghGen++
		returnToSettings := m.modal.Kind == ModalGitHubAuth && m.modal.ReturnToSettings
		if returnToSettings {
			_ = m.openSettingsModal()
		} else {
			m.closeModal()
		}
		m.statusErr = ""
		if msg.user != nil {
			m.statusMsg = fmt.Sprintf("Signed in to GitHub as @%s", msg.user.Login)
		}
		var cmds []tea.Cmd
		if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" && m.repoInfo.GitHubRepo != "" {
			cmds = append(cmds, m.loadPRsCmd(), m.loadIssuesCmd(), m.fetchRepoVisibilityCmd(m.activeRepoPath(), m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo), m.loadRecentCommitChecksCmd())
			if cm := m.selectedCommit(); cm != nil {
				cmds = append(cmds, m.loadCommitCheckCmd(cm.Hash))
			}
			cmds = append(cmds, m.loadTagChecksCmds(25)...)
		}
		return m, tea.Batch(cmds...)

	case ghReposLoadedMsg:
		m.modal.QLLoadingRepos = false
		if msg.err != nil {
			m.modal.QLError = msg.err.Error()
			return m, nil
		}
		m.modal.QLError = ""
		m.modal.QLGHRepos = msg.repos
		m.modal.QLCursor = 0
		m.modal.LastPickKey = ""
		m.modal.LastPickIdx = -1
		m.modal.LastPickTime = time.Time{}
		return m, nil

	case repoClonedMsg:
		m.busy = false
		m.busyAction = ""
		if msg.err != nil {
			m.statusErr = "Clone failed: " + msg.err.Error()
			m.modal.QLError = msg.err.Error()
			return m, nil
		}
		m.closeModal()
		m.welcome.Active = false
		return m, m.openRepository(msg.destDir)

	case tea.MouseMsg:
		if m.modal.Kind != ModalNone {
			return m.handleModalMouse(msg)
		}
		if m.contextMenu.Open {
			return m.handleContextMenuMouse(msg)
		}
		if m.isWelcomeVisible() {
			return m.handleWelcomeMouse(msg)
		}
		return m.handleMouse(msg)

	case tea.KeyMsg:
		m.cancelHoverDwell()
		m.hoverTooltip = tooltipState{}
		return m.handleKey(msg)
	}

	return m, nil
}

// --- Keyboard handling ---

func (m *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.commitsView.LastClickFromHidden = false
	key := msg.String()

	if key == "ctrl+c" {
		if m.modal.Kind == ModalConfirm && m.modal.Confirm.Action == "quit" {
			m.persistSessionBeforeQuit()
			return m, tea.Quit
		}
		m.openConfirm(
			m.tr.ConfirmQuitTitle,
			m.tr.ConfirmQuitMsg,
			false,
			"quit",
			"",
			"",
			false,
			0,
		)
		return m, nil
	}

	if key == "ctrl+t" {
		if m.modal.Kind == ModalQuickLaunch {
			return m, nil
		}
		return m, m.openQuickLaunchModal()
	}

	if m.isStandaloneApp() {
		if handled, cmd := m.handleAppShortcut(key); handled {
			return m, cmd
		}
	}

	if m.modal.Kind != ModalNone {
		return m.handleModalKey(msg)
	}

	if m.contextMenu.Open {
		return m.handleContextMenuKey(key)
	}

	if m.isWelcomeVisible() {
		return m.handleWelcomeKey(msg)
	}

	if m.sidebar.Filter.Focused() {
		switch key {
		case "esc", "enter":
			m.sidebar.Filter.Blur()
			m.focus = FocusSidebar
			return m, nil
		default:
			var cmd tea.Cmd
			m.sidebar.Filter, cmd = m.sidebar.Filter.Update(msg)
			m.sidebar.BotCursor = 0
			m.sidebar.BotOffset = 0
			m.invalidateSidebarItems()
			return m, cmd
		}
	}

	if m.sidebar.Mode == sidebarModeFiles && m.filesView.SearchInput.Focused() {
		switch key {
		case "esc":
			m.filesView.SearchInput.Blur()
			m.focus = FocusSidebar
			return m, nil
		case "enter":
			m.filesView.SearchInput.Blur()
			m.focus = FocusSidebar
			if m.filesSearchActive() && len(m.filesView.SearchResults) > 0 {
				idx := clamp(m.filesView.SearchCursor, 0, len(m.filesView.SearchResults)-1)
				res := m.filesView.SearchResults[idx]
				return m, m.loadFilePreviewWithLineCmd(fileTreeEntry{RelPath: res.RelPath, AbsPath: res.AbsPath, Name: filepath.Base(res.RelPath)}, res.Line)
			}
			return m, nil
		case "up":
			if m.filesSearchActive() && len(m.filesView.SearchResults) > 0 {
				m.filesView.SearchCursor = clamp(m.filesView.SearchCursor-1, 0, len(m.filesView.SearchResults)-1)
				m.filesView.SearchSnap = true
				res := m.filesView.SearchResults[m.filesView.SearchCursor]
				return m, m.loadFilePreviewWithLineCmd(fileTreeEntry{RelPath: res.RelPath, AbsPath: res.AbsPath, Name: filepath.Base(res.RelPath)}, res.Line)
			}
			return m, nil
		case "down":
			if m.filesSearchActive() && len(m.filesView.SearchResults) > 0 {
				m.filesView.SearchCursor = clamp(m.filesView.SearchCursor+1, 0, len(m.filesView.SearchResults)-1)
				m.filesView.SearchSnap = true
				res := m.filesView.SearchResults[m.filesView.SearchCursor]
				return m, m.loadFilePreviewWithLineCmd(fileTreeEntry{RelPath: res.RelPath, AbsPath: res.AbsPath, Name: filepath.Base(res.RelPath)}, res.Line)
			}
			return m, nil
		default:
			prevVal := m.filesView.SearchInput.Value()
			var cmd tea.Cmd
			m.filesView.SearchInput, cmd = m.filesView.SearchInput.Update(msg)
			if m.filesView.SearchInput.Value() != prevVal {
				if searchCmd := m.triggerFileSearchCmd(); searchCmd != nil {
					return m, tea.Batch(cmd, searchCmd)
				}
			}
			return m, cmd
		}
	}

	if m.activeView == ViewLocalChanges && m.changesView.SubFocus != changesFocusFiles {
		if m.isCommitComposerBusy() {
			switch key {
			case "esc", "shift+tab":
				m.changesView.SubFocus = changesFocusFiles
				m.changesView.Subject.Blur()
				m.changesView.Body.Blur()
				m.focus = FocusMain
			case "tab":
				m.changesView.SubFocus = changesFocusFiles
				m.changesView.Subject.Blur()
				m.changesView.Body.Blur()
				if m.sidebarVisible {
					m.focus = FocusSidebar
				} else {
					m.focus = FocusMain
				}
			}
			return m, nil
		}
		switch key {
		case "esc":
			m.changesView.SubFocus = changesFocusFiles
			m.changesView.Subject.Blur()
			m.changesView.Body.Blur()
			m.focus = FocusMain
			return m, nil
		case "tab":
			if m.changesView.SubFocus == changesFocusSubject {
				m.changesView.SubFocus = changesFocusBody
				m.changesView.Subject.Blur()
				return m, m.changesView.Body.Focus()
			}
			m.changesView.SubFocus = changesFocusFiles
			m.changesView.Body.Blur()
			if m.sidebarVisible {
				m.focus = FocusSidebar
			} else {
				m.focus = FocusMain
			}
			return m, nil
		case "shift+tab":
			if m.changesView.SubFocus == changesFocusBody {
				m.changesView.SubFocus = changesFocusSubject
				m.changesView.Body.Blur()
				return m, m.changesView.Subject.Focus()
			}
			m.changesView.SubFocus = changesFocusFiles
			m.changesView.Subject.Blur()
			m.focus = FocusMain
			return m, nil
		case "ctrl+s":
			return m, m.submitCommit()
		case "alt+a":
			m.toggleAmendMode()
			return m, nil
		case "alt+g":
			return m, m.triggerAIGenerateCommit()
		default:
			var cmd tea.Cmd
			if m.changesView.SubFocus == changesFocusSubject {
				m.changesView.Subject, cmd = m.changesView.Subject.Update(msg)
			} else {
				m.changesView.Body, cmd = m.changesView.Body.Update(msg)
			}
			return m, cmd
		}
	}

	if m.ghInlineCommentOpen && (m.activeView == ViewIssues || m.activeView == ViewPullRequests) && m.focus == FocusGHComment {
		if key == "ctrl+enter" || key == "alt+enter" || key == "ctrl+s" || (msg.Type == tea.KeyEnter && msg.Alt) {
			return m, m.submitInlineGHComment()
		}
		switch key {
		case "esc":
			m.closeInlineGHComment(true)
			return m, nil
		case "tab":
			return m, m.cycleWorkspaceFocus(1)
		case "shift+tab":
			return m, m.cycleWorkspaceFocus(-1)
		default:
			if m.ghInlineCommentSubmitting {
				return m, nil
			}
			var cmd tea.Cmd
			m.ghInlineCommentInput, cmd = m.ghInlineCommentInput.Update(msg)
			return m, cmd
		}
	}

	if m.isAIDrawerVisible() && m.focus == FocusAI {
		if m.aiChat.HistoryOpen {
			switch key {
			case "esc":
				m.aiChat.HistoryOpen = false
				return m, m.aiChat.Input.Focus()
			case "up", "k":
				if len(m.aiChat.Sessions) > 0 {
					m.aiChat.HistoryCursor = clamp(m.aiChat.HistoryCursor-1, 0, len(m.aiChat.Sessions)-1)
					if m.aiChat.HistoryCursor < m.aiChat.HistoryOffset {
						m.aiChat.HistoryOffset = m.aiChat.HistoryCursor
					}
				}
				return m, nil
			case "down", "j":
				if len(m.aiChat.Sessions) > 0 {
					m.aiChat.HistoryCursor = clamp(m.aiChat.HistoryCursor+1, 0, len(m.aiChat.Sessions)-1)
					vis := max(1, m.aiChat.HistListH)
					if m.aiChat.HistoryCursor >= m.aiChat.HistoryOffset+vis {
						m.aiChat.HistoryOffset = m.aiChat.HistoryCursor - vis + 1
					}
				}
				return m, nil
			case "enter":
				m.loadAISession(m.aiChat.HistoryCursor)
				if m.aiChat.Loading || m.aiChat.RunningCmd {
					return m, nil
				}
				return m, m.aiChat.Input.Focus()
			}
		}
		busy := m.aiChat.Loading || m.aiChat.RunningCmd
		switch key {
		case "esc":
			m.closeAIHelperPanel()
			return m, nil
		case "tab":
			return m, m.cycleWorkspaceFocus(1)
		case "shift+tab":
			return m, m.cycleWorkspaceFocus(-1)
		case "up":
			m.aiChat.VP.LineUp(2)
			return m, nil
		case "down":
			m.aiChat.VP.LineDown(2)
			return m, nil
		case "pgup":
			m.aiChat.VP.HalfViewUp()
			return m, nil
		case "pgdown":
			m.aiChat.VP.HalfViewDown()
			return m, nil
		case "ctrl+u":
			if busy {
				m.aiChat.VP.HalfViewUp()
				return m, nil
			}
		case "ctrl+d":
			if busy {
				m.aiChat.VP.HalfViewDown()
				return m, nil
			}
		case "enter":
			if busy {
				return m, nil
			}
			return m, m.submitAIHelperPrompt()
		}
		if busy {
			return m, nil
		}
		var cmd tea.Cmd
		m.aiChat.Input, cmd = m.aiChat.Input.Update(msg)
		return m, cmd
	}

	// Global shortcuts
	switch key {
	case "q":
		m.persistSessionBeforeQuit()
		return m, tea.Quit
	case "?":
		m.modal.Kind = ModalHelp
		return m, nil
	case "W":
		m.welcome.Active = true
		m.welcome.BrowseMode = false
		return m, tea.Batch(m.windowTitleCmd(), m.loadNearbyReposCmd())
	case "ctrl+b", "\\":
		m.toggleSidebar()
		return m, nil
	case "e":
		if m.sidebar.Mode == sidebarModeFiles {
			return m, m.setSidebarMode(sidebarModeGit)
		}
		return m, m.setSidebarMode(sidebarModeFiles)
	case "[":
		if m.sidebarVisible {
			m.sidebarWidth = clamp(m.sidebarWidth-2, 20, max(24, (m.width*45)/100))
		}
		return m, nil
	case "]":
		if m.sidebarVisible {
			m.sidebarWidth = clamp(m.sidebarWidth+2, 20, max(24, (m.width*45)/100))
		}
		return m, nil
	case "ctrl+k":
		return m, m.openQuickLaunchModal()
	case ",":
		return m, m.openSettingsModal()
	case "L":
		return m, m.openGitHubAuthModal()
	case "T":
		return m, m.openThemePickerModal()
	case "B":
		m.ToggleTransparent(true)
		return m, nil
	case "G":
		return m, m.openLangPickerModal()
	case "A":
		return m, m.toggleAIHelperPanel()
	case "tab":
		return m, m.cycleWorkspaceFocus(1)
	case "shift+tab":
		return m, m.cycleWorkspaceFocus(-1)
	case "1":
		if m.activeView == ViewCommits {
			m.detail.ActiveTab = DetailTabCommit
		}
		return m, nil
	case "2":
		if m.activeView == ViewCommits {
			m.detail.ActiveTab = DetailTabChangedFiles
		}
		return m, nil
	case "3":
		if m.activeView == ViewCommits {
			m.detail.ActiveTab = DetailTabFileTree
		}
		return m, nil
	case "4":
		if m.activeView == ViewCommits {
			if cm := m.selectedCommit(); cm != nil && m.commitHasCIBadge(cm.Hash) {
				m.detail.ActiveTab = DetailTabCI
				return m, m.loadCommitCheckRunsCmd(cm.Hash)
			}
		}
		return m, nil
	case "/":
		return m, m.focusSidebarSearchCmd()
	case "r":
		return m, m.refreshActiveViewCmd()
	case "f":
		return m, m.runToolbarAction("fetch")
	case "p":
		return m, m.runToolbarAction("pull")
	case "U":
		return m, m.runToolbarAction("push")
	case "b":
		return m, m.runToolbarAction("branch")
	case "S":
		return m, m.runToolbarAction("stash")
	case "P":
		return m, m.openCreatePRModal()
	case "o":
		return m, m.openCurrentInBrowser()
	}

	switch m.focus {
	case FocusSidebar:
		return m.handleSidebarKey(key)
	case FocusMain:
		return m.handleMainKey(key)
	case FocusDetail:
		return m.handleDetailKey(msg)
	}

	return m, nil
}

func (m *App) handleSidebarKey(key string) (tea.Model, tea.Cmd) {
	if m.sidebar.Mode == sidebarModeFiles {
		if key == "/" {
			return m, m.filesView.SearchInput.Focus()
		}
		if m.filesSearchActive() {
			if len(m.filesView.SearchResults) == 0 {
				return m, nil
			}
			prev := m.filesView.SearchCursor
			switch key {
			case "up", "k":
				m.filesView.SearchCursor = clamp(m.filesView.SearchCursor-1, 0, len(m.filesView.SearchResults)-1)
				m.filesView.SearchSnap = true
			case "down", "j":
				m.filesView.SearchCursor = clamp(m.filesView.SearchCursor+1, 0, len(m.filesView.SearchResults)-1)
				m.filesView.SearchSnap = true
			case "pgup", "ctrl+u":
				m.filesView.SearchCursor = clamp(m.filesView.SearchCursor-10, 0, len(m.filesView.SearchResults)-1)
				m.filesView.SearchSnap = true
			case "pgdown", "ctrl+d":
				m.filesView.SearchCursor = clamp(m.filesView.SearchCursor+10, 0, len(m.filesView.SearchResults)-1)
				m.filesView.SearchSnap = true
			case "enter", " ":
				idx := clamp(m.filesView.SearchCursor, 0, len(m.filesView.SearchResults)-1)
				res := m.filesView.SearchResults[idx]
				return m, m.loadFilePreviewWithLineCmd(fileTreeEntry{RelPath: res.RelPath, AbsPath: res.AbsPath, Name: filepath.Base(res.RelPath)}, res.Line)
			}
			if m.filesView.SearchCursor != prev {
				res := m.filesView.SearchResults[m.filesView.SearchCursor]
				return m, m.loadFilePreviewWithLineCmd(fileTreeEntry{RelPath: res.RelPath, AbsPath: res.AbsPath, Name: filepath.Base(res.RelPath)}, res.Line)
			}
			return m, nil
		}
		m.rebuildFileExplorer()
		if len(m.filesView.Entries) == 0 {
			return m, nil
		}
		prev := m.filesView.Cursor
		switch key {
		case "up", "k":
			m.filesView.Cursor = clamp(m.filesView.Cursor-1, 0, len(m.filesView.Entries)-1)
			m.filesView.SnapToCursor = true
		case "down", "j":
			m.filesView.Cursor = clamp(m.filesView.Cursor+1, 0, len(m.filesView.Entries)-1)
			m.filesView.SnapToCursor = true
		case "pgup", "ctrl+u":
			m.filesView.Cursor = clamp(m.filesView.Cursor-10, 0, len(m.filesView.Entries)-1)
			m.filesView.SnapToCursor = true
		case "pgdown", "ctrl+d":
			m.filesView.Cursor = clamp(m.filesView.Cursor+10, 0, len(m.filesView.Entries)-1)
			m.filesView.SnapToCursor = true
		case "right", "l":
			if e := m.selectedFileEntry(); e != nil && e.IsDir {
				m.filesView.Expanded[e.RelPath] = true
				m.invalidateFileExplorer()
				m.rebuildFileExplorer()
			}
			return m, nil
		case "left", "h":
			if e := m.selectedFileEntry(); e != nil && e.IsDir {
				m.filesView.Expanded[e.RelPath] = false
				m.invalidateFileExplorer()
				m.rebuildFileExplorer()
			}
			return m, nil
		case "enter", " ":
			if e := m.selectedFileEntry(); e != nil {
				if e.IsDir {
					m.filesView.Expanded[e.RelPath] = !m.filesView.Expanded[e.RelPath]
					m.invalidateFileExplorer()
					m.rebuildFileExplorer()
					m.filesView.LastClickKey = ""
					m.filesView.LastClickIdx = -1
					m.filesView.LastClickTime = time.Time{}
					return m, nil
				}
				return m, m.loadFilePreviewCmd(*e)
			}
		}
		if m.filesView.Cursor != prev {
			if e := m.selectedFileEntry(); e != nil && !e.IsDir {
				return m, m.loadFilePreviewCmd(*e)
			}
		}
		return m, nil
	}

	switch key {
	case "up", "k":
		m.moveSidebarCursor(-1)
	case "down", "j":
		m.moveSidebarCursor(1)
	case "left", "h":
		if m.sidebar.ActivePane == 1 {
			if item, ok := m.activeSidebarItem(); ok && item.Kind == sbBranchFolder {
				if !item.Collapsed {
					m.setBranchFolderCollapsed(item.FolderKey, true)
					m.invalidateSidebarItems()
					m.rebuildSidebarItems()
					m.sidebar.TopSnap = true
				}
				return m, nil
			}
			m.sidebar.RefsTopTab = (m.sidebar.RefsTopTab + 1) % 2
			m.sidebar.TopCursor = 0
			m.sidebar.TopOffset = 0
			m.sidebar.TopSnap = true
		} else if m.sidebar.ActivePane == 2 {
			m.sidebar.RefsBotTab = (m.sidebar.RefsBotTab + 2) % 3
			m.sidebar.BotCursor = 0
			m.sidebar.BotOffset = 0
			m.sidebar.BotSnap = true
		}
	case "right", "l":
		if m.sidebar.ActivePane == 1 {
			if item, ok := m.activeSidebarItem(); ok && item.Kind == sbBranchFolder {
				if item.Collapsed {
					m.setBranchFolderCollapsed(item.FolderKey, false)
					m.invalidateSidebarItems()
					m.rebuildSidebarItems()
					m.sidebar.TopSnap = true
				}
				return m, nil
			}
			m.sidebar.RefsTopTab = (m.sidebar.RefsTopTab + 1) % 2
			m.sidebar.TopCursor = 0
			m.sidebar.TopOffset = 0
			m.sidebar.TopSnap = true
		} else if m.sidebar.ActivePane == 2 {
			m.sidebar.RefsBotTab = (m.sidebar.RefsBotTab + 1) % 3
			m.sidebar.BotCursor = 0
			m.sidebar.BotOffset = 0
			m.sidebar.BotSnap = true
		}
	case "enter", " ":
		if item, ok := m.activeSidebarItem(); ok {
			return m, m.activateSidebarItemValue(item, false, false)
		}
	case "d", "x", "delete", "backspace":
		if item, ok := m.activeSidebarItem(); ok {
			return m, m.deleteSidebarItemValue(item, false)
		}
	case "D":
		if item, ok := m.activeSidebarItem(); ok {
			return m, m.deleteSidebarItemValue(item, true)
		}
	}
	return m, nil
}

func (m *App) activeViewCode() string {
	if m.sidebar.Mode == sidebarModeFiles || m.activeView == ViewFiles {
		return "files"
	}
	switch m.activeView {
	case ViewLocalChanges:
		return "changes"
	case ViewPullRequests:
		return "prs"
	case ViewIssues:
		return "issues"
	default:
		return "commits"
	}
}

func viewAndModeFromCode(code string) (MainViewKind, sidebarMode, int) {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "files":
		return ViewFiles, sidebarModeFiles, 0
	case "changes":
		return ViewLocalChanges, sidebarModeGit, 1
	case "prs":
		return ViewPullRequests, sidebarModeGit, 2
	case "issues":
		return ViewIssues, sidebarModeGit, 3
	default:
		return ViewCommits, sidebarModeGit, 0
	}
}

func (m *App) saveCurrentRepoTabState() {
	p := m.activeRepoPath()
	if p == "" {
		return
	}
	clean := filepath.Clean(p)
	if m.repoTabStates == nil {
		m.repoTabStates = make(map[string]repoTabViewState)
	}
	m.repoTabStates[clean] = repoTabViewState{
		ActiveView:  m.activeView,
		SidebarMode: m.sidebar.Mode,
		NavCursor:   m.sidebar.NavCursor,
		RefsTopTab:  m.sidebar.RefsTopTab,
		RefsBotTab:  m.sidebar.RefsBotTab,
	}
	if m.cfg != nil {
		if m.cfg.RepoViews == nil {
			m.cfg.RepoViews = make(map[string]string)
		}
		m.cfg.RepoViews[clean] = m.activeViewCode()
	}
}

func (m *App) restoreRepoTabState(repoPath string) {
	clean := filepath.Clean(repoPath)
	if st, ok := m.repoTabStates[clean]; ok {
		m.activeView = st.ActiveView
		m.sidebar.Mode = st.SidebarMode
		m.sidebar.NavCursor = st.NavCursor
		m.sidebar.RefsTopTab = st.RefsTopTab
		m.sidebar.RefsBotTab = st.RefsBotTab
		m.invalidateSidebarItems()
		return
	}
	if m.cfg != nil {
		if code := strings.TrimSpace(m.cfg.RepoViews[clean]); code != "" {
			v, mode, nav := viewAndModeFromCode(code)
			m.activeView = v
			m.sidebar.Mode = mode
			m.sidebar.NavCursor = nav
			m.sidebar.RefsTopTab = 0
			m.sidebar.RefsBotTab = 0
			m.invalidateSidebarItems()
			return
		}
	}
	m.activeView = ViewCommits
	m.sidebar.Mode = sidebarModeGit
	m.sidebar.NavCursor = 0
	m.sidebar.RefsTopTab = 0
	m.sidebar.RefsBotTab = 0
	m.invalidateSidebarItems()
}

func (m *App) persistActiveViewState(save bool) {
	viewName := m.activeViewCode()
	if m.lastTrackedView != "" && m.lastTrackedView != viewName {
		m.lastTrackedView = viewName
		m.trackEvent("view_switch", map[string]any{
			"view": viewName,
		})
	} else {
		m.lastTrackedView = viewName
	}
	if m.cfg == nil {
		return
	}
	if m.sidebar.Mode == sidebarModeFiles {
		m.cfg.LastSidebarMode = "files"
	} else {
		m.cfg.LastSidebarMode = "git"
	}
	m.cfg.LastActiveView = viewName
	m.saveCurrentRepoTabState()
	if save {
		_ = config.Save(m.cfg)
	}
}

func (m *App) persistSessionBeforeQuit() {
	if m.cfg == nil {
		return
	}
	if !m.singleRepoMode {
		if len(m.cfg.OpenRepos) == 0 {
			m.cfg.ActiveRepo = 0
		} else {
			m.cfg.ActiveRepo = clamp(m.cfg.ActiveRepo, 0, len(m.cfg.OpenRepos)-1)
		}
	}
	m.persistActiveViewState(true)
}

func (m *App) nativeModalRequestPath() string {
	if p := strings.TrimSpace(os.Getenv("SPARKLEGIT_APP_REQUEST_FILE")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".config", "sparklegit", "native_modal_request.json")
}

func (m *App) requestNativeModal(kind, targetURL, title string) (bool, tea.Cmd) {
	if !m.isStandaloneApp() {
		return false, nil
	}
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return true, nil
	}
	reqPath := m.nativeModalRequestPath()
	if reqPath == "" {
		return false, nil
	}
	data, err := json.Marshal(map[string]string{
		"kind":  kind,
		"url":   targetURL,
		"title": title,
	})
	if err != nil {
		return false, nil
	}
	return true, func() tea.Msg {
		_ = os.WriteFile(reqPath, data, 0o600)
		_, _ = io.WriteString(os.Stdout, "\x1b]777;notify;sparklegit:modal;"+reqPath+"\x07")
		return nil
	}
}

func (m *App) openExternalURL(u string) {
	if strings.TrimSpace(u) == "" {
		return
	}
	if err := github.OpenBrowser(u); err != nil {
		m.statusErr = err.Error()
		m.statusMsg = ""
		return
	}
	m.statusErr = ""
	m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, u)
}

func (m *App) applySavedViewAndSidebarMode() {
	if m.cfg == nil {
		return
	}
	if p := m.activeRepoPath(); p != "" && m.cfg.RepoViews != nil {
		if code := strings.TrimSpace(m.cfg.RepoViews[filepath.Clean(p)]); code != "" {
			v, mode, nav := viewAndModeFromCode(code)
			m.activeView = v
			m.sidebar.Mode = mode
			m.sidebar.NavCursor = nav
			return
		}
	}
	if strings.EqualFold(strings.TrimSpace(m.cfg.LastSidebarMode), "files") {
		m.sidebar.Mode = sidebarModeFiles
		m.activeView = ViewFiles
		return
	}
	m.sidebar.Mode = sidebarModeGit
	switch strings.ToLower(strings.TrimSpace(m.cfg.LastActiveView)) {
	case "changes":
		m.activeView = ViewLocalChanges
		m.sidebar.NavCursor = 1
	case "prs":
		m.activeView = ViewPullRequests
		m.sidebar.NavCursor = 2
	case "issues":
		m.activeView = ViewIssues
		m.sidebar.NavCursor = 3
	case "files":
		m.sidebar.Mode = sidebarModeFiles
		m.activeView = ViewFiles
	default:
		m.activeView = ViewCommits
		m.sidebar.NavCursor = 0
	}
}

func (m *App) setSidebarMode(mode sidebarMode) tea.Cmd {
	m.sidebar.Mode = mode
	if mode == sidebarModeFiles {
		m.sidebarVisible = true
		m.activeView = ViewFiles
		m.focus = FocusSidebar
		m.changesView.SubFocus = changesFocusFiles
		m.changesView.Subject.Blur()
		m.changesView.Body.Blur()
		m.persistActiveViewState(true)
		m.invalidateFileExplorer()
		m.rebuildFileExplorer()
		if e := m.selectedFileEntry(); e != nil && !e.IsDir {
			return m.loadFilePreviewCmd(*e)
		}
		m.detail.DiffTitle = ""
		m.detail.RawDiff = ""
		m.detail.DiffVP.SetContent("")
		return nil
	}
	if m.activeView == ViewFiles {
		m.activeView = ViewCommits
		m.sidebar.NavCursor = 0
		m.persistActiveViewState(true)
		if cm := m.selectedCommit(); cm != nil {
			return tea.Batch(m.loadCommitDetailCmd(cm.Hash), m.loadCommitCheckCmd(cm.Hash))
		}
		return nil
	}
	m.persistActiveViewState(true)
	return nil
}

func (m *App) scrollToCommitHash(hash, refName string) tea.Cmd {
	m.sidebar.Mode = sidebarModeGit
	m.sidebar.NavCursor = 0
	m.activeView = ViewCommits
	m.persistActiveViewState(true)
	if len(m.commits) == 0 {
		return nil
	}
	hash = strings.TrimSpace(hash)
	refName = strings.TrimSpace(refName)
	found := -1
	for i, cm := range m.commits {
		if hash != "" && (cm.Hash == hash || strings.HasPrefix(cm.Hash, hash) || (len(cm.Hash) > 0 && strings.HasPrefix(hash, cm.Hash))) {
			found = i
			break
		}
		if refName != "" {
			for _, r := range cm.Refs {
				if r.Name == refName {
					found = i
					break
				}
			}
			if found >= 0 {
				break
			}
		}
	}
	if found < 0 {
		return nil
	}

	m.commitsView.Cursor = found
	m.rebuildCommitVisualRows()
	_, _, middleH, topH, _ := m.layout()
	paneH := middleH
	if !m.detailHidden && m.isHorizontalLayout() {
		paneH = topH
	}
	vis := m.visibleCommitsCount(paneH)
	vIdx := 0
	if found >= 0 && found < len(m.commitsView.commitToVisual) {
		vIdx = m.commitsView.commitToVisual[found]
	}
	maxOff := max(0, len(m.commitsView.VisualRows)-vis)
	m.commitsView.Offset = clamp(vIdx-vis/2, 0, maxOff)

	return m.selectCommitCmd(found)
}

func (m *App) activateSidebarItemValue(item sidebarItem, fromClick, isDoubleClick bool) tea.Cmd {
	switch item.Kind {
	case sbLocalChanges:
		m.sidebar.Mode = sidebarModeGit
		m.activeView = ViewLocalChanges
		m.sidebar.NavCursor = 1
		m.focus = FocusMain
		m.aiChat.Input.Blur()
		m.changesView.SubFocus = changesFocusFiles
		m.persistActiveViewState(true)
		m.rebuildChangeRows()
		if row := m.selectedChangeRow(); row != nil {
			return m.loadWorkingDiffCmd(row.File.Path, row.Staged)
		}
		m.detail.DiffTitle = ""
		m.detail.RawDiff = ""
		m.detail.DiffVP.SetContent("")
	case sbAllCommits:
		m.sidebar.Mode = sidebarModeGit
		m.activeView = ViewCommits
		m.sidebar.NavCursor = 0
		m.focus = FocusMain
		m.changesView.SubFocus = changesFocusFiles
		m.changesView.Subject.Blur()
		m.changesView.Body.Blur()
		m.persistActiveViewState(true)
		if cm := m.selectedCommit(); cm != nil {
			return tea.Batch(m.loadCommitDetailCmd(cm.Hash), m.resetMarqueeCmd())
		}
	case sbPullRequests:
		m.sidebar.Mode = sidebarModeGit
		m.activeView = ViewPullRequests
		m.sidebar.NavCursor = 2
		m.focus = FocusMain
		m.changesView.SubFocus = changesFocusFiles
		m.changesView.Subject.Blur()
		m.changesView.Body.Blur()
		m.persistActiveViewState(true)
		return tea.Batch(m.loadPRsCmd(), m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
	case sbIssues:
		m.sidebar.Mode = sidebarModeGit
		m.activeView = ViewIssues
		m.sidebar.NavCursor = 3
		m.focus = FocusMain
		m.changesView.SubFocus = changesFocusFiles
		m.changesView.Subject.Blur()
		m.changesView.Body.Blur()
		m.persistActiveViewState(true)
		return tea.Batch(m.loadIssuesCmd(), m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
	case sbBranchFolder:
		m.toggleBranchFolderCollapsed(item.FolderKey)
		m.invalidateSidebarItems()
		m.rebuildSidebarItems()
		m.sidebar.TopSnap = true
		return nil
	case sbBranch, sbRemote:
		if item.Value == "" {
			return nil
		}
		if fromClick && !isDoubleClick {
			return nil
		}
		if item.IsCurrent {
			if m.activeView == ViewCommits {
				return m.scrollToCommitHash(item.Hash, item.Value)
			}
			return nil
		}
		if m.gitClient != nil {
			m.openCheckoutConfirm(item.Value)
		}
	case sbTag:
		if fromClick && !isDoubleClick {
			return nil
		}
		return m.scrollToCommitHash(item.Hash, item.Value)
	case sbStash:
		if fromClick && !isDoubleClick {
			return nil
		}
		if m.gitClient != nil {
			ref := fmt.Sprintf("stash@{%d}", item.StashIdx)
			m.openConfirm(
				m.tr.ConfirmStashPopTitle,
				fmt.Sprintf(m.tr.ConfirmStashPopMsg, ref, item.Value),
				false,
				"stash_pop",
				item.Value,
				"",
				false,
				item.StashIdx,
			)
		}
	}
	return nil
}

func (m *App) openCheckoutConfirm(ref string) {
	msg := fmt.Sprintf(m.tr.ConfirmCheckoutMsg, ref)
	dirty := len(m.statusFiles) > 0
	if dirty {
		msg += "\n\n" + fmt.Sprintf(m.tr.ConfirmDirtyWarning, len(m.statusFiles))
	}
	m.openConfirm(
		m.tr.ConfirmCheckoutTitle,
		msg,
		dirty,
		"checkout",
		ref,
		"",
		false,
		0,
	)
}

func (m *App) openCommitCheckoutConfirm(cm git.Commit) {
	for _, r := range cm.Refs {
		if r.Type == "branch" && !r.IsHead && r.Name != "" {
			m.openCheckoutConfirm(r.Name)
			return
		}
	}
	if cm.Hash == "" {
		return
	}
	short := cm.ShortHash
	if short == "" {
		if len(cm.Hash) > 8 {
			short = cm.Hash[:8]
		} else {
			short = cm.Hash
		}
	}
	detachedNote := "This will enter detached HEAD state (not on any branch)."
	if m.lang == "ko" {
		detachedNote = "브랜치가 아닌 분리된 HEAD(detached HEAD) 상태로 전환됩니다."
	}
	msg := fmt.Sprintf(m.tr.ConfirmCheckoutMsg, short) + "\n\n" + detachedNote
	dirty := len(m.statusFiles) > 0
	if dirty {
		msg += "\n\n" + fmt.Sprintf(m.tr.ConfirmDirtyWarning, len(m.statusFiles))
	}
	m.openConfirm(
		m.tr.ConfirmCheckoutTitle,
		msg,
		dirty,
		"checkout",
		cm.Hash,
		"",
		false,
		0,
	)
}

func (m *App) handleCommitRowClick(cIdx, screenX, mouseY int) tea.Cmd {
	if cIdx < 0 || cIdx >= len(m.commits) {
		return nil
	}
	if m.aiPanelOpen {
		m.aiPanelOpen = false
	}
	now := time.Now()
	isDouble := cIdx == m.commitsView.LastClickIdx && now.Sub(m.commitsView.LastClickTime) <= 450*time.Millisecond
	var cmd tea.Cmd
	if m.commitsView.Cursor != cIdx {
		cmd = m.selectCommitCmd(cIdx)
	}
	if isDouble {
		wasOpen := !m.detailHidden && !m.commitsView.LastClickFromHidden
		m.commitsView.LastClickIdx = -1
		m.commitsView.LastClickTime = time.Time{}
		m.commitsView.LastClickFromHidden = false
		m.setDetailHidden(true)
		qpCmd := m.openQuickPreviewCommit(m.commits[cIdx].Hash)
		m.modal.RestoreDetailOnClose = wasOpen
		if cmd != nil && qpCmd != nil {
			return tea.Batch(cmd, qpCmd)
		}
		if qpCmd != nil {
			return qpCmd
		}
		return cmd
	}
	wasHidden := m.detailHidden
	if wasHidden {
		m.setDetailHidden(false)
	}
	m.commitsView.LastClickIdx = cIdx
	m.commitsView.LastClickTime = now
	m.commitsView.LastClickX = screenX
	m.commitsView.LastClickY = mouseY
	m.commitsView.LastClickFromHidden = wasHidden
	if cmd != nil {
		return cmd
	}
	return m.selectCommitCmd(cIdx)
}

func (m *App) deleteSidebarItemValue(item sidebarItem, force bool) tea.Cmd {
	switch item.Kind {
	case sbBranch:
		if m.gitClient == nil || item.Value == "" {
			return nil
		}
		if item.IsCurrent {
			m.statusErr = m.tr.ErrDeleteCurrentBranch
			return nil
		}
		msgFmt := m.tr.ConfirmDeleteBranchMsg
		if force {
			msgFmt = m.tr.ConfirmForceDeleteBranchMsg
		}
		m.openConfirm(
			m.tr.ConfirmDeleteBranchTitle,
			fmt.Sprintf(msgFmt, item.Value),
			true,
			"delete_branch",
			item.Value,
			"",
			force,
			0,
		)
	case sbStash:
		if m.gitClient == nil {
			return nil
		}
		ref := fmt.Sprintf("stash@{%d}", item.StashIdx)
		m.openConfirm(
			m.tr.ConfirmStashDropTitle,
			fmt.Sprintf(m.tr.ConfirmStashDropMsg, ref, item.Value),
			true,
			"stash_drop",
			item.Value,
			"",
			false,
			item.StashIdx,
		)
	}
	return nil
}

func (m *App) handleMainKey(key string) (tea.Model, tea.Cmd) {
	switch m.activeView {
	case ViewCommits:
		if len(m.commits) == 0 {
			return m, nil
		}
		prev := m.commitsView.Cursor
		switch key {
		case "up", "k":
			m.commitsView.Cursor = clamp(m.commitsView.Cursor-1, 0, len(m.commits)-1)
			m.commitsView.SnapToCursor = true
		case "down", "j":
			m.commitsView.Cursor = clamp(m.commitsView.Cursor+1, 0, len(m.commits)-1)
			m.commitsView.SnapToCursor = true
		case "pgup", "ctrl+u":
			m.commitsView.Cursor = clamp(m.commitsView.Cursor-8, 0, len(m.commits)-1)
			m.commitsView.SnapToCursor = true
		case "pgdown", "ctrl+d":
			m.commitsView.Cursor = clamp(m.commitsView.Cursor+8, 0, len(m.commits)-1)
			m.commitsView.SnapToCursor = true
		case "home", "g":
			m.commitsView.Cursor = 0
			m.commitsView.SnapToCursor = true
		case "end", "G":
			m.commitsView.Cursor = len(m.commits) - 1
			m.commitsView.SnapToCursor = true
		case "enter":
			if m.isDetailPaneVisible() {
				m.focus = FocusDetail
			}
			return m, nil
		}
		if m.commitsView.Cursor != prev {
			return m, m.selectCommitCmd(m.commitsView.Cursor)
		}

	case ViewFiles:
		switch key {
		case "up", "k":
			m.detail.DiffVP.LineUp(1)
		case "down", "j":
			m.detail.DiffVP.LineDown(1)
		case "pgup", "ctrl+u":
			m.detail.DiffVP.HalfViewUp()
		case "pgdown", "ctrl+d":
			m.detail.DiffVP.HalfViewDown()
		case "home", "g":
			m.detail.DiffVP.GotoTop()
		case "end", "G":
			m.detail.DiffVP.GotoBottom()
		}
		return m, nil

	case ViewLocalChanges:
		m.rebuildChangeRows()
		prev := m.changesView.Cursor
		switch key {
		case "left", "h":
			if entry := m.selectedChangeEntry(); entry != nil && entry.IsDir && m.changesView.Expanded[entry.FullPath] {
				m.changesView.Expanded[entry.FullPath] = false
				m.invalidateChangeRows()
				m.rebuildChangeRows()
				return m, nil
			}
			if m.changesView.ActiveTab != 0 {
				m.changesView.ActiveTab = 0
				m.changesView.Cursor = 0
				m.changesView.Offset = 0
				m.rebuildChangeRows()
				if row := m.selectedChangeRow(); row != nil {
					return m, m.loadWorkingDiffCmd(row.File.Path, row.Staged)
				}
				m.detail.DiffTitle = ""
				m.detail.RawDiff = ""
				m.detail.DiffVP.SetContent("")
			}
			return m, nil
		case "right", "l":
			if entry := m.selectedChangeEntry(); entry != nil && entry.IsDir && !m.changesView.Expanded[entry.FullPath] {
				if m.changesView.Expanded == nil {
					m.changesView.Expanded = make(map[string]bool)
				}
				m.changesView.Expanded[entry.FullPath] = true
				m.invalidateChangeRows()
				m.rebuildChangeRows()
				return m, nil
			}
			if m.changesView.ActiveTab != 1 {
				m.changesView.ActiveTab = 1
				m.changesView.Cursor = 0
				m.changesView.Offset = 0
				m.rebuildChangeRows()
				if row := m.selectedChangeRow(); row != nil {
					return m, m.loadWorkingDiffCmd(row.File.Path, row.Staged)
				}
				m.detail.DiffTitle = ""
				m.detail.RawDiff = ""
				m.detail.DiffVP.SetContent("")
			}
			return m, nil
		case "up", "k":
			m.changesView.Cursor = clamp(m.changesView.Cursor-1, 0, max(0, len(m.changesView.Rows)-1))
			m.changesView.SnapToCursor = true
			m.clearChangeSelection()
			m.changesView.SelectionAnchor = m.changesView.Cursor
		case "down", "j":
			m.changesView.Cursor = clamp(m.changesView.Cursor+1, 0, max(0, len(m.changesView.Rows)-1))
			m.changesView.SnapToCursor = true
			m.clearChangeSelection()
			m.changesView.SelectionAnchor = m.changesView.Cursor
		case "shift+up":
			if len(m.changesView.Rows) > 0 {
				anchor := m.changesView.SelectionAnchor
				if anchor < 0 || anchor >= len(m.changesView.Rows) {
					anchor = clamp(prev, 0, len(m.changesView.Rows)-1)
				}
				next := clamp(prev-1, 0, len(m.changesView.Rows)-1)
				m.selectChangeRange(anchor, next)
				m.changesView.SnapToCursor = true
			}
		case "shift+down":
			if len(m.changesView.Rows) > 0 {
				anchor := m.changesView.SelectionAnchor
				if anchor < 0 || anchor >= len(m.changesView.Rows) {
					anchor = clamp(prev, 0, len(m.changesView.Rows)-1)
				}
				next := clamp(prev+1, 0, len(m.changesView.Rows)-1)
				m.selectChangeRange(anchor, next)
				m.changesView.SnapToCursor = true
			}
		case "esc":
			if len(m.changesView.Selected) > 0 {
				m.clearChangeSelection()
				return m, nil
			}
		case "enter":
			if entry := m.selectedChangeEntry(); entry != nil {
				if entry.IsDir {
					m.clearChangeSelection()
					if m.changesView.Expanded == nil {
						m.changesView.Expanded = make(map[string]bool)
					}
					m.changesView.Expanded[entry.FullPath] = !m.changesView.Expanded[entry.FullPath]
					m.invalidateChangeRows()
					m.rebuildChangeRows()
					return m, nil
				}
				return m, m.openWorkingSideBySideCmd(entry.File.Path, entry.Staged)
			}
			return m, nil
		case "c", "i":
			m.focus = FocusDetail
			m.changesView.SubFocus = changesFocusSubject
			return m, m.changesView.Subject.Focus()
		case "ctrl+s":
			return m, m.submitCommit()
		case "alt+a":
			m.toggleAmendMode()
			return m, nil
		case "alt+g":
			return m, m.triggerAIGenerateCommit()
		case " ":
			if m.gitClient != nil {
				if len(m.changesView.Selected) > 0 {
					files, staged := m.selectedChangeTargets()
					m.clearChangeSelection()
					if len(files) > 0 {
						return m, m.stageFolderFilesCmd(pathsFromChangeFiles(files), staged)
					}
					return m, nil
				}
				if entry := m.selectedChangeEntry(); entry != nil {
					if entry.IsDir {
						paths := m.filesInChangeFolder(entry.FullPath, entry.Staged)
						return m, m.stageFolderFilesCmd(paths, entry.Staged)
					}
					if entry.Staged {
						return m, m.unstageFileCmd(entry.File.Path)
					}
					return m, m.stageFileCmd(entry.File.Path)
				}
			}
		case "a":
			if m.gitClient != nil {
				m.clearChangeSelection()
				return m, m.stageAllCmd()
			}
		case "u":
			if m.gitClient != nil {
				m.clearChangeSelection()
				return m, m.unstageAllCmd()
			}
		case "d":
			if m.gitClient != nil {
				if len(m.changesView.Selected) > 0 {
					files, staged := m.selectedChangeTargets()
					if !staged && len(files) > 0 {
						if len(files) == 1 {
							m.openConfirm(
								m.tr.ConfirmDiscardTitle,
								fmt.Sprintf(m.tr.ConfirmDiscardMsg, files[0].Path),
								true,
								"discard_file",
								files[0].Path,
								"",
								files[0].Untracked,
								0,
							)
							return m, nil
						}
						m.openConfirm(
							m.tr.ConfirmDiscardTitle,
							fmt.Sprintf(m.tr.ConfirmDiscardMsg, m.discardFilesSummary(files, "")),
							true,
							"discard_files",
							"",
							"",
							false,
							0,
						)
						m.modal.Confirm.DiscardFiles = append([]git.FileChange(nil), files...)
						return m, nil
					}
				} else if entry := m.selectedChangeEntry(); entry != nil && !entry.Staged {
					if entry.IsDir {
						files := m.changeFilesInFolder(entry.FullPath, false)
						if len(files) > 0 {
							m.openConfirm(
								m.tr.ConfirmDiscardTitle,
								fmt.Sprintf(m.tr.ConfirmDiscardMsg, m.discardFilesSummary(files, entry.FullPath)),
								true,
								"discard_files",
								entry.FullPath,
								"",
								false,
								0,
							)
							m.modal.Confirm.DiscardFiles = append([]git.FileChange(nil), files...)
							return m, nil
						}
					} else {
						m.openConfirm(
							m.tr.ConfirmDiscardTitle,
							fmt.Sprintf(m.tr.ConfirmDiscardMsg, entry.File.Path),
							true,
							"discard_file",
							entry.File.Path,
							"",
							entry.File.Untracked,
							0,
						)
						return m, nil
					}
				}
			}
		}
		if m.changesView.Cursor != prev {
			if row := m.selectedChangeRow(); row != nil {
				return m, m.loadWorkingDiffCmd(row.File.Path, row.Staged)
			}
		}

	case ViewPullRequests:
		prev := m.prsView.Cursor
		items := m.filteredPRs()
		switch key {
		case "up", "k":
			m.prsView.Cursor = clamp(m.prsView.Cursor-1, 0, max(0, len(items)-1))
			m.prsView.SnapToCursor = true
		case "down", "j":
			m.prsView.Cursor = clamp(m.prsView.Cursor+1, 0, max(0, len(items)-1))
			m.prsView.SnapToCursor = true
		case "n":
			return m, m.openCreatePRModal()
		case "c":
			return m, m.openCommentModal()
		case "E":
			return m, m.openEditGHItemModal()
		case "o", "enter":
			if pr := m.selectedPR(); pr != nil && pr.HTMLURL != "" {
				_ = github.OpenBrowser(pr.HTMLURL)
			}
		}
		if m.prsView.Cursor != prev {
			m.closeInlineGHComment(true)
			m.detail.CommitVP.GotoTop()
			return m, tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
		}

	case ViewIssues:
		prev := m.issuesView.Cursor
		items := m.filteredIssues()
		switch key {
		case "up", "k":
			m.issuesView.Cursor = clamp(m.issuesView.Cursor-1, 0, max(0, len(items)-1))
			m.issuesView.SnapToCursor = true
		case "down", "j":
			m.issuesView.Cursor = clamp(m.issuesView.Cursor+1, 0, max(0, len(items)-1))
			m.issuesView.SnapToCursor = true
		case "n":
			return m, m.openCreateIssueModal()
		case "c":
			return m, m.openCommentModal()
		case "E":
			return m, m.openEditGHItemModal()
		case "o", "enter":
			if iss := m.selectedIssue(); iss != nil && iss.HTMLURL != "" {
				_ = github.OpenBrowser(iss.HTMLURL)
			}
		}
		if m.issuesView.Cursor != prev {
			m.closeInlineGHComment(true)
			m.detail.CommitVP.GotoTop()
			return m, tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
		}
	}
	return m, nil
}

func (m *App) handleDetailKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.activeView == ViewLocalChanges {
		switch msg.String() {
		case "c", "i":
			m.changesView.SubFocus = changesFocusSubject
			return m, m.changesView.Subject.Focus()
		case "ctrl+s":
			return m, m.submitCommit()
		case "alt+a":
			m.toggleAmendMode()
			return m, nil
		case "alt+g":
			return m, m.triggerAIGenerateCommit()
		case "S":
			return m, m.runToolbarAction("stash")
		}
		return m, nil
	}
	if m.activeView == ViewFiles {
		var cmd tea.Cmd
		m.detail.DiffVP, cmd = m.detail.DiffVP.Update(msg)
		return m, cmd
	}
	if m.activeView == ViewIssues || m.activeView == ViewPullRequests {
		switch msg.String() {
		case "c":
			return m, m.openCommentModal()
		case "E":
			return m, m.openEditGHItemModal()
		}
		var cmd tea.Cmd
		m.detail.CommitVP, cmd = m.detail.CommitVP.Update(msg)
		return m, cmd
	}
	key := msg.String()
	switch m.detail.ActiveTab {
	case DetailTabCommit:
		switch key {
		case "enter":
			if len(m.commitFiles) > 0 {
				m.detail.ActiveTab = DetailTabChangedFiles
			}
		default:
			var cmd tea.Cmd
			m.detail.CommitVP, cmd = m.detail.CommitVP.Update(msg)
			return m, cmd
		}
	case DetailTabChangedFiles:
		if len(m.detail.ChangedFlat) > 0 {
			switch key {
			case "up", "k":
				m.detail.ChangedCursor = clamp(m.detail.ChangedCursor-1, 0, len(m.detail.ChangedFlat)-1)
				m.detail.ChangedSnap = true
				return m, nil
			case "down", "j":
				m.detail.ChangedCursor = clamp(m.detail.ChangedCursor+1, 0, len(m.detail.ChangedFlat)-1)
				m.detail.ChangedSnap = true
				return m, nil
			case "pgup", "ctrl+u":
				m.detail.ChangedCursor = clamp(m.detail.ChangedCursor-10, 0, len(m.detail.ChangedFlat)-1)
				m.detail.ChangedSnap = true
				return m, nil
			case "pgdown", "ctrl+d":
				m.detail.ChangedCursor = clamp(m.detail.ChangedCursor+10, 0, len(m.detail.ChangedFlat)-1)
				m.detail.ChangedSnap = true
				return m, nil
			case "right", "l":
				if it := m.detail.selectedChangedItem(); it != nil && it.IsDir {
					m.detail.ChangedExpanded[it.FullPath] = true
					m.detail.rebuildChangedFlat()
				}
				return m, nil
			case "left", "h":
				if it := m.detail.selectedChangedItem(); it != nil && it.IsDir {
					m.detail.ChangedExpanded[it.FullPath] = false
					m.detail.rebuildChangedFlat()
				}
				return m, nil
			case "enter", " ":
				if it := m.detail.selectedChangedItem(); it != nil {
					if it.IsDir {
						m.detail.ChangedExpanded[it.FullPath] = !m.detail.ChangedExpanded[it.FullPath]
						m.detail.rebuildChangedFlat()
						return m, nil
					}
					if cm := m.selectedCommit(); cm != nil {
						return m, m.openCommitFileSideBySideCmd(cm.Hash, it.FullPath)
					}
				}
				return m, nil
			}
		}
		return m, nil
	case DetailTabFileTree:
		if len(m.detail.TreeFlat) == 0 {
			return m, nil
		}
		switch key {
		case "up", "k":
			m.detail.TreeCursor = clamp(m.detail.TreeCursor-1, 0, len(m.detail.TreeFlat)-1)
			m.detail.TreeSnap = true
		case "down", "j":
			m.detail.TreeCursor = clamp(m.detail.TreeCursor+1, 0, len(m.detail.TreeFlat)-1)
			m.detail.TreeSnap = true
		case "right", "l":
			if it := m.detail.selectedTreeItem(); it != nil && it.IsDir {
				m.detail.TreeExpanded[it.FullPath] = true
				m.detail.rebuildFlatTree()
			}
		case "left", "h":
			if it := m.detail.selectedTreeItem(); it != nil && it.IsDir {
				m.detail.TreeExpanded[it.FullPath] = false
				m.detail.rebuildFlatTree()
			}
		case "enter", " ":
			if it := m.detail.selectedTreeItem(); it != nil {
				if it.IsDir {
					m.detail.TreeExpanded[it.FullPath] = !m.detail.TreeExpanded[it.FullPath]
					m.detail.rebuildFlatTree()
					return m, nil
				}
				if cm := m.selectedCommit(); cm != nil {
					return m, m.openCommitTreeFilePreviewCmd(cm.Hash, it.FullPath)
				}
			}
		}
	case DetailTabCI:
		cm := m.selectedCommit()
		if cm == nil {
			return m, nil
		}
		runs := m.commitCheckRuns[cm.Hash]
		if len(runs) == 0 {
			return m, nil
		}
		switch key {
		case "up", "k":
			m.detail.CICursor = clamp(m.detail.CICursor-1, 0, len(runs)-1)
			m.detail.CISnap = true
		case "down", "j":
			m.detail.CICursor = clamp(m.detail.CICursor+1, 0, len(runs)-1)
			m.detail.CISnap = true
		case "pgup", "ctrl+u":
			m.detail.CICursor = clamp(m.detail.CICursor-6, 0, len(runs)-1)
			m.detail.CISnap = true
		case "pgdown", "ctrl+d":
			m.detail.CICursor = clamp(m.detail.CICursor+6, 0, len(runs)-1)
			m.detail.CISnap = true
		case "g", "home":
			m.detail.CICursor = 0
			m.detail.CISnap = true
		case "G", "end":
			m.detail.CICursor = len(runs) - 1
			m.detail.CISnap = true
		case "enter", "o":
			run := runs[clamp(m.detail.CICursor, 0, len(runs)-1)]
			if run.HTMLURL != "" {
				if err := github.OpenBrowser(run.HTMLURL); err != nil {
					m.statusErr = err.Error()
				} else {
					m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, run.HTMLURL)
				}
			}
		}
	}
	return m, nil
}

// --- Modal keyboard handling ---

func (m *App) handleModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.modalActionBusy() {
		return m, nil
	}

	if key == "esc" {
		if m.modal.Kind == ModalSettings && m.settingsAutoFetchOpen {
			m.settingsAutoFetchOpen = false
			m.moveSettingsCursorTo(settingsRowAutoFetch)
			return m, nil
		}
		return m, m.dismissModalBackOrClose()
	}

	switch m.modal.Kind {
	case ModalMergeConflict:
		viewH := max(1, m.modal.ConflictViewH)
		maxOff := max(0, m.modal.ConflictTotal-viewH)
		switch key {
		case "tab", "shift+tab":
			m.modal.ConflictFocus = 1 - m.modal.ConflictFocus
		case "[", "shift+up", "alt+up", "ctrl+up":
			m.stepConflictFile(-1)
		case "]", "shift+down", "alt+down", "ctrl+down":
			m.stepConflictFile(1)
		case "left", "h":
			m.modal.ConflictFocus = 0
		case "right", "l":
			m.modal.ConflictFocus = 1
		case "up", "k":
			if m.modal.ConflictFocus == 0 {
				m.stepConflictFile(-1)
			} else {
				m.modal.ConflictScroll = clamp(m.modal.ConflictScroll-1, 0, maxOff)
			}
		case "down", "j":
			if m.modal.ConflictFocus == 0 {
				m.stepConflictFile(1)
			} else {
				m.modal.ConflictScroll = clamp(m.modal.ConflictScroll+1, 0, maxOff)
			}
		case "pgup", "ctrl+u":
			if m.modal.ConflictFocus == 0 {
				treeH := m.modal.ConflictTreeH
				if treeH <= 0 {
					treeH = viewH
				}
				m.stepConflictFile(-max(1, treeH/2))
			} else {
				m.modal.ConflictScroll = clamp(m.modal.ConflictScroll-max(1, viewH/2), 0, maxOff)
			}
		case "pgdown", "ctrl+d":
			if m.modal.ConflictFocus == 0 {
				treeH := m.modal.ConflictTreeH
				if treeH <= 0 {
					treeH = viewH
				}
				m.stepConflictFile(max(1, treeH/2))
			} else {
				m.modal.ConflictScroll = clamp(m.modal.ConflictScroll+max(1, viewH/2), 0, maxOff)
			}
		case "g", "home":
			if m.modal.ConflictFocus == 0 {
				m.selectConflictFile(0)
			} else {
				m.modal.ConflictScroll = 0
			}
		case "G", "end":
			if m.modal.ConflictFocus == 0 {
				m.selectConflictFile(max(0, len(m.modal.Conflicts)-1))
			} else {
				m.modal.ConflictScroll = maxOff
			}
		case "1":
			return m, m.resolveConflictCmd(git.ResolveConflictOurs)
		case "2":
			return m, m.resolveConflictCmd(git.ResolveConflictTheirs)
		case "3":
			return m, m.resolveConflictCmd(git.ResolveConflictBoth)
		case "o":
			return m, m.openConflictFileCmd()
		case "s":
			return m, m.stageConflictCmd()
		case "c":
			return m, m.completeMergeCmd()
		case "a":
			m.openAbortMergeConfirm()
		case "r":
			return m, m.refreshConflictCmd()
		case "w":
			return m, m.toggleWordWrap()
		case "q":
			m.closeModal()
		}
		return m, nil
	case ModalSettings:
		maxRow := max(0, len(m.settingsRowIDs())-1)
		switch key {
		case "up", "k":
			m.modal.SettingsCursor = clamp(m.modal.SettingsCursor-1, 0, maxRow)
		case "down", "j":
			m.modal.SettingsCursor = clamp(m.modal.SettingsCursor+1, 0, maxRow)
		case "enter", " ":
			return m, m.activateSettingsRow(m.modal.SettingsCursor)
		}
		return m, nil

	case ModalAgentPicker:
		agents := m.modal.Agents
		if len(agents) == 0 {
			agents = ai.AvailableAgents()
			m.modal.Agents = agents
		}
		switch key {
		case "tab", "shift+tab":
			m.modal.AgentSectionFocus = 1 - m.modal.AgentSectionFocus
			return m, nil
		case "left", "h":
			m.modal.AgentSectionFocus = 0
			return m, nil
		case "right", "l":
			selectedID := ""
			if len(agents) > 0 {
				selectedID = agents[clamp(m.modal.AgentCursor, 0, len(agents)-1)].ID
			}
			if !strings.EqualFold(selectedID, ai.AgentOff) {
				m.modal.AgentSectionFocus = 1
			}
			return m, nil
		case "up", "k":
			if m.modal.AgentSectionFocus == 1 {
				if !m.modal.ModelsLoading && len(m.modal.Models) > 0 {
					m.modal.ModelCursor = clamp(m.modal.ModelCursor-1, 0, len(m.modal.Models)-1)
					m.modal.ModelSnap = true
				}
				return m, nil
			}
			prev := m.modal.AgentCursor
			m.modal.AgentCursor = clamp(m.modal.AgentCursor-1, 0, max(0, len(agents)-1))
			if m.modal.AgentCursor != prev {
				return m, m.loadAgentPickerModelsCmd()
			}
		case "down", "j":
			if m.modal.AgentSectionFocus == 1 {
				if !m.modal.ModelsLoading && len(m.modal.Models) > 0 {
					m.modal.ModelCursor = clamp(m.modal.ModelCursor+1, 0, len(m.modal.Models)-1)
					m.modal.ModelSnap = true
				}
				return m, nil
			}
			prev := m.modal.AgentCursor
			m.modal.AgentCursor = clamp(m.modal.AgentCursor+1, 0, max(0, len(agents)-1))
			if m.modal.AgentCursor != prev {
				return m, m.loadAgentPickerModelsCmd()
			}
		case "pgup", "ctrl+u":
			if m.modal.AgentSectionFocus == 1 && !m.modal.ModelsLoading && len(m.modal.Models) > 0 {
				m.modal.ModelCursor = clamp(m.modal.ModelCursor-6, 0, len(m.modal.Models)-1)
				m.modal.ModelSnap = true
			}
		case "pgdown", "ctrl+d":
			if m.modal.AgentSectionFocus == 1 && !m.modal.ModelsLoading && len(m.modal.Models) > 0 {
				m.modal.ModelCursor = clamp(m.modal.ModelCursor+6, 0, len(m.modal.Models)-1)
				m.modal.ModelSnap = true
			}
		case "enter":
			return m, m.applyAgentAndModelPicker()
		}
		return m, nil

	case ModalModelPicker:
		if m.modal.ModelsLoading {
			return m, nil
		}
		models := m.modal.Models
		if len(models) == 0 {
			models = []string{ai.ModelDefault}
		}
		switch key {
		case "up", "k":
			m.modal.ModelCursor = clamp(m.modal.ModelCursor-1, 0, len(models)-1)
			m.modal.ModelSnap = true
		case "down", "j":
			m.modal.ModelCursor = clamp(m.modal.ModelCursor+1, 0, len(models)-1)
			m.modal.ModelSnap = true
		case "pgup", "ctrl+u":
			m.modal.ModelCursor = clamp(m.modal.ModelCursor-6, 0, len(models)-1)
			m.modal.ModelSnap = true
		case "pgdown", "ctrl+d":
			m.modal.ModelCursor = clamp(m.modal.ModelCursor+6, 0, len(models)-1)
			m.modal.ModelSnap = true
		case "g", "home":
			m.modal.ModelCursor = 0
			m.modal.ModelSnap = true
		case "G", "end":
			m.modal.ModelCursor = len(models) - 1
			m.modal.ModelSnap = true
		case "enter":
			chosen := models[clamp(m.modal.ModelCursor, 0, len(models)-1)]
			return m, m.applyModelPicker(chosen)
		}
		return m, nil

	case ModalLangPicker:
		langs := SupportedLanguages()
		switch key {
		case "up", "k":
			m.modal.LangCursor = clamp(m.modal.LangCursor-1, 0, len(langs)-1)
			m.modal.LangSnap = true
		case "down", "j":
			m.modal.LangCursor = clamp(m.modal.LangCursor+1, 0, len(langs)-1)
			m.modal.LangSnap = true
		case "pgup", "ctrl+u":
			m.modal.LangCursor = clamp(m.modal.LangCursor-6, 0, len(langs)-1)
			m.modal.LangSnap = true
		case "pgdown", "ctrl+d":
			m.modal.LangCursor = clamp(m.modal.LangCursor+6, 0, len(langs)-1)
			m.modal.LangSnap = true
		case "g", "home":
			m.modal.LangCursor = 0
			m.modal.LangSnap = true
		case "G", "end":
			m.modal.LangCursor = len(langs) - 1
			m.modal.LangSnap = true
		case "enter":
			chosen := langs[clamp(m.modal.LangCursor, 0, len(langs)-1)]
			return m, m.applyLangPicker(chosen)
		}
		return m, nil

	case ModalThemePicker:
		if len(m.themes) == 0 {
			return m, m.dismissModalBackOrClose()
		}
		switch key {
		case "up", "k":
			m.modal.ThemeCursor = clamp(m.modal.ThemeCursor-1, 0, len(m.themes)-1)
			m.modal.ThemeSnap = true
			return m, m.previewThemeAt(m.modal.ThemeCursor)
		case "down", "j":
			m.modal.ThemeCursor = clamp(m.modal.ThemeCursor+1, 0, len(m.themes)-1)
			m.modal.ThemeSnap = true
			return m, m.previewThemeAt(m.modal.ThemeCursor)
		case "B", "b":
			m.ToggleTransparent(true)
		case "enter":
			return m, m.applyThemePicker()
		}
		return m, nil

	case ModalHelp:
		if key == "?" || key == "enter" || key == "q" {
			m.closeModal()
		}
		return m, nil

	case ModalLicenses:
		viewH := max(1, m.modal.LicensesViewH)
		maxOff := max(0, m.modal.LicensesTotal-viewH)
		switch key {
		case "up", "k":
			m.modal.LicensesOffset = clamp(m.modal.LicensesOffset-1, 0, maxOff)
		case "down", "j":
			m.modal.LicensesOffset = clamp(m.modal.LicensesOffset+1, 0, maxOff)
		case "pgup", "ctrl+u":
			m.modal.LicensesOffset = clamp(m.modal.LicensesOffset-max(1, viewH/2), 0, maxOff)
		case "pgdown", "ctrl+d":
			m.modal.LicensesOffset = clamp(m.modal.LicensesOffset+max(1, viewH/2), 0, maxOff)
		case "g", "home":
			m.modal.LicensesOffset = 0
		case "G", "end":
			m.modal.LicensesOffset = maxOff
		case "enter", "q":
			return m, m.dismissModalBackOrClose()
		}
		return m, nil

	case ModalGitError:
		viewH := max(1, m.modal.ErrorViewH)
		maxOff := max(0, m.modal.ErrorTotal-viewH)
		switch key {
		case "up", "k":
			m.modal.ErrorOffset = clamp(m.modal.ErrorOffset-1, 0, maxOff)
		case "down", "j":
			m.modal.ErrorOffset = clamp(m.modal.ErrorOffset+1, 0, maxOff)
		case "pgup", "ctrl+u":
			m.modal.ErrorOffset = clamp(m.modal.ErrorOffset-max(1, viewH/2), 0, maxOff)
		case "pgdown", "ctrl+d":
			m.modal.ErrorOffset = clamp(m.modal.ErrorOffset+max(1, viewH/2), 0, maxOff)
		case "g", "home":
			m.modal.ErrorOffset = 0
		case "G", "end":
			m.modal.ErrorOffset = maxOff
		case "left", "right", "tab", "shift+tab":
			if !m.isAIDisabled() {
				m.modal.ErrorFocusBtn = 1 - m.modal.ErrorFocusBtn
			}
		case "enter":
			if m.modal.ErrorFocusBtn == 0 && !m.isAIDisabled() {
				return m, m.fixGitErrorWithAssistant()
			}
			m.closeModal()
		case "q":
			m.closeModal()
		}
		return m, nil

	case ModalSideBySideDiff:
		s := &m.modal.SBSDiff
		bodyH := max(1, s.BodyH)
		maxOff := max(0, s.totalRows()-bodyH)
		switch key {
		case "up", "k":
			s.Offset = clamp(s.Offset-1, 0, maxOff)
		case "down", "j":
			s.Offset = clamp(s.Offset+1, 0, maxOff)
		case "pgup", "ctrl+u":
			s.Offset = clamp(s.Offset-max(1, bodyH/2), 0, maxOff)
		case "pgdown", "ctrl+d":
			s.Offset = clamp(s.Offset+max(1, bodyH/2), 0, maxOff)
		case "g":
			s.Offset = 0
		case "G":
			s.Offset = maxOff
		case "shift+up", "alt+up", "ctrl+up", "left", "[":
			return m, m.stepSideBySideFile(-1)
		case "shift+down", "alt+down", "ctrl+down", "right", "]":
			return m, m.stepSideBySideFile(1)
		case "s", " ":
			if s.Source == "working" {
				return m, m.toggleSideBySideStage()
			}
		case "w":
			return m, m.toggleWordWrap()
		case "q", "enter":
			m.closeModal()
		}
		return m, nil

	case ModalFilePreview:
		fp := &m.modal.FilePreview
		bodyH := max(1, fp.BodyH)
		maxOff := max(0, fp.TotalRows-bodyH)
		switch key {
		case "up", "k":
			fp.Offset = clamp(fp.Offset-1, 0, maxOff)
		case "down", "j":
			fp.Offset = clamp(fp.Offset+1, 0, maxOff)
		case "pgup", "ctrl+u":
			fp.Offset = clamp(fp.Offset-max(1, bodyH/2), 0, maxOff)
		case "pgdown", "ctrl+d":
			fp.Offset = clamp(fp.Offset+max(1, bodyH/2), 0, maxOff)
		case "g":
			fp.Offset = 0
		case "G":
			fp.Offset = maxOff
		case "w":
			return m, m.toggleWordWrap()
		case "q", "enter":
			m.closeModal()
		}
		return m, nil

	case ModalQuickPreview:
		qp := &m.modal.QuickPreview
		bodyH := max(1, qp.BodyH)
		maxOff := max(0, qp.TotalRows-bodyH)
		switch key {
		case "up", "k":
			qp.Offset = clamp(qp.Offset-1, 0, maxOff)
		case "down", "j":
			qp.Offset = clamp(qp.Offset+1, 0, maxOff)
		case "pgup", "ctrl+u":
			qp.Offset = clamp(qp.Offset-max(1, bodyH/2), 0, maxOff)
		case "pgdown", "ctrl+d":
			qp.Offset = clamp(qp.Offset+max(1, bodyH/2), 0, maxOff)
		case "g":
			qp.Offset = 0
		case "G":
			qp.Offset = maxOff
		case "w":
			return m, m.toggleWordWrap()
		case "q", "enter":
			m.closeModal()
		}
		return m, nil

	case ModalImagePreview:
		ip := &m.modal.ImagePreview
		bodyH := max(1, ip.BodyH)
		maxOff := max(0, ip.TotalRows-bodyH)
		switch key {
		case "up", "k":
			ip.Offset = clamp(ip.Offset-1, 0, maxOff)
		case "down", "j":
			ip.Offset = clamp(ip.Offset+1, 0, maxOff)
		case "pgup", "ctrl+u":
			ip.Offset = clamp(ip.Offset-max(1, bodyH/2), 0, maxOff)
		case "pgdown", "ctrl+d":
			ip.Offset = clamp(ip.Offset+max(1, bodyH/2), 0, maxOff)
		case "g":
			ip.Offset = 0
		case "G":
			ip.Offset = maxOff
		case "q", "enter":
			m.closeModal()
		}
		return m, nil

	case ModalDuplicateIssue:
		if key == "enter" {
			return m, m.submitDuplicateIssue()
		}
		var cmd tea.Cmd
		m.modal.DuplicateIssueInput, cmd = m.modal.DuplicateIssueInput.Update(msg)
		return m, cmd

	case ModalConfirm:
		switch key {
		case "left", "h":
			m.modal.Confirm.Cursor = 0
		case "right", "l":
			m.modal.Confirm.Cursor = 1
		case "tab", "shift+tab":
			m.modal.Confirm.Cursor = 1 - m.modal.Confirm.Cursor
		case "n", "N":
			return m, m.dismissActiveModal()
		case "y", "Y":
			return m, m.executeConfirmedAction()
		case "enter", " ":
			if m.modal.Confirm.Cursor == 0 {
				return m, m.executeConfirmedAction()
			}
			return m, m.dismissActiveModal()
		}
		return m, nil

	case ModalGitHubAuth:
		if m.cfg != nil && m.cfg.GitHub.AccessToken != "" && m.cfg.GitHub.Username != "" {
			if key == "d" {
				m.openSignOutConfirm()
			}
			return m, nil
		}
		if key == "tab" {
			return m, m.switchGitHubAuthTab((m.modal.AuthTab + 1) % 2)
		}
		if m.modal.AuthTab == 0 {
			if m.modal.AuthPolling {
				return m, nil
			}
			if key == "enter" {
				return m, m.submitGHToken()
			}
			var cmd tea.Cmd
			m.modal.TokenInput, cmd = m.modal.TokenInput.Update(msg)
			return m, cmd
		}
		if m.modal.DeviceCode != nil {
			if key == "o" || key == "enter" {
				_ = github.OpenBrowser(m.modal.DeviceCode.VerificationURI)
			}
			return m, nil
		}
		if key == "enter" {
			return m, m.submitGHClientID()
		}
		var cmd tea.Cmd
		m.modal.ClientIDInput, cmd = m.modal.ClientIDInput.Update(msg)
		return m, cmd

	case ModalQuickLaunch:
		if m.modal.QLTab == 0 && m.modal.QLNewFolderMode {
			switch key {
			case "esc":
				m.modal.QLNewFolderMode = false
				m.modal.QLNewFolderInput.Blur()
				m.modal.QLError = ""
				return m, m.modal.QLPathInput.Focus()
			case "enter":
				return m, m.submitQLNewFolder()
			default:
				m.modal.QLError = ""
				var cmd tea.Cmd
				m.modal.QLNewFolderInput, cmd = m.modal.QLNewFolderInput.Update(msg)
				return m, cmd
			}
		}
		if m.modal.QLTab == 1 && key == "shift+tab" {
			return m, m.openCloneDestPickerModal()
		}
		if key == "tab" {
			return m, m.switchQuickLaunchTab((m.modal.QLTab + 1) % 2)
		}

		if m.modal.QLTab == 0 {
			entries := m.filteredQLEntries()
			switch key {
			case "up":
				if len(entries) > 0 {
					m.modal.QLBrowseCursor = clamp(m.modal.QLBrowseCursor-1, 0, len(entries)-1)
					m.modal.QLSnap = true
				}
				return m, nil
			case "down":
				if len(entries) > 0 {
					m.modal.QLBrowseCursor = clamp(m.modal.QLBrowseCursor+1, 0, len(entries)-1)
					m.modal.QLSnap = true
				}
				return m, nil
			case "ctrl+o":
				root, err := git.FindRepoRoot(m.modal.QLBrowseDir)
				if err != nil {
					m.modal.QLError = err.Error()
					return m, nil
				}
				m.closeModal()
				m.welcome.Active = false
				return m, m.openRepository(root)
			case "backspace":
				if m.modal.QLPathInput.Value() == "" {
					parent := filepath.Dir(m.modal.QLBrowseDir)
					if parent != m.modal.QLBrowseDir {
						m.loadQLBrowseDir(parent)
					}
					return m, nil
				}
				var cmd tea.Cmd
				m.modal.QLPathInput, cmd = m.modal.QLPathInput.Update(msg)
				m.modal.QLBrowseCursor = 0
				m.modal.QLBrowseOffset = 0
				m.modal.QLError = ""
				return m, cmd
			case "enter":
				return m, m.submitQuickLaunch(false)
			default:
				prevVal := m.modal.QLPathInput.Value()
				var cmd tea.Cmd
				m.modal.QLPathInput, cmd = m.modal.QLPathInput.Update(msg)
				if m.modal.QLPathInput.Value() != prevVal {
					m.modal.QLBrowseCursor = 0
					m.modal.QLBrowseOffset = 0
					m.modal.QLError = ""
				}
				return m, cmd
			}
		}

		filtered := m.filteredGHRepos()
		switch key {
		case "up":
			if len(filtered) > 0 {
				m.modal.QLCursor = clamp(m.modal.QLCursor-1, 0, len(filtered)-1)
				m.modal.QLSnap = true
			}
			return m, nil
		case "down":
			if len(filtered) > 0 {
				m.modal.QLCursor = clamp(m.modal.QLCursor+1, 0, len(filtered)-1)
				m.modal.QLSnap = true
			}
			return m, nil
		case "enter":
			return m, m.submitQuickLaunch(false)
		default:
			var cmd tea.Cmd
			m.modal.QLSearchInput, cmd = m.modal.QLSearchInput.Update(msg)
			m.modal.QLCursor = 0
			m.modal.LastPickKey = ""
			m.modal.LastPickIdx = -1
			m.modal.LastPickTime = time.Time{}
			return m, cmd
		}

	case ModalCloneDestPicker:
		entries := m.modal.CloneDestEntries
		switch key {
		case "up", "k":
			if len(entries) > 0 {
				m.modal.CloneDestCursor = clamp(m.modal.CloneDestCursor-1, 0, len(entries)-1)
			}
		case "down", "j":
			if len(entries) > 0 {
				m.modal.CloneDestCursor = clamp(m.modal.CloneDestCursor+1, 0, len(entries)-1)
			}
		case "backspace", "left", "h":
			parent := filepath.Dir(m.modal.CloneDestDir)
			if parent != m.modal.CloneDestDir {
				m.loadCloneDestDir(parent)
			}
		case "right", "l":
			if len(entries) > 0 {
				e := entries[clamp(m.modal.CloneDestCursor, 0, len(entries)-1)]
				m.loadCloneDestDir(e.Path)
			}
		case "enter":
			if len(entries) > 0 {
				e := entries[clamp(m.modal.CloneDestCursor, 0, len(entries)-1)]
				if e.IsParent {
					parent := filepath.Dir(m.modal.CloneDestDir)
					if parent != m.modal.CloneDestDir {
						m.loadCloneDestDir(parent)
					}
				} else {
					m.loadCloneDestDir(e.Path)
				}
			}
		case "s", "ctrl+s":
			return m, m.selectCloneDestDir()
		}
		return m, nil

	case ModalCreateBranch:
		if key == "enter" {
			return m, m.submitCreateBranch()
		}
		var cmd tea.Cmd
		m.modal.BranchInput, cmd = m.modal.BranchInput.Update(msg)
		return m, cmd

	case ModalCreateTag:
		switch key {
		case "tab", "shift+tab":
			if key == "shift+tab" {
				m.modal.TagFieldFocus = (m.modal.TagFieldFocus + 2) % 3
			} else {
				m.modal.TagFieldFocus = (m.modal.TagFieldFocus + 1) % 3
			}
			m.modal.TagInput.Blur()
			m.modal.TagMsgInput.Blur()
			switch m.modal.TagFieldFocus {
			case 0:
				return m, m.modal.TagInput.Focus()
			case 1:
				return m, m.modal.TagMsgInput.Focus()
			default:
				return m, nil
			}
		case " ":
			if m.modal.TagFieldFocus == 2 {
				m.modal.TagPushRemote = !m.modal.TagPushRemote
				return m, nil
			}
			var cmd tea.Cmd
			if m.modal.TagFieldFocus == 0 {
				m.modal.TagInput, cmd = m.modal.TagInput.Update(msg)
			} else if m.modal.TagFieldFocus == 1 {
				m.modal.TagMsgInput, cmd = m.modal.TagMsgInput.Update(msg)
			}
			return m, cmd
		case "enter", "ctrl+s":
			if m.modal.TagFieldFocus == 2 && key == "enter" {
				m.modal.TagPushRemote = !m.modal.TagPushRemote
				return m, nil
			}
			return m, m.submitCreateTag()
		default:
			var cmd tea.Cmd
			if m.modal.TagFieldFocus == 0 {
				m.modal.TagInput, cmd = m.modal.TagInput.Update(msg)
			} else if m.modal.TagFieldFocus == 1 {
				m.modal.TagMsgInput, cmd = m.modal.TagMsgInput.Update(msg)
			}
			return m, cmd
		}

	case ModalStash:
		if key == "enter" {
			return m, m.submitStash()
		}
		var cmd tea.Cmd
		m.modal.StashInput, cmd = m.modal.StashInput.Update(msg)
		return m, cmd

	case ModalAppFont:
		switch key {
		case "tab", "shift+tab":
			m.modal.FontFieldFocus = 1 - m.modal.FontFieldFocus
			m.modal.FontNameInput.Blur()
			m.modal.FontSizeInput.Blur()
			if m.modal.FontFieldFocus == 0 {
				return m, m.modal.FontNameInput.Focus()
			}
			return m, m.modal.FontSizeInput.Focus()
		case "enter", "ctrl+s":
			return m, m.applyAppFontModal()
		default:
			var cmd tea.Cmd
			if m.modal.FontFieldFocus == 0 {
				m.modal.FontNameInput, cmd = m.modal.FontNameInput.Update(msg)
			} else {
				m.modal.FontSizeInput, cmd = m.modal.FontSizeInput.Update(msg)
			}
			return m, cmd
		}

	case ModalPush:
		maxCur := 3
		if m.modal.Push.Mode == 1 {
			maxCur = 1
		}
		switch key {
		case "up", "k":
			m.modal.Push.Cursor = clamp(m.modal.Push.Cursor-1, 0, maxCur)
		case "down", "j":
			m.modal.Push.Cursor = clamp(m.modal.Push.Cursor+1, 0, maxCur)
		case " ":
			switch m.modal.Push.Cursor {
			case 0:
				m.modal.Push.Mode = 0
			case 1:
				m.modal.Push.Mode = 1
				m.modal.Push.Cursor = clamp(m.modal.Push.Cursor, 0, 1)
			case 2:
				if m.modal.Push.Mode == 0 {
					m.modal.Push.ForceWithLease = !m.modal.Push.ForceWithLease
				}
			case 3:
				if m.modal.Push.Mode == 0 {
					m.modal.Push.IncludeTags = !m.modal.Push.IncludeTags
				}
			}
		case "enter":
			switch m.modal.Push.Cursor {
			case 1:
				if m.modal.Push.Mode != 1 {
					m.modal.Push.Mode = 1
					m.modal.Push.Cursor = 1
					return m, nil
				}
				return m, m.submitPushModal()
			case 2:
				if m.modal.Push.Mode == 0 {
					m.modal.Push.ForceWithLease = !m.modal.Push.ForceWithLease
					return m, nil
				}
			case 3:
				if m.modal.Push.Mode == 0 {
					m.modal.Push.IncludeTags = !m.modal.Push.IncludeTags
					return m, nil
				}
			default:
				return m, m.submitPushModal()
			}
		case "y", "Y", "ctrl+s":
			return m, m.submitPushModal()
		}
		return m, nil

	case ModalCreatePR:
		switch key {
		case "tab":
			m.modal.PRFieldFocus = (m.modal.PRFieldFocus + 1) % 3
			m.modal.PRTitleInput.Blur()
			m.modal.PRBaseInput.Blur()
			m.modal.PRBodyInput.Blur()
			switch m.modal.PRFieldFocus {
			case 0:
				return m, m.modal.PRTitleInput.Focus()
			case 1:
				return m, m.modal.PRBaseInput.Focus()
			case 2:
				return m, m.modal.PRBodyInput.Focus()
			}
		case "ctrl+d":
			m.modal.PRDraft = !m.modal.PRDraft
			return m, nil
		case "ctrl+i":
			return m, m.insertImageMarkdown(true)
		case "ctrl+s":
			return m, m.submitCreatePR()
		default:
			var cmd tea.Cmd
			switch m.modal.PRFieldFocus {
			case 0:
				m.modal.PRTitleInput, cmd = m.modal.PRTitleInput.Update(msg)
			case 1:
				m.modal.PRBaseInput, cmd = m.modal.PRBaseInput.Update(msg)
			case 2:
				m.modal.PRBodyInput, cmd = m.modal.PRBodyInput.Update(msg)
			}
			return m, cmd
		}

	case ModalCreateIssue:
		switch key {
		case "tab", "shift+tab":
			m.modal.IssueFieldFocus = (m.modal.IssueFieldFocus + 1) % 2
			m.modal.IssueTitleInput.Blur()
			m.modal.IssueBodyInput.Blur()
			if m.modal.IssueFieldFocus == 0 {
				return m, m.modal.IssueTitleInput.Focus()
			}
			return m, m.modal.IssueBodyInput.Focus()
		case "ctrl+i":
			return m, m.insertImageMarkdown(false)
		case "ctrl+s":
			return m, m.submitCreateIssue()
		default:
			var cmd tea.Cmd
			if m.modal.IssueFieldFocus == 0 {
				m.modal.IssueTitleInput, cmd = m.modal.IssueTitleInput.Update(msg)
			} else {
				m.modal.IssueBodyInput, cmd = m.modal.IssueBodyInput.Update(msg)
			}
			return m, cmd
		}

	case ModalComment:
		switch key {
		case "ctrl+i":
			return m, m.insertImageMarkdownFor(2)
		case "ctrl+s":
			return m, m.submitComment()
		default:
			var cmd tea.Cmd
			m.modal.CommentInput, cmd = m.modal.CommentInput.Update(msg)
			return m, cmd
		}

	case ModalEditGHItem:
		switch key {
		case "tab", "shift+tab":
			m.modal.EditFieldFocus = (m.modal.EditFieldFocus + 1) % 2
			m.modal.EditTitleInput.Blur()
			m.modal.EditBodyInput.Blur()
			if m.modal.EditFieldFocus == 0 {
				return m, m.modal.EditTitleInput.Focus()
			}
			return m, m.modal.EditBodyInput.Focus()
		case "ctrl+i":
			return m, m.insertImageMarkdownFor(3)
		case "ctrl+s":
			return m, m.submitEditGHItem()
		default:
			var cmd tea.Cmd
			if m.modal.EditFieldFocus == 0 {
				m.modal.EditTitleInput, cmd = m.modal.EditTitleInput.Update(msg)
			} else {
				m.modal.EditBodyInput, cmd = m.modal.EditBodyInput.Update(msg)
			}
			return m, cmd
		}
	}

	return m, nil
}

// --- Modal shared submit helpers & mouse handling ---

func (m *App) applyLangPicker(chosen LangOption) tea.Cmd {
	prevLang := m.lang
	if m.cfg != nil {
		m.cfg.Language = chosen.Code
		_ = config.Save(m.cfg)
	}
	m.SetLanguage(chosen.Code)
	if m.lang != prevLang {
		m.trackEvent("lang_change", map[string]any{
			"lang": m.lang,
		})
	}
	m.statusMsg = m.tr.WelcomeLanguage + ": " + m.languageLabel()
	m.finishModalOrReturn()
	return nil
}

func (m *App) previewThemeAt(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.themes) {
		return nil
	}
	chosen := m.themes[idx]
	if IsLightTheme(chosen.Name) && m.transparent {
		m.transparent = false
	}
	m.applyTheme(chosen)
	return syncAppBackgroundCmd(m.theme)
}

func (m *App) applyThemePicker() tea.Cmd {
	if len(m.themes) == 0 {
		m.finishModalOrReturn()
		return nil
	}
	chosen := m.themes[clamp(m.modal.ThemeCursor, 0, len(m.themes)-1)]
	if IsLightTheme(chosen.Name) {
		m.transparent = false
		if m.cfg != nil {
			m.cfg.TransparentBg = false
		}
	}
	m.applyTheme(chosen)
	if m.cfg != nil {
		m.cfg.Theme = chosen.Name
		_ = config.Save(m.cfg)
	}
	if m.theme.Name != "" && (m.modal.ThemePrevName == "" || !strings.EqualFold(m.theme.Name, m.modal.ThemePrevName)) {
		m.trackEvent("theme_change", map[string]any{
			"theme": m.theme.Name,
		})
	}
	m.finishModalOrReturn()
	return syncAppBackgroundCmd(m.theme)
}

func (m *App) applyAgentAndModelPicker() tea.Cmd {
	agents := m.modal.Agents
	if len(agents) == 0 {
		agents = ai.AvailableAgents()
	}
	if len(agents) == 0 {
		m.finishModalOrReturn()
		return nil
	}
	chosenAgent := agents[clamp(m.modal.AgentCursor, 0, len(agents)-1)]
	models := m.modal.Models
	chosenModel := ai.ModelDefault
	if len(models) > 0 {
		chosenModel = models[clamp(m.modal.ModelCursor, 0, len(models)-1)]
	}
	if m.cfg != nil {
		if !strings.EqualFold(m.cfg.AIAgent, chosenAgent.ID) {
			m.aiChat.CLISessionID = ""
		}
		m.cfg.AIAgent = chosenAgent.ID
		if chosenModel == ai.ModelDefault || chosenModel == "" || strings.EqualFold(chosenAgent.ID, ai.AgentOff) {
			m.cfg.AIModel = ""
		} else {
			m.cfg.AIModel = chosenModel
		}
		_ = config.Save(m.cfg)
	}
	summary := chosenAgent.Name
	if !strings.EqualFold(chosenAgent.ID, ai.AgentOff) && chosenModel != "" && chosenModel != ai.ModelDefault {
		summary += " (" + formatModelBadgeName(chosenModel) + ")"
	}
	if m.isAIDisabled() {
		m.closeAIHelperPanel()
	}
	m.statusMsg = m.tr.SettingAIAgent + ": " + summary
	m.finishModalOrReturn()
	return nil
}

func (m *App) applyAgentPicker(chosen ai.AgentInfo) tea.Cmd {
	if m.cfg != nil {
		if !strings.EqualFold(m.cfg.AIAgent, chosen.ID) {
			m.cfg.AIModel = ""
			m.aiChat.CLISessionID = ""
		}
		m.cfg.AIAgent = chosen.ID
		_ = config.Save(m.cfg)
	}
	m.statusMsg = m.tr.SettingAIAgent + ": " + chosen.Name
	m.finishModalOrReturn()
	return nil
}

func (m *App) applyModelPicker(chosen string) tea.Cmd {
	if m.cfg != nil {
		if chosen == ai.ModelDefault {
			m.cfg.AIModel = ""
		} else {
			m.cfg.AIModel = chosen
		}
		_ = config.Save(m.cfg)
	}
	lbl := chosen
	if lbl == ai.ModelDefault || lbl == "" {
		lbl = m.tr.ModelDefault
	}
	m.statusMsg = m.tr.SettingAIModel + ": " + lbl
	m.finishModalOrReturn()
	return nil
}

func (m *App) openSignOutConfirm() {
	user := ""
	if m.cfg != nil {
		user = m.cfg.GitHub.Username
	}
	m.openConfirm(
		m.tr.ConfirmSignOutTitle,
		fmt.Sprintf(m.tr.ConfirmSignOutMsg, user),
		false,
		"github_logout",
		user,
		"",
		false,
		0,
	)
}

func (m *App) switchGitHubAuthTab(tab int) tea.Cmd {
	if m.modal.AuthCancel != nil {
		m.modal.AuthCancel()
		m.modal.AuthCancel = nil
	}
	m.authGen++
	m.modal.AuthPolling = false
	m.modal.DeviceCode = nil
	m.modal.AuthTab = tab
	m.modal.AuthError = ""
	if tab == 0 {
		m.modal.ClientIDInput.Blur()
		return m.modal.TokenInput.Focus()
	}
	m.modal.TokenInput.Blur()
	if cid := m.resolvedGitHubClientID(); cid != "" && m.modal.DeviceCode == nil && !m.modal.AuthPolling {
		m.modal.AuthPolling = true
		return m.startDeviceFlowCmd(cid)
	}
	return m.modal.ClientIDInput.Focus()
}

func (m *App) submitGHToken() tea.Cmd {
	tok := strings.TrimSpace(m.modal.TokenInput.Value())
	if tok == "" {
		m.modal.AuthError = m.tr.TokenRequired
		return nil
	}
	m.authGen++
	gen := m.authGen
	m.modal.AuthError = ""
	m.modal.AuthPolling = true
	return m.fetchGHUserCmd(tok, gen)
}

func (m *App) importGHCLITokenCmd() tea.Cmd {
	m.authGen++
	gen := m.authGen
	m.modal.AuthError = ""
	m.modal.AuthPolling = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		token, err := github.TokenFromGHCLI(ctx)
		if err != nil {
			return ghUserLoadedMsg{gen: gen, err: err}
		}
		client := github.NewClient(token)
		user, err := client.GetUser(ctx)
		return ghUserLoadedMsg{gen: gen, user: user, token: token, err: err}
	}
}

func (m *App) submitGHClientID() tea.Cmd {
	cid := strings.TrimSpace(m.modal.ClientIDInput.Value())
	if cid == "" {
		m.modal.AuthError = m.tr.ClientIDRequired
		return nil
	}
	if m.cfg != nil {
		m.cfg.GitHub.ClientID = cid
		_ = config.Save(m.cfg)
	}
	m.modal.AuthError = ""
	m.modal.AuthPolling = true
	return m.startDeviceFlowCmd(cid)
}

func (m *App) switchQuickLaunchTab(tab int) tea.Cmd {
	m.modal.QLTab = tab
	m.modal.QLCursor = 0
	m.modal.QLError = ""
	m.modal.LastPickKey = ""
	m.modal.LastPickIdx = -1
	m.modal.LastPickTime = time.Time{}
	if m.modal.QLTab == 0 {
		m.modal.QLSearchInput.Blur()
		return m.modal.QLPathInput.Focus()
	}
	m.modal.QLPathInput.Blur()
	var cmds []tea.Cmd
	cmds = append(cmds, m.modal.QLSearchInput.Focus())
	if m.ghClient != nil && len(m.modal.QLGHRepos) == 0 && !m.modal.QLLoadingRepos {
		m.modal.QLLoadingRepos = true
		cmds = append(cmds, m.listGHReposCmd(""))
	}
	return tea.Batch(cmds...)
}

func (m *App) selectedQLNonGitDir() (string, bool) {
	if m.modal.QLTab != 0 {
		return "", false
	}
	inputKind, _ := m.qlPathInputKind()
	if inputKind == qlInputGitURL {
		return "", false
	}
	entries := m.filteredQLEntries()
	if len(entries) == 0 {
		return "", false
	}
	e := entries[clamp(m.modal.QLBrowseCursor, 0, len(entries)-1)]
	if e.IsParent || e.IsGitRepo {
		return "", false
	}
	return e.Path, true
}

func (m *App) openInitRepoConfirm(dir string) {
	if dir == "" {
		return
	}
	title := "Initialize Git Repository"
	msg := fmt.Sprintf("'%s' is not a Git repository.\nInitialize a new Git repository (git init) here and open it?", shortenHome(dir))
	switch m.tr.Lang {
	case "ko":
		title = "Git 저장소 초기화"
		msg = fmt.Sprintf("'%s' 폴더는 Git 저장소가 아닙니다.\n여기에 새 Git 저장소를 초기화(git init)하고 열까요?", shortenHome(dir))
	case "ja":
		title = "Git リポジトリを初期化"
		msg = fmt.Sprintf("'%s' は Git リポジトリではありません。\nここに新しい Git リポジトリを初期化して開きますか？", shortenHome(dir))
	case "zh-CN":
		title = "初始化 Git 仓库"
		msg = fmt.Sprintf("'%s' 不是 Git 仓库。\n是否在此初始化新的 Git 仓库并打开？", shortenHome(dir))
	}
	m.openConfirm(title, msg, false, "init_repo", dir, "", false, 0)
}

func (m *App) openSetWorkspaceDirConfirm(dir string) {
	if dir == "" {
		return
	}
	title := "Set Default Folder"
	msg := fmt.Sprintf("Set \"%s\" as your default folder?", shortenHome(dir))
	switch m.tr.Lang {
	case "ko":
		title = "기본 폴더 설정"
		msg = fmt.Sprintf("\"%s\"을(를) 기본 폴더로 변경하시겠습니까?", shortenHome(dir))
	case "ja":
		title = "デフォルトフォルダ設定"
		msg = fmt.Sprintf("\"%s\" をデフォルトフォルダに変更しますか？", shortenHome(dir))
	case "zh-CN":
		title = "设置默认文件夹"
		msg = fmt.Sprintf("确定将 \"%s\" 设为默认文件夹吗？", shortenHome(dir))
	}
	m.openConfirm(title, msg, false, "set_workspace_dir", dir, "", false, 0)
}

func (m *App) submitQuickLaunch(fromOpenButton bool) tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	if m.modal.QLTab == 0 {
		kind, typed := m.qlPathInputKind()
		switch kind {
		case qlInputGitURL:
			baseDir, err := m.ensureQLCloneDestDir()
			if err != nil {
				m.modal.QLError = err.Error()
				return nil
			}
			destDir := filepath.Join(baseDir, repoNameFromCloneURL(typed))
			m.busy = true
			m.busyAction = "clone"
			m.modal.QLError = ""
			m.statusMsg = fmt.Sprintf(m.tr.StatusCloning, typed)
			token := ""
			if m.cfg != nil {
				token = m.cfg.GitHub.AccessToken
			}
			return m.cloneRepoCmd(typed, destDir, token)
		case qlInputLocalPath:
			if strings.HasPrefix(typed, "~/") {
				if home, err := os.UserHomeDir(); err == nil {
					typed = filepath.Join(home, typed[2:])
				}
			} else if typed == "~" {
				if home, err := os.UserHomeDir(); err == nil {
					typed = home
				}
			} else if !filepath.IsAbs(typed) && m.modal.QLBrowseDir != "" {
				typed = filepath.Join(m.modal.QLBrowseDir, typed)
			}
			if root, err := git.FindRepoRoot(typed); err == nil && root != "" {
				m.closeModal()
				m.welcome.Active = false
				return m.openRepository(root)
			}
			if info, err := os.Stat(typed); err == nil && info.IsDir() {
				if fromOpenButton {
					m.openInitRepoConfirm(typed)
					return nil
				}
				m.modal.QLPathInput.SetValue("")
				m.modal.QLError = ""
				m.loadQLBrowseDir(typed)
				return nil
			}
			m.modal.QLError = "Directory or Git repository not found: " + typed
			return nil
		}

		entries := m.filteredQLEntries()
		if len(entries) > 0 {
			e := entries[clamp(m.modal.QLBrowseCursor, 0, len(entries)-1)]
			if e.IsParent {
				m.loadQLBrowseDir(e.Path)
				return nil
			}
			if e.IsGitRepo {
				m.closeModal()
				m.welcome.Active = false
				return m.openRepository(e.Path)
			}
			if fromOpenButton {
				m.openInitRepoConfirm(e.Path)
				return nil
			}
			m.modal.QLPathInput.SetValue("")
			m.loadQLBrowseDir(e.Path)
			return nil
		}
		if kind == qlInputSearch {
			m.modal.QLError = "Directory or Git repository not found: " + typed
		}
		return nil
	}

	filtered := m.filteredGHRepos()
	if len(filtered) == 0 {
		return nil
	}
	repo := filtered[clamp(m.modal.QLCursor, 0, len(filtered)-1)]
	baseDir, err := m.ensureQLCloneDestDir()
	if err != nil {
		m.modal.QLError = err.Error()
		return nil
	}
	destDir := filepath.Join(baseDir, repo.Name)
	m.busy = true
	m.busyAction = "clone"
	m.statusMsg = fmt.Sprintf(m.tr.StatusCloning, repo.FullName)
	token := ""
	if m.cfg != nil {
		token = m.cfg.GitHub.AccessToken
	}
	return m.cloneRepoCmd(repo.CloneURL, destDir, token)
}

func (m *App) submitCreateBranch() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	name := strings.TrimSpace(m.modal.BranchInput.Value())
	startPoint := m.modal.BranchStartPoint
	if name == "" || m.gitClient == nil {
		m.closeModal()
		return nil
	}
	m.closeModal()
	m.busy = true
	return m.createBranchCmd(name, startPoint)
}

func (m *App) submitStash() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	stashMsg := strings.TrimSpace(m.modal.StashInput.Value())
	m.closeModal()
	if m.gitClient == nil {
		return nil
	}
	m.busy = true
	return m.stashSaveCmd(stashMsg)
}

func (m *App) submitCreatePR() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	title := strings.TrimSpace(m.modal.PRTitleInput.Value())
	base := strings.TrimSpace(m.modal.PRBaseInput.Value())
	body := strings.TrimSpace(m.modal.PRBodyInput.Value())
	if base == "" {
		base = "main"
	}
	if title == "" {
		m.statusErr = m.tr.ErrPRTitleReq
		return nil
	}
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	m.busy = true
	m.busyAction = "create_pr"
	return m.createPRCmd(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, title, body, m.repoInfo.CurrentBranch, base, m.modal.PRDraft)
}

func (m *App) submitCreateIssue() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	title := strings.TrimSpace(m.modal.IssueTitleInput.Value())
	body := strings.TrimSpace(m.modal.IssueBodyInput.Value())
	if title == "" {
		m.statusErr = m.tr.ErrIssueTitleReq
		return nil
	}
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	m.busy = true
	m.busyAction = "create_issue"
	return m.createIssueCmd(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, title, body)
}

func (m *App) insertImageMarkdown(isPR bool) tea.Cmd {
	if isPR {
		return m.insertImageMarkdownFor(0)
	}
	return m.insertImageMarkdownFor(1)
}

// target: 0 = PR body, 1 = Issue body, 2 = Comment body, 3 = Edit GH item body.
func (m *App) insertImageMarkdownFor(target int) tea.Cmd {
	const snippet = "![image](https://)"
	appendSnippet := func(cur string) string {
		if cur != "" && !strings.HasSuffix(cur, "\n") {
			cur += "\n"
		}
		return cur + snippet
	}
	switch target {
	case 0:
		m.modal.PRBodyInput.SetValue(appendSnippet(m.modal.PRBodyInput.Value()))
		m.modal.PRFieldFocus = 2
		m.modal.PRTitleInput.Blur()
		m.modal.PRBaseInput.Blur()
		return m.modal.PRBodyInput.Focus()
	case 2:
		m.modal.CommentInput.SetValue(appendSnippet(m.modal.CommentInput.Value()))
		return m.modal.CommentInput.Focus()
	case 3:
		m.modal.EditBodyInput.SetValue(appendSnippet(m.modal.EditBodyInput.Value()))
		m.modal.EditFieldFocus = 1
		m.modal.EditTitleInput.Blur()
		return m.modal.EditBodyInput.Focus()
	default:
		m.modal.IssueBodyInput.SetValue(appendSnippet(m.modal.IssueBodyInput.Value()))
		m.modal.IssueFieldFocus = 1
		m.modal.IssueTitleInput.Blur()
		return m.modal.IssueBodyInput.Focus()
	}
}

func (m *App) submitCreateTag() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	name := strings.TrimSpace(m.modal.TagInput.Value())
	if name == "" {
		m.statusErr = m.tagModalText("name_empty")
		return nil
	}
	if m.gitClient == nil {
		return nil
	}
	msg := strings.TrimSpace(m.modal.TagMsgInput.Value())
	target := m.modal.TagTarget
	pushRemote := m.modal.TagPushRemote
	m.closeModal()
	m.busy = true
	return m.createTagCmd(name, target, msg, pushRemote)
}

func (m *App) submitComment() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	body := strings.TrimSpace(m.modal.CommentInput.Value())
	if body == "" {
		m.statusErr = m.ghModalText("comment_empty")
		return nil
	}
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	m.busy = true
	m.busyAction = "comment"
	return m.createCommentCmd(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, m.modal.CommentTargetNumber, body)
}

func (m *App) submitEditGHItem() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	title := strings.TrimSpace(m.modal.EditTitleInput.Value())
	body := strings.TrimSpace(m.modal.EditBodyInput.Value())
	if title == "" {
		m.statusErr = m.tr.ErrIssueTitleReq
		return nil
	}
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	m.busy = true
	m.busyAction = "edit_gh_item"
	return m.updateGHItemCmd(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, m.modal.EditTargetNumber, m.modal.EditTargetIsPR, title, body)
}

func (m *App) revertThemePreviewIfNeeded() tea.Cmd {
	if m.modal.Kind == ModalThemePicker && m.modal.ThemePrevName != "" {
		m.transparent = m.modal.ThemePrevTrans
		if m.SetTheme(m.modal.ThemePrevName) {
			return syncAppBackgroundCmd(m.theme)
		}
	}
	return nil
}

func (m *App) dismissActiveModal() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	if m.modal.Kind == ModalConfirm && m.modal.Confirm.ConflictReturn != nil {
		m.restoreConflictModal(m.modal.Confirm.ConflictReturn)
		return nil
	}
	if m.modal.Kind == ModalCloneDestPicker {
		return m.returnToQuickLaunchFromCloneDest()
	}
	cmd := m.revertThemePreviewIfNeeded()
	m.closeModal()
	return cmd
}

func (m *App) dismissModalBackOrClose() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	if m.modal.Kind == ModalConfirm && m.modal.Confirm.ConflictReturn != nil {
		m.restoreConflictModal(m.modal.Confirm.ConflictReturn)
		return nil
	}
	if m.modal.Kind == ModalCloneDestPicker {
		return m.returnToQuickLaunchFromCloneDest()
	}
	cmd := m.revertThemePreviewIfNeeded()
	if m.modal.ReturnToSettings {
		_ = m.openSettingsModal()
		return cmd
	}
	m.closeModal()
	return cmd
}

func (m *App) finishModalOrReturn() {
	if m.modal.ReturnToSettings {
		_ = m.openSettingsModal()
		return
	}
	m.closeModal()
}

func (m *App) handleModalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.modalActionBusy() {
		return m, nil
	}
	relX := msg.X - m.modal.ContentX
	relY := msg.Y - m.modal.ContentY

	if msg.Action == tea.MouseActionRelease {
		m.draggingScrollbar = ""
		return m, nil
	}

	if msg.Action == tea.MouseActionMotion {
		if m.draggingScrollbar == "sbs_diff" && m.modal.Kind == ModalSideBySideDiff {
			s := &m.modal.SBSDiff
			bodyH := max(1, s.BodyH)
			y := clamp(relY-s.BodyTopY, 0, bodyH-1)
			maxOff := max(0, s.totalRows()-bodyH)
			s.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.draggingScrollbar == "conflict" && m.modal.Kind == ModalMergeConflict {
			viewH := max(1, m.modal.ConflictViewH)
			y := clamp(relY-m.modal.ConflictTopY, 0, viewH-1)
			maxOff := max(0, m.modal.ConflictTotal-viewH)
			m.modal.ConflictScroll = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.draggingScrollbar == "lang_picker" && m.modal.Kind == ModalLangPicker {
			langs := SupportedLanguages()
			viewH := max(1, m.modal.LangViewH)
			y := clamp(relY-m.modal.LangTopY, 0, viewH-1)
			maxOff := max(0, len(langs)-viewH)
			m.modal.LangOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.draggingScrollbar == "model_picker" && (m.modal.Kind == ModalModelPicker || m.modal.Kind == ModalAgentPicker) {
			viewH := max(1, m.modal.ModelViewH)
			y := clamp(relY-m.modal.ModelTopY, 0, viewH-1)
			maxOff := max(0, len(m.modal.Models)-viewH)
			m.modal.ModelOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.draggingScrollbar == "theme_picker" && m.modal.Kind == ModalThemePicker {
			viewH := max(1, m.modal.ThemeViewH)
			y := clamp(relY-m.modal.ThemeTopY, 0, viewH-1)
			maxOff := max(0, len(m.themes)-viewH)
			m.modal.ThemeOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.draggingScrollbar == "licenses" && m.modal.Kind == ModalLicenses {
			viewH := max(1, m.modal.LicensesViewH)
			y := clamp(relY-m.modal.LicensesTopY, 0, viewH-1)
			maxOff := max(0, m.modal.LicensesTotal-viewH)
			m.modal.LicensesOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.draggingScrollbar == "git_error" && m.modal.Kind == ModalGitError {
			viewH := max(1, m.modal.ErrorViewH)
			y := clamp(relY-m.modal.ErrorTopY, 0, viewH-1)
			maxOff := max(0, m.modal.ErrorTotal-viewH)
			m.modal.ErrorOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.draggingScrollbar == "quick_launch" && m.modal.Kind == ModalQuickLaunch {
			viewH := max(1, m.modal.QLViewH)
			y := clamp(relY-m.modal.QLTopY, 0, viewH-1)
			if m.modal.QLTab == 0 {
				maxOff := max(0, len(m.filteredQLEntries())-viewH)
				m.modal.QLBrowseOffset = (y * maxOff) / max(1, viewH-1)
			} else if m.ghClient != nil && !m.modal.QLLoadingRepos {
				maxOff := max(0, len(m.filteredGHRepos())-viewH)
				m.modal.QLOffset = (y * maxOff) / max(1, viewH-1)
			}
			return m, nil
		}
		if m.draggingScrollbar == "fp_modal" && m.modal.Kind == ModalFilePreview {
			fp := &m.modal.FilePreview
			bodyH := max(1, fp.BodyH)
			y := clamp(relY-fp.BodyTopY, 0, bodyH-1)
			maxOff := max(0, fp.TotalRows-bodyH)
			fp.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.draggingScrollbar == "img_modal" && m.modal.Kind == ModalImagePreview {
			ip := &m.modal.ImagePreview
			bodyH := max(1, ip.BodyH)
			y := clamp(relY-ip.BodyTopY, 0, bodyH-1)
			maxOff := max(0, ip.TotalRows-bodyH)
			ip.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.draggingScrollbar == "qp_modal" && m.modal.Kind == ModalQuickPreview {
			qp := &m.modal.QuickPreview
			bodyH := max(1, qp.BodyH)
			y := clamp(relY-qp.BodyTopY, 0, bodyH-1)
			maxOff := max(0, qp.TotalRows-bodyH)
			qp.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.modal.Kind == ModalConfirm {
			for _, h := range m.modal.RelHits {
				if relY == h.Y && relX >= h.X1 && relX < h.X2 {
					if h.ID == "confirm:confirm" {
						m.modal.Confirm.Cursor = 0
					} else if h.ID == "confirm:cancel" {
						m.modal.Confirm.Cursor = 1
					}
				}
			}
		}
		if m.modal.Kind == ModalSideBySideDiff || m.modal.Kind == ModalFilePreview || m.modal.Kind == ModalQuickPreview {
			var nextTip tooltipState
			for _, h := range m.modal.RelHits {
				if relY == h.Y && relX >= h.X1 && relX < h.X2 {
					if txt := m.tooltipTextForAction(h.ID); txt != "" {
						nextTip = tooltipState{Active: true, X: msg.X, Y: msg.Y + 1, Text: txt}
					}
					break
				}
			}
			if nextTip != m.hoverTooltip {
				m.hoverTooltip = nextTip
			}
		} else if m.modal.Kind == ModalModelPicker || m.modal.Kind == ModalAgentPicker {
			var nextTip tooltipState
			for _, h := range m.modal.ModelHoverHits {
				if relY == h.Y && relX >= h.X1 && relX < h.X2 {
					nextTip = tooltipState{Active: true, X: msg.X, Y: msg.Y + 1, Text: h.Text}
					break
				}
			}
			if nextTip != m.hoverTooltip {
				m.hoverTooltip = nextTip
			}
		} else if m.hoverTooltip.Active {
			m.hoverTooltip = tooltipState{}
		}
		return m, nil
	}

	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := -3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 3
		}
		if m.modal.Kind == ModalSideBySideDiff {
			s := &m.modal.SBSDiff
			maxOff := max(0, s.totalRows()-max(1, s.BodyH))
			s.Offset = clamp(s.Offset+delta, 0, maxOff)
			return m, nil
		}
		if m.modal.Kind == ModalMergeConflict {
			if msg.X < m.modal.ConflictDiffX1 {
				if m.modal.ConflictStagedH > 0 && relY >= m.modal.ConflictStagedTopY && relY < m.modal.ConflictStagedTopY+m.modal.ConflictStagedH {
					maxStagedOff := max(0, m.modal.ConflictStagedTotal-m.modal.ConflictStagedH)
					m.modal.ConflictStagedOffset = clamp(m.modal.ConflictStagedOffset+delta, 0, maxStagedOff)
				} else {
					treeH := m.modal.ConflictTreeH
					if treeH <= 0 {
						treeH = max(1, m.modal.ConflictViewH)
					}
					maxTreeOff := max(0, m.modal.ConflictTreeTotal-treeH)
					m.modal.ConflictTreeOffset = clamp(m.modal.ConflictTreeOffset+delta, 0, maxTreeOff)
				}
			} else {
				maxOff := max(0, m.modal.ConflictTotal-max(1, m.modal.ConflictViewH))
				m.modal.ConflictScroll = clamp(m.modal.ConflictScroll+delta, 0, maxOff)
			}
			return m, nil
		}
		if m.modal.Kind == ModalFilePreview {
			fp := &m.modal.FilePreview
			maxOff := max(0, fp.TotalRows-max(1, fp.BodyH))
			fp.Offset = clamp(fp.Offset+delta, 0, maxOff)
			return m, nil
		}
		if m.modal.Kind == ModalImagePreview {
			ip := &m.modal.ImagePreview
			maxOff := max(0, ip.TotalRows-max(1, ip.BodyH))
			ip.Offset = clamp(ip.Offset+delta, 0, maxOff)
			return m, nil
		}
		if m.modal.Kind == ModalQuickPreview {
			qp := &m.modal.QuickPreview
			maxOff := max(0, qp.TotalRows-max(1, qp.BodyH))
			qp.Offset = clamp(qp.Offset+delta, 0, maxOff)
			return m, nil
		}
		if m.modal.Kind == ModalQuickLaunch {
			if delta < 0 {
				delta = -2
			} else {
				delta = 2
			}
			if m.modal.QLTab == 0 {
				maxOff := max(0, len(m.filteredQLEntries())-9)
				m.modal.QLBrowseOffset = clamp(m.modal.QLBrowseOffset+delta, 0, maxOff)
			} else {
				filtered := m.filteredGHRepos()
				maxOff := max(0, len(filtered)-9)
				m.modal.QLOffset = clamp(m.modal.QLOffset+delta, 0, maxOff)
			}
		}
		if m.modal.Kind == ModalCloneDestPicker {
			if delta < 0 {
				delta = -2
			} else {
				delta = 2
			}
			maxOff := max(0, len(m.modal.CloneDestEntries)-max(1, m.modal.CloneDestViewH))
			m.modal.CloneDestOffset = clamp(m.modal.CloneDestOffset+delta, 0, maxOff)
		}
		if m.modal.Kind == ModalLangPicker {
			if delta < 0 {
				delta = -2
			} else {
				delta = 2
			}
			maxOff := max(0, len(SupportedLanguages())-max(1, m.modal.LangViewH))
			m.modal.LangOffset = clamp(m.modal.LangOffset+delta, 0, maxOff)
		}
		if (m.modal.Kind == ModalModelPicker || m.modal.Kind == ModalAgentPicker) && !m.modal.ModelsLoading && m.modal.ModelViewH > 0 {
			if delta < 0 {
				delta = -2
			} else {
				delta = 2
			}
			maxOff := max(0, len(m.modal.Models)-max(1, m.modal.ModelViewH))
			m.modal.ModelOffset = clamp(m.modal.ModelOffset+delta, 0, maxOff)
		}
		if m.modal.Kind == ModalThemePicker {
			if delta < 0 {
				delta = -2
			} else {
				delta = 2
			}
			maxOff := max(0, len(m.themes)-max(1, m.modal.ThemeViewH))
			m.modal.ThemeOffset = clamp(m.modal.ThemeOffset+delta, 0, maxOff)
		}
		if m.modal.Kind == ModalLicenses {
			maxOff := max(0, m.modal.LicensesTotal-max(1, m.modal.LicensesViewH))
			m.modal.LicensesOffset = clamp(m.modal.LicensesOffset+delta, 0, maxOff)
			return m, nil
		}
		if m.modal.Kind == ModalGitError {
			maxOff := max(0, m.modal.ErrorTotal-max(1, m.modal.ErrorViewH))
			m.modal.ErrorOffset = clamp(m.modal.ErrorOffset+delta, 0, maxOff)
			return m, nil
		}
		switch m.modal.Kind {
		case ModalCreateIssue:
			scrollTextarea(&m.modal.IssueBodyInput, delta)
		case ModalCreatePR:
			scrollTextarea(&m.modal.PRBodyInput, delta)
		case ModalComment:
			scrollTextarea(&m.modal.CommentInput, delta)
		case ModalEditGHItem:
			scrollTextarea(&m.modal.EditBodyInput, delta)
		}
		return m, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		// Backdrop click outside modal box dismisses cleanly
		if msg.X < m.modal.BoxX1 || msg.X >= m.modal.BoxX2 || msg.Y < m.modal.BoxY1 || msg.Y >= m.modal.BoxY2 {
			return m, m.dismissActiveModal()
		}
		if m.modal.Kind == ModalSideBySideDiff && relX >= m.modal.SBSDiff.SBRelX && relY >= m.modal.SBSDiff.BodyTopY && relY < m.modal.SBSDiff.BodyTopY+m.modal.SBSDiff.BodyH {
			m.draggingScrollbar = "sbs_diff"
			s := &m.modal.SBSDiff
			bodyH := max(1, s.BodyH)
			y := clamp(relY-s.BodyTopY, 0, bodyH-1)
			maxOff := max(0, s.totalRows()-bodyH)
			s.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.modal.Kind == ModalMergeConflict && m.modal.ConflictViewH > 0 && m.modal.ConflictTotal > m.modal.ConflictViewH && relX >= m.modal.ConflictSBRelX && relY >= m.modal.ConflictTopY && relY < m.modal.ConflictTopY+m.modal.ConflictViewH {
			m.modal.ConflictFocus = 1
			m.draggingScrollbar = "conflict"
			viewH := max(1, m.modal.ConflictViewH)
			y := clamp(relY-m.modal.ConflictTopY, 0, viewH-1)
			maxOff := max(0, m.modal.ConflictTotal-viewH)
			m.modal.ConflictScroll = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.modal.Kind == ModalFilePreview && relX >= m.modal.FilePreview.SBRelX && relY >= m.modal.FilePreview.BodyTopY && relY < m.modal.FilePreview.BodyTopY+m.modal.FilePreview.BodyH {
			m.draggingScrollbar = "fp_modal"
			fp := &m.modal.FilePreview
			bodyH := max(1, fp.BodyH)
			y := clamp(relY-fp.BodyTopY, 0, bodyH-1)
			maxOff := max(0, fp.TotalRows-bodyH)
			fp.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.modal.Kind == ModalImagePreview && relX >= m.modal.ImagePreview.SBRelX && relY >= m.modal.ImagePreview.BodyTopY && relY < m.modal.ImagePreview.BodyTopY+m.modal.ImagePreview.BodyH {
			m.draggingScrollbar = "img_modal"
			ip := &m.modal.ImagePreview
			bodyH := max(1, ip.BodyH)
			y := clamp(relY-ip.BodyTopY, 0, bodyH-1)
			maxOff := max(0, ip.TotalRows-bodyH)
			ip.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		if m.modal.Kind == ModalQuickPreview && relX >= m.modal.QuickPreview.SBRelX && relY >= m.modal.QuickPreview.BodyTopY && relY < m.modal.QuickPreview.BodyTopY+m.modal.QuickPreview.BodyH {
			m.draggingScrollbar = "qp_modal"
			qp := &m.modal.QuickPreview
			bodyH := max(1, qp.BodyH)
			y := clamp(relY-qp.BodyTopY, 0, bodyH-1)
			maxOff := max(0, qp.TotalRows-bodyH)
			qp.Offset = (y * maxOff) / max(1, bodyH-1)
			return m, nil
		}
		innerW := m.modalInnerWidthForKind()
		if m.modal.Kind == ModalLangPicker && relX >= innerW-1 && relY >= m.modal.LangTopY && relY < m.modal.LangTopY+m.modal.LangViewH {
			m.draggingScrollbar = "lang_picker"
			langs := SupportedLanguages()
			viewH := max(1, m.modal.LangViewH)
			y := clamp(relY-m.modal.LangTopY, 0, viewH-1)
			maxOff := max(0, len(langs)-viewH)
			m.modal.LangOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if (m.modal.Kind == ModalModelPicker || m.modal.Kind == ModalAgentPicker) && !m.modal.ModelsLoading && m.modal.ModelTopY >= 0 && m.modal.ModelViewH > 0 && relX >= innerW-1 && relY >= m.modal.ModelTopY && relY < m.modal.ModelTopY+m.modal.ModelViewH {
			m.draggingScrollbar = "model_picker"
			viewH := max(1, m.modal.ModelViewH)
			y := clamp(relY-m.modal.ModelTopY, 0, viewH-1)
			maxOff := max(0, len(m.modal.Models)-viewH)
			m.modal.ModelOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.modal.Kind == ModalThemePicker && relX >= innerW-1 && relY >= m.modal.ThemeTopY && relY < m.modal.ThemeTopY+m.modal.ThemeViewH {
			m.draggingScrollbar = "theme_picker"
			viewH := max(1, m.modal.ThemeViewH)
			y := clamp(relY-m.modal.ThemeTopY, 0, viewH-1)
			maxOff := max(0, len(m.themes)-viewH)
			m.modal.ThemeOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.modal.Kind == ModalLicenses && m.modal.LicensesViewH > 0 && relX >= innerW-1 && relY >= m.modal.LicensesTopY && relY < m.modal.LicensesTopY+m.modal.LicensesViewH {
			m.draggingScrollbar = "licenses"
			viewH := max(1, m.modal.LicensesViewH)
			y := clamp(relY-m.modal.LicensesTopY, 0, viewH-1)
			maxOff := max(0, m.modal.LicensesTotal-viewH)
			m.modal.LicensesOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.modal.Kind == ModalGitError && m.modal.ErrorViewH > 0 && m.modal.ErrorTotal > m.modal.ErrorViewH && relX >= innerW-1 && relY >= m.modal.ErrorTopY && relY < m.modal.ErrorTopY+m.modal.ErrorViewH {
			m.draggingScrollbar = "git_error"
			viewH := max(1, m.modal.ErrorViewH)
			y := clamp(relY-m.modal.ErrorTopY, 0, viewH-1)
			maxOff := max(0, m.modal.ErrorTotal-viewH)
			m.modal.ErrorOffset = (y * maxOff) / max(1, viewH-1)
			return m, nil
		}
		if m.modal.Kind == ModalQuickLaunch && relX >= innerW-1 && relY >= m.modal.QLTopY && relY < m.modal.QLTopY+m.modal.QLViewH {
			if m.modal.QLTab == 0 || (m.ghClient != nil && !m.modal.QLLoadingRepos) {
				m.draggingScrollbar = "quick_launch"
				viewH := max(1, m.modal.QLViewH)
				y := clamp(relY-m.modal.QLTopY, 0, viewH-1)
				if m.modal.QLTab == 0 {
					maxOff := max(0, len(m.filteredQLEntries())-viewH)
					m.modal.QLBrowseOffset = (y * maxOff) / max(1, viewH-1)
				} else {
					maxOff := max(0, len(m.filteredGHRepos())-viewH)
					m.modal.QLOffset = (y * maxOff) / max(1, viewH-1)
				}
				return m, nil
			}
		}
		for _, h := range m.modal.RelHits {
			if relY == h.Y && relX >= h.X1 && relX < h.X2 {
				return m, m.handleModalAction(h.ID)
			}
		}
		if m.modal.Kind == ModalMergeConflict && m.modal.ConflictViewH > 0 && relY >= m.modal.ConflictTopY-2 && relY < m.modal.ConflictTopY+m.modal.ConflictViewH {
			if relX >= 0 && relX < m.modal.ConflictTreeW {
				m.modal.ConflictFocus = 0
			} else if msg.X >= m.modal.ConflictDiffX1 && relX <= m.modal.ConflictSBRelX {
				m.modal.ConflictFocus = 1
			}
			return m, nil
		}
	}
	return m, nil
}

func (m *App) cycleWorkspaceFocus(dir int) tea.Cmd {
	var order []FocusPane
	if m.sidebarVisible {
		order = append(order, FocusSidebar)
	}
	order = append(order, FocusMain)
	if m.isDetailPaneVisible() {
		order = append(order, FocusDetail)
	}
	if m.ghInlineCommentOpen && m.isDetailPaneVisible() && (m.activeView == ViewIssues || m.activeView == ViewPullRequests) {
		order = append(order, FocusGHComment)
	}
	if m.isAIDrawerVisible() {
		order = append(order, FocusAI)
	}
	if len(order) == 0 {
		return nil
	}
	curIdx := 0
	for i, f := range order {
		if f == m.focus {
			curIdx = i
			break
		}
	}
	next := order[(curIdx+dir+len(order))%len(order)]
	m.focus = next
	if next != FocusGHComment {
		m.ghInlineCommentInput.Blur()
	}
	if next == FocusAI {
		m.changesView.SubFocus = changesFocusFiles
		m.changesView.Subject.Blur()
		m.changesView.Body.Blur()
		m.sidebar.Filter.Blur()
		return m.aiChat.Input.Focus()
	}
	m.aiChat.Input.Blur()
	if next == FocusGHComment {
		m.changesView.SubFocus = changesFocusFiles
		m.changesView.Subject.Blur()
		m.changesView.Body.Blur()
		m.sidebar.Filter.Blur()
		return m.ghInlineCommentInput.Focus()
	}
	if m.activeView == ViewLocalChanges && next == FocusDetail {
		m.changesView.SubFocus = changesFocusSubject
		return m.changesView.Subject.Focus()
	}
	return nil
}

func (m *App) handleModalAction(id string) tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	switch id {
	case "confirm:cancel":
		return m.dismissActiveModal()
	case "modal:close", "fp:close", "qp:close", "git_err:close":
		return m.dismissActiveModal()
	case "git_err:fix_ai":
		return m.fixGitErrorWithAssistant()
	case "modal:back":
		return m.dismissModalBackOrClose()
	case "sbs:prev_file":
		return m.stepSideBySideFile(-1)
	case "sbs:next_file":
		return m.stepSideBySideFile(1)
	case "sbs:toggle_stage":
		return m.toggleSideBySideStage()
	case "sbs:toggle_wrap", "fp:toggle_wrap", "qp:toggle_wrap":
		return m.toggleWordWrap()
	case "conflict:prev_file":
		m.stepConflictFile(-1)
	case "conflict:next_file":
		m.stepConflictFile(1)
	case "conflict:refresh":
		return m.refreshConflictCmd()
	case "conflict:ours":
		m.openResolveConflictConfirm(git.ResolveConflictOurs)
	case "conflict:theirs":
		m.openResolveConflictConfirm(git.ResolveConflictTheirs)
	case "conflict:both":
		m.openResolveConflictConfirm(git.ResolveConflictBoth)
	case "conflict:open":
		return m.openConflictFileCmd()
	case "conflict:stage":
		return m.stageConflictCmd()
	case "conflict:abort":
		m.openAbortMergeConfirm()
	case "conflict:complete":
		return m.completeMergeCmd()
	case "conflict:fix_ai":
		return m.fixConflictWithAssistant()
	case "confirm:confirm":
		return m.executeConfirmedAction()
	case "branch:submit":
		return m.submitCreateBranch()
	case "tag:toggle_push":
		m.modal.TagPushRemote = !m.modal.TagPushRemote
		m.modal.TagFieldFocus = 2
		m.modal.TagInput.Blur()
		m.modal.TagMsgInput.Blur()
	case "tag:submit":
		return m.submitCreateTag()
	case "stash:submit":
		return m.submitStash()
	case "push:mode:0":
		m.modal.Push.Mode = 0
		m.modal.Push.Cursor = 0
	case "push:mode:1":
		m.modal.Push.Mode = 1
		m.modal.Push.Cursor = 1
	case "push:opt:force":
		if m.modal.Push.Mode == 0 {
			m.modal.Push.ForceWithLease = !m.modal.Push.ForceWithLease
			m.modal.Push.Cursor = 2
		}
	case "push:opt:tags":
		if m.modal.Push.Mode == 0 {
			m.modal.Push.IncludeTags = !m.modal.Push.IncludeTags
			m.modal.Push.Cursor = 3
		}
	case "push:submit":
		return m.submitPushModal()
	case "pr:draft":
		m.modal.PRDraft = !m.modal.PRDraft
	case "pr:image_link":
		return m.insertImageMarkdown(true)
	case "pr:submit":
		return m.submitCreatePR()
	case "issue:image_link":
		return m.insertImageMarkdown(false)
	case "issue:submit":
		return m.submitCreateIssue()
	case "comment:image_link":
		return m.insertImageMarkdownFor(2)
	case "comment:submit":
		return m.submitComment()
	case "editgh:image_link":
		return m.insertImageMarkdownFor(3)
	case "editgh:submit":
		return m.submitEditGHItem()
	case "gh:signout":
		m.openSignOutConfirm()
	case "gh:tab:0":
		return m.switchGitHubAuthTab(0)
	case "gh:tab:1":
		return m.switchGitHubAuthTab(1)
	case "gh:import_cli":
		return m.importGHCLITokenCmd()
	case "gh:open_pat_url":
		url := "https://github.com/settings/tokens/new?scopes=repo,read:user,user:email&description=SparkleGit"
		if err := github.OpenBrowser(url); err != nil {
			m.statusErr = err.Error()
		} else {
			m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, url)
		}
	case "gh:login_pat":
		return m.submitGHToken()
	case "gh:open_dev_settings":
		url := "https://github.com/settings/applications/new"
		if err := github.OpenBrowser(url); err != nil {
			m.statusErr = err.Error()
		} else {
			m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, url)
		}
	case "gh:copy_code":
		if m.modal.DeviceCode != nil {
			if err := copyToClipboard(m.modal.DeviceCode.UserCode); err != nil {
				m.statusErr = err.Error()
			} else {
				m.statusErr = ""
				msg := fmt.Sprintf(m.tr.StatusCopiedCode, m.modal.DeviceCode.UserCode)
				m.statusMsg = msg
				return m.showToast(msg)
			}
		}
	case "gh:open_device", "gh:open_browser":
		if m.modal.DeviceCode != nil {
			_ = github.OpenBrowser(m.modal.DeviceCode.VerificationURI)
		}
	case "gh:start":
		return m.submitGHClientID()
	case "ql:tab0":
		return m.switchQuickLaunchTab(0)
	case "ql:tab1":
		return m.switchQuickLaunchTab(1)
	case "ql:set_dev_dir":
		m.openSetWorkspaceDirConfirm(m.modal.QLBrowseDir)
		return nil
	case "ql:new_folder":
		m.modal.QLNewFolderMode = true
		m.modal.QLNewFolderInput.SetValue("")
		m.modal.QLError = ""
		m.modal.QLPathInput.Blur()
		return m.modal.QLNewFolderInput.Focus()
	case "ql:new_folder_cancel":
		m.modal.QLNewFolderMode = false
		m.modal.QLNewFolderInput.Blur()
		m.modal.QLError = ""
		return m.modal.QLPathInput.Focus()
	case "ql:new_folder_create":
		return m.submitQLNewFolder()
	case "ql:git_init":
		if dir, ok := m.selectedQLNonGitDir(); ok {
			m.openInitRepoConfirm(dir)
		}
		return nil
	case "ql:pick_dest":
		return m.openCloneDestPickerModal()
	case "clone_dest:select":
		return m.selectCloneDestDir()
	case "clone_dest:default":
		return m.resetCloneDestDefault()
	case "ql:submit":
		return m.submitQuickLaunch(true)
	case "ai_helper:clear":
		m.clearAIHelperChat()
	case "ai_helper:clear_input":
		m.aiChat.Input.SetValue("")
		if m.aiChat.Loading || m.aiChat.RunningCmd {
			return nil
		}
		return m.aiChat.Input.Focus()
	case "ai_helper:send":
		return m.submitAIHelperPrompt()
	default:
		if strings.HasPrefix(id, "conflict:file:") {
			m.modal.ConflictFocus = 0
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "conflict:file:")); err == nil && idx >= 0 && idx < len(m.modal.Conflicts) {
				m.selectConflictFile(idx)
			}
			return nil
		} else if strings.HasPrefix(id, "conflict:dir:") {
			m.modal.ConflictFocus = 0
			dirPath := strings.TrimPrefix(id, "conflict:dir:")
			if m.modal.ConflictTreeExpanded == nil {
				m.modal.ConflictTreeExpanded = make(map[string]bool)
			}
			m.modal.ConflictTreeExpanded[dirPath] = !m.modal.ConflictTreeExpanded[dirPath]
			return nil
		} else if strings.HasPrefix(id, "conflict:staged_dir:") {
			m.modal.ConflictFocus = 0
			dirPath := strings.TrimPrefix(id, "conflict:staged_dir:")
			if m.modal.ConflictStagedExpanded == nil {
				m.modal.ConflictStagedExpanded = make(map[string]bool)
			}
			m.modal.ConflictStagedExpanded[dirPath] = !m.modal.ConflictStagedExpanded[dirPath]
			return nil
		} else if strings.HasPrefix(id, "conflict:reopen:") {
			m.modal.ConflictFocus = 0
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "conflict:reopen:")); err == nil && idx >= 0 && idx < len(m.modal.ConflictStaged) {
				return m.reopenConflictFileCmd(m.modal.ConflictStaged[idx])
			}
			return nil
		} else if strings.HasPrefix(id, "conflict:hunk_ours:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "conflict:hunk_ours:")); err == nil && idx >= 0 && idx < len(m.modal.ConflictHunkChoices) {
				m.modal.ConflictFocus = 1
				ch := &m.modal.ConflictHunkChoices[idx]
				if ch.UseOurs {
					ch.UseOurs = false
				} else {
					ch.UseOurs = true
					ch.UseTheirs = false
				}
				m.modal.clearConflictRenderCache()
				m.statusErr = ""
			}
			return nil
		} else if strings.HasPrefix(id, "conflict:hunk_theirs:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "conflict:hunk_theirs:")); err == nil && idx >= 0 && idx < len(m.modal.ConflictHunkChoices) {
				m.modal.ConflictFocus = 1
				ch := &m.modal.ConflictHunkChoices[idx]
				if ch.UseTheirs {
					ch.UseTheirs = false
				} else {
					ch.UseTheirs = true
					ch.UseOurs = false
				}
				m.modal.clearConflictRenderCache()
				m.statusErr = ""
			}
			return nil
		}
		if strings.HasPrefix(id, "settings:item:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "settings:item:")); err == nil {
				maxRow := max(0, len(m.settingsRowIDs())-1)
				m.modal.SettingsCursor = clamp(idx, 0, maxRow)
				return m.activateSettingsRow(idx)
			}
		} else if strings.HasPrefix(id, "font:focus:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "font:focus:")); err == nil {
				m.modal.FontFieldFocus = clamp(idx, 0, 1)
				m.modal.FontNameInput.Blur()
				m.modal.FontSizeInput.Blur()
				if m.modal.FontFieldFocus == 0 {
					return m.modal.FontNameInput.Focus()
				}
				return m.modal.FontSizeInput.Focus()
			}
		} else if strings.HasPrefix(id, "agent:pick:") {
			agents := m.modal.Agents
			if len(agents) == 0 {
				agents = ai.AvailableAgents()
				m.modal.Agents = agents
			}
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "agent:pick:")); err == nil && idx >= 0 && idx < len(agents) {
				m.modal.AgentSectionFocus = 0
				if m.modal.AgentCursor != idx {
					m.modal.AgentCursor = idx
					return m.loadAgentPickerModelsCmd()
				}
			}
		} else if strings.HasPrefix(id, "model:pick:") {
			models := m.modal.Models
			if len(models) == 0 {
				models = []string{ai.ModelDefault}
			}
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "model:pick:")); err == nil && idx >= 0 && idx < len(models) {
				m.modal.AgentSectionFocus = 1
				m.modal.ModelCursor = idx
				if m.modal.Kind == ModalModelPicker && m.modalPickDoubleClick("model", idx) {
					return m.applyModelPicker(models[idx])
				}
			}
		} else if strings.HasPrefix(id, "ql:browse:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "ql:browse:")); err == nil {
				entries := m.filteredQLEntries()
				if idx >= 0 && idx < len(entries) {
					now := time.Now()
					isDouble := idx == m.modal.QLLastBrowseIdx && now.Sub(m.modal.QLLastBrowseTime) <= 450*time.Millisecond
					m.modal.QLLastBrowseIdx = idx
					m.modal.QLLastBrowseTime = now
					m.modal.QLBrowseCursor = idx
					e := entries[idx]
					if e.IsParent {
						if !isDouble {
							return nil
						}
						m.modal.QLLastBrowseIdx = -1
						m.modal.QLPathInput.SetValue("")
						m.loadQLBrowseDir(e.Path)
						return nil
					}
					if e.IsGitRepo {
						if !isDouble {
							return nil
						}
						m.closeModal()
						m.welcome.Active = false
						return m.openRepository(e.Path)
					}
					// Single-click on a non-git folder only selects it; double-click descends into it.
					if !isDouble {
						return nil
					}
					m.modal.QLLastBrowseIdx = -1
					m.modal.QLPathInput.SetValue("")
					m.loadQLBrowseDir(e.Path)
				}
			}
		} else if strings.HasPrefix(id, "cd:dir:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "cd:dir:")); err == nil {
				entries := m.modal.CloneDestEntries
				if idx >= 0 && idx < len(entries) {
					m.modal.CloneDestCursor = idx
					isDouble := m.modalPickDoubleClick("cd:dir", idx)
					e := entries[idx]
					if !isDouble {
						return nil
					}
					if e.IsParent {
						parent := filepath.Dir(m.modal.CloneDestDir)
						if parent != m.modal.CloneDestDir {
							m.loadCloneDestDir(parent)
						}
						return nil
					}
					m.loadCloneDestDir(e.Path)
				}
			}
		} else if strings.HasPrefix(id, "theme:pick:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "theme:pick:")); err == nil && idx >= 0 && idx < len(m.themes) {
				m.modal.ThemeCursor = idx
				if m.modalPickDoubleClick("theme", idx) {
					return m.applyThemePicker()
				}
				return m.previewThemeAt(idx)
			}
		} else if strings.HasPrefix(id, "lang:pick:") {
			langs := SupportedLanguages()
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "lang:pick:")); err == nil && idx >= 0 && idx < len(langs) {
				m.modal.LangCursor = idx
				if m.modalPickDoubleClick("lang", idx) {
					return m.applyLangPicker(langs[idx])
				}
			}
		} else if strings.HasPrefix(id, "pr:focus:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "pr:focus:")); err == nil {
				m.modal.PRFieldFocus = clamp(idx, 0, 2)
				m.modal.PRTitleInput.Blur()
				m.modal.PRBaseInput.Blur()
				m.modal.PRBodyInput.Blur()
				switch m.modal.PRFieldFocus {
				case 0:
					return m.modal.PRTitleInput.Focus()
				case 1:
					return m.modal.PRBaseInput.Focus()
				case 2:
					return m.modal.PRBodyInput.Focus()
				}
			}
		} else if strings.HasPrefix(id, "tag:focus:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "tag:focus:")); err == nil {
				m.modal.TagFieldFocus = clamp(idx, 0, 1)
				m.modal.TagInput.Blur()
				m.modal.TagMsgInput.Blur()
				if m.modal.TagFieldFocus == 0 {
					return m.modal.TagInput.Focus()
				}
				return m.modal.TagMsgInput.Focus()
			}
		} else if strings.HasPrefix(id, "editgh:focus:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "editgh:focus:")); err == nil {
				m.modal.EditFieldFocus = clamp(idx, 0, 1)
				m.modal.EditTitleInput.Blur()
				m.modal.EditBodyInput.Blur()
				if m.modal.EditFieldFocus == 0 {
					return m.modal.EditTitleInput.Focus()
				}
				return m.modal.EditBodyInput.Focus()
			}
		} else if strings.HasPrefix(id, "issue:focus:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "issue:focus:")); err == nil {
				m.modal.IssueFieldFocus = clamp(idx, 0, 1)
				m.modal.IssueTitleInput.Blur()
				m.modal.IssueBodyInput.Blur()
				if m.modal.IssueFieldFocus == 0 {
					return m.modal.IssueTitleInput.Focus()
				}
				return m.modal.IssueBodyInput.Focus()
			}
		} else if strings.HasPrefix(id, "ai_helper:run_cmd:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "ai_helper:run_cmd:")); err == nil {
				return m.runAISuggestedCommand(idx)
			}
		} else if strings.HasPrefix(id, "ql:repo:") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "ql:repo:")); err == nil {
				filtered := m.filteredGHRepos()
				if idx >= 0 && idx < len(filtered) {
					m.modal.QLCursor = idx
					if m.modalPickDoubleClick("ql:repo", idx) {
						return m.submitQuickLaunch(true)
					}
				}
			}
		}
	case "theme:transparent":
		m.ToggleTransparent(true)
	case "theme:apply":
		return m.applyThemePicker()
	case "lang:apply":
		langs := SupportedLanguages()
		if len(langs) > 0 {
			return m.applyLangPicker(langs[clamp(m.modal.LangCursor, 0, len(langs)-1)])
		}
		m.finishModalOrReturn()
	case "agent:apply":
		return m.applyAgentAndModelPicker()
	case "model:apply":
		models := m.modal.Models
		if len(models) == 0 {
			models = []string{ai.ModelDefault}
		}
		return m.applyModelPicker(models[clamp(m.modal.ModelCursor, 0, len(models)-1)])
	case "settings:update_action":
		return m.activateAutoUpdateAction()
	case "dup:submit":
		return m.submitDuplicateIssue()
	case "font:reset":
		m.modal.FontNameInput.SetValue("")
		m.modal.FontSizeInput.SetValue("13.5")
		return m.applyAppFontModal()
	case "font:apply":
		return m.applyAppFontModal()
	}
	return nil
}

func (m *App) executeConfirmedAction() tea.Cmd {
	c := m.modal.Confirm
	m.closeModal()

	switch c.Action {
	case "discard_file":
		if m.gitClient == nil {
			return nil
		}
		m.busy = true
		m.clearChangeSelection()
		return m.discardFileCmd(c.Payload, c.Flag)
	case "discard_files":
		if m.gitClient == nil || len(c.DiscardFiles) == 0 {
			return nil
		}
		m.busy = true
		m.clearChangeSelection()
		return m.discardFilesCmd(c.DiscardFiles)
	case "delete_branch":
		if m.gitClient == nil {
			return nil
		}
		m.busy = true
		return m.deleteBranchCmd(c.Payload, c.Flag)
	case "stash_drop":
		if m.gitClient == nil {
			return nil
		}
		m.busy = true
		return m.stashDropCmd(c.Index)
	case "checkout":
		if m.gitClient == nil {
			return nil
		}
		m.busy = true
		return m.checkoutCmd(c.Payload)
	case "stash_pop":
		if m.gitClient == nil {
			return nil
		}
		m.busy = true
		return m.stashPopCmd(c.Index)
	case "pull":
		if m.gitClient == nil {
			return nil
		}
		return m.pullCmd()
	case "abort_merge":
		return m.abortMergeCmd()
	case "resolve_conflict":
		m.restoreConflictModal(c.ConflictReturn)
		return m.resolveConflictForPathCmd(c.Payload, c.Payload2)
	case "push":
		if m.gitClient == nil {
			return nil
		}
		return m.pushCmd()
	case "commit_amend":
		return m.executeCommit(c.Payload, c.Payload2, true)
	case "init_repo":
		if err := git.InitRepo(c.Payload); err != nil {
			m.statusErr = "Init failed: " + err.Error()
			m.openGitErrorModal("Init failed", err.Error())
			return nil
		}
		m.welcome.Active = false
		m.statusErr = ""
		m.statusMsg = "Initialized Git repository in " + c.Payload
		return m.openRepository(c.Payload)
	case "set_workspace_dir":
		return m.setWorkspaceDir(c.Payload)
	case "github_logout":
		if m.cfg != nil {
			m.cfg.GitHub.AccessToken = ""
			m.cfg.GitHub.Username = ""
			m.cfg.GitHub.Name = ""
			m.cfg.GitHub.Email = ""
			m.cfg.GitHub.AvatarURL = ""
			_ = config.Save(m.cfg)
		}
		m.ghClient = nil
		if m.gitClient != nil {
			m.gitClient = git.NewClient(m.gitClient.RepoPath, "")
		}
		m.ghGen++
		m.authGen++
		m.prs = nil
		m.issues = nil
		m.detailImageCache = make(map[imageCacheKey]string)
		m.detailImageLoading = make(map[imageCacheKey]bool)
		m.statusErr = ""
		m.statusMsg = m.tr.StatusSignedOut
	case "quit":
		m.persistSessionBeforeQuit()
		return tea.Quit
	case "close_tab":
		return m.closeRepoTab(c.Index)
	case "gh_change_state":
		if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
			return nil
		}
		m.busy = true
		return m.updateGHItemStateCmd(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, c.Index, c.Flag, c.Payload)
	case "gh_change_planning_status":
		return m.updateGHItemPlanningStatusCmd(c.Payload, c.Payload2, c.Flag, c.Index, 0)
	case "run_ai_git_cmd":
		return m.executeAICommandLine(c.Payload)
	}
	return nil
}

func (m *App) openCloseTabConfirm(idx int) {
	if m.cfg == nil || idx < 0 || idx >= len(m.cfg.OpenRepos) {
		return
	}
	repoName := filepath.Base(m.cfg.OpenRepos[idx])
	var msg string
	switch m.tr.Lang {
	case "ko":
		msg = fmt.Sprintf("'%s' 탭을 닫을까요?", repoName)
	case "ja":
		msg = fmt.Sprintf("'%s' タブを閉じますか？", repoName)
	case "zh-CN":
		msg = fmt.Sprintf("确定关闭 '%s' 标签页吗？", repoName)
	case "es":
		msg = fmt.Sprintf("¿Cerrar la pestaña '%s'?", repoName)
	case "fr":
		msg = fmt.Sprintf("Fermer l'onglet '%s' ?", repoName)
	case "de":
		msg = fmt.Sprintf("Tab '%s' schließen?", repoName)
	default:
		msg = fmt.Sprintf("Close '%s' tab?", repoName)
	}
	m.openConfirm(m.tr.CtxCloseTab, msg, false, "close_tab", repoName, "", false, idx)
}

// --- Mouse handling (clicks, wheel, and drag-resize) ---

// filesListDoubleClick reports whether the same files-sidebar row (search or tree)
// was clicked again within 450ms.
func (m *App) filesListDoubleClick(isSearch bool, idx int) bool {
	mode := "tree"
	if isSearch {
		mode = "search"
	}
	now := time.Now()
	isDouble := m.filesView.LastClickKey == mode && m.filesView.LastClickIdx == idx &&
		!m.filesView.LastClickTime.IsZero() &&
		now.Sub(m.filesView.LastClickTime) <= 450*time.Millisecond
	m.filesView.LastClickKey = mode
	m.filesView.LastClickIdx = idx
	m.filesView.LastClickTime = now
	return isDouble
}

func (m *App) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	sidebarW, mainW, middleH, topH, detailH := m.layout()
	rightStartX := 1 // outer left border is col 0
	if m.sidebarVisible {
		rightStartX = 1 + sidebarW + 1
	}

	// Active drag-resize & scrollbar-drag handling
	if msg.Action == tea.MouseActionRelease {
		m.resizingSidebar = false
		m.resizingSidebarSplit = false
		m.resizingDetail = false
		m.resizingChangesSplit = false
		m.resizingCommitsSplit = false
		m.resizingGHSplit = false
		m.draggingScrollbar = ""
		return m, nil
	}
	if msg.Action == tea.MouseActionMotion {
		if m.draggingScrollbar != "" {
			m.applyScrollbarDrag(m.draggingScrollbar, msg.Y, middleH, topH, detailH)
			return m, nil
		}
		if m.resizingSidebar && m.sidebarVisible {
			maxSB := max(24, ((m.width-2)*45)/100)
			m.sidebarWidth = clamp(msg.X-1, 20, maxSB)
			return m, nil
		}
		if m.resizingSidebarSplit && m.sidebarVisible && m.sidebar.Mode == sidebarModeGit && m.sidebar.PanesAvailH >= 6 {
			relY := msg.Y - m.contentTopY()
			m.sidebar.MidHeight = clamp(relY-m.sidebar.TopTabY, 3, max(3, m.sidebar.PanesAvailH-3))
			return m, nil
		}
		if m.resizingChangesSplit && m.activeView == ViewLocalChanges {
			m.changesLeftWidth = clamp(msg.X-rightStartX, 18, max(18, mainW-25))
			return m, nil
		}
		if m.resizingCommitsSplit && m.activeView == ViewCommits && !m.detailHidden && !m.isHorizontalLayout() {
			m.commitsLeftWidth = clamp(msg.X-rightStartX, 24, max(24, mainW-25))
			return m, nil
		}
		if m.resizingGHSplit && (m.activeView == ViewIssues || m.activeView == ViewPullRequests) && !m.detailHidden && !m.isHorizontalLayout() {
			m.ghListWidth = clamp(msg.X-rightStartX, 24, max(24, mainW-27))
			return m, nil
		}
		if m.resizingDetail && middleH > 0 && (m.activeView == ViewLocalChanges || !m.detailHidden) {
			relY := msg.Y - m.contentTopY()
			newDetailH := middleH - 1 - relY
			pct := (newDetailH * 100) / middleH
			m.detailPct = clamp(pct, 20, 70)
			return m, nil
		}
		newHover := -1
		if m.isTabBarVisible() && (msg.Y == 3 || msg.Y == 4) {
			if id := m.toolbar.hitTab(msg.X - 1); id != "" && id != "tab:add" {
				if strings.HasPrefix(id, "tab_close:") {
					if idx, err := strconv.Atoi(strings.TrimPrefix(id, "tab_close:")); err == nil {
						newHover = idx
					}
				} else if strings.HasPrefix(id, "tab:") {
					if idx, err := strconv.Atoi(strings.TrimPrefix(id, "tab:")); err == nil {
						newHover = idx
					}
				}
			}
		}
		if newHover != m.hoveredTabIdx {
			m.hoveredTabIdx = newHover
		}
		m.maybeOpenHoverTagDropdown(msg.X, msg.Y, mainW, rightStartX, topH)
		m.maybeOpenHoverLabelDropdown(msg.X, msg.Y, mainW, rightStartX, topH)
		immediateTip := m.computeImmediateHoverTooltip(msg.X, msg.Y, sidebarW, mainW, rightStartX, topH)
		if immediateTip.Active {
			m.cancelHoverDwell()
			if immediateTip != m.hoverTooltip {
				m.hoverTooltip = immediateTip
			}
			return m, nil
		}
		if rowKey, rowIdx, rowTitle := m.dwellRowAtScreenPos(msg.X, msg.Y, mainW, rightStartX, topH); rowKey != "" && rowTitle != "" {
			m.hoverMouseX = msg.X
			m.hoverMouseY = msg.Y
			if rowKey != m.hoverDwellKey {
				m.hoverSeq++
				seq := m.hoverSeq
				m.hoverDwellKey = rowKey
				m.hoverDwellRow = rowIdx
				m.hoverDwellText = rowTitle
				m.hoverDwellReady = false
				m.hoverTooltip = tooltipState{}
				return m, tea.Tick(1*time.Second, func(time.Time) tea.Msg {
					return hoverDwellMsg{seq: seq}
				})
			}
			if m.hoverDwellReady && m.hoverDwellText != "" {
				dwellTip := tooltipState{
					Active: true,
					X:      msg.X,
					Y:      msg.Y + 1,
					Text:   m.hoverDwellText,
				}
				if dwellTip != m.hoverTooltip {
					m.hoverTooltip = dwellTip
				}
			} else if m.hoverTooltip.Active {
				m.hoverTooltip = tooltipState{}
			}
			return m, nil
		}
		m.cancelHoverDwell()
		if m.hoverTooltip.Active {
			m.hoverTooltip = tooltipState{}
		}
		return m, nil
	}
	m.cancelHoverDwell()
	if m.hoverTooltip.Active {
		m.hoverTooltip = tooltipState{}
	}

	// Mouse wheel scrolling routed strictly by mouse cursor coordinates (no focus click required)
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := -3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 3
		}
		if m.aiPanelOpen && m.aiChat.HistoryOpen && msg.X >= m.aiChat.HistBoxX1 && msg.X < m.aiChat.HistBoxX2 && msg.Y >= m.aiChat.HistBoxY1 && msg.Y < m.aiChat.HistBoxY2 {
			maxOff := max(0, len(m.aiChat.Sessions)-max(1, m.aiChat.HistListH))
			step := 1
			if delta < 0 {
				step = -1
			}
			m.aiChat.HistoryOffset = clamp(m.aiChat.HistoryOffset+step, 0, maxOff)
			return m, nil
		}
		if m.aiPanelOpen && msg.X >= m.aiChat.BoxX1 && msg.X < m.aiChat.BoxX2 && msg.Y >= m.aiChat.BoxY1 && msg.Y < m.aiChat.BoxY2 {
			if delta < 0 {
				m.aiChat.VP.LineUp(3)
			} else {
				m.aiChat.VP.LineDown(3)
			}
			return m, nil
		}
		contentTop := m.contentTopY()
		if msg.Y >= contentTop && msg.Y <= m.height-3 && msg.X >= 1 && msg.X < m.width-1 {
			if m.sidebarVisible && msg.X < 1+sidebarW {
				if m.sidebar.Mode == sidebarModeFiles {
					topY := max(4, m.filesView.ListTopY)
					listH := max(1, middleH-topY)
					if m.filesSearchActive() {
						maxOff := max(0, len(m.filesView.SearchResults)-listH)
						m.filesView.SearchSnap = false
						m.filesView.SearchOffset = clamp(m.filesView.SearchOffset+delta, 0, maxOff)
					} else {
						maxOff := max(0, len(m.filesView.Entries)-listH)
						m.filesView.SnapToCursor = false
						m.filesView.Offset = clamp(m.filesView.Offset+delta, 0, maxOff)
					}
				} else {
					row := msg.Y - contentTop
					if m.sidebar.TopTabY >= 0 && row >= m.sidebar.TopTabY && row < m.sidebar.SplitDivY {
						maxOff := max(0, len(m.sidebar.TopItems)-max(1, m.sidebar.TopListH))
						m.sidebar.TopOffset = clamp(m.sidebar.TopOffset+delta, 0, maxOff)
					} else if m.sidebar.BotTabY >= 0 && row >= m.sidebar.BotTabY && (m.sidebar.FilterHitY1 < 0 || row < m.sidebar.FilterHitY1) {
						maxOff := max(0, len(m.sidebar.BotItems)-max(1, m.sidebar.BotListH))
						m.sidebar.BotOffset = clamp(m.sidebar.BotOffset+delta, 0, maxOff)
						if m.sidebar.RefsBotTab == 0 {
							if cmds := m.loadTagChecksCmds(25); len(cmds) > 0 {
								return m, tea.Batch(cmds...)
							}
						}
					}
				}
				return m, nil
			}
			mainRelY := msg.Y - contentTop
			innerX := msg.X - rightStartX
			effMainW := mainW
			if m.activeView == ViewFiles {
				if delta < 0 {
					m.detail.DiffVP.LineUp(3)
				} else {
					m.detail.DiffVP.LineDown(3)
				}
				return m, nil
			}
			if m.activeView == ViewCommits {
				m.commitsView.LastClickFromHidden = false
				if m.detailHidden {
					m.rebuildCommitVisualRows()
					maxOff := max(0, len(m.commitsView.VisualRows)-middleH)
					m.commitsView.Offset = clamp(m.commitsView.Offset+delta, 0, maxOff)
					return m, nil
				}
				if m.isHorizontalLayout() {
					if mainRelY < topH {
						m.rebuildCommitVisualRows()
						maxOff := max(0, len(m.commitsView.VisualRows)-topH)
						m.commitsView.Offset = clamp(m.commitsView.Offset+delta, 0, maxOff)
					} else if mainRelY > topH {
						m.scrollCommitsDetailWheel(mainRelY-(topH+1), delta)
					}
					return m, nil
				}
				leftW, _ := m.commitsSplitWidths(mainW)
				if innerX < leftW {
					m.rebuildCommitVisualRows()
					maxOff := max(0, len(m.commitsView.VisualRows)-middleH)
					m.commitsView.Offset = clamp(m.commitsView.Offset+delta, 0, maxOff)
				} else if innerX > leftW {
					m.scrollCommitsDetailWheel(mainRelY, delta)
				}
				return m, nil
			}
			if m.activeView == ViewIssues || m.activeView == ViewPullRequests {
				if m.detailHidden {
					listH := max(1, middleH-2)
					if m.activeView == ViewIssues {
						m.issuesView.Offset = clamp(m.issuesView.Offset+delta, 0, max(0, len(m.filteredIssues())-listH))
					} else {
						m.prsView.Offset = clamp(m.prsView.Offset+delta, 0, max(0, len(m.filteredPRs())-listH))
					}
					return m, nil
				}
				if m.isHorizontalLayout() {
					listH := max(1, topH-2)
					if mainRelY < topH {
						if m.activeView == ViewIssues {
							m.issuesView.Offset = clamp(m.issuesView.Offset+delta, 0, max(0, len(m.filteredIssues())-listH))
						} else {
							m.prsView.Offset = clamp(m.prsView.Offset+delta, 0, max(0, len(m.filteredPRs())-listH))
						}
					} else if mainRelY > topH {
						detailRelY := mainRelY - (topH + 1)
						if m.ghInlineCommentOpen && m.detail.GHInlineStartRelY >= 0 && detailRelY >= m.detail.GHInlineStartRelY {
							scrollTextarea(&m.ghInlineCommentInput, delta)
						} else if delta < 0 {
							m.detail.CommitVP.LineUp(3)
						} else {
							m.detail.CommitVP.LineDown(3)
						}
					}
					return m, nil
				}
				leftW, _ := m.ghSplitWidths(mainW)
				listH := max(1, middleH-2)
				if innerX < leftW {
					if m.activeView == ViewIssues {
						m.issuesView.Offset = clamp(m.issuesView.Offset+delta, 0, max(0, len(m.filteredIssues())-listH))
					} else {
						m.prsView.Offset = clamp(m.prsView.Offset+delta, 0, max(0, len(m.filteredPRs())-listH))
					}
				} else if innerX > leftW {
					if m.ghInlineCommentOpen && m.detail.GHInlineStartRelY >= 0 && mainRelY >= m.detail.GHInlineStartRelY {
						scrollTextarea(&m.ghInlineCommentInput, delta)
					} else if delta < 0 {
						m.detail.CommitVP.LineUp(3)
					} else {
						m.detail.CommitVP.LineDown(3)
					}
				}
				return m, nil
			}
			if mainRelY < topH {
				leftW, _ := m.changesSplitWidths(effMainW)
				if innerX <= leftW {
					listH := max(1, topH-2)
					maxOff := max(0, len(m.changesView.Rows)-listH)
					m.changesView.SnapToCursor = false
					m.changesView.Offset = clamp(m.changesView.Offset+delta, 0, maxOff)
				} else {
					if delta < 0 {
						m.detail.DiffVP.LineUp(3)
					} else {
						m.detail.DiffVP.LineDown(3)
					}
				}
				return m, nil
			}
			if mainRelY > topH {
				scrollTextarea(&m.changesView.Body, delta)
			}
			return m, nil
		}
		return m, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonRight {
		m.commitsView.LastClickFromHidden = false
		return m.handleRightClick(msg)
	}

	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}

	if m.isStarBannerVisible() &&
		msg.X >= m.starBanner.BoxX1 && msg.X < m.starBanner.BoxX2 &&
		msg.Y >= m.starBanner.BoxY1 && msg.Y < m.starBanner.BoxY2 {
		for _, h := range m.starBanner.Hits {
			if msg.Y == h.Y && msg.X >= h.X1 && msg.X < h.X2 {
				return m, m.handleStarBannerAction(h.ID)
			}
		}
		return m, nil
	}

	if m.cfg != nil && !m.cfg.StarPromptDismissed {
		m.sessionClicks++
	}

	if msg.Y == 1 {
		if id := m.toolbar.hitToolbar(msg.X - 1); id != "" {
			return m, m.runToolbarAction(id)
		}
		return m, nil
	}

	if msg.Y == m.height-1 && m.toolbar.StatusBrandX1 >= 0 &&
		msg.X >= m.toolbar.StatusBrandX1 && msg.X < m.toolbar.StatusBrandX2 {
		return m, m.runToolbarAction("open_sparklegit_gh")
	}
	if m.updateCompleted && m.restartChipX1 >= 0 && msg.Y == m.restartChipY &&
		msg.X >= m.restartChipX1 && msg.X < m.restartChipX2 {
		return m, m.requestRestartCmd()
	}

	if m.isTabBarVisible() && (msg.Y == 3 || msg.Y == 4) {
		if id := m.toolbar.hitTab(msg.X - 1); id != "" {
			if id == "tab:add" {
				return m, m.openQuickLaunchModal()
			}
			if strings.HasPrefix(id, "tab_close:") {
				if idx, err := strconv.Atoi(strings.TrimPrefix(id, "tab_close:")); err == nil {
					m.hoveredTabIdx = -1
					m.openCloseTabConfirm(idx)
					return m, nil
				}
			}
			if strings.HasPrefix(id, "tab:") {
				if idx, err := strconv.Atoi(strings.TrimPrefix(id, "tab:")); err == nil {
					return m, m.switchRepoTab(idx)
				}
			}
		}
		return m, nil
	}

	contentTop := m.contentTopY()
	if msg.Y < contentTop || msg.Y > m.height-3 || msg.X < 1 || msg.X >= m.width-1 {
		return m, nil
	}

	// Non-blocking floating right-anchored AI drawer: clicks inside interact with drawer;
	// clicks outside fall through to the underlying workspace without closing the drawer.
	if m.isAIDrawerVisible() && msg.X >= m.aiChat.BoxX1 && msg.X < m.aiChat.BoxX2 && msg.Y >= m.aiChat.BoxY1 && msg.Y < m.aiChat.BoxY2 {
		m.sidebar.Filter.Blur()
		if m.aiChat.HistoryOpen && msg.X >= m.aiChat.HistBoxX1 && msg.X < m.aiChat.HistBoxX2 && msg.Y >= m.aiChat.HistBoxY1 && msg.Y < m.aiChat.HistBoxY2 {
			m.focus = FocusAI
			if msg.Y >= m.aiChat.HistListY && msg.Y < m.aiChat.HistListY+m.aiChat.HistListH && len(m.aiChat.Sessions) > 0 {
				if msg.X >= m.aiChat.HistSBX {
					m.draggingScrollbar = "ai_history"
					m.applyScrollbarDrag("ai_history", msg.Y, middleH, topH, detailH)
					return m, nil
				}
				idx := m.aiChat.HistoryOffset + (msg.Y - m.aiChat.HistListY)
				m.loadAISession(idx)
			}
			if m.aiChat.Loading || m.aiChat.RunningCmd {
				return m, nil
			}
			return m, m.aiChat.Input.Focus()
		}
		panelRelX := msg.X - m.aiChat.ScreenX
		panelRelY := msg.Y - m.aiChat.ScreenY
		if panelRelX >= 0 && panelRelX < m.aiChat.PaneW && panelRelY >= 0 && panelRelY < m.aiChat.PaneH {
			return m, m.handleAIPanelClick(panelRelX, panelRelY, m.aiChat.PaneW, msg.Y, m.aiChat.PaneH)
		}
		m.aiChat.HistoryOpen = false
		m.focus = FocusAI
		return m, m.aiChat.Input.Focus()
	}
	if m.aiChat.HistoryOpen {
		m.aiChat.HistoryOpen = false
	}
	m.aiChat.Input.Blur()
	m.ghInlineCommentInput.Blur()
	m.filesView.SearchInput.Blur()

	// Start sidebar drag-resize on exact vertical divider column (col 1+sidebarW)
	if m.sidebarVisible && msg.X == sidebarW+1 {
		m.resizingSidebar = true
		return m, nil
	}

	// Left Sidebar clicks & scrollbar drag
	if m.sidebarVisible && msg.X < 1+sidebarW {
		m.focus = FocusSidebar
		m.aiChat.Input.Blur()
		row := msg.Y - contentTop
		syncTop := m.sidebar.SyncTopY
		syncBot := m.sidebar.SyncBotY
		if syncTop < 0 {
			syncTop, syncBot = 0, 2
		}
		if row >= syncTop && row <= syncBot {
			m.sidebar.Filter.Blur()
			switch m.sidebar.hitSync(msg.X - 1) {
			case "sb:fetch":
				return m, m.runToolbarAction("fetch")
			case "sb:pull":
				return m, m.runToolbarAction("pull")
			case "sb:push":
				return m, m.runToolbarAction("push")
			}
			return m, nil
		}
		segY := m.sidebar.SegY
		if segY < 0 {
			segY = 4
		}
		if row == segY {
			m.sidebar.Filter.Blur()
			switch m.sidebar.hitSegment(msg.X - 1) {
			case "seg:git":
				return m, m.setSidebarMode(sidebarModeGit)
			case "seg:files":
				return m, m.setSidebarMode(sidebarModeFiles)
			}
			return m, nil
		}
		if m.sidebar.Mode == sidebarModeGit && m.sidebar.RefsBotTab == 0 && m.sidebar.FilterHitY1 >= 0 && row >= m.sidebar.FilterHitY1 && row < m.sidebar.FilterHitY2 {
			cmd := m.sidebar.Filter.Focus()
			setTextInputCursorFromCol(&m.sidebar.Filter, (msg.X-1)-4)
			return m, cmd
		}
		m.sidebar.Filter.Blur()
		hdrH := m.sidebar.HeaderH
		if hdrH <= 0 {
			hdrH = 6
		}
		if row < hdrH {
			return m, nil
		}

		if m.sidebar.Mode == sidebarModeFiles {
			sbX := msg.X - 1
			if m.filesView.SearchBoxY1 >= 0 && row >= m.filesView.SearchBoxY1 && row < m.filesView.SearchBoxY2 {
				if row == m.filesView.SearchBoxY1+1 && m.filesView.SearchClearHit.ID == "files:search_clear" &&
					sbX >= m.filesView.SearchClearHit.X1 && sbX < m.filesView.SearchClearHit.X2 {
					m.clearFilesSearch()
				}
				return m, m.filesView.SearchInput.Focus()
			}
			m.filesView.SearchInput.Blur()
			if m.filesView.SearchModeRowY >= 0 && row == m.filesView.SearchModeRowY {
				if m.filesView.SearchOptsHit.ID == "files:search_opts" &&
					sbX >= m.filesView.SearchOptsHit.X1 && sbX < m.filesView.SearchOptsHit.X2 {
					m.openFilesSearchOptionsMenu(1+m.filesView.SearchOptsHit.X1, 6+row+1)
					return m, nil
				}
				switch hitFromRegions(m.filesView.SearchModeHits, sbX) {
				case "files:mode:name":
					if m.filesView.SearchMode != fileSearchName {
						m.filesView.SearchMode = fileSearchName
						return m, m.triggerFileSearchCmd()
					}
					return m, nil
				case "files:mode:grep":
					if m.filesView.SearchMode != fileSearchGrep {
						m.filesView.SearchMode = fileSearchGrep
						return m, m.triggerFileSearchCmd()
					}
					return m, nil
				}
				return m, nil
			}
			topY := max(4, m.filesView.ListTopY)
			if row < topY {
				return m, nil
			}
			bodyRow := row - topY
			if msg.X == sidebarW-1 {
				m.draggingScrollbar = "sidebar_files"
				m.applyScrollbarDrag("sidebar_files", msg.Y, middleH, topH, detailH)
				return m, nil
			}
			if msg.X == sidebarW {
				return m, nil
			}
			if m.filesSearchActive() {
				idx := m.filesView.SearchOffset + bodyRow
				if idx >= 0 && idx < len(m.filesView.SearchResults) {
					m.filesView.SearchCursor = idx
					if !m.filesListDoubleClick(true, idx) {
						return m, nil
					}
					res := m.filesView.SearchResults[idx]
					if m.aiPanelOpen && !m.isFilesAISplit() {
						m.aiPanelOpen = false
					}
					return m, m.loadFilePreviewWithLineCmd(fileTreeEntry{
						RelPath: res.RelPath,
						AbsPath: res.AbsPath,
						Name:    filepath.Base(res.RelPath),
					}, res.Line)
				}
				return m, nil
			}
			m.rebuildFileExplorer()
			idx := m.filesView.Offset + bodyRow
			if idx >= 0 && idx < len(m.filesView.Entries) {
				m.filesView.Cursor = idx
				e := m.filesView.Entries[idx]
				if e.IsDir {
					m.filesView.Expanded[e.RelPath] = !m.filesView.Expanded[e.RelPath]
					m.invalidateFileExplorer()
					m.rebuildFileExplorer()
					return m, nil
				}
				if !m.filesListDoubleClick(false, idx) {
					return m, nil
				}
				if m.aiPanelOpen && !m.isFilesAISplit() {
					m.aiPanelOpen = false
				}
				return m, m.loadFilePreviewCmd(e)
			}
			return m, nil
		}

		sbX := msg.X - 1
		if m.sidebar.SplitDivY >= 0 && row == m.sidebar.SplitDivY {
			m.resizingSidebarSplit = true
			return m, nil
		}
		if m.sidebar.NavTopY >= 0 && row >= m.sidebar.NavTopY && row < m.sidebar.NavTopY+m.sidebar.NavH {
			idx := row - m.sidebar.NavTopY
			m.sidebar.ActivePane = 0
			m.sidebar.NavCursor = idx
			if idx >= 0 && idx < len(m.sidebar.NavItems) {
				return m, m.activateSidebarItemValue(m.sidebar.NavItems[idx], true, false)
			}
			return m, nil
		}
		if row == m.sidebar.TopTabY {
			switch m.sidebar.hitTopTab(sbX) {
			case "toptab:0":
				m.sidebar.RefsTopTab = 0
				m.sidebar.ActivePane = 1
				m.sidebar.TopCursor = 0
				m.sidebar.TopOffset = 0
			case "toptab:1":
				m.sidebar.RefsTopTab = 1
				m.sidebar.ActivePane = 1
				m.sidebar.TopCursor = 0
				m.sidebar.TopOffset = 0
			case "branch:add":
				return m, m.runToolbarAction("branch")
			}
			return m, nil
		}
		if m.sidebar.TopListY >= 0 && row >= m.sidebar.TopListY && row < m.sidebar.TopListY+m.sidebar.TopListH {
			if msg.X == sidebarW-1 {
				m.draggingScrollbar = "sidebar_top"
				m.applyScrollbarDrag("sidebar_top", msg.Y, middleH, topH, detailH)
				return m, nil
			}
			if msg.X == sidebarW {
				return m, nil
			}
			m.rebuildSidebarItems()
			idx := m.sidebar.TopOffset + (row - m.sidebar.TopListY)
			if idx >= 0 && idx < len(m.sidebar.TopItems) && m.sidebar.TopItems[idx].Kind != sbEmptyHint {
				now := time.Now()
				isDouble := m.sidebar.LastClickPane == 1 && idx == m.sidebar.LastClickIdx && now.Sub(m.sidebar.LastClickTime) <= 450*time.Millisecond
				m.sidebar.LastClickPane = 1
				m.sidebar.LastClickIdx = idx
				m.sidebar.LastClickTime = now
				m.sidebar.ActivePane = 1
				m.sidebar.TopCursor = idx
				return m, m.activateSidebarItemValue(m.sidebar.TopItems[idx], true, isDouble)
			}
			return m, nil
		}
		if row == m.sidebar.BotTabY {
			switch m.sidebar.hitBotTab(sbX) {
			case "bottab:0":
				m.sidebar.RefsBotTab = 0
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = 0
				m.sidebar.BotOffset = 0
				if cmds := m.loadTagChecksCmds(25); len(cmds) > 0 {
					return m, tea.Batch(cmds...)
				}
			case "bottab:1":
				m.sidebar.RefsBotTab = 1
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = 0
				m.sidebar.BotOffset = 0
				m.sidebar.Filter.Blur()
			case "bottab:2":
				m.sidebar.RefsBotTab = 2
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = 0
				m.sidebar.BotOffset = 0
				m.sidebar.Filter.Blur()
			case "tag:add":
				return m, m.openCreateTagModal("")
			}
			return m, nil
		}
		if m.sidebar.BotListY >= 0 && row >= m.sidebar.BotListY && row < m.sidebar.BotListY+m.sidebar.BotListH {
			if msg.X == sidebarW-1 {
				m.draggingScrollbar = "sidebar_bot"
				m.applyScrollbarDrag("sidebar_bot", msg.Y, middleH, topH, detailH)
				return m, nil
			}
			if msg.X == sidebarW {
				return m, nil
			}
			m.rebuildSidebarItems()
			idx := m.sidebar.BotOffset + (row - m.sidebar.BotListY)
			if idx >= 0 && idx < len(m.sidebar.BotItems) && m.sidebar.BotItems[idx].Kind != sbEmptyHint {
				now := time.Now()
				isDouble := m.sidebar.LastClickPane == 2 && idx == m.sidebar.LastClickIdx && now.Sub(m.sidebar.LastClickTime) <= 450*time.Millisecond
				m.sidebar.LastClickPane = 2
				m.sidebar.LastClickIdx = idx
				m.sidebar.LastClickTime = now
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = idx
				return m, m.activateSidebarItemValue(m.sidebar.BotItems[idx], true, isDouble)
			}
			return m, nil
		}
		return m, nil
	}

	// Right Area (inside outer frame)
	m.sidebar.Filter.Blur()
	innerX := msg.X - rightStartX
	relY := msg.Y - contentTop
	effMainW := mainW

	if m.activeView == ViewFiles {
		m.focus = FocusMain
		previewW := m.filesPreviewWidth(effMainW)
		if innerX == previewW-2 && relY >= 2 {
			m.draggingScrollbar = "files_preview"
			m.applyScrollbarDrag("files_preview", msg.Y, middleH, topH, detailH)
		}
		return m, nil
	}

	if m.activeView == ViewCommits &&
		m.commitsView.LastClickFromHidden &&
		m.commitsView.LastClickIdx >= 0 &&
		m.commitsView.LastClickIdx < len(m.commits) &&
		time.Since(m.commitsView.LastClickTime) <= 450*time.Millisecond &&
		msg.Y == m.commitsView.LastClickY {
		dx := msg.X - m.commitsView.LastClickX
		if dx >= -1 && dx <= 1 {
			m.focus = FocusMain
			return m, m.handleCommitRowClick(m.commitsView.LastClickIdx, msg.X, msg.Y)
		}
	}
	m.commitsView.LastClickFromHidden = false

	if m.detailHidden && (m.activeView == ViewCommits || m.activeView == ViewIssues || m.activeView == ViewPullRequests) {
		m.focus = FocusMain
		if m.activeView == ViewCommits {
			return m, m.handleCommitsListClick(innerX, relY, effMainW, middleH, msg.X, msg.Y, middleH, topH, detailH)
		}
		return m, m.handleGHListClick(innerX, relY, effMainW, msg.X, msg.Y, middleH, topH, detailH)
	}

	if m.activeView == ViewCommits && !m.isHorizontalLayout() {
		leftW, rightW := m.commitsSplitWidths(mainW)
		if innerX == leftW {
			m.resizingCommitsSplit = true
			return m, nil
		}
		if innerX < leftW {
			m.focus = FocusMain
			return m, m.handleCommitsListClick(innerX, relY, leftW, middleH, msg.X, msg.Y, middleH, topH, detailH)
		}
		// Right Detail pane inside ViewCommits vertical split
		m.focus = FocusDetail
		detailInnerX := innerX - (leftW + 1)
		return m, m.handleCommitsDetailClick(detailInnerX, relY, rightW, msg.Y, middleH, topH, detailH)
	}

	if (m.activeView == ViewIssues || m.activeView == ViewPullRequests) && !m.isHorizontalLayout() {
		leftW, rightW := m.ghSplitWidths(mainW)
		if innerX == leftW {
			m.resizingGHSplit = true
			return m, nil
		}
		if innerX < leftW {
			m.focus = FocusMain
			return m, m.handleGHListClick(innerX, relY, leftW, msg.X, msg.Y, middleH, topH, detailH)
		}
		m.focus = FocusDetail
		detailInnerX := innerX - (leftW + 1)
		return m, m.handleGHDetailClick(detailInnerX, relY, rightW, msg.X, msg.Y, middleH, topH, detailH, "gh_detail")
	}

	// Start detail panel drag-resize if clicking on the horizontal hairline divider at relY == topH
	if relY == topH {
		m.resizingDetail = true
		return m, nil
	}

	if relY < topH {
		m.focus = FocusMain
		switch m.activeView {
		case ViewCommits:
			return m, m.handleCommitsListClick(innerX, relY, effMainW, topH, msg.X, msg.Y, middleH, topH, detailH)
		case ViewIssues, ViewPullRequests:
			return m, m.handleGHListClick(innerX, relY, effMainW, msg.X, msg.Y, middleH, topH, detailH)
		case ViewLocalChanges:
			leftW, _ := m.changesSplitWidths(effMainW)
			// Vertical divider drag between Changed Files and Working Diff
			if innerX == leftW {
				m.resizingChangesSplit = true
				return m, nil
			}
			if relY == 0 && innerX < leftW {
				switch hitFromRegions(m.changesView.SegHits, innerX) {
				case "changes:seg:0":
					m.changesView.ActiveTab = 0
					m.changesView.Cursor = 0
					m.changesView.Offset = 0
					m.rebuildChangeRows()
					if row := m.selectedChangeRow(); row != nil {
						return m, m.loadWorkingDiffCmd(row.File.Path, row.Staged)
					}
					m.detail.DiffTitle = ""
					m.detail.RawDiff = ""
					m.detail.DiffVP.SetContent("")
				case "changes:seg:1":
					m.changesView.ActiveTab = 1
					m.changesView.Cursor = 0
					m.changesView.Offset = 0
					m.rebuildChangeRows()
					if row := m.selectedChangeRow(); row != nil {
						return m, m.loadWorkingDiffCmd(row.File.Path, row.Staged)
					}
					m.detail.DiffTitle = ""
					m.detail.RawDiff = ""
					m.detail.DiffVP.SetContent("")
				}
				return m, nil
			}
			innerY := relY - 2
			if innerY < 0 {
				return m, nil
			}
			if innerX < leftW {
				if innerX == leftW-2 {
					m.draggingScrollbar = "changes"
					m.applyScrollbarDrag("changes", msg.Y, middleH, topH, detailH)
					return m, nil
				}
				if innerX == leftW-1 {
					return m, nil
				}
				m.changesView.SubFocus = changesFocusFiles
				m.changesView.Subject.Blur()
				m.changesView.Body.Blur()
				idx := m.changesView.Offset + innerY
				if idx >= 0 && idx < len(m.changesView.Rows) {
					prevCursor := m.changesView.Cursor
					if msg.Shift {
						anchor := m.changesView.SelectionAnchor
						if anchor < 0 || anchor >= len(m.changesView.Rows) {
							anchor = clamp(prevCursor, 0, len(m.changesView.Rows)-1)
						}
						m.selectChangeRange(anchor, idx)
						m.changesView.LastClickIdx = idx
						m.changesView.LastClickTime = time.Time{}
						if r := m.selectedChangeEntry(); r != nil && !r.IsDir {
							return m, m.loadWorkingDiffCmd(r.File.Path, r.Staged)
						}
						return m, nil
					}
					if msg.Ctrl {
						m.toggleChangeSelection(idx, prevCursor)
						m.changesView.LastClickIdx = idx
						m.changesView.LastClickTime = time.Time{}
						if r := m.selectedChangeEntry(); r != nil && !r.IsDir {
							return m, m.loadWorkingDiffCmd(r.File.Path, r.Staged)
						}
						return m, nil
					}
					m.clearChangeSelection()
					m.changesView.SelectionAnchor = idx
					now := time.Now()
					isDouble := idx == m.changesView.LastClickIdx && now.Sub(m.changesView.LastClickTime) <= 450*time.Millisecond
					m.changesView.LastClickIdx = idx
					m.changesView.LastClickTime = now
					m.changesView.Cursor = idx
					if r := m.selectedChangeEntry(); r != nil {
						if r.IsDir {
							if m.changesView.Expanded == nil {
								m.changesView.Expanded = make(map[string]bool)
							}
							m.changesView.Expanded[r.FullPath] = !m.changesView.Expanded[r.FullPath]
							m.invalidateChangeRows()
							m.rebuildChangeRows()
							return m, nil
						}
						if isDouble {
							return m, m.openWorkingSideBySideCmd(r.File.Path, r.Staged)
						}
						return m, m.loadWorkingDiffCmd(r.File.Path, r.Staged)
					}
				}
			} else if innerX == effMainW-2 {
				m.draggingScrollbar = "working_diff"
				m.applyScrollbarDrag("working_diff", msg.Y, middleH, topH, detailH)
				return m, nil
			}
		}
		return m, nil
	}

	// Detail Panel clicks & scrollbar drag (horizontal divider at relY == topH, detail rows start at relY == topH+1)
	m.focus = FocusDetail
	detailInnerY := relY - (topH + 1)
	if m.activeView == ViewLocalChanges {
		formY := detailInnerY - 2
		if formY < 0 {
			return m, nil
		}
		if m.isCommitComposerBusy() {
			if formY == m.changesView.StashBtnY && innerX >= m.changesView.StashBtnX && innerX < m.changesView.StashBtnX+m.changesView.StashBtnW {
				return m, m.runToolbarAction("stash")
			}
			return m, nil
		}
		if formY == m.changesView.CommitBtnY && innerX >= m.changesView.CommitBtnX && innerX < m.changesView.CommitBtnX+m.changesView.CommitBtnW {
			return m, m.submitCommit()
		}
		if formY == m.changesView.ClearBtnY && innerX >= m.changesView.ClearBtnX && innerX < m.changesView.ClearBtnX+m.changesView.ClearBtnW {
			m.clearCommitComposer()
			return m, nil
		}
		if formY == m.changesView.AIBtnY && innerX >= m.changesView.AIBtnX && innerX < m.changesView.AIBtnX+m.changesView.AIBtnW {
			return m, m.triggerAIGenerateCommit()
		}
		if formY == m.changesView.AmendBtnY && innerX >= m.changesView.AmendBtnX && innerX < m.changesView.AmendBtnX+m.changesView.AmendBtnW {
			m.toggleAmendMode()
			return m, nil
		}
		if formY == m.changesView.StashBtnY && innerX >= m.changesView.StashBtnX && innerX < m.changesView.StashBtnX+m.changesView.StashBtnW {
			return m, m.runToolbarAction("stash")
		}
		if formY <= 2 {
			m.changesView.SubFocus = changesFocusSubject
			m.changesView.Body.Blur()
			cmd := m.changesView.Subject.Focus()
			setTextInputCursorFromCol(&m.changesView.Subject, innerX-3)
			return m, cmd
		}
		m.changesView.SubFocus = changesFocusBody
		m.changesView.Subject.Blur()
		cmd := m.changesView.Body.Focus()
		setTextareaCursorFromPos(&m.changesView.Body, formY-4, innerX-3)
		return m, cmd
	}
	if m.activeView == ViewCommits {
		return m, m.handleCommitsDetailClick(innerX, detailInnerY, effMainW, msg.Y, middleH, topH, detailH)
	}
	if m.activeView == ViewIssues || m.activeView == ViewPullRequests {
		return m, m.handleGHDetailClick(innerX, detailInnerY, effMainW, msg.X, msg.Y, middleH, topH, detailH, "detail")
	}
	if innerX == effMainW-2 && detailInnerY >= 2 {
		m.draggingScrollbar = "detail"
		m.applyScrollbarDrag("detail", msg.Y, middleH, topH, detailH)
		return m, nil
	}
	return m, nil
}

func (m *App) handleCommitsListClick(innerX, relY, paneW, paneH, screenX, mouseY, middleH, topH, detailH int) tea.Cmd {
	if innerX == paneW-2 && paneH > 0 {
		m.draggingScrollbar = "commits"
		m.applyScrollbarDrag("commits", mouseY, middleH, topH, detailH)
		return nil
	}
	if innerX == paneW-1 {
		return nil
	}
	if cmd, ok := m.hitTagOverflowDropdown(innerX, relY, screenX, mouseY); ok {
		return cmd
	}
	m.rebuildCommitVisualRows()
	vIdx := m.commitsView.Offset + relY
	if vIdx >= 0 && vIdx < len(m.commitsView.VisualRows) {
		cIdx := m.commitsView.VisualRows[vIdx].CommitIdx
		if cIdx >= 0 && cIdx < len(m.commits) {
			return m.handleCommitRowClick(cIdx, screenX, mouseY)
		}
	}
	return nil
}

func (m *App) handleGHListClick(innerX, relY, paneW, screenX, mouseY, middleH, topH, detailH int) tea.Cmd {
	if relY == 0 {
		if cmd, ok := m.handleGHListHeaderClick(innerX, screenX, mouseY); ok {
			return cmd
		}
		return nil
	}
	innerY := relY - 2
	if innerY < 0 {
		return nil
	}
	if innerX == paneW-2 {
		if m.activeView == ViewIssues {
			m.draggingScrollbar = "issues"
			m.applyScrollbarDrag("issues", mouseY, middleH, topH, detailH)
		} else {
			m.draggingScrollbar = "prs"
			m.applyScrollbarDrag("prs", mouseY, middleH, topH, detailH)
		}
		return nil
	}
	if innerX == paneW-1 {
		return nil
	}
	if m.activeView == ViewIssues {
		if cmd, ok := m.hitGHLabelBadge(false, innerX, relY, screenX, mouseY); ok {
			return cmd
		}
		items := m.filteredIssues()
		idx := m.issuesView.Offset + innerY
		if idx >= 0 && idx < len(items) {
			return m.handleIssueRowClick(idx, relY, innerX)
		}
		return nil
	}
	if cmd, ok := m.hitGHLabelBadge(true, innerX, relY, screenX, mouseY); ok {
		return cmd
	}
	items := m.filteredPRs()
	idx := m.prsView.Offset + innerY
	if idx >= 0 && idx < len(items) {
		return m.handlePRRowClick(idx, relY, innerX)
	}
	return nil
}

func (m *App) copyGHNumber(numStr string) tea.Cmd {
	if numStr == "" {
		return nil
	}
	tag := "#" + numStr
	if err := copyToClipboard(tag); err != nil {
		m.statusErr = err.Error()
		return nil
	}
	var msg string
	if m.lang == "ko" {
		msg = tag + " 복사됨"
	} else {
		msg = "Copied " + tag
	}
	m.statusMsg = msg
	return m.showToast(msg)
}

func (m *App) copyGHNumberTooltip(numStr string) string {
	if numStr == "" {
		return ""
	}
	if m.lang == "ko" {
		return "클릭하여 #" + numStr + " 복사"
	}
	return "Click to copy #" + numStr
}

func (m *App) copyGHNumberWithStateTooltip(numStr, state string) string {
	base := m.copyGHNumberTooltip(numStr)
	if base == "" {
		return ""
	}
	stateLbl := ""
	switch strings.ToLower(state) {
	case "open":
		stateLbl = m.tr.StateOpen
	case "closed":
		stateLbl = m.tr.StateClosed
	case "merged":
		if m.lang == "ko" {
			stateLbl = "병합됨"
		} else {
			stateLbl = "Merged"
		}
	case "draft":
		stateLbl = m.tr.StateDraft
	}
	if stateLbl == "" {
		return base
	}
	return stateLbl + " · " + base
}

func (m *App) handleGHDetailClick(detailInnerX, detailInnerY, paneW, screenX, mouseY, middleH, topH, detailH int, sbName string) tea.Cmd {
	if m.ghInlineCommentOpen && m.detail.GHInlineStartRelY >= 0 && detailInnerY >= m.detail.GHInlineStartRelY {
		if detailInnerY == m.detail.GHInlineFooterRelY {
			if detailInnerX >= m.detail.GHInlineCancelHit.X1 && detailInnerX < m.detail.GHInlineCancelHit.X2 {
				m.closeInlineGHComment(true)
				return nil
			}
			if detailInnerX >= m.detail.GHInlineSubmitHit.X1 && detailInnerX < m.detail.GHInlineSubmitHit.X2 {
				return m.submitInlineGHComment()
			}
		}
		m.focus = FocusGHComment
		if m.ghInlineCommentSubmitting {
			return nil
		}
		cmd := m.ghInlineCommentInput.Focus()
		setTextareaCursorFromPos(&m.ghInlineCommentInput, detailInnerY-(m.detail.GHInlineStartRelY+2), detailInnerX-3)
		return cmd
	}
	if detailInnerY == 0 {
		id := hitFromRegions(m.detail.GHHeaderHits, detailInnerX)
		if strings.HasPrefix(id, "gh:copy_number:") {
			return m.copyGHNumber(strings.TrimPrefix(id, "gh:copy_number:"))
		}
		if m.handleDetailHeaderControlAction(id) {
			return nil
		}
		switch id {
		case "gh:change_state":
			m.openGHItemStateDropdown(screenX, mouseY)
			return nil
		case "gh:edit_item":
			return m.openEditGHItemModal()
		case "gh:comment_item":
			return m.openCommentModal()
		case "gh:open_item":
			return m.openCurrentInBrowser()
		case "gh:title_tooltip":
			return nil
		}
		return nil
	}
	if detailInnerY < 2 {
		return nil
	}
	if detailInnerX == paneW-2 {
		m.draggingScrollbar = sbName
		m.applyScrollbarDrag(sbName, mouseY, middleH, topH, detailH)
		return nil
	}
	if detailInnerX >= paneW-1 {
		return nil
	}
	lineIdx := m.detail.CommitVP.YOffset + (detailInnerY - 2)
	if h := m.detail.GHStateBadgeHit; h != nil && lineIdx == h.Line && detailInnerX >= h.X1 && detailInnerX < h.X2 {
		m.openGHItemStateDropdown(screenX, mouseY)
		return nil
	}
	for _, lh := range m.detail.GHLabelHits {
		if lineIdx == lh.Line && detailInnerX >= lh.X1 && detailInnerX < lh.X2 {
			return m.toggleGHLabelFilter(m.activeView == ViewPullRequests, lh.Label)
		}
	}
	if h := m.detail.GHOpenURLHit; h != nil && lineIdx == h.Line && detailInnerX >= h.X1 && detailInnerX < h.X2 {
		if err := github.OpenBrowser(h.URL); err != nil {
			m.statusErr = err.Error()
		} else {
			m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, h.URL)
		}
		return nil
	}
	if h := m.detail.GHCopyURLHit; h != nil && lineIdx == h.Line && detailInnerX >= h.X1 && detailInnerX < h.X2 {
		if err := copyToClipboard(h.URL); err != nil {
			m.statusErr = err.Error()
			return nil
		}
		var msg string
		if m.lang == "ko" {
			msg = "URL 복사됨"
			m.statusMsg = "URL 복사됨: " + h.URL
		} else {
			msg = "Copied URL"
			m.statusMsg = "Copied URL: " + h.URL
		}
		return m.showToast(msg)
	}
	if m.detail.GHCommentBtnLine >= 0 && lineIdx == m.detail.GHCommentBtnLine &&
		detailInnerX >= m.detail.GHCommentBtnX1 && detailInnerX < m.detail.GHCommentBtnX2 {
		return m.openCommentModal()
	}
	for _, ch := range m.detail.GHCommitHits {
		if lineIdx == ch.Line && detailInnerX >= ch.X1 && detailInnerX < ch.X2 {
			return m.jumpToCommitFromGH(ch.Hash)
		}
	}
	for _, h := range m.detail.DetailLineHits[lineIdx] {
		if detailInnerX >= h.X1 && detailInnerX < h.X2 {
			if h.IsImage && h.URL != "" {
				return m.handleGHImageClick(h.URL)
			}
			if h.URL != "" {
				if err := github.OpenBrowser(h.URL); err != nil {
					m.statusErr = err.Error()
				} else {
					m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, h.URL)
				}
				return nil
			}
		}
	}
	if imgURL := m.detail.DetailImageLines[lineIdx]; imgURL != "" {
		return m.handleGHImageClick(imgURL)
	}
	if u := m.detail.DetailLineURL[lineIdx]; u != "" {
		if err := github.OpenBrowser(u); err != nil {
			m.statusErr = err.Error()
		} else {
			m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, u)
		}
	}
	return nil
}

func (m *App) openImagePreviewModal(imgURL, title string) tea.Cmd {
	imgURL = strings.TrimSpace(imgURL)
	if imgURL == "" {
		return nil
	}
	if handled, cmd := m.requestNativeModal("image", imgURL, title); handled {
		return cmd
	}
	m.closeModal()
	m.imageModalGen++
	gen := m.imageModalGen
	if strings.TrimSpace(title) == "" {
		title = "Image Preview"
		if m.lang == "ko" {
			title = "이미지 미리보기"
		}
	}
	m.modal.Kind = ModalImagePreview
	m.modal.ImagePreview = imagePreviewState{
		URL:       imgURL,
		Title:     title,
		Loading:   true,
		RequestID: gen,
	}
	innerW := m.modalInnerWidthForKind()
	innerH := clamp((m.height*86)/100-4, 12, max(12, m.height-6))
	maxCols := max(8, max(8, innerW-2)-4)
	maxRows := max(4, max(4, innerH-4)-2)
	ghToken := ""
	if m.cfg != nil {
		ghToken = m.cfg.GitHub.AccessToken
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), imageFetchTimeout+time.Second)
		defer cancel()
		rendered, err := RenderImageFromURL(ctx, imgURL, ghToken, maxCols, maxRows)
		return modalImageRenderedMsg{gen: gen, url: imgURL, maxCols: maxCols, maxRows: maxRows, rendered: rendered, err: err}
	}
}

func (m *App) handleGHImageClick(imgURL string) tea.Cmd {
	now := time.Now()
	isDouble := m.detail.LastImgClickURL == imgURL && !m.detail.LastImgClickTime.IsZero() && now.Sub(m.detail.LastImgClickTime) < 450*time.Millisecond
	if isDouble {
		m.detail.LastImgClickURL = ""
		m.detail.LastImgClickTime = time.Time{}
		return m.openImagePreviewModal(imgURL, "")
	}
	m.detail.LastImgClickURL = imgURL
	m.detail.LastImgClickTime = now
	return nil
}

func (m *App) jumpToCommitFromGH(hash string) tea.Cmd {
	m.sidebar.Mode = sidebarModeGit
	m.sidebar.ActivePane = 0
	m.sidebar.NavCursor = 0
	m.activeView = ViewCommits
	m.focus = FocusMain
	m.persistActiveViewState(true)
	return m.scrollToCommitHash(hash, "")
}

func (m *App) openGHStateDropdown(isPR bool, screenX, screenY int) {
	cur := m.issuesView.State
	if isPR {
		cur = m.prsView.State
	}
	states := []string{"open", "closed", "all"}
	items := make([]contextMenuItem, 0, len(states))
	for _, st := range states {
		prefix := "  "
		if cur == st {
			prefix = "✓ "
		}
		icon := "●"
		col := ColorGreen
		switch st {
		case "closed":
			col = ColorPurple
		case "all":
			icon = "○"
			col = ColorTextMuted
		}
		items = append(items, contextMenuItem{
			Label:   prefix + m.stateFilterLabel(st),
			Icon:    icon,
			Color:   col,
			Action:  "gh_set_state",
			Payload: st,
			Flag:    isPR,
		})
	}
	m.openContextMenu(screenX, screenY+1, items)
}

func (m *App) openGHItemStateDropdown(screenX, screenY int) {
	isPR := m.activeView == ViewPullRequests
	var number int
	var curState, curStatusID string
	if isPR {
		pr := m.selectedPR()
		if pr == nil || strings.EqualFold(pr.State, "merged") {
			return
		}
		number = pr.Number
		curState = strings.ToLower(pr.State)
		if pr.PlanningStatus != nil {
			curStatusID = pr.PlanningStatus.ID
		}
	} else {
		iss := m.selectedIssue()
		if iss == nil {
			return
		}
		number = iss.Number
		curState = strings.ToLower(iss.State)
		if iss.PlanningStatus != nil {
			curStatusID = iss.PlanningStatus.ID
		}
	}
	if len(m.planningStatuses) > 0 {
		items := make([]contextMenuItem, 0, len(m.planningStatuses))
		for _, st := range m.planningStatuses {
			prefix := "  "
			if curStatusID != "" && curStatusID == st.ID {
				prefix = "✓ "
			}
			icon, col := planningStatusMenuVisual(st)
			statusName := m.planningStatusLabel(&st)
			if strings.TrimSpace(statusName) == "" {
				statusName = localizePlanningStatusName(m.tr.Lang, st.Category.Name)
			}
			label := prefix + statusName
			items = append(items, contextMenuItem{
				Label:    label,
				Icon:     icon,
				Color:    col,
				Shortcut: "",
				Action:   "gh_change_item_status",
				Payload:  st.ID,
				Payload2: statusName,
				Flag:     isPR,
				Index:    number,
			})
		}
		m.openContextMenu(screenX, screenY+1, items)
		return
	}
	if curState != "closed" {
		curState = "open"
	}
	states := []string{"open", "closed"}
	items := make([]contextMenuItem, 0, len(states))
	for _, st := range states {
		prefix := "  "
		if curState == st {
			prefix = "✓ "
		}
		icon := "●"
		col := ColorGreen
		if st == "closed" {
			col = ColorPurple
		}
		items = append(items, contextMenuItem{
			Label:   prefix + m.stateFilterLabel(st),
			Icon:    icon,
			Color:   col,
			Action:  "gh_change_item_state",
			Payload: st,
			Flag:    isPR,
			Index:   number,
		})
	}
	m.openContextMenu(screenX, screenY+1, items)
}

func (m *App) openDuplicateIssuePrompt(number int, statusID, statusName string) tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalDuplicateIssue
	m.modal.DuplicateTargetNumber = number
	m.modal.DuplicateStatusID = statusID
	m.modal.DuplicateStatusName = statusName
	m.modal.DuplicateIssueInput.SetValue("")
	return m.modal.DuplicateIssueInput.Focus()
}

func (m *App) submitDuplicateIssue() tea.Cmd {
	if m.modalActionBusy() {
		return nil
	}
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.modal.DuplicateIssueInput.Value()), "#"))
	dupNum, err := strconv.Atoi(raw)
	target := m.modal.DuplicateTargetNumber
	statusID := m.modal.DuplicateStatusID
	statusName := m.modal.DuplicateStatusName
	if err != nil || dupNum <= 0 || dupNum == target {
		if m.lang == "ko" {
			m.statusErr = "올바른 중복 이슈 번호를 입력하세요"
		} else {
			m.statusErr = "Enter a valid duplicate issue number"
		}
		return nil
	}
	m.closeModal()
	m.statusErr = ""
	return m.updateGHItemPlanningStatusCmd(statusID, statusName, false, target, dupNum)
}

func (m *App) confirmGHPlanningStatusChange(isPR bool, number int, statusID, statusName string) tea.Cmd {
	statusID = strings.TrimSpace(statusID)
	if statusID == "" {
		return nil
	}
	var target *github.PlanningStatus
	for i := range m.planningStatuses {
		if m.planningStatuses[i].ID == statusID {
			st := m.planningStatuses[i]
			target = &st
			break
		}
	}
	if target == nil {
		return nil
	}
	if isPR {
		for i := range m.prs {
			if m.prs[i].Number == number && m.prs[i].PlanningStatus != nil && m.prs[i].PlanningStatus.ID == statusID {
				return nil
			}
		}
	} else {
		for i := range m.issues {
			if m.issues[i].Number == number && m.issues[i].PlanningStatus != nil && m.issues[i].PlanningStatus.ID == statusID {
				return nil
			}
		}
	}
	displayName := m.planningStatusLabel(target)
	if !isPR && strings.EqualFold(strings.TrimSpace(target.Category.Key), "duplicate") {
		name := strings.TrimSpace(statusName)
		if name == "" {
			name = displayName
		}
		return m.openDuplicateIssuePrompt(number, statusID, name)
	}
	stateLbl := strings.TrimSpace(statusName)
	if stateLbl == "" {
		stateLbl = displayName
	}
	title := "Confirm Status Change"
	msg := fmt.Sprintf("Change #%d status to '%s'?", number, stateLbl)
	switch m.tr.Lang {
	case "ko":
		title = "상태 변경 확인"
		msg = fmt.Sprintf("#%d 상태를 '%s'(으)로 변경할까요?", number, stateLbl)
	case "ja":
		title = "状態変更の確認"
		msg = fmt.Sprintf("#%d の状態を「%s」に変更しますか？", number, stateLbl)
	case "zh-CN", "zh-TW":
		title = "确认更改状态"
		msg = fmt.Sprintf("确定将 #%d 的状态更改为“%s”吗？", number, stateLbl)
	}
	m.openConfirm(title, msg, strings.EqualFold(target.Category.State, "CLOSED"), "gh_change_planning_status", statusID, stateLbl, isPR, number)
	return nil
}

func (m *App) confirmGHStateChange(isPR bool, number int, targetState string) tea.Cmd {
	targetState = strings.ToLower(strings.TrimSpace(targetState))
	if targetState != "open" && targetState != "closed" {
		return nil
	}
	curState := ""
	if isPR {
		for _, pr := range m.prs {
			if pr.Number == number {
				if strings.EqualFold(pr.State, "merged") {
					return nil
				}
				curState = strings.ToLower(pr.State)
				break
			}
		}
	} else {
		for _, iss := range m.issues {
			if iss.Number == number {
				curState = strings.ToLower(iss.State)
				break
			}
		}
	}
	if curState == targetState {
		return nil
	}
	stateLbl := m.stateFilterLabel(targetState)
	title := "Confirm State Change"
	msg := fmt.Sprintf("Change #%d state to %s?", number, stateLbl)
	switch m.tr.Lang {
	case "ko":
		title = "상태 변경 확인"
		msg = fmt.Sprintf("#%d 상태를 '%s'(으)로 변경할까요?", number, stateLbl)
	case "ja":
		title = "状態変更の確認"
		msg = fmt.Sprintf("#%d の状態を「%s」に変更しますか？", number, stateLbl)
	case "zh-CN", "zh-TW":
		title = "确认更改状态"
		msg = fmt.Sprintf("确定将 #%d 的状态更改为“%s”吗？", number, stateLbl)
	}
	m.openConfirm(title, msg, targetState == "closed", "gh_change_state", targetState, "", isPR, number)
	return nil
}

func (m *App) handleGHListHeaderClick(innerX, screenX, screenY int) (tea.Cmd, bool) {
	if m.activeView == ViewIssues {
		switch hitFromRegions(m.issuesView.HeaderHits, innerX) {
		case "issues:state_menu":
			m.openGHStateDropdown(false, screenX, screenY)
			return nil, true
		case "issues:label_menu":
			m.openGHLabelDropdown(false, screenX, screenY)
			return nil, true
		case "issue:new":
			return m.openCreateIssueModal(), true
		case "issue:refresh":
			if m.ghClient == nil {
				return nil, true
			}
			m.busy = true
			m.busyAction = "refresh_issues"
			return m.loadIssuesCmd(), true
		}
	} else if m.activeView == ViewPullRequests {
		switch hitFromRegions(m.prsView.HeaderHits, innerX) {
		case "prs:state_menu":
			m.openGHStateDropdown(true, screenX, screenY)
			return nil, true
		case "prs:label_menu":
			m.openGHLabelDropdown(true, screenX, screenY)
			return nil, true
		case "pr:new":
			return m.openCreatePRModal(), true
		case "pr:refresh":
			if m.ghClient == nil {
				return nil, true
			}
			m.busy = true
			m.busyAction = "refresh_prs"
			return m.loadPRsCmd(), true
		}
	}
	return nil, false
}

func (m *App) hitTagOverflowDropdown(innerX, relY, screenX, screenY int) (tea.Cmd, bool) {
	for _, h := range m.commitsView.TagOverflowHits {
		if relY == h.Y && innerX >= h.X1 && innerX < h.X2 {
			var cmds []tea.Cmd
			if cmd := m.selectCommitCmd(h.CommitIdx); cmd != nil {
				cmds = append(cmds, cmd)
			}
			items := make([]contextMenuItem, 0, len(h.Tags))
			for _, tag := range h.Tags {
				items = append(items, contextMenuItem{
					Label:   "◇ " + tag,
					Action:  "checkout",
					Payload: tag,
				})
			}
			if len(items) > 0 {
				m.openContextMenu(screenX, screenY+1, items)
				m.contextMenu.BorderColor = ColorBadgeTagFg
			}
			return tea.Batch(cmds...), true
		}
	}
	return nil, false
}

func (m *App) scrollCommitsDetailWheel(detailRelY, delta int) {
	if detailRelY < 2 {
		return
	}
	switch m.detail.ActiveTab {
	case DetailTabCommit:
		if delta < 0 {
			m.detail.CommitVP.LineUp(3)
		} else {
			m.detail.CommitVP.LineDown(3)
		}
	case DetailTabChangedFiles:
		m.detail.ChangedOffset = clamp(m.detail.ChangedOffset+delta, 0, max(0, len(m.detail.ChangedFlat)-1))
	case DetailTabFileTree:
		m.detail.TreeOffset = clamp(m.detail.TreeOffset+delta, 0, max(0, len(m.detail.TreeFlat)-1))
	case DetailTabCI:
		m.detail.CIOffset = clamp(m.detail.CIOffset+delta, 0, max(0, m.detail.CITotalLines-1))
	}
}

func (m *App) handleCommitsDetailClick(detailInnerX, detailInnerY, paneW, mouseY, middleH, topH, detailH int) tea.Cmd {
	if detailInnerY == 0 {
		if id := m.detail.hitTab(detailInnerX); id != "" {
			switch id {
			case "detail:commit":
				m.detail.ActiveTab = DetailTabCommit
			case "detail:changed_files":
				m.detail.ActiveTab = DetailTabChangedFiles
			case "detail:tree":
				m.detail.ActiveTab = DetailTabFileTree
			case "detail:ci":
				m.detail.ActiveTab = DetailTabCI
				return m.ensureSelectedCommitCheckRunsCmd()
			case "detail:toggle_layout", "detail:close":
				m.handleDetailHeaderControlAction(id)
			}
		}
		return nil
	}
	if detailInnerY < 2 {
		return nil
	}
	bodyRelY := detailInnerY - 2

	switch m.detail.ActiveTab {
	case DetailTabCommit:
		if detailInnerX == paneW-2 {
			m.draggingScrollbar = "commits_detail"
			m.applyScrollbarDrag("commits_detail", mouseY, middleH, topH, detailH)
			return nil
		}
		if detailInnerX >= paneW-1 {
			return nil
		}
		if m.detail.CommitStatsLineIdx >= 0 && len(m.commitFiles) > 0 && m.detail.CommitVP.YOffset+bodyRelY == m.detail.CommitStatsLineIdx {
			m.detail.ActiveTab = DetailTabChangedFiles
		}
	case DetailTabChangedFiles:
		if detailInnerX == paneW-2 {
			m.draggingScrollbar = "commits_detail"
			m.applyScrollbarDrag("commits_detail", mouseY, middleH, topH, detailH)
			return nil
		}
		if detailInnerX >= paneW-1 {
			return nil
		}
		idx := m.detail.ChangedOffset + bodyRelY
		if idx >= 0 && idx < len(m.detail.ChangedFlat) {
			now := time.Now()
			isDouble := idx == m.detail.ChangedLastClickIdx && now.Sub(m.detail.ChangedLastClickTime) <= 450*time.Millisecond
			m.detail.ChangedLastClickIdx = idx
			m.detail.ChangedLastClickTime = now
			m.detail.ChangedCursor = idx
			it := m.detail.ChangedFlat[idx]
			if it.IsDir {
				m.detail.ChangedExpanded[it.FullPath] = !m.detail.ChangedExpanded[it.FullPath]
				m.detail.rebuildChangedFlat()
				return nil
			}
			if isDouble {
				if cm := m.selectedCommit(); cm != nil {
					return m.openCommitFileSideBySideCmd(cm.Hash, it.FullPath)
				}
			}
		}
	case DetailTabFileTree:
		if detailInnerX == paneW-2 {
			m.draggingScrollbar = "commits_detail"
			m.applyScrollbarDrag("commits_detail", mouseY, middleH, topH, detailH)
			return nil
		}
		if detailInnerX >= paneW-1 {
			return nil
		}
		idx := m.detail.TreeOffset + bodyRelY
		if idx >= 0 && idx < len(m.detail.TreeFlat) {
			now := time.Now()
			isDouble := idx == m.detail.TreeLastClickIdx && now.Sub(m.detail.TreeLastClickTime) <= 450*time.Millisecond
			m.detail.TreeLastClickIdx = idx
			m.detail.TreeLastClickTime = now
			m.detail.TreeCursor = idx
			it := m.detail.TreeFlat[idx]
			if it.IsDir {
				m.detail.TreeExpanded[it.FullPath] = !m.detail.TreeExpanded[it.FullPath]
				m.detail.rebuildFlatTree()
				return nil
			}
			if isDouble {
				if cm := m.selectedCommit(); cm != nil {
					return m.openCommitTreeFilePreviewCmd(cm.Hash, it.FullPath)
				}
			}
		}
	case DetailTabCI:
		if detailInnerX == paneW-2 {
			m.draggingScrollbar = "commits_detail"
			m.applyScrollbarDrag("commits_detail", mouseY, middleH, topH, detailH)
			return nil
		}
		if detailInnerX >= paneW-1 {
			return nil
		}
		if bodyRelY >= 0 && bodyRelY < len(m.detail.CIRowHits) {
			rh := m.detail.CIRowHits[bodyRelY]
			if rh.RunIdx < 0 {
				return nil
			}
			if rh.OpenX1 >= 0 && detailInnerX >= rh.OpenX1 && detailInnerX < rh.OpenX2 && rh.URL != "" {
				if err := github.OpenBrowser(rh.URL); err != nil {
					m.statusErr = err.Error()
				} else {
					m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, rh.URL)
				}
				return nil
			}
			now := time.Now()
			isDouble := rh.RunIdx == m.detail.CILastClickIdx && now.Sub(m.detail.CILastClickTime) <= 450*time.Millisecond
			m.detail.CILastClickIdx = rh.RunIdx
			m.detail.CILastClickTime = now
			m.detail.CICursor = rh.RunIdx
			if isDouble && rh.URL != "" {
				if err := github.OpenBrowser(rh.URL); err != nil {
					m.statusErr = err.Error()
				} else {
					m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, rh.URL)
				}
			}
		}
	}
	return nil
}

func (m *App) applyScrollbarDrag(target string, mouseY, middleH, topH, detailH int) {
	relY := mouseY - m.contentTopY()
	switch target {
	case "sidebar_files":
		topY := max(4, m.filesView.ListTopY)
		listH := max(1, middleH-topY)
		y := clamp(relY-topY, 0, listH-1)
		if m.filesSearchActive() {
			maxOff := max(0, len(m.filesView.SearchResults)-listH)
			m.filesView.SearchOffset = (y * maxOff) / max(1, listH-1)
		} else {
			maxOff := max(0, len(m.filesView.Entries)-listH)
			m.filesView.Offset = (y * maxOff) / max(1, listH-1)
		}
	case "sidebar_top":
		listH := max(1, m.sidebar.TopListH)
		y := clamp(relY-m.sidebar.TopListY, 0, listH-1)
		maxOff := max(0, len(m.sidebar.TopItems)-listH)
		m.sidebar.TopOffset = (y * maxOff) / max(1, listH-1)
	case "sidebar_bot":
		listH := max(1, m.sidebar.BotListH)
		y := clamp(relY-m.sidebar.BotListY, 0, listH-1)
		maxOff := max(0, len(m.sidebar.BotItems)-listH)
		m.sidebar.BotOffset = (y * maxOff) / max(1, listH-1)
	case "files_preview":
		bodyH := max(1, middleH-2)
		y := clamp(relY-2, 0, bodyH-1)
		maxOff := max(0, m.detail.DiffVP.TotalLineCount()-bodyH)
		m.detail.DiffVP.SetYOffset((y * maxOff) / max(1, bodyH-1))
	case "commits":
		paneH := middleH
		if !m.detailHidden && m.isHorizontalLayout() {
			paneH = topH
		}
		m.rebuildCommitVisualRows()
		if paneH > 1 {
			y := clamp(relY, 0, paneH-1)
			maxOff := max(0, len(m.commitsView.VisualRows)-paneH)
			m.commitsView.Offset = (y * maxOff) / max(1, paneH-1)
		}
	case "commits_detail":
		paneH := middleH
		baseStart := 2
		if m.isHorizontalLayout() {
			paneH = detailH
			baseStart = topH + 1 + 2
		}
		bodyH := max(1, paneH-2)
		y := clamp(relY-baseStart, 0, bodyH-1)
		switch m.detail.ActiveTab {
		case DetailTabCommit:
			maxOff := max(0, m.detail.CommitVP.TotalLineCount()-bodyH)
			m.detail.CommitVP.SetYOffset((y * maxOff) / max(1, bodyH-1))
		case DetailTabChangedFiles:
			maxOff := max(0, len(m.detail.ChangedFlat)-bodyH)
			m.detail.ChangedOffset = (y * maxOff) / max(1, bodyH-1)
		case DetailTabFileTree:
			maxOff := max(0, len(m.detail.TreeFlat)-bodyH)
			m.detail.TreeOffset = (y * maxOff) / max(1, bodyH-1)
		case DetailTabCI:
			maxOff := max(0, m.detail.CITotalLines-bodyH)
			m.detail.CIOffset = (y * maxOff) / max(1, bodyH-1)
		}
	case "prs":
		paneH := middleH
		if !m.detailHidden && m.isHorizontalLayout() {
			paneH = topH
		}
		listH := max(1, paneH-2)
		y := clamp(relY-2, 0, listH-1)
		maxOff := max(0, len(m.filteredPRs())-listH)
		m.prsView.Offset = (y * maxOff) / max(1, listH-1)
	case "issues":
		paneH := middleH
		if !m.detailHidden && m.isHorizontalLayout() {
			paneH = topH
		}
		listH := max(1, paneH-2)
		y := clamp(relY-2, 0, listH-1)
		maxOff := max(0, len(m.filteredIssues())-listH)
		m.issuesView.Offset = (y * maxOff) / max(1, listH-1)
	case "gh_detail":
		bodyH := max(1, middleH-2)
		y := clamp(relY-2, 0, bodyH-1)
		maxOff := max(0, m.detail.CommitVP.TotalLineCount()-bodyH)
		m.detail.CommitVP.SetYOffset((y * maxOff) / max(1, bodyH-1))
	case "changes":
		listH := max(1, topH-2)
		y := clamp(relY-2, 0, listH-1)
		maxOff := max(0, len(m.changesView.Rows)-listH)
		m.changesView.Offset = (y * maxOff) / max(1, listH-1)
	case "working_diff":
		listH := max(1, topH-2)
		y := clamp(relY-2, 0, listH-1)
		maxOff := max(0, m.detail.DiffVP.TotalLineCount()-listH)
		m.detail.DiffVP.SetYOffset((y * maxOff) / max(1, listH-1))
	case "detail":
		bodyH := max(1, detailH-2)
		y := clamp(relY-(topH+1)-2, 0, bodyH-1)
		if m.activeView == ViewIssues || m.activeView == ViewPullRequests {
			maxOff := max(0, m.detail.CommitVP.TotalLineCount()-bodyH)
			m.detail.CommitVP.SetYOffset((y * maxOff) / max(1, bodyH-1))
		} else if m.activeView == ViewLocalChanges || m.activeView == ViewFiles {
			maxOff := max(0, m.detail.DiffVP.TotalLineCount()-bodyH)
			m.detail.DiffVP.SetYOffset((y * maxOff) / max(1, bodyH-1))
		} else if m.detail.ActiveTab == DetailTabCommit {
			maxOff := max(0, m.detail.CommitVP.TotalLineCount()-bodyH)
			m.detail.CommitVP.SetYOffset((y * maxOff) / max(1, bodyH-1))
		} else if m.detail.ActiveTab == DetailTabChangedFiles {
			maxOff := max(0, len(m.detail.ChangedFlat)-bodyH)
			m.detail.ChangedOffset = (y * maxOff) / max(1, bodyH-1)
		} else if m.detail.ActiveTab == DetailTabFileTree {
			maxOff := max(0, len(m.detail.TreeFlat)-bodyH)
			m.detail.TreeOffset = (y * maxOff) / max(1, bodyH-1)
		} else if m.detail.ActiveTab == DetailTabCI {
			maxOff := max(0, m.detail.CITotalLines-bodyH)
			m.detail.CIOffset = (y * maxOff) / max(1, bodyH-1)
		}
	case "ai_panel":
		viewH := max(1, m.aiChat.VPHeight)
		y := clamp((mouseY-m.aiChat.ScreenY)-m.aiChat.VPTopY, 0, viewH-1)
		maxOff := max(0, m.aiChat.VP.TotalLineCount()-viewH)
		m.aiChat.VP.SetYOffset((y * maxOff) / max(1, viewH-1))
	case "ai_history":
		viewH := max(1, m.aiChat.HistListH)
		y := clamp(mouseY-m.aiChat.HistListY, 0, viewH-1)
		maxOff := max(0, len(m.aiChat.Sessions)-viewH)
		m.aiChat.HistoryOffset = (y * maxOff) / max(1, viewH-1)
	}
}

func (m *App) handleRightClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	sidebarW, mainW, _, topH, _ := m.layout()
	rightStartX := 1
	if m.sidebarVisible {
		rightStartX = 1 + sidebarW + 1
	}

	// Status bar SparkleGit badge right-click
	if msg.Y == m.height-1 && m.toolbar.StatusBrandX1 >= 0 &&
		msg.X >= m.toolbar.StatusBrandX1 && msg.X < m.toolbar.StatusBrandX2 {
		m.openBrandMenu()
		return m, nil
	}

	// Repo Tab right-click
	if m.isTabBarVisible() && (msg.Y == 3 || msg.Y == 4) {
		if id := m.toolbar.hitTab(msg.X - 1); strings.HasPrefix(id, "tab:") && id != "tab:add" {
			if idx, err := strconv.Atoi(strings.TrimPrefix(id, "tab:")); err == nil {
				items := []contextMenuItem{
					{Label: m.tr.CtxCloseTab, Action: "close_tab", Index: idx},
				}
				if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" {
					items = append(items, contextMenuItem{Label: m.tr.CtxOpenRepoGH, Action: "open_repo_gh"})
				}
				m.openContextMenu(msg.X, msg.Y, items)
			}
		}
		return m, nil
	}

	contentTop := m.contentTopY()
	if msg.Y < contentTop || msg.Y > m.height-3 || msg.X < 1 || msg.X >= m.width-1 {
		return m, nil
	}

	// Sidebar right-click
	if m.sidebarVisible && msg.X < 1+sidebarW {
		m.focus = FocusSidebar
		if m.sidebar.Mode == sidebarModeFiles {
			row := msg.Y - contentTop
			topY := max(4, m.filesView.ListTopY)
			if row >= topY {
				bodyRow := row - topY
				if m.filesSearchActive() {
					idx := m.filesView.SearchOffset + bodyRow
					if idx >= 0 && idx < len(m.filesView.SearchResults) {
						m.filesView.SearchCursor = idx
						res := m.filesView.SearchResults[idx]
						m.openFilesRightClickMenuForPath(msg.X, msg.Y, res.RelPath, res.AbsPath, false)
					}
					return m, nil
				}
				m.rebuildFileExplorer()
				idx := m.filesView.Offset + bodyRow
				if idx >= 0 && idx < len(m.filesView.Entries) {
					m.filesView.Cursor = idx
					e := m.filesView.Entries[idx]
					m.openFilesRightClickMenuForPath(msg.X, msg.Y, e.RelPath, e.AbsPath, e.IsDir)
				}
			}
			return m, nil
		}
		if m.sidebar.Mode != sidebarModeGit {
			return m, nil
		}
		m.rebuildSidebarItems()
		row := msg.Y - contentTop
		var item *sidebarItem
		if m.sidebar.TopListY >= 0 && row >= m.sidebar.TopListY && row < m.sidebar.TopListY+m.sidebar.TopListH {
			idx := m.sidebar.TopOffset + (row - m.sidebar.TopListY)
			if idx >= 0 && idx < len(m.sidebar.TopItems) {
				m.sidebar.ActivePane = 1
				m.sidebar.TopCursor = idx
				item = &m.sidebar.TopItems[idx]
			}
		} else if m.sidebar.BotListY >= 0 && row >= m.sidebar.BotListY && row < m.sidebar.BotListY+m.sidebar.BotListH {
			idx := m.sidebar.BotOffset + (row - m.sidebar.BotListY)
			if idx >= 0 && idx < len(m.sidebar.BotItems) {
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = idx
				item = &m.sidebar.BotItems[idx]
			}
		}
		if item != nil {
			switch item.Kind {
			case sbBranch:
				var items []contextMenuItem
				if !item.IsCurrent && item.Value != "" {
					items = append(items, contextMenuItem{Label: fmt.Sprintf(m.tr.CtxCheckoutBranch, item.Value), Action: "checkout", Payload: item.Value})
				}
				items = append(items, contextMenuItem{Label: "+ " + m.tr.CtxCreateBranch, Action: "create_branch_here", Payload: ""})
				if !item.IsCurrent && item.Value != "" {
					items = append(items, contextMenuItem{Label: m.tr.CtxDeleteBranch, Danger: true, Action: "delete_branch", Payload: item.Value})
				}
				if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" && item.Value != "" {
					items = append(items, contextMenuItem{Label: m.tr.CtxOpenGH, Action: "open_branch_gh", Payload: item.Value})
				}
				if item.Value != "" {
					copyBranchLbl := "Copy Branch Name"
					if m.lang == "ko" {
						copyBranchLbl = "브랜치명 복사"
					}
					items = append(items, contextMenuItem{Label: copyBranchLbl, Action: "copy_text", Payload: item.Value})
				}
				m.openContextMenu(msg.X, msg.Y, items)
			case sbRemote:
				var items []contextMenuItem
				if item.Value != "" {
					items = append(items,
						contextMenuItem{Label: fmt.Sprintf(m.tr.CtxCheckoutBranch, item.Value), Action: "checkout", Payload: item.Value},
						contextMenuItem{Label: "+ " + m.tr.CtxCreateBranch, Action: "create_branch_here", Payload: item.Value},
					)
					if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" {
						ghBranch := item.Value
						if slash := strings.IndexByte(ghBranch, '/'); slash >= 0 {
							ghBranch = ghBranch[slash+1:]
						}
						if ghBranch != "" {
							items = append(items, contextMenuItem{Label: m.tr.CtxOpenGH, Action: "open_branch_gh", Payload: ghBranch})
						}
					}
				} else if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" {
					items = append(items, contextMenuItem{Label: m.tr.CtxOpenRepoGH, Action: "open_repo_gh"})
				}
				if len(items) > 0 {
					m.openContextMenu(msg.X, msg.Y, items)
				}
			case sbTag:
				copyTagLbl := "Copy Tag Name"
				if m.lang == "ko" {
					copyTagLbl = "태그명 복사"
				}
				items := []contextMenuItem{
					{Label: m.tr.CtxJumpToCommit, Action: "jump_to_commit", Payload: item.Hash, Payload2: item.Value},
					{Label: fmt.Sprintf(m.tr.CtxCheckoutTag, item.Value), Action: "checkout", Payload: item.Value},
					{Label: copyTagLbl, Action: "copy_text", Payload: item.Value},
				}
				m.openContextMenu(msg.X, msg.Y, items)
			case sbStash:
				items := []contextMenuItem{
					{Label: m.tr.CtxPopStash, Action: "stash_pop", Payload: item.Value, Index: item.StashIdx},
					{Label: m.tr.CtxDropStash, Danger: true, Action: "stash_drop", Payload: item.Value, Index: item.StashIdx},
				}
				m.openContextMenu(msg.X, msg.Y, items)
			}
		}
		return m, nil
	}

	// Right main pane right-click
	innerX := msg.X - rightStartX
	relY := msg.Y - contentTop
	switch m.activeView {
	case ViewCommits:
		inCommitsRegion := false
		if m.detailHidden {
			inCommitsRegion = true
		} else if m.isHorizontalLayout() {
			inCommitsRegion = relY < topH
		} else {
			leftW, _ := m.commitsSplitWidths(mainW)
			inCommitsRegion = innerX < leftW
		}
		if inCommitsRegion {
			m.focus = FocusMain
			m.rebuildCommitVisualRows()
			vIdx := m.commitsView.Offset + relY
			if vIdx >= 0 && vIdx < len(m.commitsView.VisualRows) {
				cIdx := m.commitsView.VisualRows[vIdx].CommitIdx
				if cIdx >= 0 && cIdx < len(m.commits) {
					cmd := m.selectCommitCmd(cIdx)
					cm := m.commits[cIdx]
					short := cm.ShortHash
					if short == "" && len(cm.Hash) > 8 {
						short = cm.Hash[:8]
					}
					copyLbl := m.tr.CtxCopySHA
					if short != "" {
						copyLbl += fmt.Sprintf(" (%s)", short)
					}
					items := []contextMenuItem{
						{Label: copyLbl, Action: "copy_sha", Payload: cm.Hash},
						{Label: "+ " + m.tr.CtxCreateBranchAt, Action: "create_branch_here", Payload: cm.Hash},
						{Label: "+ " + m.tagModalText("title") + "...", Action: "create_tag_here", Payload: cm.Hash},
						{Label: m.tr.CtxCheckoutCommit, Action: "checkout", Payload: cm.Hash},
					}
					if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" {
						items = append(items, contextMenuItem{Label: m.tr.CtxOpenCommitGH, Action: "open_commit_gh", Payload: cm.Hash})
					}
					m.openContextMenu(msg.X, msg.Y, items)
					return m, cmd
				}
			}
		}
	case ViewLocalChanges:
		if relY < topH {
			m.focus = FocusMain
			innerY := relY - 2
			leftW, _ := m.changesSplitWidths(mainW)
			if innerY >= 0 && innerX < leftW {
				m.rebuildChangeRows()
				idx := m.changesView.Offset + innerY
				if idx >= 0 && idx < len(m.changesView.Rows) {
					clicked := m.changesView.Rows[idx]
					inMultiSel := len(m.changesView.Selected) > 1 && m.changesView.Selected[changeRowKey(clicked)]
					if inMultiSel {
						m.changesView.Cursor = idx
						files, staged := m.selectedChangeTargets()
						if len(files) > 0 {
							var items []contextMenuItem
							if staged {
								items = append(items, contextMenuItem{
									Label:  m.changesBatchContextLabel("unstage_selected", len(files)),
									Action: "unstage_files",
									Files:  files,
								})
							} else {
								items = append(items,
									contextMenuItem{
										Label:  m.changesBatchContextLabel("stage_selected", len(files)),
										Action: "stage_files",
										Files:  files,
									},
									contextMenuItem{
										Label:  m.changesBatchContextLabel("discard_selected", len(files)),
										Danger: true,
										Action: "discard_files",
										Files:  files,
									},
								)
							}
							m.openContextMenu(msg.X, msg.Y, items)
							if !clicked.IsDir {
								return m, m.loadWorkingDiffCmd(clicked.File.Path, clicked.Staged)
							}
						}
						return m, nil
					}
					m.clearChangeSelection()
					m.changesView.Cursor = idx
					m.changesView.SelectionAnchor = idx
					if clicked.IsDir {
						files := m.changeFilesInFolder(clicked.FullPath, clicked.Staged)
						if len(files) > 0 {
							var items []contextMenuItem
							if clicked.Staged {
								items = append(items, contextMenuItem{
									Label:   m.changesBatchContextLabel("unstage_folder", len(files)),
									Action:  "unstage_files",
									Payload: clicked.FullPath,
									Files:   files,
								})
							} else {
								items = append(items,
									contextMenuItem{
										Label:   m.changesBatchContextLabel("stage_folder", len(files)),
										Action:  "stage_files",
										Payload: clicked.FullPath,
										Files:   files,
									},
									contextMenuItem{
										Label:   m.changesBatchContextLabel("discard_folder", len(files)),
										Danger:  true,
										Action:  "discard_files",
										Payload: clicked.FullPath,
										Files:   files,
									},
								)
							}
							m.openContextMenu(msg.X, msg.Y, items)
						}
						return m, nil
					}
					if r := m.selectedChangeRow(); r != nil {
						var items []contextMenuItem
						if r.Staged {
							items = append(items, contextMenuItem{Label: m.tr.CtxUnstageFile, Action: "unstage_file", Payload: r.File.Path})
						} else {
							items = append(items,
								contextMenuItem{Label: m.tr.CtxStageFile, Action: "stage_file", Payload: r.File.Path},
								contextMenuItem{Label: m.tr.CtxDiscardChanges, Danger: true, Action: "discard_file", Payload: r.File.Path, Flag: r.File.Untracked},
							)
						}
						m.openContextMenu(msg.X, msg.Y, items)
						return m, m.loadWorkingDiffCmd(r.File.Path, r.Staged)
					}
				}
			}
		}
	}
	return m, nil
}

// --- App-level shortcut helpers ---

func (m *App) toggleSidebar() {
	m.sidebarVisible = !m.sidebarVisible
	if !m.sidebarVisible && m.focus == FocusSidebar {
		m.focus = FocusMain
	}
}

func (m *App) focusSidebarSearchCmd() tea.Cmd {
	m.sidebarVisible = true
	m.sidebar.Mode = sidebarModeGit
	if m.activeView == ViewFiles {
		m.activeView = ViewCommits
		m.sidebar.NavCursor = 0
	}
	m.persistActiveViewState(true)
	m.focus = FocusSidebar
	return m.sidebar.Filter.Focus()
}

func (m *App) refreshActiveViewCmd() tea.Cmd {
	if m.activeView == ViewIssues && m.ghClient != nil {
		m.busy = true
		m.busyAction = "refresh_issues"
		return m.loadIssuesCmd()
	}
	if m.activeView == ViewPullRequests && m.ghClient != nil {
		m.busy = true
		m.busyAction = "refresh_prs"
		return m.loadPRsCmd()
	}
	if m.gitClient != nil {
		m.invalidateFileExplorer()
		m.busy = true
		return m.loadRepoCmd()
	}
	return nil
}

func (m *App) closeActiveTabCmd() tea.Cmd {
	if m.singleRepoMode || m.isWelcomeVisible() || m.cfg == nil || len(m.cfg.OpenRepos) == 0 {
		if m.isStandaloneApp() {
			m.persistSessionBeforeQuit()
			return tea.Quit
		}
		return nil
	}
	idx := clamp(m.cfg.ActiveRepo, 0, len(m.cfg.OpenRepos)-1)
	m.openCloseTabConfirm(idx)
	return nil
}

func (m *App) switchRelativeRepoTab(delta int) tea.Cmd {
	if m.cfg == nil || len(m.cfg.OpenRepos) <= 1 {
		return nil
	}
	n := len(m.cfg.OpenRepos)
	cur := clamp(m.cfg.ActiveRepo, 0, n-1)
	next := (cur + delta%n + n) % n
	if next == cur {
		return nil
	}
	return m.switchRepoTab(next)
}

// handleAppShortcut maps shortcut keys injected by the macOS app wrapper to
// in-app actions (Cmd+W → close tab, Cmd+Shift+] → next tab, etc.).
func (m *App) handleAppShortcut(key string) (bool, tea.Cmd) {
	if m.modalActionBusy() {
		return true, nil
	}
	active := m.modal.Kind == ModalNone && !m.isWelcomeVisible()
	switch key {
	case "ctrl+w":
		return true, m.closeActiveTabCmd()
	case "ctrl+n":
		if active {
			return true, m.switchRelativeRepoTab(1)
		}
		return true, nil
	case "ctrl+p":
		if active {
			return true, m.switchRelativeRepoTab(-1)
		}
		return true, nil
	case "ctrl+f":
		if active {
			return true, m.focusSidebarSearchCmd()
		}
		return true, nil
	case "ctrl+r":
		if active {
			return true, m.refreshActiveViewCmd()
		}
		return true, nil
	case "ctrl+b":
		if active {
			m.toggleSidebar()
		}
		return true, nil
	case "alt+,":
		return true, m.openSettingsModal()
	}
	return false, nil
}

// --- Actions & modal launchers ---

func (m *App) runToolbarAction(id string) tea.Cmd {
	switch id {
	case "toggle_sidebar":
		m.toggleSidebar()
		return nil
	case "toolbar:show_detail":
		m.setDetailHidden(false)
		return nil
	case "quick_launch":
		return m.openQuickLaunchModal()
	case "toolbar:home":
		m.closeModal()
		m.closeContextMenu()
		m.aiChat.HistoryOpen = false
		m.welcome.Active = true
		return tea.Batch(m.windowTitleCmd(), m.loadNearbyReposCmd())
	case "fetch":
		if m.gitClient == nil {
			return nil
		}
		client := m.gitClient
		repoPath := client.RepoPath
		m.busy = true
		m.busyAction = "fetch"
		m.statusMsg = m.tr.StatusFetching
		return func() tea.Msg {
			out, err := client.Fetch()
			return gitOpDoneMsg{repoPath: repoPath, action: "Fetch", message: firstLine(out, "Fetched all remotes"), err: err, reload: true}
		}
	case "pull":
		if m.gitClient == nil {
			return nil
		}
		branch := "HEAD"
		if m.repoInfo != nil && m.repoInfo.CurrentBranch != "" {
			branch = m.repoInfo.CurrentBranch
		}
		msg := fmt.Sprintf(m.tr.ConfirmPullMsg, branch)
		dirty := len(m.statusFiles) > 0
		if dirty {
			msg += "\n\n" + fmt.Sprintf(m.tr.ConfirmDirtyWarning, len(m.statusFiles))
		}
		m.openConfirm(
			m.tr.ConfirmPullTitle,
			msg,
			dirty,
			"pull",
			branch,
			"",
			false,
			0,
		)
		return nil
	case "push":
		if m.gitClient == nil {
			return nil
		}
		m.openPushModal()
		return nil
	case "stash":
		if m.gitClient == nil {
			return nil
		}
		m.modal.Kind = ModalStash
		m.modal.StashInput.SetValue("")
		return m.modal.StashInput.Focus()
	case "branch":
		if m.gitClient == nil {
			return nil
		}
		m.modal.Kind = ModalCreateBranch
		m.modal.BranchInput.SetValue("")
		return m.modal.BranchInput.Focus()
	case "prs":
		m.sidebar.Mode = sidebarModeGit
		m.sidebar.NavCursor = 2
		m.activeView = ViewPullRequests
		m.persistActiveViewState(true)
		m.focus = FocusMain
		return m.loadPRsCmd()
	case "open_gh":
		return m.openCurrentInBrowser()
	case "repo:visibility":
		return nil
	case "repo:reveal_finder":
		repoPath := m.activeRepoPath()
		if repoPath == "" {
			return nil
		}
		now := time.Now()
		isDouble := m.toolbar.LastRepoClickPath == repoPath &&
			!m.toolbar.LastRepoClickTime.IsZero() &&
			now.Sub(m.toolbar.LastRepoClickTime) < 450*time.Millisecond
		if isDouble {
			m.toolbar.LastRepoClickPath = ""
			m.toolbar.LastRepoClickTime = time.Time{}
			if err := openLocalFileDefault(repoPath); err != nil {
				m.statusErr = err.Error()
			}
			return nil
		}
		m.toolbar.LastRepoClickPath = repoPath
		m.toolbar.LastRepoClickTime = now
		return nil
	case "open_sparklegit_gh":
		m.openBrandMenu()
		return nil
	case "theme":
		return m.openThemePickerModal()
	case "ai_helper":
		return m.toggleAIHelperPanel()
	case "settings":
		return m.openSettingsModal()
	case "github_auth":
		return m.openGitHubAuthModal()
	}
	return nil
}

type settingsRowID string

const (
	settingsRowLayout         settingsRowID = "layout"
	settingsRowTheme          settingsRowID = "theme"
	settingsRowTransparent    settingsRowID = "transparent"
	settingsRowLanguage       settingsRowID = "language"
	settingsRowGitHub         settingsRowID = "github"
	settingsRowAgent          settingsRowID = "agent"
	settingsRowDefaultDir     settingsRowID = "default_dir"
	settingsRowRestoreSession settingsRowID = "restore_session"
	settingsRowCompactTags    settingsRowID = "compact_tags"
	settingsRowWordWrap       settingsRowID = "word_wrap"
	settingsRowTelemetry      settingsRowID = "telemetry"
	settingsRowShowWelcome    settingsRowID = "show_welcome"
	settingsRowRandomTheme    settingsRowID = "random_theme"
	settingsRowAppFont        settingsRowID = "app_font"
	settingsRowLicenses       settingsRowID = "licenses"
	settingsRowAutoUpdate     settingsRowID = "auto_update"
	settingsRowAutoFetch      settingsRowID = "auto_fetch"
	settingsRowAutoFetchOpt0  settingsRowID = "auto_fetch_opt_0"
	settingsRowAutoFetchOpt5  settingsRowID = "auto_fetch_opt_5"
	settingsRowAutoFetchOpt10 settingsRowID = "auto_fetch_opt_10"
	settingsRowAutoFetchOpt15 settingsRowID = "auto_fetch_opt_15"
	settingsRowAutoFetchOpt30 settingsRowID = "auto_fetch_opt_30"
)

// modalActionBusy reports whether the currently open modal is waiting on an
// in-flight action that keeps the modal visible (clone, create PR/Issue, ...).
// While busy, modal inputs/buttons are locked and the primary action button
// shows an inline spinner.
func (m *App) modalActionBusy() bool {
	if !m.busy {
		return false
	}
	switch m.modal.Kind {
	case ModalQuickLaunch:
		return m.busyAction == "clone"
	case ModalCreatePR:
		return m.busyAction == "create_pr"
	case ModalCreateIssue:
		return m.busyAction == "create_issue"
	case ModalComment:
		return m.busyAction == "comment"
	case ModalEditGHItem:
		return m.busyAction == "edit_gh_item"
	case ModalMergeConflict:
		switch m.busyAction {
		case "refresh conflicts", "reopen conflict", "resolve conflict", "stage conflict", "complete merge", "abort merge":
			return true
		}
	case ModalSideBySideDiff:
		return m.busyAction == "sbs_stage"
	}
	return false
}

func (m *App) isStandaloneApp() bool {
	return os.Getenv("SPARKLEGIT_APP") == "1"
}

type appFontReadPayload struct {
	FontName *string `json:"font_name"`
	FontSize float64 `json:"font_size"`
}

type appFontWritePayload struct {
	FontName string  `json:"font_name"`
	FontSize float64 `json:"font_size"`
}

func appFontFilePath() string {
	if p := strings.TrimSpace(os.Getenv("SPARKLEGIT_APP_FONT_FILE")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".config", "sparklegit", "app_font.json")
}

func clampAppFontSize(sz float64) float64 {
	if sz < 9.0 {
		return 9.0
	}
	if sz > 28.0 {
		return 28.0
	}
	return sz
}

func formatAppFontSize(sz float64) string {
	if sz <= 0 {
		sz = 13.5
	}
	sz = clampAppFontSize(sz)
	if sz == float64(int(sz)) {
		return strconv.Itoa(int(sz))
	}
	return strconv.FormatFloat(sz, 'f', 1, 64)
}

func (m *App) loadAppFontState() {
	name := strings.TrimSpace(os.Getenv("SPARKLEGIT_APP_FONT"))
	size := 13.5
	if rawSz := strings.TrimSpace(os.Getenv("SPARKLEGIT_APP_FONT_SIZE")); rawSz != "" {
		if parsed, err := strconv.ParseFloat(rawSz, 64); err == nil && parsed > 0 {
			size = clampAppFontSize(parsed)
		}
	}
	m.appFontName = name
	m.appFontSize = size
	m.refreshAppFontFromFileIfExists()
}

func (m *App) refreshAppFontFromFileIfExists() {
	path := strings.TrimSpace(os.Getenv("SPARKLEGIT_APP_FONT_FILE"))
	if path == "" && m.isStandaloneApp() {
		path = appFontFilePath()
	}
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var payload appFontReadPayload
	if json.Unmarshal(data, &payload) != nil {
		return
	}
	if payload.FontName != nil {
		m.appFontName = strings.TrimSpace(*payload.FontName)
	}
	if payload.FontSize > 0 {
		m.appFontSize = clampAppFontSize(payload.FontSize)
	}
}

func writeAppFontFileAtomic(targetPath, fontName string, fontSize float64) error {
	if strings.TrimSpace(targetPath) == "" {
		return nil
	}
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(appFontWritePayload{
		FontName: fontName,
		FontSize: fontSize,
	})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".app_font-*.json.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (m *App) settingsRowIDs() []settingsRowID {
	ids := []settingsRowID{
		settingsRowLayout,
		settingsRowTheme,
		settingsRowTransparent,
		settingsRowLanguage,
		settingsRowGitHub,
		settingsRowAgent,
		settingsRowDefaultDir,
		settingsRowRestoreSession,
		settingsRowCompactTags,
		settingsRowWordWrap,
	}
	if m.isStandaloneApp() {
		ids = append(ids, settingsRowAppFont)
	}
	ids = append(ids, settingsRowLicenses, settingsRowShowWelcome, settingsRowRandomTheme, settingsRowAutoUpdate, settingsRowAutoFetch)
	if m.settingsAutoFetchOpen {
		ids = append(ids,
			settingsRowAutoFetchOpt0,
			settingsRowAutoFetchOpt5,
			settingsRowAutoFetchOpt10,
			settingsRowAutoFetchOpt15,
			settingsRowAutoFetchOpt30,
		)
	}
	ids = append(ids, settingsRowTelemetry)
	return ids
}

func (m *App) openSettingsModal() tea.Cmd {
	m.closeModal()
	if m.isStandaloneApp() {
		m.refreshAppFontFromFileIfExists()
	}
	m.settingsAutoFetchOpen = false
	m.modal.Kind = ModalSettings
	return nil
}

func (m *App) moveSettingsCursorTo(target settingsRowID) {
	for i, id := range m.settingsRowIDs() {
		if id == target {
			m.modal.SettingsCursor = i
			return
		}
	}
}

func (m *App) activateSettingsRow(idx int) tea.Cmd {
	ids := m.settingsRowIDs()
	if idx < 0 || idx >= len(ids) {
		return nil
	}
	switch ids[idx] {
	case settingsRowLayout:
		m.toggleLayoutMode(true)
	case settingsRowTheme:
		cmd := m.openThemePickerModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowTransparent:
		m.ToggleTransparent(true)
	case settingsRowLanguage:
		cmd := m.openLangPickerModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowGitHub:
		cmd := m.openGitHubAuthModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowAgent:
		cmd := m.openAgentPickerModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowDefaultDir:
		cmd := m.openQuickLaunchModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowRestoreSession:
		return m.toggleRestoreLastSession()
	case settingsRowCompactTags:
		return m.toggleCompactTags()
	case settingsRowWordWrap:
		return m.toggleWordWrap()
	case settingsRowTelemetry:
		m.toggleTelemetry()
		return nil
	case settingsRowShowWelcome:
		return m.toggleShowWelcomeOnStartup()
	case settingsRowRandomTheme:
		return m.toggleRandomThemeOnStartup()
	case settingsRowAppFont:
		cmd := m.openAppFontModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowLicenses:
		cmd := m.openLicensesModal()
		m.modal.ReturnToSettings = true
		return cmd
	case settingsRowAutoUpdate:
		return m.toggleAutoUpdateCheck()
	case settingsRowAutoFetch:
		m.settingsAutoFetchOpen = !m.settingsAutoFetchOpen
		return nil
	case settingsRowAutoFetchOpt0:
		return m.selectAutoFetchOption(0)
	case settingsRowAutoFetchOpt5:
		return m.selectAutoFetchOption(5)
	case settingsRowAutoFetchOpt10:
		return m.selectAutoFetchOption(10)
	case settingsRowAutoFetchOpt15:
		return m.selectAutoFetchOption(15)
	case settingsRowAutoFetchOpt30:
		return m.selectAutoFetchOption(30)
	}
	return nil
}

func (m *App) runBrewUpgradeCmd() tea.Cmd {
	kind := m.brewInstall
	targetVersion := strings.TrimSpace(m.latestVersion)
	hook := m.brewUpgradeHook
	return func() tea.Msg {
		var out string
		var err error
		if hook != nil {
			out, err = hook(context.Background(), kind)
		} else if testing.Testing() {
			err = fmt.Errorf("brew upgrade disabled in tests without hook")
		} else {
			out, err = update.RunBrewUpgrade(context.Background(), kind)
		}
		return brewUpgradeDoneMsg{
			version: targetVersion,
			output:  out,
			err:     err,
		}
	}
}

// RestartRequested reports whether the user requested an in-place CLI restart
// after completing an update.
func (m *App) RestartRequested() bool {
	return m.restartRequested
}

func resolveAppBundlePath(execPath string) string {
	candidates := []string{execPath}
	if execPath != "" {
		if resolved, err := filepath.EvalSymlinks(execPath); err == nil && resolved != "" && resolved != execPath {
			candidates = append(candidates, resolved)
		}
	}
	for _, cand := range candidates {
		dir := filepath.Clean(cand)
		for dir != "" && dir != string(filepath.Separator) && dir != "." {
			if strings.HasSuffix(dir, ".app") {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "/Applications/SparkleGit.app"
}

func (m *App) requestRestartCmd() tea.Cmd {
	m.persistSessionBeforeQuit()
	if m.isStandaloneApp() {
		execPath, _ := os.Executable()
		appPath := resolveAppBundlePath(execPath)
		if launchAppRestartHook != nil {
			if err := launchAppRestartHook(appPath); err != nil {
				m.statusErr = err.Error()
				return nil
			}
		} else if !testing.Testing() {
			cmd := exec.Command("open", "-n", appPath)
			if err := cmd.Start(); err != nil {
				m.statusErr = err.Error()
				return nil
			}
		}
		return tea.Quit
	}
	m.restartRequested = true
	return tea.Quit
}

func (m *App) shouldShowUpdateBadge() bool {
	return m.cfg.IsAutoUpdateCheckEnabled() && m.updateAvailable && m.latestVersion != ""
}

func (m *App) hasPendingUpdate() bool {
	return m.updateAvailable && strings.TrimSpace(m.latestVersion) != ""
}

func (m *App) activateAutoUpdateAction() tea.Cmd {
	if m.updateChecking || m.updateInProgress {
		return nil
	}
	if m.updateCompleted {
		return m.requestRestartCmd()
	}
	if !m.hasPendingUpdate() {
		return m.checkUpdateNowCmd()
	}
	if m.brewInstall != update.BrewInstallNone {
		m.updateInProgress = true
		m.statusErr = ""
		m.statusMsg = m.tr.StatusUpdatingBrew
		return m.runBrewUpgradeCmd()
	}
	releaseURL := strings.TrimSpace(m.latestReleaseURL)
	if releaseURL == "" {
		releaseURL = update.DefaultReleasesHTMLURL
	}
	m.openExternalURL(releaseURL)
	return nil
}

func (m *App) runUpdateCheckCmd(manual bool) tea.Cmd {
	if testing.Testing() && update.LatestReleaseURL == update.DefaultLatestReleaseAPIURL {
		return nil
	}
	currentVersion := AppVersion
	return func() tea.Msg {
		res, err := update.CheckLatest(context.Background(), currentVersion)
		return updateCheckResultMsg{result: res, err: err, manual: manual}
	}
}

func (m *App) checkUpdateCmd() tea.Cmd {
	return m.runUpdateCheckCmd(false)
}

func (m *App) checkUpdateNowCmd() tea.Cmd {
	if m.updateChecking || m.updateInProgress {
		return nil
	}
	cmd := m.runUpdateCheckCmd(true)
	if cmd == nil {
		return nil
	}
	m.updateChecking = true
	m.statusErr = ""
	return cmd
}

func (m *App) toggleAutoUpdateCheck() tea.Cmd {
	next := !m.cfg.IsAutoUpdateCheckEnabled()
	if m.cfg != nil {
		m.cfg.SetAutoUpdateCheck(next)
		m.saveConfig()
	}
	m.toolbar.ShowUpdateBadge = m.shouldShowUpdateBadge() && !m.updateCompleted
	if m.lang == "ko" {
		if next {
			m.statusMsg = "자동 업데이트 확인이 켜졌습니다"
		} else {
			m.statusMsg = "자동 업데이트 확인이 꺼졌습니다"
		}
	} else {
		if next {
			m.statusMsg = "Auto-check updates enabled"
		} else {
			m.statusMsg = "Auto-check updates disabled"
		}
	}
	if next {
		return m.checkUpdateCmd()
	}
	return nil
}

func (m *App) setAutoFetchMinutes(next int) tea.Cmd {
	if m.cfg != nil {
		m.cfg.SetAutoFetchMinutes(next)
		m.saveConfig()
	}
	m.autoFetchGen++
	if next <= 0 {
		m.autoFetchTickScheduled = false
		m.statusMsg = fmt.Sprintf("%s: %s", m.tr.SettingAutoFetch, m.tr.SettingAutoFetchOff)
		return nil
	}
	m.statusMsg = fmt.Sprintf("%s: %s", m.tr.SettingAutoFetch, fmt.Sprintf(m.tr.SettingAutoFetchEvery, next))
	return m.scheduleAutoFetchTickCmd()
}

func (m *App) selectAutoFetchOption(mins int) tea.Cmd {
	cmd := m.setAutoFetchMinutes(mins)
	m.settingsAutoFetchOpen = false
	m.moveSettingsCursorTo(settingsRowAutoFetch)
	return cmd
}

func (m *App) scheduleAutoFetchTickCmd() tea.Cmd {
	if !m.cfg.IsAutoFetchEnabled() {
		m.autoFetchTickScheduled = false
		return nil
	}
	m.autoFetchTickScheduled = true
	gen := m.autoFetchGen
	d := time.Duration(m.cfg.GetAutoFetchMinutes()) * time.Minute
	tickFn := func(time.Time) tea.Msg {
		return autoFetchTickMsg{gen: gen}
	}
	if autoFetchTickHook != nil {
		return autoFetchTickHook(d, tickFn)
	}
	if testing.Testing() {
		return nil
	}
	return tea.Tick(d, tickFn)
}

func (m *App) openAutoFetchRepoPaths() []string {
	if m.gitClient == nil {
		return nil
	}
	active := strings.TrimSpace(m.activeRepoPath())
	if m.singleRepoMode {
		if active == "" {
			return nil
		}
		return []string{filepath.Clean(active)}
	}
	var paths []string
	seen := make(map[string]bool)
	addPath := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		seen[clean] = true
		paths = append(paths, clean)
	}
	if m.cfg != nil {
		for _, p := range m.cfg.OpenRepos {
			addPath(p)
		}
	}
	addPath(active)
	return paths
}

func (m *App) triggerAutoFetchCmd(repoPath string) tea.Cmd {
	if !m.cfg.IsAutoFetchEnabled() {
		return nil
	}
	if strings.TrimSpace(repoPath) == "" {
		return nil
	}
	if m.modal.Kind == ModalMergeConflict {
		return nil
	}
	clean := filepath.Clean(repoPath)
	if m.autoFetchInFlight == nil {
		m.autoFetchInFlight = make(map[string]bool)
	}
	if m.autoFetchInFlight[clean] {
		return nil
	}
	hook := autoFetchRunHook
	if testing.Testing() && hook == nil {
		return nil
	}
	m.autoFetchInFlight[clean] = true
	token := ""
	if m.cfg != nil {
		token = m.cfg.GitHub.AccessToken
	}
	return func() tea.Msg {
		var err error
		if hook != nil {
			err = hook(clean, token)
		} else {
			_, err = git.NewClient(clean, token).Fetch()
		}
		return autoFetchDoneMsg{repoPath: clean, err: err}
	}
}

func (m *App) openAppFontModal() tea.Cmd {
	m.closeModal()
	m.refreshAppFontFromFileIfExists()
	m.modal.Kind = ModalAppFont
	m.modal.FontFieldFocus = 0
	m.modal.FontNameInput.SetValue(m.appFontName)
	m.modal.FontNameInput.CursorEnd()
	m.modal.FontSizeInput.SetValue(formatAppFontSize(m.appFontSize))
	m.modal.FontSizeInput.CursorEnd()
	m.modal.FontSizeInput.Blur()
	return m.modal.FontNameInput.Focus()
}

func (m *App) applyAppFontModal() tea.Cmd {
	trimmedName := strings.TrimSpace(m.modal.FontNameInput.Value())
	size := m.appFontSize
	if size <= 0 {
		size = 13.5
	}
	rawSize := strings.TrimSpace(m.modal.FontSizeInput.Value())
	if rawSize == "" {
		size = 13.5
	} else {
		parsed, err := strconv.ParseFloat(rawSize, 64)
		if err != nil || parsed <= 0 {
			m.statusErr = m.appFontText("invalid_size")
			return nil
		}
		size = clampAppFontSize(parsed)
	}
	if err := writeAppFontFileAtomic(appFontFilePath(), trimmedName, size); err != nil {
		m.statusErr = err.Error()
		return nil
	}
	m.appFontName = trimmedName
	m.appFontSize = size
	m.statusErr = ""
	msg := m.appFontText("updated")
	m.statusMsg = msg
	m.finishModalOrReturn()
	return m.showToast(msg)
}

func (m *App) openLicensesModal() tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalLicenses
	m.modal.LicensesOffset = 0
	return nil
}

func (m *App) saveConfig() {
	if m.cfg != nil {
		_ = config.Save(m.cfg)
	}
}

func (m *App) toggleTelemetry() {
	next := !m.cfg.IsTelemetryEnabled()
	if m.cfg != nil {
		m.cfg.SetTelemetryEnabled(next)
		m.saveConfig()
	}
	if m.analytics != nil {
		m.analytics.SetEnabled(next)
	}
	if m.lang == "ko" {
		if next {
			m.statusMsg = "익명 사용 통계 수집이 켜졌습니다"
		} else {
			m.statusMsg = "익명 사용 통계 수집이 꺼졌습니다"
		}
		return
	}
	if next {
		m.statusMsg = "Anonymous telemetry enabled"
	} else {
		m.statusMsg = "Anonymous telemetry disabled"
	}
}

func (m *App) wordWrapLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "자동 줄바꿈"
	case "ja":
		return "自動折り返し"
	case "zh-CN":
		return "自动换行"
	case "zh-TW":
		return "自動換行"
	case "es":
		return "Ajuste de línea"
	case "fr":
		return "Retour à la ligne"
	case "de":
		return "Zeilenumbruch"
	default:
		return "Word Wrap"
	}
}

func (m *App) toggleWordWrap() tea.Cmd {
	m.wordWrap = !m.wordWrap
	if m.cfg != nil {
		m.cfg.WordWrap = m.wordWrap
		_ = config.Save(m.cfg)
	}
	m.detail.lastCommitVPValid = false
	m.detail.lastGHVPValid = false
	m.detail.LastColorizedWidth = 0
	m.detail.LastPreviewWidth = 0
	if m.detail.RawDiff != "" {
		m.detail.setDiffContent(m.detail.DiffTitle, m.detail.RawDiff, m.currentDiffWidth(), m.wordWrap)
	}
	if m.detail.RawPreview != "" {
		m.detail.setFilePreview(m.detail.DiffTitle, m.detail.RawPreview, m.tr.FileTruncated, m.detail.PreviewTruncated, m.currentDiffWidth(), m.wordWrap)
	}
	state := "OFF"
	if m.wordWrap {
		state = "ON"
	}
	m.statusMsg = m.wordWrapLabel() + ": " + state
	return nil
}

func (m *App) compactTagsLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "태그 작게 보기"
	case "ja":
		return "タグをコンパクト表示"
	case "zh-CN", "zh-TW":
		return "紧凑显示标签"
	case "es":
		return "Etiquetas compactas"
	case "fr":
		return "Tags compacts"
	case "de":
		return "Kompakte Tags"
	default:
		return "Compact Tags"
	}
}

func (m *App) toggleCompactTags() tea.Cmd {
	m.compactTags = !m.compactTags
	if m.cfg != nil {
		m.cfg.CompactTags = m.compactTags
		_ = config.Save(m.cfg)
	}
	m.invalidateCommitVisualRows()
	state := "OFF"
	if m.compactTags {
		state = "ON"
	}
	m.statusMsg = m.compactTagsLabel() + ": " + state
	return nil
}

func (m *App) restoreSessionLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "마지막 세션 자동 열기"
	case "ja":
		return "前回のセッションを自動で開く"
	case "zh-CN":
		return "自动打开上次会话"
	case "es":
		return "Reabrir último espacio"
	case "fr":
		return "Rouvrir le dernier espace"
	case "de":
		return "Letzte Sitzung öffnen"
	default:
		return "Reopen Last Workspace"
	}
}

func (m *App) toggleShowWelcomeOnStartup() tea.Cmd {
	if m.cfg == nil {
		return nil
	}
	next := !m.cfg.IsShowWelcomeOnStartup()
	m.cfg.SetShowWelcomeOnStartup(next)
	m.saveConfig()
	state := "□"
	if next {
		state = "■"
	}
	m.statusMsg = m.tr.SettingShowWelcome + ": " + state
	return nil
}

func (m *App) toggleRandomThemeOnStartup() tea.Cmd {
	if m.cfg == nil {
		return nil
	}
	next := !m.cfg.IsRandomThemeOnStartup()
	m.cfg.SetRandomThemeOnStartup(next)
	m.saveConfig()
	state := "□"
	if next {
		state = "■"
	}
	m.statusMsg = m.tr.SettingRandomTheme + ": " + state
	if next && m.applyRandomThemeForTime(time.Now()) {
		return syncAppBackgroundCmd(m.theme)
	}
	return nil
}

func (m *App) toggleRestoreLastSession() tea.Cmd {
	if m.cfg == nil {
		return nil
	}
	m.cfg.RestoreLastSession = !m.cfg.RestoreLastSession
	_ = config.Save(m.cfg)
	state := "OFF"
	if m.cfg.RestoreLastSession {
		state = "ON"
	}
	m.statusMsg = m.restoreSessionLabel() + ": " + state
	return nil
}

func (m *App) openAgentPickerModal() tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalAgentPicker
	m.modal.Agents = ai.AvailableAgents()
	m.modal.AgentCursor = 0
	m.modal.AgentSectionFocus = 0
	activeID := ai.AgentAuto
	if m.cfg != nil && strings.TrimSpace(m.cfg.AIAgent) != "" {
		activeID = strings.ToLower(strings.TrimSpace(m.cfg.AIAgent))
	}
	for i, ag := range m.modal.Agents {
		if strings.ToLower(ag.ID) == activeID {
			m.modal.AgentCursor = i
			break
		}
	}
	return m.loadAgentPickerModelsCmd()
}

func (m *App) loadAgentPickerModelsCmd() tea.Cmd {
	m.modal.AgentModelsGen++
	gen := m.modal.AgentModelsGen
	agentSetting := ai.AgentAuto
	if len(m.modal.Agents) > 0 {
		agentSetting = m.modal.Agents[clamp(m.modal.AgentCursor, 0, len(m.modal.Agents)-1)].ID
	} else if m.cfg != nil && strings.TrimSpace(m.cfg.AIAgent) != "" {
		agentSetting = strings.TrimSpace(m.cfg.AIAgent)
	}
	if strings.EqualFold(agentSetting, ai.AgentOff) {
		m.modal.ModelsLoading = false
		m.modal.Models = []string{ai.ModelDefault}
		m.modal.ModelCursor = 0
		m.modal.ModelOffset = 0
		return nil
	}
	m.modal.Models = nil
	m.modal.ModelsLoading = true
	m.modal.ModelCursor = 0
	m.modal.ModelOffset = 0
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return aiModelsLoadedMsg{gen: gen, models: ai.ListModels(ctx, agentSetting)}
	}
}

func (m *App) openModelPickerModal() tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalModelPicker
	m.modal.AgentModelsGen++
	gen := m.modal.AgentModelsGen
	m.modal.Models = nil
	m.modal.ModelsLoading = true
	m.modal.ModelCursor = 0
	agentSetting := ai.AgentAuto
	if m.cfg != nil && strings.TrimSpace(m.cfg.AIAgent) != "" {
		agentSetting = strings.TrimSpace(m.cfg.AIAgent)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return aiModelsLoadedMsg{gen: gen, models: ai.ListModels(ctx, agentSetting)}
	}
}

func (m *App) openLangPickerModal() tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalLangPicker
	m.modal.LangCursor = 0
	m.modal.LangOffset = 0
	m.modal.LangSnap = true
	for i, opt := range SupportedLanguages() {
		if opt.Code == m.langChoice {
			m.modal.LangCursor = i
			break
		}
	}
	return nil
}

func (m *App) openThemePickerModal() tea.Cmd {
	m.closeModal()
	m.themes = LoadThemes()
	m.modal.Kind = ModalThemePicker
	m.modal.ThemePrevName = m.theme.Name
	m.modal.ThemePrevTrans = m.transparent
	m.modal.ThemeCursor = 0
	m.modal.ThemeOffset = 0
	m.modal.ThemeSnap = true
	for i, t := range m.themes {
		if strings.EqualFold(t.Name, m.theme.Name) {
			m.modal.ThemeCursor = i
			break
		}
	}
	return nil
}

func (m *App) openGitHubAuthModal() tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalGitHubAuth
	m.modal.AuthTab = 0
	m.modal.AuthHasGHCLI = github.HasGHCLI()
	if m.cfg != nil && m.cfg.GitHub.AccessToken != "" && m.cfg.GitHub.Username != "" {
		return nil
	}
	m.modal.TokenInput.SetValue("")
	m.modal.ClientIDInput.SetValue("")
	return m.modal.TokenInput.Focus()
}

func (m *App) openQuickLaunchModal() tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalQuickLaunch
	m.modal.QLTab = 0
	m.modal.QLCursor = 0
	m.modal.QLNewFolderMode = false
	m.modal.QLNewFolderInput.SetValue("")
	m.modal.QLLastBrowseIdx = -1
	m.modal.QLError = ""
	m.modal.QLPathInput.SetValue("")
	m.modal.QLCloneDest = ""
	m.loadQLBrowseDir(m.workspaceDir())
	return m.modal.QLPathInput.Focus()
}

func (m *App) submitQLNewFolder() tea.Cmd {
	name := strings.TrimSpace(m.modal.QLNewFolderInput.Value())
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		if m.lang == "ko" {
			m.modal.QLError = "올바른 폴더 이름을 입력하세요."
		} else {
			m.modal.QLError = "Enter a valid folder name."
		}
		return nil
	}
	base := m.modal.QLBrowseDir
	if base == "" {
		base = m.workspaceDir()
	}
	target := filepath.Join(base, name)
	if err := os.Mkdir(target, 0o755); err != nil {
		m.modal.QLError = err.Error()
		return nil
	}
	m.modal.QLNewFolderMode = false
	m.modal.QLNewFolderInput.Blur()
	m.modal.QLError = ""
	m.modal.QLPathInput.SetValue("")
	m.loadQLBrowseDir(base)
	for i, e := range m.modal.QLBrowseEntries {
		if !e.IsParent && e.Name == name {
			m.modal.QLBrowseCursor = i
			m.modal.QLSnap = true
			break
		}
	}
	return m.modal.QLPathInput.Focus()
}

func (m *App) openCreatePRModal() tea.Cmd {
	if m.gitClient == nil {
		return nil
	}
	m.closeModal()
	m.modal.Kind = ModalCreatePR
	m.modal.PRFieldFocus = 0
	m.modal.PRDraft = false
	m.modal.PRTitleInput.SetValue("")
	m.modal.PRBaseInput.SetValue("main")
	m.modal.PRBodyInput.SetValue("")
	return m.modal.PRTitleInput.Focus()
}

func (m *App) openCreateIssueModal() tea.Cmd {
	if m.gitClient == nil {
		return nil
	}
	m.closeModal()
	m.modal.Kind = ModalCreateIssue
	m.modal.IssueFieldFocus = 0
	m.modal.IssueTitleInput.SetValue("")
	m.modal.IssueBodyInput.SetValue("")
	return m.modal.IssueTitleInput.Focus()
}

func (m *App) openCreateTagModal(target string) tea.Cmd {
	if m.gitClient == nil {
		return nil
	}
	m.closeModal()
	m.modal.Kind = ModalCreateTag
	m.modal.TagTarget = target
	m.modal.TagFieldFocus = 0
	m.modal.TagPushRemote = false
	m.modal.TagInput.SetValue("")
	m.modal.TagMsgInput.SetValue("")
	return m.modal.TagInput.Focus()
}

func (m *App) activeGHItem() (number int, title, body string, isPR, ok bool) {
	if m.activeView == ViewPullRequests {
		if pr := m.selectedPR(); pr != nil {
			return pr.Number, pr.Title, pr.Body, true, true
		}
	} else if m.activeView == ViewIssues {
		if iss := m.selectedIssue(); iss != nil {
			return iss.Number, iss.Title, iss.Body, false, true
		}
	}
	return 0, "", "", false, false
}

func (m *App) openCommentModal() tea.Cmd {
	return m.openInlineGHComment()
}

func (m *App) openInlineGHComment() tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	num, _, _, _, ok := m.activeGHItem()
	if !ok {
		return nil
	}
	if !m.ghInlineCommentOpen || m.ghInlineCommentTarget != num {
		m.ghInlineCommentInput.SetValue("")
		m.ghInlineCommentSubmitting = false
	}
	m.ghInlineCommentOpen = true
	m.ghInlineCommentTarget = num
	m.ghInlineCommentInput.Placeholder = m.ghModalText("comment_placeholder")
	m.focus = FocusGHComment
	m.aiChat.Input.Blur()
	m.sidebar.Filter.Blur()
	return m.ghInlineCommentInput.Focus()
}

func (m *App) closeInlineGHComment(clear bool) {
	m.ghInlineCommentOpen = false
	m.ghInlineCommentSubmitting = false
	m.ghInlineCommentInput.Blur()
	if clear {
		m.ghInlineCommentInput.SetValue("")
		m.ghInlineCommentTarget = 0
	}
	if m.focus == FocusGHComment {
		if m.isDetailPaneVisible() {
			m.focus = FocusDetail
		} else {
			m.focus = FocusMain
		}
	}
}

func (m *App) submitInlineGHComment() tea.Cmd {
	if m.ghInlineCommentSubmitting {
		return nil
	}
	body := strings.TrimSpace(m.ghInlineCommentInput.Value())
	if body == "" {
		m.statusErr = m.ghModalText("comment_empty")
		return nil
	}
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	targetNum := m.ghInlineCommentTarget
	if targetNum <= 0 {
		num, _, _, _, ok := m.activeGHItem()
		if !ok {
			return nil
		}
		targetNum = num
	}
	m.ghInlineCommentSubmitting = true
	m.busy = true
	return m.createCommentCmd(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, targetNum, body)
}

func (m *App) openEditGHItemModal() tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" {
		m.statusErr = m.tr.ErrGHRemoteReq
		return nil
	}
	num, title, body, isPR, ok := m.activeGHItem()
	if !ok {
		return nil
	}
	m.closeModal()
	m.modal.Kind = ModalEditGHItem
	m.modal.EditTargetNumber = num
	m.modal.EditTargetIsPR = isPR
	m.modal.EditFieldFocus = 0
	m.modal.EditTitleInput.SetValue(title)
	m.modal.EditBodyInput.SetValue(body)
	return m.modal.EditTitleInput.Focus()
}

func (m *App) openCurrentInBrowser() tea.Cmd {
	if m.activeView == ViewPullRequests {
		if pr := m.selectedPR(); pr != nil && pr.HTMLURL != "" {
			_ = github.OpenBrowser(pr.HTMLURL)
			m.statusMsg = fmt.Sprintf("Opened PR #%d", pr.Number)
			return nil
		}
	}
	if m.activeView == ViewIssues {
		if iss := m.selectedIssue(); iss != nil && iss.HTMLURL != "" {
			_ = github.OpenBrowser(iss.HTMLURL)
			m.statusMsg = fmt.Sprintf("Opened Issue #%d", iss.Number)
			return nil
		}
	}
	if m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		m.statusErr = m.tr.PRNoRemote
		return nil
	}
	url := github.RepoURL(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo)
	if m.activeView == ViewCommits {
		if cm := m.selectedCommit(); cm != nil {
			url = github.CommitURL(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, cm.Hash)
		}
	}
	if err := github.OpenBrowser(url); err != nil {
		m.statusErr = err.Error()
		return nil
	}
	m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, url)
	return nil
}

func (m *App) activeMarqueeTarget() (key, title string) {
	switch m.activeView {
	case ViewCommits:
		if cm := m.selectedCommit(); cm != nil {
			return cm.Hash, cm.Subject
		}
	case ViewIssues:
		if iss := m.selectedIssue(); iss != nil {
			return fmt.Sprintf("issue:%d", iss.Number), iss.Title
		}
	case ViewPullRequests:
		if pr := m.selectedPR(); pr != nil {
			return fmt.Sprintf("pr:%d", pr.Number), pr.Title
		}
	}
	return "", ""
}

func (m *App) resetMarqueeCmd() tea.Cmd {
	m.marqueeOffset = 0
	m.marqueeGen++
	m.marqueeActive = false
	curKey, curTitle := m.activeMarqueeTarget()
	if m.isWelcomeVisible() || m.modal.Kind != ModalNone || curKey == "" || curTitle == "" {
		if curKey == "" {
			m.marqueeLastCursor = -1
			m.marqueeLastHash = ""
		}
		return nil
	}
	switch m.activeView {
	case ViewCommits:
		m.marqueeLastCursor = m.commitsView.Cursor
	case ViewIssues:
		m.marqueeLastCursor = m.issuesView.Cursor
	case ViewPullRequests:
		m.marqueeLastCursor = m.prsView.Cursor
	}
	m.marqueeLastHash = curKey
	if m.lastSelectedSubjW > 0 && runewidth.StringWidth(curTitle) <= m.lastSelectedSubjW {
		return nil
	}
	gen := m.marqueeGen
	m.marqueeActive = true
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
		return marqueeTickMsg{gen: gen}
	})
}

func (m *App) selectCommitCmd(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.commits) {
		return nil
	}
	m.commitsView.Cursor = idx
	m.detail.CommitVP.GotoTop()
	m.detail.CICursor = 0
	m.detail.CIOffset = 0
	m.toolbar.LastRepoClickPath = ""
	m.toolbar.LastRepoClickTime = time.Time{}
	m.detail.CILastClickIdx = -1
	cm := m.commits[idx]
	cmds := []tea.Cmd{m.loadCommitDetailCmd(cm.Hash), m.loadCommitCheckCmd(cm.Hash), m.resetMarqueeCmd()}
	if m.detail.ActiveTab == DetailTabCI {
		if !m.commitHasCIBadge(cm.Hash) {
			m.detail.ActiveTab = DetailTabCommit
		} else if cmd := m.loadCommitCheckRunsCmd(cm.Hash); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *App) resetRepoState() {
	m.repoInfo = nil
	m.repoVis = visUnknown
	m.commits = nil
	m.graphRows = nil
	m.statusFiles = nil
	m.branches = nil
	m.remotes = nil
	m.tags = nil
	m.stashes = nil
	m.submodules = nil
	m.commitFiles = nil
	m.commitTree = nil
	m.commitChecks = make(map[string]*github.CheckSummary)
	m.commitChecksInFlight = make(map[string]bool)
	m.commitCheckRuns = make(map[string][]github.CheckRunDetail)
	m.commitCheckRunsLoading = make(map[string]bool)
	m.prs = nil
	m.issues = nil
	m.issueLabelFilter = ""
	m.prLabelFilter = ""
	m.ghComments = make(map[int][]github.Comment)
	m.ghCommentsLoading = make(map[int]bool)
	m.closeInlineGHComment(true)
	m.detailImageCache = make(map[imageCacheKey]string)
	m.detailImageLoading = make(map[imageCacheKey]bool)

	m.commitsView.Cursor = 0
	m.commitsView.Offset = 0
	m.commitsView.SnapToCursor = true
	m.commitsView.LastClickIdx = -1
	m.commitsView.LastClickTime = time.Time{}
	m.commitsView.LastClickFromHidden = false
	m.invalidateCommitVisualRows()
	m.commitsView.TagOverflowHits = nil
	m.commitsView.CIHits = nil
	m.marqueeOffset = 0
	m.marqueeGen++
	m.marqueeLastCursor = -1
	m.marqueeLastHash = ""
	m.marqueeActive = false
	m.lastSelectedSubjW = 0
	m.cancelHoverDwell()
	m.hoverTooltip = tooltipState{}

	m.changesView.Cursor = 0
	m.changesView.Offset = 0
	m.changesView.Rows = nil
	m.changesView.Expanded = make(map[string]bool)
	m.clearChangeSelection()
	m.invalidateChangeRows()
	m.changesView.SubFocus = changesFocusFiles
	m.changesView.Subject.SetValue("")
	m.changesView.Body.SetValue("")
	m.changesView.Subject.Blur()
	m.changesView.Body.Blur()
	m.changesView.Amend = false

	m.filesView.Cursor = 0
	m.filesView.Offset = 0
	m.filesView.Entries = nil
	m.filesView.RootPath = ""
	m.filesView.Expanded = make(map[string]bool)
	m.clearFilesSearch()
	m.filesView.SearchInput.Blur()
	m.invalidateFileExplorer()

	m.prsView.Cursor = 0
	m.prsView.Offset = 0
	m.issuesView.Cursor = 0
	m.issuesView.Offset = 0

	m.sidebar.Filter.SetValue("")
	m.sidebar.BranchFolderCollapsed = make(map[string]bool)
	m.sidebar.TopCursor = 0
	m.sidebar.TopOffset = 0
	m.sidebar.BotCursor = 0
	m.sidebar.BotOffset = 0
	m.invalidateSidebarItems()
	m.aiChat = newAIHelperState()
	m.syncInputPlaceholders()

	m.detail.FileCursor = 0
	m.detail.DiffTitle = ""
	m.detail.RawDiff = ""
	m.detail.LastColorizedWidth = 0
	m.detail.RawPreview = ""
	m.detail.PreviewTruncated = false
	m.detail.LastPreviewWidth = 0
	m.detail.CommitStatsLineIdx = -1
	m.detail.GHHeaderHits = nil
	m.detail.GHOpenURLHit = nil
	m.detail.GHCopyURLHit = nil
	m.detail.GHCommitHits = nil
	m.detail.GHCommentBtnLine = -1
	m.detail.GHCommentBtnX1 = 0
	m.detail.GHCommentBtnX2 = 0
	m.detail.DetailLineURL = make(map[int]string)
	m.detail.DetailLineHits = make(map[int][]mdLineHit)
	m.detail.DetailImageLines = make(map[int]string)
	m.detail.LastImgClickURL = ""
	m.detail.LastImgClickTime = time.Time{}
	m.detail.lastCommitVPValid = false
	m.detail.lastGHVPValid = false
	m.detail.DiffVP.SetContent("")
	m.detail.DiffVP.GotoTop()
	m.detail.CommitVP.SetContent("")
	m.detail.CommitVP.GotoTop()
	m.detail.TreeRoot = nil
	m.detail.TreeFlat = nil
	m.detail.TreeExpanded = make(map[string]bool)
	m.detail.TreeCursor = 0
	m.detail.TreeOffset = 0
	m.detail.TreeLastClickIdx = -1
	m.detail.ChangedRoot = nil
	m.detail.ChangedFlat = nil
	m.detail.ChangedExpanded = make(map[string]bool)
	m.detail.ChangedCursor = 0
	m.detail.ChangedOffset = 0
	m.detail.ChangedLastClickIdx = -1

	m.busy = false
	m.busyAction = ""
	m.ghLoading = false
	m.showGHSpinner = false
	m.ghLoadSpinGen++
	m.ghSwitchingFilter = false
	m.aiGenerating = false
	m.repoLoading = false
	m.repoDataLoaded = false
	m.showRepoSpinner = false

	m.planningStatuses = nil
	m.detail.GHStateBadgeHit = nil

	m.repoLoadGen++
	m.commitDetailGen++
	m.ghGen++
	m.diffGen++
	m.aiGen++
}

func (m *App) openRepository(repoPath string) tea.Cmd {
	if cur := m.activeRepoPath(); cur != "" && filepath.Clean(cur) != filepath.Clean(repoPath) {
		m.saveCurrentRepoTabState()
		m.saveCurrentRepoAIState()
	}
	cleanTarget := filepath.Clean(repoPath)
	staySingle := m.singleRepoMode && m.singleRepoPath != "" && cleanTarget == filepath.Clean(m.singleRepoPath)
	if m.singleRepoMode && !staySingle {
		if m.cfg != nil && m.singleRepoPath != "" {
			m.cfg.AddRepo(m.singleRepoPath)
		}
		m.singleRepoMode = false
		m.singleRepoPath = ""
	}
	if staySingle {
		m.singleRepoPath = cleanTarget
		if m.cfg != nil {
			m.cfg.AddRecentRepo(cleanTarget)
		}
	} else if m.cfg != nil {
		m.cfg.AddRepo(cleanTarget)
		for i, p := range m.cfg.OpenRepos {
			if filepath.Clean(p) == cleanTarget {
				m.cfg.ActiveRepo = i
				break
			}
		}
	}
	m.resetRepoState()
	m.restoreRepoTabState(repoPath)
	m.lastTrackedView = m.activeViewCode()
	m.restoreRepoAIState(repoPath)
	token := ""
	if m.cfg != nil {
		token = m.cfg.GitHub.AccessToken
	}
	m.gitClient = git.NewClient(repoPath, token)
	m.persistActiveViewState(true)
	m.trackEvent("repo_open", map[string]any{
		"single_repo": m.singleRepoMode,
	})
	m.welcome.Active = false
	m.focus = FocusMain
	m.busy = true
	m.repoLoading = true
	m.showRepoSpinner = false
	loadCmd := m.loadRepoCmd()
	if cached, ok := m.repoVisCache[filepath.Clean(repoPath)]; ok {
		m.repoVis = cached
	}
	gen := m.repoLoadGen
	m.statusMsg = fmt.Sprintf(m.tr.StatusOpening, filepath.Base(repoPath))
	cmds := []tea.Cmd{
		m.windowTitleCmd(),
		loadCmd,
		tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return repoLoadSpinnerMsg{gen: gen} }),
	}
	if m.cfg.IsAutoFetchEnabled() {
		if fetchCmd := m.triggerAutoFetchCmd(cleanTarget); fetchCmd != nil {
			cmds = append(cmds, fetchCmd)
		}
		if !m.autoFetchTickScheduled {
			if tickCmd := m.scheduleAutoFetchTickCmd(); tickCmd != nil {
				cmds = append(cmds, tickCmd)
			}
		}
	}
	return tea.Batch(cmds...)
}

func (m *App) switchRepoTab(idx int) tea.Cmd {
	if m.cfg == nil || idx < 0 || idx >= len(m.cfg.OpenRepos) {
		return nil
	}
	if m.cfg.ActiveRepo == idx && m.gitClient != nil {
		return nil
	}
	m.saveCurrentRepoTabState()
	m.saveCurrentRepoAIState()
	m.cfg.ActiveRepo = idx
	_ = config.Save(m.cfg)
	return m.openRepository(m.cfg.OpenRepos[idx])
}

func (m *App) findHeadCommit() *git.Commit {
	for i := range m.commits {
		for _, r := range m.commits[i].Refs {
			if r.IsHead {
				return &m.commits[i]
			}
		}
	}
	if len(m.commits) > 0 {
		return &m.commits[0]
	}
	return nil
}

func (m *App) isCommitComposerBusy() bool {
	return m.aiGenerating || (m.busy && m.busyAction == "ai_commit")
}

func (m *App) toggleAmendMode() {
	if m.isCommitComposerBusy() {
		return
	}
	m.changesView.Amend = !m.changesView.Amend
	if m.changesView.Amend &&
		strings.TrimSpace(m.changesView.Subject.Value()) == "" &&
		strings.TrimSpace(m.changesView.Body.Value()) == "" {
		if head := m.findHeadCommit(); head != nil {
			m.changesView.Subject.SetValue(head.Subject)
			m.changesView.Body.SetValue(strings.TrimSpace(head.Body))
		}
	}
}

func (m *App) clearCommitComposer() {
	if m.isCommitComposerBusy() {
		return
	}
	m.changesView.Subject.SetValue("")
	m.changesView.Body.SetValue("")
	m.changesView.Amend = false
}

func (m *App) submitCommit() tea.Cmd {
	if m.gitClient == nil || m.isCommitComposerBusy() {
		return nil
	}
	subj := strings.TrimSpace(m.changesView.Subject.Value())
	body := strings.TrimSpace(m.changesView.Body.Value())
	amend := m.changesView.Amend
	if subj == "" && !amend {
		m.statusErr = m.tr.ErrCommitEmpty
		return nil
	}
	if amend {
		m.openConfirm(
			m.tr.ConfirmAmendTitle,
			m.tr.ConfirmAmendMsg,
			true,
			"commit_amend",
			subj,
			body,
			true,
			0,
		)
		return nil
	}
	return m.executeCommit(subj, body, false)
}

func (m *App) executeCommit(subj, body string, amend bool) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	m.changesView.Subject.SetValue("")
	m.changesView.Body.SetValue("")
	m.changesView.Amend = false
	m.changesView.SubFocus = changesFocusFiles
	m.changesView.Subject.Blur()
	m.changesView.Body.Blur()
	m.busy = true
	return func() tea.Msg {
		err := client.CommitChanges(subj, body, amend)
		return gitOpDoneMsg{repoPath: repoPath, action: "Commit", message: "Committed: " + subj, err: err, reload: true}
	}
}

func (m *App) triggerAIGenerateCommit() tea.Cmd {
	if m.gitClient == nil || m.aiGenerating || m.isAIDisabled() {
		return nil
	}
	if len(m.statusFiles) == 0 {
		m.statusErr = m.tr.WorkingClean
		return nil
	}
	m.aiGenerating = true
	m.statusErr = ""
	m.statusMsg = m.tr.StatusAIGenerating
	return m.generateAICommitMsgCmd()
}

func buildAICommitPromptInputs(client *git.Client, statusFiles []git.FileChange) (statusSummary, diffText string) {
	hasStaged := false
	for _, f := range statusFiles {
		if f.Staged {
			hasStaged = true
			break
		}
	}

	var statusLines []string
	var diffParts []string
	for _, f := range statusFiles {
		if hasStaged && !f.Staged {
			continue
		}
		if !hasStaged && f.Staged {
			continue
		}
		st := f.WorkStatus
		prefix := "U"
		if f.Staged {
			st = f.IndexStatus
			prefix = "S"
		} else if f.Untracked {
			st = "?"
		}
		statusLines = append(statusLines, fmt.Sprintf("%s %s %s", prefix, st, f.Path))
		if client != nil {
			d, derr := client.WorkingDiff(f.Path, f.Staged)
			if derr == nil && strings.TrimSpace(d) != "" {
				diffParts = append(diffParts, d)
			}
		}
	}
	statusSummary = strings.Join(statusLines, "\n")
	diffText = strings.Join(diffParts, "\n")
	if strings.TrimSpace(diffText) == "" {
		diffText = statusSummary
	}
	return statusSummary, diffText
}

func formatRecentCommitSamples(commits []git.Commit) string {
	if len(commits) == 0 {
		return ""
	}
	const maxSamples = 10
	selected := make([]git.Commit, 0, maxSamples)
	for _, c := range commits {
		subj := strings.TrimSpace(c.Subject)
		if subj == "" {
			continue
		}
		if len(c.Parents) > 1 || strings.HasPrefix(subj, "Merge ") {
			continue
		}
		selected = append(selected, c)
		if len(selected) >= maxSamples {
			break
		}
	}
	if len(selected) == 0 {
		for _, c := range commits {
			if strings.TrimSpace(c.Subject) == "" {
				continue
			}
			selected = append(selected, c)
			if len(selected) >= maxSamples {
				break
			}
		}
	}
	if len(selected) == 0 {
		return ""
	}

	var b strings.Builder
	for i, c := range selected {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%d. %s", i+1, strings.TrimSpace(c.Subject))
		body := strings.ReplaceAll(strings.TrimSpace(c.Body), "\r\n", "\n")
		if body != "" {
			bodyCount := 0
			for _, rawLine := range strings.Split(body, "\n") {
				ln := strings.TrimRight(rawLine, " \t")
				if strings.TrimSpace(ln) == "" {
					continue
				}
				b.WriteString("\n   ")
				b.WriteString(ln)
				bodyCount++
				if bodyCount >= 4 {
					break
				}
			}
		}
	}
	return b.String()
}

func (m *App) generateAICommitMsgCmd() tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.aiGen++
	gen := m.aiGen
	repoPath := client.RepoPath
	agentSetting := ai.AgentAuto
	modelSetting := ""
	if m.cfg != nil {
		if strings.TrimSpace(m.cfg.AIAgent) != "" {
			agentSetting = strings.TrimSpace(m.cfg.AIAgent)
		}
		modelSetting = strings.TrimSpace(m.cfg.AIModel)
	}
	statusFiles := append([]git.FileChange(nil), m.statusFiles...)
	draftSubject := strings.TrimSpace(m.changesView.Subject.Value())
	draftBody := strings.TrimSpace(m.changesView.Body.Value())
	fallbackN := min(len(m.commits), 20)
	fallbackCommits := append([]git.Commit(nil), m.commits[:fallbackN]...)
	lang := m.lang

	return func() tea.Msg {
		resolvedAgent, err := ai.ResolveAgent(agentSetting)
		if err != nil {
			return aiCommitMsgLoadedMsg{repoPath: repoPath, gen: gen, err: err}
		}

		statusSummary, diffText := buildAICommitPromptInputs(client, statusFiles)
		recentCommits, logErr := client.RecentHeadCommits(15)
		if logErr != nil || len(recentCommits) == 0 {
			recentCommits = fallbackCommits
		}
		recentLog := formatRecentCommitSamples(recentCommits)

		subject, body, err := ai.GenerateCommitMessageWithOptions(context.Background(), ai.CommitMessageOptions{
			AgentSetting:  agentSetting,
			Model:         modelSetting,
			RepoPath:      repoPath,
			Diff:          diffText,
			StatusSummary: statusSummary,
			RecentLog:     recentLog,
			DraftSubject:  draftSubject,
			DraftBody:     draftBody,
			Lang:          lang,
		})
		return aiCommitMsgLoadedMsg{
			repoPath: repoPath,
			gen:      gen,
			agent:    resolvedAgent,
			subject:  subject,
			body:     body,
			err:      err,
		}
	}
}

// --- Async tea.Cmd builders ---

func (m *App) loadRepoCmd() tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.repoLoadGen++
	gen := m.repoLoadGen
	repoPath := client.RepoPath
	return func() tea.Msg {
		info, err := client.Info()
		if err != nil {
			return repoLoadedMsg{repoPath: repoPath, gen: gen, err: err}
		}
		commits, err := client.Log(0, "")
		if err != nil {
			return repoLoadedMsg{repoPath: repoPath, gen: gen, err: err}
		}
		graphRows := git.BuildGraph(commits)
		statusFiles, _ := client.Status()
		branches, _ := client.Branches()
		remotes, _ := client.Remotes()
		tags, _ := client.Tags()
		stashes, _ := client.Stashes()
		submodules, _ := client.Submodules()
		return repoLoadedMsg{
			repoPath:    repoPath,
			gen:         gen,
			info:        info,
			commits:     commits,
			graphRows:   graphRows,
			statusFiles: statusFiles,
			branches:    branches,
			remotes:     remotes,
			tags:        tags,
			stashes:     stashes,
			submodules:  submodules,
		}
	}
}

func (m *App) loadCommitDetailCmd(hash string) tea.Cmd {
	client := m.gitClient
	if client == nil || hash == "" {
		return nil
	}
	m.commitDetailGen++
	gen := m.commitDetailGen
	repoPath := client.RepoPath
	return func() tea.Msg {
		files, err := client.CommitFiles(hash)
		if err != nil {
			return commitDetailLoadedMsg{repoPath: repoPath, gen: gen, hash: hash, err: err}
		}
		diff, _ := client.CommitDiff(hash, "")
		tree, _ := client.FileTree(hash)
		return commitDetailLoadedMsg{
			repoPath: repoPath,
			gen:      gen,
			hash:     hash,
			files:    files,
			diff:     diff,
			tree:     tree,
		}
	}
}

func (m *App) loadCommitFileDiffCmd(hash, path string) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := client.RepoPath
	return func() tea.Msg {
		diff, err := client.CommitDiff(hash, path)
		return diffLoadedMsg{repoPath: repoPath, gen: gen, title: path, diff: diff, err: err}
	}
}

func (m *App) openBrandMenu() {
	menuX := max(1, m.toolbar.StatusBrandX1)
	menuY := max(2, m.height-5)
	m.openContextMenu(menuX, menuY, []contextMenuItem{
		{Label: "SparkleGit GitHub ↗", Action: "open_url", Payload: AppRepoURL},
		{Label: "Lawnect Inc. ↗", Action: "open_url", Payload: AppCompanyURL},
	})
}

func (m *App) openCommitTreeFilePreviewCmd(hash, relPath string) tea.Cmd {
	client := m.gitClient
	if client == nil || hash == "" || relPath == "" {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := client.RepoPath
	binaryMsg := m.tr.FileBinaryMsg
	imgErrFmt := m.tr.ImagePreviewErr
	innerW := clamp((m.width*92)/100, 48, max(48, m.width-4))
	innerH := clamp((m.height*86)/100-4, 12, max(12, m.height-6))
	maxCols := max(20, innerW-8)
	maxRows := max(8, innerH-6)
	return func() tea.Msg {
		data, err := client.ShowFileAtCommit(hash, relPath)
		if err != nil {
			return fileAtCommitLoadedMsg{repoPath: repoPath, gen: gen, relPath: relPath, hash: hash, err: err}
		}
		if IsImageFile(relPath) {
			rendered, imgErr := decodeAndRenderImage(bytes.NewReader(data), maxCols, maxRows)
			if imgErr != nil {
				return fileAtCommitLoadedMsg{
					repoPath:  repoPath,
					gen:       gen,
					relPath:   relPath,
					hash:      hash,
					binaryMsg: fmt.Sprintf(imgErrFmt, imgErr),
				}
			}
			return fileAtCommitLoadedMsg{
				repoPath: repoPath,
				gen:      gen,
				relPath:  relPath,
				hash:     hash,
				imageOut: rendered,
			}
		}
		const maxPreviewBytes = 512 * 1024
		truncated := false
		if len(data) > maxPreviewBytes {
			data = data[:maxPreviewBytes]
			truncated = true
		}
		sample := data
		if len(sample) > 4096 {
			sample = sample[:4096]
		}
		if bytes.IndexByte(sample, 0) != -1 {
			return fileAtCommitLoadedMsg{
				repoPath:  repoPath,
				gen:       gen,
				relPath:   relPath,
				hash:      hash,
				binaryMsg: binaryMsg,
			}
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		return fileAtCommitLoadedMsg{
			repoPath:  repoPath,
			gen:       gen,
			relPath:   relPath,
			hash:      hash,
			rawText:   text,
			truncated: truncated,
		}
	}
}

func (m *App) handleAIPanelClick(panelRelX, panelRelY, panelW, mouseY, middleH int) tea.Cmd {
	m.focus = FocusAI
	m.changesView.SubFocus = changesFocusFiles
	m.changesView.Subject.Blur()
	m.changesView.Body.Blur()

	if panelRelX >= m.aiChat.SBRelX && panelRelY >= m.aiChat.VPTopY && panelRelY < m.aiChat.VPTopY+m.aiChat.VPHeight {
		m.draggingScrollbar = "ai_panel"
		m.applyScrollbarDrag("ai_panel", mouseY, middleH, 0, 0)
		if m.aiChat.Loading || m.aiChat.RunningCmd {
			return nil
		}
		return m.aiChat.Input.Focus()
	}
	if panelRelY >= m.aiChat.VPTopY && panelRelY < m.aiChat.VPTopY+m.aiChat.VPHeight && panelRelX < m.aiChat.SBRelX {
		contentLine := m.aiChat.VP.YOffset + (panelRelY - m.aiChat.VPTopY)
		for _, sh := range m.aiChat.VPStarterHits {
			if contentLine == sh.Line && panelRelX >= sh.X1 && panelRelX < sh.X2 {
				return m.submitAIHelperText(sh.Command)
			}
		}
		for _, ch := range m.aiChat.VPCmdHits {
			if contentLine == ch.Line && panelRelX >= ch.X1 && panelRelX < ch.X2 {
				switch ch.Action {
				case "approve_all":
					return m.approveAllAICommandCards(ch.MsgIdx)
				case "reject_all":
					return m.rejectAllAICommandCards(ch.MsgIdx)
				case "approve":
					return m.approveAICommandCard(ch.MsgIdx, ch.CmdIdx)
				case "reject":
					return m.rejectAICommandCard(ch.MsgIdx, ch.CmdIdx)
				default:
					return m.runAICommandLine(ch.Command)
				}
			}
		}
		for _, nh := range m.aiChat.VPNavHits {
			if contentLine == nh.Line && panelRelX >= nh.X1 && panelRelX < nh.X2 {
				return m.handleAINavChipClick(nh)
			}
		}
	}
	for _, h := range m.aiChat.PaneRelHits {
		if panelRelY == h.Y && panelRelX >= h.X1 && panelRelX < h.X2 {
			switch {
			case h.ID == "ai_helper:close":
				m.aiChat.HistoryOpen = false
				m.closeAIHelperPanel()
				return nil
			case h.ID == "ai_helper:history":
				m.aiChat.HistoryOpen = !m.aiChat.HistoryOpen
				if m.aiChat.HistoryOpen {
					m.aiChat.HistoryCursor = 0
					for idx, s := range m.aiChat.Sessions {
						if s.ID != "" && s.ID == m.aiChat.CurrentSessionID {
							m.aiChat.HistoryCursor = idx
							break
						}
					}
					if m.aiChat.HistoryCursor < m.aiChat.HistoryOffset {
						m.aiChat.HistoryOffset = m.aiChat.HistoryCursor
					}
				}
				return m.aiChat.Input.Focus()
			case h.ID == "ai_helper:provider":
				m.aiChat.HistoryOpen = false
				return m.openAgentPickerModal()
			case h.ID == "ai_helper:clear":
				cmd := m.clearAIHelperChat()
				if m.aiChat.Loading || m.aiChat.RunningCmd {
					return cmd
				}
				return tea.Batch(m.aiChat.Input.Focus(), cmd)
			case h.ID == "ai_helper:clear_input":
				m.aiChat.Input.SetValue("")
				if m.aiChat.Loading || m.aiChat.RunningCmd {
					return nil
				}
				return m.aiChat.Input.Focus()
			case h.ID == "ai_helper:stop":
				m.aiChat.HistoryOpen = false
				return m.stopAIHelper()
			case h.ID == "ai_helper:toggle_auto":
				m.aiChat.HistoryOpen = false
				if m.cfg != nil {
					m.cfg.AIAutoMode = !m.cfg.AIAutoMode
					_ = config.Save(m.cfg)
				}
				m.aiChat.ContentDirty = true
				if m.aiChat.Loading || m.aiChat.RunningCmd {
					return nil
				}
				return m.aiChat.Input.Focus()
			case h.ID == "ai_helper:send":
				m.aiChat.HistoryOpen = false
				cmd := m.submitAIHelperPrompt()
				if m.aiChat.Loading || m.aiChat.RunningCmd {
					return cmd
				}
				return tea.Batch(m.aiChat.Input.Focus(), cmd)
			case strings.HasPrefix(h.ID, "ai_helper:run_cmd:"):
				m.aiChat.HistoryOpen = false
				if idx, err := strconv.Atoi(strings.TrimPrefix(h.ID, "ai_helper:run_cmd:")); err == nil {
					return m.runAISuggestedCommand(idx)
				}
			}
			return nil
		}
	}
	m.aiChat.HistoryOpen = false
	if m.aiChat.Loading || m.aiChat.RunningCmd {
		return nil
	}
	cmd := m.aiChat.Input.Focus()
	if panelRelY >= m.aiChat.InputBoxY1 && panelRelY <= m.aiChat.InputBoxY2 {
		setTextInputCursorFromCol(&m.aiChat.Input, panelRelX-m.aiChat.InputTextX1)
	}
	return cmd
}

func (m *App) openCommitFileSideBySideCmd(hash, path string) tea.Cmd {
	files := m.commitDiffFilesOrdered()
	idx := indexOfString(files, path)
	return m.openCommitFileSideBySideWithContextCmd(hash, path, files, idx)
}

func (m *App) openCommitFileSideBySideWithContextCmd(hash, path string, files []string, fileIdx int) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := client.RepoPath
	filesCopy := append([]string(nil), files...)
	return func() tea.Msg {
		diff, err := client.CommitDiff(hash, path)
		return diffModalLoadedMsg{
			repoPath:   repoPath,
			gen:        gen,
			title:      path,
			diff:       diff,
			err:        err,
			source:     "commit",
			commitHash: hash,
			files:      filesCopy,
			fileIdx:    fileIdx,
		}
	}
}

func (m *App) openWorkingSideBySideCmd(path string, staged bool) tea.Cmd {
	files := m.workingDiffFilesOrdered(staged)
	idx := indexOfString(files, path)
	return m.openWorkingSideBySideWithContextCmd(path, staged, files, idx)
}

func (m *App) openWorkingSideBySideWithContextCmd(path string, staged bool, files []string, fileIdx int) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := client.RepoPath
	label := path
	if staged {
		label = "[Staged] " + path
	}
	filesCopy := append([]string(nil), files...)
	return func() tea.Msg {
		diff, err := client.WorkingDiff(path, staged)
		return diffModalLoadedMsg{
			repoPath: repoPath,
			gen:      gen,
			title:    label,
			diff:     diff,
			err:      err,
			source:   "working",
			staged:   staged,
			files:    filesCopy,
			fileIdx:  fileIdx,
		}
	}
}

func indexOfString(list []string, target string) int {
	for i, s := range list {
		if s == target {
			return i
		}
	}
	return -1
}

func (m *App) syncSBSSourceCursor(source, path string) {
	switch source {
	case "commit":
		for i, cf := range m.commitFiles {
			if cf.Path == path {
				m.detail.FileCursor = i
				break
			}
		}
		for i, it := range m.detail.ChangedFlat {
			if !it.IsDir && it.FullPath == path {
				m.detail.ChangedCursor = i
				m.detail.ChangedSnap = true
				break
			}
		}
		for i, it := range m.detail.TreeFlat {
			if !it.IsDir && it.FullPath == path {
				m.detail.TreeCursor = i
				m.detail.TreeSnap = true
				break
			}
		}
	case "working":
		for i, r := range m.changesView.Rows {
			if !r.IsDir && r.File.Path == path {
				m.changesView.Cursor = i
				m.changesView.SnapToCursor = true
				break
			}
		}
	}
}

func (m *App) stepSideBySideFile(delta int) tea.Cmd {
	if m.modal.Kind != ModalSideBySideDiff {
		return nil
	}
	s := &m.modal.SBSDiff
	if len(s.Files) <= 1 || s.FileIdx < 0 || s.FileIdx >= len(s.Files) {
		return nil
	}
	nextIdx := s.FileIdx + delta
	if nextIdx < 0 || nextIdx >= len(s.Files) {
		return nil
	}
	nextPath := s.Files[nextIdx]
	m.syncSBSSourceCursor(s.Source, nextPath)

	if m.gitClient == nil {
		s.FileIdx = nextIdx
		s.Offset = 0
		if s.Source == "working" && s.Staged {
			s.Title = "[Staged] " + nextPath
		} else {
			s.Title = nextPath
		}
		return nil
	}

	switch s.Source {
	case "commit":
		return m.openCommitFileSideBySideWithContextCmd(s.CommitHash, nextPath, s.Files, nextIdx)
	case "working":
		return m.openWorkingSideBySideWithContextCmd(nextPath, s.Staged, s.Files, nextIdx)
	}
	return nil
}

func (m *App) toggleSideBySideStage() tea.Cmd {
	if m.modal.Kind != ModalSideBySideDiff {
		return nil
	}
	s := &m.modal.SBSDiff
	if s.Source != "working" || s.FileIdx < 0 || s.FileIdx >= len(s.Files) {
		return nil
	}
	curPath := s.Files[s.FileIdx]
	wasStaged := s.Staged
	remaining := make([]string, 0, len(s.Files)-1)
	for i, p := range s.Files {
		if i != s.FileIdx {
			remaining = append(remaining, p)
		}
	}
	if len(remaining) == 0 {
		m.closeModal()
		if wasStaged {
			return m.unstageFileCmd(curPath)
		}
		return m.stageFileCmd(curPath)
	}
	if m.busyAction == "sbs_stage" {
		return nil
	}

	nextIdx := min(s.FileIdx, len(remaining)-1)
	nextPath := remaining[nextIdx]
	s.Files = remaining
	s.FileIdx = nextIdx
	s.Offset = 0
	m.syncSBSSourceCursor("working", nextPath)

	if m.gitClient == nil {
		if wasStaged {
			s.Title = "[Staged] " + nextPath
		} else {
			s.Title = nextPath
		}
		return nil
	}
	m.busy = true
	m.busyAction = "sbs_stage"
	return m.sbsToggleStageAndAdvanceCmd(curPath, wasStaged, nextPath, remaining, nextIdx)
}

func (m *App) sbsToggleStageAndAdvanceCmd(curPath string, staged bool, nextPath string, files []string, fileIdx int) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := client.RepoPath
	filesCopy := append([]string(nil), files...)
	return func() tea.Msg {
		var opErr error
		if staged {
			opErr = client.UnstageFile(curPath)
		} else {
			opErr = client.StageFile(curPath)
		}
		if opErr != nil {
			return sbsStageDoneMsg{repoPath: repoPath, gen: gen, curPath: curPath, opErr: opErr}
		}
		diff, diffErr := client.WorkingDiff(nextPath, staged)
		return sbsStageDoneMsg{
			repoPath: repoPath,
			gen:      gen,
			curPath:  curPath,
			nextPath: nextPath,
			staged:   staged,
			files:    filesCopy,
			fileIdx:  fileIdx,
			diff:     diff,
			diffErr:  diffErr,
		}
	}
}

func (m *App) loadWorkingDiffCmd(path string, staged bool) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := client.RepoPath
	label := path
	if staged {
		label = "[Staged] " + path
	}
	return func() tea.Msg {
		diff, err := client.WorkingDiff(path, staged)
		return diffLoadedMsg{repoPath: repoPath, gen: gen, title: label, diff: diff, err: err}
	}
}

func repoCacheKey(owner, repo, repoPath string) string {
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	if owner != "" && repo != "" {
		return strings.ToLower(owner + "/" + repo)
	}
	if strings.TrimSpace(repoPath) != "" {
		return filepath.Clean(repoPath)
	}
	return ""
}

func (m *App) activeRepoCacheKey() string {
	owner, repo := "", ""
	if m.repoInfo != nil {
		owner = m.repoInfo.GitHubOwner
		repo = m.repoInfo.GitHubRepo
	}
	return repoCacheKey(owner, repo, m.activeRepoPath())
}

func (m *App) saveRepoCacheCmd(key string, fn func(*config.RepoCache)) tea.Cmd {
	store := m.cache
	if store == nil || strings.TrimSpace(key) == "" || fn == nil {
		return nil
	}
	return func() tea.Msg {
		_ = store.UpdateRepoCache(key, fn)
		return nil
	}
}

func (m *App) applyRepoCache(owner, repo, repoPath string) {
	if m.cache == nil {
		return
	}
	key := repoCacheKey(owner, repo, repoPath)
	if key == "" {
		return
	}
	if clean := filepath.Clean(repoPath); clean != "" {
		if m.repoCacheKeys == nil {
			m.repoCacheKeys = make(map[string]string)
		}
		m.repoCacheKeys[clean] = key
	}
	rc, err := m.cache.LoadRepoCache(key)
	if err != nil || rc == nil {
		return
	}

	if clean := filepath.Clean(repoPath); clean != "" {
		switch rc.Visibility {
		case "public":
			m.repoVis = visPublic
			m.repoVisCache[clean] = visPublic
		case "private":
			m.repoVis = visPrivate
			m.repoVisCache[clean] = visPrivate
		}
	}

	if len(rc.CommitChecks) > 0 {
		if m.commitChecks == nil {
			m.commitChecks = make(map[string]*github.CheckSummary)
			m.commitChecksInFlight = make(map[string]bool)
		}
		updated := false
		for sha, st := range rc.CommitChecks {
			if st != "success" && st != "failure" && st != "pending" {
				continue
			}
			if _, exists := m.commitChecks[sha]; !exists {
				m.commitChecks[sha] = &github.CheckSummary{State: st}
				updated = true
			}
		}
		if updated {
			m.invalidateCommitVisualRows()
			m.detail.lastCommitVPValid = false
		}
	}

	if rc.IssuesState == m.issuesView.State && len(rc.Issues) > 0 && len(m.issues) == 0 {
		var cachedIssues []github.Issue
		if json.Unmarshal(rc.Issues, &cachedIssues) == nil {
			m.issues = cachedIssues
			m.issuesView.Cursor = clamp(m.issuesView.Cursor, 0, max(0, len(m.filteredIssues())-1))
			m.detail.lastGHVPValid = false
		}
	}

	if rc.PRsState == m.prsView.State && len(rc.PRs) > 0 && len(m.prs) == 0 {
		var cachedPRs []github.PullRequest
		if json.Unmarshal(rc.PRs, &cachedPRs) == nil {
			m.prs = cachedPRs
			m.prsView.Cursor = clamp(m.prsView.Cursor, 0, max(0, len(m.filteredPRs())-1))
			m.detail.lastGHVPValid = false
		}
	}

	m.applyAIChatHistoryCache(rc.AIChats)
	m.invalidateSidebarItems()
}

func (m *App) loadCommitCheckCmd(sha string) tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" || sha == "" {
		return nil
	}
	if m.commitChecksInFlight[sha] {
		return nil
	}
	if existing, cached := m.commitChecks[sha]; cached && existing != nil && existing.State != "pending" {
		return nil
	}
	if m.commitChecksInFlight == nil {
		m.commitChecksInFlight = make(map[string]bool)
	}
	m.commitChecksInFlight[sha] = true
	gh := m.ghClient
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	owner, repo := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		summary, err := gh.GetCommitChecks(ctx, owner, repo, sha)
		return commitChecksLoadedMsg{repoPath: repoPath, gen: gen, sha: sha, summary: summary, err: err}
	}
}

func (m *App) loadRecentCommitChecksCmd() tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		return nil
	}
	gh := m.ghClient
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	owner, repo := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		checks, err := gh.ListRecentCommitChecks(ctx, owner, repo)
		return bulkCommitChecksLoadedMsg{repoPath: repoPath, gen: gen, checks: checks, err: err}
	}
}

func (m *App) loadTagChecksCmds(limit int) []tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" || len(m.tags) == 0 {
		return nil
	}
	var cmds []tea.Cmd
	seen := make(map[string]bool, limit)
	start := 0
	if m.sidebar.RefsBotTab == 0 && m.sidebar.BotOffset > 0 {
		start = clamp(m.sidebar.BotOffset, 0, len(m.tags)-1)
	}
	n := len(m.tags)
	for off := 0; off < n; off++ {
		tg := m.tags[(start+off)%n]
		if tg.Hash == "" || seen[tg.Hash] || m.commitChecksInFlight[tg.Hash] {
			continue
		}
		if existing, cached := m.commitChecks[tg.Hash]; cached && existing != nil && existing.State != "pending" {
			continue
		}
		seen[tg.Hash] = true
		if cmd := m.loadCommitCheckCmd(tg.Hash); cmd != nil {
			cmds = append(cmds, cmd)
			if len(cmds) >= limit {
				break
			}
		}
	}
	return cmds
}

func (m *App) fetchRepoVisibilityCmd(repoPath, owner, repo string) tea.Cmd {
	if owner == "" || repo == "" || repoPath == "" {
		return nil
	}
	client := m.ghClient
	if client == nil {
		client = github.NewClient("")
	}
	gen := m.repoLoadGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		r, err := client.GetRepo(ctx, owner, repo)
		if err != nil || r == nil {
			return repoVisibilityLoadedMsg{repoPath: repoPath, gen: gen, vis: visUnknown}
		}
		vis := visPublic
		if r.Private || strings.EqualFold(r.Visibility, "private") || strings.EqualFold(r.Visibility, "internal") {
			vis = visPrivate
		}
		return repoVisibilityLoadedMsg{repoPath: repoPath, gen: gen, vis: vis}
	}
}

func (m *App) updateGHItemPlanningStatusCmd(statusID, statusName string, isPR bool, number int, duplicateNumber int) tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" || strings.TrimSpace(statusID) == "" {
		return nil
	}
	nodeID := ""
	if isPR {
		for i := range m.prs {
			if m.prs[i].Number == number {
				nodeID = m.prs[i].NodeID
				break
			}
		}
	} else {
		for i := range m.issues {
			if m.issues[i].Number == number {
				nodeID = m.issues[i].NodeID
				break
			}
		}
	}
	if strings.TrimSpace(nodeID) == "" {
		m.statusErr = "Update failed: missing issue node ID (reload issues and retry)"
		return nil
	}
	gh := m.ghClient
	owner, repo := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	m.busy = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if isPR {
			pr, err := gh.SetPullRequestPlanningStatus(ctx, nodeID, statusID)
			return ghPlanningStatusUpdatedMsg{repoPath: repoPath, gen: gen, number: number, isPR: true, pr: pr, err: err, status: statusName}
		}
		dupID := ""
		if duplicateNumber > 0 {
			id, err := gh.ResolveIssueNodeID(ctx, owner, repo, duplicateNumber)
			if err != nil {
				return ghPlanningStatusUpdatedMsg{repoPath: repoPath, gen: gen, number: number, err: err, status: statusName}
			}
			dupID = id
		}
		issue, err := gh.SetIssuePlanningStatus(ctx, nodeID, statusID, dupID)
		return ghPlanningStatusUpdatedMsg{repoPath: repoPath, gen: gen, number: number, issue: issue, err: err, status: statusName}
	}
}

func (m *App) updateGHItemStateCmd(owner, repo string, number int, isPR bool, state string) tea.Cmd {
	gh := m.ghClient
	if gh == nil {
		return nil
	}
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		issue, err := gh.UpdateIssueState(ctx, owner, repo, number, state)
		return ghItemUpdatedMsg{repoPath: repoPath, gen: gen, number: number, isPR: isPR, issue: issue, err: err}
	}
}

func (m *App) loadCommitCheckRunsCmd(sha string) tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" || sha == "" {
		return nil
	}
	if _, ok := m.commitCheckRuns[sha]; ok {
		return nil
	}
	if m.commitCheckRunsLoading[sha] {
		return nil
	}
	if m.commitCheckRunsLoading == nil {
		m.commitCheckRunsLoading = make(map[string]bool)
	}
	m.commitCheckRunsLoading[sha] = true
	gh := m.ghClient
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	owner, repo := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		runs, err := gh.ListCheckRuns(ctx, owner, repo, sha)
		return commitCheckRunsLoadedMsg{repoPath: repoPath, gen: gen, sha: sha, runs: runs, err: err}
	}
}

func (m *App) ensureSelectedCommitCheckRunsCmd() tea.Cmd {
	cm := m.selectedCommit()
	if cm == nil {
		return nil
	}
	return m.loadCommitCheckRunsCmd(cm.Hash)
}

func (m *App) loadPRsCmd() tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		return nil
	}
	m.ghLoading = true
	m.showGHSpinner = false
	m.ghLoadSpinGen++
	spinGen := m.ghLoadSpinGen
	gh := m.ghClient
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	owner, repo, state := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, m.prsView.State
	fetchCmd := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		prs, err := gh.ListPullRequests(ctx, owner, repo, state)
		var statuses []github.PlanningStatus
		if err == nil {
			statuses, _ = gh.ListPlanningStatuses(ctx, owner, repo)
			_ = gh.EnrichPullRequestPlanningStatuses(ctx, prs)
		}
		return prsLoadedMsg{repoPath: repoPath, gen: gen, state: state, prs: prs, planningStatuses: statuses, err: err}
	}
	tickCmd := tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return ghLoadSpinnerMsg{gen: spinGen} })
	return tea.Batch(fetchCmd, tickCmd)
}

func (m *App) createPRCmd(owner, repo, title, body, head, base string, draft bool) tea.Cmd {
	gh := m.ghClient
	if gh == nil {
		return nil
	}
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		pr, err := gh.CreatePullRequest(ctx, owner, repo, title, body, head, base, draft)
		return prCreatedMsg{repoPath: repoPath, gen: gen, pr: pr, err: err}
	}
}

func (m *App) loadIssuesCmd() tea.Cmd {
	if m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		return nil
	}
	m.ghLoading = true
	m.showGHSpinner = false
	m.ghLoadSpinGen++
	spinGen := m.ghLoadSpinGen
	gh := m.ghClient
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	owner, repo, state := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, m.issuesView.State
	fetchCmd := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		issues, err := gh.ListIssues(ctx, owner, repo, state)
		var statuses []github.PlanningStatus
		if err == nil {
			statuses, _ = gh.ListPlanningStatuses(ctx, owner, repo)
			_ = gh.EnrichIssuePlanningStatuses(ctx, issues)
		}
		return issuesLoadedMsg{repoPath: repoPath, gen: gen, state: state, issues: issues, planningStatuses: statuses, err: err}
	}
	tickCmd := tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return ghLoadSpinnerMsg{gen: spinGen} })
	return tea.Batch(fetchCmd, tickCmd)
}

func (m *App) createIssueCmd(owner, repo, title, body string) tea.Cmd {
	gh := m.ghClient
	if gh == nil {
		return nil
	}
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		iss, err := gh.CreateIssue(ctx, owner, repo, title, body)
		return issueCreatedMsg{repoPath: repoPath, gen: gen, issue: iss, err: err}
	}
}

func (m *App) detailImageDims() (maxCols, maxRows int) {
	_, mainW, middleH, _, detailH := m.layout()
	rightW := mainW
	maxRows = max(8, min(18, detailH/2))
	if !m.isHorizontalLayout() {
		_, rightW = m.ghSplitWidths(mainW)
		maxRows = max(8, min(18, middleH/2))
	}
	maxCols = max(24, rightW-8)
	return maxCols, maxRows
}

func (m *App) maybeLoadGHDetailAssetsCmd() tea.Cmd {
	var cmds []tea.Cmd
	if imgCmd := m.maybeLoadDetailImageCmd(); imgCmd != nil {
		cmds = append(cmds, imgCmd)
	}
	num, _, _, _, ok := m.activeGHItem()
	if ok {
		if cCmd := m.loadGHCommentsCmd(num, false); cCmd != nil {
			cmds = append(cmds, cCmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *App) loadGHCommentsCmd(number int, force bool) tea.Cmd {
	if number <= 0 || m.ghClient == nil || m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		return nil
	}
	if !force {
		if _, cached := m.ghComments[number]; cached {
			return nil
		}
		if m.ghCommentsLoading[number] {
			return nil
		}
	}
	if m.ghCommentsLoading == nil {
		m.ghCommentsLoading = make(map[int]bool)
	}
	m.ghCommentsLoading[number] = true
	gh := m.ghClient
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	owner, repo := m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		comments, err := gh.ListIssueComments(ctx, owner, repo, number)
		return ghCommentsLoadedMsg{repoPath: repoPath, gen: gen, number: number, comments: comments, err: err}
	}
}

func (m *App) createCommentCmd(owner, repo string, number int, body string) tea.Cmd {
	gh := m.ghClient
	if gh == nil {
		return nil
	}
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		comment, err := gh.CreateIssueComment(ctx, owner, repo, number, body)
		return ghCommentCreatedMsg{repoPath: repoPath, gen: gen, number: number, comment: comment, err: err}
	}
}

func (m *App) updateGHItemCmd(owner, repo string, number int, isPR bool, title, body string) tea.Cmd {
	gh := m.ghClient
	if gh == nil {
		return nil
	}
	gen := m.ghGen
	repoPath := m.activeRepoPath()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		issue, err := gh.UpdateIssue(ctx, owner, repo, number, title, body)
		return ghItemUpdatedMsg{repoPath: repoPath, gen: gen, number: number, isPR: isPR, issue: issue, err: err}
	}
}

func (m *App) maybeLoadDetailImageCmd() tea.Cmd {
	var body string
	switch m.activeView {
	case ViewIssues:
		if iss := m.selectedIssue(); iss != nil {
			body = iss.Body
		}
	case ViewPullRequests:
		if pr := m.selectedPR(); pr != nil {
			body = pr.Body
		}
	default:
		return nil
	}
	imgs := ExtractMarkdownImages(body)
	if len(imgs) == 0 {
		return nil
	}
	rawURL := imgs[0].URL
	maxCols, maxRows := m.detailImageDims()
	imgKey := imageCacheKey{url: rawURL, maxCols: maxCols, maxRows: maxRows}
	if _, ok := m.detailImageCache[imgKey]; ok {
		return nil
	}
	if m.detailImageLoading[imgKey] {
		return nil
	}
	if m.detailImageLoading == nil {
		m.detailImageLoading = make(map[imageCacheKey]bool)
	}
	m.detailImageLoading[imgKey] = true
	return m.loadImageURLCmd(rawURL, maxCols, maxRows)
}

func (m *App) loadImageURLCmd(rawURL string, maxCols, maxRows int) tea.Cmd {
	token := ""
	if m.cfg != nil {
		token = m.cfg.GitHub.AccessToken
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		rendered, err := RenderImageFromURL(ctx, rawURL, token, maxCols, maxRows)
		return imageRenderedMsg{url: rawURL, maxCols: maxCols, maxRows: maxRows, rendered: rendered, err: err}
	}
}

func (m *App) pullCmd() tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	m.busy = true
	m.busyAction = "pull"
	m.statusMsg = m.tr.StatusPulling
	return func() tea.Msg {
		out, err := client.Pull()
		msg := gitOpDoneMsg{repoPath: repoPath, action: "Pull", message: firstLine(out, "Pulled latest changes"), err: err, reload: true}
		if err != nil {
			msg.conflicts, _ = client.ConflictFiles()
			if len(msg.conflicts) > 0 {
				msg.staged, _ = client.StagedMergeFiles()
			}
		}
		return msg
	}
}

func countChosenConflictHunks(choices []git.ConflictHunkChoice) int {
	n := 0
	for _, ch := range choices {
		if ch.UseOurs || ch.UseTheirs {
			n++
		}
	}
	return n
}

func (m *App) initConflictHunkChoices() {
	m.modal.clearConflictRenderCache()
	if len(m.modal.Conflicts) == 0 {
		m.modal.ConflictHunkChoices = nil
		return
	}
	f := m.modal.Conflicts[clamp(m.modal.ConflictCursor, 0, len(m.modal.Conflicts)-1)]
	if f.Binary || f.Content == "" {
		m.modal.ConflictHunkChoices = nil
		return
	}
	hunkCount := countConflictHunks(f.Content)
	if hunkCount > 0 {
		m.modal.ConflictHunkChoices = make([]git.ConflictHunkChoice, hunkCount)
	} else {
		m.modal.ConflictHunkChoices = nil
	}
}

func (m *App) openConflictModal(files []git.ConflictFile) {
	var staged []string
	if m.gitClient != nil {
		staged, _ = m.gitClient.StagedMergeFiles()
	}
	m.openConflictModalWithStaged(files, staged)
}

func recordTrackedConflictPaths(tracked map[string]bool, files []git.ConflictFile) map[string]bool {
	if len(files) == 0 {
		return tracked
	}
	if tracked == nil {
		tracked = make(map[string]bool, len(files))
	}
	for _, f := range files {
		if p := filepath.ToSlash(strings.TrimSpace(f.Path)); p != "" {
			tracked[p] = true
		}
	}
	return tracked
}

func mergeStagedList(gitStaged []string, tracked map[string]bool, currentConflicts []git.ConflictFile) []string {
	conflictSet := make(map[string]bool, len(currentConflicts))
	for _, f := range currentConflicts {
		if p := filepath.ToSlash(strings.TrimSpace(f.Path)); p != "" {
			conflictSet[p] = true
		}
	}
	seen := make(map[string]bool, len(gitStaged)+len(tracked))
	out := make([]string, 0, len(gitStaged)+len(tracked))
	add := func(raw string) {
		p := filepath.ToSlash(strings.TrimSpace(raw))
		if p == "" || conflictSet[p] || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, p := range gitStaged {
		add(p)
	}
	for p, ok := range tracked {
		if ok {
			add(p)
		}
	}
	sort.Strings(out)
	return out
}

func (m *App) openConflictModalWithStaged(files []git.ConflictFile, staged []string) {
	m.closeModal()
	m.modal.Kind = ModalMergeConflict
	m.modal.Conflicts = files
	m.modal.ConflictTrackedPaths = recordTrackedConflictPaths(nil, files)
	m.modal.ConflictStaged = mergeStagedList(staged, m.modal.ConflictTrackedPaths, files)
	m.modal.ConflictCursor = 0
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
	m.modal.ConflictTreeExpanded = make(map[string]bool)
	m.modal.ConflictStagedOffset = 0
	m.modal.ConflictStagedTotal = 0
	m.modal.ConflictStagedTopY = 0
	m.modal.ConflictStagedH = 0
	m.modal.ConflictStagedExpanded = make(map[string]bool)
	m.initConflictHunkChoices()
}

func (m *App) selectConflictFile(idx int) {
	if len(m.modal.Conflicts) == 0 {
		m.modal.ConflictCursor = 0
		m.modal.ConflictScroll = 0
		m.modal.ConflictHunkChoices = nil
		m.modal.clearConflictCache()
		return
	}
	idx = clamp(idx, 0, len(m.modal.Conflicts)-1)
	if idx != m.modal.ConflictCursor {
		m.modal.ConflictCursor = idx
		m.modal.ConflictScroll = 0
		m.modal.clearConflictCache()
		m.initConflictHunkChoices()
	}
	if m.modal.ConflictTreeExpanded == nil {
		m.modal.ConflictTreeExpanded = make(map[string]bool)
	}
	p := filepath.ToSlash(strings.TrimSpace(m.modal.Conflicts[idx].Path))
	parts := strings.Split(p, "/")
	var acc strings.Builder
	for i := 0; i < len(parts)-1; i++ {
		if parts[i] == "" {
			continue
		}
		if acc.Len() > 0 {
			acc.WriteByte('/')
		}
		acc.WriteString(parts[i])
		m.modal.ConflictTreeExpanded[acc.String()] = true
	}
	treeH := m.modal.ConflictTreeH
	if treeH <= 0 {
		treeH = m.modal.ConflictViewH
	}
	if treeH > 0 {
		rows := buildConflictTreeRows(m.modal.Conflicts, m.modal.ConflictTreeExpanded)
		for ri, r := range rows {
			if !r.IsDir && r.ConflictIdx == idx {
				if ri < m.modal.ConflictTreeOffset {
					off := ri
					for off > 0 && rows[off-1].IsDir && (ri-off+1) < treeH {
						off--
					}
					m.modal.ConflictTreeOffset = off
				} else if ri >= m.modal.ConflictTreeOffset+treeH {
					m.modal.ConflictTreeOffset = ri - treeH + 1
				}
				break
			}
		}
	}
}

func (m *App) stepConflictFile(delta int) {
	if len(m.modal.Conflicts) <= 1 {
		return
	}
	next := clamp(m.modal.ConflictCursor+delta, 0, len(m.modal.Conflicts)-1)
	m.selectConflictFile(next)
}

func (m *App) captureConflictSnapshot() *conflictModalSnapshot {
	snap := &conflictModalSnapshot{
		Files:        append([]git.ConflictFile(nil), m.modal.Conflicts...),
		Staged:       append([]string(nil), m.modal.ConflictStaged...),
		Cursor:       m.modal.ConflictCursor,
		Focus:        m.modal.ConflictFocus,
		Scroll:       m.modal.ConflictScroll,
		TreeOffset:   m.modal.ConflictTreeOffset,
		StagedOffset: m.modal.ConflictStagedOffset,
		HunkChoices:  append([]git.ConflictHunkChoice(nil), m.modal.ConflictHunkChoices...),
	}
	if len(m.modal.ConflictTrackedPaths) > 0 {
		snap.TrackedPaths = make(map[string]bool, len(m.modal.ConflictTrackedPaths))
		for k, v := range m.modal.ConflictTrackedPaths {
			snap.TrackedPaths[k] = v
		}
	}
	if len(m.modal.ConflictTreeExpanded) > 0 {
		snap.TreeExpanded = make(map[string]bool, len(m.modal.ConflictTreeExpanded))
		for k, v := range m.modal.ConflictTreeExpanded {
			snap.TreeExpanded[k] = v
		}
	}
	if len(m.modal.ConflictStagedExpanded) > 0 {
		snap.StagedExpanded = make(map[string]bool, len(m.modal.ConflictStagedExpanded))
		for k, v := range m.modal.ConflictStagedExpanded {
			snap.StagedExpanded[k] = v
		}
	}
	return snap
}

func (m *App) applyConflictSnapshot(snap *conflictModalSnapshot) {
	m.modal.Kind = ModalMergeConflict
	m.modal.clearConflictCache()
	m.modal.Conflicts = append([]git.ConflictFile(nil), snap.Files...)
	m.modal.ConflictTrackedPaths = make(map[string]bool, len(snap.TrackedPaths))
	for k, v := range snap.TrackedPaths {
		m.modal.ConflictTrackedPaths[k] = v
	}
	m.modal.ConflictStaged = mergeStagedList(snap.Staged, m.modal.ConflictTrackedPaths, snap.Files)
	if len(m.modal.Conflicts) > 0 {
		m.modal.ConflictCursor = clamp(snap.Cursor, 0, len(m.modal.Conflicts)-1)
	} else {
		m.modal.ConflictCursor = 0
	}
	m.modal.ConflictFocus = clamp(snap.Focus, 0, 1)
	m.modal.ConflictScroll = max(0, snap.Scroll)
	m.modal.ConflictTreeOffset = max(0, snap.TreeOffset)
	m.modal.ConflictStagedOffset = max(0, snap.StagedOffset)
	m.modal.ConflictTreeExpanded = make(map[string]bool, len(snap.TreeExpanded))
	for k, v := range snap.TreeExpanded {
		m.modal.ConflictTreeExpanded[k] = v
	}
	m.modal.ConflictStagedExpanded = make(map[string]bool, len(snap.StagedExpanded))
	for k, v := range snap.StagedExpanded {
		m.modal.ConflictStagedExpanded[k] = v
	}
	if len(snap.HunkChoices) > 0 {
		m.modal.ConflictHunkChoices = append([]git.ConflictHunkChoice(nil), snap.HunkChoices...)
	} else {
		m.initConflictHunkChoices()
	}
}

func (m *App) restoreConflictModal(snap *conflictModalSnapshot) {
	if snap == nil {
		m.closeModal()
		return
	}
	m.closeModal()
	m.applyConflictSnapshot(snap)
}

func (m *App) openAbortMergeConfirm() {
	snap := m.captureConflictSnapshot()
	title := "Abort merge?"
	msg := "Git will restore the pre-merge state and discard conflict resolutions made during this merge."
	if m.tr.Lang == "ko" {
		title = "병합 중단"
		msg = "진행 중인 병합을 중단하고 충돌 이전 상태로 되돌릴까요?"
	}
	m.openConfirm(title, msg, true, "abort_merge", "", "", false, 0)
	m.modal.Confirm.ConflictFiles = snap.Files
	m.modal.Confirm.ConflictReturn = snap
}

func (m *App) openResolveConflictConfirm(mode string) {
	if len(m.modal.Conflicts) == 0 {
		return
	}
	idx := clamp(m.modal.ConflictCursor, 0, len(m.modal.Conflicts)-1)
	f := m.modal.Conflicts[idx]
	if f.Binary && mode == git.ResolveConflictBoth {
		return
	}
	isKo := m.tr.Lang == "ko"
	var title, msg string
	switch mode {
	case git.ResolveConflictOurs:
		title = "Apply Current (HEAD)"
		msg = fmt.Sprintf("Apply 'Current (HEAD)' to the entire %s and stage?", f.Path)
		if isKo {
			title = "현재 (HEAD) 적용"
			msg = fmt.Sprintf("%s 파일 전체에 '현재 (HEAD)' 내용을 적용하고 스테이지할까요?", f.Path)
		}
	case git.ResolveConflictTheirs:
		title = "Apply Incoming (Theirs)"
		msg = fmt.Sprintf("Apply 'Incoming (Theirs)' to the entire %s and stage?", f.Path)
		if isKo {
			title = "수신 (Incoming) 적용"
			msg = fmt.Sprintf("%s 파일 전체에 '수신 (Incoming)' 내용을 적용하고 스테이지할까요?", f.Path)
		}
	case git.ResolveConflictBoth:
		title = "Apply Both"
		msg = fmt.Sprintf("Apply both sides to the entire %s and stage?", f.Path)
		if isKo {
			title = "둘 다 적용"
			msg = fmt.Sprintf("%s 파일 전체에 '둘 다' 내용을 적용하고 스테이지할까요?", f.Path)
		}
	default:
		return
	}
	snap := m.captureConflictSnapshot()
	m.openConfirm(title, msg, true, "resolve_conflict", f.Path, mode, false, idx)
	m.modal.Confirm.ConflictFiles = snap.Files
	m.modal.Confirm.ConflictReturn = snap
}

func loadConflictState(c *git.Client) ([]git.ConflictFile, []string, error) {
	files, err := c.ConflictFiles()
	if err != nil {
		return files, nil, err
	}
	staged, stagedErr := c.StagedMergeFiles()
	return files, staged, stagedErr
}

func (m *App) refreshConflictCmd() tea.Cmd {
	if m.gitClient == nil {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	m.busy = true
	m.busyAction = "refresh conflicts"
	return func() tea.Msg {
		files, staged, err := loadConflictState(c)
		return mergeConflictRefreshMsg{repoPath: repo, files: files, staged: staged, err: err}
	}
}

func (m *App) reopenConflictFileCmd(path string) tea.Cmd {
	if m.gitClient == nil || path == "" {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	m.busy = true
	m.busyAction = "reopen conflict"
	return func() tea.Msg {
		err := c.ReopenConflictFile(path)
		files, staged, readErr := loadConflictState(c)
		if err == nil {
			err = readErr
		}
		return mergeConflictRefreshMsg{repoPath: repo, files: files, staged: staged, selectPath: path, err: err}
	}
}

func (m *App) resolveConflictCmd(mode string) tea.Cmd {
	if m.gitClient == nil || len(m.modal.Conflicts) == 0 {
		return nil
	}
	idx := clamp(m.modal.ConflictCursor, 0, len(m.modal.Conflicts)-1)
	if m.modal.Conflicts[idx].Binary && mode == git.ResolveConflictBoth {
		return nil
	}
	return m.resolveConflictForPathCmd(m.modal.Conflicts[idx].Path, mode)
}

func (m *App) resolveConflictForPathCmd(path, mode string) tea.Cmd {
	if m.gitClient == nil || path == "" {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	m.busy = true
	m.busyAction = "resolve conflict"
	return func() tea.Msg {
		err := c.ResolveConflict(path, mode)
		files, staged, readErr := loadConflictState(c)
		if err == nil {
			err = readErr
		}
		return mergeConflictRefreshMsg{repoPath: repo, files: files, staged: staged, err: err}
	}
}

func (m *App) fixConflictWithAssistant() tea.Cmd {
	files := append([]git.ConflictFile(nil), m.modal.Conflicts...)
	selPath := ""
	if len(files) > 0 {
		selPath = files[clamp(m.modal.ConflictCursor, 0, len(files)-1)].Path
	}
	m.closeModal()
	if m.isAIDisabled() {
		return nil
	}
	if m.activeView == ViewLocalChanges {
		m.activeView = ViewCommits
		m.sidebar.Mode = sidebarModeGit
		m.sidebar.NavCursor = 0
		m.persistActiveViewState(false)
	}
	clearCmd := m.clearAIHelperChat()
	openCmd := m.openAIHelperPanel()

	var paths []string
	for _, f := range files {
		paths = append(paths, "- "+f.Path)
	}
	fileList := strings.Join(paths, "\n")

	var prompt string
	if m.tr.Lang == "ko" {
		if fileList != "" {
			prompt = fmt.Sprintf("현재 병합 충돌이 발생한 파일들을 안전하게 해결하고 스테이지(git add)까지 도와주세요.\n\n현재 선택된 파일: %s\n\n충돌 파일 목록:\n%s", selPath, fileList)
		} else {
			prompt = "현재 진행 중인 병합 상태를 확인하고 남은 충돌 해결 및 병합 완료를 도와주세요."
		}
	} else {
		if fileList != "" {
			prompt = fmt.Sprintf("Please inspect and resolve the current merge conflicts safely and stage the resolved files.\n\nSelected file: %s\n\nConflicted files:\n%s", selPath, fileList)
		} else {
			prompt = "Please check the current merge state and help me complete the merge."
		}
	}

	submitCmd := m.submitAIHelperText(prompt)
	var cmds []tea.Cmd
	if clearCmd != nil {
		cmds = append(cmds, clearCmd)
	}
	if openCmd != nil {
		cmds = append(cmds, openCmd)
	}
	if submitCmd != nil {
		cmds = append(cmds, submitCmd)
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *App) stageConflictCmd() tea.Cmd {
	if m.gitClient == nil || len(m.modal.Conflicts) == 0 {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	f := m.modal.Conflicts[clamp(m.modal.ConflictCursor, 0, len(m.modal.Conflicts)-1)]
	path := f.Path
	choices := m.modal.ConflictHunkChoices
	chosenCount := countChosenConflictHunks(choices)
	if !f.Binary && len(choices) > 0 && chosenCount > 0 {
		if chosenCount < len(choices) {
			if m.tr.Lang == "ko" {
				m.statusErr = fmt.Sprintf("남은 충돌 블록을 선택하세요 (%d/%d)", chosenCount, len(choices))
			} else {
				m.statusErr = fmt.Sprintf("Select remaining conflict hunks (%d/%d)", chosenCount, len(choices))
			}
			return nil
		}
		choicesCopy := append([]git.ConflictHunkChoice(nil), choices...)
		m.busy = true
		m.busyAction = "stage conflict"
		return func() tea.Msg {
			err := c.ResolveConflictWithHunkChoices(path, choicesCopy)
			files, staged, readErr := loadConflictState(c)
			if err == nil {
				err = readErr
			}
			return mergeConflictRefreshMsg{repoPath: repo, files: files, staged: staged, err: err}
		}
	}
	m.busy = true
	m.busyAction = "stage conflict"
	return func() tea.Msg {
		err := c.StageFile(path)
		files, staged, readErr := loadConflictState(c)
		if err == nil {
			err = readErr
		}
		return mergeConflictRefreshMsg{repoPath: repo, files: files, staged: staged, err: err}
	}
}

func (m *App) completeMergeCmd() tea.Cmd {
	if m.gitClient == nil {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	m.busy = true
	m.busyAction = "complete merge"
	return func() tea.Msg {
		err := c.CompleteMerge()
		if err != nil {
			files, staged, _ := loadConflictState(c)
			if len(files) > 0 {
				return mergeConflictRefreshMsg{repoPath: repo, files: files, staged: staged, err: err}
			}
		}
		return gitOpDoneMsg{repoPath: repo, action: "Merge", message: "Merge completed", err: err, reload: true}
	}
}

func (m *App) abortMergeCmd() tea.Cmd {
	if m.gitClient == nil {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	m.busy = true
	m.busyAction = "abort merge"
	return func() tea.Msg {
		err := c.AbortMerge()
		return gitOpDoneMsg{repoPath: repo, action: "Abort merge", message: "Merge aborted", err: err, reload: true}
	}
}

func (m *App) openConflictFileCmd() tea.Cmd {
	if m.gitClient == nil || len(m.modal.Conflicts) == 0 {
		return nil
	}
	c := m.gitClient
	repo := c.RepoPath
	f := m.modal.Conflicts[clamp(m.modal.ConflictCursor, 0, len(m.modal.Conflicts)-1)]
	return func() tea.Msg {
		abs, err := c.ConflictFilePath(f.Path)
		if err != nil {
			return gitOpDoneMsg{repoPath: repo, action: "Open conflict file", err: err}
		}
		if err := openLocalFileInEditor(abs); err != nil {
			return gitOpDoneMsg{repoPath: repo, action: "Open conflict file", err: err}
		}
		return gitOpDoneMsg{repoPath: repo, action: "Open conflict file", message: fmt.Sprintf("Opened %s in editor", f.Path), reload: false}
	}
}

func (m *App) openPushModal() {
	m.closeModal()
	m.modal.Kind = ModalPush
	m.modal.Push = pushModalState{
		Mode:   0,
		Cursor: 0,
	}
}

func (m *App) submitPushModal() tea.Cmd {
	if m.gitClient == nil {
		m.closeModal()
		return nil
	}
	p := m.modal.Push
	m.closeModal()
	opts := git.PushOptions{
		TagsOnly: p.Mode == 1,
	}
	if p.Mode == 0 {
		opts.ForceWithLease = p.ForceWithLease
		opts.IncludeTags = p.IncludeTags
	}
	return m.pushWithOptionsCmd(opts)
}

func (m *App) pushWithOptionsCmd(opts git.PushOptions) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	m.busy = true
	m.busyAction = "push"
	m.statusMsg = m.tr.StatusPushing
	return func() tea.Msg {
		out, err := client.PushWithOptions(opts)
		return gitOpDoneMsg{repoPath: repoPath, action: "Push", message: firstLine(out, "Pushed to remote"), err: err, reload: true}
	}
}

func (m *App) pushCmd() tea.Cmd {
	return m.pushWithOptionsCmd(git.PushOptions{})
}

func (m *App) openGitErrorModal(title, errMsg string) {
	m.closeModal()
	m.modal.Kind = ModalGitError
	m.modal.ErrorTitle = strings.TrimSpace(title)
	if m.modal.ErrorTitle == "" {
		if m.lang == "ko" {
			m.modal.ErrorTitle = "Git 작업 실패"
		} else {
			m.modal.ErrorTitle = "Git operation failed"
		}
	}
	m.modal.ErrorBody = strings.TrimSpace(errMsg)
	m.modal.ErrorOffset = 0
	m.modal.ErrorTopY = 0
	m.modal.ErrorViewH = 0
	m.modal.ErrorTotal = 0
	if m.isAIDisabled() {
		m.modal.ErrorFocusBtn = 1
	} else {
		m.modal.ErrorFocusBtn = 0
	}
}

func (m *App) fixGitErrorWithAssistant() tea.Cmd {
	title := strings.TrimSpace(m.modal.ErrorTitle)
	body := strings.TrimSpace(m.modal.ErrorBody)
	m.closeModal()
	if m.isAIDisabled() {
		return nil
	}
	if m.activeView == ViewLocalChanges {
		m.activeView = ViewCommits
		m.sidebar.Mode = sidebarModeGit
		m.sidebar.NavCursor = 0
		m.persistActiveViewState(false)
	}
	clearCmd := m.clearAIHelperChat()
	openCmd := m.openAIHelperPanel()

	var prompt string
	if m.lang == "ko" {
		if body != "" {
			prompt = fmt.Sprintf("다음 Git 오류가 발생했습니다 (%s). 원인을 설명하고 해결 방법을 알려주세요.\n\n```\n%s\n```", title, body)
		} else {
			prompt = fmt.Sprintf("다음 Git 오류가 발생했습니다: %s. 원인을 설명하고 해결 방법을 알려주세요.", title)
		}
	} else {
		if body != "" {
			prompt = fmt.Sprintf("Git operation failed (%s). Please explain the cause and help me resolve it:\n\n```\n%s\n```", title, body)
		} else {
			prompt = fmt.Sprintf("Git operation failed: %s. Please explain the cause and help me resolve it.", title)
		}
	}

	submitCmd := m.submitAIHelperText(prompt)
	var cmds []tea.Cmd
	if clearCmd != nil {
		cmds = append(cmds, clearCmd)
	}
	if openCmd != nil {
		cmds = append(cmds, openCmd)
	}
	if submitCmd != nil {
		cmds = append(cmds, submitCmd)
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *App) deleteBranchCmd(name string, force bool) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.DeleteBranch(name, force)
		return gitOpDoneMsg{repoPath: repoPath, action: "Delete branch", message: "Deleted branch " + name, err: err, reload: true}
	}
}

func (m *App) stashDropCmd(idx int) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.StashDrop(idx)
		return gitOpDoneMsg{repoPath: repoPath, action: "Stash drop", message: fmt.Sprintf("Dropped stash@{%d}", idx), err: err, reload: true}
	}
}

func (m *App) checkoutCmd(ref string) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.Checkout(ref)
		return gitOpDoneMsg{repoPath: repoPath, action: "Checkout", message: "Switched to " + ref, err: err, reload: true}
	}
}

func (m *App) createBranchCmd(name, startPoint string) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.CreateBranch(name, startPoint)
		return gitOpDoneMsg{repoPath: repoPath, action: "Create branch", message: "Created " + name, err: err, reload: true}
	}
}

func (m *App) createTagCmd(name, target, message string, pushRemote bool) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		if err := client.CreateTag(name, target, message); err != nil {
			return gitOpDoneMsg{repoPath: repoPath, action: "Create tag", err: err, reload: false}
		}
		msg := "Created tag " + name
		if pushRemote {
			if _, err := client.PushTag(name); err != nil {
				return gitOpDoneMsg{repoPath: repoPath, action: "Push tag", err: err, reload: true}
			}
			msg = "Created & pushed tag " + name
		}
		return gitOpDoneMsg{repoPath: repoPath, action: "Create tag", message: msg, reload: true}
	}
}

func (m *App) stashSaveCmd(msg string) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.StashSave(msg)
		return gitOpDoneMsg{repoPath: repoPath, action: "Stash", message: "Saved stash", err: err, reload: true}
	}
}

func (m *App) stashPopCmd(idx int) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.StashPop(idx)
		return gitOpDoneMsg{repoPath: repoPath, action: "Stash pop", message: fmt.Sprintf("Applied stash@{%d}", idx), err: err, reload: true}
	}
}

func (m *App) stageFileCmd(path string) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.StageFile(path)
		return gitOpDoneMsg{repoPath: repoPath, action: "Stage", message: "Staged " + path, err: err, reload: true}
	}
}

func (m *App) unstageFileCmd(path string) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.UnstageFile(path)
		return gitOpDoneMsg{repoPath: repoPath, action: "Unstage", message: "Unstaged " + path, err: err, reload: true}
	}
}

func (m *App) stageFolderFilesCmd(paths []string, unstage bool) tea.Cmd {
	client := m.gitClient
	if client == nil || len(paths) == 0 {
		return nil
	}
	repoPath := client.RepoPath
	list := append([]string(nil), paths...)
	return func() tea.Msg {
		var err error
		if unstage {
			err = client.UnstageFiles(list)
		} else {
			err = client.StageFiles(list)
		}
		if err != nil {
			act := "Stage"
			if unstage {
				act = "Unstage"
			}
			return gitOpDoneMsg{repoPath: repoPath, action: act, err: err, reload: true}
		}
		if unstage {
			return gitOpDoneMsg{repoPath: repoPath, action: "Unstage", message: fmt.Sprintf("Unstaged %d files", len(list)), reload: true}
		}
		return gitOpDoneMsg{repoPath: repoPath, action: "Stage", message: fmt.Sprintf("Staged %d files", len(list)), reload: true}
	}
}

func (m *App) stageAllCmd() tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.StageAll()
		return gitOpDoneMsg{repoPath: repoPath, action: "Stage All", message: "Staged all changes", err: err, reload: true}
	}
}

func (m *App) unstageAllCmd() tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.UnstageAll()
		return gitOpDoneMsg{repoPath: repoPath, action: "Unstage All", message: "Unstaged all changes", err: err, reload: true}
	}
}

func (m *App) discardFileCmd(path string, untracked bool) tea.Cmd {
	client := m.gitClient
	if client == nil {
		return nil
	}
	repoPath := client.RepoPath
	return func() tea.Msg {
		err := client.DiscardFile(path, untracked)
		return gitOpDoneMsg{repoPath: repoPath, action: "Discard", message: "Discarded " + path, err: err, reload: true}
	}
}

func (m *App) discardFilesCmd(files []git.FileChange) tea.Cmd {
	client := m.gitClient
	if client == nil || len(files) == 0 {
		return nil
	}
	repoPath := client.RepoPath
	list := append([]git.FileChange(nil), files...)
	return func() tea.Msg {
		for _, f := range list {
			if err := client.DiscardFile(f.Path, f.Untracked); err != nil {
				return gitOpDoneMsg{repoPath: repoPath, action: "Discard", err: err, reload: true}
			}
		}
		return gitOpDoneMsg{repoPath: repoPath, action: "Discard", message: fmt.Sprintf("Discarded %d files", len(list)), reload: true}
	}
}

func (m *App) startDeviceFlowCmd(clientID string) tea.Cmd {
	m.authGen++
	gen := m.authGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		resp, err := github.RequestDeviceCode(ctx, clientID, nil)
		return deviceCodeMsg{gen: gen, resp: resp, err: err}
	}
}

func (m *App) pollAccessTokenCmd(ctx context.Context, clientID, deviceCode string, interval, gen int) tea.Cmd {
	return func() tea.Msg {
		token, err := github.PollAccessToken(ctx, clientID, deviceCode, interval)
		return oauthTokenMsg{gen: gen, token: token, err: err}
	}
}

func (m *App) fetchGHUserCmd(token string, gen int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client := github.NewClient(token)
		user, err := client.GetUser(ctx)
		return ghUserLoadedMsg{gen: gen, user: user, token: token, err: err}
	}
}

func (m *App) listGHReposCmd(query string) tea.Cmd {
	gh := m.ghClient
	if gh == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		repos, err := gh.ListRepos(ctx, query)
		return ghReposLoadedMsg{repos: repos, err: err}
	}
}

func (m *App) cloneRepoCmd(cloneURL, destDir, token string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, err := git.Clone(ctx, cloneURL, destDir, token)
		return repoClonedMsg{destDir: destDir, err: err}
	}
}

// --- View rendering ---

func (m *App) renderMinimalNotice(msg string) string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	line := truncateText(msg, m.width)
	pad := max(0, (m.width-lipgloss.Width(line))/2)
	row := strings.Repeat(" ", pad) + line
	row = truncateText(row, m.width)
	midY := m.height / 2
	lines := make([]string, m.height)
	for i := 0; i < m.height; i++ {
		if i == midY {
			lines[i] = row
		} else {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

func (m *App) View() (out string) {
	defer func() {
		if r := recover(); r != nil {
			m.statusErr = fmt.Sprintf("recovered UI render panic: %v", r)
			out = m.renderMinimalNotice(m.statusErr)
		}
	}()
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < 24 || m.height < 10 {
		return m.renderMinimalNotice("Terminal too small")
	}

	if m.isWelcomeVisible() {
		return m.renderWelcomeScreen()
	}

	sidebarW, mainW, middleH, topH, detailH := m.layout()
	w := m.width
	if w < 24 {
		w = 24
	}
	innerW := max(1, w-2)

	borderSt := surfaceStyle(ColorBorder, ColorBg)
	activeSt := surfaceStyle(ColorBorderActive, ColorBg)

	vFrame := borderSt.Render("│")
	m.toolbar.ShowUpdateBadge = m.shouldShowUpdateBadge()
	toolbarStr := vFrame + m.renderToolbar(innerW) + vFrame

	topBorder := borderSt.Render("╭" + strings.Repeat("─", max(0, innerW)) + "╮")
	x1, x2 := m.toolbar.CenterPillX1, m.toolbar.CenterPillX2
	hasPill := x1 >= 0 && x2 > x1+1 && x2 < innerW
	if hasPill {
		midSpan := x2 - x1 - 1
		rightSpan := max(0, innerW-x2-1)
		topBorder = borderSt.Render("╭" + strings.Repeat("─", x1) + "┬" + strings.Repeat("─", midSpan) + "┬" + strings.Repeat("─", rightSpan) + "╮")
	}

	var chromeHeader []string
	if m.isTabBarVisible() {
		gapRow := vFrame + padSurface("", innerW, ColorBg) + vFrame
		if hasPill {
			midSpan := x2 - x1 - 1
			rightSpan := max(0, innerW-x2-1)
			gapRow = vFrame + padSurface("", x1, ColorBg) + borderSt.Render("╰"+strings.Repeat("─", midSpan)+"╯") + padSurface("", rightSpan, ColorBg) + vFrame
		}
		tabs := m.renderTabBar(innerW, sidebarW, m.sidebarVisible)
		tabRow0 := vFrame + tabs[0] + vFrame
		tabRow1 := vFrame + tabs[1] + vFrame
		tabRow2 := borderSt.Render("├") + tabs[2] + borderSt.Render("┤")
		chromeHeader = []string{topBorder, toolbarStr, gapRow, tabRow0, tabRow1, tabRow2}
	} else {
		m.toolbar.TabHits = m.toolbar.TabHits[:0]
		divRow := m.renderCollapsedToolbarDivider(innerW, sidebarW, m.sidebarVisible, x1, x2, hasPill)
		chromeHeader = []string{topBorder, toolbarStr, borderSt.Render("├") + divRow + borderSt.Render("┤")}
	}

	effMainW := mainW
	hasLeftHorizSplit := m.activeView == ViewLocalChanges || (!m.detailHidden && m.isHorizontalLayout() && (m.activeView == ViewCommits || m.activeView == ViewIssues || m.activeView == ViewPullRequests))
	hasOuterRightHorizSplit := hasLeftHorizSplit

	var rightPane string
	var leftArea string
	switch m.activeView {
	case ViewFiles:
		previewW := m.filesPreviewWidth(effMainW)
		leftArea = m.renderFilePreviewDetailPane(previewW, middleH, max(8, previewW-2), m.focus == FocusMain || m.focus == FocusDetail)
		if previewW < effMainW {
			padBlank := padSurface("", effMainW-previewW, ColorBg)
			rows := strings.Split(leftArea, "\n")
			for i := range rows {
				rows[i] += padBlank
			}
			leftArea = strings.Join(rows, "\n")
		}
	case ViewCommits:
		if m.detailHidden {
			leftArea = m.renderCommitsPane(effMainW, middleH)
		} else if m.isHorizontalLayout() {
			topMainStr := m.renderCommitsPane(effMainW, topH)
			detailStr := m.renderDetailPane(effMainW, detailH)
			hDivSt := borderSt
			if m.resizingDetail {
				hDivSt = activeSt
			}
			hDivider := hDivSt.Render(strings.Repeat("─", max(0, effMainW)))
			leftArea = topMainStr + "\n" + hDivider + "\n" + detailStr
		} else {
			leftW, rightW := m.commitsSplitWidths(mainW)
			leftStr := m.renderCommitsPane(leftW, middleH)
			detailStr := m.renderDetailPane(rightW, middleH)
			vSepSt := borderSt
			if m.resizingCommitsSplit {
				vSepSt = activeSt
			}
			vSep := strings.Repeat(vSepSt.Render("│")+"\n", max(0, middleH))
			vSep = strings.TrimSuffix(vSep, "\n")
			rightPane = lipgloss.JoinHorizontal(lipgloss.Top, leftStr, vSep, detailStr)
		}
	case ViewIssues, ViewPullRequests:
		if m.detailHidden {
			if m.activeView == ViewIssues {
				leftArea = m.renderIssuesPane(effMainW, middleH)
			} else {
				leftArea = m.renderPRsPane(effMainW, middleH)
			}
		} else if m.isHorizontalLayout() {
			var topMainStr, detailStr string
			if m.activeView == ViewIssues {
				topMainStr = m.renderIssuesPane(effMainW, topH)
				detailStr = m.renderIssueDetailPane(effMainW, detailH, max(8, effMainW-2), m.focus == FocusDetail)
			} else {
				topMainStr = m.renderPRsPane(effMainW, topH)
				detailStr = m.renderPRDetailPane(effMainW, detailH, max(8, effMainW-2), m.focus == FocusDetail)
			}
			hDivSt := borderSt
			if m.resizingDetail {
				hDivSt = activeSt
			}
			hDivider := hDivSt.Render(strings.Repeat("─", max(0, effMainW)))
			leftArea = topMainStr + "\n" + hDivider + "\n" + detailStr
		} else {
			leftW, rightW := m.ghSplitWidths(mainW)
			var leftStr, detailStr string
			if m.activeView == ViewIssues {
				leftStr = m.renderIssuesPane(leftW, middleH)
				detailStr = m.renderIssueDetailPane(rightW, middleH, max(8, rightW-2), m.focus == FocusDetail)
			} else {
				leftStr = m.renderPRsPane(leftW, middleH)
				detailStr = m.renderPRDetailPane(rightW, middleH, max(8, rightW-2), m.focus == FocusDetail)
			}
			vSepSt := borderSt
			if m.resizingGHSplit {
				vSepSt = activeSt
			}
			vSep := strings.Repeat(vSepSt.Render("│")+"\n", max(0, middleH))
			vSep = strings.TrimSuffix(vSep, "\n")
			rightPane = lipgloss.JoinHorizontal(lipgloss.Top, leftStr, vSep, detailStr)
		}
	default:
		topMainStr := m.renderLocalChangesPane(effMainW, topH)
		detailStr := m.renderDetailPane(effMainW, detailH)
		hDivSt := borderSt
		if m.resizingDetail {
			hDivSt = activeSt
		}
		leftW, rightW := m.changesSplitWidths(effMainW)
		juncSt := hDivSt
		if m.resizingChangesSplit {
			juncSt = activeSt
		}
		hDivider := hDivSt.Render(strings.Repeat("─", max(0, leftW))) +
			juncSt.Render("┴") +
			hDivSt.Render(strings.Repeat("─", max(0, rightW)))
		leftArea = topMainStr + "\n" + hDivider + "\n" + detailStr
	}

	if rightPane == "" {
		rightPane = leftArea
	}

	var innerMiddle string
	if m.sidebarVisible && sidebarW > 0 {
		sidebarStr := m.renderSidebar(sidebarW, middleH)
		vDivSt := borderSt
		if m.resizingSidebar {
			vDivSt = activeSt
		}
		vLine := vDivSt.Render("│")
		gapLines := make([]string, middleH)
		for i := range gapLines {
			hasRight := hasLeftHorizSplit && i == topH
			segDivY := m.sidebar.SegDivY
			if segDivY < 0 {
				segDivY = 3
			}
			hasLeft := i == segDivY || (m.sidebar.Mode == sidebarModeGit && (i == m.sidebar.NavDivY || i == m.sidebar.SplitDivY))
			st := vDivSt
			if hasRight && m.resizingDetail {
				st = activeSt
			} else if hasLeft && m.resizingSidebarSplit && i == m.sidebar.SplitDivY {
				st = activeSt
			}
			switch {
			case hasLeft && hasRight:
				gapLines[i] = st.Render("┼")
			case hasRight:
				gapLines[i] = st.Render("├")
			case hasLeft:
				gapLines[i] = st.Render("┤")
			default:
				gapLines[i] = vLine
			}
		}
		gapCol := strings.Join(gapLines, "\n")
		innerMiddle = lipgloss.JoinHorizontal(lipgloss.Top, sidebarStr, gapCol, rightPane)
	} else {
		innerMiddle = rightPane
	}

	// Wrap innerMiddle rows with outer │ (and ┤ at row topH where internal horizontal divider meets right frame)
	midRows := strings.Split(innerMiddle, "\n")
	wrappedMid := make([]string, middleH)
	rightJunc := borderSt.Render("┤")
	if m.resizingDetail {
		rightJunc = activeSt.Render("┤")
	}
	leftJunc := borderSt.Render("├")
	leftActiveJunc := activeSt.Render("├")
	emptyInner := padSurface("", innerW, ColorBg)
	for i := 0; i < middleH; i++ {
		rowContent := emptyInner
		if i < len(midRows) {
			rowContent = midRows[i]
		}
		lb := vFrame
		if m.sidebarVisible {
			segDivY := m.sidebar.SegDivY
			if segDivY < 0 {
				segDivY = 3
			}
			if i == segDivY {
				lb = leftJunc
			} else if m.sidebar.Mode == sidebarModeGit {
				if i == m.sidebar.NavDivY {
					lb = leftJunc
				} else if i == m.sidebar.SplitDivY {
					if m.resizingSidebarSplit {
						lb = leftActiveJunc
					} else {
						lb = leftJunc
					}
				}
			}
		}
		rb := vFrame
		if hasOuterRightHorizSplit && i == topH {
			rb = rightJunc
		}
		wrappedMid[i] = lb + rowContent + rb
	}

	// Bottom outer border with clean ┴ junction under sidebar vertical divider
	var bottomBorder string
	if m.sidebarVisible && sidebarW > 0 {
		bJunc := borderSt.Render("┴")
		if m.resizingSidebar {
			bJunc = activeSt.Render("┴")
		}
		bottomBorder = borderSt.Render("╰"+strings.Repeat("─", max(0, sidebarW))) +
			bJunc +
			borderSt.Render(strings.Repeat("─", max(0, mainW))+"╯")
	} else {
		bottomBorder = borderSt.Render("╰" + strings.Repeat("─", max(0, innerW)) + "╯")
	}

	statusBar := m.renderStatusBar(w)
	frameParts := make([]string, 0, len(chromeHeader)+3)
	frameParts = append(frameParts, chromeHeader...)
	frameParts = append(frameParts,
		strings.Join(wrappedMid, "\n"),
		bottomBorder,
		statusBar,
	)
	full := strings.Join(frameParts, "\n")

	if m.isAIDrawerVisible() {
		full = m.renderAIDrawerOverlay(full)
	}
	if m.isStarBannerVisible() {
		full = m.renderStarBannerOverlay(full)
	}
	if m.toastText != "" && m.modal.Kind == ModalNone {
		full = m.renderFloatingToastOverlay(full)
	}
	if m.contextMenu.Open {
		full = m.renderContextMenuOverlay(full)
	}
	if m.modal.Kind != ModalNone {
		full = m.renderModalOverlay(full)
		if !m.contextMenu.Open && m.hoverTooltip.Active {
			full = m.renderHoverTooltipOverlay(full)
		}
		return full
	}
	if !m.contextMenu.Open && m.hoverTooltip.Active {
		full = m.renderHoverTooltipOverlay(full)
	}
	return full
}

type starBannerState struct {
	BoxX1 int
	BoxY1 int
	BoxX2 int
	BoxY2 int
	Hits  []modalHit
}

func (m *App) isStarBannerVisible() bool {
	return m.sessionClicks >= 10 &&
		m.cfg != nil &&
		!m.cfg.StarPromptDismissed &&
		!m.isWelcomeVisible() &&
		m.modal.Kind == ModalNone &&
		!m.contextMenu.Open &&
		m.width >= 44 &&
		m.height >= 14
}

func (m *App) handleStarBannerAction(id string) tea.Cmd {
	switch id {
	case "star:open":
		if m.cfg != nil {
			m.cfg.StarPromptDismissed = true
			_ = config.Save(m.cfg)
		}
		if err := github.OpenBrowser(AppRepoURL); err != nil {
			m.statusErr = err.Error()
		} else {
			m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, AppRepoURL)
		}
	case "star:dismiss":
		if m.cfg != nil {
			m.cfg.StarPromptDismissed = true
			_ = config.Save(m.cfg)
		}
	}
	return nil
}

func (m *App) renderStarBannerOverlay(bgView string) string {
	titleText := "Enjoying SparkleGit?"
	starText := "★ GitHub Star ↗"
	dismissText := "Dismiss"
	if m.tr.Lang == "ko" {
		titleText = "SparkleGit이 마음에 드시나요?"
		starText = "★ 별 누르기 ↗"
		dismissText = "닫기"
	}

	line1 := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorYellow).Bold(true).Render("★ ") +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).Render(titleText)
	starBtn := lipgloss.NewStyle().Background(ColorSelectionBg).Foreground(ColorSelectionFg).Bold(true).Padding(0, 1).Render(starText)
	dismissBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorButtonFg).Padding(0, 1).Render(dismissText)

	starW := lipgloss.Width(starBtn)
	dismissW := lipgloss.Width(dismissBtn)
	btnGroupW := starW + dismissW
	innerW := max(max(lipgloss.Width(line1), btnGroupW), 28)
	gapW := max(0, innerW-btnGroupW)
	line2 := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW)) + starBtn + dismissBtn

	content := padStyledRight(line1, innerW, ColorSidebarBg) + "\n" + padStyledRight(line2, innerW, ColorSidebarBg)
	box := lipgloss.NewStyle().
		Background(ColorSidebarBg).
		Foreground(ColorText).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorYellow).
		BorderBackground(ColorSidebarBg).
		Padding(0, 1).
		Render(content)

	boxW := lipgloss.Width(box)
	boxH := len(strings.Split(box, "\n"))
	bx1 := max(1, m.width-2-boxW)
	by1 := max(1, m.height-2-boxH)
	m.starBanner.BoxX1 = bx1
	m.starBanner.BoxY1 = by1
	m.starBanner.BoxX2 = bx1 + boxW
	m.starBanner.BoxY2 = by1 + boxH
	btnY := by1 + 2
	starX1 := bx1 + 2 + gapW
	m.starBanner.Hits = []modalHit{
		{X1: starX1, X2: starX1 + starW, Y: btnY, ID: "star:open"},
		{X1: starX1 + starW, X2: starX1 + starW + dismissW, Y: btnY, ID: "star:dismiss"},
	}
	out, _, _, _, _ := overlayAt(bgView, box, bx1, by1, m.width, m.height)
	return out
}

func (m *App) setGHLabelFilter(isPR bool, label string) tea.Cmd {
	if isPR {
		m.prLabelFilter = label
		m.prsView.Cursor = 0
		m.prsView.Offset = 0
	} else {
		m.issueLabelFilter = label
		m.issuesView.Cursor = 0
		m.issuesView.Offset = 0
	}
	m.detail.CommitVP.GotoTop()
	m.detail.lastGHVPValid = false
	return m.maybeLoadGHDetailAssetsCmd()
}

func (m *App) toggleGHLabelFilter(isPR bool, label string) tea.Cmd {
	cur := m.issueLabelFilter
	if isPR {
		cur = m.prLabelFilter
	}
	if strings.EqualFold(cur, label) {
		return m.setGHLabelFilter(isPR, "")
	}
	return m.setGHLabelFilter(isPR, label)
}

func (m *App) openGHLabelDropdown(isPR bool, screenX, screenY int) {
	cur := m.issueLabelFilter
	if isPR {
		cur = m.prLabelFilter
	}
	seen := make(map[string]bool)
	var labels []string
	if isPR {
		for _, pr := range m.prs {
			for _, lbl := range pr.Labels {
				if lbl != "" && !seen[lbl] {
					seen[lbl] = true
					labels = append(labels, lbl)
				}
			}
		}
	} else {
		for _, iss := range m.issues {
			for _, lbl := range iss.Labels {
				if lbl != "" && !seen[lbl] {
					seen[lbl] = true
					labels = append(labels, lbl)
				}
			}
		}
	}
	sort.Slice(labels, func(i, j int) bool {
		return strings.ToLower(labels[i]) < strings.ToLower(labels[j])
	})

	allLabel := "All Labels"
	if m.tr.Lang == "ko" {
		allLabel = "전체 라벨"
	} else if m.tr.Lang == "ja" {
		allLabel = "すべてのラベル"
	} else if m.tr.Lang == "zh-CN" {
		allLabel = "全部标签"
	} else if m.tr.Lang == "zh-TW" {
		allLabel = "全部標籤"
	}
	allPrefix := "  "
	if cur == "" {
		allPrefix = "✓ "
	}
	items := []contextMenuItem{
		{Label: allPrefix + allLabel, Action: "gh_set_label", Payload: "", Flag: isPR},
	}
	for _, lbl := range labels {
		pfx := "  "
		if strings.EqualFold(cur, lbl) {
			pfx = "✓ "
		}
		items = append(items, contextMenuItem{
			Label:   pfx + lbl,
			Action:  "gh_set_label",
			Payload: lbl,
			Flag:    isPR,
		})
	}
	m.openContextMenu(screenX, screenY+1, items)
}

func (m *App) hitGHLabelBadge(isPR bool, innerX, relY, screenX, screenY int) (tea.Cmd, bool) {
	hits := m.issuesView.LabelBadgeHits
	if isPR {
		hits = m.prsView.LabelBadgeHits
	}
	for _, h := range hits {
		if relY == h.Y && innerX >= h.X1 && innerX < h.X2 {
			if len(h.Labels) == 1 {
				return m.toggleGHLabelFilter(isPR, h.Labels[0]), true
			}
			items := make([]contextMenuItem, 0, len(h.Labels))
			for _, lbl := range h.Labels {
				items = append(items, contextMenuItem{
					Label:   "\uf02c " + lbl,
					Action:  "gh_toggle_label",
					Payload: lbl,
					Flag:    isPR,
				})
			}
			if len(items) > 0 {
				m.openContextMenu(screenX, screenY+1, items)
				m.contextMenu.BorderColor = ColorBlue
			}
			return nil, true
		}
	}
	return nil, false
}

func (m *App) maybeOpenHoverLabelDropdown(mouseX, mouseY, mainW, rightStartX, topH int) {
	if m.contextMenu.Open || m.isWelcomeVisible() || m.modal.Kind != ModalNone {
		return
	}
	if m.activeView != ViewIssues && m.activeView != ViewPullRequests {
		return
	}
	topY := m.contentTopY()
	if mouseY < topY || mouseY > m.height-3 || mouseX < rightStartX || mouseX >= m.width-1 {
		return
	}
	innerX := mouseX - rightStartX
	relY := mouseY - topY
	effMainW := mainW
	if m.detailHidden {
		if relY < 2 || innerX < 0 || innerX >= effMainW {
			return
		}
	} else if m.isHorizontalLayout() {
		if relY < 2 || relY >= topH || innerX < 0 || innerX >= effMainW {
			return
		}
	} else {
		leftW, _ := m.ghSplitWidths(mainW)
		if relY < 2 || innerX < 0 || innerX >= leftW {
			return
		}
	}
	isPR := m.activeView == ViewPullRequests
	hits := m.issuesView.LabelBadgeHits
	if isPR {
		hits = m.prsView.LabelBadgeHits
	}
	for _, h := range hits {
		if relY == h.Y && innerX >= h.X1 && innerX < h.X2 {
			items := make([]contextMenuItem, 0, len(h.Labels))
			for _, lbl := range h.Labels {
				items = append(items, contextMenuItem{
					Label:   "\uf02c " + lbl,
					Action:  "gh_toggle_label",
					Payload: lbl,
					Flag:    isPR,
				})
			}
			if len(items) > 0 {
				trigX1 := rightStartX + h.X1
				trigX2 := rightStartX + h.X2
				trigY := topY + h.Y
				m.openHoverTagDropdown(trigX1, trigY+1, trigX1, trigX2, trigY, items)
				m.contextMenu.BorderColor = ColorBlue
			}
			return
		}
	}
}

func (m *App) maybeOpenHoverTagDropdown(mouseX, mouseY, mainW, rightStartX, topH int) {
	if m.contextMenu.Open && m.contextMenu.HoverOpened {
		inBox := mouseX >= m.contextMenu.BoxX1 && mouseX < m.contextMenu.BoxX2 &&
			mouseY >= m.contextMenu.BoxY1 && mouseY < m.contextMenu.BoxY2
		inTrigger := mouseY == m.contextMenu.TriggerY &&
			mouseX >= m.contextMenu.TriggerX1 && mouseX < m.contextMenu.TriggerX2
		if inBox {
			if mouseY >= m.contextMenu.ContentY && mouseY < m.contextMenu.ContentY+len(m.contextMenu.Items) {
				m.contextMenu.Cursor = mouseY - m.contextMenu.ContentY
			}
			return
		}
		if inTrigger {
			return
		}
		m.closeContextMenu()
	}
	if m.contextMenu.Open || m.activeView != ViewCommits || m.isWelcomeVisible() || m.modal.Kind != ModalNone {
		return
	}
	topY := m.contentTopY()
	if mouseY < topY || mouseY > m.height-3 || mouseX < rightStartX || mouseX >= m.width-1 {
		return
	}
	innerX := mouseX - rightStartX
	relY := mouseY - topY
	if m.detailHidden {
		if relY < 0 || innerX < 0 || innerX >= mainW {
			return
		}
	} else if m.isHorizontalLayout() {
		if relY < 0 || relY >= topH || innerX < 0 || innerX >= mainW {
			return
		}
	} else {
		leftW, _ := m.commitsSplitWidths(mainW)
		if innerX < 0 || innerX >= leftW {
			return
		}
	}
	for _, h := range m.commitsView.TagOverflowHits {
		if relY == h.Y && innerX >= h.X1 && innerX < h.X2 {
			items := make([]contextMenuItem, 0, len(h.Tags))
			for _, tag := range h.Tags {
				items = append(items, contextMenuItem{
					Label:   "◇ " + tag,
					Action:  "checkout",
					Payload: tag,
				})
			}
			if len(items) > 0 {
				trigX1 := rightStartX + h.X1
				trigX2 := rightStartX + h.X2
				trigY := topY + h.Y
				m.openHoverTagDropdown(trigX1, trigY+1, trigX1, trigX2, trigY, items)
			}
			return
		}
	}
}

func (m *App) tooltipTextForAction(id string) string {
	ko := m.lang == "ko"
	switch id {
	case "toggle_sidebar":
		if ko {
			return "사이드바 토글 [Ctrl+B]"
		}
		return "Toggle Sidebar [Ctrl+B]"
	case "toolbar:home":
		if ko {
			return "시작 화면"
		}
		return "Welcome"
	case "open_sparklegit_gh":
		return "SparkleGit · Lawnect Inc."
	case "detail:toggle_layout":
		if ko {
			return "가로/세로 레이아웃 전환"
		}
		return "Toggle Horizontal/Vertical Layout"
	case "detail:close":
		if ko {
			return "상세 패널 닫기"
		}
		return "Close Detail Panel"
	case "toolbar:show_detail":
		if ko {
			return "상세 패널 열기"
		}
		return "Show Detail Panel"
	case "ai_helper:close":
		return m.tr.BtnClose + " [Esc]"
	case "ai_helper:history":
		if ko {
			return "대화 기록"
		}
		return "Chat History"
	case "ai_helper:provider":
		if ko {
			return "AI 에이전트/모델 변경"
		}
		return "Change AI agent/model"
	case "ai_helper:clear_input", "files:search_clear":
		if ko {
			return "비우기"
		}
		return "Clear"
	case "files:search_opts":
		if ko {
			return "검색 옵션"
		}
		return "Search options"
	case "qp:close":
		if ko {
			return "닫기 [Esc]"
		}
		return "Close [Esc]"
	case "qp:toggle_wrap":
		if ko {
			return "자동 줄바꿈 [w]"
		}
		return "Word Wrap [w]"
	case "ai_helper:stop":
		if ko {
			return "응답 정지"
		}
		return "Stop"
	case "ai_helper:send":
		return m.aiHelperText("send") + " [Enter]"
	case "ai_helper:toggle_auto":
		if ko {
			return "자동 실행 전환 (켜면 AI가 직접 실행, 끄면 인라인 카드로 승인)"
		}
		return "Toggle auto-run (ON: AI runs directly, OFF: approve via inline card)"
	case "open_gh":
		if ko {
			return "GitHub에서 열기 [o]"
		}
		return "Open on GitHub [o]"
	case "repo:visibility":
		return m.repoVisibilityTooltip(m.currentRepoVisibility())
	case "repo:reveal_finder":
		repoPath := m.activeRepoPath()
		if repoPath == "" {
			return ""
		}
		label := "Double-click to open folder"
		if runtime.GOOS == "darwin" {
			if ko {
				label = "더블클릭하여 Finder에서 열기"
			} else {
				label = "Double-click to open in Finder"
			}
		} else if ko {
			label = "더블클릭하여 폴더 열기"
		}
		return label + " · " + shortenHome(repoPath)
	case "ai_helper":
		if m.width < 90 {
			return m.tr.AssistantTitle + " [A]"
		}
		return ""
	case "tab:add":
		if ko {
			return "+ 새 탭 열기 [Ctrl+K]"
		}
		return "+ Open New Tab [Ctrl+K]"
	case "sb:fetch":
		return m.tr.BtnFetch + " [f]"
	case "sb:pull":
		return m.tr.BtnPull + " [p]"
	case "sb:push":
		return m.tr.BtnPush + " [U]"
	case "toptab:0", "sb:top:0":
		return m.tr.SecBranches
	case "toptab:1", "sb:top:1":
		return m.tr.SecRemotes
	case "branch:add", "sb:top:add":
		if ko {
			return "+ 새 브랜치 [b]"
		}
		return "+ New Branch [b]"
	case "bottab:0", "sb:bot:0":
		return m.tr.SecTags
	case "bottab:1", "sb:bot:1":
		return m.tr.SecStashes
	case "bottab:2", "sb:bot:2":
		return m.tr.SecSubmodules
	case "tag:add", "sb:bot:add":
		if ko {
			return "+ 새 태그 만들기"
		}
		return "+ New Tag"
	case "issue:new", "pr:new":
		if ko {
			return "+ 새로 만들기 [n]"
		}
		return "+ New [n]"
	case "issue:refresh", "pr:refresh":
		if ko {
			return "새로고침 [r]"
		}
		return "Refresh [r]"
	case "gh:change_state":
		if ko {
			return "상태 변경"
		}
		return "Change state"
	case "gh:title_tooltip":
		return m.detail.GHFullTitle
	case "gh:open_item":
		if ko {
			return "GitHub에서 열기 [o]"
		}
		return "Open on GitHub [o]"
	default:
		if strings.HasPrefix(id, "tab_close:") {
			if ko {
				return "탭 닫기"
			}
			return "Close Tab"
		}
		return ""
	}
}

func (m *App) repoVisibilityTooltip(vis repoVisibility) string {
	switch m.tr.Lang {
	case "ko":
		switch vis {
		case visLocal:
			return "로컬 저장소"
		case visPrivate:
			return "비공개 저장소"
		case visPublic:
			return "공개 저장소"
		default:
			return "원격 저장소"
		}
	case "ja":
		switch vis {
		case visLocal:
			return "ローカルリポジトリ"
		case visPrivate:
			return "プライベートリポジトリ"
		case visPublic:
			return "パブリックリポジトリ"
		default:
			return "リモートリポジトリ"
		}
	case "zh-CN":
		switch vis {
		case visLocal:
			return "本地仓库"
		case visPrivate:
			return "私有仓库"
		case visPublic:
			return "公开仓库"
		default:
			return "远程仓库"
		}
	case "zh-TW":
		switch vis {
		case visLocal:
			return "本地倉庫"
		case visPrivate:
			return "私人倉庫"
		case visPublic:
			return "公開倉庫"
		default:
			return "遠端倉庫"
		}
	}
	switch vis {
	case visLocal:
		return "Local repository"
	case visPrivate:
		return "Private repository"
	case visPublic:
		return "Public repository"
	default:
		return "Remote repository"
	}
}

func (m *App) cancelHoverDwell() {
	m.hoverSeq++
	m.hoverDwellRow = -1
	m.hoverDwellKey = ""
	m.hoverDwellReady = false
	m.hoverDwellText = ""
}

func (m *App) dwellRowAtScreenPos(mouseX, mouseY, mainW, rightStartX, topH int) (string, int, string) {
	if m.isWelcomeVisible() || m.modal.Kind != ModalNone || m.contextMenu.Open {
		return "", -1, ""
	}
	if m.isAIDrawerVisible() && mouseX >= m.aiChat.BoxX1 && mouseX < m.aiChat.BoxX2 && mouseY >= m.aiChat.BoxY1 && mouseY < m.aiChat.BoxY2 {
		return "", -1, ""
	}
	switch m.activeView {
	case ViewCommits:
		if cIdx := m.commitIdxAtScreenPos(mouseX, mouseY, mainW, rightStartX, topH); cIdx >= 0 && cIdx < len(m.commits) {
			return fmt.Sprintf("c:%d", cIdx), cIdx, m.commits[cIdx].Subject
		}
	case ViewIssues, ViewPullRequests:
		topY := m.contentTopY()
		if mouseY < topY || mouseY > m.height-3 || mouseX < rightStartX || mouseX >= m.width-1 {
			return "", -1, ""
		}
		innerX := mouseX - rightStartX
		relY := mouseY - topY
		if m.detailHidden {
			if relY < 2 || innerX < 0 || innerX >= mainW-2 {
				return "", -1, ""
			}
		} else if m.isHorizontalLayout() {
			if relY < 2 || relY >= topH || innerX < 0 || innerX >= mainW-2 {
				return "", -1, ""
			}
		} else {
			leftW, _ := m.ghSplitWidths(mainW)
			if relY < 2 || innerX < 0 || innerX >= leftW-2 {
				return "", -1, ""
			}
		}
		row := relY - 2
		if m.activeView == ViewIssues {
			items := m.filteredIssues()
			idx := m.issuesView.Offset + row
			if idx >= 0 && idx < len(items) {
				return fmt.Sprintf("i:%d", items[idx].Number), idx, items[idx].Title
			}
		} else {
			items := m.filteredPRs()
			idx := m.prsView.Offset + row
			if idx >= 0 && idx < len(items) {
				return fmt.Sprintf("p:%d", items[idx].Number), idx, items[idx].Title
			}
		}
	}
	return "", -1, ""
}

func (m *App) commitIdxAtScreenPos(mouseX, mouseY, mainW, rightStartX, topH int) int {
	if m.activeView != ViewCommits || m.isWelcomeVisible() || m.modal.Kind != ModalNone || m.contextMenu.Open {
		return -1
	}
	topY := m.contentTopY()
	if mouseY < topY || mouseY > m.height-3 || mouseX < rightStartX || mouseX >= m.width-1 {
		return -1
	}
	innerX := mouseX - rightStartX
	relY := mouseY - topY
	effMainW := mainW
	if m.detailHidden {
		if relY < 0 || innerX < 0 || innerX >= effMainW-2 {
			return -1
		}
	} else if m.isHorizontalLayout() {
		if relY < 0 || relY >= topH || innerX < 0 || innerX >= effMainW-2 {
			return -1
		}
	} else {
		leftW, _ := m.commitsSplitWidths(mainW)
		if innerX < 0 || innerX >= leftW-2 {
			return -1
		}
	}
	m.rebuildCommitVisualRows()
	vIdx := m.commitsView.Offset + relY
	if vIdx < 0 || vIdx >= len(m.commitsView.VisualRows) {
		return -1
	}
	vr := m.commitsView.VisualRows[vIdx]
	if vr.IsConnector {
		return -1
	}
	if vr.CommitIdx < 0 || vr.CommitIdx >= len(m.commits) {
		return -1
	}
	return vr.CommitIdx
}

func (m *App) tooltipForPos(mouseX, mouseY int) tooltipState {
	sidebarW, mainW, _, topH, _ := m.layout()
	rightStartX := 1
	if m.sidebarVisible {
		rightStartX = 1 + sidebarW + 1
	}
	if tip := m.computeImmediateHoverTooltip(mouseX, mouseY, sidebarW, mainW, rightStartX, topH); tip.Active {
		return tip
	}
	if m.hoverDwellReady && m.hoverDwellText != "" {
		if rk, _, _ := m.dwellRowAtScreenPos(mouseX, mouseY, mainW, rightStartX, topH); rk != "" && rk == m.hoverDwellKey {
			return tooltipState{
				Active: true,
				X:      mouseX,
				Y:      mouseY + 1,
				Text:   m.hoverDwellText,
			}
		}
	}
	return tooltipState{}
}

func (m *App) computeImmediateHoverTooltip(mouseX, mouseY, sidebarW, mainW, rightStartX, topH int) tooltipState {
	if m.modal.Kind != ModalNone || m.contextMenu.Open {
		return tooltipState{}
	}
	if m.isWelcomeVisible() {
		return m.welcomeFooterTooltipAt(mouseX, mouseY)
	}
	makeTip := func(txt string) tooltipState {
		if txt == "" {
			return tooltipState{}
		}
		return tooltipState{Active: true, X: mouseX, Y: mouseY + 1, Text: txt}
	}

	if mouseY == 1 {
		if id := m.toolbar.hitToolbar(mouseX - 1); id != "" {
			return makeTip(m.tooltipTextForAction(id))
		}
		return tooltipState{}
	}
	if mouseY == m.height-1 && m.toolbar.StatusBrandX1 >= 0 &&
		mouseX >= m.toolbar.StatusBrandX1 && mouseX < m.toolbar.StatusBrandX2 {
		return tooltipState{
			Active: true,
			X:      mouseX,
			Y:      max(0, mouseY-1),
			Text:   m.tooltipTextForAction("open_sparklegit_gh"),
		}
	}
	if m.updateCompleted && m.restartChipX1 >= 0 && mouseY == m.restartChipY &&
		mouseX >= m.restartChipX1 && mouseX < m.restartChipX2 {
		return tooltipState{
			Active: true,
			X:      mouseX,
			Y:      max(0, mouseY-1),
			Text:   m.tr.TooltipRestart,
		}
	}
	if m.isTabBarVisible() && (mouseY == 3 || mouseY == 4) {
		if id := m.toolbar.hitTab(mouseX - 1); id == "tab:add" || strings.HasPrefix(id, "tab_close:") {
			return makeTip(m.tooltipTextForAction(id))
		}
		return tooltipState{}
	}
	topY := m.contentTopY()
	if mouseY < topY || mouseY > m.height-3 || mouseX < 1 || mouseX >= m.width-1 {
		return tooltipState{}
	}
	if m.isAIDrawerVisible() && mouseX >= m.aiChat.BoxX1 && mouseX < m.aiChat.BoxX2 && mouseY >= m.aiChat.BoxY1 && mouseY < m.aiChat.BoxY2 {
		pRelX := mouseX - m.aiChat.ScreenX
		pRelY := mouseY - m.aiChat.ScreenY
		if pRelY >= m.aiChat.VPTopY && pRelY < m.aiChat.VPTopY+m.aiChat.VPHeight && pRelX < m.aiChat.SBRelX {
			contentLine := m.aiChat.VP.YOffset + (pRelY - m.aiChat.VPTopY)
			for _, nh := range m.aiChat.VPNavHits {
				if contentLine == nh.Line && pRelX >= nh.X1 && pRelX < nh.X2 {
					if nh.Kind == "commit" {
						if m.lang == "ko" {
							return makeTip("클릭: 커밋 이동 · 더블클릭: 미리보기")
						}
						return makeTip("Click: Jump to commit · Double-click: Preview")
					}
					if nh.Kind == "file" {
						if m.lang == "ko" {
							return makeTip("클릭: 파일 열기 (" + nh.RelPath + ")")
						}
						return makeTip("Click: Open file (" + nh.RelPath + ")")
					}
					if m.lang == "ko" {
						return makeTip("클릭: 이동 · 더블클릭: 미리보기")
					}
					return makeTip("Click: Jump · Double-click: Preview")
				}
			}
		}
		for _, h := range m.aiChat.PaneRelHits {
			if pRelY == h.Y && pRelX >= h.X1 && pRelX < h.X2 {
				return makeTip(m.tooltipTextForAction(h.ID))
			}
		}
		return tooltipState{}
	}
	if m.sidebarVisible && mouseX < 1+sidebarW {
		row := mouseY - topY
		sbX := mouseX - 1
		syncTop := m.sidebar.SyncTopY
		syncBot := m.sidebar.SyncBotY
		if syncTop < 0 {
			syncTop, syncBot = 0, 2
		}
		switch {
		case row >= syncTop && row <= syncBot:
			if m.sidebar.SyncIconOnly {
				return makeTip(m.tooltipTextForAction(m.sidebar.hitSync(sbX)))
			}
		case m.sidebar.Mode == sidebarModeFiles && m.filesView.SearchBoxY1 >= 0 && row == m.filesView.SearchBoxY1+1:
			if m.filesView.SearchClearHit.ID == "files:search_clear" && sbX >= m.filesView.SearchClearHit.X1 && sbX < m.filesView.SearchClearHit.X2 {
				return makeTip(m.tooltipTextForAction("files:search_clear"))
			}
		case m.sidebar.Mode == sidebarModeFiles && m.filesView.SearchModeRowY >= 0 && row == m.filesView.SearchModeRowY:
			if m.filesView.SearchOptsHit.ID == "files:search_opts" && sbX >= m.filesView.SearchOptsHit.X1 && sbX < m.filesView.SearchOptsHit.X2 {
				return makeTip(m.tooltipTextForAction("files:search_opts"))
			}
		case m.sidebar.Mode == sidebarModeGit && row == m.sidebar.TopTabY:
			if id := m.sidebar.hitTopTab(sbX); id != "" && (id == "branch:add" || m.sidebar.TopTabsIconOnly) {
				return makeTip(m.tooltipTextForAction(id))
			}
		case m.sidebar.Mode == sidebarModeGit && row == m.sidebar.BotTabY:
			if id := m.sidebar.hitBotTab(sbX); id != "" && (id == "tag:add" || m.sidebar.BotTabsIconOnly) {
				return makeTip(m.tooltipTextForAction(id))
			}
		default:
			if m.sidebar.Mode == sidebarModeGit && m.sidebar.RefsBotTab == 0 {
				for _, h := range m.sidebar.TagCIHits {
					if row == h.Y && sbX >= h.X1 && sbX < h.X2 {
						if cs, ok := m.commitChecks[h.Hash]; ok && cs != nil && cs.State != "" && cs.State != "none" {
							return makeTip(m.formatCITooltip(cs))
						}
					}
				}
			}
		}
		return tooltipState{}
	}
	if mouseX < rightStartX {
		return tooltipState{}
	}

	innerX := mouseX - rightStartX
	relY := mouseY - topY
	effMainW := mainW

	switch m.activeView {
	case ViewCommits:
		inDetail := false
		detailInnerX, detailInnerY := -1, -1
		if m.detailHidden {
			if relY < 0 || innerX < 0 || innerX >= effMainW {
				return tooltipState{}
			}
		} else if m.isHorizontalLayout() {
			if relY > topH && innerX >= 0 && innerX < effMainW {
				inDetail = true
				detailInnerX = innerX
				detailInnerY = relY - (topH + 1)
			} else if relY < 0 || relY >= topH || innerX < 0 || innerX >= effMainW {
				return tooltipState{}
			}
		} else {
			leftW, _ := m.commitsSplitWidths(mainW)
			if innerX > leftW && innerX < mainW {
				inDetail = true
				detailInnerX = innerX - (leftW + 1)
				detailInnerY = relY
			} else if innerX < 0 || innerX >= leftW {
				return tooltipState{}
			}
		}
		if inDetail {
			if detailInnerY == 0 {
				if id := m.detail.hitTab(detailInnerX); id != "" {
					return makeTip(m.tooltipTextForAction(id))
				}
				return tooltipState{}
			}
			if m.detail.ActiveTab == DetailTabCI && detailInnerY >= 2 {
				bodyRelY := detailInnerY - 2
				if bodyRelY >= 0 && bodyRelY < len(m.detail.CIRowHits) {
					rh := m.detail.CIRowHits[bodyRelY]
					if rh.OpenX1 >= 0 && detailInnerX >= rh.OpenX1 && detailInnerX < rh.OpenX2 && rh.URL != "" {
						if m.lang == "ko" {
							return makeTip("GitHub에서 열기")
						}
						return makeTip("Open on GitHub")
					}
				}
			}
			return tooltipState{}
		}
		for _, h := range m.commitsView.CIHits {
			if relY == h.Y && innerX >= h.X1 && innerX < h.X2 {
				if cs, ok := m.commitChecks[h.Hash]; ok && cs != nil && cs.State != "" && cs.State != "none" {
					return makeTip(m.formatCITooltip(cs))
				}
			}
		}
		m.rebuildCommitVisualRows()
		vIdx := m.commitsView.Offset + relY
		if vIdx >= 0 && vIdx < len(m.commitsView.VisualRows) {
			vr := m.commitsView.VisualRows[vIdx]
			if !vr.IsConnector && !vr.IsTagRow && vr.CommitIdx >= 0 && vr.CommitIdx < len(m.commits) {
				cm := m.commits[vr.CommitIdx]
				if m.commitsView.AuthorX2 > m.commitsView.AuthorX1 && innerX >= m.commitsView.AuthorX1 && innerX < m.commitsView.AuthorX2 {
					if cm.Author != "" {
						if cm.Email != "" {
							return makeTip(cm.Author + " <" + cm.Email + ">")
						}
						return makeTip(cm.Author)
					}
				}
				if m.commitsView.DateX2 > m.commitsView.DateX1 && innerX >= m.commitsView.DateX1 && innerX < m.commitsView.DateX2 && !cm.Date.IsZero() {
					return makeTip(cm.Date.Local().Format("2006-01-02 15:04:05"))
				}
			}
		}
	case ViewIssues, ViewPullRequests:
		headerTipFor := func(hits []hitRegion, x int) tooltipState {
			for _, h := range hits {
				if x >= h.X1 && x < h.X2 {
					if (h.ID == "issue:new" || h.ID == "pr:new") && h.X2-h.X1 > 4 {
						return tooltipState{}
					}
					return makeTip(m.tooltipTextForAction(h.ID))
				}
			}
			return tooltipState{}
		}
		listMetaTipFor := func(rowY int) tooltipState {
			if m.activeView == ViewIssues {
				for _, nh := range m.issuesView.NumberHits {
					if rowY == nh.Y && innerX >= nh.X1 && innerX < nh.X2 {
						return makeTip(m.copyGHNumberWithStateTooltip(strconv.Itoa(nh.Number), nh.State))
					}
				}
				items := m.filteredIssues()
				idx := m.issuesView.Offset + (rowY - 2)
				if idx >= 0 && idx < len(items) {
					iss := items[idx]
					if m.issuesView.AuthorX2 > m.issuesView.AuthorX1 && innerX >= m.issuesView.AuthorX1 && innerX < m.issuesView.AuthorX2 && iss.Author != "" {
						return makeTip("@" + iss.Author)
					}
					if m.issuesView.DateX2 > m.issuesView.DateX1 && innerX >= m.issuesView.DateX1 && innerX < m.issuesView.DateX2 && !iss.UpdatedAt.IsZero() {
						return makeTip(iss.UpdatedAt.Local().Format("2006-01-02 15:04:05"))
					}
				}
			} else {
				for _, nh := range m.prsView.NumberHits {
					if rowY == nh.Y && innerX >= nh.X1 && innerX < nh.X2 {
						return makeTip(m.copyGHNumberWithStateTooltip(strconv.Itoa(nh.Number), nh.State))
					}
				}
				items := m.filteredPRs()
				idx := m.prsView.Offset + (rowY - 2)
				if idx >= 0 && idx < len(items) {
					pr := items[idx]
					if m.prsView.AuthorX2 > m.prsView.AuthorX1 && innerX >= m.prsView.AuthorX1 && innerX < m.prsView.AuthorX2 && pr.Author != "" {
						return makeTip("@" + pr.Author)
					}
					if m.prsView.DateX2 > m.prsView.DateX1 && innerX >= m.prsView.DateX1 && innerX < m.prsView.DateX2 && !pr.UpdatedAt.IsZero() {
						return makeTip(pr.UpdatedAt.Local().Format("2006-01-02 15:04:05"))
					}
				}
			}
			return tooltipState{}
		}
		detailInnerX, detailInnerY, detailPaneW := -1, -1, 0
		if m.detailHidden {
			if relY == 0 {
				hits := m.issuesView.HeaderHits
				if m.activeView == ViewPullRequests {
					hits = m.prsView.HeaderHits
				}
				return headerTipFor(hits, innerX)
			}
			if relY >= 2 {
				if tip := listMetaTipFor(relY); tip.Active {
					return tip
				}
			}
		} else if m.isHorizontalLayout() {
			if relY == 0 {
				hits := m.issuesView.HeaderHits
				if m.activeView == ViewPullRequests {
					hits = m.prsView.HeaderHits
				}
				return headerTipFor(hits, innerX)
			}
			if relY >= 2 && relY < topH {
				if tip := listMetaTipFor(relY); tip.Active {
					return tip
				}
			}
			if relY == topH+1 {
				id := hitFromRegions(m.detail.GHHeaderHits, innerX)
				if strings.HasPrefix(id, "gh:copy_number:") {
					return makeTip(m.copyGHNumberTooltip(strings.TrimPrefix(id, "gh:copy_number:")))
				}
				return makeTip(m.tooltipTextForAction(id))
			}
			if relY >= topH+3 {
				detailInnerX = innerX
				detailInnerY = relY - (topH + 1)
				detailPaneW = effMainW
			}
		} else {
			leftW, rightW := m.ghSplitWidths(mainW)
			if relY == 0 {
				if innerX < leftW {
					hits := m.issuesView.HeaderHits
					if m.activeView == ViewPullRequests {
						hits = m.prsView.HeaderHits
					}
					return headerTipFor(hits, innerX)
				}
				if innerX > leftW {
					id := hitFromRegions(m.detail.GHHeaderHits, innerX-(leftW+1))
					if strings.HasPrefix(id, "gh:copy_number:") {
						return makeTip(m.copyGHNumberTooltip(strings.TrimPrefix(id, "gh:copy_number:")))
					}
					return makeTip(m.tooltipTextForAction(id))
				}
			} else if innerX < leftW && relY >= 2 {
				if tip := listMetaTipFor(relY); tip.Active {
					return tip
				}
			} else if innerX > leftW {
				detailInnerX = innerX - (leftW + 1)
				detailInnerY = relY
				detailPaneW = rightW
			}
		}
		if detailInnerY >= 2 && detailInnerX >= 0 && detailInnerX < detailPaneW-2 {
			lineIdx := m.detail.CommitVP.YOffset + (detailInnerY - 2)
			if h := m.detail.GHStateBadgeHit; h != nil && lineIdx == h.Line && detailInnerX >= h.X1 && detailInnerX < h.X2 {
				return makeTip(m.tooltipTextForAction("gh:change_state"))
			}
			if h := m.detail.GHOpenURLHit; h != nil && lineIdx == h.Line && detailInnerX >= h.X1 && detailInnerX < h.X2 {
				if m.lang == "ko" {
					return makeTip("브라우저에서 열기")
				}
				return makeTip("Open in browser")
			}
			if h := m.detail.GHCopyURLHit; h != nil && lineIdx == h.Line && detailInnerX >= h.X1 && detailInnerX < h.X2 {
				if m.lang == "ko" {
					return makeTip("URL 복사")
				}
				return makeTip("Copy URL")
			}
			for _, ch := range m.detail.GHCommitHits {
				if lineIdx == ch.Line && detailInnerX >= ch.X1 && detailInnerX < ch.X2 {
					if m.lang == "ko" {
						return makeTip("커밋으로 이동: " + ch.ShortHash)
					}
					return makeTip("Jump to commit: " + ch.ShortHash)
				}
			}
			for _, h := range m.detail.DetailLineHits[lineIdx] {
				if detailInnerX >= h.X1 && detailInnerX < h.X2 && h.IsImage {
					if m.lang == "ko" {
						return makeTip("더블클릭하여 이미지 보기")
					}
					return makeTip("Double-click to view image")
				}
			}
			if m.detail.DetailImageLines[lineIdx] != "" {
				if m.lang == "ko" {
					return makeTip("더블클릭하여 이미지 보기")
				}
				return makeTip("Double-click to view image")
			}
		}
	case ViewLocalChanges:
		if relY > topH {
			formY := relY - (topH + 1) - 2
			ko := m.lang == "ko"
			switch {
			case formY == m.changesView.CommitBtnY && innerX >= m.changesView.CommitBtnX && innerX < m.changesView.CommitBtnX+m.changesView.CommitBtnW:
				if ko {
					return makeTip("커밋 [Ctrl+S]")
				}
				return makeTip("Commit [Ctrl+S]")
			case formY == m.changesView.AIBtnY && innerX >= m.changesView.AIBtnX && innerX < m.changesView.AIBtnX+m.changesView.AIBtnW:
				if ko {
					return makeTip("자동작성 [Alt+G]")
				}
				return makeTip("AI Generate [Alt+G]")
			case formY == m.changesView.ClearBtnY && innerX >= m.changesView.ClearBtnX && innerX < m.changesView.ClearBtnX+m.changesView.ClearBtnW:
				return makeTip(m.clearBtnLabel())
			case formY == m.changesView.AmendBtnY && innerX >= m.changesView.AmendBtnX && innerX < m.changesView.AmendBtnX+m.changesView.AmendBtnW:
				return makeTip(m.amendLabel() + " [Alt+A]")
			case formY == m.changesView.StashBtnY && innerX >= m.changesView.StashBtnX && innerX < m.changesView.StashBtnX+m.changesView.StashBtnW:
				return makeTip("Stash [S]")
			}
		}
	}
	return tooltipState{}
}

func (m *App) formatCITooltip(cs *github.CheckSummary) string {
	if cs == nil {
		return ""
	}
	var failedNames []string
	for _, cr := range cs.Checks {
		c := strings.ToLower(cr.Conclusion)
		if c == "failure" || c == "error" || c == "timed_out" || c == "cancelled" {
			if cr.Name != "" {
				failedNames = append(failedNames, cr.Name)
			}
		}
	}
	failedSummary := ""
	if len(failedNames) > 0 {
		shown := failedNames
		more := 0
		if len(shown) > 3 {
			more = len(shown) - 3
			shown = shown[:3]
		}
		failedSummary = ": " + strings.Join(shown, ", ")
		if more > 0 {
			failedSummary += fmt.Sprintf(" +%d", more)
		}
	}

	ko := m.lang == "ko"
	switch strings.ToLower(cs.State) {
	case "success":
		if ko {
			return fmt.Sprintf("✓ CI 통과 (%d/%d)", cs.Success, cs.Total)
		}
		return fmt.Sprintf("✓ CI passed (%d/%d)", cs.Success, cs.Total)
	case "failure", "error":
		if ko {
			return fmt.Sprintf("✗ CI 실패 (%d/%d)%s", cs.Failure, cs.Total, failedSummary)
		}
		return fmt.Sprintf("✗ CI failed (%d/%d)%s", cs.Failure, cs.Total, failedSummary)
	case "pending", "in_progress", "queued":
		if ko {
			if cs.Total > 0 {
				return fmt.Sprintf("● CI 진행 중 (%d/%d)", cs.Pending, cs.Total)
			}
			return "● CI 진행 중"
		}
		if cs.Total > 0 {
			return fmt.Sprintf("● CI pending (%d/%d)", cs.Pending, cs.Total)
		}
		return "● CI pending"
	default:
		return fmt.Sprintf("CI (%d/%d)", cs.Success, cs.Total)
	}
}

func (m *App) renderHoverTooltipOverlay(bgView string) string {
	if !m.hoverTooltip.Active || m.hoverTooltip.Text == "" {
		return bgView
	}
	maxTxtW := min(72, max(12, m.width-6))
	wrapped := wrapPlainLines(m.hoverTooltip.Text, maxTxtW)
	txtW := 0
	for _, wl := range wrapped {
		if w := lipgloss.Width(wl); w > txtW {
			txtW = w
		}
	}
	styled := make([]string, len(wrapped))
	for i, wl := range wrapped {
		styled[i] = padStyledRight(lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Render(wl), txtW, ColorSidebarBg)
	}
	box := lipgloss.NewStyle().
		Background(ColorSidebarBg).
		Foreground(ColorTextBright).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorderActive).
		BorderBackground(ColorSidebarBg).
		Padding(0, 1).
		Render(strings.Join(styled, "\n"))
	boxW := lipgloss.Width(box)
	boxH := lipgloss.Height(box)
	x := clamp(m.hoverTooltip.X, 1, max(1, m.width-boxW-1))
	y := m.hoverTooltip.Y
	if y+boxH > m.height-1 {
		y = max(0, m.hoverTooltip.Y-1-boxH)
	}
	out, _, _, _, _ := overlayAt(bgView, box, x, y, m.width, m.height)
	return out
}

func (m *App) renderFooterMeta() string {
	var parts []string
	if m.repoInfo != nil && m.repoInfo.CurrentBranch != "" {
		parts = append(parts, "⎇ "+m.repoInfo.CurrentBranch)
	}
	if m.gitClient != nil {
		parts = append(parts, fmt.Sprintf(m.tr.FooterCommits, len(m.commits)))
	}
	if m.theme.DisplayName != "" {
		parts = append(parts, m.theme.DisplayName)
	}
	if m.cfg != nil && m.cfg.GitHub.Username != "" {
		parts = append(parts, "@"+m.cfg.GitHub.Username)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ") + " "
}

func (m *App) showToast(text string) tea.Cmd {
	clean := strings.Join(strings.Fields(text), " ")
	if clean == "" {
		return nil
	}
	m.toastGen++
	gen := m.toastGen
	m.toastText = clean
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return toastClearMsg{gen: gen}
	})
}

func (m *App) renderFloatingToastOverlay(bgView string) string {
	if m.toastText == "" || m.width < 12 || m.height < 6 {
		return bgView
	}
	maxTextW := max(8, min(52, m.width-10))
	msg := truncateText(m.toastText, maxTextW)
	toastBg := ColorDiffAddBg
	if TransparentMode {
		toastBg = ColorBg
	}
	content := lipgloss.NewStyle().Background(toastBg).Foreground(ColorGreen).Bold(true).Render("✓ ") +
		lipgloss.NewStyle().Background(toastBg).Foreground(ColorTextBright).Bold(true).Render(msg)
	boxSt := lipgloss.NewStyle().
		Foreground(ColorTextBright).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorGreen).
		Padding(0, 1)
	if !TransparentMode {
		boxSt = boxSt.Background(toastBg).BorderBackground(toastBg)
	}
	box := boxSt.Render(content)
	boxW := lipgloss.Width(box)
	boxH := lipgloss.Height(box)
	x := max(1, (m.width-boxW)/2)
	y := max(1, m.height-1-boxH)
	out, _, _, _, _ := overlayAt(bgView, box, x, y, m.width, m.height)
	return out
}

func (m *App) renderRestartChip() string {
	if !m.updateCompleted {
		return ""
	}
	return renderToolbarPill("↻", m.tr.BtnRestart, ColorSelectionFg, true)
}

func (m *App) restartChipReserveWidth(width int) int {
	if !m.updateCompleted {
		return 0
	}
	cw := lipgloss.Width(m.renderRestartChip())
	if cw <= 0 || width < cw+8 {
		return 0
	}
	return cw + 2
}

func (m *App) renderStatusBar(width int) string {
	baseMeta := m.renderFooterMeta()
	if baseMeta == "" {
		return m.formatStatusBar(width, " ● ", "© 2026 Lawnect Inc. ")
	}
	withBrand := strings.TrimRight(baseMeta, " ") + " · © 2026 Lawnect Inc. "
	reserveRight := m.restartChipReserveWidth(width)
	left := m.renderStatusBarLeftReserved(width, " ● ", reserveRight)
	if lipgloss.Width(left)+2+lipgloss.Width(withBrand)+reserveRight <= width {
		return m.formatStatusBar(width, " ● ", withBrand)
	}
	return m.formatStatusBar(width, " ● ", baseMeta)
}

func (m *App) renderStatusBarLeft(width int, okPrefix string) string {
	return m.renderStatusBarLeftReserved(width, okPrefix, 0)
}

func (m *App) renderStatusBarLeftReserved(width int, okPrefix string, reserveRight int) string {
	m.toolbar.StatusBrandX1 = -1
	m.toolbar.StatusBrandX2 = -1
	maxLeft := max(1, width-2-max(0, reserveRight))

	brandPrefix := ""
	brandW := 0
	if width >= 48 {
		candidate := surfaceStyle(ColorText, ColorBg).Render(" ") +
			surfaceStyle(ColorBlue, ColorBg).Bold(true).Render("✦") +
			surfaceStyle(ColorTextBright, ColorBg).Bold(true).Render(" SparkleGit") +
			surfaceStyle(ColorTextMuted, ColorBg).Render(" "+AppVersion)
		cw := lipgloss.Width(candidate)
		if maxLeft-cw >= 8 {
			brandPrefix = candidate
			brandW = cw
			m.toolbar.StatusBrandX1 = 1
			m.toolbar.StatusBrandX2 = brandW
		}
	}

	availLeft := max(0, maxLeft-brandW)
	if m.statusErr != "" {
		cleanErr := strings.Join(strings.Fields(m.statusErr), " ")
		msg := truncateText(" ✗ "+cleanErr, availLeft)
		return brandPrefix + surfaceStyle(ColorRed, ColorBg).Bold(true).Render(msg)
	}
	cleanMsg := strings.Join(strings.Fields(m.statusMsg), " ")
	prefix := okPrefix
	if m.busy {
		prefix = " " + m.spinner.View() + " "
	}
	prefixW := lipgloss.Width(prefix)
	availMsg := max(0, availLeft-prefixW)
	prefixRendered := surfaceStyle(ColorGreen, ColorBg).Bold(true).Render(prefix)
	if m.busy {
		prefixRendered = paintSolidBg(prefixRendered, ColorBg)
	}
	return brandPrefix + prefixRendered +
		surfaceStyle(ColorTextMuted, ColorBg).Render(truncateText(cleanMsg, availMsg))
}

func (m *App) formatStatusBar(width int, okPrefix, rightMeta string) string {
	m.restartChipX1 = -1
	m.restartChipX2 = -1
	m.restartChipY = -1
	if width <= 0 {
		return ""
	}

	chip := ""
	chipW := 0
	reserveRight := 0
	if m.updateCompleted {
		candidate := m.renderRestartChip()
		cw := lipgloss.Width(candidate)
		if cw > 0 && width >= cw+8 {
			chip = candidate
			chipW = cw
			reserveRight = cw + 2
		}
	}

	left := m.renderStatusBarLeftReserved(width, okPrefix, reserveRight)
	leftW := lipgloss.Width(left)

	meta := ""
	metaW := 0
	if rightMeta != "" {
		trimmedMeta := rightMeta
		if chip != "" {
			trimmedMeta = strings.TrimRight(rightMeta, " ") + " "
		}
		maxMeta := max(0, width-leftW-2-reserveRight)
		if maxMeta >= 8 {
			meta = surfaceStyle(ColorTextDim, ColorBg).Render(truncateText(trimmedMeta, maxMeta))
			metaW = lipgloss.Width(meta)
		}
	}

	if chip != "" {
		trailing := surfaceStyle(ColorTextDim, ColorBg).Render(" ")
		rightSuffix := meta + chip + trailing
		rightW := metaW + chipW + 1
		gap := width - leftW - rightW
		if gap < 1 {
			meta = ""
			metaW = 0
			rightSuffix = chip + trailing
			rightW = chipW + 1
			gap = max(1, width-leftW-rightW)
		}
		chipX1 := leftW + gap + metaW
		m.restartChipX1 = chipX1
		m.restartChipX2 = chipX1 + chipW
		if m.height > 0 {
			m.restartChipY = m.height - 1
		} else {
			m.restartChipY = 0
		}
		bar := left + surfaceStyle(ColorTextMuted, ColorBg).Render(strings.Repeat(" ", gap)) + rightSuffix
		return padSurface(bar, width, ColorBg)
	}

	gap := width - leftW - metaW
	var bar string
	if meta == "" || gap < 2 {
		bar = padSurface(left, width, ColorBg)
	} else {
		bar = left + surfaceStyle(ColorTextMuted, ColorBg).Render(strings.Repeat(" ", gap)) + meta
	}
	return padSurface(bar, width, ColorBg)
}

func firstLine(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if s == "" {
		return fallback
	}
	return s
}

func (m *App) openFilesSearchOptionsMenu(screenX, screenY int) {
	mark := func(on bool, lbl string) string {
		if on {
			return "✓ " + lbl
		}
		return "  " + lbl
	}
	regexLbl := "Regex"
	caseLbl := "Case Sensitive"
	hiddenLbl := "Include Hidden"
	if m.lang == "ko" {
		regexLbl = "정규식 (Regex)"
		caseLbl = "대소문자 구분"
		hiddenLbl = "숨김 파일 포함"
	}
	m.openContextMenu(screenX, screenY, []contextMenuItem{
		{Label: mark(m.filesView.SearchRegex, regexLbl), Action: "files_toggle_opt", Payload: "regex"},
		{Label: mark(m.filesView.SearchCaseSensitive, caseLbl), Action: "files_toggle_opt", Payload: "case"},
		{Label: mark(m.filesView.SearchIncludeHidden, hiddenLbl), Action: "files_toggle_opt", Payload: "hidden"},
	})
}

func (m *App) openFilesRightClickMenuForPath(screenX, screenY int, relPath, absPath string, isDir bool) {
	var items []contextMenuItem
	openLbl := "Open with Default App"
	revealLbl := "Show in File Manager"
	copyRelLbl := "Copy Relative Path"
	copyAbsLbl := "Copy Full Path"
	if m.lang == "ko" {
		openLbl = "기본 앱으로 열기"
		if runtime.GOOS == "darwin" {
			revealLbl = "Finder에서 보기"
		} else {
			revealLbl = "파일 관리자에서 보기"
		}
		copyRelLbl = "상대 경로 복사"
		copyAbsLbl = "절대 경로 복사"
	} else if runtime.GOOS == "darwin" {
		revealLbl = "Reveal in Finder"
	}
	if !isDir {
		items = append(items, contextMenuItem{Label: openLbl, Action: "open_default_app", Payload: absPath})
	}
	items = append(items,
		contextMenuItem{Label: revealLbl, Action: "reveal_in_finder", Payload: absPath, Flag: isDir},
		contextMenuItem{Label: copyRelLbl, Action: "copy_text", Payload: relPath},
		contextMenuItem{Label: copyAbsLbl, Action: "copy_text", Payload: absPath},
	)
	m.openContextMenu(screenX, screenY, items)
}

func (m *App) handleIssueRowClick(idx, relY, innerX int) tea.Cmd {
	items := m.filteredIssues()
	if idx < 0 || idx >= len(items) {
		return nil
	}
	if m.aiPanelOpen {
		m.aiPanelOpen = false
	}
	if idx != m.issuesView.Cursor {
		m.closeInlineGHComment(true)
	}
	m.issuesView.Cursor = idx
	m.detail.CommitVP.GotoTop()

	for _, nh := range m.issuesView.NumberHits {
		if relY == nh.Y && innerX >= nh.X1 && innerX < nh.X2 {
			m.issuesView.LastClickIdx = -1
			copyCmd := m.copyGHNumber(strconv.Itoa(nh.Number))
			return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd(), copyCmd)
		}
	}

	now := time.Now()
	isDouble := idx == m.issuesView.LastClickIdx && now.Sub(m.issuesView.LastClickTime) <= 450*time.Millisecond
	m.issuesView.LastClickIdx = idx
	m.issuesView.LastClickTime = now
	if isDouble {
		return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd(), m.openQuickPreviewIssue(items[idx]))
	}
	return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
}

func (m *App) handlePRRowClick(idx, relY, innerX int) tea.Cmd {
	items := m.filteredPRs()
	if idx < 0 || idx >= len(items) {
		return nil
	}
	if m.aiPanelOpen {
		m.aiPanelOpen = false
	}
	if idx != m.prsView.Cursor {
		m.closeInlineGHComment(true)
	}
	m.prsView.Cursor = idx
	m.detail.CommitVP.GotoTop()

	for _, nh := range m.prsView.NumberHits {
		if relY == nh.Y && innerX >= nh.X1 && innerX < nh.X2 {
			m.prsView.LastClickIdx = -1
			copyCmd := m.copyGHNumber(strconv.Itoa(nh.Number))
			return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd(), copyCmd)
		}
	}

	now := time.Now()
	isDouble := idx == m.prsView.LastClickIdx && now.Sub(m.prsView.LastClickTime) <= 450*time.Millisecond
	m.prsView.LastClickIdx = idx
	m.prsView.LastClickTime = now
	if isDouble {
		return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd(), m.openQuickPreviewPR(items[idx]))
	}
	return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
}

func (m *App) selectIssueByNumber(num int) tea.Cmd {
	findIn := func(items []github.Issue) int {
		for i := range items {
			if items[i].Number == num {
				return i
			}
		}
		return -1
	}
	items := m.filteredIssues()
	idx := findIn(items)
	if idx < 0 && m.issueLabelFilter != "" {
		m.issueLabelFilter = ""
		items = m.filteredIssues()
		idx = findIn(items)
	}
	if idx < 0 {
		return nil
	}
	m.issuesView.Cursor = idx
	m.issuesView.SnapToCursor = true
	m.detail.CommitVP.GotoTop()
	m.detail.lastGHVPValid = false
	return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
}

func (m *App) selectPRByNumber(num int) tea.Cmd {
	findIn := func(items []github.PullRequest) int {
		for i := range items {
			if items[i].Number == num {
				return i
			}
		}
		return -1
	}
	items := m.filteredPRs()
	idx := findIn(items)
	if idx < 0 && m.prLabelFilter != "" {
		m.prLabelFilter = ""
		items = m.filteredPRs()
		idx = findIn(items)
	}
	if idx < 0 {
		return nil
	}
	m.prsView.Cursor = idx
	m.prsView.SnapToCursor = true
	m.detail.CommitVP.GotoTop()
	m.detail.lastGHVPValid = false
	return tea.Batch(m.maybeLoadGHDetailAssetsCmd(), m.resetMarqueeCmd())
}

func (m *App) handleAINavChipClick(nh aiNavHit) tea.Cmd {
	now := time.Now()
	clickKey := fmt.Sprintf("%s:%s:%d", nh.Kind, nh.Hash, nh.Number)
	isDouble := clickKey == m.aiChat.LastNavClickKey && now.Sub(m.aiChat.LastNavClickTime) <= 450*time.Millisecond
	m.aiChat.LastNavClickKey = clickKey
	m.aiChat.LastNavClickTime = now

	var cmds []tea.Cmd
	switch nh.Kind {
	case "commit":
		m.sidebar.Mode = sidebarModeGit
		m.sidebar.NavCursor = 0
		m.closeInlineGHComment(true)
		if cmd := m.scrollToCommitHash(nh.Hash, ""); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if isDouble {
			if cmd := m.openQuickPreviewCommit(nh.Hash); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	case "issue":
		m.sidebar.Mode = sidebarModeGit
		m.sidebar.NavCursor = 3
		m.activeView = ViewIssues
		m.persistActiveViewState(true)
		m.closeInlineGHComment(true)
		if cmd := m.selectIssueByNumber(nh.Number); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if isDouble {
			for i := range m.issues {
				if m.issues[i].Number == nh.Number {
					if cmd := m.openQuickPreviewIssue(m.issues[i]); cmd != nil {
						cmds = append(cmds, cmd)
					}
					break
				}
			}
		}
	case "pr":
		m.sidebar.Mode = sidebarModeGit
		m.sidebar.NavCursor = 2
		m.activeView = ViewPullRequests
		m.persistActiveViewState(true)
		m.closeInlineGHComment(true)
		if cmd := m.selectPRByNumber(nh.Number); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if isDouble {
			for i := range m.prs {
				if m.prs[i].Number == nh.Number {
					if cmd := m.openQuickPreviewPR(m.prs[i]); cmd != nil {
						cmds = append(cmds, cmd)
					}
					break
				}
			}
		}
	case "file":
		return m.openFileInExplorer(nh.RelPath, nh.Number)
	}
	return tea.Batch(cmds...)
}

func (m *App) openFileInExplorer(relPath string, targetLine int) tea.Cmd {
	repoPath := m.activeRepoPath()
	if repoPath == "" {
		return nil
	}
	cleanRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(relPath)))
	if cleanRel == "" || cleanRel == "." || strings.HasPrefix(cleanRel, "..") {
		return nil
	}
	abs := filepath.Join(repoPath, filepath.FromSlash(cleanRel))
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	m.sidebar.Mode = sidebarModeFiles
	m.activeView = ViewFiles
	m.persistActiveViewState(true)
	m.closeInlineGHComment(true)
	if m.filesView.SearchInput.Value() != "" {
		m.filesView.SearchInput.SetValue("")
		m.filesView.SearchResults = nil
	}
	if m.filesView.Expanded == nil {
		m.filesView.Expanded = make(map[string]bool)
	}
	parts := strings.Split(cleanRel, "/")
	cur := ""
	for i := 0; i < len(parts)-1; i++ {
		if cur == "" {
			cur = parts[i]
		} else {
			cur += "/" + parts[i]
		}
		m.filesView.Expanded[cur] = true
	}
	m.invalidateFileExplorer()
	m.rebuildFileExplorer()
	for i := range m.filesView.Entries {
		if m.filesView.Entries[i].RelPath == cleanRel {
			m.filesView.Cursor = i
			m.filesView.SnapToCursor = true
			break
		}
	}
	return m.loadFilePreviewWithLineCmd(fileTreeEntry{
		RelPath: cleanRel,
		AbsPath: abs,
		Name:    filepath.Base(cleanRel),
	}, targetLine)
}
