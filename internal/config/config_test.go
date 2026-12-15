package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"
)

func TestConfigDir(t *testing.T) {
	t.Run("uses XDG_CONFIG_HOME when set", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", tmp)

		dir, err := ConfigDir()
		if err != nil {
			t.Fatalf("ConfigDir() unexpected error: %v", err)
		}
		want := filepath.Join(tmp, "sparklegit")
		if dir != want {
			t.Fatalf("ConfigDir() = %q, want %q", dir, want)
		}
	})

	t.Run("ignores relative XDG_CONFIG_HOME and falls back to ~/.config/sparklegit", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "relative/config")

		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatalf("UserHomeDir() error: %v", err)
		}

		dir, err := ConfigDir()
		if err != nil {
			t.Fatalf("ConfigDir() unexpected error: %v", err)
		}
		want := filepath.Join(home, ".config", "sparklegit")
		if dir != want {
			t.Fatalf("ConfigDir() = %q, want %q", dir, want)
		}
	})

	t.Run("falls back to ~/.config/sparklegit", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")

		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatalf("UserHomeDir() error: %v", err)
		}

		dir, err := ConfigDir()
		if err != nil {
			t.Fatalf("ConfigDir() unexpected error: %v", err)
		}
		want := filepath.Join(home, ".config", "sparklegit")
		if dir != want {
			t.Fatalf("ConfigDir() = %q, want %q", dir, want)
		}
	})
}

func TestLoadDefaultsWhenMissing(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg == nil {
		t.Fatal("Load() returned nil config")
	}
	if cfg.WorkspaceDir == "" {
		t.Fatal("expected WorkspaceDir to be populated")
	}
	if cfg.DefaultCloneDir != cfg.WorkspaceDir {
		t.Fatalf("DefaultCloneDir = %q, want WorkspaceDir %q", cfg.DefaultCloneDir, cfg.WorkspaceDir)
	}
	if cfg.Theme != "sparkle-dark" {
		t.Fatalf("Theme = %q, want %q", cfg.Theme, "sparkle-dark")
	}
	if cfg.Language != "auto" {
		t.Fatalf("Language = %q, want %q", cfg.Language, "auto")
	}
	if cfg.AIAgent != "auto" {
		t.Fatalf("AIAgent = %q, want %q", cfg.AIAgent, "auto")
	}
	if cfg.AIModel != "" {
		t.Fatalf("AIModel = %q, want empty", cfg.AIModel)
	}
	if !cfg.TransparentBg {
		t.Fatal("expected TransparentBg to default to true")
	}
	if !cfg.CompactTags {
		t.Fatal("expected CompactTags to default to true")
	}
	if !cfg.WordWrap {
		t.Fatal("expected WordWrap to default to true")
	}
	if cfg.RestoreLastSession {
		t.Fatal("expected RestoreLastSession to default to false")
	}
	if len(cfg.OpenRepos) != 0 || len(cfg.RecentRepos) != 0 || cfg.ActiveRepo != 0 {
		t.Fatalf("unexpected non-empty defaults: %+v", cfg)
	}
}

func TestThemesDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	dir, err := ThemesDir()
	if err != nil {
		t.Fatalf("ThemesDir() unexpected error: %v", err)
	}
	want := filepath.Join(tmp, "sparklegit", "themes")
	if dir != want {
		t.Fatalf("ThemesDir() = %q, want %q", dir, want)
	}
}

func TestSaveAndLoadRoundTripAndPermissions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	orig := &Config{
		RecentRepos: []string{"/tmp/repo-b", "/tmp/repo-a"},
		OpenRepos:   []string{"/tmp/repo-a", "/tmp/repo-b"},
		PinnedRepos: []string{"/tmp/repo-b"},
		ActiveRepo:  1,
		GitHub: GitHubAuth{
			AccessToken: "gho_secret_token",
			Username:    "octocat",
			Name:        "The Octocat",
			Email:       "octocat@github.com",
			AvatarURL:   "https://avatars.githubusercontent.com/u/1",
			ClientID:    "Iv1.1234567890abcdef",
		},
		WorkspaceDir:       "/tmp/workspace",
		DefaultCloneDir:    "/tmp/projects",
		Theme:              "catppuccin-mocha",
		Language:           "ko",
		TransparentBg:      false,
		RestoreLastSession: true,
		LastActiveView:     "issues",
		LastSidebarMode:    "git",
		AIAgent:            "claude",
		AIModel:            "sonnet",
	}

	if err := Save(orig); err != nil {
		t.Fatalf("Save() unexpected error: %v", err)
	}

	dir, err := ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir() error: %v", err)
	}

	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("Stat(%s) error: %v", dir, err)
		}
		if got := dirInfo.Mode().Perm(); got != 0o700 {
			t.Fatalf("config dir mode = %04o, want 0700", got)
		}

		// Pre-create or widen permissions on existing dir and verify Save tightens to 0700.
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatalf("Chmod(0755) error: %v", err)
		}
		if err := Save(orig); err != nil {
			t.Fatalf("Save() on existing 0755 dir unexpected error: %v", err)
		}
		dirInfo, err = os.Stat(dir)
		if err != nil {
			t.Fatalf("Stat(%s) after second Save error: %v", dir, err)
		}
		if got := dirInfo.Mode().Perm(); got != 0o700 {
			t.Fatalf("config dir mode after second Save = %04o, want 0700", got)
		}

		fileInfo, err := os.Stat(filepath.Join(dir, configFileName))
		if err != nil {
			t.Fatalf("Stat(config.json) error: %v", err)
		}
		if got := fileInfo.Mode().Perm(); got != 0o600 {
			t.Fatalf("config file mode = %04o, want 0600", got)
		}
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if loaded.GitHub != orig.GitHub {
		t.Fatalf("GitHub mismatch:\ngot:  %+v\nwant: %+v", loaded.GitHub, orig.GitHub)
	}
	if loaded.ActiveRepo != orig.ActiveRepo {
		t.Fatalf("ActiveRepo = %d, want %d", loaded.ActiveRepo, orig.ActiveRepo)
	}
	if loaded.WorkspaceDir != orig.WorkspaceDir {
		t.Fatalf("WorkspaceDir = %q, want %q", loaded.WorkspaceDir, orig.WorkspaceDir)
	}
	if loaded.DefaultCloneDir != orig.DefaultCloneDir {
		t.Fatalf("DefaultCloneDir = %q, want %q", loaded.DefaultCloneDir, orig.DefaultCloneDir)
	}
	if loaded.Theme != orig.Theme {
		t.Fatalf("Theme = %q, want %q", loaded.Theme, orig.Theme)
	}
	if loaded.Language != orig.Language {
		t.Fatalf("Language = %q, want %q", loaded.Language, orig.Language)
	}
	if loaded.TransparentBg != orig.TransparentBg {
		t.Fatalf("TransparentBg = %v, want %v", loaded.TransparentBg, orig.TransparentBg)
	}
	if loaded.RestoreLastSession != orig.RestoreLastSession {
		t.Fatalf("RestoreLastSession = %v, want %v", loaded.RestoreLastSession, orig.RestoreLastSession)
	}
	if loaded.LastActiveView != orig.LastActiveView {
		t.Fatalf("LastActiveView = %q, want %q", loaded.LastActiveView, orig.LastActiveView)
	}
	if loaded.LastSidebarMode != orig.LastSidebarMode {
		t.Fatalf("LastSidebarMode = %q, want %q", loaded.LastSidebarMode, orig.LastSidebarMode)
	}
	if loaded.AIAgent != orig.AIAgent {
		t.Fatalf("AIAgent = %q, want %q", loaded.AIAgent, orig.AIAgent)
	}
	if loaded.AIModel != orig.AIModel {
		t.Fatalf("AIModel = %q, want %q", loaded.AIModel, orig.AIModel)
	}
	if len(loaded.OpenRepos) != 2 || loaded.OpenRepos[0] != "/tmp/repo-a" || loaded.OpenRepos[1] != "/tmp/repo-b" {
		t.Fatalf("OpenRepos = %v, want %v", loaded.OpenRepos, orig.OpenRepos)
	}
	if len(loaded.RecentRepos) != 2 || loaded.RecentRepos[0] != "/tmp/repo-b" || loaded.RecentRepos[1] != "/tmp/repo-a" {
		t.Fatalf("RecentRepos = %v, want %v", loaded.RecentRepos, orig.RecentRepos)
	}
	if len(loaded.PinnedRepos) != 1 || loaded.PinnedRepos[0] != "/tmp/repo-b" {
		t.Fatalf("PinnedRepos = %v, want %v", loaded.PinnedRepos, orig.PinnedRepos)
	}
}

func TestPinnedRepoHelpers(t *testing.T) {
	cfg := &Config{}
	if cfg.IsPinnedRepo("/tmp/repo-a") {
		t.Fatal("expected unpinned initially")
	}
	if !cfg.TogglePinnedRepo("/tmp/foo/../repo-a/") {
		t.Fatal("expected TogglePinnedRepo to return true on pin")
	}
	if !cfg.IsPinnedRepo("/tmp/repo-a") {
		t.Fatal("expected IsPinnedRepo true after pin")
	}
	if cfg.TogglePinnedRepo("/tmp/repo-a") {
		t.Fatal("expected TogglePinnedRepo to return false on unpin")
	}
	if cfg.IsPinnedRepo("/tmp/repo-a") {
		t.Fatal("expected IsPinnedRepo false after unpin")
	}
}

func TestAddRepo(t *testing.T) {
	cfg := &Config{}

	cfg.AddRepo("/tmp/foo/../repo1/")
	cfg.AddRepo("/tmp/repo2")
	cfg.AddRepo("/tmp/repo1")

	if len(cfg.OpenRepos) != 2 {
		t.Fatalf("OpenRepos len = %d, want 2 (%v)", len(cfg.OpenRepos), cfg.OpenRepos)
	}
	if cfg.OpenRepos[0] != "/tmp/repo1" || cfg.OpenRepos[1] != "/tmp/repo2" {
		t.Fatalf("OpenRepos = %v, want [/tmp/repo1 /tmp/repo2]", cfg.OpenRepos)
	}

	// RecentRepos should have repo1 moved to front and deduplicated.
	if len(cfg.RecentRepos) != 2 {
		t.Fatalf("RecentRepos len = %d, want 2 (%v)", len(cfg.RecentRepos), cfg.RecentRepos)
	}
	if cfg.RecentRepos[0] != "/tmp/repo1" || cfg.RecentRepos[1] != "/tmp/repo2" {
		t.Fatalf("RecentRepos = %v, want [/tmp/repo1 /tmp/repo2]", cfg.RecentRepos)
	}

	// Cap RecentRepos at 20.
	for i := 0; i < 25; i++ {
		cfg.AddRepo(fmt.Sprintf("/tmp/many/repo-%02d", i))
	}
	if len(cfg.RecentRepos) != maxRecentRepos {
		t.Fatalf("RecentRepos len = %d, want %d", len(cfg.RecentRepos), maxRecentRepos)
	}
	if cfg.RecentRepos[0] != "/tmp/many/repo-24" {
		t.Fatalf("RecentRepos[0] = %q, want /tmp/many/repo-24", cfg.RecentRepos[0])
	}
}

func TestRemoveOpenRepo(t *testing.T) {
	cfg := &Config{
		OpenRepos:  []string{"/tmp/a", "/tmp/b", "/tmp/c"},
		ActiveRepo: 2,
	}

	cfg.RemoveOpenRepo("/tmp/c/")
	if len(cfg.OpenRepos) != 2 {
		t.Fatalf("OpenRepos = %v, want len 2", cfg.OpenRepos)
	}
	if cfg.ActiveRepo != 1 {
		t.Fatalf("ActiveRepo = %d, want 1", cfg.ActiveRepo)
	}

	cfg.RemoveOpenRepo("/tmp/a")
	cfg.RemoveOpenRepo("/tmp/b")
	if len(cfg.OpenRepos) != 0 {
		t.Fatalf("OpenRepos = %v, want empty", cfg.OpenRepos)
	}
	if cfg.ActiveRepo != 0 {
		t.Fatalf("ActiveRepo = %d, want 0", cfg.ActiveRepo)
	}
}

func TestDefaultClientID(t *testing.T) {
	t.Setenv("SPARKLEGIT_GITHUB_CLIENT_ID", "")
	if got := DefaultClientID(); got != "" {
		t.Fatalf("DefaultClientID() = %q, want empty", got)
	}

	t.Setenv("SPARKLEGIT_GITHUB_CLIENT_ID", "  Ov23liTestClientID  ")
	if got := DefaultClientID(); got != "Ov23liTestClientID" {
		t.Fatalf("DefaultClientID() = %q, want %q", got, "Ov23liTestClientID")
	}
}

func TestDetectDefaultLanguage(t *testing.T) {
	origMacOS := readMacOSLanguage
	t.Cleanup(func() { readMacOSLanguage = origMacOS })

	tests := []struct {
		name       string
		lcAll      string
		lcMessages string
		lang       string
		language   string
		macOS      string
		want       string
	}{
		{"default english when unset", "", "", "", "", "", "en"},
		{"english locale", "", "", "en_US.UTF-8", "", "", "en"},
		{"korean via LANG", "", "", "ko_KR.UTF-8", "", "", "ko"},
		{"japanese via LANG", "", "", "ja_JP.UTF-8", "", "", "ja"},
		{"chinese simplified via LANG", "", "", "zh_CN.UTF-8", "", "", "zh-CN"},
		{"chinese traditional via LANG", "", "", "zh_TW.UTF-8", "", "", "zh-TW"},
		{"chinese traditional hk via LANG", "", "", "zh_HK.UTF-8", "", "", "zh-TW"},
		{"hindi via LANG", "", "", "hi_IN.UTF-8", "", "", "hi"},
		{"arabic via LANG", "", "", "ar_SA.UTF-8", "", "", "ar"},
		{"swahili via LANG", "", "", "sw_KE.UTF-8", "", "", "sw"},
		{"amharic via LANG", "", "", "am_ET.UTF-8", "", "", "am"},
		{"burmese via LANG", "", "", "my_MM.UTF-8", "", "", "my"},
		{"khmer via LANG", "", "", "km_KH.UTF-8", "", "", "km"},
		{"tagalog via LANG maps to fil", "", "", "tl_PH.UTF-8", "", "", "fil"},
		{"spanish via LANGUAGE", "", "", "", "es_ES:en_US", "", "es"},
		{"french via LC_MESSAGES", "", "fr_FR.UTF-8", "en_US.UTF-8", "", "", "fr"},
		{"german via LC_ALL", "de_DE.UTF-8", "", "en_US.UTF-8", "", "", "de"},
		{"ignores POSIX and checks LANGUAGE", "C", "POSIX", "C.UTF-8", "ja:en", "", "ja"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			readMacOSLanguage = func() string { return tc.macOS }
			t.Setenv("LC_ALL", tc.lcAll)
			t.Setenv("LC_MESSAGES", tc.lcMessages)
			t.Setenv("LANG", tc.lang)
			t.Setenv("LANGUAGE", tc.language)

			if got := DetectDefaultLanguage(); got != tc.want {
				t.Fatalf("DetectDefaultLanguage() = %q, want %q", got, tc.want)
			}
		})
	}

	if runtime.GOOS == "darwin" {
		t.Run("macos AppleLanguages fallback when env unset or POSIX", func(t *testing.T) {
			readMacOSLanguage = func() string { return "zh-Hans-CN" }
			t.Setenv("LC_ALL", "C")
			t.Setenv("LC_MESSAGES", "")
			t.Setenv("LANG", "")
			t.Setenv("LANGUAGE", "")

			if got := DetectDefaultLanguage(); got != "zh-CN" {
				t.Fatalf("DetectDefaultLanguage() = %q, want zh-CN", got)
			}
		})
	}
}

func TestParseAppleLanguages(t *testing.T) {
	raw := "(\n    \"ko-KR\",\n    \"en-US\"\n)\n"
	if got := parseAppleLanguages(raw); got != "ko-KR" {
		t.Fatalf("parseAppleLanguages() = %q, want ko-KR", got)
	}

	unquoted := "(\n    ja,\n    en\n)\n"
	if got := parseAppleLanguages(unquoted); got != "ja" {
		t.Fatalf("parseAppleLanguages() = %q, want ja", got)
	}
}

func TestResolveLanguage(t *testing.T) {
	origMacOS := readMacOSLanguage
	t.Cleanup(func() { readMacOSLanguage = origMacOS })
	readMacOSLanguage = func() string { return "" }

	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "ja_JP.UTF-8")
	t.Setenv("LANGUAGE", "")

	cases := []struct {
		setting string
		want    string
	}{
		{"", "ja"},
		{"auto", "ja"},
		{"AUTO", "ja"},
		{"en", "en"},
		{"ko", "ko"},
		{"ja", "ja"},
		{"zh-CN", "zh-CN"},
		{"zh-Hans", "zh-CN"},
		{"zh-Hans-CN", "zh-CN"},
		{"zh-SG", "zh-CN"},
		{"zh_TW", "zh-TW"},
		{"zh-TW", "zh-TW"},
		{"zh-Hant", "zh-TW"},
		{"zh-Hant-TW", "zh-TW"},
		{"zh-HK", "zh-TW"},
		{"zh_HK", "zh-TW"},
		{"zh-MO", "zh-TW"},
		{"zh_MO", "zh-TW"},
		{"hi", "hi"},
		{"hi-IN", "hi"},
		{"ar", "ar"},
		{"ar_EG", "ar"},
		{"sw", "sw"},
		{"sw-TZ", "sw"},
		{"es", "es"},
		{"pt", "pt"},
		{"pt-BR", "pt"},
		{"pt_PT", "pt"},
		{"fr-CA", "fr"},
		{"de_AT", "de"},
		{"ru", "ru"},
		{"ru_RU", "ru"},
		{"id", "id"},
		{"id_ID", "id"},
		{"vi", "vi"},
		{"vi_VN", "vi"},
		{"th", "th"},
		{"th_TH", "th"},
		{"tr", "tr"},
		{"tr_TR", "tr"},
		{"it", "it"},
		{"it_IT", "it"},
		{"pl", "pl"},
		{"pl_PL", "pl"},
		{"nl", "nl"},
		{"nl_NL", "nl"},
		{"uk", "uk"},
		{"uk_UA", "uk"},
		{"bn", "bn"},
		{"bn_BD", "bn"},
		{"ur", "ur"},
		{"ur_PK", "ur"},
		{"fa", "fa"},
		{"fa_IR", "fa"},
		{"fil", "fil"},
		{"fil-PH", "fil"},
		{"tl", "fil"},
		{"tl-PH", "fil"},
		{"ms", "ms"},
		{"ms_MY", "ms"},
		{"ro", "ro"},
		{"ro_RO", "ro"},
		{"el", "el"},
		{"el_GR", "el"},
		{"cs", "cs"},
		{"cs_CZ", "cs"},
		{"sv", "sv"},
		{"sv_SE", "sv"},
		{"am", "am"},
		{"am_ET", "am"},
		{"ha", "ha"},
		{"ha_NG", "ha"},
		{"yo", "yo"},
		{"yo_NG", "yo"},
		{"ig", "ig"},
		{"ig_NG", "ig"},
		{"zu", "zu"},
		{"zu_ZA", "zu"},
		{"so", "so"},
		{"so_SO", "so"},
		{"my", "my"},
		{"my_MM", "my"},
		{"km", "km"},
		{"km_KH", "km"},
		{"lo", "lo"},
		{"lo_LA", "lo"},
		{"xx-YY", "en"},
	}

	for _, tc := range cases {
		if got := ResolveLanguage(tc.setting); got != tc.want {
			t.Fatalf("ResolveLanguage(%q) = %q, want %q", tc.setting, got, tc.want)
		}
	}
}

func TestLoadAIAgentDefaultsToAutoWhenEmpty(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	dir := filepath.Join(tmp, "sparklegit")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, configFileName), []byte(`{"theme":"sparkle-dark"}`+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.AIAgent != "auto" {
		t.Fatalf("AIAgent = %q, want %q", cfg.AIAgent, "auto")
	}
	if cfg.AIModel != "" {
		t.Fatalf("AIModel = %q, want empty", cfg.AIModel)
	}
	if !cfg.CompactTags {
		t.Fatalf("expected CompactTags to default to true on older config without compact_tags field")
	}
	if !cfg.WordWrap {
		t.Fatalf("expected WordWrap to default to true on older config without word_wrap field")
	}

	cfg.CompactTags = false
	cfg.WordWrap = false
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save error: %v", err)
	}
	if reloaded.CompactTags {
		t.Fatalf("expected CompactTags=false to persist after Save")
	}
	if reloaded.WordWrap {
		t.Fatalf("expected WordWrap=false to persist after Save")
	}
}

func TestTelemetryEnabledDefaultsAndOptOut(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")

	var nilCfg *Config
	if !nilCfg.IsTelemetryEnabled() {
		t.Fatalf("nil Config.IsTelemetryEnabled() = false, want true")
	}

	cfg := &Config{}
	if !cfg.IsTelemetryEnabled() {
		t.Fatalf("Config{}.IsTelemetryEnabled() = false, want true when TelemetryEnabled is nil")
	}

	cfg.SetTelemetryEnabled(false)
	if cfg.IsTelemetryEnabled() {
		t.Fatalf("IsTelemetryEnabled() = true after SetTelemetryEnabled(false), want false")
	}

	cfg.SetTelemetryEnabled(true)
	if !cfg.IsTelemetryEnabled() {
		t.Fatalf("IsTelemetryEnabled() = false after SetTelemetryEnabled(true), want true")
	}

	t.Run("DO_NOT_TRACK=1 overrides enabled config", func(t *testing.T) {
		t.Setenv("DO_NOT_TRACK", "1")
		if cfg.IsTelemetryEnabled() {
			t.Fatalf("IsTelemetryEnabled() = true when DO_NOT_TRACK=1, want false")
		}
	})

	t.Run("DO_NOT_TRACK=true overrides enabled config", func(t *testing.T) {
		t.Setenv("DO_NOT_TRACK", "true")
		if cfg.IsTelemetryEnabled() {
			t.Fatalf("IsTelemetryEnabled() = true when DO_NOT_TRACK=true, want false")
		}
	})

	t.Run("SPARKLEGIT_NO_TELEMETRY=1 overrides enabled config", func(t *testing.T) {
		t.Setenv("SPARKLEGIT_NO_TELEMETRY", "1")
		if cfg.IsTelemetryEnabled() {
			t.Fatalf("IsTelemetryEnabled() = true when SPARKLEGIT_NO_TELEMETRY=1, want false")
		}
	})

	t.Run("SPARKLEGIT_NO_TELEMETRY=true overrides enabled config", func(t *testing.T) {
		t.Setenv("SPARKLEGIT_NO_TELEMETRY", "TRUE")
		if cfg.IsTelemetryEnabled() {
			t.Fatalf("IsTelemetryEnabled() = true when SPARKLEGIT_NO_TELEMETRY=TRUE, want false")
		}
	})
}

func TestTelemetryConfigPersistenceAndUUIDv4(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	uuidV4Re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	id1 := cfg.EnsureTelemetryClientID()
	if !uuidV4Re.MatchString(id1) {
		t.Fatalf("EnsureTelemetryClientID() = %q, does not match UUID v4 pattern", id1)
	}

	id2 := cfg.EnsureTelemetryClientID()
	if id2 != id1 {
		t.Fatalf("EnsureTelemetryClientID() second call = %q, want %q", id2, id1)
	}

	cfg.SetTelemetryEnabled(false)
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() unexpected error: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save unexpected error: %v", err)
	}
	if reloaded.TelemetryClientID != id1 {
		t.Fatalf("reloaded TelemetryClientID = %q, want %q", reloaded.TelemetryClientID, id1)
	}
	if reloaded.EnsureTelemetryClientID() != id1 {
		t.Fatalf("reloaded EnsureTelemetryClientID() = %q, want %q", reloaded.EnsureTelemetryClientID(), id1)
	}
	if reloaded.IsTelemetryEnabled() {
		t.Fatalf("reloaded IsTelemetryEnabled() = true, want false")
	}
}

func TestAutoUpdateCheckDefaultsAndPersistence(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	var nilCfg *Config
	if !nilCfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("nil Config.IsAutoUpdateCheckEnabled() = false, want true")
	}
	nilCfg.SetAutoUpdateCheck(false)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if !cfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("default Config.IsAutoUpdateCheckEnabled() = false, want true")
	}

	cfg.SetAutoUpdateCheck(false)
	if cfg.IsAutoUpdateCheckEnabled() {
		t.Fatalf("IsAutoUpdateCheckEnabled() = true after SetAutoUpdateCheck(false), want false")
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() unexpected error: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save unexpected error: %v", err)
	}
	if reloaded.IsAutoUpdateCheckEnabled() {
		t.Fatalf("reloaded IsAutoUpdateCheckEnabled() = true, want false")
	}

	reloaded.SetAutoUpdateCheck(true)
	if !reloaded.IsAutoUpdateCheckEnabled() {
		t.Fatalf("IsAutoUpdateCheckEnabled() = false after SetAutoUpdateCheck(true), want true")
	}
}

func TestAutoFetchMinutesDefaultsPersistenceAndCycling(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	var nilCfg *Config
	if got := nilCfg.GetAutoFetchMinutes(); got != 10 {
		t.Fatalf("nil Config.GetAutoFetchMinutes() = %d, want 10", got)
	}
	if !nilCfg.IsAutoFetchEnabled() {
		t.Fatal("nil Config.IsAutoFetchEnabled() = false, want true")
	}
	nilCfg.SetAutoFetchMinutes(0)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if got := cfg.GetAutoFetchMinutes(); got != 10 {
		t.Fatalf("default GetAutoFetchMinutes() = %d, want 10", got)
	}
	if !cfg.IsAutoFetchEnabled() {
		t.Fatal("default IsAutoFetchEnabled() = false, want true")
	}

	// Negative values clamp to 0 and disable auto-fetch.
	cfg.SetAutoFetchMinutes(-5)
	if got := cfg.GetAutoFetchMinutes(); got != 0 {
		t.Fatalf("GetAutoFetchMinutes() after negative set = %d, want 0", got)
	}
	if cfg.IsAutoFetchEnabled() {
		t.Fatal("IsAutoFetchEnabled() = true when minutes=0, want false")
	}

	// 0 (Off) must persist across Save and Load (not revert to default 10).
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() unexpected error: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save unexpected error: %v", err)
	}
	if reloaded.AutoFetchMinutes == nil {
		t.Fatal("expected reloaded.AutoFetchMinutes to be non-nil when saved as 0")
	}
	if got := reloaded.GetAutoFetchMinutes(); got != 0 {
		t.Fatalf("reloaded GetAutoFetchMinutes() = %d, want 0", got)
	}
	if reloaded.IsAutoFetchEnabled() {
		t.Fatal("reloaded IsAutoFetchEnabled() = true, want false")
	}

	// Non-zero preset persists across Save and Load.
	reloaded.SetAutoFetchMinutes(15)
	if err := Save(reloaded); err != nil {
		t.Fatalf("Save(15) unexpected error: %v", err)
	}
	reloaded15, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save(15) unexpected error: %v", err)
	}
	if got := reloaded15.GetAutoFetchMinutes(); got != 15 {
		t.Fatalf("reloaded15 GetAutoFetchMinutes() = %d, want 15", got)
	}
	if !reloaded15.IsAutoFetchEnabled() {
		t.Fatal("reloaded15 IsAutoFetchEnabled() = false, want true")
	}

	// Preset cycling: 10 -> 15 -> 30 -> 0 -> 5 -> 10, and non-preset -> 10.
	cycle := []struct {
		cur  int
		want int
	}{
		{10, 15},
		{15, 30},
		{30, 0},
		{0, 5},
		{5, 10},
		{1, 10},
		{7, 10},
		{-3, 10},
		{60, 10},
	}
	for _, tc := range cycle {
		if got := NextAutoFetchMinutes(tc.cur); got != tc.want {
			t.Fatalf("NextAutoFetchMinutes(%d) = %d, want %d", tc.cur, got, tc.want)
		}
	}
}

func TestShouldCheckUpdateNowAndPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	now := time.Unix(1_700_000_000, 0)
	var nilCfg *Config
	if !nilCfg.ShouldCheckUpdateNow(now) {
		t.Fatal("nil Config.ShouldCheckUpdateNow() = false, want true")
	}

	cfg := &Config{}
	if !cfg.ShouldCheckUpdateNow(now) {
		t.Fatal("unset LastUpdateCheckUnix ShouldCheckUpdateNow() = false, want true")
	}

	cfg.LastUpdateCheckUnix = now.Add(-23 * time.Hour).Unix()
	if cfg.ShouldCheckUpdateNow(now) {
		t.Fatal("23h old check ShouldCheckUpdateNow() = true, want false")
	}

	cfg.LastUpdateCheckUnix = now.Add(-24 * time.Hour).Unix()
	if !cfg.ShouldCheckUpdateNow(now) {
		t.Fatal("24h old check ShouldCheckUpdateNow() = false, want true")
	}

	cfg.CachedLatestVersion = "v1.2.3"
	cfg.CachedReleaseURL = "https://github.com/lawnect/sparklegit/releases/tag/v1.2.3"
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if reloaded.LastUpdateCheckUnix != cfg.LastUpdateCheckUnix ||
		reloaded.CachedLatestVersion != cfg.CachedLatestVersion ||
		reloaded.CachedReleaseURL != cfg.CachedReleaseURL {
		t.Fatalf("reloaded update cache = (%d, %q, %q), want (%d, %q, %q)",
			reloaded.LastUpdateCheckUnix, reloaded.CachedLatestVersion, reloaded.CachedReleaseURL,
			cfg.LastUpdateCheckUnix, cfg.CachedLatestVersion, cfg.CachedReleaseURL)
	}
}

func TestShowWelcomeOnStartupDefaultsAndPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var nilCfg *Config
	if !nilCfg.IsShowWelcomeOnStartup() {
		t.Fatal("nil Config.IsShowWelcomeOnStartup() = false, want true")
	}

	cfg := &Config{}
	if !cfg.IsShowWelcomeOnStartup() {
		t.Fatal("default IsShowWelcomeOnStartup() = false, want true")
	}

	cfgRestore := &Config{RestoreLastSession: true}
	if cfgRestore.IsShowWelcomeOnStartup() {
		t.Fatal("unset ShowWelcomeOnStartup with RestoreLastSession=true should return false")
	}

	cfgRestore.SetShowWelcomeOnStartup(true)
	if !cfgRestore.IsShowWelcomeOnStartup() {
		t.Fatal("explicit SetShowWelcomeOnStartup(true) should override RestoreLastSession")
	}

	cfg.SetShowWelcomeOnStartup(false)
	if cfg.IsShowWelcomeOnStartup() {
		t.Fatal("SetShowWelcomeOnStartup(false) should return false")
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if reloaded.ShowWelcomeOnStartup == nil || reloaded.IsShowWelcomeOnStartup() {
		t.Fatalf("expected persisted ShowWelcomeOnStartup=false, got %v", reloaded.ShowWelcomeOnStartup)
	}
}

func TestRandomThemeOnStartupDefaultsAndPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var nilCfg *Config
	if nilCfg.IsRandomThemeOnStartup() {
		t.Fatal("nil Config.IsRandomThemeOnStartup() = true, want false")
	}
	nilCfg.SetRandomThemeOnStartup(true)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.IsRandomThemeOnStartup() {
		t.Fatal("default IsRandomThemeOnStartup() = true, want false")
	}

	cfg.SetRandomThemeOnStartup(true)
	if !cfg.IsRandomThemeOnStartup() {
		t.Fatal("IsRandomThemeOnStartup() = false after SetRandomThemeOnStartup(true), want true")
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() unexpected error: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save unexpected error: %v", err)
	}
	if !reloaded.IsRandomThemeOnStartup() {
		t.Fatal("reloaded IsRandomThemeOnStartup() = false, want true")
	}

	reloaded.SetRandomThemeOnStartup(false)
	if reloaded.IsRandomThemeOnStartup() {
		t.Fatal("IsRandomThemeOnStartup() = true after SetRandomThemeOnStartup(false), want false")
	}
	if err := Save(reloaded); err != nil {
		t.Fatalf("Save(false) unexpected error: %v", err)
	}

	reloadedFalse, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save(false) unexpected error: %v", err)
	}
	if reloadedFalse.IsRandomThemeOnStartup() {
		t.Fatal("reloadedFalse IsRandomThemeOnStartup() = true, want false")
	}
}
