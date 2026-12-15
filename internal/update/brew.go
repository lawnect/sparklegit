package update

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const brewTapTarget = "lawnect/tap/sparklegit"

var defaultCaskroomDirs = []string{
	"/opt/homebrew/Caskroom/sparklegit",
	"/usr/local/Caskroom/sparklegit",
}

// BrewInstallKind describes how SparkleGit was installed via Homebrew.
type BrewInstallKind int

const (
	BrewInstallNone BrewInstallKind = iota
	BrewInstallFormula
	BrewInstallCask
)

// String returns the human-readable name of k.
func (k BrewInstallKind) String() string {
	switch k {
	case BrewInstallFormula:
		return "formula"
	case BrewInstallCask:
		return "cask"
	default:
		return "none"
	}
}

// DetectBrewInstall inspects the running executable and environment to
// determine whether SparkleGit was installed as a Homebrew formula or cask.
func DetectBrewInstall() BrewInstallKind {
	execPath, err := os.Executable()
	if err == nil {
		if resolved, resolveErr := filepath.EvalSymlinks(execPath); resolveErr == nil {
			execPath = resolved
		}
	} else {
		execPath = ""
	}
	isAppBundle := os.Getenv("SPARKLEGIT_APP") == "1"
	return DetectBrewInstallWith(execPath, isAppBundle, defaultCaskroomDirs, FindBrewBinary())
}

// DetectBrewInstallWith determines the Homebrew installation kind from explicit
// path and environment inputs.
func DetectBrewInstallWith(execPath string, isAppBundle bool, caskroomDirs []string, brewPath string) BrewInstallKind {
	if strings.TrimSpace(brewPath) == "" {
		return BrewInstallNone
	}
	if isAppBundle {
		for _, dir := range caskroomDirs {
			if dir == "" {
				continue
			}
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				return BrewInstallCask
			}
		}
	}
	if strings.Contains(filepath.ToSlash(execPath), "/Cellar/sparklegit/") {
		return BrewInstallFormula
	}
	return BrewInstallNone
}

// FindBrewBinary locates the Homebrew executable on PATH or standard macOS
// installation prefixes, returning an empty string if none is found.
func FindBrewBinary() string {
	if p, err := exec.LookPath("brew"); err == nil && p != "" {
		return p
	}
	for _, candidate := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if p, err := exec.LookPath(candidate); err == nil && p != "" {
			return p
		}
	}
	return ""
}

// UpgradeArgs returns the brew CLI arguments needed to upgrade kind, or nil
// when kind is not a Homebrew installation.
func UpgradeArgs(kind BrewInstallKind) []string {
	switch kind {
	case BrewInstallFormula:
		return []string{"upgrade", brewTapTarget}
	case BrewInstallCask:
		return []string{"upgrade", "--cask", brewTapTarget}
	default:
		return nil
	}
}

// RunBrewUpgrade updates Homebrew taps (best-effort) and upgrades SparkleGit
// for the given installation kind, returning combined trimmed output.
func RunBrewUpgrade(ctx context.Context, kind BrewInstallKind) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	args := UpgradeArgs(kind)
	if len(args) == 0 {
		return "", fmt.Errorf("unsupported brew install kind: %s", kind)
	}
	brewPath := FindBrewBinary()
	if brewPath == "" {
		return "", fmt.Errorf("homebrew binary not found")
	}

	updateCmd := exec.CommandContext(ctx, brewPath, "update")
	updateOut, _ := updateCmd.CombinedOutput()
	if err := ctx.Err(); err != nil {
		return strings.TrimSpace(string(updateOut)), err
	}

	upgradeCmd := exec.CommandContext(ctx, brewPath, args...)
	upgradeOut, upgradeErr := upgradeCmd.CombinedOutput()

	combined := joinTrimmedOutput(string(updateOut), string(upgradeOut))
	if upgradeErr != nil {
		return combined, fmt.Errorf("brew %s: %w", strings.Join(args, " "), upgradeErr)
	}
	return combined, nil
}

func joinTrimmedOutput(parts ...string) string {
	var nonEmpty []string
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			nonEmpty = append(nonEmpty, trimmed)
		}
	}
	return strings.Join(nonEmpty, "\n")
}
