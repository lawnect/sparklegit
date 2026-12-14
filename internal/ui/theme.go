package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
	"github.com/papership/sparklegit/internal/config"
)

func init() {
	// Modern macOS/Linux terminals render East Asian Ambiguous runes (·, …, —, ─, │, ✓, ↑, ◇)
	// as width 1 even under ko_KR/ja_JP/zh_CN UTF-8 locales.
	runewidth.DefaultCondition.EastAsianWidth = false
}

// Theme defines the complete color palette for SparkleGit.
// Users can drop custom JSON files matching these keys into ~/.config/sparklegit/themes/.
type Theme struct {
	Name          string    `json:"name"`
	DisplayName   string    `json:"display_name"`
	Bg            string    `json:"bg"`
	SidebarBg     string    `json:"sidebar_bg"`
	HeaderBg      string    `json:"header_bg"`
	TabBarBg      string    `json:"tab_bar_bg"`
	ButtonBg      string    `json:"button_bg"`
	ButtonFg      string    `json:"button_fg"`
	TabInactiveBg string    `json:"tab_inactive_bg"`
	Border        string    `json:"border"`
	FocusBorder   string    `json:"focus_border"`
	Text          string    `json:"text"`
	BrightText    string    `json:"bright_text"`
	MutedText     string    `json:"muted_text"`
	DimText       string    `json:"dim_text"`
	SelectionBg   string    `json:"selection_bg"`
	SelectionDim  string    `json:"selection_dim"`
	SelectionFg   string    `json:"selection_fg"`
	Accent        string    `json:"accent"`
	Success       string    `json:"success"`
	Warning       string    `json:"warning"`
	Danger        string    `json:"danger"`
	Orange        string    `json:"orange"`
	Cyan          string    `json:"cyan"`
	Purple        string    `json:"purple"`
	DiffAdd       string    `json:"diff_add"`
	DiffAddBg     string    `json:"diff_add_bg"`
	DiffDel       string    `json:"diff_del"`
	DiffDelBg     string    `json:"diff_del_bg"`
	DiffHunk      string    `json:"diff_hunk"`
	DiffHunkBg    string    `json:"diff_hunk_bg"`
	BranchBadgeBg string    `json:"branch_badge_bg"`
	BranchBadgeFg string    `json:"branch_badge_fg"`
	RemoteBadgeBg string    `json:"remote_badge_bg"`
	RemoteBadgeFg string    `json:"remote_badge_fg"`
	TagBadgeBg    string    `json:"tag_badge_bg"`
	TagBadgeFg    string    `json:"tag_badge_fg"`
	GraphColors   [8]string `json:"graph_colors"`
}

// Styles holds all Lip Gloss styles computed from a Theme.
type Styles struct {
	Toolbar           lipgloss.Style
	ToolbarBtn        lipgloss.Style
	ToolbarBtnAccent  lipgloss.Style
	ToolbarTitle      lipgloss.Style
	ToolbarMuted      lipgloss.Style
	TabBar            lipgloss.Style
	TabActive         lipgloss.Style
	TabInactive       lipgloss.Style
	TabAdd            lipgloss.Style
	Sidebar           lipgloss.Style
	SidebarHeader     lipgloss.Style
	SidebarSection    lipgloss.Style
	SidebarItem       lipgloss.Style
	SidebarItemSel    lipgloss.Style
	SidebarItemActive lipgloss.Style
	PanelHeader       lipgloss.Style
	PanelTabActive    lipgloss.Style
	PanelTabInactive  lipgloss.Style
	RowSelected       lipgloss.Style
	RowNormal         lipgloss.Style
	Muted             lipgloss.Style
	Dim               lipgloss.Style
	Bright            lipgloss.Style
	BadgeHead         lipgloss.Style
	BadgeBranch       lipgloss.Style
	BadgeRemote       lipgloss.Style
	BadgeTag          lipgloss.Style
	DiffAdd           lipgloss.Style
	DiffDel           lipgloss.Style
	DiffHunk          lipgloss.Style
	DiffHeader        lipgloss.Style
	StatusBar         lipgloss.Style
	StatusOK          lipgloss.Style
	StatusErr         lipgloss.Style
	ModalBox          lipgloss.Style
	ModalTitle        lipgloss.Style
	KeyHint           lipgloss.Style
}

// BuiltinThemes returns the built-in theme presets in display order.
func BuiltinThemes() []Theme {
	return []Theme{
		{
			Name:          "sparkle-dark",
			DisplayName:   "Sparkle Dark",
			Bg:            "#1e1e1e",
			SidebarBg:     "#252526",
			HeaderBg:      "#2d2d30",
			TabBarBg:      "#252526",
			ButtonBg:      "#3b404d",
			ButtonFg:      "#f0f4fc",
			TabInactiveBg: "#343944",
			Border:        "#454752",
			FocusBorder:   "#4fc1ff",
			Text:          "#d4d4d4",
			BrightText:    "#ffffff",
			MutedText:     "#8a8a8a",
			DimText:       "#666666",
			SelectionBg:   "#2660c4",
			SelectionDim:  "#2f3745",
			SelectionFg:   "#ffffff",
			Accent:        "#4fc1ff",
			Success:       "#73c991",
			Warning:       "#e5c07b",
			Danger:        "#f14c4c",
			Orange:        "#d19a66",
			Cyan:          "#56b6c2",
			Purple:        "#c678dd",
			DiffAdd:       "#73c991",
			DiffAddBg:     "#1b3124",
			DiffDel:       "#f14c4c",
			DiffDelBg:     "#361d22",
			DiffHunk:      "#56b6c2",
			DiffHunkBg:    "#1d2a3a",
			BranchBadgeBg: "#2a4d36",
			BranchBadgeFg: "#73c991",
			RemoteBadgeBg: "#383254",
			RemoteBadgeFg: "#c678dd",
			TagBadgeBg:    "#4d3d1f",
			TagBadgeFg:    "#e5c07b",
			GraphColors:   [8]string{"#e5c07b", "#56b6c2", "#c678dd", "#98c379", "#d19a66", "#61afef", "#e06c75", "#ff79c6"},
		},
		{
			Name:          "sparkle-light",
			DisplayName:   "Sparkle Light",
			Bg:            "#ffffff",
			SidebarBg:     "#f6f8fa",
			HeaderBg:      "#eef1f5",
			TabBarBg:      "#f0f3f7",
			ButtonBg:      "#dce3ee",
			ButtonFg:      "#111827",
			TabInactiveBg: "#e8ecf2",
			Border:        "#cbd5e1",
			FocusBorder:   "#0066cc",
			Text:          "#24292e",
			BrightText:    "#111111",
			MutedText:     "#6a737d",
			DimText:       "#959da5",
			SelectionBg:   "#0066cc",
			SelectionDim:  "#dce6f5",
			SelectionFg:   "#ffffff",
			Accent:        "#0066cc",
			Success:       "#22863a",
			Warning:       "#b08800",
			Danger:        "#cb2431",
			Orange:        "#e36209",
			Cyan:          "#007a87",
			Purple:        "#6f42c1",
			DiffAdd:       "#22863a",
			DiffAddBg:     "#e6ffec",
			DiffDel:       "#cb2431",
			DiffDelBg:     "#ffebe9",
			DiffHunk:      "#005cc5",
			DiffHunkBg:    "#ddf4ff",
			BranchBadgeBg: "#dcffe4",
			BranchBadgeFg: "#22863a",
			RemoteBadgeBg: "#f5f0ff",
			RemoteBadgeFg: "#6f42c1",
			TagBadgeBg:    "#fff5b1",
			TagBadgeFg:    "#735c0f",
			GraphColors:   [8]string{"#b08800", "#007a87", "#6f42c1", "#22863a", "#e36209", "#0366d6", "#cb2431", "#d03592"},
		},
		{
			Name:          "sparkle-mist",
			DisplayName:   "Sparkle Mist",
			Bg:            "#e5e9f0",
			SidebarBg:     "#dce1ea",
			HeaderBg:      "#d3d9e4",
			TabBarBg:      "#dce1ea",
			ButtonBg:      "#cbd3e0",
			ButtonFg:      "#1e2430",
			TabInactiveBg: "#d5dce6",
			Border:        "#b4bfd0",
			FocusBorder:   "#0969da",
			Text:          "#1f242d",
			BrightText:    "#0f141c",
			MutedText:     "#525e70",
			DimText:       "#738096",
			SelectionBg:   "#0969da",
			SelectionDim:  "#c9d9ee",
			SelectionFg:   "#ffffff",
			Accent:        "#0969da",
			Success:       "#1a7f37",
			Warning:       "#9a6700",
			Danger:        "#cf222e",
			Orange:        "#bc4c00",
			Cyan:          "#0a6c74",
			Purple:        "#6639ba",
			DiffAdd:       "#1a7f37",
			DiffAddBg:     "#d2f0db",
			DiffDel:       "#cf222e",
			DiffDelBg:     "#f5d7da",
			DiffHunk:      "#0969da",
			DiffHunkBg:    "#cce3f8",
			BranchBadgeBg: "#cdecd6",
			BranchBadgeFg: "#1a7f37",
			RemoteBadgeBg: "#e4daf7",
			RemoteBadgeFg: "#6639ba",
			TagBadgeBg:    "#f3e5b5",
			TagBadgeFg:    "#6b4f00",
			GraphColors:   [8]string{"#9a6700", "#0a6c74", "#6639ba", "#1a7f37", "#bc4c00", "#0969da", "#cf222e", "#bf3989"},
		},
		{
			Name:          "sparkle-dusk",
			DisplayName:   "Sparkle Dusk",
			Bg:            "#434c5e",
			SidebarBg:     "#3b4252",
			HeaderBg:      "#4c566a",
			TabBarBg:      "#3b4252",
			ButtonBg:      "#576278",
			ButtonFg:      "#f2f5fa",
			TabInactiveBg: "#4c566a",
			Border:        "#647087",
			FocusBorder:   "#88c0d0",
			Text:          "#eceff4",
			BrightText:    "#ffffff",
			MutedText:     "#c2cad6",
			DimText:       "#9aa5b8",
			SelectionBg:   "#5e81ac",
			SelectionDim:  "#525e75",
			SelectionFg:   "#ffffff",
			Accent:        "#88c0d0",
			Success:       "#a3be8c",
			Warning:       "#ebcb8b",
			Danger:        "#e07b85",
			Orange:        "#d08770",
			Cyan:          "#8fbcbb",
			Purple:        "#c5a3c7",
			DiffAdd:       "#a3be8c",
			DiffAddBg:     "#394d42",
			DiffDel:       "#e07b85",
			DiffDelBg:     "#593c45",
			DiffHunk:      "#88c0d0",
			DiffHunkBg:    "#3a4f66",
			BranchBadgeBg: "#3d5446",
			BranchBadgeFg: "#a3be8c",
			RemoteBadgeBg: "#524663",
			RemoteBadgeFg: "#c5a3c7",
			TagBadgeBg:    "#5c533c",
			TagBadgeFg:    "#ebcb8b",
			GraphColors:   [8]string{"#ebcb8b", "#88c0d0", "#c5a3c7", "#a3be8c", "#d08770", "#81a1c1", "#e07b85", "#8fbcbb"},
		},
		{
			Name:          "sparkle-moss",
			DisplayName:   "Sparkle Moss",
			Bg:            "#e7eee7",
			SidebarBg:     "#dce6dc",
			HeaderBg:      "#d2dfd2",
			TabBarBg:      "#dce6dc",
			ButtonBg:      "#c7d7c8",
			ButtonFg:      "#1e2e21",
			TabInactiveBg: "#d3dfd4",
			Border:        "#adc0af",
			FocusBorder:   "#2d7a47",
			Text:          "#1f2e22",
			BrightText:    "#101c13",
			MutedText:     "#4f6353",
			DimText:       "#6f8573",
			SelectionBg:   "#2d7a47",
			SelectionDim:  "#c8decb",
			SelectionFg:   "#ffffff",
			Accent:        "#2d7a47",
			Success:       "#1e7a3c",
			Warning:       "#946500",
			Danger:        "#c92a2a",
			Orange:        "#b85000",
			Cyan:          "#0e6f6c",
			Purple:        "#6b46a8",
			DiffAdd:       "#1e7a3c",
			DiffAddBg:     "#cfead5",
			DiffDel:       "#c92a2a",
			DiffDelBg:     "#f2d6d6",
			DiffHunk:      "#2d7a47",
			DiffHunkBg:    "#cce4d4",
			BranchBadgeBg: "#cbe6d1",
			BranchBadgeFg: "#1e7a3c",
			RemoteBadgeBg: "#e3daf2",
			RemoteBadgeFg: "#6b46a8",
			TagBadgeBg:    "#eee3b8",
			TagBadgeFg:    "#6b4e00",
			GraphColors:   [8]string{"#2d7a47", "#0e6f6c", "#946500", "#6b46a8", "#b85000", "#2563eb", "#c92a2a", "#a63a79"},
		},
		{
			Name:          "catppuccin-mocha",
			DisplayName:   "Catppuccin Mocha",
			Bg:            "#1e1e2e",
			SidebarBg:     "#181825",
			HeaderBg:      "#11111b",
			TabBarBg:      "#181825",
			ButtonBg:      "#45475a",
			ButtonFg:      "#cdd6f4",
			TabInactiveBg: "#3b3d4e",
			Border:        "#45475a",
			FocusBorder:   "#89b4fa",
			Text:          "#cdd6f4",
			BrightText:    "#ffffff",
			MutedText:     "#a6adc8",
			DimText:       "#6c7086",
			SelectionBg:   "#45475a",
			SelectionDim:  "#313244",
			SelectionFg:   "#ffffff",
			Accent:        "#89b4fa",
			Success:       "#a6e3a1",
			Warning:       "#f9e2af",
			Danger:        "#f38ba8",
			Orange:        "#fab387",
			Cyan:          "#94e2d5",
			Purple:        "#cba6f7",
			DiffAdd:       "#a6e3a1",
			DiffAddBg:     "#1b3124",
			DiffDel:       "#f38ba8",
			DiffDelBg:     "#361d22",
			DiffHunk:      "#89dceb",
			DiffHunkBg:    "#1d2a3a",
			BranchBadgeBg: "#263a2e",
			BranchBadgeFg: "#a6e3a1",
			RemoteBadgeBg: "#352c4a",
			RemoteBadgeFg: "#cba6f7",
			TagBadgeBg:    "#3f3827",
			TagBadgeFg:    "#f9e2af",
			GraphColors:   [8]string{"#f9e2af", "#89dceb", "#cba6f7", "#a6e3a1", "#fab387", "#89b4fa", "#f38ba8", "#f5c2e7"},
		},
		{
			Name:          "tokyo-night",
			DisplayName:   "Tokyo Night",
			Bg:            "#1a1b26",
			SidebarBg:     "#16161e",
			HeaderBg:      "#1f2335",
			TabBarBg:      "#16161e",
			ButtonBg:      "#333955",
			ButtonFg:      "#e0e6ff",
			TabInactiveBg: "#2c324a",
			Border:        "#3b4261",
			FocusBorder:   "#7aa2f7",
			Text:          "#c0caf5",
			BrightText:    "#ffffff",
			MutedText:     "#828bb8",
			DimText:       "#565f89",
			SelectionBg:   "#33467c",
			SelectionDim:  "#24283b",
			SelectionFg:   "#ffffff",
			Accent:        "#7aa2f7",
			Success:       "#9ece6a",
			Warning:       "#e0af68",
			Danger:        "#f7768e",
			Orange:        "#ff9e64",
			Cyan:          "#7dcfff",
			Purple:        "#bb9af7",
			DiffAdd:       "#9ece6a",
			DiffAddBg:     "#1b3124",
			DiffDel:       "#f7768e",
			DiffDelBg:     "#361d22",
			DiffHunk:      "#7dcfff",
			DiffHunkBg:    "#1d2a3a",
			BranchBadgeBg: "#243528",
			BranchBadgeFg: "#9ece6a",
			RemoteBadgeBg: "#2f294a",
			RemoteBadgeFg: "#bb9af7",
			TagBadgeBg:    "#3b3120",
			TagBadgeFg:    "#e0af68",
			GraphColors:   [8]string{"#e0af68", "#7dcfff", "#bb9af7", "#9ece6a", "#ff9e64", "#7aa2f7", "#f7768e", "#2ac3de"},
		},
		{
			Name:          "dracula",
			DisplayName:   "Dracula",
			Bg:            "#282a36",
			SidebarBg:     "#21222c",
			HeaderBg:      "#1e1f29",
			TabBarBg:      "#21222c",
			ButtonBg:      "#44475a",
			ButtonFg:      "#f8f8f2",
			TabInactiveBg: "#3b3e50",
			Border:        "#44475a",
			FocusBorder:   "#bd93f9",
			Text:          "#f8f8f2",
			BrightText:    "#ffffff",
			MutedText:     "#9ea4c6",
			DimText:       "#6272a4",
			SelectionBg:   "#44475a",
			SelectionDim:  "#343746",
			SelectionFg:   "#ffffff",
			Accent:        "#8be9fd",
			Success:       "#50fa7b",
			Warning:       "#f1fa8c",
			Danger:        "#ff5555",
			Orange:        "#ffb86c",
			Cyan:          "#8be9fd",
			Purple:        "#bd93f9",
			DiffAdd:       "#50fa7b",
			DiffAddBg:     "#1b3124",
			DiffDel:       "#ff5555",
			DiffDelBg:     "#361d22",
			DiffHunk:      "#8be9fd",
			DiffHunkBg:    "#1d2a3a",
			BranchBadgeBg: "#213f2d",
			BranchBadgeFg: "#50fa7b",
			RemoteBadgeBg: "#392f57",
			RemoteBadgeFg: "#bd93f9",
			TagBadgeBg:    "#444429",
			TagBadgeFg:    "#f1fa8c",
			GraphColors:   [8]string{"#f1fa8c", "#8be9fd", "#bd93f9", "#50fa7b", "#ffb86c", "#ff79c6", "#ff5555", "#6272a4"},
		},
		{
			Name:          "nord",
			DisplayName:   "Nord",
			Bg:            "#2e3440",
			SidebarBg:     "#272c36",
			HeaderBg:      "#242933",
			TabBarBg:      "#272c36",
			ButtonBg:      "#434c5e",
			ButtonFg:      "#eceff4",
			TabInactiveBg: "#3b4252",
			Border:        "#434c5e",
			FocusBorder:   "#88c0d0",
			Text:          "#eceff4",
			BrightText:    "#ffffff",
			MutedText:     "#aeb7c7",
			DimText:       "#6f7a8f",
			SelectionBg:   "#4c566a",
			SelectionDim:  "#3b4252",
			SelectionFg:   "#ffffff",
			Accent:        "#88c0d0",
			Success:       "#a3be8c",
			Warning:       "#ebcb8b",
			Danger:        "#bf616a",
			Orange:        "#d08770",
			Cyan:          "#8fbcbb",
			Purple:        "#b48ead",
			DiffAdd:       "#a3be8c",
			DiffAddBg:     "#1f3327",
			DiffDel:       "#bf616a",
			DiffDelBg:     "#362025",
			DiffHunk:      "#88c0d0",
			DiffHunkBg:    "#222f3d",
			BranchBadgeBg: "#324034",
			BranchBadgeFg: "#a3be8c",
			RemoteBadgeBg: "#3f3646",
			RemoteBadgeFg: "#b48ead",
			TagBadgeBg:    "#474031",
			TagBadgeFg:    "#ebcb8b",
			GraphColors:   [8]string{"#ebcb8b", "#88c0d0", "#b48ead", "#a3be8c", "#d08770", "#81a1c1", "#bf616a", "#8fbcbb"},
		},
		{
			Name:          "gruvbox-dark",
			DisplayName:   "Gruvbox Dark",
			Bg:            "#282828",
			SidebarBg:     "#1d2021",
			HeaderBg:      "#32302f",
			TabBarBg:      "#1d2021",
			ButtonBg:      "#504945",
			ButtonFg:      "#fbf1c7",
			TabInactiveBg: "#443e3a",
			Border:        "#504945",
			FocusBorder:   "#fabd2f",
			Text:          "#ebdbb2",
			BrightText:    "#fbf1c7",
			MutedText:     "#a89984",
			DimText:       "#7c6f64",
			SelectionBg:   "#458588",
			SelectionDim:  "#3c3836",
			SelectionFg:   "#fbf1c7",
			Accent:        "#83a598",
			Success:       "#b8bb26",
			Warning:       "#fabd2f",
			Danger:        "#fb4934",
			Orange:        "#fe8019",
			Cyan:          "#8ec07c",
			Purple:        "#d3869b",
			DiffAdd:       "#b8bb26",
			DiffAddBg:     "#24331f",
			DiffDel:       "#fb4934",
			DiffDelBg:     "#381f1e",
			DiffHunk:      "#83a598",
			DiffHunkBg:    "#222d33",
			BranchBadgeBg: "#343b22",
			BranchBadgeFg: "#b8bb26",
			RemoteBadgeBg: "#422d37",
			RemoteBadgeFg: "#d3869b",
			TagBadgeBg:    "#4a3b1f",
			TagBadgeFg:    "#fabd2f",
			GraphColors:   [8]string{"#fabd2f", "#83a598", "#d3869b", "#b8bb26", "#fe8019", "#8ec07c", "#fb4934", "#d79921"},
		},
	}
}

// LoadThemes returns all built-in themes merged with any custom JSON themes
// found in config.ThemesDir() (~/.config/sparklegit/themes/*.json).
func LoadThemes() []Theme {
	themes := BuiltinThemes()
	indexByName := make(map[string]int, len(themes))
	for i, t := range themes {
		indexByName[strings.ToLower(t.Name)] = i
	}

	dir, err := config.ThemesDir()
	if err != nil {
		return themes
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return themes
	}

	var custom []Theme
	base := themes[0]
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		t := base
		t.Name = strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		t.DisplayName = t.Name
		if err := json.Unmarshal(data, &t); err != nil {
			continue
		}
		if strings.TrimSpace(t.Name) == "" {
			t.Name = strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		}
		if strings.TrimSpace(t.DisplayName) == "" {
			t.DisplayName = t.Name
		}
		custom = append(custom, t)
	}

	sort.Slice(custom, func(i, j int) bool {
		return strings.ToLower(custom[i].Name) < strings.ToLower(custom[j].Name)
	})

	for _, ct := range custom {
		key := strings.ToLower(ct.Name)
		if idx, exists := indexByName[key]; exists {
			themes[idx] = ct
		} else {
			indexByName[key] = len(themes)
			themes = append(themes, ct)
		}
	}
	return themes
}

// isLightHex reports whether a #RRGGBB hex color has perceived luminance > 0.5.
func isLightHex(hexColor string) bool {
	s := strings.TrimSpace(hexColor)
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	r, err1 := strconv.ParseUint(s[1:3], 16, 8)
	g, err2 := strconv.ParseUint(s[3:5], 16, 8)
	b, err3 := strconv.ParseUint(s[5:7], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255.0
	return lum > 0.5
}

// IsLightTheme reports whether the named theme has a light background (luminance > 0.5).
func IsLightTheme(name string) bool {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return false
	}
	for _, t := range LoadThemes() {
		if strings.ToLower(t.Name) == target || strings.ToLower(t.DisplayName) == target {
			return isLightHex(t.Bg)
		}
	}
	return false
}

// BuildStyles constructs a complete Styles bundle from a Theme using the current TransparentMode.
func BuildStyles(t Theme) Styles {
	return BuildStylesWithMode(t, TransparentMode)
}

// BuildStylesWithMode constructs a complete Styles bundle from a Theme.
// When transparent is true, surface backgrounds are omitted so the terminal background shines through.
func BuildStylesWithMode(t Theme, transparent bool) Styles {
	bg := lipgloss.Color(t.Bg)
	sidebarBg := lipgloss.Color(t.SidebarBg)
	headerBg := lipgloss.Color(t.HeaderBg)
	tabBarBg := lipgloss.Color(t.TabBarBg)
	btnBg := lipgloss.Color(t.ButtonBg)
	btnFg := lipgloss.Color(t.ButtonFg)
	if strings.TrimSpace(t.ButtonFg) == "" {
		btnFg = lipgloss.Color(t.BrightText)
	}
	tabInactiveBg := lipgloss.Color(t.TabInactiveBg)
	if strings.TrimSpace(t.TabInactiveBg) == "" {
		tabInactiveBg = btnBg
	}
	selBg := lipgloss.Color(t.SelectionBg)
	selDim := lipgloss.Color(t.SelectionDim)
	selFg := lipgloss.Color(t.SelectionFg)
	text := lipgloss.Color(t.Text)
	bright := lipgloss.Color(t.BrightText)
	muted := lipgloss.Color(t.MutedText)
	dim := lipgloss.Color(t.DimText)
	accent := lipgloss.Color(t.Accent)
	success := lipgloss.Color(t.Success)
	warning := lipgloss.Color(t.Warning)
	danger := lipgloss.Color(t.Danger)

	surf := func(st lipgloss.Style, c lipgloss.Color) lipgloss.Style {
		if transparent {
			return st
		}
		return st.Background(c)
	}

	diffAddSt := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.DiffAdd)).
		Background(lipgloss.Color(t.DiffAddBg))
	diffDelSt := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.DiffDel)).
		Background(lipgloss.Color(t.DiffDelBg))
	diffHunkBg := t.DiffHunkBg
	if strings.TrimSpace(diffHunkBg) == "" {
		diffHunkBg = t.SelectionDim
	}
	diffHunkSt := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.DiffHunk)).
		Background(lipgloss.Color(diffHunkBg)).
		Bold(true)

	return Styles{
		Toolbar: surf(lipgloss.NewStyle().Foreground(text), headerBg),
		ToolbarBtn: lipgloss.NewStyle().
			Background(btnBg).
			Foreground(btnFg).
			Padding(0, 1),
		ToolbarBtnAccent: lipgloss.NewStyle().
			Background(selBg).
			Foreground(selFg).
			Bold(true).
			Padding(0, 1),
		ToolbarTitle: surf(lipgloss.NewStyle().Foreground(bright).Bold(true), headerBg),
		ToolbarMuted: surf(lipgloss.NewStyle().Foreground(muted), headerBg),
		TabBar:       surf(lipgloss.NewStyle().Foreground(muted), tabBarBg),
		TabActive: lipgloss.NewStyle().
			Background(selDim).
			Foreground(bright).
			Bold(true).
			Padding(0, 1),
		TabInactive: lipgloss.NewStyle().
			Background(tabInactiveBg).
			Foreground(muted).
			Padding(0, 1),
		TabAdd: lipgloss.NewStyle().
			Background(btnBg).
			Foreground(accent).
			Bold(true).
			Padding(0, 1),
		Sidebar:           surf(lipgloss.NewStyle().Foreground(text), sidebarBg),
		SidebarHeader:     surf(lipgloss.NewStyle().Foreground(bright).Bold(true), sidebarBg),
		SidebarSection:    surf(lipgloss.NewStyle().Foreground(muted).Bold(true), sidebarBg),
		SidebarItem:       surf(lipgloss.NewStyle().Foreground(text), sidebarBg),
		SidebarItemSel:    lipgloss.NewStyle().Background(selDim).Foreground(bright).Bold(true),
		SidebarItemActive: lipgloss.NewStyle().Foreground(bright).Bold(true),
		PanelHeader:       surf(lipgloss.NewStyle().Foreground(bright).Bold(true), headerBg),
		PanelTabActive: lipgloss.NewStyle().
			Background(selDim).
			Foreground(bright).
			Bold(true).
			Padding(0, 1),
		PanelTabInactive: surf(lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 1), bg),
		RowSelected: lipgloss.NewStyle().
			Background(selDim).
			Foreground(bright),
		RowNormal: surf(lipgloss.NewStyle().Foreground(text), bg),
		Muted:     lipgloss.NewStyle().Foreground(muted),
		Dim:       lipgloss.NewStyle().Foreground(dim),
		Bright:    lipgloss.NewStyle().Foreground(bright),
		BadgeHead: lipgloss.NewStyle().
			Background(selBg).
			Foreground(selFg).
			Bold(true),
		BadgeBranch: lipgloss.NewStyle().
			Background(lipgloss.Color(t.BranchBadgeBg)).
			Foreground(lipgloss.Color(t.BranchBadgeFg)),
		BadgeRemote: lipgloss.NewStyle().
			Background(lipgloss.Color(t.RemoteBadgeBg)).
			Foreground(lipgloss.Color(t.RemoteBadgeFg)),
		BadgeTag: lipgloss.NewStyle().
			Background(lipgloss.Color(t.TagBadgeBg)).
			Foreground(lipgloss.Color(t.TagBadgeFg)),
		DiffAdd:    diffAddSt,
		DiffDel:    diffDelSt,
		DiffHunk:   diffHunkSt,
		DiffHeader: lipgloss.NewStyle().Foreground(warning).Bold(true),
		StatusBar:  surf(lipgloss.NewStyle().Foreground(muted), headerBg),
		StatusOK:   surf(lipgloss.NewStyle().Foreground(success).Bold(true), headerBg),
		StatusErr:  surf(lipgloss.NewStyle().Foreground(danger).Bold(true), headerBg),
		ModalBox: surf(
			lipgloss.NewStyle().
				Foreground(text).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(t.FocusBorder)).
				Padding(1, 2),
			sidebarBg,
		),
		ModalTitle: lipgloss.NewStyle().Foreground(bright).Bold(true),
		KeyHint:    lipgloss.NewStyle().Background(btnBg).Foreground(accent).Bold(true),
	}
}

// Active palette and style variables synchronized by applyThemeGlobals.
var (
	TransparentMode = true
	CurrentTheme    Theme

	ColorBg            lipgloss.Color
	ColorSidebarBg     lipgloss.Color
	ColorPanelHeaderBg lipgloss.Color
	ColorTabBarBg      lipgloss.Color
	ColorTabActiveBg   lipgloss.Color
	ColorBorder        lipgloss.Color
	ColorBorderActive  lipgloss.Color
	ColorSelectionBg   lipgloss.Color
	ColorSelectionDim  lipgloss.Color
	ColorSelectionFg   lipgloss.Color
	ColorButtonBg      lipgloss.Color
	ColorButtonFg      lipgloss.Color
	ColorTabInactiveBg lipgloss.Color
	ColorText          lipgloss.Color
	ColorTextBright    lipgloss.Color
	ColorTextMuted     lipgloss.Color
	ColorTextDim       lipgloss.Color

	ColorGreen  lipgloss.Color
	ColorRed    lipgloss.Color
	ColorYellow lipgloss.Color
	ColorOrange lipgloss.Color
	ColorCyan   lipgloss.Color
	ColorBlue   lipgloss.Color
	ColorPurple lipgloss.Color

	ColorDiffAddBg     lipgloss.Color
	ColorDiffDelBg     lipgloss.Color
	ColorDiffHunkBg    lipgloss.Color
	ColorBadgeRemoteBg lipgloss.Color
	ColorBadgeTagBg    lipgloss.Color
	ColorBadgeTagFg    lipgloss.Color

	GraphLaneColors []lipgloss.Color

	StyleToolbar             lipgloss.Style
	StyleToolbarBtn          lipgloss.Style
	StyleToolbarBtnAccent    lipgloss.Style
	StyleToolbarTitle        lipgloss.Style
	StyleToolbarMuted        lipgloss.Style
	StyleTabBar              lipgloss.Style
	StyleTabActive           lipgloss.Style
	StyleTabInactive         lipgloss.Style
	StyleTabAdd              lipgloss.Style
	StyleSidebar             lipgloss.Style
	StyleSidebarHeader       lipgloss.Style
	StyleSidebarSection      lipgloss.Style
	StyleSidebarItem         lipgloss.Style
	StyleSidebarItemSelected lipgloss.Style
	StyleSidebarItemActive   lipgloss.Style
	StylePanelHeader         lipgloss.Style
	StylePanelTabActive      lipgloss.Style
	StylePanelTabInactive    lipgloss.Style
	StyleRowSelected         lipgloss.Style
	StyleRowNormal           lipgloss.Style
	StyleMuted               lipgloss.Style
	StyleDim                 lipgloss.Style
	StyleBright              lipgloss.Style
	StyleBadgeHead           lipgloss.Style
	StyleBadgeBranch         lipgloss.Style
	StyleBadgeRemote         lipgloss.Style
	StyleBadgeTag            lipgloss.Style
	StyleDiffAdd             lipgloss.Style
	StyleDiffDel             lipgloss.Style
	StyleDiffHunk            lipgloss.Style
	StyleDiffHeader          lipgloss.Style
	StyleStatusBar           lipgloss.Style
	StyleStatusOK            lipgloss.Style
	StyleStatusErr           lipgloss.Style
	StyleModalBox            lipgloss.Style
	StyleModalTitle          lipgloss.Style
	StyleKeyHint             lipgloss.Style
)

func init() {
	def := BuiltinThemes()[0]
	applyThemeGlobals(def, BuildStylesWithMode(def, TransparentMode), TransparentMode)
}

func applyThemeGlobals(t Theme, s Styles, transparent bool) {
	TransparentMode = transparent
	CurrentTheme = t

	ColorBg = lipgloss.Color(t.Bg)
	ColorSidebarBg = lipgloss.Color(t.SidebarBg)
	ColorPanelHeaderBg = lipgloss.Color(t.HeaderBg)
	ColorTabBarBg = lipgloss.Color(t.TabBarBg)
	ColorTabActiveBg = lipgloss.Color(t.Bg)
	ColorBorder = lipgloss.Color(t.Border)
	ColorBorderActive = lipgloss.Color(t.FocusBorder)
	ColorSelectionBg = lipgloss.Color(t.SelectionBg)
	ColorSelectionDim = lipgloss.Color(t.SelectionDim)
	ColorSelectionFg = lipgloss.Color(t.SelectionFg)
	ColorButtonBg = lipgloss.Color(t.ButtonBg)
	if strings.TrimSpace(t.ButtonFg) != "" {
		ColorButtonFg = lipgloss.Color(t.ButtonFg)
	} else {
		ColorButtonFg = lipgloss.Color(t.BrightText)
	}
	if strings.TrimSpace(t.TabInactiveBg) != "" {
		ColorTabInactiveBg = lipgloss.Color(t.TabInactiveBg)
	} else {
		ColorTabInactiveBg = ColorButtonBg
	}
	ColorText = lipgloss.Color(t.Text)
	ColorTextBright = lipgloss.Color(t.BrightText)
	ColorTextMuted = lipgloss.Color(t.MutedText)
	ColorTextDim = lipgloss.Color(t.DimText)

	ColorGreen = lipgloss.Color(t.Success)
	ColorRed = lipgloss.Color(t.Danger)
	ColorYellow = lipgloss.Color(t.Warning)
	ColorOrange = lipgloss.Color(t.Orange)
	ColorCyan = lipgloss.Color(t.Cyan)
	ColorBlue = lipgloss.Color(t.Accent)
	ColorPurple = lipgloss.Color(t.Purple)

	ColorDiffAddBg = lipgloss.Color(t.DiffAddBg)
	ColorDiffDelBg = lipgloss.Color(t.DiffDelBg)
	if strings.TrimSpace(t.DiffHunkBg) != "" {
		ColorDiffHunkBg = lipgloss.Color(t.DiffHunkBg)
	} else {
		ColorDiffHunkBg = ColorSelectionDim
	}
	if strings.TrimSpace(t.RemoteBadgeBg) != "" {
		ColorBadgeRemoteBg = lipgloss.Color(t.RemoteBadgeBg)
	} else {
		ColorBadgeRemoteBg = ColorButtonBg
	}
	if strings.TrimSpace(t.TagBadgeBg) != "" {
		ColorBadgeTagBg = lipgloss.Color(t.TagBadgeBg)
	} else {
		ColorBadgeTagBg = ColorButtonBg
	}
	if strings.TrimSpace(t.TagBadgeFg) != "" {
		ColorBadgeTagFg = lipgloss.Color(t.TagBadgeFg)
	} else {
		ColorBadgeTagFg = ColorYellow
	}

	GraphLaneColors = make([]lipgloss.Color, len(t.GraphColors))
	for i, c := range t.GraphColors {
		GraphLaneColors[i] = lipgloss.Color(c)
	}

	StyleToolbar = s.Toolbar
	StyleToolbarBtn = s.ToolbarBtn
	StyleToolbarBtnAccent = s.ToolbarBtnAccent
	StyleToolbarTitle = s.ToolbarTitle
	StyleToolbarMuted = s.ToolbarMuted
	StyleTabBar = s.TabBar
	StyleTabActive = s.TabActive
	StyleTabInactive = s.TabInactive
	StyleTabAdd = s.TabAdd
	StyleSidebar = s.Sidebar
	StyleSidebarHeader = s.SidebarHeader
	StyleSidebarSection = s.SidebarSection
	StyleSidebarItem = s.SidebarItem
	StyleSidebarItemSelected = s.SidebarItemSel
	StyleSidebarItemActive = s.SidebarItemActive
	StylePanelHeader = s.PanelHeader
	StylePanelTabActive = s.PanelTabActive
	StylePanelTabInactive = s.PanelTabInactive
	StyleRowSelected = s.RowSelected
	StyleRowNormal = s.RowNormal
	StyleMuted = s.Muted
	StyleDim = s.Dim
	StyleBright = s.Bright
	StyleBadgeHead = s.BadgeHead
	StyleBadgeBranch = s.BadgeBranch
	StyleBadgeRemote = s.BadgeRemote
	StyleBadgeTag = s.BadgeTag
	StyleDiffAdd = s.DiffAdd
	StyleDiffDel = s.DiffDel
	StyleDiffHunk = s.DiffHunk
	StyleDiffHeader = s.DiffHeader
	StyleStatusBar = s.StatusBar
	StyleStatusOK = s.StatusOK
	StyleStatusErr = s.StatusErr
	StyleModalBox = s.ModalBox
	StyleModalTitle = s.ModalTitle
	StyleKeyHint = s.KeyHint
}

// surfaceStyle returns a style with fg and optional surface bg (omitted in TransparentMode).
func surfaceStyle(fg, bg lipgloss.Color) lipgloss.Style {
	st := lipgloss.NewStyle().Foreground(fg)
	if !TransparentMode {
		st = st.Background(bg)
	}
	return st
}

// rowStyle returns a style for a normal or highlighted row.
// Selected rows always get SelectionBg; normal rows respect TransparentMode.
func rowStyle(fg, bg lipgloss.Color, selected bool) lipgloss.Style {
	st := lipgloss.NewStyle().Foreground(fg)
	if selected || !TransparentMode {
		st = st.Background(bg)
	}
	return st
}

// renderTitledBox draws a crisp rounded-border panel with an embedded top title:
// ╭─ Title ────────────── Right ─╮
// │  content ...                 │
// ╰──────────────────────────────╯
// Guarantees exact width and height and respects TransparentMode.
func renderTitledBox(title, rightTitle string, bodyLines []string, width, height int, focused bool, surfaceBg lipgloss.Color) string {
	if width < 4 || height < 2 {
		return ""
	}

	bColor := ColorBorder
	tColor := ColorTextMuted
	if focused {
		bColor = ColorBorderActive
		tColor = ColorBlue
	}
	bStyle := lipgloss.NewStyle().Foreground(bColor)
	tStyle := lipgloss.NewStyle().Foreground(tColor).Bold(focused)
	if !TransparentMode {
		bStyle = bStyle.Background(surfaceBg)
		tStyle = tStyle.Background(surfaceBg)
	}

	innerW := width - 2
	innerH := height - 2

	// Top border: ╭─ Title ─── Right ─╮
	var top strings.Builder
	top.WriteString(bStyle.Render("╭"))
	used := 0
	if title != "" {
		maxT := innerW - 4
		if maxT < 1 {
			maxT = 1
		}
		tTxt := " " + truncateText(title, maxT) + " "
		top.WriteString(bStyle.Render("─"))
		top.WriteString(tStyle.Render(tTxt))
		used += 1 + runewidth.StringWidth(tTxt)
	}
	rightPart := ""
	rightW := 0
	if rightTitle != "" && innerW-used > 8 {
		rt := " " + truncateText(rightTitle, innerW-used-4) + " "
		rightPart = surfaceStyle(ColorTextMuted, surfaceBg).Render(rt) + bStyle.Render("─")
		rightW = runewidth.StringWidth(rt) + 1
	}
	fillW := innerW - used - rightW
	if fillW < 0 {
		fillW = 0
	}
	top.WriteString(bStyle.Render(strings.Repeat("─", fillW)))
	if rightPart != "" {
		top.WriteString(rightPart)
	}
	top.WriteString(bStyle.Render("╮"))

	out := make([]string, 0, height)
	out = append(out, top.String())

	leftBar := bStyle.Render("│")
	rightBar := bStyle.Render("│")
	emptyInner := padSurface("", innerW, surfaceBg)

	for i := 0; i < innerH; i++ {
		if i < len(bodyLines) {
			out = append(out, leftBar+padSurface(bodyLines[i], innerW, surfaceBg)+rightBar)
		} else {
			out = append(out, leftBar+emptyInner+rightBar)
		}
	}

	bottom := bStyle.Render("╰" + strings.Repeat("─", max(0, innerW)) + "╯")
	out = append(out, bottom)

	return strings.Join(out[:height], "\n")
}

// renderPaneHeader renders a clean single-line header for borderless workspace panes.
func renderPaneHeader(title, rightHint string, width int, focused bool, bg lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	tColor := ColorTextBright
	if focused {
		tColor = ColorBlue
	}
	leftStr := surfaceStyle(tColor, bg).Bold(true).Render("  " + truncateText(title, max(4, width-4)))
	leftW := lipgloss.Width(leftStr)
	if rightHint != "" && width-leftW > 10 {
		availR := width - leftW - 4
		rightStr := surfaceStyle(ColorTextDim, bg).Render(truncateText(rightHint, availR) + "  ")
		gap := width - leftW - lipgloss.Width(rightStr)
		if gap >= 2 {
			return leftStr + surfaceStyle(ColorText, bg).Render(strings.Repeat(" ", gap)) + rightStr
		}
	}
	return padSurface(leftStr, width, bg)
}

// joinPaneLines normalizes lines to exact height and width for borderless workspace panes.
func joinPaneLines(lines []string, width, height int, bg lipgloss.Color) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	out := make([]string, 0, height)
	for i := 0; i < height; i++ {
		if i < len(lines) {
			out = append(out, padSurface(lines[i], width, bg))
		} else {
			out = append(out, padSurface("", width, bg))
		}
	}
	return strings.Join(out, "\n")
}

// renderScrollbar returns a slice of length height containing a thick 1-column vertical scrollbar on ColorBg.
func renderScrollbar(height, total, offset, visible int) []string {
	return renderScrollbarOn(height, total, offset, visible, ColorBg)
}

// renderScrollbarOn renders a thick 1-column vertical scrollbar (█ on ░) using surface background bg.
func renderScrollbarOn(height, total, offset, visible int, bg lipgloss.Color) []string {
	return renderScrollbarStyled(height, total, offset, visible, bg, "░", "█")
}

// renderThinScrollbarOn renders a compact 1-column vertical scrollbar (┃ on ┆) for narrow sidebars.
func renderThinScrollbarOn(height, total, offset, visible int, bg lipgloss.Color) []string {
	return renderScrollbarStyled(height, total, offset, visible, bg, "┆", "┃")
}

func renderScrollbarStyled(height, total, offset, visible int, bg lipgloss.Color, trackGlyph, thumbGlyph string) []string {
	out := make([]string, height)
	if height <= 0 {
		return out
	}
	if total <= visible || visible <= 0 {
		blank := surfaceStyle(ColorText, bg).Render(" ")
		for i := range out {
			out[i] = blank
		}
		return out
	}

	thumbH := (height * visible) / total
	if thumbH < 1 {
		thumbH = 1
	}
	if thumbH > height {
		thumbH = height
	}

	maxOff := total - visible
	if maxOff < 1 {
		maxOff = 1
	}
	clampedOff := clamp(offset, 0, maxOff)
	trackTravel := height - thumbH
	thumbStart := 0
	if trackTravel > 0 {
		thumbStart = (clampedOff * trackTravel) / maxOff
	}
	thumbEnd := thumbStart + thumbH

	trackChar := surfaceStyle(ColorBorder, bg).Render(trackGlyph)
	thumbChar := surfaceStyle(ColorBlue, bg).Bold(true).Render(thumbGlyph)

	for i := 0; i < height; i++ {
		if i >= thumbStart && i < thumbEnd {
			out[i] = thumbChar
		} else {
			out[i] = trackChar
		}
	}
	return out
}

// authorInitials returns a fixed 2-display-column initial string for an author name.
func authorInitials(name string) string {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	if s == "" {
		return "? "
	}
	isSep := func(r rune) bool {
		return unicode.IsSpace(r) || r == '-' || r == '.' || r == '_' || r == '/' || r == ',' || r == ':'
	}
	isCombiningOrZero := func(r rune) bool {
		return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Mc, r) || runewidth.RuneWidth(r) == 0
	}

	var words [][]rune
	var cur []rune
	for _, r := range s {
		if isSep(r) {
			if len(cur) > 0 {
				words = append(words, cur)
				cur = nil
			}
			continue
		}
		if isCombiningOrZero(r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSymbol(r) {
			cur = append(cur, r)
		}
	}
	if len(cur) > 0 {
		words = append(words, cur)
	}
	if len(words) == 0 {
		for _, r := range s {
			if !unicode.IsSpace(r) && !isCombiningOrZero(r) {
				if runewidth.RuneWidth(r) >= 2 {
					return string(r)
				}
				return string(unicode.ToUpper(r)) + " "
			}
		}
		return "? "
	}
	first := words[0][0]
	if runewidth.RuneWidth(first) >= 2 {
		return string(first)
	}
	if len(words) >= 2 {
		second := words[1][0]
		if runewidth.RuneWidth(second) >= 2 {
			return string(unicode.ToUpper(first)) + " "
		}
		return string([]rune{unicode.ToUpper(first), unicode.ToUpper(second)})
	}
	if len(words[0]) >= 2 {
		second := words[0][1]
		if runewidth.RuneWidth(second) >= 2 {
			return string(unicode.ToUpper(first)) + " "
		}
		return string([]rune{unicode.ToUpper(first), unicode.ToUpper(second)})
	}
	return string(unicode.ToUpper(first)) + " "
}

func renderAuthorBadge(name string) string {
	init := authorInitials(name)
	clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	var h uint32 = 2166136261
	for i := 0; i < len(clean); i++ {
		h ^= uint32(clean[i])
		h *= 16777619
	}
	fg := ColorBlue
	if len(GraphLaneColors) > 0 {
		fg = GraphLaneColors[int(h%uint32(len(GraphLaneColors)))]
	}
	return lipgloss.NewStyle().
		Background(ColorButtonBg).
		Foreground(fg).
		Render(" " + init + " ")
}

// padSurface pads an ANSI-styled string to exact visual width using transparent spaces in TransparentMode,
// or bg-colored spaces in opaque mode (healing any internal resets or unstyled spans).
func padSurface(s string, width int, bg lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = lipgloss.NewStyle().MaxWidth(width).Render(s)
		w = lipgloss.Width(s)
	}
	if !TransparentMode && s != "" {
		s = paintSolidBg(s, bg)
	}
	if w >= width {
		return s
	}
	spaces := strings.Repeat(" ", width-w)
	if TransparentMode {
		return s + spaces
	}
	return s + lipgloss.NewStyle().Background(bg).Render(spaces)
}

// padStyledRight pads an ANSI-styled string to exact visual width with an explicit background color.
func padStyledRight(s string, width int, bg lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = lipgloss.NewStyle().MaxWidth(width).Render(s)
		w = lipgloss.Width(s)
	}
	if s != "" {
		s = paintSolidBg(s, bg)
	}
	if w >= width {
		return s
	}
	pad := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", width-w))
	return s + pad
}

// padRowRight pads a row to exact width: uses explicit bg if selected or opaque, plain spaces if transparent & unselected.
func padRowRight(s string, width int, bg lipgloss.Color, selected bool) string {
	if selected {
		return padStyledRight(s, width, bg)
	}
	return padSurface(s, width, bg)
}

// bgANSIPrefix returns the ANSI SGR background escape prefix for bg.
func bgANSIPrefix(bg lipgloss.Color) string {
	probe := lipgloss.NewStyle().Background(bg).Render("X")
	if idx := strings.Index(probe, "X"); idx > 0 {
		return probe[:idx]
	}
	s := strings.TrimSpace(string(bg))
	if len(s) == 7 && s[0] == '#' {
		if r, err1 := strconv.ParseUint(s[1:3], 16, 8); err1 == nil {
			if g, err2 := strconv.ParseUint(s[3:5], 16, 8); err2 == nil {
				if b, err3 := strconv.ParseUint(s[5:7], 16, 8); err3 == nil {
					return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
				}
			}
		}
	}
	return ""
}

// paintSolidBg re-applies bg before leading text and after every ANSI reset inside s
// so internal padding or reset sequences never bleed terminal bg.
func paintSolidBg(s string, bg lipgloss.Color) string {
	if s == "" {
		return ""
	}
	bgANSI := bgANSIPrefix(bg)
	if bgANSI == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	var out strings.Builder
	for li, line := range lines {
		if li > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(bgANSI)
		i := 0
		for i < len(line) {
			if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
				j := i + 2
				for j < len(line) && ((line[j] >= '0' && line[j] <= '9') || line[j] == ';') {
					j++
				}
				if j < len(line) && line[j] == 'm' {
					seq := line[i : j+1]
					params := line[i+2 : j]
					out.WriteString(seq)
					if sgrResetsBg(params) && j+1 < len(line) {
						out.WriteString(bgANSI)
					}
					i = j + 1
					continue
				}
			}
			out.WriteByte(line[i])
			i++
		}
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

func sgrResetsBg(params string) bool {
	if params == "" {
		return true
	}
	resets := false
	parts := strings.Split(params, ";")
	for k := 0; k < len(parts); k++ {
		p := parts[k]
		switch p {
		case "", "0", "49":
			resets = true
		case "38":
			if k+1 < len(parts) {
				if parts[k+1] == "2" {
					k += 4
				} else if parts[k+1] == "5" {
					k += 2
				}
			}
		case "48":
			resets = false
			if k+1 < len(parts) {
				if parts[k+1] == "2" {
					k += 4
				} else if parts[k+1] == "5" {
					k += 2
				}
			}
		case "40", "41", "42", "43", "44", "45", "46", "47",
			"100", "101", "102", "103", "104", "105", "106", "107":
			resets = false
		}
	}
	return resets
}

// paintOpaqueBg paints s with solid bg when TransparentMode is false; in TransparentMode
// it returns s unchanged.
func paintOpaqueBg(s string, bg lipgloss.Color) string {
	if TransparentMode {
		return s
	}
	return paintSolidBg(s, bg)
}

func laneColor(lane int) lipgloss.Color {
	if len(GraphLaneColors) == 0 {
		return ColorYellow
	}
	if lane < 0 {
		lane = -lane
	}
	return GraphLaneColors[lane%len(GraphLaneColors)]
}

func statusBadgeStyle(code string) lipgloss.Style {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "A", "?":
		return lipgloss.NewStyle().Foreground(ColorGreen).Bold(true)
	case "D":
		return lipgloss.NewStyle().Foreground(ColorRed).Bold(true)
	case "R", "C":
		return lipgloss.NewStyle().Foreground(ColorCyan).Bold(true)
	case "U":
		return lipgloss.NewStyle().Foreground(ColorOrange).Bold(true)
	default:
		return lipgloss.NewStyle().Foreground(ColorYellow).Bold(true)
	}
}

func renderCIBadge(status string) string {
	switch strings.ToLower(status) {
	case "success":
		return lipgloss.NewStyle().Background(ColorDiffAddBg).Foreground(ColorGreen).Bold(true).Render(" ✓ ")
	case "failure", "error":
		return lipgloss.NewStyle().Background(ColorDiffDelBg).Foreground(ColorRed).Bold(true).Render(" ✗ ")
	case "pending", "in_progress", "queued":
		return lipgloss.NewStyle().Background(ColorBadgeTagBg).Foreground(ColorYellow).Bold(true).Render(" ● ")
	default:
		return ""
	}
}

func ciIndicator(state string, bg lipgloss.Color, isSel bool) string {
	switch strings.ToLower(state) {
	case "success":
		return rowStyle(ColorGreen, bg, isSel).Bold(true).Render("✓")
	case "failure", "error":
		return rowStyle(ColorRed, bg, isSel).Bold(true).Render("✗")
	case "pending", "in_progress", "queued":
		return rowStyle(ColorYellow, bg, isSel).Bold(true).Render("●")
	default:
		return rowStyle(ColorText, bg, isSel).Render(" ")
	}
}

func clamp(v, minV, maxV int) int {
	if maxV < minV {
		return minV
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

// truncateText truncates s so its terminal display width does not exceed maxWidth.
// Safely handles Korean/CJK double-width runes.
func truncateText(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	return runewidth.Truncate(s, maxWidth, "…")
}

// padRight truncates or right-pads s with spaces to exact display width.
func padRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	t := truncateText(s, width)
	w := runewidth.StringWidth(t)
	if w < width {
		return t + strings.Repeat(" ", width-w)
	}
	return t
}

// padLeft truncates or left-pads s with spaces to exact display width.
func padLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	t := truncateText(s, width)
	w := runewidth.StringWidth(t)
	if w < width {
		return strings.Repeat(" ", width-w) + t
	}
	return t
}

func appendUniqueKeys(b *key.Binding, extra ...string) {
	existing := b.Keys()
	seen := make(map[string]bool, len(existing)+len(extra))
	merged := make([]string, 0, len(existing)+len(extra))
	for _, k := range existing {
		if !seen[k] {
			seen[k] = true
			merged = append(merged, k)
		}
	}
	for _, k := range extra {
		if !seen[k] {
			seen[k] = true
			merged = append(merged, k)
		}
	}
	b.SetKeys(merged...)
}

func newUnifiedTextInput() textinput.Model {
	ti := textinput.New()
	appendUniqueKeys(&ti.KeyMap.DeleteBeforeCursor, "ctrl+u", "ctrl+backspace")
	appendUniqueKeys(&ti.KeyMap.DeleteWordBackward, "ctrl+w", "alt+backspace")
	appendUniqueKeys(&ti.KeyMap.DeleteAfterCursor, "ctrl+k")
	return ti
}

func newUnifiedTextarea() textarea.Model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	appendUniqueKeys(&ta.KeyMap.DeleteBeforeCursor, "ctrl+u", "ctrl+backspace")
	appendUniqueKeys(&ta.KeyMap.DeleteWordBackward, "ctrl+w", "alt+backspace")
	appendUniqueKeys(&ta.KeyMap.DeleteAfterCursor, "ctrl+k")
	return ta
}

func setTextInputCursorFromCol(ti *textinput.Model, col int) {
	if ti == nil {
		return
	}
	val := ti.Value()
	if val == "" {
		ti.SetCursor(0)
		return
	}
	runes := []rune(val)
	startIdx := 0
	if ti.Width > 0 && runewidth.StringWidth(val) > ti.Width {
		viewStr := strings.TrimPrefix(ansi.Strip(ti.View()), ti.Prompt)
		viewTrim := strings.TrimRight(viewStr, " ")
		if viewTrim != "" {
			viewRunes := []rune(viewTrim)
			curPos := ti.Position()
			bestDist := len(runes) + 1
			for i := 0; i <= len(runes); i++ {
				if i+len(viewRunes) <= len(runes) && string(runes[i:i+len(viewRunes)]) == viewTrim {
					dist := 0
					if curPos < i {
						dist = i - curPos
					} else if curPos > i+len(viewRunes) {
						dist = curPos - (i + len(viewRunes))
					}
					if dist < bestDist {
						bestDist = dist
						startIdx = i
						if dist == 0 {
							break
						}
					}
				}
			}
		}
	}
	if col <= 0 {
		ti.SetCursor(startIdx)
		return
	}
	visW := 0
	pos := startIdx
	for pos < len(runes) {
		rw := runewidth.RuneWidth(runes[pos])
		if visW+rw/2 >= col {
			break
		}
		visW += rw
		pos++
	}
	ti.SetCursor(pos)
}

type textareaVisRow struct {
	logicalLine int
	softRow     int
	startRune   int
	runes       []rune
}

func wrapTextareaLineForCursor(line string, width int) []textareaVisRow {
	runes := []rune(line)
	if width <= 0 || len(runes) == 0 {
		return []textareaVisRow{{softRow: 0, startRune: 0, runes: runes}}
	}
	var (
		rows      []textareaVisRow
		cur       []rune
		curStart  int
		word      []rune
		wordStart int
		spaces    int
	)
	flush := func() {
		if len(cur) > 0 || len(rows) == 0 {
			rows = append(rows, textareaVisRow{
				softRow:   len(rows),
				startRune: curStart,
				runes:     cur,
			})
		}
	}
	_ = flush
	// Match bubbles/textarea wrap(): word + trailing spaces wrap when width is exceeded.
	cur = nil
	curStart = 0
	word = nil
	wordStart = 0
	for idx, r := range runes {
		if unicode.IsSpace(r) {
			spaces++
		} else {
			if len(word) == 0 {
				wordStart = idx
			}
			word = append(word, r)
		}
		if spaces > 0 {
			curW := runewidth.StringWidth(string(cur))
			wordW := runewidth.StringWidth(string(word))
			if curW+wordW+spaces > width && len(cur) > 0 {
				rows = append(rows, textareaVisRow{softRow: len(rows), startRune: curStart, runes: cur})
				curStart = wordStart
				if len(word) == 0 {
					curStart = idx
				}
				cur = append([]rune{}, word...)
			} else {
				if len(cur) == 0 && len(word) > 0 {
					curStart = wordStart
				}
				cur = append(cur, word...)
			}
			for s := 0; s < spaces; s++ {
				cur = append(cur, ' ')
			}
			spaces = 0
			word = nil
		} else if len(word) > 0 {
			lastW := runewidth.RuneWidth(word[len(word)-1])
			wordW := runewidth.StringWidth(string(word))
			if wordW+lastW > width {
				if len(cur) > 0 {
					rows = append(rows, textareaVisRow{softRow: len(rows), startRune: curStart, runes: cur})
					cur = nil
					curStart = wordStart
				}
				cur = append(cur, word...)
				word = nil
			}
		}
	}
	if len(word) > 0 {
		curW := runewidth.StringWidth(string(cur))
		wordW := runewidth.StringWidth(string(word))
		if curW+wordW > width && len(cur) > 0 {
			rows = append(rows, textareaVisRow{softRow: len(rows), startRune: curStart, runes: cur})
			cur = append([]rune{}, word...)
			curStart = wordStart
		} else {
			cur = append(cur, word...)
		}
	}
	rows = append(rows, textareaVisRow{softRow: len(rows), startRune: curStart, runes: cur})
	return rows
}

func setTextareaCursorFromPos(ta *textarea.Model, relRow, relCol int) {
	if ta == nil {
		return
	}
	val := ta.Value()
	if val == "" {
		ta.SetCursor(0)
		return
	}
	logical := strings.Split(val, "\n")
	w := ta.Width()
	var visRows []textareaVisRow
	for li, line := range logical {
		wrapped := wrapTextareaLineForCursor(line, w)
		for _, wr := range wrapped {
			wr.logicalLine = li
			visRows = append(visRows, wr)
		}
	}
	if len(visRows) == 0 {
		ta.SetCursor(0)
		return
	}
	curLine := ta.Line()
	curInfo := ta.LineInfo()
	curVisRow := 0
	for i, vr := range visRows {
		if vr.logicalLine == curLine && vr.softRow == curInfo.RowOffset {
			curVisRow = i
			break
		}
		if vr.logicalLine == curLine {
			curVisRow = i
		}
	}

	h := max(1, ta.Height())
	yOffset := 0
	if len(visRows) > h {
		minY := max(0, curVisRow-h+1)
		maxY := min(curVisRow, len(visRows)-h)
		yOffset = minY
		rendered := strings.Split(ansi.Strip(ta.View()), "\n")
		if len(rendered) > 0 {
			topTrim := strings.TrimRight(strings.TrimPrefix(rendered[0], ta.Prompt), " ")
			for y := minY; y <= maxY; y++ {
				if strings.TrimRight(string(visRows[y].runes), " ") == topTrim {
					yOffset = y
					break
				}
			}
		}
	}

	rowClamped := clamp(relRow, 0, h-1)
	targetVisRow := clamp(yOffset+rowClamped, 0, len(visRows)-1)
	delta := targetVisRow - curVisRow
	for delta < 0 {
		ta.CursorUp()
		delta++
	}
	for delta > 0 {
		ta.CursorDown()
		delta--
	}

	target := visRows[targetVisRow]
	if relCol <= 0 {
		ta.SetCursor(target.startRune)
		return
	}
	visW := 0
	charOff := 0
	for charOff < len(target.runes) {
		rw := runewidth.RuneWidth(target.runes[charOff])
		if visW+rw/2 >= relCol {
			break
		}
		visW += rw
		charOff++
	}
	ta.SetCursor(target.startRune + charOff)
}

func centerStyledOnBg(styled string, width int, bg lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(styled)
	if w >= width {
		return padSurface(styled, width, bg)
	}
	padL := (width - w) / 2
	padR := width - w - padL
	return surfaceStyle(ColorText, bg).Render(strings.Repeat(" ", padL)) +
		styled +
		surfaceStyle(ColorText, bg).Render(strings.Repeat(" ", padR))
}

// renderEmptyState renders a vertically and horizontally centered empty state.
func renderEmptyState(width, height int, icon, title string, bg lipgloss.Color) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	lines := make([]string, height)
	for i := 0; i < height; i++ {
		lines[i] = padSurface("", width, bg)
	}
	icon = strings.TrimSpace(icon)
	rawTitle := strings.TrimSpace(title)
	var titleLines []string
	if rawTitle != "" {
		maxLineW := max(8, width-4)
		for _, ln := range wrapPlainLines(rawTitle, maxLineW) {
			ln = strings.TrimSpace(ln)
			if ln != "" {
				titleLines = append(titleLines, ln)
			}
		}
		if len(titleLines) == 0 {
			titleLines = []string{truncateText(rawTitle, maxLineW)}
		}
	}
	maxTitleRows := height
	if icon != "" && height >= 2 {
		maxTitleRows = height - 1
	}
	if len(titleLines) > maxTitleRows {
		titleLines = titleLines[:maxTitleRows]
	}

	iconStyled := surfaceStyle(ColorTextDim, bg).Render(icon)
	totalRows := len(titleLines)
	if icon != "" && (len(titleLines) == 0 || height >= 2) {
		totalRows++
	}
	startY := max(0, (height-totalRows)/2)
	row := startY
	if icon != "" && (len(titleLines) == 0 || height >= 2) {
		lines[row] = centerStyledOnBg(iconStyled, width, bg)
		row++
	}
	for _, tl := range titleLines {
		if row >= height {
			break
		}
		titleStyled := surfaceStyle(ColorTextMuted, bg).Render(tl)
		lines[row] = centerStyledOnBg(titleStyled, width, bg)
		row++
	}
	return lines
}

// renderCenteredSpinner renders a vertically and horizontally centered spinner frame on bg.
func renderCenteredSpinner(width, height int, spinView string, bg lipgloss.Color) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	spin := lipgloss.NewStyle().Foreground(ColorBlue).Render(spinView)
	if !TransparentMode {
		spin = paintSolidBg(lipgloss.NewStyle().Background(bg).Foreground(ColorBlue).Render(spinView), bg)
	}
	midY := height / 2
	out := make([]string, height)
	for i := 0; i < height; i++ {
		if i == midY {
			out[i] = centerStyledOnBg(spin, width, bg)
		} else {
			out[i] = padSurface("", width, bg)
		}
	}
	return out
}
