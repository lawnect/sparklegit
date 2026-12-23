package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
	"github.com/papership/sparklegit/internal/update"
)

func makeTestApp() *App {
	cfg := &config.Config{
		OpenRepos:     []string{"/tmp/demo-repo"},
		ActiveRepo:    0,
		Theme:         "sparkle-dark",
		Language:      "ko",
		TransparentBg: true,
		CompactTags:   true,
		WordWrap:      true,
		WorkspaceDir:  "/tmp",
	}
	app := NewApp(cfg, "/tmp/demo-repo")
	app.singleRepoMode = false
	app.singleRepoPath = ""
	app.gitClient = git.NewClient("/tmp/demo-repo", "")
	app.repoInfo = &git.RepoInfo{
		Name:          "demo-repo",
		RootPath:      "/tmp/demo-repo",
		CurrentBranch: "main",
	}
	app.welcome.Active = false
	app.repoDataLoaded = true
	app.commits = []git.Commit{
		{
			Hash: "fb391022aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ShortHash: "fb391022",
			Parents: []string{"336b6a9fbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
			Author:  "Papership", Email: "hello@papership.net",
			Date: time.Now(), RelativeDate: "24 hours ago",
			Subject: "feat: add connected tabs and inline image preview",
			Refs:    []git.Ref{{Name: "main", Type: "branch", IsHead: true}},
		},
		{
			Hash: "336b6a9fbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ShortHash: "336b6a9f",
			Parents: []string{"bd8425bacccccccccccccccccccccccccccccccc", "99999999dddddddddddddddddddddddddddddddd"},
			Author:  "Papership", Email: "hello@papership.net",
			Date: time.Now().Add(-48 * time.Hour), RelativeDate: "2 days ago",
			Subject: "Merge branch 'feat/issues' into main",
		},
		{
			Hash: "bd8425bacccccccccccccccccccccccccccccccc", ShortHash: "bd8425ba",
			Parents: []string{},
			Author:  "Papership", Email: "hello@papership.net",
			Date: time.Now().Add(-72 * time.Hour), RelativeDate: "3 days ago",
			Subject: "chore: initial commit",
			Refs:    []git.Ref{{Name: "v1.0.0", Type: "tag"}},
		},
	}
	app.graphRows = git.BuildGraph(app.commits)
	app.branches = []git.Branch{{Name: "main", IsHead: true, Ahead: 2}}
	app.tags = []git.Tag{{Name: "v1.0.0", Hash: "bd8425bacccccccccccccccccccccccccccccccc"}}
	app.statusFiles = []git.FileChange{
		{Path: "internal/ui/app.go", WorkStatus: "M", Unstaged: true},
		{Path: "README.md", IndexStatus: "M", Staged: true},
	}
	app.detail.RawDiff = "diff --git a/README.md b/README.md\n@@ -1,3 +1,3 @@\n-old line\n+new line\n"
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})
	app.detail.setDiffContent("README.md", app.detail.RawDiff, 80, true)
	return app
}

func TestRenderSnapshotsNoOverflow(t *testing.T) {
	app := makeTestApp()

	checkView := func(name string) {
		t.Helper()
		raw := app.View()
		stripped := ansi.Strip(raw)
		lines := strings.Split(stripped, "\n")
		if len(lines) > app.height {
			t.Errorf("%s: height=%d exceeds %d", name, len(lines), app.height)
		}
		for i, ln := range lines {
			w := ansi.StringWidth(ln)
			if w > app.width {
				t.Errorf("%s: line %d width=%d exceeds %d: %q", name, i, w, app.width, ln)
			}
		}
		t.Logf("\n=== %s ===\n%s", name, stripped)
	}

	// 1. All Commits view
	app.activeView = ViewCommits
	checkView("AllCommits")

	// 2. Local Changes view (Tree | Diff on top, Commit Composer on bottom)
	app.activeView = ViewLocalChanges
	checkView("LocalChanges")

	// 3. All Commits in horizontal split layout
	app.activeView = ViewCommits
	app.layoutMode = "horizontal"
	checkView("AllCommitsHorizontal")

	// 4. Settings Modal overlaid on top of workspace
	app.layoutMode = "vertical"
	app.repoInfo.GitHubOwner = "papership"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.openSettingsModal()
	checkView("OverlaySettingsModal")

	// 5. Hovered tab × + Create Branch Modal overlaid
	app.closeModal()
	app.hoveredTabIdx = 0
	app.runToolbarAction("branch")
	checkView("OverlayCreateBranchModal")
	if !strings.Contains(ansi.Strip(app.View()), "×") {
		t.Errorf("hovered tab close button × not rendered")
	}
	app.hoveredTabIdx = -1

	// 6. Changed Files Tree tab + Side-by-Side Diff Modal overlaid
	app.closeModal()
	app.commitFiles = []git.CommitFile{
		{Path: "internal/ui/app.go", Status: "M", Additions: 12, Deletions: 3},
		{Path: "README.md", Status: "A", Additions: 20, Deletions: 0},
	}
	app.detail.setCommitFiles(app.commitFiles)
	app.detail.ActiveTab = DetailTabChangedFiles
	checkView("DetailTabChangedFiles")

	app.openSideBySideDiffModal("internal/ui/app.go", app.detail.RawDiff)
	checkView("OverlaySideBySideDiffModal")

	// 7. Overlay Confirm Modal on top of All Commits (background must stay visible!)
	app.closeModal()
	app.detail.ActiveTab = DetailTabCommit
	app.activeView = ViewCommits
	app.openConfirm("체크아웃 확인", "main 브랜치로 체크아웃할까요?", false, "checkout", "main", "", false, 0)
	checkView("OverlayConfirmModal")
	stripped := ansi.Strip(app.View())
	if !strings.Contains(stripped, "demo-repo") {
		t.Errorf("OverlayConfirmModal wiped out background workspace!")
	}
	// 8. Sparkle Light Opaque mode (workspace + Welcome screen)
	app.closeModal()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.activeView = ViewLocalChanges
	checkView("SparkleLightOpaqueLocalChanges")
	app.welcome.Active = true
	checkView("SparkleLightOpaqueWelcome")
}

func TestCompactRelTimeAndSBSDiff(t *testing.T) {
	now := time.Now()
	if got := formatCompactRelTime(now.Add(-2*time.Hour), "ko"); got != "-2시간" {
		t.Fatalf("ko 2h = %q, want -2시간", got)
	}
	if got := formatCompactRelTime(now.Add(-2*time.Hour), "en"); got != "-2h" {
		t.Fatalf("en 2h = %q, want -2h", got)
	}
	if got := formatCompactRelTime(now.Add(-3*24*time.Hour), "de"); got != "-3T" {
		t.Fatalf("de 3d = %q, want -3T", got)
	}

	raw := "diff --git a/foo.go b/foo.go\n@@ -10,3 +10,3 @@\n ctx\n-old\n+new\n"
	lines, adds, dels := parseSideBySideDiff(raw)
	if adds != 1 || dels != 1 || len(lines) != 3 {
		t.Fatalf("parseSideBySideDiff got len=%d add=%d del=%d, want 3/1/1", len(lines), adds, dels)
	}
	if lines[2].LeftKind != sbsDel || lines[2].LeftText != "old" || lines[2].RightKind != sbsAdd || lines[2].RightText != "new" {
		t.Fatalf("paired line mismatch: %+v", lines[2])
	}
}

func TestRunewidthAmbiguousWidthOne(t *testing.T) {
	if got := runewidth.StringWidth("모델·사설망"); got != 11 {
		t.Fatalf("runewidth.StringWidth(%q) = %d, want 11", "모델·사설망", got)
	}
	for _, s := range []string{"·", "…", "—", "─", "│", "✓", "↑", "◇"} {
		if got := runewidth.StringWidth(s); got != 1 {
			t.Errorf("runewidth.StringWidth(%q) = %d, want 1", s, got)
		}
	}
}

func TestLocalChangesAIAndModelModals(t *testing.T) {
	app := makeTestApp()
	app.cfg.Theme = "sparkle-light"
	app.cfg.TransparentBg = false
	app.cfg.AIAgent = "claude"
	app.cfg.AIModel = "sonnet"
	app.SetTheme("sparkle-light")
	app.ToggleTransparent(false)

	check := func(name string) {
		t.Helper()
		raw := app.View()
		stripped := ansi.Strip(raw)
		lines := strings.Split(stripped, "\n")
		if len(lines) > app.height {
			t.Fatalf("%s: height=%d > %d", name, len(lines), app.height)
		}
		for i, ln := range lines {
			if w := ansi.StringWidth(ln); w > app.width {
				t.Fatalf("%s: line %d width=%d > %d: %q", name, i, w, app.width, ln)
			}
		}
	}

	app.activeView = ViewLocalChanges
	app.rebuildChangeRows()
	check("LocalChangesLightOpaque")
	if app.changesView.AIBtnW <= 0 || app.changesView.CommitBtnW <= 0 || app.changesView.StashBtnW <= 0 {
		t.Fatalf("expected non-zero composer button widths: ai=%d commit=%d stash=%d",
			app.changesView.AIBtnW, app.changesView.CommitBtnW, app.changesView.StashBtnW)
	}
	if app.changesView.AIBtnX+app.changesView.AIBtnW != app.changesView.CommitBtnX {
		t.Fatalf("expected AI and Commit buttons to be joined: ai=[%d,+%d) commit=%d",
			app.changesView.AIBtnX, app.changesView.AIBtnW, app.changesView.CommitBtnX)
	}

	app.openSettingsModal()
	check("SettingsWithAgentAndModel")

	app.openAgentPickerModal()
	check("AgentPickerModal")

	app.openModelPickerModal()
	app.Update(aiModelsLoadedMsg{models: []string{"default", "sonnet", "opus", "haiku"}})
	check("ModelPickerModal")

	app.openLangPickerModal()
	app.modal.LangOffset = 15
	check("LangPickerModalScrolled")
	if app.modal.LangViewH <= 0 || app.modal.LangViewH > 12 {
		t.Fatalf("unexpected LangViewH=%d, want 1..12", app.modal.LangViewH)
	}

	// Verify close tab confirmation flow
	app.closeModal()
	app.openCloseTabConfirm(0)
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "close_tab" || app.modal.Confirm.Index != 0 {
		t.Fatalf("expected close_tab confirm modal, got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	check("CloseTabConfirmModal")
	app.executeConfirmedAction()
	if len(app.cfg.OpenRepos) != 0 {
		t.Fatalf("expected OpenRepos to be empty after confirming close_tab, got %v", app.cfg.OpenRepos)
	}
}

func TestPaintOpaqueBgNoBlackHoles(t *testing.T) {
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	bg := lipgloss.Color("#f6f8fa")
	input := "\x1b[38;2;106;115;125m커밋 검색...\x1b[0m          "

	TransparentMode = true
	if got := paintOpaqueBg(input, bg); got != input {
		t.Fatalf("TransparentMode should return input unchanged, got %q", got)
	}

	TransparentMode = false
	got := paintOpaqueBg(input, bg)
	bgPrefix := bgANSIPrefix(bg)
	if bgPrefix == "" {
		t.Fatalf("expected non-empty ANSI bg prefix for %q", bg)
	}
	if !strings.HasPrefix(got, bgPrefix) {
		t.Fatalf("expected painted string to start with %q, got %q", bgPrefix, got)
	}
	if strings.Contains(got, "\x1b[0m ") {
		t.Fatalf("found unstyled space immediately after ANSI reset (black hole!): %q", got)
	}
	if !strings.HasSuffix(got, "\x1b[0m") {
		t.Fatalf("expected painted string to end with reset, got %q", got)
	}

	// Verify overlayAt pads CJK boundary gaps using surfaceStyle(ColorText, ColorBg)
	prevBg := ColorBg
	ColorBg = lipgloss.Color("#ffffff")
	defer func() { ColorBg = prevBg }()
	base := "가나다라마바" // 12 columns (6x 2-col Hangul runes)
	over := "XXXX"   // 4 columns at startX=1..5 (slices "가" at col 1 and "다" at col 5)
	comp, _, _, _, _ := overlayAt(base, over, 1, 0, 12, 1)
	if w := ansi.StringWidth(ansi.Strip(comp)); w != 12 {
		t.Fatalf("overlayAt CJK boundary width = %d, want 12 (%q)", w, ansi.Strip(comp))
	}
	wantPad := surfaceStyle(ColorText, ColorBg).Render(" ")
	if !strings.HasPrefix(comp, wantPad) {
		t.Fatalf("overlayAt CJK left gap = %q, want prefix %q", comp, wantPad)
	}
}

func TestStaleAsyncMessagesAndResetRepoState(t *testing.T) {
	app := makeTestApp()
	app.repoLoadGen = 5
	app.commitDetailGen = 3
	app.diffGen = 4
	app.ghGen = 2
	app.aiGen = 7
	app.authGen = 9
	app.nearbyGen = 6

	app.busy = true
	app.aiGenerating = true
	app.repoLoading = true
	app.modal.Kind = ModalGitHubAuth
	app.modal.AuthPolling = true
	app.statusErr = ""

	// Stale messages from old repo or old generation must NOT mutate busy/aiGenerating/AuthPolling/state.
	app.Update(repoLoadedMsg{repoPath: "/tmp/other-repo", gen: 5, err: errors.New("stale")})
	app.Update(repoLoadedMsg{repoPath: "/tmp/demo-repo", gen: 4, err: errors.New("stale gen")})
	app.Update(commitDetailLoadedMsg{repoPath: "/tmp/demo-repo", gen: 2, hash: "old", err: errors.New("stale")})
	app.Update(diffLoadedMsg{repoPath: "/tmp/demo-repo", gen: 3, title: "old", err: errors.New("stale")})
	app.Update(diffModalLoadedMsg{repoPath: "/tmp/demo-repo", gen: 3, title: "old", err: errors.New("stale")})
	app.Update(filePreviewLoadedMsg{repoPath: "/tmp/demo-repo", gen: 3, relPath: "old", err: errors.New("stale")})
	app.Update(prsLoadedMsg{repoPath: "/tmp/demo-repo", gen: 1, state: "open", err: errors.New("stale")})
	app.Update(issuesLoadedMsg{repoPath: "/tmp/demo-repo", gen: 1, state: "open", err: errors.New("stale")})
	app.Update(commitChecksLoadedMsg{repoPath: "/tmp/demo-repo", gen: 1, sha: "abc", summary: &github.CheckSummary{State: "success"}})
	app.Update(bulkCommitChecksLoadedMsg{repoPath: "/tmp/demo-repo", gen: 1, checks: map[string]*github.CheckSummary{"abc": {State: "success"}}})
	app.Update(prCreatedMsg{repoPath: "/tmp/other-repo", gen: 2, err: errors.New("stale")})
	app.Update(issueCreatedMsg{repoPath: "/tmp/other-repo", gen: 2, err: errors.New("stale")})
	app.Update(gitOpDoneMsg{repoPath: "/tmp/other-repo", action: "Pull", err: errors.New("stale")})
	app.Update(aiCommitMsgLoadedMsg{repoPath: "/tmp/demo-repo", gen: 6, err: errors.New("stale")})
	app.Update(oauthTokenMsg{gen: 8, err: errors.New("stale")})
	app.Update(nearbyReposLoadedMsg{gen: 5, workspaceRepos: []string{"/tmp/stale"}})

	if !app.busy || !app.aiGenerating || !app.repoLoading || !app.modal.AuthPolling {
		t.Fatalf("stale messages mutated flags: busy=%v ai=%v repoLoading=%v authPolling=%v",
			app.busy, app.aiGenerating, app.repoLoading, app.modal.AuthPolling)
	}
	if app.statusErr != "" || len(app.commitChecks) != 0 || len(app.welcome.WorkspaceRepos) != 0 {
		t.Fatalf("stale messages mutated state: statusErr=%q checks=%d ws=%d",
			app.statusErr, len(app.commitChecks), len(app.welcome.WorkspaceRepos))
	}

	// Verify resetRepoState clears everything cleanly.
	app.commitFiles = []git.CommitFile{{Path: "a.go", Status: "M"}}
	app.commitTree = []string{"a.go"}
	app.branches = []git.Branch{{Name: "main"}}
	app.remotes = []git.Remote{{Name: "origin"}}
	app.tags = []git.Tag{{Name: "v1"}}
	app.stashes = []git.Stash{{Index: 0}}
	app.submodules = []git.Submodule{{Path: "sub"}}
	app.prs = []github.PullRequest{{Number: 1}}
	app.issues = []github.Issue{{Number: 2}}
	app.resetRepoState()
	if app.repoInfo != nil || len(app.commits) != 0 || len(app.branches) != 0 ||
		len(app.remotes) != 0 || len(app.tags) != 0 || len(app.stashes) != 0 ||
		len(app.submodules) != 0 || len(app.commitFiles) != 0 || len(app.commitTree) != 0 ||
		len(app.prs) != 0 || len(app.issues) != 0 || app.detail.DiffTitle != "" {
		t.Fatalf("resetRepoState left stale repository fields behind")
	}
}

func TestLeftPaneScrollbarsNotShadowed(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})
	sidebarW, mainW, _, topH, _ := app.layout()
	rightStartX := 1 + sidebarW + 1

	// 1. Sidebar files scrollbar at msg.X == sidebarW-1 (1-col gap at sidebarW, divider at sidebarW+1)
	app.sidebar.Mode = sidebarModeFiles
	app.View()
	app.draggingScrollbar = ""
	app.resizingSidebar = false
	app.Update(tea.MouseMsg{X: sidebarW - 1, Y: 6 + app.filesView.ListTopY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.draggingScrollbar != "sidebar_files" || app.resizingSidebar {
		t.Fatalf("sidebar_files scrollbar shadowed: dragging=%q resizing=%v", app.draggingScrollbar, app.resizingSidebar)
	}

	// 2. Sidebar top & bot scrollbars at msg.X == sidebarW-1
	app.sidebar.Mode = sidebarModeGit
	app.View()
	if app.sidebar.TopListY >= 0 && app.sidebar.TopListH > 0 {
		app.draggingScrollbar = ""
		app.resizingSidebar = false
		app.Update(tea.MouseMsg{X: sidebarW - 1, Y: 6 + app.sidebar.TopListY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if app.draggingScrollbar != "sidebar_top" || app.resizingSidebar {
			t.Fatalf("sidebar_top scrollbar shadowed: dragging=%q resizing=%v", app.draggingScrollbar, app.resizingSidebar)
		}
	}
	if app.sidebar.BotListY >= 0 && app.sidebar.BotListH > 0 {
		app.draggingScrollbar = ""
		app.resizingSidebar = false
		app.Update(tea.MouseMsg{X: sidebarW - 1, Y: 6 + app.sidebar.BotListY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if app.draggingScrollbar != "sidebar_bot" || app.resizingSidebar {
			t.Fatalf("sidebar_bot scrollbar shadowed: dragging=%q resizing=%v", app.draggingScrollbar, app.resizingSidebar)
		}
	}

	// 3. Commits vertical split scrollbar at innerX == leftW-2 (1-col gap at leftW-1, divider is leftW)
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	leftW, _ := app.commitsSplitWidths(mainW)
	app.draggingScrollbar = ""
	app.resizingCommitsSplit = false
	app.Update(tea.MouseMsg{X: rightStartX + leftW - 2, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.draggingScrollbar != "commits" || app.resizingCommitsSplit {
		t.Fatalf("commits scrollbar shadowed: dragging=%q resizing=%v", app.draggingScrollbar, app.resizingCommitsSplit)
	}

	// 4. Issues & PRs vertical split scrollbars at innerX == leftW-2
	for _, view := range []MainViewKind{ViewIssues, ViewPullRequests} {
		app.activeView = view
		ghLeftW, _ := app.ghSplitWidths(mainW)
		app.draggingScrollbar = ""
		app.resizingGHSplit = false
		app.Update(tea.MouseMsg{X: rightStartX + ghLeftW - 2, Y: 10, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		want := "issues"
		if view == ViewPullRequests {
			want = "prs"
		}
		if app.draggingScrollbar != want || app.resizingGHSplit {
			t.Fatalf("%s scrollbar shadowed: dragging=%q resizing=%v", want, app.draggingScrollbar, app.resizingGHSplit)
		}
	}

	// 5. Local Changes file list scrollbar at innerX == leftW-2
	app.activeView = ViewLocalChanges
	chLeftW, _ := app.changesSplitWidths(mainW)
	app.draggingScrollbar = ""
	app.resizingChangesSplit = false
	if topH >= 4 {
		app.Update(tea.MouseMsg{X: rightStartX + chLeftW - 2, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if app.draggingScrollbar != "changes" || app.resizingChangesSplit {
			t.Fatalf("changes scrollbar shadowed: dragging=%q resizing=%v", app.draggingScrollbar, app.resizingChangesSplit)
		}
	}
}

func TestDetailTabFileTreeDoubleClickAndOverscroll(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.detail.ActiveTab = DetailTabFileTree
	app.commitTree = []string{"README.md", "main.go"}
	app.detail.setFileTree(app.commitTree, app.tr.NoTreeFiles)
	app.View()

	sidebarW, mainW, _, _, _ := app.layout()
	leftW, _ := app.commitsSplitWidths(mainW)
	detailX := 1 + sidebarW + 1 + leftW + 1 + 2

	// Single click selects without opening diff modal
	app.Update(tea.MouseMsg{X: detailX, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detail.TreeLastClickIdx != 0 {
		t.Fatalf("expected TreeLastClickIdx=0 after single click, got %d", app.detail.TreeLastClickIdx)
	}
	if app.modal.Kind == ModalSideBySideDiff {
		t.Fatalf("single click on DetailTabFileTree should not open side-by-side diff modal")
	}

	// Second click within 450ms returns command to load diff modal
	_, cmd := app.Update(tea.MouseMsg{X: detailX, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if cmd == nil {
		t.Fatalf("double click on DetailTabFileTree file should return a cmd")
	}

	// Wheel overscroll clamp on filesView and changesView
	app.filesView.Entries = make([]fileTreeEntry, 25)
	app.changesView.Rows = make([]changeRow, 15)
	app.sidebar.Mode = sidebarModeFiles
	app.View()
	for i := 0; i < 30; i++ {
		app.Update(tea.MouseMsg{X: 5, Y: 10, Button: tea.MouseButtonWheelDown})
	}
	_, _, middleH, topH, _ := app.layout()
	wantMaxFiles := max(0, len(app.filesView.Entries)-max(1, middleH-app.filesView.ListTopY))
	if app.filesView.Offset != wantMaxFiles {
		t.Fatalf("filesView.Offset = %d, want %d", app.filesView.Offset, wantMaxFiles)
	}

	app.activeView = ViewLocalChanges
	for i := 0; i < 30; i++ {
		app.Update(tea.MouseMsg{X: 1 + sidebarW + 5, Y: 10, Button: tea.MouseButtonWheelDown})
	}
	wantMaxChanges := max(0, len(app.changesView.Rows)-max(1, topH-2))
	if app.changesView.Offset != wantMaxChanges {
		t.Fatalf("changesView.Offset = %d, want %d", app.changesView.Offset, wantMaxChanges)
	}
}

func TestImageCacheBounded32AndDimsKey(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	pngBytes := buf.Bytes()

	prevTransport := imageHTTPTransport
	imageRenderCacheMu.Lock()
	imageRenderCache = make(map[imageCacheKey]string)
	imageRenderCacheMu.Unlock()
	defer func() {
		imageHTTPTransport = prevTransport
	}()

	imageHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader(pngBytes)),
			Header:     http.Header{"Content-Type": []string{"image/png"}},
		}, nil
	})

	for i := 0; i < 40; i++ {
		u := fmt.Sprintf("https://example.com/img-%d.png", i)
		if _, err := RenderImageFromURL(context.Background(), u, "", 10, 10); err != nil {
			t.Fatalf("RenderImageFromURL %d: %v", i, err)
		}
	}

	imageRenderCacheMu.Lock()
	n := len(imageRenderCache)
	imageRenderCacheMu.Unlock()
	if n > maxImageCacheEntries {
		t.Fatalf("imageRenderCache grew to %d, want <= %d", n, maxImageCacheEntries)
	}
}

func TestDefensiveEdgeCasesNoPanic(t *testing.T) {
	sizes := [][2]int{
		{0, 0},
		{1, 1},
		{15, 6},
		{30, 10},
		{80, 15},
		{240, 60},
	}
	views := []MainViewKind{
		ViewCommits,
		ViewLocalChanges,
		ViewFiles,
		ViewPullRequests,
		ViewIssues,
	}
	modals := []modalKind{
		ModalNone,
		ModalGitHubAuth,
		ModalQuickLaunch,
		ModalCreateBranch,
		ModalCreatePR,
		ModalCreateIssue,
		ModalStash,
		ModalPush,
		ModalSettings,
		ModalThemePicker,
		ModalLangPicker,
		ModalAgentPicker,
		ModalModelPicker,
		ModalHelp,
		ModalLicenses,
		ModalConfirm,
		ModalSideBySideDiff,
	}

	// Construct with nil config and empty repo state
	app := NewApp(nil, "")
	app.cfg = nil
	app.gitClient = nil
	app.repoInfo = nil
	app.commits = nil
	app.graphRows = nil
	app.statusFiles = nil

	for _, welcome := range []bool{true, false} {
		app.welcome.Active = welcome
		for _, sz := range sizes {
			app.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			for _, vk := range views {
				app.activeView = vk
				for _, mk := range modals {
					app.modal.Kind = mk
					out := app.View()
					if sz[0] <= 0 || sz[1] <= 0 {
						if out != "" {
							t.Fatalf("expected empty view for %dx%d, got %q", sz[0], sz[1], out)
						}
					}
					// Rapid out-of-bounds mouse events must never panic
					for _, pos := range [][2]int{{-5, -5}, {9999, 9999}, {0, 0}, {sz[0], sz[1]}} {
						app.Update(tea.MouseMsg{X: pos[0], Y: pos[1], Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
						app.Update(tea.MouseMsg{X: pos[0], Y: pos[1], Action: tea.MouseActionMotion})
						app.Update(tea.MouseMsg{X: pos[0], Y: pos[1], Button: tea.MouseButtonWheelDown})
						app.Update(tea.MouseMsg{X: pos[0], Y: pos[1], Action: tea.MouseActionRelease})
					}
				}
			}
		}
	}
}

func TestGitHubAuthModalQuickAndDeviceTabs(t *testing.T) {
	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.openGitHubAuthModal()
	app.modal.AuthHasGHCLI = true

	if app.modal.AuthTab != 0 || !app.modal.TokenInput.Focused() {
		t.Fatalf("expected Quick Sign-In tab (0) with TokenInput focused, got tab=%d focused=%v",
			app.modal.AuthTab, app.modal.TokenInput.Focused())
	}

	raw := app.View()
	stripped := ansi.Strip(raw)
	if !strings.Contains(stripped, app.tr.SignInCLI) || !strings.Contains(stripped, app.tr.DeviceFlow) {
		t.Fatalf("expected GitHub CLI button and OAuth Device Flow tab in rendered modal:\n%s", stripped)
	}

	hasHit := func(id string) bool {
		for _, h := range app.modal.RelHits {
			if h.ID == id {
				return true
			}
		}
		return false
	}
	for _, id := range []string{"gh:tab:0", "gh:tab:1", "gh:import_cli", "gh:open_pat_url", "gh:login_pat"} {
		if !hasHit(id) {
			t.Fatalf("missing expected modal hit %q", id)
		}
	}

	// Empty token submit shows validation error without polling
	if cmd := app.submitGHToken(); cmd != nil || app.modal.AuthError == "" {
		t.Fatalf("expected error on empty token submit, got cmd=%v err=%q", cmd, app.modal.AuthError)
	}

	// Non-empty token starts validation polling
	app.modal.TokenInput.SetValue("ghp_testtoken123")
	if cmd := app.submitGHToken(); cmd == nil || !app.modal.AuthPolling {
		t.Fatalf("expected cmd and AuthPolling=true on token submit, got cmd=%v polling=%v", cmd, app.modal.AuthPolling)
	}

	// Switch to OAuth Device Flow tab
	app.modal.AuthPolling = false
	app.switchGitHubAuthTab(1)
	if app.modal.AuthTab != 1 {
		t.Fatalf("expected AuthTab=1, got %d", app.modal.AuthTab)
	}
	devStripped := ansi.Strip(app.View())
	if !strings.Contains(devStripped, "Client ID") {
		t.Fatalf("expected Client ID prompt on Device Flow tab:\n%s", devStripped)
	}
}

func TestSmartInlineTagPlacement(t *testing.T) {
	app := makeTestApp()
	app.compactTags = false
	app.commits = []git.Commit{
		{
			Hash:         "11111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			ShortHash:    "11111111",
			Author:       "Papership",
			Date:         time.Now(),
			RelativeDate: "방금",
			Subject:      "chore(ui-sface): 0.103.0 판 올림",
			Refs: []git.Ref{
				{Name: "ui-v3.122.0", Type: "tag"},
				{Name: "ui-sface-v0.103.0", Type: "tag"},
			},
		},
	}
	app.graphRows = git.BuildGraph(app.commits)

	// 1. Wide pane: subject + 2 tags fit on Line 1 without truncating subject -> inline, NO IsTagRow.
	wideOut := ansi.Strip(app.renderCommitsPane(110, 6))
	wideLines := strings.Split(wideOut, "\n")
	if !strings.Contains(wideLines[0], "chore(ui-sface): 0.103.0 판 올림") ||
		!strings.Contains(wideLines[0], "◇ ui-v3.122.0") ||
		!strings.Contains(wideLines[0], "◇ ui-sface-v0.103.0") {
		t.Fatalf("expected inline subject + tags on Line 1 in wide pane, got line 0: %q", wideLines[0])
	}
	for _, vr := range app.commitsView.VisualRows {
		if vr.IsTagRow {
			t.Fatalf("expected no IsTagRow when tags fit inline, got %+v", vr)
		}
	}

	// 2. Narrow pane: inline tags wouldn't fit without truncating subject -> Line 1 clean, IsTagRow emitted on Line 2.
	narrowOut := ansi.Strip(app.renderCommitsPane(55, 6))
	narrowLines := strings.Split(narrowOut, "\n")
	if strings.Contains(narrowLines[0], "◇ ui-v3.122.0") {
		t.Fatalf("expected tags NOT inline in narrow pane, got line 0: %q", narrowLines[0])
	}
	if !strings.Contains(narrowLines[1], "◇ ui-v3.122.0") {
		t.Fatalf("expected tags on Line 2 in narrow pane, got line 1: %q", narrowLines[1])
	}
	hasTagRow := false
	for _, vr := range app.commitsView.VisualRows {
		if vr.IsTagRow {
			hasTagRow = true
		}
	}
	if !hasTagRow {
		t.Fatalf("expected IsTagRow in VisualRows for narrow pane")
	}
}

func TestRestoreLastSessionSettingAndStartup(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo1 := t.TempDir()
	repo2 := t.TempDir()
	missing := t.TempDir()
	_ = os.RemoveAll(missing)

	// 1. RestoreLastSession == false -> Welcome stays active when no initialRepoPath
	cfgOff := &config.Config{
		OpenRepos:          []string{repo1, repo2},
		ActiveRepo:         1,
		RestoreLastSession: false,
		Theme:              "sparkle-dark",
		Language:           "ko",
		TransparentBg:      true,
	}
	appOff := NewApp(cfgOff, "")
	if !appOff.welcome.Active || appOff.gitClient != nil {
		t.Fatalf("expected Welcome when RestoreLastSession=false, got welcome=%v gitClient=%v", appOff.welcome.Active, appOff.gitClient)
	}

	// 2. RestoreLastSession == true -> prunes missing repos and opens active valid repo
	cfgOn := &config.Config{
		OpenRepos:          []string{missing, repo1, repo2},
		ActiveRepo:         2,
		RestoreLastSession: true,
		Theme:              "sparkle-dark",
		Language:           "ko",
		TransparentBg:      true,
	}
	appOn := NewApp(cfgOn, "")
	if appOn.welcome.Active || appOn.gitClient == nil {
		t.Fatalf("expected restored repo session, got welcome=%v gitClient=%v", appOn.welcome.Active, appOn.gitClient)
	}
	if appOn.gitClient.RepoPath != repo2 || len(cfgOn.OpenRepos) != 2 || cfgOn.ActiveRepo != 1 {
		t.Fatalf("unexpected restored state: path=%q open=%v active=%d", appOn.gitClient.RepoPath, cfgOn.OpenRepos, cfgOn.ActiveRepo)
	}

	// 3. Settings Modal shows toggle row & toggles RestoreLastSession
	appOn.openSettingsModal()
	stripped := ansi.Strip(appOn.View())
	if !strings.Contains(stripped, "마지막 세션 자동 열기") {
		t.Fatalf("expected Settings modal to render restore session row:\n%s", stripped)
	}
	appOn.activateSettingsRow(7)
	if cfgOn.RestoreLastSession {
		t.Fatalf("expected activateSettingsRow(7) to toggle RestoreLastSession off")
	}
	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if loaded.RestoreLastSession {
		t.Fatalf("expected persisted RestoreLastSession=false, got true")
	}

	// 4. Welcome screen shows "Restore Last Window" as very first action with tab count hint
	acts := appOff.welcomeActions()
	if len(acts) == 0 || acts[0].ID != "restore_session" || acts[0].Value != "2개 탭" {
		t.Fatalf("expected restore_session with '2개 탭' as first welcome action, got %+v", acts)
	}
	wOut := ansi.Strip(appOff.View())
	if !strings.Contains(wOut, "마지막 창 복원") || !strings.Contains(wOut, "2개 탭") {
		t.Fatalf("expected Welcome view to render restore action and tab count:\n%s", wOut)
	}
	appOff.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if appOff.welcome.Active || appOff.gitClient == nil || appOff.gitClient.RepoPath != repo2 {
		t.Fatalf("expected 'r' key on Welcome to restore %q, got welcome=%v gitClient=%v", repo2, appOff.welcome.Active, appOff.gitClient)
	}

	// 5. Fallback to RecentRepos[0] when OpenRepos is empty
	cfgRecent := &config.Config{
		RecentRepos: []string{repo1},
		Theme:       "sparkle-dark",
		Language:    "en",
	}
	appRecent := NewApp(cfgRecent, "")
	rActs := appRecent.welcomeActions()
	if len(rActs) == 0 || rActs[0].ID != "restore_session" || rActs[0].Value != filepath.Base(repo1) {
		t.Fatalf("expected recent fallback restore_session with %q, got %+v", filepath.Base(repo1), rActs)
	}
}

func TestWelcomeRepoSortAndDropdown(t *testing.T) {
	app := makeTestApp()
	app.welcome.Active = true
	now := time.Now()
	app.welcome.WorkspaceRepos = []string{
		"/tmp/ws/beta",
		"/tmp/ws/alpha",
		"/tmp/ws/gamma",
	}
	app.welcome.RepoModTimes = map[string]time.Time{
		"/tmp/ws/alpha": now.Add(-3 * time.Hour),
		"/tmp/ws/beta":  now.Add(-1 * time.Hour),
		"/tmp/ws/gamma": now.Add(-2 * time.Hour),
	}

	// Default sort is "date" descending (newest first) -> beta (-1h), gamma (-2h), alpha (-3h)
	items := app.buildWelcomeRepoItems()
	if len(items) < 3 || items[0].Label != "beta" || items[1].Label != "gamma" || items[2].Label != "alpha" {
		t.Fatalf("expected date-desc order [beta gamma alpha], got %+v", items)
	}

	// Render Welcome screen and verify sort pill + hit region
	stripped := ansi.Strip(app.View())
	if !strings.Contains(stripped, "날짜순 ↓ ▾") {
		t.Fatalf("expected '날짜순 ↓ ▾' sort pill in Welcome view:\n%s", stripped)
	}
	var sortHit *welcomeHit
	for i := range app.welcome.Hits {
		if app.welcome.Hits[i].Kind == "welcome:sort_menu" {
			sortHit = &app.welcome.Hits[i]
			break
		}
	}
	if sortHit == nil {
		t.Fatalf("missing welcome:sort_menu hit region")
	}

	// Click sort pill -> opens context menu with 2 options
	app.Update(tea.MouseMsg{X: sortHit.X1, Y: sortHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected open contextMenu with 2 sort options, open=%v items=%d", app.contextMenu.Open, len(app.contextMenu.Items))
	}
	menuView := ansi.Strip(app.View())
	if !strings.Contains(menuView, "✓ 날짜순") || !strings.Contains(menuView, "↓") || !strings.Contains(menuView, "이름순") {
		t.Fatalf("expected 2-item sort dropdown overlay on Welcome screen:\n%s", menuView)
	}

	// Selecting already-active "date" toggles SortAsc to true (oldest first) -> alpha, gamma, beta
	app.executeContextMenuItem(app.contextMenu.Items[0])
	itemsDateAsc := app.buildWelcomeRepoItems()
	if itemsDateAsc[0].Label != "alpha" || itemsDateAsc[1].Label != "gamma" || itemsDateAsc[2].Label != "beta" {
		t.Fatalf("expected date-asc [alpha gamma beta], got %+v", itemsDateAsc)
	}
	if !strings.Contains(ansi.Strip(app.View()), "날짜순 ↑ ▾") {
		t.Fatalf("expected '날짜순 ↑ ▾' pill after toggling date direction")
	}

	// Switch to "name" -> defaults to ascending ↑ (alpha, beta, gamma)
	app.executeContextMenuItem(app.contextMenu.Items[1])
	itemsAsc := app.buildWelcomeRepoItems()
	if itemsAsc[0].Label != "alpha" || itemsAsc[1].Label != "beta" || itemsAsc[2].Label != "gamma" {
		t.Fatalf("expected name-asc [alpha beta gamma], got %+v", itemsAsc)
	}
	if !strings.Contains(ansi.Strip(app.View()), "이름순 ↑ ▾") {
		t.Fatalf("expected '이름순 ↑ ▾' pill after switching to name")
	}

	// Selecting active "name" toggles SortAsc to false ↓ (gamma, beta, alpha)
	app.executeContextMenuItem(app.contextMenu.Items[1])
	itemsDesc := app.buildWelcomeRepoItems()
	if itemsDesc[0].Label != "gamma" || itemsDesc[1].Label != "beta" || itemsDesc[2].Label != "alpha" {
		t.Fatalf("expected name-desc [gamma beta alpha], got %+v", itemsDesc)
	}
	if !strings.Contains(ansi.Strip(app.View()), "이름순 ↓ ▾") {
		t.Fatalf("expected '이름순 ↓ ▾' pill after toggling name direction")
	}
}

func TestWelcomeOpenBadgeAndPinnedRightClick(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.welcome.Active = true
	now := time.Now()

	app.cfg.OpenRepos = []string{"/tmp/ws/alpha"}
	app.welcome.WorkspaceRepos = []string{
		"/tmp/ws/beta",
		"/tmp/ws/alpha",
		"/tmp/ws/gamma",
	}
	app.welcome.RepoModTimes = map[string]time.Time{
		"/tmp/ws/alpha": now.Add(-3 * time.Hour),
		"/tmp/ws/beta":  now.Add(-1 * time.Hour),
		"/tmp/ws/gamma": now.Add(-2 * time.Hour),
	}

	// Render and verify open badge on alpha
	stripped := ansi.Strip(app.View())
	if !strings.Contains(stripped, "● 열림") {
		t.Fatalf("expected '● 열림' open badge in Welcome view:\n%s", stripped)
	}

	// Find repo hit for alpha (currently row index 2 because date-desc order is beta, gamma, alpha)
	var alphaHit *welcomeHit
	for i := range app.welcome.Hits {
		if app.welcome.Hits[i].Kind == "repo" && app.welcome.Hits[i].Index == 2 {
			alphaHit = &app.welcome.Hits[i]
			break
		}
	}
	if alphaHit == nil {
		t.Fatalf("missing repo hit for alpha")
	}

	// Right-click alpha -> opens context menu with Pin + Open
	app.Update(tea.MouseMsg{X: alphaHit.X1 + 2, Y: alphaHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected contextMenu with 2 items, open=%v len=%d", app.contextMenu.Open, len(app.contextMenu.Items))
	}
	if app.contextMenu.Items[0].Action != "welcome_toggle_pin" || !strings.Contains(app.contextMenu.Items[0].Label, "상단에 고정") {
		t.Fatalf("unexpected pin menu item: %+v", app.contextMenu.Items[0])
	}

	// Pin alpha -> floats to top even though it has oldest timestamp
	app.executeContextMenuItem(app.contextMenu.Items[0])
	app.closeContextMenu()
	items := app.buildWelcomeRepoItems()
	if items[0].Label != "alpha" || !items[0].IsPinned || items[1].Label != "beta" || items[2].Label != "gamma" {
		t.Fatalf("expected pinned alpha at top followed by [beta gamma], got %+v", items)
	}
	if !strings.Contains(ansi.Strip(app.View()), "★") {
		t.Fatalf("expected gold ★ indicator for pinned repo")
	}

	// Verify persisted PinnedRepos
	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if !loaded.IsPinnedRepo("/tmp/ws/alpha") {
		t.Fatalf("expected alpha to be persisted in PinnedRepos, got %v", loaded.PinnedRepos)
	}

	// Right-click pinned alpha -> shows Unpin label
	var topHit *welcomeHit
	for i := range app.welcome.Hits {
		if app.welcome.Hits[i].Kind == "repo" && app.welcome.Hits[i].Index == 0 {
			topHit = &app.welcome.Hits[i]
			break
		}
	}
	if topHit == nil {
		t.Fatalf("missing hit for top pinned repo")
	}
	app.Update(tea.MouseMsg{X: topHit.X1 + 2, Y: topHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if !strings.Contains(app.contextMenu.Items[0].Label, "고정 해제") {
		t.Fatalf("expected unpin label when already pinned, got %+v", app.contextMenu.Items[0])
	}
}

func TestScroll20kCommitsFast(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 160, Height: 48})
	app.activeView = ViewCommits
	app.layoutMode = "vertical"

	const total = 20000
	commits := make([]git.Commit, total)
	now := time.Now()
	for i := 0; i < total; i++ {
		hash := fmt.Sprintf("%040x", total-i)
		var parents []string
		if i+1 < total {
			parents = []string{fmt.Sprintf("%040x", total-(i+1))}
		}
		var refs []git.Ref
		if i == 0 {
			refs = []git.Ref{{Name: "main", Type: "branch", IsHead: true}}
		} else if i%500 == 0 {
			refs = []git.Ref{{Name: fmt.Sprintf("v1.%d.0", i/500), Type: "tag"}}
		}
		commits[i] = git.Commit{
			Hash:         hash,
			ShortHash:    hash[:8],
			Parents:      parents,
			Author:       "Papership",
			Email:        "hello@papership.net",
			Date:         now.Add(-time.Duration(i) * time.Minute),
			RelativeDate: "1m",
			Subject:      fmt.Sprintf("feat: commit item #%d for scrolling benchmark", i),
			Refs:         refs,
		}
	}
	app.commits = commits
	app.graphRows = git.BuildGraph(commits)
	app.invalidateCommitVisualRows()

	// Warm cache with initial render
	_ = app.View()
	if !app.commitsView.visualRowsValid || len(app.commitsView.commitToVisual) != total {
		t.Fatalf("expected cached visual rows for %d commits", total)
	}

	sidebarW, mainW, _, _, _ := app.layout()
	leftW, _ := app.commitsSplitWidths(mainW)
	scrollX := 1 + sidebarW + 1 + max(1, leftW/2)

	start := time.Now()
	for i := 0; i < 50; i++ {
		app.Update(tea.MouseMsg{X: scrollX, Y: 12, Button: tea.MouseButtonWheelDown})
		_ = app.View()
	}
	elapsed := time.Since(start)
	t.Logf("20,000 commits: 50 wheel scrolls + 50 full View() renders took %v (avg %v/frame)", elapsed, elapsed/50)
	budget := perfBudget()
	if elapsed >= budget {
		t.Fatalf("scrolling 20k commits was too slow: %v (want < %v)", elapsed, budget)
	}
}

// perfBudget returns the time budget for 50-frame render perf tests.
// Shared CI runners are noisy and several times slower than a dev machine,
// so the budget is relaxed when the CI environment variable is set.
func perfBudget() time.Duration {
	budget := 200 * time.Millisecond
	if raceDetectorEnabled {
		budget = 1000 * time.Millisecond
	}
	if os.Getenv("CI") != "" {
		budget *= 3
	}
	return budget
}

func TestPerfAllPanesFast(t *testing.T) {
	budget := perfBudget()

	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 160, Height: 48})

	// 1. ViewCommits with 20,000 commits
	const totalCommits = 20000
	commits := make([]git.Commit, totalCommits)
	now := time.Now()
	for i := 0; i < totalCommits; i++ {
		h := fmt.Sprintf("%040x", totalCommits-i)
		commits[i] = git.Commit{
			Hash: h, ShortHash: h[:8], Author: "Papership",
			Date: now.Add(-time.Duration(i) * time.Minute), RelativeDate: "1m",
			Subject: fmt.Sprintf("chore: commit #%d", i),
		}
	}
	app.commits = commits
	app.graphRows = git.BuildGraph(commits)
	app.invalidateCommitVisualRows()
	app.activeView = ViewCommits
	_ = app.View()
	t0 := time.Now()
	for i := 0; i < 50; i++ {
		app.Update(tea.MouseMsg{X: 50, Y: 12, Button: tea.MouseButtonWheelDown})
		_ = app.View()
	}
	commitsElapsed := time.Since(t0)
	t.Logf("ViewCommits (20k commits, 50 frames): %v (avg %v/frame)", commitsElapsed, commitsElapsed/50)
	if commitsElapsed >= budget {
		t.Fatalf("ViewCommits 50 frames too slow: %v (want < %v)", commitsElapsed, budget)
	}

	// 2. ViewLocalChanges with 1,000 changed files
	statusFiles := make([]git.FileChange, 1000)
	for i := 0; i < 1000; i++ {
		statusFiles[i] = git.FileChange{
			Path:       fmt.Sprintf("pkg/mod%d/file_%d.go", i/20, i),
			WorkStatus: "M",
			Unstaged:   true,
		}
	}
	app.statusFiles = statusFiles
	app.changesView.Expanded = map[string]bool{"pkg": true}
	for i := 0; i < 50; i++ {
		app.changesView.Expanded[fmt.Sprintf("pkg/mod%d", i)] = true
	}
	app.invalidateChangeRows()
	app.activeView = ViewLocalChanges
	_ = app.View()
	if app.changesView.Dirty || len(app.changesView.Rows) != 1051 {
		t.Fatalf("expected 1051 cached change tree rows, dirty=%v len=%d", app.changesView.Dirty, len(app.changesView.Rows))
	}
	t1 := time.Now()
	for i := 0; i < 50; i++ {
		app.Update(tea.MouseMsg{X: 45, Y: 12, Button: tea.MouseButtonWheelDown})
		_ = app.View()
	}
	changesElapsed := time.Since(t1)
	t.Logf("ViewLocalChanges (1k files, 50 frames): %v (avg %v/frame)", changesElapsed, changesElapsed/50)
	if changesElapsed >= budget {
		t.Fatalf("ViewLocalChanges 50 frames too slow: %v (want < %v)", changesElapsed, budget)
	}

	// 3. ViewFiles (no os.ReadDir re-run on cached frames)
	tmpRepo := t.TempDir()
	for i := 0; i < 50; i++ {
		_ = os.WriteFile(filepath.Join(tmpRepo, fmt.Sprintf("file_%02d.go", i)), []byte("package demo\n"), 0o644)
	}
	app.gitClient = git.NewClient(tmpRepo, "")
	app.invalidateFileExplorer()
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	_ = app.View()
	if app.filesView.Dirty || len(app.filesView.Entries) != 50 {
		t.Fatalf("expected 50 cached file entries, dirty=%v len=%d", app.filesView.Dirty, len(app.filesView.Entries))
	}
	// Create a new file on disk without invalidating; cached View() frames must NOT re-scan os.ReadDir
	_ = os.WriteFile(filepath.Join(tmpRepo, "new_unscanned.go"), []byte("package demo\n"), 0o644)
	t2 := time.Now()
	for i := 0; i < 50; i++ {
		_ = app.View()
	}
	filesElapsed := time.Since(t2)
	if len(app.filesView.Entries) != 50 {
		t.Fatalf("ViewFiles unexpectedly re-ran os.ReadDir during cached View() frames: entries=%d", len(app.filesView.Entries))
	}
	t.Logf("ViewFiles (50 cached frames): %v (avg %v/frame)", filesElapsed, filesElapsed/50)
	if filesElapsed >= budget {
		t.Fatalf("ViewFiles 50 frames too slow: %v (want < %v)", filesElapsed, budget)
	}

	// 4. ViewIssues with long markdown + image references (CommitVP cached)
	app.sidebar.Mode = sidebarModeGit
	app.repoInfo.GitHubOwner = "papership"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	longBody := strings.Repeat("This is a long issue paragraph describing layout details and performance benchmarks.\n\n", 40) +
		"![shot](https://example.com/shot.png)\n"
	app.issues = []github.Issue{
		{Number: 42, Title: "Benchmark issue detail", State: "open", Author: "papership", Body: longBody, HTMLURL: "https://github.com/papership/sparklegit/issues/42"},
	}
	app.activeView = ViewIssues
	_ = app.View()
	if !app.detail.lastGHVPValid || app.detail.lastGHVPNumber != 42 {
		t.Fatalf("expected cached GH detail CommitVP, valid=%v num=%d", app.detail.lastGHVPValid, app.detail.lastGHVPNumber)
	}
	t3 := time.Now()
	for i := 0; i < 50; i++ {
		app.Update(tea.MouseMsg{X: 120, Y: 12, Button: tea.MouseButtonWheelDown})
		_ = app.View()
	}
	issuesElapsed := time.Since(t3)
	t.Logf("ViewIssues (50 frames): %v (avg %v/frame)", issuesElapsed, issuesElapsed/50)
	if issuesElapsed >= budget {
		t.Fatalf("ViewIssues 50 frames too slow: %v (want < %v)", issuesElapsed, budget)
	}
}

func TestOpenCommitCheckoutConfirm(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	app.commits = []git.Commit{
		{
			Hash:      "1111111111111111111111111111111111111111",
			ShortHash: "1111111",
			Subject:   "head and feature branch",
			Refs: []git.Ref{
				{Name: "main", Type: "branch", IsHead: true},
				{Name: "feature/login", Type: "branch", IsHead: false},
			},
		},
		{
			Hash:      "2222222222222222222222222222222222222222",
			ShortHash: "2222222",
			Subject:   "plain commit without non-head branch",
			Refs: []git.Ref{
				{Name: "origin/main", Type: "remote", IsHead: false},
				{Name: "v1.0.0", Type: "tag", IsHead: false},
			},
		},
	}

	app.openCommitCheckoutConfirm(app.commits[0])
	if app.modal.Kind != ModalConfirm {
		t.Fatalf("expected ModalConfirm, got %v", app.modal.Kind)
	}
	if app.modal.Confirm.Action != "checkout" || app.modal.Confirm.Payload != "feature/login" {
		t.Fatalf("unexpected Confirm target: action=%q payload=%q", app.modal.Confirm.Action, app.modal.Confirm.Payload)
	}
	app.closeModal()

	app.statusFiles = []git.FileChange{{Path: "dirty.go", WorkStatus: "M", Unstaged: true}}
	app.openCommitCheckoutConfirm(app.commits[1])
	if app.modal.Kind != ModalConfirm {
		t.Fatalf("expected ModalConfirm for detached commit, got %v", app.modal.Kind)
	}
	if app.modal.Confirm.Action != "checkout" || app.modal.Confirm.Payload != "2222222222222222222222222222222222222222" {
		t.Fatalf("unexpected detached checkout payload: action=%q payload=%q", app.modal.Confirm.Action, app.modal.Confirm.Payload)
	}
	if !app.modal.Confirm.Danger {
		t.Fatalf("expected Danger=true when working tree is dirty")
	}
	if !strings.Contains(app.modal.Confirm.Message, "2222222") || !strings.Contains(app.modal.Confirm.Message, "detached HEAD") {
		t.Fatalf("expected ShortHash + detached HEAD note in confirm message, got: %q", app.modal.Confirm.Message)
	}
	if !strings.Contains(app.modal.Confirm.Message, "1") {
		t.Fatalf("expected dirty warning count in confirm message, got: %q", app.modal.Confirm.Message)
	}
}

func TestSettingsSubModalBackNavigation(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	app.themes = LoadThemes()
	if len(app.themes) < 2 {
		t.Fatalf("expected >= 2 themes")
	}
	origTheme := app.theme.Name

	hasModalHit := func(id string) (modalHit, bool) {
		for _, h := range app.modal.RelHits {
			if h.ID == id {
				return h, true
			}
		}
		return modalHit{}, false
	}

	// 1. Direct shortcuts set ReturnToSettings = false and omit modal:back
	for _, k := range []string{"T", "G", "L"} {
		app.closeModal()
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		if app.modal.ReturnToSettings {
			t.Fatalf("direct shortcut %q should have ReturnToSettings=false", k)
		}
		_ = app.View()
		if _, ok := hasModalHit("modal:back"); ok {
			t.Fatalf("direct shortcut %q should not render modal:back", k)
		}
		app.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if app.modal.Kind != ModalNone {
			t.Fatalf("Esc from direct modal %q should close completely, got %v", k, app.modal.Kind)
		}
	}

	// 2. Open each of the 4 sub-modals from ModalSettings and verify back navigation
	subRows := []struct {
		row  int
		kind modalKind
	}{
		{1, ModalThemePicker},
		{3, ModalLangPicker},
		{4, ModalGitHubAuth},
		{5, ModalAgentPicker},
		{6, ModalQuickLaunch},
		{10, ModalLicenses},
	}

	for _, sr := range subRows {
		app.openSettingsModal()
		app.activateSettingsRow(sr.row)
		if app.modal.Kind != sr.kind || !app.modal.ReturnToSettings {
			t.Fatalf("row %d: kind=%v return=%v, want kind=%v return=true", sr.row, app.modal.Kind, app.modal.ReturnToSettings, sr.kind)
		}
		out := ansi.Strip(app.View())
		if !strings.Contains(out, "←") {
			t.Fatalf("row %d (%v): expected ← back button in modal header", sr.row, sr.kind)
		}
		backHit, ok := hasModalHit("modal:back")
		if !ok {
			t.Fatalf("row %d (%v): expected modal:back hit region", sr.row, sr.kind)
		}

		// Clicking ← returns to ModalSettings
		app.Update(tea.MouseMsg{
			X:      app.modal.ContentX + backHit.X1,
			Y:      app.modal.ContentY + backHit.Y,
			Action: tea.MouseActionPress,
			Button: tea.MouseButtonLeft,
		})
		if app.modal.Kind != ModalSettings || app.modal.ReturnToSettings {
			t.Fatalf("clicking ← on row %d should return to ModalSettings (kind=%v, return=%v)", sr.row, app.modal.Kind, app.modal.ReturnToSettings)
		}

		// Re-open and test Esc returning to ModalSettings
		app.activateSettingsRow(sr.row)
		app.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if app.modal.Kind != ModalSettings {
			t.Fatalf("Esc on row %d should return to ModalSettings, got %v", sr.row, app.modal.Kind)
		}
	}

	// 3. Theme preview revert on Cancel/Esc vs persist on Apply, plus top-right ✕ closing completely
	app.openSettingsModal()
	app.activateSettingsRow(1) // ThemePicker
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.theme.Name == origTheme {
		// Ensure we moved to a different theme if orig was index 0
		app.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	_ = app.View()
	// Esc reverts preview and returns to ModalSettings
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalSettings || app.theme.Name != origTheme {
		t.Fatalf("Esc from ThemePicker should revert to %q and return to Settings (got theme=%q kind=%v)", origTheme, app.theme.Name, app.modal.Kind)
	}

	// Clicking top-right ✕ closes all the way to ModalNone
	app.activateSettingsRow(1)
	_ = app.View()
	closeHit, ok := hasModalHit("modal:close")
	if !ok {
		t.Fatalf("expected modal:close hit region")
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + closeHit.X1,
		Y:      app.modal.ContentY + closeHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalNone {
		t.Fatalf("clicking top-right ✕ should close completely to ModalNone, got %v", app.modal.Kind)
	}

	// Backdrop click also closes completely to ModalNone
	app.openSettingsModal()
	app.activateSettingsRow(3) // LangPicker
	_ = app.View()
	app.Update(tea.MouseMsg{X: 0, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalNone {
		t.Fatalf("clicking modal backdrop should close completely to ModalNone, got %v", app.modal.Kind)
	}

	// Apply returns to ModalSettings
	app.openSettingsModal()
	app.activateSettingsRow(5) // AgentPicker
	_ = app.View()
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.modal.Kind != ModalSettings {
		t.Fatalf("applying AgentPicker from Settings should return to ModalSettings, got %v", app.modal.Kind)
	}

	// switchGitHubAuthTab cancels active auth polling & clears DeviceCode
	app.openGitHubAuthModal()
	cancelled := false
	prevGen := app.authGen
	app.modal.AuthPolling = true
	app.modal.AuthCancel = func() { cancelled = true }
	app.modal.DeviceCode = &github.DeviceCodeResponse{UserCode: "ABCD-1234"}
	app.switchGitHubAuthTab(0)
	if !cancelled || app.authGen != prevGen+1 || app.modal.AuthPolling || app.modal.DeviceCode != nil {
		t.Fatalf("switchGitHubAuthTab should cancel auth flow and reset polling/deviceCode (cancelled=%v gen=%d->%d polling=%v)",
			cancelled, prevGen, app.authGen, app.modal.AuthPolling)
	}
}

func TestCommitComposerAmendAutoFillAndClear(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewLocalChanges
	app.commits = []git.Commit{
		{
			Hash:    "aaaa1111bbbb2222",
			Subject: "feat: initial login flow",
			Body:    "Added OAuth token refresh\n\nSigned-off-by: dev",
			Refs:    []git.Ref{{Name: "main", Type: "branch", IsHead: true}},
		},
	}
	app.statusFiles = []git.FileChange{{Path: "main.go", WorkStatus: "M", Unstaged: true}}
	app.invalidateChangeRows()

	// Korean localization: "직전 커밋 수정" + "비우기", NO stray "Tab" hint
	app.SetLanguage("ko")
	koOut := ansi.Strip(app.View())
	if !strings.Contains(koOut, "직전 커밋 수정") || !strings.Contains(koOut, "비우기") {
		t.Fatalf("expected Korean Amend and Clear labels in LocalChanges view")
	}
	for _, ln := range strings.Split(koOut, "\n") {
		if strings.Contains(ln, "직전 커밋 수정") && strings.Contains(ln, "Tab") {
			t.Fatalf("stray Tab hint should not appear next to Amend checkbox: %q", ln)
		}
	}

	// English localization + button geometry
	app.SetLanguage("en")
	enOut := ansi.Strip(app.View())
	if !strings.Contains(enOut, "Amend") || !strings.Contains(enOut, "Clear") {
		t.Fatalf("expected English Amend and Clear labels in LocalChanges view")
	}
	if app.changesView.ClearBtnW <= 0 || app.changesView.ClearBtnX+app.changesView.ClearBtnW != app.changesView.AIBtnX {
		t.Fatalf("expected Clear button joined directly to the left of AI button: clear=[%d,+%d) ai=%d",
			app.changesView.ClearBtnX, app.changesView.ClearBtnW, app.changesView.AIBtnX)
	}

	// Toggle Amend ON via Alt+A when Subject & Body are empty -> auto-populates HEAD commit message
	app.focus = FocusDetail
	app.changesView.SubFocus = changesFocusSubject
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a"), Alt: true})
	if !app.changesView.Amend {
		t.Fatalf("expected Amend=true after Alt+A")
	}
	if app.changesView.Subject.Value() != "feat: initial login flow" {
		t.Fatalf("expected Subject auto-populated from HEAD, got %q", app.changesView.Subject.Value())
	}
	if !strings.Contains(app.changesView.Body.Value(), "Added OAuth token refresh") {
		t.Fatalf("expected Body auto-populated from HEAD, got %q", app.changesView.Body.Value())
	}

	// Clicking Clear resets Subject, Body, and Amend = false
	_, mainW, _, topH, _ := app.layout()
	rightStartX := 1
	if app.sidebarVisible {
		rightStartX += app.sidebarWidth + 1
	}
	_ = mainW
	clearScreenX := rightStartX + app.changesView.ClearBtnX
	clearScreenY := 6 + topH + 1 + 2 + app.changesView.ClearBtnY
	app.Update(tea.MouseMsg{X: clearScreenX, Y: clearScreenY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.changesView.Amend || app.changesView.Subject.Value() != "" || app.changesView.Body.Value() != "" {
		t.Fatalf("expected Clear button to empty Subject/Body and reset Amend (amend=%v subj=%q body=%q)",
			app.changesView.Amend, app.changesView.Subject.Value(), app.changesView.Body.Value())
	}

	// If user already typed custom text, toggling Amend ON does not overwrite it
	app.changesView.Subject.SetValue("custom wip")
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a"), Alt: true})
	if !app.changesView.Amend || app.changesView.Subject.Value() != "custom wip" {
		t.Fatalf("toggling Amend ON should preserve existing Subject text, got %q", app.changesView.Subject.Value())
	}
}

func TestCompactTagsModeAndTightCommitMetrics(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	// 1. Tightened Author/Date column metrics (4-col initial badge + 6-col date + 2-col right reserve)
	contentW, mainColW, authorW, dateW := commitsPaneMetrics(90)
	if contentW != 88 || authorW != 4 || dateW != 6 || mainColW != 75 {
		t.Fatalf("unexpected commitsPaneMetrics(90): content=%d main=%d author=%d date=%d", contentW, mainColW, authorW, dateW)
	}
	_, mainNarrow, authorNarrow, dateNarrow := commitsPaneMetrics(70)
	if authorNarrow != 4 || dateNarrow != 6 || mainNarrow != 55 {
		t.Fatalf("unexpected commitsPaneMetrics(70): main=%d author=%d date=%d", mainNarrow, authorNarrow, dateNarrow)
	}

	// 2. CompactTags default ON: no IsTagRow, renders ◇ pill, clicking opens tag dropdown
	app := makeTestApp()
	if !app.compactTags {
		t.Fatalf("expected compactTags=true by default")
	}
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.commits = []git.Commit{
		{
			Hash:      "11111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			ShortHash: "11111111",
			Author:    "Papership",
			Date:      time.Now().Add(-24 * time.Hour),
			Subject:   "chore(ui-sface): 0.103.0 판 올림",
			Refs: []git.Ref{
				{Name: "ui-v3.122.0", Type: "tag"},
				{Name: "ui-sface-v0.103.0", Type: "tag"},
			},
		},
	}
	app.graphRows = git.BuildGraph(app.commits)
	app.invalidateCommitVisualRows()
	out := ansi.Strip(app.View())
	if !strings.Contains(out, " ◇ ") {
		t.Fatalf("expected compact tag pill ' ◇ ' in commits view")
	}
	if strings.Contains(out, "ui-sface-v0.103.0") {
		t.Fatalf("compact tag mode should not render full tag names inline/sub-row")
	}
	for _, vr := range app.commitsView.VisualRows {
		if vr.IsTagRow {
			t.Fatalf("compact tag mode must not emit IsTagRow, got %+v", vr)
		}
	}
	if len(app.commitsView.TagOverflowHits) != 1 {
		t.Fatalf("expected 1 TagOverflowHit for compact tag pill, got %d", len(app.commitsView.TagOverflowHits))
	}
	hit := app.commitsView.TagOverflowHits[0]
	if len(hit.Tags) != 2 || hit.Tags[0] != "ui-v3.122.0" || hit.Tags[1] != "ui-sface-v0.103.0" {
		t.Fatalf("unexpected tag hit payload: %+v", hit.Tags)
	}

	// Click on compact tag pill opens floating tag dropdown
	sidebarW, _, _, _, _ := app.layout()
	clickX := 1 + sidebarW + 1 + hit.X1
	clickY := 6 + hit.Y
	app.Update(tea.MouseMsg{X: clickX, Y: clickY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected tag dropdown context menu with 2 tags, open=%v items=%d", app.contextMenu.Open, len(app.contextMenu.Items))
	}
	app.closeContextMenu()

	// 3. ModalSettings toggle row 7 persists CompactTags=false and shows full tag names
	app.openSettingsModal()
	settingsOut := ansi.Strip(app.View())
	if !strings.Contains(settingsOut, "태그 작게 보기") {
		t.Fatalf("expected '태그 작게 보기' row in Korean settings modal")
	}
	app.activateSettingsRow(8)
	if app.compactTags || app.cfg.CompactTags {
		t.Fatalf("expected CompactTags toggled OFF")
	}
	app.closeModal()
	fullOut := ansi.Strip(app.View())
	if !strings.Contains(fullOut, "ui-v3.122.0") {
		t.Fatalf("expected full tag name rendered after toggling CompactTags OFF")
	}
}

func TestSidebarSyncBarAndDetailStatsMetadata(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.commitFiles = []git.CommitFile{
		{Path: "a.go", Status: "M", Additions: 12, Deletions: 3},
		{Path: "b.go", Status: "A", Additions: 237, Deletions: 0},
	}
	out := ansi.Strip(app.View())

	// 1. Top toolbar has no fetch/pull/push hits; sidebar sync bar has all 3 at row 0
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "fetch" || h.ID == "pull" || h.ID == "push" {
			t.Fatalf("sync button %q should be moved out of top toolbar", h.ID)
		}
	}
	if len(app.sidebar.SyncHits) != 3 {
		t.Fatalf("expected 3 sidebar SyncHits, got %d", len(app.sidebar.SyncHits))
	}
	if !strings.Contains(out, "↓ "+app.tr.BtnFetch) || !strings.Contains(out, "↙ "+app.tr.BtnPull) || !strings.Contains(out, "↗ "+app.tr.BtnPush) {
		t.Fatalf("expected Fetch/Pull/Push sync bar in sidebar:\n%s", out)
	}

	// Clicking sb:push inside the 3-row rounded sync box (Y=7) opens Push modal
	pushHit := app.sidebar.SyncHits[2]
	app.Update(tea.MouseMsg{X: 1 + pushHit.X1, Y: 7, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalPush {
		t.Fatalf("clicking sidebar Push should open ModalPush, got %v", app.modal.Kind)
	}
	app.closeModal()

	// Clicking seg:files at row SegY (Y=10) switches sidebar to Files mode
	var filesHit hitRegion
	for _, h := range app.sidebar.SegHits {
		if h.ID == "seg:files" {
			filesHit = h
		}
	}
	app.Update(tea.MouseMsg{X: 1 + filesHit.X1, Y: 6 + app.sidebar.SegY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.sidebar.Mode != sidebarModeFiles {
		t.Fatalf("clicking seg:files at row %d should switch to sidebarModeFiles, got %v", app.sidebar.SegY, app.sidebar.Mode)
	}
	_ = app.View()
	// Switch back to Git mode / ViewCommits before testing DetailTabCommit click
	var gitHit hitRegion
	for _, h := range app.sidebar.SegHits {
		if h.ID == "seg:git" {
			gitHit = h
		}
	}
	app.Update(tea.MouseMsg{X: 1 + gitHit.X1, Y: 6 + app.sidebar.SegY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.sidebar.Mode != sidebarModeGit || app.activeView != ViewCommits {
		t.Fatalf("clicking seg:git should restore sidebarModeGit/ViewCommits, got mode=%v view=%v", app.sidebar.Mode, app.activeView)
	}
	_ = app.View()

	// 2. DetailTabCommit renders clickable Stats row in top metadata block beneath Parents
	if app.detail.CommitStatsLineIdx < 0 || app.detail.CommitStatsLineIdx > 5 {
		t.Fatalf("expected CommitStatsLineIdx in top metadata block (0..5), got %d", app.detail.CommitStatsLineIdx)
	}
	if !strings.Contains(out, "변경:") || !strings.Contains(out, "+249") {
		t.Fatalf("expected localized stats metadata row with +249 in DetailTabCommit")
	}
	sidebarW, mainW, _, _, _ := app.layout()
	leftW, _ := app.commitsSplitWidths(mainW)
	detailClickX := 1 + sidebarW + 1 + leftW + 1 + 4
	detailStatsY := 6 + 2 + app.detail.CommitStatsLineIdx
	app.Update(tea.MouseMsg{X: detailClickX, Y: detailStatsY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detail.ActiveTab != DetailTabChangedFiles {
		t.Fatalf("clicking top metadata stats row should switch to DetailTabChangedFiles, got %v", app.detail.ActiveTab)
	}
}

func TestCIIconSelectionBgAndHoverTooltip(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.focus = FocusMain
	app.commitsView.Cursor = 0
	app.commitChecks[app.commits[0].Hash] = &github.CheckSummary{
		State:   "failure",
		Total:   3,
		Success: 2,
		Failure: 1,
		Checks: []github.CheckRun{
			{Name: "build", Conclusion: "success"},
			{Name: "lint", Conclusion: "success"},
			{Name: "test", Conclusion: "failure"},
		},
	}
	_ = app.View()

	if len(app.commitsView.CIHits) != 1 {
		t.Fatalf("expected 1 CIHits entry, got %d", len(app.commitsView.CIHits))
	}
	h := app.commitsView.CIHits[0]
	if h.CommitIdx != 0 {
		t.Fatalf("expected CIHit on commit 0, got %d", h.CommitIdx)
	}

	// Selected row CI icon must carry selection background styling (differs from unselected)
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	selIcon := ciIndicator("failure", ColorSelectionDim, true)
	unselIcon := ciIndicator("failure", ColorBg, false)
	lipgloss.SetColorProfile(prevProfile)
	if selIcon == unselIcon {
		t.Fatalf("expected selected CI indicator to include selection background styling")
	}

	// Hovering over CI icon activates tooltip with failure summary
	sidebarW, _, _, _, _ := app.layout()
	hoverX := 1 + sidebarW + 1 + h.X1
	hoverY := 6 + h.Y
	app.Update(tea.MouseMsg{X: hoverX, Y: hoverY, Action: tea.MouseActionMotion})
	if !app.hoverTooltip.Active {
		t.Fatalf("expected hoverTooltip.Active=true when hovering CI icon")
	}
	if !strings.Contains(app.hoverTooltip.Text, "CI 실패 (1/3): test") {
		t.Fatalf("unexpected CI tooltip text: %q", app.hoverTooltip.Text)
	}
	rendered := ansi.Strip(app.View())
	if !strings.Contains(rendered, "CI 실패 (1/3): test") {
		t.Fatalf("expected rendered view to include CI hover tooltip")
	}

	// Moving mouse away clears tooltip
	app.Update(tea.MouseMsg{X: hoverX + 20, Y: hoverY, Action: tea.MouseActionMotion})
	if app.hoverTooltip.Active {
		t.Fatalf("expected hoverTooltip to clear when moving away from CI icon")
	}
}

func TestInvertedRoundedCenterRepoTab(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	out := ansi.Strip(app.View())
	lines := strings.Split(out, "\n")
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 top lines, got %d", len(lines))
	}
	x1 := app.toolbar.CenterPillX1
	x2 := app.toolbar.CenterPillX2
	if x1 <= 0 || x2 <= x1 {
		t.Fatalf("expected valid CenterPillX1/X2, got %d..%d", x1, x2)
	}
	col1 := 1 + x1
	col2 := 1 + x2
	if ansi.Cut(lines[0], col1, col1+1) != "┬" || ansi.Cut(lines[0], col2, col2+1) != "┬" {
		t.Fatalf("expected '┬' junctions on top border at cols %d,%d, got %q", col1, col2, lines[0])
	}
	if ansi.Cut(lines[1], col1, col1+1) != "│" || ansi.Cut(lines[1], col2, col2+1) != "│" {
		t.Fatalf("expected '│' walls on toolbar row at cols %d,%d, got %q", col1, col2, lines[1])
	}
	if ansi.Cut(lines[2], col1, col1+1) != "╰" || ansi.Cut(lines[2], col2, col2+1) != "╯" {
		t.Fatalf("expected '╰'/'╯' bottom corners on gap row at cols %d,%d, got %q", col1, col2, lines[2])
	}

	// Verify CJK-aware word wrap in renderCommitDetailTab for long Subject and Body
	app.commits[0].Subject = "아주 긴 한글 커밋 제목이 오른쪽 경계에서 잘리지 않고 깔끔하게 여러 줄로 자동 줄바꿈되는지 확인하는 테스트 문장입니다"
	app.commits[0].Body = "두 번째 줄 본문도 마찬가지로 화면 너비를 초과할 때 CJK 문자를 포함하여 자연스럽게 줄바꿈되어야 합니다 ENDMARKER"
	app.detail.lastCommitVPValid = false
	detailOut := ansi.Strip(app.renderCommitDetailTab(36, 16))
	if !strings.Contains(detailOut, "테스트 문장입니다") || !strings.Contains(detailOut, "ENDMARKER") {
		t.Fatalf("expected wrapped commit subject and body to preserve full text without clipping:\n%s", detailOut)
	}
}

func TestWordWrapSettingToolbarBrandAndGHHeaders(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	if !app.wordWrap {
		t.Fatalf("expected wordWrap=true by default")
	}

	// 1. Bottom-left status bar brand+version badge (removed from top toolbar)
	out := ansi.Strip(app.View())
	lines := strings.Split(out, "\n")
	if len(lines) < 3 {
		t.Fatalf("expected rendered view lines, got %d", len(lines))
	}
	if strings.Contains(lines[1], "✦ SparkleGit "+AppVersion) {
		t.Fatalf("did not expect brand+version badge in top toolbar row: %q", lines[1])
	}
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "open_sparklegit_gh" {
			t.Fatalf("did not expect open_sparklegit_gh hit region in ToolbarHits")
		}
	}
	statusLine := lines[len(lines)-1]
	brandText := "✦ SparkleGit " + AppVersion
	brandIdx := strings.Index(statusLine, brandText)
	dotIdx := strings.Index(statusLine, "●")
	if brandIdx < 0 || dotIdx < 0 || brandIdx >= dotIdx {
		t.Fatalf("expected %q before '●' in bottom status bar, got %q", brandText, statusLine)
	}
	if app.toolbar.StatusBrandX1 != 1 || app.toolbar.StatusBrandX2 <= app.toolbar.StatusBrandX1 {
		t.Fatalf("unexpected StatusBrandX1/X2: %d..%d", app.toolbar.StatusBrandX1, app.toolbar.StatusBrandX2)
	}
	if got := ansi.Cut(statusLine, app.toolbar.StatusBrandX1, app.toolbar.StatusBrandX2); got != brandText {
		t.Fatalf("expected status brand slice %q, got %q", brandText, got)
	}
	// Narrow width (< 48) omits brand prefix and resets StatusBrandX1/X2
	app.Update(tea.WindowSizeMsg{Width: 44, Height: 32})
	narrowOut := ansi.Strip(app.View())
	if strings.Contains(narrowOut, brandText) {
		t.Fatalf("did not expect brand prefix at narrow width 44")
	}
	if app.toolbar.StatusBrandX1 != -1 || app.toolbar.StatusBrandX2 != -1 {
		t.Fatalf("expected StatusBrandX1/X2 reset to -1 at narrow width, got %d..%d", app.toolbar.StatusBrandX1, app.toolbar.StatusBrandX2)
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})

	// 2. colorizeDiff + file preview + SideBySideDiff wrap vs truncate
	longDiff := "diff --git a/a.go b/a.go\n@@ -1,1 +1,1 @@\n-아주 긴 한글 삭제 라인이 여러 줄로 줄바꿈되어야 합니다 OLDEND\n+아주 긴 한글 추가 라인이 여러 줄로 줄바꿈되어야 합니다 NEWEND\n"
	wrappedDiff := ansi.Strip(colorizeDiff(longDiff, 36, true))
	if !strings.Contains(wrappedDiff, "OLDEND") || !strings.Contains(wrappedDiff, "NEWEND") {
		t.Fatalf("expected wrapped colorizeDiff to keep full line ends:\n%s", wrappedDiff)
	}
	truncDiff := ansi.Strip(colorizeDiff(longDiff, 36, false))
	if strings.Contains(truncDiff, "NEWEND") {
		t.Fatalf("expected wordWrap=false colorizeDiff to truncate long lines:\n%s", truncDiff)
	}

	longPreview := "한글 소스 코드가 긴 경우 오른쪽에서 잘리지 않고 줄바꿈되어 끝까지 보여야 합니다 PREVEND"
	wrappedPrev := ansi.Strip(formatFilePreviewContent(longPreview, "", false, 40, true))
	if !strings.Contains(wrappedPrev, "PREVEND") {
		t.Fatalf("expected wrapped file preview to preserve PREVEND:\n%s", wrappedPrev)
	}
	truncPrev := ansi.Strip(formatFilePreviewContent(longPreview, "", false, 40, false))
	if strings.Contains(truncPrev, "PREVEND") {
		t.Fatalf("expected wordWrap=false file preview to truncate PREVEND:\n%s", truncPrev)
	}

	app.openSideBySideDiffModal("a.go", longDiff)
	sbsOut := ansi.Strip(app.View())
	if !strings.Contains(sbsOut, "NEWEND") || app.modal.SBSDiff.TotalVisRows <= len(app.modal.SBSDiff.Lines) {
		t.Fatalf("expected SideBySideDiff modal to wrap long lines (TotalVisRows=%d, Lines=%d):\n%s",
			app.modal.SBSDiff.TotalVisRows, len(app.modal.SBSDiff.Lines), sbsOut)
	}
	app.closeModal()

	// 3. Settings row 9 Word Wrap toggle
	app.openSettingsModal()
	settingsOut := ansi.Strip(app.View())
	if !strings.Contains(settingsOut, "자동 줄바꿈") {
		t.Fatalf("expected '자동 줄바꿈' row in Settings modal")
	}
	if !strings.Contains(settingsOut, "기본 폴더") || !strings.Contains(settingsOut, "Auto ›") {
		t.Fatalf("expected '기본 폴더' row and concise 'Auto ›' in Settings modal:\n%s", settingsOut)
	}
	app.activateSettingsRow(9)
	if app.wordWrap || app.cfg.WordWrap {
		t.Fatalf("expected WordWrap toggled OFF")
	}
	app.closeModal()

	// 4. Clean Issues & PRs headers (+ 새로 만들기 & ↻) + responsive collapse + compact relative time
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{
		{Number: 12, Title: "Clean header test", State: "open", Author: "papership", UpdatedAt: time.Now().Add(-3 * time.Hour)},
	}
	app.activeView = ViewIssues
	narrowIssOut := ansi.Strip(app.View())
	if !strings.Contains(narrowIssOut, "+") || !strings.Contains(narrowIssOut, "↻") {
		t.Fatalf("expected responsive '+' and '↻' in narrow Issues header:\n%s", narrowIssOut)
	}

	app.width = 160
	issOut := ansi.Strip(app.View())
	if !strings.Contains(issOut, "+ 새로 만들기") || !strings.Contains(issOut, "↻") {
		t.Fatalf("expected '+ 새로 만들기' and '↻' in wide Issues header:\n%s", issOut)
	}
	if strings.Contains(issOut, "[n] 새로") {
		t.Fatalf("did not expect old '[n] 새로' hint in Issues header")
	}
	if len(app.issuesView.HeaderHits) != 4 {
		t.Fatalf("expected 4 Issues header hits (state, label, new, refresh), got %d", len(app.issuesView.HeaderHits))
	}
	sidebarW, _, _, _, _ := app.layout()
	var newHit hitRegion
	for _, h := range app.issuesView.HeaderHits {
		if h.ID == "issue:new" {
			newHit = h
			break
		}
	}
	app.Update(tea.MouseMsg{X: 1 + sidebarW + 1 + newHit.X1, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalCreateIssue {
		t.Fatalf("clicking '+ 새로 만들기' in Issues header should open ModalCreateIssue, got %v", app.modal.Kind)
	}
	app.closeModal()
}

func TestMarkdownRendererCommentsEditAndClickableURLs(t *testing.T) {
	md := "# Title\n**bold** and `code` and [docs](https://example.com/docs)\n\n" +
		"- [ ] todo item\n- [x] done item\n> quote line\n\n" +
		"```go\nfmt.Println(1)\n```\n\n" +
		"![shot](https://example.com/shot.png)\n<img alt=\"banner\" src=\"https://example.com/banner.png\" />"
	lines := renderMarkdownLines(md, 60, true)
	var plainLines []string
	foundLink, foundImg1, foundImg2 := false, false, false
	for _, ml := range lines {
		st := ansi.Strip(ml.Text)
		plainLines = append(plainLines, st)
		if ml.URL == "https://example.com/docs" && strings.Contains(st, "docs ↗") {
			foundLink = true
		}
		if ml.URL == "https://example.com/shot.png" && strings.Contains(st, "◫ shot ↗") {
			foundImg1 = true
		}
		if ml.URL == "https://example.com/banner.png" && strings.Contains(st, "◫ banner ↗") {
			foundImg2 = true
		}
	}
	joined := strings.Join(plainLines, "\n")
	if strings.Contains(joined, "https://example.com/shot.png") || strings.Contains(joined, "<img") {
		t.Fatalf("expected markdown image chips without raw URL/HTML:\n%s", joined)
	}
	if !foundLink || !foundImg1 || !foundImg2 {
		t.Fatalf("expected clickable link & image URLs recorded (link=%v img1=%v img2=%v):\n%s", foundLink, foundImg1, foundImg2, joined)
	}
	if !strings.Contains(joined, "☐ todo item") || !strings.Contains(joined, "☑ done item") || !strings.Contains(joined, "▎ quote line") {
		t.Fatalf("expected rendered lists and blockquotes:\n%s", joined)
	}

	app := makeTestApp()
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{
		{
			Number:    42,
			Title:     "Clickable detail",
			State:     "open",
			Author:    "papership",
			HTMLURL:   "https://github.com/lawnect/sparklegit/issues/42",
			Body:      "See [spec](https://example.com/spec)",
			UpdatedAt: time.Now().Add(-1 * time.Hour),
		},
	}
	app.activeView = ViewIssues
	app.Update(ghCommentsLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		number:   42,
		comments: []github.Comment{
			{ID: 1, Author: "alice", Body: "Looks good **now**!", HTMLURL: "https://github.com/lawnect/sparklegit/issues/42#issuecomment-1", CreatedAt: time.Now().Add(-10 * time.Minute)},
		},
	})
	view := ansi.Strip(app.View())
	if !strings.Contains(view, "✎ 편집") || !strings.Contains(view, "+ 댓글") || !strings.Contains(view, "Looks good now!") {
		t.Fatalf("expected GH detail header edit button, bottom '+ 댓글' button, and rendered comment:\n%s", view)
	}
	if strings.Contains(view, "💬") {
		t.Fatalf("did not expect emoji '💬' in GH detail view:\n%s", view)
	}

	// Verify title ↗ hit exists (and [o] 열기 pill was removed)
	hasOpenTitleHit := false
	for _, h := range app.detail.GHHeaderHits {
		if h.ID == "gh:open_item" {
			hasOpenTitleHit = true
		}
	}
	if !hasOpenTitleHit {
		t.Fatalf("expected gh:open_item hit region on detail title")
	}

	// Open docked inline comment composer via 'c' and test ghCommentCreatedMsg
	app.focus = FocusMain
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if !app.ghInlineCommentOpen || app.ghInlineCommentTarget != 42 || app.focus != FocusGHComment {
		t.Fatalf("expected inline comment composer for #42 focused, got open=%v target=%d focus=%v", app.ghInlineCommentOpen, app.ghInlineCommentTarget, app.focus)
	}
	app.Update(ghCommentCreatedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		number:   42,
		comment:  &github.Comment{ID: 2, Author: "bob", Body: "Second comment", CreatedAt: time.Now()},
	})
	if app.ghInlineCommentOpen || len(app.ghComments[42]) != 2 {
		t.Fatalf("expected inline comment composer closed and 2 comments after ghCommentCreatedMsg, got open=%v len=%d", app.ghInlineCommentOpen, len(app.ghComments[42]))
	}

	// Open ModalEditGHItem via 'E' and test ghItemUpdatedMsg
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'E'}})
	if app.modal.Kind != ModalEditGHItem || app.modal.EditTitleInput.Value() != "Clickable detail" {
		t.Fatalf("expected ModalEditGHItem pre-populated, got %v title=%q", app.modal.Kind, app.modal.EditTitleInput.Value())
	}
	app.Update(ghItemUpdatedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		number:   42,
		isPR:     false,
		issue:    &github.Issue{Number: 42, Title: "Updated title", Body: "New body"},
	})
	if app.modal.Kind != ModalNone || app.issues[0].Title != "Updated title" {
		t.Fatalf("expected updated issue title, got kind=%v title=%q", app.modal.Kind, app.issues[0].Title)
	}
}

func TestCreateTagHoverDropdownSidebarTagFilterAndStateMenu(t *testing.T) {
	app := makeTestApp()
	app.tags = []git.Tag{
		{Name: "v1.0.0", Hash: "abc1234"},
		{Name: "release-2026", Hash: "def5678"},
	}
	app.commits[0].Refs = []git.Ref{
		{Name: "v1.0.0", Type: "tag"},
		{Name: "v1.0.1", Type: "tag"},
	}
	app.invalidateCommitVisualRows()
	_ = app.View()

	// 1. Sidebar Tag Filter only appears on Tags tab (RefsBotTab == 0) and filters in-memory
	tagView := ansi.Strip(app.View())
	if !strings.Contains(tagView, "태그 검색...") {
		t.Fatalf("expected '태그 검색...' box on Tags tab:\n%s", tagView)
	}
	app.sidebar.Filter.SetValue("release")
	app.invalidateSidebarItems()
	app.rebuildSidebarItems()
	if len(app.sidebar.BotItems) != 1 || app.sidebar.BotItems[0].Value != "release-2026" {
		t.Fatalf("expected live tag filter to narrow BotItems to release-2026, got %+v", app.sidebar.BotItems)
	}
	app.sidebar.RefsBotTab = 1
	app.invalidateSidebarItems()
	stashView := ansi.Strip(app.View())
	if strings.Contains(stashView, "태그 검색...") {
		t.Fatalf("did not expect tag filter box on Stashes tab:\n%s", stashView)
	}
	app.sidebar.RefsBotTab = 0
	app.sidebar.Filter.SetValue("")
	app.invalidateSidebarItems()

	// 2. Create Tag modal via sidebar 'tag:add' & default TagPushRemote == false
	_ = app.View()
	var tagAddHit hitRegion
	for _, h := range app.sidebar.BotTabHits {
		if h.ID == "tag:add" {
			tagAddHit = h
			break
		}
	}
	if tagAddHit.ID == "" {
		t.Fatalf("expected tag:add hit region on Tags tab header")
	}
	app.Update(tea.MouseMsg{X: 1 + tagAddHit.X1, Y: 6 + app.sidebar.BotTabY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalCreateTag || app.modal.TagPushRemote {
		t.Fatalf("expected ModalCreateTag with TagPushRemote=false, got kind=%v push=%v", app.modal.Kind, app.modal.TagPushRemote)
	}
	app.handleModalAction("tag:toggle_push")
	if !app.modal.TagPushRemote {
		t.Fatalf("expected TagPushRemote toggled ON")
	}
	app.closeModal()

	// 3. Hover-to-open tag dropdown on ' ◇ ' pill + auto-close on moving away
	app.compactTags = true
	app.invalidateCommitVisualRows()
	_ = app.View()
	if len(app.commitsView.TagOverflowHits) == 0 {
		t.Fatalf("expected TagOverflowHits when compactTags=true and commit has tags")
	}
	sidebarW, _, _, _, _ := app.layout()
	th := app.commitsView.TagOverflowHits[0]
	trigScreenX := 1 + sidebarW + 1 + th.X1
	trigScreenY := 6 + th.Y
	app.Update(tea.MouseMsg{X: trigScreenX, Y: trigScreenY, Action: tea.MouseActionMotion})
	if !app.contextMenu.Open || !app.contextMenu.HoverOpened || app.contextMenu.BorderColor != ColorBadgeTagFg {
		t.Fatalf("expected hover tag dropdown open with tag-colored border, got open=%v hover=%v border=%v",
			app.contextMenu.Open, app.contextMenu.HoverOpened, app.contextMenu.BorderColor)
	}
	_ = app.View() // populate BoxX1..BoxY2
	app.Update(tea.MouseMsg{X: 1, Y: 1, Action: tea.MouseActionMotion})
	if app.contextMenu.Open {
		t.Fatalf("expected hover tag dropdown to auto-close when moving mouse outside")
	}

	// 4. Issues state filter dropdown
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.activeView = ViewIssues
	_ = app.View()
	app.handleGHListHeaderClick(app.issuesView.HeaderHits[0].X1, 40, 6)
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 3 {
		t.Fatalf("expected 3-item GH state dropdown, got open=%v len=%d", app.contextMenu.Open, len(app.contextMenu.Items))
	}
	app.executeContextMenuItem(app.contextMenu.Items[1]) // closed
	if app.issuesView.State != "closed" {
		t.Fatalf("expected issuesView.State == 'closed', got %q", app.issuesView.State)
	}
}

func TestSyncSpinnerTooltipsQuickLaunchAndAIHelper(t *testing.T) {
	app := makeTestApp()
	_ = app.View()

	// 1. Live spinner on Fetch button
	app.busy = true
	app.busyAction = "fetch"
	spinView := ansi.Strip(app.View())
	if strings.Contains(spinView, "↓ Fetch") {
		t.Fatalf("expected Fetch arrow icon replaced by spinner while busyAction=='fetch':\n%s", spinView)
	}
	app.Update(gitOpDoneMsg{repoPath: app.activeRepoPath(), action: "Fetch", message: "ok"})
	if app.busy || app.busyAction != "" {
		t.Fatalf("expected busy and busyAction cleared after gitOpDoneMsg")
	}

	// 2. Redundant full-text toolbar AI button suppresses tooltip when wide, shows tooltip when collapsed icon-only
	var aiHit hitRegion
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "ai_helper" {
			aiHit = h
			break
		}
	}
	if aiHit.ID == "" {
		t.Fatalf("expected ai_helper hit in toolbar")
	}
	app.Update(tea.MouseMsg{X: 1 + aiHit.X1, Y: 1, Action: tea.MouseActionMotion})
	if app.hoverTooltip.Active {
		t.Fatalf("did not expect redundant tooltip when 'AI 헬퍼' full label is visible, got %+v", app.hoverTooltip)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 32})
	_ = app.View()
	aiHit = hitRegion{}
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "ai_helper" {
			aiHit = h
			break
		}
	}
	app.Update(tea.MouseMsg{X: 1 + aiHit.X1, Y: 1, Action: tea.MouseActionMotion})
	if !app.hoverTooltip.Active || !strings.Contains(app.hoverTooltip.Text, "어시스턴트") {
		t.Fatalf("expected Assistant hover tooltip in narrow icon-only mode, got %+v", app.hoverTooltip)
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})
	_ = app.View()

	// 3. Quick Launch UX: single-click selects non-git folder showing [Git 시작] + [+ 새 폴더], double-click descends, Enter browses
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "plain-folder")
	if err := os.MkdirAll(filepath.Join(sub, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	app.openQuickLaunchModal()
	app.loadQLBrowseDir(tmp)
	app.modal.QLPathInput.SetValue("plain")
	qlView := ansi.Strip(app.View())
	if !strings.Contains(qlView, "기본 폴더로 설정") || !strings.Contains(qlView, "Git 시작") || !strings.Contains(qlView, "+ 새 폴더") {
		t.Fatalf("expected '기본 폴더로 설정', '+ 새 폴더', and 'Git 시작' in QuickLaunch footer:\n%s", qlView)
	}
	app.submitQuickLaunch(false) // Enter browses into plain-folder and clears filter
	if app.modal.QLBrowseDir != sub || app.modal.QLPathInput.Value() != "" {
		t.Fatalf("expected Enter to browse into %s and clear filter, got dir=%s filter=%q", sub, app.modal.QLBrowseDir, app.modal.QLPathInput.Value())
	}
	app.loadQLBrowseDir(tmp)
	// Single-click non-git folder only selects it (does not descend)
	app.modal.QLBrowseCursor = 0
	app.handleModalAction("ql:browse:1")
	if app.modal.QLBrowseDir != tmp || app.modal.QLBrowseCursor != 1 {
		t.Fatalf("expected single-click on non-git folder to only select idx=1 in %s, got dir=%s cursor=%d", tmp, app.modal.QLBrowseDir, app.modal.QLBrowseCursor)
	}
	// Double-click descends into plain-folder
	app.handleModalAction("ql:browse:1")
	if app.modal.QLBrowseDir != sub {
		t.Fatalf("expected double-click on non-git folder to descend into %s, got %s", sub, app.modal.QLBrowseDir)
	}
	app.loadQLBrowseDir(tmp)
	app.handleModalAction("ql:new_folder")
	if !app.modal.QLNewFolderMode {
		t.Fatalf("expected ql:new_folder to enter QLNewFolderMode")
	}
	app.modal.QLNewFolderInput.SetValue("sandbox_docx")
	app.submitQLNewFolder()
	if app.modal.QLNewFolderMode || app.modal.QLBrowseEntries[app.modal.QLBrowseCursor].Name != "sandbox_docx" {
		t.Fatalf("expected newly created folder selected, got mode=%v sel=%+v", app.modal.QLNewFolderMode, app.modal.QLBrowseEntries[app.modal.QLBrowseCursor])
	}
	app.submitQuickLaunch(true) // Clicking [Git 시작] offers init_repo confirm
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "init_repo" {
		t.Fatalf("expected init_repo Confirm modal on Git 시작 click, got kind=%v action=%q", app.modal.Kind, app.modal.Confirm.Action)
	}
	app.closeModal()

	app.openQuickLaunchModal()
	app.loadQLBrowseDir(tmp)
	app.handleModalAction("ql:set_dev_dir")
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "set_workspace_dir" {
		t.Fatalf("expected set_workspace_dir Confirm modal, got kind=%v action=%q", app.modal.Kind, app.modal.Confirm.Action)
	}
	app.closeModal()

	// 4. Docked AI Helper Panel lifecycle + non-blocking focus + history persistence
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if !app.aiPanelOpen || app.focus != FocusAI {
		t.Fatalf("expected docked AI panel open & FocusAI via 'A' shortcut, got open=%v focus=%v", app.aiPanelOpen, app.focus)
	}
	app.aiChat.Input.SetValue("최근 커밋 요약해줘")
	app.submitAIHelperPrompt()
	if !app.aiChat.Loading || len(app.aiChat.Entries) != 1 {
		t.Fatalf("expected loading=true and 1 user entry")
	}
	app.Update(aiChatReplyMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.aiChat.Gen,
		reply: ai.ChatReply{
			Text:          "최근 커밋을 확인하려면 아래 명령을 실행하세요.",
			SuggestedCmds: []string{"git status --short"},
		},
	})
	if app.aiChat.Loading || len(app.aiChat.SuggestedCmds) != 1 {
		t.Fatalf("expected reply with 1 suggested cmd")
	}
	aiView := ansi.Strip(app.View())
	if !strings.Contains(aiView, "⚙ git status --short") || !strings.Contains(aiView, "거부") || !strings.Contains(aiView, "실행") || !strings.Contains(aiView, "새 대화") {
		t.Fatalf("expected inline approval card and New Chat in AI Helper panel:\n%s", aiView)
	}
	// Esc closes panel while preserving chat history
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.aiPanelOpen || len(app.aiChat.Entries) != 2 {
		t.Fatalf("expected Esc to close AI panel while preserving 2 chat entries, got open=%v len=%d", app.aiPanelOpen, len(app.aiChat.Entries))
	}
	app.openAIHelperPanel()
	_ = app.View()
	// Clicking New Chat in panel clears entries
	for _, h := range app.aiChat.PaneRelHits {
		if h.ID == "ai_helper:clear" {
			app.Update(tea.MouseMsg{
				X:      app.aiChat.ScreenX + h.X1,
				Y:      app.aiChat.ScreenY + h.Y,
				Action: tea.MouseActionPress,
				Button: tea.MouseButtonLeft,
			})
			break
		}
	}
	if len(app.aiChat.Entries) != 0 || len(app.aiChat.SuggestedCmds) != 0 {
		t.Fatalf("expected New Chat to clear entries and suggested cmds")
	}
	app.closeAIHelperPanel()
}

func TestQuickLaunchOpenMutedCompactTagCountChangesTreeAndSingleDiffHeader(t *testing.T) {
	// 1. Quick Launch muted gray + '열림' for already-open repos
	app := makeTestApp()
	tmp := t.TempDir()
	openRepo := filepath.Join(tmp, "alpha-open")
	otherRepo := filepath.Join(tmp, "beta-closed")
	if err := os.MkdirAll(filepath.Join(openRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(otherRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	app.cfg.OpenRepos = []string{openRepo}
	app.openQuickLaunchModal()
	app.loadQLBrowseDir(tmp)
	qlOut := ansi.Strip(app.View())
	if !strings.Contains(qlOut, "alpha-open") || !strings.Contains(qlOut, "열림") {
		t.Fatalf("expected already-open repo 'alpha-open' with '열림' badge in Quick Launch:\n%s", qlOut)
	}
	if !strings.Contains(qlOut, "beta-closed") || !strings.Contains(qlOut, "git") {
		t.Fatalf("expected closed repo 'beta-closed' with 'git' badge in Quick Launch:\n%s", qlOut)
	}
	app.closeModal()

	// 2. Compact Tag Badge Count (◇ / ◇2 / ◇9+)
	app.compactTags = true
	app.commits[0].Refs = []git.Ref{
		{Name: "v1.0.0", Type: "tag"},
		{Name: "v1.0.1", Type: "tag"},
	}
	app.commits[1].Refs = nil
	for i := 0; i < 10; i++ {
		app.commits[1].Refs = append(app.commits[1].Refs, git.Ref{Name: fmt.Sprintf("t%d", i), Type: "tag"})
	}
	app.invalidateCommitVisualRows()
	commitsOut := ansi.Strip(app.View())
	if !strings.Contains(commitsOut, "◇2") || !strings.Contains(commitsOut, "◇9+") {
		t.Fatalf("expected compact tag count badges '◇2' and '◇9+':\n%s", commitsOut)
	}

	// 3. Hierarchical Folder Tree for Local Changes
	app.statusFiles = []git.FileChange{
		{Path: "pkg/sub/a.go", WorkStatus: "M", Unstaged: true},
		{Path: "pkg/sub/b.go", WorkStatus: "A", Unstaged: true},
		{Path: "root.go", WorkStatus: "M", Unstaged: true},
	}
	app.changesView.ActiveTab = 0
	app.changesView.Expanded = make(map[string]bool)
	app.invalidateChangeRows()
	app.activeView = ViewLocalChanges
	changesOut := ansi.Strip(app.View())
	if !strings.Contains(changesOut, "pkg/") || !strings.Contains(changesOut, "sub/") || !strings.Contains(changesOut, "└─") {
		t.Fatalf("expected hierarchical folder tree with guides in Local Changes:\n%s", changesOut)
	}
	paths := app.filesInChangeFolder("pkg/sub", false)
	if len(paths) != 2 {
		t.Fatalf("expected 2 unstaged files in pkg/sub, got %v", paths)
	}
	// Toggle collapse on pkg/ folder via Enter
	app.focus = FocusMain
	app.changesView.SubFocus = changesFocusFiles
	app.changesView.Cursor = 0 // pkg/
	prevRows := len(app.changesView.Rows)
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(app.changesView.Rows) >= prevRows {
		t.Fatalf("expected collapsing folder via Enter to reduce visible change rows (before=%d after=%d)", prevRows, len(app.changesView.Rows))
	}

	// > 50 files defaults folders to collapsed
	var many []git.FileChange
	for i := 0; i < 55; i++ {
		many = append(many, git.FileChange{Path: fmt.Sprintf("dir/f%02d.go", i), WorkStatus: "M", Unstaged: true})
	}
	app.statusFiles = many
	app.changesView.Expanded = make(map[string]bool)
	app.invalidateChangeRows()
	app.rebuildChangeRows()
	if len(app.changesView.Rows) != 1 || !app.changesView.Rows[0].IsDir {
		t.Fatalf("expected folders collapsed by default when >50 files, got %d rows", len(app.changesView.Rows))
	}

	// 4. Strip redundant diff --git / index / --- / +++ headers on single-file diffs, keep on multi-file diffs
	singleDiff := "diff --git a/foo.go b/foo.go\nindex 1111111..2222222 100644\n--- a/foo.go\n+++ b/foo.go\n@@ -1,2 +1,2 @@\n-old\n+new\n"
	singleOut := ansi.Strip(colorizeDiff(singleDiff, 60, true))
	if strings.Contains(singleOut, "diff --git") || strings.Contains(singleOut, "index ") || strings.Contains(singleOut, "--- a/foo.go") || strings.Contains(singleOut, "+++ b/foo.go") {
		t.Fatalf("expected redundant headers stripped on single-file diff:\n%s", singleOut)
	}
	if !strings.Contains(singleOut, "@@ -1,2 +1,2 @@") || !strings.Contains(singleOut, "+new") {
		t.Fatalf("expected hunk and code preserved on single-file diff:\n%s", singleOut)
	}

	multiDiff := singleDiff + "diff --git a/bar.go b/bar.go\nindex 3333333..4444444 100644\n--- a/bar.go\n+++ b/bar.go\n@@ -1 +1 @@\n-a\n+b\n"
	multiOut := ansi.Strip(colorizeDiff(multiDiff, 60, true))
	if !strings.Contains(multiOut, "diff --git a/foo.go") || !strings.Contains(multiOut, "diff --git a/bar.go") {
		t.Fatalf("expected file headers preserved on multi-file diff:\n%s", multiOut)
	}
}

func TestSplitCommitSubjectPrefix(t *testing.T) {
	cases := []struct {
		in   string
		pfx  string
		rest string
	}{
		{"feat: add login", "feat:", " add login"},
		{"fix(ui): resolve black hole", "fix(ui):", " resolve black hole"},
		{"07/docs: update readme", "07/docs:", " update readme"},
		{"00-3/fix: handle nil", "00-3/fix:", " handle nil"},
		{"test(admin/storage): add case", "test(admin/storage):", " add case"},
		{"feat!: breaking change", "feat!:", " breaking change"},
		{"Update README without colon", "", "Update README without colon"},
		{"https://example.com is a link", "", "https://example.com is a link"},
		{"very-long-prefix-exceeding-32-chars(scope): msg", "", "very-long-prefix-exceeding-32-chars(scope): msg"},
	}
	for _, tc := range cases {
		p, r := splitCommitSubjectPrefix(tc.in)
		if p != tc.pfx || r != tc.rest {
			t.Errorf("splitCommitSubjectPrefix(%q) = (%q, %q), want (%q, %q)", tc.in, p, r, tc.pfx, tc.rest)
		}
	}

	// Verify prefix styling in opaque light mode preserves full bg coverage
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.commits[0].Subject = "fix(ui): dark background leak"
	app.invalidateCommitVisualRows()
	assertNoMissingBg(t, "CommitPrefixOpaqueLight", app.View())
}

func TestGFMTableKoreanAndOpaqueLight(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	md := "| 항목 | 상태 | 설명 |\n| --- | --- | --- |\n| 로그인 화면 | 완료 | 한글 셀 자동 줄바꿈 및 정렬 확인 |\n| 설정 모달 | 진행중 | `code` 및 **강조** 표시 |"
	lines := renderMarkdownLines(md, 44, true)
	var plain []string
	for _, l := range lines {
		plain = append(plain, ansi.Strip(l.Text))
	}
	joined := strings.Join(plain, "\n")
	if !strings.Contains(joined, "┌") || !strings.Contains(joined, "├") || !strings.Contains(joined, "└") {
		t.Fatalf("expected Unicode box-drawing table:\n%s", joined)
	}
	if !strings.Contains(joined, "로그인 화면") || !strings.Contains(joined, "진행중") {
		t.Fatalf("expected Korean cell contents inside table:\n%s", joined)
	}

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{
		{
			Number:    88,
			Title:     "Table & Commit SHA Issue",
			State:     "open",
			Author:    "papership",
			HTMLURL:   "https://github.com/lawnect/sparklegit/issues/88",
			Body:      md + "\n\n관련 커밋: `336b6a9f` 및 bd8425ba\n\n![img](https://example.com/pic.png)",
			UpdatedAt: time.Now(),
		},
	}
	app.activeView = ViewIssues
	out := app.View()
	assertNoMissingBg(t, "IssueDetailGFMTableOpaqueLight", out)
	stripped := ansi.Strip(out)
	if !strings.Contains(stripped, "● 열림 ▾") || !strings.Contains(stripped, "\uf02c") {
		t.Fatalf("expected state dot and label icon in Issues header:\n%s", stripped)
	}
	if strings.Contains(stripped, "불러오는 중") {
		t.Fatalf("did not expect redundant loading text in Issues view")
	}
}

func TestAIHelperLiveContextInlineCmdAndBusyState(t *testing.T) {
	app := makeTestApp()
	app.cfg.OpenRepos = []string{"/tmp/demo-repo", "/tmp/other-repo"}
	app.cfg.ActiveRepo = 0
	app.repoVis = visPrivate
	app.commitFiles = []git.CommitFile{{Path: "internal/ui/ai_helper.go", Status: "M"}}
	app.commitChecks[app.commits[0].Hash] = &github.CheckSummary{State: "success", Success: 3, Total: 3}

	// 1. Live UI Context across ViewCommits, ViewLocalChanges, ViewIssues, and Files Explorer
	app.activeView = ViewCommits
	ctxCommits := app.buildAIHelperLiveContext()
	for _, want := range []string{
		"*demo-repo (/tmp/demo-repo)",
		"other-repo (/tmp/other-repo)",
		"Branch: main (ahead 2, behind 0) [private]",
		"Active view: All Commits",
		"Selected commit: fb391022",
		"Visible commits in viewport:",
		"336b6a9f Merge branch",
		"M:internal/ui/ai_helper.go",
	} {
		if !strings.Contains(ctxCommits, want) {
			t.Fatalf("expected %q in ViewCommits live context:\n%s", want, ctxCommits)
		}
	}

	app.activeView = ViewLocalChanges
	app.changesView.Subject.SetValue("feat: live context")
	ctxChanges := app.buildAIHelperLiveContext()
	if !strings.Contains(ctxChanges, "Active view: Local Changes") || !strings.Contains(ctxChanges, "Commit draft (amend=false): feat: live context") {
		t.Fatalf("unexpected LocalChanges live context:\n%s", ctxChanges)
	}

	app.activeView = ViewIssues
	app.issueLabelFilter = "bug"
	app.issues = []github.Issue{{Number: 77, Title: "Context Issue", State: "open", Author: "alice", Labels: []string{"bug"}, Body: "Body details"}}
	ctxIssues := app.buildAIHelperLiveContext()
	if !strings.Contains(ctxIssues, "Active view: Issues (state=open, label=bug)") || !strings.Contains(ctxIssues, "Selected issue: #77 [open] Context Issue") {
		t.Fatalf("unexpected Issues live context:\n%s", ctxIssues)
	}

	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	app.detail.DiffTitle = "README.md"
	ctxFiles := app.buildAIHelperLiveContext()
	if !strings.Contains(ctxFiles, "Active view: Files Explorer") {
		t.Fatalf("unexpected Files live context:\n%s", ctxFiles)
	}

	// 2. Inline chronological command buttons + '+ 새 대화' + busy input lock & spinner in Send button
	app.sidebar.Mode = sidebarModeGit
	app.activeView = ViewCommits
	app.openAIHelperPanel()
	app.aiChat.Entries = []aiChatEntry{
		{Role: "user", Content: "status?"},
		{Role: "assistant", Content: "Check status.", SuggestedCmds: []string{"git status --short"}},
	}
	app.aiChat.ContentDirty = true
	view := ansi.Strip(app.View())
	if !strings.Contains(view, "+ 새 대화") || !strings.Contains(view, "⚙ git status --short") || !strings.Contains(view, "거부") || !strings.Contains(view, "실행") || !strings.Contains(view, "☐ 자동 실행") || !strings.Contains(view, "↵") {
		t.Fatalf("expected '+ 새 대화', '↵', '☐ 자동 실행', and inline approval card in AI drawer:\n%s", view)
	}
	if len(app.aiChat.VPCmdHits) != 2 || app.aiChat.VPCmdHits[0].Action != "reject_all" || app.aiChat.VPCmdHits[1].Action != "approve_all" {
		t.Fatalf("expected 2 inline approval card hits (reject_all+approve_all), got %+v", app.aiChat.VPCmdHits)
	}

	// Input clear button (×) appears when Input.Value() != "" and clears it on click
	app.aiChat.Input.SetValue("rebase help")
	_ = app.View()
	var clrHit modalHit
	for _, h := range app.aiChat.PaneRelHits {
		if h.ID == "ai_helper:clear_input" {
			clrHit = h
			break
		}
	}
	if clrHit.ID == "" {
		t.Fatalf("expected ai_helper:clear_input hit region when input is non-empty")
	}
	app.Update(tea.MouseMsg{X: app.aiChat.ScreenX + clrHit.X1, Y: app.aiChat.ScreenY + clrHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.aiChat.Input.Value() != "" {
		t.Fatalf("expected clicking input clear button to clear input, got %q", app.aiChat.Input.Value())
	}

	// Busy state blurs input, blocks typing/Enter, replaces ↵ with ■ stop button, and shows pending assistant spinner
	app.aiChat.Loading = true
	app.aiChat.Input.SetValue("ignored")
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if app.aiChat.Input.Value() != "ignored" {
		t.Fatalf("expected typing ignored while AI is busy, got %q", app.aiChat.Input.Value())
	}
	busyView := ansi.Strip(app.View())
	if strings.Contains(busyView, " ↵ ") || !strings.Contains(busyView, " ■ ") {
		t.Fatalf("expected Send ↵ replaced by ■ stop button while loading:\n%s", busyView)
	}
	// Clicking ■ stop button cancels loading and restores input focus
	var stopHit modalHit
	for _, h := range app.aiChat.PaneRelHits {
		if h.ID == "ai_helper:stop" {
			stopHit = h
			break
		}
	}
	if stopHit.ID == "" {
		t.Fatalf("expected ai_helper:stop hit region while Loading=true")
	}
	app.Update(tea.MouseMsg{X: app.aiChat.ScreenX + stopHit.X1, Y: app.aiChat.ScreenY + stopHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.aiChat.Loading || !app.aiChat.Input.Focused() {
		t.Fatalf("expected ai_helper:stop click to cancel loading and focus input, got loading=%v focused=%v", app.aiChat.Loading, app.aiChat.Input.Focused())
	}

	app.aiChat.Loading = true
	app.gitClient = git.NewClient("/tmp/demo-repo", "")
	prevRepoGen := app.repoLoadGen
	_, replyCmd := app.Update(aiChatReplyMsg{repoPath: app.activeRepoPath(), gen: app.aiChat.Gen, reply: ai.ChatReply{Text: "Done"}})
	if !app.aiChat.Input.Focused() {
		t.Fatalf("expected input re-focused after aiChatReplyMsg when FocusAI is active")
	}
	if app.repoLoadGen != prevRepoGen+1 || replyCmd == nil {
		t.Fatalf("expected clean aiChatReplyMsg to fire background loadRepoCmd (gen %d -> %d, cmd=%v)", prevRepoGen, app.repoLoadGen, replyCmd != nil)
	}
}

func TestDetailRoutingCITabGHStateResponsiveAndSmartPrompts(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.commits[0].Hash = "fb391022aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	app.commitFiles = []git.CommitFile{{Path: "main.go", Status: "M", Additions: 5, Deletions: 2}}
	app.commitTree = []string{"main.go", "README.md"}
	app.detail.setCommitFiles(app.commitFiles)
	app.detail.setFileTree(app.commitTree, app.tr.NoTreeFiles)
	app.commitChecks[app.commits[0].Hash] = &github.CheckSummary{State: "success", Total: 1, Success: 1}
	app.commitCheckRuns[app.commits[0].Hash] = []github.CheckRunDetail{
		{Name: "build", Status: "completed", Conclusion: "success", HTMLURL: "https://github.com/lawnect/sparklegit/actions/runs/1", StartedAt: time.Now().Add(-20 * time.Second), CompletedAt: time.Now(), OutputTitle: "All checks passed"},
	}

	// 1. Tab 1 (ChangedFiles) Enter -> openCommitFileSideBySideCmd (diffModalLoadedMsg source="commit"), Tab 2 (FileTree) Enter -> openCommitTreeFilePreviewCmd
	app.detail.ActiveTab = DetailTabChangedFiles
	app.focus = FocusDetail
	_ = app.View()
	_, sbsCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if sbsCmd == nil {
		t.Fatalf("expected Enter on DetailTabChangedFiles file to return side-by-side diff cmd")
	}
	app.Update(diffModalLoadedMsg{repoPath: app.activeRepoPath(), gen: app.diffGen, title: "main.go", diff: "diff --git a/main.go b/main.go\n@@ -1 +1 @@\n-a\n+b\n", source: "commit", commitHash: app.commits[0].Hash, files: []string{"main.go"}, fileIdx: 0})
	if app.modal.Kind != ModalSideBySideDiff {
		t.Fatalf("expected DetailTabChangedFiles to open ModalSideBySideDiff, got %v", app.modal.Kind)
	}
	app.closeModal()

	app.detail.ActiveTab = DetailTabFileTree
	_ = app.View()
	_, fpCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if fpCmd == nil {
		t.Fatalf("expected Enter on DetailTabFileTree file to return file preview cmd")
	}
	app.Update(fileAtCommitLoadedMsg{repoPath: app.activeRepoPath(), gen: app.diffGen, relPath: "main.go", hash: app.commits[0].Hash, rawText: "package main\n"})
	if app.modal.Kind != ModalFilePreview {
		t.Fatalf("expected DetailTabFileTree to open ModalFilePreview, got %v", app.modal.Kind)
	}
	app.closeModal()

	// 2. Conditional CI tab rendering & auto-fallback when commit without CI is selected
	app.detail.ActiveTab = DetailTabCI
	ciOut := ansi.Strip(app.View())
	if !strings.Contains(ciOut, "✓") || !strings.Contains(ciOut, "CI") || !strings.Contains(ciOut, "build") || !strings.Contains(ciOut, "All checks passed") {
		t.Fatalf("expected DetailTabCI tab and check run details:\n%s", ciOut)
	}
	app.selectCommitCmd(1)
	if app.detail.ActiveTab != DetailTabCommit {
		t.Fatalf("expected auto-fallback to DetailTabCommit when selecting commit without CI, got %v", app.detail.ActiveTab)
	}

	// 3. Issue Detail Header: #N copy, non-clickable gh:title_tooltip, ↗-only gh:open_item, gh:change_state dropdown + confirm
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{{Number: 317, Title: "Very Long Issue Title For Tooltip Verification", State: "open", Author: "papership", HTMLURL: "https://github.com/lawnect/sparklegit/issues/317"}}
	app.activeView = ViewIssues
	_ = app.View()
	sidebarW, mainW, _, _, _ := app.layout()
	leftW, _ := app.ghSplitWidths(mainW)
	detailBaseX := 1 + sidebarW + 1 + leftW + 1

	var titleHit, openHit, stateHit hitRegion
	for _, h := range app.detail.GHHeaderHits {
		switch h.ID {
		case "gh:title_tooltip":
			titleHit = h
		case "gh:open_item":
			openHit = h
		case "gh:change_state":
			stateHit = h
		}
	}
	if titleHit.ID == "" || openHit.ID == "" || stateHit.ID == "" {
		t.Fatalf("expected gh:title_tooltip, gh:open_item, gh:change_state hits, got %+v", app.detail.GHHeaderHits)
	}
	if openHit.X2-openHit.X1 != 2 {
		t.Fatalf("expected gh:open_item restricted to ' ↗' (width 2), got %+v", openHit)
	}
	if tip := app.tooltipForPos(detailBaseX+titleHit.X1, 6); !tip.Active || tip.Text != app.issues[0].Title {
		t.Fatalf("expected full title tooltip on gh:title_tooltip, got %+v", tip)
	}
	app.statusMsg = ""
	app.Update(tea.MouseMsg{X: detailBaseX + titleHit.X1, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.statusMsg != "" {
		t.Fatalf("clicking gh:title_tooltip should not open browser, got statusMsg=%q", app.statusMsg)
	}
	app.Update(tea.MouseMsg{X: detailBaseX + stateHit.X1, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected 2-item state dropdown on clicking leading state icon, got %+v", app.contextMenu.Items)
	}
	app.executeContextMenuItem(app.contextMenu.Items[1]) // closed
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "gh_change_state" || app.modal.Confirm.Payload != "closed" {
		t.Fatalf("expected ModalConfirm for gh_change_state, got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.closeModal()

	// 4. Responsive isHorizontalLayout() when mainW < 96 + bottom-half AI drawer + smart prompts + ViewLocalChanges suppression
	app.activeView = ViewCommits
	app.layoutMode = "vertical"
	app.Update(tea.WindowSizeMsg{Width: 110, Height: 36}) // mainW < 96
	if !app.isHorizontalLayout() {
		t.Fatalf("expected isHorizontalLayout()=true when mainW=%d < 96", app.mainAreaWidth())
	}
	app.openAIHelperPanel()
	app.aiChat.Entries = nil
	app.aiChat.ContentDirty = true
	_ = app.View()
	_, ay, _, ah := app.aiDrawerRect()
	if ay <= 6 || ah >= 24 {
		t.Fatalf("expected narrow-terminal AI drawer anchored to bottom half, got y=%d h=%d", ay, ah)
	}
	if len(app.aiChat.VPStarterHits) != 4 {
		t.Fatalf("expected 4 smart starter prompt hits, got %d", len(app.aiChat.VPStarterHits))
	}
	app.activeView = ViewLocalChanges
	if app.isAIDrawerVisible() {
		t.Fatalf("expected AI drawer suppressed in ViewLocalChanges")
	}
}

func TestAuthorInitialsUnicode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"홍길동", "홍"},
		{"山田太郎", "山"},
		{"张伟", "张"},
		{"أحمد محمد", "أم"},
		{"अमित शर्मा", "अश"},
		{"Lawnect Inc.", "LI"},
		{"@andrew-noh", "AN"},
		{"john.doe", "JD"},
		{"Papership", "PA"},
		{"", "? "},
	}
	for _, tc := range cases {
		got := authorInitials(tc.in)
		if got != tc.want {
			t.Errorf("authorInitials(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if w := lipgloss.Width(got); w != 2 {
			t.Errorf("lipgloss.Width(authorInitials(%q)) = %d, want 2 (%q)", tc.in, w, got)
		}
	}
}

func TestGHInlineCommentNavChipsQuickPreviewFilesSearchAndRepoViews(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{
		{Number: 42, Title: "First Issue", State: "open", Author: "papership", Body: "Details on #42"},
		{Number: 99, Title: "Second Issue", State: "open", Author: "andrew-noh", Body: "More details"},
	}
	app.prs = []github.PullRequest{
		{Number: 77, Title: "Cool PR", State: "open", Author: "Lawnect Inc.", HeadRef: "feat", BaseRef: "main"},
	}

	// 1. [+ 댓글] aligned on same row as ▸ 댓글 header + docked inline comment composer
	app.activeView = ViewIssues
	_ = app.View()
	if app.detail.GHCommentBtnLine < 0 {
		t.Fatalf("expected GHCommentBtnLine >= 0 on comments header row")
	}
	app.openCommentModal()
	if !app.ghInlineCommentOpen || app.focus != FocusGHComment {
		t.Fatalf("expected inline comment composer open & focused")
	}
	_ = app.View()
	if app.detail.GHInlineStartRelY < 0 || app.detail.GHInlineFooterRelY <= app.detail.GHInlineStartRelY {
		t.Fatalf("expected valid inline composer coordinates, got start=%d footer=%d", app.detail.GHInlineStartRelY, app.detail.GHInlineFooterRelY)
	}
	// Esc closes inline composer
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.ghInlineCommentOpen || app.focus != FocusDetail {
		t.Fatalf("expected Esc to close inline comment composer and return focus to FocusDetail")
	}

	// 2. AI Nav Chips: single-click navigates keeping AI Drawer open; double-click opens ModalQuickPreview
	app.activeView = ViewLocalChanges
	app.openAIHelperPanel() // wait, suppressed on LocalChanges; switch to Commits first
	app.activeView = ViewCommits
	app.openAIHelperPanel()
	app.aiChat.Entries = []aiChatEntry{
		{Role: "user", Content: "check commit and issue"},
		{Role: "assistant", Content: "Inspect commit 336b6a9f and issue #42 and PR #77."},
	}
	app.aiChat.ContentDirty = true
	_ = app.View()
	if len(app.aiChat.VPNavHits) != 3 {
		t.Fatalf("expected 3 AI nav chip hits (commit, issue, pr), got %+v", app.aiChat.VPNavHits)
	}
	// Empty AI drawer has zero scrollbar thumb
	app.aiChat.Entries = nil
	app.aiChat.ContentDirty = true
	emptyAI := ansi.Strip(app.View())
	if strings.Contains(emptyAI, "█") {
		t.Fatalf("expected zero scrollbar thumb in empty AI drawer:\n%s", emptyAI)
	}
	app.aiChat.Entries = []aiChatEntry{
		{Role: "user", Content: "check"},
		{Role: "assistant", Content: "Inspect 336b6a9f and #42."},
	}
	app.aiChat.ContentDirty = true
	_ = app.View()
	var commitHit aiNavHit
	for _, nh := range app.aiChat.VPNavHits {
		if nh.Kind == "commit" {
			commitHit = nh
			break
		}
	}
	if commitHit.Hash == "" {
		t.Fatalf("expected commit nav hit")
	}
	// Single-click commit chip selects commit without closing AI drawer
	app.Update(tea.MouseMsg{X: app.aiChat.ScreenX + commitHit.X1, Y: app.aiChat.ScreenY + app.aiChat.VPTopY + commitHit.Line - app.aiChat.VP.YOffset, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.aiPanelOpen || app.commitsView.Cursor != 1 || app.modal.Kind != ModalNone {
		t.Fatalf("expected single-click nav chip to jump to commit 1 with AI open, got panel=%v cursor=%d modal=%v", app.aiPanelOpen, app.commitsView.Cursor, app.modal.Kind)
	}
	// Double-click commit chip opens ModalQuickPreview
	app.Update(tea.MouseMsg{X: app.aiChat.ScreenX + commitHit.X1, Y: app.aiChat.ScreenY + app.aiChat.VPTopY + commitHit.Line - app.aiChat.VP.YOffset, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalQuickPreview || app.modal.QuickPreview.Kind != "commit" {
		t.Fatalf("expected double-click nav chip to open ModalQuickPreview(commit), got %v (%q)", app.modal.Kind, app.modal.QuickPreview.Kind)
	}
	app.closeModal()

	// 3. Mutating AI command opens ModalConfirm (default Cancel) instead of immediate run
	app.runAICommandLine("git checkout -b danger-test")
	if app.modal.Kind != ModalConfirm || !app.modal.Confirm.Danger || app.modal.Confirm.Cursor != 1 {
		t.Fatalf("expected mutating AI git command to open ModalConfirm(danger, cursor=1), got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.closeModal()

	// 4. Sidebar Files search header, options menu, and targetLine preview jump
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	_ = app.View()
	if app.filesView.SearchBoxY1 < 4 || app.filesView.SearchModeRowY < 7 || app.filesView.SearchOptsHit.ID != "files:search_opts" {
		t.Fatalf("expected Files search header coordinates populated, got boxY1=%d modeY=%d opts=%+v", app.filesView.SearchBoxY1, app.filesView.SearchModeRowY, app.filesView.SearchOptsHit)
	}
	app.openFilesSearchOptionsMenu(10, 14)
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 3 {
		t.Fatalf("expected 3 search options in menu, got %+v", app.contextMenu.Items)
	}
	app.executeContextMenuItem(app.contextMenu.Items[0]) // regex
	if !app.filesView.SearchRegex {
		t.Fatalf("expected SearchRegex=true after toggling option")
	}
	app.closeContextMenu()

	var longLines []string
	for i := 1; i <= 80; i++ {
		longLines = append(longLines, fmt.Sprintf("line %d", i))
	}
	app.Update(filePreviewLoadedMsg{
		repoPath:   app.activeRepoPath(),
		gen:        app.diffGen,
		relPath:    "long.go",
		rawText:    strings.Join(longLines, "\n"),
		targetLine: 42,
	})
	if app.detail.DiffVP.YOffset != 41 {
		t.Fatalf("expected targetLine=42 to scroll DiffVP to YOffset=41, got %d", app.detail.DiffVP.YOffset)
	}

	// 5. Per-repo active view & sidebar mode memory across switchRepoTab
	repoA := t.TempDir()
	repoB := t.TempDir()
	app.cfg.OpenRepos = []string{repoA, repoB}
	app.cfg.ActiveRepo = 0
	app.gitClient = git.NewClient(repoA, "")
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	app.switchRepoTab(1)
	if app.activeView != ViewCommits || app.sidebar.Mode != sidebarModeGit {
		t.Fatalf("expected newly opened repoB to start at ViewCommits/sidebarModeGit, got view=%v mode=%v", app.activeView, app.sidebar.Mode)
	}
	app.activeView = ViewIssues
	app.switchRepoTab(0)
	if app.activeView != ViewFiles || app.sidebar.Mode != sidebarModeFiles {
		t.Fatalf("expected switching back to repoA to restore ViewFiles/sidebarModeFiles, got view=%v mode=%v", app.activeView, app.sidebar.Mode)
	}
	app.switchRepoTab(1)
	if app.activeView != ViewIssues || app.sidebar.Mode != sidebarModeGit {
		t.Fatalf("expected switching back to repoB to restore ViewIssues/sidebarModeGit, got view=%v mode=%v", app.activeView, app.sidebar.Mode)
	}

	// 6. Compact state-colored ●N / ○N column in Issues & PRs lists + state+copy tooltip
	app.closeAIHelperPanel()
	app.repoInfo = &git.RepoInfo{GitHubOwner: "lawnect", GitHubRepo: "sparklegit"}
	app.issues = []github.Issue{
		{Number: 42, Title: "First Issue", State: "open", Author: "papership"},
		{Number: 43, Title: "Closed Issue", State: "closed", Author: "papership"},
	}
	app.activeView = ViewIssues
	issOut := ansi.Strip(app.View())
	if !strings.Contains(issOut, "●42") || !strings.Contains(issOut, "●43") {
		t.Fatalf("expected compact '●42' and '●43' in Issues list:\n%s", issOut)
	}
	app.prs = []github.PullRequest{
		{Number: 77, Title: "Open PR", State: "open", Author: "papership"},
		{Number: 78, Title: "Draft PR", State: "open", Draft: true, Author: "papership"},
		{Number: 79, Title: "Merged PR", State: "merged", Author: "papership"},
	}
	app.activeView = ViewPullRequests
	prOut := ansi.Strip(app.View())
	if !strings.Contains(prOut, "●77") || !strings.Contains(prOut, "○78") || !strings.Contains(prOut, "●79") {
		t.Fatalf("expected compact '●77', '○78', '●79' in PRs list:\n%s", prOut)
	}
	sidebarW, _, _, _, _ := app.layout()
	draftHit := app.prsView.NumberHits[1]
	draftTip := app.tooltipForPos(1+sidebarW+1+draftHit.X1, 6+draftHit.Y)
	if !draftTip.Active || draftTip.Text != "초안 · 클릭하여 #78 복사" {
		t.Fatalf("expected draft state+copy tooltip for ○78, got %+v", draftTip)
	}
}

func TestPerRepoAIHelperStateAcrossTabSwitch(t *testing.T) {
	cfg := &config.Config{Theme: "sparkle-light", Language: "ko"}
	repoA := t.TempDir()
	repoB := t.TempDir()
	cfg.OpenRepos = []string{repoA, repoB}
	cfg.ActiveRepo = 0

	app := NewApp(cfg, repoA)
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	app.openAIHelperPanel()

	// Simulate an in-flight AI reply for repoA with an active Cancel func.
	cancelCalled := false
	app.aiChat.Gen++
	genA := app.aiChat.Gen
	app.aiChat.Loading = true
	app.aiChat.Cancel = func() { cancelCalled = true }
	app.aiChat.Entries = []aiChatEntry{{Role: "user", Content: "solve repo A issue"}}
	app.saveCurrentAISession()

	// Switch to repoB while repoA's request is still running — MUST NOT cancel repoA's in-flight request.
	app.switchRepoTab(1)
	if cancelCalled {
		t.Fatalf("switching tabs MUST NOT cancel repoA's in-flight AI request")
	}
	if app.aiChat.Loading || len(app.aiChat.Entries) != 0 {
		t.Fatalf("expected clean AI state on repoB, got loading=%v entries=%d", app.aiChat.Loading, len(app.aiChat.Entries))
	}

	// Deliver repoA's AI response while repoB is active.
	app.Update(aiChatReplyMsg{
		repoPath:  repoA,
		gen:       genA,
		reply:     ai.ChatReply{Text: "Repo A solved", SessionID: "sess-a"},
		elapsedMs: 1200,
	})
	if len(app.aiChat.Entries) != 0 || app.aiChat.Loading {
		t.Fatalf("expected repoB AI state untouched when repoA finishes in background")
	}

	// Switch back to repoA and verify the completed response is waiting there.
	app.switchRepoTab(0)
	if app.aiChat.Loading {
		t.Fatalf("expected repoA AI loading to be false after background completion")
	}
	if app.aiChat.CLISessionID != "sess-a" {
		t.Fatalf("expected CLISessionID 'sess-a' restored on repoA, got %q", app.aiChat.CLISessionID)
	}
	if len(app.aiChat.Entries) != 2 || app.aiChat.Entries[1].Content != "Repo A solved" {
		t.Fatalf("expected repoA reply restored, got %+v", app.aiChat.Entries)
	}
	out := ansi.Strip(app.View())
	if !strings.Contains(out, "Repo A solved") || !strings.Contains(out, "1.2s") {
		t.Fatalf("expected rendered repoA drawer to contain reply & elapsed time:\n%s", out)
	}
}

func TestAIHelperLiveContextSparklegitXMLAndVisibleIssuesPRs(t *testing.T) {
	cfg := &config.Config{Theme: "sparkle-light", Language: "ko"}
	repoA := t.TempDir()
	cfg.OpenRepos = []string{repoA}
	cfg.ActiveRepo = 0

	app := NewApp(cfg, repoA)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	app.repoInfo = &git.RepoInfo{CurrentBranch: "main", GitHubOwner: "lawnect", GitHubRepo: "sparklegit"}

	app.issues = make([]github.Issue, 0, 30)
	for n := 330; n >= 301; n-- {
		app.issues = append(app.issues, github.Issue{
			Number: n,
			Title:  fmt.Sprintf("Issue %d title", n),
			State:  "open",
			Author: "papership",
		})
	}
	app.activeView = ViewIssues
	app.issuesView.Offset = 7 // starts at #323
	app.issuesView.Cursor = 7
	issCtx := app.buildAIHelperLiveContext()
	for _, want := range []string{
		"<sparklegit_context>",
		"</sparklegit_context>",
		"open_tabs:",
		"sidebar_mode: git",
		"Active view: Issues",
		"Selected issue: #323",
		"Visible issues in viewport (#323..",
	} {
		if !strings.Contains(issCtx, want) {
			t.Fatalf("expected %q in Issues live context:\n%s", want, issCtx)
		}
	}

	app.prs = make([]github.PullRequest, 0, 20)
	for n := 220; n >= 201; n-- {
		app.prs = append(app.prs, github.PullRequest{
			Number:  n,
			Title:   fmt.Sprintf("PR %d title", n),
			State:   "open",
			HeadRef: "feat",
			BaseRef: "main",
			Author:  "papership",
		})
	}
	app.activeView = ViewPullRequests
	app.prsView.Offset = 5 // starts at #215
	app.prsView.Cursor = 5
	prCtx := app.buildAIHelperLiveContext()
	for _, want := range []string{
		"<sparklegit_context>",
		"</sparklegit_context>",
		"Active view: Pull Requests",
		"Selected PR: #215",
		"Visible PRs in viewport (#215..",
	} {
		if !strings.Contains(prCtx, want) {
			t.Fatalf("expected %q in PRs live context:\n%s", want, prCtx)
		}
	}
}

func TestAIHelperStreamingChunksAndDone(t *testing.T) {
	cfg := &config.Config{Theme: "sparkle-light", Language: "ko"}
	repoA := t.TempDir()
	cfg.OpenRepos = []string{repoA}
	cfg.ActiveRepo = 0

	app := NewApp(cfg, repoA)
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	app.openAIHelperPanel()

	ch := make(chan aiStreamEventMsg, 8)
	app.aiChat.Gen++
	gen := app.aiChat.Gen
	app.aiChat.Loading = true
	app.aiChat.StreamCh = ch
	app.aiChat.Entries = []aiChatEntry{{Role: "user", Content: "check repo"}}

	// Emit tool status + incremental delta chunks.
	_, cmd1 := app.Update(aiStreamEventMsg{
		repoPath: repoA,
		gen:      gen,
		ev:       ai.ChatStreamEvent{ToolStatus: "Read", DeltaText: "Checking ", SessionID: "stream-sess-1"},
	})
	if cmd1 == nil {
		t.Fatalf("expected non-nil wait command after intermediate stream event")
	}
	app.Update(aiStreamEventMsg{
		repoPath: repoA,
		gen:      gen,
		ev:       ai.ChatStreamEvent{DeltaText: "status now."},
	})

	midView := ansi.Strip(app.View())
	if !strings.Contains(midView, "⚙ Read") || !strings.Contains(midView, "Checking status now.") {
		t.Fatalf("expected live tool pill and streaming text in drawer:\n%s", midView)
	}

	// Final Done event finalizes the message and clears streaming state.
	app.Update(aiStreamEventMsg{
		repoPath: repoA,
		gen:      gen,
		ev:       ai.ChatStreamEvent{Done: true, SessionID: "stream-sess-1"},
		reply:    ai.ChatReply{Text: "Checking status now. Everything clean!", SessionID: "stream-sess-1"},
		elapsed:  1500 * time.Millisecond,
	})
	if app.aiChat.Loading || app.aiChat.StreamText != "" || app.aiChat.StreamTool != "" || app.aiChat.StreamCh != nil {
		t.Fatalf("expected streaming state cleared on Done, got loading=%v text=%q tool=%q", app.aiChat.Loading, app.aiChat.StreamText, app.aiChat.StreamTool)
	}

	// Verify throttled live mid-stream repo refresh on mutating tool events
	app.gitClient = git.NewClient(repoA, "")
	app.lastAIRepoRefresh = time.Time{}
	app.aiChat.Loading = true
	app.aiChat.StreamCh = make(chan aiStreamEventMsg, 4)
	app.aiChat.Gen++
	gen2 := app.aiChat.Gen
	_, refreshCmd := app.Update(aiStreamEventMsg{
		repoPath: repoA,
		gen:      gen2,
		ev:       ai.ChatStreamEvent{ToolStatus: "Bash", DeltaText: "⚙ Bash: git status\n"},
	})
	if app.lastAIRepoRefresh.IsZero() || refreshCmd == nil {
		t.Fatalf("expected mid-stream mutating tool event to update lastAIRepoRefresh and schedule repo refresh")
	}
	firstRefresh := app.lastAIRepoRefresh
	app.Update(aiStreamEventMsg{
		repoPath: repoA,
		gen:      gen2,
		ev:       ai.ChatStreamEvent{ToolStatus: "Edit", DeltaText: "⚙ Edit: app.go\n"},
	})
	if !app.lastAIRepoRefresh.Equal(firstRefresh) {
		t.Fatalf("expected second mutating tool event within 2s to be throttled")
	}
	app.aiChat.Loading = false
	app.aiChat.StreamCh = nil
	if len(app.aiChat.Entries) != 2 || app.aiChat.Entries[1].Content != "Checking status now. Everything clean!" {
		t.Fatalf("expected finalized assistant entry, got %+v", app.aiChat.Entries)
	}
	doneView := ansi.Strip(app.View())
	expectedTS := app.aiChat.Entries[1].CompletedAt.Local().Format("15:04")
	if !strings.Contains(doneView, "Everything clean!") || !strings.Contains(doneView, expectedTS+" · 1.5s") {
		t.Fatalf("expected finalized message & %q in drawer:\n%s", expectedTS+" · 1.5s", doneView)
	}
	if old := formatAICompletedMeta(time.Date(2025, 1, 2, 4, 31, 0, 0, time.Local), 11200, time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)); old != "01-02 04:31 · 11.2s" {
		t.Fatalf("expected older chat meta '01-02 04:31 · 11.2s', got %q", old)
	}
}

func TestToolbarRepoRevealFinderHitAndTooltip(t *testing.T) {
	cfg := &config.Config{Theme: "sparkle-light", Language: "ko"}
	repoDir := t.TempDir()
	cfg.OpenRepos = []string{repoDir}
	cfg.ActiveRepo = 0

	app := NewApp(cfg, repoDir)
	app.repoInfo = &git.RepoInfo{
		Name:          "nextwrite-live",
		CurrentBranch: "main",
		GitHubOwner:   "lawnect",
		GitHubRepo:    "nextwrite-live",
	}
	app.repoVis = visPrivate
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 36})
	_ = app.View()

	var visHit, nameHit, ghHit hitRegion
	for _, h := range app.toolbar.ToolbarHits {
		switch h.ID {
		case "repo:visibility":
			visHit = h
		case "repo:reveal_finder":
			nameHit = h
		case "open_gh":
			ghHit = h
		}
	}
	if visHit.ID == "" || nameHit.ID == "" || ghHit.ID == "" {
		t.Fatalf("expected vis/name/gh hits in toolbar, got vis=%+v name=%+v gh=%+v", visHit, nameHit, ghHit)
	}
	if nameHit.X1 < visHit.X2 || nameHit.X2 >= ghHit.X1 {
		t.Fatalf("expected repo:reveal_finder (%d..%d) strictly between repo:visibility (%d..%d) and open_gh (%d..%d)",
			nameHit.X1, nameHit.X2, visHit.X1, visHit.X2, ghHit.X1, ghHit.X2)
	}
	if gotW := nameHit.X2 - nameHit.X1; gotW != len("nextwrite-live") {
		t.Fatalf("expected repo:reveal_finder width=%d, got %d", len("nextwrite-live"), gotW)
	}

	app.Update(tea.MouseMsg{X: 1 + nameHit.X1, Y: 1, Action: tea.MouseActionMotion})
	if !app.hoverTooltip.Active || !strings.Contains(app.hoverTooltip.Text, shortenHome(repoDir)) {
		t.Fatalf("expected repo:reveal_finder tooltip with path %q, got %+v", shortenHome(repoDir), app.hoverTooltip)
	}

	// Single-click records click timestamp without launching anything; repo:visibility click is a no-op.
	if cmd := app.runToolbarAction("repo:visibility"); cmd != nil {
		t.Fatalf("expected repo:visibility click to be a no-op")
	}
	app.runToolbarAction("repo:reveal_finder")
	if app.toolbar.LastRepoClickTime.IsZero() || app.toolbar.LastRepoClickPath != repoDir {
		t.Fatalf("expected single click to record LastRepoClickTime & LastRepoClickPath, got %+v", app.toolbar)
	}
}

func TestFilesModeAISideBySideContextAndFileNavChip(t *testing.T) {
	cfg := &config.Config{Theme: "sparkle-light", Language: "ko"}
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(repoDir, "pkg", "hello.go")
	var helloLines []string
	helloLines = append(helloLines, "package pkg", "")
	for i := 3; i <= 60; i++ {
		if i == 45 {
			helloLines = append(helloLines, "func Hello() string { return \"world\" }")
		} else {
			helloLines = append(helloLines, fmt.Sprintf("// line %d", i))
		}
	}
	if err := os.WriteFile(targetFile, []byte(strings.Join(helloLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.OpenRepos = []string{repoDir}
	cfg.ActiveRepo = 0

	app := NewApp(cfg, repoDir)
	app.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	app.openAIHelperPanel()

	// 1. Side-by-side split shrinks File Preview to mainW - aiW when mainW >= 80
	_, mainW, _, _, _ := app.layout()
	_, _, aiW, _ := app.aiDrawerRect()
	previewW := app.filesPreviewWidth(mainW)
	if !app.isFilesAISplit() || previewW != mainW-aiW {
		t.Fatalf("expected side-by-side files preview width %d (mainW=%d, aiW=%d), got %d (split=%v)",
			mainW-aiW, mainW, aiW, previewW, app.isFilesAISplit())
	}

	// 2. Open file content is injected into <sparklegit_context> (up to ~1000 chars)
	longBody := strings.Repeat("func line() {}\n", 80) // >1000 bytes
	app.detail.setFilePreview("pkg/hello.go", longBody, "", false, previewW-2, true)
	ctx := app.buildAIHelperLiveContext()
	if !strings.Contains(ctx, "Previewing file: pkg/hello.go") || !strings.Contains(ctx, "Open file excerpt:\nfunc line()") {
		t.Fatalf("expected open file path & excerpt in live context:\n%s", ctx)
	}

	// 3. Clickable file nav chip in AI reply opens file in Files Explorer while keeping AI Drawer open
	app.sidebar.Mode = sidebarModeGit
	app.activeView = ViewCommits
	app.aiChat.Entries = []aiChatEntry{
		{Role: "user", Content: "where is Hello?"},
		{Role: "assistant", Content: "Check `pkg/hello.go:45` for Hello()."},
	}
	app.aiChat.ContentDirty = true
	out := ansi.Strip(app.View())
	if !strings.Contains(out, "\ue5ff pkg/hello.go") {
		t.Fatalf("expected file nav chip 'pkg/hello.go' in AI drawer:\n%s", out)
	}
	var fileHit aiNavHit
	for _, nh := range app.aiChat.VPNavHits {
		if nh.Kind == "file" && nh.RelPath == "pkg/hello.go" {
			fileHit = nh
			break
		}
	}
	if fileHit.RelPath == "" || fileHit.Number != 45 {
		t.Fatalf("expected file nav hit for pkg/hello.go:45, got %+v (hits=%+v)", fileHit, app.aiChat.VPNavHits)
	}

	loadCmd := app.handleAINavChipClick(fileHit)
	if loadCmd == nil {
		t.Fatalf("expected non-nil load preview cmd when clicking file nav chip")
	}
	if app.sidebar.Mode != sidebarModeFiles || app.activeView != ViewFiles || !app.aiPanelOpen {
		t.Fatalf("expected ViewFiles + sidebarModeFiles + aiPanelOpen=true after clicking file chip, got mode=%v view=%v aiOpen=%v",
			app.sidebar.Mode, app.activeView, app.aiPanelOpen)
	}
	msg := loadCmd()
	app.Update(msg)
	if app.detail.DiffTitle != "pkg/hello.go" || app.detail.DiffVP.YOffset == 0 {
		t.Fatalf("expected pkg/hello.go scrolled toward line 45, got title=%q yOff=%d", app.detail.DiffTitle, app.detail.DiffVP.YOffset)
	}
	sideBySideOut := ansi.Strip(app.View())
	if !strings.Contains(sideBySideOut, "func Hello()") || !strings.Contains(sideBySideOut, "\ue5ff pkg/hello.go") {
		t.Fatalf("expected both open file content and AI drawer visible side-by-side:\n%s", sideBySideOut)
	}
}

func TestAIHelperInlineApprovalCardsAndAutoRunToggle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{Theme: "sparkle-light", Language: "ko"}
	repoDir := t.TempDir()
	cfg.OpenRepos = []string{repoDir}
	cfg.ActiveRepo = 0

	app := NewApp(cfg, repoDir)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 42})
	app.openAIHelperPanel()

	app.aiChat.Entries = []aiChatEntry{
		{Role: "user", Content: "check and branch"},
		{
			Role:          "assistant",
			Content:       "Proposing commands:",
			SuggestedCmds: []string{"git status --short", "git checkout -b feat"},
		},
	}
	app.aiChat.ContentDirty = true
	// Reject single command OR batch commands cleanly
	out := ansi.Strip(app.View())
	if !strings.Contains(out, "☐ 자동 실행") || !strings.Contains(out, "⚙ git status --short") || !strings.Contains(out, "⚙ git checkout -b feat") || !strings.Contains(out, "모두 거부") || !strings.Contains(out, "모두 실행") {
		t.Fatalf("expected unified batch card with [모두 거부][모두 실행] and unchecked toggle:\n%s", out)
	}

	// Click toggle_auto hit region -> switches to ☑ 자동 실행
	var toggleHit, provHit modalHit
	for _, h := range app.aiChat.PaneRelHits {
		switch h.ID {
		case "ai_helper:toggle_auto":
			toggleHit = h
		case "ai_helper:provider":
			provHit = h
		}
	}
	if toggleHit.ID == "" || provHit.ID == "" {
		t.Fatalf("expected ai_helper:toggle_auto and ai_helper:provider hit regions, got %+v", app.aiChat.PaneRelHits)
	}
	if provHit.Y != toggleHit.Y || provHit.Y <= 0 || provHit.X2 > toggleHit.X1 {
		t.Fatalf("expected ai_helper:provider on same row left of ai_helper:toggle_auto: prov=%+v toggle=%+v", provHit, toggleHit)
	}
	app.handleAIPanelClick(toggleHit.X1, toggleHit.Y, app.aiChat.PaneW, app.aiChat.ScreenY+toggleHit.Y, 30)
	if !app.cfg.AIAutoMode {
		t.Fatalf("expected AIAutoMode=true after clicking toggle")
	}
	outAuto := ansi.Strip(app.View())
	if !strings.Contains(outAuto, "☑ 자동 실행") {
		t.Fatalf("expected '☑ 자동 실행' after toggling on:\n%s", outAuto)
	}

	// Run All sequentially: starts cmd 0, hides [모두 거부][모두 실행] immediately while running, advances to cmd 1 on success
	batchCmd := app.approveAllAICommandCards(1)
	if batchCmd == nil || !app.aiChat.RunningCmd || app.aiChat.Entries[1].CmdStates["0"] != "running" || len(app.aiChat.BatchQueue) != 1 {
		t.Fatalf("expected cmd 0 running with 1 queued command, got state=%q queue=%v", app.aiChat.Entries[1].CmdStates["0"], app.aiChat.BatchQueue)
	}
	runningOut := ansi.Strip(app.View())
	if strings.Contains(runningOut, "모두 실행") || strings.Contains(runningOut, "모두 거부") || len(app.aiChat.VPCmdHits) != 0 {
		t.Fatalf("expected [모두 거부][모두 실행] footer and hits to hide immediately while running:\nhits=%d\n%s", len(app.aiChat.VPCmdHits), runningOut)
	}
	app.Update(aiChatCmdDoneMsg{
		repoPath: repoDir,
		gen:      app.aiChat.Gen,
		msgIdx:   1,
		cmdIdx:   0,
		command:  "git status --short",
		output:   "clean",
	})
	if app.aiChat.Entries[1].CmdStates["0"] != "done" || app.aiChat.Entries[1].CmdStates["1"] != "running" || app.aiChat.Loading {
		t.Fatalf("expected cmd 0 done -> cmd 1 running (without premature continuation), got states=%+v loading=%v",
			app.aiChat.Entries[1].CmdStates, app.aiChat.Loading)
	}
	_, doneCmd := app.Update(aiChatCmdDoneMsg{
		repoPath: repoDir,
		gen:      app.aiChat.Gen,
		msgIdx:   1,
		cmdIdx:   1,
		command:  "git checkout -b feat",
		output:   "Switched to a new branch 'feat'",
	})
	if app.aiChat.RunningCmd || app.aiChat.Entries[1].CmdStates["1"] != "done" || doneCmd == nil || !app.aiChat.Loading || len(app.aiChat.Entries) != 2 {
		t.Fatalf("expected batch complete -> combined silent continuation stream, got running=%v loading=%v entries=%d states=%+v",
			app.aiChat.RunningCmd, app.aiChat.Loading, len(app.aiChat.Entries), app.aiChat.Entries[1].CmdStates)
	}
	app.stopAIHelper()
	doneView := ansi.Strip(app.View())
	if !strings.Contains(doneView, "✓ git status --short") || !strings.Contains(doneView, "✓ git checkout -b feat") || strings.Contains(doneView, "모두 실행") {
		t.Fatalf("expected completed compact unified card without footer buttons:\n%s", doneView)
	}

	// Verify Reject All marks all pending commands rejected and launches continuation turn
	app.aiChat.Entries = append(app.aiChat.Entries, aiChatEntry{
		Role:          "assistant",
		Content:       "Batch 2:",
		SuggestedCmds: []string{"git reset --hard", "git clean -fd"},
	})
	rejAllCmd := app.rejectAllAICommandCards(2)
	if app.aiChat.Entries[2].CmdStates["0"] != "rejected" || app.aiChat.Entries[2].CmdStates["1"] != "rejected" || rejAllCmd == nil || !app.aiChat.Loading {
		t.Fatalf("expected rejectAll to mark all pending rejected & trigger continuation, got states=%+v loading=%v",
			app.aiChat.Entries[2].CmdStates, app.aiChat.Loading)
	}
	app.stopAIHelper()
	rejView := ansi.Strip(app.View())
	if !strings.Contains(rejView, "✕ git reset --hard") || !strings.Contains(rejView, "✕ git clean -fd") {
		t.Fatalf("expected unified rejected lines:\n%s", rejView)
	}

	// Also verify "failed" stops batch and renders short error
	app.aiChat.Entries = append(app.aiChat.Entries, aiChatEntry{
		Role:          "assistant",
		Content:       "Batch 3:",
		SuggestedCmds: []string{"git checkout missing", "git status"},
	})
	app.approveAllAICommandCards(3)
	_, failCmd := app.Update(aiChatCmdDoneMsg{
		repoPath: repoDir,
		gen:      app.aiChat.Gen,
		msgIdx:   3,
		cmdIdx:   0,
		command:  "git checkout missing",
		output:   "error: pathspec 'missing' did not match",
		err:      fmt.Errorf("git checkout failed"),
	})
	if failCmd == nil || !app.aiChat.Loading || len(app.aiChat.BatchQueue) != 0 || app.aiChat.Entries[3].CmdStates["1"] != "" {
		t.Fatalf("expected failure to stop remaining queued commands and launch continuation, got states=%+v queue=%v loading=%v",
			app.aiChat.Entries[3].CmdStates, app.aiChat.BatchQueue, app.aiChat.Loading)
	}
	app.stopAIHelper()
	failView := ansi.Strip(app.View())
	if app.aiChat.Entries[3].CmdStates["0"] != "failed" || !strings.Contains(failView, "✗ git checkout missing") || !strings.Contains(failView, "pathspec 'missing'") {
		t.Fatalf("expected failed card line and error summary in view:\n%s", failView)
	}
}

func TestFinalPolishesCursorComposerHomeAgentModalLangModalAndSyntax(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 38})

	// 1. Click-to-position cursor in textinput & textarea (including Korean double-width runes)
	app.changesView.Subject.SetValue("가나다abc")
	setTextInputCursorFromCol(&app.changesView.Subject, 4) // "가나" = 4 display cols -> rune idx 2
	if got := app.changesView.Subject.Position(); got != 2 {
		t.Fatalf("expected textinput cursor at rune 2 for col 4, got %d", got)
	}
	app.changesView.Body.SetWidth(40)
	app.changesView.Body.SetHeight(4)
	app.changesView.Body.SetValue("first line\n가나다라")
	setTextareaCursorFromPos(&app.changesView.Body, 0, 5)
	if app.changesView.Body.Line() != 0 || app.changesView.Body.LineInfo().CharOffset != 5 {
		t.Fatalf("expected textarea line=0 charOff=5, got line=%d charOff=%d", app.changesView.Body.Line(), app.changesView.Body.LineInfo().CharOffset)
	}
	setTextareaCursorFromPos(&app.changesView.Body, 1, 4)
	if app.changesView.Body.Line() != 1 || app.changesView.Body.LineInfo().ColumnOffset != 2 || app.changesView.Body.LineInfo().CharOffset != 4 {
		t.Fatalf("expected textarea line=1 colOff=2 charOff=4 on CJK, got line=%d colOff=%d charOff=%d",
			app.changesView.Body.Line(), app.changesView.Body.LineInfo().ColumnOffset, app.changesView.Body.LineInfo().CharOffset)
	}

	// 2. Commit composer disabled while m.aiGenerating == true
	app.activeView = ViewLocalChanges
	app.focus = FocusDetail
	app.changesView.SubFocus = changesFocusSubject
	app.aiGenerating = true
	app.changesView.Subject.SetValue("keep-me")
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	app.clearCommitComposer()
	if app.changesView.Subject.Value() != "keep-me" {
		t.Fatalf("expected commit composer input & clear disabled while aiGenerating, got %q", app.changesView.Subject.Value())
	}
	app.aiGenerating = false

	// 3. Home toolbar button + Agent "off" hides AI buttons
	var hasHome bool
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "toolbar:home" {
			hasHome = true
		}
	}
	if !hasHome {
		_ = app.View()
		for _, h := range app.toolbar.ToolbarHits {
			if h.ID == "toolbar:home" {
				hasHome = true
			}
		}
	}
	if !hasHome {
		t.Fatalf("expected toolbar:home hit region")
	}
	app.cfg.AIAgent = ai.AgentOff
	_ = app.View()
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "ai_helper" {
			t.Fatalf("expected ai_helper hidden when AIAgent==off")
		}
	}
	app.runToolbarAction("toolbar:home")
	if !app.welcome.Active {
		t.Fatalf("expected toolbar:home to activate welcome screen")
	}
	app.welcome.Active = false

	// 4. ModalAgentPicker 2-column side-by-side + right/left focus switch
	app.cfg.AIAgent = ai.AgentAuto
	app.openAgentPickerModal()
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.modal.AgentSectionFocus != 1 {
		t.Fatalf("expected right key to focus Model column in ModalAgentPicker, got %d", app.modal.AgentSectionFocus)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if app.modal.AgentSectionFocus != 0 {
		t.Fatalf("expected left key to focus Agent column in ModalAgentPicker, got %d", app.modal.AgentSectionFocus)
	}
	agentModalOut := ansi.Strip(app.View())
	if !strings.Contains(agentModalOut, "│") || !strings.Contains(agentModalOut, "┼") {
		t.Fatalf("expected 2-column side-by-side divider in ModalAgentPicker:\n%s", agentModalOut)
	}
	app.closeModal()

	// 5. ModalLangPicker fits within short terminal height & has uniform right borders
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	app.openLangPickerModal()
	langView := app.View()
	langLines := strings.Split(langView, "\n")
	if len(langLines) > 20 {
		t.Fatalf("expected ModalLangPicker to fit within height=20, got %d lines", len(langLines))
	}
	app.closeModal()

	// 6. Syntax highlighting produces ANSI escapes on Go code in File Preview, ModalFilePreview, and Markdown fences
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	goSrc := "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"
	prevOut := formatFilePreviewContentForFile("main.go", goSrc, "", false, 60, true)
	if !strings.Contains(prevOut, "\x1b[") || !strings.Contains(ansi.Strip(prevOut), "func main()") {
		t.Fatalf("expected syntax-highlighted Go file preview, got:\n%s", prevOut)
	}
	modalLines := formatFilePreviewModalLines("main.go", goSrc, "", false, 60, true)
	if len(modalLines) == 0 || !strings.Contains(strings.Join(modalLines, "\n"), "\x1b[") {
		t.Fatalf("expected syntax-highlighted ModalFilePreview lines")
	}
	mdLines := renderMarkdownLinesWithBg("```go\nfunc f() int { return 1 }\n```", 60, true, nil, ColorBg)
	if len(mdLines) == 0 || !strings.Contains(mdLines[0].Text, "\x1b[") || !strings.Contains(ansi.Strip(mdLines[0].Text), "return") {
		t.Fatalf("expected syntax-highlighted markdown go fence, got %+v", mdLines)
	}

	// 7. English default install fits Sync bar, Branches|Remotes +, Tags|Stashes|Submodules + and Assistant label
	enApp := NewApp(&config.Config{Theme: "sparkle-light", Language: "en"}, t.TempDir())
	enApp.Update(tea.WindowSizeMsg{Width: 130, Height: 38})
	enOut := ansi.Strip(enApp.View())
	for _, want := range []string{"Assistant", "Fetch", "Pull", "Push", "Branches", "Remotes", "Tags", "Stashes", "Submodules"} {
		if !strings.Contains(enOut, want) {
			t.Fatalf("expected full English label %q at default sidebarWidth=%d:\n%s", want, enApp.sidebarWidth, enOut)
		}
	}
	if enApp.sidebar.BotTabsIconOnly || enApp.sidebar.TopTabsIconOnly || enApp.sidebar.SyncIconOnly {
		t.Fatalf("expected full labels (not icon-only) at default English sidebarWidth=%d (sync=%v top=%v bot=%v)",
			enApp.sidebarWidth, enApp.sidebar.SyncIconOnly, enApp.sidebar.TopTabsIconOnly, enApp.sidebar.BotTabsIconOnly)
	}

	// 8. Welcome screen footer includes SparkleGit version and © 2026 Lawnect Inc.
	enApp.welcome.Active = true
	wOut := ansi.Strip(enApp.View())
	if !strings.Contains(wOut, "SparkleGit "+AppVersion+" · © 2026 Lawnect Inc.") {
		t.Fatalf("expected welcome footer copyright line:\n%s", wOut)
	}
}

func TestSessionPersistOnDoubleCtrlCAndWelcomeInteractions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repoA := t.TempDir()
	repoB := t.TempDir()

	cfg := &config.Config{
		OpenRepos:          []string{repoA},
		ActiveRepo:         0,
		RestoreLastSession: true,
		Theme:              "sparkle-light",
		Language:           "ko",
	}
	app := NewApp(cfg, repoA)
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 40})

	// Put repoA in Local Changes, then open repoB (tab 1) and switch to Files mode.
	app.activeView = ViewLocalChanges
	app.sidebar.NavCursor = 1
	app.persistActiveViewState(true)

	app.openRepository(repoB)
	app.setSidebarMode(sidebarModeFiles)

	// Double Ctrl+C opens confirm quit, then quits while synchronously saving session state.
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "quit" {
		t.Fatalf("expected first Ctrl+C to open quit confirm modal, got %v/%q", app.modal.Kind, app.modal.Confirm.Action)
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected second Ctrl+C to return tea.Quit cmd")
	}

	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if loaded.ActiveRepo != 1 {
		t.Fatalf("expected loaded.ActiveRepo=1, got %d", loaded.ActiveRepo)
	}
	if loaded.LastActiveView != "files" || loaded.LastSidebarMode != "files" {
		t.Fatalf("expected LastActiveView='files' and LastSidebarMode='files', got %q / %q",
			loaded.LastActiveView, loaded.LastSidebarMode)
	}
	if loaded.RepoViews[filepath.Clean(repoA)] != "changes" {
		t.Fatalf("expected repoA RepoView='changes', got %q", loaded.RepoViews[filepath.Clean(repoA)])
	}
	if loaded.RepoViews[filepath.Clean(repoB)] != "files" {
		t.Fatalf("expected repoB RepoView='files', got %q", loaded.RepoViews[filepath.Clean(repoB)])
	}

	// Welcome screen footer link hits + tooltips + repo list single-click vs double-click
	app.closeModal()
	app.welcome.Active = true
	app.welcome.BrowseMode = false
	app.welcome.WorkspaceRepos = []string{repoA, repoB}
	_ = app.View()

	var ghHit, compHit, repoHit *welcomeHit
	for i := range app.welcome.Hits {
		h := &app.welcome.Hits[i]
		switch h.Kind {
		case "welcome:footer_gh":
			ghHit = h
		case "welcome:footer_company":
			compHit = h
		case "repo":
			if repoHit == nil {
				repoHit = h
			}
		}
	}
	if ghHit == nil || compHit == nil {
		t.Fatalf("expected welcome footer hits for GitHub and Lawnect Inc., got gh=%v comp=%v", ghHit, compHit)
	}
	if tip := app.tooltipForPos(ghHit.X1+1, ghHit.Y); !tip.Active || tip.Text != "SparkleGit GitHub ↗" {
		t.Fatalf("expected GitHub footer tooltip, got %+v", tip)
	}
	if tip := app.tooltipForPos(compHit.X1+1, compHit.Y); !tip.Active || tip.Text != "Lawnect Inc. ↗" {
		t.Fatalf("expected Lawnect Inc. footer tooltip, got %+v", tip)
	}

	if repoHit == nil {
		t.Fatalf("expected at least one welcome repo hit")
	}
	// Single-click selects only (stays on Welcome).
	app.Update(tea.MouseMsg{X: repoHit.X1 + 2, Y: repoHit.Y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if !app.welcome.Active || app.welcome.RepoCursor != repoHit.Index {
		t.Fatalf("expected single-click on Welcome repo row to only select (welcome=%v cursor=%d want=%d)",
			app.welcome.Active, app.welcome.RepoCursor, repoHit.Index)
	}
	// Second click within 450ms opens the repo.
	app.Update(tea.MouseMsg{X: repoHit.X1 + 2, Y: repoHit.Y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if app.welcome.Active {
		t.Fatalf("expected double-click on Welcome repo row to open repository and exit Welcome")
	}
}

func TestWelcomeBrowseListDoubleClickOpens(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(repoDir, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	app.welcome.Active = true
	app.enterFolderBrowser(repoDir)
	_ = app.View()
	var browseHit *welcomeHit
	for i := range app.welcome.Hits {
		if app.welcome.Hits[i].Kind == "browse" && app.welcome.Hits[i].Index == 1 {
			browseHit = &app.welcome.Hits[i]
			break
		}
	}
	if browseHit == nil {
		t.Fatalf("expected browse hit for plain folder, hits=%+v", app.welcome.Hits)
	}
	// Single click only selects.
	app.Update(tea.MouseMsg{X: browseHit.X1 + 2, Y: browseHit.Y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if app.welcome.BrowseDir != repoDir || app.welcome.BrowseCursor != 1 {
		t.Fatalf("expected single click to only select plain folder, dir=%s cursor=%d", app.welcome.BrowseDir, app.welcome.BrowseCursor)
	}
	// Second click within 450ms descends into the folder.
	app.Update(tea.MouseMsg{X: browseHit.X1 + 2, Y: browseHit.Y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if filepath.Clean(app.welcome.BrowseDir) != filepath.Clean(plain) {
		t.Fatalf("expected double click to descend into %s, got %s", plain, app.welcome.BrowseDir)
	}
}

func TestSingleRepoFocusedLaunchMode(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo1 := t.TempDir()
	repo2 := t.TempDir()
	repo3 := t.TempDir()
	focused := t.TempDir()

	cfg := &config.Config{
		OpenRepos:          []string{repo1, repo2, repo3},
		ActiveRepo:         1,
		RestoreLastSession: true,
		Theme:              "sparkle-light",
		Language:           "ko",
		TransparentBg:      false,
	}

	app := NewApp(cfg, focused)
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 36})

	// 1. Starts in singleRepoMode with hidden 3-row tab bar and +3 reclaimed workspace rows
	if !app.singleRepoMode || app.isTabBarVisible() {
		t.Fatalf("expected singleRepoMode=true and tab bar hidden, got single=%v tabBar=%v", app.singleRepoMode, app.isTabBarVisible())
	}
	if app.contentTopY() != 3 {
		t.Fatalf("expected contentTopY()=3 in singleRepoMode, got %d", app.contentTopY())
	}
	_, _, middleH, _, _ := app.layout()
	if middleH != 36-5 {
		t.Fatalf("expected middleH=%d (reclaiming +3 rows), got %d", 36-5, middleH)
	}
	if app.activeRepoPath() != filepath.Clean(focused) {
		t.Fatalf("expected activeRepoPath=%q, got %q", focused, app.activeRepoPath())
	}

	// Saved multi-tab workspace OpenRepos/ActiveRepo remain untouched
	if len(cfg.OpenRepos) != 3 || cfg.OpenRepos[0] != repo1 || cfg.ActiveRepo != 1 {
		t.Fatalf("expected cfg.OpenRepos/ActiveRepo untouched, got open=%v active=%d", cfg.OpenRepos, cfg.ActiveRepo)
	}

	// Render in opaque Sparkle Light (including AI drawer and mouse coordinate checks at Y=3+)
	out := app.View()
	assertNoMissingBg(t, "SingleRepoFocusedLightOpaque", out)
	stripped := ansi.Strip(out)
	if strings.Contains(stripped, filepath.Base(repo1)) || strings.Contains(stripped, filepath.Base(repo2)) {
		t.Fatalf("did not expect multi-tab repo names rendered in singleRepoMode:\n%s", stripped)
	}
	if !strings.Contains(stripped, filepath.Base(focused)) {
		t.Fatalf("expected focused repo name in left-aligned toolbar pill:\n%s", stripped)
	}
	if len(app.toolbar.TabHits) != 0 {
		t.Fatalf("expected no TabHits when tab bar is hidden, got %+v", app.toolbar.TabHits)
	}

	var leftMaxX2 int
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "toggle_sidebar" || h.ID == "toolbar:home" || h.ID == "quick_launch" {
			if h.X2 > leftMaxX2 {
				leftMaxX2 = h.X2
			}
		}
	}
	if leftMaxX2 <= 0 {
		t.Fatalf("expected left toolbar button hits, got %+v", app.toolbar.ToolbarHits)
	}
	singlePillX1, singlePillX2 := app.toolbar.CenterPillX1, app.toolbar.CenterPillX2
	if singlePillX1 != leftMaxX2+1 {
		t.Fatalf("expected singleRepoMode repo pill left-aligned right after left buttons (%d), got CenterPillX1=%d", leftMaxX2+1, singlePillX1)
	}
	if singlePillX1 >= (app.width-2)/3 {
		t.Fatalf("expected singleRepoMode CenterPillX1=%d significantly left of center (width=%d)", singlePillX1, app.width)
	}
	singleLines := strings.Split(stripped, "\n")
	if ansi.Cut(singleLines[0], 1+singlePillX1, 2+singlePillX1) != "┬" || ansi.Cut(singleLines[0], 1+singlePillX2, 2+singlePillX2) != "┬" {
		t.Fatalf("expected top border '┬' junctions aligned with singleRepoMode pill at %d,%d: %q", 1+singlePillX1, 1+singlePillX2, singleLines[0])
	}
	if ansi.Cut(singleLines[1], 1+singlePillX1, 2+singlePillX1) != "│" || ansi.Cut(singleLines[1], 1+singlePillX2, 2+singlePillX2) != "│" {
		t.Fatalf("expected toolbar '│' walls aligned with singleRepoMode pill at %d,%d: %q", 1+singlePillX1, 1+singlePillX2, singleLines[1])
	}
	divCh1 := ansi.Cut(singleLines[2], 1+singlePillX1, 2+singlePillX1)
	divCh2 := ansi.Cut(singleLines[2], 1+singlePillX2, 2+singlePillX2)
	if (divCh1 != "┴" && divCh1 != "┼") || (divCh2 != "┴" && divCh2 != "┼") {
		t.Fatalf("expected collapsed divider '┴'/'┼' aligned with singleRepoMode pill at %d,%d: %q", 1+singlePillX1, 1+singlePillX2, singleLines[2])
	}

	// Clicking sidebar Push at collapsed Y = contentTopY() + SyncTopY + 1 works accurately
	app.Update(tea.MouseMsg{X: 30, Y: app.contentTopY() + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if app.modal.Kind != ModalPush {
		t.Fatalf("expected clicking collapsed sidebar Push at Y=%d to open ModalPush, got %v", app.contentTopY()+1, app.modal.Kind)
	}
	app.closeModal()

	// AI Drawer anchors cleanly at contentTopY() == 3 with zero missing bg
	app.openAIHelperPanel()
	aiOut := app.View()
	assertNoMissingBg(t, "SingleRepoFocusedAIDrawer", aiOut)
	if app.aiChat.BoxY1 != 3 || app.aiChat.ScreenY != 4 {
		t.Fatalf("expected AI drawer BoxY1=3 ScreenY=4 in singleRepoMode, got BoxY1=%d ScreenY=%d", app.aiChat.BoxY1, app.aiChat.ScreenY)
	}
	app.closeAIHelperPanel()

	// 2. persistSessionBeforeQuit() preserves the 3 saved multi-tab OpenRepos & ActiveRepo
	app.activeView = ViewIssues
	app.persistSessionBeforeQuit()
	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if len(loaded.OpenRepos) != 3 || loaded.OpenRepos[1] != repo2 || loaded.ActiveRepo != 1 {
		t.Fatalf("expected persisted OpenRepos/ActiveRepo preserved in singleRepoMode, got open=%v active=%d", loaded.OpenRepos, loaded.ActiveRepo)
	}
	if loaded.RepoViews[filepath.Clean(focused)] != "issues" {
		t.Fatalf("expected focused repo's RepoViews entry saved, got %+v", loaded.RepoViews)
	}

	// 3. Opening Welcome -> Restore Last Window exits singleRepoMode and restores the 3 saved tabs + tab bar
	app.welcome.Active = true
	app.runWelcomeAction("restore_session")
	if app.singleRepoMode || !app.isTabBarVisible() {
		t.Fatalf("expected restore_session to exit singleRepoMode and show tab bar, got single=%v tabBar=%v",
			app.singleRepoMode, app.isTabBarVisible())
	}
	if app.contentTopY() != 6 {
		t.Fatalf("expected contentTopY()=6 after exiting singleRepoMode, got %d", app.contentTopY())
	}
	restoredOut := ansi.Strip(app.View())
	if !strings.Contains(restoredOut, filepath.Base(repo1)) || !strings.Contains(restoredOut, filepath.Base(repo2)) || !strings.Contains(restoredOut, filepath.Base(repo3)) {
		t.Fatalf("expected all 3 restored tabs visible after restore_session:\n%s", restoredOut)
	}
	if len(app.toolbar.TabHits) == 0 {
		t.Fatalf("expected TabHits populated after exiting singleRepoMode")
	}
	multiPillX1, multiPillX2 := app.toolbar.CenterPillX1, app.toolbar.CenterPillX2
	if multiPillX1 <= singlePillX1+15 {
		t.Fatalf("expected multi-tab CenterPillX1 (%d) to be centered well to the right of singleRepoMode CenterPillX1 (%d)", multiPillX1, singlePillX1)
	}
	multiMid := (multiPillX1 + multiPillX2) / 2
	innerCenter := (app.width - 2) / 2
	if multiMid < innerCenter-20 || multiMid > innerCenter+20 {
		t.Fatalf("expected multi-tab repo pill centered near col %d, got mid=%d (%d..%d)", innerCenter, multiMid, multiPillX1, multiPillX2)
	}
}

func TestDetailPaneLayoutToggleAndClose(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.SetLanguage("ko")
	app.width = 160
	app.height = 42
	app.activeView = ViewCommits
	app.layoutMode = "vertical"

	// 1. Commit Detail header includes detail:toggle_layout and detail:close at right edge with solid background
	out := app.View()
	assertNoMissingBg(t, "CommitDetailHeaderButtonsVertical", out)

	findTabHit := func(id string) (hitRegion, bool) {
		for _, h := range app.detail.TabHits {
			if h.ID == id {
				return h, true
			}
		}
		return hitRegion{}, false
	}
	toggleHit, okToggle := findTabHit("detail:toggle_layout")
	closeHit, okClose := findTabHit("detail:close")
	if !okToggle || !okClose {
		t.Fatalf("expected detail:toggle_layout and detail:close in TabHits, got %+v", app.detail.TabHits)
	}
	if toggleHit.X2 >= closeHit.X1 {
		t.Fatalf("expected detail:toggle_layout left of detail:close, got toggle=%+v close=%+v", toggleHit, closeHit)
	}

	sidebarW, mainW, _, topH, _ := app.layout()
	leftW, rightW := app.commitsSplitWidths(mainW)
	detailBaseX := 1 + sidebarW + 1 + leftW + 1
	if closeHit.X2 > rightW {
		t.Fatalf("expected detail:close within rightW=%d, got %+v", rightW, closeHit)
	}

	// Hover tooltips on Commit Detail header buttons
	if tip := app.tooltipForPos(detailBaseX+toggleHit.X1, 6); !tip.Active || tip.Text != "가로/세로 레이아웃 전환" {
		t.Fatalf("expected Korean toggle layout tooltip, got %+v", tip)
	}
	if tip := app.tooltipForPos(detailBaseX+closeHit.X1, 6); !tip.Active || tip.Text != "상세 패널 닫기" {
		t.Fatalf("expected Korean close detail tooltip, got %+v", tip)
	}

	// 2. Clicking detail:toggle_layout switches vertical -> horizontal -> vertical
	app.Update(tea.MouseMsg{X: detailBaseX + toggleHit.X1, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.layoutMode != "horizontal" || !app.isHorizontalLayout() {
		t.Fatalf("expected clicking detail:toggle_layout to switch to horizontal, got layoutMode=%q", app.layoutMode)
	}
	horizOut := app.View()
	assertNoMissingBg(t, "CommitDetailHeaderButtonsHorizontal", horizOut)
	toggleHoriz, okToggleH := findTabHit("detail:toggle_layout")
	closeHoriz, okCloseH := findTabHit("detail:close")
	if !okToggleH || !okCloseH {
		t.Fatalf("expected detail:toggle_layout and detail:close in horizontal TabHits, got %+v", app.detail.TabHits)
	}
	// Click toggle again in horizontal layout (detail starts at Y = 6 + topH + 1)
	horizDetailX := 1 + sidebarW + 1
	horizDetailY := 6 + topH + 1
	app.Update(tea.MouseMsg{X: horizDetailX + toggleHoriz.X1, Y: horizDetailY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.layoutMode != "vertical" || app.isHorizontalLayout() {
		t.Fatalf("expected clicking detail:toggle_layout again to switch back to vertical, got layoutMode=%q", app.layoutMode)
	}
	_ = app.View()

	// Switch back to horizontal and click close to test closing from horizontal split too
	toggleHit, _ = findTabHit("detail:toggle_layout")
	app.Update(tea.MouseMsg{X: detailBaseX + toggleHit.X1, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	_ = app.View()
	closeHoriz, _ = findTabHit("detail:close")
	app.focus = FocusDetail
	app.resizingDetail = true
	app.Update(tea.MouseMsg{X: horizDetailX + closeHoriz.X1, Y: horizDetailY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.detailHidden || app.isDetailPaneVisible() {
		t.Fatalf("expected detailHidden=true after clicking detail:close, got detailHidden=%v", app.detailHidden)
	}
	if app.focus != FocusMain {
		t.Fatalf("expected focus reset to FocusMain when closing detail pane, got %v", app.focus)
	}
	if app.resizingDetail || app.resizingCommitsSplit || app.resizingGHSplit {
		t.Fatalf("expected resize flags reset when closing detail pane")
	}

	// 3. When detailHidden is true: commits list expands full width, toolbar:show_detail appears, Tab skips FocusDetail
	hiddenOut := app.View()
	assertNoMissingBg(t, "CommitDetailHiddenFullWidth", hiddenOut)
	if app.currentCommitsPaneWidth() != mainW {
		t.Fatalf("expected commits pane width=%d when detailHidden=true, got %d", mainW, app.currentCommitsPaneWidth())
	}
	if strings.Contains(ansi.Strip(hiddenOut), "변경된 파일") {
		t.Fatalf("expected detail pane tabs hidden when detailHidden=true")
	}

	// Tab cycling skips FocusDetail when detailHidden=true
	app.focus = FocusMain
	app.cycleWorkspaceFocus(1)
	if app.focus == FocusDetail {
		t.Fatalf("expected Tab focus cycle to skip FocusDetail when detailHidden=true")
	}
	app.focus = FocusMain

	var showHit hitRegion
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "toolbar:show_detail" {
			showHit = h
			break
		}
	}
	if showHit.ID == "" {
		t.Fatalf("expected toolbar:show_detail hit in toolbar when detailHidden=true, got %+v", app.toolbar.ToolbarHits)
	}
	if tip := app.tooltipForPos(1+showHit.X1, 1); !tip.Active || tip.Text != "상세 패널 열기" {
		t.Fatalf("expected Korean show detail tooltip, got %+v", tip)
	}

	// Clicking toolbar:show_detail restores detailHidden=false
	app.Update(tea.MouseMsg{X: 1 + showHit.X1, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detailHidden || !app.isDetailPaneVisible() {
		t.Fatalf("expected clicking toolbar:show_detail to restore detailHidden=false")
	}
	restoredOut := app.View()
	assertNoMissingBg(t, "CommitDetailRestored", restoredOut)
	for _, h := range app.toolbar.ToolbarHits {
		if h.ID == "toolbar:show_detail" {
			t.Fatalf("did not expect toolbar:show_detail after restoring detail pane")
		}
	}

	// 4. Issue and PR Detail headers also include detail:toggle_layout and detail:close
	app.SetLanguage("en")
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{{Number: 42, Title: "Issue header controls test", State: "open", Author: "papership"}}
	app.prs = []github.PullRequest{{Number: 77, Title: "PR header controls test", State: "open", Author: "papership", HeadRef: "feat", BaseRef: "main"}}
	app.layoutMode = "vertical"

	for _, tc := range []struct {
		name string
		view MainViewKind
	}{
		{"Issues", ViewIssues},
		{"PullRequests", ViewPullRequests},
	} {
		app.activeView = tc.view
		app.detailHidden = false
		ghOut := app.View()
		assertNoMissingBg(t, tc.name+"DetailHeaderControls", ghOut)

		var ghToggle, ghClose hitRegion
		for _, h := range app.detail.GHHeaderHits {
			switch h.ID {
			case "detail:toggle_layout":
				ghToggle = h
			case "detail:close":
				ghClose = h
			}
		}
		if ghToggle.ID == "" || ghClose.ID == "" {
			t.Fatalf("%s: expected detail:toggle_layout and detail:close in GHHeaderHits, got %+v", tc.name, app.detail.GHHeaderHits)
		}
		_, curMainW, _, _, _ := app.layout()
		ghLeftW, _ := app.ghSplitWidths(curMainW)
		ghDetailBaseX := 1 + sidebarW + 1 + ghLeftW + 1
		if tip := app.tooltipForPos(ghDetailBaseX+ghToggle.X1, 6); !tip.Active || tip.Text != "Toggle Horizontal/Vertical Layout" {
			t.Fatalf("%s: expected English toggle layout tooltip, got %+v", tc.name, tip)
		}
		if tip := app.tooltipForPos(ghDetailBaseX+ghClose.X1, 6); !tip.Active || tip.Text != "Close Detail Panel" {
			t.Fatalf("%s: expected English close detail tooltip, got %+v", tc.name, tip)
		}

		// Click close in GH detail header -> hides detail pane and renders full-width list
		app.Update(tea.MouseMsg{X: ghDetailBaseX + ghClose.X1, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if !app.detailHidden {
			t.Fatalf("%s: expected detailHidden=true after clicking detail:close", tc.name)
		}
		ghHiddenOut := app.View()
		assertNoMissingBg(t, tc.name+"DetailHidden", ghHiddenOut)
		var reopenHit hitRegion
		for _, h := range app.toolbar.ToolbarHits {
			if h.ID == "toolbar:show_detail" {
				reopenHit = h
				break
			}
		}
		if reopenHit.ID == "" {
			t.Fatalf("%s: expected toolbar:show_detail when detailHidden=true", tc.name)
		}
		if tip := app.tooltipForPos(1+reopenHit.X1, 1); !tip.Active || tip.Text != "Show Detail Panel" {
			t.Fatalf("%s: expected English show detail tooltip, got %+v", tc.name, tip)
		}
		app.Update(tea.MouseMsg{X: 1 + reopenHit.X1, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if app.detailHidden {
			t.Fatalf("%s: expected detailHidden=false after clicking toolbar:show_detail", tc.name)
		}
	}

	// 5. Narrow terminal (<96 mainW) still toggles layoutMode and shows informative status message
	app.activeView = ViewCommits
	app.layoutMode = "horizontal"
	app.Update(tea.WindowSizeMsg{Width: 110, Height: 36})
	_ = app.View()
	toggleNarrow, ok := findTabHit("detail:toggle_layout")
	if !ok {
		t.Fatalf("expected detail:toggle_layout in narrow horizontal layout")
	}
	_, _, _, narrowTopH, _ := app.layout()
	app.Update(tea.MouseMsg{X: 1 + sidebarW + 1 + toggleNarrow.X1, Y: 6 + narrowTopH + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.layoutMode != "vertical" || app.statusMsg == "" {
		t.Fatalf("expected narrow terminal toggle to update layoutMode='vertical' with statusMsg, got layoutMode=%q statusMsg=%q", app.layoutMode, app.statusMsg)
	}
}

func TestWelcomeAndSettingsTelemetryOptOut(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.welcome.Active = true
	app.welcome.BrowseMode = false

	// 1. Default enabled state + Init safety (no network calls when credentials are empty)
	if !app.cfg.IsTelemetryEnabled() || app.analytics == nil || !app.analytics.Enabled() {
		t.Fatalf("expected telemetry enabled by default, cfg=%v analytics=%v", app.cfg.IsTelemetryEnabled(), app.analytics.Enabled())
	}
	if app.cfg.TelemetryClientID == "" {
		t.Fatalf("expected TelemetryClientID initialized by NewApp")
	}
	if initCmd := app.Init(); initCmd == nil {
		t.Fatalf("expected Init() to return batched startup commands")
	}

	// 2. Welcome screen renders Korean telemetry checkbox + hit region, and clicking toggles OFF -> ON
	koWelcome := app.View()
	assertNoMissingBg(t, "WelcomeTelemetryEnabledKO", koWelcome)
	koStripped := ansi.Strip(koWelcome)
	if !strings.Contains(koStripped, "익명 이용 통계 ■") {
		t.Fatalf("expected Korean enabled telemetry checkbox on welcome screen:\n%s", koStripped)
	}

	findTelemetryHit := func() *welcomeHit {
		for i := range app.welcome.Hits {
			if app.welcome.Hits[i].Kind == "welcome:toggle_telemetry" {
				return &app.welcome.Hits[i]
			}
		}
		return nil
	}

	telHit := findTelemetryHit()
	if telHit == nil {
		t.Fatalf("expected welcome:toggle_telemetry hit region on welcome screen")
	}
	app.Update(tea.MouseMsg{X: telHit.X1, Y: telHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.cfg.IsTelemetryEnabled() || app.analytics.Enabled() {
		t.Fatalf("expected clicking welcome:toggle_telemetry to disable telemetry, cfg=%v analytics=%v",
			app.cfg.IsTelemetryEnabled(), app.analytics.Enabled())
	}
	if app.statusMsg != "익명 사용 통계 수집이 꺼졌습니다" {
		t.Fatalf("unexpected Korean disable statusMsg: %q", app.statusMsg)
	}

	koDisabledWelcome := app.View()
	assertNoMissingBg(t, "WelcomeTelemetryDisabledKO", koDisabledWelcome)
	koDisabledStripped := ansi.Strip(koDisabledWelcome)
	if !strings.Contains(koDisabledStripped, "익명 이용 통계 □") {
		t.Fatalf("expected Korean disabled telemetry checkbox on welcome screen:\n%s", koDisabledStripped)
	}

	telHit = findTelemetryHit()
	if telHit == nil {
		t.Fatalf("expected welcome:toggle_telemetry hit region when disabled")
	}
	app.Update(tea.MouseMsg{X: telHit.X1, Y: telHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.cfg.IsTelemetryEnabled() || !app.analytics.Enabled() {
		t.Fatalf("expected second click on welcome:toggle_telemetry to re-enable telemetry, cfg=%v analytics=%v",
			app.cfg.IsTelemetryEnabled(), app.analytics.Enabled())
	}
	if app.statusMsg != "익명 사용 통계 수집이 켜졌습니다" {
		t.Fatalf("unexpected Korean enable statusMsg: %q", app.statusMsg)
	}

	// 3. English welcome checkbox + toggle
	app.SetLanguage("en")
	enWelcome := app.View()
	assertNoMissingBg(t, "WelcomeTelemetryEnabledEN", enWelcome)
	enStripped := ansi.Strip(enWelcome)
	if !strings.Contains(enStripped, "Anonymous usage stats ■") {
		t.Fatalf("expected English enabled telemetry checkbox on welcome screen:\n%s", enStripped)
	}
	telHit = findTelemetryHit()
	if telHit == nil {
		t.Fatalf("expected welcome:toggle_telemetry hit region in English view")
	}
	app.Update(tea.MouseMsg{X: telHit.X1, Y: telHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.cfg.IsTelemetryEnabled() || app.analytics.Enabled() {
		t.Fatalf("expected English telemetry toggle off")
	}
	if app.statusMsg != "Anonymous telemetry disabled" {
		t.Fatalf("unexpected English disable statusMsg: %q", app.statusMsg)
	}
	enDisabledStripped := ansi.Strip(app.View())
	if !strings.Contains(enDisabledStripped, "Anonymous usage stats □") {
		t.Fatalf("expected English disabled telemetry checkbox on welcome screen:\n%s", enDisabledStripped)
	}
	telHit = findTelemetryHit()
	if telHit == nil {
		t.Fatalf("expected welcome:toggle_telemetry hit region when disabled in English")
	}
	app.Update(tea.MouseMsg{X: telHit.X1, Y: telHit.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.cfg.IsTelemetryEnabled() || !app.analytics.Enabled() || app.statusMsg != "Anonymous telemetry enabled" {
		t.Fatalf("expected English telemetry toggle back on, enabled=%v status=%q", app.cfg.IsTelemetryEnabled(), app.statusMsg)
	}

	// 4. Small terminal size never overflows m.height
	app.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	smallWelcome := ansi.Strip(app.View())
	if gotH := len(strings.Split(smallWelcome, "\n")); gotH > app.height {
		t.Fatalf("small welcome screen overflowed height %d: got %d lines", app.height, gotH)
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})

	// 5. ModalSettings renders telemetry row and toggles via click + keyboard Enter/Space
	app.welcome.Active = false
	app.openSettingsModal()
	settingsView := app.View()
	assertNoMissingBg(t, "ModalSettingsTelemetryEN", settingsView)
	if !strings.Contains(ansi.Strip(settingsView), "Anonymous Usage Stats") {
		t.Fatalf("expected Anonymous Usage Stats row in ModalSettings:\n%s", ansi.Strip(settingsView))
	}

	ids := app.settingsRowIDs()
	telIdx := -1
	for i, id := range ids {
		if id == settingsRowTelemetry {
			telIdx = i
			break
		}
	}
	if telIdx < 0 {
		t.Fatalf("expected settingsRowTelemetry in settingsRowIDs(), got %v", ids)
	}
	if telIdx != len(ids)-1 {
		t.Fatalf("expected telemetry row to be last in settingsRowIDs(), got idx=%d len=%d", telIdx, len(ids))
	}
	wantTelHitID := fmt.Sprintf("settings:item:%d", telIdx)
	var telSettingHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == wantTelHitID {
			telSettingHit = &app.modal.RelHits[i]
			break
		}
	}
	if telSettingHit == nil {
		t.Fatalf("expected %s hit in ModalSettings, got %+v", wantTelHitID, app.modal.RelHits)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + telSettingHit.X1 + 1,
		Y:      app.modal.ContentY + telSettingHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.cfg.IsTelemetryEnabled() || app.analytics.Enabled() {
		t.Fatalf("expected clicking %s to disable telemetry", wantTelHitID)
	}
	assertNoMissingBg(t, "ModalSettingsTelemetryOFF", app.View())

	// Keyboard Space toggles back ON
	app.Update(tea.KeyMsg{Type: tea.KeySpace})
	if !app.cfg.IsTelemetryEnabled() || !app.analytics.Enabled() {
		t.Fatalf("expected Space key on telemetry settings row to re-enable telemetry")
	}

	// Keyboard Enter toggles OFF, and Korean label renders cleanly
	app.SetLanguage("ko")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.cfg.IsTelemetryEnabled() || app.analytics.Enabled() {
		t.Fatalf("expected Enter key on telemetry settings row to disable telemetry")
	}
	koSettings := app.View()
	assertNoMissingBg(t, "ModalSettingsTelemetryKO", koSettings)
	if !strings.Contains(ansi.Strip(koSettings), "익명 사용 통계") {
		t.Fatalf("expected Korean '익명 사용 통계' row in ModalSettings:\n%s", ansi.Strip(koSettings))
	}
}

type telemetryRoundTripFunc func(*http.Request) (*http.Response, error)

func (f telemetryRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestEventDrivenTelemetryPayloads(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")

	type capturedEvent struct {
		Name   string
		Params map[string]any
	}
	var mu sync.Mutex
	var events []capturedEvent
	ch := make(chan capturedEvent, 16)

	app := makeTestApp()
	app.analytics.MeasurementID = "G-TEST12345"
	app.analytics.APISecret = "secret-xyz"
	app.analytics.HTTPClient = &http.Client{
		Transport: telemetryRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, err := io.ReadAll(req.Body)
			if err == nil {
				var payload struct {
					Events []struct {
						Name   string         `json:"name"`
						Params map[string]any `json:"params"`
					} `json:"events"`
				}
				if json.Unmarshal(raw, &payload) == nil {
					for _, ev := range payload.Events {
						ce := capturedEvent{Name: ev.Name, Params: ev.Params}
						mu.Lock()
						events = append(events, ce)
						mu.Unlock()
						ch <- ce
					}
				}
			}
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Body:       io.NopCloser(bytes.NewReader(nil)),
			}, nil
		}),
	}

	waitForEvent := func(wantName string) capturedEvent {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case ev := <-ch:
				if ev.Name == wantName {
					return ev
				}
			case <-deadline:
				mu.Lock()
				defer mu.Unlock()
				t.Fatalf("timed out waiting for event %q; got %+v", wantName, events)
				return capturedEvent{}
			}
		}
	}

	// 1. app_open in Init()
	app.Init()
	ev := waitForEvent("app_open")
	if sid, ok := ev.Params["session_id"].(float64); !ok || sid <= 0 {
		t.Fatalf("app_open session_id = %v, want > 0", ev.Params["session_id"])
	}

	// 2. view_switch
	app.activateSidebarItemValue(sidebarItem{Kind: sbLocalChanges}, false, false)
	ev = waitForEvent("view_switch")
	if ev.Params["view"] != "changes" {
		t.Fatalf("view_switch view = %v, want changes", ev.Params["view"])
	}
	app.setSidebarMode(sidebarModeFiles)
	ev = waitForEvent("view_switch")
	if ev.Params["view"] != "files" {
		t.Fatalf("view_switch view = %v, want files", ev.Params["view"])
	}

	// 3. repo_open (without leaking repo path/name)
	secretRepo := filepath.Join(t.TempDir(), "secret-private-repo")
	app.openRepository(secretRepo)
	ev = waitForEvent("repo_open")
	if ev.Params["single_repo"] != "false" {
		t.Fatalf("repo_open single_repo = %v, want \"false\"", ev.Params["single_repo"])
	}

	// 4. ai_chat (without leaking prompt or repo path)
	app.cfg.AIAgent = "claude"
	app.submitAIHelperText("super-secret-prompt-text")
	if app.aiChat.Cancel != nil {
		app.aiChat.Cancel()
	}
	ev = waitForEvent("ai_chat")
	if ev.Params["agent"] != "claude" {
		t.Fatalf("ai_chat agent = %v, want claude", ev.Params["agent"])
	}

	// 5. theme_change
	app.modal.Kind = ModalThemePicker
	app.modal.ThemePrevName = "sparkle-dark"
	for i, th := range app.themes {
		if th.Name == "sparkle-light" {
			app.modal.ThemeCursor = i
			break
		}
	}
	app.applyThemePicker()
	ev = waitForEvent("theme_change")
	if ev.Params["theme"] != "sparkle-light" {
		t.Fatalf("theme_change theme = %v, want sparkle-light", ev.Params["theme"])
	}

	// 6. lang_change
	app.applyLangPicker(LangOption{Code: "en"})
	ev = waitForEvent("lang_change")
	if ev.Params["lang"] != "en" {
		t.Fatalf("lang_change lang = %v, want en", ev.Params["lang"])
	}

	// Verify no sensitive data leaked in any event
	mu.Lock()
	defer mu.Unlock()
	rawAll, _ := json.Marshal(events)
	sAll := string(rawAll)
	for _, forbidden := range []string{"secret-private-repo", "super-secret-prompt-text", "demo-repo"} {
		if strings.Contains(sAll, forbidden) {
			t.Fatalf("telemetry payload leaked sensitive string %q: %s", forbidden, sAll)
		}
	}
}

func TestWindowTitleCmd(t *testing.T) {
	app := makeTestApp()
	assertTitle := func(want string, cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatalf("expected non-nil window title cmd for %q", want)
		}
		got := cmd()
		wantMsg := tea.SetWindowTitle(want)()
		if got != wantMsg {
			t.Fatalf("window title = %#v, want %#v", got, wantMsg)
		}
	}

	// Active repo displays "SparkleGit · <repo>"
	assertTitle("SparkleGit · demo-repo", app.windowTitleCmd())

	// Welcome screen displays "SparkleGit" even when gitClient is present
	app.SetShowWelcome(true)
	assertTitle("SparkleGit", app.windowTitleCmd())

	// No open repo (gitClient == nil) displays "SparkleGit"
	app.SetShowWelcome(false)
	app.gitClient = nil
	assertTitle("SparkleGit", app.windowTitleCmd())

	// Opening another repository updates to that repo's name
	otherRepo := filepath.Join(t.TempDir(), "awesome-project")
	app.openRepository(otherRepo)
	assertTitle("SparkleGit · awesome-project", app.windowTitleCmd())
}

func TestLicensesModalFromSettings(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.SetLanguage("en")
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false

	// 1. Settings modal shows the Open Source Licenses row and opens ModalLicenses
	app.openSettingsModal()
	settingsView := app.View()
	assertNoMissingBg(t, "ModalSettingsWithLicensesEN", settingsView)
	if !strings.Contains(ansi.Strip(settingsView), "Open Source Licenses") || !strings.Contains(ansi.Strip(settingsView), "View ▸") {
		t.Fatalf("expected Open Source Licenses row in ModalSettings:\n%s", ansi.Strip(settingsView))
	}

	licRowIdx := -1
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowLicenses {
			licRowIdx = i
			break
		}
	}
	if licRowIdx < 0 {
		t.Fatalf("expected settingsRowLicenses in settingsRowIDs()")
	}
	licHitID := fmt.Sprintf("settings:item:%d", licRowIdx)
	var licHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == licHitID {
			licHit = &app.modal.RelHits[i]
			break
		}
	}
	if licHit == nil {
		t.Fatalf("expected %s hit in ModalSettings, got %+v", licHitID, app.modal.RelHits)
	}

	// Clicking the licenses row opens ModalLicenses with ReturnToSettings
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + licHit.X1 + 1,
		Y:      app.modal.ContentY + licHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalLicenses || !app.modal.ReturnToSettings {
		t.Fatalf("expected clicking %s to open ModalLicenses with ReturnToSettings=true, got kind=%v return=%v", licHitID, app.modal.Kind, app.modal.ReturnToSettings)
	}

	licView := app.View()
	assertNoMissingBg(t, "ModalLicensesEN", licView)
	plain := ansi.Strip(licView)
	for _, want := range []string{
		"Open Source Licenses",
		"SparkleGit",
		"Bubble Tea",
		"Chroma",
		"SwiftTerm",
		"JetBrainsMono Nerd Font",
		"D2Coding",
		"Naver Corporation",
		"MIT License",
		"SIL Open Font License",
		"Esc",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in ModalLicenses view:\n%s", want, plain)
		}
	}

	// 2. Korean localization renders properly
	app.SetLanguage("ko")
	app.openSettingsModal()
	koSettings := ansi.Strip(app.View())
	if !strings.Contains(koSettings, "오픈소스 라이선스") || !strings.Contains(koSettings, "보기 ▸") {
		t.Fatalf("expected Korean Open Source Licenses row in ModalSettings:\n%s", koSettings)
	}
	koLicIdx := -1
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowLicenses {
			koLicIdx = i
			break
		}
	}
	if koLicIdx < 0 {
		t.Fatalf("expected settingsRowLicenses in settingsRowIDs()")
	}
	app.activateSettingsRow(koLicIdx)
	koLicView := app.View()
	assertNoMissingBg(t, "ModalLicensesKO", koLicView)
	if !strings.Contains(ansi.Strip(koLicView), "오픈소스 라이선스") {
		t.Fatalf("expected Korean title in ModalLicenses:\n%s", ansi.Strip(koLicView))
	}

	// 3. Scrolling works at compact height via keyboard & mouse wheel
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	_ = app.View()
	if app.modal.LicensesTotal <= app.modal.LicensesViewH {
		t.Fatalf("expected scrollable licenses content at height=20, got total=%d viewH=%d", app.modal.LicensesTotal, app.modal.LicensesViewH)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if app.modal.LicensesOffset != 1 {
		t.Fatalf("expected j key to scroll LicensesOffset to 1, got %d", app.modal.LicensesOffset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if app.modal.LicensesOffset <= 1 {
		t.Fatalf("expected PgDown to scroll LicensesOffset further, got %d", app.modal.LicensesOffset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	prevOff := app.modal.LicensesOffset
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + 2,
		Y:      app.modal.ContentY + 3,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelUp,
	})
	if app.modal.LicensesOffset >= prevOff {
		t.Fatalf("expected mouse wheel up to decrease LicensesOffset from %d, got %d", prevOff, app.modal.LicensesOffset)
	}

	// 4. Esc returns cleanly to ModalSettings, and Esc again closes to ModalNone
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalSettings {
		t.Fatalf("expected Esc from ModalLicenses to return to ModalSettings, got %v", app.modal.Kind)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected Esc from ModalSettings to close to ModalNone, got %v", app.modal.Kind)
	}

	// 5. Enter and top-right close button also close cleanly
	app.openSettingsModal()
	app.activateSettingsRow(koLicIdx)
	_ = app.View()
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.modal.Kind != ModalSettings {
		t.Fatalf("expected Enter from ModalLicenses to return to ModalSettings, got %v", app.modal.Kind)
	}
	app.activateSettingsRow(koLicIdx)
	_ = app.View()
	var closeHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == "modal:close" {
			closeHit = &app.modal.RelHits[i]
			break
		}
	}
	if closeHit == nil {
		t.Fatalf("expected modal:close hit in ModalLicenses")
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + closeHit.X1,
		Y:      app.modal.ContentY + closeHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected clicking close button to close ModalLicenses to ModalNone, got %v", app.modal.Kind)
	}
}

func TestCommitListClickDetailToggleAndQuickPreview(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.Update(tea.WindowSizeMsg{Width: 160, Height: 44})
	app.activeView = ViewCommits
	app.commits = []git.Commit{
		{
			Hash:      "1111111111111111111111111111111111111111",
			ShortHash: "1111111",
			Subject:   "first commit with tags that wrap in narrow vertical split",
			Author:    "alice",
			Refs: []git.Ref{
				{Name: "main", Type: "branch", IsHead: true},
				{Name: "v1.0.0-alpha.1", Type: "tag"},
				{Name: "v1.0.0-alpha.2", Type: "tag"},
			},
		},
	}
	for i := 1; i < 30; i++ {
		h := fmt.Sprintf("%040x", i+1)
		app.commits = append(app.commits, git.Commit{
			Hash:      h,
			ShortHash: h[:7],
			Subject:   fmt.Sprintf("commit %d", i),
			Author:    "bob",
		})
	}
	app.graphRows = git.BuildGraph(app.commits)
	app.invalidateCommitVisualRows()

	sidebarW, mainW, _, topH, _ := app.layout()
	leftW, _ := app.commitsSplitWidths(mainW)
	commitX := 1 + sidebarW + 1 + 5
	wideCommitX := 1 + sidebarW + 1 + leftW + 10 // inside full-width list when detailHidden, in right detail pane when split
	contentTop := app.contentTopY()

	findCommitRowY := func(cIdx int) int {
		for i, vr := range app.commitsView.VisualRows {
			if vr.CommitIdx == cIdx && !vr.IsTagRow && !vr.IsConnector {
				return contentTop + i - app.commitsView.Offset
			}
		}
		t.Fatalf("could not find visual row for commit %d", cIdx)
		return 0
	}

	// 1. With detailHidden=true, single-click reopens detail pane and preserves vertical layoutMode
	app.layoutMode = "vertical"
	app.detailHidden = true
	app.invalidateCommitVisualRows()
	_ = app.View()
	row1Y := findCommitRowY(1)
	app.Update(tea.MouseMsg{X: commitX, Y: row1Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detailHidden || !app.isDetailPaneVisible() {
		t.Fatalf("expected single-click on commit row to reopen detail pane (detailHidden=false)")
	}
	if app.layoutMode != "vertical" || app.isHorizontalLayout() {
		t.Fatalf("expected vertical layoutMode restored on single-click, got layoutMode=%q", app.layoutMode)
	}
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected single-click not to open modal, got %v", app.modal.Kind)
	}
	if app.commitsView.Cursor != 1 {
		t.Fatalf("expected cursor=1 after single-click, got %d", app.commitsView.Cursor)
	}
	assertNoMissingBg(t, "CommitSingleClickReopenVertical", app.View())

	// 2. With detailHidden=true and horizontal layoutMode, single-click reopens detail pane and preserves horizontal layoutMode
	app.layoutMode = "horizontal"
	app.setDetailHidden(true)
	app.commitsView.LastClickIdx = -1
	app.commitsView.LastClickTime = time.Time{}
	app.invalidateCommitVisualRows()
	_ = app.View()
	row2Y := findCommitRowY(2)
	app.Update(tea.MouseMsg{X: commitX, Y: row2Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detailHidden || !app.isDetailPaneVisible() {
		t.Fatalf("expected single-click in horizontal mode to reopen detail pane")
	}
	if app.layoutMode != "horizontal" || !app.isHorizontalLayout() {
		t.Fatalf("expected horizontal layoutMode preserved on single-click, got layoutMode=%q", app.layoutMode)
	}
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected single-click not to open modal, got %v", app.modal.Kind)
	}
	assertNoMissingBg(t, "CommitSingleClickReopenHorizontal", app.View())

	// 3. Double-click starting from detailHidden=false (vertical & horizontal): opens ModalQuickPreview AND sets detailHidden=true
	for _, mode := range []string{"vertical", "horizontal"} {
		app.layoutMode = mode
		app.setDetailHidden(false)
		app.commitsView.LastClickIdx = -1
		app.commitsView.LastClickTime = time.Time{}
		app.invalidateCommitVisualRows()
		_ = app.View()
		y0 := findCommitRowY(0)
		app.Update(tea.MouseMsg{X: commitX, Y: y0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		_ = app.View()
		app.Update(tea.MouseMsg{X: commitX, Y: y0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if app.modal.Kind != ModalQuickPreview || app.modal.QuickPreview.Kind != "commit" || app.modal.QuickPreview.Hash != app.commits[0].Hash {
			t.Fatalf("%s (detailHidden started false): expected ModalQuickPreview for commit 0, got kind=%v qp=%+v", mode, app.modal.Kind, app.modal.QuickPreview)
		}
		if !app.detailHidden || app.isDetailPaneVisible() {
			t.Fatalf("%s (detailHidden started false): expected detailHidden=true when ModalQuickPreview opens", mode)
		}
		assertNoMissingBg(t, "DoubleClickFromOpen_"+mode, app.View())
		app.closeModal()
		if app.detailHidden || !app.isDetailPaneVisible() {
			t.Fatalf("%s (detailHidden started false): expected closing ModalQuickPreview to restore detailHidden=false", mode)
		}

		// A fresh 3rd click keeps detailHidden=false without re-opening ModalQuickPreview
		app.Update(tea.MouseMsg{X: commitX, Y: y0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if app.modal.Kind != ModalNone {
			t.Fatalf("%s: 3rd click after modal close should not re-open ModalQuickPreview, got %v", mode, app.modal.Kind)
		}
		if app.detailHidden {
			t.Fatalf("%s: 3rd click after modal close should reopen detailHidden=false", mode)
		}
	}

	// 4. Double-click starting from detailHidden=true in vertical mode (including right half wideCommitX and shifted visual rows when View() runs between clicks)
	app.layoutMode = "vertical"
	app.setDetailHidden(true)
	app.commitsView.LastClickIdx = -1
	app.commitsView.LastClickTime = time.Time{}
	app.invalidateCommitVisualRows()
	_ = app.View()
	y1 := findCommitRowY(1)
	app.Update(tea.MouseMsg{X: wideCommitX, Y: y1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detailHidden {
		t.Fatalf("expected Click 1 from detailHidden=true to set detailHidden=false")
	}
	_ = app.View() // Re-renders split vertical layout; commit 0 tags wrap and wideCommitX is now in right pane
	app.Update(tea.MouseMsg{X: wideCommitX, Y: y1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalQuickPreview || app.modal.QuickPreview.Kind != "commit" || app.modal.QuickPreview.Hash != app.commits[1].Hash {
		t.Fatalf("vertical (detailHidden started true): expected ModalQuickPreview for commit 1, got kind=%v qp=%+v", app.modal.Kind, app.modal.QuickPreview)
	}
	if !app.detailHidden || app.isDetailPaneVisible() {
		t.Fatalf("vertical (detailHidden started true): expected detailHidden=true after double-click")
	}
	assertNoMissingBg(t, "DoubleClickFromHidden_vertical", app.View())
	app.closeModal()
	if !app.detailHidden || app.isDetailPaneVisible() {
		t.Fatalf("vertical (detailHidden started true): expected closing ModalQuickPreview to keep detailHidden=true")
	}

	// 5. Double-click starting from detailHidden=true in horizontal mode (including row below topH where detail pane sits after Click 1)
	app.layoutMode = "horizontal"
	app.setDetailHidden(true)
	app.commitsView.LastClickIdx = -1
	app.commitsView.LastClickTime = time.Time{}
	app.invalidateCommitVisualRows()
	_ = app.View()
	lowIdx := topH + 3
	if lowIdx >= len(app.commits) {
		lowIdx = len(app.commits) - 1
	}
	yLow := findCommitRowY(lowIdx)
	if yLow-contentTop < topH {
		t.Fatalf("expected target commit row %d to be below topH=%d (relY=%d)", lowIdx, topH, yLow-contentTop)
	}
	app.Update(tea.MouseMsg{X: commitX, Y: yLow, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detailHidden {
		t.Fatalf("expected horizontal Click 1 from detailHidden=true to set detailHidden=false")
	}
	_ = app.View() // Re-renders horizontal split; yLow is now inside the bottom detail pane
	app.Update(tea.MouseMsg{X: commitX, Y: yLow, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.modal.Kind != ModalQuickPreview || app.modal.QuickPreview.Kind != "commit" || app.modal.QuickPreview.Hash != app.commits[lowIdx].Hash {
		t.Fatalf("horizontal (detailHidden started true): expected ModalQuickPreview for commit %d, got kind=%v qp=%+v", lowIdx, app.modal.Kind, app.modal.QuickPreview)
	}
	if !app.detailHidden || app.isDetailPaneVisible() {
		t.Fatalf("horizontal (detailHidden started true): expected detailHidden=true after double-click")
	}
	assertNoMissingBg(t, "DoubleClickFromHidden_horizontal", app.View())
	app.closeModal()
	if !app.detailHidden || app.isDetailPaneVisible() {
		t.Fatalf("horizontal (detailHidden started true): expected closing ModalQuickPreview to keep detailHidden=true")
	}
}

func TestStandaloneAppFontSettingInSettingsModal(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	// 1. With SPARKLEGIT_APP unset, Font / 글꼴 row must NOT be shown in ModalSettings.
	t.Setenv("SPARKLEGIT_APP", "")
	t.Setenv("SPARKLEGIT_APP_FONT", "")
	t.Setenv("SPARKLEGIT_APP_FONT_FILE", "")

	nonApp := makeTestApp()
	nonApp.SetTransparent(false)
	if !nonApp.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	nonApp.SetLanguage("en")
	nonApp.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	nonApp.welcome.Active = false
	nonApp.openSettingsModal()
	nonAppSettingsEN := ansi.Strip(nonApp.View())
	if strings.Contains(nonAppSettingsEN, "JetBrainsMono") || strings.Contains(nonAppSettingsEN, "Aa  Font") {
		t.Fatalf("did not expect Font row when SPARKLEGIT_APP is unset:\n%s", nonAppSettingsEN)
	}
	nonApp.SetLanguage("ko")
	nonAppSettingsKO := ansi.Strip(nonApp.View())
	if strings.Contains(nonAppSettingsKO, "글꼴") {
		t.Fatalf("did not expect Korean 글꼴 row when SPARKLEGIT_APP is unset:\n%s", nonAppSettingsKO)
	}

	// 2. With SPARKLEGIT_APP=1 and SPARKLEGIT_APP_FONT_FILE=tempPath, Font row is shown and interactive.
	tempPath := filepath.Join(t.TempDir(), "app_font.json")
	t.Setenv("SPARKLEGIT_APP", "1")
	t.Setenv("SPARKLEGIT_APP_FONT", "")
	t.Setenv("SPARKLEGIT_APP_FONT_SIZE", "")
	t.Setenv("SPARKLEGIT_APP_FONT_FILE", tempPath)

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.SetLanguage("en")
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false

	app.openSettingsModal()
	enView := app.View()
	assertNoMissingBg(t, "ModalSettingsWithFontEN", enView)
	enPlain := ansi.Strip(enView)
	if !strings.Contains(enPlain, "Font") || !strings.Contains(enPlain, "Default (JetBrainsMono)") {
		t.Fatalf("expected English Font row in ModalSettings:\n%s", enPlain)
	}

	// Korean localization
	app.SetLanguage("ko")
	koView := app.View()
	assertNoMissingBg(t, "ModalSettingsWithFontKO", koView)
	koPlain := ansi.Strip(koView)
	if !strings.Contains(koPlain, "글꼴") || !strings.Contains(koPlain, "기본 (D2Coding)") {
		t.Fatalf("expected Korean 글꼴 row in ModalSettings:\n%s", koPlain)
	}

	// Click the Font row -> opens ModalAppFont
	fontRowIdx := -1
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowAppFont {
			fontRowIdx = i
			break
		}
	}
	if fontRowIdx < 0 {
		t.Fatalf("expected settingsRowAppFont in settingsRowIDs()")
	}
	fontHitID := fmt.Sprintf("settings:item:%d", fontRowIdx)
	var fontHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == fontHitID {
			fontHit = &app.modal.RelHits[i]
			break
		}
	}
	if fontHit == nil {
		t.Fatalf("expected %s hit for Font row, got %+v", fontHitID, app.modal.RelHits)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + fontHit.X1 + 1,
		Y:      app.modal.ContentY + fontHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalAppFont || !app.modal.ReturnToSettings {
		t.Fatalf("expected clicking Font row to open ModalAppFont with ReturnToSettings=true, got kind=%v return=%v", app.modal.Kind, app.modal.ReturnToSettings)
	}

	fontModalView := app.View()
	assertNoMissingBg(t, "ModalAppFont", fontModalView)
	fontModalPlain := ansi.Strip(fontModalView)
	if !strings.Contains(fontModalPlain, "비워두면 기본 D2Coding") {
		t.Fatalf("expected Korean font modal hint mentioning D2Coding, got:\n%s", fontModalPlain)
	}

	// Enter "D2Coding" and press Enter -> writes JSON and returns to ModalSettings
	for _, r := range "D2Coding" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if app.appFontName != "D2Coding" {
		t.Fatalf("expected app.appFontName == %q, got %q", "D2Coding", app.appFontName)
	}
	if app.modal.Kind != ModalSettings {
		t.Fatalf("expected Enter in ModalAppFont to return to ModalSettings, got %v", app.modal.Kind)
	}

	raw, err := os.ReadFile(tempPath)
	if err != nil {
		t.Fatalf("expected %s to be written: %v", tempPath, err)
	}
	if !strings.Contains(string(raw), `"font_name":"D2Coding"`) {
		t.Fatalf("expected JSON to contain %q, got %s", `"font_name":"D2Coding"`, string(raw))
	}
	var payload appFontWritePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("failed to unmarshal %s: %v", tempPath, err)
	}
	if payload.FontName != "D2Coding" || payload.FontSize != 13.5 {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	// Settings modal now displays D2Coding in the Font row
	updatedSettings := ansi.Strip(app.View())
	if !strings.Contains(updatedSettings, "D2Coding ▸") {
		t.Fatalf("expected Settings Font row to display %q:\n%s", "D2Coding ▸", updatedSettings)
	}

	// Open Source Licenses remains accessible when standalone Font row is present
	licIdx := -1
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowLicenses {
			licIdx = i
			break
		}
	}
	if licIdx < 0 {
		t.Fatalf("expected settingsRowLicenses in standalone settingsRowIDs()")
	}
	app.activateSettingsRow(licIdx)
	if app.modal.Kind != ModalLicenses || !app.modal.ReturnToSettings {
		t.Fatalf("expected licenses row in standalone Settings to open ModalLicenses, got kind=%v return=%v", app.modal.Kind, app.modal.ReturnToSettings)
	}

	// 3. SPARKLEGIT_APP_FONT="D2Coding" initializes cleanly and displays "D2Coding ▸".
	t.Setenv("SPARKLEGIT_APP_FONT", "D2Coding")
	t.Setenv("SPARKLEGIT_APP_FONT_FILE", filepath.Join(t.TempDir(), "missing_font.json"))
	d2App := makeTestApp()
	d2App.SetTransparent(false)
	if !d2App.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	d2App.SetLanguage("ko")
	d2App.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	d2App.welcome.Active = false
	d2App.openSettingsModal()
	d2Settings := ansi.Strip(d2App.View())
	if !strings.Contains(d2Settings, "D2Coding ▸") {
		t.Fatalf("expected SPARKLEGIT_APP_FONT=D2Coding to show %q:\n%s", "D2Coding ▸", d2Settings)
	}
	d2App.openAppFontModal()
	if got := d2App.modal.FontNameInput.Value(); got != "D2Coding" {
		t.Fatalf("expected ModalAppFont input value %q, got %q", "D2Coding", got)
	}
}

func TestGitErrorModalScrollAndFixWithAssistant(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	app := makeTestApp()
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.SetLanguage("ko")
	app.cfg.AIAgent = "claude"
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 28})
	app.activeView = ViewLocalChanges

	var longLines []string
	longLines = append(longLines, "To github.com:org/sparklegit.git")
	longLines = append(longLines, " ! [rejected]        main -> main (non-fast-forward)")
	longLines = append(longLines, "error: failed to push some refs to 'github.com:org/sparklegit.git'")
	for i := 1; i <= 25; i++ {
		longLines = append(longLines, fmt.Sprintf("hint: line %02d updates were rejected because remote contains work you do not have locally", i))
	}
	errMsg := strings.Join(longLines, "\n")

	// 1. gitOpDoneMsg with error opens ModalGitError preserving multi-line body
	app.Update(gitOpDoneMsg{
		repoPath: app.activeRepoPath(),
		action:   "Push",
		err:      fmt.Errorf("%s", errMsg),
	})
	if app.modal.Kind != ModalGitError {
		t.Fatalf("expected ModalGitError after gitOpDoneMsg error, got %v", app.modal.Kind)
	}
	if app.modal.ErrorTitle != "Push failed" {
		t.Fatalf("expected ErrorTitle 'Push failed', got %q", app.modal.ErrorTitle)
	}
	if !strings.Contains(app.modal.ErrorBody, "non-fast-forward") || !strings.Contains(app.modal.ErrorBody, "line 25") {
		t.Fatalf("expected full multi-line ErrorBody preserved, got %q", app.modal.ErrorBody)
	}
	if app.statusErr == "" {
		t.Fatalf("expected statusErr set as well")
	}

	// Render Korean modal and verify opaque backgrounds + Korean buttons
	koView := app.View()
	assertNoMissingBg(t, "ModalGitError_ko", koView)
	koPlain := ansi.Strip(koView)
	if !strings.Contains(koPlain, "Push failed") || !strings.Contains(koPlain, "Assistant로 해결") || !strings.Contains(koPlain, "닫기") {
		t.Fatalf("expected Korean Git error modal title and buttons, got:\n%s", koPlain)
	}
	if app.modal.ErrorViewH <= 0 || app.modal.ErrorTotal <= app.modal.ErrorViewH {
		t.Fatalf("expected scrollable error modal (ErrorTotal > ErrorViewH), got total=%d viewH=%d", app.modal.ErrorTotal, app.modal.ErrorViewH)
	}

	// 2. Scroll with j / k / mouse wheel
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if app.modal.ErrorOffset != 1 {
		t.Fatalf("expected 'j' to scroll ErrorOffset to 1, got %d", app.modal.ErrorOffset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if app.modal.ErrorOffset != 0 {
		t.Fatalf("expected 'k' to scroll ErrorOffset back to 0, got %d", app.modal.ErrorOffset)
	}
	app.Update(tea.MouseMsg{X: app.modal.ContentX + 4, Y: app.modal.ContentY + app.modal.ErrorTopY + 1, Button: tea.MouseButtonWheelDown})
	if app.modal.ErrorOffset == 0 {
		t.Fatalf("expected wheel down to advance ErrorOffset > 0")
	}
	prevOff := app.modal.ErrorOffset
	app.Update(tea.MouseMsg{X: app.modal.ContentX + 4, Y: app.modal.ContentY + app.modal.ErrorTopY + 1, Button: tea.MouseButtonWheelUp})
	if app.modal.ErrorOffset >= prevOff {
		t.Fatalf("expected wheel up to reduce ErrorOffset from %d, got %d", prevOff, app.modal.ErrorOffset)
	}

	// 3. Seed an existing AI conversation to verify fixGitErrorWithAssistant starts a fresh chat
	app.aiChat.CurrentSessionID = "old-session-123"
	app.aiChat.CLISessionID = "cli-old-456"
	app.aiChat.Entries = []aiChatEntry{
		{Role: "user", Content: "previous unrelated question"},
		{Role: "assistant", Content: "previous unrelated answer"},
	}

	// Click "git_err:fix_ai"
	var fixHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == "git_err:fix_ai" {
			fixHit = &app.modal.RelHits[i]
			break
		}
	}
	if fixHit == nil {
		t.Fatalf("expected git_err:fix_ai hit region, got %+v", app.modal.RelHits)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + fixHit.X1 + 1,
		Y:      app.modal.ContentY + fixHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected clicking git_err:fix_ai to close modal, got %v", app.modal.Kind)
	}
	if app.activeView != ViewCommits {
		t.Fatalf("expected ViewLocalChanges to switch to ViewCommits so AI drawer is visible, got %v", app.activeView)
	}
	if !app.aiPanelOpen || app.focus != FocusAI || !app.isAIDrawerVisible() {
		t.Fatalf("expected AI drawer open and focused, got open=%v focus=%v visible=%v", app.aiPanelOpen, app.focus, app.isAIDrawerVisible())
	}
	hasOldSession := false
	for _, s := range app.aiChat.Sessions {
		if s.ID == "old-session-123" {
			hasOldSession = true
			break
		}
	}
	if !hasOldSession {
		t.Fatalf("expected previous AI session saved before starting fresh chat, got %+v", app.aiChat.Sessions)
	}
	if app.aiChat.CurrentSessionID == "old-session-123" || app.aiChat.CLISessionID != "" {
		t.Fatalf("expected fresh session state (new session ID, cleared CLISessionID), got sid=%q cli=%q", app.aiChat.CurrentSessionID, app.aiChat.CLISessionID)
	}
	if len(app.aiChat.Entries) != 1 || app.aiChat.Entries[0].Role != "user" {
		t.Fatalf("expected 1 fresh user prompt entry, got %+v", app.aiChat.Entries)
	}
	if !strings.Contains(app.aiChat.Entries[0].Content, "Push failed") || !strings.Contains(app.aiChat.Entries[0].Content, "non-fast-forward") {
		t.Fatalf("expected queued prompt to contain error title & body, got %q", app.aiChat.Entries[0].Content)
	}
	// Stop any background stream started by submitAIHelperText before continuing
	app.stopAIHelper()

	// 4. When AI is disabled (AgentOff), git_err:fix_ai is hidden & clicking git_err:close closes modal
	app.SetLanguage("en")
	app.cfg.AIAgent = ai.AgentOff
	app.Update(gitOpDoneMsg{
		repoPath: app.activeRepoPath(),
		action:   "Pull",
		err:      fmt.Errorf("fatal: couldn't find remote ref main"),
	})
	if app.modal.Kind != ModalGitError {
		t.Fatalf("expected ModalGitError when AI disabled, got %v", app.modal.Kind)
	}
	enView := app.View()
	assertNoMissingBg(t, "ModalGitError_ai_off", enView)
	enPlain := ansi.Strip(enView)
	if strings.Contains(enPlain, "Fix with Assistant") {
		t.Fatalf("expected Fix with Assistant hidden when AgentOff, got:\n%s", enPlain)
	}
	if !strings.Contains(enPlain, "Close") {
		t.Fatalf("expected Close button in English, got:\n%s", enPlain)
	}
	var closeHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == "git_err:fix_ai" {
			t.Fatalf("expected no git_err:fix_ai hit region when AgentOff")
		}
		if app.modal.RelHits[i].ID == "git_err:close" {
			closeHit = &app.modal.RelHits[i]
		}
	}
	if closeHit == nil {
		t.Fatalf("expected git_err:close hit region, got %+v", app.modal.RelHits)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + closeHit.X1 + 1,
		Y:      app.modal.ContentY + closeHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected clicking git_err:close to close modal, got %v", app.modal.Kind)
	}
}

func TestBulkCommitChecksLoadedAndRender(t *testing.T) {
	app := makeTestApp()
	if cmd := app.loadRecentCommitChecksCmd(); cmd != nil {
		t.Fatalf("expected nil loadRecentCommitChecksCmd when ghClient/repo missing")
	}

	app.repoInfo.GitHubOwner = "octo"
	app.repoInfo.GitHubRepo = "demo"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/octo/demo/actions/runs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{
			"workflow_runs": [
				{"name":"ci","head_sha":%q,"status":"completed","conclusion":"success"},
				{"name":"lint","head_sha":%q,"status":"completed","conclusion":"failure"},
				{"name":"deploy","head_sha":%q,"status":"in_progress","conclusion":""}
			]
		}`, app.commits[0].Hash, app.commits[1].Hash, app.commits[2].Hash)
	}))
	defer srv.Close()

	gh := github.NewClient("tok")
	if err := gh.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}
	app.ghClient = gh

	cmd := app.loadRecentCommitChecksCmd()
	if cmd == nil {
		t.Fatalf("expected non-nil loadRecentCommitChecksCmd")
	}
	msg, ok := cmd().(bulkCommitChecksLoadedMsg)
	if !ok {
		t.Fatalf("expected bulkCommitChecksLoadedMsg, got %T", msg)
	}
	if msg.err != nil {
		t.Fatalf("bulkCommitChecksLoadedMsg err: %v", msg.err)
	}

	// Pre-seed a pending entry on commit[2] to verify pending gets updated,
	// and verify detailed finalized entries are preserved.
	app.commitChecks[app.commits[2].Hash] = &github.CheckSummary{State: "pending", Total: 1, Pending: 1}
	app.Update(bulkCommitChecksLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		checks: map[string]*github.CheckSummary{
			app.commits[0].Hash: msg.checks[app.commits[0].Hash],
			app.commits[1].Hash: msg.checks[app.commits[1].Hash],
			app.commits[2].Hash: msg.checks[app.commits[2].Hash],
		},
	})

	if got := app.commitChecks[app.commits[0].Hash]; got == nil || got.State != "success" {
		t.Fatalf("commit 0 check = %+v, want success", got)
	}
	if got := app.commitChecks[app.commits[1].Hash]; got == nil || got.State != "failure" {
		t.Fatalf("commit 1 check = %+v, want failure", got)
	}
	if got := app.commitChecks[app.commits[2].Hash]; got == nil || got.State != "pending" {
		t.Fatalf("commit 2 check = %+v, want pending", got)
	}

	// Updating pending -> success overwrites pending, while finalized detailed check is preserved.
	app.Update(bulkCommitChecksLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.ghGen,
		checks: map[string]*github.CheckSummary{
			app.commits[0].Hash: {State: "failure", Total: 1, Failure: 1},
			app.commits[2].Hash: {State: "success", Total: 1, Success: 1},
		},
	})
	if got := app.commitChecks[app.commits[0].Hash]; got == nil || got.State != "success" {
		t.Fatalf("expected finalized detailed check for commit 0 to be preserved, got %+v", got)
	}
	if got := app.commitChecks[app.commits[2].Hash]; got == nil || got.State != "success" {
		t.Fatalf("expected pending check for commit 2 to update to success, got %+v", got)
	}

	// Restore commit 2 to pending so all three badge types render at once in renderCommitsPane.
	app.commitChecks[app.commits[2].Hash] = &github.CheckSummary{State: "pending", Total: 1, Pending: 1}
	app.invalidateCommitVisualRows()
	out := ansi.Strip(app.renderCommitsPane(120, 10))
	for _, badge := range []string{"✓", "✗", "●"} {
		if !strings.Contains(out, badge) {
			t.Fatalf("expected CI badge %q in renderCommitsPane output:\n%s", badge, out)
		}
	}
}

func TestPullConflictResultOpensMergeResolutionScreen(t *testing.T) {
	app := makeTestApp()
	app.cfg.AIAgent = "claude"
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 32})

	longLines := make([]string, 0, 45)
	longLines = append(longLines, "package main", "<<<<<<< HEAD", "localA", "localB", "||||||| base", "baseLine", "=======", "remoteA", ">>>>>>> origin/main")
	for i := 1; i <= 30; i++ {
		longLines = append(longLines, fmt.Sprintf("ctxLine%02d()", i))
	}

	conflicts := []git.ConflictFile{
		{Path: "src/main.go", Content: strings.Join(longLines, "\n") + "\n"},
		{Path: "pkg/util.go", Content: "<<<<<<< HEAD\noursUtil\n=======\ntheirsUtil\n>>>>>>> origin/main\n"},
	}

	app.Update(gitOpDoneMsg{repoPath: app.activeRepoPath(), action: "Pull", err: errors.New("merge conflict"), conflicts: conflicts})
	if app.modal.Kind != ModalMergeConflict {
		t.Fatalf("expected merge resolution screen, got %v", app.modal.Kind)
	}

	assertNoWidthOverflow := func(label string, view string) string {
		t.Helper()
		plain := ansi.Strip(view)
		for i, ln := range strings.Split(plain, "\n") {
			if w := ansi.StringWidth(ln); w > app.width {
				t.Fatalf("%s line %d width=%d exceeds %d: %q", label, i, w, app.width, ln)
			}
		}
		return plain
	}

	// 1. Korean 3-column layout & hit regions
	koPlain := assertNoWidthOverflow("ko_conflict", app.View())
	for _, want := range []string{
		"병합 충돌 (2개 파일)", "src/main.go", "충돌 파일", "현재 · HEAD", "수신 · Incoming",
		"충돌 #1", "localA", "remoteA", "← 이전", "다음 →", "Assistant로 해결",
		"둘 다 적용", "편집기", "스테이지", "병합 중단", "병합 완료", "새로고침",
	} {
		if !strings.Contains(koPlain, want) {
			t.Fatalf("expected %q in Korean conflict view:\n%s", want, koPlain)
		}
	}
	for _, unwanted := range []string{"현재 적용", "수신 적용"} {
		if strings.Contains(koPlain, unwanted) {
			t.Fatalf("did not expect %q in Korean text conflict footer:\n%s", unwanted, koPlain)
		}
	}
	if strings.Contains(koPlain, "baseLine") {
		t.Fatalf("did not expect diff3 base marker content in side-by-side panes:\n%s", koPlain)
	}

	wantIDs := []string{
		"conflict:refresh", "modal:close",
		"conflict:prev_file", "conflict:next_file", "conflict:fix_ai",
		"conflict:ours", "conflict:theirs", "conflict:both",
		"conflict:open", "conflict:stage", "conflict:abort", "conflict:complete",
		"conflict:dir:src", "conflict:file:0", "conflict:dir:pkg", "conflict:file:1",
	}
	hitMap := make(map[string]modalHit)
	for _, h := range app.modal.RelHits {
		hitMap[h.ID] = h
	}
	for _, id := range wantIDs {
		if _, ok := hitMap[id]; !ok {
			t.Fatalf("expected hit region %q, got %+v", id, app.modal.RelHits)
		}
	}

	// 2. Folder collapse/expand and file click selection
	app.handleModalAction("conflict:dir:src")
	_ = app.View()
	for _, h := range app.modal.RelHits {
		if h.ID == "conflict:file:0" {
			t.Fatalf("expected src/main.go to be hidden when dir src is collapsed")
		}
	}
	app.handleModalAction("conflict:dir:src")
	_ = app.View()

	// 3. Prev/Next file switching & diff scrolling (defaults to file tree focus = 0)
	if app.modal.ConflictFocus != 0 {
		t.Fatalf("expected initial ConflictFocus=0, got %d", app.modal.ConflictFocus)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	if app.modal.ConflictCursor != 1 {
		t.Fatalf("expected ']' to switch to file 1, got %d", app.modal.ConflictCursor)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	if app.modal.ConflictCursor != 0 {
		t.Fatalf("expected '[' to switch back to file 0, got %d", app.modal.ConflictCursor)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyTab})
	if app.modal.ConflictFocus != 1 {
		t.Fatalf("expected Tab to switch focus to diff pane (1), got %d", app.modal.ConflictFocus)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if app.modal.ConflictScroll != 1 {
		t.Fatalf("expected 'j' to scroll diff down to 1, got %d", app.modal.ConflictScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyPgDown})
	if app.modal.ConflictScroll <= 1 {
		t.Fatalf("expected PgDown to advance diff scroll, got %d", app.modal.ConflictScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyShiftTab})
	if app.modal.ConflictFocus != 0 {
		t.Fatalf("expected Shift+Tab to return focus to file tree pane (0), got %d", app.modal.ConflictFocus)
	}

	// Mouse wheel over tree scrolls tree; over diff scrolls diff
	app.Update(tea.MouseMsg{X: app.modal.ConflictDiffX1 + 2, Y: app.modal.ContentY + app.modal.ConflictTopY, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp})
	prevScroll := app.modal.ConflictScroll
	app.Update(tea.MouseMsg{X: app.modal.ConflictDiffX1 - 2, Y: app.modal.ContentY + app.modal.ConflictTopY, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if app.modal.ConflictScroll != prevScroll {
		t.Fatalf("expected wheel over left tree not to change ConflictScroll")
	}

	// 4. Localized Abort confirm dialog (Korean & English)
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "abort_merge" || app.modal.Confirm.Title != "병합 중단" {
		t.Fatalf("expected Korean abort confirmation, got kind=%v action=%q title=%q", app.modal.Kind, app.modal.Confirm.Action, app.modal.Confirm.Title)
	}
	app.handleModalAction("confirm:cancel")
	if app.modal.Kind != ModalMergeConflict || len(app.modal.Conflicts) != 2 {
		t.Fatalf("cancelling abort should restore conflict screen, got kind=%v files=%d", app.modal.Kind, len(app.modal.Conflicts))
	}

	app.SetLanguage("en")
	app.modal.ConflictScroll = 0
	enPlain := assertNoWidthOverflow("en_conflict", app.View())
	for _, want := range []string{
		"Merge Conflicts (2 files)", "Conflicted Files", "Current · HEAD", "Incoming · Theirs",
		"Conflict #1", "Fix with Assistant", "Apply Both", "Editor", "Stage", "Abort", "Complete", "Refresh",
	} {
		if !strings.Contains(enPlain, want) {
			t.Fatalf("expected %q in English conflict view:\n%s", want, enPlain)
		}
	}
	if strings.Contains(enPlain, "Ours") {
		t.Fatalf("did not expect \"Ours\" button in English text conflict footer:\n%s", enPlain)
	}
	app.handleModalAction("conflict:abort")
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Title != "Abort merge?" {
		t.Fatalf("expected English abort confirmation, got kind=%v title=%q", app.modal.Kind, app.modal.Confirm.Title)
	}
	app.handleModalAction("confirm:cancel")

	// 4b. Whole-file apply confirmation dialogs (ours / theirs / both) & cancel preserves same file
	app.selectConflictFile(1)
	app.modal.ConflictFocus = 1
	app.SetLanguage("ko")
	if cmd := app.handleModalAction("conflict:ours"); cmd != nil {
		t.Fatalf("expected conflict:ours to open confirmation without immediate command")
	}
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "resolve_conflict" ||
		app.modal.Confirm.Message != "pkg/util.go 파일 전체에 '현재 (HEAD)' 내용을 적용하고 스테이지할까요?" {
		t.Fatalf("unexpected Korean ours confirm state: kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.handleModalAction("confirm:cancel")
	if app.modal.Kind != ModalMergeConflict || app.modal.ConflictCursor != 1 || app.modal.ConflictFocus != 1 {
		t.Fatalf("expected cancel to return to same file & focus, got kind=%v cursor=%d focus=%d", app.modal.Kind, app.modal.ConflictCursor, app.modal.ConflictFocus)
	}

	app.handleModalAction("conflict:theirs")
	if app.modal.Kind != ModalConfirm ||
		app.modal.Confirm.Message != "pkg/util.go 파일 전체에 '수신 (Incoming)' 내용을 적용하고 스테이지할까요?" {
		t.Fatalf("unexpected Korean theirs confirm state: kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalMergeConflict || app.modal.ConflictCursor != 1 {
		t.Fatalf("expected Esc to return to same file, got kind=%v cursor=%d", app.modal.Kind, app.modal.ConflictCursor)
	}

	app.handleModalAction("conflict:both")
	if app.modal.Kind != ModalConfirm ||
		app.modal.Confirm.Message != "pkg/util.go 파일 전체에 '둘 다' 내용을 적용하고 스테이지할까요?" {
		t.Fatalf("unexpected Korean both confirm state: kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if app.modal.Kind != ModalMergeConflict || app.modal.ConflictCursor != 1 {
		t.Fatalf("expected 'n' to return to same file, got kind=%v cursor=%d", app.modal.Kind, app.modal.ConflictCursor)
	}

	app.SetLanguage("en")
	for _, tc := range []struct {
		id   string
		want string
	}{
		{"conflict:ours", "Apply 'Current (HEAD)' to the entire pkg/util.go and stage?"},
		{"conflict:theirs", "Apply 'Incoming (Theirs)' to the entire pkg/util.go and stage?"},
		{"conflict:both", "Apply both sides to the entire pkg/util.go and stage?"},
	} {
		app.handleModalAction(tc.id)
		if app.modal.Kind != ModalConfirm || app.modal.Confirm.Message != tc.want {
			t.Fatalf("%s: expected message %q, got kind=%v msg=%q", tc.id, tc.want, app.modal.Kind, app.modal.Confirm.Message)
		}
		app.handleModalAction("confirm:cancel")
	}
	app.selectConflictFile(0)
	app.modal.ConflictFocus = 0

	// 4c. Binary conflict footer keeps [현재 적용 | 수신 적용] / [Ours | Theirs] without Apply Both
	app.openConflictModal([]git.ConflictFile{{Path: "assets/logo.bin", Binary: true}})
	app.SetLanguage("ko")
	binKo := assertNoWidthOverflow("ko_binary_conflict", app.View())
	for _, want := range []string{"현재 적용", "수신 적용"} {
		if !strings.Contains(binKo, want) {
			t.Fatalf("expected %q in Korean binary conflict footer:\n%s", want, binKo)
		}
	}
	if strings.Contains(binKo, "둘 다 적용") {
		t.Fatalf("did not expect \"둘 다 적용\" in Korean binary conflict footer:\n%s", binKo)
	}
	app.SetLanguage("en")
	binEn := assertNoWidthOverflow("en_binary_conflict", app.View())
	for _, want := range []string{"Ours", "Theirs"} {
		if !strings.Contains(binEn, want) {
			t.Fatalf("expected %q in English binary conflict footer:\n%s", want, binEn)
		}
	}
	if strings.Contains(binEn, "Apply Both") {
		t.Fatalf("did not expect \"Apply Both\" in English binary conflict footer:\n%s", binEn)
	}
	app.openConflictModal(conflicts)

	// 5. Fix with Assistant button opens AI chat and hides when AI disabled
	app.handleModalAction("conflict:fix_ai")
	if app.modal.Kind != ModalNone || !app.aiPanelOpen {
		t.Fatalf("expected conflict:fix_ai to close modal and open AI panel, got modal=%v aiOpen=%v", app.modal.Kind, app.aiPanelOpen)
	}
	app.cfg.AIAgent = ai.AgentOff
	app.openConflictModal(conflicts)
	_ = app.View()
	for _, h := range app.modal.RelHits {
		if h.ID == "conflict:fix_ai" {
			t.Fatalf("expected conflict:fix_ai hidden when AI disabled")
		}
	}

	// 6. End-to-end 1-click ResolveConflict("ours") -> Stage -> CompleteMerge in a real temp git repo
	repoDir := t.TempDir()
	runGitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGitCmd("init")
	runGitCmd("config", "user.name", "Test User")
	runGitCmd("config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package main\nvar x = 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "base")
	runGitCmd("checkout", "-b", "side")
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package main\nvar x = 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "side")
	runGitCmd("checkout", "-")
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package main\nvar x = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "main")
	if out, err := exec.Command("git", "-C", repoDir, "merge", "side").CombinedOutput(); err == nil {
		t.Fatalf("expected merge conflict, got success: %s", string(out))
	}

	cfg := &config.Config{OpenRepos: []string{repoDir}, ActiveRepo: 0, Theme: "sparkle-dark", Language: "en"}
	realApp := NewApp(cfg, repoDir)
	realApp.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	c := git.NewClient(repoDir, "")
	realApp.gitClient = c
	realApp.repoInfo = &git.RepoInfo{Name: filepath.Base(repoDir), RootPath: repoDir, CurrentBranch: "main"}
	realFiles, err := c.ConflictFiles()
	if err != nil || len(realFiles) != 1 {
		t.Fatalf("expected 1 real conflict file, got %v err=%v", realFiles, err)
	}
	realApp.openConflictModal(realFiles)
	if cmd := realApp.handleModalAction("conflict:ours"); cmd != nil {
		t.Fatal("expected conflict:ours to open confirmation modal before resolving")
	}
	if realApp.modal.Kind != ModalConfirm || realApp.modal.Confirm.Action != "resolve_conflict" {
		t.Fatalf("expected ModalConfirm for resolve_conflict, got kind=%v confirm=%+v", realApp.modal.Kind, realApp.modal.Confirm)
	}
	resolveCmd := realApp.handleModalAction("confirm:confirm")
	if resolveCmd == nil {
		t.Fatal("expected resolveConflictCmd after confirming")
	}
	resolveMsg := resolveCmd()
	realApp.Update(resolveMsg)
	if realApp.modal.Kind != ModalMergeConflict || len(realApp.modal.Conflicts) != 0 {
		t.Fatalf("expected ModalMergeConflict with 0 remaining conflicts after confirming conflict:ours, got kind=%v files=%+v", realApp.modal.Kind, realApp.modal.Conflicts)
	}
	// Keyboard shortcut '1'/'2'/'3' still resolves directly when conflicts exist (smoke check on '1' with empty conflicts is safe no-op).
	if _, keyCmd := realApp.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}}); keyCmd != nil {
		t.Fatalf("expected '1' with 0 remaining conflicts to be no-op")
	}
	gotContent, err := os.ReadFile(filepath.Join(repoDir, "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotContent) != "package main\nvar x = 1\n" {
		t.Fatalf("expected ours content after conflict:ours, got %q", string(gotContent))
	}
	completeCmd := realApp.handleModalAction("conflict:complete")
	if completeCmd == nil {
		t.Fatal("expected completeMergeCmd")
	}
	completeMsg := completeCmd()
	realApp.Update(completeMsg)
	if realApp.modal.Kind != ModalNone {
		t.Fatalf("expected conflict modal to close after completeMerge, got %v (err=%q)", realApp.modal.Kind, realApp.statusErr)
	}
}

func TestUpdateBadgeAndSettingsAutoUpdateToggle(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false

	// 1. Initially no update badge is rendered on the Settings button.
	toolbarWithout := ansi.Strip(app.renderToolbar(138))
	if !strings.Contains(toolbarWithout, "⚙ 설정") || strings.Contains(toolbarWithout, "설정 N") {
		t.Fatalf("expected clean Settings button without N badge, got %q", toolbarWithout)
	}

	// 2. Receiving updateCheckResultMsg enables the red N badge on the toolbar.
	app.Update(updateCheckResultMsg{
		result: update.Result{
			LatestVersion: "v0.0.9",
			ReleaseURL:    "https://github.com/lawnect/sparklegit/releases/tag/v0.0.9",
			Available:     true,
		},
	})
	if !app.toolbar.ShowUpdateBadge {
		t.Fatalf("expected app.toolbar.ShowUpdateBadge = true after updateCheckResultMsg")
	}

	fullViewKO := app.View()
	assertNoMissingBg(t, "ToolbarWithUpdateBadgeKO", fullViewKO)
	toolbarLineKO := ansi.Strip(strings.Split(fullViewKO, "\n")[1])
	if !strings.Contains(toolbarLineKO, "⚙ 설정 N") {
		t.Fatalf("expected '⚙ 설정 N' in Korean toolbar, got %q", toolbarLineKO)
	}

	// Verify hit region width matches rendered settings pill width (including " N").
	var settingsHit *hitRegion
	for i := range app.toolbar.ToolbarHits {
		if app.toolbar.ToolbarHits[i].ID == "settings" {
			settingsHit = &app.toolbar.ToolbarHits[i]
			break
		}
	}
	if settingsHit == nil {
		t.Fatalf("expected settings hit region in toolbar")
	}
	wantPillW := lipgloss.Width(" ⚙ 설정 N ")
	if gotW := settingsHit.X2 - settingsHit.X1; gotW != wantPillW {
		t.Fatalf("settings hit width = %d, want %d", gotW, wantPillW)
	}

	// Switch to English and check Settings button + ModalSettings update item.
	app.SetLanguage("en")
	fullViewEN := app.View()
	assertNoMissingBg(t, "ToolbarWithUpdateBadgeEN", fullViewEN)
	toolbarLineEN := ansi.Strip(strings.Split(fullViewEN, "\n")[1])
	if !strings.Contains(toolbarLineEN, "⚙ Settings N") {
		t.Fatalf("expected '⚙ Settings N' in English toolbar, got %q", toolbarLineEN)
	}

	app.openSettingsModal()
	settingsViewEN := app.View()
	assertNoMissingBg(t, "ModalSettingsWithUpdateEN", settingsViewEN)
	settingsPlainEN := ansi.Strip(settingsViewEN)
	if !strings.Contains(settingsPlainEN, "Auto-check Updates") || !strings.Contains(settingsPlainEN, "[Update] ■") {
		t.Fatalf("expected Auto-check Updates row with [Update] ■ button in ModalSettings:\n%s", settingsPlainEN)
	}
	if got := app.settingsRowIDs()[0]; got != settingsRowLayout {
		t.Fatalf("expected first settings row to remain layout without a top update row, got %v", got)
	}

	// 3. Click Auto-check Updates row -> disables config and hides N badge immediately, while Update stays available.
	ids := app.settingsRowIDs()
	autoIdx := -1
	for i, id := range ids {
		if id == settingsRowAutoUpdate {
			autoIdx = i
			break
		}
	}
	if autoIdx < 0 {
		t.Fatalf("expected settingsRowAutoUpdate in settingsRowIDs()")
	}
	wantHitID := fmt.Sprintf("settings:item:%d", autoIdx)
	var autoHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == wantHitID {
			autoHit = &app.modal.RelHits[i]
			break
		}
	}
	if autoHit == nil {
		t.Fatalf("expected %s hit in ModalSettings, got %+v", wantHitID, app.modal.RelHits)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + autoHit.X1 + 1,
		Y:      app.modal.ContentY + autoHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.cfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("expected AutoUpdateCheck to be disabled after clicking Auto-check Updates")
	}
	if app.toolbar.ShowUpdateBadge {
		t.Fatalf("expected toolbar.ShowUpdateBadge = false after disabling AutoUpdateCheck")
	}
	afterDisableView := app.View()
	assertNoMissingBg(t, "ModalSettingsAutoUpdateDisabled", afterDisableView)
	afterDisableLines := strings.Split(ansi.Strip(afterDisableView), "\n")
	if strings.Contains(afterDisableLines[1], "Settings N") {
		t.Fatalf("expected N badge removed from toolbar immediately, got %q", afterDisableLines[1])
	}
	if !strings.Contains(ansi.Strip(afterDisableView), "[Update] □") {
		t.Fatalf("expected [Update] □ action to remain available after disabling AutoUpdateCheck:\n%s", ansi.Strip(afterDisableView))
	}

	// 4. Re-enabling Auto-check Updates restores N badge immediately and dispatches checkUpdateCmd.
	prevClient := update.HTTPClient
	update.HTTPClient = &http.Client{
		Transport: telemetryRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v9.9.9","html_url":"https://github.com/lawnect/sparklegit/releases/tag/v9.9.9"}`)),
			}, nil
		}),
	}
	defer func() { update.HTTPClient = prevClient }()
	prevURL := update.LatestReleaseURL
	update.LatestReleaseURL = "https://example.invalid/releases/latest"
	defer func() { update.LatestReleaseURL = prevURL }()

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeySpace})
	if !app.cfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("expected Space key to re-enable AutoUpdateCheck")
	}
	if !app.toolbar.ShowUpdateBadge {
		t.Fatalf("expected toolbar.ShowUpdateBadge = true immediately when re-enabled with known update")
	}
	if cmd == nil {
		t.Fatalf("expected re-enabling AutoUpdateCheck to trigger checkUpdateCmd")
	}
	// Run checkUpdateCmd (ignoring statusClearMsg batch if any) and feed result back.
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub != nil {
				if subMsg := sub(); subMsg != nil {
					if _, isStatus := subMsg.(statusClearMsg); !isStatus {
						app.Update(subMsg)
					}
				}
			}
		}
	} else if msg != nil {
		app.Update(msg)
	}
	if app.latestVersion != "v9.9.9" || !app.shouldShowUpdateBadge() {
		t.Fatalf("expected latestVersion v9.9.9 after re-check, got %q (badge=%v)", app.latestVersion, app.shouldShowUpdateBadge())
	}
}

func TestSettingsCheckUpdateNowButton(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	prevVer := AppVersion
	AppVersion = "v1.0.0"
	defer func() { AppVersion = prevVer }()

	for _, lang := range []string{"en", "ko", "ja", "zh-CN", "es", "fr", "de"} {
		tr := GetI18n(lang)
		if strings.TrimSpace(tr.SettingCheckNow) == "" ||
			strings.TrimSpace(tr.SettingChecking) == "" ||
			strings.TrimSpace(tr.SettingUpdateAction) == "" ||
			strings.TrimSpace(tr.SettingUpdating) == "" ||
			strings.TrimSpace(tr.StatusUpToDate) == "" ||
			strings.TrimSpace(tr.StatusUpdateCheckFailed) == "" {
			t.Fatalf("lang %q missing manual update check i18n strings", lang)
		}
	}

	netCalls := 0
	mockTag := "v1.0.0"
	var mockErr error
	prevClient := update.HTTPClient
	update.HTTPClient = &http.Client{
		Transport: telemetryRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			netCalls++
			if mockErr != nil {
				return nil, mockErr
			}
			body := fmt.Sprintf(`{"tag_name":%q,"html_url":"https://github.com/lawnect/sparklegit/releases/tag/%s"}`, mockTag, mockTag)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	defer func() { update.HTTPClient = prevClient }()
	prevURL := update.LatestReleaseURL
	update.LatestReleaseURL = "https://example.invalid/releases/latest"
	defer func() { update.LatestReleaseURL = prevURL }()

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	// Recent check within 24h throttle window — manual check must still run.
	app.cfg.LastUpdateCheckUnix = time.Now().Add(-1 * time.Hour).Unix()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false
	app.openSettingsModal()

	// 1. Korean renders "[지금 확인] ■" with Check Now hit-box strictly LEFT of checkbox.
	app.SetLanguage("ko")
	koView := app.View()
	assertNoMissingBg(t, "ModalSettingsCheckNowKO", koView)
	koPlain := ansi.Strip(koView)
	if !strings.Contains(koPlain, "[지금 확인] ■") {
		t.Fatalf("expected '[지금 확인] ■' in Korean ModalSettings:\n%s", koPlain)
	}

	findHits := func() (checkHit *modalHit, rowHit *modalHit, rowIdx int) {
		ids := app.settingsRowIDs()
		rowIdx = -1
		for i, id := range ids {
			if id == settingsRowAutoUpdate {
				rowIdx = i
				break
			}
		}
		if rowIdx < 0 {
			t.Fatalf("expected settingsRowAutoUpdate in settingsRowIDs()")
		}
		wantRowID := fmt.Sprintf("settings:item:%d", rowIdx)
		for i := range app.modal.RelHits {
			h := &app.modal.RelHits[i]
			switch h.ID {
			case "settings:update_action":
				checkHit = h
			case wantRowID:
				rowHit = h
			}
		}
		return checkHit, rowHit, rowIdx
	}

	checkHit, rowHit, _ := findHits()
	if checkHit == nil || rowHit == nil {
		t.Fatalf("expected both settings:update_action and row hit, got check=%v row=%v", checkHit, rowHit)
	}
	if checkHit.Y != rowHit.Y {
		t.Fatalf("expected settings:update_action Y=%d to equal settingsRowAutoUpdate Y=%d", checkHit.Y, rowHit.Y)
	}
	// Verify Check Now hit-box is to the left of the checkbox on that modal line.
	lines := strings.Split(koPlain, "\n")
	rowLine := lines[app.modal.ContentY+checkHit.Y]
	btnRuneIdx := strings.Index(rowLine, "[지금 확인]")
	boxRuneIdx := strings.Index(rowLine, "■")
	if btnRuneIdx < 0 || boxRuneIdx < 0 || btnRuneIdx >= boxRuneIdx {
		t.Fatalf("expected '[지금 확인]' to appear left of '■' on line %q", rowLine)
	}
	// In modal-relative coords, the checkbox sits right after the 1-space gap following checkHit.X2.
	if checkHit.X2+1 >= rowHit.X2 {
		t.Fatalf("expected space for checkbox right of checkHit (%+v) within row (%+v)", checkHit, rowHit)
	}

	// Clicking the checkbox to the right of [지금 확인] toggles Auto-check Updates without triggering checkUpdateNowCmd.
	_, toggleCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + checkHit.X2 + 1,
		Y:      app.modal.ContentY + checkHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.cfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("expected clicking checkbox right of [지금 확인] to disable AutoUpdateCheck")
	}
	if app.updateChecking || netCalls != 0 {
		t.Fatalf("expected clicking checkbox not to trigger manual update check (checking=%v netCalls=%d)", app.updateChecking, netCalls)
	}
	_ = toggleCmd

	// Click checkbox again to re-enable AutoUpdateCheck.
	_ = app.View()
	checkHit, _, _ = findHits()
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + checkHit.X2 + 1,
		Y:      app.modal.ContentY + checkHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if !app.cfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("expected clicking checkbox again to re-enable AutoUpdateCheck")
	}

	// 2. Click [지금 확인] -> sets updateChecking=true, bypasses 24h cache, and reports up-to-date.
	_ = app.View()
	checkHit, _, _ = findHits()
	_, checkCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + checkHit.X1 + 1,
		Y:      app.modal.ContentY + checkHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if !app.updateChecking {
		t.Fatalf("expected app.updateChecking=true immediately after clicking [지금 확인]")
	}
	if checkCmd == nil {
		t.Fatalf("expected clicking [지금 확인] to return checkUpdateNowCmd")
	}
	checkingView := app.View()
	assertNoMissingBg(t, "ModalSettingsCheckingKO", checkingView)
	if !strings.Contains(ansi.Strip(checkingView), "[확인 중…] ■") {
		t.Fatalf("expected '[확인 중…] ■' while checking:\n%s", ansi.Strip(checkingView))
	}
	resMsg := checkCmd()
	if netCalls != 1 {
		t.Fatalf("expected manual check to bypass 24h throttle and make 1 network call, got %d", netCalls)
	}
	app.Update(resMsg)
	if app.updateChecking {
		t.Fatalf("expected app.updateChecking=false after result")
	}
	if !strings.Contains(app.statusMsg, "✓ 최신 버전입니다 (v1.0.0)") {
		t.Fatalf("expected Korean up-to-date statusMsg, got %q", app.statusMsg)
	}
	if app.toolbar.ShowUpdateBadge || app.updateAvailable {
		t.Fatalf("expected no update badge when already up to date")
	}

	// 3. Switch to English: verify "[Check Now] ■" and up-to-date EN status.
	app.SetLanguage("en")
	enView := app.View()
	assertNoMissingBg(t, "ModalSettingsCheckNowEN", enView)
	if !strings.Contains(ansi.Strip(enView), "[Check Now] ■") {
		t.Fatalf("expected '[Check Now] ■' in English ModalSettings:\n%s", ansi.Strip(enView))
	}
	checkHit, _, _ = findHits()
	_, enUpToDateCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + checkHit.X1 + 1,
		Y:      app.modal.ContentY + checkHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	app.Update(enUpToDateCmd())
	if !strings.Contains(app.statusMsg, "✓ Up to date (v1.0.0)") {
		t.Fatalf("expected English up-to-date statusMsg, got %q", app.statusMsg)
	}

	// 4. Error during manual check clears updateChecking and sets StatusUpdateCheckFailed.
	mockErr = fmt.Errorf("network down")
	_ = app.View()
	checkHit, _, _ = findHits()
	_, errCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + checkHit.X1 + 1,
		Y:      app.modal.ContentY + checkHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	app.Update(errCmd())
	if app.updateChecking {
		t.Fatalf("expected updateChecking=false after error")
	}
	if app.statusErr != app.tr.StatusUpdateCheckFailed {
		t.Fatalf("expected statusErr=%q, got %q", app.tr.StatusUpdateCheckFailed, app.statusErr)
	}

	// 5. Clear error and return a newer release -> N badge + button changes to [Update] ■.
	mockErr = nil
	mockTag = "v9.9.9"
	_ = app.View()
	checkHit, _, _ = findHits()
	_, newerCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + checkHit.X1 + 1,
		Y:      app.modal.ContentY + checkHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	app.Update(newerCmd())
	if app.updateChecking {
		t.Fatalf("expected updateChecking=false after newer version result")
	}
	if !app.updateAvailable || app.latestVersion != "v9.9.9" || !app.toolbar.ShowUpdateBadge {
		t.Fatalf("expected updateAvailable + N badge for v9.9.9, got avail=%v ver=%q badge=%v",
			app.updateAvailable, app.latestVersion, app.toolbar.ShowUpdateBadge)
	}
	if !strings.Contains(app.statusMsg, "Update available: v9.9.9") {
		t.Fatalf("expected statusMsg for available update, got %q", app.statusMsg)
	}
	newerView := app.View()
	assertNoMissingBg(t, "ModalSettingsCheckNowNewerEN", newerView)
	newerPlain := ansi.Strip(newerView)
	if !strings.Contains(newerPlain, "[Update] ■") || !strings.Contains(newerPlain, "⚙ Settings N") {
		t.Fatalf("expected N badge and [Update] button after manual check found v9.9.9:\n%s", newerPlain)
	}
	app.SetLanguage("ko")
	koNewerPlain := ansi.Strip(app.View())
	if !strings.Contains(koNewerPlain, "[업데이트] ■") {
		t.Fatalf("expected Korean '[업데이트] ■' button after manual check found v9.9.9:\n%s", koNewerPlain)
	}
}

func TestMergeConflictModalPaneFocusAndNavigation(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	app.SetLanguage("en")

	var manyConflicts []git.ConflictFile
	for i := 0; i < 20; i++ {
		var body []string
		body = append(body, "<<<<<<< HEAD", fmt.Sprintf("oursFile%02d", i), "=======", fmt.Sprintf("theirsFile%02d", i), ">>>>>>> origin/main")
		for ln := 1; ln <= 30; ln++ {
			body = append(body, fmt.Sprintf("ctx_%02d_%02d()", i, ln))
		}
		manyConflicts = append(manyConflicts, git.ConflictFile{
			Path:    fmt.Sprintf("dir%02d/file%02d.go", i/5, i),
			Content: strings.Join(body, "\n") + "\n",
		})
	}

	// Start with dirty focus to confirm openConflictModal resets it to left file tree pane (0).
	app.modal.ConflictFocus = 1
	app.openConflictModal(manyConflicts)
	if app.modal.ConflictFocus != 0 {
		t.Fatalf("expected openConflictModal to reset ConflictFocus=0, got %d", app.modal.ConflictFocus)
	}
	focusLeftView := app.View()

	// 1. Left file tree pane (default): down/j/up/k moves through conflict files, loads new diff, and auto-scrolls tree.
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyDown})
	if app.modal.ConflictCursor != 1 {
		t.Fatalf("expected Down in file pane to move ConflictCursor to 1, got %d", app.modal.ConflictCursor)
	}
	plainFile1 := ansi.Strip(app.View())
	if !strings.Contains(plainFile1, "oursFile01") || !strings.Contains(plainFile1, "theirsFile01") {
		t.Fatalf("expected Down to load file 1 diff preview, got:\n%s", plainFile1)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if app.modal.ConflictCursor != 2 {
		t.Fatalf("expected 'j' in file pane to move ConflictCursor to 2, got %d", app.modal.ConflictCursor)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyUp})
	if app.modal.ConflictCursor != 1 {
		t.Fatalf("expected Up in file pane to move ConflictCursor back to 1, got %d", app.modal.ConflictCursor)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if app.modal.ConflictCursor != 0 {
		t.Fatalf("expected 'k' in file pane to move ConflictCursor back to 0, got %d", app.modal.ConflictCursor)
	}

	// Auto-scroll left tree viewport when stepping past ConflictViewH.
	for i := 0; i < len(manyConflicts)-1; i++ {
		app.handleModalKey(tea.KeyMsg{Type: tea.KeyDown})
	}
	if app.modal.ConflictCursor != len(manyConflicts)-1 {
		t.Fatalf("expected repeated Down to reach last file %d, got %d", len(manyConflicts)-1, app.modal.ConflictCursor)
	}
	if app.modal.ConflictTreeOffset == 0 {
		t.Fatalf("expected left tree viewport to auto-scroll when selecting bottom file (viewH=%d)", app.modal.ConflictViewH)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyHome})
	if app.modal.ConflictCursor != 0 || app.modal.ConflictTreeOffset != 0 {
		t.Fatalf("expected Home in file pane to jump to file 0 and scroll tree to top, got cursor=%d treeOff=%d", app.modal.ConflictCursor, app.modal.ConflictTreeOffset)
	}

	// 2. Tab / right switches focus to diff body pane (1); navigation scrolls diff instead of changing files.
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyTab})
	if app.modal.ConflictFocus != 1 {
		t.Fatalf("expected Tab to switch ConflictFocus to 1, got %d", app.modal.ConflictFocus)
	}
	focusRightView := app.View()
	if focusLeftView == focusRightView {
		t.Fatalf("expected subtle visual focus indicator difference between left and right pane focus")
	}

	app.handleModalKey(tea.KeyMsg{Type: tea.KeyDown})
	if app.modal.ConflictCursor != 0 || app.modal.ConflictScroll != 1 {
		t.Fatalf("expected Down in diff pane to scroll diff to 1 without changing file, got cursor=%d scroll=%d", app.modal.ConflictCursor, app.modal.ConflictScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyUp})
	if app.modal.ConflictCursor != 0 || app.modal.ConflictScroll != 0 {
		t.Fatalf("expected Up in diff pane to scroll diff to 0 without changing file, got cursor=%d scroll=%d", app.modal.ConflictCursor, app.modal.ConflictScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyPgDown})
	pgScroll := app.modal.ConflictScroll
	if pgScroll <= 0 || app.modal.ConflictCursor != 0 {
		t.Fatalf("expected PgDown in diff pane to scroll diff down without changing file, got cursor=%d scroll=%d", app.modal.ConflictCursor, pgScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyPgUp})
	if app.modal.ConflictScroll >= pgScroll || app.modal.ConflictCursor != 0 {
		t.Fatalf("expected PgUp in diff pane to scroll diff up, got cursor=%d scroll=%d (was %d)", app.modal.ConflictCursor, app.modal.ConflictScroll, pgScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if app.modal.ConflictScroll == 0 || app.modal.ConflictCursor != 0 {
		t.Fatalf("expected 'G' in diff pane to jump to bottom of diff, got cursor=%d scroll=%d", app.modal.ConflictCursor, app.modal.ConflictScroll)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if app.modal.ConflictScroll != 0 || app.modal.ConflictCursor != 0 {
		t.Fatalf("expected 'g' in diff pane to jump to top of diff, got cursor=%d scroll=%d", app.modal.ConflictCursor, app.modal.ConflictScroll)
	}

	// 3. Left / Tab switches focus back to file tree pane (0); Right / l switches to diff pane (1).
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyLeft})
	if app.modal.ConflictFocus != 0 {
		t.Fatalf("expected Left to switch ConflictFocus back to 0, got %d", app.modal.ConflictFocus)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if app.modal.ConflictFocus != 1 {
		t.Fatalf("expected 'l' to switch ConflictFocus to 1, got %d", app.modal.ConflictFocus)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	if app.modal.ConflictFocus != 0 {
		t.Fatalf("expected 'h' to switch ConflictFocus back to 0, got %d", app.modal.ConflictFocus)
	}

	// 4. Mouse clicks switch focus between diff pane and file tree pane.
	_ = app.View()
	app.Update(tea.MouseMsg{
		X:      app.modal.ConflictDiffX1 + 2,
		Y:      app.modal.ContentY + app.modal.ConflictTopY + 1,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.ConflictFocus != 1 {
		t.Fatalf("expected clicking inside diff pane to set ConflictFocus=1, got %d", app.modal.ConflictFocus)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + 1,
		Y:      app.modal.ContentY + app.modal.ConflictTopY - 2,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.ConflictFocus != 0 {
		t.Fatalf("expected clicking inside file tree pane to set ConflictFocus=0, got %d", app.modal.ConflictFocus)
	}

	// 5. Mouse wheel still scrolls whichever pane the cursor is hovering over.
	app.Update(tea.MouseMsg{
		X:      app.modal.ConflictDiffX1 + 2,
		Y:      app.modal.ContentY + app.modal.ConflictTopY,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelDown,
	})
	if app.modal.ConflictScroll == 0 || app.modal.ConflictTreeOffset != 0 {
		t.Fatalf("expected wheel over diff pane to scroll diff only, got scroll=%d treeOff=%d", app.modal.ConflictScroll, app.modal.ConflictTreeOffset)
	}
	prevDiffScroll := app.modal.ConflictScroll
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + 2,
		Y:      app.modal.ContentY + app.modal.ConflictTopY,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelDown,
	})
	if app.modal.ConflictTreeOffset == 0 || app.modal.ConflictScroll != prevDiffScroll {
		t.Fatalf("expected wheel over file tree pane to scroll tree only, got treeOff=%d scroll=%d", app.modal.ConflictTreeOffset, app.modal.ConflictScroll)
	}
}

func TestRandomThemeOnStartupSettingAndBehavior(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SPARKLEGIT_APP", "1")

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.cfg.Theme = "sparkle-dark"
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 36})
	app.openSettingsModal()

	findRandomThemeLine := func(plain string, label string) string {
		for _, ln := range strings.Split(plain, "\n") {
			if strings.Contains(ln, label) {
				return ln
			}
		}
		return ""
	}

	// 1. Disabled by default: renders □ in KO and EN.
	koView := app.View()
	assertNoMissingBg(t, "ModalSettingsRandomThemeOffKO", koView)
	koLine := findRandomThemeLine(ansi.Strip(koView), app.tr.SettingRandomTheme)
	if koLine == "" || !strings.Contains(koLine, "□") || strings.Contains(koLine, "■") {
		t.Fatalf("expected KO random theme row with □, got line %q", koLine)
	}

	app.SetLanguage("en")
	enView := app.View()
	assertNoMissingBg(t, "ModalSettingsRandomThemeOffEN", enView)
	enLine := findRandomThemeLine(ansi.Strip(enView), app.tr.SettingRandomTheme)
	if enLine == "" || !strings.Contains(enLine, "□") || strings.Contains(enLine, "■") {
		t.Fatalf("expected EN random theme row with □, got line %q", enLine)
	}

	// 2. Clicking settingsRowRandomTheme enables config persistence, applies day/night theme, and emits syncAppBackgroundCmd.
	var rtHit *modalHit
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowRandomTheme {
			wantID := fmt.Sprintf("settings:item:%d", i)
			for j := range app.modal.RelHits {
				if app.modal.RelHits[j].ID == wantID {
					rtHit = &app.modal.RelHits[j]
					break
				}
			}
			break
		}
	}
	if rtHit == nil {
		t.Fatalf("expected hit for settingsRowRandomTheme")
	}

	beforeClick := time.Now()
	_, enableCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + rtHit.X1 + 1,
		Y:      app.modal.ContentY + rtHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if !app.cfg.IsRandomThemeOnStartup() {
		t.Fatalf("expected RandomThemeOnStartup toggled on")
	}
	if app.cfg.Theme != "sparkle-dark" {
		t.Fatalf("expected fallback cfg.Theme preserved as %q, got %q", "sparkle-dark", app.cfg.Theme)
	}
	if enableCmd == nil {
		t.Fatalf("expected non-nil cmd (syncAppBackgroundCmd) when enabling random theme in standalone app mode")
	}

	// Verify the immediately applied theme matches daytime/nighttime.
	expectDay := beforeClick.Hour() >= 7 && beforeClick.Hour() < 19
	if isLightHex(app.theme.Bg) != expectDay {
		t.Fatalf("expected picked theme %q (Bg=%s) to match isDay=%v at hour=%d",
			app.theme.Name, app.theme.Bg, expectDay, beforeClick.Hour())
	}

	loadedOn, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if !loadedOn.IsRandomThemeOnStartup() || loadedOn.Theme != "sparkle-dark" {
		t.Fatalf("unexpected persisted config after enable: random=%v theme=%q",
			loadedOn.IsRandomThemeOnStartup(), loadedOn.Theme)
	}

	// Re-render verifies ■ checkbox.
	enabledView := app.View()
	enabledLine := findRandomThemeLine(ansi.Strip(enabledView), app.tr.SettingRandomTheme)
	if enabledLine == "" || !strings.Contains(enabledLine, "■") || strings.Contains(enabledLine, "□") {
		t.Fatalf("expected random theme row with ■ when enabled, got line %q", enabledLine)
	}

	// 3. Clicking again toggles OFF and persists false.
	var rtIdx int = -1
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowRandomTheme {
			rtIdx = i
			break
		}
	}
	if rtIdx < 0 {
		t.Fatalf("expected settingsRowRandomTheme in settingsRowIDs()")
	}
	disableCmd := app.activateSettingsRow(rtIdx)
	if disableCmd != nil {
		t.Fatalf("expected nil cmd when disabling random theme, got %v", disableCmd)
	}
	if app.cfg.IsRandomThemeOnStartup() {
		t.Fatalf("expected RandomThemeOnStartup toggled off")
	}
	loadedOff, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if loadedOff.IsRandomThemeOnStartup() {
		t.Fatalf("expected persisted RandomThemeOnStartup=false, got true")
	}

	// 4. Startup helper selects day (light) vs night (dark) themes when enabled without overwriting cfg.Theme.
	loc := time.UTC
	app.cfg.Theme = "sparkle-dark"
	app.cfg.SetRandomThemeOnStartup(true)
	app.applyStartupTheme(time.Date(2026, 6, 1, 12, 0, 0, 0, loc), true)
	if !isLightHex(app.theme.Bg) {
		t.Fatalf("expected daytime startup theme to be light, got %q (Bg=%s)", app.theme.Name, app.theme.Bg)
	}
	if app.cfg.Theme != "sparkle-dark" {
		t.Fatalf("expected cfg.Theme unchanged after daytime startup, got %q", app.cfg.Theme)
	}

	app.applyStartupTheme(time.Date(2026, 6, 1, 23, 0, 0, 0, loc), true)
	if isLightHex(app.theme.Bg) {
		t.Fatalf("expected nighttime startup theme to be dark, got %q (Bg=%s)", app.theme.Name, app.theme.Bg)
	}
	if app.cfg.Theme != "sparkle-dark" {
		t.Fatalf("expected cfg.Theme unchanged after nighttime startup, got %q", app.cfg.Theme)
	}

	app.cfg.SetRandomThemeOnStartup(false)
	app.applyStartupTheme(time.Date(2026, 6, 1, 12, 0, 0, 0, loc), true)
	if app.theme.Name != "sparkle-dark" {
		t.Fatalf("expected disabled random startup to apply cfg.Theme %q, got %q", "sparkle-dark", app.theme.Name)
	}
}

func TestMergeConflictConfirmOverlayStack(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	conflicts := []git.ConflictFile{
		{Path: "src/main.go", Content: "package main\n<<<<<<< HEAD\nlocalA\n=======\nremoteA\n>>>>>>> origin/main\n"},
		{Path: "pkg/util.go", Content: "package pkg\n<<<<<<< HEAD\noursUtil\n=======\ntheirsUtil\n>>>>>>> origin/main\n"},
	}

	// 1. Korean: resolve_conflict confirmation keeps ModalMergeConflict visible behind ModalConfirm
	app.SetLanguage("ko")
	app.openConflictModal(conflicts)
	app.handleModalAction("conflict:ours")
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.ConflictReturn == nil {
		t.Fatalf("expected ModalConfirm with ConflictReturn, got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}

	koPlain := ansi.Strip(app.View())
	for _, want := range []string{
		"현재 (HEAD) 적용",
		"src/main.go 파일 전체에 '현재 (HEAD)' 내용을",
		"적용하고 스테이지할까요?",
		"병합 충돌 (2개 파일)",
		"충돌 파일",
		"현재 · HEAD",
		"수신 · Incoming",
	} {
		if !strings.Contains(koPlain, want) {
			t.Fatalf("expected %q in stacked Korean confirm+conflict view:\n%s", want, koPlain)
		}
	}

	// Hit regions and box bounds must belong strictly to active ModalConfirm
	if boxW := app.modal.BoxX2 - app.modal.BoxX1; boxW <= 0 || boxW >= 72 {
		t.Fatalf("expected ModalConfirm box width (<72), got %d (x1=%d x2=%d)", boxW, app.modal.BoxX1, app.modal.BoxX2)
	}
	hitIDs := make(map[string]modalHit, len(app.modal.RelHits))
	for _, h := range app.modal.RelHits {
		if strings.HasPrefix(h.ID, "conflict:") {
			t.Fatalf("did not expect underlying conflict hit %q on active ModalConfirm", h.ID)
		}
		hitIDs[h.ID] = h
	}
	if _, ok := hitIDs["confirm:confirm"]; !ok {
		t.Fatalf("expected confirm:confirm hit in RelHits, got %+v", app.modal.RelHits)
	}
	if _, ok := hitIDs["confirm:cancel"]; !ok {
		t.Fatalf("expected confirm:cancel hit in RelHits, got %+v", app.modal.RelHits)
	}

	// Key input targets ModalConfirm (Left moves cursor from Cancel=1 to Confirm=0, Esc cancels back to ModalMergeConflict)
	if app.modal.Confirm.Cursor != 1 {
		t.Fatalf("expected initial danger confirm cursor=1, got %d", app.modal.Confirm.Cursor)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyLeft})
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Cursor != 0 {
		t.Fatalf("expected Left key to move confirm cursor to 0, got kind=%v cursor=%d", app.modal.Kind, app.modal.Confirm.Cursor)
	}
	app.handleModalKey(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalMergeConflict {
		t.Fatalf("expected Esc to restore ModalMergeConflict, got %v", app.modal.Kind)
	}

	// 2. English: abort_merge confirmation keeps ModalMergeConflict visible behind ModalConfirm and mouse targets ModalConfirm
	app.SetLanguage("en")
	app.handleModalAction("conflict:abort")
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "abort_merge" || app.modal.Confirm.ConflictReturn == nil {
		t.Fatalf("expected abort_merge ModalConfirm with ConflictReturn, got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}

	enPlain := ansi.Strip(app.View())
	for _, want := range []string{
		"Abort merge?",
		"Git will restore the pre-merge state",
		"Merge Conflicts (2 files)",
		"Conflicted Files",
		"Current · HEAD",
		"Incoming · Theirs",
	} {
		if !strings.Contains(enPlain, want) {
			t.Fatalf("expected %q in stacked English confirm+conflict view:\n%s", want, enPlain)
		}
	}

	var cancelHit modalHit
	foundCancel := false
	for _, h := range app.modal.RelHits {
		if strings.HasPrefix(h.ID, "conflict:") {
			t.Fatalf("did not expect underlying conflict hit %q on active ModalConfirm", h.ID)
		}
		if h.ID == "confirm:cancel" {
			cancelHit = h
			foundCancel = true
		}
	}
	if !foundCancel {
		t.Fatalf("expected confirm:cancel hit in RelHits, got %+v", app.modal.RelHits)
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + cancelHit.X1,
		Y:      app.modal.ContentY + cancelHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.Kind != ModalMergeConflict {
		t.Fatalf("expected clicking confirm:cancel to restore ModalMergeConflict, got %v", app.modal.Kind)
	}
}

func TestSidebarLocalBranchTreeGroupingAndActions(t *testing.T) {
	app := makeTestApp()
	app.sidebarVisible = true
	app.sidebar.Mode = sidebarModeGit
	app.sidebar.RefsTopTab = 0
	app.branches = []git.Branch{
		{Name: "feat/b", LastHash: "336b6a9fbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		{Name: "feat/sub/c", LastHash: "bd8425bacccccccccccccccccccccccccccccccc"},
		{Name: "feat/a", IsHead: true, Ahead: 2, LastHash: "fb391022aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		{Name: "main", LastHash: "bd8425bacccccccccccccccccccccccccccccccc"},
		{Name: "chore/deps", LastHash: "336b6a9fbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	app.invalidateSidebarItems()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 42})
	out := ansi.Strip(app.View())

	// Expected tree order: folders first alphabetically (chore, feat), then leaves alphabetically (main).
	// Under feat: subfolder sub (leaf c), then leaves a, b.
	wantOrder := []struct {
		kind       sidebarItemKind
		label      string
		value      string
		depth      int
		treePrefix string
		count      int
	}{
		{sbBranchFolder, "chore", "chore", 0, "", 1},
		{sbBranch, "deps", "chore/deps", 1, "└─ ", 0},
		{sbBranchFolder, "feat", "feat", 0, "", 3},
		{sbBranchFolder, "sub", "feat/sub", 1, "├─ ", 1},
		{sbBranch, "c", "feat/sub/c", 2, "│  └─ ", 0},
		{sbBranch, "a", "feat/a", 1, "├─ ", 0},
		{sbBranch, "b", "feat/b", 1, "└─ ", 0},
		{sbBranch, "main", "main", 0, "", 0},
	}
	if len(app.sidebar.TopItems) != len(wantOrder) {
		t.Fatalf("expected %d TopItems, got %d: %+v", len(wantOrder), len(app.sidebar.TopItems), app.sidebar.TopItems)
	}
	for i, w := range wantOrder {
		got := app.sidebar.TopItems[i]
		if got.Kind != w.kind || got.Label != w.label || got.Value != w.value || got.Depth != w.depth || got.TreePrefix != w.treePrefix || got.Count != w.count {
			t.Fatalf("item %d mismatch: got {kind=%v label=%q val=%q depth=%d treePrefix=%q count=%d}, want %+v",
				i, got.Kind, got.Label, got.Value, got.Depth, got.TreePrefix, got.Count, w)
		}
	}

	// Rendered sidebar shows tree connectors, folder icons with trailing slash, HEAD check, ahead badge, and leaf labels.
	for _, want := range []string{
		"  \ue5fe chore/",
		"  └─ \ue725 deps",
		"  \ue5fe feat/",
		"  ├─ \ue5fe sub/",
		"  │  └─ \ue725 c",
		"  ├─ ✓ a ↑2",
		"  └─ \ue725 b",
		"  \ue725 main",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in rendered sidebar:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"▾", "▸", "feat (3)", "sub (1)", "chore (1)"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("did not expect %q in rendered sidebar:\n%s", unwanted, out)
		}
	}

	// Full branch name is preserved for checkout confirm (double-click / Enter on leaf).
	subCIdx := 4
	app.sidebar.ActivePane = 1
	app.sidebar.TopCursor = subCIdx
	app.activateSidebarItemValue(app.sidebar.TopItems[subCIdx], false, false)
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "checkout" || app.modal.Confirm.Payload != "feat/sub/c" {
		t.Fatalf("expected checkout ModalConfirm with payload 'feat/sub/c', got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.closeModal()

	// Full branch name is preserved for right-click context menu.
	rowY := 6 + app.sidebar.TopListY + (subCIdx - app.sidebar.TopOffset)
	app.Update(tea.MouseMsg{X: 5, Y: rowY, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if !app.contextMenu.Open {
		t.Fatalf("expected context menu on right-click of leaf branch")
	}
	foundCheckout := false
	foundDelete := false
	for _, ci := range app.contextMenu.Items {
		if ci.Action == "checkout" && ci.Payload == "feat/sub/c" {
			foundCheckout = true
		}
		if ci.Action == "delete_branch" && ci.Payload == "feat/sub/c" {
			foundDelete = true
		}
	}
	if !foundCheckout || !foundDelete {
		t.Fatalf("expected context menu actions with full branch 'feat/sub/c', got %+v", app.contextMenu.Items)
	}
	app.contextMenu.Open = false

	// Full branch name is preserved for delete action.
	app.focus = FocusSidebar
	app.sidebar.ActivePane = 1
	app.sidebar.TopCursor = subCIdx
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "delete_branch" || app.modal.Confirm.Payload != "feat/sub/c" {
		t.Fatalf("expected delete_branch ModalConfirm with payload 'feat/sub/c', got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.closeModal()
}

func TestSidebarRemoteBranchTreeGrouping(t *testing.T) {
	app := makeTestApp()
	app.sidebarVisible = true
	app.sidebar.Mode = sidebarModeGit
	app.sidebar.RefsTopTab = 1
	app.remotes = []git.Remote{
		{
			Name:     "origin",
			Branches: []string{"origin/docx-tk/cmd-matrix", "docx-tk/base-arm64", "origin/main"},
		},
	}
	app.invalidateSidebarItems()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 42})
	out := ansi.Strip(app.View())

	wantOrder := []struct {
		kind       sidebarItemKind
		label      string
		value      string
		depth      int
		treePrefix string
		count      int
	}{
		{sbRemote, "☁ origin", "", 0, "", 0},
		{sbBranchFolder, "docx-tk", "docx-tk", 1, "  ", 2},
		{sbRemote, "base-arm64", "origin/docx-tk/base-arm64", 2, "  ├─ ", 0},
		{sbRemote, "cmd-matrix", "origin/docx-tk/cmd-matrix", 2, "  └─ ", 0},
		{sbRemote, "main", "origin/main", 1, "  ", 0},
	}
	if len(app.sidebar.TopItems) != len(wantOrder) {
		t.Fatalf("expected %d remote TopItems, got %d: %+v", len(wantOrder), len(app.sidebar.TopItems), app.sidebar.TopItems)
	}
	for i, w := range wantOrder {
		got := app.sidebar.TopItems[i]
		if got.Kind != w.kind || got.Label != w.label || got.Value != w.value || got.Depth != w.depth || got.TreePrefix != w.treePrefix || got.Count != w.count {
			t.Fatalf("remote item %d mismatch: got {kind=%v label=%q val=%q depth=%d treePrefix=%q count=%d}, want %+v",
				i, got.Kind, got.Label, got.Value, got.Depth, got.TreePrefix, got.Count, w)
		}
	}

	for _, want := range []string{
		"  ☁ origin",
		"    \ue5fe docx-tk/",
		"    ├─ \ue725 base-arm64",
		"    └─ \ue725 cmd-matrix",
		"    \ue725 main",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in rendered remote tree:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"▾", "▸", "docx-tk (2)"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("did not expect %q in rendered remote tree:\n%s", unwanted, out)
		}
	}

	// Double-click / Enter on remote leaf preserves full remote ref.
	app.sidebar.ActivePane = 1
	app.sidebar.TopCursor = 2
	app.activateSidebarItemValue(app.sidebar.TopItems[2], false, false)
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "checkout" || app.modal.Confirm.Payload != "origin/docx-tk/base-arm64" {
		t.Fatalf("expected checkout ModalConfirm for 'origin/docx-tk/base-arm64', got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.closeModal()
}

func TestSidebarBranchFolderCollapseExpandAndFilter(t *testing.T) {
	app := makeTestApp()
	app.sidebarVisible = true
	app.sidebar.Mode = sidebarModeGit
	app.sidebar.RefsTopTab = 0
	app.branches = []git.Branch{
		{Name: "feat/a"},
		{Name: "feat/sub/c"},
		{Name: "ops/deploy"},
		{Name: "main", IsHead: true},
	}
	app.remotes = []git.Remote{
		{Name: "origin", Branches: []string{"feat/remote-x", "main"}},
	}
	app.invalidateSidebarItems()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 42})
	_ = app.View()

	// Initial order: feat (0), sub (1), c (2), a (3), ops (4), deploy (5), main (6)
	if len(app.sidebar.TopItems) != 7 {
		t.Fatalf("expected 7 initial TopItems, got %d: %+v", len(app.sidebar.TopItems), app.sidebar.TopItems)
	}

	// 1. Click 'feat' folder row to collapse it; 'ops' and 'main' stay visible.
	featRowY := 6 + app.sidebar.TopListY + 0
	app.Update(tea.MouseMsg{X: 5, Y: featRowY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.isBranchFolderCollapsed("local:feat") {
		t.Fatalf("expected local:feat to be collapsed after click")
	}
	// Collapsed order: feat (0), ops (1), deploy (2), main (3)
	if len(app.sidebar.TopItems) != 4 || !app.sidebar.TopItems[0].Collapsed {
		t.Fatalf("expected 4 items after collapsing feat, got %d: %+v", len(app.sidebar.TopItems), app.sidebar.TopItems)
	}
	if app.sidebar.TopItems[1].Label != "ops" || app.sidebar.TopItems[2].Label != "deploy" || app.sidebar.TopItems[3].Label != "main" {
		t.Fatalf("expected ops/deploy/main intact after collapsing feat, got %+v", app.sidebar.TopItems)
	}
	collapsedOut := ansi.Strip(app.View())
	if !strings.Contains(collapsedOut, "  \ue5ff feat/") || !strings.Contains(collapsedOut, "  \ue5fe ops/") || !strings.Contains(collapsedOut, "  └─ \ue725 deploy") {
		t.Fatalf("expected collapsed folder icon and tree connectors in rendered sidebar:\n%s", collapsedOut)
	}

	// Collapsing local:feat must not affect remote:origin:feat.
	app.sidebar.RefsTopTab = 1
	app.invalidateSidebarItems()
	app.rebuildSidebarItems()
	if len(app.sidebar.TopItems) != 4 || app.sidebar.TopItems[1].Collapsed {
		t.Fatalf("expected remote:origin:feat to remain expanded, got %+v", app.sidebar.TopItems)
	}

	// Switch back to Local Branches.
	app.sidebar.RefsTopTab = 0
	app.invalidateSidebarItems()
	app.rebuildSidebarItems()
	app.focus = FocusSidebar
	app.sidebar.ActivePane = 1
	app.sidebar.TopCursor = 0

	// 2. Press Right on collapsed folder -> expands it.
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.isBranchFolderCollapsed("local:feat") || len(app.sidebar.TopItems) != 7 {
		t.Fatalf("expected KeyRight to expand local:feat (len=%d)", len(app.sidebar.TopItems))
	}

	// 3. Press Left on expanded folder -> collapses it.
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if !app.isBranchFolderCollapsed("local:feat") || len(app.sidebar.TopItems) != 4 {
		t.Fatalf("expected KeyLeft to collapse local:feat (len=%d)", len(app.sidebar.TopItems))
	}

	// 4. Press Space -> toggles back to expanded.
	app.Update(tea.KeyMsg{Type: tea.KeySpace})
	if app.isBranchFolderCollapsed("local:feat") || len(app.sidebar.TopItems) != 7 {
		t.Fatalf("expected Space to expand local:feat (len=%d)", len(app.sidebar.TopItems))
	}

	// 5. Press Enter -> toggles back to collapsed.
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !app.isBranchFolderCollapsed("local:feat") || len(app.sidebar.TopItems) != 4 {
		t.Fatalf("expected Enter to collapse local:feat (len=%d)", len(app.sidebar.TopItems))
	}

	// 6. Active filter auto-expands ancestor folders of matching branches.
	filtered := buildBranchTreeItems(
		[]branchTreeLeaf{
			{relName: "feat/a", fullName: "feat/a"},
			{relName: "feat/sub/c", fullName: "feat/sub/c"},
			{relName: "ops/deploy", fullName: "ops/deploy"},
		},
		"local:",
		0,
		"sub/c",
		app.sidebar.BranchFolderCollapsed,
	)
	if len(filtered) != 3 || filtered[0].Label != "feat" || filtered[0].Collapsed || filtered[1].Label != "sub" || filtered[2].Value != "feat/sub/c" {
		t.Fatalf("expected filter to auto-expand ancestor folders for 'feat/sub/c', got %+v", filtered)
	}
}

func TestCtrlTOpensQuickLaunchModal(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})

	if _, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlT}); app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("expected Ctrl+T to open Quick Launch modal, got %v", app.modal.Kind)
	}

	app.modal.QLPathInput.SetValue("keep-me")
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if app.modal.Kind != ModalQuickLaunch || app.modal.QLPathInput.Value() != "keep-me" {
		t.Fatalf("expected Ctrl+T in Quick Launch to keep existing state, kind=%v value=%q", app.modal.Kind, app.modal.QLPathInput.Value())
	}

	app.closeModal()
	app.sidebar.Filter.Focus()
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("expected Ctrl+T with sidebar filter focused to open Quick Launch modal, got %v", app.modal.Kind)
	}
}

func TestStandaloneAppShortcuts(t *testing.T) {
	t.Setenv("SPARKLEGIT_APP", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 32})

	// Cmd+W opens the close-tab confirmation for the active repo tab.
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "close_tab" || app.modal.Confirm.Index != 0 {
		t.Fatalf("expected Ctrl+W to open close_tab confirm, kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}

	// Confirming the close of the last tab exits the TUI so the macOS app closes its window.
	app.closeModal()
	app.cfg.OpenRepos = []string{"/tmp/demo-repo"}
	app.cfg.ActiveRepo = 0
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	quitCmd := app.executeConfirmedAction()
	if quitCmd == nil {
		t.Fatalf("expected quit cmd after closing the last tab")
	}
	if _, isQuit := quitCmd().(tea.QuitMsg); !isQuit {
		t.Fatalf("expected tea.QuitMsg after closing the last tab in standalone app")
	}

	// Cmd+Shift+] / Cmd+Shift+[ cycle repo tabs.
	app2 := makeTestApp()
	app2.cfg.OpenRepos = []string{"/tmp/demo-repo", "/tmp/other-repo"}
	app2.cfg.ActiveRepo = 0
	app2.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	if app2.cfg.ActiveRepo != 1 {
		t.Fatalf("expected Ctrl+N to switch to next repo tab, got active=%d", app2.cfg.ActiveRepo)
	}
	app2.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if app2.cfg.ActiveRepo != 0 {
		t.Fatalf("expected Ctrl+P to switch to previous repo tab, got active=%d", app2.cfg.ActiveRepo)
	}

	// Cmd+F focuses sidebar search, Cmd+B toggles sidebar, Cmd+R refreshes.
	app3 := makeTestApp()
	app3.sidebarVisible = false
	app3.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	if !app3.sidebarVisible || app3.focus != FocusSidebar || !app3.sidebar.Filter.Focused() {
		t.Fatalf("expected Ctrl+F to reveal sidebar and focus search, visible=%v focus=%v filterFocused=%v",
			app3.sidebarVisible, app3.focus, app3.sidebar.Filter.Focused())
	}
	app3.sidebar.Filter.Blur()
	app3.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	if app3.sidebarVisible {
		t.Fatalf("expected Ctrl+B to hide sidebar")
	}
	app3.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if !app3.busy {
		t.Fatalf("expected Ctrl+R to start repo refresh")
	}

	// Cmd+, opens Settings.
	app4 := makeTestApp()
	app4.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{','}, Alt: true})
	if app4.modal.Kind != ModalSettings {
		t.Fatalf("expected alt+, (Cmd+,) to open Settings, got %v", app4.modal.Kind)
	}
}
