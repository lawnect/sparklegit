package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/papership/sparklegit/internal/github"
)

type labelBadgeHit struct {
	X1     int
	X2     int
	Y      int
	Labels []string
}

type ghNumberHit struct {
	X1     int
	X2     int
	Y      int
	Number int
	State  string
}

type issuesState struct {
	Cursor         int
	Offset         int
	SnapToCursor   bool
	State          string // "open", "closed", "all"
	HeaderHits     []hitRegion
	LabelBadgeHits []labelBadgeHit
	NumberHits     []ghNumberHit
	AuthorX1       int
	AuthorX2       int
	DateX1         int
	DateX2         int
	LastClickIdx   int
	LastClickTime  time.Time
}

func newIssuesState() issuesState {
	return issuesState{
		State:        "open",
		LastClickIdx: -1,
	}
}

func (m *App) filteredIssues() []github.Issue {
	if m.issueLabelFilter == "" {
		return m.issues
	}
	out := make([]github.Issue, 0, len(m.issues))
	for _, iss := range m.issues {
		for _, lbl := range iss.Labels {
			if strings.EqualFold(lbl, m.issueLabelFilter) {
				out = append(out, iss)
				break
			}
		}
	}
	return out
}

func (m *App) selectedIssue() *github.Issue {
	items := m.filteredIssues()
	if len(items) == 0 {
		return nil
	}
	idx := clamp(m.issuesView.Cursor, 0, len(items)-1)
	iss := items[idx]
	return &iss
}

func (m *App) compactLabelBadgeLabel(count int) string {
	if count <= 1 {
		return " \uf02c "
	}
	if count > 9 {
		return " \uf02c9+ "
	}
	return fmt.Sprintf(" \uf02c%d ", count)
}

func formatRelativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}

func (m *App) newActionLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "새로 만들기"
	case "ja":
		return "新規作成"
	case "zh-CN":
		return "新建"
	case "zh-TW":
		return "新增"
	case "es":
		return "Nuevo"
	case "fr":
		return "Nouveau"
	case "de":
		return "Neu"
	default:
		return "New"
	}
}

func localizePlanningStatusName(lang, name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	key := strings.ToLower(trimmed)
	var table map[string]string
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "ko":
		table = map[string]string{
			"draft":       "초안",
			"backlog":     "백로그",
			"todo":        "할 일",
			"in progress": "진행 중",
			"in review":   "검토 중",
			"done":        "완료",
			"not planned": "계획 안 함",
			"duplicate":   "중복",
		}
	case "ja":
		table = map[string]string{
			"draft":       "下書き",
			"backlog":     "バックログ",
			"todo":        "やること",
			"in progress": "進行中",
			"in review":   "レビュー中",
			"done":        "完了",
			"not planned": "対応予定なし",
			"duplicate":   "重複",
		}
	case "zh-cn":
		table = map[string]string{
			"draft":       "草稿",
			"backlog":     "待办列表",
			"todo":        "待办事项",
			"in progress": "进行中",
			"in review":   "审核中",
			"done":        "完成",
			"not planned": "不打算处理",
			"duplicate":   "重复",
		}
	case "zh-tw":
		table = map[string]string{
			"draft":       "草稿",
			"backlog":     "待辦",
			"todo":        "待辦事項",
			"in progress": "進行中",
			"in review":   "審核中",
			"done":        "完成",
			"not planned": "不打算處理",
			"duplicate":   "重複",
		}
	case "es":
		table = map[string]string{
			"draft":       "Borrador",
			"backlog":     "Backlog",
			"todo":        "Por hacer",
			"in progress": "En curso",
			"in review":   "En revisión",
			"done":        "Hecho",
			"not planned": "No planificado",
			"duplicate":   "Duplicado",
		}
	case "fr":
		table = map[string]string{
			"draft":       "Brouillon",
			"backlog":     "Backlog",
			"todo":        "À faire",
			"in progress": "En cours",
			"in review":   "En revue",
			"done":        "Terminé",
			"not planned": "Non prévu",
			"duplicate":   "Doublon",
		}
	case "de":
		table = map[string]string{
			"draft":       "Entwurf",
			"backlog":     "Backlog",
			"todo":        "Zu erledigen",
			"in progress": "In Arbeit",
			"in review":   "In Prüfung",
			"done":        "Erledigt",
			"not planned": "Nicht geplant",
			"duplicate":   "Duplikat",
		}
	}
	if table != nil {
		if localized, ok := table[key]; ok {
			return localized
		}
	}
	return trimmed
}

func (m *App) planningStatusLabel(st *github.PlanningStatus) string {
	if st == nil {
		return ""
	}
	lang := m.lang
	if m.tr.Lang != "" {
		lang = m.tr.Lang
	}
	return localizePlanningStatusName(lang, st.Name)
}

func planningStatusDisplay(st *github.PlanningStatus) (string, lipgloss.Color, lipgloss.Color) {
	if st == nil {
		return "open", ColorGreen, ColorDiffAddBg
	}
	key := strings.ToLower(strings.TrimSpace(st.Category.Key))
	if strings.EqualFold(strings.TrimSpace(st.Category.State), "CLOSED") || key == "completed" || key == "not_planned" || key == "duplicate" {
		return "closed", ColorPurple, ColorBadgeRemoteBg
	}
	switch key {
	case "started":
		return "open", ColorBlue, ColorDiffAddBg
	case "planned":
		return "open", ColorYellow, ColorDiffAddBg
	default:
		return "open", ColorGreen, ColorDiffAddBg
	}
}

func planningStatusMenuVisual(st github.PlanningStatus) (string, lipgloss.Color) {
	switch strings.ToLower(strings.TrimSpace(st.Category.Key)) {
	case "backlog":
		return "○", ColorTextMuted
	case "planned":
		return "◔", ColorYellow
	case "started":
		return "◐", ColorBlue
	case "completed":
		return "✓", ColorGreen
	case "not_planned":
		return "⊘", ColorTextMuted
	case "duplicate":
		return "⧉", ColorPurple
	default:
		if strings.EqualFold(st.Category.State, "CLOSED") {
			return "✓", ColorPurple
		}
		return "●", ColorGreen
	}
}

func (m *App) stateFilterLabel(state string) string {
	switch m.tr.Lang {
	case "ko":
		switch state {
		case "open":
			return "열림"
		case "closed":
			return "닫힘"
		case "all":
			return "전체"
		}
	case "ja":
		switch state {
		case "open":
			return "オープン"
		case "closed":
			return "クローズ"
		case "all":
			return "すべて"
		}
	case "zh-CN":
		switch state {
		case "open":
			return "开启"
		case "closed":
			return "已关闭"
		case "all":
			return "全部"
		}
	case "zh-TW":
		switch state {
		case "open":
			return "開啟"
		case "closed":
			return "已關閉"
		case "all":
			return "全部"
		}
	}
	return state
}

func (m *App) labelFilterButtonText(activeLabel string) string {
	if activeLabel != "" {
		return truncateText(activeLabel, 14)
	}
	switch m.tr.Lang {
	case "ko":
		return "라벨"
	case "ja":
		return "ラベル"
	case "zh-CN":
		return "标签"
	case "zh-TW":
		return "標籤"
	case "es":
		return "Etiqueta"
	case "fr":
		return "Étiquette"
	case "de":
		return "Label"
	default:
		return "Label"
	}
}

func (m *App) renderListActionHeader(title, state, stateID, activeLabel, labelMenuID, newID, refreshID string, width int, focused bool) (string, []hitRegion) {
	if width <= 0 {
		return "", nil
	}
	tColor := ColorTextBright
	if focused {
		tColor = ColorBlue
	}
	newPill := renderToolbarPill("+", m.newActionLabel(), ColorSelectionFg, true)
	refIcon := "↻"
	if m.busy && ((refreshID == "issue:refresh" && m.busyAction == "refresh_issues") ||
		(refreshID == "pr:refresh" && m.busyAction == "refresh_prs")) {
		refIcon = m.spinner.View()
	}
	refPill := renderToolbarPill(refIcon, "", ColorBlue, false)
	sp1 := surfaceStyle(ColorText, ColorBg).Render(" ")
	rightGroup := newPill + refPill + sp1
	rightW := lipgloss.Width(rightGroup)

	dot := "●"
	dotFg := ColorGreen
	switch state {
	case "closed":
		dotFg = ColorPurple
	case "all":
		dot = "○"
		dotFg = ColorTextMuted
	}
	btnSpace := lipgloss.NewStyle().Background(ColorButtonBg).Render(" ")
	statePill := btnSpace +
		lipgloss.NewStyle().Background(ColorButtonBg).Foreground(dotFg).Bold(true).Render(dot) +
		lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorTextBright).Bold(true).Render(" "+m.stateFilterLabel(state)+" ▾ ")
	stateW := lipgloss.Width(statePill)

	lblIconFg := ColorTextMuted
	labelFg := ColorTextBright
	if activeLabel != "" {
		lblIconFg = ColorBlue
		labelFg = ColorBlue
	}
	buildLabelPill := func(text string) string {
		if text == "" {
			return btnSpace +
				lipgloss.NewStyle().Background(ColorButtonBg).Foreground(lblIconFg).Render("\uf02c") +
				lipgloss.NewStyle().Background(ColorButtonBg).Foreground(labelFg).Render(" ▾ ")
		}
		return btnSpace +
			lipgloss.NewStyle().Background(ColorButtonBg).Foreground(lblIconFg).Render("\uf02c") +
			lipgloss.NewStyle().Background(ColorButtonBg).Foreground(labelFg).Bold(activeLabel != "").Render(" "+text+" ▾ ")
	}
	labelPill := buildLabelPill(m.labelFilterButtonText(activeLabel))
	labelW := lipgloss.Width(labelPill)

	fullLeftW := 2 + lipgloss.Width(title) + 1 + stateW + 1 + labelW
	if fullLeftW+rightW+2 > width {
		newPill = renderToolbarPill("+", "", ColorSelectionFg, true)
		rightGroup = newPill + refPill + sp1
		rightW = lipgloss.Width(rightGroup)
	}
	if labelMenuID != "" && activeLabel == "" && (2+lipgloss.Width(title)+1+stateW+1+labelW+rightW+1 > width) {
		labelPill = buildLabelPill("")
		labelW = lipgloss.Width(labelPill)
	}

	showLabelPill := labelMenuID != "" && width >= rightW+stateW+labelW+8
	reservedLabelW := 0
	if showLabelPill {
		reservedLabelW = 1 + labelW
	}
	maxTitleW := max(4, width-rightW-stateW-reservedLabelW-5)
	leftTitle := surfaceStyle(tColor, ColorBg).Bold(true).Render("  " + truncateText(title, maxTitleW))
	leftTitleW := lipgloss.Width(leftTitle)
	leftStr := leftTitle + sp1 + statePill
	hits := []hitRegion{
		{X1: leftTitleW + 1, X2: leftTitleW + 1 + stateW, ID: stateID},
	}
	if showLabelPill {
		lblX := lipgloss.Width(leftStr) + 1
		leftStr += sp1 + labelPill
		hits = append(hits, hitRegion{X1: lblX, X2: lblX + labelW, ID: labelMenuID})
	}
	leftW := lipgloss.Width(leftStr)

	if gap := width - leftW - rightW; gap >= 2 {
		newX := leftW + gap
		newW := lipgloss.Width(newPill)
		refX := newX + newW
		refW := lipgloss.Width(refPill)
		hits = append(hits,
			hitRegion{X1: newX, X2: newX + newW, ID: newID},
			hitRegion{X1: refX, X2: refX + refW, ID: refreshID},
		)
		return leftStr + surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", gap)) + rightGroup, hits
	}
	return padSurface(leftStr, width, ColorBg), hits
}

func (m *App) renderGHCenteredSpinner(width, listH int) []string {
	return renderCenteredSpinner(width, listH, m.spinner.View(), ColorBg)
}

func (m *App) renderIssuesPane(width, height int) string {
	if width < 8 || height < 4 {
		return ""
	}

	focused := m.focus == FocusMain
	innerW := width
	listH := height - 2
	if listH < 1 {
		listH = 1
	}
	contentW := max(8, innerW-2) // reserve 2 cols on right edge: scrollbar + 1-col breathing gap

	m.issuesView.LabelBadgeHits = m.issuesView.LabelBadgeHits[:0]
	m.issuesView.NumberHits = m.issuesView.NumberHits[:0]
	title := "⊙ " + m.tr.Issues
	hdrRow, hdrHits := m.renderListActionHeader(title, m.issuesView.State, "issues:state_menu", m.issueLabelFilter, "issues:label_menu", "issue:new", "issue:refresh", width, focused)
	m.issuesView.HeaderHits = hdrHits

	lines := make([]string, 0, height)
	lines = append(lines, hdrRow)
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))

	if m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		lines = append(lines, renderEmptyState(width, listH, "⊙", m.tr.IssueNoRemote, ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	if m.ghClient == nil {
		lines = append(lines, renderEmptyState(width, listH, "⊙", m.tr.IssueNeedLogin, ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	if m.ghLoading && (m.ghSwitchingFilter || len(m.issues) == 0) {
		if m.showGHSpinner {
			lines = append(lines, m.renderGHCenteredSpinner(width, listH)...)
		}
		return joinPaneLines(lines, width, height, ColorBg)
	}

	items := m.filteredIssues()
	if len(items) == 0 {
		lines = append(lines, renderEmptyState(width, listH, "⊙", m.emptyStateText("no_issues"), ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	m.issuesView.Cursor = clamp(m.issuesView.Cursor, 0, len(items)-1)
	if m.issuesView.SnapToCursor {
		if m.issuesView.Cursor < m.issuesView.Offset {
			m.issuesView.Offset = m.issuesView.Cursor
		}
		if m.issuesView.Cursor >= m.issuesView.Offset+listH {
			m.issuesView.Offset = m.issuesView.Cursor - listH + 1
		}
		m.issuesView.SnapToCursor = false
	}
	maxOff := len(items) - listH
	if maxOff < 0 {
		maxOff = 0
	}
	m.issuesView.Offset = clamp(m.issuesView.Offset, 0, maxOff)

	sb := renderScrollbar(listH, len(items), m.issuesView.Offset, listH)
	sbGap := padSurface(" ", 1, ColorBg)

	numW := 4
	for r := 0; r < listH; r++ {
		idx := m.issuesView.Offset + r
		if idx >= len(items) {
			break
		}
		if w := 1 + len(strconv.Itoa(items[idx].Number)); w > numW {
			numW = w
		}
	}
	if numW > 7 {
		numW = 7
	}
	prefixW := 2 + numW + 2
	authorW := 4
	dateW := 6
	if contentW < 48 {
		authorW = 0
	}
	if contentW < 40 {
		dateW = 0
	}
	maxCommentDigits := 0
	for _, iss := range items {
		if iss.Comments > 0 {
			if d := len(strconv.Itoa(iss.Comments)); d > maxCommentDigits {
				maxCommentDigits = d
			}
		}
	}
	commentW := 0
	if maxCommentDigits > 0 {
		commentW = maxCommentDigits + 3
	}

	m.issuesView.AuthorX1, m.issuesView.AuthorX2 = 0, 0
	m.issuesView.DateX1, m.issuesView.DateX2 = 0, 0
	{
		rightMetaW := 0
		if authorW > 0 {
			rightMetaW += authorW + 2
		}
		if dateW > 0 {
			if authorW > 0 {
				rightMetaW += dateW + 1
			} else {
				rightMetaW += dateW + 2
			}
		}
		titleAvail := max(8, contentW-prefixW-rightMetaW)
		colX := prefixW + titleAvail
		if authorW > 0 {
			m.issuesView.AuthorX1 = colX + 2
			m.issuesView.AuthorX2 = m.issuesView.AuthorX1 + authorW
			colX = m.issuesView.AuthorX2
		}
		if dateW > 0 {
			if authorW > 0 {
				m.issuesView.DateX1 = colX + 1
			} else {
				m.issuesView.DateX1 = colX + 2
			}
			m.issuesView.DateX2 = m.issuesView.DateX1 + dateW
		}
	}

	for r := 0; r < listH; r++ {
		idx := m.issuesView.Offset + r
		if idx >= len(items) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		iss := items[idx]
		isSel := idx == m.issuesView.Cursor
		bg := ColorBg
		fg := ColorText
		muted := ColorTextMuted
		if isSel {
			if focused {
				bg = ColorSelectionDim
				fg = ColorTextBright
				muted = ColorText
			} else {
				bg = ColorButtonBg
				fg = ColorTextBright
				muted = ColorTextMuted
			}
		}

		numState := "open"
		numColor := ColorGreen
		if strings.EqualFold(iss.State, "closed") {
			numState = "closed"
			numColor = ColorPurple
		}
		numLabel := fmt.Sprintf("●%d", iss.Number)
		numStr := rowStyle(numColor, bg, isSel).Bold(true).Render(padRight("  "+numLabel, prefixW))
		m.issuesView.NumberHits = append(m.issuesView.NumberHits, ghNumberHit{
			X1:     2,
			X2:     2 + lipgloss.Width(numLabel),
			Y:      2 + r,
			Number: iss.Number,
			State:  numState,
		})

		rightMetaW := 0
		if authorW > 0 {
			rightMetaW += authorW + 2
		}
		if dateW > 0 {
			if authorW > 0 {
				rightMetaW += dateW + 1
			} else {
				rightMetaW += dateW + 2
			}
		}
		titleAvail := contentW - prefixW - rightMetaW
		if titleAvail < 8 {
			titleAvail = 8
		}
		titleStyle := rowStyle(fg, bg, isSel)
		if isSel {
			titleStyle = titleStyle.Bold(true)
		}
		sep := rowStyle(fg, bg, isSel).Render("  ")
		sep1 := rowStyle(fg, bg, isSel).Render(" ")

		mKey := fmt.Sprintf("issue:%d", iss.Number)
		commentBadge := ""
		rowCommentW := 0
		if commentW > 0 && iss.Comments > 0 {
			commentBadge = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorYellow).
				Bold(true).
				Render(fmt.Sprintf(" \uf075%d ", iss.Comments))
			rowCommentW = lipgloss.Width(commentBadge)
		}
		labelBadge := ""
		labelBadgeW := 0
		if len(iss.Labels) > 0 {
			labelBadge = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorBlue).
				Render(m.compactLabelBadgeLabel(len(iss.Labels)))
			labelBadgeW = lipgloss.Width(labelBadge)
		}
		showComment := rowCommentW > 0 && titleAvail-rowCommentW-1 >= 4
		showLabel := labelBadgeW > 0
		if showLabel {
			reserved := labelBadgeW + 1
			if showComment {
				reserved += rowCommentW + 1
			}
			if titleAvail-reserved < 4 {
				showLabel = false
			}
		}
		if !showComment && showLabel && titleAvail-labelBadgeW-1 < 4 {
			showLabel = false
		}
		textW := titleAvail
		if showComment {
			textW -= rowCommentW + 1
		}
		if showLabel {
			textW -= labelBadgeW + 1
		}
		textW = max(4, textW)
		dispW := lipgloss.Width(iss.Title)
		if dispW > textW {
			dispW = textW
		}
		if dispW < 1 {
			dispW = 1
		}
		titlePart := m.renderMarqueeTitle(mKey, iss.Title, dispW, isSel, titleStyle)
		if showComment {
			titlePart += sep1 + commentBadge
		}
		if showLabel {
			titlePart += sep1 + labelBadge
			badgeX1 := prefixW + dispW + 1
			if showComment {
				badgeX1 += rowCommentW + 1
			}
			m.issuesView.LabelBadgeHits = append(m.issuesView.LabelBadgeHits, labelBadgeHit{
				X1:     badgeX1,
				X2:     badgeX1 + labelBadgeW,
				Y:      2 + r,
				Labels: iss.Labels,
			})
		}
		if padW := titleAvail - lipgloss.Width(titlePart); padW > 0 {
			titlePart += titleStyle.Render(strings.Repeat(" ", padW))
		}

		row := numStr + titlePart

		hasPrevMeta := false
		if authorW > 0 {
			row += sep + renderAuthorBadge(iss.Author)
			hasPrevMeta = true
		}
		if dateW > 0 {
			metaSep := sep
			if hasPrevMeta {
				metaSep = sep1
			}
			rel := formatCompactRelTime(iss.UpdatedAt, m.lang)
			if rel == "" {
				rel = formatRelativeTime(iss.UpdatedAt)
			}
			row += metaSep + rowStyle(muted, bg, isSel).Render(padLeft(rel, dateW))
		}

		lines = append(lines, padRowRight(row, contentW, bg, isSel)+sb[r]+sbGap)
	}

	return joinPaneLines(lines, width, height, ColorBg)
}

func (m *App) renderMarqueeTitle(key, title string, width int, isSel bool, st lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	if isSel {
		m.lastSelectedSubjW = width
		if m.marqueeOffset > 0 && runewidth.StringWidth(title) > width {
			return st.Render(sliceMarqueeCells(title, m.marqueeOffset, width))
		}
	}
	return st.Render(padRight(title, width))
}
