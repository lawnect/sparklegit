package update

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBrewInstallKindString(t *testing.T) {
	cases := []struct {
		kind BrewInstallKind
		want string
	}{
		{kind: BrewInstallNone, want: "none"},
		{kind: BrewInstallFormula, want: "formula"},
		{kind: BrewInstallCask, want: "cask"},
		{kind: BrewInstallKind(99), want: "none"},
	}

	for _, tc := range cases {
		if got := tc.kind.String(); got != tc.want {
			t.Fatalf("BrewInstallKind(%d).String() = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

func TestDetectBrewInstallWith(t *testing.T) {
	existingCaskroom := filepath.Join(t.TempDir(), "Caskroom", "sparklegit")
	if err := os.MkdirAll(existingCaskroom, 0o755); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}
	missingCaskroom := filepath.Join(t.TempDir(), "missing", "sparklegit")

	cases := []struct {
		name         string
		execPath     string
		isAppBundle  bool
		caskroomDirs []string
		brewPath     string
		want         BrewInstallKind
	}{
		{
			name:        "apple silicon formula path",
			execPath:    "/opt/homebrew/Cellar/sparklegit/0.0.9/bin/skg",
			isAppBundle: false,
			brewPath:    "/opt/homebrew/bin/brew",
			want:        BrewInstallFormula,
		},
		{
			name:        "intel formula path",
			execPath:    "/usr/local/Cellar/sparklegit/0.0.9/bin/skg",
			isAppBundle: false,
			brewPath:    "/usr/local/bin/brew",
			want:        BrewInstallFormula,
		},
		{
			name:         "cask app with existing caskroom dir",
			execPath:     "/Applications/SparkleGit.app/Contents/MacOS/skg",
			isAppBundle:  true,
			caskroomDirs: []string{missingCaskroom, existingCaskroom},
			brewPath:     "/opt/homebrew/bin/brew",
			want:         BrewInstallCask,
		},
		{
			name:         "cask app without caskroom dir",
			execPath:     "/Applications/SparkleGit.app/Contents/MacOS/skg",
			isAppBundle:  true,
			caskroomDirs: []string{missingCaskroom},
			brewPath:     "/opt/homebrew/bin/brew",
			want:         BrewInstallNone,
		},
		{
			name:        "non-brew local binary",
			execPath:    "/usr/local/bin/skg",
			isAppBundle: false,
			brewPath:    "/opt/homebrew/bin/brew",
			want:        BrewInstallNone,
		},
		{
			name:         "missing brew binary",
			execPath:     "/opt/homebrew/Cellar/sparklegit/0.0.9/bin/skg",
			isAppBundle:  true,
			caskroomDirs: []string{existingCaskroom},
			brewPath:     "",
			want:         BrewInstallNone,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectBrewInstallWith(tc.execPath, tc.isAppBundle, tc.caskroomDirs, tc.brewPath)
			if got != tc.want {
				t.Fatalf("DetectBrewInstallWith(%q, %v, %v, %q) = %v, want %v",
					tc.execPath, tc.isAppBundle, tc.caskroomDirs, tc.brewPath, got, tc.want)
			}
		})
	}
}

func TestUpgradeArgs(t *testing.T) {
	cases := []struct {
		name string
		kind BrewInstallKind
		want []string
	}{
		{
			name: "formula",
			kind: BrewInstallFormula,
			want: []string{"upgrade", "lawnect/tap/sparklegit"},
		},
		{
			name: "cask",
			kind: BrewInstallCask,
			want: []string{"upgrade", "--cask", "lawnect/tap/sparklegit"},
		},
		{
			name: "none",
			kind: BrewInstallNone,
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := UpgradeArgs(tc.kind)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("UpgradeArgs(%v) = %#v, want %#v", tc.kind, got, tc.want)
			}
		})
	}
}

func TestRunBrewUpgrade(t *testing.T) {
	t.Run("unsupported kind returns error", func(t *testing.T) {
		if _, err := RunBrewUpgrade(context.Background(), BrewInstallNone); err == nil {
			t.Fatalf("expected error for BrewInstallNone")
		}
	})

	t.Run("continues upgrade after update warning", func(t *testing.T) {
		binDir := t.TempDir()
		logPath := filepath.Join(t.TempDir(), "calls.log")
		brewScript := filepath.Join(binDir, "brew")
		script := "#!/bin/sh\n" +
			"echo \"$*\" >> \"" + logPath + "\"\n" +
			"if [ \"$1\" = \"update\" ]; then\n" +
			"  echo \"Warning: minor tap notice\" >&2\n" +
			"  exit 1\n" +
			"fi\n" +
			"echo \"Upgraded sparklegit\"\n"
		if err := os.WriteFile(brewScript, []byte(script), 0o755); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}
		t.Setenv("PATH", binDir)

		out, err := RunBrewUpgrade(context.Background(), BrewInstallCask)
		if err != nil {
			t.Fatalf("RunBrewUpgrade() unexpected error: %v (output: %q)", err, out)
		}
		if !strings.Contains(out, "Warning: minor tap notice") || !strings.Contains(out, "Upgraded sparklegit") {
			t.Fatalf("unexpected combined output: %q", out)
		}

		logged, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile() error: %v", err)
		}
		wantLog := "update\nupgrade --cask lawnect/tap/sparklegit\n"
		if string(logged) != wantLog {
			t.Fatalf("brew invocations = %q, want %q", string(logged), wantLog)
		}
	})
}
