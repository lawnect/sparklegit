package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/update"
)

func execCollectedCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, sub := range batch {
			out = append(out, execCollectedCmds(sub)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func TestSettingsAutoFetchRenderCycleAndStaleGen(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	origTickHook := autoFetchTickHook
	t.Cleanup(func() { autoFetchTickHook = origTickHook })

	var scheduledDurations []time.Duration
	autoFetchTickHook = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		scheduledDurations = append(scheduledDurations, d)
		return func() tea.Msg { return fn(time.Now()) }
	}

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 36})

	// 1. Default Korean rendering: 자동 Fetch / 10분마다 ▾
	app.openSettingsModal()
	koView := app.View()
	assertNoMissingBg(t, "ModalSettingsAutoFetchKO", koView)
	koPlain := ansi.Strip(koView)
	if !strings.Contains(koPlain, "자동 Fetch") || !strings.Contains(koPlain, "10분마다 ▾") {
		t.Fatalf("expected '자동 Fetch' and '10분마다 ▾' in Korean ModalSettings:\n%s", koPlain)
	}

	// 2. English rendering: Auto-Fetch / Every 10m ▾
	app.SetLanguage("en")
	enView := app.View()
	assertNoMissingBg(t, "ModalSettingsAutoFetchEN", enView)
	enPlain := ansi.Strip(enView)
	if !strings.Contains(enPlain, "Auto-Fetch") || !strings.Contains(enPlain, "Every 10m ▾") {
		t.Fatalf("expected 'Auto-Fetch' and 'Every 10m ▾' in English ModalSettings:\n%s", enPlain)
	}

	findSettingsHit := func(target settingsRowID) (int, *modalHit) {
		ids := app.settingsRowIDs()
		rowIdx := -1
		for i, id := range ids {
			if id == target {
				rowIdx = i
				break
			}
		}
		if rowIdx < 0 {
			return -1, nil
		}
		wantHitID := fmt.Sprintf("settings:item:%d", rowIdx)
		for i := range app.modal.RelHits {
			if app.modal.RelHits[i].ID == wantHitID {
				return rowIdx, &app.modal.RelHits[i]
			}
		}
		return rowIdx, nil
	}

	rowIdx, hit := findSettingsHit(settingsRowAutoFetch)
	if rowIdx < 0 || hit == nil {
		t.Fatalf("expected settingsRowAutoFetch row & hit in ModalSettings, got idx=%d hits=%+v", rowIdx, app.modal.RelHits)
	}

	// 3. Clicking/selecting Auto-Fetch dropdown opens 5 indented options beneath it and selects each interval.
	type step struct {
		optID    settingsRowID
		wantMins int
		wantText string
		wantNil  bool
	}
	steps := []step{
		{settingsRowAutoFetchOpt15, 15, "Every 15m ▾", false},
		{settingsRowAutoFetchOpt30, 30, "Every 30m ▾", false},
		{settingsRowAutoFetchOpt0, 0, "Off ▾", true},
		{settingsRowAutoFetchOpt5, 5, "Every 5m ▾", false},
		{settingsRowAutoFetchOpt10, 10, "Every 10m ▾", false},
	}

	prevGen := app.autoFetchGen
	for i, st := range steps {
		// Open dropdown via mouse click on step 0, and via activateSettingsRow on subsequent steps.
		_, afHit := findSettingsHit(settingsRowAutoFetch)
		if afHit == nil {
			t.Fatalf("step %d: missing settingsRowAutoFetch hit", i)
		}
		var toggleCmd tea.Cmd
		if i == 0 {
			app.statusMsg = ""
			app.lastStatusSeen = ""
			_, toggleCmd = app.Update(tea.MouseMsg{
				X:      app.modal.ContentX + afHit.X1 + 1,
				Y:      app.modal.ContentY + afHit.Y,
				Action: tea.MouseActionPress,
				Button: tea.MouseButtonLeft,
			})
		} else {
			toggleCmd = app.activateSettingsRow(rowIdx)
		}
		if toggleCmd != nil {
			t.Fatalf("step %d: toggling dropdown open should return nil cmd", i)
		}
		if !app.settingsAutoFetchOpen {
			t.Fatalf("step %d: expected settingsAutoFetchOpen = true", i)
		}

		openIDs := app.settingsRowIDs()
		wantOpts := []settingsRowID{
			settingsRowAutoFetchOpt0,
			settingsRowAutoFetchOpt5,
			settingsRowAutoFetchOpt10,
			settingsRowAutoFetchOpt15,
			settingsRowAutoFetchOpt30,
		}
		if len(openIDs) <= rowIdx+len(wantOpts) {
			t.Fatalf("step %d: expected 5 dropdown rows inserted below settingsRowAutoFetch, got %v", i, openIDs)
		}
		for k, wantOpt := range wantOpts {
			if openIDs[rowIdx+1+k] != wantOpt {
				t.Fatalf("step %d: openIDs[%d] = %q, want %q", i, rowIdx+1+k, openIDs[rowIdx+1+k], wantOpt)
			}
		}

		openView := app.View()
		assertNoMissingBg(t, fmt.Sprintf("ModalSettingsAutoFetchOpen_%d", i), openView)
		openPlain := ansi.Strip(openView)
		if !strings.Contains(openPlain, "▴") || !strings.Contains(openPlain, "✓") {
			t.Fatalf("step %d: expected '▴' indicator and '✓' active checkmark in open dropdown:\n%s", i, openPlain)
		}

		optIdx, optHit := findSettingsHit(st.optID)
		if optIdx < 0 || optHit == nil {
			t.Fatalf("step %d: expected hit for option %q", i, st.optID)
		}

		var cmd tea.Cmd
		if i == 0 {
			_, cmd = app.Update(tea.MouseMsg{
				X:      app.modal.ContentX + optHit.X1 + 1,
				Y:      app.modal.ContentY + optHit.Y,
				Action: tea.MouseActionPress,
				Button: tea.MouseButtonLeft,
			})
		} else {
			cmd = app.activateSettingsRow(optIdx)
		}

		if app.settingsAutoFetchOpen {
			t.Fatalf("step %d: expected settingsAutoFetchOpen = false after selecting option", i)
		}
		if app.modal.SettingsCursor != rowIdx {
			t.Fatalf("step %d: expected cursor returned to settingsRowAutoFetch (%d), got %d", i, rowIdx, app.modal.SettingsCursor)
		}
		if app.cfg.GetAutoFetchMinutes() != st.wantMins {
			t.Fatalf("step %d: GetAutoFetchMinutes() = %d, want %d", i, app.cfg.GetAutoFetchMinutes(), st.wantMins)
		}
		if app.autoFetchGen != prevGen+1 {
			t.Fatalf("step %d: autoFetchGen = %d, want %d", i, app.autoFetchGen, prevGen+1)
		}
		prevGen = app.autoFetchGen

		if st.wantNil {
			if cmd != nil {
				t.Fatalf("step %d (Off): expected nil cmd, got non-nil", i)
			}
		} else if cmd == nil {
			t.Fatalf("step %d (%dm): expected non-nil schedule cmd, got nil", i, st.wantMins)
		}

		loadedCfg, err := config.Load()
		if err != nil {
			t.Fatalf("step %d: config.Load() error: %v", i, err)
		}
		if loadedCfg.GetAutoFetchMinutes() != st.wantMins {
			t.Fatalf("step %d: persisted GetAutoFetchMinutes() = %d, want %d", i, loadedCfg.GetAutoFetchMinutes(), st.wantMins)
		}

		viewPlain := ansi.Strip(app.View())
		if !strings.Contains(viewPlain, st.wantText) {
			t.Fatalf("step %d: expected %q in ModalSettings view:\n%s", i, st.wantText, viewPlain)
		}
		if st.wantMins == 0 {
			app.SetLanguage("ko")
			koOffPlain := ansi.Strip(app.View())
			if !strings.Contains(koOffPlain, "꺼짐 ▾") {
				t.Fatalf("expected '꺼짐 ▾' in Korean Off view:\n%s", koOffPlain)
			}
			app.SetLanguage("en")
		}
	}

	// Verify Esc closes an open dropdown without closing ModalSettings, and closing modal resets it.
	app.modal.SettingsCursor = rowIdx
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !app.settingsAutoFetchOpen {
		t.Fatalf("expected Enter on settingsRowAutoFetch to open dropdown")
	}
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.settingsAutoFetchOpen {
		t.Fatalf("expected Esc to close open auto-fetch dropdown")
	}
	if app.modal.Kind != ModalSettings {
		t.Fatalf("expected ModalSettings to stay open after closing dropdown with Esc, got %v", app.modal.Kind)
	}
	if app.modal.SettingsCursor != rowIdx {
		t.Fatalf("expected cursor on settingsRowAutoFetch (%d) after Esc, got %d", rowIdx, app.modal.SettingsCursor)
	}

	// Verify scheduled durations matched 15m, 30m, 5m, 10m.
	wantDurations := []time.Duration{
		15 * time.Minute,
		30 * time.Minute,
		5 * time.Minute,
		10 * time.Minute,
	}
	if len(scheduledDurations) != len(wantDurations) {
		t.Fatalf("scheduledDurations = %v, want %v", scheduledDurations, wantDurations)
	}
	for i, want := range wantDurations {
		if scheduledDurations[i] != want {
			t.Fatalf("scheduledDurations[%d] = %v, want %v", i, scheduledDurations[i], want)
		}
	}

	// 4. Stale autoFetchTickMsg (old gen) is ignored and dispatches nothing.
	origRunHook := autoFetchRunHook
	t.Cleanup(func() { autoFetchRunHook = origRunHook })
	fetched := 0
	autoFetchRunHook = func(repoPath, token string) error {
		fetched++
		return nil
	}
	app.statusMsg = ""
	_, staleCmd := app.Update(autoFetchTickMsg{gen: app.autoFetchGen - 1})
	if staleCmd != nil {
		t.Fatalf("expected stale autoFetchTickMsg to return nil cmd")
	}
	if fetched != 0 {
		t.Fatalf("expected 0 fetches for stale autoFetchTickMsg, got %d", fetched)
	}
}

func TestAutoFetchTickDispatchesAllOpenTabsAndHandlesDone(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	origRunHook := autoFetchRunHook
	origTickHook := autoFetchTickHook
	t.Cleanup(func() {
		autoFetchRunHook = origRunHook
		autoFetchTickHook = origTickHook
	})

	var fetchedRepos []string
	autoFetchRunHook = func(repoPath, token string) error {
		fetchedRepos = append(fetchedRepos, repoPath)
		return nil
	}
	tickCount := 0
	autoFetchTickHook = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		tickCount++
		return func() tea.Msg { return fn(time.Now()) }
	}

	repoA := filepath.Join(t.TempDir(), "repo-a")
	repoB := filepath.Join(t.TempDir(), "repo-b")
	repoC := filepath.Join(t.TempDir(), "repo-c")

	app := makeTestApp()
	// Include duplicate entry to verify deduplication.
	app.cfg.OpenRepos = []string{repoA, repoB, repoA + string(filepath.Separator)}
	app.cfg.ActiveRepo = 0
	app.gitClient = git.NewClient(repoA, "")
	app.singleRepoMode = false

	// Also mark active repo as repoA, and have repoC only as active if added,
	// or test 3 distinct tabs [repoA, repoB, repoC].
	app.cfg.OpenRepos = []string{repoA, repoB, repoA, repoC}

	// 1. Periodic tick dispatches fetches for ALL open repo tabs, not just active repoA.
	_, cmd := app.Update(autoFetchTickMsg{gen: app.autoFetchGen})
	if cmd == nil {
		t.Fatal("expected non-nil batch cmd on autoFetchTickMsg")
	}
	if tickCount != 1 {
		t.Fatalf("expected tick to be rescheduled once, got %d", tickCount)
	}

	// All 3 unique repos should be marked in-flight before async cmds finish.
	for _, rp := range []string{repoA, repoB, repoC} {
		if !app.autoFetchInFlight[rp] {
			t.Fatalf("expected %q to be marked in-flight", rp)
		}
	}

	// While already in-flight, another tick must not overlap concurrent fetches.
	if overlapCmd := app.triggerAutoFetchCmd(repoB); overlapCmd != nil {
		t.Fatalf("expected nil cmd while %q is already in-flight", repoB)
	}

	msgs := execCollectedCmds(cmd)
	if len(fetchedRepos) != 3 {
		t.Fatalf("expected fetches for all 3 open repo tabs, got %d (%v)", len(fetchedRepos), fetchedRepos)
	}
	wantSet := map[string]bool{repoA: true, repoB: true, repoC: true}
	for _, rp := range fetchedRepos {
		if !wantSet[rp] {
			t.Fatalf("unexpected fetched repo %q", rp)
		}
		delete(wantSet, rp)
	}
	if len(wantSet) != 0 {
		t.Fatalf("missing fetched repos: %v", wantSet)
	}

	// 2. Process autoFetchDoneMsg for background tab (repoB) -> clears in-flight, NO loadRepoCmd().
	prevLoadGen := app.repoLoadGen
	for _, m := range msgs {
		done, ok := m.(autoFetchDoneMsg)
		if !ok || done.repoPath != repoB {
			continue
		}
		_, bgCmd := app.Update(done)
		if bgCmd != nil {
			t.Fatalf("expected nil refresh cmd for background tab %q", repoB)
		}
		if app.autoFetchInFlight[repoB] {
			t.Fatalf("expected autoFetchInFlight[%q] cleared after done", repoB)
		}
		if app.repoLoadGen != prevLoadGen {
			t.Fatalf("expected repoLoadGen unchanged (%d) for background tab, got %d", prevLoadGen, app.repoLoadGen)
		}
	}

	// 3. Process autoFetchDoneMsg for active tab (repoA) with err==nil -> triggers quiet loadRepoCmd().
	for _, m := range msgs {
		done, ok := m.(autoFetchDoneMsg)
		if !ok || done.repoPath != repoA {
			continue
		}
		_, activeCmd := app.Update(done)
		if activeCmd == nil {
			t.Fatalf("expected quiet refresh cmd for active repo %q", repoA)
		}
		if app.autoFetchInFlight[repoA] {
			t.Fatalf("expected autoFetchInFlight[%q] cleared after done", repoA)
		}
		if app.repoLoadGen != prevLoadGen+1 {
			t.Fatalf("expected repoLoadGen incremented to %d for active repo, got %d", prevLoadGen+1, app.repoLoadGen)
		}
		if app.busy {
			t.Fatal("expected quiet auto-fetch refresh not to set app.busy=true")
		}
	}

	// 4. Errors on auto-fetch are silently ignored (never open ModalGitError or set statusErr).
	app.statusErr = ""
	app.modal.Kind = ModalNone
	app.autoFetchInFlight[repoC] = true
	_, errCmd := app.Update(autoFetchDoneMsg{repoPath: repoC, err: errors.New("network unreachable")})
	if errCmd != nil {
		t.Fatalf("expected nil cmd on auto-fetch error")
	}
	if app.autoFetchInFlight[repoC] {
		t.Fatalf("expected autoFetchInFlight[%q] cleared on error", repoC)
	}
	if app.modal.Kind == ModalGitError {
		t.Fatal("expected auto-fetch error never to open ModalGitError")
	}
	if app.statusErr != "" {
		t.Fatalf("expected auto-fetch error never to set statusErr, got %q", app.statusErr)
	}

	// 5. Merge conflict modal blocks auto-fetch trigger.
	app.modal.Kind = ModalMergeConflict
	if blockedCmd := app.triggerAutoFetchCmd(repoA); blockedCmd != nil {
		t.Fatal("expected triggerAutoFetchCmd to return nil while ModalMergeConflict is open")
	}
}

func TestAutoFetchOnRepoOpenAndStartupInit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	origRunHook := autoFetchRunHook
	origTickHook := autoFetchTickHook
	t.Cleanup(func() {
		autoFetchRunHook = origRunHook
		autoFetchTickHook = origTickHook
	})

	var fetched []string
	autoFetchRunHook = func(repoPath, token string) error {
		fetched = append(fetched, repoPath)
		return nil
	}
	tickScheduled := 0
	autoFetchTickHook = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		tickScheduled++
		return func() tea.Msg { return autoFetchTickMsg{gen: -1} }
	}

	repoDir := filepath.Join(t.TempDir(), "open-me")

	// 1. Startup Init() with an open repo triggers immediate auto-fetch and schedules tick.
	startupApp := makeTestApp()
	startupApp.gitClient = git.NewClient(repoDir, "")
	startupApp.cfg.OpenRepos = []string{repoDir}
	startupApp.cfg.ActiveRepo = 0
	initCmd := startupApp.Init()
	_ = execCollectedCmds(initCmd)
	if len(fetched) != 1 || fetched[0] != repoDir {
		t.Fatalf("expected Init() to auto-fetch %q, got %v", repoDir, fetched)
	}
	if tickScheduled != 1 {
		t.Fatalf("expected Init() to schedule periodic tick once, got %d", tickScheduled)
	}

	// 2. openRepository triggers immediate background fetch and schedules tick once when not yet scheduled.
	fetched = nil
	tickScheduled = 0
	app := makeTestApp()
	openCmd := app.openRepository(repoDir)
	_ = execCollectedCmds(openCmd)
	if len(fetched) != 1 || fetched[0] != repoDir {
		t.Fatalf("expected openRepository to auto-fetch %q, got %v", repoDir, fetched)
	}
	if tickScheduled != 1 {
		t.Fatalf("expected openRepository to schedule periodic tick once, got %d", tickScheduled)
	}

	// 3. When AutoFetchMinutes == 0 (Off), neither Init nor openRepository fetches or schedules ticks.
	fetched = nil
	tickScheduled = 0
	appOff := makeTestApp()
	appOff.cfg.SetAutoFetchMinutes(0)
	_ = appOff.Init()
	_ = appOff.openRepository(repoDir)
	if len(appOff.autoFetchInFlight) != 0 {
		t.Fatalf("expected no auto-fetch in-flight when disabled, got %v", appOff.autoFetchInFlight)
	}
	if tickScheduled != 0 {
		t.Fatalf("expected no tick scheduled when disabled, got %d", tickScheduled)
	}
}

func TestBrewAutoUpdateAndStatusBarRestartChip(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SPARKLEGIT_APP", "")

	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.welcome.Active = false
	app.brewInstall = update.BrewInstallFormula

	// 1. Update available -> toolbar N badge is shown, Settings row shows Homebrew update option.
	app.Update(updateCheckResultMsg{
		result: update.Result{
			LatestVersion: "v0.9.0",
			ReleaseURL:    "https://github.com/lawnect/sparklegit/releases/tag/v0.9.0",
			Available:     true,
		},
	})
	if !app.toolbar.ShowUpdateBadge {
		t.Fatalf("expected ShowUpdateBadge=true when update available")
	}

	app.openSettingsModal()
	koView := app.View()
	assertNoMissingBg(t, "ModalSettingsBrewUpdateKO", koView)
	koPlain := ansi.Strip(koView)
	if !strings.Contains(koPlain, "[업데이트] ■") {
		t.Fatalf("expected Korean '[업데이트] ■' button in Auto-check Updates row:\n%s", koPlain)
	}
	if strings.Contains(koPlain, "새 버전 v0.9.0 업데이트 (Homebrew)") {
		t.Fatalf("did not expect separate update row at top of ModalSettings:\n%s", koPlain)
	}
	if got := app.settingsRowIDs()[0]; got != settingsRowLayout {
		t.Fatalf("expected first settings row to remain layout, got %v", got)
	}

	app.SetLanguage("en")
	enView := app.View()
	assertNoMissingBg(t, "ModalSettingsBrewUpdateEN", enView)
	enPlain := ansi.Strip(enView)
	if !strings.Contains(enPlain, "[Update] ■") {
		t.Fatalf("expected English '[Update] ■' button in Auto-check Updates row:\n%s", enPlain)
	}
	if strings.Contains(enPlain, "Update to v0.9.0 (Homebrew)") {
		t.Fatalf("did not expect separate update row at top of ModalSettings:\n%s", enPlain)
	}

	// 2. Clicking the Update action starts brew upgrade and prevents duplicate activation while in progress.
	upgradeCalls := 0
	var gotKind update.BrewInstallKind
	app.brewUpgradeHook = func(_ context.Context, kind update.BrewInstallKind) (string, error) {
		upgradeCalls++
		gotKind = kind
		return "brew upgrade output", nil
	}
	clickUpdateAction := func() tea.Cmd {
		t.Helper()
		_ = app.View()
		for i := range app.modal.RelHits {
			h := app.modal.RelHits[i]
			if h.ID != "settings:update_action" {
				continue
			}
			_, cmd := app.Update(tea.MouseMsg{
				X:      app.modal.ContentX + h.X1 + 1,
				Y:      app.modal.ContentY + h.Y,
				Action: tea.MouseActionPress,
				Button: tea.MouseButtonLeft,
			})
			return cmd
		}
		t.Fatalf("expected settings:update_action hit in ModalSettings, got %+v", app.modal.RelHits)
		return nil
	}

	upgradeCmd := clickUpdateAction()
	if upgradeCmd == nil {
		t.Fatalf("expected non-nil upgradeCmd when activating Homebrew update action")
	}
	if !app.updateInProgress {
		t.Fatalf("expected updateInProgress=true immediately after activating Homebrew update action")
	}
	inProgPlainEN := ansi.Strip(app.View())
	if !strings.Contains(inProgPlainEN, "[Updating…] ■") {
		t.Fatalf("expected in-progress button '[Updating…] ■' in EN ModalSettings:\n%s", inProgPlainEN)
	}
	app.SetLanguage("ko")
	inProgPlainKO := ansi.Strip(app.View())
	if !strings.Contains(inProgPlainKO, "[업데이트 중…] ■") {
		t.Fatalf("expected in-progress button '[업데이트 중…] ■' in KO ModalSettings:\n%s", inProgPlainKO)
	}
	app.SetLanguage("en")

	// Duplicate activation while updateInProgress must be a no-op.
	if dupCmd := app.activateAutoUpdateAction(); dupCmd != nil {
		t.Fatalf("expected nil cmd on duplicate activation while updateInProgress")
	}

	// 3. Failure opens ModalGitError with Homebrew Update title and combined output.
	app.Update(brewUpgradeDoneMsg{
		version: "v0.9.0",
		output:  "Error: permission denied",
		err:     errors.New("exit status 1"),
	})
	if app.updateInProgress {
		t.Fatalf("expected updateInProgress=false after error")
	}
	if app.modal.Kind != ModalGitError || app.modal.ErrorTitle != "Homebrew Update" {
		t.Fatalf("expected ModalGitError 'Homebrew Update', got kind=%v title=%q", app.modal.Kind, app.modal.ErrorTitle)
	}
	if !strings.Contains(app.modal.ErrorBody, "exit status 1") || !strings.Contains(app.modal.ErrorBody, "Error: permission denied") {
		t.Fatalf("unexpected ErrorBody: %q", app.modal.ErrorBody)
	}

	// 4. Re-run upgrade and complete successfully -> hides N badge, button becomes Restart, renders Restart chip.
	app.openSettingsModal()
	upgradeCmd = clickUpdateAction()
	if upgradeCmd == nil {
		t.Fatalf("expected non-nil upgradeCmd")
	}
	doneMsg := upgradeCmd()
	if upgradeCalls != 1 || gotKind != update.BrewInstallFormula {
		t.Fatalf("brewUpgradeHook called %d times with kind %v, want 1 / formula", upgradeCalls, gotKind)
	}
	app.Update(doneMsg)

	if app.updateInProgress {
		t.Fatalf("expected updateInProgress=false after completion")
	}
	if !app.updateCompleted || app.updatedVersion != "v0.9.0" {
		t.Fatalf("expected updateCompleted=true, updatedVersion=v0.9.0, got %v / %q", app.updateCompleted, app.updatedVersion)
	}
	if app.updateAvailable || app.toolbar.ShowUpdateBadge {
		t.Fatalf("expected updateAvailable=false and ShowUpdateBadge=false after brew upgrade")
	}

	doneModalEN := ansi.Strip(app.View())
	if !strings.Contains(doneModalEN, "[Restart] ■") {
		t.Fatalf("expected '[Restart] ■' button in ModalSettings after update:\n%s", doneModalEN)
	}
	app.SetLanguage("ko")
	doneModalKO := ansi.Strip(app.View())
	if !strings.Contains(doneModalKO, "[다시 시작] ■") {
		t.Fatalf("expected '[다시 시작] ■' button in KO ModalSettings after update:\n%s", doneModalKO)
	}
	app.SetLanguage("en")

	// Close modal and check toolbar (N badge gone) + bottom-right Restart chip in status bar.
	app.closeModal()
	fullEN := app.View()
	assertNoMissingBg(t, "StatusBarRestartChipEN", fullEN)
	linesEN := strings.Split(ansi.Strip(fullEN), "\n")
	if strings.Contains(linesEN[1], "Settings N") {
		t.Fatalf("expected N badge hidden in toolbar, got %q", linesEN[1])
	}
	statusEN := linesEN[len(linesEN)-1]
	if !strings.Contains(statusEN, "↻ Restart") {
		t.Fatalf("expected '↻ Restart' in bottom-right status bar, got %q", statusEN)
	}
	if app.restartChipX1 < 0 || app.restartChipX2 <= app.restartChipX1 || app.restartChipY != app.height-1 {
		t.Fatalf("unexpected restartChip bounds: x1=%d x2=%d y=%d (h=%d)", app.restartChipX1, app.restartChipX2, app.restartChipY, app.height)
	}
	if got := ansi.Cut(statusEN, app.restartChipX1, app.restartChipX2); got != " ↻ Restart " {
		t.Fatalf("expected restart chip slice %q, got %q", " ↻ Restart ", got)
	}
	tip := app.tooltipForPos(app.restartChipX1, app.restartChipY)
	if !tip.Active || tip.Text != app.tr.TooltipRestart {
		t.Fatalf("unexpected restart chip tooltip: %+v", tip)
	}

	app.SetLanguage("ko")
	fullKO := app.View()
	assertNoMissingBg(t, "StatusBarRestartChipKO", fullKO)
	linesKO := strings.Split(ansi.Strip(fullKO), "\n")
	statusKO := linesKO[len(linesKO)-1]
	if got := ansi.Cut(statusKO, app.restartChipX1, app.restartChipX2); got != " ↻ 다시 시작 " {
		t.Fatalf("expected Korean restart chip slice %q, got %q", " ↻ 다시 시작 ", got)
	}

	// 5. Clicking the bottom-right Restart chip in CLI mode sets RestartRequested() == true and quits.
	_, quitCmd := app.Update(tea.MouseMsg{
		X:      app.restartChipX1 + 1,
		Y:      app.restartChipY,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if quitCmd == nil {
		t.Fatalf("expected tea.Quit cmd on Restart chip click")
	}
	if _, isQuit := quitCmd().(tea.QuitMsg); !isQuit {
		t.Fatalf("expected tea.QuitMsg on Restart chip click")
	}
	if !app.RestartRequested() {
		t.Fatalf("expected RestartRequested() == true after CLI Restart click")
	}

	// 6. Standalone .app mode (SPARKLEGIT_APP=1) invokes launchAppRestartHook instead of RestartRequested.
	t.Setenv("SPARKLEGIT_APP", "1")
	origLaunchHook := launchAppRestartHook
	t.Cleanup(func() { launchAppRestartHook = origLaunchHook })
	var launchedPath string
	launchAppRestartHook = func(appPath string) error {
		launchedPath = appPath
		return nil
	}
	app.restartRequested = false
	_, appQuitCmd := app.Update(tea.MouseMsg{
		X:      app.restartChipX1 + 1,
		Y:      app.restartChipY,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if appQuitCmd == nil {
		t.Fatalf("expected tea.Quit cmd in standalone app mode")
	}
	if _, isQuit := appQuitCmd().(tea.QuitMsg); !isQuit {
		t.Fatalf("expected tea.QuitMsg in standalone app mode")
	}
	if app.RestartRequested() {
		t.Fatalf("expected RestartRequested() == false in standalone app mode")
	}
	if launchedPath == "" || !strings.HasSuffix(launchedPath, ".app") {
		t.Fatalf("expected launched .app bundle path, got %q", launchedPath)
	}

	// 7. resolveAppBundlePath helper walks up to *.app or falls back to /Applications/SparkleGit.app.
	if got := resolveAppBundlePath("/opt/homebrew/Caskroom/sparklegit/0.9.0/SparkleGit.app/Contents/MacOS/SparkleGit"); got != "/opt/homebrew/Caskroom/sparklegit/0.9.0/SparkleGit.app" {
		t.Fatalf("resolveAppBundlePath cask = %q", got)
	}
	if got := resolveAppBundlePath("/usr/local/bin/skg"); got != "/Applications/SparkleGit.app" {
		t.Fatalf("resolveAppBundlePath fallback = %q", got)
	}
}

func TestBrewAndRestartI18nCatalogs(t *testing.T) {
	langs := []string{"en", "ko", "ja", "zh-CN", "es", "fr", "de"}
	for _, lang := range langs {
		tr := GetI18n(lang)
		fields := map[string]string{
			"SettingUpdateAction":       tr.SettingUpdateAction,
			"SettingUpdating":           tr.SettingUpdating,
			"SettingUpdateBrew":         tr.SettingUpdateBrew,
			"SettingUpdateBrewRunning":  tr.SettingUpdateBrewRunning,
			"SettingUpdateDone":         tr.SettingUpdateDone,
			"SettingUpdateDoneNoVer":    tr.SettingUpdateDoneNoVer,
			"StatusUpdatingBrew":        tr.StatusUpdatingBrew,
			"StatusUpdateComplete":      tr.StatusUpdateComplete,
			"StatusUpdateCompleteNoVer": tr.StatusUpdateCompleteNoVer,
			"BtnRestart":                tr.BtnRestart,
			"TooltipRestart":            tr.TooltipRestart,
		}
		for name, val := range fields {
			if strings.TrimSpace(val) == "" {
				t.Fatalf("lang %q missing i18n field %s", lang, name)
			}
		}
	}
}

func TestUpdateCheckDailyThrottleAndCachedBadge(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	prevVer := AppVersion
	AppVersion = "v0.1.0"
	defer func() { AppVersion = prevVer }()

	netCalls := 0
	prevClient := update.HTTPClient
	update.HTTPClient = &http.Client{
		Transport: telemetryRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			netCalls++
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

	// 1. Within 24h: Init skips network request, but shows N badge from CachedLatestVersion when newer than AppVersion.
	app := makeTestApp()
	app.cfg.LastUpdateCheckUnix = time.Now().Add(-2 * time.Hour).Unix()
	app.cfg.CachedLatestVersion = "v9.9.9"
	app.cfg.CachedReleaseURL = "https://github.com/lawnect/sparklegit/releases/tag/v9.9.9"
	initCmd := app.Init()
	_ = execCollectedCmds(initCmd)
	if netCalls != 0 {
		t.Fatalf("expected 0 network update checks within 24h, got %d", netCalls)
	}
	if !app.shouldShowUpdateBadge() || !app.toolbar.ShowUpdateBadge || app.latestVersion != "v9.9.9" {
		t.Fatalf("expected N badge from cached newer version, got badge=%v toolbar=%v latest=%q",
			app.shouldShowUpdateBadge(), app.toolbar.ShowUpdateBadge, app.latestVersion)
	}

	// 2. After updating AppVersion to match CachedLatestVersion, Init clears/does not show N badge and still skips network.
	AppVersion = "v9.9.9"
	appNew := makeTestApp()
	appNew.cfg.LastUpdateCheckUnix = time.Now().Add(-2 * time.Hour).Unix()
	appNew.cfg.CachedLatestVersion = "v9.9.9"
	appNew.cfg.CachedReleaseURL = "https://github.com/lawnect/sparklegit/releases/tag/v9.9.9"
	_ = execCollectedCmds(appNew.Init())
	if netCalls != 0 {
		t.Fatalf("expected 0 network update checks within 24h after update, got %d", netCalls)
	}
	if appNew.shouldShowUpdateBadge() || appNew.toolbar.ShowUpdateBadge {
		t.Fatalf("expected N badge cleared when AppVersion matches CachedLatestVersion")
	}

	// 3. After >= 24h, Init runs network check and updateCheckResultMsg persists cache fields.
	AppVersion = "v0.1.0"
	appStale := makeTestApp()
	appStale.cfg.LastUpdateCheckUnix = time.Now().Add(-25 * time.Hour).Unix()
	msgs := execCollectedCmds(appStale.Init())
	if netCalls != 1 {
		t.Fatalf("expected 1 network update check when >=24h elapsed, got %d", netCalls)
	}
	for _, msg := range msgs {
		if resMsg, ok := msg.(updateCheckResultMsg); ok {
			appStale.Update(resMsg)
		}
	}
	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if loaded.LastUpdateCheckUnix <= 0 || loaded.CachedLatestVersion != "v9.9.9" ||
		loaded.CachedReleaseURL != "https://github.com/lawnect/sparklegit/releases/tag/v9.9.9" {
		t.Fatalf("expected persisted update cache, got %+v", loaded)
	}
}

func TestSettingsShowWelcomeToggleAndSquareCheckboxes(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	repoDir := t.TempDir()

	// 1. Settings modal renders "시작 시 웰컴 보기" (ko) / "Show Welcome on Startup" (en) and ■ / □ checkboxes.
	app := makeTestApp()
	app.SetTransparent(false)
	if !app.SetTheme("sparkle-light") {
		t.Fatalf("failed to apply sparkle-light theme")
	}
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 36})
	app.openSettingsModal()

	koPlain := ansi.Strip(app.View())
	assertNoMissingBg(t, "ModalSettingsShowWelcomeKO", app.View())
	if !strings.Contains(koPlain, "시작 시 웰컴 보기") || !strings.Contains(koPlain, "■") || !strings.Contains(koPlain, "□") {
		t.Fatalf("expected '시작 시 웰컴 보기' with ■/□ checkboxes in KO ModalSettings:\n%s", koPlain)
	}

	app.SetLanguage("en")
	enPlain := ansi.Strip(app.View())
	assertNoMissingBg(t, "ModalSettingsShowWelcomeEN", app.View())
	if !strings.Contains(enPlain, "Show Welcome on Startup") || !strings.Contains(enPlain, "■") || !strings.Contains(enPlain, "□") {
		t.Fatalf("expected 'Show Welcome on Startup' with ■/□ checkboxes in EN ModalSettings:\n%s", enPlain)
	}

	// Verify all 7 languages have SettingShowWelcome translated.
	for _, lang := range []string{"en", "ko", "ja", "zh-CN", "es", "fr", "de"} {
		if strings.TrimSpace(GetI18n(lang).SettingShowWelcome) == "" {
			t.Fatalf("lang %q missing SettingShowWelcome", lang)
		}
	}

	// 2. Clicking settingsRowShowWelcome toggles ShowWelcomeOnStartup off and persists to config.json.
	var swHit *modalHit
	for i, id := range app.settingsRowIDs() {
		if id == settingsRowShowWelcome {
			wantID := fmt.Sprintf("settings:item:%d", i)
			for j := range app.modal.RelHits {
				if app.modal.RelHits[j].ID == wantID {
					swHit = &app.modal.RelHits[j]
					break
				}
			}
			break
		}
	}
	if swHit == nil {
		t.Fatalf("expected hit for settingsRowShowWelcome")
	}
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + swHit.X1 + 1,
		Y:      app.modal.ContentY + swHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.cfg.IsShowWelcomeOnStartup() {
		t.Fatalf("expected ShowWelcomeOnStartup toggled off")
	}
	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if loaded.ShowWelcomeOnStartup == nil || loaded.IsShowWelcomeOnStartup() {
		t.Fatalf("expected persisted ShowWelcomeOnStartup=false, got %v", loaded.ShowWelcomeOnStartup)
	}

	// 3. Startup behavior when launched without explicit repo path:
	//    a) ShowWelcomeOnStartup=false with RecentRepos opens recent repo directly (skips Welcome).
	cfgSkipWelcome := &config.Config{
		RecentRepos: []string{repoDir},
		Theme:       "sparkle-dark",
		Language:    "en",
	}
	cfgSkipWelcome.SetShowWelcomeOnStartup(false)
	appSkipped := NewApp(cfgSkipWelcome, "")
	if appSkipped.welcome.Active || appSkipped.gitClient == nil || appSkipped.gitClient.RepoPath != repoDir {
		t.Fatalf("expected ShowWelcomeOnStartup=false to skip Welcome and open %q, got welcome=%v gitClient=%v",
			repoDir, appSkipped.welcome.Active, appSkipped.gitClient)
	}

	//    b) ShowWelcomeOnStartup=true shows Welcome even when RestoreLastSession=true and OpenRepos is populated.
	cfgForceWelcome := &config.Config{
		OpenRepos:          []string{repoDir},
		RestoreLastSession: true,
		Theme:              "sparkle-dark",
		Language:           "en",
	}
	cfgForceWelcome.SetShowWelcomeOnStartup(true)
	appForced := NewApp(cfgForceWelcome, "")
	if !appForced.welcome.Active || appForced.gitClient != nil {
		t.Fatalf("expected ShowWelcomeOnStartup=true to show Welcome on startup, got welcome=%v gitClient=%v",
			appForced.welcome.Active, appForced.gitClient)
	}
}
