package ui

import (
	"strings"
	"testing"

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
