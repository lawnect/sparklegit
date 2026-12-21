package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/papership/sparklegit/internal/github"
)

func TestIssueStateBadgeClickPlanningStatusAndDuplicatePrompt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.planningStatuses = []github.PlanningStatus{
		{ID: "IS_prog", Name: "In progress", Category: github.PlanningStatusCategory{Key: "started", Name: "Started", State: "OPEN"}},
		{ID: "IS_done", Name: "Done", Category: github.PlanningStatusCategory{Key: "completed", Name: "Completed", State: "CLOSED", StateReason: "COMPLETED"}},
		{ID: "IS_dup", Name: "Duplicate", Category: github.PlanningStatusCategory{Key: "duplicate", Name: "Duplicate", State: "CLOSED", StateReason: "DUPLICATE"}},
	}
	app.issues = []github.Issue{{
		Number:         317,
		NodeID:         "I_317",
		Title:          "Issue with planning status",
		State:          "closed",
		Author:         "papership",
		Comments:       2,
		HTMLURL:        "https://github.com/lawnect/sparklegit/issues/317",
		PlanningStatus: &app.planningStatuses[1],
	}}
	app.activeView = ViewIssues
	view := ansi.Strip(app.View())
	if !strings.Contains(view, "완료") {
		t.Fatalf("expected localized planning status name '완료' in issue detail:\n%s", view)
	}
	hit := app.detail.GHStateBadgeHit
	if hit == nil {
		t.Fatalf("expected GHStateBadgeHit recorded for issue state meta badge")
	}
	sidebarW, mainW, _, _, _ := app.layout()
	leftW, _ := app.ghSplitWidths(mainW)
	detailBaseX := 1 + sidebarW + 1 + leftW + 1
	screenY := 6 + 2 + (hit.Line - app.detail.CommitVP.YOffset)

	app.Update(tea.MouseMsg{X: detailBaseX + hit.X1 + 1, Y: screenY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !app.contextMenu.Open || len(app.contextMenu.Items) != 3 {
		t.Fatalf("expected planning status dropdown on state badge click, got open=%v items=%+v", app.contextMenu.Open, app.contextMenu.Items)
	}
	doneItem := app.contextMenu.Items[1]
	if doneItem.Label != "✓ 완료" || doneItem.Payload != "IS_done" || doneItem.Icon != "✓" {
		t.Fatalf("expected current localized Done (완료) status checked in dropdown, got %+v", doneItem)
	}
	if progressItemLabel := app.contextMenu.Items[0].Label; progressItemLabel != "  진행 중" {
		t.Fatalf("expected localized In progress label '  진행 중', got %q", progressItemLabel)
	}
	progressItem := app.contextMenu.Items[0]
	app.closeContextMenu()
	app.executeContextMenuItem(progressItem)
	if app.modal.Kind != ModalConfirm || app.modal.Confirm.Action != "gh_change_planning_status" ||
		app.modal.Confirm.Payload != "IS_prog" || app.modal.Confirm.Index != 317 || app.modal.Confirm.Flag {
		t.Fatalf("expected planning status confirm modal, got kind=%v confirm=%+v", app.modal.Kind, app.modal.Confirm)
	}
	app.closeModal()

	_ = app.View()
	hit = app.detail.GHStateBadgeHit
	if hit == nil {
		t.Fatalf("expected GHStateBadgeHit after re-render")
	}
	app.openGHItemStateDropdown(detailBaseX, screenY)
	if len(app.contextMenu.Items) != 3 {
		t.Fatalf("expected planning status dropdown items, got %+v", app.contextMenu.Items)
	}
	dupItem := app.contextMenu.Items[2]
	if dupItem.Payload != "IS_dup" || dupItem.Label != "  중복" {
		t.Fatalf("expected localized duplicate status item, got %+v", dupItem)
	}
	app.closeContextMenu()
	app.executeContextMenuItem(dupItem)
	if app.modal.Kind != ModalDuplicateIssue {
		t.Fatalf("expected duplicate issue prompt modal, got %v", app.modal.Kind)
	}
	dupView := ansi.Strip(app.View())
	if !strings.Contains(dupView, "중복 이슈 지정") {
		t.Fatalf("expected duplicate prompt title:\n%s", dupView)
	}
	app.modal.DuplicateIssueInput.SetValue("365")
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected planning status update cmd after duplicate issue submit")
	}
	if app.modal.Kind != ModalNone {
		t.Fatalf("expected duplicate prompt closed after submit, got %v", app.modal.Kind)
	}
}

func TestIssueListCommentCountBadge(t *testing.T) {
	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false
	app.repoInfo.GitHubOwner = "lawnect"
	app.repoInfo.GitHubRepo = "sparklegit"
	app.ghClient = github.NewClient("tok")
	app.issues = []github.Issue{
		{Number: 1, Title: "First issue with comments", State: "open", Author: "papership", Comments: 2, HTMLURL: "https://github.com/lawnect/sparklegit/issues/1"},
		{Number: 2, Title: "Issue with no comments", State: "open", Author: "papership", Comments: 0, HTMLURL: "https://github.com/lawnect/sparklegit/issues/2"},
	}
	app.activeView = ViewIssues
	plain := ansi.Strip(app.View())
	if !strings.Contains(plain, "\uf0752 ") {
		t.Fatalf("expected comment count badge '\uf075 2' in issue list:\n%s", plain)
	}
	if strings.Contains(plain, "\uf075 0 ") {
		t.Fatalf("did not expect zero comment badge in issue list:\n%s", plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if !strings.Contains(line, "First issue with c") || !strings.Contains(line, "\uf0752 ") || strings.Contains(line, "↗") {
			continue
		}
		titleIdx := strings.Index(line, "First issue with c")
		badgeIdx := strings.Index(line, "\uf0752 ")
		if badgeIdx <= titleIdx {
			t.Fatalf("expected comment badge immediately after title in issue row: %q", line)
		}
		return
	}
	t.Fatalf("expected rendered issue row for 'First issue with comments':\n%s", plain)
}

func TestModelPickerLongNameHoverTooltip(t *testing.T) {
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
	app.openModelPickerModal()
	longModel := "opencode-go/deepseek-v4.1-flash-super-long-model-name-for-tooltip"
	app.modal.ModelsLoading = false
	app.modal.Models = []string{"default", longModel}
	app.modal.ModelCursor = 1
	_ = app.View()
	if len(app.modal.ModelHoverHits) != 1 || app.modal.ModelHoverHits[0].Text != longModel {
		t.Fatalf("expected one hover hit for truncated model name, got %+v", app.modal.ModelHoverHits)
	}
	h := app.modal.ModelHoverHits[0]
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + h.X1 + 1,
		Y:      app.modal.ContentY + h.Y,
		Action: tea.MouseActionMotion,
	})
	if !app.hoverTooltip.Active || app.hoverTooltip.Text != longModel {
		t.Fatalf("expected hover tooltip with full model name %q, got %+v", longModel, app.hoverTooltip)
	}
}

func TestQuickLaunchCloneDestinationEditable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.cfg.GitHub.AccessToken = "tok"
	app.cfg.GitHub.Username = "papership"
	workspace := t.TempDir()
	app.cfg.WorkspaceDir = workspace
	app.cfg.DefaultCloneDir = "/tmp" // legacy default_clone_dir must not override main workspace
	app.ghClient = github.NewClient("tok")
	app.welcome.Active = false

	app.openQuickLaunchModal()
	app.switchQuickLaunchTab(1)
	view := ansi.Strip(app.View())
	if !strings.Contains(view, "클론 위치") || !strings.Contains(view, "→ ") {
		t.Fatalf("expected clone destination line in clone tab:\n%s", view)
	}
	if !strings.Contains(view, "폴더 선택") {
		t.Fatalf("expected '폴더 선택' button in clone tab footer:\n%s", view)
	}
	foundPickHit := false
	for _, h := range app.modal.RelHits {
		if h.ID == "ql:pick_dest" {
			foundPickHit = true
			break
		}
	}
	if !foundPickHit {
		t.Fatalf("expected ql:pick_dest hit region, got %+v", app.modal.RelHits)
	}

	// With no custom folder selected, both GitHub clone and URL clone default to main workspace.
	if app.qlCloneDestBaseDir() != workspace {
		t.Fatalf("default clone base = %q, want main workspace %q", app.qlCloneDestBaseDir(), workspace)
	}

	// Clicking the pick button opens a separate folder picker modal.
	app.handleModalAction("ql:pick_dest")
	if app.modal.Kind != ModalCloneDestPicker {
		t.Fatalf("expected ModalCloneDestPicker, got %v", app.modal.Kind)
	}
	pickerView := ansi.Strip(app.View())
	if !strings.Contains(pickerView, "클론 저장 폴더 선택") || !strings.Contains(pickerView, "이 폴더 선택") {
		t.Fatalf("expected folder picker dialog contents:\n%s", pickerView)
	}

	// Navigate and select a different folder.
	altParent := t.TempDir()
	alt := filepath.Join(altParent, "custom-clones")
	if err := os.MkdirAll(filepath.Join(alt, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	app.loadCloneDestDir(altParent)
	if len(app.modal.CloneDestEntries) == 0 {
		t.Fatalf("expected entries in clone dest picker")
	}
	foundAlt := false
	for i, e := range app.modal.CloneDestEntries {
		if e.Name == "custom-clones" {
			app.modal.CloneDestCursor = i
			foundAlt = true
			break
		}
	}
	if !foundAlt {
		t.Fatalf("expected custom-clones entry in %+v", app.modal.CloneDestEntries)
	}
	// Enter descends into the selected folder.
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if filepath.Clean(app.modal.CloneDestDir) != filepath.Clean(alt) {
		t.Fatalf("expected Enter to descend into %s, got %s", alt, app.modal.CloneDestDir)
	}
	app.handleModalAction("clone_dest:select")
	if app.modal.Kind != ModalQuickLaunch || app.modal.QLTab != 1 {
		t.Fatalf("expected select to return to GitHub clone tab, got kind=%v tab=%d", app.modal.Kind, app.modal.QLTab)
	}
	if filepath.Clean(app.qlCloneDestBaseDir()) != filepath.Clean(alt) {
		t.Fatalf("expected selected clone base %s, got %s", alt, app.qlCloneDestBaseDir())
	}
	if got := filepath.Join(app.qlCloneDestBaseDir(), repoNameFromCloneURL("https://github.com/lawnect/sample.git")); !strings.HasPrefix(got, alt) {
		t.Fatalf("expected URL clone into %s, got %s", alt, got)
	}

	// Esc in the picker cancels and keeps the previous destination.
	app.openQuickLaunchModal()
	app.switchQuickLaunchTab(1)
	if filepath.Clean(app.qlCloneDestBaseDir()) != filepath.Clean(workspace) {
		t.Fatalf("expected reopened modal to default to main workspace, got %s", app.qlCloneDestBaseDir())
	}
	app.handleModalAction("ql:pick_dest")
	app.loadCloneDestDir(altParent)
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal.Kind != ModalQuickLaunch || app.modal.QLTab != 1 {
		t.Fatalf("expected Esc to return to Quick Launch clone tab, got kind=%v tab=%d", app.modal.Kind, app.modal.QLTab)
	}
	if filepath.Clean(app.qlCloneDestBaseDir()) != filepath.Clean(workspace) {
		t.Fatalf("expected cancelled picker to keep main workspace, got %s", app.qlCloneDestBaseDir())
	}
}

func mustAbsExpandHome(t *testing.T, raw string) string {
	t.Helper()
	p := raw
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		p = filepath.Join(home, p[2:])
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestNativeModalRequestInStandaloneApp(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := makeTestApp()
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false

	t.Setenv("SPARKLEGIT_APP", "")
	if handled, cmd := app.requestNativeModal("image", "https://example.com/a.png", "a"); handled || cmd != nil {
		t.Fatalf("expected no native modal request outside standalone app, handled=%v cmd=%v", handled, cmd)
	}

	t.Setenv("SPARKLEGIT_APP", "1")
	reqFile := filepath.Join(t.TempDir(), "native_modal_request.json")
	t.Setenv("SPARKLEGIT_APP_REQUEST_FILE", reqFile)

	handled, cmd := app.requestNativeModal("image", "https://example.com/shot.png", "Shot")
	if !handled || cmd == nil {
		t.Fatalf("expected native image modal request in standalone app, handled=%v cmd=%v", handled, cmd)
	}
	_ = cmd()
	raw, err := os.ReadFile(reqFile)
	if err != nil {
		t.Fatalf("expected native modal request file written: %v", err)
	}
	if !strings.Contains(string(raw), `"kind":"image"`) || !strings.Contains(string(raw), "shot.png") {
		t.Fatalf("unexpected native image request payload: %s", raw)
	}

	// Explicit link opens still go to the system browser, never the native image sheet.
	// (requestNativeModal only receives "image" in app mode; verify no file overwrite for unknown kinds.)
	before, _ := os.ReadFile(reqFile)
	if handled, cmd := app.requestNativeModal("link", "https://github.com/lawnect/sparklegit/issues/3", "#3"); !handled {
		t.Fatalf("expected link helper to report handled in app mode, handled=%v cmd=%v", handled, cmd)
	}
	after, _ := os.ReadFile(reqFile)
	if string(before) != string(after) {
		t.Fatalf("link request should not trigger native image modal, file changed: %s", after)
	}

	// Double-clicking an image in app mode records a native request, not the TUI modal.
	app.detail.LastImgClickURL = "https://example.com/pic.png"
	app.detail.LastImgClickTime = time.Now()
	_, imgCmd := app.Update(tea.MouseMsg{})
	_ = imgCmd
	imgCmd = app.handleGHImageClick("https://example.com/pic.png")
	if imgCmd == nil {
		t.Fatalf("expected native image request cmd from double click")
	}
}
