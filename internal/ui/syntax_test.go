package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func saveAndApplySyntaxTestTheme(t *testing.T, themeName string, transparent bool) {
	t.Helper()
	prevProfile := lipgloss.ColorProfile()
	prevTheme := CurrentTheme
	prevTransparent := TransparentMode

	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() {
		applyThemeGlobals(prevTheme, BuildStylesWithMode(prevTheme, prevTransparent), prevTransparent)
		lipgloss.SetColorProfile(prevProfile)
	})

	for _, th := range BuiltinThemes() {
		if th.Name == themeName {
			applyThemeGlobals(th, BuildStylesWithMode(th, transparent), transparent)
			return
		}
	}
	t.Fatalf("builtin theme %q not found", themeName)
}

func TestHighlightCodeLinesLanguages(t *testing.T) {
	saveAndApplySyntaxTestTheme(t, "sparkle-dark", false)

	cases := []struct {
		name     string
		filename string
		source   string
	}{
		{
			name:     "Go",
			filename: "main.go",
			source:   "package main\n\nimport \"fmt\"\n\n// greet prints a greeting\nfunc main() {\n\tfmt.Println(\"hello\")\n}",
		},
		{
			name:     "Elixir",
			filename: "app.ex",
			source:   "defmodule App do\n  @moduledoc \"Demo\"\n  def greet(name) do\n    \"hello #{name}\"\n  end\nend",
		},
		{
			name:     "TypeScript",
			filename: "index.ts",
			source:   "interface User { id: number; name: string }\nconst greet = (u: User): string => `hi ${u.name}`;\nexport default greet;",
		},
		{
			name:     "JSON",
			filename: "package.json",
			source:   "{\n  \"name\": \"sparklegit\",\n  \"private\": true,\n  \"version\": 1\n}",
		},
		{
			name:     "Dockerfile",
			filename: "Dockerfile",
			source:   "FROM golang:1.24-alpine\nWORKDIR /app\nRUN go build -o sparklegit .",
		},
		{
			name:     "YAML",
			filename: "config.yaml",
			source:   "theme: sparkle-dark\ntransparent: false\nitems:\n  - one\n  - two",
		},
		{
			name:     "Markdown",
			filename: "README.md",
			source:   "# SparkleGit\n\nA fast **TUI** for Git.\n\n- item",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := highlightCodeLines(tc.filename, tc.source, ColorBg)
			wantRaw := strings.Split(tc.source, "\n")
			if len(got) != len(wantRaw) {
				t.Fatalf("line count mismatch for %s: got %d, want %d", tc.filename, len(got), len(wantRaw))
			}

			distinctAnsi := make(map[string]struct{})
			for i, line := range got {
				plain := ansi.Strip(line)
				wantPlain := strings.ReplaceAll(wantRaw[i], "\t", "    ")
				if plain != wantPlain {
					t.Fatalf("line %d text mismatch for %s: got %q, want %q", i+1, tc.filename, plain, wantPlain)
				}
				if line != "" && line != wantRaw[i] {
					distinctAnsi[line] = struct{}{}
				}
			}
			if len(distinctAnsi) == 0 {
				t.Fatalf("expected ANSI styling in highlighted output for %s", tc.filename)
			}

			// Verify highlighted output differs from plain unhighlighted fallback (multiple token colors).
			plainFallback := plainHighlightLines(tc.source, ColorBg)
			if strings.Join(got, "\n") == strings.Join(plainFallback, "\n") {
				t.Fatalf("expected %s to receive syntax token colors rather than plain fallback", tc.filename)
			}
		})
	}
}

func TestHighlightCodeBlockLanguages(t *testing.T) {
	saveAndApplySyntaxTestTheme(t, "sparkle-dark", false)

	cases := []struct {
		lang   string
		source string
	}{
		{"go", "func add(a, b int) int { return a + b }"},
		{"go title=main.go", "package main\nvar x = 42"},
		{"elixir", "Enum.map([1, 2, 3], &(&1 * 2))"},
		{"ts", "type ID = string | number;"},
		{"python", "def fib(n: int) -> int:\n    return n if n < 2 else fib(n-1) + fib(n-2)"},
		{"sql", "SELECT id, name FROM repos WHERE stars > 10;"},
		{"bash", "if [ -f go.mod ]; then echo \"ok\"; fi"},
		{"json", "{\"ok\": true, \"count\": 3}"},
	}

	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			got := highlightCodeBlock(tc.lang, tc.source, ColorPanelHeaderBg)
			wantRaw := strings.Split(tc.source, "\n")
			if len(got) != len(wantRaw) {
				t.Fatalf("line count mismatch for %q: got %d, want %d", tc.lang, len(got), len(wantRaw))
			}
			for i, ln := range got {
				if plain := ansi.Strip(ln); plain != wantRaw[i] {
					t.Fatalf("line %d text mismatch for %q: got %q, want %q", i+1, tc.lang, plain, wantRaw[i])
				}
			}
			plainFallback := plainHighlightLines(tc.source, ColorPanelHeaderBg)
			if strings.Join(got, "\n") == strings.Join(plainFallback, "\n") {
				t.Fatalf("expected %q code block to be syntax highlighted", tc.lang)
			}
		})
	}

	emptyLangSrc := "plain text line 1\nplain text line 2"
	gotEmpty := highlightCodeBlock("", emptyLangSrc, ColorBg)
	wantEmpty := plainHighlightLines(emptyLangSrc, ColorBg)
	if strings.Join(gotEmpty, "\n") != strings.Join(wantEmpty, "\n") {
		t.Fatalf("empty code block lang should fall back to plain lines")
	}
}

func TestHighlightUnknownAndHugeFallback(t *testing.T) {
	saveAndApplySyntaxTestTheme(t, "sparkle-dark", false)

	unknownSrc := "alpha beta\ngamma delta\n"
	gotUnknown := highlightCodeLines("foo.unknown", unknownSrc, ColorBg)
	wantUnknown := plainHighlightLines(unknownSrc, ColorBg)
	if len(gotUnknown) != len(wantUnknown) {
		t.Fatalf("unknown extension line count mismatch: got %d, want %d", len(gotUnknown), len(wantUnknown))
	}
	for i := range wantUnknown {
		if gotUnknown[i] != wantUnknown[i] {
			t.Fatalf("unknown extension line %d mismatch:\n got: %q\nwant: %q", i, gotUnknown[i], wantUnknown[i])
		}
	}

	// Build a valid Go file exceeding 512 KiB and ensure it cleanly falls back to plain lines.
	unit := "var x = 123\n"
	hugeSrc := "package main\n" + strings.Repeat(unit, (maxSyntaxHighlightBytes/len(unit))+16)
	if len(hugeSrc) <= maxSyntaxHighlightBytes {
		t.Fatalf("test fixture too small: %d", len(hugeSrc))
	}
	gotHuge := highlightCodeLines("main.go", hugeSrc, ColorBg)
	wantHuge := plainHighlightLines(hugeSrc, ColorBg)
	if len(gotHuge) != len(wantHuge) {
		t.Fatalf("huge file line count mismatch: got %d, want %d", len(gotHuge), len(wantHuge))
	}
	for i := range wantHuge {
		if gotHuge[i] != wantHuge[i] {
			t.Fatalf("huge file line %d should match plain fallback", i)
		}
	}
}

func TestHighlightOpaqueLightNoBlackHoles(t *testing.T) {
	snippets := []struct {
		name string
		file string
		code string
	}{
		{
			name: "go",
			file: "main.go",
			code: "package main\n\nimport \"fmt\"\n\n// Comment\nfunc main() {\n\tfmt.Println(\"hello\", 42)\n}",
		},
		{
			name: "go_syntax_error",
			file: "broken.go",
			code: "package main\nfunc broken( { ??? @@@ }",
		},
		{
			name: "elixir",
			file: "app.ex",
			code: "defmodule Greeter do\n  def hello(name), do: \"hi #{name}\"\nend",
		},
		{
			name: "typescript",
			file: "index.ts",
			code: "export const add = (a: number, b: number): number => a + b;",
		},
		{
			name: "json",
			file: "package.json",
			code: "{\n  \"name\": \"sparklegit\",\n  \"version\": \"1.0.0\",\n  \"private\": true\n}",
		},
		{
			name: "unknown",
			file: "foo.unknown",
			code: "plain line one\nplain line two",
		},
	}

	for _, themeName := range []string{"sparkle-light", "sparkle-mist", "sparkle-moss"} {
		t.Run(themeName, func(t *testing.T) {
			saveAndApplySyntaxTestTheme(t, themeName, false)

			for _, bgSpec := range []struct {
				name string
				bg   lipgloss.Color
			}{
				{"ColorBg", ColorBg},
				{"ColorSidebarBg", ColorSidebarBg},
				{"ColorPanelHeaderBg", ColorPanelHeaderBg},
			} {
				for _, sn := range snippets {
					lines := highlightCodeLines(sn.file, sn.code, bgSpec.bg)
					rendered := strings.Join(lines, "\n")
					assertNoMissingBg(t, fmt.Sprintf("%s/%s/%s", themeName, bgSpec.name, sn.name), rendered)
				}
			}
		})
	}
}

func TestHighlightTransparentModeAndThemeMapping(t *testing.T) {
	themeStyleExpectations := []struct {
		theme     string
		wantStyle string
	}{
		{"sparkle-light", "github"},
		{"sparkle-mist", "github"},
		{"sparkle-moss", "github"},
		{"catppuccin-mocha", "catppuccin-mocha"},
		{"busan-gwangalli", "onedark"},
		{"busan-haeundae", "github"},
		{"dracula", "dracula"},
		{"nord", "nord"},
		{"sparkle-dusk", "nord"},
		{"gruvbox-dark", "gruvbox"},
		{"sparkle-dark", "onedark"},
	}

	for _, tc := range themeStyleExpectations {
		t.Run(tc.theme, func(t *testing.T) {
			saveAndApplySyntaxTestTheme(t, tc.theme, true)
			gotStyle := chromaStyleForCurrentTheme()
			if gotStyle == nil || !strings.EqualFold(gotStyle.Name, tc.wantStyle) {
				gotName := "<nil>"
				if gotStyle != nil {
					gotName = gotStyle.Name
				}
				t.Fatalf("theme %q: got chroma style %q, want %q", tc.theme, gotName, tc.wantStyle)
			}

			lines := highlightCodeLines("main.go", "package main\nfunc main() { return }", ColorBg)
			joined := strings.Join(lines, "\n")
			if strings.Contains(joined, "\x1b[48;") {
				t.Fatalf("theme %q in TransparentMode must not emit 48; background SGR: %q", tc.theme, joined)
			}
		})
	}
}

type panickingLexer struct{}

func (panickingLexer) Config() *chroma.Config { return &chroma.Config{Name: "panic"} }
func (panickingLexer) Tokenise(_ *chroma.TokeniseOptions, _ string) (chroma.Iterator, error) {
	return func() chroma.Token {
		panic("boom in lexer iterator")
	}, nil
}
func (p panickingLexer) SetRegistry(_ *chroma.LexerRegistry) chroma.Lexer { return p }
func (p panickingLexer) SetAnalyser(_ func(text string) float32) chroma.Lexer {
	return p
}
func (panickingLexer) AnalyseText(_ string) float32 { return 0 }

func TestHighlightPanicProof(t *testing.T) {
	saveAndApplySyntaxTestTheme(t, "sparkle-dark", false)

	src := "line 1\nline 2"
	got := highlightWithLexer(panickingLexer{}, src, ColorBg)
	want := plainHighlightLines(src, ColorBg)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("expected panic recovery to return plain fallback lines")
	}
}
