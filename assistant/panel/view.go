package panel

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// Render draws the panel's header, conversation, input and footer, and records
// where each of them can be clicked.
func Render(st *Core, l *Look, width, height int) string {
	c := l.Colors
	if width <= 0 || height <= 0 {
		return ""
	}
	st.PaneRelHits = st.PaneRelHits[:0]
	st.PaneW = width
	st.PaneH = height

	lines := make([]string, 0, height)
	hdr := header(st, l, width)
	div := l.Surface(c.Border, c.SidebarBg).Render(strings.Repeat("╌", max(0, width)))
	lines = append(lines, hdr, div)

	// 2 (header+div) + 3 (rounded input+send row) + 1 (auto-run toggle footer)
	vpH := max(3, height-2-3-1)
	vpContentW := max(8, width-2)

	st.VP.Width = vpContentW
	st.VP.Height = vpH

	agentBadge := l.Badge()
	var starters []string
	starterSig := ""
	if len(st.Entries) == 0 && !st.Loading && !st.RunningCmd {
		starters = l.Starters()
		starterSig = strings.Join(starters, "\x00")
	}
	spinnerFrame := ""
	if st.Loading || st.RunningCmd {
		spinnerFrame = l.Spinner
	}
	cmdSigBuilder := strings.Builder{}
	for idx, e := range st.Entries {
		for ci := range e.SuggestedCmds {
			k := strconv.Itoa(ci)
			st := e.CmdStates[k]
			errS := e.CmdErrors[k]
			fmt.Fprintf(&cmdSigBuilder, "%d:%d=%s(%s);", idx, ci, st, errS)
		}
	}
	cmdSig := cmdSigBuilder.String()
	autoMode := l.AutoRun
	needRebuild := st.ContentDirty ||
		st.LastWidth != vpContentW ||
		st.LastCount != len(st.Entries) ||
		st.LastLoading != st.Loading ||
		st.LastRunning != st.RunningCmd ||
		st.LastTheme != l.ThemeName ||
		st.LastTrans != l.Transparent ||
		st.LastLang != l.Lang ||
		st.LastWordWrap != l.WordWrap ||
		st.LastAgentBadge != agentBadge ||
		st.LastStarterSig != starterSig ||
		st.LastSpinnerFrame != spinnerFrame ||
		st.LastStreamLen != len(st.StreamText) ||
		st.LastStreamTool != st.StreamTool ||
		st.LastCmdSig != cmdSig ||
		st.LastAutoMode != autoMode ||
		st.LastDataSig != l.DataSig

	if needRebuild {
		st.VPCmdHits = st.VPCmdHits[:0]
		st.VPNavHits = st.VPNavHits[:0]
		st.VPStarterHits = st.VPStarterHits[:0]
		var b strings.Builder
		curLineIdx := 0
		writeVPLine := func(ln string) {
			b.WriteString(ln)
			b.WriteByte('\n')
			curLineIdx++
		}
		if len(st.Entries) == 0 && !st.Loading && !st.RunningCmd {
			maxShow := len(starters)
			// Centered block: title(1) + gap(1) + 4 starter pills separated by 1 blank line if room, else compact
			useGap := vpH >= 2+len(starters)*2-1
			pillStep := 1
			if useGap {
				pillStep = 2
			}
			blockRows := 2 + maxShow
			if useGap {
				blockRows = 2 + maxShow*2 - 1
			}
			for blockRows > vpH && maxShow > 1 {
				maxShow--
				blockRows = 2 + maxShow
				if useGap {
					blockRows = 2 + maxShow*2 - 1
				}
			}
			if blockRows > vpH && useGap {
				useGap = false
				pillStep = 1
				blockRows = 2 + maxShow
			}
			topPad := max(0, (vpH-blockRows)/2)
			for p := 0; p < topPad; p++ {
				writeVPLine(l.Pad("", vpContentW, c.SidebarBg))
			}
			titleBlock := l.Surface(c.Purple, c.SidebarBg).Bold(true).Render("✦") +
				l.Surface(c.TextBright, c.SidebarBg).Bold(true).Render(" "+l.Truncate(l.Strings.AskRepo, max(4, vpContentW-6)))
			writeVPLine(l.Center(titleBlock, vpContentW, c.SidebarBg))
			if curLineIdx < vpH {
				writeVPLine(l.Pad("", vpContentW, c.SidebarBg))
			}
			maxPillTxtW := max(8, vpContentW-6)
			for i := 0; i < maxShow && curLineIdx < vpH; i++ {
				pText := starters[i]
				pill := lipgloss.NewStyle().
					Background(c.ButtonBg).
					Foreground(c.ButtonFg).
					Render(" " + l.Truncate(pText, maxPillTxtW) + " ")
				pillW := lipgloss.Width(pill)
				x1 := max(0, (vpContentW-pillW)/2)
				st.VPStarterHits = append(st.VPStarterHits, CmdHit{
					Line:    curLineIdx,
					X1:      x1,
					X2:      x1 + pillW,
					Command: pText,
				})
				writeVPLine(l.Center(pill, vpContentW, c.SidebarBg))
				if pillStep == 2 && i < maxShow-1 && curLineIdx < vpH {
					writeVPLine(l.Pad("", vpContentW, c.SidebarBg))
				}
			}
			for curLineIdx < vpH {
				writeVPLine(l.Pad("", vpContentW, c.SidebarBg))
			}
		} else {
			aiWrapW := max(12, (vpContentW*88)/100)
			maxBubbleW := max(12, (vpContentW*75)/100)
			innerBubbleMaxW := max(6, maxBubbleW-2)
			for i, entry := range st.Entries {
				if i > 0 {
					writeVPLine(l.Pad("", vpContentW, c.SidebarBg))
				}
				switch entry.Role {
				case "user":
					var wrapped []string
					bubbleContentW := 1
					for _, rawLn := range strings.Split(entry.Content, "\n") {
						for _, wl := range l.Wrap(rawLn, innerBubbleMaxW) {
							wrapped = append(wrapped, wl)
							if w := lipgloss.Width(wl); w > bubbleContentW {
								bubbleContentW = w
							}
						}
					}
					if len(wrapped) == 0 {
						wrapped = []string{""}
					}
					bubbleW := min(vpContentW-1, bubbleContentW+2)
					leftMargin := max(0, vpContentW-1-bubbleW)
					bubbleSt := lipgloss.NewStyle().Background(c.DiffHunkBg).Foreground(c.TextBright)
					leftSp := l.Surface(c.Text, c.SidebarBg).Render(strings.Repeat(" ", leftMargin))
					rightSp := l.Surface(c.Text, c.SidebarBg).Render(" ")
					for _, wl := range wrapped {
						writeVPLine(leftSp + bubbleSt.Render(" "+l.PadText(wl, bubbleContentW)+" ") + rightSp)
					}
				case "assistant":
					hdr := l.Surface(c.Purple, c.SidebarBg).Bold(true).Render("  ✦ " + agentBadge)
					writeVPLine(hdr)
					for _, ml := range l.Markdown(entry.Content, aiWrapW) {
						writeVPLine(ml)
					}
					if meta := FormatCompletedMeta(entry.CompletedAt, entry.ElapsedMs, time.Now()); meta != "" {
						writeVPLine(l.Surface(c.TextDim, c.SidebarBg).Render("  " + meta))
					}
					if len(entry.SuggestedCmds) > 0 {
						batchCard(st, l, i, &st.Entries[i], vpContentW, &curLineIdx, writeVPLine)
					}
					if chips := l.chips(entry.Content, vpContentW); len(chips) > 0 {
						chipRow := l.Surface(c.Text, c.SidebarBg).Render("  ")
						curX := 2
						maxChipLineW := max(16, vpContentW-1)
						for _, chip := range chips {
							pill := chip.Pill
							pw := lipgloss.Width(pill)
							if curX > 2 && curX+1+pw > maxChipLineW {
								writeVPLine(chipRow)
								chipRow = l.Surface(c.Text, c.SidebarBg).Render("  ")
								curX = 2
							}
							if curX > 2 {
								chipRow += l.Surface(c.Text, c.SidebarBg).Render(" ")
								curX++
							}
							hit := chip.Hit
							hit.Line, hit.X1, hit.X2 = curLineIdx, curX, curX+pw
							st.VPNavHits = append(st.VPNavHits, hit)
							chipRow += pill
							curX += pw
						}
						if curX > 2 {
							writeVPLine(chipRow)
						}
					}
				case "command":
					hdr := l.Surface(c.Cyan, c.SidebarBg).Bold(true).Render("  $ " + l.Truncate(entry.Command, max(8, vpContentW-6)))
					writeVPLine(hdr)
					outText := strings.TrimSpace(entry.Content)
					if outText == "" {
						outText = l.Text("cmd_ok")
					}
					outSt := l.Surface(c.TextMuted, c.SidebarBg)
					for _, rawLn := range strings.Split(outText, "\n") {
						for _, wl := range l.Wrap(rawLn, max(8, aiWrapW-4)) {
							writeVPLine(outSt.Render("    " + wl))
						}
					}
				case "error":
					errSt := l.Surface(c.Red, c.SidebarBg).Bold(true)
					for _, rawLn := range strings.Split("✗ "+entry.Content, "\n") {
						for _, wl := range l.Wrap(rawLn, max(8, aiWrapW-4)) {
							writeVPLine(errSt.Render("  " + wl))
						}
					}
				}
			}
			if st.Loading {
				if len(st.Entries) > 0 {
					writeVPLine(l.Pad("", vpContentW, c.SidebarBg))
				}
				hdr := l.Surface(c.Purple, c.SidebarBg).Bold(true).Render("  ✦ " + agentBadge)
				if tool := strings.TrimSpace(st.StreamTool); tool != "" {
					toolPill := lipgloss.NewStyle().
						Background(c.PanelHeaderBg).
						Foreground(c.TextMuted).
						Render(" ⚙ " + l.Truncate(tool, 24) + " ")
					hdr += l.Surface(c.Text, c.SidebarBg).Render(" ") + toolPill
				}
				writeVPLine(hdr)
				spin := l.Solid(l.Spinner, c.SidebarBg)
				if streamTxt := strings.TrimSpace(st.StreamText); streamTxt != "" {
					mdLines := l.Markdown(streamTxt, aiWrapW)
					if len(mdLines) > 0 {
						for j := 0; j < len(mdLines)-1; j++ {
							writeVPLine(mdLines[j])
						}
						last := mdLines[len(mdLines)-1]
						if lipgloss.Width(last)+1+lipgloss.Width(spin) <= vpContentW {
							writeVPLine(last + l.Surface(c.Text, c.SidebarBg).Render(" ") + spin)
						} else {
							writeVPLine(last)
							writeVPLine(l.Surface(c.Text, c.SidebarBg).Render("  ") + spin)
						}
					} else {
						writeVPLine(l.Surface(c.Text, c.SidebarBg).Render("  ") + spin)
					}
				} else {
					writeVPLine(l.Surface(c.Text, c.SidebarBg).Render("  ") + spin)
				}
			}
		}
		wasDirty := st.ContentDirty
		st.VP.SetContent(strings.TrimSuffix(b.String(), "\n"))
		if wasDirty {
			st.VP.GotoBottom()
		}
		st.ContentDirty = false
		st.LastWidth = vpContentW
		st.LastCount = len(st.Entries)
		st.LastLoading = st.Loading
		st.LastRunning = st.RunningCmd
		st.LastTheme = l.ThemeName
		st.LastTrans = l.Transparent
		st.LastLang = l.Lang
		st.LastWordWrap = l.WordWrap
		st.LastAgentBadge = agentBadge
		st.LastStarterSig = starterSig
		st.LastSpinnerFrame = spinnerFrame
		st.LastStreamLen = len(st.StreamText)
		st.LastStreamTool = st.StreamTool
		st.LastCmdSig = cmdSig
		st.LastAutoMode = autoMode
		st.LastDataSig = l.DataSig
	}

	st.VPTopY = len(lines)
	st.VPHeight = vpH
	st.SBRelX = width - 2
	total := st.VP.TotalLineCount()
	var sb []string
	if len(st.Entries) == 0 && !st.Loading && !st.RunningCmd {
		sb = make([]string, vpH)
		blankCell := l.Pad(" ", 1, c.SidebarBg)
		for i := range sb {
			sb[i] = blankCell
		}
	} else {
		sb = l.Scrollbar(vpH, total, st.VP.YOffset, vpH, c.SidebarBg)
	}
	sbGap := l.Pad(" ", 1, c.SidebarBg)
	vpLines := strings.Split(st.VP.View(), "\n")
	for i := 0; i < vpH; i++ {
		row := ""
		if i < len(vpLines) {
			row = vpLines[i]
		}
		if !l.Transparent {
			row = l.Opaque(row, c.SidebarBg)
		}
		lines = append(lines, l.Pad(row, vpContentW, c.SidebarBg)+sb[i]+sbGap)
	}

	isBusy := st.Loading || st.RunningCmd
	st.Input.Placeholder = l.Strings.ChatPlaceholder
	// Connected rounded input + send group box:
	//   ╭────...────┬───╮
	//   │ input...  │ ↵ │
	//   ╰────...────┴───╯
	// Outer left/right 1-col padding inside width => totalBoxW = max(16, width-2)
	// Fixed framing chars: "╭"(1) + inputInnerW + "┬"(1) + "───"(3) + "╮"(1)
	totalBoxW := max(16, width-2)
	inputInnerW := max(8, totalBoxW-6)

	inputBg := c.PanelHeaderBg
	boxBorder := c.Border
	if !isBusy && l.Focused {
		boxBorder = c.BorderActive
	}
	if isBusy {
		st.Input.Blur()
		st.Input.PromptStyle = l.Surface(c.TextDim, inputBg)
		st.Input.TextStyle = l.Surface(c.TextDim, inputBg)
		st.Input.PlaceholderStyle = l.Surface(c.TextDim, inputBg)
		st.Input.Cursor.Style = l.Surface(c.TextDim, inputBg)
	} else {
		st.Input.PromptStyle = l.Surface(c.Blue, inputBg).Bold(true)
		st.Input.TextStyle = l.Surface(c.TextBright, inputBg)
		st.Input.PlaceholderStyle = l.Surface(c.TextMuted, inputBg)
		st.Input.Cursor.Style = l.Surface(c.TextBright, inputBg)
	}
	st.Input.Prompt = ""
	showInputClear := !isBusy && st.Input.Value() != ""
	clearBtnW := 0
	clearBtn := ""
	if showInputClear {
		clearBtn = lipgloss.NewStyle().Background(inputBg).Foreground(c.TextMuted).Render(" × ")
		clearBtnW = lipgloss.Width(clearBtn)
	}
	st.Input.Width = max(4, inputInnerW-clearBtnW-2)

	inputInner := l.Opaque(" "+st.Input.View(), inputBg)
	if !l.Transparent {
		inputInner = l.PadStyled(inputInner, max(1, inputInnerW-clearBtnW), inputBg)
	} else {
		inputInner = l.PadStyled(inputInner, max(1, inputInnerW-clearBtnW), "")
	}
	if showInputClear {
		inputInner += clearBtn
	}

	var sendCell string
	rightHitID := "ai_helper:send"
	if st.Loading {
		sendCell = l.Surface(c.Red, c.SidebarBg).Bold(true).Render(" ■ ")
		rightHitID = "ai_helper:stop"
	} else if st.RunningCmd {
		spView := l.Spinner
		spCell := l.Surface(c.Blue, c.SidebarBg).Bold(true).Render(" " + spView + " ")
		if !l.Transparent {
			spCell = l.Solid(spCell, c.SidebarBg)
		}
		sendCell = l.PadStyled(spCell, 3, c.SidebarBg)
	} else {
		sendCell = l.Surface(c.Blue, c.SidebarBg).Bold(true).Render(" ↵ ")
	}

	bSt := l.Surface(boxBorder, c.SidebarBg)
	topRow := bSt.Render("╭" + strings.Repeat("─", inputInnerW) + "┬───╮")
	midRow := bSt.Render("│") + inputInner + bSt.Render("│") + sendCell + bSt.Render("│")
	botRow := bSt.Render("╰" + strings.Repeat("─", inputInnerW) + "┴───╯")
	groupRows := [3]string{topRow, midRow, botRow}

	leadPad := l.Surface(c.Text, c.SidebarBg).Render(" ")
	// Right compartment starts at leadPad(1) + leftBorder(1) + inputInnerW = 2 + inputInnerW, width = 5 ("┬───╮" / "│ ↵ │" / "┴───╯")
	sendX1 := 2 + inputInnerW
	sendX2 := sendX1 + 5
	st.InputBoxY1 = len(lines)
	st.InputBoxY2 = len(lines) + 2
	st.InputTextX1 = 3
	st.InputTextX2 = 2 + inputInnerW - clearBtnW
	for i := 0; i < 3; i++ {
		rowY := len(lines)
		if i == 1 && showInputClear {
			clearX1 := 2 + max(1, inputInnerW-clearBtnW)
			st.PaneRelHits = append(st.PaneRelHits, Hit{
				X1: clearX1,
				X2: clearX1 + clearBtnW,
				Y:  rowY,
				ID: "ai_helper:clear_input",
			})
		}
		st.PaneRelHits = append(st.PaneRelHits, Hit{
			X1: sendX1,
			X2: sendX2,
			Y:  rowY,
			ID: rightHitID,
		})
		lines = append(lines, l.Pad(leadPad+groupRows[i], width, c.SidebarBg))
	}

	autoOn := l.AutoRun
	cbGlyph := "☐"
	cbFg := c.TextMuted
	lblFg := c.TextMuted
	if autoOn {
		cbGlyph = "☑"
		cbFg = c.Blue
		lblFg = c.TextBright
	}
	toggleBtn := l.Surface(cbFg, c.SidebarBg).Bold(autoOn).Render(cbGlyph) +
		l.Surface(lblFg, c.SidebarBg).Render(" "+l.Strings.AutoRun)
	toggleW := lipgloss.Width(toggleBtn)
	toggleX1 := max(1, width-1-toggleW)
	footerY := len(lines)
	st.PaneRelHits = append(st.PaneRelHits, Hit{
		X1: toggleX1,
		X2: toggleX1 + toggleW,
		Y:  footerY,
		ID: "ai_helper:toggle_auto",
	})
	availBadgeW := toggleX1 - 2
	footerPrefix := l.Surface(c.Text, c.SidebarBg).Render(strings.Repeat(" ", toggleX1))
	if availBadgeW >= 8 {
		badge := lipgloss.NewStyle().
			Background(c.PanelHeaderBg).
			Foreground(c.Purple).
			Render(" " + l.Truncate(l.Badge(), max(4, availBadgeW-2)) + " ")
		badgeW := lipgloss.Width(badge)
		st.PaneRelHits = append(st.PaneRelHits, Hit{
			X1: 1,
			X2: 1 + badgeW,
			Y:  footerY,
			ID: "ai_helper:provider",
		})
		gapW := max(0, toggleX1-1-badgeW)
		leadPad := l.Surface(c.Text, c.SidebarBg).Render(" ")
		gapStr := l.Surface(c.Text, c.SidebarBg).Render(strings.Repeat(" ", gapW))
		footerPrefix = leadPad + badge + gapStr
	}
	lines = append(lines, l.Pad(footerPrefix+toggleBtn, width, c.SidebarBg))
	return l.Join(lines, width, height, c.SidebarBg)
}

func header(st *Core, l *Look, width int) string {
	c := l.Colors
	titleText := "✦ " + l.Strings.AssistantTitle
	histFg := c.ButtonFg
	if st.HistoryOpen {
		histFg = c.Blue
	}
	histPill := lipgloss.NewStyle().
		Background(c.ButtonBg).
		Foreground(histFg).
		Bold(st.HistoryOpen).
		Render(" ≡ ")
	btnSep := lipgloss.NewStyle().
		Background(c.ButtonBg).
		Foreground(c.Border).
		Render("│")
	clearPill := l.Pill("+", l.Strings.NewChat, c.ButtonFg, false)
	closeBtn := lipgloss.NewStyle().
		Background(c.ButtonBg).
		Foreground(c.TextMuted).
		Render(" × ")

	sp := l.Surface(c.Text, c.SidebarBg).Render(" ")
	rightGroup := histPill + btnSep + clearPill + sp + closeBtn + sp
	rightW := lipgloss.Width(rightGroup)

	titleColor := c.TextBright
	starColor := c.Purple
	if l.Focused {
		starColor = c.Blue
	}
	maxTitleW := max(8, width-rightW-3)
	titleStr := l.Surface(starColor, c.SidebarBg).Bold(true).Render("  ✦") +
		l.Surface(titleColor, c.SidebarBg).Bold(true).Render(" "+l.Truncate(strings.TrimPrefix(titleText, "✦ "), max(4, maxTitleW-4)))
	leftGroup := titleStr
	leftW := lipgloss.Width(leftGroup)
	gapW := max(1, width-leftW-rightW)
	gap := l.Surface(c.Text, c.SidebarBg).Render(strings.Repeat(" ", gapW))

	histX := leftW + gapW
	histW := lipgloss.Width(histPill)
	clearX := histX + histW + lipgloss.Width(btnSep)
	clearW := lipgloss.Width(clearPill)
	closeX := clearX + clearW + 1
	closeW := lipgloss.Width(closeBtn)
	st.PaneRelHits = append(st.PaneRelHits,
		Hit{X1: histX, X2: histX + histW, Y: 0, ID: "ai_helper:history"},
		Hit{X1: clearX, X2: clearX + clearW, Y: 0, ID: "ai_helper:clear"},
		Hit{X1: closeX, X2: closeX + closeW, Y: 0, ID: "ai_helper:close"},
	)
	return l.Pad(leftGroup+gap+rightGroup, width, c.SidebarBg)
}

// HistoryBox is the list of saved chats and how many rows it shows.
func HistoryBox(st *Core, l *Look) (string, int) {
	c := l.Colors
	maxBoxW := max(24, st.PaneW-2)
	boxInnerW := clamp(st.PaneW-4, 24, min(52, maxBoxW))
	maxShow := 8
	total := len(st.Sessions)
	visRows := min(total, maxShow)
	if visRows == 0 {
		visRows = 1
	}

	rows := make([]string, 0, visRows)
	if total == 0 {
		row := lipgloss.NewStyle().Background(c.SidebarBg).Foreground(c.TextMuted).Render("  " + l.Truncate(l.Strings.NoSavedChats, boxInnerW-2))
		rows = append(rows, l.PadStyled(row, boxInnerW, c.SidebarBg))
	} else {
		st.HistoryCursor = clamp(st.HistoryCursor, 0, total-1)
		maxOff := max(0, total-visRows)
		st.HistoryOffset = clamp(st.HistoryOffset, 0, maxOff)
		sb := l.Scrollbar(visRows, total, st.HistoryOffset, visRows, c.SidebarBg)
		contentW := max(10, boxInnerW-1)
		for r := 0; r < visRows; r++ {
			idx := st.HistoryOffset + r
			s := st.Sessions[idx]
			isSel := idx == st.HistoryCursor
			isCur := s.ID != "" && s.ID == st.CurrentSessionID
			bg := c.SidebarBg
			fg := c.TextBright
			if isSel {
				bg = c.SelectionDim
			}
			check := "  "
			checkFg := c.TextMuted
			if isCur {
				check = "✓ "
				checkFg = c.Blue
			}
			rel := l.RelTime(s.UpdatedAt)
			relW := lipgloss.Width(rel)
			titleW := max(6, contentW-2-relW-2)
			title := l.Truncate(s.Title, titleW)
			gapW := max(1, contentW-2-lipgloss.Width(title)-relW)
			rowStr := lipgloss.NewStyle().Background(bg).Foreground(checkFg).Bold(isCur).Render(check) +
				lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(title) +
				lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW)) +
				lipgloss.NewStyle().Background(bg).Foreground(c.TextMuted).Render(rel)
			rows = append(rows, l.PadStyled(rowStr, contentW, bg)+sb[r])
		}
	}

	boxSt := lipgloss.NewStyle().
		Background(c.SidebarBg).
		Foreground(c.Text).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c.BorderActive).
		BorderBackground(c.SidebarBg).
		Padding(0, 1)
	box := boxSt.Render(strings.Join(rows, "\n"))
	return box, visRows
}

func batchCard(st *Core, l *Look, msgIdx int, entry *Entry, vpContentW int, curLineIdx *int, writeVPLine func(string)) {
	c := l.Colors
	if entry == nil || len(entry.SuggestedCmds) == 0 {
		return
	}
	cardW := max(18, vpContentW-4)
	innerW := cardW - 2
	cardBg := c.PanelHeaderBg
	indentPad := l.Surface(c.Text, c.SidebarBg).Render("  ")
	bSt := l.Surface(c.Border, c.SidebarBg)
	topBorder := indentPad + bSt.Render("╭"+strings.Repeat("─", innerW)+"╮")
	botBorder := indentPad + bSt.Render("╰"+strings.Repeat("─", innerW)+"╯")
	lWall := bSt.Render("│")
	rWall := bSt.Render("│")

	writeVPLine(topBorder)
	pendingCount := 0
	hasRunning := false
	for cmdIdx, cmdLine := range entry.SuggestedCmds {
		k := strconv.Itoa(cmdIdx)
		state := entry.CmdStates[k]
		errMsg := entry.CmdErrors[k]
		maxCmdW := max(4, innerW-4)
		if l.FullCommands {
			// What is approved is what runs, so all of it is shown.
			writeCommand(st, l, state, cmdLine, errMsg, innerW, func(row string) {
				writeVPLine(indentPad + lWall + l.PadStyled(row, innerW, cardBg) + rWall)
			})
			switch state {
			case "running":
				hasRunning = true
			case "", "pending":
				pendingCount++
			}
			continue
		}
		switch state {
		case "running":
			hasRunning = true
			sp := l.Solid(l.Spinner, cardBg)
			row := lipgloss.NewStyle().Background(cardBg).Render(" ") +
				sp +
				lipgloss.NewStyle().Background(cardBg).Foreground(c.TextBright).Bold(true).Render(" "+l.Truncate(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + l.PadStyled(row, innerW, cardBg) + rWall)
		case "done":
			row := lipgloss.NewStyle().Background(cardBg).Foreground(c.Green).Bold(true).Render(" ✓ ") +
				lipgloss.NewStyle().Background(cardBg).Foreground(c.TextMuted).Render(l.Truncate(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + l.PadStyled(row, innerW, cardBg) + rWall)
		case "failed":
			row := lipgloss.NewStyle().Background(cardBg).Foreground(c.Red).Bold(true).Render(" ✗ ") +
				lipgloss.NewStyle().Background(cardBg).Foreground(c.Text).Render(l.Truncate(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + l.PadStyled(row, innerW, cardBg) + rWall)
			if strings.TrimSpace(errMsg) != "" {
				errRow := lipgloss.NewStyle().Background(cardBg).Foreground(c.Red).Render("   " + l.Truncate(errMsg, maxCmdW))
				writeVPLine(indentPad + lWall + l.PadStyled(errRow, innerW, cardBg) + rWall)
			}
		case "rejected":
			row := lipgloss.NewStyle().Background(cardBg).Foreground(c.TextDim).Render(" ✕ " + l.Truncate(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + l.PadStyled(row, innerW, cardBg) + rWall)
		default:
			pendingCount++
			row := lipgloss.NewStyle().Background(cardBg).Foreground(c.Cyan).Render(" ⚙ ") +
				lipgloss.NewStyle().Background(cardBg).Foreground(c.TextBright).Render(l.Truncate(cmdLine, maxCmdW))
			writeVPLine(indentPad + lWall + l.PadStyled(row, innerW, cardBg) + rWall)
		}
	}

	if pendingCount > 0 && !hasRunning && !st.RunningCmd {
		divInner := lipgloss.NewStyle().Background(cardBg).Foreground(c.Border).Render(strings.Repeat("╌", innerW))
		writeVPLine(indentPad + lWall + divInner + rWall)

		rejLbl := l.Text("reject")
		appLbl := l.Text("approve")
		if len(entry.SuggestedCmds) >= 2 {
			rejLbl = l.Text("reject_all")
			appLbl = l.Text("approve_all")
		}
		rejBtn := lipgloss.NewStyle().Background(c.ButtonBg).Foreground(c.TextMuted).Render(" " + rejLbl + " ")
		appBtn := lipgloss.NewStyle().Background(c.SelectionBg).Foreground(c.SelectionFg).Bold(true).Render(" " + appLbl + " ")
		rejW := lipgloss.Width(rejBtn)
		appW := lipgloss.Width(appBtn)
		rightPad := lipgloss.NewStyle().Background(cardBg).Render(" ")
		gapW := max(0, innerW-rejW-appW-1)
		gap := lipgloss.NewStyle().Background(cardBg).Render(strings.Repeat(" ", gapW))
		footerRow := gap + rejBtn + appBtn + rightPad

		btnLine := *curLineIdx
		rejX1 := 3 + gapW
		rejX2 := rejX1 + rejW
		appX1 := rejX2
		appX2 := appX1 + appW
		st.VPCmdHits = append(st.VPCmdHits,
			CmdHit{
				Line:   btnLine,
				X1:     rejX1,
				X2:     rejX2,
				MsgIdx: msgIdx,
				Action: "reject_all",
			},
			CmdHit{
				Line:   btnLine,
				X1:     appX1,
				X2:     appX2,
				MsgIdx: msgIdx,
				Action: "approve_all",
			},
		)
		writeVPLine(indentPad + lWall + l.PadStyled(footerRow, innerW, cardBg) + rWall)
	}
	writeVPLine(botBorder)
}

func FormatCompletedMeta(completedAt time.Time, elapsedMs int64, now time.Time) string {
	var parts []string
	if !completedAt.IsZero() {
		localT := completedAt.Local()
		localNow := now.Local()
		if localT.Year() == localNow.Year() && localT.YearDay() == localNow.YearDay() {
			parts = append(parts, localT.Format("15:04"))
		} else {
			parts = append(parts, localT.Format("01-02 15:04"))
		}
	}
	if elapsedMs > 0 {
		parts = append(parts, FormatElapsed(elapsedMs))
	}
	return strings.Join(parts, " · ")
}

func FormatElapsed(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	if ms < 60_000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000.0)
	}
	totalSec := ms / 1000
	mins := totalSec / 60
	secs := totalSec % 60
	return fmt.Sprintf("%dm %02ds", mins, secs)
}

// writeCommand is one command of a card, wrapped so that none of it is hidden.
func writeCommand(st *Core, l *Look, state, cmdLine, errMsg string, innerW int, write func(string)) {
	c := l.Colors
	bg := c.PanelHeaderBg
	mark, fg, markFg := " ⚙ ", c.TextBright, c.Cyan
	switch state {
	case "running":
		mark, markFg = " "+l.Spinner+" ", c.Blue
	case "done":
		mark, fg, markFg = " ✓ ", c.TextMuted, c.Green
	case "failed":
		mark, fg, markFg = " ✗ ", c.Text, c.Red
	case "rejected":
		mark, fg, markFg = " ✕ ", c.TextDim, c.TextDim
	}
	style := func(fg lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Background(bg).Foreground(fg) }
	for i, part := range hardWrap(cmdLine, max(4, innerW-4)) {
		lead := "   "
		if i == 0 {
			lead = l.Solid(style(markFg).Bold(true).Render(mark), bg)
		}
		write(lead + style(fg).Render(part))
	}
	if state == "failed" && strings.TrimSpace(errMsg) != "" {
		write(style(c.Red).Render("   " + l.Truncate(errMsg, max(4, innerW-4))))
	}
}

// hardWrap breaks s into lines of at most w cells without dropping anything.
func hardWrap(s string, w int) []string {
	var out []string
	line, n := "", 0
	for _, r := range strings.ReplaceAll(s, "\t", "    ") {
		if r == '\n' {
			out, line, n = append(out, line), "", 0
			continue
		}
		rw := lipgloss.Width(string(r))
		if n+rw > w && line != "" {
			out, line, n = append(out, line), "", 0
		}
		line, n = line+string(r), n+rw
	}
	return append(out, line)
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }
