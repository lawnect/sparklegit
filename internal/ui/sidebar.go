package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/papership/sparklegit/internal/git"
)

type sidebarMode int

const (
	sidebarModeGit sidebarMode = iota
	sidebarModeFiles
)

type sidebarItemKind int

const (
	sbLocalChanges sidebarItemKind = iota
	sbAllCommits
	sbPullRequests
	sbIssues
	sbSectionHeader
	sbBranch
	sbBranchFolder
	sbRemote
	sbTag
	sbStash
	sbSubmodule
	sbEmptyHint
	sbSpacer
)

type sidebarItem struct {
	Kind      sidebarItemKind
	Label     string
	Value     string
	Hash      string
	Section   string
	IsCurrent bool
	StashIdx  int
	Count     int
	HasCount  bool
	Depth     int
	FolderKey string
	Collapsed bool
	Ahead     int
	Behind    int
}

type sidebarState struct {
	Mode    sidebarMode
	SegHits []hitRegion

	// Active sub-pane inside Git mode: 0 = Nav, 1 = Middle (Branches/Remotes), 2 = Lower (Tags/Stashes/Submodules)
	ActivePane int
	NavCursor  int
	NavItems   []sidebarItem

	// Middle pane: 0 = Branches, 1 = Remotes
	RefsTopTab            int
	TopItems              []sidebarItem
	TopCursor             int
	TopOffset             int
	TopSnap               bool
	TopTabHits            []hitRegion
	BranchFolderCollapsed map[string]bool

	// Lower pane: 0 = Tags, 1 = Stashes, 2 = Submodules
	RefsBotTab      int
	BotItems        []sidebarItem
	BotCursor       int
	BotOffset       int
	BotSnap         bool
	BotTabHits      []hitRegion
	TagCIHits       []ciIconHit
	SyncHits        []hitRegion
	SyncIconOnly    bool
	TopTabsIconOnly bool
	BotTabsIconOnly bool

	// Adjustable split height for Middle pane (0 = auto 50%)
	MidHeight   int
	PanesAvailH int

	// Computed row coordinates relative to sidebar top (Y=6)
	SyncTopY    int
	SyncBotY    int
	SegDivY     int
	SegY        int
	HeaderH     int
	NavTopY     int
	NavH        int
	NavDivY     int
	TopTabY     int
	TopListY    int
	TopListH    int
	SplitDivY   int
	BotTabY     int
	BotListY    int
	BotListH    int
	FilterHitY1 int
	FilterHitY2 int

	Filter textinput.Model

	LastClickPane int
	LastClickIdx  int
	LastClickTime time.Time

	itemsDirty      bool
	lastActiveView  MainViewKind
	lastLang        string
	lastTopTab      int
	lastBotTab      int
	lastStatusCount int
	lastBranchCount int
	lastRemoteCount int
	lastTagCount    int
	lastStashCount  int
	lastSubCount    int
	lastPRCount     int
	lastIssueCount  int
	lastTagFilter   string
	lastRepoLoaded  bool
	lastRefsSig     uint64
}

func newSidebarState() sidebarState {
	ti := newUnifiedTextInput()
	ti.Prompt = "⌕ "
	ti.CharLimit = 80
	ti.Width = 22
	return sidebarState{
		ActivePane:            0,
		NavCursor:             1, // default to All Commits
		BranchFolderCollapsed: make(map[string]bool),
		Filter:                ti,
		SyncTopY:      -1,
		SyncBotY:      -1,
		SegDivY:       -1,
		SegY:          -1,
		HeaderH:       0,
		NavTopY:       -1,
		NavDivY:       -1,
		TopTabY:       -1,
		TopListY:      -1,
		SplitDivY:     -1,
		BotTabY:       -1,
		BotListY:      -1,
		FilterHitY1:   -1,
		FilterHitY2:   -1,
		LastClickPane: -1,
		LastClickIdx:  -1,
		itemsDirty:    true,
	}
}

func (m *App) invalidateSidebarItems() {
	m.sidebar.itemsDirty = true
}

func (m *App) isBranchFolderCollapsed(key string) bool {
	if m.sidebar.BranchFolderCollapsed == nil {
		return false
	}
	return m.sidebar.BranchFolderCollapsed[key]
}

func (m *App) setBranchFolderCollapsed(key string, collapsed bool) {
	if key == "" {
		return
	}
	if m.sidebar.BranchFolderCollapsed == nil {
		m.sidebar.BranchFolderCollapsed = make(map[string]bool)
	}
	if collapsed {
		m.sidebar.BranchFolderCollapsed[key] = true
	} else {
		delete(m.sidebar.BranchFolderCollapsed, key)
	}
}

func (m *App) toggleBranchFolderCollapsed(key string) {
	m.setBranchFolderCollapsed(key, !m.isBranchFolderCollapsed(key))
}

func computeSidebarRefsSig(branches []git.Branch, remotes []git.Remote) uint64 {
	var h uint64 = 14695981039346656037
	mix := func(s string) {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211
		}
		h ^= 0xff
		h *= 1099511628211
	}
	mixInt := func(v int) {
		h ^= uint64(v)
		h *= 1099511628211
	}
	for _, b := range branches {
		mix(b.Name)
		mix(b.LastHash)
		if b.IsHead {
			mixInt(1)
		} else {
			mixInt(0)
		}
		mixInt(b.Ahead)
		mixInt(b.Behind)
	}
	for _, r := range remotes {
		mix(r.Name)
		for _, br := range r.Branches {
			mix(br)
		}
	}
	return h
}

type branchTreeLeaf struct {
	relName  string
	fullName string
	hash     string
	isHead   bool
	ahead    int
	behind   int
	isRemote bool
}

type branchTreeNode struct {
	name       string
	folderPath string
	folders    map[string]*branchTreeNode
	folderList []*branchTreeNode
	leaves     []branchLeafEntry
	leafCount  int
}

type branchLeafEntry struct {
	leafName string
	leaf     branchTreeLeaf
}

func splitBranchSegments(name string) []string {
	raw := strings.Split(name, "/")
	parts := make([]string, 0, len(raw))
	for _, p := range raw {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 && name != "" {
		return []string{name}
	}
	return parts
}

func buildBranchTreeItems(
	leaves []branchTreeLeaf,
	keyPrefix string,
	baseDepth int,
	filterQuery string,
	collapsedMap map[string]bool,
) []sidebarItem {
	q := strings.ToLower(strings.TrimSpace(filterQuery))
	forceExpand := q != ""

	root := &branchTreeNode{
		folders: make(map[string]*branchTreeNode),
	}

	for _, lf := range leaves {
		if q != "" && !strings.Contains(strings.ToLower(lf.fullName), q) {
			continue
		}
		parts := splitBranchSegments(lf.relName)
		if len(parts) == 0 {
			continue
		}
		cur := root
		cur.leafCount++
		var acc strings.Builder
		for i := 0; i < len(parts)-1; i++ {
			seg := parts[i]
			if acc.Len() > 0 {
				acc.WriteByte('/')
			}
			acc.WriteString(seg)
			child, ok := cur.folders[seg]
			if !ok {
				child = &branchTreeNode{
					name:       seg,
					folderPath: acc.String(),
					folders:    make(map[string]*branchTreeNode),
				}
				cur.folders[seg] = child
				cur.folderList = append(cur.folderList, child)
			}
			child.leafCount++
			cur = child
		}
		cur.leaves = append(cur.leaves, branchLeafEntry{
			leafName: parts[len(parts)-1],
			leaf:     lf,
		})
	}

	var sortTree func(n *branchTreeNode)
	sortTree = func(n *branchTreeNode) {
		sort.SliceStable(n.folderList, func(i, j int) bool {
			li, lj := strings.ToLower(n.folderList[i].name), strings.ToLower(n.folderList[j].name)
			if li != lj {
				return li < lj
			}
			return n.folderList[i].name < n.folderList[j].name
		})
		sort.SliceStable(n.leaves, func(i, j int) bool {
			li, lj := strings.ToLower(n.leaves[i].leafName), strings.ToLower(n.leaves[j].leafName)
			if li != lj {
				return li < lj
			}
			if n.leaves[i].leafName != n.leaves[j].leafName {
				return n.leaves[i].leafName < n.leaves[j].leafName
			}
			return n.leaves[i].leaf.fullName < n.leaves[j].leaf.fullName
		})
		for _, ch := range n.folderList {
			sortTree(ch)
		}
	}
	sortTree(root)

	out := make([]sidebarItem, 0, root.leafCount+len(root.folderList))
	var flatten func(n *branchTreeNode, depth int)
	flatten = func(n *branchTreeNode, depth int) {
		for _, ch := range n.folderList {
			key := keyPrefix + ch.folderPath
			collapsed := !forceExpand && collapsedMap != nil && collapsedMap[key]
			out = append(out, sidebarItem{
				Kind:      sbBranchFolder,
				Label:     ch.name,
				Value:     ch.folderPath,
				FolderKey: key,
				Collapsed: collapsed,
				Count:     ch.leafCount,
				HasCount:  true,
				Depth:     depth,
			})
			if !collapsed {
				flatten(ch, depth+1)
			}
		}
		for _, entry := range n.leaves {
			lf := entry.leaf
			kind := sbBranch
			if lf.isRemote {
				kind = sbRemote
			}
			out = append(out, sidebarItem{
				Kind:      kind,
				Label:     entry.leafName,
				Value:     lf.fullName,
				Hash:      lf.hash,
				IsCurrent: lf.isHead,
				Depth:     depth,
				Ahead:     lf.ahead,
				Behind:    lf.behind,
			})
		}
	}
	flatten(root, baseDepth)
	return out
}

func formatAheadBehind(ahead, behind int) string {
	if ahead <= 0 && behind <= 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteByte(' ')
	if ahead > 0 {
		fmt.Fprintf(&sb, "↑%d", ahead)
	}
	if behind > 0 {
		fmt.Fprintf(&sb, "↓%d", behind)
	}
	return sb.String()
}

func (m *App) rebuildSidebarItems() {
	s := &m.sidebar
	refsSig := computeSidebarRefsSig(m.branches, m.remotes)
	if !s.itemsDirty &&
		s.lastActiveView == m.activeView &&
		s.lastLang == m.tr.Lang &&
		s.lastTopTab == s.RefsTopTab &&
		s.lastBotTab == s.RefsBotTab &&
		s.lastStatusCount == len(m.statusFiles) &&
		s.lastBranchCount == len(m.branches) &&
		s.lastRemoteCount == len(m.remotes) &&
		s.lastTagCount == len(m.tags) &&
		s.lastStashCount == len(m.stashes) &&
		s.lastSubCount == len(m.submodules) &&
		s.lastPRCount == len(m.prs) &&
		s.lastIssueCount == len(m.issues) &&
		s.lastTagFilter == s.Filter.Value() &&
		s.lastRepoLoaded == m.repoDataLoaded &&
		s.lastRefsSig == refsSig {
		return
	}
	// 1. Top Nav Views
	changeCount := len(m.statusFiles)
	hasGH := m.ghClient != nil && m.repoInfo != nil && m.repoInfo.GitHubOwner != ""
	m.sidebar.NavItems = []sidebarItem{
		{Kind: sbAllCommits, Label: "≡ " + m.tr.AllCommits, IsCurrent: m.activeView == ViewCommits},
		{Kind: sbLocalChanges, Label: "± " + m.tr.LocalChanges, IsCurrent: m.activeView == ViewLocalChanges, Count: changeCount, HasCount: true},
		{Kind: sbPullRequests, Label: "⇄ " + m.tr.PullRequests, IsCurrent: m.activeView == ViewPullRequests, Count: len(m.prs), HasCount: len(m.prs) > 0 || hasGH},
		{Kind: sbIssues, Label: "⊙ " + m.tr.Issues, IsCurrent: m.activeView == ViewIssues, Count: len(m.issues), HasCount: len(m.issues) > 0 || hasGH},
	}
	m.sidebar.NavCursor = clamp(m.sidebar.NavCursor, 0, len(m.sidebar.NavItems)-1)

	// 2. Middle Pane Items (Branches | Remotes)
	top := make([]sidebarItem, 0, 24)
	if m.sidebar.RefsTopTab == 0 {
		if len(m.branches) == 0 {
			if m.repoDataLoaded {
				top = append(top, sidebarItem{Kind: sbEmptyHint, Label: m.tr.EmptyBranches, Value: "\ue725"})
			}
		} else {
			leaves := make([]branchTreeLeaf, 0, len(m.branches))
			for _, b := range m.branches {
				leaves = append(leaves, branchTreeLeaf{
					relName:  b.Name,
					fullName: b.Name,
					hash:     b.LastHash,
					isHead:   b.IsHead,
					ahead:    b.Ahead,
					behind:   b.Behind,
				})
			}
			top = append(top, buildBranchTreeItems(leaves, "local:", 0, "", m.sidebar.BranchFolderCollapsed)...)
		}
	} else {
		if len(m.remotes) == 0 {
			if m.repoDataLoaded {
				top = append(top, sidebarItem{Kind: sbEmptyHint, Label: m.tr.EmptyRemotes, Value: "⇄"})
			}
		} else {
			for _, r := range m.remotes {
				top = append(top, sidebarItem{
					Kind:  sbRemote,
					Label: "☁ " + r.Name,
					Value: "",
				})
				leaves := make([]branchTreeLeaf, 0, len(r.Branches))
				for _, br := range r.Branches {
					relBr := strings.TrimPrefix(br, r.Name+"/")
					fullRef := r.Name + "/" + relBr
					leaves = append(leaves, branchTreeLeaf{
						relName:  relBr,
						fullName: fullRef,
						isRemote: true,
					})
				}
				top = append(top, buildBranchTreeItems(leaves, "remote:"+r.Name+":", 1, "", m.sidebar.BranchFolderCollapsed)...)
			}
		}
	}
	m.sidebar.TopItems = top
	if len(top) == 0 {
		m.sidebar.TopCursor = 0
	} else {
		m.sidebar.TopCursor = clamp(m.sidebar.TopCursor, 0, len(top)-1)
	}

	// 3. Lower Pane Items (Tags | Stashes | Submodules)
	bot := make([]sidebarItem, 0, 24)
	switch m.sidebar.RefsBotTab {
	case 0:
		if len(m.tags) == 0 {
			if m.repoDataLoaded {
				bot = append(bot, sidebarItem{Kind: sbEmptyHint, Label: m.tr.EmptyTags, Value: "◇"})
			}
		} else {
			tagQuery := strings.ToLower(strings.TrimSpace(m.sidebar.Filter.Value()))
			for _, t := range m.tags {
				if tagQuery != "" && !strings.Contains(strings.ToLower(t.Name), tagQuery) {
					continue
				}
				bot = append(bot, sidebarItem{
					Kind:  sbTag,
					Label: "◇ " + t.Name,
					Value: t.Name,
					Hash:  t.Hash,
				})
			}
			if len(bot) == 0 && tagQuery != "" {
				bot = append(bot, sidebarItem{Kind: sbEmptyHint, Label: fmt.Sprintf(m.tr.NoMatch, m.sidebar.Filter.Value()), Value: "◇"})
			}
		}
	case 1:
		if len(m.stashes) == 0 {
			if m.repoDataLoaded {
				bot = append(bot, sidebarItem{Kind: sbEmptyHint, Label: m.tr.EmptyStashes, Value: "◫"})
			}
		} else {
			for _, st := range m.stashes {
				msg := st.Message
				if msg == "" {
					msg = fmt.Sprintf("stash@{%d}", st.Index)
				}
				bot = append(bot, sidebarItem{
					Kind:     sbStash,
					Label:    "◫ " + msg,
					Value:    msg,
					StashIdx: st.Index,
				})
			}
		}
	case 2:
		if len(m.submodules) == 0 {
			if m.repoDataLoaded {
				bot = append(bot, sidebarItem{Kind: sbEmptyHint, Label: m.tr.EmptySubmodule, Value: "▣"})
			}
		} else {
			for _, sm := range m.submodules {
				bot = append(bot, sidebarItem{
					Kind:  sbSubmodule,
					Label: "▣ " + sm.Path,
					Value: sm.Path,
				})
			}
		}
	}
	m.sidebar.BotItems = bot
	if len(bot) == 0 {
		m.sidebar.BotCursor = 0
	} else {
		m.sidebar.BotCursor = clamp(m.sidebar.BotCursor, 0, len(bot)-1)
	}
	s.itemsDirty = false
	s.lastActiveView = m.activeView
	s.lastLang = m.tr.Lang
	s.lastTopTab = s.RefsTopTab
	s.lastBotTab = s.RefsBotTab
	s.lastStatusCount = len(m.statusFiles)
	s.lastBranchCount = len(m.branches)
	s.lastRemoteCount = len(m.remotes)
	s.lastTagCount = len(m.tags)
	s.lastStashCount = len(m.stashes)
	s.lastSubCount = len(m.submodules)
	s.lastPRCount = len(m.prs)
	s.lastIssueCount = len(m.issues)
	s.lastTagFilter = s.Filter.Value()
	s.lastRepoLoaded = m.repoDataLoaded
	s.lastRefsSig = refsSig
}

func hitFromRegions(hits []hitRegion, x int) string {
	for _, h := range hits {
		if x >= h.X1 && x < h.X2 {
			return h.ID
		}
	}
	return ""
}

func (s *sidebarState) hitSync(x int) string {
	return hitFromRegions(s.SyncHits, x)
}

func (s *sidebarState) hitSegment(x int) string {
	return hitFromRegions(s.SegHits, x)
}

func (s *sidebarState) hitTopTab(x int) string {
	return hitFromRegions(s.TopTabHits, x)
}

func (s *sidebarState) hitBotTab(x int) string {
	return hitFromRegions(s.BotTabHits, x)
}

func (m *App) renderSidebarSyncBar(width int) string {
	return strings.Join(m.renderSidebarSyncRows(width), "\n")
}

func (m *App) renderSidebarSyncRows(width int) []string {
	m.sidebar.SyncHits = m.sidebar.SyncHits[:0]
	outerPadW := 1
	if width < 14 {
		outerPadW = 0
	}
	boxW := max(7, width-outerPadW*2)
	usable := max(3, boxW-4) // │ + w0 + │ + w1 + │ + w2 + │
	w0 := usable / 3
	w1 := usable / 3
	w2 := max(1, usable-w0-w1)
	widths := []int{w0, w1, w2}

	specs := []struct {
		id     string
		action string
		icon   string
		label  string
	}{
		{"sb:fetch", "fetch", "↓", m.tr.BtnFetch},
		{"sb:pull", "pull", "↙", m.tr.BtnPull},
		{"sb:push", "push", "↗", m.tr.BtnPush},
	}

	allFullFit := true
	for i, sp := range specs {
		fullW := lipgloss.Width(sp.icon) + 1 + lipgloss.Width(sp.label)
		if widths[i] < fullW+2 {
			allFullFit = false
			break
		}
	}
	m.sidebar.SyncIconOnly = !allFullFit

	bSt := surfaceStyle(ColorBorderActive, ColorSidebarBg)
	div := lipgloss.NewStyle().Background(ColorDiffHunkBg).Foreground(ColorBorderActive).Render("│")
	parts := make([]string, len(specs))
	curX := outerPadW + 1
	for i, sp := range specs {
		cw := widths[i]
		spinning := m.busy && m.busyAction == sp.action
		var iconStyled string
		if spinning {
			iconStyled = paintSolidBg(lipgloss.NewStyle().Background(ColorDiffHunkBg).Foreground(ColorBlue).Bold(true).Render(m.spinner.View()), ColorDiffHunkBg)
		} else {
			iconStyled = lipgloss.NewStyle().Background(ColorDiffHunkBg).Foreground(ColorBlue).Bold(true).Render(sp.icon)
		}

		cell := iconStyled
		if allFullFit {
			cell = iconStyled + lipgloss.NewStyle().Background(ColorDiffHunkBg).Foreground(ColorTextBright).Bold(true).Render(" "+sp.label)
		}
		cellW := lipgloss.Width(cell)
		padL := max(0, (cw-cellW)/2)
		padR := max(0, cw-cellW-padL)
		parts[i] = lipgloss.NewStyle().Background(ColorDiffHunkBg).Render(strings.Repeat(" ", padL)) +
			cell +
			lipgloss.NewStyle().Background(ColorDiffHunkBg).Render(strings.Repeat(" ", padR))
		x1 := curX
		x2 := curX + cw
		if i == 0 {
			x1 = outerPadW
		}
		if i == len(specs)-1 {
			x2 = width - outerPadW
		}
		m.sidebar.SyncHits = append(m.sidebar.SyncHits, hitRegion{
			X1: x1,
			X2: x2,
			ID: sp.id,
		})
		curX += cw + 1
	}

	leadPad := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", outerPadW))
	topLine := leadPad + bSt.Render("╭"+strings.Repeat("─", w0)+"┬"+strings.Repeat("─", w1)+"┬"+strings.Repeat("─", w2)+"╮")
	midLine := leadPad + bSt.Render("│") + strings.Join(parts, div) + bSt.Render("│")
	botLine := leadPad + bSt.Render("╰"+strings.Repeat("─", w0)+"┴"+strings.Repeat("─", w1)+"┴"+strings.Repeat("─", w2)+"╯")
	return []string{
		padSurface(topLine, width, ColorSidebarBg),
		padSurface(midLine, width, ColorSidebarBg),
		padSurface(botLine, width, ColorSidebarBg),
	}
}

func (m *App) renderSidebarSegmentBar(width int) string {
	m.sidebar.SegHits = m.sidebar.SegHits[:0]
	segTotal := max(10, width-2)
	segW := max(5, (segTotal-1)/2)
	rightSegW := max(5, segTotal-segW-1)

	renderSeg := func(id, label string, w int, active bool) string {
		txt := centerText(truncateText(label, max(2, w-2)), w)
		if active {
			return lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Render(txt)
		}
		return surfaceStyle(ColorTextMuted, ColorSidebarBg).Render(txt)
	}

	gitSeg := renderSeg("seg:git", "\ue725 "+m.tr.SidebarTabGit, segW, m.sidebar.Mode == sidebarModeGit)
	filesSeg := renderSeg("seg:files", "\ue5ff "+m.tr.SidebarTabFiles, rightSegW, m.sidebar.Mode == sidebarModeFiles)

	gW := lipgloss.Width(gitSeg)
	fW := lipgloss.Width(filesSeg)
	m.sidebar.SegHits = append(m.sidebar.SegHits,
		hitRegion{X1: 1, X2: 1 + gW, ID: "seg:git"},
		hitRegion{X1: 1 + gW + 1, X2: 1 + gW + 1 + fW, ID: "seg:files"},
	)

	pad := surfaceStyle(ColorTextMuted, ColorSidebarBg).Render(" ")
	return padSurface(pad+gitSeg+pad+filesSeg, width, ColorSidebarBg)
}

func centerText(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w >= width {
		return truncateText(s, width)
	}
	left := max(0, (width-w)/2)
	right := max(0, width-w-left)
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

func (m *App) renderSidebarFilesSearchHeader(width, startY int) []string {
	m.filesView.SearchBoxY1 = startY
	m.filesView.SearchBoxY2 = startY + 3
	m.filesView.SearchClearHit = hitRegion{}
	m.filesView.SearchModeRowY = startY + 3
	m.filesView.SearchModeHits = m.filesView.SearchModeHits[:0]
	m.filesView.SearchOptsHit = hitRegion{}

	if m.filesView.SearchMode == fileSearchGrep {
		m.filesView.SearchInput.Placeholder = m.filesSearchText("placeholder_grep")
	} else {
		m.filesView.SearchInput.Placeholder = m.filesSearchText("placeholder_name")
	}
	m.filesView.SearchInput.Prompt = "⌕ "

	boxInnerW := max(6, width-4)
	showClear := m.filesView.SearchInput.Value() != ""
	clearStr := ""
	clearW := 0
	if showClear {
		inputBg := ColorBg
		if TransparentMode {
			inputBg = ""
		}
		if TransparentMode {
			clearStr = lipgloss.NewStyle().Foreground(ColorTextMuted).Render(" × ")
		} else {
			clearStr = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextMuted).Render(" × ")
		}
		clearW = lipgloss.Width(clearStr)
	}
	m.filesView.SearchInput.Width = max(4, boxInnerW-4-clearW)

	bColor := ColorBorder
	if m.filesView.SearchInput.Focused() {
		bColor = ColorBorderActive
	}

	var box string
	if TransparentMode {
		m.filesView.SearchInput.PromptStyle = surfaceStyle(ColorBlue, ColorSidebarBg).Bold(true)
		m.filesView.SearchInput.TextStyle = surfaceStyle(ColorTextBright, ColorSidebarBg)
		m.filesView.SearchInput.PlaceholderStyle = surfaceStyle(ColorTextMuted, ColorSidebarBg)
		m.filesView.SearchInput.Cursor.Style = surfaceStyle(ColorTextBright, ColorSidebarBg)
		inner := padStyledRight(" "+m.filesView.SearchInput.View(), max(1, boxInnerW-clearW), "") + clearStr
		box = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(bColor).
			Width(boxInnerW).
			Render(inner)
	} else {
		inputBg := ColorBg
		m.filesView.SearchInput.PromptStyle = lipgloss.NewStyle().Background(inputBg).Foreground(ColorBlue).Bold(true)
		m.filesView.SearchInput.TextStyle = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextBright)
		m.filesView.SearchInput.PlaceholderStyle = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextMuted)
		m.filesView.SearchInput.Cursor.Style = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextBright)
		inner := padStyledRight(paintSolidBg(" "+m.filesView.SearchInput.View(), inputBg), max(1, boxInnerW-clearW), inputBg) + clearStr
		box = lipgloss.NewStyle().
			Background(inputBg).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(bColor).
			BorderBackground(ColorSidebarBg).
			Width(boxInnerW).
			Render(inner)
	}

	raw := strings.Split(box, "\n")
	out := make([]string, 0, len(raw)+2)
	lead := surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
	for _, bl := range raw {
		out = append(out, padSurface(lead+bl, width, ColorSidebarBg))
	}
	if showClear {
		// lead(1) + border(1) + (boxInnerW - clearW)
		cx1 := 2 + max(1, boxInnerW-clearW)
		m.filesView.SearchClearHit = hitRegion{
			X1: cx1,
			X2: cx1 + clearW,
			ID: "files:search_clear",
		}
	}

	// Compact mode toggle row: [ 파일명 │ 본문 ] ... [ ▾ ]
	hasOpts := m.filesView.SearchRegex || m.filesView.SearchCaseSensitive || m.filesView.SearchIncludeHidden
	optsFg := ColorTextMuted
	if hasOpts {
		optsFg = ColorBlue
	}
	optsBtn := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(optsFg).Bold(hasOpts).Render(" ▾ ")
	optsW := lipgloss.Width(optsBtn)

	nameLbl := m.filesSearchText("mode_name")
	grepLbl := m.filesSearchText("mode_grep")
	renderModeBtn := func(lbl string, active bool) string {
		if active {
			return lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorTextBright).Bold(true).Render(" " + lbl + " ")
		}
		return surfaceStyle(ColorTextMuted, ColorSidebarBg).Render(" " + lbl + " ")
	}
	nameBtn := renderModeBtn(nameLbl, m.filesView.SearchMode == fileSearchName)
	grepBtn := renderModeBtn(grepLbl, m.filesView.SearchMode == fileSearchGrep)
	sep := surfaceStyle(ColorBorder, ColorSidebarBg).Render("│")
	modeLeft := surfaceStyle(ColorText, ColorSidebarBg).Render(" ") + nameBtn + sep + grepBtn
	modeLeftW := lipgloss.Width(modeLeft)
	nameW := lipgloss.Width(nameBtn)
	sepW := lipgloss.Width(sep)
	grepW := lipgloss.Width(grepBtn)
	m.filesView.SearchModeHits = append(m.filesView.SearchModeHits,
		hitRegion{X1: 1, X2: 1 + nameW, ID: "files:mode:name"},
		hitRegion{X1: 1 + nameW + sepW, X2: 1 + nameW + sepW + grepW, ID: "files:mode:grep"},
	)

	rightMargin := 1
	gap := max(1, width-rightMargin-modeLeftW-optsW)
	optsX := modeLeftW + gap
	m.filesView.SearchOptsHit = hitRegion{X1: optsX, X2: optsX + optsW, ID: "files:search_opts"}
	modeRow := modeLeft + surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", gap)) + optsBtn
	out = append(out, padSurface(modeRow, width, ColorSidebarBg))
	out = append(out, surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("╌", max(1, width))))
	return out
}

func (m *App) renderSidebarFilesBody(width, listH int, focused bool) []string {
	if m.filesSearchActive() {
		return m.renderSidebarFileSearchResults(width, listH, focused)
	}
	m.rebuildFileExplorer()
	contentW := max(4, width-2)
	entries := m.filesView.Entries
	if len(entries) == 0 {
		if !m.repoDataLoaded {
			if m.showRepoSpinner {
				return renderCenteredSpinner(width, listH, m.spinner.View(), ColorSidebarBg)
			}
			out := make([]string, listH)
			for i := range out {
				out[i] = padSurface("", width, ColorSidebarBg)
			}
			return out
		}
		return renderEmptyState(width, listH, "\ue5ff", m.emptyStateText("no_repo_files"), ColorSidebarBg)
	}

	// Build git status lookup map
	statusMap := make(map[string]string, len(m.statusFiles))
	for _, f := range m.statusFiles {
		code := f.WorkStatus
		if f.Staged {
			code = f.IndexStatus
		}
		if f.Untracked {
			code = "?"
		}
		if strings.TrimSpace(code) == "" {
			code = "M"
		}
		statusMap[filepath.ToSlash(f.Path)] = code
	}

	m.filesView.Cursor = clamp(m.filesView.Cursor, 0, len(entries)-1)
	if m.filesView.SnapToCursor {
		if m.filesView.Cursor < m.filesView.Offset {
			m.filesView.Offset = m.filesView.Cursor
		}
		if m.filesView.Cursor >= m.filesView.Offset+listH {
			m.filesView.Offset = m.filesView.Cursor - listH + 1
		}
		m.filesView.SnapToCursor = false
	}
	maxOff := max(0, len(entries)-listH)
	m.filesView.Offset = clamp(m.filesView.Offset, 0, maxOff)

	sb := renderThinScrollbarOn(listH, len(entries), m.filesView.Offset, listH, ColorSidebarBg)
	sbGap := padSurface(" ", 1, ColorSidebarBg)
	out := make([]string, 0, listH)
	for r := 0; r < listH; r++ {
		idx := m.filesView.Offset + r
		if idx >= len(entries) {
			out = append(out, padSurface("", contentW, ColorSidebarBg)+sb[r]+sbGap)
			continue
		}
		e := entries[idx]
		isSel := idx == m.filesView.Cursor
		mutedEntry := isMutedTreeEntry(e.Name)
		bg := ColorSidebarBg
		fg := ColorText
		if mutedEntry {
			fg = ColorTextDim
		}
		if isSel {
			if focused {
				bg = ColorSelectionDim
			} else {
				bg = ColorButtonBg
			}
			fg = ColorTextBright
		}

		var icon string
		var iconFg lipgloss.Color
		if e.IsDir {
			if m.filesView.Expanded[e.RelPath] {
				icon = "\ue5fe "
			} else {
				icon = "\ue5ff "
			}
			iconFg = ColorBlue
			if mutedEntry && !isSel {
				iconFg = ColorTextDim
			}
		} else {
			icon, iconFg = fileTypeGlyph(e.Name)
			if mutedEntry && !isSel && iconFg == ColorRed {
				iconFg = ColorTextDim
			}
		}

		stCode := statusMap[e.RelPath]
		stPart := ""
		stW := 0
		if stCode != "" {
			stStyle := statusBadgeStyle(stCode)
			if isSel || !TransparentMode {
				stStyle = stStyle.Background(bg)
			}
			stPart = stStyle.Render(stCode) + rowStyle(fg, bg, isSel).Render(" ")
			stW = 2
		}

		prefix := rowStyle(ColorBorder, bg, isSel).Render(" " + e.TreePrefix)
		iconStr := rowStyle(iconFg, bg, isSel).Bold(e.IsDir).Render(icon)
		nameAvail := contentW - lipgloss.Width(prefix) - lipgloss.Width(iconStr) - stW
		if nameAvail < 4 {
			nameAvail = 4
		}
		nameFg := fg
		if e.IsDir && !isSel && !mutedEntry {
			nameFg = ColorTextBright
		}
		nameStr := rowStyle(nameFg, bg, isSel).Bold(e.IsDir && !mutedEntry).Render(padRight(e.Name, nameAvail))
		out = append(out, padRowRight(prefix+iconStr+stPart+nameStr, contentW, bg, isSel)+sb[r]+sbGap)
	}
	return out
}

func (m *App) renderSidebarFileSearchResults(width, listH int, focused bool) []string {
	if m.filesView.SearchLoading {
		return renderCenteredSpinner(width, listH, m.spinner.View(), ColorSidebarBg)
	}
	if m.filesView.SearchToolMissing {
		return renderEmptyState(width, listH, "⌕", m.filesSearchText("missing_grep_tool"), ColorSidebarBg)
	}
	results := m.filesView.SearchResults
	if len(results) == 0 {
		q := strings.TrimSpace(m.filesView.SearchInput.Value())
		return renderEmptyState(width, listH, "⌕", fmt.Sprintf(m.tr.NoMatch, q), ColorSidebarBg)
	}

	contentW := max(4, width-2)
	m.filesView.SearchCursor = clamp(m.filesView.SearchCursor, 0, len(results)-1)
	if m.filesView.SearchSnap {
		if m.filesView.SearchCursor < m.filesView.SearchOffset {
			m.filesView.SearchOffset = m.filesView.SearchCursor
		}
		if m.filesView.SearchCursor >= m.filesView.SearchOffset+listH {
			m.filesView.SearchOffset = m.filesView.SearchCursor - listH + 1
		}
		m.filesView.SearchSnap = false
	}
	maxOff := max(0, len(results)-listH)
	m.filesView.SearchOffset = clamp(m.filesView.SearchOffset, 0, maxOff)

	sb := renderThinScrollbarOn(listH, len(results), m.filesView.SearchOffset, listH, ColorSidebarBg)
	sbGap := padSurface(" ", 1, ColorSidebarBg)
	out := make([]string, 0, listH)
	for r := 0; r < listH; r++ {
		idx := m.filesView.SearchOffset + r
		if idx >= len(results) {
			out = append(out, padSurface("", contentW, ColorSidebarBg)+sb[r]+sbGap)
			continue
		}
		res := results[idx]
		isSel := idx == m.filesView.SearchCursor
		bg := ColorSidebarBg
		fg := ColorText
		if isSel {
			if focused {
				bg = ColorSelectionDim
			} else {
				bg = ColorButtonBg
			}
			fg = ColorTextBright
		}
		icon, iconFg := fileTypeGlyph(filepath.Base(res.RelPath))
		lead := rowStyle(iconFg, bg, isSel).Render(" " + icon)
		avail := max(4, contentW-lipgloss.Width(lead))
		var labelPart string
		if res.Line > 0 {
			loc := fmt.Sprintf("%s:%d", res.RelPath, res.Line)
			if res.Snippet != "" && avail > 14 {
				locMax := min(avail-4, max(8, (avail*55)/100))
				locStr := rowStyle(ColorBlue, bg, isSel).Bold(isSel).Render(truncateText(loc, locMax))
				snipAvail := avail - lipgloss.Width(locStr)
				snipStr := ""
				if snipAvail >= 3 {
					snipStr = rowStyle(ColorTextMuted, bg, isSel).Render(" " + truncateText(res.Snippet, snipAvail-1))
				}
				labelPart = locStr + snipStr
			} else {
				labelPart = rowStyle(ColorBlue, bg, isSel).Bold(isSel).Render(truncateText(loc, avail))
			}
		} else {
			labelPart = rowStyle(fg, bg, isSel).Bold(isSel).Render(truncateText(res.RelPath, avail))
		}
		out = append(out, padRowRight(lead+labelPart, contentW, bg, isSel)+sb[r]+sbGap)
	}
	return out
}

func (m *App) renderSidebar(width, height int) string {
	if width < 6 || height < 4 {
		return ""
	}
	focused := m.focus == FocusSidebar
	syncRows := m.renderSidebarSyncRows(width)
	m.sidebar.SyncTopY = 0
	m.sidebar.SyncBotY = len(syncRows) - 1
	headerLines := make([]string, 0, len(syncRows)+3)
	headerLines = append(headerLines, syncRows...)
	m.sidebar.SegDivY = len(headerLines)
	headerLines = append(headerLines, surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("─", max(1, width))))
	m.sidebar.SegY = len(headerLines)
	headerLines = append(headerLines,
		m.renderSidebarSegmentBar(width),
		surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("╌", max(1, width))),
	)
	headerH := len(headerLines)
	m.sidebar.HeaderH = headerH

	m.sidebar.NavTopY = -1
	m.sidebar.NavH = 0
	m.sidebar.NavDivY = -1
	m.sidebar.TopTabY = -1
	m.sidebar.TopListY = -1
	m.sidebar.TopListH = 0
	m.sidebar.SplitDivY = -1
	m.sidebar.BotTabY = -1
	m.sidebar.BotListY = -1
	m.sidebar.BotListH = 0
	m.sidebar.FilterHitY1 = -1
	m.sidebar.FilterHitY2 = -1
	m.sidebar.TagCIHits = m.sidebar.TagCIHits[:0]
	m.sidebar.TopTabHits = m.sidebar.TopTabHits[:0]
	m.sidebar.BotTabHits = m.sidebar.BotTabHits[:0]

	if m.sidebar.Mode == sidebarModeFiles {
		m.filesView.SearchBoxY1 = -1
		m.filesView.SearchBoxY2 = -1
		m.filesView.SearchModeRowY = -1
		m.filesView.SearchClearHit = hitRegion{}
		m.filesView.SearchModeHits = m.filesView.SearchModeHits[:0]
		m.filesView.SearchOptsHit = hitRegion{}
		if height-headerH >= 7 {
			searchHdr := m.renderSidebarFilesSearchHeader(width, headerH)
			headerLines = append(headerLines, searchHdr...)
			headerH = len(headerLines)
		} else {
			m.filesView.SearchInput.Blur()
		}
		listH := max(1, height-headerH)
		m.filesView.ListTopY = headerH
		m.filesView.ListH = listH
		bodyLines := m.renderSidebarFilesBody(width, listH, focused)
		all := append(headerLines, bodyLines...)
		return joinPaneLines(all, width, height, ColorSidebarBg)
	}
	m.filesView.SearchInput.Blur()

	m.rebuildSidebarItems()

	gitBodyH := max(1, height-headerH)

	showTagFilter := m.sidebar.RefsBotTab == 0 && gitBodyH >= 15
	filterReserve := 0
	if showTagFilter {
		filterReserve = 3
	}
	if !showTagFilter {
		m.sidebar.Filter.Blur()
	}

	all := make([]string, 0, height)
	all = append(all, headerLines...)

	// Pane 1: Nav Views (4 rows)
	navCount := min(len(m.sidebar.NavItems), gitBodyH)
	m.sidebar.NavTopY = len(all)
	m.sidebar.NavH = navCount
	for i := 0; i < navCount; i++ {
		item := m.sidebar.NavItems[i]
		isSelected := focused && m.sidebar.ActivePane == 0 && i == m.sidebar.NavCursor
		all = append(all, renderSidebarNavItem(item, width, isSelected))
	}

	remH := gitBodyH - navCount
	if remH >= 8 {
		// Solid horizontal divider between Nav views and Middle pane
		m.sidebar.NavDivY = len(all)
		all = append(all, surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("─", max(0, width))))
		remH--

		// Remaining height splits between Middle pane, 1 draggable solid divider, and Lower pane.
		// Keep SplitDivY/BotTabY independent of showTagFilter so switching lower tabs never jumps.
		panesAvail := remH - 1
		m.sidebar.PanesAvailH = panesAvail
		topPaneH := m.sidebar.MidHeight
		if topPaneH <= 0 {
			topPaneH = panesAvail / 2
		}
		topPaneH = clamp(topPaneH, 3, max(3, panesAvail-3))
		botPaneH := max(3, panesAvail-topPaneH)

		// Middle pane: Tab bar + dashed divider + scrollable list
		m.sidebar.TopTabY = len(all)
		topTabs := []sidebarTabSpec{
			{id: "toptab:0", icon: "\ue725", label: m.tr.SecBranches},
			{id: "toptab:1", icon: "⇄", label: m.tr.SecRemotes},
		}
		topTabRow, topHits, topIconOnly := renderSidebarTabRow(width, topTabs, m.sidebar.RefsTopTab, m.sidebar.RefsTopTab == 0, "branch:add")
		m.sidebar.TopTabHits = topHits
		m.sidebar.TopTabsIconOnly = topIconOnly
		all = append(all, topTabRow)
		all = append(all, surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("╌", max(0, width))))
		topListH := max(1, topPaneH-2)
		m.sidebar.TopListY = len(all)
		m.sidebar.TopListH = topListH
		topLines := m.renderSidebarScrollList(
			m.sidebar.TopItems,
			width, topListH, m.sidebar.TopListY,
			&m.sidebar.TopCursor, &m.sidebar.TopOffset, &m.sidebar.TopSnap,
			focused && m.sidebar.ActivePane == 1,
		)
		all = append(all, topLines...)

		// Draggable solid divider between Middle and Lower panes
		m.sidebar.SplitDivY = len(all)
		divFg := ColorBorder
		if m.resizingSidebarSplit {
			divFg = ColorBorderActive
		}
		all = append(all, surfaceStyle(divFg, ColorSidebarBg).Render(strings.Repeat("─", max(0, width))))

		// Lower pane: Tab bar + dashed divider + scrollable list (+ optional tag filter box)
		m.sidebar.BotTabY = len(all)
		stashTabLabel := m.tr.SecStashes
		if len(m.stashes) > 0 {
			stashTabLabel = fmt.Sprintf("%s(%d)", m.tr.SecStashes, len(m.stashes))
		}
		botTabs := []sidebarTabSpec{
			{id: "bottab:0", icon: "◇", label: m.tr.SecTags},
			{id: "bottab:1", icon: "◫", label: stashTabLabel},
			{id: "bottab:2", icon: "▣", label: m.tr.SecSubmodules},
		}
		botTabRow, botHits, botIconOnly := renderSidebarTabRow(width, botTabs, m.sidebar.RefsBotTab, m.sidebar.RefsBotTab == 0, "tag:add")
		m.sidebar.BotTabHits = botHits
		m.sidebar.BotTabsIconOnly = botIconOnly
		all = append(all, botTabRow)
		all = append(all, surfaceStyle(ColorBorder, ColorSidebarBg).Render(strings.Repeat("╌", max(0, width))))
		botListH := max(1, botPaneH-2-filterReserve)
		m.sidebar.BotListY = len(all)
		m.sidebar.BotListH = botListH
		botLines := m.renderSidebarScrollList(
			m.sidebar.BotItems,
			width, botListH, m.sidebar.BotListY,
			&m.sidebar.BotCursor, &m.sidebar.BotOffset, &m.sidebar.BotSnap,
			focused && m.sidebar.ActivePane == 2,
		)
		all = append(all, botLines...)
	}

	if showTagFilter {
		targetBeforeFilter := max(0, headerH+gitBodyH-filterReserve)
		for len(all) < targetBeforeFilter {
			all = append(all, padSurface("", width, ColorSidebarBg))
		}
		all = all[:targetBeforeFilter]
		m.sidebar.FilterHitY1 = len(all)
		all = append(all, m.renderSidebarTagFilterBox(width)...)
		m.sidebar.FilterHitY2 = len(all)
	}
	for len(all) < headerH+gitBodyH {
		all = append(all, padSurface("", width, ColorSidebarBg))
	}
	all = all[:headerH+gitBodyH]
	return joinPaneLines(all, width, height, ColorSidebarBg)
}

func (m *App) renderSidebarTagFilterBox(width int) []string {
	m.sidebar.Filter.Placeholder = m.tr.FilterTags
	m.sidebar.Filter.Prompt = "⌕ "

	boxInnerW := max(6, width-4)
	m.sidebar.Filter.Width = max(4, boxInnerW-4)
	bColor := ColorBorder
	if m.sidebar.Filter.Focused() {
		bColor = ColorBorderActive
	}

	var box string
	if TransparentMode {
		m.sidebar.Filter.PromptStyle = surfaceStyle(ColorBlue, ColorSidebarBg).Bold(true)
		m.sidebar.Filter.TextStyle = surfaceStyle(ColorTextBright, ColorSidebarBg)
		m.sidebar.Filter.PlaceholderStyle = surfaceStyle(ColorTextMuted, ColorSidebarBg)
		m.sidebar.Filter.Cursor.Style = surfaceStyle(ColorTextBright, ColorSidebarBg)
		box = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(bColor).
			Width(boxInnerW).
			Render(" " + m.sidebar.Filter.View())
	} else {
		inputBg := ColorBg
		m.sidebar.Filter.PromptStyle = lipgloss.NewStyle().Background(inputBg).Foreground(ColorBlue).Bold(true)
		m.sidebar.Filter.TextStyle = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextBright)
		m.sidebar.Filter.PlaceholderStyle = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextMuted)
		m.sidebar.Filter.Cursor.Style = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextBright)
		inner := padStyledRight(paintSolidBg(" "+m.sidebar.Filter.View(), inputBg), boxInnerW, inputBg)
		box = lipgloss.NewStyle().
			Background(inputBg).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(bColor).
			BorderBackground(ColorSidebarBg).
			Width(boxInnerW).
			Render(inner)
	}
	raw := strings.Split(box, "\n")
	out := make([]string, len(raw))
	lead := surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
	for i, bl := range raw {
		out[i] = padSurface(lead+bl, width, ColorSidebarBg)
	}
	return out
}

func formatBadgeCount(n int) string {
	if n > 999 {
		return "999+"
	}
	if n < 0 {
		return "0"
	}
	return strconv.Itoa(n)
}

func renderSidebarNavItem(item sidebarItem, width int, isSelected bool) string {
	active := isSelected || item.IsCurrent
	if !item.HasCount || item.Count <= 0 || width < 14 {
		rowText := padRight("  "+item.Label, width)
		if active {
			return StyleSidebarItemSelected.Render(rowText)
		}
		return StyleSidebarItem.Render(rowText)
	}

	pill := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorBlue).
		Bold(true).
		Render(" " + formatBadgeCount(item.Count) + " ")
	pillW := lipgloss.Width(pill)
	rightMargin := 2
	maxLblW := max(4, width-2-pillW-rightMargin-1)
	lblText := "  " + padRight(item.Label, maxLblW)

	if active {
		rowBg := ColorSelectionDim
		leftStr := lipgloss.NewStyle().Background(rowBg).Foreground(ColorTextBright).Bold(true).Render(lblText)
		gapW := max(1, width-lipgloss.Width(leftStr)-pillW-rightMargin)
		gapStr := lipgloss.NewStyle().Background(rowBg).Render(strings.Repeat(" ", gapW))
		endStr := lipgloss.NewStyle().Background(rowBg).Render(strings.Repeat(" ", rightMargin))
		return padStyledRight(leftStr+gapStr+pill+endStr, width, rowBg)
	}

	leftStr := surfaceStyle(ColorText, ColorSidebarBg).Render(lblText)
	gapW := max(1, width-lipgloss.Width(leftStr)-pillW-rightMargin)
	gapStr := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	endStr := surfaceStyle(ColorText, ColorSidebarBg).Render(strings.Repeat(" ", rightMargin))
	return padSurface(leftStr+gapStr+pill+endStr, width, ColorSidebarBg)
}

type sidebarTabSpec struct {
	id    string
	icon  string
	label string
}

func renderSidebarTabRow(width int, tabs []sidebarTabSpec, activeIdx int, showAddBtn bool, addID string) (string, []hitRegion, bool) {
	hits := make([]hitRegion, 0, len(tabs)+1)
	reservedAddW := 0
	if (showAddBtn || addID != "") && width >= 12 {
		reservedAddW = 3 // reserve consistently so switching tabs never flickers icons/labels
	}
	addW := 0
	if showAddBtn && width >= 12 {
		addW = 3 // " + "
	}
	usableW := max(6, width-reservedAddW-2)

	fullTotalW := 0
	for i, t := range tabs {
		if i > 0 {
			fullTotalW++
		}
		fullTotalW += lipgloss.Width(" " + t.label + " ")
	}
	iconOnly := fullTotalW > usableW

	curX := 1
	var parts []string
	gap := surfaceStyle(ColorTextMuted, ColorSidebarBg).Render(" ")
	for i, t := range tabs {
		isActive := i == activeIdx
		lbl := t.label
		if iconOnly && t.icon != "" {
			lbl = t.icon
		}
		var rendered string
		if isActive {
			rendered = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Render(" " + lbl + " ")
		} else {
			fg := ColorTextMuted
			if iconOnly && t.id == "bottab:0" {
				fg = ColorBadgeTagFg
			}
			rendered = surfaceStyle(fg, ColorSidebarBg).Render(" " + lbl + " ")
		}
		rw := lipgloss.Width(rendered)
		if curX+rw > width-addW {
			break
		}
		hits = append(hits, hitRegion{X1: curX, X2: curX + rw, ID: t.id})
		parts = append(parts, rendered)
		curX += rw + 1
	}

	left := surfaceStyle(ColorTextMuted, ColorSidebarBg).Render(" ") + strings.Join(parts, gap)
	leftW := lipgloss.Width(left)
	if showAddBtn && width >= 12 {
		padW := max(0, width-leftW-addW-1)
		filler := surfaceStyle(ColorTextMuted, ColorSidebarBg).Render(strings.Repeat(" ", padW))
		addX := leftW + padW
		addBtn := surfaceStyle(ColorGreen, ColorSidebarBg).Bold(true).Render(" + ")
		hits = append(hits, hitRegion{X1: addX, X2: addX + 3, ID: addID})
		return padSurface(left+filler+addBtn, width, ColorSidebarBg), hits, iconOnly
	}
	return padSurface(left, width, ColorSidebarBg), hits, iconOnly
}

func (m *App) renderSidebarScrollList(items []sidebarItem, width, listH, listStartY int, cursor, offset *int, snap *bool, paneFocused bool) []string {
	if listH <= 0 || width <= 0 {
		return nil
	}
	contentW := max(4, width-2)
	if len(items) == 0 {
		if !m.repoDataLoaded && m.showRepoSpinner {
			return renderCenteredSpinner(width, listH, m.spinner.View(), ColorSidebarBg)
		}
		out := make([]string, listH)
		for i := range out {
			out[i] = padSurface("", width, ColorSidebarBg)
		}
		return out
	}
	if len(items) == 1 && items[0].Kind == sbEmptyHint {
		return renderEmptyState(width, listH, items[0].Value, items[0].Label, ColorSidebarBg)
	}

	*cursor = clamp(*cursor, 0, len(items)-1)
	if *snap {
		if *cursor < *offset {
			*offset = *cursor
		}
		if *cursor >= *offset+listH {
			*offset = *cursor - listH + 1
		}
		*snap = false
	}
	maxOff := max(0, len(items)-listH)
	*offset = clamp(*offset, 0, maxOff)

	sb := renderThinScrollbarOn(listH, len(items), *offset, listH, ColorSidebarBg)
	sbGap := padSurface(" ", 1, ColorSidebarBg)
	lines := make([]string, 0, listH)
	for r := 0; r < listH; r++ {
		idx := *offset + r
		if idx >= len(items) {
			lines = append(lines, padSurface("", contentW, ColorSidebarBg)+sb[r]+sbGap)
			continue
		}
		item := items[idx]
		isSelected := paneFocused && idx == *cursor
		switch item.Kind {
		case sbEmptyHint:
			st := surfaceStyle(ColorTextDim, ColorSidebarBg)
			lines = append(lines, st.Render("  "+padRight(item.Label, max(1, contentW-2)))+sb[r]+sbGap)
		case sbBranchFolder:
			bg := ColorSidebarBg
			fg := ColorTextBright
			chevFg := ColorTextMuted
			iconFg := ColorBlue
			countFg := ColorTextMuted
			if isSelected {
				bg = ColorSelectionDim
				chevFg = ColorTextBright
				countFg = ColorTextBright
			}
			indent := "  " + strings.Repeat("  ", item.Depth)
			chev := "▾ "
			folderIcon := "\ue5fe "
			if item.Collapsed {
				chev = "▸ "
				folderIcon = "\ue5ff "
			}
			leadStr := rowStyle(ColorText, bg, isSelected).Render(indent)
			chevStr := rowStyle(chevFg, bg, isSelected).Render(chev)
			iconStr := rowStyle(iconFg, bg, isSelected).Bold(true).Render(folderIcon)
			prefixW := lipgloss.Width(leadStr) + lipgloss.Width(chevStr) + lipgloss.Width(iconStr)
			avail := max(1, contentW-prefixW)

			countStr := ""
			countW := 0
			if item.HasCount && item.Count > 0 {
				rawCnt := fmt.Sprintf(" (%d)", item.Count)
				if lipgloss.Width(rawCnt)+2 < avail {
					countStr = rowStyle(countFg, bg, isSelected).Render(rawCnt)
					countW = lipgloss.Width(rawCnt)
				}
			}
			nameAvail := max(1, avail-countW)
			nameText := truncateText(item.Label, nameAvail)
			nameStr := rowStyle(fg, bg, isSelected).Bold(true).Render(nameText)
			rowContent := leadStr + chevStr + iconStr + nameStr + countStr
			lines = append(lines, padRowRight(rowContent, contentW, bg, isSelected)+sb[r]+sbGap)
		case sbBranch:
			indent := "  " + strings.Repeat("  ", item.Depth)
			abRaw := formatAheadBehind(item.Ahead, item.Behind)
			if item.IsCurrent {
				headBg := ColorDiffHunkBg
				if isSelected {
					headBg = ColorSelectionDim
				}
				lead := lipgloss.NewStyle().Background(headBg).Foreground(ColorText).Render(indent)
				check := lipgloss.NewStyle().Background(headBg).Foreground(ColorGreen).Bold(true).Render("✓ ")
				avail := max(1, contentW-lipgloss.Width(lead)-lipgloss.Width(check))
				abPart := ""
				abW := 0
				if abRaw != "" && lipgloss.Width(abRaw)+2 < avail {
					abPart = lipgloss.NewStyle().Background(headBg).Foreground(ColorBlue).Bold(true).Render(abRaw)
					abW = lipgloss.Width(abRaw)
				}
				lblText := truncateText(item.Label, max(1, avail-abW))
				lbl := lipgloss.NewStyle().Background(headBg).Foreground(ColorTextBright).Bold(true).Render(lblText)
				lines = append(lines, padStyledRight(lead+check+lbl+abPart, contentW, headBg)+sb[r]+sbGap)
			} else {
				bg := ColorSidebarBg
				fg := ColorText
				iconFg := ColorTextMuted
				abFg := ColorTextMuted
				if isSelected {
					bg = ColorSelectionDim
					fg = ColorTextBright
					iconFg = ColorTextBright
					abFg = ColorTextBright
				}
				lead := rowStyle(ColorText, bg, isSelected).Render(indent)
				icon := rowStyle(iconFg, bg, isSelected).Render("\ue725 ")
				avail := max(1, contentW-lipgloss.Width(lead)-lipgloss.Width(icon))
				abPart := ""
				abW := 0
				if abRaw != "" && lipgloss.Width(abRaw)+2 < avail {
					abPart = rowStyle(abFg, bg, isSelected).Render(abRaw)
					abW = lipgloss.Width(abRaw)
				}
				lblText := truncateText(item.Label, max(1, avail-abW))
				lbl := rowStyle(fg, bg, isSelected).Bold(isSelected).Render(lblText)
				lines = append(lines, padRowRight(lead+icon+lbl+abPart, contentW, bg, isSelected)+sb[r]+sbGap)
			}
		case sbRemote:
			bg := ColorSidebarBg
			if isSelected {
				bg = ColorSelectionDim
			}
			if item.Value == "" {
				lead := rowStyle(ColorText, bg, isSelected).Render("  ")
				avail := max(1, contentW-2)
				lbl := rowStyle(ColorTextBright, bg, isSelected).Bold(true).Render(truncateText(item.Label, avail))
				lines = append(lines, padRowRight(lead+lbl, contentW, bg, isSelected)+sb[r]+sbGap)
			} else {
				indent := "  " + strings.Repeat("  ", item.Depth)
				fg := ColorText
				iconFg := ColorTextMuted
				if isSelected {
					fg = ColorTextBright
					iconFg = ColorTextBright
				}
				lead := rowStyle(ColorText, bg, isSelected).Render(indent)
				icon := rowStyle(iconFg, bg, isSelected).Render("\ue725 ")
				avail := max(1, contentW-lipgloss.Width(lead)-lipgloss.Width(icon))
				lbl := rowStyle(fg, bg, isSelected).Bold(isSelected).Render(truncateText(item.Label, avail))
				lines = append(lines, padRowRight(lead+icon+lbl, contentW, bg, isSelected)+sb[r]+sbGap)
			}
		case sbTag:
			tagName := strings.TrimPrefix(item.Label, "◇ ")
			ciBadge := ""
			ciBadgeW := 0
			if m.commitHasCIBadge(item.Hash) && contentW >= 10 {
				if b := renderCIBadge(m.commitChecks[item.Hash].State); b != "" {
					ciBadge = b
					ciBadgeW = lipgloss.Width(b)
					m.sidebar.TagCIHits = append(m.sidebar.TagCIHits, ciIconHit{
						X1:   4,
						X2:   4 + ciBadgeW,
						Y:    listStartY + r,
						Hash: item.Hash,
					})
				}
			}
			extraW := 0
			if ciBadgeW > 0 {
				extraW = ciBadgeW + 1
			}
			avail := max(1, contentW-4-extraW)
			if isSelected {
				rowBg := ColorSelectionDim
				lead := lipgloss.NewStyle().Background(rowBg).Render("  ")
				gem := lipgloss.NewStyle().Background(rowBg).Foreground(ColorBadgeTagFg).Bold(true).Render("◇ ")
				ciPart := ""
				if ciBadge != "" {
					ciPart = ciBadge + lipgloss.NewStyle().Background(rowBg).Render(" ")
				}
				lbl := lipgloss.NewStyle().Background(rowBg).Foreground(ColorTextBright).Bold(true).Render(padRight(tagName, avail))
				lines = append(lines, padStyledRight(lead+gem+ciPart+lbl, contentW, rowBg)+sb[r]+sbGap)
			} else {
				lead := surfaceStyle(ColorText, ColorSidebarBg).Render("  ")
				gem := surfaceStyle(ColorBadgeTagFg, ColorSidebarBg).Bold(true).Render("◇ ")
				ciPart := ""
				if ciBadge != "" {
					ciPart = ciBadge + surfaceStyle(ColorText, ColorSidebarBg).Render(" ")
				}
				lbl := surfaceStyle(ColorText, ColorSidebarBg).Render(padRight(tagName, avail))
				lines = append(lines, padSurface(lead+gem+ciPart+lbl, contentW, ColorSidebarBg)+sb[r]+sbGap)
			}
		default:
			text := padRight("  "+item.Label, contentW)
			if isSelected {
				lines = append(lines, StyleSidebarItemSelected.Render(text)+sb[r]+sbGap)
			} else {
				lines = append(lines, StyleSidebarItem.Render(text)+sb[r]+sbGap)
			}
		}
	}
	return lines
}

func (m *App) activeSidebarItem() (sidebarItem, bool) {
	m.rebuildSidebarItems()
	switch m.sidebar.ActivePane {
	case 0:
		if len(m.sidebar.NavItems) == 0 {
			return sidebarItem{}, false
		}
		return m.sidebar.NavItems[clamp(m.sidebar.NavCursor, 0, len(m.sidebar.NavItems)-1)], true
	case 1:
		if len(m.sidebar.TopItems) == 0 {
			return sidebarItem{}, false
		}
		return m.sidebar.TopItems[clamp(m.sidebar.TopCursor, 0, len(m.sidebar.TopItems)-1)], true
	case 2:
		if len(m.sidebar.BotItems) == 0 {
			return sidebarItem{}, false
		}
		return m.sidebar.BotItems[clamp(m.sidebar.BotCursor, 0, len(m.sidebar.BotItems)-1)], true
	}
	return sidebarItem{}, false
}

func (m *App) moveSidebarCursor(delta int) {
	m.rebuildSidebarItems()
	step := 1
	if delta < 0 {
		step = -1
	}

	firstSelectable := func(items []sidebarItem, fromStart bool) int {
		if fromStart {
			for i, it := range items {
				if it.Kind != sbEmptyHint {
					return i
				}
			}
		} else {
			for i := len(items) - 1; i >= 0; i-- {
				if items[i].Kind != sbEmptyHint {
					return i
				}
			}
		}
		return -1
	}

	switch m.sidebar.ActivePane {
	case 0:
		next := m.sidebar.NavCursor + step
		if next >= 0 && next < len(m.sidebar.NavItems) {
			m.sidebar.NavCursor = next
			return
		}
		if step > 0 {
			if idx := firstSelectable(m.sidebar.TopItems, true); idx >= 0 {
				m.sidebar.ActivePane = 1
				m.sidebar.TopCursor = idx
				m.sidebar.TopSnap = true
				return
			}
			if idx := firstSelectable(m.sidebar.BotItems, true); idx >= 0 {
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = idx
				m.sidebar.BotSnap = true
			}
		}
	case 1:
		for next := m.sidebar.TopCursor + step; next >= 0 && next < len(m.sidebar.TopItems); next += step {
			if m.sidebar.TopItems[next].Kind != sbEmptyHint {
				m.sidebar.TopCursor = next
				m.sidebar.TopSnap = true
				return
			}
		}
		if step < 0 {
			m.sidebar.ActivePane = 0
			m.sidebar.NavCursor = max(0, len(m.sidebar.NavItems)-1)
		} else {
			if idx := firstSelectable(m.sidebar.BotItems, true); idx >= 0 {
				m.sidebar.ActivePane = 2
				m.sidebar.BotCursor = idx
				m.sidebar.BotSnap = true
			}
		}
	case 2:
		for next := m.sidebar.BotCursor + step; next >= 0 && next < len(m.sidebar.BotItems); next += step {
			if m.sidebar.BotItems[next].Kind != sbEmptyHint {
				m.sidebar.BotCursor = next
				m.sidebar.BotSnap = true
				return
			}
		}
		if step < 0 {
			if idx := firstSelectable(m.sidebar.TopItems, false); idx >= 0 {
				m.sidebar.ActivePane = 1
				m.sidebar.TopCursor = idx
				m.sidebar.TopSnap = true
				return
			}
			m.sidebar.ActivePane = 0
			m.sidebar.NavCursor = max(0, len(m.sidebar.NavItems)-1)
		}
	}
}
