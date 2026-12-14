package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/papership/sparklegit/internal/github"
)

type prsState struct {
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

func newPRsState() prsState {
	return prsState{
		State:        "open",
		LastClickIdx: -1,
	}
}

func (m *App) filteredPRs() []github.PullRequest {
	if m.prLabelFilter == "" {
		return m.prs
	}
	out := make([]github.PullRequest, 0, len(m.prs))
	for _, pr := range m.prs {
		for _, lbl := range pr.Labels {
			if strings.EqualFold(lbl, m.prLabelFilter) {
				out = append(out, pr)
				break
			}
		}
	}
	return out
}

func (m *App) selectedPR() *github.PullRequest {
	items := m.filteredPRs()
	if len(items) == 0 {
		return nil
	}
	idx := clamp(m.prsView.Cursor, 0, len(items)-1)
	pr := items[idx]
	return &pr
}

func (m *App) renderPRsPane(width, height int) string {
	if width < 8 || height < 4 {
		return ""
	}

	focused := m.focus == FocusMain
	innerW := width
	contentW := max(8, innerW-2)
	innerH := height - 2
	if innerH < 1 {
		innerH = 1
	}

	m.prsView.LabelBadgeHits = m.prsView.LabelBadgeHits[:0]
	m.prsView.NumberHits = m.prsView.NumberHits[:0]
	title := "⇄ " + m.tr.PullRequests
	hdrRow, hdrHits := m.renderListActionHeader(title, m.prsView.State, "prs:state_menu", m.prLabelFilter, "prs:label_menu", "pr:new", "pr:refresh", width, focused)
	m.prsView.HeaderHits = hdrHits

	lines := make([]string, 0, height)
	lines = append(lines, hdrRow)
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))

	if m.repoInfo == nil || m.repoInfo.GitHubOwner == "" || m.repoInfo.GitHubRepo == "" {
		lines = append(lines, renderEmptyState(width, innerH, "⇄", m.tr.PRNoRemote, ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	if m.ghClient == nil {
		lines = append(lines, renderEmptyState(width, innerH, "⇄", m.tr.PRNeedLogin, ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	if m.ghLoading && (m.ghSwitchingFilter || len(m.prs) == 0) {
		if m.showGHSpinner {
			lines = append(lines, m.renderGHCenteredSpinner(width, innerH)...)
		}
		return joinPaneLines(lines, width, height, ColorBg)
	}

	items := m.filteredPRs()
	if len(items) == 0 {
		lines = append(lines, renderEmptyState(width, innerH, "⇄", m.emptyStateText("no_prs"), ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	m.prsView.Cursor = clamp(m.prsView.Cursor, 0, len(items)-1)
	if m.prsView.SnapToCursor {
		if m.prsView.Cursor < m.prsView.Offset {
			m.prsView.Offset = m.prsView.Cursor
		}
		if m.prsView.Cursor >= m.prsView.Offset+innerH {
			m.prsView.Offset = m.prsView.Cursor - innerH + 1
		}
		m.prsView.SnapToCursor = false
	}
	maxOff := len(items) - innerH
	if maxOff < 0 {
		maxOff = 0
	}
	m.prsView.Offset = clamp(m.prsView.Offset, 0, maxOff)

	numW := 4
	for r := 0; r < innerH; r++ {
		idx := m.prsView.Offset + r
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
	branchW := 20
	dateW := 6
	if contentW < 92 {
		branchW = 14
	}
	if contentW < 68 {
		branchW = 0
	}
	if contentW < 48 {
		authorW = 0
	}
	if contentW < 40 {
		dateW = 0
	}

	rightMetaW := 0
	if branchW > 0 {
		rightMetaW += branchW + 2
	}
	if authorW > 0 {
		rightMetaW += authorW + 2
	}
	if dateW > 0 {
		if branchW > 0 || authorW > 0 {
			rightMetaW += dateW + 1
		} else {
			rightMetaW += dateW + 2
		}
	}
	titleAvail := contentW - prefixW - rightMetaW
	if titleAvail < 10 {
		titleAvail = 10
	}

	m.prsView.AuthorX1, m.prsView.AuthorX2 = 0, 0
	m.prsView.DateX1, m.prsView.DateX2 = 0, 0
	{
		colX := prefixW + titleAvail
		if branchW > 0 {
			colX += 2 + branchW
		}
		if authorW > 0 {
			m.prsView.AuthorX1 = colX + 2
			m.prsView.AuthorX2 = m.prsView.AuthorX1 + authorW
			colX = m.prsView.AuthorX2
		}
		if dateW > 0 {
			if branchW > 0 || authorW > 0 {
				m.prsView.DateX1 = colX + 1
			} else {
				m.prsView.DateX1 = colX + 2
			}
			m.prsView.DateX2 = m.prsView.DateX1 + dateW
		}
	}

	sb := renderScrollbar(innerH, len(items), m.prsView.Offset, innerH)
	sbGap := padSurface(" ", 1, ColorBg)

	for i := 0; i < innerH; i++ {
		idx := m.prsView.Offset + i
		if idx >= len(items) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[i]+sbGap)
			continue
		}
		pr := items[idx]
		isSel := idx == m.prsView.Cursor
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

		dotGlyph := "●"
		numState := "open"
		numColor := ColorGreen
		if pr.Draft {
			dotGlyph = "○"
			numState = "draft"
			numColor = ColorTextMuted
		} else if strings.EqualFold(pr.State, "merged") {
			dotGlyph = "●"
			numState = "merged"
			numColor = ColorPurple
		} else if strings.EqualFold(pr.State, "closed") {
			dotGlyph = "●"
			numState = "closed"
			numColor = ColorPurple
		}
		numLabel := fmt.Sprintf("%s%d", dotGlyph, pr.Number)
		numStr := rowStyle(numColor, bg, isSel).Bold(true).Render(padRight("  "+numLabel, prefixW))
		m.prsView.NumberHits = append(m.prsView.NumberHits, ghNumberHit{
			X1:     2,
			X2:     2 + lipgloss.Width(numLabel),
			Y:      2 + i,
			Number: pr.Number,
			State:  numState,
		})

		titleStyle := rowStyle(fg, bg, isSel)
		if isSel {
			titleStyle = titleStyle.Bold(true)
		}
		sep := rowStyle(fg, bg, isSel).Render("  ")
		sep1 := rowStyle(fg, bg, isSel).Render(" ")

		mKey := fmt.Sprintf("pr:%d", pr.Number)
		titlePart := ""
		if len(pr.Labels) > 0 && titleAvail >= 8 {
			badge := lipgloss.NewStyle().
				Background(ColorButtonBg).
				Foreground(ColorBlue).
				Render(m.compactLabelBadgeLabel(len(pr.Labels)))
			badgeW := lipgloss.Width(badge)
			textW := max(4, titleAvail-badgeW-1)
			titlePart = m.renderMarqueeTitle(mKey, pr.Title, textW, isSel, titleStyle) + sep1 + badge
			badgeX1 := prefixW + textW + 1
			m.prsView.LabelBadgeHits = append(m.prsView.LabelBadgeHits, labelBadgeHit{
				X1:     badgeX1,
				X2:     badgeX1 + badgeW,
				Y:      2 + i,
				Labels: pr.Labels,
			})
		} else {
			titlePart = m.renderMarqueeTitle(mKey, pr.Title, titleAvail, isSel, titleStyle)
		}

		row := numStr + titlePart

		hasPrevMeta := false
		if branchW > 0 {
			br := fmt.Sprintf("%s → %s", pr.HeadRef, pr.BaseRef)
			brColor := ColorPurple
			row += sep + rowStyle(brColor, bg, isSel).Render(padRight(br, branchW))
			hasPrevMeta = true
		}
		if authorW > 0 {
			row += sep + renderAuthorBadge(pr.Author)
			hasPrevMeta = true
		}
		if dateW > 0 {
			metaSep := sep
			if hasPrevMeta {
				metaSep = sep1
			}
			rel := formatCompactRelTime(pr.UpdatedAt, m.lang)
			if rel == "" {
				rel = formatRelativeTime(pr.UpdatedAt)
			}
			row += metaSep + rowStyle(muted, bg, isSel).Render(padLeft(rel, dateW))
		}

		lines = append(lines, padRowRight(row, contentW, bg, isSel)+sb[i]+sbGap)
	}

	return joinPaneLines(lines, width, height, ColorBg)
}
