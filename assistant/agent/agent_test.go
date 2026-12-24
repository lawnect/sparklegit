package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestBuildArgs(t *testing.T) {
	const prompt = "write commit message"

	tests := []struct {
		name    string
		agentID string
		model   string
		want    []string
	}{
		{
			name:    "claude without model",
			agentID: "claude",
			model:   "",
			want:    []string{"--tools", "", "-p", prompt},
		},
		{
			name:    "claude with default model",
			agentID: "claude",
			model:   "default",
			want:    []string{"--tools", "", "-p", prompt},
		},
		{
			name:    "claude with explicit model",
			agentID: "claude",
			model:   "sonnet",
			want:    []string{"--tools", "", "--model", "sonnet", "-p", prompt},
		},
		{
			name:    "codex without model",
			agentID: "codex",
			model:   "",
			want:    []string{"exec", prompt},
		},
		{
			name:    "codex with explicit model",
			agentID: "codex",
			model:   "gpt-5-codex",
			want:    []string{"exec", "--model", "gpt-5-codex", prompt},
		},
		{
			name:    "agy without model",
			agentID: "agy",
			model:   "",
			want:    []string{"-p", prompt},
		},
		{
			name:    "agy with explicit model",
			agentID: "agy",
			model:   "gemini-2.5-pro",
			want:    []string{"--model", "gemini-2.5-pro", "-p", prompt},
		},
		{
			name:    "opencode without model",
			agentID: "opencode",
			model:   "",
			want:    []string{"run", prompt},
		},
		{
			name:    "opencode with explicit model",
			agentID: "opencode",
			model:   "anthropic/claude-sonnet-4-5",
			want:    []string{"run", "--model", "anthropic/claude-sonnet-4-5", prompt},
		},
		{
			name:    "model with allowed punctuation",
			agentID: "opencode",
			model:   "org/model_v1.2-rc1:latest@edge",
			want:    []string{"run", "--model", "org/model_v1.2-rc1:latest@edge", prompt},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildArgs(tc.agentID, tc.model, prompt)
			if err != nil {
				t.Fatalf("BuildArgs(%q, %q) unexpected error: %v", tc.agentID, tc.model, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("BuildArgs(%q, %q) = %#v, want %#v", tc.agentID, tc.model, got, tc.want)
			}
		})
	}

	if _, err := BuildArgs("unknown", "", prompt); err == nil {
		t.Fatal("BuildArgs(\"unknown\") expected error")
	}

	badModels := []string{
		"-malicious",
		"--tools=bash",
		"sonnet;rm -rf",
		"sonnet bad",
		"sonnet\ninjection",
		"sonnet$var",
	}
	for _, bad := range badModels {
		if _, err := BuildArgs("claude", bad, prompt); err == nil {
			t.Errorf("BuildArgs(\"claude\", %q) expected error for invalid model", bad)
		}
	}
}

func TestResolveAgentOff(t *testing.T) {
	id, err := ResolveAgent("off")
	if err == nil {
		t.Fatalf("ResolveAgent(\"off\") expected error, got id=%q", id)
	}
	if id != "" {
		t.Fatalf("ResolveAgent(\"off\") id = %q, want empty", id)
	}
}

func TestResolveAgentWithStubLookPath(t *testing.T) {
	origLookPath := lookPath
	t.Cleanup(func() { lookPath = origLookPath })

	t.Run("auto picks first installed in priority order", func(t *testing.T) {
		lookPath = func(file string) (string, error) {
			if file == "codex" || file == "opencode" {
				return "/usr/local/bin/" + file, nil
			}
			return "", errors.New("not found")
		}

		got, err := ResolveAgent("auto")
		if err != nil {
			t.Fatalf("ResolveAgent(\"auto\") unexpected error: %v", err)
		}
		if got != "codex" {
			t.Fatalf("ResolveAgent(\"auto\") = %q, want %q", got, "codex")
		}
	})

	t.Run("auto returns error when none installed", func(t *testing.T) {
		lookPath = func(string) (string, error) {
			return "", errors.New("not found")
		}

		if _, err := ResolveAgent("auto"); err == nil {
			t.Fatal("ResolveAgent(\"auto\") expected error when no CLI is installed")
		}
	})

	t.Run("explicit installed agent succeeds", func(t *testing.T) {
		lookPath = func(file string) (string, error) {
			if file == "agy" {
				return "/usr/local/bin/agy", nil
			}
			return "", errors.New("not found")
		}

		got, err := ResolveAgent("agy")
		if err != nil {
			t.Fatalf("ResolveAgent(\"agy\") unexpected error: %v", err)
		}
		if got != "agy" {
			t.Fatalf("ResolveAgent(\"agy\") = %q, want %q", got, "agy")
		}
	})

	t.Run("explicit uninstalled agent fails", func(t *testing.T) {
		lookPath = func(string) (string, error) {
			return "", errors.New("not found")
		}

		if _, err := ResolveAgent("claude"); err == nil {
			t.Fatal("ResolveAgent(\"claude\") expected error when uninstalled")
		}
	})

	t.Run("unknown agent fails", func(t *testing.T) {
		if _, err := ResolveAgent("unknown-cli"); err == nil {
			t.Fatal("ResolveAgent(\"unknown-cli\") expected error")
		}
	})
}

func TestAvailableAgents(t *testing.T) {
	origLookPath := lookPath
	t.Cleanup(func() { lookPath = origLookPath })

	lookPath = func(file string) (string, error) {
		if file == "claude" || file == "opencode" {
			return "/usr/local/bin/" + file, nil
		}
		return "", errors.New("not found")
	}

	agents := AvailableAgents()
	if len(agents) != 6 {
		t.Fatalf("len(AvailableAgents()) = %d, want 6", len(agents))
	}

	wantOrder := []string{"auto", "claude", "codex", "agy", "opencode", "off"}
	wantInstalled := map[string]bool{
		"auto":     true,
		"claude":   true,
		"codex":    false,
		"agy":      false,
		"opencode": true,
		"off":      false,
	}

	for i, agent := range agents {
		if agent.ID != wantOrder[i] {
			t.Fatalf("agents[%d].ID = %q, want %q", i, agent.ID, wantOrder[i])
		}
		if agent.Installed != wantInstalled[agent.ID] {
			t.Fatalf("agent %q Installed = %v, want %v", agent.ID, agent.Installed, wantInstalled[agent.ID])
		}
	}
}

func TestListModels(t *testing.T) {
	origLookPath := lookPath
	origHomeDir := userHomeDir
	t.Cleanup(func() {
		lookPath = origLookPath
		userHomeDir = origHomeDir
	})

	t.Run("off returns default only", func(t *testing.T) {
		got := ListModels(context.Background(), "off")
		want := []string{"default"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListModels(\"off\") = %v, want %v", got, want)
		}
	})

	t.Run("claude returns default first and curated presets", func(t *testing.T) {
		lookPath = func(file string) (string, error) {
			if file == "claude" {
				return "/usr/local/bin/claude", nil
			}
			return "", errors.New("not found")
		}

		got := ListModels(context.Background(), "claude")
		want := []string{"default", "sonnet", "haiku", "opus", "claude-sonnet-4-6", "claude-haiku-4-5", "claude-opus-4-6"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListModels(\"claude\") = %v, want %v", got, want)
		}
	})

	t.Run("codex reads config.toml model and deduplicates presets", func(t *testing.T) {
		home := t.TempDir()
		codexDir := filepath.Join(home, ".codex")
		if err := os.MkdirAll(codexDir, 0o755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}
		if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("model = \"gpt-5-codex\" # active\n\n[profiles.fast]\nmodel = \"o4-mini\"\n"), 0o600); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}

		userHomeDir = func() (string, error) { return home, nil }
		lookPath = func(file string) (string, error) {
			if file == "codex" {
				return "/usr/local/bin/codex", nil
			}
			return "", errors.New("not found")
		}

		got := ListModels(context.Background(), "codex")
		want := []string{"default", "gpt-5-codex", "gpt-5.1-codex-mini", "o4-mini", "o3"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListModels(\"codex\") = %v, want %v", got, want)
		}
	})

	if runtime.GOOS == "windows" {
		return
	}

	t.Run("agy parses stdout models and ignores noisy stderr", func(t *testing.T) {
		binDir := t.TempDir()
		script := filepath.Join(binDir, "agy")
		body := `#!/bin/sh
echo "I1214 noisy stderr log" >&2
if [ "$1" = "models" ]; then
  printf '%s\n' \
    "Available models:" \
    "MODEL                   PROVIDER" \
    "----------------------  ----------" \
    "- gemini-2.5-pro        google" \
    "  claude-sonnet-4-6     anthropic" \
    "  gemini-2.5-pro        google"
  exit 0
fi
exit 1
`
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		lookPath = func(file string) (string, error) {
			if file == "agy" {
				return script, nil
			}
			return "", errors.New("not found")
		}

		got := ListModels(context.Background(), "agy")
		want := []string{"default", "gemini-2.5-pro", "claude-sonnet-4-6"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListModels(\"agy\") = %v, want %v", got, want)
		}
	})

	t.Run("opencode parses stdout models and falls back when empty", func(t *testing.T) {
		binDir := t.TempDir()
		script := filepath.Join(binDir, "opencode")
		body := `#!/bin/sh
if [ "$1" = "models" ]; then
  printf "anthropic/claude-sonnet-4-5\nopenai/gpt-5\nanthropic/claude-sonnet-4-5\n"
  exit 0
fi
exit 1
`
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		lookPath = func(file string) (string, error) {
			if file == "opencode" {
				return script, nil
			}
			return "", errors.New("not found")
		}

		got := ListModels(context.Background(), "opencode")
		want := []string{"default", "anthropic/claude-sonnet-4-5", "openai/gpt-5"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListModels(\"opencode\") = %v, want %v", got, want)
		}

		// Replace script with failing one to verify fallback presets.
		if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}
		fallbackGot := ListModels(context.Background(), "opencode")
		if len(fallbackGot) < 2 || fallbackGot[0] != "default" {
			t.Fatalf("ListModels(\"opencode\") fallback = %v, want default + presets", fallbackGot)
		}
	})
}

func TestParseModelLinesHardening(t *testing.T) {
	raw := "\x1b[1;36mMODEL\x1b[0m\n" +
		"\x1b[32mgemini-2.5-pro\x1b[0m  google\n" +
		"\x1b]0;window title\x07claude-sonnet-4-6\n" +
		"--dangerous-flag\n" +
		"-another-flag\n" +
		"bad;token\n" +
		"openai/gpt-5\n"

	got := parseModelLines(raw)
	want := []string{"gemini-2.5-pro", "claude-sonnet-4-6", "openai/gpt-5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseModelLines() = %v, want %v", got, want)
	}
}
