package ui

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func parseHexRGB(t *testing.T, hex string) [3]int {
	t.Helper()
	if !hexColorPattern.MatchString(hex) {
		t.Fatalf("invalid hex color %q", hex)
	}
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		t.Fatalf("parse hex %q: %v", hex, err)
	}
	return [3]int{r, g, b}
}

func perceivedRGBDist(a, b [3]int) float64 {
	dr := float64(a[0] - b[0])
	dg := float64(a[1] - b[1])
	db := float64(a[2] - b[2])
	return math.Sqrt(dr*dr*0.299 + dg*dg*0.587 + db*db*0.114)
}

func TestBuiltinThemesValidAndUnique(t *testing.T) {
	themes := BuiltinThemes()
	if len(themes) != 101 {
		t.Fatalf("expected 101 built-in themes, got %d", len(themes))
	}

	expectedOriginalOrder := []string{
		"sparkle-dark",
		"sparkle-light",
		"sparkle-mist",
		"sparkle-dusk",
		"sparkle-moss",
		"catppuccin-mocha",
		"dracula",
		"nord",
		"gruvbox-dark",
	}
	for i, want := range expectedOriginalOrder {
		if themes[i].Name != want {
			t.Fatalf("original theme %d = %q, want %q", i, themes[i].Name, want)
		}
	}

	forbiddenSubstrings := []string{"tokyo", "kanagawa", "ayu"}

	type koreanRegionPair struct {
		darkSlug    string
		lightSlug   string
		displayBase string
	}
	koreanPairs := []koreanRegionPair{
		{"busan-dongnae", "busan-dongnae-light", "Busan Dongnae"},
		{"busan-sajik", "busan-sajik-light", "Busan Sajik"},
		{"busan-gwangalli", "busan-gwangalli-light", "Busan Gwangalli"},
		{"busan-haeundae-dark", "busan-haeundae", "Busan Haeundae"},
		{"busan-gamcheon-dark", "busan-gamcheon", "Busan Gamcheon"},
		{"busan-yeongdo", "busan-yeongdo-light", "Busan Yeongdo"},
		{"busan-seomyeon", "busan-seomyeon-light", "Busan Seomyeon"},
		{"busan-songjeong-dark", "busan-songjeong", "Busan Songjeong"},
		{"busan-taejongdae", "busan-taejongdae-light", "Busan Taejongdae"},
		{"busan-dadaepo", "busan-dadaepo-light", "Busan Dadaepo"},
		{"busan-gijang-dark", "busan-gijang", "Busan Gijang"},
		{"busan-nampo", "busan-nampo-light", "Busan Nampo"},
		{"busan-gaegeum", "busan-gaegeum-light", "Busan Gaegeum"},
		{"busan-hwamyeong", "busan-hwamyeong-light", "Busan Hwamyeong"},
		{"yangsan", "yangsan-light", "Yangsan"},
		{"ulsan", "ulsan-light", "Ulsan"},
		{"gimhae", "gimhae-light", "Gimhae"},
		{"changwon", "changwon-light", "Changwon"},
		{"masan", "masan-light", "Masan"},
		{"seoul-gwanak", "seoul-gwanak-light", "Seoul Gwanak"},
		{"seoul-bongcheon", "seoul-bongcheon-light", "Seoul Bongcheon"},
		{"seoul-nakseongdae-dark", "seoul-nakseongdae", "Seoul Nakseongdae"},
		{"seoul-namsan", "seoul-namsan-light", "Seoul Namsan"},
		{"seoul-bukchon-dark", "seoul-bukchon", "Seoul Bukchon"},
		{"seoul-seongsu", "seoul-seongsu-light", "Seoul Seongsu"},
		{"seoul-hangang", "seoul-hangang-light", "Seoul Hangang"},
		{"seoul-gyeongbokgung", "seoul-gyeongbokgung-light", "Seoul Gyeongbokgung"},
		{"seoul-yeouido-dark", "seoul-yeouido", "Seoul Yeouido"},
		{"seoul-euljiro", "seoul-euljiro-light", "Seoul Euljiro"},
		{"seoul-itaewon", "seoul-itaewon-light", "Seoul Itaewon"},
		{"seoul-hongdae", "seoul-hongdae-light", "Seoul Hongdae"},
		{"seoul-cheonggyecheon", "seoul-cheonggyecheon-light", "Seoul Cheonggyecheon"},
		{"seoul-jamsil-dark", "seoul-jamsil", "Seoul Jamsil"},
		{"jeju-seongsan-dark", "jeju-seongsan", "Jeju Seongsan"},
		{"jeju-hyeopjae-dark", "jeju-hyeopjae", "Jeju Hyeopjae"},
		{"gyeongju-wolji", "gyeongju-wolji-light", "Gyeongju Wolji"},
		{"gangneung-gyeongpo-dark", "gangneung-gyeongpo", "Gangneung Gyeongpo"},
	}

	expectedNewThemes := map[string]bool{
		"catppuccin-macchiato": false,
		"catppuccin-frappe":    false,
		"catppuccin-latte":     false,
		"one-dark-pro":         false,
		"one-light":            false,
		"github-dark":          false,
		"github-light":         false,
		"solarized-dark":       false,
		"solarized-light":      false,
		"rose-pine":            false,
		"rose-pine-moon":       false,
		"rose-pine-dawn":       false,
		"everforest-dark":      false,
		"everforest-light":     false,
		"gruvbox-light":        false,
		"monokai-pro":          false,
		"night-owl":            false,
		"cobalt2":              false,
	}

	expectedLight := map[string]bool{
		"sparkle-light":    true,
		"sparkle-mist":     true,
		"sparkle-moss":     true,
		"catppuccin-latte": true,
		"one-light":        true,
		"github-light":     true,
		"solarized-light":  true,
		"rose-pine-dawn":   true,
		"everforest-light": true,
		"gruvbox-light":    true,
	}

	for _, kp := range koreanPairs {
		expectedNewThemes[kp.darkSlug] = false
		expectedNewThemes[kp.lightSlug] = false
		expectedLight[kp.lightSlug] = true
	}

	indexByName := make(map[string]int, len(themes))
	for i, th := range themes {
		indexByName[th.Name] = i
	}
	for _, kp := range koreanPairs {
		darkIdx, okDark := indexByName[kp.darkSlug]
		lightIdx, okLight := indexByName[kp.lightSlug]
		if !okDark {
			t.Errorf("missing dark variant %q for %s", kp.darkSlug, kp.displayBase)
			continue
		}
		if !okLight {
			t.Errorf("missing light variant %q for %s", kp.lightSlug, kp.displayBase)
			continue
		}
		if lightIdx != darkIdx+1 {
			t.Errorf("pair %s not adjacent: %s at %d, %s at %d", kp.displayBase, kp.darkSlug, darkIdx, kp.lightSlug, lightIdx)
		}
		if want := kp.displayBase + " Dark"; themes[darkIdx].DisplayName != want {
			t.Errorf("theme %q DisplayName = %q, want %q", kp.darkSlug, themes[darkIdx].DisplayName, want)
		}
		if want := kp.displayBase + " Light"; themes[lightIdx].DisplayName != want {
			t.Errorf("theme %q DisplayName = %q, want %q", kp.lightSlug, themes[lightIdx].DisplayName, want)
		}
	}

	seenNames := make(map[string]bool, len(themes))
	seenDisplay := make(map[string]bool, len(themes))

	for idx, th := range themes {
		name := strings.TrimSpace(th.Name)
		display := strings.TrimSpace(th.DisplayName)
		if name == "" || name != th.Name {
			t.Fatalf("theme[%d] has empty or padded Name %q", idx, th.Name)
		}
		if display == "" || display != th.DisplayName {
			t.Fatalf("theme %q has empty or padded DisplayName %q", th.Name, th.DisplayName)
		}
		lowerName := strings.ToLower(name)
		lowerDisplay := strings.ToLower(display)
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(lowerName, bad) || strings.Contains(lowerDisplay, bad) {
				t.Errorf("theme %q (%q) contains forbidden substring %q", th.Name, th.DisplayName, bad)
			}
		}
		if seenNames[lowerName] {
			t.Fatalf("duplicate theme Name %q", name)
		}
		if seenDisplay[lowerDisplay] {
			t.Fatalf("duplicate theme DisplayName %q", display)
		}
		seenNames[lowerName] = true
		seenDisplay[lowerDisplay] = true

		if _, ok := expectedNewThemes[name]; ok {
			expectedNewThemes[name] = true
		}

		// Validate every hex color field on Theme via reflection so no field is missed.
		rv := reflect.ValueOf(th)
		rt := rv.Type()
		for f := 0; f < rv.NumField(); f++ {
			field := rt.Field(f)
			if field.Name == "Name" || field.Name == "DisplayName" {
				continue
			}
			fv := rv.Field(f)
			if fv.Kind() == reflect.String {
				val := fv.String()
				if !hexColorPattern.MatchString(val) {
					t.Errorf("theme %q field %s = %q does not match #RRGGBB", th.Name, field.Name, val)
				}
			} else if fv.Kind() == reflect.Array {
				for j := 0; j < fv.Len(); j++ {
					val := fv.Index(j).String()
					if !hexColorPattern.MatchString(val) {
						t.Errorf("theme %q field %s[%d] = %q does not match #RRGGBB", th.Name, field.Name, j, val)
					}
				}
			}
		}

		wantLight := expectedLight[th.Name]
		if gotLight := isLightHex(th.Bg); gotLight != wantLight {
			t.Errorf("theme %q Bg=%s light=%v, want %v", th.Name, th.Bg, gotLight, wantLight)
		}
		if gotDiffAddLight := isLightHex(th.DiffAddBg); gotDiffAddLight != wantLight {
			t.Errorf("theme %q DiffAddBg=%s light=%v, want %v", th.Name, th.DiffAddBg, gotDiffAddLight, wantLight)
		}
		if gotDiffDelLight := isLightHex(th.DiffDelBg); gotDiffDelLight != wantLight {
			t.Errorf("theme %q DiffDelBg=%s light=%v, want %v", th.Name, th.DiffDelBg, gotDiffDelLight, wantLight)
		}
		if gotDiffHunkLight := isLightHex(th.DiffHunkBg); gotDiffHunkLight != wantLight {
			t.Errorf("theme %q DiffHunkBg=%s light=%v, want %v", th.Name, th.DiffHunkBg, gotDiffHunkLight, wantLight)
		}

		// Check readable contrast across all key foreground/background pairings.
		contrastPairs := []struct {
			label string
			fg    string
			bg    string
			min   float64
		}{
			{"Text/Bg", th.Text, th.Bg, 55},
			{"BrightText/Bg", th.BrightText, th.Bg, 55},
			{"MutedText/Bg", th.MutedText, th.Bg, 55},
			{"DimText/Bg", th.DimText, th.Bg, 55},
			{"Text/SidebarBg", th.Text, th.SidebarBg, 55},
			{"BrightText/SidebarBg", th.BrightText, th.SidebarBg, 55},
			{"MutedText/SidebarBg", th.MutedText, th.SidebarBg, 55},
			{"DimText/SidebarBg", th.DimText, th.SidebarBg, 55},
			{"ButtonFg/ButtonBg", th.ButtonFg, th.ButtonBg, 55},
			{"SelectionFg/SelectionBg", th.SelectionFg, th.SelectionBg, 55},
			{"BrightText/SelectionDim", th.BrightText, th.SelectionDim, 55},
			{"MutedText/TabInactiveBg", th.MutedText, th.TabInactiveBg, 55},
			{"Accent/ButtonBg", th.Accent, th.ButtonBg, 55},
			{"DiffAdd/DiffAddBg", th.DiffAdd, th.DiffAddBg, 55},
			{"DiffDel/DiffDelBg", th.DiffDel, th.DiffDelBg, 55},
			{"DiffHunk/DiffHunkBg", th.DiffHunk, th.DiffHunkBg, 55},
			{"BranchBadgeFg/BranchBadgeBg", th.BranchBadgeFg, th.BranchBadgeBg, 55},
			{"RemoteBadgeFg/RemoteBadgeBg", th.RemoteBadgeFg, th.RemoteBadgeBg, 55},
			{"TagBadgeFg/TagBadgeBg", th.TagBadgeFg, th.TagBadgeBg, 55},
			{"Success/HeaderBg", th.Success, th.HeaderBg, 55},
			{"Danger/HeaderBg", th.Danger, th.HeaderBg, 55},
			{"Warning/Bg", th.Warning, th.Bg, 55},
		}
		for _, p := range contrastPairs {
			dist := perceivedRGBDist(parseHexRGB(t, p.fg), parseHexRGB(t, p.bg))
			if dist < p.min {
				t.Errorf("theme %q pair %s (%s on %s) has low contrast dist=%.1f < %.1f",
					th.Name, p.label, p.fg, p.bg, dist, p.min)
			}
		}

		// Ensure diff backgrounds are distinct from Bg and from each other.
		if th.DiffAddBg == th.Bg || th.DiffDelBg == th.Bg || th.DiffHunkBg == th.Bg {
			t.Errorf("theme %q diff background matches Bg=%s", th.Name, th.Bg)
		}
		if th.DiffAddBg == th.DiffDelBg || th.DiffAddBg == th.DiffHunkBg || th.DiffDelBg == th.DiffHunkBg {
			t.Errorf("theme %q diff backgrounds are not distinct: add=%s del=%s hunk=%s",
				th.Name, th.DiffAddBg, th.DiffDelBg, th.DiffHunkBg)
		}
	}

	for name, found := range expectedNewThemes {
		if !found {
			t.Errorf("missing expected new theme %q", name)
		}
	}
}

func TestThemePresetsBuildStyles(t *testing.T) {
	for _, th := range BuiltinThemes() {
		for _, transparent := range []bool{false, true} {
			s := BuildStylesWithMode(th, transparent)
			if s.Toolbar.Render("ok") == "" || s.DiffAdd.Render("+") == "" {
				t.Fatalf("theme %q (transparent=%v) rendered empty style", th.Name, transparent)
			}
		}
	}
}

func TestPickRandomThemeForTime(t *testing.T) {
	themes := BuiltinThemes()
	loc := time.UTC

	if _, ok := PickRandomThemeForTime(nil, time.Date(2026, 6, 1, 12, 0, 0, 0, loc), nil); ok {
		t.Fatal("PickRandomThemeForTime(nil) returned ok=true, want false")
	}

	t.Run("daytime picks light themes across full light pool", func(t *testing.T) {
		rng := rand.New(rand.NewSource(42))
		dayHours := []int{7, 12, 18}
		seen := make(map[string]bool)
		for _, h := range dayHours {
			now := time.Date(2026, 6, 1, h, 0, 0, 0, loc)
			for i := 0; i < 60; i++ {
				th, ok := PickRandomThemeForTime(themes, now, rng)
				if !ok {
					t.Fatalf("hour %d draw %d: ok=false, want true", h, i)
				}
				if !isLightHex(th.Bg) {
					t.Fatalf("hour %d draw %d: picked dark theme %q (Bg=%s), want light", h, i, th.Name, th.Bg)
				}
				seen[th.Name] = true
			}
		}
		if len(seen) < 10 {
			t.Fatalf("expected varied light themes across draws, got %d unique: %v", len(seen), seen)
		}
	})

	t.Run("nighttime picks dark themes across full dark pool", func(t *testing.T) {
		rng := rand.New(rand.NewSource(99))
		nightHours := []int{22, 3, 0, 6, 19}
		seen := make(map[string]bool)
		for _, h := range nightHours {
			now := time.Date(2026, 6, 1, h, 0, 0, 0, loc)
			for i := 0; i < 60; i++ {
				th, ok := PickRandomThemeForTime(themes, now, rng)
				if !ok {
					t.Fatalf("hour %d draw %d: ok=false, want true", h, i)
				}
				if isLightHex(th.Bg) {
					t.Fatalf("hour %d draw %d: picked light theme %q (Bg=%s), want dark", h, i, th.Name, th.Bg)
				}
				seen[th.Name] = true
			}
		}
		if len(seen) < 10 {
			t.Fatalf("expected varied dark themes across draws, got %d unique: %v", len(seen), seen)
		}
	})

	t.Run("falls back to all themes when matching pool is empty", func(t *testing.T) {
		darkOnly := []Theme{{Name: "only-dark", Bg: "#1e1e1e"}}
		th, ok := PickRandomThemeForTime(darkOnly, time.Date(2026, 6, 1, 12, 0, 0, 0, loc), nil)
		if !ok || th.Name != "only-dark" {
			t.Fatalf("daytime fallback got (%q, %v), want (\"only-dark\", true)", th.Name, ok)
		}

		lightOnly := []Theme{{Name: "only-light", Bg: "#ffffff"}}
		th, ok = PickRandomThemeForTime(lightOnly, time.Date(2026, 6, 1, 22, 0, 0, 0, loc), nil)
		if !ok || th.Name != "only-light" {
			t.Fatalf("nighttime fallback got (%q, %v), want (\"only-light\", true)", th.Name, ok)
		}
	})
}
