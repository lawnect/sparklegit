package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/papership/sparklegit/internal/github"
)

func TestQuickLaunchCloneBusyLocksModalAndShowsInlineSpinner(t *testing.T) {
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
