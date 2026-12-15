package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
)

type welcomeAction struct {
	Key       string
	ID        string
	Icon      string
	Label     string
	Value     string
	IsDivider bool
}

type welcomeRepoItem struct {
	IsHeader bool
	Label    string
	Path     string
	SubPath  string
	IsRecent bool
	IsOpen   bool
	IsPinned bool
}

type browseEntry struct {
	Name      string
	Path      string
	IsParent  bool
	IsGitRepo bool
}

type welcomeHit struct {
	X1, X2 int
	Y      int
	Kind   string // "action", "repo", "browse"
	Index  int
}

type welcomeState struct {
	Active         bool
	FocusCol       int // 0 = actions, 1 = repos/browser
	ActionCursor   int
	RepoCursor     int
	RepoOffset     int
	SnapRepo       bool
	WorkspaceRepos []string
	NearbyRepos    []string
	RepoModTimes   map[string]time.Time
	SortBy         string // "date" (default) or "name"
	SortAsc        bool   // false (default for "date" = newest first ↓), true (default for "name" = A→Z ↑)
	CWD            string

	// Interactive Folder Browser
	BrowseMode    bool
	BrowseDir     string
	BrowseEntries []browseEntry
	BrowseCursor  int
	BrowseOffset  int
	SnapBrowse    bool

	// Right-pane scrollbar hit/drag geometry
	RightSbX          int
	ListTopY          int
	ListH             int
	DraggingScrollbar bool

	LastRepoClickIdx  int
	LastRepoClickTime time.Time

	Hits []welcomeHit
}

type nearbyReposLoadedMsg struct {
	gen            int
	workspaceRepos []string
	nearbyRepos    []string
	modTimes       map[string]time.Time
}

func newWelcomeState() welcomeState {
	cwd, _ := os.Getwd()
	return welcomeState{
		CWD:              cwd,
		BrowseDir:        cwd,
		SortBy:           "date",
		SortAsc:          false,
		RepoModTimes:     make(map[string]time.Time),
		LastRepoClickIdx: -1,
	}
}

func (m *App) isWelcomeVisible() bool {
	return m.welcome.Active || m.gitClient == nil
}

func (m *App) workspaceDir() string {
	if m.cfg != nil && strings.TrimSpace(m.cfg.WorkspaceDir) != "" {
		return m.cfg.WorkspaceDir
	}
	if m.cfg != nil && strings.TrimSpace(m.cfg.DefaultCloneDir) != "" {
		return m.cfg.DefaultCloneDir
	}
	return m.welcome.CWD
}

func (m *App) validSavedSessionRepos() ([]string, string) {
	if m.cfg == nil {
		return nil, ""
	}
	var prevActiveClean string
	if m.cfg.ActiveRepo >= 0 && m.cfg.ActiveRepo < len(m.cfg.OpenRepos) {
		prevActiveClean = filepath.Clean(m.cfg.OpenRepos[m.cfg.ActiveRepo])
	}
	validOpen := make([]string, 0, len(m.cfg.OpenRepos))
	seen := make(map[string]bool, len(m.cfg.OpenRepos))
	activeTarget := ""
	for _, p := range m.cfg.OpenRepos {
		if strings.TrimSpace(p) == "" {
			continue
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			continue
		}
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			seen[clean] = true
			validOpen = append(validOpen, clean)
			if clean == prevActiveClean {
				activeTarget = clean
			}
		}
	}
	if len(validOpen) > 0 {
		if activeTarget == "" {
			activeTarget = validOpen[0]
		}
		return validOpen, activeTarget
	}
	for _, p := range m.cfg.RecentRepos {
		if strings.TrimSpace(p) == "" {
			continue
		}
		clean := filepath.Clean(p)
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			return nil, clean
		}
	}
	return nil, ""
}

func (m *App) restoreSessionValueHint(validOpen []string, target string) string {
	if len(validOpen) > 1 {
		switch m.tr.Lang {
		case "ko":
			return fmt.Sprintf("%d개 탭", len(validOpen))
		case "ja":
			return fmt.Sprintf("%dタブ", len(validOpen))
		case "zh-CN":
			return fmt.Sprintf("%d个标签页", len(validOpen))
		case "es":
			return fmt.Sprintf("%d pestañas", len(validOpen))
		case "fr":
			return fmt.Sprintf("%d onglets", len(validOpen))
		case "de":
			return fmt.Sprintf("%d Tabs", len(validOpen))
		default:
			return fmt.Sprintf("%d tabs", len(validOpen))
		}
	}
	if target != "" {
		return filepath.Base(target)
	}
	return ""
}

func (m *App) welcomeActions() []welcomeAction {
	ghVal := m.tr.BtnLogin
	if m.cfg != nil && m.cfg.GitHub.Username != "" {
		ghVal = "@" + m.cfg.GitHub.Username
	}
	themeVal := m.theme.DisplayName
	if themeVal == "" {
		themeVal = "Sparkle Dark"
	}
	bgVal := "OFF"
	if m.transparent {
		bgVal = "ON"
	}
	langCode := "auto"
	if m.cfg != nil && m.cfg.Language != "" {
		langCode = m.cfg.Language
	}

	openLbl, cloneLbl, devLbl, restoreLbl := "Open Repository", "Clone from GitHub", "Set Dev Folder", "Restore Last Window"
	switch m.tr.Lang {
	case "ko":
		openLbl, cloneLbl, devLbl, restoreLbl = "저장소 열기", "GitHub 클론", "개발 폴더 변경", "마지막 창 복원"
	case "ja":
		openLbl, cloneLbl, devLbl, restoreLbl = "リポジトリを開く", "GitHub クローン", "開発フォルダ変更", "前回のウィンドウを復元"
	case "zh-CN":
		openLbl, cloneLbl, devLbl, restoreLbl = "打开仓库", "从 GitHub 克隆", "设置开发目录", "恢复上次窗口"
	case "es":
		openLbl, cloneLbl, devLbl, restoreLbl = "Abrir repositorio", "Clonar de GitHub", "Carpeta dev", "Restaurar última ventana"
	case "fr":
		openLbl, cloneLbl, devLbl, restoreLbl = "Ouvrir un dépôt", "Cloner GitHub", "Dossier dev", "Restaurer la dernière fenêtre"
	case "de":
		openLbl, cloneLbl, devLbl, restoreLbl = "Repository öffnen", "Von GitHub klonen", "Dev-Ordner", "Letztes Fenster wiederherstellen"
	}

	actions := make([]welcomeAction, 0, 9)
	if validOpen, target := m.validSavedSessionRepos(); target != "" {
		actions = append(actions, welcomeAction{
			Key:   "r",
			ID:    "restore_session",
			Icon:  "↺",
			Label: restoreLbl,
			Value: m.restoreSessionValueHint(validOpen, target),
		})
	}
	actions = append(actions,
		welcomeAction{Key: "o", ID: "browse", Icon: "\ue5ff", Label: openLbl},
		welcomeAction{Key: "c", ID: "clone_gh", Icon: "☁", Label: cloneLbl},
		welcomeAction{Key: "d", ID: "set_dev_dir", Icon: "\ue5ff", Label: devLbl},
		welcomeAction{IsDivider: true},
		welcomeAction{Key: "l", ID: "github_auth", Icon: "●", Label: "GitHub", Value: ghVal},
		welcomeAction{Key: "t", ID: "theme", Icon: "◐", Label: m.tr.BtnTheme, Value: themeVal},
		welcomeAction{Key: "B", ID: "transparent", Icon: "◌", Label: m.tr.WelcomeTransparent, Value: bgVal},
		welcomeAction{Key: "G", ID: "lang_picker", Icon: "⇄", Label: m.tr.WelcomeLanguage, Value: LangNativeName(langCode)},
	)
	return actions
}

func repoModTime(repoPath string) time.Time {
	var latest time.Time
	candidates := []string{
		filepath.Join(repoPath, ".git", "index"),
		filepath.Join(repoPath, ".git", "FETCH_HEAD"),
		filepath.Join(repoPath, ".git", "HEAD"),
		filepath.Join(repoPath, ".git"),
		repoPath,
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil {
			if mt := info.ModTime(); mt.After(latest) {
				latest = mt
			}
		}
	}
	return latest
}

func (m *App) repoSortTime(cleanPath string) time.Time {
	if m.welcome.RepoModTimes != nil {
		if mt, ok := m.welcome.RepoModTimes[cleanPath]; ok {
			return mt
		}
	}
	return repoModTime(cleanPath)
}

func (m *App) welcomeSortState() (sortBy string, sortAsc bool) {
	sortBy = m.welcome.SortBy
	if sortBy != "name" {
		return "date", m.welcome.SortAsc
	}
	return "name", m.welcome.SortAsc
}

func (m *App) sortWelcomeRepos(items []welcomeRepoItem) {
	if len(items) <= 1 {
		return
	}
	sortBy, sortAsc := m.welcomeSortState()
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsPinned != items[j].IsPinned {
			return items[i].IsPinned
		}
		if sortBy == "name" {
			li, lj := strings.ToLower(items[i].Label), strings.ToLower(items[j].Label)
			if li != lj {
				if sortAsc {
					return li < lj
				}
				return li > lj
			}
			if sortAsc {
				return items[i].Path < items[j].Path
			}
			return items[i].Path > items[j].Path
		}
		ti, tj := m.repoSortTime(items[i].Path), m.repoSortTime(items[j].Path)
		if !ti.Equal(tj) {
			if sortAsc {
				return ti.Before(tj)
			}
			return ti.After(tj)
		}
		li, lj := strings.ToLower(items[i].Label), strings.ToLower(items[j].Label)
		if li != lj {
			return li < lj
		}
		return items[i].Path < items[j].Path
	})
}

func (m *App) welcomeSortByLabel(by string) string {
	switch m.tr.Lang {
	case "ko":
		if by == "name" {
			return "이름순"
		}
		return "날짜순"
	case "ja":
		if by == "name" {
			return "名前順"
		}
		return "日付順"
	case "zh-CN":
		if by == "name" {
			return "按名称"
		}
		return "按日期"
	case "es":
		if by == "name" {
			return "Nombre"
		}
		return "Fecha"
	case "fr":
		if by == "name" {
			return "Nom"
		}
		return "Date"
	case "de":
		if by == "name" {
			return "Name"
		}
		return "Datum"
	default:
		if by == "name" {
			return "Name"
		}
		return "Date"
	}
}

func welcomeSortArrow(asc bool) string {
	if asc {
		return "↑"
	}
	return "↓"
}

func (m *App) welcomeSortPillLabel() string {
	by, asc := m.welcomeSortState()
	return m.welcomeSortByLabel(by) + " " + welcomeSortArrow(asc) + " ▾"
}

func (m *App) welcomeOpenBadgeLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "● 열림"
	case "ja":
		return "● 開"
	case "zh-CN":
		return "● 已打开"
	case "es":
		return "● abierto"
	case "fr":
		return "● ouvert"
	case "de":
		return "● offen"
	default:
		return "● open"
	}
}

func (m *App) welcomeRepoCtxLabel(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "pin":
			return "★ 상단에 고정"
		case "unpin":
			return "★ 고정 해제"
		case "open":
			return "\ue5ff 열기"
		}
	case "ja":
		switch key {
		case "pin":
			return "★ 上部に固定"
		case "unpin":
			return "★ 固定を解除"
		case "open":
			return "\ue5ff 開く"
		}
	case "zh-CN":
		switch key {
		case "pin":
			return "★ 置顶"
		case "unpin":
			return "★ 取消置顶"
		case "open":
			return "\ue5ff 打开"
		}
	case "es":
		switch key {
		case "pin":
			return "★ Fijar arriba"
		case "unpin":
			return "★ Desfijar"
		case "open":
			return "\ue5ff Abrir"
		}
	case "fr":
		switch key {
		case "pin":
			return "★ Épingler en haut"
		case "unpin":
			return "★ Désépingler"
		case "open":
			return "\ue5ff Ouvrir"
		}
	case "de":
		switch key {
		case "pin":
			return "★ Oben anheften"
		case "unpin":
			return "★ Lösen"
		case "open":
			return "\ue5ff Öffnen"
		}
	}
	switch key {
	case "pin":
		return "★ Pin to Top"
	case "unpin":
		return "★ Unpin"
	case "open":
		return "\ue5ff Open"
	}
	return key
}

func (m *App) buildWelcomeRepoItems() []welcomeRepoItem {
	items := make([]welcomeRepoItem, 0, 64)
	seen := make(map[string]bool)

	openSet := make(map[string]bool)
	if m.cfg != nil {
		for _, p := range m.cfg.OpenRepos {
			if strings.TrimSpace(p) != "" {
				openSet[filepath.Clean(p)] = true
			}
		}
	}
	isPinned := func(clean string) bool {
		return m.cfg != nil && m.cfg.IsPinnedRepo(clean)
	}

	wsDir := m.workspaceDir()
	wsClean := filepath.Clean(wsDir)

	var pinnedItems []welcomeRepoItem
	var wsItems []welcomeRepoItem

	// 1. Dev / Workspace Folder repos (header is rendered in the right pane top bar)
	if len(m.welcome.WorkspaceRepos) > 0 {
		for _, p := range m.welcome.WorkspaceRepos {
			clean := filepath.Clean(p)
			if seen[clean] {
				continue
			}
			seen[clean] = true
			sub := ""
			if rel, err := filepath.Rel(wsClean, clean); err == nil && !strings.HasPrefix(rel, "..") && rel != filepath.Base(clean) {
				sub = rel
			}
			it := welcomeRepoItem{
				Label:    filepath.Base(clean),
				Path:     clean,
				SubPath:  sub,
				IsOpen:   openSet[clean],
				IsPinned: isPinned(clean),
			}
			if it.IsPinned {
				pinnedItems = append(pinnedItems, it)
			} else {
				wsItems = append(wsItems, it)
			}
		}
	}

	// 2. Recent Repositories (deduped against workspace repos)
	var recents []welcomeRepoItem
	if m.cfg != nil && len(m.cfg.RecentRepos) > 0 {
		for _, p := range m.cfg.RecentRepos {
			clean := filepath.Clean(p)
			if seen[clean] {
				continue
			}
			seen[clean] = true
			it := welcomeRepoItem{
				Label:    filepath.Base(clean),
				Path:     clean,
				SubPath:  shortenHome(clean),
				IsRecent: true,
				IsOpen:   openSet[clean],
				IsPinned: isPinned(clean),
			}
			if it.IsPinned {
				pinnedItems = append(pinnedItems, it)
			} else {
				recents = append(recents, it)
			}
		}
	}

	// 3. Any additional nearby repos from CWD
	var extraNearby []welcomeRepoItem
	for _, p := range m.welcome.NearbyRepos {
		clean := filepath.Clean(p)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		it := welcomeRepoItem{
			Label:    filepath.Base(clean),
			Path:     clean,
			SubPath:  shortenHome(clean),
			IsOpen:   openSet[clean],
			IsPinned: isPinned(clean),
		}
		if it.IsPinned {
			pinnedItems = append(pinnedItems, it)
		} else {
			extraNearby = append(extraNearby, it)
		}
	}

	// 4. Any pinned repo not already covered by workspace/recent/nearby
	if m.cfg != nil {
		for _, p := range m.cfg.PinnedRepos {
			if strings.TrimSpace(p) == "" {
				continue
			}
			clean := filepath.Clean(p)
			if seen[clean] {
				continue
			}
			if info, err := os.Stat(clean); err == nil && info.IsDir() {
				seen[clean] = true
				pinnedItems = append(pinnedItems, welcomeRepoItem{
					Label:    filepath.Base(clean),
					Path:     clean,
					SubPath:  shortenHome(clean),
					IsOpen:   openSet[clean],
					IsPinned: true,
				})
			}
		}
	}

	if len(pinnedItems) > 0 {
		m.sortWelcomeRepos(pinnedItems)
		items = append(items, pinnedItems...)
	}
	if len(wsItems) > 0 {
		m.sortWelcomeRepos(wsItems)
		items = append(items, wsItems...)
	} else if len(pinnedItems) == 0 {
		items = append(items, welcomeRepoItem{IsHeader: true, Label: m.tr.WelcomeNoNearby})
	}

	if len(recents) > 0 {
		if sortBy, sortAsc := m.welcomeSortState(); sortBy == "name" {
			m.sortWelcomeRepos(recents)
		} else if sortAsc {
			for l, r := 0, len(recents)-1; l < r; l, r = l+1, r-1 {
				recents[l], recents[r] = recents[r], recents[l]
			}
		}
		items = append(items, welcomeRepoItem{IsHeader: true, Label: ""})
		items = append(items, welcomeRepoItem{IsHeader: true, Label: m.tr.WelcomeRecent})
		items = append(items, recents...)
	}

	if len(extraNearby) > 0 {
		m.sortWelcomeRepos(extraNearby)
		items = append(items, welcomeRepoItem{IsHeader: true, Label: ""})
		items = append(items, welcomeRepoItem{IsHeader: true, Label: m.tr.WelcomeNearby})
		items = append(items, extraNearby...)
	}

	return items
}

func (m *App) loadNearbyReposCmd() tea.Cmd {
	m.nearbyGen++
	gen := m.nearbyGen
	wsDir := m.workspaceDir()
	cwd := m.welcome.CWD
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	var recentCopy []string
	if m.cfg != nil && len(m.cfg.RecentRepos) > 0 {
		recentCopy = append([]string(nil), m.cfg.RecentRepos...)
	}
	return func() tea.Msg {
		var wsRepos []string
		if wsDir != "" {
			wsRepos = git.DiscoverRepos(wsDir, 50)
		}
		var cwdRepos []string
		if cwd != "" && filepath.Clean(cwd) != filepath.Clean(wsDir) {
			cwdRepos = git.DiscoverRepos(cwd, 12)
		}
		modTimes := make(map[string]time.Time, len(wsRepos)+len(cwdRepos)+len(recentCopy))
		record := func(paths []string) {
			for _, p := range paths {
				clean := filepath.Clean(p)
				if _, ok := modTimes[clean]; !ok {
					modTimes[clean] = repoModTime(clean)
				}
			}
		}
		record(wsRepos)
		record(cwdRepos)
		record(recentCopy)
		return nearbyReposLoadedMsg{
			gen:            gen,
			workspaceRepos: wsRepos,
			nearbyRepos:    cwdRepos,
			modTimes:       modTimes,
		}
	}
}

func readBrowseDirEntries(dir string) (string, []browseEntry) {
	if strings.TrimSpace(dir) == "" {
		dir, _ = os.Getwd()
	}
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}

	entries := make([]browseEntry, 0, 32)
	parent := filepath.Dir(dir)
	if parent != dir {
		entries = append(entries, browseEntry{
			Name:     "..",
			Path:     parent,
			IsParent: true,
		})
	}

	dirEntries, err := os.ReadDir(dir)
	if err == nil {
		subDirs := make([]browseEntry, 0, len(dirEntries))
		for _, de := range dirEntries {
			if !de.IsDir() {
				continue
			}
			name := de.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			isGit := false
			if _, statErr := os.Stat(filepath.Join(full, ".git")); statErr == nil {
				isGit = true
			}
			subDirs = append(subDirs, browseEntry{
				Name:      name,
				Path:      full,
				IsGitRepo: isGit,
			})
		}
		sort.Slice(subDirs, func(i, j int) bool {
			if subDirs[i].IsGitRepo != subDirs[j].IsGitRepo {
				return subDirs[i].IsGitRepo
			}
			return strings.ToLower(subDirs[i].Name) < strings.ToLower(subDirs[j].Name)
		})
		entries = append(entries, subDirs...)
	}

	return dir, entries
}

func (m *App) enterFolderBrowser(dir string) {
	if strings.TrimSpace(dir) == "" {
		dir = m.workspaceDir()
	}
	resolvedDir, entries := readBrowseDirEntries(dir)
	m.welcome.BrowseMode = true
	m.welcome.FocusCol = 1
	m.welcome.BrowseDir = resolvedDir
	m.welcome.BrowseEntries = entries
	m.welcome.BrowseCursor = 0
	m.welcome.BrowseOffset = 0
}

func (m *App) setWorkspaceDir(dir string) tea.Cmd {
	abs, err := filepath.Abs(dir)
	if err == nil {
		dir = abs
	}
	if m.cfg != nil {
		m.cfg.WorkspaceDir = dir
		_ = config.Save(m.cfg)
	}
	m.statusErr = ""
	m.statusMsg = fmt.Sprintf(m.tr.StatusDevFolderSet, shortenHome(dir))
	return m.loadNearbyReposCmd()
}

func (m *App) handleWelcomeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.welcome.BrowseMode {
		switch key {
		case "esc":
			m.welcome.BrowseMode = false
			m.welcome.FocusCol = 0
			return m, nil
		case "backspace", "left", "h":
			parent := filepath.Dir(m.welcome.BrowseDir)
			if parent != m.welcome.BrowseDir {
				m.enterFolderBrowser(parent)
			}
			return m, nil
		case "up", "k":
			if len(m.welcome.BrowseEntries) > 0 {
				m.welcome.BrowseCursor = clamp(m.welcome.BrowseCursor-1, 0, len(m.welcome.BrowseEntries)-1)
				m.welcome.SnapBrowse = true
			}
			return m, nil
		case "down", "j":
			if len(m.welcome.BrowseEntries) > 0 {
				m.welcome.BrowseCursor = clamp(m.welcome.BrowseCursor+1, 0, len(m.welcome.BrowseEntries)-1)
				m.welcome.SnapBrowse = true
			}
			return m, nil
		case "right", "l":
			if len(m.welcome.BrowseEntries) > 0 {
				e := m.welcome.BrowseEntries[clamp(m.welcome.BrowseCursor, 0, len(m.welcome.BrowseEntries)-1)]
				m.enterFolderBrowser(e.Path)
			}
			return m, nil
		case "enter":
			return m, m.activateBrowseEntry(m.welcome.BrowseCursor)
		case "s":
			// Set current browsed folder as Dev / Workspace Folder
			cmd := m.setWorkspaceDir(m.welcome.BrowseDir)
			m.welcome.BrowseMode = false
			m.welcome.FocusCol = 1
			return m, cmd
		case "O":
			if root, err := git.FindRepoRoot(m.welcome.BrowseDir); err == nil && root != "" {
				m.welcome.BrowseMode = false
				m.welcome.Active = false
				return m, m.openRepository(root)
			}
			m.statusErr = m.tr.StatusNotGitRepo
			return m, nil
		}
		return m, nil
	}

	actions := m.welcomeActions()
	repoItems := m.buildWelcomeRepoItems()

	switch key {
	case "esc", "W":
		if m.gitClient != nil {
			m.welcome.Active = false
			return m, m.windowTitleCmd()
		}
		return m, nil
	case "tab":
		m.welcome.FocusCol = (m.welcome.FocusCol + 1) % 2
		if m.welcome.FocusCol == 1 {
			m.snapWelcomeRepoCursor(repoItems, 1)
		}
		return m, nil
	case "left", "h":
		m.welcome.FocusCol = 0
		return m, nil
	case "right":
		m.welcome.FocusCol = 1
		m.snapWelcomeRepoCursor(repoItems, 1)
		return m, nil
	case "up", "k":
		if m.welcome.FocusCol == 0 {
			m.moveWelcomeActionCursor(actions, -1)
		} else {
			m.moveWelcomeRepoCursor(repoItems, -1)
		}
		return m, nil
	case "down", "j":
		if m.welcome.FocusCol == 0 {
			m.moveWelcomeActionCursor(actions, 1)
		} else {
			m.moveWelcomeRepoCursor(repoItems, 1)
		}
		return m, nil
	case "enter", " ":
		if m.welcome.FocusCol == 0 {
			m.snapWelcomeActionCursor(actions)
			act := actions[clamp(m.welcome.ActionCursor, 0, len(actions)-1)]
			if !act.IsDivider {
				return m, m.runWelcomeAction(act.ID)
			}
			return m, nil
		}
		if len(repoItems) > 0 {
			item := repoItems[clamp(m.welcome.RepoCursor, 0, len(repoItems)-1)]
			if !item.IsHeader && item.Path != "" {
				m.welcome.Active = false
				return m, m.openRepository(item.Path)
			}
		}
		return m, nil
	case "ctrl+k":
		return m, m.openQuickLaunchModal()
	case "r", "R":
		return m, m.runWelcomeAction("restore_session")
	case "o", "b":
		return m, m.runWelcomeAction("browse")
	case "d":
		return m, m.runWelcomeAction("set_dev_dir")
	case "c":
		return m, m.runWelcomeAction("clone_gh")
	case "l", "L":
		return m, m.runWelcomeAction("github_auth")
	case "t", "T":
		return m, m.runWelcomeAction("theme")
	case "B":
		return m, m.runWelcomeAction("transparent")
	case "G":
		return m, m.runWelcomeAction("lang_picker")
	case "?":
		m.modal.Kind = ModalHelp
		return m, nil
	case "q":
		m.persistSessionBeforeQuit()
		return m, tea.Quit
	}

	return m, nil
}

func (m *App) activateBrowseEntry(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.welcome.BrowseEntries) {
		return nil
	}
	e := m.welcome.BrowseEntries[idx]
	if e.IsParent {
		m.enterFolderBrowser(e.Path)
		return nil
	}
	if e.IsGitRepo {
		m.welcome.BrowseMode = false
		m.welcome.Active = false
		return m.openRepository(e.Path)
	}
	m.enterFolderBrowser(e.Path)
	return nil
}

func (m *App) snapWelcomeActionCursor(actions []welcomeAction) {
	if len(actions) == 0 {
		m.welcome.ActionCursor = 0
		return
	}
	cur := clamp(m.welcome.ActionCursor, 0, len(actions)-1)
	if !actions[cur].IsDivider {
		m.welcome.ActionCursor = cur
		return
	}
	m.moveWelcomeActionCursor(actions, 1)
}

func (m *App) moveWelcomeActionCursor(actions []welcomeAction, delta int) {
	n := len(actions)
	if n == 0 {
		m.welcome.ActionCursor = 0
		return
	}
	cur := clamp(m.welcome.ActionCursor, 0, n-1)
	step := 1
	if delta < 0 {
		step = -1
	}
	for next := cur + step; next >= 0 && next < n; next += step {
		if !actions[next].IsDivider {
			m.welcome.ActionCursor = next
			return
		}
	}
}

func (m *App) snapWelcomeRepoCursor(items []welcomeRepoItem, dir int) {
	if len(items) == 0 {
		m.welcome.RepoCursor = 0
		return
	}
	cur := clamp(m.welcome.RepoCursor, 0, len(items)-1)
	if !items[cur].IsHeader {
		m.welcome.RepoCursor = cur
		return
	}
	m.moveWelcomeRepoCursor(items, dir)
}

func (m *App) moveWelcomeRepoCursor(items []welcomeRepoItem, delta int) {
	if len(items) == 0 {
		m.welcome.RepoCursor = 0
		return
	}
	n := len(items)
	cur := clamp(m.welcome.RepoCursor, 0, n-1)
	step := 1
	if delta < 0 {
		step = -1
	}
	for next := cur + step; next >= 0 && next < n; next += step {
		if !items[next].IsHeader {
			m.welcome.RepoCursor = next
			m.welcome.SnapRepo = true
			return
		}
	}
}

func (m *App) runWelcomeAction(id string) tea.Cmd {
	switch id {
	case "restore_session":
		validOpen, target := m.validSavedSessionRepos()
		if target == "" {
			return nil
		}
		m.singleRepoMode = false
		m.singleRepoPath = ""
		if m.cfg != nil && len(validOpen) > 0 {
			m.cfg.OpenRepos = validOpen
			for i, p := range m.cfg.OpenRepos {
				if p == target {
					m.cfg.ActiveRepo = i
					break
				}
			}
			_ = config.Save(m.cfg)
		}
		m.welcome.Active = false
		m.applySavedViewAndSidebarMode()
		return m.openRepository(target)
	case "browse", "set_dev_dir":
		m.enterFolderBrowser(m.workspaceDir())
		return nil
	case "clone_gh":
		if m.ghClient == nil {
			return m.openGitHubAuthModal()
		}
		cmd := m.openQuickLaunchModal()
		m.modal.QLTab = 1
		m.modal.QLPathInput.Blur()
		focusCmd := m.modal.QLSearchInput.Focus()
		if len(m.modal.QLGHRepos) == 0 && !m.modal.QLLoadingRepos {
			m.modal.QLLoadingRepos = true
			return tea.Batch(cmd, focusCmd, m.listGHReposCmd(""))
		}
		return tea.Batch(cmd, focusCmd)
	case "github_auth":
		return m.openGitHubAuthModal()
	case "theme":
		return m.openThemePickerModal()
	case "transparent":
		m.ToggleTransparent(true)
		return nil
	case "lang_picker":
		return m.openLangPickerModal()
	case "quit":
		m.persistSessionBeforeQuit()
		return tea.Quit
	}
	return nil
}

func (m *App) applyWelcomeScrollbarDrag(mouseY int) {
	listH := max(1, m.welcome.ListH)
	y := clamp(mouseY-m.welcome.ListTopY, 0, listH-1)
	if m.welcome.BrowseMode {
		maxOff := max(0, len(m.welcome.BrowseEntries)-listH)
		m.welcome.BrowseOffset = (y * maxOff) / max(1, listH-1)
		return
	}
	items := m.buildWelcomeRepoItems()
	maxOff := max(0, len(items)-listH)
	m.welcome.RepoOffset = (y * maxOff) / max(1, listH-1)
}

func (m *App) welcomeFooterTooltipAt(mouseX, mouseY int) tooltipState {
	if m.updateCompleted && m.restartChipX1 >= 0 && mouseY == m.restartChipY &&
		mouseX >= m.restartChipX1 && mouseX < m.restartChipX2 {
		return tooltipState{Active: true, X: mouseX, Y: max(0, mouseY-1), Text: m.tr.TooltipRestart}
	}
	for _, h := range m.welcome.Hits {
		if mouseY == h.Y && mouseX >= h.X1 && mouseX < h.X2 {
			switch h.Kind {
			case "welcome:footer_gh":
				return tooltipState{Active: true, X: mouseX, Y: mouseY + 1, Text: "SparkleGit GitHub ↗"}
			case "welcome:footer_company":
				return tooltipState{Active: true, X: mouseX, Y: mouseY + 1, Text: "Lawnect Inc. ↗"}
			}
		}
	}
	return tooltipState{}
}

func (m *App) handleWelcomeMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action == tea.MouseActionRelease {
		m.welcome.DraggingScrollbar = false
		return m, nil
	}
	if msg.Action == tea.MouseActionMotion {
		if m.welcome.DraggingScrollbar {
			m.applyWelcomeScrollbarDrag(msg.Y)
			m.hoverTooltip = tooltipState{}
			return m, nil
		}
		if tip := m.welcomeFooterTooltipAt(msg.X, msg.Y); tip.Active {
			m.hoverTooltip = tip
		} else if m.hoverTooltip.Active {
			m.hoverTooltip = tooltipState{}
		}
		return m, nil
	}

	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := -2
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 2
		}
		if m.welcome.BrowseMode {
			m.welcome.BrowseOffset = clamp(m.welcome.BrowseOffset+delta, 0, max(0, len(m.welcome.BrowseEntries)-1))
		} else {
			items := m.buildWelcomeRepoItems()
			m.welcome.RepoOffset = clamp(m.welcome.RepoOffset+delta, 0, max(0, len(items)-1))
		}
		return m, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonRight && !m.welcome.BrowseMode {
		for _, h := range m.welcome.Hits {
			if msg.Y == h.Y && msg.X >= h.X1 && msg.X < h.X2 && h.Kind == "repo" {
				items := m.buildWelcomeRepoItems()
				if h.Index >= 0 && h.Index < len(items) && !items[h.Index].IsHeader {
					m.welcome.FocusCol = 1
					m.welcome.RepoCursor = h.Index
					it := items[h.Index]
					pinKey := "pin"
					if m.cfg != nil && m.cfg.IsPinnedRepo(it.Path) {
						pinKey = "unpin"
					}
					menuItems := []contextMenuItem{
						{Label: m.welcomeRepoCtxLabel(pinKey), Action: "welcome_toggle_pin", Payload: it.Path},
						{Label: m.welcomeRepoCtxLabel("open"), Action: "welcome_open_repo", Payload: it.Path},
					}
					m.openContextMenu(msg.X, msg.Y, menuItems)
					return m, nil
				}
			}
		}
		return m, nil
	}

	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}

	if m.updateCompleted && m.restartChipX1 >= 0 && msg.Y == m.restartChipY &&
		msg.X >= m.restartChipX1 && msg.X < m.restartChipX2 {
		return m, m.requestRestartCmd()
	}

	if msg.X == m.welcome.RightSbX && msg.Y >= m.welcome.ListTopY && msg.Y < m.welcome.ListTopY+m.welcome.ListH {
		m.welcome.FocusCol = 1
		m.welcome.DraggingScrollbar = true
		m.applyWelcomeScrollbarDrag(msg.Y)
		return m, nil
	}

	for _, h := range m.welcome.Hits {
		if msg.Y == h.Y && msg.X >= h.X1 && msg.X < h.X2 {
			switch h.Kind {
			case "action":
				m.welcome.FocusCol = 0
				m.welcome.ActionCursor = h.Index
				actions := m.welcomeActions()
				if h.Index >= 0 && h.Index < len(actions) && !actions[h.Index].IsDivider {
					return m, m.runWelcomeAction(actions[h.Index].ID)
				}
			case "repo":
				m.welcome.FocusCol = 1
				m.welcome.RepoCursor = h.Index
				items := m.buildWelcomeRepoItems()
				if h.Index >= 0 && h.Index < len(items) && !items[h.Index].IsHeader {
					now := time.Now()
					isDouble := m.welcome.LastRepoClickIdx == h.Index &&
						!m.welcome.LastRepoClickTime.IsZero() &&
						now.Sub(m.welcome.LastRepoClickTime) < 450*time.Millisecond
					if isDouble {
						m.welcome.LastRepoClickIdx = -1
						m.welcome.LastRepoClickTime = time.Time{}
						m.welcome.Active = false
						return m, m.openRepository(items[h.Index].Path)
					}
					m.welcome.LastRepoClickIdx = h.Index
					m.welcome.LastRepoClickTime = now
				}
				return m, nil
			case "welcome:footer_gh":
				m.openExternalURL(AppRepoURL)
				return m, nil
			case "welcome:footer_company":
				m.openExternalURL(AppCompanyURL)
				return m, nil
			case "welcome:toggle_telemetry":
				m.toggleTelemetry()
				return m, nil
			case "browse":
				m.welcome.BrowseCursor = h.Index
				return m, m.activateBrowseEntry(h.Index)
			case "welcome:sort_menu":
				curBy, curAsc := m.welcomeSortState()
				options := []string{"date", "name"}
				menuItems := make([]contextMenuItem, 0, len(options))
				activeIdx := 0
				for i, by := range options {
					prefix := "  "
					arrow := " "
					if by == curBy {
						prefix = "✓ "
						arrow = welcomeSortArrow(curAsc)
						activeIdx = i
					}
					menuItems = append(menuItems, contextMenuItem{
						Label:    prefix + m.welcomeSortByLabel(by),
						Shortcut: arrow,
						Action:   "welcome_sort",
						Payload:  by,
					})
				}
				m.openContextMenu(msg.X, msg.Y+1, menuItems)
				m.contextMenu.Cursor = activeIdx
				return m, nil
			}
		}
	}
	return m, nil
}

func (m *App) renderWelcomeScreen() string {
	w := m.width
	h := m.height
	if w < 24 {
		w = 24
	}
	if h < 14 {
		h = 14
	}

	m.welcome.Hits = m.welcome.Hits[:0]

	containerW := clamp(w-6, 54, 108)
	innerTotalW := containerW - 2
	leftW := clamp((innerTotalW*38)/100, 26, 42)
	rightW := innerTotalW - leftW - 1
	if rightW < 24 {
		rightW = 24
		leftW = max(16, innerTotalW-rightW-1)
	}

	useBigLogo := w >= 86 && h >= 28 && containerW >= 80

	placeCenter := func(s string, cw int) string {
		if TransparentMode {
			return lipgloss.PlaceHorizontal(cw, lipgloss.Center, s)
		}
		return lipgloss.PlaceHorizontal(cw, lipgloss.Center, s, lipgloss.WithWhitespaceBackground(ColorBg))
	}

	var headerLines []string
	if useBigLogo {
		rawLogo := []string{
			"███████╗██████╗  █████╗ ██████╗ ██╗  ██╗██╗     ███████╗ ██████╗ ██╗████████╗",
			"██╔════╝██╔══██╗██╔══██╗██╔══██╗██║ ██╔╝██║     ██╔════╝██╔════╝ ██║╚══██╔══╝",
			"███████╗██████╔╝███████║██████╔╝█████╔╝ ██║     █████╗  ██║  ███╗██║   ██║   ",
			"╚════██║██╔═══╝ ██╔══██║██╔══██╗██╔═██╗ ██║     ██╔══╝  ██║   ██║██║   ██║   ",
			"███████║██║     ██║  ██║██║  ██║██║  ██╗███████╗███████╗╚██████╔╝██║   ██║   ",
			"╚══════╝╚═╝     ╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝╚══════╝ ╚═════╝ ╚═╝   ╚═╝   ",
		}
		sparkleColors := []lipgloss.Color{
			ColorCyan,
			ColorCyan,
			ColorBlue,
			ColorBlue,
			ColorPurple,
			ColorPurple,
		}
		gitColors := []lipgloss.Color{
			ColorPurple,
			ColorPurple,
			ColorYellow,
			ColorYellow,
			ColorOrange,
			ColorOrange,
		}
		for i, line := range rawLogo {
			runes := []rune(line)
			splitAt := min(56, len(runes))
			leftPart := surfaceStyle(sparkleColors[i], ColorBg).Bold(true).Render(string(runes[:splitAt]))
			rightPart := surfaceStyle(gitColors[i], ColorBg).Bold(true).Render(string(runes[splitAt:]))
			headerLines = append(headerLines, placeCenter(leftPart+rightPart, containerW))
		}
		sparkleSub := surfaceStyle(ColorBlue, ColorBg).Bold(true).Render("✦ ") +
			surfaceStyle(ColorTextMuted, ColorBg).Render(truncateText(m.tr.WelcomeSubtitle, containerW-6))
		headerLines = append(headerLines, placeCenter(sparkleSub, containerW), padSurface("", containerW, ColorBg))
	} else {
		brand := surfaceStyle(ColorBlue, ColorBg).Bold(true).Render("✦ ") +
			surfaceStyle(ColorTextBright, ColorBg).Bold(true).Render("SparkleGit")
		sub := surfaceStyle(ColorTextMuted, ColorBg).Render(truncateText(m.tr.WelcomeSubtitle, containerW-4))
		headerLines = append(headerLines,
			placeCenter(brand, containerW),
			placeCenter(sub, containerW),
			padSurface("", containerW, ColorBg),
		)
	}

	frameH := clamp(h-1-len(headerLines)-3, 13, 24)
	if useBigLogo {
		frameH = clamp(h-1-len(headerLines)-3, 13, 22)
	}
	innerH := frameH - 2
	totalContentH := len(headerLines) + frameH

	padX := max(0, (w-containerW)/2)
	padTop := max(1, (h-1-totalContentH)/2)

	hdrBlock := strings.Join(headerLines, "\n")

	frameTopY := padTop + len(headerLines)
	innerStartY := frameTopY + 1
	leftStartX := padX + 1
	rightStartX := padX + 1 + leftW + 1
	listH := max(1, innerH-2)
	m.welcome.RightSbX = rightStartX + rightW - 1
	m.welcome.ListTopY = innerStartY + 2
	m.welcome.ListH = listH

	leftLines := m.renderWelcomeActionsCol(leftW, innerH, leftStartX, innerStartY)
	var rightLines []string
	if m.welcome.BrowseMode {
		rightLines = m.renderWelcomeBrowserCol(rightW, innerH, rightStartX, innerStartY)
	} else {
		rightLines = m.renderWelcomeReposCol(rightW, innerH, rightStartX, innerStartY)
	}

	borderSt := surfaceStyle(ColorBorder, ColorBg)
	topBorder := borderSt.Render("╭" + strings.Repeat("─", max(0, leftW)) + "┬" + strings.Repeat("─", max(0, rightW)) + "╮")
	bottomBorder := borderSt.Render("╰" + strings.Repeat("─", max(0, leftW)) + "┴" + strings.Repeat("─", max(0, rightW)) + "╯")
	vLine := borderSt.Render("│")

	frameRows := make([]string, 0, frameH)
	frameRows = append(frameRows, topBorder)
	for i := 0; i < innerH; i++ {
		l := padSurface("", leftW, ColorBg)
		if i < len(leftLines) {
			l = leftLines[i]
		}
		r := padSurface("", rightW, ColorBg)
		if i < len(rightLines) {
			r = rightLines[i]
		}
		frameRows = append(frameRows, vLine+l+vLine+r+vLine)
	}
	frameRows = append(frameRows, bottomBorder)

	body := hdrBlock + "\n" + strings.Join(frameRows, "\n")
	leftBrand := "SparkleGit " + AppVersion
	sepBrand := " · "
	rightBrand := "© 2026 Lawnect Inc."
	fullFooterTxt := leftBrand + sepBrand + rightBrand
	footerLine := ""
	footerGHX1, footerGHX2 := -1, -1
	footerCompX1, footerCompX2 := -1, -1
	if lipgloss.Width(fullFooterTxt) <= max(12, containerW-4) {
		footerW := lipgloss.Width(fullFooterTxt)
		padL := max(0, (containerW-footerW)/2)
		padR := max(0, containerW-footerW-padL)
		dimSt := surfaceStyle(ColorTextDim, ColorBg)
		footerLine = dimSt.Render(strings.Repeat(" ", padL)) +
			dimSt.Render(leftBrand) +
			dimSt.Render(sepBrand) +
			dimSt.Render(rightBrand) +
			dimSt.Render(strings.Repeat(" ", padR))
		footerGHX1 = padX + padL
		footerGHX2 = footerGHX1 + lipgloss.Width(leftBrand)
		footerCompX1 = footerGHX2 + lipgloss.Width(sepBrand)
		footerCompX2 = footerCompX1 + lipgloss.Width(rightBrand)
	} else {
		footerLine = placeCenter(
			surfaceStyle(ColorTextDim, ColorBg).Render(truncateText(fullFooterTxt, max(12, containerW-4))),
			containerW,
		)
	}
	canvasH := max(1, h-1)
	telemetryEnabled := m.cfg.IsTelemetryEnabled()
	telLabel := "Anonymous usage stats "
	if m.lang == "ko" {
		telLabel = "익명 이용 통계 "
	}
	telBox := "□"
	telBoxFg := ColorTextMuted
	if telemetryEnabled {
		telBox = "■"
		telBoxFg = ColorGreen
	}
	telFullTxt := telLabel + telBox
	telAvailW := max(12, min(containerW-4, w-2))
	telemetryLine := ""
	telActionX1, telActionX2 := -1, -1
	if w >= 24 && lipgloss.Width(telFullTxt) <= telAvailW {
		telW := lipgloss.Width(telFullTxt)
		padL := max(0, (containerW-telW)/2)
		padR := max(0, containerW-telW-padL)
		dimSt := surfaceStyle(ColorTextDim, ColorBg)
		boxSt := surfaceStyle(telBoxFg, ColorBg).Bold(telemetryEnabled)
		telemetryLine = dimSt.Render(strings.Repeat(" ", padL)) +
			dimSt.Render(telLabel) +
			boxSt.Render(telBox) +
			dimSt.Render(strings.Repeat(" ", padR))
		telActionX1 = padX + padL
		telActionX2 = telActionX1 + telW
	} else if w >= 24 && telAvailW >= 12 {
		telemetryLine = placeCenter(
			surfaceStyle(ColorTextDim, ColorBg).Render(truncateText(telFullTxt, telAvailW)),
			containerW,
		)
	}

	baseRows := padTop + len(headerLines) + len(frameRows)
	footerY := -1
	telemetryY := -1
	if telemetryLine != "" && baseRows+3 <= canvasH {
		footerY = baseRows + 1
		telemetryY = baseRows + 2
		body += "\n" + padSurface("", containerW, ColorBg) + "\n" + footerLine + "\n" + telemetryLine
	} else if telemetryLine != "" && baseRows+2 <= canvasH {
		footerY = baseRows
		telemetryY = baseRows + 1
		body += "\n" + footerLine + "\n" + telemetryLine
	} else if baseRows+1 <= canvasH {
		footerY = baseRows
		body += "\n" + footerLine
	}
	if footerY >= 0 && footerY < canvasH && footerGHX1 >= 0 {
		m.welcome.Hits = append(m.welcome.Hits,
			welcomeHit{X1: footerGHX1, X2: footerGHX2, Y: footerY, Kind: "welcome:footer_gh"},
			welcomeHit{X1: footerCompX1, X2: footerCompX2, Y: footerY, Kind: "welcome:footer_company"},
		)
	}
	if telemetryY >= 0 && telemetryY < canvasH && telActionX1 >= 0 {
		m.welcome.Hits = append(m.welcome.Hits,
			welcomeHit{X1: telActionX1, X2: telActionX2, Y: telemetryY, Kind: "welcome:toggle_telemetry"},
		)
	}

	var outLines []string
	for i := 0; i < padTop; i++ {
		outLines = append(outLines, padSurface("", w, ColorBg))
	}
	leftMargin := surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", max(0, padX)))
	for _, l := range strings.Split(body, "\n") {
		if len(outLines) >= canvasH {
			break
		}
		outLines = append(outLines, padSurface(leftMargin+l, w, ColorBg))
	}
	for len(outLines) < canvasH {
		outLines = append(outLines, padSurface("", w, ColorBg))
	}

	statusBar := m.renderWelcomeStatusBar(w)
	full := strings.Join(outLines[:canvasH], "\n") + "\n" + statusBar

	if m.contextMenu.Open {
		full = m.renderContextMenuOverlay(full)
	}
	if m.modal.Kind != ModalNone {
		return m.renderModalOverlay(full)
	}
	if !m.contextMenu.Open && m.hoverTooltip.Active {
		full = m.renderHoverTooltipOverlay(full)
	}
	return full
}

func (m *App) renderWelcomeActionsCol(width, height, startX, startY int) []string {
	lines := make([]string, 0, height)
	actions := m.welcomeActions()
	m.snapWelcomeActionCursor(actions)

	focused := !m.welcome.BrowseMode && m.welcome.FocusCol == 0
	lines = append(lines, renderPaneHeader(m.tr.WelcomeQuickActions, "", width, focused, ColorBg))
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))

	for i, act := range actions {
		if len(lines) >= height {
			break
		}
		if act.IsDivider {
			lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))
			continue
		}

		isSel := focused && i == m.welcome.ActionCursor
		bg := ColorBg
		fg := ColorText
		valFg := ColorTextMuted
		keyFg := ColorTextDim
		iconFg := ColorBlue
		if act.Key == "r" {
			iconFg = ColorGreen
		} else if act.Key == "t" {
			iconFg = ColorYellow
		} else if act.Key == "l" && m.cfg != nil && m.cfg.GitHub.Username != "" {
			iconFg = ColorGreen
		}
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
			valFg = ColorText
			keyFg = ColorTextMuted
			iconFg = ColorTextBright
		}

		lead := rowStyle(fg, bg, isSel).Render("  ")
		icon := rowStyle(iconFg, bg, isSel).Render(act.Icon + "  ")
		keyStr := rowStyle(keyFg, bg, isSel).Render(" " + act.Key + "  ")

		valStr := ""
		valW := 0
		if act.Value != "" {
			maxVal := max(6, width/3)
			valStr = rowStyle(valFg, bg, isSel).Render(" " + truncateText(act.Value, maxVal))
			valW = lipgloss.Width(valStr)
		}

		labelW := width - lipgloss.Width(lead) - lipgloss.Width(icon) - valW - lipgloss.Width(keyStr)
		if labelW < 6 {
			labelW = 6
		}
		lblStyle := rowStyle(fg, bg, isSel)
		if isSel {
			lblStyle = lblStyle.Bold(true)
		}
		line := lead + icon + lblStyle.Render(padRight(act.Label, labelW)) + valStr + keyStr

		rowY := startY + len(lines)
		m.welcome.Hits = append(m.welcome.Hits, welcomeHit{
			X1:    startX,
			X2:    startX + width,
			Y:     rowY,
			Kind:  "action",
			Index: i,
		})
		lines = append(lines, padRowRight(line, width, bg, isSel))
	}

	for len(lines) < height {
		lines = append(lines, padSurface("", width, ColorBg))
	}
	return lines[:height]
}

func (m *App) renderWelcomeReposCol(width, height, startX, startY int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	items := m.buildWelcomeRepoItems()
	contentW := max(8, width-1)

	focused := m.welcome.FocusCol == 1
	wsTitle := fmt.Sprintf("\ue5ff %s (%d)", shortenHome(filepath.Clean(m.workspaceDir())), len(m.welcome.WorkspaceRepos))
	sortText := " " + m.welcomeSortPillLabel() + " "
	sortPill := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Bold(true).Render(sortText)
	if TransparentMode {
		sortPill = surfaceStyle(ColorBlue, ColorButtonBg).Bold(true).Render(sortText)
	}
	pillW := lipgloss.Width(sortPill)

	tColor := ColorTextBright
	if focused {
		tColor = ColorBlue
	}
	if width > pillW+10 {
		availTitle := max(4, width-pillW-5)
		leftStr := surfaceStyle(tColor, ColorBg).Bold(true).Render("  " + truncateText(wsTitle, availTitle))
		leftW := lipgloss.Width(leftStr)
		gap := max(1, width-leftW-pillW-1)
		pillX := startX + leftW + gap
		m.welcome.Hits = append(m.welcome.Hits, welcomeHit{
			X1:   pillX,
			X2:   pillX + pillW,
			Y:    startY,
			Kind: "welcome:sort_menu",
		})
		hdrRow := leftStr +
			surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", gap)) +
			sortPill +
			surfaceStyle(ColorText, ColorBg).Render(" ")
		lines = append(lines, padSurface(hdrRow, width, ColorBg))
	} else {
		lines = append(lines, renderPaneHeader(wsTitle, "", width, focused, ColorBg))
	}
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))

	listH := max(1, height-2)

	m.welcome.RepoCursor = clamp(m.welcome.RepoCursor, 0, max(0, len(items)-1))
	if m.welcome.SnapRepo {
		if m.welcome.RepoCursor < m.welcome.RepoOffset {
			m.welcome.RepoOffset = m.welcome.RepoCursor
		}
		if m.welcome.RepoCursor >= m.welcome.RepoOffset+listH {
			m.welcome.RepoOffset = m.welcome.RepoCursor - listH + 1
		}
		m.welcome.SnapRepo = false
	}
	maxOff := max(0, len(items)-listH)
	m.welcome.RepoOffset = clamp(m.welcome.RepoOffset, 0, maxOff)

	sb := renderScrollbar(listH, len(items), m.welcome.RepoOffset, listH)

	for r := 0; r < listH; r++ {
		idx := m.welcome.RepoOffset + r
		if idx >= len(items) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[r])
			continue
		}
		item := items[idx]
		if item.IsHeader {
			if item.Label == "" {
				lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(0, contentW)))+sb[r])
				continue
			}
			st := surfaceStyle(ColorTextMuted, ColorBg).Bold(true)
			if strings.HasPrefix(item.Label, "  (") {
				st = surfaceStyle(ColorTextDim, ColorBg)
			}
			lines = append(lines, padSurface(st.Render("  "+truncateText(item.Label, contentW-4)), contentW, ColorBg)+sb[r])
			continue
		}

		isSel := m.welcome.FocusCol == 1 && idx == m.welcome.RepoCursor
		bg := ColorBg
		fg := ColorText
		pathFg := ColorTextDim
		iconFg := ColorGreen
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
			pathFg = ColorTextMuted
			iconFg = ColorGreen
		}

		var icon string
		if item.IsPinned {
			pinColor := ColorYellow
			if isSel {
				pinColor = ColorTextBright
			}
			icon = rowStyle(pinColor, bg, isSel).Bold(true).Render("  ★ ") +
				rowStyle(iconFg, bg, isSel).Render("\ue725 ")
		} else {
			icon = rowStyle(iconFg, bg, isSel).Render("  \ue725 ")
		}

		openBadge := ""
		badgeW := 0
		if item.IsOpen {
			badgeFg := ColorGreen
			if isSel {
				badgeFg = ColorTextBright
			}
			openBadge = rowStyle(badgeFg, bg, isSel).Bold(isSel).Render(" " + m.welcomeOpenBadgeLabel() + " ")
			badgeW = lipgloss.Width(openBadge)
		}

		nameMaxW := max(10, contentW-lipgloss.Width(icon)-badgeW-2)
		if badgeW == 0 {
			nameMaxW = max(12, contentW/2)
		} else if item.SubPath != "" && item.SubPath != item.Label {
			nameMaxW = min(nameMaxW, max(12, (contentW-badgeW)/2))
		}
		namePart := rowStyle(fg, bg, isSel).Bold(isSel).Render(truncateText(item.Label, nameMaxW))
		rem := contentW - lipgloss.Width(icon) - lipgloss.Width(namePart) - badgeW - 4
		pathPart := ""
		if rem > 6 && item.SubPath != "" && item.SubPath != item.Label {
			pathPart = rowStyle(pathFg, bg, isSel).Render("  " + truncateText(item.SubPath, rem))
		}

		leftPart := icon + namePart + pathPart
		rowContent := leftPart
		if badgeW > 0 {
			gap := max(1, contentW-lipgloss.Width(leftPart)-badgeW)
			rowContent = leftPart + rowStyle(fg, bg, isSel).Render(strings.Repeat(" ", gap)) + openBadge
		}

		rowY := startY + 2 + r
		m.welcome.Hits = append(m.welcome.Hits, welcomeHit{
			X1:    startX,
			X2:    startX + contentW,
			Y:     rowY,
			Kind:  "repo",
			Index: idx,
		})
		lines = append(lines, padRowRight(rowContent, contentW, bg, isSel)+sb[r])
	}

	return lines[:height]
}

func (m *App) renderWelcomeBrowserCol(width, height, startX, startY int) []string {
	lines := make([]string, 0, height)
	contentW := max(8, width-1)

	hdrTitle := "\ue5ff " + shortenHome(m.welcome.BrowseDir)
	rightHint := m.tr.WelcomeBrowseHintR
	lines = append(lines, renderPaneHeader(hdrTitle, rightHint, width, true, ColorBg))
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))

	listH := max(1, height-2)

	entries := m.welcome.BrowseEntries
	if len(entries) == 0 {
		lines = append(lines, renderEmptyState(width, listH, "\ue5ff", m.tr.WelcomeNoSubdirs, ColorBg)...)
		return lines[:height]
	}

	m.welcome.BrowseCursor = clamp(m.welcome.BrowseCursor, 0, len(entries)-1)
	if m.welcome.SnapBrowse {
		if m.welcome.BrowseCursor < m.welcome.BrowseOffset {
			m.welcome.BrowseOffset = m.welcome.BrowseCursor
		}
		if m.welcome.BrowseCursor >= m.welcome.BrowseOffset+listH {
			m.welcome.BrowseOffset = m.welcome.BrowseCursor - listH + 1
		}
		m.welcome.SnapBrowse = false
	}
	maxOff := max(0, len(entries)-listH)
	m.welcome.BrowseOffset = clamp(m.welcome.BrowseOffset, 0, maxOff)

	sb := renderScrollbar(listH, len(entries), m.welcome.BrowseOffset, listH)

	for r := 0; r < listH; r++ {
		idx := m.welcome.BrowseOffset + r
		if idx >= len(entries) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[r])
			continue
		}
		e := entries[idx]
		isSel := idx == m.welcome.BrowseCursor
		bg := ColorBg
		fg := ColorText
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
		}

		icon := "  \ue5ff "
		iconFg := ColorBlue
		if e.IsParent {
			icon = "  ↩ "
			iconFg = ColorTextMuted
		} else if e.IsGitRepo {
			icon = "  \ue725 "
			iconFg = ColorGreen
		}

		badge := ""
		badgeW := 0
		if e.IsGitRepo {
			badge = StyleBadgeBranch.Render(" git ")
			badgeW = lipgloss.Width(badge) + 2
		}

		nameAvail := contentW - 5 - badgeW
		if nameAvail < 6 {
			nameAvail = 6
		}
		nameStr := rowStyle(fg, bg, isSel).Bold(isSel).Render(padRight(e.Name, nameAvail))
		line := rowStyle(iconFg, bg, isSel).Bold(e.IsGitRepo).Render(icon) + nameStr
		if badge != "" {
			line += rowStyle(fg, bg, isSel).Render(" ") + badge
		}

		rowY := startY + 2 + r
		m.welcome.Hits = append(m.welcome.Hits, welcomeHit{
			X1:    startX,
			X2:    startX + contentW,
			Y:     rowY,
			Kind:  "browse",
			Index: idx,
		})
		lines = append(lines, padRowRight(line, contentW, bg, isSel)+sb[r])
	}

	return lines[:height]
}

func (m *App) renderWelcomeStatusBar(width int) string {
	return m.formatStatusBar(width, " ✦ ", m.tr.WelcomeFooterShort)
}

func shortenHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
