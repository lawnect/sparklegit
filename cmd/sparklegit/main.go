package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/papership/sparklegit/internal/config"
	"github.com/papership/sparklegit/internal/git"
	"github.com/papership/sparklegit/internal/ui"
)

func main() {
	themeFlag := flag.String("theme", "", "override UI theme for this session (e.g. sparkle-dark, sparkle-light, catppuccin-mocha, tokyo-night, dracula, nord, gruvbox-dark)")
	langFlag := flag.String("lang", "", "override UI language for this session (auto, en, ko, ja, zh-CN, es, fr, de)")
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

	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "sparklegit error: %v\n", err)
		os.Exit(1)
	}
}
