package ui

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

// findUnstyledCells parses ANSI SGR sequences line by line and reports any
// visible character (including spaces) rendered without an active ANSI background,
// or any non-space rune whose foreground/background contrast is unreadable.
func findUnstyledCells(rendered string) []string {
	var violations []string
	lines := strings.Split(rendered, "\n")
	for lineIdx, line := range lines {
		var st sgrColorState
		col := 0
		i := 0
		for i < len(line) {
			if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
				j := i + 2
				for j < len(line) && ((line[j] >= '0' && line[j] <= '9') || line[j] == ';') {
					j++
				}
				if j < len(line) && line[j] == 'm' {
					params := line[i+2 : j]
					st = updateSGRColorState(st, params)
					i = j + 1
					continue
				}
			}
			// Decode UTF-8 rune
			r := rune(line[i])
			size := 1
			if r >= 0x80 {
				for _, rr := range line[i:] {
					r = rr
					size = len(string(rr))
					break
				}
			}
			if !st.hasBg && r != '\r' {
				violations = append(violations, fmt.Sprintf("line %d col %d (%q): missing bg", lineIdx+1, col, r))
				if len(violations) >= 8 {
					return violations
				}
			} else if st.hasBg && st.hasFg && !isChromeOrSpaceRune(r) {
				if st.bg[0] >= 0 {
					dist := rgbDist(st.fg, st.bg)
					if dist < 55 {
						violations = append(violations, fmt.Sprintf("line %d col %d (%q): low contrast fg=%v bg=%v dist=%.1f", lineIdx+1, col, r, st.fg, st.bg, dist))
						if len(violations) >= 8 {
							return violations
						}
					}
				}
			}
			col++
			i += size
		}
	}
	return violations
}

func isChromeOrSpaceRune(r rune) bool {
	if r == ' ' || r == '\t' || r == '\r' {
		return true
	}
	return (r >= 0x2500 && r <= 0x259f) // Box Drawing + Block Elements (scrollbars, borders, dividers)
}

type rgbTuple [3]int

type sgrColorState struct {
	hasBg bool
	hasFg bool
	bg    rgbTuple
	fg    rgbTuple
}

func rgbDist(a, b rgbTuple) float64 {
	dr := float64(a[0] - b[0])
	dg := float64(a[1] - b[1])
	db := float64(a[2] - b[2])
	return math.Sqrt(dr*dr*0.299 + dg*dg*0.587 + db*db*0.114)
}

func parseRGBTuple(parts []string, idx int) (rgbTuple, int, bool) {
	if idx+3 >= len(parts) || parts[idx] != "2" {
		return rgbTuple{}, 0, false
	}
	var out rgbTuple
	for c := 0; c < 3; c++ {
		v := 0
		for _, ch := range parts[idx+1+c] {
			if ch < '0' || ch > '9' {
				return rgbTuple{}, 0, false
			}
			v = v*10 + int(ch-'0')
		}
		out[c] = v
	}
	return out, 4, true
}

func updateSGRColorState(cur sgrColorState, params string) sgrColorState {
	if params == "" {
		return sgrColorState{}
	}
	parts := strings.Split(params, ";")
	for k := 0; k < len(parts); k++ {
		p := parts[k]
		switch p {
		case "", "0":
			cur = sgrColorState{}
		case "39":
			cur.hasFg = false
		case "49":
			cur.hasBg = false
		case "38":
			if k+1 < len(parts) {
				if parts[k+1] == "2" {
					if rgb, adv, ok := parseRGBTuple(parts, k+1); ok {
						cur.hasFg = true
						cur.fg = rgb
						k += adv
					}
				} else if parts[k+1] == "5" && k+2 < len(parts) {
					cur.hasFg = false
					k += 2
				}
			}
		case "48":
			if k+1 < len(parts) {
				if parts[k+1] == "2" {
					if rgb, adv, ok := parseRGBTuple(parts, k+1); ok {
						cur.hasBg = true
						cur.bg = rgb
						k += adv
					}
				} else if parts[k+1] == "5" && k+2 < len(parts) {
					cur.hasBg = true
					cur.bg = rgbTuple{-1, -1, -1}
					k += 2
				}
			}
		case "40", "41", "42", "43", "44", "45", "46", "47",
			"100", "101", "102", "103", "104", "105", "106", "107":
			cur.hasBg = true
			cur.bg = rgbTuple{-1, -1, -1}
		}
	}
	return cur
}

func assertNoMissingBg(t *testing.T, name, rendered string) {
	t.Helper()
	if v := findUnstyledCells(rendered); len(v) > 0 {
		t.Fatalf("%s has unstyled/black-hole cells in Opaque Light Mode: %v", name, v)
	}
}

func TestAllComponentsOpaqueLightNoBlackHoles(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatal("failed to apply sparkle-light theme")
	}
	app.tags = []git.Tag{{Name: "v1.0.0", Hash: "abc1234"}}
	app.stashes = []git.Stash{{Index: 0, Message: "wip"}}
	app.submodules = []git.Submodule{{Path: "vendor/sub", Hash: "1234567", Status: " "}}
	app.remotes = []git.Remote{{Name: "origin", Branches: []string{"main"}}}
	app.commitFiles = []git.CommitFile{
		{Path: "pkg/a.go", Status: "M", Additions: 5, Deletions: 2},
		{Path: "README.md", Status: "A", Additions: 10, Deletions: 0},
	}
	app.commitTree = []string{"pkg/a.go", "README.md"}
	app.detail.setCommitFiles(app.commitFiles)
	app.detail.setFileTree(app.commitTree, "")
	app.detail.setDiffContent("pkg/a.go", "diff --git a/pkg/a.go b/pkg/a.go\n@@ -1 +1 @@\n-old\n+new\n", 50, true)

	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{
		{
			Number:    7,
			Title:     "Light theme test",
			State:     "open",
			Author:    "papership",
			HTMLURL:   "https://github.com/lawnect/sparklegit/issues/7",
			Body:      "# Header\n**bold** `code` [link](https://example.com)\n\n> quoted line\n- [ ] task\n\n![shot](https://example.com/a.png)",
			UpdatedAt: time.Now().Add(-2 * time.Hour),
		},
	}
	app.prs = []github.PullRequest{
		{
			Number:    9,
			Title:     "PR light theme test",
			State:     "open",
			Author:    "papership",
			HeadRef:   "feat/ui",
			BaseRef:   "main",
			HTMLURL:   "https://github.com/lawnect/sparklegit/pull/9",
			Body:      "## Summary\n- item 1\n```\ncode block\n```",
			UpdatedAt: time.Now().Add(-1 * time.Hour),
		},
	}
	app.ghComments[7] = []github.Comment{
		{ID: 1, Author: "alice", Body: "Comment **text** and `inline`", CreatedAt: time.Now().Add(-10 * time.Minute)},
	}

	check := func(name string) {
		t.Helper()
		assertNoMissingBg(t, name, app.View())
	}

	// 1. All Commits + Detail Tabs 0, 1, 2 (with HEAD commit selected)
	app.commits[0].Refs = []git.Ref{{Name: "main", Type: "branch", IsHead: true}, {Name: "origin/main", Type: "remote"}, {Name: "v1.0.0", Type: "tag"}}
	app.commitsView.Cursor = 0
	app.focus = FocusMain
	app.activeView = ViewCommits
	app.detail.ActiveTab = DetailTabCommit
	app.invalidateCommitVisualRows()
	app.invalidateSidebarItems()
	check("ViewCommits+DetailTabCommit")

	app.detail.ActiveTab = DetailTabChangedFiles
	check("ViewCommits+DetailTabChangedFiles")

	app.detail.ActiveTab = DetailTabFileTree
	check("ViewCommits+DetailTabFileTree")

	app.commitCheckRuns[app.commits[0].Hash] = []github.CheckRunDetail{
		{Name: "build", Status: "completed", Conclusion: "success", HTMLURL: "https://github.com/lawnect/sparklegit/actions/runs/1", StartedAt: time.Now().Add(-15 * time.Second), CompletedAt: time.Now(), OutputTitle: "Build succeeded"},
		{Name: "lint", Status: "completed", Conclusion: "skipped"},
		{Name: "test", Status: "in_progress"},
	}
	app.detail.ActiveTab = DetailTabCI
	check("ViewCommits+DetailTabCI")

	app.toastText = "#316 복사됨"
	check("FloatingToastOverlay")
	app.toastText = ""

	// 2. Sidebar modes & tabs (Files, Remotes, Tags, Stashes, Submodules)
	app.sidebar.RefsTopTab = 1
	app.sidebar.RefsBotTab = 1
	app.invalidateSidebarItems()
	check("Sidebar+Remotes+Stashes")

	app.sidebar.RefsBotTab = 2
	app.invalidateSidebarItems()
	check("Sidebar+Submodules")

	app.sidebar.RefsTopTab = 0
	app.sidebar.RefsBotTab = 0
	app.sidebar.Mode = sidebarModeFiles
	app.invalidateFileExplorer()
	app.activeView = ViewFiles
	app.detail.setFilePreview("README.md", "# Hello\nWorld\n", "...", false, 50, true)
	check("SidebarFiles+ViewFiles")
	app.sidebar.Mode = sidebarModeGit
	app.invalidateSidebarItems()

	// 3. Local Changes (Unstaged tree + Working Diff + Staged tab)
	app.activeView = ViewLocalChanges
	app.statusFiles = []git.FileChange{
		{Path: "pkg/a.go", WorkStatus: "M", Unstaged: true},
		{Path: "README.md", IndexStatus: "A", Staged: true},
	}
	app.changesView.ActiveTab = 0
	app.invalidateChangeRows()
	check("ViewLocalChanges+Unstaged")

	app.changesView.ActiveTab = 1
	app.invalidateChangeRows()
	check("ViewLocalChanges+Staged")

	// 4. Issues & Pull Requests (including busy refresh spinner state)
	app.activeView = ViewIssues
	check("ViewIssues+Markdown+Comments")

	app.ghLoading = true
	app.showGHSpinner = true
	app.ghSwitchingFilter = true
	check("ViewIssues+FilterSwitchingSpinner")
	app.ghLoading = false
	app.showGHSpinner = false
	app.ghSwitchingFilter = false

	app.busy = true
	app.busyAction = "refresh_issues"
	check("ViewIssues+BusyRefreshSpinner")
	app.busyAction = "fetch"
	check("ViewIssues+BusyFetchSpinner")
	app.busyAction = ""
	check("ViewIssues+BusyCenterSpinner")
	app.busy = false

	app.activeView = ViewPullRequests
	check("ViewPullRequests+Markdown")

	// 5. Welcome Screen (normal + BrowseMode)
	app.welcome.Active = true
	app.welcome.BrowseMode = false
	check("WelcomeScreen")
	app.enterFolderBrowser(t.TempDir())
	check("WelcomeScreen+BrowseMode")
	app.welcome.BrowseMode = false
	app.welcome.Active = false
	app.activeView = ViewCommits

	// 6. All Modals
	app.openSettingsModal()
	check("ModalSettings")

	app.openThemePickerModal()
	check("ModalThemePicker")

	app.openLangPickerModal()
	check("ModalLangPicker")

	app.openAgentPickerModal()
	check("ModalAgentPicker")

	app.openModelPickerModal()
	check("ModalModelPicker")

	app.openQuickLaunchModal()
	app.loadQLBrowseDir(t.TempDir())
	check("ModalQuickLaunch")

	app.openCreateTagModal("")
	check("ModalCreateTag")

	app.runToolbarAction("branch")
	check("ModalCreateBranch")

	app.openCreateIssueModal()
	check("ModalCreateIssue")

	app.openCreatePRModal()
	check("ModalCreatePR")

	app.activeView = ViewIssues
	app.openCommentModal()
	check("ViewIssues(InlineCommentComposer)")
	app.closeInlineGHComment(true)
	app.modal.Kind = ModalComment
	app.modal.CommentTargetNumber = 1
	check("ModalComment")
	app.openEditGHItemModal()
	check("ModalEditGHItem")
	app.activeView = ViewCommits

	app.openPushModal()
	check("ModalPush")

	app.runToolbarAction("stash")
	check("ModalStash")

	app.openGitHubAuthModal()
	check("ModalGitHubAuth(tab0)")
	app.switchGitHubAuthTab(1)
	app.modal.AuthPolling = true
	app.modal.DeviceCode = &github.DeviceCodeResponse{UserCode: "ABCD-1234", VerificationURI: "https://github.com/login/device"}
	check("ModalGitHubAuth(tab1+device)")
	app.modal.AuthPolling = false
	app.modal.DeviceCode = nil

	app.closeModal()
	app.statusErr = "Sample error status bar"
	app.aiGenerating = true
	app.activeView = ViewLocalChanges
	check("ViewLocalChanges+Error+AIGen")
	app.statusErr = ""
	app.aiGenerating = false
	app.activeView = ViewCommits

	app.openContextMenu(20, 8, []contextMenuItem{{Label: "Copy SHA", Action: "copy_sha"}})
	check("ContextMenuOverlay")
	app.closeContextMenu()

	app.hoverTooltip = tooltipState{Active: true, X: 25, Y: 10, Text: "Full commit title tooltip"}
	check("HoverTooltipOverlay")
	app.hoverTooltip = tooltipState{}

	app.modal.Kind = ModalHelp
	check("ModalHelp")

	app.openLicensesModal()
	check("ModalLicenses")

	app.tags = []git.Tag{
		{Name: "v1.0.0", Hash: app.commits[0].Hash},
		{Name: "v2.0.0", Hash: "deadbeef"},
	}
	app.commitChecks[app.commits[0].Hash] = &github.CheckSummary{State: "success", Total: 2, Success: 2}
	app.commitChecks["deadbeef"] = &github.CheckSummary{State: "failure", Total: 1, Failure: 1}
	app.sidebar.RefsBotTab = 0
	app.invalidateSidebarItems()
	check("SidebarTagsWithCI")

	app.openSideBySideDiffModal("a.go", "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+new\n")
	check("ModalSideBySideDiff")
	app.openSideBySideDiffModalWithContext("a.go", "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+new\n", "commit", "abc", false, []string{"a.go", "b.go", "c.go"}, 1)
	check("ModalSideBySideDiff(commit_nav)")
	app.openSideBySideDiffModalWithContext("a.go", "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+new\n", "working", "", false, []string{"a.go", "b.go"}, 0)
	check("ModalSideBySideDiff(working_unstaged)")
	app.openSideBySideDiffModalWithContext("[Staged] a.go", "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+new\n", "working", "", true, []string{"a.go", "b.go"}, 0)
	check("ModalSideBySideDiff(working_staged)")

	app.openFilePreviewModal("internal/ui/app.go", "fb391022", "package ui\n\nfunc main() {}\n", "", "", false)
	check("ModalFilePreview(text)")
	app.openFilePreviewModal("assets/logo.bin", "fb391022", "", "", "Binary file cannot be previewed.", false)
	check("ModalFilePreview(binary)")

	app.openQuickPreviewCommit(app.commits[0].Hash)
	check("ModalQuickPreview(commit)")
	app.issues = []github.Issue{{Number: 42, Title: "Preview Issue", State: "open", Author: "papership", Body: "# Heading\n\n`code`", Labels: []string{"bug"}}}
	app.ghComments[42] = []github.Comment{{ID: 1, Author: "alice", Body: "Looks good", CreatedAt: time.Now()}}
	app.openQuickPreviewIssue(app.issues[0])
	check("ModalQuickPreview(issue)")

	app.openConfirm("Confirm", "Proceed with action?", false, "noop", "", "", false, 0)
	app.modal.Confirm.Cursor = 0
	check("ModalConfirm(cursor0)")
	app.modal.Confirm.Cursor = 1
	check("ModalConfirm(cursor1)")
	app.openConfirm("Danger", "Delete branch?", true, "noop", "", "", false, 0)
	check("ModalConfirm(danger)")
	app.closeModal()

	app.cfg.AIAgent = "claude"
	app.openGitErrorModal("Push failed", "To github.com:org/repo.git\n ! [rejected]        main -> main (non-fast-forward)\nerror: failed to push some refs\nhint: Updates were rejected because the tip of your current branch is behind\nfatal: cannot lock ref")
	app.modal.ErrorFocusBtn = 0
	check("ModalGitError(focus0)")
	app.modal.ErrorFocusBtn = 1
	check("ModalGitError(focus1)")
	app.cfg.AIAgent = ai.AgentOff
	app.openGitErrorModal("Pull failed", "fatal: couldn't find remote ref main")
	check("ModalGitError(ai_off)")
	app.cfg.AIAgent = "claude"
	app.closeModal()

	app.cfg.AIAgent = "claude"
	app.openConflictModal([]git.ConflictFile{
		{
			Path: "internal/ui/app.go",
			Content: strings.Join([]string{
				"package ui",
				"<<<<<<< HEAD",
				"const mode = \"ours\"",
				"||||||| base",
				"const mode = \"base\"",
				"=======",
				"const mode = \"theirs\"",
				">>>>>>> origin/main",
				"func ok() {}",
			}, "\n"),
		},
		{
			Path:   "assets/icon.bin",
			Binary: true,
		},
	})
	check("ModalMergeConflict(files+ai)")
	app.modal.ConflictCursor = 1
	check("ModalMergeConflict(binary)")
	app.cfg.AIAgent = ai.AgentOff
	app.modal.ConflictCursor = 0
	check("ModalMergeConflict(ai_off)")
	app.openConflictModal(nil)
	check("ModalMergeConflict(resolved)")
	app.cfg.AIAgent = "claude"
	app.closeModal()

	// Right-anchored floating AI Overlay Drawer in Vertical and Horizontal split (empty + chat)
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.cfg.AIAgent = "claude"
	app.cfg.AIModel = "haiku"
	app.openAIHelperPanel()
	check("AIDrawerOverlay(vertical_empty)")
	app.aiChat.Entries = append(app.aiChat.Entries,
		aiChatEntry{Role: "user", Content: "status?"},
		aiChatEntry{
			Role:        "assistant",
			Content:     "⚙ Bash: git status\n⚙ Read: internal/ui/app.go\n\nSee commit fb391022 and #42, run `git status`.",
			ElapsedMs:   2400,
			CompletedAt: time.Now(),
			SuggestedCmds: []string{
				"git status",
				"git fetch --all",
				"git reset --hard HEAD~1",
			},
			CmdStates: map[string]string{
				"0": "done",
				"2": "rejected",
			},
		},
	)
	app.aiChat.SuggestedCmds = []string{"git status", "git fetch --all", "git reset --hard HEAD~1"}
	app.aiChat.ContentDirty = true
	check("AIDrawerOverlay(vertical_chat)")
	app.aiChat.Loading = true
	app.aiChat.StreamTool = "Read"
	app.aiChat.StreamText = "Streaming **markdown** reply"
	app.aiChat.ContentDirty = true
	check("AIDrawerOverlay(vertical_loading_streaming)")
	app.aiChat.Loading = false
	app.aiChat.StreamTool = ""
	app.aiChat.StreamText = ""
	app.layoutMode = "horizontal"
	check("AIDrawerOverlay(horizontal_chat)")
	app.activeView = ViewLocalChanges
	check("AIDrawerOverlay(local_changes)")
	app.layoutMode = "vertical"
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	app.detail.setFilePreview("README.md", "# Demo\nLine 2\n", "", false, 40, true)
	check("AIDrawerOverlay(files_side_by_side)")
	app.closeAIHelperPanel()
	app.sidebar.Mode = sidebarModeGit
	app.activeView = ViewCommits
	app.cfg.AIAgent = ""
	app.cfg.AIModel = ""

	// Sidebar Files search bar + grep results + empty no-remote GH views
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	app.filesView.SearchInput.SetValue("main")
	app.filesView.SearchMode = fileSearchGrep
	app.filesView.SearchResults = []fileSearchResult{{RelPath: "cmd/main.go", Line: 42, Snippet: "func main() {"}}
	check("SidebarFilesSearch(grep)")
	app.filesView.SearchToolMissing = true
	check("SidebarFilesSearch(missing_tool)")
	app.filesView.SearchToolMissing = false
	app.clearFilesSearch()
	app.sidebar.Mode = sidebarModeGit
	app.activeView = ViewIssues
	app.repoInfo = &git.RepoInfo{Name: "local-only"}
	check("ViewIssues(no_remote)")
	app.activeView = ViewPullRequests
	check("ViewPullRequests(no_remote)")
	app.detailHidden = true
	app.activeView = ViewCommits
	check("ViewCommits(detail_hidden)")
	app.activeView = ViewIssues
	check("ViewIssues(detail_hidden)")
	app.activeView = ViewPullRequests
	check("ViewPullRequests(detail_hidden)")
	app.detailHidden = false
	app.activeView = ViewCommits

	// Star Banner overlay
	app.sessionClicks = 10
	check("StarBannerOverlay")
	app.sessionClicks = 0
}

func TestTransparentModeConsistency(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	for _, themeName := range []string{"sparkle-light", "sparkle-dark"} {
		app := makeTestApp()
		app.SetTransparent(true)
		if !app.SetTheme(themeName) {
			t.Fatalf("failed to apply %s", themeName)
		}
		app.tags = []git.Tag{
			{Name: "v1.0.0", Hash: "abc1234"},
			{Name: "v2.0.0", Hash: "def5678"},
		}
		app.sidebar.RefsBotTab = 0
		app.sidebar.ActivePane = 0 // keep tag rows unselected
		app.invalidateSidebarItems()

		sbBgPrefix := bgANSIPrefix(ColorSidebarBg)
		if sbBgPrefix == "" {
			t.Fatalf("%s: expected non-empty ColorSidebarBg ANSI prefix", themeName)
		}

		sbOut := app.renderSidebar(32, 30)
		// Check unselected sbTag row and Tag Filter box rows do NOT emit solid ColorSidebarBg
		tagBox := strings.Join(app.renderSidebarTagFilterBox(32), "\n")
		if strings.Contains(tagBox, sbBgPrefix) {
			t.Fatalf("%s: renderSidebarTagFilterBox must not emit solid ColorSidebarBg in TransparentMode", themeName)
		}
		for _, ln := range strings.Split(sbOut, "\n") {
			if strings.Contains(ln, "v1.0.0") && strings.Contains(ln, sbBgPrefix) {
				t.Fatalf("%s: unselected sbTag row emitted solid ColorSidebarBg in TransparentMode: %q", themeName, ln)
			}
		}
	}
}

func TestLightThemeAutoDisablesTransparent(t *testing.T) {
	if !IsLightTheme("sparkle-light") {
		t.Fatalf("expected IsLightTheme('sparkle-light') == true")
	}
	if IsLightTheme("sparkle-dark") {
		t.Fatalf("expected IsLightTheme('sparkle-dark') == false")
	}

	app := makeTestApp()
	app.SetTheme("sparkle-dark")
	app.SetTransparent(true)
	app.cfg.TransparentBg = true

	app.openThemePickerModal()
	lightIdx := -1
	for i, th := range app.themes {
		if th.Name == "sparkle-light" {
			lightIdx = i
			break
		}
	}
	if lightIdx < 0 {
		t.Fatal("sparkle-light missing from themes")
	}
	app.modal.ThemeCursor = lightIdx
	app.applyThemePicker()

	if TransparentMode || app.transparent || app.cfg.TransparentBg {
		t.Fatalf("expected selecting sparkle-light to auto-disable TransparentMode (global=%v app=%v cfg=%v)",
			TransparentMode, app.transparent, app.cfg.TransparentBg)
	}
}

func TestNarrowSidebarIconOnlyAndTooltips(t *testing.T) {
	app := makeTestApp()
	app.tags = []git.Tag{{Name: "v1.0.0", Hash: "abc"}}
	app.sidebarVisible = true
	app.sidebar.Mode = sidebarModeGit

	for _, w := range []int{16, 18, 20} {
		app.sidebarWidth = w
		app.width = 100
		app.height = 32
		_ = app.View()

		syncRow := app.renderSidebarSyncBar(w)
		if strings.Contains(syncRow, "Fe") || strings.Contains(syncRow, "Pu") || strings.Contains(syncRow, "…") {
			t.Fatalf("width=%d: sync bar should be icon-only, not truncated: %q", w, syncRow)
		}
		if !strings.Contains(syncRow, "↓") || !strings.Contains(syncRow, "↙") || !strings.Contains(syncRow, "↗") {
			t.Fatalf("width=%d: expected sync icons ↓/↙/↗ in %q", w, syncRow)
		}

		// Verify single-line tab bars and valid tooltips via tooltipForPos
		if len(app.sidebar.SyncHits) != 3 {
			t.Fatalf("width=%d: expected 3 sync hits, got %d", w, len(app.sidebar.SyncHits))
		}
		for _, h := range app.sidebar.SyncHits {
			tip := app.tooltipForPos(1+h.X1, 6+1)
			if !tip.Active || tip.Text == "" {
				t.Fatalf("width=%d: expected tooltip for sync hit %q", w, h.ID)
			}
		}
		for _, h := range app.sidebar.TopTabHits {
			tip := app.tooltipForPos(1+h.X1, 6+app.sidebar.TopTabY)
			if !tip.Active || tip.Text == "" {
				t.Fatalf("width=%d: expected tooltip for top tab hit %q", w, h.ID)
			}
		}
		for _, h := range app.sidebar.BotTabHits {
			tip := app.tooltipForPos(1+h.X1, 6+app.sidebar.BotTabY)
			if !tip.Active || tip.Text == "" {
				t.Fatalf("width=%d: expected tooltip for bot tab hit %q", w, h.ID)
			}
		}
	}

	// Wide sidebar shows full labels
	app.sidebarWidth = 34
	wideSync := app.renderSidebarSyncBar(34)
	if !strings.Contains(wideSync, app.tr.BtnFetch) || !strings.Contains(wideSync, app.tr.BtnPull) || !strings.Contains(wideSync, app.tr.BtnPush) {
		t.Fatalf("width=34: expected full Fetch/Pull/Push labels, got %q", wideSync)
	}
}

func TestCommitHoverDwellTooltip(t *testing.T) {
	app := makeTestApp()
	fullSubj := "Very long commit subject that gets truncated in narrow commit pane and should appear on 3s hover dwell"
	app.commits[0].Subject = fullSubj
	app.invalidateCommitVisualRows()
	_ = app.View()

	sidebarW, _, _, _, _ := app.layout()
	// Hover middle of commit row 0 (after graph column, before author/CI/tags)
	hx := 1 + sidebarW + 1 + 10
	hy := 6

	_, cmd := app.Update(tea.MouseMsg{X: hx, Y: hy, Action: tea.MouseActionMotion})
	if cmd == nil {
		t.Fatal("expected 3s dwell timer tea.Cmd when hovering commit row")
	}
	if app.hoverDwellRow != 0 || app.hoverDwellReady || app.hoverTooltip.Active {
		t.Fatalf("expected dwell pending on row 0 without immediate tooltip, got row=%d ready=%v tip=%v",
			app.hoverDwellRow, app.hoverDwellReady, app.hoverTooltip.Active)
	}

	// Stale seq should be ignored
	app.Update(hoverDwellMsg{seq: app.hoverSeq - 1})
	if app.hoverDwellReady || app.hoverTooltip.Active {
		t.Fatal("stale hoverDwellMsg should be ignored")
	}

	// Matching seq activates full commit title tooltip
	app.Update(hoverDwellMsg{seq: app.hoverSeq})
	if !app.hoverDwellReady || !app.hoverTooltip.Active || app.hoverTooltip.Text != fullSubj {
		t.Fatalf("expected full subject dwell tooltip, got ready=%v active=%v text=%q",
			app.hoverDwellReady, app.hoverTooltip.Active, app.hoverTooltip.Text)
	}

	// Moving mouse away cancels dwell and hides tooltip
	app.Update(tea.MouseMsg{X: 1, Y: 1, Action: tea.MouseActionMotion})
	if app.hoverDwellRow != -1 || app.hoverDwellReady || app.hoverTooltip.Active {
		t.Fatal("expected moving off commit row to cancel dwell tooltip")
	}

	// Unused import guard
	_ = ai.AgentAuto
}

func TestRepoVisibilityIconsTooltipsAndSidebarNavBadges(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.width = 128

	cases := []struct {
		vis  repoVisibility
		icon string
		tip  string
	}{
		{visLocal, "\ue5ff", "로컬 저장소"},
		{visPrivate, "\uf023", "비공개 저장소"},
		{visPublic, "\uf0ac", "공개 저장소"},
		{visRemote, "⇄", "원격 저장소"},
	}

	for _, tc := range cases {
		app.repoVis = tc.vis
		if tc.vis == visPublic || tc.vis == visPrivate {
			app.repoInfo.GitHubOwner = "lawnect"
			app.repoInfo.GitHubRepo = "sparklegit"
		} else {
			app.repoInfo.GitHubOwner = ""
			app.repoInfo.GitHubRepo = ""
		}
		rendered := app.View()
		assertNoMissingBg(t, fmt.Sprintf("RepoVisibility(%d)", tc.vis), rendered)
		plain := ansi.Strip(rendered)
		if !strings.Contains(plain, tc.icon) {
			t.Fatalf("vis=%d: expected visibility icon %q in toolbar:\n%s", tc.vis, tc.icon, plain)
		}
		var visHit hitRegion
		for _, h := range app.toolbar.ToolbarHits {
			if h.ID == "repo:visibility" {
				visHit = h
				break
			}
		}
		if visHit.ID == "" {
			t.Fatalf("vis=%d: expected repo:visibility hit region", tc.vis)
		}
		tip := app.tooltipForPos(1+visHit.X1, 1)
		if !tip.Active || tip.Text != tc.tip {
			t.Fatalf("vis=%d: expected tooltip %q, got %+v", tc.vis, tc.tip, tip)
		}
	}

	// Verify stale repoVisibilityLoadedMsg is ignored for wrong gen, while caching still works for same path
	app.repoLoadGen = 5
	app.repoVis = visRemote
	app.Update(repoVisibilityLoadedMsg{repoPath: app.activeRepoPath(), gen: 4, vis: visPrivate})
	if app.repoVis != visRemote {
		t.Fatalf("expected stale gen repoVisibilityLoadedMsg to not mutate active repoVis")
	}
	app.Update(repoVisibilityLoadedMsg{repoPath: app.activeRepoPath(), gen: 5, vis: visPrivate})
	if app.repoVis != visPrivate || app.repoVisCache[filepath.Clean(app.activeRepoPath())] != visPrivate {
		t.Fatalf("expected matching repoVisibilityLoadedMsg to update repoVis & cache")
	}

	// Verify Sidebar Nav pill badges and formatBadgeCount
	if formatBadgeCount(0) != "0" || formatBadgeCount(999) != "999" || formatBadgeCount(1200) != "999+" {
		t.Fatalf("unexpected formatBadgeCount output")
	}
	app.statusFiles = make([]git.FileChange, 1200)
	app.invalidateSidebarItems()
	sbPlain := ansi.Strip(app.View())
	if !strings.Contains(sbPlain, "999+") {
		t.Fatalf("expected '999+' right-aligned pill badge in sidebar:\n%s", sbPlain)
	}
}

func TestConfirmModalButtonOrderAndKeys(t *testing.T) {
	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")

	// Danger confirm defaults safely to Cancel (right button, Cursor=1)
	app.openConfirm("삭제", "삭제할까요?", true, "close_tab", "demo-repo", "", false, 0)
	if app.modal.Confirm.Cursor != 1 {
		t.Fatalf("expected danger confirm default Cursor=1 (Cancel), got %d", app.modal.Confirm.Cursor)
	}
	_ = app.View()
	var confirmHit, cancelHit modalHit
	for _, h := range app.modal.RelHits {
		if h.ID == "confirm:confirm" {
			confirmHit = h
		} else if h.ID == "confirm:cancel" {
			cancelHit = h
		}
	}
	if confirmHit.ID == "" || cancelHit.ID == "" {
		t.Fatalf("expected both confirm:confirm and confirm:cancel hit regions, got %+v", app.modal.RelHits)
	}
	if confirmHit.X1 >= cancelHit.X1 {
		t.Fatalf("expected Confirm button to the left of Cancel button, got confirm=%+v cancel=%+v", confirmHit, cancelHit)
	}

	// Pressing Enter on default Cancel (Cursor=1) closes modal without executing
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected Enter on Cancel to close modal, got %v", app.modal.Kind)
	}
	if len(app.cfg.OpenRepos) != 1 {
		t.Fatalf("expected OpenRepos untouched on Cancel, got %v", app.cfg.OpenRepos)
	}

	// Left arrow moves to Confirm (Cursor=0), Right arrow moves back to Cancel (Cursor=1)
	app.openConfirm("삭제", "삭제할까요?", true, "close_tab", "demo-repo", "", false, 0)
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if app.modal.Confirm.Cursor != 0 {
		t.Fatalf("expected Left arrow to select Confirm (Cursor=0), got %d", app.modal.Confirm.Cursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.modal.Confirm.Cursor != 1 {
		t.Fatalf("expected Right arrow to select Cancel (Cursor=1), got %d", app.modal.Confirm.Cursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected Enter on Confirm to close modal, got %v", app.modal.Kind)
	}
	if len(app.cfg.OpenRepos) != 0 {
		t.Fatalf("expected Enter on Confirm (Cursor=0) to execute close_tab, got %v", app.cfg.OpenRepos)
	}
}

func TestSBSDiffNavigationAndStageAndBrandMenu(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.width = 128

	// 1. Korean Fetch/Pull/Push labels
	if app.tr.BtnFetch != "페치" || app.tr.BtnPull != "풀" || app.tr.BtnPush != "푸시" {
		t.Fatalf("expected Korean Fetch/Pull/Push = 페치/풀/푸시, got %q/%q/%q", app.tr.BtnFetch, app.tr.BtnPull, app.tr.BtnPush)
	}
	if !strings.Contains(ansi.Strip(app.View()), "페치") {
		t.Fatalf("expected sidebar sync bar to display 페치 in Korean")
	}

	// 2. SparkleGit brand badge in bottom-left status bar: rendering, hover tooltip, left-click, right-click, and solid bg
	brandView := app.View()
	assertNoMissingBg(t, "StatusBrandBadge", brandView)
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "open_sparklegit_gh" {
			t.Fatalf("did not expect open_sparklegit_gh hit region in top toolbar")
		}
	}
	if app.toolbar.StatusBrandX1 != 1 || app.toolbar.StatusBrandX2 <= app.toolbar.StatusBrandX1 {
		t.Fatalf("expected valid StatusBrandX1/X2 on status bar, got %d..%d", app.toolbar.StatusBrandX1, app.toolbar.StatusBrandX2)
	}
	statusY := app.height - 1
	tip := app.tooltipForPos(app.toolbar.StatusBrandX1, statusY)
	if !tip.Active || tip.Text != "SparkleGit · Lawnect Inc." || tip.Y != statusY-1 {
		t.Fatalf("unexpected status brand hover tooltip: %+v (want Y=%d)", tip, statusY-1)
	}
	app.Update(tea.MouseMsg{X: app.toolbar.StatusBrandX1, Y: statusY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected 2-item context menu on status brand left-click, got open=%v items=%+v", app.contextMenu.Open, app.contextMenu.Items)
	}
	if app.contextMenu.Y != max(2, app.height-5) || app.contextMenu.X != max(1, app.toolbar.StatusBrandX1) {
		t.Fatalf("expected brand menu positioned above status bar at (%d,%d), got (%d,%d)", max(1, app.toolbar.StatusBrandX1), max(2, app.height-5), app.contextMenu.X, app.contextMenu.Y)
	}
	if app.contextMenu.Items[0].Payload != AppRepoURL || app.contextMenu.Items[1].Payload != AppCompanyURL {
		t.Fatalf("unexpected brand context menu items: %+v", app.contextMenu.Items)
	}
	assertNoMissingBg(t, "StatusBrandMenuOpen", app.View())
	app.closeContextMenu()
	app.Update(tea.MouseMsg{X: app.toolbar.StatusBrandX1, Y: statusY, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected 2-item context menu on status brand right-click, got open=%v items=%+v", app.contextMenu.Open, app.contextMenu.Items)
	}
	if app.contextMenu.Y != max(2, app.height-5) {
		t.Fatalf("expected right-click brand menu above status bar at Y=%d, got %d", max(2, app.height-5), app.contextMenu.Y)
	}
	app.closeContextMenu()

	// 3. SBS Diff commit file navigation (Prev/Next + cursor sync)
	app.gitClient = nil
	app.commitFiles = []git.CommitFile{
		{Path: "a.go", Status: "M"},
		{Path: "b.go", Status: "M"},
		{Path: "c.go", Status: "M"},
	}
	app.detail.setCommitFiles(app.commitFiles)
	app.openSideBySideDiffModalWithContext("a.go", "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+new\n", "commit", "abc123", false, []string{"a.go", "b.go", "c.go"}, 0)
	sbsView := ansi.Strip(app.View())
	if !strings.Contains(sbsView, "이전 파일") || !strings.Contains(sbsView, "다음 파일") || !strings.Contains(sbsView, "1 / 3") {
		t.Fatalf("expected prev/next file buttons and '1 / 3' in SBS modal:\n%s", sbsView)
	}
	if strings.Contains(sbsView, "스테이지") {
		t.Fatalf("did not expect Stage button in historical commit SBS diff")
	}

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	if app.modal.SBSDiff.FileIdx != 1 || app.modal.SBSDiff.Title != "b.go" {
		t.Fatalf("expected ']' to advance to b.go (idx=1), got idx=%d title=%q", app.modal.SBSDiff.FileIdx, app.modal.SBSDiff.Title)
	}
	if app.detail.ChangedCursor != 1 {
		t.Fatalf("expected detail.ChangedCursor synced to 1, got %d", app.detail.ChangedCursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyShiftDown})
	if app.modal.SBSDiff.FileIdx != 2 || app.modal.SBSDiff.Title != "c.go" {
		t.Fatalf("expected shift+down to advance to c.go (idx=2), got idx=%d title=%q", app.modal.SBSDiff.FileIdx, app.modal.SBSDiff.Title)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if app.modal.SBSDiff.FileIdx != 1 || app.modal.SBSDiff.Title != "b.go" {
		t.Fatalf("expected left arrow to move back to b.go (idx=1), got idx=%d title=%q", app.modal.SBSDiff.FileIdx, app.modal.SBSDiff.Title)
	}

	// 4. SBS Diff working-tree Stage / Unstage button & advance
	app.openSideBySideDiffModalWithContext("x.go", "diff --git a/x.go b/x.go\n@@ -1 +1 @@\n-old\n+new\n", "working", "", false, []string{"x.go", "y.go"}, 0)
	workView := ansi.Strip(app.View())
	if !strings.Contains(workView, "+ 스테이지") {
		t.Fatalf("expected '+ 스테이지' button in unstaged working SBS diff:\n%s", workView)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if app.modal.Kind != ModalSideBySideDiff || len(app.modal.SBSDiff.Files) != 1 || app.modal.SBSDiff.Title != "y.go" {
		t.Fatalf("expected staging x.go to advance to remaining y.go, got kind=%v files=%v title=%q", app.modal.Kind, app.modal.SBSDiff.Files, app.modal.SBSDiff.Title)
	}
	app.Update(tea.KeyMsg{Type: tea.KeySpace})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected staging last file y.go to close SBS modal, got %v", app.modal.Kind)
	}

	// 5. Docked AI Helper 3-row Send button hits + non-blocking click + close button
	app.gitClient = git.NewClient("/tmp/demo-repo", "")
	app.openAIHelperPanel()
	_ = app.View()
	sendHits := 0
	var closeHit modalHit
	for _, h := range app.aiChat.PaneRelHits {
		if h.ID == "ai_helper:send" {
			sendHits++
		} else if h.ID == "ai_helper:close" {
			closeHit = h
		}
	}
	if sendHits != 3 {
		t.Fatalf("expected 3-row ai_helper:send hit regions, got %d", sendHits)
	}
	if closeHit.ID == "" {
		t.Fatalf("expected ai_helper:close hit region in docked panel")
	}
	// Clicking another pane shifts focus without closing AI panel
	app.Update(tea.MouseMsg{X: 2, Y: 7, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.aiPanelOpen || app.focus != FocusSidebar {
		t.Fatalf("expected clicking sidebar to keep AI panel open, got open=%v focus=%v", app.aiPanelOpen, app.focus)
	}
	// Clicking [×] in AI panel header closes panel
	app.Update(tea.MouseMsg{X: app.aiChat.ScreenX + closeHit.X1, Y: app.aiChat.ScreenY + closeHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.aiPanelOpen {
		t.Fatalf("expected clicking [×] to close AI panel")
	}

	// 6. SBS Diff Word Wrap toggle ('w' key)
	app.openSideBySideDiffModal("a.go", "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+new\n")
	prevWrap := app.wordWrap
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	if app.wordWrap == prevWrap {
		t.Fatalf("expected 'w' in ModalSideBySideDiff to toggle wordWrap")
	}
	app.closeModal()
}

func TestTagCIBadgeIssuesLabelFilterAndStarBanner(t *testing.T) {
	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.width = 128

	// 1. Sidebar Tag CI badge & hover tooltip
	app.tags = []git.Tag{{Name: "v1.2.3", Hash: "tagsha123"}}
	app.commitChecks["tagsha123"] = &github.CheckSummary{State: "success", Total: 3, Success: 3}
	app.sidebar.RefsBotTab = 0
	app.invalidateSidebarItems()
	_ = app.View()
	if len(app.sidebar.TagCIHits) != 1 {
		t.Fatalf("expected 1 TagCIHits entry on sidebar tag, got %d", len(app.sidebar.TagCIHits))
	}
	th := app.sidebar.TagCIHits[0]
	app.Update(tea.MouseMsg{X: 1 + th.X1, Y: 6 + th.Y, Action: tea.MouseActionMotion})
	if !app.hoverTooltip.Active || !strings.Contains(app.hoverTooltip.Text, "CI 통과 (3/3)") {
		t.Fatalf("expected CI tooltip when hovering sidebar tag CI badge, got %+v", app.hoverTooltip)
	}

	// 1b. Sidebar Nav omits 0 badge when count is 0
	app.statusFiles = nil
	app.issues = nil
	app.prs = nil
	app.invalidateSidebarItems()
	sbZeroOut := ansi.Strip(app.renderSidebar(32, 30))
	if strings.Contains(sbZeroOut, "로컬 변경사항") && strings.Contains(sbZeroOut, " 0 ") {
		t.Fatalf("expected Sidebar Nav to omit 0 count badge:\n%s", sbZeroOut)
	}

	// 2. Issues/PRs Label pills, header dropdown, and click-to-filter
	app.ghClient = github.NewClient("")
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.issues = []github.Issue{
		{Number: 1, Title: "First bug", State: "open", Author: "a", Labels: []string{"bug", "ui"}},
		{Number: 2, Title: "Enhancement", State: "open", Author: "b", Labels: []string{"enhancement"}},
	}
	app.activeView = ViewIssues
	issView := ansi.Strip(app.View())
	if !strings.Contains(issView, "라벨 ▾") {
		t.Fatalf("expected '라벨 ▾' label dropdown in Issues header:\n%s", issView)
	}
	if len(app.detail.GHLabelHits) != 2 {
		t.Fatalf("expected 2 clickable detail label pills for issue #1, got %d", len(app.detail.GHLabelHits))
	}
	// Clicking detail label pill "bug" filters list to issue #1
	app.toggleGHLabelFilter(false, "bug")
	if len(app.filteredIssues()) != 1 || app.filteredIssues()[0].Number != 1 {
		t.Fatalf("expected filteredIssues() to only contain #1 for 'bug', got %+v", app.filteredIssues())
	}
	// Clicking again toggles filter off
	app.toggleGHLabelFilter(false, "bug")
	if len(app.filteredIssues()) != 2 {
		t.Fatalf("expected second toggle to clear filter, got %d issues", len(app.filteredIssues()))
	}
	// Clicking compact list badge with 1 label (#2 "enhancement") filters directly
	if len(app.issuesView.LabelBadgeHits) != 2 {
		t.Fatalf("expected 2 compact label badge hits in issues list, got %d", len(app.issuesView.LabelBadgeHits))
	}
	app.activeView = ViewCommits

	// 3. Star Banner after 10 clicks + permanent dismiss
	app.cfg.StarPromptDismissed = false
	app.sessionClicks = 0
	for i := 0; i < 10; i++ {
		app.Update(tea.MouseMsg{X: 50, Y: 12, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}
	if !app.isStarBannerVisible() {
		t.Fatalf("expected Star banner visible after 10 clicks, sessionClicks=%d", app.sessionClicks)
	}
	bannerOut := ansi.Strip(app.View())
	if !strings.Contains(bannerOut, "SparkleGit이 마음에 드시나요?") {
		t.Fatalf("expected Star banner text in View():\n%s", bannerOut)
	}
	var dismissHit modalHit
	for _, h := range app.starBanner.Hits {
		if h.ID == "star:dismiss" {
			dismissHit = h
			break
		}
	}
	if dismissHit.ID == "" {
		t.Fatalf("expected star:dismiss hit region")
	}
	app.Update(tea.MouseMsg{X: dismissHit.X1, Y: dismissHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.cfg.StarPromptDismissed || app.isStarBannerVisible() {
		t.Fatalf("expected clicking dismiss to hide Star banner permanently")
	}
}

func TestCommitMarqueeAndRewindCJK(t *testing.T) {
	subj := "feat(ui): 한글과 English가 섞인 아주 긴 커밋 제목 마키 스크롤 테스트"
	width := 24
	for off := 0; off <= 80; off++ {
		sliced := sliceMarqueeCells(subj, off, width)
		if gotW := ansi.StringWidth(sliced); gotW != width {
			t.Fatalf("offset=%d: sliceMarqueeCells width=%d, want %d (%q)", off, gotW, width, sliced)
		}
	}

	app := makeTestApp()
	app.activeView = ViewCommits
	app.commits[0].Subject = subj
	app.lastSelectedSubjW = 24
	app.marqueeLastHash = app.commits[0].Hash
	app.marqueeGen = 1
	app.marqueeActive = true

	// Step marquee forward
	app.Update(marqueeTickMsg{gen: 1})
	if app.marqueeOffset != 1 {
		t.Fatalf("expected marqueeOffset=1 after tick, got %d", app.marqueeOffset)
	}
	app.marqueeOffset = 5

	// Select another commit -> immediately snaps marqueeOffset back to 0 (no rewind animation)
	app.selectCommitCmd(1)
	if app.marqueeOffset != 0 {
		t.Fatalf("expected marqueeOffset reset to 0 on commit change, got %d", app.marqueeOffset)
	}
}

func TestIssueDetailCommitJumpURLButtonsImageDblClickAndViewRestore(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.width = 140
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	imgURL := "https://example.com/preview.png"
	app.detailImageCache[imageCacheKey{url: imgURL, maxCols: 60, maxRows: 12}] = "▀"
	app.issues = []github.Issue{
		{
			Number:    265,
			Title:     "DuplicateTitleCheck",
			State:     "open",
			Author:    "papership",
			HTMLURL:   "https://github.com/lawnect/sparklegit/issues/265",
			Body:      "See `336b6a9f` and ![shot](" + imgURL + ")",
			UpdatedAt: time.Now(),
		},
	}
	app.ghComments[265] = []github.Comment{
		{ID: 1, Author: "alice", Body: "First comment", CreatedAt: time.Now()},
		{ID: 2, Author: "bob", Body: "Second comment", CreatedAt: time.Now()},
	}
	app.activeView = ViewIssues
	rendered := app.View()
	assertNoMissingBg(t, "IssueDetailEnhancedOpaqueLight", rendered)
	stripped := ansi.Strip(rendered)

	// 1. No duplicate title line below header; [ ↗ │ ⧉ ] buttons present on URL row
	_, mainW, _, _, _ := app.layout()
	_, rightW := app.ghSplitWidths(mainW)
	detailStripped := ansi.Strip(app.renderIssueDetailPane(rightW, 24, rightW-2, true))
	if strings.Count(detailStripped, "DuplicateTitleCheck") != 1 {
		t.Fatalf("expected title once in detail header (no duplicate in body), count=%d:\n%s", strings.Count(detailStripped, "DuplicateTitleCheck"), detailStripped)
	}
	_ = app.View()
	_ = stripped
	if app.detail.GHOpenURLHit == nil || app.detail.GHCopyURLHit == nil {
		t.Fatalf("expected GHOpenURLHit and GHCopyURLHit recorded on URL row")
	}

	// 2. Hover tooltip checks for URL buttons, Commit SHA, and Image double-click
	sidebarW, mainW2, _, _, _ := app.layout()
	leftW, _ := app.ghSplitWidths(mainW2)
	detailBaseX := 1 + sidebarW + 1 + leftW + 1
	urlScreenY := 6 + 2 + (app.detail.GHCopyURLHit.Line - app.detail.CommitVP.YOffset)
	copyTip := app.tooltipForPos(detailBaseX+app.detail.GHCopyURLHit.X1, urlScreenY)
	if !copyTip.Active || copyTip.Text != "URL 복사" {
		t.Fatalf("expected URL copy tooltip, got %+v", copyTip)
	}
	openTip := app.tooltipForPos(detailBaseX+app.detail.GHOpenURLHit.X1, urlScreenY)
	if !openTip.Active || openTip.Text != "브라우저에서 열기" {
		t.Fatalf("expected URL open tooltip, got %+v", openTip)
	}
	if len(app.detail.GHCommitHits) == 0 {
		t.Fatalf("expected commit SHA hit in issue body")
	}
	ch := app.detail.GHCommitHits[0]
	chScreenY := 6 + 2 + (ch.Line - app.detail.CommitVP.YOffset)
	chTip := app.tooltipForPos(detailBaseX+ch.X1, chScreenY)
	if !chTip.Active || !strings.Contains(chTip.Text, ch.ShortHash) {
		t.Fatalf("expected commit jump tooltip containing %s, got %+v", ch.ShortHash, chTip)
	}
	var imgLine int = -1
	for ln := range app.detail.DetailImageLines {
		imgLine = ln
		break
	}
	if imgLine < 0 {
		t.Fatalf("expected DetailImageLines recorded for image chip/preview")
	}
	var imgHit *mdLineHit
	for i := range app.detail.DetailLineHits[imgLine] {
		if app.detail.DetailLineHits[imgLine][i].IsImage {
			imgHit = &app.detail.DetailLineHits[imgLine][i]
			break
		}
	}
	if imgHit == nil {
		t.Fatalf("expected image mdLineHit on line %d", imgLine)
	}
	imgTip := app.tooltipForPos(detailBaseX+imgHit.X1, 6+2+(imgLine-app.detail.CommitVP.YOffset))
	if !imgTip.Active || imgTip.Text != "더블클릭하여 이미지 보기" {
		t.Fatalf("expected double-click image tooltip, got %+v", imgTip)
	}

	// Check #265 hover tooltip in list and detail header
	if len(app.issuesView.NumberHits) == 0 {
		t.Fatalf("expected NumberHits recorded in issues list")
	}
	nh := app.issuesView.NumberHits[0]
	nhTip := app.tooltipForPos(1+sidebarW+1+nh.X1, 6+nh.Y)
	if !nhTip.Active || nhTip.Text != "열림 · 클릭하여 #265 복사" {
		t.Fatalf("expected #265 state+copy tooltip in list, got %+v", nhTip)
	}
	var hdrNumHit hitRegion
	for _, h := range app.detail.GHHeaderHits {
		if h.ID == "gh:copy_number:265" {
			hdrNumHit = h
			break
		}
	}
	if hdrNumHit.ID == "" {
		t.Fatalf("expected gh:copy_number:265 hit in detail header")
	}
	hdrTip := app.tooltipForPos(detailBaseX+hdrNumHit.X1, 6)
	if !hdrTip.Active || hdrTip.Text != "클릭하여 #265 복사" {
		t.Fatalf("expected #265 copy tooltip in detail header, got %+v", hdrTip)
	}

	// Verify state dropdown has colored ●/○ icons and passes opaque light checks
	app.openGHStateDropdown(false, 20, 7)
	assertNoMissingBg(t, "IssueStateDropdownOpaqueLight", app.View())
	if len(app.contextMenu.Items) != 3 || app.contextMenu.Items[0].Icon != "●" || app.contextMenu.Items[2].Icon != "○" {
		t.Fatalf("expected colored state icons on state dropdown items, got %+v", app.contextMenu.Items)
	}
	app.closeContextMenu()

	// Single click on image should record timestamp without launching browser
	app.statusErr = ""
	app.statusMsg = ""
	app.Update(tea.MouseMsg{X: detailBaseX + imgHit.X1, Y: 6 + 2 + (imgLine - app.detail.CommitVP.YOffset), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detail.LastImgClickURL != imgURL || app.statusMsg != "" {
		t.Fatalf("expected single click on image to only focus/record click, got url=%q msg=%q err=%q", app.detail.LastImgClickURL, app.statusMsg, app.statusErr)
	}
	// Double click opens the in-app image preview modal instead of the browser
	_, imgModalCmd := app.Update(tea.MouseMsg{X: detailBaseX + imgHit.X1, Y: 6 + 2 + (imgLine - app.detail.CommitVP.YOffset), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalImagePreview || app.modal.ImagePreview.URL != imgURL || imgModalCmd == nil {
		t.Fatalf("expected double click to open ModalImagePreview with fetch cmd, got kind=%v preview=%+v cmd=%v", app.modal.Kind, app.modal.ImagePreview, imgModalCmd)
	}
	app.Update(modalImageRenderedMsg{gen: app.modal.ImagePreview.RequestID, url: imgURL, rendered: "\x1b[38;2;255;0;0m▀▀\x1b[0m"})
	if app.modal.ImagePreview.Loading || app.modal.ImagePreview.Rendered == "" {
		t.Fatalf("expected modal image render result applied, got %+v", app.modal.ImagePreview)
	}
	imgModalView := ansi.Strip(app.View())
	if !strings.Contains(imgModalView, "▀▀") {
		t.Fatalf("expected rendered image in modal view:\n%s", imgModalView)
	}
	app.closeModal()

	// 3. Clicking commit SHA jumps directly to ViewCommits and selects matching commit
	app.Update(tea.MouseMsg{X: detailBaseX + ch.X1, Y: chScreenY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.activeView != ViewCommits || app.commitsView.Cursor != 1 {
		t.Fatalf("expected clicking commit SHA %s to jump to ViewCommits cursor=1, got view=%v cursor=%d", ch.ShortHash, app.activeView, app.commitsView.Cursor)
	}

	// 4. LastActiveView + LastSidebarMode restore on startup
	tmpXDG := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpXDG)
	repoDir := t.TempDir()
	cfg := &config.Config{
		OpenRepos:          []string{repoDir},
		ActiveRepo:         0,
		RestoreLastSession: true,
		LastActiveView:     "issues",
		LastSidebarMode:    "git",
		Theme:              "sparkle-light",
		Language:           "ko",
		TransparentBg:      false,
		CompactTags:        true,
		WordWrap:           true,
	}
	restored := NewApp(cfg, "")
	if restored.activeView != ViewIssues || restored.sidebar.NavCursor != 3 {
		t.Fatalf("expected restored ViewIssues (nav=3), got view=%v nav=%d", restored.activeView, restored.sidebar.NavCursor)
	}
	cfg.LastSidebarMode = "files"
	restoredFiles := NewApp(cfg, "")
	if restoredFiles.activeView != ViewFiles || restoredFiles.sidebar.Mode != sidebarModeFiles {
		t.Fatalf("expected restored ViewFiles + sidebarModeFiles, got view=%v mode=%v", restoredFiles.activeView, restoredFiles.sidebar.Mode)
	}
}

func TestEncryptedCacheHydrateAndPersist(t *testing.T) {
	cacheDir := t.TempDir()
	app := makeTestApp()
	app.cache = config.NewCacheStore(cacheDir)
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")

	// Live updates emit async persistence commands
	_, visCmd := app.Update(repoVisibilityLoadedMsg{repoPath: app.activeRepoPath(), gen: app.repoLoadGen, vis: visPrivate})
	if visCmd != nil {
		_ = visCmd()
	}
	_, chkCmd := app.Update(commitChecksLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		sha:      app.commits[0].Hash,
		summary:  &github.CheckSummary{State: "success"},
	})
	if chkCmd != nil {
		_ = chkCmd()
	}
	_, pendCmd := app.Update(commitChecksLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		sha:      app.commits[1].Hash,
		summary:  &github.CheckSummary{State: "pending"},
	})
	if pendCmd != nil {
		_ = pendCmd()
	}
	_, issCmd := app.Update(issuesLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		state:    "open",
		issues:   []github.Issue{{Number: 99, Title: "Cached issue"}},
	})
	if issCmd != nil {
		_ = issCmd()
	}
	_, prCmd := app.Update(prsLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		state:    "open",
		prs:      []github.PullRequest{{Number: 12, Title: "Cached PR"}},
	})
	if prCmd != nil {
		_ = prCmd()
	}

	// Fresh app instance hydrates from encrypted cache on repoLoadedMsg
	app2 := makeTestApp()
	app2.cache = config.NewCacheStore(cacheDir)
	app2.ghClient = github.NewClient("tok")
	app2.Update(repoLoadedMsg{
		repoPath: app2.activeRepoPath(),
		gen:      app2.repoLoadGen,
		info: git.RepoInfo{
			Name:          "sparklegit",
			RootPath:      app2.activeRepoPath(),
			CurrentBranch: "main",
			GitHubOwner:   "lawnect",
			GitHubRepo:    "sparklegit",
		},
		commits: app2.commits,
		remotes: []git.Remote{{Name: "origin", FetchURL: "https://github.com/lawnect/sparklegit.git"}},
	})
	if app2.repoVis != visPrivate {
		t.Fatalf("expected hydrated repoVis=visPrivate, got %v", app2.repoVis)
	}
	if cs := app2.commitChecks[app2.commits[0].Hash]; cs == nil || cs.State != "success" {
		t.Fatalf("expected hydrated success check for commit 0, got %+v", cs)
	}
	if len(app2.issues) != 1 || app2.issues[0].Number != 99 {
		t.Fatalf("expected hydrated cached issue #99, got %+v", app2.issues)
	}
	if len(app2.prs) != 1 || app2.prs[0].Number != 12 {
		t.Fatalf("expected hydrated cached PR #12, got %+v", app2.prs)
	}
	// Finalized "success" commit should skip redundant check fetch; "pending" commit should still fetch
	if cmd := app2.loadCommitCheckCmd(app2.commits[0].Hash); cmd != nil {
		t.Fatalf("expected finalized 'success' check to skip redundant API fetch")
	}
	if cmd := app2.loadCommitCheckCmd(app2.commits[1].Hash); cmd == nil {
		t.Fatalf("expected 'pending' check to still schedule refresh API fetch")
	}
}

func TestStatusAutoClearAndNoThemeTransparentToast(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.statusMsg = ""

	// Toggling transparent mode or applying a theme should NOT emit noisy statusMsg toasts
	app.ToggleTransparent(false)
	if app.statusMsg != "" {
		t.Fatalf("expected no statusMsg after ToggleTransparent, got %q", app.statusMsg)
	}
	app.openThemePickerModal()
	app.modal.ThemeCursor = 0
	app.applyThemePicker()
	if app.statusMsg != "" {
		t.Fatalf("expected no statusMsg after applyThemePicker, got %q", app.statusMsg)
	}

	// Setting a transient status message schedules statusClearMsg after gen bump;
	// stale gen is ignored, matching gen clears statusMsg while leaving statusErr intact.
	app.statusMsg = "Copied #123"
	app.statusErr = "persistent error"
	_, _ = app.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	gen := app.statusGen
	if gen == 0 {
		t.Fatalf("expected statusGen incremented for transient statusMsg")
	}
	app.Update(statusClearMsg{gen: gen - 1})
	if app.statusMsg != "Copied #123" {
		t.Fatalf("expected stale statusClearMsg ignored, got %q", app.statusMsg)
	}
	app.Update(statusClearMsg{gen: gen})
	if app.statusMsg != "" {
		t.Fatalf("expected matching statusClearMsg to clear statusMsg, got %q", app.statusMsg)
	}
	if app.statusErr != "persistent error" {
		t.Fatalf("expected statusErr untouched, got %q", app.statusErr)
	}
}

func TestMistAndDuskThemesContrastAndOpaque(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	if !IsLightTheme("sparkle-mist") {
		t.Fatalf("expected IsLightTheme('sparkle-mist') == true")
	}
	if IsLightTheme("sparkle-dusk") {
		t.Fatalf("expected IsLightTheme('sparkle-dusk') == false")
	}
	if !IsLightTheme("sparkle-moss") {
		t.Fatalf("expected IsLightTheme('sparkle-moss') == true")
	}
	if got := formatAIElapsed(2400); got != "2.4s" {
		t.Fatalf("formatAIElapsed(2400) = %q, want 2.4s", got)
	}
	if got := formatAIElapsed(65000); got != "1m 05s" {
		t.Fatalf("formatAIElapsed(65000) = %q, want 1m 05s", got)
	}

	for _, name := range []string{"sparkle-mist", "sparkle-dusk", "sparkle-moss"} {
		app := makeTestApp()
		app.SetTransparent(false)
		if !app.SetTheme(name) {
			t.Fatalf("failed to apply theme %s", name)
		}
		app.openAIHelperPanel()
		app.aiChat.Entries = []aiChatEntry{
			{Role: "user", Content: "status?"},
			{Role: "assistant", Content: "Run `git status`.", ElapsedMs: 2400, SuggestedCmds: []string{"git status"}},
		}
		app.aiChat.ContentDirty = true
		aiOut := app.View()
		assertNoMissingBg(t, name+"(commits+AI)", aiOut)
		if !strings.Contains(ansi.Strip(aiOut), "2.4s") {
			t.Fatalf("%s: expected AI elapsed time 2.4s in AI drawer", name)
		}
		app.closeAIHelperPanel()

		app.activeView = ViewIssues
		app.issues = []github.Issue{{Number: 1, Title: "Mist & Dusk", State: "open", Author: "papership", UpdatedAt: time.Now()}}
		assertNoMissingBg(t, name+"(issues)", app.View())
	}
}

func TestAIChatHistoryDropdownPersistenceProviderBadgeAndStationarySidebar(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	cacheDir := t.TempDir()
	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.width = 140
	app.cache = config.NewCacheStore(cacheDir)
	app.cfg.AIAgent = "claude"
	app.cfg.AIModel = "haiku"

	// 1. Stationary SplitDivY / BotTabY between Tags (tab 0) and Stashes (tab 1)
	app.sidebar.RefsBotTab = 0
	_ = app.View()
	splitYTags := app.sidebar.SplitDivY
	botTabYTags := app.sidebar.BotTabY
	app.sidebar.RefsBotTab = 1
	_ = app.View()
	if app.sidebar.SplitDivY != splitYTags || app.sidebar.BotTabY != botTabYTags {
		t.Fatalf("expected SplitDivY/BotTabY stationary across lower tabs: tags=(%d,%d) stashes=(%d,%d)",
			splitYTags, botTabYTags, app.sidebar.SplitDivY, app.sidebar.BotTabY)
	}
	app.sidebar.RefsBotTab = 0

	// 2. Empty history dropdown renders cleanly with zero black holes
	app.openAIHelperPanel()
	_ = app.View()
	var histHit, provHit, toggleHit modalHit
	for _, h := range app.aiChat.PaneRelHits {
		switch h.ID {
		case "ai_helper:history":
			histHit = h
		case "ai_helper:provider":
			provHit = h
		case "ai_helper:toggle_auto":
			toggleHit = h
		}
	}
	if histHit.ID == "" || provHit.ID == "" || toggleHit.ID == "" {
		t.Fatalf("expected ai_helper:history, ai_helper:provider, and ai_helper:toggle_auto hit regions, got %+v", app.aiChat.PaneRelHits)
	}
	if provHit.Y != toggleHit.Y || provHit.Y <= 0 || provHit.X2 > toggleHit.X1 {
		t.Fatalf("expected ai_helper:provider on footer row left of ai_helper:toggle_auto: prov=%+v toggle=%+v", provHit, toggleHit)
	}
	if tip := app.tooltipForPos(app.aiChat.ScreenX+histHit.X1, app.aiChat.ScreenY+histHit.Y); !tip.Active || tip.Text != "대화 기록" {
		t.Fatalf("unexpected history tooltip: %+v", tip)
	}
	if tip := app.tooltipForPos(app.aiChat.ScreenX+provHit.X1, app.aiChat.ScreenY+provHit.Y); !tip.Active || tip.Text != "AI 에이전트/모델 변경" {
		t.Fatalf("unexpected provider badge tooltip: %+v", tip)
	}
	app.Update(tea.MouseMsg{X: app.aiChat.ScreenX + histHit.X1, Y: app.aiChat.ScreenY + histHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.aiChat.HistoryOpen {
		t.Fatalf("expected clicking ≡ to open history dropdown")
	}
	emptyHistView := app.View()
	assertNoMissingBg(t, "AIHistoryDropdownEmptyOpaqueLight", emptyHistView)
	if !strings.Contains(ansi.Strip(emptyHistView), "저장된 대화가 없습니다") {
		t.Fatalf("expected empty history hint:\n%s", ansi.Strip(emptyHistView))
	}

	// 3. Submit prompts across 2 sessions -> encrypted persistence -> hydrate in fresh App -> select via dropdown
	var execCmds func(tea.Cmd)
	execCmds = func(c tea.Cmd) {
		if c == nil {
			return
		}
		msg := c()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				execCmds(sub)
			}
		}
	}
	app.aiChat.HistoryOpen = false
	app.aiChat.Input.SetValue("First session prompt")
	_, subCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	execCmds(subCmd)
	_, repCmd := app.Update(aiChatReplyMsg{repoPath: app.activeRepoPath(), gen: app.aiChat.Gen, reply: ai.ChatReply{Text: "First reply"}})
	execCmds(repCmd)
	execCmds(app.clearAIHelperChat())
	app.aiChat.Input.SetValue("Second session prompt")
	_, subCmd2 := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	execCmds(subCmd2)
	_, repCmd2 := app.Update(aiChatReplyMsg{repoPath: app.activeRepoPath(), gen: app.aiChat.Gen, reply: ai.ChatReply{Text: "Second reply"}})
	execCmds(repCmd2)
	if len(app.aiChat.Sessions) != 2 {
		t.Fatalf("expected 2 saved AI chat sessions, got %d", len(app.aiChat.Sessions))
	}

	// Fresh App hydrates sessions from encrypted cache
	app2 := makeTestApp()
	app2.SetTransparent(false)
	app2.SetTheme("sparkle-light")
	app2.width = 140
	app2.cache = config.NewCacheStore(cacheDir)
	app2.Update(repoLoadedMsg{
		repoPath: app2.activeRepoPath(),
		gen:      app2.repoLoadGen,
		info:     git.RepoInfo{Name: "demo-repo", RootPath: app2.activeRepoPath(), CurrentBranch: "main"},
		commits:  app2.commits,
	})
	if len(app2.aiChat.Sessions) != 2 {
		t.Fatalf("expected 2 hydrated AI sessions in app2, got %d", len(app2.aiChat.Sessions))
	}
	app2.openAIHelperPanel()
	app2.aiChat.HistoryOpen = true
	histView := app2.View()
	assertNoMissingBg(t, "AIHistoryDropdownPopulatedOpaqueLight", histView)
	strippedHist := ansi.Strip(histView)
	if !strings.Contains(strippedHist, "First session prompt") || !strings.Contains(strippedHist, "Second session prompt") {
		t.Fatalf("expected both session titles in history dropdown:\n%s", strippedHist)
	}

	// Click row 1 ("First session prompt") to load its entries
	app2.Update(tea.MouseMsg{X: app2.aiChat.HistBoxX1 + 2, Y: app2.aiChat.HistListY + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app2.aiChat.HistoryOpen || len(app2.aiChat.Entries) != 2 || app2.aiChat.Entries[0].Content != "First session prompt" {
		t.Fatalf("expected clicking row 1 to load First session prompt and close dropdown, open=%v entries=%+v", app2.aiChat.HistoryOpen, app2.aiChat.Entries)
	}

	// Clicking provider badge opens ModalAgentPicker
	_ = app2.View()
	var provHit2, toggleHit2 modalHit
	for _, h := range app2.aiChat.PaneRelHits {
		switch h.ID {
		case "ai_helper:provider":
			provHit2 = h
		case "ai_helper:toggle_auto":
			toggleHit2 = h
		}
	}
	if provHit2.ID == "" || toggleHit2.ID == "" || provHit2.Y != toggleHit2.Y || provHit2.X2 > toggleHit2.X1 {
		t.Fatalf("expected ai_helper:provider on same row left of ai_helper:toggle_auto: prov=%+v toggle=%+v", provHit2, toggleHit2)
	}
	app2.Update(tea.MouseMsg{X: app2.aiChat.ScreenX + provHit2.X1, Y: app2.aiChat.ScreenY + provHit2.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app2.modal.Kind != ModalAgentPicker {
		t.Fatalf("expected clicking provider badge to open ModalAgentPicker, got %v", app2.modal.Kind)
	}
}

func TestThemeTerminalBackgroundHex(t *testing.T) {
	builtins := BuiltinThemes()
	findTheme := func(name string) Theme {
		for _, th := range builtins {
			if th.Name == name {
				return th
			}
		}
		t.Fatalf("missing built-in theme %q", name)
		return Theme{}
	}

	dusk := findTheme("sparkle-dusk")
	if got := themeTerminalBackgroundHex(dusk); got != dusk.HeaderBg || got == "" {
		t.Fatalf("sparkle-dusk: got %q, want %q", got, dusk.HeaderBg)
	}

	light := findTheme("sparkle-light")
	if got := themeTerminalBackgroundHex(light); got != light.HeaderBg || got == "" {
		t.Fatalf("sparkle-light: got %q, want %q", got, light.HeaderBg)
	}

	bgOnly := Theme{Name: "bg-only", Bg: "#123456"}
	if got := themeTerminalBackgroundHex(bgOnly); got != "#123456" {
		t.Fatalf("bg-only fallback: got %q, want #123456", got)
	}

	empty := Theme{Name: "empty", HeaderBg: "  ", Bg: ""}
	if got := themeTerminalBackgroundHex(empty); got != "" {
		t.Fatalf("empty/transparent theme: got %q, want empty string", got)
	}
}

func TestSyncAppBackgroundCmd(t *testing.T) {
	captureStdoutCmd := func(cmd tea.Cmd) string {
		t.Helper()
		if cmd == nil {
			t.Fatalf("expected non-nil tea.Cmd")
		}
		origStdout := os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		os.Stdout = w
		defer func() {
			os.Stdout = origStdout
		}()

		var execBatch func(tea.Cmd)
		execBatch = func(c tea.Cmd) {
			if c == nil {
				return
			}
			msg := c()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range batch {
					execBatch(sub)
				}
			}
		}
		execBatch(cmd)

		_ = w.Close()
		out, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatalf("io.ReadAll: %v", err)
		}
		return string(out)
	}

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SPARKLEGIT_APP", "")
	if cmd := syncAppBackgroundCmd(Theme{HeaderBg: "#4c566a"}); cmd != nil {
		t.Fatalf("expected nil cmd when SPARKLEGIT_APP is unset")
	}

	t.Setenv("SPARKLEGIT_APP", "1")
	if got := captureStdoutCmd(syncAppBackgroundCmd(Theme{HeaderBg: "#4c566a", Bg: "#434c5e"})); got != "\x1b]11;#4c566a\x07" {
		t.Fatalf("expected OSC 11 sequence for HeaderBg, got %q", got)
	}
	if got := captureStdoutCmd(syncAppBackgroundCmd(Theme{Bg: "#ffffff"})); got != "\x1b]11;#ffffff\x07" {
		t.Fatalf("expected OSC 11 fallback sequence for Bg, got %q", got)
	}
	if got := captureStdoutCmd(syncAppBackgroundCmd(Theme{})); got != "\x1b]111\x07" {
		t.Fatalf("expected OSC 111 reset sequence for empty theme, got %q", got)
	}

	app := makeTestApp()
	if !app.SetTheme("sparkle-dusk") {
		t.Fatalf("failed to set sparkle-dusk")
	}
	if got := captureStdoutCmd(app.Init()); !strings.Contains(got, "\x1b]11;#4c566a\x07") {
		t.Fatalf("expected App.Init() to emit sparkle-dusk OSC 11, got %q", got)
	}

	app.openThemePickerModal()
	lightIdx := -1
	for i, th := range app.themes {
		if th.Name == "sparkle-light" {
			lightIdx = i
			break
		}
	}
	if lightIdx < 0 {
		t.Fatalf("sparkle-light not found in app.themes")
	}
	if got := captureStdoutCmd(app.previewThemeAt(lightIdx)); got != "\x1b]11;#eef1f5\x07" {
		t.Fatalf("expected previewThemeAt(sparkle-light) OSC 11, got %q", got)
	}
	if got := captureStdoutCmd(app.dismissModalBackOrClose()); got != "\x1b]11;#4c566a\x07" {
		t.Fatalf("expected dismissModalBackOrClose to restore sparkle-dusk OSC 11, got %q", got)
	}

	app.openThemePickerModal()
	app.modal.ThemeCursor = lightIdx
	if got := captureStdoutCmd(app.applyThemePicker()); got != "\x1b]11;#eef1f5\x07" {
		t.Fatalf("expected applyThemePicker(sparkle-light) OSC 11, got %q", got)
	}
}
