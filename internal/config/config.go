package config

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	appDirName            = "sparklegit"
	configFileName        = "config.json"
	themesDirName         = "themes"
	defaultTheme          = "sparkle-dark"
	defaultLayout         = "vertical"
	defaultLanguage       = "auto"
	defaultAIAgent        = "auto"
	defaultAutoFetchMins  = 10
	maxRecentRepos        = 20
)

// GitHubAuth holds GitHub OAuth credentials and cached user profile metadata.
type GitHubAuth struct {
	AccessToken string `json:"access_token,omitempty"`
	Username    string `json:"username,omitempty"`
	Name        string `json:"name,omitempty"`
	Email       string `json:"email,omitempty"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	ClientID    string `json:"client_id,omitempty"`
}

// Config holds persistent application state and user settings.
type Config struct {
	RecentRepos         []string          `json:"recent_repos,omitempty"`
	OpenRepos           []string          `json:"open_repos,omitempty"`
	PinnedRepos         []string          `json:"pinned_repos,omitempty"`
	ActiveRepo          int               `json:"active_repo"`
	GitHub              GitHubAuth        `json:"github"`
	WorkspaceDir        string            `json:"workspace_dir,omitempty"`
	DefaultCloneDir     string            `json:"default_clone_dir,omitempty"`
	Theme                string            `json:"theme,omitempty"`
	RandomThemeOnStartup bool              `json:"random_theme_on_startup,omitempty"`
	Language             string            `json:"language,omitempty"`
	Layout              string            `json:"layout,omitempty"`
	TransparentBg       bool              `json:"transparent_bg"`
	CompactTags         bool              `json:"compact_tags"`
	WordWrap            bool              `json:"word_wrap"`
	RestoreLastSession   bool              `json:"restore_last_session"`
	ShowWelcomeOnStartup *bool             `json:"show_welcome_on_startup,omitempty"`
	LastActiveView      string            `json:"last_active_view,omitempty"`
	LastSidebarMode     string            `json:"last_sidebar_mode,omitempty"`
	RepoViews           map[string]string `json:"repo_views,omitempty"`
	StarPromptDismissed bool              `json:"star_prompt_dismissed,omitempty"`
	AIAgent             string            `json:"ai_agent,omitempty"`
	AIModel             string            `json:"ai_model,omitempty"`
	AIAutoMode          bool              `json:"ai_auto_mode,omitempty"`
	TelemetryEnabled    *bool             `json:"telemetry_enabled,omitempty"`
	TelemetryClientID   string            `json:"telemetry_client_id,omitempty"`
	AutoUpdateCheck     *bool             `json:"auto_update_check,omitempty"`
	LastUpdateCheckUnix int64             `json:"last_update_check_unix,omitempty"`
	CachedLatestVersion string            `json:"cached_latest_version,omitempty"`
	CachedReleaseURL    string            `json:"cached_release_url,omitempty"`
	AutoFetchMinutes    *int              `json:"auto_fetch_minutes,omitempty"`
}

// ConfigDir returns the directory where sparklegit stores its configuration.
// It respects XDG_CONFIG_HOME if set to an absolute path, and otherwise uses ~/.config/sparklegit.
func ConfigDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, appDirName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return filepath.Join(home, ".config", appDirName), nil
}

// ThemesDir returns the directory where users can drop custom JSON theme files.
func ThemesDir() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, themesDirName), nil
}

// Load reads the configuration from disk, returning sensible defaults if the
// config file does not yet exist.
func Load() (*Config, error) {
	dir, err := ConfigDir()
	if err != nil {
		return nil, err
	}

	path := filepath.Join(dir, configFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			ws := defaultWorkspaceDir()
			return &Config{
				WorkspaceDir:    ws,
				DefaultCloneDir: ws,
				Theme:           defaultTheme,
				Language:        defaultLanguage,
				Layout:          defaultLayout,
				TransparentBg:   true,
				CompactTags:     true,
				WordWrap:        true,
				AIAgent:         defaultAIAgent,
			}, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	cfg := Config{
		TransparentBg: true,
		CompactTags:   true,
		WordWrap:      true,
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	if cfg.WorkspaceDir == "" {
		cfg.WorkspaceDir = defaultWorkspaceDir()
	}
	if cfg.DefaultCloneDir == "" {
		cfg.DefaultCloneDir = cfg.WorkspaceDir
	}
	if cfg.Theme == "" {
		cfg.Theme = defaultTheme
	}
	if cfg.Layout == "" {
		cfg.Layout = defaultLayout
	}
	if cfg.Language == "" {
		cfg.Language = defaultLanguage
	}
	if cfg.AIAgent == "" {
		cfg.AIAgent = defaultAIAgent
	}
	cfg.clampActiveRepo()

	return &cfg, nil
}

// Save atomically persists cfg to disk with restrictive permissions (0700 dir, 0600 file).
func Save(cfg *Config) error {
	if cfg == nil {
		return errors.New("config is nil")
	}

	dir, err := ConfigDir()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("chmod config directory %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')

	tmpFile, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpPath := tmpFile.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp config file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}

	targetPath := filepath.Join(dir, configFileName)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("replace config file: %w", err)
	}
	cleanup = false
	return nil
}

// AddRecentRepo cleans path and prepends it to RecentRepos (deduplicated, capped at 20 entries)
// without modifying OpenRepos or ActiveRepo.
func (c *Config) AddRecentRepo(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	clean := filepath.Clean(path)
	recent := make([]string, 0, min(len(c.RecentRepos)+1, maxRecentRepos))
	recent = append(recent, clean)
	for _, r := range c.RecentRepos {
		rc := filepath.Clean(r)
		if rc == clean {
			continue
		}
		recent = append(recent, rc)
		if len(recent) >= maxRecentRepos {
			break
		}
	}
	c.RecentRepos = recent
}

// AddRepo cleans path, appends it to OpenRepos if not already present,
// and prepends it to RecentRepos (deduplicated, capped at 20 entries).
func (c *Config) AddRepo(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	clean := filepath.Clean(path)

	foundOpen := false
	for _, r := range c.OpenRepos {
		if filepath.Clean(r) == clean {
			foundOpen = true
			break
		}
	}
	if !foundOpen {
		c.OpenRepos = append(c.OpenRepos, clean)
	}
	c.AddRecentRepo(clean)
}

// RemoveOpenRepo removes path from OpenRepos and clamps ActiveRepo to a valid index.
func (c *Config) RemoveOpenRepo(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	clean := filepath.Clean(path)

	filtered := make([]string, 0, len(c.OpenRepos))
	for _, r := range c.OpenRepos {
		if filepath.Clean(r) == clean {
			continue
		}
		filtered = append(filtered, r)
	}
	c.OpenRepos = filtered
	c.clampActiveRepo()
}

// IsPinnedRepo reports whether path is pinned in PinnedRepos.
func (c *Config) IsPinnedRepo(path string) bool {
	if c == nil || strings.TrimSpace(path) == "" {
		return false
	}
	clean := filepath.Clean(path)
	for _, p := range c.PinnedRepos {
		if filepath.Clean(p) == clean {
			return true
		}
	}
	return false
}

// TogglePinnedRepo adds or removes path from PinnedRepos and returns the new pinned state.
func (c *Config) TogglePinnedRepo(path string) bool {
	if c == nil || strings.TrimSpace(path) == "" {
		return false
	}
	clean := filepath.Clean(path)
	filtered := make([]string, 0, len(c.PinnedRepos))
	found := false
	for _, p := range c.PinnedRepos {
		if filepath.Clean(p) == clean {
			found = true
			continue
		}
		filtered = append(filtered, p)
	}
	if found {
		c.PinnedRepos = filtered
		return false
	}
	c.PinnedRepos = append([]string{clean}, filtered...)
	return true
}

// DefaultClientID returns the GitHub OAuth App Client ID from the
// SPARKLEGIT_GITHUB_CLIENT_ID environment variable, or an empty string if unset.
func DefaultClientID() string {
	return strings.TrimSpace(os.Getenv("SPARKLEGIT_GITHUB_CLIENT_ID"))
}

// IsTelemetryEnabled reports whether anonymous telemetry is enabled.
// Env vars DO_NOT_TRACK and SPARKLEGIT_NO_TELEMETRY ("1" or "true") take
// precedence; otherwise telemetry defaults to true when unset (nil).
func (c *Config) IsTelemetryEnabled() bool {
	if isEnvOptOut("DO_NOT_TRACK") || isEnvOptOut("SPARKLEGIT_NO_TELEMETRY") {
		return false
	}
	if c == nil || c.TelemetryEnabled == nil {
		return true
	}
	return *c.TelemetryEnabled
}

// SetTelemetryEnabled explicitly enables or disables telemetry in the config.
func (c *Config) SetTelemetryEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.TelemetryEnabled = &enabled
}

// IsAutoUpdateCheckEnabled reports whether automatic update checks are enabled.
// It defaults to true when unset (nil).
func (c *Config) IsAutoUpdateCheckEnabled() bool {
	if c == nil || c.AutoUpdateCheck == nil {
		return true
	}
	return *c.AutoUpdateCheck
}

// SetAutoUpdateCheck explicitly enables or disables automatic update checks in the config.
func (c *Config) SetAutoUpdateCheck(enabled bool) {
	if c == nil {
		return
	}
	c.AutoUpdateCheck = &enabled
}

// IsShowWelcomeOnStartup reports whether launching without an explicit repository
// path should open the Welcome screen. When unset, it defaults to !RestoreLastSession.
func (c *Config) IsShowWelcomeOnStartup() bool {
	if c == nil {
		return true
	}
	if c.ShowWelcomeOnStartup != nil {
		return *c.ShowWelcomeOnStartup
	}
	return !c.RestoreLastSession
}

// SetShowWelcomeOnStartup explicitly controls whether the Welcome screen is shown
// on startup when launched without an explicit repository path.
func (c *Config) SetShowWelcomeOnStartup(show bool) {
	if c == nil {
		return
	}
	c.ShowWelcomeOnStartup = &show
}

// IsRandomThemeOnStartup reports whether a day/night-aware random theme is
// selected on startup.
func (c *Config) IsRandomThemeOnStartup() bool {
	if c == nil {
		return false
	}
	return c.RandomThemeOnStartup
}

// SetRandomThemeOnStartup enables or disables day/night-aware random theme
// selection on startup.
func (c *Config) SetRandomThemeOnStartup(enabled bool) {
	if c == nil {
		return
	}
	c.RandomThemeOnStartup = enabled
}

// ShouldCheckUpdateNow reports whether at least 24 hours have passed since the
// last successful update check (or no check timestamp has been recorded yet).
func (c *Config) ShouldCheckUpdateNow(now time.Time) bool {
	if c == nil || c.LastUpdateCheckUnix <= 0 {
		return true
	}
	if now.IsZero() {
		now = time.Now()
	}
	return now.Sub(time.Unix(c.LastUpdateCheckUnix, 0)) >= 24*time.Hour
}

// GetAutoFetchMinutes returns the periodic background auto-fetch interval in minutes.
// It defaults to 10 when unset (nil); 0 disables auto-fetch and negative values clamp to 0.
func (c *Config) GetAutoFetchMinutes() int {
	if c == nil || c.AutoFetchMinutes == nil {
		return defaultAutoFetchMins
	}
	if *c.AutoFetchMinutes < 0 {
		return 0
	}
	return *c.AutoFetchMinutes
}

// SetAutoFetchMinutes sets the periodic background auto-fetch interval in minutes.
// Negative values clamp to 0 (Off).
func (c *Config) SetAutoFetchMinutes(minutes int) {
	if c == nil {
		return
	}
	if minutes < 0 {
		minutes = 0
	}
	c.AutoFetchMinutes = &minutes
}

// IsAutoFetchEnabled reports whether periodic background auto-fetch is enabled.
func (c *Config) IsAutoFetchEnabled() bool {
	return c.GetAutoFetchMinutes() > 0
}

// NextAutoFetchMinutes cycles through auto-fetch interval presets:
// 10 -> 15 -> 30 -> 0 (Off) -> 5 -> 10. Any non-preset value jumps to 10.
func NextAutoFetchMinutes(current int) int {
	switch current {
	case 10:
		return 15
	case 15:
		return 30
	case 30:
		return 0
	case 0:
		return 5
	case 5:
		return 10
	default:
		return defaultAutoFetchMins
	}
}

// EnsureTelemetryClientID returns the persisted anonymous UUID v4 client ID,
// generating and storing a new RFC 4122 UUID v4 if none is set.
func (c *Config) EnsureTelemetryClientID() string {
	if c == nil {
		return ""
	}
	if c.TelemetryClientID != "" {
		return c.TelemetryClientID
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	c.TelemetryClientID = fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	return c.TelemetryClientID
}

func isEnvOptOut(key string) bool {
	val := strings.TrimSpace(os.Getenv(key))
	return val == "1" || strings.EqualFold(val, "true")
}

var readMacOSLanguage = defaultReadMacOSLanguage

// DetectDefaultLanguage inspects LC_ALL, LC_MESSAGES, LANG, and LANGUAGE
// environment variables and, on macOS when env vars are unset or C/POSIX,
// falls back to AppleLanguages via `defaults read -g AppleLanguages`.
// It returns one of the 39 supported language codes, defaulting to "en".
func DetectDefaultLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		val := strings.TrimSpace(os.Getenv(key))
		if val == "" {
			continue
		}
		for _, part := range strings.Split(val, ":") {
			part = strings.TrimSpace(part)
			if part == "" || isPOSIXLocale(part) {
				continue
			}
			if code, ok := normalizeLanguageTag(part); ok {
				return code
			}
		}
	}

	if runtime.GOOS == "darwin" {
		if tag := readMacOSLanguage(); tag != "" {
			if code, ok := normalizeLanguageTag(tag); ok {
				return code
			}
		}
	}

	return "en"
}

// ResolveLanguage resolves a configured language setting to one of the
// 39 supported language codes (e.g. "en", "ko", "ja", "zh-CN", "zh-TW", ...).
// Empty or "auto" delegates to DetectDefaultLanguage().
func ResolveLanguage(setting string) string {
	s := strings.TrimSpace(setting)
	if s == "" || strings.EqualFold(s, "auto") {
		return DetectDefaultLanguage()
	}
	if code, ok := normalizeLanguageTag(s); ok {
		return code
	}
	return "en"
}

func isPOSIXLocale(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return lower == "c" || lower == "posix" ||
		strings.HasPrefix(lower, "c.") || strings.HasPrefix(lower, "posix.")
}

func normalizeLanguageTag(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))

	parts := strings.Split(s, "-")
	primary := parts[0]

	switch primary {
	case "en":
		return "en", true
	case "ko":
		return "ko", true
	case "ja":
		return "ja", true
	case "zh":
		for _, sub := range parts[1:] {
			if sub == "hans" {
				return "zh-CN", true
			}
			if sub == "hant" || sub == "tw" || sub == "hk" || sub == "mo" {
				return "zh-TW", true
			}
		}
		return "zh-CN", true
	case "hi":
		return "hi", true
	case "ar":
		return "ar", true
	case "sw":
		return "sw", true
	case "es":
		return "es", true
	case "pt":
		return "pt", true
	case "fr":
		return "fr", true
	case "de":
		return "de", true
	case "ru":
		return "ru", true
	case "id":
		return "id", true
	case "vi":
		return "vi", true
	case "th":
		return "th", true
	case "tr":
		return "tr", true
	case "it":
		return "it", true
	case "pl":
		return "pl", true
	case "nl":
		return "nl", true
	case "uk":
		return "uk", true
	case "bn":
		return "bn", true
	case "ur":
		return "ur", true
	case "fa":
		return "fa", true
	case "fil", "tl":
		return "fil", true
	case "ms":
		return "ms", true
	case "ro":
		return "ro", true
	case "el":
		return "el", true
	case "cs":
		return "cs", true
	case "sv":
		return "sv", true
	case "am":
		return "am", true
	case "ha":
		return "ha", true
	case "yo":
		return "yo", true
	case "ig":
		return "ig", true
	case "zu":
		return "zu", true
	case "so":
		return "so", true
	case "my":
		return "my", true
	case "km":
		return "km", true
	case "lo":
		return "lo", true
	default:
		return "", false
	}
}

func defaultReadMacOSLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	return parseAppleLanguages(string(out))
}

func parseAppleLanguages(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "(" || line == ")" {
			continue
		}
		line = strings.TrimSuffix(line, ",")
		line = strings.TrimSpace(line)
		line = strings.Trim(line, `"`)
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func (c *Config) clampActiveRepo() {
	if len(c.OpenRepos) == 0 {
		c.ActiveRepo = 0
		return
	}
	if c.ActiveRepo < 0 {
		c.ActiveRepo = 0
	} else if c.ActiveRepo >= len(c.OpenRepos) {
		c.ActiveRepo = len(c.OpenRepos) - 1
	}
}

func defaultWorkspaceDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	candidates := []string{
		"Developer.localized",
		"Developer",
		"Projects",
		"Code",
		"workspace",
		"Workspace",
		"src",
	}
	for _, candidate := range candidates {
		p := filepath.Join(home, candidate)
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return home
}
