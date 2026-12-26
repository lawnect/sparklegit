package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/papership/sparklegit/internal/git"
)

type changeRowKind int

const (
	changeRowHeader changeRowKind = iota
	changeRowFile
)

type changeRow struct {
	Kind       changeRowKind
	Title      string
	Name       string
	FullPath   string
	IsDir      bool
	Depth      int
	TreePrefix string
	Staged     bool
	File       git.FileChange
}

type changesFocus int

const (
	changesFocusFiles changesFocus = iota
	changesFocusSubject
	changesFocusBody
)

type changesState struct {
	ActiveTab       int // 0 = Unstaged, 1 = Staged
	UnstagedCount   int
	StagedCount     int
	SegHits         []hitRegion
	Cursor          int
	Offset          int
	SnapToCursor    bool
	SubFocus        changesFocus
	Subject         textinput.Model
	Body            textarea.Model
	Amend           bool
	Rows            []changeRow
	Expanded        map[string]bool
	CommitBtnY      int
	CommitBtnX      int
	CommitBtnW      int
	AmendBtnY       int
	AmendBtnX       int
	AmendBtnW       int
	StashBtnY       int
	StashBtnX       int
	StashBtnW       int
	AIBtnY          int
	AIBtnX          int
	AIBtnW          int
	ClearBtnY       int
	ClearBtnX       int
	ClearBtnW       int
	LastClickIdx    int
	LastClickTime   time.Time
	Selected        map[string]bool
	SelectionAnchor int
	Dirty           bool
	lastStatusCount int
	lastActiveTab   int
}

func newChangesState() changesState {
	subj := newUnifiedTextInput()
	subj.Placeholder = "Commit summary (required)..."
	subj.CharLimit = 200
	subj.Width = 40

	body := newUnifiedTextarea()
	body.Placeholder = "Optional extended description..."
	body.SetWidth(40)
	body.SetHeight(4)

	return changesState{
		Subject:         subj,
		Body:            body,
		Expanded:        make(map[string]bool),
		SelectionAnchor: -1,
		Dirty:           true,
		lastActiveTab:   -1,
	}
}

func (m *App) invalidateChangeRows() {
	m.changesView.Dirty = true
}

func (m *App) rebuildChangeRows() {
	if !m.changesView.Dirty &&
		m.changesView.lastStatusCount == len(m.statusFiles) &&
		m.changesView.lastActiveTab == m.changesView.ActiveTab {
		return
	}
	if m.changesView.lastActiveTab != m.changesView.ActiveTab {
		m.clearChangeSelection()
	}
	var unstaged []git.FileChange
	var staged []git.FileChange

	for _, f := range m.statusFiles {
		if f.Staged {
			staged = append(staged, f)
		}
		if f.Unstaged || f.Untracked {
			unstaged = append(unstaged, f)
		}
	}

	m.changesView.UnstagedCount = len(unstaged)
	m.changesView.StagedCount = len(staged)

	src := unstaged
	isStaged := false
	if m.changesView.ActiveTab == 1 {
		src = staged
		isStaged = true
	}

	if m.changesView.Expanded == nil {
		m.changesView.Expanded = make(map[string]bool)
	}
	rows := buildChangeTreeRows(src, isStaged, m.changesView.Expanded)

	m.changesView.Rows = rows
	m.changesView.Dirty = false
	m.changesView.lastStatusCount = len(m.statusFiles)
	m.changesView.lastActiveTab = m.changesView.ActiveTab
	if len(rows) == 0 {
		m.changesView.Cursor = 0
		m.clearChangeSelection()
	} else {
		m.changesView.Cursor = clamp(m.changesView.Cursor, 0, len(rows)-1)
		if m.changesView.SelectionAnchor >= len(rows) {
			m.changesView.SelectionAnchor = len(rows) - 1
		}
		if len(m.changesView.Selected) > 0 {
			valid := make(map[string]bool, len(rows))
			for _, r := range rows {
				valid[changeRowKey(r)] = true
			}
			for k := range m.changesView.Selected {
				if !valid[k] {
					delete(m.changesView.Selected, k)
				}
			}
			if len(m.changesView.Selected) == 0 {
				m.changesView.Selected = nil
			}
		}
	}
}

type changeTreeNode struct {
	Name     string
	FullPath string
	IsDir    bool
	File     *git.FileChange
	Children []*changeTreeNode
	childMap map[string]*changeTreeNode
}

func buildChangeTree(files []git.FileChange, expanded map[string]bool) *changeTreeNode {
	defaultExpand := len(files) <= 50
	root := &changeTreeNode{
		IsDir:    true,
		childMap: make(map[string]*changeTreeNode),
	}
	for i := range files {
		fc := files[i]
		p := filepath.ToSlash(strings.TrimSpace(fc.Path))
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
				child = &changeTreeNode{
					Name:     part,
					FullPath: full,
					IsDir:    !isLastPart,
				}
				if !isLastPart {
					child.childMap = make(map[string]*changeTreeNode)
					if expanded != nil {
						if _, seen := expanded[full]; !seen {
							expanded[full] = defaultExpand
						}
					}
				} else {
					fCopy := fc
					child.File = &fCopy
				}
				cur.childMap[part] = child
				cur.Children = append(cur.Children, child)
			} else if isLastPart {
				fCopy := fc
				child.File = &fCopy
			}
			cur = child
		}
	}

	var sortNode func(n *changeTreeNode)
	sortNode = func(n *changeTreeNode) {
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
	return root
}

func buildChangeTreeRows(files []git.FileChange, staged bool, expanded map[string]bool) []changeRow {
	if len(files) == 0 {
		return nil
	}
	root := buildChangeTree(files, expanded)
	out := make([]changeRow, 0, len(files))
	var walk func(n *changeTreeNode, indent string, depth int)
	walk = func(n *changeTreeNode, indent string, depth int) {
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
				out = append(out, changeRow{
					Kind:       changeRowHeader,
					Name:       c.Name,
					FullPath:   c.FullPath,
					IsDir:      true,
					Depth:      depth,
					TreePrefix: prefix,
					Staged:     staged,
				})
				if expanded[c.FullPath] {
					walk(c, nextIndent, depth+1)
				}
			} else if c.File != nil {
				out = append(out, changeRow{
					Kind:       changeRowFile,
					Name:       c.Name,
					FullPath:   c.FullPath,
					Depth:      depth,
					TreePrefix: prefix,
					Staged:     staged,
					File:       *c.File,
				})
			}
		}
	}
	walk(root, "", 0)
	return out
}

func (m *App) workingDiffFilesOrdered(staged bool) []string {
	var src []git.FileChange
	for _, f := range m.statusFiles {
		if staged && f.Staged {
			src = append(src, f)
		} else if !staged && (f.Unstaged || f.Untracked) {
			src = append(src, f)
		}
	}
	if len(src) == 0 {
		return nil
	}
	root := buildChangeTree(src, nil)
	out := make([]string, 0, len(src))
	var walk func(n *changeTreeNode)
	walk = func(n *changeTreeNode) {
		for _, c := range n.Children {
			if c.IsDir {
				walk(c)
			} else if c.File != nil && c.File.Path != "" {
				out = append(out, c.File.Path)
			}
		}
	}
	walk(root)
	return out
}

func changeRowKey(r changeRow) string {
	if r.IsDir {
		return "dir:" + r.FullPath
	}
	return "file:" + r.File.Path
}

func (m *App) clearChangeSelection() {
	m.changesView.Selected = nil
	m.changesView.SelectionAnchor = -1
}

func (m *App) selectChangeRange(anchor, target int) {
	if len(m.changesView.Rows) == 0 {
		m.clearChangeSelection()
		return
	}
	a := clamp(anchor, 0, len(m.changesView.Rows)-1)
	b := clamp(target, 0, len(m.changesView.Rows)-1)
	lo, hi := min(a, b), max(a, b)
	sel := make(map[string]bool, hi-lo+1)
	for i := lo; i <= hi; i++ {
		sel[changeRowKey(m.changesView.Rows[i])] = true
	}
	m.changesView.Selected = sel
	m.changesView.SelectionAnchor = a
	m.changesView.Cursor = b
}

func (m *App) toggleChangeSelection(idx, prevCursor int) {
	if idx < 0 || idx >= len(m.changesView.Rows) {
		return
	}
	if m.changesView.Selected == nil {
		m.changesView.Selected = make(map[string]bool)
		if prevCursor >= 0 && prevCursor < len(m.changesView.Rows) && prevCursor != idx {
			m.changesView.Selected[changeRowKey(m.changesView.Rows[prevCursor])] = true
		}
	}
	k := changeRowKey(m.changesView.Rows[idx])
	if m.changesView.Selected[k] {
		delete(m.changesView.Selected, k)
		if len(m.changesView.Selected) == 0 {
			m.changesView.Selected = nil
		}
	} else {
		m.changesView.Selected[k] = true
	}
	m.changesView.SelectionAnchor = idx
	m.changesView.Cursor = idx
}

func (m *App) selectedChangeEntry() *changeRow {
	if len(m.changesView.Rows) == 0 {
		return nil
	}
	idx := clamp(m.changesView.Cursor, 0, len(m.changesView.Rows)-1)
	r := m.changesView.Rows[idx]
	return &r
}

func (m *App) changeFilesInFolder(folderPath string, staged bool) []git.FileChange {
	prefix := strings.TrimSuffix(filepath.ToSlash(folderPath), "/") + "/"
	var files []git.FileChange
	for _, f := range m.statusFiles {
		matchTab := (staged && f.Staged) || (!staged && (f.Unstaged || f.Untracked))
		if !matchTab {
			continue
		}
		if strings.HasPrefix(filepath.ToSlash(f.Path), prefix) {
			files = append(files, f)
		}
	}
	return files
}

func (m *App) filesInChangeFolder(folderPath string, staged bool) []string {
	files := m.changeFilesInFolder(folderPath, staged)
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	return paths
}

func pathsFromChangeFiles(files []git.FileChange) []string {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if f.Path != "" {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func (m *App) selectedChangeTargets() (files []git.FileChange, staged bool) {
	staged = m.changesView.ActiveTab == 1
	if len(m.changesView.Rows) == 0 {
		return nil, staged
	}
	seen := make(map[string]bool)
	addFile := func(f git.FileChange) {
		if f.Path == "" || seen[f.Path] {
			return
		}
		seen[f.Path] = true
		files = append(files, f)
	}
	if len(m.changesView.Selected) > 0 {
		for _, r := range m.changesView.Rows {
			if !m.changesView.Selected[changeRowKey(r)] {
				continue
			}
			if r.IsDir {
				for _, f := range m.changeFilesInFolder(r.FullPath, r.Staged) {
					addFile(f)
				}
			} else {
				addFile(r.File)
			}
		}
		return files, staged
	}
	if entry := m.selectedChangeEntry(); entry != nil {
		if entry.IsDir {
			for _, f := range m.changeFilesInFolder(entry.FullPath, entry.Staged) {
				addFile(f)
			}
		} else {
			addFile(entry.File)
		}
	}
	return files, staged
}

func (m *App) changesBatchContextLabel(kind string, count int) string {
	switch m.tr.Lang {
	case "ko":
		switch kind {
		case "stage_folder":
			return fmt.Sprintf("폴더 스테이지 (%d)", count)
		case "unstage_folder":
			return fmt.Sprintf("폴더 스테이지 해제 (%d)", count)
		case "discard_folder":
			return fmt.Sprintf("폴더 변경사항 되돌리기 (%d)", count)
		case "stage_selected":
			return fmt.Sprintf("선택 항목 스테이지 (%d)", count)
		case "unstage_selected":
			return fmt.Sprintf("선택 항목 스테이지 해제 (%d)", count)
		case "discard_selected":
			return fmt.Sprintf("선택 항목 되돌리기 (%d)", count)
		}
	case "ja":
		switch kind {
		case "stage_folder":
			return fmt.Sprintf("フォルダをステージ (%d)", count)
		case "unstage_folder":
			return fmt.Sprintf("フォルダをステージ解除 (%d)", count)
		case "discard_folder":
			return fmt.Sprintf("フォルダの変更を破棄 (%d)", count)
		case "stage_selected":
			return fmt.Sprintf("選択項目をステージ (%d)", count)
		case "unstage_selected":
			return fmt.Sprintf("選択項目をステージ解除 (%d)", count)
		case "discard_selected":
			return fmt.Sprintf("選択項目の変更を破棄 (%d)", count)
		}
	case "zh-CN":
		switch kind {
		case "stage_folder":
			return fmt.Sprintf("暂存文件夹 (%d)", count)
		case "unstage_folder":
			return fmt.Sprintf("取消暂存文件夹 (%d)", count)
		case "discard_folder":
			return fmt.Sprintf("放弃文件夹更改 (%d)", count)
		case "stage_selected":
			return fmt.Sprintf("暂存所选 (%d)", count)
		case "unstage_selected":
			return fmt.Sprintf("取消暂存所选 (%d)", count)
		case "discard_selected":
			return fmt.Sprintf("放弃所选更改 (%d)", count)
		}
	}
	switch kind {
	case "stage_folder":
		return fmt.Sprintf("Stage Folder (%d)", count)
	case "unstage_folder":
		return fmt.Sprintf("Unstage Folder (%d)", count)
	case "discard_folder":
		return fmt.Sprintf("Discard Folder Changes (%d)", count)
	case "stage_selected":
		return fmt.Sprintf("Stage Selected (%d)", count)
	case "unstage_selected":
		return fmt.Sprintf("Unstage Selected (%d)", count)
	case "discard_selected":
		return fmt.Sprintf("Discard Selected (%d)", count)
	default:
		return kind
	}
}

func (m *App) discardFilesSummary(files []git.FileChange, folderPath string) string {
	if folderPath != "" {
		return fmt.Sprintf("%s/ (%d)", strings.TrimSuffix(folderPath, "/"), len(files))
	}
	if len(files) == 1 {
		return files[0].Path
	}
	maxShow := min(3, len(files))
	lines := make([]string, 0, maxShow+1)
	for i := 0; i < maxShow; i++ {
		lines = append(lines, files[i].Path)
	}
	if len(files) > maxShow {
		if m.tr.Lang == "ko" {
			lines = append(lines, fmt.Sprintf("...외 %d개 파일", len(files)-maxShow))
		} else {
			lines = append(lines, fmt.Sprintf("...and %d more files", len(files)-maxShow))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *App) selectedChangeRow() *changeRow {
	if len(m.changesView.Rows) == 0 {
		return nil
	}
	idx := clamp(m.changesView.Cursor, 0, len(m.changesView.Rows)-1)
	r := m.changesView.Rows[idx]
	if r.Kind != changeRowFile || r.IsDir {
		return nil
	}
	return &r
}

func (m *App) changesSplitWidths(totalW int) (leftW, rightW int) {
	// ~38% left for changed files (or user-dragged width), 1 col for '│', ~62% right for Working Diff
	if m.changesLeftWidth > 0 {
		leftW = clamp(m.changesLeftWidth, 18, max(18, totalW-25))
	} else {
		leftW = (totalW * 38) / 100
		if leftW < 22 {
			leftW = totalW / 2
		}
		if totalW-leftW-1 < 24 {
			leftW = max(12, totalW-25)
		}
	}
	rightW = totalW - leftW - 1 // "│"
	if rightW < 10 {
		rightW = 10
		leftW = max(8, totalW-rightW-1)
	}
	return leftW, rightW
}

func (m *App) renderLocalChangesPane(width, height int) string {
	if width < 8 || height < 4 {
		return ""
	}

	m.rebuildChangeRows()
	focused := m.focus == FocusMain
	innerH := height - 2
	if innerH < 1 {
		innerH = 1
	}

	rightTitle := m.tr.DetailWorkingDiff
	if row := m.selectedChangeRow(); row != nil {
		lbl := row.File.Path
		if row.Staged {
			lbl = "[Staged] " + lbl
		}
		rightTitle = m.tr.DetailDiffPrefix + lbl
	}

	leftW, rightW := m.changesSplitWidths(width)
	leftHdr := m.renderChangesSegmentBar(leftW)
	leftLines := m.renderChangeFileList(leftW, innerH)
	rightLines := m.renderWorkingDiffContent(rightW, innerH)

	vSep := surfaceStyle(ColorBorder, ColorBg).Render("│")
	junc := surfaceStyle(ColorBorder, ColorBg).Render("┼")
	allLines := make([]string, 0, height)
	allLines = append(allLines,
		leftHdr+
			vSep+
			renderPaneHeader(rightTitle, "", rightW, focused, ColorBg),
	)
	allLines = append(allLines,
		surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, leftW)))+
			junc+
			surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, rightW))),
	)
	for i := 0; i < innerH; i++ {
		l := padSurface("", leftW, ColorBg)
		if i < len(leftLines) {
			l = leftLines[i]
		}
		r := padSurface("", rightW, ColorBg)
		if i < len(rightLines) {
			r = rightLines[i]
		}
		allLines = append(allLines, l+vSep+r)
	}

	return joinPaneLines(allLines, width, height, ColorBg)
}

func (m *App) renderCommitComposerPane(width, height int) string {
	if width < 8 || height < 4 {
		return ""
	}
	focused := m.focus == FocusDetail
	innerH := max(1, height-2)

	lines := make([]string, 0, height)
	lines = append(lines, renderPaneHeader(m.tr.CommitMsgTitle, "", width, focused, ColorBg))
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))
	lines = append(lines, m.renderCommitForm(width, innerH)...)
	return joinPaneLines(lines, width, height, ColorBg)
}

func (m *App) renderChangesSegmentBar(width int) string {
	m.changesView.SegHits = m.changesView.SegHits[:0]
	segTotal := max(10, width-2)
	segW := max(5, (segTotal-1)/2)
	rightSegW := max(5, segTotal-segW-1)

	renderSeg := func(label string, w int, active bool) string {
		txt := centerText(truncateText(label, max(2, w)), w)
		if active {
			return lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorTextBright).
				Bold(true).
				Render(txt)
		}
		return surfaceStyle(ColorTextMuted, ColorBg).Render(txt)
	}

	leftSeg := renderSeg(fmt.Sprintf(m.tr.SegUnstaged, m.changesView.UnstagedCount), segW, m.changesView.ActiveTab == 0)
	rightSeg := renderSeg(fmt.Sprintf(m.tr.SegStaged, m.changesView.StagedCount), rightSegW, m.changesView.ActiveTab == 1)

	lW := lipgloss.Width(leftSeg)
	rW := lipgloss.Width(rightSeg)
	m.changesView.SegHits = append(m.changesView.SegHits,
		hitRegion{X1: 1, X2: 1 + lW, ID: "changes:seg:0"},
		hitRegion{X1: 1 + lW + 1, X2: 1 + lW + 1 + rW, ID: "changes:seg:1"},
	)

	pad := surfaceStyle(ColorTextMuted, ColorBg).Render(" ")
	return padSurface(pad+leftSeg+pad+rightSeg, width, ColorBg)
}

func (m *App) renderChangeFileList(width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	rows := m.changesView.Rows
	if len(rows) == 0 {
		key := "no_unstaged"
		if m.changesView.ActiveTab == 1 {
			key = "no_staged"
		}
		return renderEmptyState(width, height, "✓", m.emptyStateText(key), ColorBg)
	}

	m.changesView.Cursor = clamp(m.changesView.Cursor, 0, len(rows)-1)
	if m.changesView.SnapToCursor {
		if m.changesView.Cursor < m.changesView.Offset {
			m.changesView.Offset = m.changesView.Cursor
		}
		if m.changesView.Cursor >= m.changesView.Offset+height {
			m.changesView.Offset = m.changesView.Cursor - height + 1
		}
		m.changesView.SnapToCursor = false
	}
	maxOff := len(rows) - height
	if maxOff < 0 {
		maxOff = 0
	}
	m.changesView.Offset = clamp(m.changesView.Offset, 0, maxOff)

	focusedFiles := m.focus == FocusMain && m.changesView.SubFocus == changesFocusFiles
	contentW := max(8, width-2)
	sb := renderScrollbar(height, len(rows), m.changesView.Offset, height)
	sbGap := padSurface(" ", 1, ColorBg)

	for i := 0; i < height; i++ {
		idx := m.changesView.Offset + i
		if idx >= len(rows) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[i]+sbGap)
			continue
		}
		row := rows[idx]
		isCursor := idx == m.changesView.Cursor
		isMultiSel := len(m.changesView.Selected) > 0 && m.changesView.Selected[changeRowKey(row)]
		isSel := isCursor || isMultiSel
		bg := ColorBg
		fg := ColorText
		if isSel {
			if focusedFiles {
				bg = ColorSelectionDim
				fg = ColorTextBright
			} else {
				bg = ColorButtonBg
				fg = ColorTextBright
			}
		}

		if row.IsDir {
			prefix := rowStyle(ColorBorder, bg, isSel).Render(" " + row.TreePrefix)
			icon := "\ue5ff "
			if m.changesView.Expanded[row.FullPath] {
				icon = "\ue5fe "
			}
			iconStr := rowStyle(ColorBlue, bg, isSel).Bold(true).Render(icon)
			nameAvail := max(4, contentW-lipgloss.Width(prefix)-lipgloss.Width(iconStr))
			nameFg := fg
			if !isSel {
				nameFg = ColorTextBright
			}
			nameStr := rowStyle(nameFg, bg, isSel).Bold(true).Render(padRight(row.Name+"/", nameAvail))
			lines = append(lines, padRowRight(prefix+iconStr+nameStr, contentW, bg, isSel)+sb[i]+sbGap)
			continue
		}

		code := row.File.WorkStatus
		if row.Staged {
			code = row.File.IndexStatus
		}
		if row.File.Untracked {
			code = "?"
		}
		if strings.TrimSpace(code) == "" {
			code = "M"
		}

		badgeSt := statusBadgeStyle(code)
		if isSel || !TransparentMode {
			badgeSt = badgeSt.Background(bg)
		}
		badge := badgeSt.Render(code)
		prefix := rowStyle(ColorBorder, bg, isSel).Render(" " + row.TreePrefix)
		space := rowStyle(fg, bg, isSel).Render(" ")
		displayName := row.Name
		if displayName == "" {
			displayName = row.File.Path
		}
		pathAvail := max(4, contentW-lipgloss.Width(prefix)-lipgloss.Width(badge)-1)
		pathStr := rowStyle(fg, bg, isSel).Bold(isCursor && len(m.changesView.Selected) > 1).Render(padRight(displayName, pathAvail))
		lines = append(lines, padRowRight(prefix+badge+space+pathStr, contentW, bg, isSel)+sb[i]+sbGap)
	}

	return lines
}

func (m *App) amendLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "직전 커밋 수정"
	case "ja":
		return "直前のコミットを修正"
	case "zh-CN", "zh-TW":
		return "修改上次提交"
	case "es":
		return "Enmendar"
	case "fr":
		return "Amender"
	case "de":
		return "Nachbessern"
	default:
		lbl := strings.TrimSpace(strings.TrimSuffix(m.tr.AmendLabel, "(Alt+A)"))
		if lbl == "" {
			return "Amend"
		}
		return lbl
	}
}

func (m *App) clearBtnLabel() string {
	switch m.tr.Lang {
	case "ko":
		return "비우기"
	case "ja":
		return "クリア"
	case "zh-CN", "zh-TW":
		return "清空"
	case "es":
		return "Limpiar"
	case "fr":
		return "Effacer"
	case "de":
		return "Leeren"
	default:
		return "Clear"
	}
}

func (m *App) renderCommitForm(width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	innerW := width - 2
	if innerW < 8 {
		innerW = 8
	}

	disabled := m.isCommitComposerBusy()
	amendLabel := m.amendLabel()
	var amendStr string
	if disabled {
		cb := "☐ "
		if m.changesView.Amend {
			cb = "☑ "
		}
		amendStr = surfaceStyle(ColorTextDim, ColorBg).Render(cb + amendLabel)
	} else if m.changesView.Amend {
		amendStr = surfaceStyle(ColorBlue, ColorBg).Bold(true).Render("☑ " + amendLabel)
	} else {
		amendStr = surfaceStyle(ColorTextMuted, ColorBg).Render("☐ " + amendLabel)
	}
	amendW := lipgloss.Width(amendStr)

	commitWord := strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(m.tr.CommitBtn, " (Ctrl+S)"), "✓"))
	if commitWord == "" {
		commitWord = "Commit"
	}
	var stashBtn, clearBtn, commitBtn string
	if disabled {
		stashBtn = renderToolbarPill("◫", m.tr.BtnStash, ColorTextDim, false)
		clearBtn = renderToolbarPill("✕", m.clearBtnLabel(), ColorTextDim, false)
		commitBtn = renderToolbarPill("✓", commitWord, ColorTextDim, false)
	} else {
		stashBtn = renderToolbarPill("◫", m.tr.BtnStash, ColorBlue, false)
		clearBtn = renderToolbarPill("✕", m.clearBtnLabel(), ColorTextMuted, false)
		commitBtn = renderToolbarPill("✓", commitWord, ColorSelectionFg, true)
	}
	aiBtn := ""
	aiW := 0
	if !m.isAIDisabled() {
		aiIcon := "✦"
		if m.aiGenerating {
			aiIcon = m.spinner.View()
		}
		aiBtn = renderToolbarPill(aiIcon, strings.TrimPrefix(m.tr.BtnAIGenerate, "✦ "), ColorPurple, false)
		aiW = lipgloss.Width(aiBtn)
	}
	stashW := lipgloss.Width(stashBtn)
	clearW := lipgloss.Width(clearBtn)
	commitW := lipgloss.Width(commitBtn)
	aiCommitGroup := clearBtn + aiBtn + commitBtn
	aiCommitW := clearW + aiW + commitW
	rightBtnGap := surfaceStyle(ColorTextMuted, ColorBg).Render(" ")
	rightGroupW := stashW + 1 + aiCommitW

	singleRow := 2+amendW+2+rightGroupW <= width-2
	btnRowsCount := 1
	if !singleRow {
		if 2+aiCommitW <= width-2 {
			btnRowsCount = 2
		} else {
			btnRowsCount = 3
		}
	}
	footerRows := btnRowsCount

	inputBg := ColorPanelHeaderBg
	subjBoxW := max(6, width-4)
	innerBoxW := max(4, subjBoxW-2)
	m.changesView.Subject.Width = innerBoxW
	m.changesView.Subject.Prompt = ""
	if disabled {
		m.changesView.Subject.Blur()
		m.changesView.Subject.PromptStyle = surfaceStyle(ColorTextDim, inputBg)
		m.changesView.Subject.TextStyle = surfaceStyle(ColorTextDim, inputBg)
		m.changesView.Subject.PlaceholderStyle = surfaceStyle(ColorTextDim, inputBg)
		m.changesView.Subject.CompletionStyle = surfaceStyle(ColorTextDim, inputBg)
		m.changesView.Subject.Cursor.Style = surfaceStyle(ColorTextDim, inputBg)
	} else {
		m.changesView.Subject.PromptStyle = surfaceStyle(ColorBlue, inputBg)
		m.changesView.Subject.TextStyle = surfaceStyle(ColorTextBright, inputBg)
		m.changesView.Subject.PlaceholderStyle = surfaceStyle(ColorTextMuted, inputBg)
		m.changesView.Subject.CompletionStyle = surfaceStyle(ColorTextDim, inputBg)
		m.changesView.Subject.Cursor.Style = surfaceStyle(ColorTextBright, inputBg)
	}

	// Subtract 3 (subject box) + 2 (body border) + footerRows so bottom action row NEVER clips.
	bodyH := height - 5 - footerRows
	if bodyH < 1 {
		bodyH = 1
	}
	m.changesView.Body.Prompt = ""
	m.changesView.Body.SetWidth(innerBoxW)
	m.changesView.Body.SetHeight(bodyH)
	if disabled {
		m.changesView.Body.Blur()
	}
	for _, st := range []*textarea.Style{&m.changesView.Body.FocusedStyle, &m.changesView.Body.BlurredStyle} {
		textFg := ColorText
		brightFg := ColorTextBright
		phFg := ColorTextMuted
		if disabled {
			textFg = ColorTextDim
			brightFg = ColorTextDim
			phFg = ColorTextDim
		}
		if TransparentMode {
			st.Base = lipgloss.NewStyle().Foreground(textFg)
			st.Text = lipgloss.NewStyle().Foreground(brightFg)
			st.Placeholder = lipgloss.NewStyle().Foreground(phFg)
			st.CursorLine = lipgloss.NewStyle()
			st.EndOfBuffer = lipgloss.NewStyle()
			st.Prompt = lipgloss.NewStyle()
		} else {
			st.Base = lipgloss.NewStyle().Background(inputBg).Foreground(textFg)
			st.Text = lipgloss.NewStyle().Background(inputBg).Foreground(brightFg)
			st.Placeholder = lipgloss.NewStyle().Background(inputBg).Foreground(phFg)
			st.CursorLine = lipgloss.NewStyle().Background(inputBg)
			st.EndOfBuffer = lipgloss.NewStyle().Background(inputBg).Foreground(ColorTextDim)
			st.Prompt = lipgloss.NewStyle().Background(inputBg)
		}
	}

	subjBorder := ColorBorder
	if !disabled && m.focus == FocusDetail && m.changesView.SubFocus == changesFocusSubject {
		subjBorder = ColorBorderActive
	}
	subjBoxSt := lipgloss.NewStyle().
		Foreground(ColorTextBright).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(subjBorder).
		Width(subjBoxW)
	if !TransparentMode {
		subjBoxSt = subjBoxSt.Background(inputBg).BorderBackground(ColorBg)
	}
	subjInner := paintOpaqueBg(m.changesView.Subject.View(), inputBg)
	if !TransparentMode {
		subjInner = padStyledRight(subjInner, innerBoxW, inputBg)
	}
	subjBox := subjBoxSt.Render(subjInner)
	leadPad := surfaceStyle(ColorText, ColorBg).Render("  ")
	for _, l := range strings.Split(subjBox, "\n") {
		lines = append(lines, padSurface(leadPad+l, width, ColorBg))
	}

	if height-len(lines)-footerRows >= 3 {
		bodyBorder := ColorBorder
		if !disabled && m.focus == FocusDetail && m.changesView.SubFocus == changesFocusBody {
			bodyBorder = ColorBorderActive
		}
		bodyBoxSt := lipgloss.NewStyle().
			Foreground(ColorText).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(bodyBorder).
			Width(subjBoxW)
		if !TransparentMode {
			bodyBoxSt = bodyBoxSt.Background(inputBg).BorderBackground(ColorBg)
		}
		rawBody := paintOpaqueBg(m.changesView.Body.View(), inputBg)
		if !TransparentMode {
			bRawLines := strings.Split(rawBody, "\n")
			for bi, bl := range bRawLines {
				bRawLines[bi] = padStyledRight(bl, innerBoxW, inputBg)
			}
			rawBody = strings.Join(bRawLines, "\n")
		}
		bodyBox := bodyBoxSt.Render(rawBody)
		bodyLines := strings.Split(bodyBox, "\n")
		maxBodyLines := max(0, height-len(lines)-footerRows)
		for i := 0; i < len(bodyLines) && i < maxBodyLines; i++ {
			lines = append(lines, padSurface(leadPad+bodyLines[i], width, ColorBg))
		}
	}

	if singleRow {
		y := len(lines)
		rightX := max(2+amendW+2, width-2-rightGroupW)
		gapW := max(1, rightX-(2+amendW))
		m.changesView.AmendBtnY, m.changesView.AmendBtnX, m.changesView.AmendBtnW = y, 2, amendW
		m.changesView.StashBtnY, m.changesView.StashBtnX, m.changesView.StashBtnW = y, rightX, stashW
		clearStart := rightX + stashW + 1
		m.changesView.ClearBtnY, m.changesView.ClearBtnX, m.changesView.ClearBtnW = y, clearStart, clearW
		m.changesView.AIBtnY, m.changesView.AIBtnX, m.changesView.AIBtnW = y, clearStart+clearW, aiW
		m.changesView.CommitBtnY, m.changesView.CommitBtnX, m.changesView.CommitBtnW = y, clearStart+clearW+aiW, commitW
		row := leadPad + amendStr + surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", max(0, gapW))) + stashBtn + rightBtnGap + aiCommitGroup
		lines = append(lines, padSurface(row, width, ColorBg))
	} else if 2+aiCommitW <= width-2 {
		y1 := len(lines)
		m.changesView.AmendBtnY, m.changesView.AmendBtnX, m.changesView.AmendBtnW = y1, 2, amendW
		row1RightX := max(2+amendW+2, width-2-stashW)
		gap1W := max(1, row1RightX-(2+amendW))
		m.changesView.StashBtnY, m.changesView.StashBtnX, m.changesView.StashBtnW = y1, row1RightX, stashW
		lines = append(lines, padSurface(leadPad+amendStr+surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", max(0, gap1W)))+stashBtn, width, ColorBg))

		y2 := len(lines)
		rightX := max(2, width-2-aiCommitW)
		m.changesView.ClearBtnY, m.changesView.ClearBtnX, m.changesView.ClearBtnW = y2, rightX, clearW
		m.changesView.AIBtnY, m.changesView.AIBtnX, m.changesView.AIBtnW = y2, rightX+clearW, aiW
		m.changesView.CommitBtnY, m.changesView.CommitBtnX, m.changesView.CommitBtnW = y2, rightX+clearW+aiW, commitW
		row := surfaceStyle(ColorText, ColorBg).Render(strings.Repeat(" ", max(0, rightX))) + aiCommitGroup
		lines = append(lines, padSurface(row, width, ColorBg))
	} else {
		y1 := len(lines)
		m.changesView.AmendBtnY, m.changesView.AmendBtnX, m.changesView.AmendBtnW = y1, 2, amendW
		lines = append(lines, padSurface(leadPad+amendStr, width, ColorBg))

		y2 := len(lines)
		m.changesView.StashBtnY, m.changesView.StashBtnX, m.changesView.StashBtnW = y2, 2, stashW
		lines = append(lines, padSurface(leadPad+stashBtn, width, ColorBg))

		y3 := len(lines)
		m.changesView.ClearBtnY, m.changesView.ClearBtnX, m.changesView.ClearBtnW = y3, 2, clearW
		m.changesView.AIBtnY, m.changesView.AIBtnX, m.changesView.AIBtnW = y3, 2+clearW, aiW
		m.changesView.CommitBtnY, m.changesView.CommitBtnX, m.changesView.CommitBtnW = y3, 2+clearW+aiW, commitW
		lines = append(lines, padSurface(leadPad+aiCommitGroup, width, ColorBg))
	}

	for len(lines) < height {
		lines = append(lines, padSurface("", width, ColorBg))
	}
	return lines[:min(height, len(lines))]
}
