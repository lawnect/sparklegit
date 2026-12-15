package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var AppVersion = "v0.0.1"

const (
	AppRepoURL    = "https://github.com/lawnect/sparklegit"
	AppCompanyURL = "https://inc.lawnect.com"
)

type hitRegion struct {
	X1 int
	X2 int // exclusive
	ID string
}

type toolbarState struct {
	ToolbarHits       []hitRegion
	TabHits           []hitRegion
	CenterPillX1      int
	CenterPillX2      int
	StatusBrandX1     int
	StatusBrandX2     int
	LastRepoClickPath string
	LastRepoClickTime time.Time
	ShowUpdateBadge   bool
}

func renderToolbarPill(icon, label string, iconColor lipgloss.Color, accent bool) string {
	return renderToolbarPillWithBadge(icon, label, "", iconColor, "", accent)
}

func renderToolbarPillWithBadge(icon, label, badge string, iconColor, badgeColor lipgloss.Color, accent bool) string {
	bg := ColorButtonBg
	fg := ColorButtonFg
	icFg := iconColor
	if accent {
		bg = ColorSelectionBg
		fg = ColorSelectionFg
		icFg = ColorSelectionFg
	}
	pad := lipgloss.NewStyle().Background(bg).Render(" ")
	txtSt := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(accent)
	parts := []string{pad}
	if icon != "" {
		icSt := lipgloss.NewStyle().Background(bg).Foreground(icFg).Bold(true)
		parts = append(parts, paintSolidBg(icSt.Render(icon), bg))
		if label != "" || badge != "" {
			parts = append(parts, pad)
		}
	}
	if label != "" {
		parts = append(parts, txtSt.Render(label))
		if badge != "" {
			parts = append(parts, pad)
		}
	}
	if badge != "" {
		bFg := badgeColor
		if bFg == "" {
			bFg = ColorRed
		}
		badgeSt := lipgloss.NewStyle().Background(bg).Foreground(bFg).Bold(true)
		parts = append(parts, badgeSt.Render(badge))
	}
	parts = append(parts, pad)
	return strings.Join(parts, "")
}

func (m *App) renderToolbar(width int) string {
	if width <= 0 {
		return ""
	}
	m.toolbar.ToolbarHits = m.toolbar.ToolbarHits[:0]
	m.toolbar.CenterPillX1 = -1
	m.toolbar.CenterPillX2 = -1

	var leftParts []string
	curX := 2 // generous left margin

	addLeftBtn := func(id, icon, label string, accent bool) {
		rendered := renderToolbarPill(icon, label, ColorBlue, accent)
		w := lipgloss.Width(rendered)
		m.toolbar.ToolbarHits = append(m.toolbar.ToolbarHits, hitRegion{
			X1: curX,
			X2: curX + w,
			ID: id,
		})
		leftParts = append(leftParts, rendered)
		curX += w + 1
	}

	addLeftBtn("toggle_sidebar", "◧", "", !m.sidebarVisible)
	homePart := renderToolbarPill("\uf015", "", ColorBlue, false)
	sepPart := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBorder).Render("│")
	openPart := renderToolbarPill("⌘", m.tr.BtnQuick, ColorBlue, false)
	homeW := lipgloss.Width(homePart)
	sepW := lipgloss.Width(sepPart)
	openW := lipgloss.Width(openPart)
	m.toolbar.ToolbarHits = append(m.toolbar.ToolbarHits,
		hitRegion{X1: curX, X2: curX + homeW, ID: "toolbar:home"},
		hitRegion{X1: curX + homeW + sepW, X2: curX + homeW + sepW + openW, ID: "quick_launch"},
	)
	leftParts = append(leftParts, homePart+sepPart+openPart)
	curX += homeW + sepW + openW + 1

	gap1 := surfaceStyle(ColorTextMuted, ColorBg).Render(" ")
	gap2 := surfaceStyle(ColorTextMuted, ColorBg).Render("  ")
	leftStr := gap2 + strings.Join(leftParts, gap1)
	leftW := lipgloss.Width(leftStr)

	// Right side buttons
	settingsLabel := m.tr.BtnSettings
	settingsIconFg := ColorBlue
	if m.cfg != nil && m.cfg.GitHub.Username != "" {
		settingsIconFg = ColorGreen
	}

	type btnSpec struct {
		id      string
		icon    string
		label   string
		badge   string
		icFg    lipgloss.Color
		badgeFg lipgloss.Color
		accent  bool
	}
	var rightSpecs []btnSpec
	if m.detailHidden && (m.activeView == ViewCommits || m.activeView == ViewIssues || m.activeView == ViewPullRequests) {
		detailIcon := "◨"
		if m.isHorizontalLayout() {
			detailIcon = "⬓"
		}
		rightSpecs = append(rightSpecs, btnSpec{id: "toolbar:show_detail", icon: detailIcon, label: "", icFg: ColorBlue, accent: false})
	}
	if !m.isAIDisabled() {
		aiIcon := "✦"
		if m.aiChat.Loading || m.aiChat.RunningCmd {
			aiIcon = ansi.Strip(m.spinner.View())
		}
		aiLabel := m.aiHelperText("title")
		if width < 90 {
			aiLabel = ""
		}
		rightSpecs = append(rightSpecs, btnSpec{id: "ai_helper", icon: aiIcon, label: aiLabel, icFg: ColorPurple, accent: m.aiPanelOpen && m.activeView != ViewLocalChanges})
	}
	settingsBadge := ""
	if m.toolbar.ShowUpdateBadge {
		settingsBadge = "N"
	}
	rightSpecs = append(rightSpecs, btnSpec{
		id:      "settings",
		icon:    "⚙",
		label:   settingsLabel,
		badge:   settingsBadge,
		icFg:    settingsIconFg,
		badgeFg: ColorRed,
		accent:  false,
	})

	rightRendered := make([]string, 0, len(rightSpecs))
	rightWidths := make([]int, 0, len(rightSpecs))
	totalRightW := 2 // right margin
	for i, spec := range rightSpecs {
		r := renderToolbarPillWithBadge(spec.icon, spec.label, spec.badge, spec.icFg, spec.badgeFg, spec.accent)
		w := lipgloss.Width(r)
		rightRendered = append(rightRendered, r)
		rightWidths = append(rightWidths, w)
		totalRightW += w
		if i < len(rightSpecs)-1 {
			totalRightW += 1
		}
	}
	rightStr := strings.Join(rightRendered, gap1) + gap2

	// Center info: │ repo   branch  ↗ │ (clickable when GitHub remote exists)
	repoName := m.tr.NoRepo
	branchName := ""
	hasGHRemote := false
	if m.repoInfo != nil && m.repoInfo.Name != "" {
		repoName = m.repoInfo.Name
		branchName = m.repoInfo.CurrentBranch
		hasGHRemote = m.repoInfo.GitHubOwner != "" && m.repoInfo.GitHubRepo != ""
	} else if m.activeRepoPath() != "" {
		repoName = filepath.Base(m.activeRepoPath())
	}

	availCenter := width - leftW - totalRightW - 2
	centerStr := ""
	if availCenter > 10 {
		spEdge := surfaceStyle(ColorText, ColorBg).Render(" ")
		sep := spEdge + surfaceStyle(ColorBorder, ColorBg).Render("│") + spEdge
		branchPill := ""
		branchPillW := 0
		if branchName != "" {
			maxBr := max(6, availCenter/2-4)
			brTxt := " \ue725 " + truncateText(branchName, maxBr) + " "
			branchPill = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Render(brTxt)
			branchPillW = lipgloss.Width(branchPill) + 2
		}
		ghSuffix := ""
		ghSuffixW := 0
		if hasGHRemote {
			ghSuffix = surfaceStyle(ColorBlue, ColorBg).Bold(true).Render("  ↗")
			ghSuffixW = 3
		}
		busyPrefix := ""
		busyW := 0
		showCenterSpinner := m.busy
		switch m.busyAction {
		case "fetch", "pull", "push", "refresh_issues", "refresh_prs", "ai_commit":
			showCenterSpinner = false
		}
		if showCenterSpinner {
			busyPrefix = paintSolidBg(m.spinner.View()+" ", ColorBg)
			busyW = lipgloss.Width(busyPrefix)
		}
		vis := m.currentRepoVisibility()
		visPart := ""
		visIconW := 0
		visTotalW := 0
		if vis != visUnknown && (m.repoInfo != nil || m.activeRepoPath() != "") {
			visGlyph, visFg := repoVisibilityIcon(vis)
			visStyled := surfaceStyle(visFg, ColorBg).Bold(vis == visPrivate || vis == visPublic).Render(visGlyph)
			visIconW = lipgloss.Width(visStyled)
			visPart = visStyled + surfaceStyle(ColorText, ColorBg).Render(" ")
			visTotalW = lipgloss.Width(visPart)
		}
		repoAvail := max(4, availCenter-6-branchPillW-ghSuffixW-busyW-visTotalW)
		repoNameStyled := surfaceStyle(ColorTextBright, ColorBg).Bold(true).Render(truncateText(repoName, repoAvail))
		repoNameW := lipgloss.Width(repoNameStyled)
		repoPart := busyPrefix + visPart + repoNameStyled
		if branchPill != "" {
			repoPart += surfaceStyle(ColorText, ColorBg).Render("  ") + branchPill
		}
		centerInner := sep + repoPart + ghSuffix + sep
		cw := lipgloss.Width(centerInner)
		padTotal := width - leftW - totalRightW - cw
		if padTotal < 0 {
			padTotal = 0
		}
		padL := padTotal / 2
		if m.singleRepoMode {
			padL = 0
		}
		padR := padTotal - padL
		centerStartX := leftW + padL
		if cw >= 6 {
			m.toolbar.CenterPillX1 = centerStartX + 1
			m.toolbar.CenterPillX2 = centerStartX + cw - 2
		}
		if visIconW > 0 {
			visX := centerStartX + lipgloss.Width(sep) + busyW
			m.toolbar.ToolbarHits = append(m.toolbar.ToolbarHits, hitRegion{
				X1: visX,
				X2: visX + visIconW,
				ID: "repo:visibility",
			})
		}
		if m.activeRepoPath() != "" && repoNameW > 0 {
			nameX := centerStartX + lipgloss.Width(sep) + busyW + visTotalW
			m.toolbar.ToolbarHits = append(m.toolbar.ToolbarHits, hitRegion{
				X1: nameX,
				X2: nameX + repoNameW,
				ID: "repo:reveal_finder",
			})
		}
		if hasGHRemote {
			arrowX := centerStartX + cw - lipgloss.Width(sep) - 2
			m.toolbar.ToolbarHits = append(m.toolbar.ToolbarHits, hitRegion{
				X1: arrowX,
				X2: arrowX + 2,
				ID: "open_gh",
			})
		}
		centerStr = surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", padL)) +
			centerInner +
			surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", padR))
	} else {
		gap := width - leftW - totalRightW
		if gap < 0 {
			gap = 0
		}
		centerStr = surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", gap))
	}

	// Record right button hit regions
	rx := width - totalRightW
	for i, spec := range rightSpecs {
		w := rightWidths[i]
		m.toolbar.ToolbarHits = append(m.toolbar.ToolbarHits, hitRegion{
			X1: rx,
			X2: rx + w,
			ID: spec.id,
		})
		rx += w + 1
	}

	line := leftStr + centerStr + rightStr
	return padSurface(line, width, ColorBg)
}

func (m *App) currentRepoVisibility() repoVisibility {
	if m.repoVis != visUnknown {
		return m.repoVis
	}
	if p := m.activeRepoPath(); p != "" {
		if cached, ok := m.repoVisCache[filepath.Clean(p)]; ok && cached != visUnknown {
			return cached
		}
	}
	if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" {
		return visRemote
	}
	if len(m.remotes) > 0 {
		return visRemote
	}
	if m.repoInfo != nil || m.activeRepoPath() != "" {
		return visLocal
	}
	return visUnknown
}

func repoVisibilityIcon(vis repoVisibility) (string, lipgloss.Color) {
	switch vis {
	case visLocal:
		return "\ue5ff", ColorTextMuted
	case visPrivate:
		return "\uf023", ColorYellow
	case visPublic:
		return "\uf0ac", ColorGreen
	default:
		return "⇄", ColorTextMuted
	}
}

// renderCollapsedToolbarDivider renders the single hairline divider row directly
// beneath the toolbar when the 3-row repo tab bar is hidden in single-repo mode,
// cleanly closing the centered repo pill (┴) and joining the sidebar divider (┬ / ┼).
func (m *App) renderCollapsedToolbarDivider(width, sidebarW int, sidebarVisible bool, pillX1, pillX2 int, hasPill bool) string {
	if width <= 0 {
		return ""
	}
	type cell struct {
		ch string
		fg lipgloss.Color
	}
	cells := make([]cell, width)
	for i := range cells {
		cells[i] = cell{ch: "─", fg: ColorBorder}
	}
	if hasPill {
		if pillX1 >= 0 && pillX1 < width {
			cells[pillX1] = cell{ch: "┴", fg: ColorBorder}
		}
		if pillX2 >= 0 && pillX2 < width {
			cells[pillX2] = cell{ch: "┴", fg: ColorBorder}
		}
	}
	if sidebarVisible && sidebarW > 0 && sidebarW < width {
		divFg := ColorBorder
		if m.resizingSidebar {
			divFg = ColorBorderActive
		}
		if cells[sidebarW].ch == "┴" {
			cells[sidebarW] = cell{ch: "┼", fg: divFg}
		} else {
			cells[sidebarW] = cell{ch: "┬", fg: divFg}
		}
	}
	var b strings.Builder
	for _, c := range cells {
		b.WriteString(surfaceStyle(c.fg, ColorBg).Render(c.ch))
	}
	return b.String()
}

// renderTabBar renders 3-row connected repo tabs whose bottom row forms the
// workspace hairline divider (with T-junctions to the sidebar divider below).
func (m *App) renderTabBar(width, sidebarW int, sidebarVisible bool) [3]string {
	if width <= 0 {
		return [3]string{}
	}
	m.toolbar.TabHits = m.toolbar.TabHits[:0]

	type tabSpec struct {
		id     string
		idx    int
		label  string
		active bool
		isAdd  bool
	}
	var specs []tabSpec
	if m.cfg != nil {
		for i, repoPath := range m.cfg.OpenRepos {
			name := filepath.Base(repoPath)
			if name == "" || name == "." || name == "/" {
				name = repoPath
			}
			specs = append(specs, tabSpec{
				id:     fmt.Sprintf("tab:%d", i),
				idx:    i,
				label:  truncateText(name, 22),
				active: i == m.cfg.ActiveRepo,
			})
		}
	}
	addSpec := tabSpec{
		id:    "tab:add",
		idx:   -1,
		label: "+",
		isAdd: true,
	}

	type renderedTab struct {
		spec tabSpec
		x1   int
		x2   int // exclusive
		top  string
		mid  string
	}

	var tabs []renderedTab
	curX := 1 // 1-space left inset inside outer frame

	buildTab := func(sp tabSpec) (renderedTab, int) {
		var innerText string
		var innerW int
		bColor := ColorBorder
		hovered := !sp.isAdd && sp.idx == m.hoveredTabIdx
		showClose := !sp.isAdd && (sp.active || hovered)
		closeSlot := surfaceStyle(ColorTextMuted, ColorBg).Render("  ")
		if showClose {
			closeFg := ColorTextMuted
			if hovered {
				closeFg = ColorRed
			}
			closeSlot = surfaceStyle(ColorTextMuted, ColorBg).Render(" ") +
				surfaceStyle(closeFg, ColorBg).Bold(hovered).Render("×")
		}
		if sp.active {
			bColor = ColorBorderActive
			lbl := surfaceStyle(ColorTextBright, ColorBg).Bold(true).Render(sp.label)
			spPad := surfaceStyle(ColorText, ColorBg).Render(" ")
			innerText = spPad + lbl + closeSlot + spPad
			innerW = 1 + lipgloss.Width(sp.label) + 2 + 1
		} else if sp.isAdd {
			spPad := surfaceStyle(ColorText, ColorBg).Render(" ")
			plus := surfaceStyle(ColorBlue, ColorBg).Bold(true).Render("+")
			innerText = spPad + plus + spPad
			innerW = 3
		} else {
			spPad := surfaceStyle(ColorText, ColorBg).Render(" ")
			lbl := surfaceStyle(ColorTextMuted, ColorBg).Render(sp.label)
			innerText = spPad + lbl + closeSlot + spPad
			innerW = 1 + lipgloss.Width(sp.label) + 2 + 1
		}
		bSt := surfaceStyle(bColor, ColorBg)
		top := bSt.Render("╭" + strings.Repeat("─", max(0, innerW)) + "╮")
		mid := bSt.Render("│") + innerText + bSt.Render("│")
		totalW := innerW + 2
		return renderedTab{spec: sp, top: top, mid: mid}, totalW
	}

	_, addW := buildTab(addSpec)

	for i, sp := range specs {
		rt, tw := buildTab(sp)
		// Reserve space for the "+" tab and 1-space right margin
		if i > 0 && curX+tw+1+addW+1 > width {
			break
		}
		if curX+tw+1 > width {
			break
		}
		rt.x1 = curX
		rt.x2 = curX + tw
		tabs = append(tabs, rt)
		if sp.active || sp.idx == m.hoveredTabIdx {
			m.toolbar.TabHits = append(m.toolbar.TabHits, hitRegion{
				X1: rt.x2 - 3,
				X2: rt.x2 - 1,
				ID: fmt.Sprintf("tab_close:%d", sp.idx),
			})
		}
		m.toolbar.TabHits = append(m.toolbar.TabHits, hitRegion{
			X1: rt.x1,
			X2: rt.x2,
			ID: sp.id,
		})
		curX += tw + 1 // 1-space gap between tabs
	}

	if curX+addW <= width {
		rt, _ := buildTab(addSpec)
		rt.x1 = curX
		rt.x2 = curX + addW
		tabs = append(tabs, rt)
		m.toolbar.TabHits = append(m.toolbar.TabHits, hitRegion{
			X1: rt.x1,
			X2: rt.x2,
			ID: addSpec.id,
		})
	}

	// Build row 0 (top borders) and row 1 (labels)
	var row0, row1 strings.Builder
	pos := 0
	for _, t := range tabs {
		if t.x1 > pos {
			sp := surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", t.x1-pos))
			row0.WriteString(sp)
			row1.WriteString(sp)
			pos = t.x1
		}
		row0.WriteString(t.top)
		row1.WriteString(t.mid)
		pos = t.x2
	}
	line0 := padSurface(row0.String(), width, ColorBg)
	line1 := padSurface(row1.String(), width, ColorBg)

	// Build row 2 (connected hairline divider along the bottom of tabs)
	type cell struct {
		ch string
		fg lipgloss.Color
	}
	cells := make([]cell, width)
	for i := range cells {
		cells[i] = cell{ch: "─", fg: ColorBorder}
	}

	divCol := -1
	if sidebarVisible && sidebarW > 0 && sidebarW < width {
		divCol = sidebarW
	}

	for _, t := range tabs {
		if t.x1 < 0 || t.x2 > width {
			continue
		}
		if t.spec.active {
			cells[t.x1] = cell{ch: "╯", fg: ColorBorderActive}
			for x := t.x1 + 1; x < t.x2-1; x++ {
				cells[x] = cell{ch: " ", fg: ColorBorderActive}
			}
			cells[t.x2-1] = cell{ch: "╰", fg: ColorBorderActive}
		} else {
			cells[t.x1] = cell{ch: "┴", fg: ColorBorder}
			for x := t.x1 + 1; x < t.x2-1; x++ {
				cells[x] = cell{ch: "─", fg: ColorBorder}
			}
			cells[t.x2-1] = cell{ch: "┴", fg: ColorBorder}
		}
	}

	// Join vertical sidebar divider (below row 2) cleanly into row 2
	if divCol >= 0 {
		divFg := ColorBorder
		if m.resizingSidebar {
			divFg = ColorBorderActive
		}
		switch cells[divCol].ch {
		case "─":
			cells[divCol] = cell{ch: "┬", fg: divFg}
		case "┴":
			cells[divCol] = cell{ch: "┼", fg: divFg}
		case "╯":
			cells[divCol] = cell{ch: "┤", fg: cells[divCol].fg}
		case "╰":
			cells[divCol] = cell{ch: "├", fg: cells[divCol].fg}
		case " ":
			cells[divCol] = cell{ch: "╷", fg: divFg}
		}
	}

	var row2 strings.Builder
	for _, c := range cells {
		row2.WriteString(surfaceStyle(c.fg, ColorBg).Render(c.ch))
	}
	line2 := row2.String()

	return [3]string{line0, line1, line2}
}

func (t *toolbarState) hitToolbar(x int) string {
	for _, h := range t.ToolbarHits {
		if x >= h.X1 && x < h.X2 {
			return h.ID
		}
	}
	return ""
}

func (t *toolbarState) hitTab(x int) string {
	for _, h := range t.TabHits {
		if x >= h.X1 && x < h.X2 {
			return h.ID
		}
	}
	return ""
}
