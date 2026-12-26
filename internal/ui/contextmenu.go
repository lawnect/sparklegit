package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

type contextMenuItem struct {
	Label    string
	Icon     string
	Color    lipgloss.Color
	Shortcut string
	Danger   bool
	Action   string
	Payload  string
	Payload2 string
	Flag     bool
	Index    int
	Files    []git.FileChange
}

type contextMenuState struct {
	Open        bool
	X, Y        int
	Cursor      int
	Items       []contextMenuItem
	BorderColor lipgloss.Color
	HoverOpened bool
	TriggerX1   int
	TriggerX2   int
	TriggerY    int
	BoxX1       int
	BoxY1       int
	BoxX2       int
	BoxY2       int
	ContentY    int
}

func (m *App) openContextMenu(x, y int, items []contextMenuItem) {
	if len(items) == 0 {
		return
	}
	m.hoverTooltip = tooltipState{}
	m.contextMenu = contextMenuState{
		Open:   true,
		X:      x,
		Y:      y,
		Cursor: 0,
		Items:  items,
	}
}

func (m *App) openHoverTagDropdown(x, y, trigX1, trigX2, trigY int, items []contextMenuItem) {
	if len(items) == 0 {
		return
	}
	m.hoverTooltip = tooltipState{}
	m.contextMenu = contextMenuState{
		Open:        true,
		X:           x,
		Y:           y,
		Cursor:      0,
		Items:       items,
		BorderColor: ColorBadgeTagFg,
		HoverOpened: true,
		TriggerX1:   trigX1,
		TriggerX2:   trigX2,
		TriggerY:    trigY,
	}
}

func (m *App) closeContextMenu() {
	m.contextMenu.Open = false
	m.contextMenu.Items = nil
	m.contextMenu.BorderColor = ""
	m.contextMenu.HoverOpened = false
}

func (m *App) renderContextMenuOverlay(bgView string) string {
	if !m.contextMenu.Open || len(m.contextMenu.Items) == 0 {
		return bgView
	}

	maxLabelW := 18
	maxShortW := 0
	for _, it := range m.contextMenu.Items {
		w := lipgloss.Width(it.Label)
		if it.Icon != "" {
			w += lipgloss.Width(it.Icon) + 1
		}
		if w > maxLabelW {
			maxLabelW = w
		}
		if w := lipgloss.Width(it.Shortcut); w > maxShortW {
			maxShortW = w
		}
	}
	maxLabelW = clamp(maxLabelW, 18, 36)
	innerW := maxLabelW + 2
	if maxShortW > 0 {
		innerW += maxShortW + 2
	}

	rows := make([]string, 0, len(m.contextMenu.Items))
	for i, it := range m.contextMenu.Items {
		isSel := i == m.contextMenu.Cursor
		bg := ColorSidebarBg
		fg := ColorTextBright
		shortFg := ColorTextDim
		if it.Danger {
			fg = ColorRed
		}
		if isSel {
			bg = ColorSelectionDim
			if it.Danger {
				bg = ColorRed
				fg = ColorSelectionFg
			} else {
				fg = ColorTextBright
			}
			shortFg = ColorTextMuted
		}

		var lbl string
		if it.Icon != "" {
			checkPart := "  "
			restTxt := it.Label
			if strings.HasPrefix(it.Label, "✓ ") {
				checkPart = "✓ "
				restTxt = strings.TrimPrefix(it.Label, "✓ ")
			} else if strings.HasPrefix(it.Label, "  ") {
				restTxt = strings.TrimPrefix(it.Label, "  ")
			}
			icFg := it.Color
			if icFg == "" {
				icFg = fg
			}
			if isSel && it.Danger {
				icFg = ColorSelectionFg
			}
			icW := lipgloss.Width(it.Icon)
			padTxt := padRight(restTxt, max(1, maxLabelW-2-icW-1))
			lbl = lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(" "+checkPart) +
				lipgloss.NewStyle().Background(bg).Foreground(icFg).Bold(true).Render(it.Icon) +
				lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(" "+padTxt)
		} else if strings.HasPrefix(it.Label, "◇ ") || strings.HasPrefix(it.Label, "\uf02c ") {
			prefix := "◇ "
			gemFg := ColorBadgeTagFg
			if strings.HasPrefix(it.Label, "\uf02c ") {
				prefix = "\uf02c "
				gemFg = ColorBlue
			}
			tagTxt := strings.TrimPrefix(it.Label, prefix)
			if isSel && it.Danger {
				gemFg = ColorSelectionFg
			}
			padLbl := padRight(tagTxt, max(1, maxLabelW-2))
			lbl = lipgloss.NewStyle().Background(bg).Render(" ") +
				lipgloss.NewStyle().Background(bg).Foreground(gemFg).Bold(true).Render(prefix) +
				lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(padLbl)
		} else {
			lbl = lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(isSel).Render(" " + padRight(it.Label, maxLabelW))
		}
		row := lbl
		if maxShortW > 0 {
			gap := lipgloss.NewStyle().Background(bg).Render("  ")
			sc := lipgloss.NewStyle().Background(bg).Foreground(shortFg).Render(padLeft(it.Shortcut, maxShortW) + " ")
			row += gap + sc
		} else {
			row += lipgloss.NewStyle().Background(bg).Render(" ")
		}
		rows = append(rows, padStyledRight(row, innerW, bg))
	}

	borderFg := ColorBorderActive
	if m.contextMenu.BorderColor != "" {
		borderFg = m.contextMenu.BorderColor
	}
	boxSt := lipgloss.NewStyle().
		Background(ColorSidebarBg).
		Foreground(ColorText).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderFg).
		BorderBackground(ColorSidebarBg).
		Padding(0, 1)

	box := boxSt.Render(strings.Join(rows, "\n"))
	out, x1, y1, x2, y2 := overlayAt(bgView, box, m.contextMenu.X, m.contextMenu.Y, m.width, m.height)
	m.contextMenu.BoxX1 = x1
	m.contextMenu.BoxY1 = y1
	m.contextMenu.BoxX2 = x2
	m.contextMenu.BoxY2 = y2
	m.contextMenu.ContentY = y1 + 1 // 1-row top border, vertical padding 0
	return out
}

func (m *App) handleContextMenuKey(key string) (tea.Model, tea.Cmd) {
	n := len(m.contextMenu.Items)
	if n == 0 || key == "esc" {
		m.closeContextMenu()
		return m, nil
	}
	switch key {
	case "up", "k":
		m.contextMenu.Cursor = (m.contextMenu.Cursor - 1 + n) % n
	case "down", "j":
		m.contextMenu.Cursor = (m.contextMenu.Cursor + 1) % n
	case "enter", " ":
		idx := clamp(m.contextMenu.Cursor, 0, n-1)
		it := m.contextMenu.Items[idx]
		m.closeContextMenu()
		return m, m.executeContextMenuItem(it)
	}
	return m, nil
}

func (m *App) handleContextMenuMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	cm := &m.contextMenu
	inBox := msg.X >= cm.BoxX1 && msg.X < cm.BoxX2 && msg.Y >= cm.BoxY1 && msg.Y < cm.BoxY2

	if msg.Action == tea.MouseActionMotion {
		if inBox {
			idx := msg.Y - cm.ContentY
			if idx >= 0 && idx < len(cm.Items) {
				cm.Cursor = idx
			}
			return m, nil
		}
		if cm.HoverOpened {
			inTrigger := msg.Y == cm.TriggerY && msg.X >= cm.TriggerX1 && msg.X < cm.TriggerX2
			if !inTrigger {
				m.closeContextMenu()
			}
		}
		return m, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		if !inBox {
			m.closeContextMenu()
			return m, nil
		}
		idx := msg.Y - cm.ContentY
		if idx >= 0 && idx < len(cm.Items) {
			it := cm.Items[idx]
			m.closeContextMenu()
			return m, m.executeContextMenuItem(it)
		}
		m.closeContextMenu()
		return m, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonRight {
		m.closeContextMenu()
		if m.isWelcomeVisible() {
			return m.handleWelcomeMouse(msg)
		}
		return m.handleRightClick(msg)
	}

	return m, nil
}

func (m *App) executeContextMenuItem(it contextMenuItem) tea.Cmd {
	switch it.Action {
	case "copy_sha":
		if err := copyToClipboard(it.Payload); err != nil {
			m.statusErr = "Copy failed: " + err.Error()
			return nil
		}
		short := it.Payload
		if len(short) > 7 {
			short = short[:7]
		}
		m.statusErr = ""
		msg := fmt.Sprintf(m.tr.StatusCopiedSHA, short)
		m.statusMsg = msg
		return m.showToast(msg)
	case "copy_text":
		if err := copyToClipboard(it.Payload); err != nil {
			m.statusErr = "Copy failed: " + err.Error()
			return nil
		}
		m.statusErr = ""
		msg := fmt.Sprintf(m.tr.StatusCopiedSHA, it.Payload)
		m.statusMsg = msg
		return m.showToast(msg)
	case "open_default_app":
		if it.Payload != "" {
			if err := openLocalFileDefault(it.Payload); err != nil {
				m.statusErr = err.Error()
			}
		}
	case "reveal_in_finder":
		if it.Payload != "" {
			if err := revealLocalPathInFinder(it.Payload, it.Flag); err != nil {
				m.statusErr = err.Error()
			}
		}
	case "create_branch_here":
		if m.gitClient == nil {
			return nil
		}
		m.closeModal()
		m.modal.Kind = ModalCreateBranch
		m.modal.BranchStartPoint = it.Payload
		m.modal.BranchInput.SetValue("")
		return m.modal.BranchInput.Focus()
	case "create_tag_here":
		return m.openCreateTagModal(it.Payload)
	case "gh_set_state":
		m.ghSwitchingFilter = true
		m.ghLoading = true
		m.busy = true
		if it.Flag {
			m.prsView.State = it.Payload
			m.prsView.Cursor = 0
			m.prsView.Offset = 0
			m.detail.CommitVP.GotoTop()
			m.detail.lastGHVPValid = false
			m.busyAction = "refresh_prs"
			return m.loadPRsCmd()
		}
		m.issuesView.State = it.Payload
		m.issuesView.Cursor = 0
		m.issuesView.Offset = 0
		m.detail.CommitVP.GotoTop()
		m.detail.lastGHVPValid = false
		m.busyAction = "refresh_issues"
		return m.loadIssuesCmd()
	case "gh_set_label":
		return m.setGHLabelFilter(it.Flag, it.Payload)
	case "gh_toggle_label":
		return m.toggleGHLabelFilter(it.Flag, it.Payload)
	case "files_toggle_opt":
		switch it.Payload {
		case "regex":
			m.filesView.SearchRegex = !m.filesView.SearchRegex
		case "case":
			m.filesView.SearchCaseSensitive = !m.filesView.SearchCaseSensitive
		case "hidden":
			m.filesView.SearchIncludeHidden = !m.filesView.SearchIncludeHidden
		}
		return m.triggerFileSearchCmd()
	case "gh_change_item_state":
		return m.confirmGHStateChange(it.Flag, it.Index, it.Payload)
	case "gh_change_item_status":
		return m.confirmGHPlanningStatusChange(it.Flag, it.Index, it.Payload, it.Payload2)
	case "checkout":
		if m.gitClient != nil && it.Payload != "" {
			m.openCheckoutConfirm(it.Payload)
		}
	case "open_commit_gh":
		if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" && m.repoInfo.GitHubRepo != "" {
			url := github.CommitURL(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, it.Payload)
			if err := github.OpenBrowser(url); err != nil {
				m.statusErr = err.Error()
			} else {
				m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, url)
			}
		}
	case "open_branch_gh":
		if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" && m.repoInfo.GitHubRepo != "" {
			url := github.BranchURL(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo, it.Payload)
			if err := github.OpenBrowser(url); err != nil {
				m.statusErr = err.Error()
			} else {
				m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, url)
			}
		}
	case "open_repo_gh":
		if m.repoInfo != nil && m.repoInfo.GitHubOwner != "" && m.repoInfo.GitHubRepo != "" {
			url := github.RepoURL(m.repoInfo.GitHubOwner, m.repoInfo.GitHubRepo)
			if err := github.OpenBrowser(url); err != nil {
				m.statusErr = err.Error()
			} else {
				m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, url)
			}
		}
	case "delete_branch":
		if m.gitClient != nil && it.Payload != "" {
			m.openConfirm(
				m.tr.ConfirmDeleteBranchTitle,
				fmt.Sprintf(m.tr.ConfirmDeleteBranchMsg, it.Payload),
				true,
				"delete_branch",
				it.Payload,
				"",
				it.Flag,
				0,
			)
		}
	case "jump_to_commit":
		return m.scrollToCommitHash(it.Payload, it.Payload2)
	case "stash_pop":
		if m.gitClient != nil {
			ref := fmt.Sprintf("stash@{%d}", it.Index)
			m.openConfirm(
				m.tr.ConfirmStashPopTitle,
				fmt.Sprintf(m.tr.ConfirmStashPopMsg, ref, it.Payload),
				false,
				"stash_pop",
				it.Payload,
				"",
				false,
				it.Index,
			)
		}
	case "stash_drop":
		if m.gitClient != nil {
			ref := fmt.Sprintf("stash@{%d}", it.Index)
			m.openConfirm(
				m.tr.ConfirmStashDropTitle,
				fmt.Sprintf(m.tr.ConfirmStashDropMsg, ref, it.Payload),
				true,
				"stash_drop",
				it.Payload,
				"",
				false,
				it.Index,
			)
		}
	case "stage_file":
		if m.gitClient != nil && it.Payload != "" {
			m.clearChangeSelection()
			return m.stageFileCmd(it.Payload)
		}
	case "unstage_file":
		if m.gitClient != nil && it.Payload != "" {
			m.clearChangeSelection()
			return m.unstageFileCmd(it.Payload)
		}
	case "stage_files":
		if m.gitClient != nil && len(it.Files) > 0 {
			m.clearChangeSelection()
			return m.stageFolderFilesCmd(pathsFromChangeFiles(it.Files), false)
		}
	case "unstage_files":
		if m.gitClient != nil && len(it.Files) > 0 {
			m.clearChangeSelection()
			return m.stageFolderFilesCmd(pathsFromChangeFiles(it.Files), true)
		}
	case "discard_file":
		if m.gitClient != nil && it.Payload != "" {
			m.openConfirm(
				m.tr.ConfirmDiscardTitle,
				fmt.Sprintf(m.tr.ConfirmDiscardMsg, it.Payload),
				true,
				"discard_file",
				it.Payload,
				"",
				it.Flag,
				0,
			)
		}
	case "discard_files":
		if m.gitClient != nil && len(it.Files) > 0 {
			summary := m.discardFilesSummary(it.Files, it.Payload)
			m.openConfirm(
				m.tr.ConfirmDiscardTitle,
				fmt.Sprintf(m.tr.ConfirmDiscardMsg, summary),
				true,
				"discard_files",
				it.Payload,
				"",
				false,
				0,
			)
			m.modal.Confirm.DiscardFiles = append([]git.FileChange(nil), it.Files...)
		}
	case "close_tab":
		m.openCloseTabConfirm(it.Index)
	case "welcome_sort":
		if it.Payload == "date" || it.Payload == "name" {
			curBy, _ := m.welcomeSortState()
			if it.Payload == curBy {
				m.welcome.SortAsc = !m.welcome.SortAsc
			} else {
				m.welcome.SortBy = it.Payload
				m.welcome.SortAsc = it.Payload == "name"
			}
			m.welcome.RepoOffset = 0
			m.welcome.RepoCursor = 0
			m.welcome.SnapRepo = true
		}
	case "welcome_toggle_pin":
		if m.cfg != nil && it.Payload != "" {
			m.cfg.TogglePinnedRepo(it.Payload)
			_ = config.Save(m.cfg)
			m.welcome.RepoOffset = 0
			m.welcome.RepoCursor = 0
			m.welcome.SnapRepo = true
		}
	case "open_url":
		if it.Payload != "" {
			if err := github.OpenBrowser(it.Payload); err != nil {
				m.statusErr = err.Error()
			} else {
				m.statusMsg = fmt.Sprintf(m.tr.StatusOpenedURL, it.Payload)
			}
		}
	case "welcome_open_repo":
		if it.Payload != "" {
			m.welcome.Active = false
			return m.openRepository(it.Payload)
		}
	}
	return nil
}

func (m *App) closeRepoTab(idx int) tea.Cmd {
	if m.cfg == nil || idx < 0 || idx >= len(m.cfg.OpenRepos) {
		return nil
	}
	closedPath := filepath.Clean(m.cfg.OpenRepos[idx])
	wasActive := m.cfg.ActiveRepo == idx
	if wasActive {
		if m.aiChat.Cancel != nil {
			m.aiChat.Cancel()
			m.aiChat.Cancel = nil
		}
	} else if st := m.repoAIStates[closedPath]; st != nil && st.Cancel != nil {
		st.Cancel()
		st.Cancel = nil
	}
	delete(m.repoAIStates, closedPath)
	delete(m.repoTabStates, closedPath)

	m.cfg.OpenRepos = append(m.cfg.OpenRepos[:idx], m.cfg.OpenRepos[idx+1:]...)
	if len(m.cfg.OpenRepos) == 0 {
		m.cfg.ActiveRepo = 0
		_ = config.Save(m.cfg)
		m.gitClient = nil
		m.resetRepoState()
		if m.isStandaloneApp() {
			m.persistSessionBeforeQuit()
			return tea.Quit
		}
		m.welcome.Active = true
		return tea.Batch(m.windowTitleCmd(), m.loadNearbyReposCmd())
	}
	if idx < m.cfg.ActiveRepo {
		m.cfg.ActiveRepo--
	} else if m.cfg.ActiveRepo >= len(m.cfg.OpenRepos) {
		m.cfg.ActiveRepo = len(m.cfg.OpenRepos) - 1
	}
	_ = config.Save(m.cfg)
	if !wasActive && m.gitClient != nil {
		return nil
	}
	return m.openRepository(m.cfg.OpenRepos[m.cfg.ActiveRepo])
}

func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	default:
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		} else if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		} else if _, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command("xsel", "--clipboard", "--input")
		} else {
			return fmt.Errorf("no clipboard tool found (pbcopy/wl-copy/xclip)")
		}
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
