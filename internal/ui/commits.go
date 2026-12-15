package ui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/papership/sparklegit/internal/git"
)

type commitVisualRow struct {
	CommitIdx   int
	IsConnector bool
	IsTagRow    bool
}

type tagOverflowHit struct {
	X1, X2    int // relative to commits pane innerX
	Y         int // relative to commits pane top row
	CommitIdx int
	Tags      []string
}

type ciIconHit struct {
	X1, X2    int // relative to commits pane innerX
	Y         int // relative to commits pane top row
	CommitIdx int
	Hash      string
}

type commitsState struct {
	Cursor                int
	Offset                int
	SnapToCursor          bool
	LastPaneW             int
	LastClickIdx          int
	LastClickTime         time.Time
	LastClickX            int
	LastClickY            int
	LastClickFromHidden   bool
	VisualRows            []commitVisualRow
	TagOverflowHits       []tagOverflowHit
	CIHits                []ciIconHit
	AuthorX1              int
	AuthorX2              int
	DateX1                int
	DateX2                int
	visualRowsValid       bool
	visualRowsPaneW       int
	visualRowsCommitCount int
	visualRowsCompactTags bool
	commitToVisual        []int
}

func newCommitsState() commitsState {
	return commitsState{LastClickIdx: -1}
}

func (m *App) invalidateCommitVisualRows() {
	m.commitsView.visualRowsValid = false
	m.commitsView.VisualRows = nil
	m.commitsView.commitToVisual = nil
}

func (m *App) selectedCommit() *git.Commit {
	if len(m.commits) == 0 {
		return nil
	}
	idx := clamp(m.commitsView.Cursor, 0, len(m.commits)-1)
	return &m.commits[idx]
}

// visibleCommitsCount returns how many visual commit/connector rows fit in paneH.
func (m *App) visibleCommitsCount(paneH int) int {
	if paneH < 1 {
		return 1
	}
	return paneH
}

func hasConnectorTransition(cells []git.GraphCell) bool {
	for _, c := range cells {
		switch c.Char {
		case "", " ", "│":
			continue
		default:
			return true
		}
	}
	return false
}

func maxGraphCellsForWidth(mainColW int) int {
	// Keep odd count (2*lanes - 1) so the rightmost cell is always a lane column,
	// never a dangling horizontal bridge '─'.
	m := clamp(mainColW/3, 13, 25)
	if m%2 == 0 {
		m--
	}
	return m
}

func collectTagNames(refs []git.Ref) []string {
	var tags []string
	for _, r := range refs {
		if r.Type == "tag" {
			tags = append(tags, r.Name)
		}
	}
	return tags
}

func hasTagRefs(refs []git.Ref) bool {
	for _, r := range refs {
		if r.Type == "tag" {
			return true
		}
	}
	return false
}

func commitsPaneMetrics(width int) (contentW, mainColW, authorW, dateW int) {
	contentW = max(8, width-2) // reserve 2 cols on right edge: scrollbar + 1-col breathing gap

	// Responsive metadata columns so commit subject & author stay roomy without SHA clutter
	dateW = 6
	authorW = 4
	if contentW < 46 {
		authorW = 0
	}
	if contentW < 38 {
		dateW = 0
	}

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
	mainColW = max(16, contentW-rightMetaW)
	return contentW, mainColW, authorW, dateW
}

func (m *App) currentCommitsPaneWidth() int {
	if m.width <= 0 && m.commitsView.LastPaneW >= 8 {
		return m.commitsView.LastPaneW
	}
	_, mainW, _, _, _ := m.layout()
	if m.detailHidden || m.isHorizontalLayout() {
		return mainW
	}
	leftW, _ := m.commitsSplitWidths(mainW)
	return leftW
}

func (m *App) commitHasCIBadge(hash string) bool {
	cs, ok := m.commitChecks[hash]
	return ok && cs != nil && cs.State != "" && cs.State != "none"
}

func (m *App) rebuildCommitVisualRows() {
	m.rebuildCommitVisualRowsWithWidth(m.currentCommitsPaneWidth())
}

func (m *App) rebuildCommitVisualRowsWithWidth(paneW int) {
	if m.commitsView.visualRowsValid &&
		m.commitsView.visualRowsPaneW == paneW &&
		m.commitsView.visualRowsCommitCount == len(m.commits) &&
		m.commitsView.visualRowsCompactTags == m.compactTags {
		return
	}
	_, mainColW, _, _ := commitsPaneMetrics(paneW)
	vRows := make([]commitVisualRow, 0, len(m.commits)*2)
	commitToVis := make([]int, len(m.commits))
	for i := range m.commits {
		commitToVis[i] = len(vRows)
		vRows = append(vRows, commitVisualRow{CommitIdx: i})
		if !m.compactTags && hasTagRefs(m.commits[i].Refs) {
			var grow git.GraphRow
			if i < len(m.graphRows) {
				grow = m.graphRows[i]
			}
			if !commitTagsFitInline(m.commits[i], grow, m.commitHasCIBadge(m.commits[i].Hash), mainColW) {
				vRows = append(vRows, commitVisualRow{CommitIdx: i, IsTagRow: true})
			}
		}
		if i < len(m.graphRows) && hasConnectorTransition(m.graphRows[i].ConnectorCells) {
			vRows = append(vRows, commitVisualRow{CommitIdx: i, IsConnector: true})
		}
	}
	m.commitsView.VisualRows = vRows
	m.commitsView.commitToVisual = commitToVis
	m.commitsView.visualRowsValid = true
	m.commitsView.visualRowsPaneW = paneW
	m.commitsView.visualRowsCommitCount = len(m.commits)
	m.commitsView.visualRowsCompactTags = m.compactTags
}

func (m *App) renderCommitsPane(width, height int) string {
	if width < 8 || height < 2 {
		return ""
	}

	m.commitsView.LastPaneW = width
	m.commitsView.TagOverflowHits = m.commitsView.TagOverflowHits[:0]
	m.commitsView.CIHits = m.commitsView.CIHits[:0]
	m.lastSelectedSubjW = 0
	focused := m.focus == FocusMain
	listH := height
	contentW, mainColW, authorW, dateW := commitsPaneMetrics(width)
	m.commitsView.AuthorX1, m.commitsView.AuthorX2 = 0, 0
	m.commitsView.DateX1, m.commitsView.DateX2 = 0, 0
	{
		colX := mainColW
		if authorW > 0 {
			m.commitsView.AuthorX1 = colX + 2
			m.commitsView.AuthorX2 = m.commitsView.AuthorX1 + authorW
			colX = m.commitsView.AuthorX2
		}
		if dateW > 0 {
			if authorW > 0 {
				m.commitsView.DateX1 = colX + 1
			} else {
				m.commitsView.DateX1 = colX + 2
			}
			m.commitsView.DateX2 = m.commitsView.DateX1 + dateW
		}
	}

	if len(m.commits) == 0 {
		m.invalidateCommitVisualRows()
		if !m.repoDataLoaded || m.repoLoading {
			if !m.showRepoSpinner {
				return joinPaneLines(nil, width, height, ColorBg)
			}
			return joinPaneLines(renderCenteredSpinner(width, height, m.spinner.View(), ColorBg), width, height, ColorBg)
		}
		return joinPaneLines(renderEmptyState(width, listH, "\ue725", m.emptyStateText("no_commits"), ColorBg), width, height, ColorBg)
	}

	m.rebuildCommitVisualRowsWithWidth(width)
	vRows := m.commitsView.VisualRows

	// Keep cursor within scroll window when cursor moved via keyboard/selection
	m.commitsView.Cursor = clamp(m.commitsView.Cursor, 0, len(m.commits)-1)
	if m.commitsView.SnapToCursor {
		cursorV := 0
		if m.commitsView.Cursor >= 0 && m.commitsView.Cursor < len(m.commitsView.commitToVisual) {
			cursorV = m.commitsView.commitToVisual[m.commitsView.Cursor]
		}
		if cursorV < m.commitsView.Offset {
			m.commitsView.Offset = cursorV
		}
		if cursorV >= m.commitsView.Offset+listH {
			m.commitsView.Offset = cursorV - listH + 1
		}
		m.commitsView.SnapToCursor = false
	}
	maxOffset := len(vRows) - listH
	if maxOffset < 0 {
		maxOffset = 0
	}
	m.commitsView.Offset = clamp(m.commitsView.Offset, 0, maxOffset)

	maxGraphCells := maxGraphCellsForWidth(mainColW)

	sb := renderScrollbar(listH, len(vRows), m.commitsView.Offset, listH)
	sbGap := padSurface(" ", 1, ColorBg)
	lines := make([]string, 0, listH)

	for r := 0; r < listH; r++ {
		vIdx := m.commitsView.Offset + r
		if vIdx >= len(vRows) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		vr := vRows[vIdx]
		idx := vr.CommitIdx
		var grow git.GraphRow
		if idx >= 0 && idx < len(m.graphRows) {
			grow = m.graphRows[idx]
		}

		if vr.IsConnector {
			connStr, _ := renderGraphCells(grow.ConnectorCells, maxGraphCells, 0, ColorBg, false)
			lines = append(lines, padSurface(connStr, contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		if idx < 0 || idx >= len(m.commits) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			continue
		}

		cm := m.commits[idx]
		if vr.IsTagRow {
			tagCells := make([]git.GraphCell, len(grow.Cells))
			copy(tagCells, grow.Cells)
			nodeColIdx := grow.NodeCol * 2
			if nodeColIdx >= 0 && nodeColIdx < len(tagCells) {
				if len(cm.Parents) == 0 {
					tagCells[nodeColIdx].Char = " "
				} else {
					tagCells[nodeColIdx].Char = "│"
				}
			}
			minTagCells := max(1, grow.NodeCol*2+1)
			tagGraphStr, tagGraphW := renderGraphCells(tagCells, maxGraphCells, minTagCells, ColorBg, false)
			indent := surfaceStyle(ColorText, ColorBg).Render("  ")
			tagStr, _, ovX, ovW, allTags := renderTagRefBadges(cm.Refs, ColorBg, max(10, contentW-tagGraphW-2))
			if ovW > 0 {
				x1 := tagGraphW + 2 + ovX
				m.commitsView.TagOverflowHits = append(m.commitsView.TagOverflowHits, tagOverflowHit{
					X1:        x1,
					X2:        x1 + ovW,
					Y:         r,
					CommitIdx: idx,
					Tags:      allTags,
				})
			}
			lines = append(lines, padSurface(tagGraphStr+indent+tagStr, contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		isSel := idx == m.commitsView.Cursor
		bg := ColorBg
		fg := ColorText
		mutedFg := ColorTextMuted
		if cm.RemoteOnly && !isSel {
			fg = ColorTextMuted
		}
		if isSel {
			if focused {
				bg = ColorSelectionDim
				fg = ColorTextBright
				mutedFg = ColorText
			} else {
				bg = ColorButtonBg
				fg = ColorTextBright
				mutedFg = ColorTextMuted
			}
		}

		// Commit graph node row + CI + Refs + Subject + Author + Date
		graphStr, graphW := renderGraphCells(grow.Cells, maxGraphCells, 1, bg, isSel)

		ciStr := ""
		ciW := 0
		hasCI := m.commitHasCIBadge(cm.Hash)
		if hasCI {
			badge := renderCIBadge(m.commitChecks[cm.Hash].State)
			if badge != "" {
				badgeW := lipgloss.Width(badge)
				ciStr = badge + rowStyle(fg, bg, isSel).Render(" ")
				ciW = badgeW + 1
				m.commitsView.CIHits = append(m.commitsView.CIHits, ciIconHit{
					X1:        graphW,
					X2:        graphW + badgeW,
					Y:         r,
					CommitIdx: idx,
					Hash:      cm.Hash,
				})
			}
		}

		refStr, refW := renderBranchRefBadges(cm.Refs, bg, isSel, mainColW-graphW-ciW-6)

		subjAvail := max(1, mainColW-graphW-ciW-refW)
		subjStyle := rowStyle(fg, bg, isSel)
		prefixStyle := rowStyle(mutedFg, bg, isSel)
		if isSel {
			subjStyle = subjStyle.Bold(true)
			prefixStyle = prefixStyle.Bold(true)
		}
		var mainCol string
		renderSubj := func(subjW int, padToWidth bool) string {
			if isSel {
				m.lastSelectedSubjW = subjW
				if m.marqueeOffset > 0 && runewidth.StringWidth(cm.Subject) > subjW {
					return subjStyle.Render(sliceMarqueeCells(cm.Subject, m.marqueeOffset, subjW))
				}
			}
			return renderCommitSubject(cm.Subject, subjW, padToWidth, subjStyle, prefixStyle)
		}
		if m.compactTags {
			if tags := collectTagNames(cm.Refs); len(tags) > 0 && subjAvail >= 5 {
				tagPill := StyleBadgeTag.Render(compactTagBadgeLabel(len(tags)))
				tagPillW := lipgloss.Width(tagPill)
				subjTextW := max(1, subjAvail-tagPillW-1)
				subjRendered := renderSubj(subjTextW, true)
				gapBeforeTag := rowStyle(fg, bg, isSel).Render(" ")
				mainCol = graphStr + ciStr + refStr + subjRendered + gapBeforeTag + tagPill
				x1 := graphW + ciW + refW + subjTextW + 1
				m.commitsView.TagOverflowHits = append(m.commitsView.TagOverflowHits, tagOverflowHit{
					X1:        x1,
					X2:        x1 + tagPillW,
					Y:         r,
					CommitIdx: idx,
					Tags:      tags,
				})
			} else {
				subjRendered := renderSubj(subjAvail, true)
				mainCol = graphStr + ciStr + refStr + subjRendered
			}
		} else if commitTagsFitInline(cm, grow, hasCI, mainColW) {
			inlineTagsStr, inlineTagsW := renderInlineTagBadges(cm.Refs, bg, isSel)
			gap2 := rowStyle(fg, bg, isSel).Render("  ")
			subjRendered := renderSubj(runewidth.StringWidth(cm.Subject), false)
			mainCol = graphStr + ciStr + refStr + subjRendered + gap2 + inlineTagsStr
			usedMain := graphW + ciW + refW + runewidth.StringWidth(cm.Subject) + 2 + inlineTagsW
			if rem := mainColW - usedMain; rem > 0 {
				mainCol += rowStyle(fg, bg, isSel).Render(strings.Repeat(" ", rem))
			}
		} else {
			subjRendered := renderSubj(subjAvail, true)
			mainCol = graphStr + ciStr + refStr + subjRendered
		}

		sep := rowStyle(fg, bg, isSel).Render("  ")
		rowStr := mainCol

		if authorW > 0 {
			rowStr += sep + renderAuthorBadge(cm.Author)
		}
		if dateW > 0 {
			relDate := formatCompactRelTime(cm.Date, m.lang)
			if relDate == "" {
				relDate = cm.RelativeDate
			}
			dateSep := sep
			if authorW > 0 {
				dateSep = rowStyle(fg, bg, isSel).Render(" ")
			}
			rowStr += dateSep + rowStyle(mutedFg, bg, isSel).Render(padLeft(relDate, dateW))
		}

		lines = append(lines, padRowRight(rowStr, contentW, bg, isSel)+sb[r]+sbGap)
	}

	return joinPaneLines(lines, width, height, ColorBg)
}

func graphCellsWidth(cells []git.GraphCell, maxCells, minCells int) int {
	end := len(cells)
	for end > minCells {
		ch := cells[end-1].Char
		if ch != "" && ch != " " {
			break
		}
		end--
	}
	if end > maxCells {
		end = maxCells
	}
	usedW := 0
	for i := 0; i < end; i++ {
		ch := cells[i].Char
		if ch == "" {
			ch = " "
		}
		cw := runewidth.StringWidth(ch)
		if cw <= 0 {
			cw = 1
		}
		if usedW+cw > maxCells {
			break
		}
		usedW += cw
	}
	if usedW < minCells {
		usedW = minCells
	}
	return 1 + usedW + 2
}

func renderGraphCells(cells []git.GraphCell, maxCells, minCells int, bg lipgloss.Color, isSel bool) (string, int) {
	end := len(cells)
	for end > minCells {
		ch := cells[end-1].Char
		if ch != "" && ch != " " {
			break
		}
		end--
	}
	truncated := false
	if end > maxCells {
		end = maxCells
		truncated = true
	}

	var gbuf strings.Builder
	gbuf.WriteString(rowStyle(ColorText, bg, isSel).Render(" "))
	usedW := 0
	for i := 0; i < end; i++ {
		cell := cells[i]
		ch := cell.Char
		if ch == "" {
			ch = " "
		}
		if truncated && i == end-1 && ch == "─" {
			ch = "▸"
		}
		cw := runewidth.StringWidth(ch)
		if cw <= 0 {
			ch = " "
			cw = 1
		}
		if usedW+cw > maxCells {
			break
		}
		cStyle := rowStyle(laneColor(cell.ColorIdx), bg, isSel)
		if ch == "↓" {
			cStyle = rowStyle(ColorTextMuted, bg, isSel).Bold(true)
		} else if ch == "↑" || ch == "●" || ch == "◉" || ch == "◆" ||
			ch == "○" || ch == "◎" || ch == "◇" {
			cStyle = cStyle.Bold(true)
		}
		gbuf.WriteString(cStyle.Render(ch))
		usedW += cw
	}
	if usedW < minCells {
		pad := max(0, minCells-usedW)
		gbuf.WriteString(rowStyle(ColorText, bg, isSel).Render(strings.Repeat(" ", pad)))
		usedW += pad
	}
	gbuf.WriteString(rowStyle(ColorText, bg, isSel).Render("  "))
	return gbuf.String(), 1 + usedW + 2
}

func orderedBranchRefs(refs []git.Ref) []git.Ref {
	var headRefs, localRefs, remoteRefs []git.Ref
	for _, r := range refs {
		switch {
		case r.Type == "tag":
			continue
		case r.IsHead:
			headRefs = append(headRefs, r)
		case r.Type == "remote":
			remoteRefs = append(remoteRefs, r)
		default:
			localRefs = append(localRefs, r)
		}
	}
	ordered := make([]git.Ref, 0, len(headRefs)+len(localRefs)+len(remoteRefs))
	ordered = append(ordered, headRefs...)
	ordered = append(ordered, localRefs...)
	ordered = append(ordered, remoteRefs...)
	return ordered
}

func branchRefBadgeLabel(ref git.Ref) string {
	switch {
	case ref.IsHead:
		return " ✓ " + ref.Name + " "
	case ref.Type == "remote":
		return " ☁ " + ref.Name + " "
	default:
		return " " + ref.Name + " "
	}
}

func branchRefBadgesWidth(refs []git.Ref, maxWidth int) int {
	if len(refs) == 0 || maxWidth <= 6 {
		return 0
	}
	ordered := orderedBranchRefs(refs)
	used := 0
	for _, ref := range ordered {
		w := runewidth.StringWidth(branchRefBadgeLabel(ref))
		if used+w+1 > maxWidth {
			break
		}
		used += w + 1
	}
	return used
}

// renderBranchRefBadges renders ONLY branch/remote refs on Line 1 in priority order:
// 1) HEAD branch, 2) local branches, 3) remote branches. Tags are rendered inline when they fit,
// or on a dedicated sub-row otherwise.
func renderBranchRefBadges(refs []git.Ref, rowBg lipgloss.Color, rowSelected bool, maxWidth int) (string, int) {
	if len(refs) == 0 || maxWidth <= 6 {
		return "", 0
	}
	ordered := orderedBranchRefs(refs)
	if len(ordered) == 0 {
		return "", 0
	}

	var out strings.Builder
	used := 0
	space := rowStyle(ColorText, rowBg, rowSelected).Render(" ")

	for _, ref := range ordered {
		label := branchRefBadgeLabel(ref)
		var st lipgloss.Style
		switch {
		case ref.IsHead:
			st = StyleBadgeHead
		case ref.Type == "remote":
			st = StyleBadgeRemote
		default:
			st = StyleBadgeBranch
		}
		rendered := st.Render(label)
		w := lipgloss.Width(rendered)
		if used+w+1 > maxWidth {
			break
		}
		out.WriteString(rendered)
		out.WriteString(space)
		used += w + 1
	}
	return out.String(), used
}

var commitSubjectPrefixRe = regexp.MustCompile(`^[A-Za-z0-9_./-]+(\([^)\s]{1,30}\))?!?: `)

func splitCommitSubjectPrefix(subject string) (prefix, rest string) {
	loc := commitSubjectPrefixRe.FindStringIndex(subject)
	if loc == nil {
		return "", subject
	}
	// Strip the trailing space so prefix ends at ':' and rest begins with the space.
	pfx := subject[:loc[1]-1]
	if len(pfx) > 32 {
		return "", subject
	}
	return pfx, subject[len(pfx):]
}

func renderCommitSubject(subject string, subjW int, padToWidth bool, subjStyle, prefixStyle lipgloss.Style) string {
	clipped := truncateText(subject, subjW)
	if padToWidth {
		clipped = padRight(subject, subjW)
	}
	prefix, _ := splitCommitSubjectPrefix(subject)
	if prefix == "" {
		return subjStyle.Render(clipped)
	}
	if !strings.HasPrefix(clipped, prefix) {
		return prefixStyle.Render(clipped)
	}
	return prefixStyle.Render(prefix) + subjStyle.Render(clipped[len(prefix):])
}

// sliceMarqueeCells returns a display-cell slice of width cols starting at cell
// offset within "<s >   ·   <s>", padding 1 space on CJK rune boundaries so width is exact.
func sliceMarqueeCells(s string, offset, width int) string {
	if width <= 0 {
		return ""
	}
	sW := runewidth.StringWidth(s)
	if sW <= width {
		return padRight(s, width)
	}
	const sep = "   ·   "
	cycleW := sW + runewidth.StringWidth(sep)
	off := ((offset % cycleW) + cycleW) % cycleW
	loop := s + sep + s

	var out strings.Builder
	outW := 0
	col := 0
	for _, r := range loop {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			if col > off && col <= off+width && outW > 0 {
				out.WriteRune(r)
			}
			continue
		}
		rStart := col
		rEnd := col + rw
		col = rEnd
		if rEnd <= off {
			continue
		}
		if rStart >= off+width {
			break
		}
		if rStart < off && rEnd > off {
			gap := min(rEnd-off, width-outW)
			for i := 0; i < gap; i++ {
				out.WriteByte(' ')
				outW++
			}
			continue
		}
		if rEnd > off+width {
			rem := width - outW
			for i := 0; i < rem; i++ {
				out.WriteByte(' ')
				outW++
			}
			break
		}
		out.WriteRune(r)
		outW += rw
	}
	for outW < width {
		out.WriteByte(' ')
		outW++
	}
	return out.String()
}

func compactTagBadgeLabel(count int) string {
	if count <= 1 {
		return " ◇ "
	}
	if count <= 9 {
		return fmt.Sprintf(" ◇%d ", count)
	}
	return " ◇9+ "
}

func inlineTagBadgesWidth(refs []git.Ref) int {
	total := 0
	count := 0
	for _, ref := range refs {
		if ref.Type != "tag" {
			continue
		}
		if count > 0 {
			total++
		}
		total += runewidth.StringWidth(" ◇ " + ref.Name + " ")
		count++
	}
	return total
}

func commitTagsFitInline(cm git.Commit, grow git.GraphRow, hasCI bool, mainColW int) bool {
	tagsW := inlineTagBadgesWidth(cm.Refs)
	if tagsW <= 0 {
		return false
	}
	maxGraphCells := maxGraphCellsForWidth(mainColW)
	graphW := graphCellsWidth(grow.Cells, maxGraphCells, 1)
	ciW := 0
	if hasCI {
		ciW = 2
	}
	refW := branchRefBadgesWidth(cm.Refs, mainColW-graphW-ciW-6)
	subjAvail := max(1, mainColW-graphW-ciW-refW)
	subjW := runewidth.StringWidth(cm.Subject)
	return subjW+2+tagsW <= subjAvail
}

func renderInlineTagBadges(refs []git.Ref, rowBg lipgloss.Color, rowSelected bool) (string, int) {
	var out strings.Builder
	used := 0
	count := 0
	space := rowStyle(ColorText, rowBg, rowSelected).Render(" ")
	for _, ref := range refs {
		if ref.Type != "tag" {
			continue
		}
		if count > 0 {
			out.WriteString(space)
			used++
		}
		rendered := StyleBadgeTag.Render(" ◇ " + ref.Name + " ")
		out.WriteString(rendered)
		used += lipgloss.Width(rendered)
		count++
	}
	return out.String(), used
}

func renderTagRefBadges(refs []git.Ref, rowBg lipgloss.Color, maxWidth int) (string, int, int, int, []string) {
	if len(refs) == 0 || maxWidth <= 6 {
		return "", 0, 0, 0, nil
	}
	tags := collectTagNames(refs)
	if len(tags) == 0 {
		return "", 0, 0, 0, nil
	}

	var out strings.Builder
	used := 0
	space := rowStyle(ColorText, rowBg, false).Render(" ")
	for i, name := range tags {
		rendered := StyleBadgeTag.Render(" ◇ " + name + " ")
		w := lipgloss.Width(rendered)

		rem := len(tags) - i
		needReserve := 0
		if i < len(tags)-1 {
			needReserve = lipgloss.Width(fmt.Sprintf(" +%d ▾ ", rem-1)) + 1
		}
		if used+w+needReserve > maxWidth {
			pill := lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Render(fmt.Sprintf(" +%d ▾ ", rem))
			pw := lipgloss.Width(pill)
			if used+pw <= maxWidth || used == 0 {
				ovX := used
				out.WriteString(pill)
				used += pw
				return out.String(), used, ovX, pw, tags
			}
			break
		}
		out.WriteString(rendered)
		out.WriteString(space)
		used += w + 1
	}
	return out.String(), used, 0, 0, tags
}
