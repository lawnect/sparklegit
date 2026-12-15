package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
)

func TestMergeConflictPerHunkSelectionAndStage(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	multiConflict := strings.Join([]string{
		"package main",
		"<<<<<<< HEAD",
		"oursHunk1()",
		"||||||| base",
		"baseHunk1()",
		"=======",
		"theirsHunk1()",
		">>>>>>> incoming",
		"func middle() {}",
		"<<<<<<< HEAD",
		"oursHunk2()",
		"=======",
		"theirsHunk2()",
		">>>>>>> incoming",
		"func end() {}",
		"",
	}, "\n")

	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	app.SetLanguage("ko")

	app.openConflictModal([]git.ConflictFile{
		{Path: "a.go", Content: multiConflict},
		{Path: "b.go", Content: "<<<<<<< HEAD\noursB\n=======\ntheirsB\n>>>>>>> incoming\n"},
	})
	if len(app.modal.ConflictHunkChoices) != 2 {
		t.Fatalf("expected 2 initialized hunk choices, got %d", len(app.modal.ConflictHunkChoices))
	}

	view0 := app.View()
	assertNoMissingBg(t, "MergeConflictHunkInit", view0)
	plain0 := ansi.Strip(view0)
	if !strings.Contains(plain0, "── 충돌 #1 ──") || !strings.Contains(plain0, "── 충돌 #2 ──") {
		t.Fatalf("expected hunk headers in Korean view:\n%s", plain0)
	}
	if strings.Contains(plain0, "□ ──") || strings.Contains(plain0, "■ ──") {
		t.Fatalf("did not expect legacy □/■ prefix in hunk headers:\n%s", plain0)
	}
	if strings.Count(plain0, "[ ] 선택") < 4 {
		t.Fatalf("expected 4 unselected '[ ] 선택' buttons (2 per hunk) in Korean view:\n%s", plain0)
	}
	if !strings.Contains(plain0, "+ 스테이지") {
		t.Fatalf("expected default '+ 스테이지' button when no hunk is selected:\n%s", plain0)
	}

	hitMap := make(map[string]modalHit)
	for _, h := range app.modal.RelHits {
		hitMap[h.ID] = h
	}
	for _, id := range []string{
		"conflict:hunk_ours:0", "conflict:hunk_theirs:0",
		"conflict:hunk_ours:1", "conflict:hunk_theirs:1",
	} {
		if _, ok := hitMap[id]; !ok {
			t.Fatalf("expected hit region %q, got %+v", id, app.modal.RelHits)
		}
	}

	// Verify left/right hunk button hit-boxes never overlap and align with the right-aligned button text.
	plainLines0 := strings.Split(plain0, "\n")
	for _, pair := range [][2]string{
		{"conflict:hunk_ours:0", "conflict:hunk_theirs:0"},
		{"conflict:hunk_ours:1", "conflict:hunk_theirs:1"},
	} {
		lh := hitMap[pair[0]]
		rh := hitMap[pair[1]]
		if lh.Y != rh.Y {
			t.Fatalf("expected %s and %s on same Y, got %d vs %d", pair[0], pair[1], lh.Y, rh.Y)
		}
		if !(lh.X1 < lh.X2 && lh.X2 < rh.X1 && rh.X1 < rh.X2) {
			t.Fatalf("expected non-overlapping ordered hit boxes for %s (%+v) and %s (%+v)", pair[0], lh, pair[1], rh)
		}
		rowY := app.modal.ContentY + lh.Y
		if rowY < 0 || rowY >= len(plainLines0) {
			t.Fatalf("hit row Y=%d out of bounds (lines=%d)", rowY, len(plainLines0))
		}
		leftSlice := ansi.Cut(plainLines0[rowY], app.modal.ContentX+lh.X1, app.modal.ContentX+lh.X2)
		rightSlice := ansi.Cut(plainLines0[rowY], app.modal.ContentX+rh.X1, app.modal.ContentX+rh.X2)
		if !strings.Contains(leftSlice, "[ ] 선택") {
			t.Fatalf("expected left hit slice %q to cover '[ ] 선택' on row %q", leftSlice, plainLines0[rowY])
		}
		if !strings.Contains(rightSlice, "[ ] 선택") {
			t.Fatalf("expected right hit slice %q to cover '[ ] 선택' on row %q", rightSlice, plainLines0[rowY])
		}
	}

	// Clicking the hunk label (left of the button) focuses diff pane without selecting the hunk.
	h0 := hitMap["conflict:hunk_ours:0"]
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + h0.X1 - 2,
		Y:      app.modal.ContentY + h0.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.ConflictHunkChoices[0].UseOurs || app.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("clicking outside button should not toggle choice: %+v", app.modal.ConflictHunkChoices[0])
	}

	// Click hunk #0 ours button (mouse click via RelHits).
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + h0.X1 + 1,
		Y:      app.modal.ContentY + h0.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if !app.modal.ConflictHunkChoices[0].UseOurs || app.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("unexpected choice after clicking hunk 0 ours: %+v", app.modal.ConflictHunkChoices[0])
	}

	view1 := app.View()
	assertNoMissingBg(t, "MergeConflictHunkPartial", view1)
	plain1 := ansi.Strip(view1)
	if !strings.Contains(plain1, "[✓] 선택") {
		t.Fatalf("expected checked '[✓] 선택' on hunk #1:\n%s", plain1)
	}
	if !strings.Contains(plain1, "✓ 선택 적용 (1/2)") {
		t.Fatalf("expected partial apply badge '✓ 선택 적용 (1/2)' in Korean:\n%s", plain1)
	}
	if !strings.Contains(plain1, "┃") || !strings.Contains(plain1, "│") {
		t.Fatalf("expected chosen ┃ and unchosen │ borders on hunk #1:\n%s", plain1)
	}

	// Clicking hunk #0 theirs button clears ours and selects theirs exclusively.
	h0Theirs := hitMap["conflict:hunk_theirs:0"]
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + h0Theirs.X1 + 1,
		Y:      app.modal.ContentY + h0Theirs.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.ConflictHunkChoices[0].UseOurs || !app.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected clicking theirs to clear ours and select theirs: %+v", app.modal.ConflictHunkChoices[0])
	}
	view2 := app.View()
	assertNoMissingBg(t, "MergeConflictHunkSwitchedRight", view2)
	plainLines2 := strings.Split(ansi.Strip(view2), "\n")
	row0Y := app.modal.ContentY + h0.Y
	leftSlice2 := ansi.Cut(plainLines2[row0Y], app.modal.ContentX+h0.X1, app.modal.ContentX+h0.X2)
	rightSlice2 := ansi.Cut(plainLines2[row0Y], app.modal.ContentX+h0Theirs.X1, app.modal.ContentX+h0Theirs.X2)
	if !strings.Contains(leftSlice2, "[ ] 선택") || !strings.Contains(rightSlice2, "[✓] 선택") {
		t.Fatalf("expected left '[ ] 선택' and right '[✓] 선택', got left=%q right=%q", leftSlice2, rightSlice2)
	}

	// Clicking hunk #0 theirs again unselects it.
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + h0Theirs.X1 + 1,
		Y:      app.modal.ContentY + h0Theirs.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if app.modal.ConflictHunkChoices[0].UseOurs || app.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected clicking already-selected theirs to unselect it: %+v", app.modal.ConflictHunkChoices[0])
	}

	// Clicking hunk #0 ours again selects ours cleanly before file-switch test.
	app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + h0.X1 + 1,
		Y:      app.modal.ContentY + h0.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if !app.modal.ConflictHunkChoices[0].UseOurs || app.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected hunk 0 ours re-selected: %+v", app.modal.ConflictHunkChoices[0])
	}

	// Switching to file 1 resets ConflictHunkChoices, and switching back initializes 2 unchecked hunks.
	app.handleModalAction("conflict:file:1")
	if len(app.modal.ConflictHunkChoices) != 1 || app.modal.ConflictHunkChoices[0].UseOurs || app.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected reset hunk choices on file switch, got %+v", app.modal.ConflictHunkChoices)
	}
	app.handleModalAction("conflict:file:0")
	if len(app.modal.ConflictHunkChoices) != 2 || app.modal.ConflictHunkChoices[0].UseOurs {
		t.Fatalf("expected fresh unchecked choices when returning to file 0, got %+v", app.modal.ConflictHunkChoices)
	}

	// End-to-end partial validation + full apply in a real temp git repo.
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
	baseBody := strings.Join([]string{
		"package main",
		"var a = 0",
		"func c1() {}",
		"func c2() {}",
		"func c3() {}",
		"func c4() {}",
		"func c5() {}",
		"var b = 0",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte(baseBody), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "base")
	runGitCmd("checkout", "-b", "side")
	sideBody := strings.ReplaceAll(strings.ReplaceAll(baseBody, "var a = 0", "var a = 2"), "var b = 0", "var b = 2")
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte(sideBody), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "side")
	runGitCmd("checkout", "-")
	mainBody := strings.ReplaceAll(strings.ReplaceAll(baseBody, "var a = 0", "var a = 1"), "var b = 0", "var b = 1")
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte(mainBody), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "main")
	if out, err := exec.Command("git", "-C", repoDir, "merge", "side").CombinedOutput(); err == nil {
		t.Fatalf("expected merge conflict, got success: %s", string(out))
	}

	cfg := &config.Config{OpenRepos: []string{repoDir}, ActiveRepo: 0, Theme: "sparkle-dark", Language: "en"}
	realApp := NewApp(cfg, repoDir)
	realApp.SetTransparent(false)
	realApp.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	c := git.NewClient(repoDir, "")
	realApp.gitClient = c
	realApp.repoInfo = &git.RepoInfo{Name: filepath.Base(repoDir), RootPath: repoDir, CurrentBranch: "main"}
	realFiles, err := c.ConflictFiles()
	if err != nil || len(realFiles) != 1 {
		t.Fatalf("expected 1 conflict file, got %+v err=%v", realFiles, err)
	}
	realApp.openConflictModal(realFiles)
	if len(realApp.modal.ConflictHunkChoices) != 2 {
		t.Fatalf("expected 2 conflict hunks in real repo, got %d", len(realApp.modal.ConflictHunkChoices))
	}

	// Exclusive selection on hunk #0: ours -> theirs clears ours -> ours clears theirs. Leave hunk #1 unselected -> stage warns and preserves selection.
	realApp.handleModalAction("conflict:hunk_ours:0")
	realApp.handleModalAction("conflict:hunk_theirs:0")
	if realApp.modal.ConflictHunkChoices[0].UseOurs || !realApp.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected theirs to replace ours on hunk #0, got %+v", realApp.modal.ConflictHunkChoices[0])
	}
	realApp.handleModalAction("conflict:hunk_ours:0")
	if !realApp.modal.ConflictHunkChoices[0].UseOurs || realApp.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected ours to replace theirs on hunk #0, got %+v", realApp.modal.ConflictHunkChoices[0])
	}
	enPartial := ansi.Strip(realApp.View())
	if !strings.Contains(enPartial, "[✓] Select") || !strings.Contains(enPartial, "[ ] Select") {
		t.Fatalf("expected English '[✓] Select' and '[ ] Select' labels:\n%s", enPartial)
	}
	if !strings.Contains(enPartial, "✓ Apply (1/2)") {
		t.Fatalf("expected English '✓ Apply (1/2)' button:\n%s", enPartial)
	}
	if cmd := realApp.handleModalAction("conflict:stage"); cmd != nil {
		t.Fatalf("expected partial hunk stage to abort before running git command")
	}
	if !strings.Contains(realApp.statusErr, "Select remaining conflict hunks (1/2)") {
		t.Fatalf("expected remaining hunks status warning, got %q", realApp.statusErr)
	}
	if !realApp.modal.ConflictHunkChoices[0].UseOurs || realApp.modal.ConflictHunkChoices[0].UseTheirs {
		t.Fatalf("expected hunk choices to be preserved on partial warning")
	}

	// Select hunk #1 theirs -> stage applies exclusive choices (hunk #0 ours, hunk #1 theirs) and clears remaining conflicts.
	realApp.handleModalAction("conflict:hunk_theirs:1")
	if realApp.statusErr != "" {
		t.Fatalf("expected statusErr cleared when toggling hunk button, got %q", realApp.statusErr)
	}
	stageCmd := realApp.handleModalAction("conflict:stage")
	if stageCmd == nil {
		t.Fatal("expected stageCmd when all hunks have selections")
	}
	realApp.Update(stageCmd())
	if len(realApp.modal.Conflicts) != 0 {
		t.Fatalf("expected 0 remaining conflicts after applying hunk choices, got %+v", realApp.modal.Conflicts)
	}
	gotDisk, err := os.ReadFile(filepath.Join(repoDir, "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	wantDisk := strings.Join([]string{
		"package main",
		"var a = 1",
		"func c1() {}",
		"func c2() {}",
		"func c3() {}",
		"func c4() {}",
		"func c5() {}",
		"var b = 2",
		"",
	}, "\n")
	if string(gotDisk) != wantDisk {
		t.Fatalf("disk content mismatch:\ngot:\n%q\nwant:\n%q", string(gotDisk), wantDisk)
	}

	// Closing modal clears ConflictHunkChoices.
	realApp.closeModal()
	if realApp.modal.ConflictHunkChoices != nil {
		t.Fatalf("expected closeModal to clear ConflictHunkChoices, got %+v", realApp.modal.ConflictHunkChoices)
	}
}

func TestOpenLocalFileInEditorAndConflictCmd(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("editor launcher test targets darwin/linux")
	}
	binDir := t.TempDir()
	outLog := filepath.Join(binDir, "invoked.txt")
	fakeCode := filepath.Join(binDir, "code")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + outLog + "\"\n"
	if err := os.WriteFile(fakeCode, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	repoDir := t.TempDir()
	target := filepath.Join(repoDir, "conflict.go")
	if err := os.WriteFile(target, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Non-GUI $VISUAL ("vim") should fall through to GUI $EDITOR ("code").
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VISUAL", "vim")
	t.Setenv("EDITOR", "code")

	bin, args, ok := resolveGUIEditorCmd(target)
	if !ok || filepath.Base(bin) != "code" || len(args) != 1 || args[0] != target {
		t.Fatalf("unexpected resolveGUIEditorCmd result: ok=%v bin=%q args=%v", ok, bin, args)
	}

	cfg := &config.Config{OpenRepos: []string{repoDir}, ActiveRepo: 0, Theme: "sparkle-dark", Language: "en"}
	app := NewApp(cfg, repoDir)
	app.gitClient = git.NewClient(repoDir, "")
	app.openConflictModal([]git.ConflictFile{{Path: "conflict.go", Content: "package main\n"}})

	cmd := app.openConflictFileCmd()
	if cmd == nil {
		t.Fatal("expected openConflictFileCmd to return a tea.Cmd")
	}
	msg := cmd()
	doneMsg, ok := msg.(gitOpDoneMsg)
	if !ok {
		t.Fatalf("expected gitOpDoneMsg, got %T", msg)
	}
	if doneMsg.err != nil {
		t.Fatalf("expected no error opening conflict file, got %v", doneMsg.err)
	}
	if doneMsg.reload {
		t.Fatal("expected reload=false on Open conflict file")
	}
	if !strings.Contains(doneMsg.message, "Opened conflict.go in editor") {
		t.Fatalf("unexpected status message: %q", doneMsg.message)
	}
	app.Update(doneMsg)
	if app.modal.Kind != ModalMergeConflict {
		t.Fatalf("expected MergeConflict modal to stay open, got %v", app.modal.Kind)
	}
	if app.statusMsg != "Opened conflict.go in editor" {
		t.Fatalf("expected statusMsg updated, got %q", app.statusMsg)
	}
}

func TestMergeConflictSplitStagedSectionAndReopen(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	// 1. Mock layout verification: both sections rendered with standard tree icons and empty staged placeholder.
	app := makeTestApp()
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	app.SetLanguage("ko")
	app.openConflictModal([]git.ConflictFile{
		{Path: "src/main.go", Content: "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> side\n"},
	})
	koEmpty := app.View()
	assertNoMissingBg(t, "MergeConflictStagedEmptyKo", koEmpty)
	koEmptyPlain := ansi.Strip(koEmpty)
	for _, want := range []string{"충돌 파일", "스테이지됨 (0)", "(없음)", "\ue5fe src/"} {
		if !strings.Contains(koEmptyPlain, want) {
			t.Fatalf("expected %q in Korean split conflict view:\n%s", want, koEmptyPlain)
		}
	}
	if strings.Contains(koEmptyPlain, "▾ src/") || strings.Contains(koEmptyPlain, "▸ src/") {
		t.Fatalf("expected standard Nerd Font folder icon instead of ▾/▸ in conflict tree:\n%s", koEmptyPlain)
	}

	app.SetLanguage("en")
	enEmpty := ansi.Strip(app.View())
	for _, want := range []string{"Conflicted Files", "Staged (0)", "(none)"} {
		if !strings.Contains(enEmpty, want) {
			t.Fatalf("expected %q in English split conflict view:\n%s", want, enEmpty)
		}
	}

	// 2. Real temp git repo end-to-end: resolve one of two files, verify it moves to Staged (1)
	//    with ✓ and ↺, then mouse-click ↺ (conflict:reopen:0) to restore it to Conflicted Files.
	repoDir := t.TempDir()
	runGitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	writeRepoFile := func(rel, body string) {
		t.Helper()
		full := filepath.Join(repoDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	runGitCmd("init")
	runGitCmd("config", "user.name", "Test User")
	runGitCmd("config", "user.email", "test@example.com")
	writeRepoFile("a.go", "package main\nvar a = 0\n")
	writeRepoFile("pkg/b.go", "package pkg\nvar b = 0\n")
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "base")

	runGitCmd("checkout", "-b", "incoming")
	writeRepoFile("a.go", "package main\nvar a = 2\n")
	writeRepoFile("pkg/b.go", "package pkg\nvar b = 2\n")
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "incoming")

	runGitCmd("checkout", "-")
	writeRepoFile("a.go", "package main\nvar a = 1\n")
	writeRepoFile("pkg/b.go", "package pkg\nvar b = 1\n")
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "main")

	if out, err := exec.Command("git", "-C", repoDir, "merge", "incoming").CombinedOutput(); err == nil {
		t.Fatalf("expected merge conflict, got success: %s", string(out))
	}

	cfg := &config.Config{OpenRepos: []string{repoDir}, ActiveRepo: 0, Theme: "sparkle-dark", Language: "ko"}
	realApp := NewApp(cfg, repoDir)
	realApp.SetTransparent(false)
	realApp.Update(tea.WindowSizeMsg{Width: 130, Height: 34})
	c := git.NewClient(repoDir, "")
	realApp.gitClient = c
	realApp.repoInfo = &git.RepoInfo{Name: filepath.Base(repoDir), RootPath: repoDir, CurrentBranch: "main"}

	realFiles, err := c.ConflictFiles()
	if err != nil || len(realFiles) != 2 {
		t.Fatalf("expected 2 conflict files, got %+v err=%v", realFiles, err)
	}
	realApp.openConflictModal(realFiles)

	// Select pkg/b.go (index 1) and resolve with "theirs" so staged differs from HEAD.
	realApp.selectConflictFile(1)
	if cmd := realApp.handleModalAction("conflict:theirs"); cmd != nil {
		t.Fatal("expected confirmation modal before resolving")
	}
	confirmCmd := realApp.handleModalAction("confirm:confirm")
	if confirmCmd == nil {
		t.Fatal("expected resolve cmd after confirm")
	}
	realApp.Update(confirmCmd())

	if len(realApp.modal.Conflicts) != 1 || realApp.modal.Conflicts[0].Path != "a.go" {
		t.Fatalf("expected [a.go] remaining in Conflicts, got %+v", realApp.modal.Conflicts)
	}
	if len(realApp.modal.ConflictStaged) != 1 || realApp.modal.ConflictStaged[0] != "pkg/b.go" {
		t.Fatalf("expected [pkg/b.go] in ConflictStaged, got %+v", realApp.modal.ConflictStaged)
	}

	stagedView := realApp.View()
	assertNoMissingBg(t, "MergeConflictStagedOneKo", stagedView)
	stagedPlain := ansi.Strip(stagedView)
	for _, want := range []string{"충돌 파일", "스테이지됨 (1)", "\ue5fe pkg/", "✓ b.go", "↺"} {
		if !strings.Contains(stagedPlain, want) {
			t.Fatalf("expected %q in split view with 1 staged file:\n%s", want, stagedPlain)
		}
	}

	// Verify ConflictStaged is preserved across abort-confirm cancel snapshot.
	realApp.handleModalAction("conflict:abort")
	if realApp.modal.Kind != ModalConfirm {
		t.Fatalf("expected abort confirm modal, got %v", realApp.modal.Kind)
	}
	realApp.handleModalAction("confirm:cancel")
	if realApp.modal.Kind != ModalMergeConflict || len(realApp.modal.ConflictStaged) != 1 || realApp.modal.ConflictStaged[0] != "pkg/b.go" {
		t.Fatalf("expected ConflictStaged preserved after cancel, got %+v", realApp.modal.ConflictStaged)
	}
	_ = realApp.View()

	// Verify hit coordinates for conflict:reopen:0 cover ↺ and do not collide with conflict:file:* / conflict:dir:*.
	var reopenHit *modalHit
	for i := range realApp.modal.RelHits {
		h := &realApp.modal.RelHits[i]
		if h.ID == "conflict:reopen:0" {
			reopenHit = h
		} else if strings.HasPrefix(h.ID, "conflict:file:") || strings.HasPrefix(h.ID, "conflict:dir:") {
			if h.Y >= realApp.modal.ConflictStagedTopY {
				t.Fatalf("top tree hit %+v overflowed into staged section (stagedTopY=%d)", *h, realApp.modal.ConflictStagedTopY)
			}
		}
	}
	if reopenHit == nil {
		t.Fatalf("expected conflict:reopen:0 hit region, got %+v", realApp.modal.RelHits)
	}
	stagedLines := strings.Split(ansi.Strip(realApp.View()), "\n")
	hitSlice := ansi.Cut(stagedLines[realApp.modal.ContentY+reopenHit.Y], realApp.modal.ContentX+reopenHit.X1, realApp.modal.ContentX+reopenHit.X2)
	if !strings.Contains(hitSlice, "↺") {
		t.Fatalf("expected conflict:reopen:0 hit slice %q to cover ↺", hitSlice)
	}

	// Click ↺ via mouse event to reopen pkg/b.go back into Conflicted Files.
	_, clickCmd := realApp.Update(tea.MouseMsg{
		X:      realApp.modal.ContentX + reopenHit.X1 + 1,
		Y:      realApp.modal.ContentY + reopenHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if clickCmd == nil {
		t.Fatal("expected mouse click on conflict:reopen:0 to return reopen tea.Cmd")
	}
	realApp.Update(clickCmd())

	if len(realApp.modal.ConflictStaged) != 0 {
		t.Fatalf("expected 0 staged files after reopen, got %+v", realApp.modal.ConflictStaged)
	}
	if len(realApp.modal.Conflicts) != 2 {
		t.Fatalf("expected 2 conflict files after reopen, got %+v", realApp.modal.Conflicts)
	}
	selPath := realApp.modal.Conflicts[realApp.modal.ConflictCursor].Path
	if selPath != "pkg/b.go" {
		t.Fatalf("expected reopened file pkg/b.go to be selected automatically, got %q", selPath)
	}
	if !strings.Contains(realApp.modal.Conflicts[realApp.modal.ConflictCursor].Content, "<<<<<<<") {
		t.Fatalf("expected conflict markers restored in reopened file, got %q", realApp.modal.Conflicts[realApp.modal.ConflictCursor].Content)
	}
}

func TestMergeConflictResolveOursShowsStagedAndReopen(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)
	prevMode := TransparentMode
	defer func() { TransparentMode = prevMode }()

	repoDir := t.TempDir()
	runGitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	writeRepoFile := func(rel, body string) {
		t.Helper()
		full := filepath.Join(repoDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	runGitCmd("init")
	runGitCmd("config", "user.name", "Test User")
	runGitCmd("config", "user.email", "test@example.com")
	writeRepoFile("a.go", "package main\nvar a = 0\n")
	writeRepoFile("pkg/b.go", "package pkg\nvar b = 0\n")
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "base")

	runGitCmd("checkout", "-b", "incoming")
	writeRepoFile("a.go", "package main\nvar a = 2\n")
	writeRepoFile("pkg/b.go", "package pkg\nvar b = 2\n")
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "incoming")

	runGitCmd("checkout", "-")
	writeRepoFile("a.go", "package main\nvar a = 1\n")
	writeRepoFile("pkg/b.go", "package pkg\nvar b = 1\n")
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "main")

	if out, err := exec.Command("git", "-C", repoDir, "merge", "incoming").CombinedOutput(); err == nil {
		t.Fatalf("expected merge conflict, got success: %s", string(out))
	}

	cfg := &config.Config{OpenRepos: []string{repoDir}, ActiveRepo: 0, Theme: "sparkle-dark", Language: "ko"}
	app := NewApp(cfg, repoDir)
	app.SetTransparent(false)
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 34})
	c := git.NewClient(repoDir, "")
	app.gitClient = c
	app.repoInfo = &git.RepoInfo{Name: filepath.Base(repoDir), RootPath: repoDir, CurrentBranch: "main"}

	files, err := c.ConflictFiles()
	if err != nil || len(files) != 2 {
		t.Fatalf("expected 2 conflict files, got %+v err=%v", files, err)
	}
	app.openConflictModal(files)

	// Resolve pkg/b.go with Current (HEAD) ("ours"): git diff --cached is empty, yet it must appear in Staged (1).
	app.selectConflictFile(1)
	if cmd := app.handleModalAction("conflict:ours"); cmd != nil {
		t.Fatal("expected confirmation modal before resolving with ours")
	}
	confirmCmd := app.handleModalAction("confirm:confirm")
	if confirmCmd == nil {
		t.Fatal("expected resolve cmd after confirming conflict:ours")
	}
	app.Update(confirmCmd())

	if len(app.modal.Conflicts) != 1 || app.modal.Conflicts[0].Path != "a.go" {
		t.Fatalf("expected [a.go] remaining in Conflicts, got %+v", app.modal.Conflicts)
	}
	if len(app.modal.ConflictStaged) != 1 || app.modal.ConflictStaged[0] != "pkg/b.go" {
		t.Fatalf("expected [pkg/b.go] in ConflictStaged after ours resolution, got %+v", app.modal.ConflictStaged)
	}

	koView := app.View()
	assertNoMissingBg(t, "MergeConflictOursStagedOneKo", koView)
	koPlain := ansi.Strip(koView)
	for _, want := range []string{"충돌 파일", "스테이지됨 (1)", "✓ b.go", "↺"} {
		if !strings.Contains(koPlain, want) {
			t.Fatalf("expected %q in Korean view after ours resolution:\n%s", want, koPlain)
		}
	}

	app.SetLanguage("en")
	enView := app.View()
	enPlain := ansi.Strip(enView)
	for _, want := range []string{"Conflicted Files", "Staged (1)", "✓ b.go", "↺"} {
		if !strings.Contains(enPlain, want) {
			t.Fatalf("expected %q in English view after ours resolution:\n%s", want, enPlain)
		}
	}
	app.SetLanguage("ko")

	// Find conflict:reopen:0 hit region and click it via mouse to reopen pkg/b.go back to Conflicted Files.
	_ = app.View()
	var reopenHit *modalHit
	for i := range app.modal.RelHits {
		if app.modal.RelHits[i].ID == "conflict:reopen:0" {
			h := app.modal.RelHits[i]
			reopenHit = &h
			break
		}
	}
	if reopenHit == nil {
		t.Fatalf("expected conflict:reopen:0 hit region, got %+v", app.modal.RelHits)
	}

	_, clickCmd := app.Update(tea.MouseMsg{
		X:      app.modal.ContentX + reopenHit.X1 + 1,
		Y:      app.modal.ContentY + reopenHit.Y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if clickCmd == nil {
		t.Fatal("expected mouse click on conflict:reopen:0 to return reopen tea.Cmd")
	}
	app.Update(clickCmd())

	if len(app.modal.ConflictStaged) != 0 {
		t.Fatalf("expected 0 staged files after reopen, got %+v", app.modal.ConflictStaged)
	}
	if len(app.modal.Conflicts) != 2 {
		t.Fatalf("expected 2 conflict files after reopen, got %+v", app.modal.Conflicts)
	}
	if got := app.modal.Conflicts[app.modal.ConflictCursor].Path; got != "pkg/b.go" {
		t.Fatalf("expected reopened pkg/b.go selected, got %q", got)
	}
	if !strings.Contains(app.modal.Conflicts[app.modal.ConflictCursor].Content, "<<<<<<<") {
		t.Fatalf("expected conflict markers restored in pkg/b.go, got %q", app.modal.Conflicts[app.modal.ConflictCursor].Content)
	}
}
