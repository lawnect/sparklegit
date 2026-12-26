package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
)

func initRealChangesTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")

	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("00-bifrost/arx/keep.txt", "base\n")
	write("00-bifrost/deploy.yml", "v1\n")
	write("08-sandbox/root.txt", "base\n")
	run("add", "-A")
	run("commit", "-m", "init")

	// Create mixed modified + untracked changes inside 00-bifrost/ and 08-sandbox/
	write("00-bifrost/arx/config.dev.json", "{}\n")
	write("00-bifrost/arx/docker.yml", "services:\n")
	write("00-bifrost/deploy.yml", "v2\n")
	write("08-sandbox/root.txt", "changed\n")
	write("top.md", "hello\n")
	return dir
}

func makeLocalChangesTestApp(t *testing.T, repoDir string) (*App, int, int) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{
		OpenRepos:     []string{repoDir},
		ActiveRepo:    0,
		Theme:         "sparkle-light",
		Language:      "ko",
		TransparentBg: false,
		CompactTags:   true,
		WordWrap:      true,
	}
	app := NewApp(cfg, repoDir)
	app.SetTransparent(false)
	app.SetTheme("sparkle-light")
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false
	app.activeView = ViewLocalChanges
	app.focus = FocusMain
	app.changesView.SubFocus = changesFocusFiles
	files, err := app.gitClient.Status()
	if err != nil {
		t.Fatal(err)
	}
	app.statusFiles = files
	app.invalidateChangeRows()
	app.rebuildChangeRows()
	_ = app.View()

	sidebarW, _, _, _, _ := app.layout()
	rightStartX := 1 + sidebarW + 1
	listTopScreenY := app.contentTopY() + 2
	return app, rightStartX + 3, listTopScreenY
}

func TestChangesFolderRightClickStageUnstageAndDiscard(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	repoDir := initRealChangesTestRepo(t)
	app, clickX, listTopY := makeLocalChangesTestApp(t, repoDir)

	// Row 0 should be 00-bifrost/ (folder)
	if len(app.changesView.Rows) < 6 || !app.changesView.Rows[0].IsDir || app.changesView.Rows[0].FullPath != "00-bifrost" {
		t.Fatalf("expected row 0 to be folder 00-bifrost, got %+v", app.changesView.Rows)
	}

	// Right-click on folder 00-bifrost/ opens folder stage + discard menu
	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 0, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected 2-item folder context menu, got open=%v items=%+v", app.contextMenu.Open, app.contextMenu.Items)
	}
	if app.contextMenu.Items[0].Action != "stage_files" || app.contextMenu.Items[0].Label != "폴더 스테이지 (3)" {
		t.Fatalf("unexpected stage folder item: %+v", app.contextMenu.Items[0])
	}
	if app.contextMenu.Items[1].Action != "discard_files" || !app.contextMenu.Items[1].Danger || app.contextMenu.Items[1].Label != "폴더 변경사항 되돌리기 (3)" {
		t.Fatalf("unexpected discard folder item: %+v", app.contextMenu.Items[1])
	}

	// Execute folder stage -> all 3 files in 00-bifrost/ are staged in git
	stageCmd := app.executeContextMenuItem(app.contextMenu.Items[0])
	app.closeContextMenu()
	if stageCmd == nil {
		t.Fatal("expected non-nil cmd for stage_files")
	}
	app.Update(stageCmd())
	st, err := app.gitClient.Status()
	if err != nil {
		t.Fatal(err)
	}
	app.statusFiles = st
	app.invalidateChangeRows()
	app.rebuildChangeRows()

	if app.changesView.StagedCount != 3 || app.changesView.UnstagedCount != 2 {
		t.Fatalf("expected 3 staged & 2 unstaged after folder stage, got staged=%d unstaged=%d", app.changesView.StagedCount, app.changesView.UnstagedCount)
	}

	// Switch to Staged tab and right-click 00-bifrost/ -> Unstage Folder (3)
	app.changesView.ActiveTab = 1
	app.invalidateChangeRows()
	app.rebuildChangeRows()
	_ = app.View()

	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 0, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 1 || app.contextMenu.Items[0].Action != "unstage_files" || app.contextMenu.Items[0].Label != "폴더 스테이지 해제 (3)" {
		t.Fatalf("expected 1-item unstage folder menu, got open=%v items=%+v", app.contextMenu.Open, app.contextMenu.Items)
	}
	unstageCmd := app.executeContextMenuItem(app.contextMenu.Items[0])
	app.closeContextMenu()
	app.Update(unstageCmd())

	st, err = app.gitClient.Status()
	if err != nil {
		t.Fatal(err)
	}
	app.statusFiles = st
	app.changesView.ActiveTab = 0
	app.invalidateChangeRows()
	app.rebuildChangeRows()
	if app.changesView.StagedCount != 0 || app.changesView.UnstagedCount != 5 {
		t.Fatalf("expected all 5 back in unstaged, got staged=%d unstaged=%d", app.changesView.StagedCount, app.changesView.UnstagedCount)
	}

	// Right-click 00-bifrost/ -> Discard Folder Changes -> confirm -> removes untracked & reverts modified
	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 0, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	app.executeContextMenuItem(app.contextMenu.Items[1])
	app.closeContextMenu()
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "discard_files" || len(app.modal.Confirm.DiscardFiles) != 3 {
		t.Fatalf("expected ModalConfirm discard_files with 3 files, got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	discardCmd := app.executeConfirmedAction()
	if discardCmd == nil {
		t.Fatal("expected non-nil cmd on discard_files confirm")
	}
	app.Update(discardCmd())
	st, err = app.gitClient.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 {
		t.Fatalf("expected only 2 remaining changed files outside 00-bifrost, got %+v", st)
	}
}

func TestChangesShiftMultiSelectClickKeyboardAndBatchActions(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	repoDir := initRealChangesTestRepo(t)
	app, clickX, listTopY := makeLocalChangesTestApp(t, repoDir)

	// Rows in unstaged tree:
	// 0: 00-bifrost/ (dir)
	// 1:   arx/ (dir)
	// 2:     config.dev.json
	// 3:     docker.yml
	// 4:   deploy.yml
	// 5: 08-sandbox/ (dir)
	// 6:   root.txt
	// 7: top.md
	if len(app.changesView.Rows) != 8 {
		t.Fatalf("expected 8 rows, got %d: %+v", len(app.changesView.Rows), app.changesView.Rows)
	}

	// Normal click on row 2 selects row 2 and sets anchor=2
	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.changesView.Cursor != 2 || app.changesView.SelectionAnchor != 2 || len(app.changesView.Selected) != 0 {
		t.Fatalf("unexpected state after normal click: cursor=%d anchor=%d sel=%v", app.changesView.Cursor, app.changesView.SelectionAnchor, app.changesView.Selected)
	}

	// Shift+Click on row 5 (dir 08-sandbox/) selects range 2..5 and MUST NOT collapse 08-sandbox/
	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 5, Shift: true, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.changesView.Expanded["08-sandbox"] {
		t.Fatalf("expected Shift+Click on folder not to collapse 08-sandbox")
	}
	if app.changesView.Cursor != 5 || len(app.changesView.Selected) != 4 {
		t.Fatalf("expected 4 rows selected (2..5) with cursor=5, got cursor=%d sel=%v", app.changesView.Cursor, app.changesView.Selected)
	}
	for i := 2; i <= 5; i++ {
		if !app.changesView.Selected[changeRowKey(app.changesView.Rows[i])] {
			t.Fatalf("expected row %d in Selected", i)
		}
	}

	// Multi-select rendering must have zero missing background cells
	multiView := app.View()
	assertNoMissingBg(t, "ChangesMultiSelectOpaqueLight", multiView)

	// Right-clicking row 3 (inside selection) preserves multi-selection and offers batch actions for deduplicated files (4 files: config.dev.json, docker.yml, deploy.yml, 08-sandbox/root.txt)
	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 3, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if len(app.changesView.Selected) != 4 {
		t.Fatalf("expected right-click inside selection to preserve 4 selected rows, got %v", app.changesView.Selected)
	}
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 2 {
		t.Fatalf("expected 2-item multi-select context menu, got open=%v items=%+v", app.contextMenu.Open, app.contextMenu.Items)
	}
	if app.contextMenu.Items[0].Action != "stage_files" || app.contextMenu.Items[0].Label != "선택 항목 스테이지 (4)" {
		t.Fatalf("unexpected stage_selected item: %+v", app.contextMenu.Items[0])
	}
	if app.contextMenu.Items[1].Action != "discard_files" || !app.contextMenu.Items[1].Danger || app.contextMenu.Items[1].Label != "선택 항목 되돌리기 (4)" {
		t.Fatalf("unexpected discard_selected item: %+v", app.contextMenu.Items[1])
	}
	app.closeContextMenu()

	// Right-clicking row 7 (outside selection) resets multi-selection to row 7 (top.md)
	app.Update(tea.MouseMsg{X: clickX, Y: listTopY + 7, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	if len(app.changesView.Selected) != 0 || app.changesView.Cursor != 7 {
		t.Fatalf("expected right-click outside selection to reset to row 7, cursor=%d sel=%v", app.changesView.Cursor, app.changesView.Selected)
	}
	if !app.contextMenu.Open || app.contextMenu.Items[0].Action != "stage_file" {
		t.Fatalf("expected single-file context menu for row 7, got %+v", app.contextMenu.Items)
	}
	app.closeContextMenu()

	// Keyboard Shift+Up extends range upward (7 -> 6 -> 5), Esc clears selection
	app.Update(tea.KeyMsg{Type: tea.KeyShiftUp})
	app.Update(tea.KeyMsg{Type: tea.KeyShiftUp})
	if app.changesView.Cursor != 5 || len(app.changesView.Selected) != 3 {
		t.Fatalf("expected Shift+Up x2 from 7 to select 5..7 (3 rows), got cursor=%d sel=%v", app.changesView.Cursor, app.changesView.Selected)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if len(app.changesView.Selected) != 0 {
		t.Fatalf("expected Esc to clear multi-selection, got %v", app.changesView.Selected)
	}

	// Shift+Down from row 2 -> 4, then Space stages all 3 selected files and clears selection
	app.changesView.Cursor = 2
	app.changesView.SelectionAnchor = 2
	app.Update(tea.KeyMsg{Type: tea.KeyShiftDown})
	app.Update(tea.KeyMsg{Type: tea.KeyShiftDown})
	if len(app.changesView.Selected) != 3 {
		t.Fatalf("expected 3 rows selected after Shift+Down x2, got %v", app.changesView.Selected)
	}
	_, spaceCmd := app.Update(tea.KeyMsg{Type: tea.KeySpace})
	if spaceCmd == nil {
		t.Fatal("expected Space to stage selected items")
	}
	if len(app.changesView.Selected) != 0 {
		t.Fatalf("expected selection cleared after Space stage, got %v", app.changesView.Selected)
	}
	app.Update(spaceCmd())
	st, err := app.gitClient.Status()
	if err != nil {
		t.Fatal(err)
	}
	staged := 0
	for _, f := range st {
		if f.Staged {
			staged++
		}
	}
	if staged != 3 {
		t.Fatalf("expected 3 files staged via Space multi-select, got %d (%+v)", staged, st)
	}
}

func TestAICommitPromptInputsStagedOnly(t *testing.T) {
	repoDir := initRealChangesTestRepo(t)
	client := git.NewClient(repoDir, "")

	// Stage only 00-bifrost/deploy.yml (leaving 08-sandbox/root.txt and untracked files unstaged).
	if err := client.StageFile("00-bifrost/deploy.yml"); err != nil {
		t.Fatal(err)
	}
	// Also make a second unstaged edit on the already-staged file to verify cached diff only.
	if err := os.WriteFile(filepath.Join(repoDir, "00-bifrost/deploy.yml"), []byte("v3-unstaged\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := client.Status()
	if err != nil {
		t.Fatal(err)
	}
	statusSummary, diffText := buildAICommitPromptInputs(client, files)

	if !strings.Contains(statusSummary, "S M 00-bifrost/deploy.yml") {
		t.Fatalf("expected staged file in statusSummary, got:\n%s", statusSummary)
	}
	for _, unwanted := range []string{"08-sandbox/root.txt", "top.md", "config.dev.json", "U "} {
		if strings.Contains(statusSummary, unwanted) {
			t.Fatalf("did not expect unstaged/untracked %q in statusSummary when staged files exist:\n%s", unwanted, statusSummary)
		}
	}
	if !strings.Contains(diffText, "+v2") || strings.Contains(diffText, "v3-unstaged") || strings.Contains(diffText, "08-sandbox/root.txt") || strings.Contains(diffText, "top.md") {
		t.Fatalf("expected diffText to contain only staged diff (+v2), got:\n%s", diffText)
	}

	// Unstage everything -> fallback includes unstaged/untracked files.
	if err := client.UnstageAll(); err != nil {
		t.Fatal(err)
	}
	files, err = client.Status()
	if err != nil {
		t.Fatal(err)
	}
	statusSummary, diffText = buildAICommitPromptInputs(client, files)
	if !strings.Contains(statusSummary, "U M 08-sandbox/root.txt") || !strings.Contains(statusSummary, "U ? top.md") {
		t.Fatalf("expected unstaged/untracked files when nothing is staged:\n%s", statusSummary)
	}
	if !strings.Contains(diffText, "08-sandbox/root.txt") || !strings.Contains(diffText, "top.md") {
		t.Fatalf("expected unstaged/untracked diffs when nothing is staged:\n%s", diffText)
	}
}

func TestAICommitPreservesExistingSubjectAndFormatsSamples(t *testing.T) {
	app := makeTestApp()
	app.activeView = ViewLocalChanges

	// 1. formatRecentCommitSamples skips merge commits and includes subject + body bullets.
	samples := formatRecentCommitSamples([]git.Commit{
		{Subject: "Merge pull request #12 from dev", Parents: []string{"a", "b"}},
		{Subject: "feat(ui): add folder staging", Body: "- support folder context menu\n- support shift selection"},
		{Subject: "fix(git): handle unborn HEAD"},
	})
	if strings.Contains(samples, "Merge pull request") {
		t.Fatalf("expected merge commit filtered out of samples:\n%s", samples)
	}
	if !strings.Contains(samples, "1. feat(ui): add folder staging\n   - support folder context menu\n   - support shift selection") {
		t.Fatalf("expected subject and body bullets in samples:\n%s", samples)
	}

	// 2. Non-empty Subject must NOT be overwritten when AI result returns.
	app.changesView.Subject.SetValue("fix(ui): keep user subject")
	app.aiGenerating = true
	app.Update(aiCommitMsgLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.aiGen,
		agent:    "claude",
		subject:  "chore: ai tried to replace title",
		body:     "- generated detail line",
	})
	if app.changesView.Subject.Value() != "fix(ui): keep user subject" {
		t.Fatalf("expected existing user subject preserved, got %q", app.changesView.Subject.Value())
	}
	if app.changesView.Body.Value() != "- generated detail line" {
		t.Fatalf("expected AI body populated, got %q", app.changesView.Body.Value())
	}

	// 3. Empty Subject gets populated normally.
	app.changesView.Subject.SetValue("")
	app.changesView.Body.SetValue("")
	app.aiGenerating = true
	app.Update(aiCommitMsgLoadedMsg{
		repoPath: app.activeRepoPath(),
		gen:      app.aiGen,
		agent:    "claude",
		subject:  "feat(ui): generated subject",
		body:     "- generated body",
	})
	if app.changesView.Subject.Value() != "feat(ui): generated subject" || app.changesView.Body.Value() != "- generated body" {
		t.Fatalf("expected empty subject/body populated, got subj=%q body=%q", app.changesView.Subject.Value(), app.changesView.Body.Value())
	}
}
