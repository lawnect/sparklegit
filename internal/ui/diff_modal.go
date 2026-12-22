package ui

import (
	"fmt"
	"hash/maphash"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

type sbsKind int

const (
	sbsContext sbsKind = iota
	sbsAdd
	sbsDel
	sbsHunk
	sbsEmpty
)

type sbsLine struct {
	LeftNum   string
	LeftText  string
	LeftKind  sbsKind
	RightNum  string
	RightText string
	RightKind sbsKind
}

type sideBySideDiffState struct {
	Title        string
	Lines        []sbsLine
	AddCount     int
	DelCount     int
	Offset       int
	BodyH        int
	SBRelX       int
	BodyTopY     int
	TotalVisRows int
	Source       string
	CommitHash   string
	Staged       bool
	Files        []string
	FileIdx      int

	cachedVisRows     []string
	cachedLeftW       int
	cachedRightW      int
	cachedWrap        bool
	cachedTheme       string
	cachedTransparent bool
	cachedLineCount   int
	cachedRawSig      uint64
}

var sbsSigSeed = maphash.MakeSeed()

func sbsLinesSignature(lines []sbsLine) uint64 {
	var h maphash.Hash
	h.SetSeed(sbsSigSeed)
	var kindBuf [2]byte
	for i := range lines {
		ln := &lines[i]
		kindBuf[0] = byte(ln.LeftKind)
		kindBuf[1] = byte(ln.RightKind)
		_, _ = h.Write(kindBuf[:])
		_, _ = h.WriteString(ln.LeftNum)
		_ = h.WriteByte(0)
		_, _ = h.WriteString(ln.LeftText)
		_ = h.WriteByte(0)
		_, _ = h.WriteString(ln.RightNum)
		_ = h.WriteByte(0)
		_, _ = h.WriteString(ln.RightText)
		_ = h.WriteByte(0)
	}
	return h.Sum64()
}

func singleLineVisualWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return lipgloss.Width(s)
		}
	}
	return len(s)
}

func paintSolidBgWithPrefix(s, bgANSI string) string {
	if s == "" || bgANSI == "" {
		return s
	}
	var out strings.Builder
	out.Grow(len(s) + len(bgANSI)*4 + 4)
	out.WriteString(bgANSI)
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && ((s[j] >= '0' && s[j] <= '9') || s[j] == ';') {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				seq := s[i : j+1]
				params := s[i+2 : j]
				out.WriteString(seq)
				if sgrResetsBg(params) && j+1 < len(s) {
					out.WriteString(bgANSI)
				}
				i = j + 1
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	out.WriteString("\x1b[0m")
	return out.String()
}

func (s *sideBySideDiffState) totalRows() int {
	if s.TotalVisRows > 0 {
		return s.TotalVisRows
	}
	return len(s.Lines)
}

func parseHunkStarts(hunkHeader string) (oldStart, newStart int) {
	oldStart, newStart = 1, 1
	// @@ -12,7 +15,9 @@ optional context
	fields := strings.Fields(hunkHeader)
	for _, f := range fields {
		if strings.HasPrefix(f, "-") && len(f) > 1 {
			numPart := strings.SplitN(f[1:], ",", 2)[0]
			if n, err := strconv.Atoi(numPart); err == nil && n >= 0 {
				oldStart = n
			}
		} else if strings.HasPrefix(f, "+") && len(f) > 1 {
			numPart := strings.SplitN(f[1:], ",", 2)[0]
			if n, err := strconv.Atoi(numPart); err == nil && n >= 0 {
				newStart = n
			}
		}
	}
	return oldStart, newStart
}

// parseSideBySideDiff converts a unified diff into paired left/right rows,
// aligning consecutive removed (-) and added (+) blocks side by side.
func parseSideBySideDiff(rawDiff string) ([]sbsLine, int, int) {
	norm := strings.ReplaceAll(rawDiff, "\r\n", "\n")
	if strings.TrimSpace(norm) == "" {
		return nil, 0, 0
	}
	rawLines := strings.Split(norm, "\n")
	out := make([]sbsLine, 0, len(rawLines))
	addCount, delCount := 0, 0
	oldNum, newNum := 1, 1

	var delBuf, addBuf []string
	flushBlocks := func() {
		if len(delBuf) == 0 && len(addBuf) == 0 {
			return
		}
		n := len(delBuf)
		if len(addBuf) > n {
			n = len(addBuf)
		}
		for i := 0; i < n; i++ {
			var ln sbsLine
			if i < len(delBuf) {
				ln.LeftNum = strconv.Itoa(oldNum)
				ln.LeftText = delBuf[i]
				ln.LeftKind = sbsDel
				oldNum++
				delCount++
			} else {
				ln.LeftKind = sbsEmpty
			}
			if i < len(addBuf) {
				ln.RightNum = strconv.Itoa(newNum)
				ln.RightText = addBuf[i]
				ln.RightKind = sbsAdd
				newNum++
				addCount++
			} else {
				ln.RightKind = sbsEmpty
			}
			out = append(out, ln)
		}
		delBuf = delBuf[:0]
		addBuf = addBuf[:0]
	}

	for i, raw := range rawLines {
		if i == len(rawLines)-1 && raw == "" {
			continue
		}
		switch {
		case strings.HasPrefix(raw, "diff --git ") ||
			strings.HasPrefix(raw, "index ") ||
			strings.HasPrefix(raw, "new file mode") ||
			strings.HasPrefix(raw, "deleted file mode") ||
			strings.HasPrefix(raw, "similarity index") ||
			strings.HasPrefix(raw, "rename from ") ||
			strings.HasPrefix(raw, "rename to ") ||
			strings.HasPrefix(raw, "--- ") ||
			strings.HasPrefix(raw, "+++ ") ||
			strings.HasPrefix(raw, `\ No newline`):
			flushBlocks()
		case strings.HasPrefix(raw, "@@"):
			flushBlocks()
			oldNum, newNum = parseHunkStarts(raw)
			out = append(out, sbsLine{
				LeftKind:  sbsHunk,
				LeftText:  raw,
				RightKind: sbsHunk,
				RightText: raw,
			})
		case strings.HasPrefix(raw, "-"):
			delBuf = append(delBuf, strings.ReplaceAll(raw[1:], "\t", "    "))
		case strings.HasPrefix(raw, "+"):
			addBuf = append(addBuf, strings.ReplaceAll(raw[1:], "\t", "    "))
		case strings.HasPrefix(raw, " "):
			flushBlocks()
			txt := strings.ReplaceAll(raw[1:], "\t", "    ")
			out = append(out, sbsLine{
				LeftNum:   strconv.Itoa(oldNum),
				LeftText:  txt,
				LeftKind:  sbsContext,
				RightNum:  strconv.Itoa(newNum),
				RightText: txt,
				RightKind: sbsContext,
			})
			oldNum++
			newNum++
		default:
			flushBlocks()
			txt := strings.ReplaceAll(raw, "\t", "    ")
			out = append(out, sbsLine{
				LeftText:  txt,
				LeftKind:  sbsContext,
				RightText: txt,
				RightKind: sbsContext,
			})
		}
	}
	flushBlocks()
	return out, addCount, delCount
}

func (m *App) openSideBySideDiffModal(title, rawDiff string) {
	m.openSideBySideDiffModalWithContext(title, rawDiff, "", "", false, nil, -1)
}

func (m *App) openSideBySideDiffModalWithContext(title, rawDiff, source, commitHash string, staged bool, files []string, fileIdx int) {
	m.closeModal()
	parsed, adds, dels := parseSideBySideDiff(rawDiff)
	m.modal.Kind = ModalSideBySideDiff
	m.modal.SBSDiff = sideBySideDiffState{
		Title:      title,
		Lines:      parsed,
		AddCount:   adds,
		DelCount:   dels,
		Offset:     0,
		Source:     source,
		CommitHash: commitHash,
		Staged:     staged,
		Files:      append([]string(nil), files...),
		FileIdx:    fileIdx,
	}
}

func (m *App) sbsFooterLabels(staged bool) (prevLbl, nextLbl, stageLbl string) {
	switch m.tr.Lang {
	case "ko":
		prevLbl = "↑ 이전 파일"
		nextLbl = "↓ 다음 파일"
		if staged {
			stageLbl = "− 언스테이지"
		} else {
			stageLbl = "+ 스테이지"
		}
	case "ja":
		prevLbl = "↑ 前のファイル"
		nextLbl = "↓ 次のファイル"
		if staged {
			stageLbl = "− アンステージ"
		} else {
			stageLbl = "+ ステージ"
		}
	case "zh-CN":
		prevLbl = "↑ 上一个文件"
		nextLbl = "↓ 下一个文件"
		if staged {
			stageLbl = "− 取消暂存"
		} else {
			stageLbl = "+ 暂存"
		}
	case "zh-TW":
		prevLbl = "↑ 上一個檔案"
		nextLbl = "↓ 下一個檔案"
		if staged {
			stageLbl = "− 取消暫存"
		} else {
			stageLbl = "+ 暫存"
		}
	default:
		prevLbl = "↑ Prev File"
		nextLbl = "↓ Next File"
		if staged {
			stageLbl = "− Unstage"
		} else {
			stageLbl = "+ Stage"
		}
	}
	return prevLbl, nextLbl, stageLbl
}

func (m *App) renderModalWrapAndCloseRight(innerW, reservedLeft int, wrapID, closeID string) (rightStr string, wrapW, closeW int) {
	closeBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(ColorTextMuted).
		Render(" ✕ ")
	closeW = lipgloss.Width(closeBtn)

	wrapIcon := "☐"
	wrapFg := ColorTextMuted
	if m.wordWrap {
		wrapIcon = "☑"
		wrapFg = ColorBlue
	}
	wrapBtn := lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(wrapFg).
		Bold(m.wordWrap).
		Render(" " + wrapIcon + " " + m.wordWrapLabel() + " ")
	wrapW = lipgloss.Width(wrapBtn)
	if innerW < closeW+wrapW+reservedLeft+10 {
		wrapBtn = lipgloss.NewStyle().
			Background(ColorButtonBg).
			Foreground(wrapFg).
			Bold(m.wordWrap).
			Render(" " + wrapIcon + " ")
		wrapW = lipgloss.Width(wrapBtn)
	}
	sp := lipgloss.NewStyle().Background(ColorSidebarBg).Render(" ")
	wrapX := innerW - closeW - 1 - wrapW
	m.modal.RelHits = append(m.modal.RelHits,
		modalHit{X1: wrapX, X2: wrapX + wrapW, Y: 0, ID: wrapID},
		modalHit{X1: innerW - closeW, X2: innerW, Y: 0, ID: closeID},
	)
	return wrapBtn + sp + closeBtn, wrapW, closeW
}

func (m *App) renderSideBySideDiffModal(innerW, innerH int) string {
	s := &m.modal.SBSDiff

	statsStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorGreen).Bold(true).Render(fmt.Sprintf(" +%d", s.AddCount)) +
		lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorRed).Bold(true).Render(fmt.Sprintf(" -%d ", s.DelCount))
	statsW := lipgloss.Width(statsStr)

	rightBtns, wrapW, closeW := m.renderModalWrapAndCloseRight(innerW, statsW, "sbs:toggle_wrap", "modal:close")

	titleMax := max(8, innerW-closeW-wrapW-1-statsW-2)
	titleStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).
		Render("  " + truncateText(s.Title, titleMax-2))
	gapW := max(1, innerW-lipgloss.Width(titleStr)-statsW-lipgloss.Width(rightBtns))
	hdrGap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	hdrRow := titleStr + statsStr + hdrGap + rightBtns

	lines := make([]string, 0, innerH)
	lines = append(lines, hdrRow, m.modalDashDiv(innerW))

	bodyH := max(4, innerH-4)
	s.BodyH = bodyH
	s.BodyTopY = len(lines)
	contentW := max(20, innerW-1)
	s.SBRelX = contentW
	leftW := max(8, (contentW-1)/2)
	rightW := max(8, contentW-1-leftW)

	if len(s.Lines) == 0 {
		s.TotalVisRows = 0
		s.cachedVisRows = nil
		s.cachedLineCount = 0
		empty := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  " + m.tr.NoDiff)
		lines = append(lines, padStyledRight(empty, innerW, ColorSidebarBg))
		blankRow := padStyledRight("", innerW, ColorSidebarBg)
		for i := 1; i < bodyH; i++ {
			lines = append(lines, blankRow)
		}
	} else {
		rawSig := sbsLinesSignature(s.Lines)
		if s.cachedVisRows == nil ||
			s.cachedLeftW != leftW ||
			s.cachedRightW != rightW ||
			s.cachedWrap != m.wordWrap ||
			s.cachedTheme != m.theme.Name ||
			s.cachedTransparent != TransparentMode ||
			s.cachedLineCount != len(s.Lines) ||
			s.cachedRawSig != rawSig {
			s.cachedVisRows = buildSideBySideVisRows(s.Lines, leftW, rightW, m.wordWrap)
			s.cachedLeftW = leftW
			s.cachedRightW = rightW
			s.cachedWrap = m.wordWrap
			s.cachedTheme = m.theme.Name
			s.cachedTransparent = TransparentMode
			s.cachedLineCount = len(s.Lines)
			s.cachedRawSig = rawSig
		}
		visRows := s.cachedVisRows

		s.TotalVisRows = len(visRows)
		maxOff := max(0, len(visRows)-bodyH)
		s.Offset = clamp(s.Offset, 0, maxOff)
		sb := renderScrollbarOn(bodyH, len(visRows), s.Offset, bodyH, ColorSidebarBg)

		var emptyVisRow string
		if s.Offset+bodyH > len(visRows) {
			midSep := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("│")
			emptyVisRow = padStyledRight(strings.Repeat(" ", max(0, leftW))+midSep, contentW, ColorSidebarBg)
		}

		for r := 0; r < bodyH; r++ {
			idx := s.Offset + r
			if idx >= len(visRows) {
				lines = append(lines, emptyVisRow+sb[r])
				continue
			}
			lines = append(lines, visRows[idx]+sb[r])
		}
	}

	m.appendSBSDiffFooter(&lines, innerW, s)
	return strings.Join(lines, "\n")
}

func buildSideBySideVisRows(sbsLines []sbsLine, leftW, rightW int, wordWrap bool) []string {
	midSep := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorBorder).Render("│")
	blankLeft := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", max(0, leftW)))
	blankRight := blankLeft
	if rightW != leftW {
		blankRight = lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", max(0, rightW)))
	}

	maxW := max(leftW, rightW)
	spaces := strings.Repeat(" ", max(0, maxW))

	type kindPalette struct {
		bg        lipgloss.Color
		prefix    string
		numSt     lipgloss.Style
		txtSt     lipgloss.Style
		hunkSt    lipgloss.Style
		blankNumL string
		blankNumR string
	}
	leftNumW := 5
	if leftW < 18 {
		leftNumW = 0
	}
	rightNumW := 5
	if rightW < 18 {
		rightNumW = 0
	}
	makePalette := func(bg, numFg, txtFg lipgloss.Color, prefix string) kindPalette {
		numSt := lipgloss.NewStyle().Background(bg).Foreground(numFg)
		txtSt := lipgloss.NewStyle().Background(bg).Foreground(txtFg)
		hunkSt := lipgloss.NewStyle().Background(bg).Foreground(txtFg).Bold(true)
		bNumL := ""
		if leftNumW > 0 {
			bNumL = numSt.Render(spaces[:leftNumW])
		}
		bNumR := ""
		if rightNumW > 0 {
			bNumR = numSt.Render(spaces[:rightNumW])
		}
		return kindPalette{
			bg:        bg,
			prefix:    prefix,
			numSt:     numSt,
			txtSt:     txtSt,
			hunkSt:    hunkSt,
			blankNumL: bNumL,
			blankNumR: bNumR,
		}
	}
	palettes := [4]kindPalette{
		sbsContext: makePalette(ColorSidebarBg, ColorTextDim, ColorText, " "),
		sbsAdd:     makePalette(ColorDiffAddBg, ColorGreen, ColorGreen, "+"),
		sbsDel:     makePalette(ColorDiffDelBg, ColorRed, ColorRed, "-"),
		sbsHunk:    makePalette(ColorDiffHunkBg, ColorCyan, ColorCyan, " "),
	}

	renderHalfLines := func(num, text string, kind sbsKind, w int, isLeft bool) []string {
		if kind == sbsEmpty {
			if isLeft {
				return []string{blankLeft}
			}
			return []string{blankRight}
		}
		p := &palettes[sbsContext]
		if kind >= 0 && int(kind) < len(palettes) {
			p = &palettes[kind]
		}
		expanded := text
		if strings.ContainsRune(expanded, '\t') {
			expanded = strings.ReplaceAll(expanded, "\t", "    ")
		}
		if kind == sbsHunk {
			hunkAvail := max(4, w-2)
			var sub []string
			if wordWrap {
				if singleLineVisualWidth(expanded) <= hunkAvail {
					sub = []string{expanded}
				} else {
					sub = wrapPlainLines(expanded, hunkAvail)
				}
			} else {
				sub = []string{truncateText(expanded, hunkAvail)}
			}
			out := make([]string, len(sub))
			for si, sl := range sub {
				if !strings.ContainsRune(sl, '\x1b') {
					if padW := w - 1 - singleLineVisualWidth(sl); padW >= 0 {
						out[si] = p.hunkSt.Render(" " + sl + spaces[:padW])
						continue
					}
				}
				out[si] = padStyledRight(p.hunkSt.Render(" "+sl), w, p.bg)
			}
			return out
		}
		numW := leftNumW
		blankNum := p.blankNumL
		if !isLeft {
			numW = rightNumW
			blankNum = p.blankNumR
		}
		txtAvail := max(4, w-numW-1)
		var sub []string
		if wordWrap {
			if singleLineVisualWidth(expanded) <= txtAvail {
				sub = []string{expanded}
			} else {
				sub = wrapPlainLines(expanded, txtAvail)
			}
		} else {
			sub = []string{truncateText(expanded, txtAvail)}
		}
		out := make([]string, len(sub))
		for si, sl := range sub {
			numPart := ""
			if numW > 0 {
				if si == 0 {
					numPart = p.numSt.Render(padLeft(num, numW-1) + " ")
				} else {
					numPart = blankNum
				}
			}
			pfx := " "
			if si == 0 {
				pfx = p.prefix
			}
			if !strings.ContainsRune(sl, '\x1b') {
				if padW := w - numW - 1 - singleLineVisualWidth(sl); padW >= 0 {
					out[si] = numPart + p.txtSt.Render(pfx+sl+spaces[:padW])
					continue
				}
			}
			out[si] = padStyledRight(numPart+p.txtSt.Render(pfx+sl), w, p.bg)
		}
		return out
	}

	visRows := make([]string, 0, len(sbsLines))
	for i := range sbsLines {
		ln := &sbsLines[i]
		lRows := renderHalfLines(ln.LeftNum, ln.LeftText, ln.LeftKind, leftW, true)
		rRows := renderHalfLines(ln.RightNum, ln.RightText, ln.RightKind, rightW, false)
		rowN := max(len(lRows), len(rRows))
		for k := 0; k < rowN; k++ {
			lStr := blankLeft
			if k < len(lRows) {
				lStr = lRows[k]
			}
			rStr := blankRight
			if k < len(rRows) {
				rStr = rRows[k]
			}
			visRows = append(visRows, lStr+midSep+rStr)
		}
	}
	return visRows
}

func (m *App) appendSBSDiffFooter(lines *[]string, innerW int, s *sideBySideDiffState) {
	*lines = append(*lines, m.modalDashDiv(innerW))
	footerY := len(*lines)

	prevLbl, nextLbl, stageLbl := m.sbsFooterLabels(s.Staged)
	closeBtn := lipgloss.NewStyle().
		Background(ColorSelectionBg).
		Foreground(ColorSelectionFg).
		Bold(true).
		Padding(0, 2).
		Render(m.tr.BtnClose)
	closeW := lipgloss.Width(closeBtn)

	type footerBtn struct {
		id  string
		str string
		w   int
	}
	var rightBtns []footerBtn
	if s.Source == "working" {
		stageFg := ColorGreen
		if s.Staged {
			stageFg = ColorOrange
		}
		var stageStr string
		if m.busyAction == "sbs_stage" {
			sp := paintSolidBg(lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Bold(true).Render(m.spinner.View()), ColorButtonBg)
			stageStr = lipgloss.NewStyle().Background(ColorButtonBg).Padding(0, 1).Render(sp) +
				lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorTextDim).Bold(true).Render(" "+stageLbl)
		} else {
			stageStr = lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(stageFg).
				Bold(true).
				Padding(0, 1).
				Render(stageLbl)
		}
		rightBtns = append(rightBtns, footerBtn{id: "sbs:toggle_stage", str: stageStr, w: lipgloss.Width(stageStr)})
	}
	if m.busyAction == "sbs_stage" {
		closeBtn = lipgloss.NewStyle().
			Background(ColorSelectionBg).
			Foreground(ColorTextDim).
			Bold(true).
			Padding(0, 2).
			Render(m.tr.BtnClose)
		closeW = lipgloss.Width(closeBtn)
	}
	rightBtns = append(rightBtns, footerBtn{id: "modal:close", str: closeBtn, w: closeW})

	totalRightW := 0
	for _, b := range rightBtns {
		totalRightW += b.w
	}

	leftStr := ""
	leftW := 0
	if len(s.Files) > 1 && s.FileIdx >= 0 && s.FileIdx < len(s.Files) {
		canPrev := s.FileIdx > 0
		canNext := s.FileIdx < len(s.Files)-1
		prevFg := ColorButtonFg
		if !canPrev {
			prevFg = ColorTextMuted
		}
		nextFg := ColorButtonFg
		if !canNext {
			nextFg = ColorTextMuted
		}
		buildLeft := func(pLbl, nLbl string, showPos bool) (string, string, string, string, int, int, int) {
			pStr := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(prevFg).Padding(0, 1).Render(pLbl)
			sep := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBorder).Render("│")
			nStr := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(nextFg).Padding(0, 1).Render(nLbl)
			posStr := ""
			if showPos {
				posStr = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).
					Render(fmt.Sprintf(" %d / %d", s.FileIdx+1, len(s.Files)))
			}
			pw := lipgloss.Width(pStr)
			sw := lipgloss.Width(sep)
			nw := lipgloss.Width(nStr)
			tot := pw + sw + nw + lipgloss.Width(posStr)
			return pStr, sep, nStr, posStr, pw, sw, tot
		}

		pStr, sep, nStr, posStr, pw, sw, tot := buildLeft(prevLbl, nextLbl, true)
		if tot+1+totalRightW > innerW {
			pStr, sep, nStr, posStr, pw, sw, tot = buildLeft(prevLbl, nextLbl, false)
		}
		if tot+1+totalRightW > innerW {
			pStr, sep, nStr, posStr, pw, sw, tot = buildLeft("↑", "↓", true)
		}
		if tot+1+totalRightW > innerW {
			pStr, sep, nStr, posStr, pw, sw, tot = buildLeft("↑", "↓", false)
		}
		if tot+1+totalRightW <= innerW {
			nw := lipgloss.Width(nStr)
			leftStr = pStr + sep + nStr + posStr
			leftW = tot
			m.modal.RelHits = append(m.modal.RelHits,
				modalHit{X1: 0, X2: pw, Y: footerY, ID: "sbs:prev_file"},
				modalHit{X1: pw + sw, X2: pw + sw + nw, Y: footerY, ID: "sbs:next_file"},
			)
		}
	}

	gapW := max(1, innerW-leftW-totalRightW)
	gap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	curX := leftW + gapW
	var row strings.Builder
	row.WriteString(leftStr)
	row.WriteString(gap)
	for _, b := range rightBtns {
		m.modal.RelHits = append(m.modal.RelHits, modalHit{
			X1: curX,
			X2: curX + b.w,
			Y:  footerY,
			ID: b.id,
		})
		row.WriteString(b.str)
		curX += b.w
	}
	*lines = append(*lines, padStyledRight(row.String(), innerW, ColorSidebarBg))
}

type filePreviewState struct {
	RelPath         string
	Hash            string
	ShortHash       string
	RawText         string
	ImageOut        string
	BinaryMsg       string
	Truncated       bool
	Offset          int
	BodyH           int
	SBRelX          int
	BodyTopY        int
	TotalRows       int
	LastWidth       int
	LastWrap        bool
	LastTheme       string
	LastTransparent bool
	Rendered        []string
}

func (m *App) openFilePreviewModal(relPath, hash, rawText, imageOut, binaryMsg string, truncated bool) {
	m.closeModal()
	short := hash
	if len(short) > 8 {
		short = short[:8]
	}
	m.modal.Kind = ModalFilePreview
	m.modal.FilePreview = filePreviewState{
		RelPath:   relPath,
		Hash:      hash,
		ShortHash: short,
		RawText:   rawText,
		ImageOut:  imageOut,
		BinaryMsg: binaryMsg,
		Truncated: truncated,
	}
}

func formatFilePreviewModalLines(relPath, rawText, truncMsg string, truncated bool, width int, wordWrap bool) []string {
	dimSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextDim)
	mutedSt := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted)
	bgSt := lipgloss.NewStyle().Background(ColorSidebarBg)
	bgANSI := bgANSIPrefix(ColorSidebarBg)

	codeW := max(8, width-9) // "  %4d │ " is 9 cols
	expanded := rawText
	if strings.ContainsRune(expanded, '\r') {
		expanded = strings.ReplaceAll(expanded, "\r\n", "\n")
	}
	if strings.ContainsRune(expanded, '\t') {
		expanded = strings.ReplaceAll(expanded, "\t", "    ")
	}

	hlLines := highlightCodeLines(relPath, expanded, ColorSidebarBg)
	out := make([]string, 0, len(hlLines))
	contPrefix := dimSt.Render("       │ ")
	spaces := strings.Repeat(" ", max(4, width))
	padCache := make([]string, max(0, width)+1)
	padFor := func(w int) string {
		if w <= 0 {
			return ""
		}
		if w < len(padCache) && padCache[w] != "" {
			return padCache[w]
		}
		p := bgSt.Render(spaces[:w])
		if w < len(padCache) {
			padCache[w] = p
		}
		return p
	}

	for i, hl := range hlLines {
		var sub []string
		if ansi.StringWidth(hl) <= codeW {
			sub = []string{hl}
		} else if wordWrap {
			sub = strings.Split(ansi.Hardwrap(hl, codeW, true), "\n")
		} else {
			sub = []string{ansi.Truncate(hl, codeW, "…")}
		}
		if len(sub) == 0 {
			sub = []string{""}
		}

		numStr := strconv.Itoa(i + 1)
		numPad := 0
		if len(numStr) < 4 {
			numPad = 4 - len(numStr)
		}
		firstPrefixW := 5 + max(4, len(numStr))
		firstPrefix := dimSt.Render("  " + spaces[:numPad] + numStr + " │ ")

		for si, sl := range sub {
			prefix := contPrefix
			prefixW := 9
			if si == 0 {
				prefix = firstPrefix
				prefixW = firstPrefixW
			}
			painted := paintSolidBgWithPrefix(sl, bgANSI)
			slW := ansi.StringWidth(sl)
			if prefixW+slW > width {
				out = append(out, padStyledRight(prefix+painted, width, ColorSidebarBg))
				continue
			}
			out = append(out, prefix+painted+padFor(width-prefixW-slW))
		}
	}
	if truncated && truncMsg != "" {
		out = append(out, padStyledRight(mutedSt.Render("  "+truncMsg), width, ColorSidebarBg))
	}
	return out
}

func (m *App) renderFilePreviewModal(innerW, innerH int) string {
	fp := &m.modal.FilePreview

	hashPart := ""
	if fp.ShortHash != "" {
		hashPart = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(" @" + fp.ShortHash)
	}
	hashW := lipgloss.Width(hashPart)
	rightBtns, wrapW, closeW := m.renderModalWrapAndCloseRight(innerW, hashW, "fp:toggle_wrap", "fp:close")

	icon, iconFg := fileTypeGlyph(filepath.Base(fp.RelPath))
	iconStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(iconFg).Render("  " + icon)
	iconW := lipgloss.Width(iconStr)
	titleMax := max(6, innerW-closeW-wrapW-1-hashW-iconW-1)
	pathStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).
		Render(truncateText(fp.RelPath, titleMax))
	gapW := max(1, innerW-iconW-lipgloss.Width(pathStr)-hashW-lipgloss.Width(rightBtns))
	hdrGap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	hdrRow := iconStr + pathStr + hashPart + hdrGap + rightBtns

	lines := make([]string, 0, innerH)
	lines = append(lines, hdrRow, m.modalDashDiv(innerW))

	bodyH := max(4, innerH-4)
	fp.BodyH = bodyH
	fp.BodyTopY = len(lines)
	contentW := max(8, innerW-2)
	fp.SBRelX = innerW - 2

	if fp.LastWidth != contentW || fp.LastWrap != m.wordWrap || fp.LastTheme != m.theme.Name || fp.LastTransparent != TransparentMode || fp.Rendered == nil {
		switch {
		case fp.ImageOut != "":
			rawImg := strings.Split(strings.TrimSuffix(fp.ImageOut, "\n"), "\n")
			fp.Rendered = make([]string, 0, len(rawImg)+2)
			fp.Rendered = append(fp.Rendered, padStyledRight("", contentW, ColorSidebarBg))
			for _, il := range rawImg {
				fp.Rendered = append(fp.Rendered, padStyledRight("  "+il, contentW, ColorSidebarBg))
			}
		case fp.BinaryMsg != "":
			fp.Rendered = []string{
				padStyledRight(lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render("  "+fp.BinaryMsg), contentW, ColorSidebarBg),
			}
		default:
			fp.Rendered = formatFilePreviewModalLines(fp.RelPath, fp.RawText, m.tr.FileTruncated, fp.Truncated, contentW, m.wordWrap)
		}
		fp.LastWidth = contentW
		fp.LastWrap = m.wordWrap
		fp.LastTheme = m.theme.Name
		fp.LastTransparent = TransparentMode
	}

	fp.TotalRows = len(fp.Rendered)
	maxOff := max(0, fp.TotalRows-bodyH)
	fp.Offset = clamp(fp.Offset, 0, maxOff)
	sb := renderScrollbarOn(bodyH, fp.TotalRows, fp.Offset, bodyH, ColorSidebarBg)
	sbGap := padStyledRight(" ", 1, ColorSidebarBg)
	var emptyRow string
	if fp.Offset+bodyH > len(fp.Rendered) {
		emptyRow = padStyledRight("", contentW, ColorSidebarBg)
	}

	for r := 0; r < bodyH; r++ {
		idx := fp.Offset + r
		row := emptyRow
		if idx < len(fp.Rendered) {
			row = fp.Rendered[idx]
		}
		lines = append(lines, row+sb[r]+sbGap)
	}

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "fp:close", Label: m.tr.BtnClose, Primary: true},
	})
	return strings.Join(lines, "\n")
}

type quickPreviewState struct {
	Kind      string // "commit", "issue", "pr"
	Title     string
	ShortMeta string
	Hash      string
	Number    int
	Offset    int
	BodyH     int
	BodyTopY  int
	SBRelX    int
	TotalRows int
	LastWidth int
	LastWrap  bool
	LastTheme string
	LastKey   string
	Rendered  []string
}

func (m *App) openQuickPreviewCommit(hash string) tea.Cmd {
	var target *git.Commit
	for i := range m.commits {
		if m.commits[i].Hash == hash || strings.HasPrefix(m.commits[i].Hash, hash) {
			target = &m.commits[i]
			break
		}
	}
	if target == nil {
		return nil
	}
	sh := target.ShortHash
	if sh == "" && len(target.Hash) > 7 {
		sh = target.Hash[:7]
	}
	m.closeModal()
	m.modal.Kind = ModalQuickPreview
	m.modal.QuickPreview = quickPreviewState{
		Kind:      "commit",
		Title:     target.Subject,
		ShortMeta: "@" + sh,
		Hash:      target.Hash,
	}
	if cm := m.selectedCommit(); cm == nil || cm.Hash != target.Hash {
		for i := range m.commits {
			if m.commits[i].Hash == target.Hash {
				return m.selectCommitCmd(i)
			}
		}
	}
	return nil
}

func (m *App) openQuickPreviewIssue(iss github.Issue) tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalQuickPreview
	m.modal.QuickPreview = quickPreviewState{
		Kind:      "issue",
		Title:     iss.Title,
		ShortMeta: fmt.Sprintf("#%d", iss.Number),
		Number:    iss.Number,
	}
	if _, ok := m.ghComments[iss.Number]; !ok {
		return m.loadGHCommentsCmd(iss.Number, false)
	}
	return nil
}

func (m *App) openQuickPreviewPR(pr github.PullRequest) tea.Cmd {
	m.closeModal()
	m.modal.Kind = ModalQuickPreview
	m.modal.QuickPreview = quickPreviewState{
		Kind:      "pr",
		Title:     pr.Title,
		ShortMeta: fmt.Sprintf("#%d", pr.Number),
		Number:    pr.Number,
	}
	if _, ok := m.ghComments[pr.Number]; !ok {
		return m.loadGHCommentsCmd(pr.Number, false)
	}
	return nil
}

func (m *App) renderQuickPreviewModal(innerW, innerH int) string {
	qp := &m.modal.QuickPreview

	icon := "\ue725"
	iconFg := ColorBlue
	switch qp.Kind {
	case "issue":
		icon = "⊙"
		iconFg = ColorGreen
	case "pr":
		icon = "⇄"
		iconFg = ColorPurple
	}

	metaPart := ""
	if qp.ShortMeta != "" {
		metaPart = lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextMuted).Render(" " + qp.ShortMeta)
	}
	metaW := lipgloss.Width(metaPart)
	rightBtns, wrapW, closeW := m.renderModalWrapAndCloseRight(innerW, metaW, "qp:toggle_wrap", "qp:close")

	iconStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(iconFg).Bold(true).Render("  " + icon + " ")
	iconW := lipgloss.Width(iconStr)
	titleMax := max(6, innerW-closeW-wrapW-1-metaW-iconW-1)
	titleStr := lipgloss.NewStyle().Background(ColorSidebarBg).Foreground(ColorTextBright).Bold(true).
		Render(truncateText(qp.Title, titleMax))
	gapW := max(1, innerW-iconW-lipgloss.Width(titleStr)-metaW-lipgloss.Width(rightBtns))
	hdrGap := lipgloss.NewStyle().Background(ColorSidebarBg).Render(strings.Repeat(" ", gapW))
	hdrRow := iconStr + titleStr + metaPart + hdrGap + rightBtns

	lines := make([]string, 0, innerH)
	lines = append(lines, hdrRow, m.modalDashDiv(innerW))

	bodyH := max(4, innerH-4)
	qp.BodyH = bodyH
	qp.BodyTopY = len(lines)
	contentW := max(8, innerW-2)
	qp.SBRelX = innerW - 2

	fileCnt := 0
	if qp.Kind == "commit" {
		if cm := m.selectedCommit(); cm != nil && cm.Hash == qp.Hash {
			fileCnt = len(m.commitFiles)
		}
	}
	commentCnt := len(m.ghComments[qp.Number])
	cacheKey := fmt.Sprintf("%s:%s:%d:%d:%d:%s:%t", qp.Kind, qp.Hash, qp.Number, fileCnt, commentCnt, m.lang, m.transparent)

	if qp.LastWidth != contentW || qp.LastWrap != m.wordWrap || qp.LastTheme != m.theme.Name || qp.LastKey != cacheKey || qp.Rendered == nil {
		qp.Rendered = m.buildQuickPreviewLines(qp, contentW)
		qp.LastWidth = contentW
		qp.LastWrap = m.wordWrap
		qp.LastTheme = m.theme.Name
		qp.LastKey = cacheKey
	}

	qp.TotalRows = len(qp.Rendered)
	maxOff := max(0, qp.TotalRows-bodyH)
	qp.Offset = clamp(qp.Offset, 0, maxOff)
	sb := renderScrollbarOn(bodyH, qp.TotalRows, qp.Offset, bodyH, ColorSidebarBg)
	sbGap := padStyledRight(" ", 1, ColorSidebarBg)

	for r := 0; r < bodyH; r++ {
		idx := qp.Offset + r
		row := ""
		if idx < len(qp.Rendered) {
			row = qp.Rendered[idx]
		} else {
			row = padStyledRight("", contentW, ColorSidebarBg)
		}
		lines = append(lines, row+sb[r]+sbGap)
	}

	m.appendModalFooterRight(&lines, innerW, nil, []modalBtnSpec{
		{ID: "qp:close", Label: m.tr.BtnClose, Primary: true},
	})
	return strings.Join(lines, "\n")
}

func (m *App) buildQuickPreviewLines(qp *quickPreviewState, contentW int) []string {
	bg := ColorSidebarBg
	out := make([]string, 0, 32)
	addLine := func(s string) {
		out = append(out, padStyledRight(s, contentW, bg))
	}
	metaRow := func(k, v string, fg lipgloss.Color) {
		if fg == "" {
			fg = ColorTextBright
		}
		row := surfaceStyle(ColorTextMuted, bg).Bold(true).Render("  "+padRight(k, 11)) +
			surfaceStyle(fg, bg).Render(v)
		addLine(row)
	}

	if qp.Kind == "commit" {
		var cm *git.Commit
		for i := range m.commits {
			if m.commits[i].Hash == qp.Hash {
				cm = &m.commits[i]
				break
			}
		}
		if cm == nil {
			addLine(surfaceStyle(ColorTextMuted, bg).Render("  " + m.tr.SelectCommit))
			return out
		}
		authorStr := cm.Author
		if cm.Email != "" {
			authorStr = fmt.Sprintf("%s <%s>", cm.Author, cm.Email)
		}
		metaRow(m.tr.MetaAuthor, authorStr, ColorTextBright)
		rel := formatCompactRelTime(cm.Date, m.lang)
		if rel == "" {
			rel = cm.RelativeDate
		}
		dateStr := rel
		if !cm.Date.IsZero() {
			dateStr = fmt.Sprintf("%s (%s)", cm.Date.Format("2006-01-02 15:04:05 -0700"), rel)
		}
		metaRow(m.tr.MetaDate, dateStr, ColorText)
		metaRow(m.tr.MetaCommit, cm.Hash, ColorCyan)
		if len(cm.Parents) > 0 {
			shortParents := make([]string, 0, len(cm.Parents))
			for _, p := range cm.Parents {
				if len(p) > 8 {
					shortParents = append(shortParents, p[:8])
				} else {
					shortParents = append(shortParents, p)
				}
			}
			metaRow(m.tr.MetaParents, strings.Join(shortParents, ", "), ColorTextMuted)
		}
		addLine("")
		wrapW := max(12, contentW-4)
		var subjLines []string
		if m.wordWrap {
			subjLines = wrapPlainLines(strings.ReplaceAll(cm.Subject, "\t", "    "), wrapW)
		} else {
			subjLines = []string{truncateText(strings.ReplaceAll(cm.Subject, "\t", "    "), wrapW)}
		}
		for _, sl := range subjLines {
			addLine(surfaceStyle(ColorTextBright, bg).Bold(true).Render("  " + sl))
		}
		if strings.TrimSpace(cm.Body) != "" {
			addLine("")
			for _, rawLn := range strings.Split(strings.TrimSpace(cm.Body), "\n") {
				exp := strings.ReplaceAll(rawLn, "\t", "    ")
				var wls []string
				if m.wordWrap {
					wls = wrapPlainLines(exp, wrapW)
				} else {
					wls = []string{truncateText(exp, wrapW)}
				}
				for _, wl := range wls {
					addLine(surfaceStyle(ColorText, bg).Render("  " + wl))
				}
			}
		}
		if sel := m.selectedCommit(); sel != nil && sel.Hash == cm.Hash && len(m.commitFiles) > 0 {
			addLine("")
			addLine(surfaceStyle(ColorBorder, bg).Render(strings.Repeat("─", max(8, contentW))))
			addLine(surfaceStyle(ColorTextBright, bg).Bold(true).Render("  ▸ " + m.tr.TabChangedFiles))
			for _, cf := range m.commitFiles {
				stColor := ColorTextMuted
				switch cf.Status {
				case "A":
					stColor = ColorGreen
				case "D":
					stColor = ColorRed
				case "M":
					stColor = ColorYellow
				}
				line := surfaceStyle(stColor, bg).Bold(true).Render("  "+padRight(cf.Status, 2)) +
					surfaceStyle(ColorText, bg).Render(" "+truncateText(cf.Path, max(8, contentW-18))) +
					surfaceStyle(ColorGreen, bg).Render(fmt.Sprintf(" +%d", cf.Additions)) +
					surfaceStyle(ColorRed, bg).Render(fmt.Sprintf(" -%d", cf.Deletions))
				addLine(line)
			}
		}
		return out
	}

	var author, stateStr, htmlURL, branches, body string
	var labels []string
	var updatedAtStr string
	var stateColor, stateBg lipgloss.Color
	if qp.Kind == "pr" {
		for i := range m.prs {
			if m.prs[i].Number == qp.Number {
				pr := m.prs[i]
				author = "@" + pr.Author
				stateStr = m.tr.StateOpen
				stateColor = ColorGreen
				stateBg = ColorDiffAddBg
				if strings.EqualFold(pr.State, "merged") {
					if m.lang == "ko" {
						stateStr = "병합됨"
					} else {
						stateStr = "Merged"
					}
					stateColor = ColorPurple
					stateBg = ColorBadgeRemoteBg
				} else if strings.EqualFold(pr.State, "closed") {
					stateStr = m.tr.StateClosed
					stateColor = ColorPurple
					stateBg = ColorBadgeRemoteBg
				} else if pr.Draft {
					stateStr = m.tr.StateDraft
					stateColor = ColorTextMuted
					stateBg = ColorButtonBg
				}
				branches = fmt.Sprintf("%s → %s", pr.HeadRef, pr.BaseRef)
				htmlURL = pr.HTMLURL
				labels = pr.Labels
				body = pr.Body
				updatedAtStr = formatRelativeTime(pr.UpdatedAt)
				break
			}
		}
	} else {
		for i := range m.issues {
			if m.issues[i].Number == qp.Number {
				iss := m.issues[i]
				author = "@" + iss.Author
				stateStr = m.tr.StateOpen
				stateColor = ColorGreen
				stateBg = ColorDiffAddBg
				if strings.EqualFold(iss.State, "closed") {
					stateStr = m.tr.StateClosed
					stateColor = ColorPurple
					stateBg = ColorBadgeRemoteBg
				}
				htmlURL = iss.HTMLURL
				labels = iss.Labels
				body = iss.Body
				updatedAtStr = formatRelativeTime(iss.UpdatedAt)
				break
			}
		}
	}
	if author == "" && htmlURL == "" && body == "" {
		addLine(surfaceStyle(ColorTextMuted, bg).Render("  " + m.tr.NoDescription))
		return out
	}

	metaRow(m.tr.MetaAuthor, author, ColorTextBright)
	if stateStr != "" {
		row := surfaceStyle(ColorTextMuted, bg).Bold(true).Render("  "+padRight(m.tr.MetaState, 11)) +
			lipgloss.NewStyle().Background(stateBg).Foreground(stateColor).Bold(true).Render(" "+stateStr+" ")
		addLine(row)
	}
	if branches != "" {
		metaRow(m.tr.MetaBranches, branches, ColorPurple)
	}
	if updatedAtStr != "" {
		metaRow(m.tr.MetaDate, updatedAtStr, ColorTextMuted)
	}
	if len(labels) > 0 {
		row := surfaceStyle(ColorTextMuted, bg).Bold(true).Render("  " + padRight(m.tr.MetaLabels, 11))
		for li, lbl := range labels {
			if li > 0 {
				row += surfaceStyle(ColorText, bg).Render(" ")
			}
			row += lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Render(" " + lbl + " ")
		}
		addLine(row)
	}
	if htmlURL != "" {
		metaRow("URL:", truncateText(htmlURL, max(12, contentW-14)), ColorBlue)
	}
	addLine("")
	if strings.TrimSpace(body) == "" {
		addLine(surfaceStyle(ColorTextMuted, bg).Render("  " + m.tr.NoDescription))
	} else {
		for _, ml := range renderMarkdownLinesWithBg(body, contentW, m.wordWrap, nil, bg) {
			addLine(ml.Text)
		}
	}

	comments := m.ghComments[qp.Number]
	addLine("")
	addLine(surfaceStyle(ColorBorder, bg).Render(strings.Repeat("─", max(8, contentW))))
	hdrLine := surfaceStyle(ColorTextBright, bg).Bold(true).Render("  ▸ " + m.ghDetailBtnLabel("comments_hdr"))
	if len(comments) > 0 {
		hdrLine += surfaceStyle(ColorText, bg).Render(" ") +
			lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Bold(true).Render(" "+formatBadgeCount(len(comments))+" ")
	}
	addLine(hdrLine)
	if len(comments) == 0 {
		addLine(surfaceStyle(ColorTextMuted, bg).Render("  " + m.ghDetailBtnLabel("no_comments")))
	} else {
		divLine := surfaceStyle(ColorBorder, bg).Render(strings.Repeat("╌", max(8, contentW)))
		for _, c := range comments {
			addLine(divLine)
			rel := formatCompactRelTime(c.CreatedAt, m.lang)
			if rel == "" {
				rel = formatRelativeTime(c.CreatedAt)
			}
			addLine(surfaceStyle(ColorBlue, bg).Bold(true).Render("  @"+c.Author) +
				surfaceStyle(ColorTextMuted, bg).Render(" · "+rel))
			for _, ml := range renderMarkdownLinesWithBg(c.Body, contentW, m.wordWrap, nil, bg) {
				addLine(ml.Text)
			}
		}
	}
	return out
}
