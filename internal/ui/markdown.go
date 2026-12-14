package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

type mdLineHit struct {
	X1      int
	X2      int
	URL     string
	IsImage bool
	Commit  string
	Short   string
}

type mdRenderedLine struct {
	Text    string
	URL     string
	IsImage bool
	Hits    []mdLineHit
}

type mdSpan struct {
	text    string
	style   lipgloss.Style
	url     string
	isImage bool
	commit  string
	short   string
}

type commitResolverFn func(token string) (fullHash, shortHash string, ok bool)

var (
	mdInlineCodeRe = regexp.MustCompile("`([^`\r\n]+)`")
	mdLinkRe       = regexp.MustCompile(`\[([^\r\n\]]+)\]\(([^\r\n)\s]+)\)`)
	mdBoldRe       = regexp.MustCompile(`\*\*([^\r\n*]+)\*\*`)
	mdBareURLRe    = regexp.MustCompile(`https?://[^\s<>)\]]+`)
	mdHexSHARe     = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)
)

func isLowerHexSHA(s string) bool {
	if len(s) < 7 || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func renderMarkdownLines(raw string, width int, wordWrap bool) []mdRenderedLine {
	return renderMarkdownLinesWithBg(raw, width, wordWrap, nil, ColorBg)
}

func renderMarkdownLinesWithResolver(raw string, width int, wordWrap bool, resolveCommit commitResolverFn) []mdRenderedLine {
	return renderMarkdownLinesWithBg(raw, width, wordWrap, resolveCommit, ColorBg)
}

func renderMarkdownLinesWithBg(raw string, width int, wordWrap bool, resolveCommit commitResolverFn, bg lipgloss.Color) []mdRenderedLine {
	if bg == "" {
		bg = ColorBg
	}
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if trimmed == "" {
		return nil
	}
	wrapW := max(16, width-4)
	baseTextSt := surfaceStyle(ColorText, bg)
	mutedTextSt := surfaceStyle(ColorTextMuted, bg)
	codeLineSt := surfaceStyle(ColorCyan, bg)
	quoteBar := surfaceStyle(ColorBorder, bg).Bold(true).Render("▎ ")
	codeBar := surfaceStyle(ColorTextDim, bg).Render("▎ ")
	bulletMark := surfaceStyle(ColorBlue, bg).Bold(true).Render("• ")
	todoUnchecked := surfaceStyle(ColorTextMuted, bg).Render("☐ ")
	todoChecked := surfaceStyle(ColorGreen, bg).Bold(true).Render("☑ ")
	indentPad := surfaceStyle(ColorText, bg).Render("  ")

	var out []mdRenderedLine
	inCodeBlock := false
	codeBlockLang := ""
	var codeBlockLines []string
	flushCodeBlock := func() {
		codeW := max(8, wrapW-2)
		if codeBlockLang != "" && len(codeBlockLines) > 0 {
			hlLines := highlightCodeBlock(codeBlockLang, strings.Join(codeBlockLines, "\n"), bg)
			for _, hl := range hlLines {
				for _, sl := range wrapHighlightedLine(hl, codeW, wordWrap, bg) {
					out = append(out, mdRenderedLine{
						Text: indentPad + codeBar + sl,
					})
				}
			}
		} else {
			for _, line := range codeBlockLines {
				var sub []string
				if wordWrap {
					sub = wrapPlainLines(line, codeW)
				} else {
					sub = []string{truncateText(line, codeW)}
				}
				for _, sl := range sub {
					out = append(out, mdRenderedLine{
						Text: indentPad + codeBar + codeLineSt.Render(sl),
					})
				}
			}
		}
		codeBlockLang = ""
		codeBlockLines = nil
	}
	rawLines := strings.Split(trimmed, "\n")

	for i := 0; i < len(rawLines); i++ {
		line := strings.ReplaceAll(strings.TrimRight(rawLines[i], "\r"), "\t", "    ")
		trimSp := strings.TrimSpace(line)

		if strings.HasPrefix(trimSp, "```") {
			if !inCodeBlock {
				inCodeBlock = true
				codeBlockLang = strings.TrimSpace(strings.TrimPrefix(trimSp, "```"))
				codeBlockLines = nil
			} else {
				flushCodeBlock()
				inCodeBlock = false
			}
			continue
		}

		if inCodeBlock {
			codeBlockLines = append(codeBlockLines, line)
			continue
		}

		if trimSp == "" {
			out = append(out, mdRenderedLine{Text: ""})
			continue
		}

		// GFM pipe table: header row + separator row + 0+ body rows.
		if i+1 < len(rawLines) {
			nextLine := strings.ReplaceAll(strings.TrimRight(rawLines[i+1], "\r"), "\t", "    ")
			if hdrCells, ok := parseGFMTableStart(line, nextLine); ok {
				var bodyRows [][]string
				j := i + 2
				for j < len(rawLines) {
					cand := strings.ReplaceAll(strings.TrimRight(rawLines[j], "\r"), "\t", "    ")
					candTrim := strings.TrimSpace(cand)
					if candTrim == "" || !strings.Contains(cand, "|") || isMarkdownHR(candTrim) || strings.HasPrefix(candTrim, "```") {
						break
					}
					rowCells := splitGFMTableRow(cand)
					if len(rowCells) == 0 {
						break
					}
					bodyRows = append(bodyRows, normalizeTableRow(rowCells, len(hdrCells)))
					j++
				}
				out = append(out, renderMarkdownTable(hdrCells, bodyRows, wrapW, wordWrap, resolveCommit, bg)...)
				i = j - 1
				continue
			}
		}

		if isMarkdownHR(trimSp) {
			rule := surfaceStyle(ColorBorder, bg).Render(strings.Repeat("─", min(wrapW, 32)))
			out = append(out, mdRenderedLine{Text: indentPad + rule})
			continue
		}

		if strings.HasPrefix(trimSp, "⚙ ") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimSp, "⚙"))
			rest = truncateText(rest, max(8, wrapW-2))
			chipBg := ColorPanelHeaderBg
			iconPart := lipgloss.NewStyle().Background(chipBg).Foreground(ColorCyan).Render(" ⚙ ")
			var bodyPart string
			if colonIdx := strings.Index(rest, ":"); colonIdx > 0 {
				toolName := rest[:colonIdx+1]
				args := rest[colonIdx+1:]
				bodyPart = lipgloss.NewStyle().Background(chipBg).Foreground(ColorTextMuted).Render(toolName) +
					lipgloss.NewStyle().Background(chipBg).Foreground(ColorTextDim).Render(args) +
					lipgloss.NewStyle().Background(chipBg).Render(" ")
			} else {
				bodyPart = lipgloss.NewStyle().Background(chipBg).Foreground(ColorTextMuted).Render(rest + " ")
			}
			out = append(out, mdRenderedLine{Text: indentPad + iconPart + bodyPart})
			continue
		}

		// Headings: # .. ######
		if level, headingText, ok := parseMarkdownHeading(trimSp); ok {
			fg := ColorTextBright
			if level <= 2 {
				fg = ColorBlue
			}
			hSt := surfaceStyle(fg, bg).Bold(true)
			spans := parseInlineMarkdownSpans(headingText, hSt, bg, resolveCommit)
			out = append(out, wrapMDSpansCoreOn(spans, "", "", 2, wrapW, wordWrap, bg)...)
			continue
		}

		// Blockquote: > ...
		if strings.HasPrefix(trimSp, ">") {
			qt := strings.TrimSpace(strings.TrimPrefix(trimSp, ">"))
			spans := parseInlineMarkdownSpans(qt, mutedTextSt, bg, resolveCommit)
			out = append(out, wrapMDSpansCoreOn(spans, quoteBar, quoteBar, 2, max(8, wrapW-2), wordWrap, bg)...)
			continue
		}

		// Task lists & bullet lists
		if indent, kind, body, ok := parseMarkdownListItem(line); ok {
			var pfx string
			switch kind {
			case "todo_open":
				pfx = indent + todoUnchecked
			case "todo_done":
				pfx = indent + todoChecked
			default:
				pfx = indent + bulletMark
			}
			if indent != "" {
				indentStyled := surfaceStyle(ColorText, bg).Render(indent)
				pfx = indentStyled + strings.TrimPrefix(pfx, indent)
			}
			contPfx := surfaceStyle(ColorText, bg).Render(strings.Repeat(" ", runewidth.StringWidth(indent)+2))
			spans := parseInlineMarkdownSpans(body, baseTextSt, bg, resolveCommit)
			avail := max(8, wrapW-(runewidth.StringWidth(indent)+2))
			out = append(out, wrapMDSpansCoreOn(spans, pfx, contPfx, 2, avail, wordWrap, bg)...)
			continue
		}

		spans := parseInlineMarkdownSpans(line, baseTextSt, bg, resolveCommit)
		out = append(out, wrapMDSpansCoreOn(spans, "", "", 2, wrapW, wordWrap, bg)...)
	}
	if inCodeBlock {
		flushCodeBlock()
	}

	return out
}

func splitGFMTableRow(line string) []string {
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "|") {
		return nil
	}
	if strings.HasPrefix(s, "|") {
		s = s[1:]
	}
	if strings.HasSuffix(s, "|") {
		s = s[:len(s)-1]
	}
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isGFMTableSeparatorCell(cell string) bool {
	c := strings.TrimSpace(cell)
	if c == "" {
		return false
	}
	c = strings.TrimPrefix(c, ":")
	c = strings.TrimSuffix(c, ":")
	if len(c) == 0 {
		return false
	}
	for i := 0; i < len(c); i++ {
		if c[i] != '-' {
			return false
		}
	}
	return true
}

func parseGFMTableStart(headerLine, sepLine string) ([]string, bool) {
	if !strings.Contains(headerLine, "|") || !strings.Contains(sepLine, "|") {
		return nil, false
	}
	hdr := splitGFMTableRow(headerLine)
	sep := splitGFMTableRow(sepLine)
	if len(hdr) == 0 || len(sep) != len(hdr) {
		return nil, false
	}
	for _, sc := range sep {
		if !isGFMTableSeparatorCell(sc) {
			return nil, false
		}
	}
	return hdr, true
}

func normalizeTableRow(cells []string, numCols int) []string {
	out := make([]string, numCols)
	for i := 0; i < numCols && i < len(cells); i++ {
		out[i] = cells[i]
	}
	return out
}

func renderMarkdownTable(hdrCells []string, bodyRows [][]string, maxWidth int, wordWrap bool, resolveCommit commitResolverFn, bg lipgloss.Color) []mdRenderedLine {
	nCols := len(hdrCells)
	if nCols == 0 {
		return nil
	}
	overhead := 3*nCols + 1
	availW := max(nCols*2, maxWidth-overhead)

	colW := make([]int, nCols)
	measureRow := func(row []string) {
		for c := 0; c < nCols; c++ {
			w := max(1, plainMDDisplayWidth(row[c]))
			if w > colW[c] {
				colW[c] = w
			}
		}
	}
	measureRow(hdrCells)
	for _, row := range bodyRows {
		measureRow(row)
	}

	minColW := 3
	if availW < nCols*minColW {
		minColW = max(1, availW/nCols)
	}
	totalColW := 0
	for c := 0; c < nCols; c++ {
		if colW[c] < minColW {
			colW[c] = minColW
		}
		totalColW += colW[c]
	}
	for totalColW > availW {
		maxIdx := -1
		maxVal := minColW
		for c := 0; c < nCols; c++ {
			if colW[c] > maxVal {
				maxVal = colW[c]
				maxIdx = c
			}
		}
		if maxIdx < 0 {
			break
		}
		colW[maxIdx]--
		totalColW--
	}

	indentPad := surfaceStyle(ColorText, bg).Render("  ")
	borderSt := surfaceStyle(ColorBorder, bg)

	hParts := make([]string, nCols)
	for c := 0; c < nCols; c++ {
		hParts[c] = strings.Repeat("─", colW[c]+2)
	}
	topRule := mdRenderedLine{Text: indentPad + borderSt.Render("┌"+strings.Join(hParts, "┬")+"┐")}
	midRule := mdRenderedLine{Text: indentPad + borderSt.Render("├"+strings.Join(hParts, "┼")+"┤")}
	botRule := mdRenderedLine{Text: indentPad + borderSt.Render("└"+strings.Join(hParts, "┴")+"┘")}

	out := make([]mdRenderedLine, 0, len(bodyRows)+4)
	out = append(out, topRule)

	appendTableRow := func(cells []string, isHeader bool) {
		rowBg := bg
		cellSt := surfaceStyle(ColorText, rowBg)
		if isHeader {
			rowBg = ColorPanelHeaderBg
			cellSt = lipgloss.NewStyle().Background(rowBg).Foreground(ColorTextBright).Bold(true)
			if TransparentMode {
				// Preserve subtle header tint while keeping borders/text readable.
				cellSt = lipgloss.NewStyle().Background(rowBg).Foreground(ColorTextBright).Bold(true)
			}
		}

		wrappedCols := make([][]mdRenderedLine, nCols)
		rowH := 1
		for c := 0; c < nCols; c++ {
			spans := parseInlineMarkdownSpans(cells[c], cellSt, rowBg, resolveCommit)
			if len(spans) == 0 {
				wrappedCols[c] = []mdRenderedLine{{Text: ""}}
			} else {
				wrappedCols[c] = wrapMDSpansCoreOn(spans, "", "", 0, colW[c], wordWrap, rowBg)
				if len(wrappedCols[c]) == 0 {
					wrappedCols[c] = []mdRenderedLine{{Text: ""}}
				}
			}
			if len(wrappedCols[c]) > rowH {
				rowH = len(wrappedCols[c])
			}
		}

		cellPadSp := lipgloss.NewStyle().Background(rowBg).Render(" ")
		if TransparentMode && !isHeader {
			cellPadSp = " "
		}
		vBar := borderSt.Render("│")

		for r := 0; r < rowH; r++ {
			var lineB strings.Builder
			lineB.WriteString(indentPad)
			lineB.WriteString(vBar)
			curX := 3 // 2 (indent) + 1 ('│')
			var rowHits []mdLineHit
			rowURL := ""
			rowIsImage := false

			for c := 0; c < nCols; c++ {
				lineB.WriteString(cellPadSp)
				curX++

				var cellLine mdRenderedLine
				if r < len(wrappedCols[c]) {
					cellLine = wrappedCols[c][r]
				}
				for _, h := range cellLine.Hits {
					shifted := h
					shifted.X1 += curX
					shifted.X2 += curX
					rowHits = append(rowHits, shifted)
				}
				if rowURL == "" && cellLine.URL != "" {
					rowURL = cellLine.URL
					rowIsImage = cellLine.IsImage
				}

				paddedCell := padSurface(cellLine.Text, colW[c], rowBg)
				if isHeader {
					paddedCell = padStyledRight(cellLine.Text, colW[c], rowBg)
				}
				lineB.WriteString(paddedCell)
				curX += colW[c]

				lineB.WriteString(cellPadSp)
				curX++
				lineB.WriteString(vBar)
				curX++
			}
			out = append(out, mdRenderedLine{
				Text:    lineB.String(),
				URL:     rowURL,
				IsImage: rowIsImage,
				Hits:    rowHits,
			})
		}
	}

	appendTableRow(hdrCells, true)
	if len(bodyRows) > 0 {
		out = append(out, midRule)
		for _, row := range bodyRows {
			appendTableRow(row, false)
		}
	}
	out = append(out, botRule)
	return out
}

func plainMDDisplayWidth(s string) int {
	spans := parseInlineMarkdownSpans(s, lipgloss.NewStyle(), ColorBg, nil)
	total := 0
	for _, sp := range spans {
		total += runewidth.StringWidth(sp.text)
	}
	return total
}

func isMarkdownHR(s string) bool {
	if len(s) < 3 {
		return false
	}
	ch := s[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			continue
		}
		if s[i] != ch {
			return false
		}
		count++
	}
	return count >= 3
}

func parseMarkdownHeading(s string) (level int, text string, ok bool) {
	i := 0
	for i < len(s) && s[i] == '#' && i < 6 {
		i++
	}
	if i == 0 || i >= len(s) || s[i] != ' ' {
		return 0, "", false
	}
	return i, strings.TrimSpace(s[i+1:]), true
}

func parseMarkdownListItem(line string) (indent, kind, body string, ok bool) {
	trimmedLeft := strings.TrimLeft(line, " ")
	rawSpaces := len(line) - len(trimmedLeft)
	indentCols := min(rawSpaces, 8)
	indent = strings.Repeat(" ", indentCols)

	for _, pfx := range []string{"- [ ] ", "* [ ] "} {
		if strings.HasPrefix(trimmedLeft, pfx) {
			return indent, "todo_open", strings.TrimSpace(trimmedLeft[len(pfx):]), true
		}
	}
	for _, pfx := range []string{"- [x] ", "- [X] ", "* [x] ", "* [X] "} {
		if strings.HasPrefix(trimmedLeft, pfx) {
			return indent, "todo_done", strings.TrimSpace(trimmedLeft[len(pfx):]), true
		}
	}
	for _, pfx := range []string{"- ", "* "} {
		if strings.HasPrefix(trimmedLeft, pfx) {
			return indent, "bullet", strings.TrimSpace(trimmedLeft[len(pfx):]), true
		}
	}
	return "", "", "", false
}

func parseInlineMarkdownSpans(s string, baseSt lipgloss.Style, rowBg lipgloss.Color, resolveCommit commitResolverFn) []mdSpan {
	if s == "" {
		return nil
	}
	codeSt := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorCyan)
	commitCodeSt := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorBlue).Bold(true).Underline(true)
	commitLinkSt := surfaceStyle(ColorBlue, rowBg).Underline(true)
	linkSt := surfaceStyle(ColorBlue, rowBg).Underline(true)
	chipSt := lipgloss.NewStyle().Background(ColorButtonBg).Foreground(ColorCyan).Bold(true)
	boldSt := baseSt.Bold(true)

	type tokenMatch struct {
		start int
		end   int
		span  mdSpan
	}

	var spans []mdSpan
	pos := 0
	for pos < len(s) {
		rest := s[pos:]
		var best *tokenMatch
		pick := func(m tokenMatch) {
			if best == nil || m.start < best.start {
				cp := m
				best = &cp
			}
		}

		if loc := mdImageRe.FindStringSubmatchIndex(rest); loc != nil {
			alt := strings.TrimSpace(rest[loc[2]:loc[3]])
			target := parseMarkdownImageTarget(rest[loc[4]:loc[5]])
			if target != "" {
				if alt == "" {
					alt = "image"
				}
				pick(tokenMatch{
					start: loc[0],
					end:   loc[1],
					span:  mdSpan{text: " ◫ " + truncateText(alt, 28) + " ↗ ", style: chipSt, url: target, isImage: true},
				})
			}
		}
		if loc := htmlImgTagRe.FindStringIndex(rest); loc != nil {
			tag := rest[loc[0]:loc[1]]
			if srcMatch := htmlImgSrcRe.FindStringSubmatch(tag); srcMatch != nil {
				src := strings.TrimSpace(firstNonEmpty(srcMatch[1], srcMatch[2], srcMatch[3]))
				if src != "" {
					alt := ""
					if altMatch := htmlImgAltRe.FindStringSubmatch(tag); altMatch != nil {
						alt = strings.TrimSpace(firstNonEmpty(altMatch[1], altMatch[2]))
					}
					if alt == "" {
						alt = "image"
					}
					pick(tokenMatch{
						start: loc[0],
						end:   loc[1],
						span:  mdSpan{text: " ◫ " + truncateText(alt, 28) + " ↗ ", style: chipSt, url: src, isImage: true},
					})
				}
			}
		}
		if loc := mdInlineCodeRe.FindStringSubmatchIndex(rest); loc != nil {
			codeTxt := rest[loc[2]:loc[3]]
			if resolveCommit != nil && isLowerHexSHA(codeTxt) {
				if full, short, ok := resolveCommit(codeTxt); ok {
					pick(tokenMatch{
						start: loc[0],
						end:   loc[1],
						span:  mdSpan{text: " " + codeTxt + " ", style: commitCodeSt, commit: full, short: short},
					})
				} else {
					pick(tokenMatch{
						start: loc[0],
						end:   loc[1],
						span:  mdSpan{text: " " + codeTxt + " ", style: codeSt},
					})
				}
			} else {
				pick(tokenMatch{
					start: loc[0],
					end:   loc[1],
					span:  mdSpan{text: " " + codeTxt + " ", style: codeSt},
				})
			}
		}
		if loc := mdLinkRe.FindStringSubmatchIndex(rest); loc != nil {
			label := rest[loc[2]:loc[3]]
			href := strings.TrimSpace(rest[loc[4]:loc[5]])
			pick(tokenMatch{
				start: loc[0],
				end:   loc[1],
				span:  mdSpan{text: label + " ↗", style: linkSt, url: href},
			})
		}
		if loc := mdBoldRe.FindStringSubmatchIndex(rest); loc != nil {
			txt := rest[loc[2]:loc[3]]
			pick(tokenMatch{
				start: loc[0],
				end:   loc[1],
				span:  mdSpan{text: txt, style: boldSt},
			})
		}
		if loc := mdBareURLRe.FindStringIndex(rest); loc != nil {
			href := rest[loc[0]:loc[1]]
			pick(tokenMatch{
				start: loc[0],
				end:   loc[1],
				span:  mdSpan{text: href, style: linkSt, url: href},
			})
		}
		if resolveCommit != nil {
			for _, loc := range mdHexSHARe.FindAllStringIndex(rest, -1) {
				tok := rest[loc[0]:loc[1]]
				if full, short, ok := resolveCommit(tok); ok {
					pick(tokenMatch{
						start: loc[0],
						end:   loc[1],
						span:  mdSpan{text: tok, style: commitLinkSt, commit: full, short: short},
					})
					break
				}
			}
		}

		if best == nil {
			spans = append(spans, mdSpan{text: rest, style: baseSt})
			break
		}
		if best.start > 0 {
			spans = append(spans, mdSpan{text: rest[:best.start], style: baseSt})
		}
		spans = append(spans, best.span)
		pos += best.end
	}
	return spans
}

func wrapMDSpans(spans []mdSpan, firstPrefix, contPrefix string, wrapW int, wordWrap bool) []mdRenderedLine {
	return wrapMDSpansCoreOn(spans, firstPrefix, contPrefix, 2, wrapW, wordWrap, ColorBg)
}

func wrapMDSpansCore(spans []mdSpan, firstPrefix, contPrefix string, indentSpaces, wrapW int, wordWrap bool) []mdRenderedLine {
	return wrapMDSpansCoreOn(spans, firstPrefix, contPrefix, indentSpaces, wrapW, wordWrap, ColorBg)
}

func wrapMDSpansCoreOn(spans []mdSpan, firstPrefix, contPrefix string, indentSpaces, wrapW int, wordWrap bool, bg lipgloss.Color) []mdRenderedLine {
	if wrapW < 2 {
		wrapW = 2
	}
	indentStr := ""
	if indentSpaces > 0 {
		indentStr = surfaceStyle(ColorText, bg).Render(strings.Repeat(" ", indentSpaces))
	}
	if len(spans) == 0 {
		return []mdRenderedLine{{Text: indentStr + firstPrefix}}
	}

	var out []mdRenderedLine
	var curLine strings.Builder
	curW := 0
	curURL := ""
	curIsImage := false
	var curHits []mdLineHit
	linePrefix := firstPrefix
	prefixW := indentSpaces + runewidth.StringWidth(ansi.Strip(linePrefix))

	flushLine := func() {
		out = append(out, mdRenderedLine{
			Text:    indentStr + linePrefix + curLine.String(),
			URL:     curURL,
			IsImage: curIsImage,
			Hits:    curHits,
		})
		curLine.Reset()
		curW = 0
		curURL = ""
		curIsImage = false
		curHits = nil
		linePrefix = contPrefix
		prefixW = indentSpaces + runewidth.StringWidth(ansi.Strip(linePrefix))
	}

	if !wordWrap {
		rem := wrapW
		for _, sp := range spans {
			if rem <= 0 {
				break
			}
			txt := sp.text
			w := runewidth.StringWidth(txt)
			if w > rem {
				txt = truncateText(txt, rem)
				w = runewidth.StringWidth(txt)
			}
			if txt != "" {
				startX := prefixW + curW
				curLine.WriteString(sp.style.Render(txt))
				if sp.url != "" || sp.commit != "" {
					curHits = append(curHits, mdLineHit{
						X1:      startX,
						X2:      startX + w,
						URL:     sp.url,
						IsImage: sp.isImage,
						Commit:  sp.commit,
						Short:   sp.short,
					})
				}
				if sp.url != "" && curURL == "" {
					curURL = sp.url
					curIsImage = sp.isImage
				}
				curW += w
				rem -= w
			}
		}
		flushLine()
		return out
	}

	for _, sp := range spans {
		var seg strings.Builder
		segW := 0
		segStartX := prefixW + curW
		flushSeg := func() {
			if seg.Len() == 0 {
				return
			}
			curLine.WriteString(sp.style.Render(seg.String()))
			if (sp.url != "" || sp.commit != "") && segW > 0 {
				curHits = append(curHits, mdLineHit{
					X1:      segStartX,
					X2:      segStartX + segW,
					URL:     sp.url,
					IsImage: sp.isImage,
					Commit:  sp.commit,
					Short:   sp.short,
				})
			}
			seg.Reset()
			segW = 0
		}
		for _, r := range sp.text {
			rw := runewidth.RuneWidth(r)
			if rw < 0 {
				rw = 0
			}
			if curW+rw > wrapW && curW > 0 {
				flushSeg()
				flushLine()
				segStartX = prefixW + curW
			}
			seg.WriteRune(r)
			segW += rw
			if sp.url != "" && curURL == "" {
				curURL = sp.url
				curIsImage = sp.isImage
			}
			curW += rw
		}
		flushSeg()
	}
	if curLine.Len() > 0 || len(out) == 0 {
		flushLine()
	}
	return out
}
