package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/ui"
)

func main() {
	themeFlag := flag.String("theme", "", "override UI theme for this session (e.g. sparkle-dark, sparkle-light, busan-gwangalli, seoul-gwanak, catppuccin-mocha, dracula, nord, gruvbox-dark)")
	langFlag := flag.String("lang", "", "override UI language for this session (auto or a language code, e.g. en, ko, ru, zh-CN)")
	welcomeFlag := flag.Bool("welcome", false, "start on the Welcome / Intro launch screen")
	transparentFlag := flag.Bool("transparent", false, "force transparent background mode for this session")
	opaqueFlag := flag.Bool("opaque", false, "force opaque background mode for this session")
	listThemesFlag := flag.Bool("list-themes", false, "list available built-in and custom themes and exit")
	flag.Parse()

	if *listThemesFlag {
		for _, t := range ui.LoadThemes() {
			fmt.Printf("%-20s %s\n", t.Name, t.DisplayName)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to load config: %v\n", err)
		cfg = &config.Config{
			Theme:         "sparkle-dark",
			TransparentBg: true,
		}
	}

	startDir := ""
	if flag.NArg() > 0 {
		startDir = strings.TrimSpace(flag.Arg(0))
		if abs, err := filepath.Abs(startDir); err == nil {
			startDir = abs
		}
	}

	initialRepo := ""
	if !*welcomeFlag {
		if root, err := git.FindRepoRoot(startDir); err == nil && root != "" {
			initialRepo = root
		}
	}

	app := ui.NewApp(cfg, initialRepo)
	if *welcomeFlag {
		app.SetShowWelcome(true)
	}
	if strings.TrimSpace(*langFlag) != "" {
		app.SetLanguage(*langFlag)
	}
	if *transparentFlag {
		app.SetTransparent(true)
	} else if *opaqueFlag {
		app.SetTransparent(false)
	}
	if strings.TrimSpace(*themeFlag) != "" {
		if !app.SetTheme(*themeFlag) {
			fmt.Fprintf(os.Stderr, "warning: unknown theme %q, using default\n", *themeFlag)
		}
	}

	prog := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseAllMotion(),
	)
	defer fmt.Print("\x1b[>0s")

	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "sparklegit error: %v\n", err)
		os.Exit(1)
	}

	if app.RestartRequested() {
		execPath, err := resolveRestartExecutable()
		if err != nil {
			fmt.Fprintf(os.Stderr, "sparklegit restart error: %v\n", err)
			os.Exit(1)
		}
		if err := execRestart(execPath, os.Args, os.Environ()); err != nil {
			fmt.Fprintf(os.Stderr, "sparklegit restart error: %v\n", err)
			os.Exit(1)
		}
	}
}

func resolveRestartExecutable() (string, error) {
	isUsable := func(p string) (string, bool) {
		if strings.TrimSpace(p) == "" {
			return "", false
		}
		resolved := p
		if r, err := filepath.EvalSymlinks(p); err == nil && r != "" {
			resolved = r
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			return "", false
		}
		return resolved, true
	}

	findBrewSymlinkTarget := func() (string, bool) {
		var candidates []string
		if p, err := exec.LookPath("skg"); err == nil && p != "" {
			candidates = append(candidates, p)
		}
		candidates = append(candidates, "/opt/homebrew/bin/skg", "/usr/local/bin/skg")
		for _, c := range candidates {
			if resolved, ok := isUsable(c); ok {
				return resolved, true
			}
		}
		return "", false
	}

	execPath, execErr := os.Executable()
	if execErr == nil && execPath != "" {
		if strings.Contains(filepath.ToSlash(execPath), "/Cellar/sparklegit/") {
			if resolved, ok := findBrewSymlinkTarget(); ok {
				return resolved, nil
			}
		}
		if resolved, ok := isUsable(execPath); ok {
			return resolved, nil
		}
	}

	if resolved, ok := findBrewSymlinkTarget(); ok {
		return resolved, nil
	}
	if execErr != nil {
		return "", execErr
	}
	return "", fmt.Errorf("could not locate sparklegit executable for restart")
}
