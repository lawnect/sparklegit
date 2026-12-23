package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/github"
)

func TestQuickLaunchCloneBusyLocksModalAndShowsInlineSpinner(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.cfg.WorkspaceDir = t.TempDir()
	app.welcome.Active = false

	app.openQuickLaunchModal()
	app.modal.QLPathInput.SetValue("https://github.com/lawnect/sparklegit.git")
	cmd := app.submitQuickLaunch(true)
	if cmd == nil {
		t.Fatalf("expected clone cmd for git URL")
	}
	if !app.busy || app.busyAction != "clone" || !app.modalActionBusy() {
		t.Fatalf("expected busy clone action, busy=%v action=%q modalBusy=%v", app.busy, app.busyAction, app.modalActionBusy())
	}
	if app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("expected Quick Launch to stay open while cloning, got %v", app.modal.Kind)
	}

	// Primary Clone button shows the spinner inline while Cancel is dimmed.
	busyView := ansi.Strip(app.View())
	if !strings.Contains(busyView, app.tr.BtnClone) {
		t.Fatalf("expected Clone label next to inline spinner:\n%s", busyView)
	}
	if !strings.Contains(busyView, app.tr.ConfirmCancelBtn) {
		t.Fatalf("expected Cancel button label still rendered dimmed:\n%s", busyView)
	}

	// Subsequent submit/close/action input is ignored while cloning.
	if again := app.submitQuickLaunch(true); again != nil {
		t.Fatalf("expected duplicate clone submit to be ignored while busy")
	}
	if act := app.handleModalAction("modal:close"); act != nil || app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("expected modal close to be locked while cloning, kind=%v", app.modal.Kind)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("expected Esc to be locked while cloning, kind=%v", app.modal.Kind)
	}

	// Clone completion clears the busy state and error leaves the modal usable again.
	app.Update(repoClonedMsg{destDir: "/tmp/demo-repo", err: nil})
	if app.busyAction != "" || app.modalActionBusy() {
		t.Fatalf("expected clone busy action cleared after repoClonedMsg, action=%q modalBusy=%v", app.busyAction, app.modalActionBusy())
	}
	app.closeModal()
	app.openQuickLaunchModal()
	app.modal.QLPathInput.SetValue("https://github.com/lawnect/missing.git")
	app.submitQuickLaunch(true)
	app.Update(repoClonedMsg{err: errTestClone})
	if app.busy || app.busyAction != "" || app.modalActionBusy() || app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("expected clone failure to unlock modal with error, busy=%v action=%q kind=%v", app.busy, app.busyAction, app.modal.Kind)
	}
	if app.modal.QLError == "" {
		t.Fatalf("expected clone error shown in modal")
	}
}

var errTestClone = testError("clone failed")

type testError string

func (e testError) Error() string { return string(e) }

func TestCreatePRBusyShowsInlineSpinnerAndIgnoresInput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.repoInfo.CurrentBranch = "feature"
	app.ghClient = github.NewClient("tok")

	app.openCreatePRModal()
	app.modal.PRTitleInput.SetValue("Add feature")
	app.busy = true
	app.busyAction = "create_pr"
	if !app.modalActionBusy() {
		t.Fatalf("expected modalActionBusy for create_pr")
	}

	// Typing is blocked while submitting.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if app.modal.PRTitleInput.Value() != "Add feature" {
		t.Fatalf("expected input locked while creating PR, got %q", app.modal.PRTitleInput.Value())
	}
	view := ansi.Strip(app.View())
	if !strings.Contains(view, "+ "+app.tr.BtnCreate) {
		t.Fatalf("expected Create button label next to inline spinner:\n%s", view)
	}
	if cmd := app.submitCreatePR(); cmd != nil {
		t.Fatalf("expected duplicate submit to be ignored while busy")
	}

	app.Update(prCreatedMsg{repoPath: app.activeRepoPath(), gen: app.ghGen, pr: &github.PullRequest{Number: 1, Title: "Add feature"}})
	if app.busy || app.busyAction != "" {
		t.Fatalf("expected busy cleared after prCreatedMsg, busy=%v action=%q", app.busy, app.busyAction)
	}
}

func TestModalListsRequireDoubleClickToApplyOrOpen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")

	// Quick Launch GitHub repo list: cursor already 0, first click must only select; second click clones.
	app.openQuickLaunchModal()
	app.switchQuickLaunchTab(1)
	app.modal.QLGHRepos = []github.Repo{
		{FullName: "lawnect/alpha", CloneURL: "https://github.com/lawnect/alpha.git"},
		{FullName: "lawnect/beta", CloneURL: "https://github.com/lawnect/beta.git"},
	}
	app.modal.QLCursor = 0
	cmd := app.handleModalAction("ql:repo:0")
	if cmd != nil || app.busy || app.modal.Kind != ModalQuickLaunch {
		t.Fatalf("single click on selected GH repo should only select, cmd=%v busy=%v kind=%v", cmd != nil, app.busy, app.modal.Kind)
	}
	cmd = app.handleModalAction("ql:repo:0")
	if cmd == nil || !app.busy || app.busyAction != "clone" {
		t.Fatalf("double click on GH repo should start clone, cmd=%v busy=%v action=%q", cmd != nil, app.busy, app.busyAction)
	}
	app.Update(repoClonedMsg{destDir: "/tmp/x", err: testError("stop")})
	app.closeModal()

	// Theme picker: first click selects/previews, second applies.
	app.openThemePickerModal()
	app.modal.ThemeCursor = 0
	if cmd := app.handleModalAction("theme:pick:0"); cmd != nil || app.modal.Kind != ModalThemePicker {
		t.Fatalf("single click on selected theme should not apply, cmd=%v kind=%v", cmd != nil, app.modal.Kind)
	}
	_ = app.handleModalAction("theme:pick:0")
	if app.modal.Kind != ModalNone {
		t.Fatalf("double click on theme should apply and close picker, got %v", app.modal.Kind)
	}

	// Language picker double-click applies.
	app.openLangPickerModal()
	app.modal.LangCursor = 0
	if cmd := app.handleModalAction("lang:pick:0"); cmd != nil || app.modal.Kind != ModalLangPicker {
		t.Fatalf("single click on selected language should not apply, cmd=%v kind=%v", cmd != nil, app.modal.Kind)
	}
	_ = app.handleModalAction("lang:pick:0")
	if app.modal.Kind != ModalNone {
		t.Fatalf("double click on language should apply and close picker, got %v", app.modal.Kind)
	}

	// Clone destination picker: first click selects only, second descends.
	app.closeModal()
	parent := t.TempDir()
	child := filepath.Join(parent, "sub")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	app.openQuickLaunchModal()
	app.openCloneDestPickerModal()
	app.loadCloneDestDir(parent)
	subIdx := -1
	for i, e := range app.modal.CloneDestEntries {
		if !e.IsParent && e.Name == "sub" {
			subIdx = i
			break
		}
	}
	if subIdx < 0 {
		t.Fatalf("expected sub dir entry, got %+v", app.modal.CloneDestEntries)
	}
	subID := "cd:dir:" + strconv.Itoa(subIdx)
	if cmd := app.handleModalAction(subID); cmd != nil {
		t.Fatalf("single click on clone dest dir should only select")
	}
	if app.modal.CloneDestDir != parent {
		t.Fatalf("single click must not enter dir, got %s", app.modal.CloneDestDir)
	}
	_ = app.handleModalAction(subID)
	if filepath.Clean(app.modal.CloneDestDir) != filepath.Clean(child) {
		t.Fatalf("double click should enter %s, got %s", child, app.modal.CloneDestDir)
	}
}

func TestFilesSidebarRequiresDoubleClickToPreview(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	repoDir := t.TempDir()
	app.gitClient = git.NewClient(repoDir, "")
	app.cfg.OpenRepos = []string{repoDir}
	app.cfg.ActiveRepo = 0
	if err := os.WriteFile(filepath.Join(repoDir, "hello.txt"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.sidebar.Mode = sidebarModeFiles
	app.activeView = ViewFiles
	app.sidebarVisible = true
	_ = app.View()
	app.rebuildFileExplorer()
	if len(app.filesView.Entries) == 0 {
		t.Fatalf("expected repo entries")
	}
	// point to a real file row
	found := -1
	for i, e := range app.filesView.Entries {
		if !e.IsDir {
			found = i
			break
		}
	}
	if found < 0 {
		t.Skip("no files in temp repo")
	}
	app.filesView.Cursor = found
	app.filesView.LastClickKey = ""
	app.filesView.LastClickIdx = -1
	app.detail.DiffTitle = ""
	app.detail.DiffVP.SetContent("")
	_ = app.View()
	rowY := 6 + max(4, app.filesView.ListTopY) + (found - app.filesView.Offset)
	app.Update(tea.MouseMsg{X: 5, Y: rowY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if app.detail.DiffTitle != "" {
		t.Fatalf("single click should not open preview, got %q", app.detail.DiffTitle)
	}
	_, cmd := app.Update(tea.MouseMsg{X: 5, Y: rowY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if cmd == nil {
		t.Fatalf("double click should trigger preview load")
	}
}
