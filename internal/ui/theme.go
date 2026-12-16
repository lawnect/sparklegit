package ui

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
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
		{
			Name:          "catppuccin-macchiato",
			DisplayName:   "Catppuccin Macchiato",
			Bg:            "#24273a",
			SidebarBg:     "#1e2030",
			HeaderBg:      "#181926",
			TabBarBg:      "#1e2030",
			ButtonBg:      "#494d64",
			ButtonFg:      "#cad3f5",
			TabInactiveBg: "#3b3f54",
			Border:        "#494d64",
			FocusBorder:   "#8aadf4",
			Text:          "#cad3f5",
			BrightText:    "#ffffff",
			MutedText:     "#a5adcb",
			DimText:       "#6e738d",
			SelectionBg:   "#494d64",
			SelectionDim:  "#363a4f",
			SelectionFg:   "#ffffff",
			Accent:        "#8aadf4",
			Success:       "#a6da95",
			Warning:       "#eed49f",
			Danger:        "#ed8796",
			Orange:        "#f5a97f",
			Cyan:          "#8bd5ca",
			Purple:        "#c6a0f6",
			DiffAdd:       "#a6da95",
			DiffAddBg:     "#24382c",
			DiffDel:       "#ed8796",
			DiffDelBg:     "#3c2430",
			DiffHunk:      "#91d7e3",
			DiffHunkBg:    "#233346",
			BranchBadgeBg: "#2a4033",
			BranchBadgeFg: "#a6da95",
			RemoteBadgeBg: "#372f4f",
			RemoteBadgeFg: "#c6a0f6",
			TagBadgeBg:    "#443b2a",
			TagBadgeFg:    "#eed49f",
			GraphColors:   [8]string{"#eed49f", "#91d7e3", "#c6a0f6", "#a6da95", "#f5a97f", "#8aadf4", "#ed8796", "#f5bde6"},
		},
		{
			Name:          "catppuccin-frappe",
			DisplayName:   "Catppuccin Frappé",
			Bg:            "#303446",
			SidebarBg:     "#292c3c",
			HeaderBg:      "#232634",
			TabBarBg:      "#292c3c",
			ButtonBg:      "#51576d",
			ButtonFg:      "#c6d0f5",
			TabInactiveBg: "#464b60",
			Border:        "#51576d",
			FocusBorder:   "#8caaee",
			Text:          "#c6d0f5",
			BrightText:    "#ffffff",
			MutedText:     "#a5adce",
			DimText:       "#737994",
			SelectionBg:   "#51576d",
			SelectionDim:  "#414559",
			SelectionFg:   "#ffffff",
			Accent:        "#8caaee",
			Success:       "#a6d189",
			Warning:       "#e5c890",
			Danger:        "#e78284",
			Orange:        "#ef9f76",
			Cyan:          "#81c8be",
			Purple:        "#ca9ee6",
			DiffAdd:       "#a6d189",
			DiffAddBg:     "#2d4335",
			DiffDel:       "#e78284",
			DiffDelBg:     "#462c38",
			DiffHunk:      "#99d1db",
			DiffHunkBg:    "#2b3d52",
			BranchBadgeBg: "#334a3a",
			BranchBadgeFg: "#a6d189",
			RemoteBadgeBg: "#403857",
			RemoteBadgeFg: "#ca9ee6",
			TagBadgeBg:    "#4d4534",
			TagBadgeFg:    "#e5c890",
			GraphColors:   [8]string{"#e5c890", "#99d1db", "#ca9ee6", "#a6d189", "#ef9f76", "#8caaee", "#e78284", "#f4b8e4"},
		},
		{
			Name:          "catppuccin-latte",
			DisplayName:   "Catppuccin Latte",
			Bg:            "#eff1f5",
			SidebarBg:     "#e6e9ef",
			HeaderBg:      "#dce0e8",
			TabBarBg:      "#e6e9ef",
			ButtonBg:      "#ccd0da",
			ButtonFg:      "#4c4f69",
			TabInactiveBg: "#d5d9e2",
			Border:        "#bcc0cc",
			FocusBorder:   "#1e66f5",
			Text:          "#4c4f69",
			BrightText:    "#1e2030",
			MutedText:     "#6c6f85",
			DimText:       "#8c8fa1",
			SelectionBg:   "#1e66f5",
			SelectionDim:  "#ccd6eb",
			SelectionFg:   "#ffffff",
			Accent:        "#1e66f5",
			Success:       "#40a02b",
			Warning:       "#df8e1d",
			Danger:        "#d20f39",
			Orange:        "#fe640b",
			Cyan:          "#179299",
			Purple:        "#8839ef",
			DiffAdd:       "#2f8a1e",
			DiffAddBg:     "#d8edd8",
			DiffDel:       "#d20f39",
			DiffDelBg:     "#f4d7dd",
			DiffHunk:      "#0479b8",
			DiffHunkBg:    "#d4e6f5",
			BranchBadgeBg: "#d5ebd5",
			BranchBadgeFg: "#2f8a1e",
			RemoteBadgeBg: "#e7daf8",
			RemoteBadgeFg: "#8839ef",
			TagBadgeBg:    "#f5e5c4",
			TagBadgeFg:    "#9c6000",
			GraphColors:   [8]string{"#df8e1d", "#179299", "#8839ef", "#40a02b", "#fe640b", "#1e66f5", "#d20f39", "#ea76cb"},
		},
		{
			Name:          "one-dark-pro",
			DisplayName:   "One Dark Pro",
			Bg:            "#282c34",
			SidebarBg:     "#21252b",
			HeaderBg:      "#1c1f24",
			TabBarBg:      "#21252b",
			ButtonBg:      "#3b4048",
			ButtonFg:      "#abb2bf",
			TabInactiveBg: "#323741",
			Border:        "#3e4451",
			FocusBorder:   "#61afef",
			Text:          "#abb2bf",
			BrightText:    "#ffffff",
			MutedText:     "#828997",
			DimText:       "#636b78",
			SelectionBg:   "#3e4451",
			SelectionDim:  "#2c313c",
			SelectionFg:   "#ffffff",
			Accent:        "#61afef",
			Success:       "#98c379",
			Warning:       "#e5c07b",
			Danger:        "#e06c75",
			Orange:        "#d19a66",
			Cyan:          "#56b6c2",
			Purple:        "#c678dd",
			DiffAdd:       "#98c379",
			DiffAddBg:     "#253629",
			DiffDel:       "#e06c75",
			DiffDelBg:     "#3d252b",
			DiffHunk:      "#56b6c2",
			DiffHunkBg:    "#233342",
			BranchBadgeBg: "#2c4230",
			BranchBadgeFg: "#98c379",
			RemoteBadgeBg: "#3c2f48",
			RemoteBadgeFg: "#c678dd",
			TagBadgeBg:    "#453b28",
			TagBadgeFg:    "#e5c07b",
			GraphColors:   [8]string{"#e5c07b", "#56b6c2", "#c678dd", "#98c379", "#d19a66", "#61afef", "#e06c75", "#abb2bf"},
		},
		{
			Name:          "one-light",
			DisplayName:   "One Light",
			Bg:            "#fafafa",
			SidebarBg:     "#f0f0f1",
			HeaderBg:      "#e5e5e6",
			TabBarBg:      "#eaeaea",
			ButtonBg:      "#dbdbdc",
			ButtonFg:      "#23252c",
			TabInactiveBg: "#e3e3e5",
			Border:        "#c8c8cc",
			FocusBorder:   "#4078f2",
			Text:          "#383a42",
			BrightText:    "#181a1f",
			MutedText:     "#696c77",
			DimText:       "#90929a",
			SelectionBg:   "#4078f2",
			SelectionDim:  "#dce3f5",
			SelectionFg:   "#ffffff",
			Accent:        "#4078f2",
			Success:       "#50a14f",
			Warning:       "#c18401",
			Danger:        "#e45649",
			Orange:        "#986801",
			Cyan:          "#0184bc",
			Purple:        "#a626a4",
			DiffAdd:       "#3b873a",
			DiffAddBg:     "#e1f3e1",
			DiffDel:       "#cc382b",
			DiffDelBg:     "#fbe3e1",
			DiffHunk:      "#0184bc",
			DiffHunkBg:    "#dff1fa",
			BranchBadgeBg: "#daf0da",
			BranchBadgeFg: "#3b873a",
			RemoteBadgeBg: "#f3dff3",
			RemoteBadgeFg: "#a626a4",
			TagBadgeBg:    "#f7eccd",
			TagBadgeFg:    "#946300",
			GraphColors:   [8]string{"#c18401", "#0184bc", "#a626a4", "#50a14f", "#986801", "#4078f2", "#e45649", "#0997b3"},
		},
		{
			Name:          "github-dark",
			DisplayName:   "GitHub Dark",
			Bg:            "#0d1117",
			SidebarBg:     "#161b22",
			HeaderBg:      "#010409",
			TabBarBg:      "#161b22",
			ButtonBg:      "#21262d",
			ButtonFg:      "#f0f6fc",
			TabInactiveBg: "#1f242c",
			Border:        "#30363d",
			FocusBorder:   "#58a6ff",
			Text:          "#e6edf3",
			BrightText:    "#ffffff",
			MutedText:     "#8b949e",
			DimText:       "#6e7681",
			SelectionBg:   "#1f6feb",
			SelectionDim:  "#212936",
			SelectionFg:   "#ffffff",
			Accent:        "#58a6ff",
			Success:       "#3fb950",
			Warning:       "#d29922",
			Danger:        "#f85149",
			Orange:        "#db6d28",
			Cyan:          "#39c5cf",
			Purple:        "#bc8cff",
			DiffAdd:       "#3fb950",
			DiffAddBg:     "#122b1d",
			DiffDel:       "#f85149",
			DiffDelBg:     "#341619",
			DiffHunk:      "#58a6ff",
			DiffHunkBg:    "#15253a",
			BranchBadgeBg: "#193824",
			BranchBadgeFg: "#3fb950",
			RemoteBadgeBg: "#2c2345",
			RemoteBadgeFg: "#bc8cff",
			TagBadgeBg:    "#3a2d15",
			TagBadgeFg:    "#d29922",
			GraphColors:   [8]string{"#d29922", "#39c5cf", "#bc8cff", "#3fb950", "#db6d28", "#58a6ff", "#f85149", "#f778ba"},
		},
		{
			Name:          "github-light",
			DisplayName:   "GitHub Light",
			Bg:            "#ffffff",
			SidebarBg:     "#f6f8fa",
			HeaderBg:      "#eaeef2",
			TabBarBg:      "#f6f8fa",
			ButtonBg:      "#e6ebf1",
			ButtonFg:      "#1f2328",
			TabInactiveBg: "#eaeef2",
			Border:        "#d0d7de",
			FocusBorder:   "#0969da",
			Text:          "#1f2328",
			BrightText:    "#0d1117",
			MutedText:     "#656d76",
			DimText:       "#8c959f",
			SelectionBg:   "#0969da",
			SelectionDim:  "#ddf4ff",
			SelectionFg:   "#ffffff",
			Accent:        "#0969da",
			Success:       "#1a7f37",
			Warning:       "#9a6700",
			Danger:        "#cf222e",
			Orange:        "#bc4c00",
			Cyan:          "#1b7c83",
			Purple:        "#8250df",
			DiffAdd:       "#1a7f37",
			DiffAddBg:     "#dafbe1",
			DiffDel:       "#cf222e",
			DiffDelBg:     "#ffebe9",
			DiffHunk:      "#0969da",
			DiffHunkBg:    "#ddf4ff",
			BranchBadgeBg: "#dafbe1",
			BranchBadgeFg: "#1a7f37",
			RemoteBadgeBg: "#fbefff",
			RemoteBadgeFg: "#8250df",
			TagBadgeBg:    "#fff8c5",
			TagBadgeFg:    "#7d4e00",
			GraphColors:   [8]string{"#9a6700", "#1b7c83", "#8250df", "#1a7f37", "#bc4c00", "#0969da", "#cf222e", "#bf3989"},
		},
		{
			Name:          "solarized-dark",
			DisplayName:   "Solarized Dark",
			Bg:            "#002b36",
			SidebarBg:     "#073642",
			HeaderBg:      "#00212b",
			TabBarBg:      "#073642",
			ButtonBg:      "#0e4352",
			ButtonFg:      "#eee8d5",
			TabInactiveBg: "#0c3c49",
			Border:        "#165263",
			FocusBorder:   "#2aa198",
			Text:          "#93a1a1",
			BrightText:    "#fdf6e3",
			MutedText:     "#657b83",
			DimText:       "#586e75",
			SelectionBg:   "#268bd2",
			SelectionDim:  "#0b404e",
			SelectionFg:   "#fdf6e3",
			Accent:        "#268bd2",
			Success:       "#859900",
			Warning:       "#b58900",
			Danger:        "#dc322f",
			Orange:        "#cb4b16",
			Cyan:          "#2aa198",
			Purple:        "#6c71c4",
			DiffAdd:       "#859900",
			DiffAddBg:     "#103824",
			DiffDel:       "#dc322f",
			DiffDelBg:     "#331c24",
			DiffHunk:      "#2aa198",
			DiffHunkBg:    "#073948",
			BranchBadgeBg: "#164229",
			BranchBadgeFg: "#859900",
			RemoteBadgeBg: "#1d2b4f",
			RemoteBadgeFg: "#6c71c4",
			TagBadgeBg:    "#333517",
			TagBadgeFg:    "#b58900",
			GraphColors:   [8]string{"#b58900", "#2aa198", "#6c71c4", "#859900", "#cb4b16", "#268bd2", "#dc322f", "#d33682"},
		},
		{
			Name:          "solarized-light",
			DisplayName:   "Solarized Light",
			Bg:            "#fdf6e3",
			SidebarBg:     "#eee8d5",
			HeaderBg:      "#e5dec8",
			TabBarBg:      "#eee8d5",
			ButtonBg:      "#d5ceb8",
			ButtonFg:      "#002b36",
			TabInactiveBg: "#ddd6c1",
			Border:        "#c4bca4",
			FocusBorder:   "#268bd2",
			Text:          "#586e75",
			BrightText:    "#073642",
			MutedText:     "#657b83",
			DimText:       "#839496",
			SelectionBg:   "#268bd2",
			SelectionDim:  "#dce3d5",
			SelectionFg:   "#fdf6e3",
			Accent:        "#268bd2",
			Success:       "#6e8500",
			Warning:       "#b58900",
			Danger:        "#dc322f",
			Orange:        "#cb4b16",
			Cyan:          "#2aa198",
			Purple:        "#6c71c4",
			DiffAdd:       "#5b7300",
			DiffAddBg:     "#e6edd2",
			DiffDel:       "#dc322f",
			DiffDelBg:     "#fae0d8",
			DiffHunk:      "#268bd2",
			DiffHunkBg:    "#dfebf0",
			BranchBadgeBg: "#e1ebd0",
			BranchBadgeFg: "#5b7300",
			RemoteBadgeBg: "#e6e3f2",
			RemoteBadgeFg: "#6c71c4",
			TagBadgeBg:    "#f4e8c4",
			TagBadgeFg:    "#8f6b00",
			GraphColors:   [8]string{"#b58900", "#2aa198", "#6c71c4", "#6e8500", "#cb4b16", "#268bd2", "#dc322f", "#d33682"},
		},
		{
			Name:          "rose-pine",
			DisplayName:   "Rosé Pine",
			Bg:            "#191724",
			SidebarBg:     "#1f1d2e",
			HeaderBg:      "#14121f",
			TabBarBg:      "#1f1d2e",
			ButtonBg:      "#403d52",
			ButtonFg:      "#e0def4",
			TabInactiveBg: "#2e2b42",
			Border:        "#403d52",
			FocusBorder:   "#c4a7e7",
			Text:          "#e0def4",
			BrightText:    "#ffffff",
			MutedText:     "#908caa",
			DimText:       "#6e6a86",
			SelectionBg:   "#524f67",
			SelectionDim:  "#2a273f",
			SelectionFg:   "#ffffff",
			Accent:        "#9ccfd8",
			Success:       "#9ccfd8",
			Warning:       "#f6c177",
			Danger:        "#eb6f92",
			Orange:        "#ebbcba",
			Cyan:          "#9ccfd8",
			Purple:        "#c4a7e7",
			DiffAdd:       "#9ccfd8",
			DiffAddBg:     "#1f2f38",
			DiffDel:       "#eb6f92",
			DiffDelBg:     "#38202c",
			DiffHunk:      "#c4a7e7",
			DiffHunkBg:    "#2a243d",
			BranchBadgeBg: "#22363f",
			BranchBadgeFg: "#9ccfd8",
			RemoteBadgeBg: "#332b47",
			RemoteBadgeFg: "#c4a7e7",
			TagBadgeBg:    "#3c3024",
			TagBadgeFg:    "#f6c177",
			GraphColors:   [8]string{"#f6c177", "#9ccfd8", "#c4a7e7", "#ebbcba", "#31748f", "#eb6f92", "#908caa", "#e0def4"},
		},
		{
			Name:          "rose-pine-moon",
			DisplayName:   "Rosé Pine Moon",
			Bg:            "#232136",
			SidebarBg:     "#2a273f",
			HeaderBg:      "#1c1a2b",
			TabBarBg:      "#2a273f",
			ButtonBg:      "#44415a",
			ButtonFg:      "#e0def4",
			TabInactiveBg: "#393552",
			Border:        "#44415a",
			FocusBorder:   "#c4a7e7",
			Text:          "#e0def4",
			BrightText:    "#ffffff",
			MutedText:     "#908caa",
			DimText:       "#6e6a86",
			SelectionBg:   "#56526e",
			SelectionDim:  "#393552",
			SelectionFg:   "#ffffff",
			Accent:        "#9ccfd8",
			Success:       "#9ccfd8",
			Warning:       "#f6c177",
			Danger:        "#eb6f92",
			Orange:        "#ea9a97",
			Cyan:          "#9ccfd8",
			Purple:        "#c4a7e7",
			DiffAdd:       "#9ccfd8",
			DiffAddBg:     "#253742",
			DiffDel:       "#eb6f92",
			DiffDelBg:     "#3f2636",
			DiffHunk:      "#c4a7e7",
			DiffHunkBg:    "#312b49",
			BranchBadgeBg: "#273d47",
			BranchBadgeFg: "#9ccfd8",
			RemoteBadgeBg: "#383152",
			RemoteBadgeFg: "#c4a7e7",
			TagBadgeBg:    "#42362a",
			TagBadgeFg:    "#f6c177",
			GraphColors:   [8]string{"#f6c177", "#9ccfd8", "#c4a7e7", "#ea9a97", "#3e8fb0", "#eb6f92", "#908caa", "#e0def4"},
		},
		{
			Name:          "rose-pine-dawn",
			DisplayName:   "Rosé Pine Dawn",
			Bg:            "#faf4ed",
			SidebarBg:     "#f2e9e1",
			HeaderBg:      "#ebe0d6",
			TabBarBg:      "#f2e9e1",
			ButtonBg:      "#dfdad9",
			ButtonFg:      "#464166",
			TabInactiveBg: "#e5dcd4",
			Border:        "#cecacd",
			FocusBorder:   "#907aa9",
			Text:          "#575279",
			BrightText:    "#2e2a45",
			MutedText:     "#6e6a86",
			DimText:       "#9893a5",
			SelectionBg:   "#286983",
			SelectionDim:  "#e2dad5",
			SelectionFg:   "#ffffff",
			Accent:        "#286983",
			Success:       "#437d87",
			Warning:       "#c47c18",
			Danger:        "#b4637a",
			Orange:        "#c26a66",
			Cyan:          "#56949f",
			Purple:        "#907aa9",
			DiffAdd:       "#286983",
			DiffAddBg:     "#dfecec",
			DiffDel:       "#b4637a",
			DiffDelBg:     "#f3e1e5",
			DiffHunk:      "#7b6496",
			DiffHunkBg:    "#eae3f0",
			BranchBadgeBg: "#d9e8ea",
			BranchBadgeFg: "#286983",
			RemoteBadgeBg: "#e8e0f0",
			RemoteBadgeFg: "#7b6496",
			TagBadgeBg:    "#f4e5cd",
			TagBadgeFg:    "#9a6110",
			GraphColors:   [8]string{"#ea9d34", "#56949f", "#907aa9", "#286983", "#d7827e", "#b4637a", "#797593", "#575279"},
		},
		{
			Name:          "everforest-dark",
			DisplayName:   "Everforest Dark",
			Bg:            "#2d353b",
			SidebarBg:     "#232a2e",
			HeaderBg:      "#1e2428",
			TabBarBg:      "#232a2e",
			ButtonBg:      "#475258",
			ButtonFg:      "#e6dec6",
			TabInactiveBg: "#3d484d",
			Border:        "#4f585e",
			FocusBorder:   "#a7c080",
			Text:          "#d3c6aa",
			BrightText:    "#efe6cf",
			MutedText:     "#9da9a0",
			DimText:       "#7a8478",
			SelectionBg:   "#4f6656",
			SelectionDim:  "#394643",
			SelectionFg:   "#ffffff",
			Accent:        "#a7c080",
			Success:       "#a7c080",
			Warning:       "#dbbc7f",
			Danger:        "#e67e80",
			Orange:        "#e69875",
			Cyan:          "#83c092",
			Purple:        "#d699b6",
			DiffAdd:       "#a7c080",
			DiffAddBg:     "#2f4032",
			DiffDel:       "#e67e80",
			DiffDelBg:     "#452e33",
			DiffHunk:      "#7fbbb3",
			DiffHunkBg:    "#2b3d42",
			BranchBadgeBg: "#354736",
			BranchBadgeFg: "#a7c080",
			RemoteBadgeBg: "#453642",
			RemoteBadgeFg: "#d699b6",
			TagBadgeBg:    "#48412f",
			TagBadgeFg:    "#dbbc7f",
			GraphColors:   [8]string{"#dbbc7f", "#83c092", "#d699b6", "#a7c080", "#e69875", "#7fbbb3", "#e67e80", "#d3c6aa"},
		},
		{
			Name:          "everforest-light",
			DisplayName:   "Everforest Light",
			Bg:            "#fdf6e3",
			SidebarBg:     "#f4f0d9",
			HeaderBg:      "#eae5cd",
			TabBarBg:      "#f4f0d9",
			ButtonBg:      "#dedac4",
			ButtonFg:      "#3a464c",
			TabInactiveBg: "#e6e2cc",
			Border:        "#c7c3ae",
			FocusBorder:   "#8da101",
			Text:          "#5c6a72",
			BrightText:    "#2f383e",
			MutedText:     "#708089",
			DimText:       "#939f91",
			SelectionBg:   "#3a94c5",
			SelectionDim:  "#e2e5cf",
			SelectionFg:   "#ffffff",
			Accent:        "#3a94c5",
			Success:       "#728700",
			Warning:       "#c48500",
			Danger:        "#d93e3b",
			Orange:        "#d66515",
			Cyan:          "#2c916b",
			Purple:        "#b54995",
			DiffAdd:       "#667a00",
			DiffAddBg:     "#e5ecd1",
			DiffDel:       "#d93e3b",
			DiffDelBg:     "#f8deda",
			DiffHunk:      "#3a94c5",
			DiffHunkBg:    "#dcebf0",
			BranchBadgeBg: "#e2ebd0",
			BranchBadgeFg: "#667a00",
			RemoteBadgeBg: "#efe0ea",
			RemoteBadgeFg: "#b54995",
			TagBadgeBg:    "#f4e7c6",
			TagBadgeFg:    "#8f6200",
			GraphColors:   [8]string{"#c48500", "#2c916b", "#b54995", "#728700", "#d66515", "#3a94c5", "#d93e3b", "#5c6a72"},
		},
		{
			Name:          "gruvbox-light",
			DisplayName:   "Gruvbox Light",
			Bg:            "#fbf1c7",
			SidebarBg:     "#f2e5bc",
			HeaderBg:      "#ebdbb2",
			TabBarBg:      "#f2e5bc",
			ButtonBg:      "#d5c4a1",
			ButtonFg:      "#282828",
			TabInactiveBg: "#dfd1ab",
			Border:        "#bdae93",
			FocusBorder:   "#076678",
			Text:          "#3c3836",
			BrightText:    "#1d2021",
			MutedText:     "#665c54",
			DimText:       "#928374",
			SelectionBg:   "#076678",
			SelectionDim:  "#e2d6b3",
			SelectionFg:   "#fbf1c7",
			Accent:        "#076678",
			Success:       "#79740e",
			Warning:       "#b57614",
			Danger:        "#9d0006",
			Orange:        "#af3a03",
			Cyan:          "#427b58",
			Purple:        "#8f3f71",
			DiffAdd:       "#68640a",
			DiffAddBg:     "#e5e8be",
			DiffDel:       "#9d0006",
			DiffDelBg:     "#f2d5cb",
			DiffHunk:      "#076678",
			DiffHunkBg:    "#d9e4d8",
			BranchBadgeBg: "#e2e5b8",
			BranchBadgeFg: "#68640a",
			RemoteBadgeBg: "#ebd9df",
			RemoteBadgeFg: "#8f3f71",
			TagBadgeBg:    "#f0dfb5",
			TagBadgeFg:    "#8f5b0d",
			GraphColors:   [8]string{"#b57614", "#427b58", "#8f3f71", "#79740e", "#af3a03", "#076678", "#9d0006", "#d79921"},
		},
		{
			Name:          "monokai-pro",
			DisplayName:   "Monokai Pro",
			Bg:            "#2d2a2e",
			SidebarBg:     "#221f22",
			HeaderBg:      "#19181a",
			TabBarBg:      "#221f22",
			ButtonBg:      "#49464b",
			ButtonFg:      "#fcfcfa",
			TabInactiveBg: "#3b383d",
			Border:        "#5b595c",
			FocusBorder:   "#ffd866",
			Text:          "#fcfcfa",
			BrightText:    "#ffffff",
			MutedText:     "#939293",
			DimText:       "#727072",
			SelectionBg:   "#5b595c",
			SelectionDim:  "#403e41",
			SelectionFg:   "#ffffff",
			Accent:        "#78dce8",
			Success:       "#a9dc76",
			Warning:       "#ffd866",
			Danger:        "#ff6188",
			Orange:        "#fc9867",
			Cyan:          "#78dce8",
			Purple:        "#ab9df2",
			DiffAdd:       "#a9dc76",
			DiffAddBg:     "#2c3828",
			DiffDel:       "#ff6188",
			DiffDelBg:     "#3e242c",
			DiffHunk:      "#78dce8",
			DiffHunkBg:    "#24343c",
			BranchBadgeBg: "#31422c",
			BranchBadgeFg: "#a9dc76",
			RemoteBadgeBg: "#3a344c",
			RemoteBadgeFg: "#ab9df2",
			TagBadgeBg:    "#473e29",
			TagBadgeFg:    "#ffd866",
			GraphColors:   [8]string{"#ffd866", "#78dce8", "#ab9df2", "#a9dc76", "#fc9867", "#ff6188", "#939293", "#fcfcfa"},
		},
		{
			Name:          "night-owl",
			DisplayName:   "Night Owl",
			Bg:            "#011627",
			SidebarBg:     "#01111d",
			HeaderBg:      "#010d17",
			TabBarBg:      "#01111d",
			ButtonBg:      "#1d3b53",
			ButtonFg:      "#d6deeb",
			TabInactiveBg: "#132a3d",
			Border:        "#1d3b53",
			FocusBorder:   "#82aaff",
			Text:          "#d6deeb",
			BrightText:    "#ffffff",
			MutedText:     "#8b9eb0",
			DimText:       "#637777",
			SelectionBg:   "#1d3b53",
			SelectionDim:  "#102a43",
			SelectionFg:   "#ffffff",
			Accent:        "#82aaff",
			Success:       "#addb67",
			Warning:       "#ecc48d",
			Danger:        "#ef5350",
			Orange:        "#f78c6c",
			Cyan:          "#7fdbca",
			Purple:        "#c792ea",
			DiffAdd:       "#addb67",
			DiffAddBg:     "#0c2824",
			DiffDel:       "#ef5350",
			DiffDelBg:     "#2e1722",
			DiffHunk:      "#7fdbca",
			DiffHunkBg:    "#0c283e",
			BranchBadgeBg: "#14362c",
			BranchBadgeFg: "#addb67",
			RemoteBadgeBg: "#272044",
			RemoteBadgeFg: "#c792ea",
			TagBadgeBg:    "#352c1e",
			TagBadgeFg:    "#ecc48d",
			GraphColors:   [8]string{"#ecc48d", "#7fdbca", "#c792ea", "#addb67", "#f78c6c", "#82aaff", "#ef5350", "#ff5874"},
		},
		{
			Name:          "cobalt2",
			DisplayName:   "Cobalt2",
			Bg:            "#193549",
			SidebarBg:     "#122738",
			HeaderBg:      "#0d1e2c",
			TabBarBg:      "#122738",
			ButtonBg:      "#244c69",
			ButtonFg:      "#ffffff",
			TabInactiveBg: "#1d3f57",
			Border:        "#285475",
			FocusBorder:   "#ffc600",
			Text:          "#e1efff",
			BrightText:    "#ffffff",
			MutedText:     "#8cb4d8",
			DimText:       "#5d86ab",
			SelectionBg:   "#0050a4",
			SelectionDim:  "#1f4662",
			SelectionFg:   "#ffffff",
			Accent:        "#ffc600",
			Success:       "#3ad900",
			Warning:       "#ffc600",
			Danger:        "#ff628c",
			Orange:        "#ff9d00",
			Cyan:          "#80ffbb",
			Purple:        "#fb94ff",
			DiffAdd:       "#3ad900",
			DiffAddBg:     "#183c26",
			DiffDel:       "#ff628c",
			DiffDelBg:     "#3c1e34",
			DiffHunk:      "#80ffbb",
			DiffHunkBg:    "#163b4c",
			BranchBadgeBg: "#1d492d",
			BranchBadgeFg: "#3ad900",
			RemoteBadgeBg: "#39264d",
			RemoteBadgeFg: "#fb94ff",
			TagBadgeBg:    "#443918",
			TagBadgeFg:    "#ffc600",
			GraphColors:   [8]string{"#ffc600", "#80ffbb", "#fb94ff", "#3ad900", "#ff9d00", "#0088ff", "#ff628c", "#ffee80"},
		},
		{
			Name:          "busan-dongnae",
			DisplayName:   "Busan Dongnae Dark",
			Bg:            "#171821",
			SidebarBg:     "#12131b",
			HeaderBg:      "#0e0f16",
			TabBarBg:      "#12131b",
			ButtonBg:      "#282a38",
			ButtonFg:      "#f4efe6",
			TabInactiveBg: "#212330",
			Border:        "#35384a",
			FocusBorder:   "#f0b865",
			Text:          "#e6dfd3",
			BrightText:    "#fffaf0",
			MutedText:     "#9b96a6",
			DimText:       "#736f80",
			SelectionBg:   "#483c2b",
			SelectionDim:  "#262432",
			SelectionFg:   "#fffaf0",
			Accent:        "#f0b865",
			Success:       "#6ee7b7",
			Warning:       "#fbbf24",
			Danger:        "#f87171",
			Orange:        "#fb923c",
			Cyan:          "#67e8f9",
			Purple:        "#c4b5fd",
			DiffAdd:       "#6ee7b7",
			DiffAddBg:     "#162e26",
			DiffDel:       "#f87171",
			DiffDelBg:     "#331b20",
			DiffHunk:      "#f0b865",
			DiffHunkBg:    "#2c261d",
			BranchBadgeBg: "#1d3a2f",
			BranchBadgeFg: "#6ee7b7",
			RemoteBadgeBg: "#2d2845",
			RemoteBadgeFg: "#c4b5fd",
			TagBadgeBg:    "#3d301c",
			TagBadgeFg:    "#f0b865",
			GraphColors:   [8]string{"#f0b865", "#67e8f9", "#c4b5fd", "#6ee7b7", "#fb923c", "#93c5fd", "#f87171", "#fde68a"},
		},
		{
			Name:          "busan-dongnae-light",
			DisplayName:   "Busan Dongnae Light",
			Bg:            "#faf6ee",
			SidebarBg:     "#f2ece0",
			HeaderBg:      "#e8e0d0",
			TabBarBg:      "#f2ece0",
			ButtonBg:      "#dfd5c3",
			ButtonFg:      "#241f18",
			TabInactiveBg: "#ebe3d4",
			Border:        "#c9bda8",
			FocusBorder:   "#b45309",
			Text:          "#2a241d",
			BrightText:    "#15110d",
			MutedText:     "#5e564b",
			DimText:       "#7d7468",
			SelectionBg:   "#9a5b13",
			SelectionDim:  "#eee3cf",
			SelectionFg:   "#ffffff",
			Accent:        "#b45309",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d8efe6",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#9a5b13",
			DiffHunkBg:    "#f4e8cd",
			BranchBadgeBg: "#d2ebe1",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e7dff7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f4e3c1",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#b45309", "#0e7490", "#6d28d9", "#0f766e", "#c2410c", "#1d4ed8", "#c81e1e", "#a16207"},
		},
		{
			Name:          "busan-sajik",
			DisplayName:   "Busan Sajik Dark",
			Bg:            "#0e1726",
			SidebarBg:     "#0a111d",
			HeaderBg:      "#070c16",
			TabBarBg:      "#0a111d",
			ButtonBg:      "#1c2b45",
			ButtonFg:      "#f1f5f9",
			TabInactiveBg: "#152238",
			Border:        "#283b5c",
			FocusBorder:   "#ff7b29",
			Text:          "#e2e8f0",
			BrightText:    "#f8fafc",
			MutedText:     "#94a3b8",
			DimText:       "#6d7f99",
			SelectionBg:   "#b92b37",
			SelectionDim:  "#192740",
			SelectionFg:   "#ffffff",
			Accent:        "#ff7b29",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#f43f5e",
			Orange:        "#ff7b29",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#112c24",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351622",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#132942",
			BranchBadgeBg: "#16382b",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#262447",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3d2618",
			TagBadgeFg:    "#ff944d",
			GraphColors:   [8]string{"#ff7b29", "#38bdf8", "#f43f5e", "#4ade80", "#fbbf24", "#a78bfa", "#f8fafc", "#fb7185"},
		},
		{
			Name:          "busan-sajik-light",
			DisplayName:   "Busan Sajik Light",
			Bg:            "#f7f9fc",
			SidebarBg:     "#edf2f8",
			HeaderBg:      "#e1e9f3",
			TabBarBg:      "#edf2f8",
			ButtonBg:      "#d3dfed",
			ButtonFg:      "#101f36",
			TabInactiveBg: "#e3ebf5",
			Border:        "#b6c7dc",
			FocusBorder:   "#d9480f",
			Text:          "#17253b",
			BrightText:    "#0b1424",
			MutedText:     "#4c5f78",
			DimText:       "#6c7f99",
			SelectionBg:   "#b91c2c",
			SelectionDim:  "#d8e4f2",
			SelectionFg:   "#ffffff",
			Accent:        "#c2410c",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#d9480f",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d8f0e0",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fce0e5",
			DiffHunk:      "#0369a1",
			DiffHunkBg:    "#d6e7fa",
			BranchBadgeBg: "#d2ecd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e6def8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#fae3cf",
			TagBadgeFg:    "#9a3412",
			GraphColors:   [8]string{"#d9480f", "#0284c7", "#be123c", "#15803d", "#b45309", "#6d28d9", "#1e3a8a", "#c2410c"},
		},
		{
			Name:          "busan-gwangalli",
			DisplayName:   "Busan Gwangalli Dark",
			Bg:            "#0f1629",
			SidebarBg:     "#0b1120",
			HeaderBg:      "#080c18",
			TabBarBg:      "#0b1120",
			ButtonBg:      "#1e2a4a",
			ButtonFg:      "#f0f7ff",
			TabInactiveBg: "#17203a",
			Border:        "#2a3960",
			FocusBorder:   "#38bdf8",
			Text:          "#dbeafe",
			BrightText:    "#ffffff",
			MutedText:     "#8fa6cb",
			DimText:       "#687ea3",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#1a2542",
			SelectionFg:   "#ffffff",
			Accent:        "#38bdf8",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#22d3ee",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#112c28",
			DiffDel:       "#f472b6",
			DiffDelBg:     "#33182b",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#132945",
			BranchBadgeBg: "#153732",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#2b244d",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#38233a",
			TagBadgeFg:    "#f472b6",
			GraphColors:   [8]string{"#38bdf8", "#a78bfa", "#f472b6", "#34d399", "#fbbf24", "#22d3ee", "#fb7185", "#818cf8"},
		},
		{
			Name:          "busan-gwangalli-light",
			DisplayName:   "Busan Gwangalli Light",
			Bg:            "#f4f9fd",
			SidebarBg:     "#e8f2fa",
			HeaderBg:      "#dceaf6",
			TabBarBg:      "#e8f2fa",
			ButtonBg:      "#cde0f2",
			ButtonFg:      "#0e223d",
			TabInactiveBg: "#dfecf7",
			Border:        "#b0cae3",
			FocusBorder:   "#0284c7",
			Text:          "#162b44",
			BrightText:    "#09182b",
			MutedText:     "#49627d",
			DimText:       "#69829c",
			SelectionBg:   "#1d4ed8",
			SelectionDim:  "#cde2f7",
			SelectionFg:   "#ffffff",
			Accent:        "#0284c7",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0369a1",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3efe9",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0ea",
			DiffHunk:      "#1d4ed8",
			DiffHunkBg:    "#d4e6fc",
			BranchBadgeBg: "#ceebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e6def8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f7dfec",
			TagBadgeFg:    "#9d174d",
			GraphColors:   [8]string{"#0284c7", "#6d28d9", "#be185d", "#0d9488", "#b45309", "#0369a1", "#be123c", "#4338ca"},
		},
		{
			Name:          "busan-haeundae-dark",
			DisplayName:   "Busan Haeundae Dark",
			Bg:            "#0e1722",
			SidebarBg:     "#0a121b",
			HeaderBg:      "#070d14",
			TabBarBg:      "#0a121b",
			ButtonBg:      "#1c2d40",
			ButtonFg:      "#eef7fc",
			TabInactiveBg: "#152333",
			Border:        "#293f57",
			FocusBorder:   "#22d3ee",
			Text:          "#dcecf5",
			BrightText:    "#ffffff",
			MutedText:     "#8ba7bd",
			DimText:       "#678299",
			SelectionBg:   "#0e7490",
			SelectionDim:  "#172a3d",
			SelectionFg:   "#ffffff",
			Accent:        "#22d3ee",
			Success:       "#2dd4bf",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#2dd4bf",
			DiffAddBg:     "#112e30",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341824",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#122a42",
			BranchBadgeBg: "#153a3d",
			BranchBadgeFg: "#2dd4bf",
			RemoteBadgeBg: "#262547",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3b2e19",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#22d3ee", "#2dd4bf", "#fbbf24", "#38bdf8", "#a78bfa", "#fb7185", "#fb923c", "#60a5fa"},
		},
		{
			Name:          "busan-haeundae",
			DisplayName:   "Busan Haeundae Light",
			Bg:            "#f7fafc",
			SidebarBg:     "#edf4f8",
			HeaderBg:      "#e1ecf3",
			TabBarBg:      "#edf4f8",
			ButtonBg:      "#d5e4ee",
			ButtonFg:      "#0f2537",
			TabInactiveBg: "#e2ecf2",
			Border:        "#b8cedc",
			FocusBorder:   "#0891b2",
			Text:          "#163247",
			BrightText:    "#081b29",
			MutedText:     "#4b687d",
			DimText:       "#6c879c",
			SelectionBg:   "#0891b2",
			SelectionDim:  "#cfe7f0",
			SelectionFg:   "#ffffff",
			Accent:        "#0891b2",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#d97706",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d6f2ee",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fde2e2",
			DiffHunk:      "#0369a1",
			DiffHunkBg:    "#d6ecfa",
			BranchBadgeBg: "#d1efe9",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e7defa",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#fae8c8",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0891b2", "#0d9488", "#d97706", "#0284c7", "#6d28d9", "#dc2626", "#b45309", "#0e7490"},
		},
		{
			Name:          "busan-gamcheon-dark",
			DisplayName:   "Busan Gamcheon Dark",
			Bg:            "#141926",
			SidebarBg:     "#0f141f",
			HeaderBg:      "#0b0e17",
			TabBarBg:      "#0f141f",
			ButtonBg:      "#242d42",
			ButtonFg:      "#f4f7fc",
			TabInactiveBg: "#1c2436",
			Border:        "#323f5c",
			FocusBorder:   "#f59e0b",
			Text:          "#e1e9f5",
			BrightText:    "#ffffff",
			MutedText:     "#93a2bd",
			DimText:       "#6e7d99",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#1f2840",
			SelectionFg:   "#ffffff",
			Accent:        "#fb7185",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#c084fc",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#132e28",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#371a26",
			DiffHunk:      "#60a5fa",
			DiffHunkBg:    "#172844",
			BranchBadgeBg: "#183b33",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#2e2447",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3d2e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#fb7185", "#34d399", "#fbbf24", "#60a5fa", "#c084fc", "#38bdf8", "#fb923c", "#5eead4"},
		},
		{
			Name:          "busan-gamcheon",
			DisplayName:   "Busan Gamcheon Light",
			Bg:            "#eef5fb",
			SidebarBg:     "#e3eef7",
			HeaderBg:      "#d7e5f2",
			TabBarBg:      "#e3eef7",
			ButtonBg:      "#c8dced",
			ButtonFg:      "#1b2b3a",
			TabInactiveBg: "#d9e7f3",
			Border:        "#b2cbe0",
			FocusBorder:   "#2563eb",
			Text:          "#1e3042",
			BrightText:    "#0d1b2a",
			MutedText:     "#4c6278",
			DimText:       "#6d8296",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#cde0f5",
			SelectionFg:   "#ffffff",
			Accent:        "#d9534f",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#c93b37",
			Orange:        "#d97706",
			Cyan:          "#0284c7",
			Purple:        "#7c3aed",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d2efe8",
			DiffDel:       "#c93b37",
			DiffDelBg:     "#f9dada",
			DiffHunk:      "#1d4ed8",
			DiffHunkBg:    "#d5e4fa",
			BranchBadgeBg: "#ceeae4",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5dcf8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#fae4c2",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#d9534f", "#0d9488", "#d97706", "#2563eb", "#7c3aed", "#0284c7", "#c93b37", "#059669"},
		},
		{
			Name:          "busan-yeongdo",
			DisplayName:   "Busan Yeongdo Dark",
			Bg:            "#141c27",
			SidebarBg:     "#0f161f",
			HeaderBg:      "#0b1018",
			TabBarBg:      "#0f161f",
			ButtonBg:      "#243244",
			ButtonFg:      "#eef4f8",
			TabInactiveBg: "#1d2838",
			Border:        "#314258",
			FocusBorder:   "#f4c95d",
			Text:          "#dce6f0",
			BrightText:    "#ffffff",
			MutedText:     "#8fa4ba",
			DimText:       "#6c8196",
			SelectionBg:   "#255c7a",
			SelectionDim:  "#1d2b3b",
			SelectionFg:   "#ffffff",
			Accent:        "#f4c95d",
			Success:       "#5eead4",
			Warning:       "#f4c95d",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a5b4fc",
			DiffAdd:       "#5eead4",
			DiffAddBg:     "#142e30",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341b25",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#162a3d",
			BranchBadgeBg: "#183a3c",
			BranchBadgeFg: "#5eead4",
			RemoteBadgeBg: "#262c4a",
			RemoteBadgeFg: "#a5b4fc",
			TagBadgeBg:    "#3b331c",
			TagBadgeFg:    "#f4c95d",
			GraphColors:   [8]string{"#f4c95d", "#5eead4", "#38bdf8", "#a5b4fc", "#fb923c", "#34d399", "#fb7185", "#93c5fd"},
		},
		{
			Name:          "busan-yeongdo-light",
			DisplayName:   "Busan Yeongdo Light",
			Bg:            "#f5f8fa",
			SidebarBg:     "#eaf0f4",
			HeaderBg:      "#dee7ee",
			TabBarBg:      "#eaf0f4",
			ButtonBg:      "#cfe0ea",
			ButtonFg:      "#132333",
			TabInactiveBg: "#e1eaf0",
			Border:        "#b3c7d6",
			FocusBorder:   "#0e7490",
			Text:          "#1b2b3b",
			BrightText:    "#0d1824",
			MutedText:     "#4d6173",
			DimText:       "#6c8091",
			SelectionBg:   "#155e75",
			SelectionDim:  "#d0e4ee",
			SelectionFg:   "#ffffff",
			Accent:        "#a16207",
			Success:       "#0f766e",
			Warning:       "#a16207",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#4f46e5",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3efe9",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#0369a1",
			DiffHunkBg:    "#d5e8fa",
			BranchBadgeBg: "#ceebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e1e4fa",
			RemoteBadgeFg: "#4338ca",
			TagBadgeBg:    "#f6e6c1",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#a16207", "#0f766e", "#0284c7", "#4f46e5", "#c2410c", "#059669", "#be123c", "#1d4ed8"},
		},
		{
			Name:          "busan-seomyeon",
			DisplayName:   "Busan Seomyeon Dark",
			Bg:            "#161320",
			SidebarBg:     "#110e1a",
			HeaderBg:      "#0c0a14",
			TabBarBg:      "#110e1a",
			ButtonBg:      "#2a233d",
			ButtonFg:      "#f6f2ff",
			TabInactiveBg: "#211b32",
			Border:        "#3a3052",
			FocusBorder:   "#f43f8e",
			Text:          "#e9e2f8",
			BrightText:    "#ffffff",
			MutedText:     "#a196be",
			DimText:       "#786d96",
			SelectionBg:   "#b8256a",
			SelectionDim:  "#27203a",
			SelectionFg:   "#ffffff",
			Accent:        "#22d3ee",
			Success:       "#34d399",
			Warning:       "#facc15",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#22d3ee",
			Purple:        "#e879f9",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#142d26",
			DiffDel:       "#f43f8e",
			DiffDelBg:     "#37162a",
			DiffHunk:      "#22d3ee",
			DiffHunkBg:    "#152a38",
			BranchBadgeBg: "#18382f",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#351f47",
			RemoteBadgeFg: "#e879f9",
			TagBadgeBg:    "#3c2235",
			TagBadgeFg:    "#f472b6",
			GraphColors:   [8]string{"#f43f8e", "#22d3ee", "#e879f9", "#34d399", "#facc15", "#fb923c", "#818cf8", "#fb7185"},
		},
		{
			Name:          "busan-seomyeon-light",
			DisplayName:   "Busan Seomyeon Light",
			Bg:            "#faf7fb",
			SidebarBg:     "#f2ecf6",
			HeaderBg:      "#e9e0f0",
			TabBarBg:      "#f2ecf6",
			ButtonBg:      "#dfd2ea",
			ButtonFg:      "#251633",
			TabInactiveBg: "#ebe2f2",
			Border:        "#c9b8d9",
			FocusBorder:   "#db2777",
			Text:          "#291c38",
			BrightText:    "#160d21",
			MutedText:     "#5d4d70",
			DimText:       "#7d6d8f",
			SelectionBg:   "#be185d",
			SelectionDim:  "#ebd9f2",
			SelectionFg:   "#ffffff",
			Accent:        "#0e7490",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0891b2",
			Purple:        "#9333ea",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d6efe9",
			DiffDel:       "#be185d",
			DiffDelBg:     "#fadce9",
			DiffHunk:      "#0e7490",
			DiffHunkBg:    "#d5edf4",
			BranchBadgeBg: "#d1ebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#eedcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f8dce9",
			TagBadgeFg:    "#9d174d",
			GraphColors:   [8]string{"#be185d", "#0e7490", "#9333ea", "#0d9488", "#b45309", "#c2410c", "#4f46e5", "#be123c"},
		},
		{
			Name:          "busan-songjeong-dark",
			DisplayName:   "Busan Songjeong Dark",
			Bg:            "#0f1821",
			SidebarBg:     "#0b121a",
			HeaderBg:      "#070d13",
			TabBarBg:      "#0b121a",
			ButtonBg:      "#1d2e3d",
			ButtonFg:      "#edf6fc",
			TabInactiveBg: "#162430",
			Border:        "#2a4054",
			FocusBorder:   "#38bdf8",
			Text:          "#dbeaf5",
			BrightText:    "#ffffff",
			MutedText:     "#8ca4b8",
			DimText:       "#688094",
			SelectionBg:   "#0369a1",
			SelectionDim:  "#182a3a",
			SelectionFg:   "#ffffff",
			Accent:        "#38bdf8",
			Success:       "#2dd4bf",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#22d3ee",
			Purple:        "#a78bfa",
			DiffAdd:       "#2dd4bf",
			DiffAddBg:     "#112d2f",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341824",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#132a40",
			BranchBadgeBg: "#153a3c",
			BranchBadgeFg: "#2dd4bf",
			RemoteBadgeBg: "#262547",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3a2e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#38bdf8", "#2dd4bf", "#fb923c", "#a78bfa", "#22d3ee", "#fbbf24", "#fb7185", "#34d399"},
		},
		{
			Name:          "busan-songjeong",
			DisplayName:   "Busan Songjeong Light",
			Bg:            "#f4f9fc",
			SidebarBg:     "#e9f2f7",
			HeaderBg:      "#ddeaf2",
			TabBarBg:      "#e9f2f7",
			ButtonBg:      "#d0e2ec",
			ButtonFg:      "#122634",
			TabInactiveBg: "#dfebf2",
			Border:        "#b2cad8",
			FocusBorder:   "#0284c7",
			Text:          "#1a3242",
			BrightText:    "#0a1d29",
			MutedText:     "#4c6678",
			DimText:       "#6c8596",
			SelectionBg:   "#0284c7",
			SelectionDim:  "#cde3f0",
			SelectionFg:   "#ffffff",
			Accent:        "#0284c7",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0891b2",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d4f0ec",
			DiffDel:       "#dc2626",
			DiffDelBg:     "#fce1e1",
			DiffHunk:      "#0369a1",
			DiffHunkBg:    "#d4e9f9",
			BranchBadgeBg: "#cfece8",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f8e5c5",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0284c7", "#0d9488", "#c2410c", "#6d28d9", "#0891b2", "#b45309", "#dc2626", "#059669"},
		},
		{
			Name:          "busan-taejongdae",
			DisplayName:   "Busan Taejongdae Dark",
			Bg:            "#121d1a",
			SidebarBg:     "#0d1614",
			HeaderBg:      "#09100e",
			TabBarBg:      "#0d1614",
			ButtonBg:      "#21332e",
			ButtonFg:      "#e8f5f0",
			TabInactiveBg: "#1a2925",
			Border:        "#2d453f",
			FocusBorder:   "#34d399",
			Text:          "#d7ebe4",
			BrightText:    "#f4fbf8",
			MutedText:     "#8aa89e",
			DimText:       "#678279",
			SelectionBg:   "#15805d",
			SelectionDim:  "#1c2d28",
			SelectionFg:   "#ffffff",
			Accent:        "#34d399",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#f59e0b",
			Cyan:          "#5eead4",
			Purple:        "#a78bfa",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#132e22",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#331a21",
			DiffHunk:      "#5eead4",
			DiffHunkBg:    "#142e30",
			BranchBadgeBg: "#173c2d",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#272845",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#38311b",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#34d399", "#5eead4", "#fbbf24", "#a78bfa", "#4ade80", "#38bdf8", "#fb7185", "#f59e0b"},
		},
		{
			Name:          "busan-taejongdae-light",
			DisplayName:   "Busan Taejongdae Light",
			Bg:            "#f3f8f5",
			SidebarBg:     "#e7f1ec",
			HeaderBg:      "#dae8e1",
			TabBarBg:      "#e7f1ec",
			ButtonBg:      "#cadfd4",
			ButtonFg:      "#122921",
			TabInactiveBg: "#deebe4",
			Border:        "#adc8ba",
			FocusBorder:   "#047857",
			Text:          "#183128",
			BrightText:    "#0b1c16",
			MutedText:     "#49665c",
			DimText:       "#68857b",
			SelectionBg:   "#047857",
			SelectionDim:  "#cde6d9",
			SelectionFg:   "#ffffff",
			Accent:        "#047857",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0f766e",
			Purple:        "#6d28d9",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d3efe0",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#0f766e",
			DiffHunkBg:    "#d2edea",
			BranchBadgeBg: "#ceebd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f6e6c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#047857", "#0f766e", "#b45309", "#6d28d9", "#15803d", "#0284c7", "#be123c", "#c2410c"},
		},
		{
			Name:          "busan-dadaepo",
			DisplayName:   "Busan Dadaepo Dark",
			Bg:            "#1c1420",
			SidebarBg:     "#160f19",
			HeaderBg:      "#100b13",
			TabBarBg:      "#160f19",
			ButtonBg:      "#332338",
			ButtonFg:      "#fdf2f5",
			TabInactiveBg: "#281b2d",
			Border:        "#45304c",
			FocusBorder:   "#fb7185",
			Text:          "#f2e2ea",
			BrightText:    "#ffffff",
			MutedText:     "#b297a8",
			DimText:       "#886f80",
			SelectionBg:   "#be3455",
			SelectionDim:  "#2e1f33",
			SelectionFg:   "#ffffff",
			Accent:        "#fb7185",
			Success:       "#34d399",
			Warning:       "#f59e0b",
			Danger:        "#f43f5e",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#c084fc",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#172c27",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#3a1928",
			DiffHunk:      "#f59e0b",
			DiffHunkBg:    "#332519",
			BranchBadgeBg: "#1b3830",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#332247",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#402c18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#fb7185", "#f59e0b", "#c084fc", "#fb923c", "#34d399", "#38bdf8", "#f43f5e", "#f472b6"},
		},
		{
			Name:          "busan-dadaepo-light",
			DisplayName:   "Busan Dadaepo Light",
			Bg:            "#fbf6f7",
			SidebarBg:     "#f4ebed",
			HeaderBg:      "#ecdfe2",
			TabBarBg:      "#f4ebed",
			ButtonBg:      "#e3ced3",
			ButtonFg:      "#2e1720",
			TabInactiveBg: "#eee2e5",
			Border:        "#cfb4bc",
			FocusBorder:   "#be123c",
			Text:          "#331d26",
			BrightText:    "#1c0d13",
			MutedText:     "#694c57",
			DimText:       "#8a6c77",
			SelectionBg:   "#be123c",
			SelectionDim:  "#f3d9e0",
			SelectionFg:   "#ffffff",
			Accent:        "#be123c",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#b91c1c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#7e22ce",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d8f0ec",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fadce4",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f7e8d2",
			BranchBadgeBg: "#d2ebe7",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f9e5c6",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#be123c", "#b45309", "#7e22ce", "#c2410c", "#0f766e", "#0284c7", "#9d174d", "#db2777"},
		},
		{
			Name:          "busan-gijang-dark",
			DisplayName:   "Busan Gijang Dark",
			Bg:            "#121820",
			SidebarBg:     "#0d1218",
			HeaderBg:      "#090d12",
			TabBarBg:      "#0d1218",
			ButtonBg:      "#212b38",
			ButtonFg:      "#eef4f8",
			TabInactiveBg: "#19222d",
			Border:        "#2e3c4d",
			FocusBorder:   "#2dd4bf",
			Text:          "#dce6f0",
			BrightText:    "#ffffff",
			MutedText:     "#8fa1b5",
			DimText:       "#6b7c8f",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#1b2733",
			SelectionFg:   "#ffffff",
			Accent:        "#2dd4bf",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#132e29",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341923",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#15293e",
			BranchBadgeBg: "#183b34",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#272745",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#392f19",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#2dd4bf", "#38bdf8", "#94a3b8", "#fbbf24", "#a78bfa", "#fb923c", "#fb7185", "#34d399"},
		},
		{
			Name:          "busan-gijang",
			DisplayName:   "Busan Gijang Light",
			Bg:            "#f6f8fa",
			SidebarBg:     "#ecf0f4",
			HeaderBg:      "#e1e7ee",
			TabBarBg:      "#ecf0f4",
			ButtonBg:      "#d3dce6",
			ButtonFg:      "#1a2433",
			TabInactiveBg: "#e2e8ef",
			Border:        "#b8c4d1",
			FocusBorder:   "#0d9488",
			Text:          "#1e293b",
			BrightText:    "#0f172a",
			MutedText:     "#4e5d70",
			DimText:       "#6c7a8c",
			SelectionBg:   "#0d9488",
			SelectionDim:  "#cfe8e5",
			SelectionFg:   "#ffffff",
			Accent:        "#0d9488",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3efe9",
			DiffDel:       "#dc2626",
			DiffDelBg:     "#fbe0e0",
			DiffHunk:      "#1d4ed8",
			DiffHunkBg:    "#d8e7fa",
			BranchBadgeBg: "#ceebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5ddf8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f7e5c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0d9488", "#0284c7", "#334155", "#b45309", "#6d28d9", "#c2410c", "#dc2626", "#059669"},
		},
		{
			Name:          "busan-nampo",
			DisplayName:   "Busan Nampo Dark",
			Bg:            "#1c1714",
			SidebarBg:     "#16120f",
			HeaderBg:      "#100d0b",
			TabBarBg:      "#16120f",
			ButtonBg:      "#332a24",
			ButtonFg:      "#fbf3e8",
			TabInactiveBg: "#29211c",
			Border:        "#473a31",
			FocusBorder:   "#f59e0b",
			Text:          "#efe4d6",
			BrightText:    "#fffaf2",
			MutedText:     "#ab9b8c",
			DimText:       "#827467",
			SelectionBg:   "#b45309",
			SelectionDim:  "#2e251f",
			SelectionFg:   "#ffffff",
			Accent:        "#f59e0b",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#ef4444",
			Orange:        "#fb923c",
			Cyan:          "#2dd4bf",
			Purple:        "#c084fc",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#182e21",
			DiffDel:       "#f87171",
			DiffDelBg:     "#381a19",
			DiffHunk:      "#f59e0b",
			DiffHunkBg:    "#332616",
			BranchBadgeBg: "#1e3b28",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#322442",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#422e16",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#f59e0b", "#ef4444", "#fb923c", "#4ade80", "#2dd4bf", "#c084fc", "#fbbf24", "#60a5fa"},
		},
		{
			Name:          "busan-nampo-light",
			DisplayName:   "Busan Nampo Light",
			Bg:            "#fbf7f1",
			SidebarBg:     "#f4ede3",
			HeaderBg:      "#ebe1d3",
			TabBarBg:      "#f4ede3",
			ButtonBg:      "#e2d3bf",
			ButtonFg:      "#2b1f14",
			TabInactiveBg: "#ede4d7",
			Border:        "#ccb89f",
			FocusBorder:   "#b45309",
			Text:          "#2e2218",
			BrightText:    "#17100a",
			MutedText:     "#665647",
			DimText:       "#857464",
			SelectionBg:   "#b45309",
			SelectionDim:  "#f2e2cb",
			SelectionFg:   "#ffffff",
			Accent:        "#b45309",
			Success:       "#15803d",
			Warning:       "#a16207",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0f766e",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d8f0dd",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0de",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f6e6cb",
			BranchBadgeBg: "#d2ebd7",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f6e4c1",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#b45309", "#c81e1e", "#c2410c", "#15803d", "#0f766e", "#7e22ce", "#a16207", "#1d4ed8"},
		},
		{
			Name:          "busan-gaegeum",
			DisplayName:   "Busan Gaegeum Dark",
			Bg:            "#16141f",
			SidebarBg:     "#110f18",
			HeaderBg:      "#0c0a12",
			TabBarBg:      "#110f18",
			ButtonBg:      "#2b253b",
			ButtonFg:      "#faf2f7",
			TabInactiveBg: "#211d30",
			Border:        "#3c3452",
			FocusBorder:   "#f472b6",
			Text:          "#ede4f2",
			BrightText:    "#fffaff",
			MutedText:     "#a599b5",
			DimText:       "#7d718f",
			SelectionBg:   "#be185d",
			SelectionDim:  "#272036",
			SelectionFg:   "#ffffff",
			Accent:        "#f9a8d4",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#5eead4",
			Purple:        "#c4b5fd",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#152e23",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#371825",
			DiffHunk:      "#f472b6",
			DiffHunkBg:    "#2f1c2e",
			BranchBadgeBg: "#193b2a",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#2f2747",
			RemoteBadgeFg: "#c4b5fd",
			TagBadgeBg:    "#3c2f19",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#f472b6", "#4ade80", "#fbbf24", "#5eead4", "#c4b5fd", "#fb923c", "#fb7185", "#f9a8d4"},
		},
		{
			Name:          "busan-gaegeum-light",
			DisplayName:   "Busan Gaegeum Light",
			Bg:            "#fcf6f9",
			SidebarBg:     "#f4ebf0",
			HeaderBg:      "#ebe0e6",
			TabBarBg:      "#f4ebf0",
			ButtonBg:      "#e2cfda",
			ButtonFg:      "#2b1824",
			TabInactiveBg: "#ede1e8",
			Border:        "#cfb5c4",
			FocusBorder:   "#be185d",
			Text:          "#2f1d28",
			BrightText:    "#1a0d15",
			MutedText:     "#664e5c",
			DimText:       "#876d7c",
			SelectionBg:   "#be185d",
			SelectionDim:  "#f3d8e7",
			SelectionFg:   "#ffffff",
			Accent:        "#be185d",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0f766e",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d8f0df",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fadce4",
			DiffHunk:      "#be185d",
			DiffHunkBg:    "#f6dce9",
			BranchBadgeBg: "#d2ebd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f7e5c5",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#be185d", "#15803d", "#b45309", "#0f766e", "#7e22ce", "#c2410c", "#be123c", "#db2777"},
		},
		{
			Name:          "busan-hwamyeong",
			DisplayName:   "Busan Hwamyeong Dark",
			Bg:            "#111a18",
			SidebarBg:     "#0c1412",
			HeaderBg:      "#080e0d",
			TabBarBg:      "#0c1412",
			ButtonBg:      "#1f302c",
			ButtonFg:      "#eef7f4",
			TabInactiveBg: "#182623",
			Border:        "#2c423d",
			FocusBorder:   "#fb923c",
			Text:          "#daeae5",
			BrightText:    "#f7fcfa",
			MutedText:     "#8ba69f",
			DimText:       "#67827b",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#1b2b27",
			SelectionFg:   "#ffffff",
			Accent:        "#34d399",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#2dd4bf",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#132e26",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351923",
			DiffHunk:      "#fb923c",
			DiffHunkBg:    "#322317",
			BranchBadgeBg: "#173c31",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#272745",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3d2a18",
			TagBadgeFg:    "#fb923c",
			GraphColors:   [8]string{"#34d399", "#fb923c", "#2dd4bf", "#fbbf24", "#a78bfa", "#38bdf8", "#fb7185", "#4ade80"},
		},
		{
			Name:          "busan-hwamyeong-light",
			DisplayName:   "Busan Hwamyeong Light",
			Bg:            "#f3f8f5",
			SidebarBg:     "#e6f1eb",
			HeaderBg:      "#d9e8e0",
			TabBarBg:      "#e6f1eb",
			ButtonBg:      "#c9dfd3",
			ButtonFg:      "#11261e",
			TabInactiveBg: "#dcebe3",
			Border:        "#acc7b8",
			FocusBorder:   "#059669",
			Text:          "#183026",
			BrightText:    "#0a1c15",
			MutedText:     "#49665a",
			DimText:       "#688579",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#cde6da",
			SelectionFg:   "#ffffff",
			Accent:        "#059669",
			Success:       "#059669",
			Warning:       "#b45309",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0f766e",
			Purple:        "#6d28d9",
			DiffAdd:       "#059669",
			DiffAddBg:     "#d3efe1",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#c2410c",
			DiffHunkBg:    "#f7e5d2",
			BranchBadgeBg: "#cdebd9",
			BranchBadgeFg: "#047857",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f8e4c5",
			TagBadgeFg:    "#9a3412",
			GraphColors:   [8]string{"#059669", "#c2410c", "#0f766e", "#b45309", "#6d28d9", "#0284c7", "#c81e1e", "#15803d"},
		},
		{
			Name:          "yangsan",
			DisplayName:   "Yangsan Dark",
			Bg:            "#131917",
			SidebarBg:     "#0e1311",
			HeaderBg:      "#090d0c",
			TabBarBg:      "#0e1311",
			ButtonBg:      "#232e2a",
			ButtonFg:      "#eff6f1",
			TabInactiveBg: "#1b2420",
			Border:        "#31403a",
			FocusBorder:   "#4ade80",
			Text:          "#dde8e1",
			BrightText:    "#f8fcf9",
			MutedText:     "#8ea197",
			DimText:       "#6a7d73",
			SelectionBg:   "#15803d",
			SelectionDim:  "#1e2924",
			SelectionFg:   "#ffffff",
			Accent:        "#4ade80",
			Success:       "#4ade80",
			Warning:       "#f5b942",
			Danger:        "#f87171",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#142e20",
			DiffDel:       "#f87171",
			DiffDelBg:     "#341b1e",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#15293d",
			BranchBadgeBg: "#193b27",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#272745",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3b3019",
			TagBadgeFg:    "#f5b942",
			GraphColors:   [8]string{"#4ade80", "#f5b942", "#38bdf8", "#a78bfa", "#fb923c", "#34d399", "#f87171", "#93c5fd"},
		},
		{
			Name:          "yangsan-light",
			DisplayName:   "Yangsan Light",
			Bg:            "#f4f8f9",
			SidebarBg:     "#e8f0f3",
			HeaderBg:      "#dce7ec",
			TabBarBg:      "#e8f0f3",
			ButtonBg:      "#cddde4",
			ButtonFg:      "#13242b",
			TabInactiveBg: "#dfe9ee",
			Border:        "#b1c6cf",
			FocusBorder:   "#15803d",
			Text:          "#1a2e36",
			BrightText:    "#0b191f",
			MutedText:     "#4c626b",
			DimText:       "#6b818a",
			SelectionBg:   "#15803d",
			SelectionDim:  "#cfe5db",
			SelectionFg:   "#ffffff",
			Accent:        "#15803d",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d5efe0",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#0284c7",
			DiffHunkBg:    "#d5eafa",
			BranchBadgeBg: "#cfead9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f6e6c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#15803d", "#b45309", "#0284c7", "#6d28d9", "#c2410c", "#0f766e", "#c81e1e", "#1d4ed8"},
		},
		{
			Name:          "ulsan",
			DisplayName:   "Ulsan Dark",
			Bg:            "#0f1720",
			SidebarBg:     "#0a1118",
			HeaderBg:      "#070c12",
			TabBarBg:      "#0a1118",
			ButtonBg:      "#1e2d3d",
			ButtonFg:      "#eef6fa",
			TabInactiveBg: "#172330",
			Border:        "#2b3f54",
			FocusBorder:   "#fb923c",
			Text:          "#dce9f2",
			BrightText:    "#ffffff",
			MutedText:     "#8ba1b5",
			DimText:       "#677d91",
			SelectionBg:   "#c2410c",
			SelectionDim:  "#1a2836",
			SelectionFg:   "#ffffff",
			Accent:        "#fb923c",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#22d3ee",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#122d26",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351923",
			DiffHunk:      "#22d3ee",
			DiffHunkBg:    "#132b3c",
			BranchBadgeBg: "#173b31",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#262647",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3d2917",
			TagBadgeFg:    "#fb923c",
			GraphColors:   [8]string{"#fb923c", "#34d399", "#22d3ee", "#fbbf24", "#a78bfa", "#38bdf8", "#fb7185", "#4ade80"},
		},
		{
			Name:          "ulsan-light",
			DisplayName:   "Ulsan Light",
			Bg:            "#f5f9f6",
			SidebarBg:     "#eaf2ed",
			HeaderBg:      "#dde8e1",
			TabBarBg:      "#eaf2ed",
			ButtonBg:      "#cde0d5",
			ButtonFg:      "#12261e",
			TabInactiveBg: "#e0ece5",
			Border:        "#aec8b9",
			FocusBorder:   "#0f766e",
			Text:          "#193027",
			BrightText:    "#0b1c15",
			MutedText:     "#4a6359",
			DimText:       "#698278",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#cde6db",
			SelectionFg:   "#ffffff",
			Accent:        "#0f766e",
			Success:       "#059669",
			Warning:       "#b45309",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#059669",
			DiffAddBg:     "#d3efe1",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#c2410c",
			DiffHunkBg:    "#f7e4d1",
			BranchBadgeBg: "#ceebd9",
			BranchBadgeFg: "#047857",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f8e4c5",
			TagBadgeFg:    "#9a3412",
			GraphColors:   [8]string{"#c2410c", "#0f766e", "#0284c7", "#b45309", "#6d28d9", "#059669", "#c81e1e", "#15803d"},
		},
		{
			Name:          "gimhae",
			DisplayName:   "Gimhae Dark",
			Bg:            "#1b1615",
			SidebarBg:     "#151110",
			HeaderBg:      "#0f0c0b",
			TabBarBg:      "#151110",
			ButtonBg:      "#322826",
			ButtonFg:      "#faf3ee",
			TabInactiveBg: "#28201e",
			Border:        "#453734",
			FocusBorder:   "#f5b942",
			Text:          "#efe4de",
			BrightText:    "#fffaf7",
			MutedText:     "#ab9a96",
			DimText:       "#82716e",
			SelectionBg:   "#a84b36",
			SelectionDim:  "#2d2321",
			SelectionFg:   "#ffffff",
			Accent:        "#f5b942",
			Success:       "#34d399",
			Warning:       "#f5b942",
			Danger:        "#fb7185",
			Orange:        "#ea7340",
			Cyan:          "#2dd4bf",
			Purple:        "#c4b5fd",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#162e26",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#381a21",
			DiffHunk:      "#f5b942",
			DiffHunkBg:    "#322717",
			BranchBadgeBg: "#1b3b30",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#2e2745",
			RemoteBadgeFg: "#c4b5fd",
			TagBadgeBg:    "#3f2f18",
			TagBadgeFg:    "#f5b942",
			GraphColors:   [8]string{"#f5b942", "#ea7340", "#f472b6", "#34d399", "#2dd4bf", "#c4b5fd", "#fb7185", "#fbbf24"},
		},
		{
			Name:          "gimhae-light",
			DisplayName:   "Gimhae Light",
			Bg:            "#fbf7f5",
			SidebarBg:     "#f3ebe7",
			HeaderBg:      "#eae0da",
			TabBarBg:      "#f3ebe7",
			ButtonBg:      "#e2d1c9",
			ButtonFg:      "#2c1e1a",
			TabInactiveBg: "#ede3dd",
			Border:        "#ccb7ad",
			FocusBorder:   "#be185d",
			Text:          "#30221e",
			BrightText:    "#1a110e",
			MutedText:     "#69554f",
			DimText:       "#87716b",
			SelectionBg:   "#be185d",
			SelectionDim:  "#f2dbe2",
			SelectionFg:   "#ffffff",
			Accent:        "#a16207",
			Success:       "#0f766e",
			Warning:       "#a16207",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#7e22ce",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d8f0eb",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fadce4",
			DiffHunk:      "#a16207",
			DiffHunkBg:    "#f5e9cb",
			BranchBadgeBg: "#d2ebe6",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f6e6c1",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#be185d", "#a16207", "#c2410c", "#0f766e", "#0e7490", "#7e22ce", "#be123c", "#b45309"},
		},
		{
			Name:          "changwon",
			DisplayName:   "Changwon Dark",
			Bg:            "#141624",
			SidebarBg:     "#0f111c",
			HeaderBg:      "#0a0c14",
			TabBarBg:      "#0f111c",
			ButtonBg:      "#252840",
			ButtonFg:      "#f5f3ff",
			TabInactiveBg: "#1c1f33",
			Border:        "#353959",
			FocusBorder:   "#f472b6",
			Text:          "#e4e5f5",
			BrightText:    "#ffffff",
			MutedText:     "#989ab8",
			DimText:       "#707291",
			SelectionBg:   "#be185d",
			SelectionDim:  "#21243b",
			SelectionFg:   "#ffffff",
			Accent:        "#f9a8d4",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#2dd4bf",
			Purple:        "#c084fc",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#142e23",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#361825",
			DiffHunk:      "#2dd4bf",
			DiffHunkBg:    "#152d30",
			BranchBadgeBg: "#193b2a",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#31234a",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3c2335",
			TagBadgeFg:    "#f9a8d4",
			GraphColors:   [8]string{"#f9a8d4", "#2dd4bf", "#4ade80", "#fbbf24", "#c084fc", "#38bdf8", "#fb7185", "#fb923c"},
		},
		{
			Name:          "changwon-light",
			DisplayName:   "Changwon Light",
			Bg:            "#f4f9f7",
			SidebarBg:     "#e8f2ee",
			HeaderBg:      "#dce9e4",
			TabBarBg:      "#e8f2ee",
			ButtonBg:      "#cde0d9",
			ButtonFg:      "#122621",
			TabInactiveBg: "#e0ece7",
			Border:        "#aec7be",
			FocusBorder:   "#0f766e",
			Text:          "#19302a",
			BrightText:    "#0b1c17",
			MutedText:     "#4b635d",
			DimText:       "#6a827c",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#cde6df",
			SelectionFg:   "#ffffff",
			Accent:        "#0f766e",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d5efe0",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fadce4",
			DiffHunk:      "#be185d",
			DiffHunkBg:    "#f7dceb",
			BranchBadgeBg: "#cfead9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f8dce9",
			TagBadgeFg:    "#9d174d",
			GraphColors:   [8]string{"#0f766e", "#be185d", "#15803d", "#b45309", "#7e22ce", "#0284c7", "#be123c", "#c2410c"},
		},
		{
			Name:          "masan",
			DisplayName:   "Masan Dark",
			Bg:            "#0f1622",
			SidebarBg:     "#0b101a",
			HeaderBg:      "#070b13",
			TabBarBg:      "#0b101a",
			ButtonBg:      "#1e2a40",
			ButtonFg:      "#eef5fc",
			TabInactiveBg: "#172033",
			Border:        "#2b3b57",
			FocusBorder:   "#fbbf24",
			Text:          "#dce8f5",
			BrightText:    "#ffffff",
			MutedText:     "#8da2bd",
			DimText:       "#687d99",
			SelectionBg:   "#1d4ed8",
			SelectionDim:  "#192438",
			SelectionFg:   "#ffffff",
			Accent:        "#fbbf24",
			Success:       "#2dd4bf",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#2dd4bf",
			DiffAddBg:     "#122d2d",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341824",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#132942",
			BranchBadgeBg: "#163a39",
			BranchBadgeFg: "#2dd4bf",
			RemoteBadgeBg: "#262547",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3b2e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#fbbf24", "#38bdf8", "#2dd4bf", "#fb7185", "#a78bfa", "#fb923c", "#60a5fa", "#34d399"},
		},
		{
			Name:          "masan-light",
			DisplayName:   "Masan Light",
			Bg:            "#f4f8fc",
			SidebarBg:     "#e8f1f8",
			HeaderBg:      "#dce8f3",
			TabBarBg:      "#e8f1f8",
			ButtonBg:      "#cddfef",
			ButtonFg:      "#112238",
			TabInactiveBg: "#dfeaf4",
			Border:        "#b0c6db",
			FocusBorder:   "#0284c7",
			Text:          "#182b42",
			BrightText:    "#0a1729",
			MutedText:     "#4a617a",
			DimText:       "#698099",
			SelectionBg:   "#0284c7",
			SelectionDim:  "#cde3f5",
			SelectionFg:   "#ffffff",
			Accent:        "#0284c7",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0369a1",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3efe9",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f5e8cc",
			BranchBadgeBg: "#ceebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f6e6c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0284c7", "#b45309", "#0f766e", "#be123c", "#6d28d9", "#c2410c", "#1d4ed8", "#059669"},
		},
		{
			Name:          "seoul-gwanak",
			DisplayName:   "Seoul Gwanak Dark",
			Bg:            "#151c19",
			SidebarBg:     "#101613",
			HeaderBg:      "#0b100e",
			TabBarBg:      "#101613",
			ButtonBg:      "#26322c",
			ButtonFg:      "#edf5f0",
			TabInactiveBg: "#1e2823",
			Border:        "#34453d",
			FocusBorder:   "#4ade80",
			Text:          "#dce8e0",
			BrightText:    "#f7fbf8",
			MutedText:     "#94a39a",
			DimText:       "#708077",
			SelectionBg:   "#1f6f4a",
			SelectionDim:  "#212e28",
			SelectionFg:   "#ffffff",
			Accent:        "#4ade80",
			Success:       "#4ade80",
			Warning:       "#f5b041",
			Danger:        "#f87171",
			Orange:        "#fb923c",
			Cyan:          "#5eead4",
			Purple:        "#a78bfa",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#152f21",
			DiffDel:       "#f87171",
			DiffDelBg:     "#341c20",
			DiffHunk:      "#f5b041",
			DiffHunkBg:    "#2c2719",
			BranchBadgeBg: "#1a3d29",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#282942",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3a3119",
			TagBadgeFg:    "#f5b041",
			GraphColors:   [8]string{"#4ade80", "#f5b041", "#94a3b8", "#5eead4", "#fb923c", "#a78bfa", "#f87171", "#86efac"},
		},
		{
			Name:          "seoul-gwanak-light",
			DisplayName:   "Seoul Gwanak Light",
			Bg:            "#f4f8f5",
			SidebarBg:     "#e9f0eb",
			HeaderBg:      "#dce7df",
			TabBarBg:      "#e9f0eb",
			ButtonBg:      "#cddccf",
			ButtonFg:      "#14261c",
			TabInactiveBg: "#e0eae2",
			Border:        "#b2c7b7",
			FocusBorder:   "#15803d",
			Text:          "#1b2e22",
			BrightText:    "#0d1a12",
			MutedText:     "#4c6354",
			DimText:       "#6b8273",
			SelectionBg:   "#15803d",
			SelectionDim:  "#d0e6d6",
			SelectionFg:   "#ffffff",
			Accent:        "#15803d",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0f766e",
			Purple:        "#6d28d9",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d4efe0",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f4e8cd",
			BranchBadgeBg: "#cfead9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f5e5c1",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#15803d", "#b45309", "#475569", "#0f766e", "#c2410c", "#6d28d9", "#c81e1e", "#047857"},
		},
		{
			Name:          "seoul-bongcheon",
			DisplayName:   "Seoul Bongcheon Dark",
			Bg:            "#1d181a",
			SidebarBg:     "#171214",
			HeaderBg:      "#110d0f",
			TabBarBg:      "#171214",
			ButtonBg:      "#342a2e",
			ButtonFg:      "#faf0ed",
			TabInactiveBg: "#2a2125",
			Border:        "#47393e",
			FocusBorder:   "#f4a261",
			Text:          "#efe2de",
			BrightText:    "#fff9f7",
			MutedText:     "#ad9a9e",
			DimText:       "#827075",
			SelectionBg:   "#a84b36",
			SelectionDim:  "#2e2428",
			SelectionFg:   "#ffffff",
			Accent:        "#f4a261",
			Success:       "#6ee7b7",
			Warning:       "#f4a261",
			Danger:        "#f87171",
			Orange:        "#e76f51",
			Cyan:          "#67e8f9",
			Purple:        "#b8a9d9",
			DiffAdd:       "#6ee7b7",
			DiffAddBg:     "#182e26",
			DiffDel:       "#f87171",
			DiffDelBg:     "#3a1c20",
			DiffHunk:      "#f4a261",
			DiffHunkBg:    "#33241a",
			BranchBadgeBg: "#1f3b30",
			BranchBadgeFg: "#6ee7b7",
			RemoteBadgeBg: "#302945",
			RemoteBadgeFg: "#b8a9d9",
			TagBadgeBg:    "#422b1d",
			TagBadgeFg:    "#f4a261",
			GraphColors:   [8]string{"#f4a261", "#e76f51", "#b8a9d9", "#6ee7b7", "#67e8f9", "#fbbf24", "#f87171", "#f9a8d4"},
		},
		{
			Name:          "seoul-bongcheon-light",
			DisplayName:   "Seoul Bongcheon Light",
			Bg:            "#fbf6f3",
			SidebarBg:     "#f4ebe6",
			HeaderBg:      "#ebe0d9",
			TabBarBg:      "#f4ebe6",
			ButtonBg:      "#e3d2c8",
			ButtonFg:      "#2e1e19",
			TabInactiveBg: "#eee3dc",
			Border:        "#cfb8ac",
			FocusBorder:   "#c2410c",
			Text:          "#33231e",
			BrightText:    "#1c110e",
			MutedText:     "#6b544d",
			DimText:       "#8a726b",
			SelectionBg:   "#a84b36",
			SelectionDim:  "#f2ddd4",
			SelectionFg:   "#ffffff",
			Accent:        "#b45309",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d9efe6",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#c2410c",
			DiffHunkBg:    "#f7e4d6",
			BranchBadgeBg: "#d3ebe1",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e8dff7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f7e2ca",
			TagBadgeFg:    "#9a3412",
			GraphColors:   [8]string{"#b45309", "#c2410c", "#6d28d9", "#0f766e", "#0e7490", "#a16207", "#c81e1e", "#be185d"},
		},
		{
			Name:          "seoul-nakseongdae-dark",
			DisplayName:   "Seoul Nakseongdae Dark",
			Bg:            "#1a1618",
			SidebarBg:     "#141012",
			HeaderBg:      "#0e0b0d",
			TabBarBg:      "#141012",
			ButtonBg:      "#30262b",
			ButtonFg:      "#faf3f0",
			TabInactiveBg: "#261e22",
			Border:        "#42353b",
			FocusBorder:   "#f472b6",
			Text:          "#efe4e2",
			BrightText:    "#fffaf8",
			MutedText:     "#ab989b",
			DimText:       "#826f73",
			SelectionBg:   "#be185d",
			SelectionDim:  "#2b2126",
			SelectionFg:   "#ffffff",
			Accent:        "#f472b6",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#c084fc",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#172e21",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#381924",
			DiffHunk:      "#f472b6",
			DiffHunkBg:    "#331c2b",
			BranchBadgeBg: "#1c3b29",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#312345",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3f2e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#f472b6", "#4ade80", "#fbbf24", "#38bdf8", "#c084fc", "#fb923c", "#fb7185", "#f9a8d4"},
		},
		{
			Name:          "seoul-nakseongdae",
			DisplayName:   "Seoul Nakseongdae Light",
			Bg:            "#faf7f2",
			SidebarBg:     "#f2ede4",
			HeaderBg:      "#eae3d7",
			TabBarBg:      "#f2ede4",
			ButtonBg:      "#e2d9ca",
			ButtonFg:      "#29211d",
			TabInactiveBg: "#ebe4d8",
			Border:        "#ccc0ae",
			FocusBorder:   "#db2777",
			Text:          "#2e2621",
			BrightText:    "#17120f",
			MutedText:     "#635850",
			DimText:       "#85786e",
			SelectionBg:   "#db2777",
			SelectionDim:  "#f5dbe5",
			SelectionFg:   "#ffffff",
			Accent:        "#db2777",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#daf0df",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e2",
			DiffHunk:      "#be185d",
			DiffHunkBg:    "#f8dfeb",
			BranchBadgeBg: "#d5edd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#ebdcf7",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#fae7cb",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#db2777", "#15803d", "#b45309", "#0e7490", "#7e22ce", "#c2410c", "#dc2626", "#be185d"},
		},
		{
			Name:          "seoul-namsan",
			DisplayName:   "Seoul Namsan Dark",
			Bg:            "#151426",
			SidebarBg:     "#100f1e",
			HeaderBg:      "#0b0a16",
			TabBarBg:      "#100f1e",
			ButtonBg:      "#272542",
			ButtonFg:      "#f4f3ff",
			TabInactiveBg: "#1e1c36",
			Border:        "#37345c",
			FocusBorder:   "#f43f5e",
			Text:          "#e4e2f5",
			BrightText:    "#ffffff",
			MutedText:     "#9a96ba",
			DimText:       "#716d94",
			SelectionBg:   "#be123c",
			SelectionDim:  "#24223d",
			SelectionFg:   "#ffffff",
			Accent:        "#f43f5e",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#152d28",
			DiffDel:       "#f43f5e",
			DiffDelBg:     "#371726",
			DiffHunk:      "#fbbf24",
			DiffHunkBg:    "#2f281a",
			BranchBadgeBg: "#193830",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#2c264f",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3e311a",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#f43f5e", "#fbbf24", "#a78bfa", "#38bdf8", "#34d399", "#fb923c", "#f472b6", "#818cf8"},
		},
		{
			Name:          "seoul-namsan-light",
			DisplayName:   "Seoul Namsan Light",
			Bg:            "#f7f7fb",
			SidebarBg:     "#eeeef6",
			HeaderBg:      "#e3e3f0",
			TabBarBg:      "#eeeef6",
			ButtonBg:      "#d6d5ea",
			ButtonFg:      "#1b1936",
			TabInactiveBg: "#e7e6f2",
			Border:        "#bcb9d9",
			FocusBorder:   "#be123c",
			Text:          "#211f3d",
			BrightText:    "#100f24",
			MutedText:     "#545275",
			DimText:       "#747294",
			SelectionBg:   "#be123c",
			SelectionDim:  "#e8d8e6",
			SelectionFg:   "#ffffff",
			Accent:        "#be123c",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d8f0ec",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fadce4",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f5e9cf",
			BranchBadgeBg: "#d2ebe7",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e6def8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f6e6c5",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#be123c", "#b45309", "#6d28d9", "#0284c7", "#0f766e", "#c2410c", "#db2777", "#4338ca"},
		},
		{
			Name:          "seoul-bukchon-dark",
			DisplayName:   "Seoul Bukchon Dark",
			Bg:            "#181715",
			SidebarBg:     "#12110f",
			HeaderBg:      "#0d0c0a",
			TabBarBg:      "#12110f",
			ButtonBg:      "#2d2a25",
			ButtonFg:      "#f7f4ec",
			TabInactiveBg: "#23211d",
			Border:        "#3f3b33",
			FocusBorder:   "#2dd4bf",
			Text:          "#eae4d8",
			BrightText:    "#fffcf5",
			MutedText:     "#a39d91",
			DimText:       "#7a756b",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#26241f",
			SelectionFg:   "#ffffff",
			Accent:        "#f5b942",
			Success:       "#4ade80",
			Warning:       "#f5b942",
			Danger:        "#f87171",
			Orange:        "#fb923c",
			Cyan:          "#2dd4bf",
			Purple:        "#c4b5fd",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#172e21",
			DiffDel:       "#f87171",
			DiffDelBg:     "#361c1d",
			DiffHunk:      "#2dd4bf",
			DiffHunkBg:    "#152e2c",
			BranchBadgeBg: "#1c3b28",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#2d2842",
			RemoteBadgeFg: "#c4b5fd",
			TagBadgeBg:    "#3d311a",
			TagBadgeFg:    "#f5b942",
			GraphColors:   [8]string{"#2dd4bf", "#f5b942", "#94a3b8", "#4ade80", "#f87171", "#c4b5fd", "#60a5fa", "#fb923c"},
		},
		{
			Name:          "seoul-bukchon",
			DisplayName:   "Seoul Bukchon Light",
			Bg:            "#f7f4ee",
			SidebarBg:     "#efebe2",
			HeaderBg:      "#e5dfd4",
			TabBarBg:      "#efebe2",
			ButtonBg:      "#dad2c4",
			ButtonFg:      "#1e293b",
			TabInactiveBg: "#e6e0d4",
			Border:        "#c2b8a7",
			FocusBorder:   "#0f766e",
			Text:          "#2b3440",
			BrightText:    "#111827",
			MutedText:     "#5b636e",
			DimText:       "#7a818c",
			SelectionBg:   "#334155",
			SelectionDim:  "#dde3e8",
			SelectionFg:   "#ffffff",
			Accent:        "#0f766e",
			Success:       "#15803d",
			Warning:       "#92400e",
			Danger:        "#b91c1c",
			Orange:        "#9a3412",
			Cyan:          "#0f766e",
			Purple:        "#6d28d9",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d9ede0",
			DiffDel:       "#b91c1c",
			DiffDelBg:     "#f7dede",
			DiffHunk:      "#0f766e",
			DiffHunkBg:    "#d5ece8",
			BranchBadgeBg: "#d4e9dc",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e6def5",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f2e2c7",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0f766e", "#92400e", "#334155", "#15803d", "#b91c1c", "#6d28d9", "#0369a1", "#9a3412"},
		},
		{
			Name:          "seoul-seongsu",
			DisplayName:   "Seoul Seongsu Dark",
			Bg:            "#1b1a1c",
			SidebarBg:     "#151416",
			HeaderBg:      "#0f0e10",
			TabBarBg:      "#151416",
			ButtonBg:      "#302e33",
			ButtonFg:      "#f4f1ee",
			TabInactiveBg: "#262428",
			Border:        "#434047",
			FocusBorder:   "#e05246",
			Text:          "#e5e1de",
			BrightText:    "#ffffff",
			MutedText:     "#9ca3af",
			DimText:       "#767a82",
			SelectionBg:   "#a83830",
			SelectionDim:  "#2b292e",
			SelectionFg:   "#ffffff",
			Accent:        "#f0a850",
			Success:       "#4ade80",
			Warning:       "#f0a850",
			Danger:        "#e05246",
			Orange:        "#ea7340",
			Cyan:          "#5eead4",
			Purple:        "#c084fc",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#182e22",
			DiffDel:       "#e05246",
			DiffDelBg:     "#381c1a",
			DiffHunk:      "#f0a850",
			DiffHunkBg:    "#302619",
			BranchBadgeBg: "#1e3b2a",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#302642",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3d2d1b",
			TagBadgeFg:    "#f0a850",
			GraphColors:   [8]string{"#e05246", "#f0a850", "#9ca3af", "#4ade80", "#5eead4", "#c084fc", "#ea7340", "#93c5fd"},
		},
		{
			Name:          "seoul-seongsu-light",
			DisplayName:   "Seoul Seongsu Light",
			Bg:            "#f7f5f3",
			SidebarBg:     "#eeebe8",
			HeaderBg:      "#e4dfdb",
			TabBarBg:      "#eeebe8",
			ButtonBg:      "#d9d2cc",
			ButtonFg:      "#241f1e",
			TabInactiveBg: "#e7e3df",
			Border:        "#c2b9b2",
			FocusBorder:   "#b93829",
			Text:          "#262120",
			BrightText:    "#14100f",
			MutedText:     "#5c5755",
			DimText:       "#7d7775",
			SelectionBg:   "#a83830",
			SelectionDim:  "#ebdcd8",
			SelectionFg:   "#ffffff",
			Accent:        "#b45309",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#b93829",
			Orange:        "#c2410c",
			Cyan:          "#0f766e",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d8f0de",
			DiffDel:       "#b93829",
			DiffDelBg:     "#fae0dc",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f5e7ce",
			BranchBadgeBg: "#d2ebd8",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#ebdcf7",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f5e3c1",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#b93829", "#b45309", "#4b5563", "#15803d", "#0f766e", "#7e22ce", "#c2410c", "#1d4ed8"},
		},
		{
			Name:          "seoul-hangang",
			DisplayName:   "Seoul Hangang Dark",
			Bg:            "#111927",
			SidebarBg:     "#0c131f",
			HeaderBg:      "#080d16",
			TabBarBg:      "#0c131f",
			ButtonBg:      "#202e46",
			ButtonFg:      "#f0f6ff",
			TabInactiveBg: "#182338",
			Border:        "#2d4061",
			FocusBorder:   "#60a5fa",
			Text:          "#dce9fa",
			BrightText:    "#ffffff",
			MutedText:     "#8da5c4",
			DimText:       "#677e9c",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#19263d",
			SelectionFg:   "#ffffff",
			Accent:        "#60a5fa",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#22d3ee",
			Purple:        "#c084fc",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#122d27",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351926",
			DiffHunk:      "#22d3ee",
			DiffHunkBg:    "#132c3d",
			BranchBadgeBg: "#173a32",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#2b2449",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3a2f1a",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#60a5fa", "#22d3ee", "#c084fc", "#34d399", "#fb7185", "#fbbf24", "#fb923c", "#818cf8"},
		},
		{
			Name:          "seoul-hangang-light",
			DisplayName:   "Seoul Hangang Light",
			Bg:            "#f4f8fc",
			SidebarBg:     "#e8f0f9",
			HeaderBg:      "#dce7f5",
			TabBarBg:      "#e8f0f9",
			ButtonBg:      "#ceddf0",
			ButtonFg:      "#10223b",
			TabInactiveBg: "#e0eaf6",
			Border:        "#b1c6e0",
			FocusBorder:   "#2563eb",
			Text:          "#162942",
			BrightText:    "#0a1626",
			MutedText:     "#4a607d",
			DimText:       "#6a809c",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#cfe0f7",
			SelectionFg:   "#ffffff",
			Accent:        "#2563eb",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#7e22ce",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3efe9",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#0284c7",
			DiffHunkBg:    "#d5ebfa",
			BranchBadgeBg: "#ceebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f7e5c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#2563eb", "#0284c7", "#7e22ce", "#0d9488", "#be123c", "#b45309", "#c2410c", "#4338ca"},
		},
		{
			Name:          "seoul-gyeongbokgung",
			DisplayName:   "Seoul Gyeongbokgung Dark",
			Bg:            "#171c22",
			SidebarBg:     "#12161b",
			HeaderBg:      "#0d1014",
			TabBarBg:      "#12161b",
			ButtonBg:      "#27303b",
			ButtonFg:      "#f4f1ea",
			TabInactiveBg: "#1f262f",
			Border:        "#35414f",
			FocusBorder:   "#1abc9c",
			Text:          "#e6e2d8",
			BrightText:    "#fffcf5",
			MutedText:     "#95a1ad",
			DimText:       "#707c8a",
			SelectionBg:   "#137a65",
			SelectionDim:  "#212b36",
			SelectionFg:   "#ffffff",
			Accent:        "#1abc9c",
			Success:       "#2ecc71",
			Warning:       "#f39c12",
			Danger:        "#e05344",
			Orange:        "#e67e22",
			Cyan:          "#48c9b0",
			Purple:        "#bb8fce",
			DiffAdd:       "#2ecc71",
			DiffAddBg:     "#152e23",
			DiffDel:       "#e05344",
			DiffDelBg:     "#361b1c",
			DiffHunk:      "#f39c12",
			DiffHunkBg:    "#2e2517",
			BranchBadgeBg: "#193b2c",
			BranchBadgeFg: "#2ecc71",
			RemoteBadgeBg: "#2b2740",
			RemoteBadgeFg: "#bb8fce",
			TagBadgeBg:    "#3b2d18",
			TagBadgeFg:    "#f39c12",
			GraphColors:   [8]string{"#1abc9c", "#e05344", "#f39c12", "#2ecc71", "#5dade2", "#bb8fce", "#e67e22", "#48c9b0"},
		},
		{
			Name:          "seoul-gyeongbokgung-light",
			DisplayName:   "Seoul Gyeongbokgung Light",
			Bg:            "#f8f6f0",
			SidebarBg:     "#f0ede3",
			HeaderBg:      "#e6e1d4",
			TabBarBg:      "#f0ede3",
			ButtonBg:      "#dad3c1",
			ButtonFg:      "#1e2421",
			TabInactiveBg: "#eae5d8",
			Border:        "#c2baa6",
			FocusBorder:   "#0f766e",
			Text:          "#242a27",
			BrightText:    "#111614",
			MutedText:     "#575f5b",
			DimText:       "#77807b",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#d5eae5",
			SelectionFg:   "#ffffff",
			Accent:        "#0f766e",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#b91c1c",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d8efe0",
			DiffDel:       "#b91c1c",
			DiffDelBg:     "#f8dfdf",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f5e7cc",
			BranchBadgeBg: "#d3ebd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#eae0f7",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f5e4c2",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0f766e", "#b91c1c", "#b45309", "#15803d", "#0284c7", "#7e22ce", "#c2410c", "#0e7490"},
		},
		{
			Name:          "seoul-yeouido-dark",
			DisplayName:   "Seoul Yeouido Dark",
			Bg:            "#1a141b",
			SidebarBg:     "#140f15",
			HeaderBg:      "#0e0a0f",
			TabBarBg:      "#140f15",
			ButtonBg:      "#302332",
			ButtonFg:      "#fdf2f7",
			TabInactiveBg: "#261b28",
			Border:        "#433146",
			FocusBorder:   "#f472b6",
			Text:          "#f2e2eb",
			BrightText:    "#ffffff",
			MutedText:     "#b095a4",
			DimText:       "#876d7c",
			SelectionBg:   "#be185d",
			SelectionDim:  "#2c202e",
			SelectionFg:   "#ffffff",
			Accent:        "#f472b6",
			Success:       "#2dd4bf",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#c084fc",
			DiffAdd:       "#2dd4bf",
			DiffAddBg:     "#152e2d",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#381926",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#17293f",
			BranchBadgeBg: "#193b39",
			BranchBadgeFg: "#2dd4bf",
			RemoteBadgeBg: "#312247",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3d2e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#f472b6", "#38bdf8", "#2dd4bf", "#c084fc", "#fb923c", "#fb7185", "#fbbf24", "#34d399"},
		},
		{
			Name:          "seoul-yeouido",
			DisplayName:   "Seoul Yeouido Light",
			Bg:            "#fdf7f9",
			SidebarBg:     "#f7ecf0",
			HeaderBg:      "#f0e1e7",
			TabBarBg:      "#f7ecf0",
			ButtonBg:      "#ead3dc",
			ButtonFg:      "#2d1822",
			TabInactiveBg: "#f0dfe6",
			Border:        "#d9bac7",
			FocusBorder:   "#db2777",
			Text:          "#36202b",
			BrightText:    "#1d0e16",
			MutedText:     "#6b4f5d",
			DimText:       "#8c6e7d",
			SelectionBg:   "#db2777",
			SelectionDim:  "#f5d8e4",
			SelectionFg:   "#ffffff",
			Accent:        "#db2777",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#7e22ce",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#daf1ed",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fce0e7",
			DiffHunk:      "#0284c7",
			DiffHunkBg:    "#daecfa",
			BranchBadgeBg: "#d3ede8",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#fae6c8",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#db2777", "#0284c7", "#0d9488", "#7e22ce", "#c2410c", "#be123c", "#b45309", "#059669"},
		},
		{
			Name:          "seoul-euljiro",
			DisplayName:   "Seoul Euljiro Dark",
			Bg:            "#171a18",
			SidebarBg:     "#121413",
			HeaderBg:      "#0d0f0e",
			TabBarBg:      "#121413",
			ButtonBg:      "#292e2b",
			ButtonFg:      "#f2f5ee",
			TabInactiveBg: "#202422",
			Border:        "#38403b",
			FocusBorder:   "#4ade80",
			Text:          "#e0e6df",
			BrightText:    "#ffffff",
			MutedText:     "#949e96",
			DimText:       "#707a72",
			SelectionBg:   "#15803d",
			SelectionDim:  "#222924",
			SelectionFg:   "#ffffff",
			Accent:        "#4ade80",
			Success:       "#4ade80",
			Warning:       "#facc15",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#22d3ee",
			Purple:        "#c084fc",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#162e1e",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#361b23",
			DiffHunk:      "#facc15",
			DiffHunkBg:    "#2e2c16",
			BranchBadgeBg: "#1b3b24",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#2d2542",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3b3617",
			TagBadgeFg:    "#facc15",
			GraphColors:   [8]string{"#4ade80", "#facc15", "#fb7185", "#22d3ee", "#c084fc", "#fb923c", "#86efac", "#fde047"},
		},
		{
			Name:          "seoul-euljiro-light",
			DisplayName:   "Seoul Euljiro Light",
			Bg:            "#f6f8f5",
			SidebarBg:     "#ecf0ea",
			HeaderBg:      "#e1e7de",
			TabBarBg:      "#ecf0ea",
			ButtonBg:      "#d2dcd0",
			ButtonFg:      "#162419",
			TabInactiveBg: "#e4eae2",
			Border:        "#b7c4b5",
			FocusBorder:   "#15803d",
			Text:          "#1d2920",
			BrightText:    "#0e1710",
			MutedText:     "#4e5e52",
			DimText:       "#6f7f73",
			SelectionBg:   "#15803d",
			SelectionDim:  "#d3ebd8",
			SelectionFg:   "#ffffff",
			Accent:        "#15803d",
			Success:       "#15803d",
			Warning:       "#a16207",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d5f0dc",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#a16207",
			DiffHunkBg:    "#f5ecc9",
			BranchBadgeBg: "#d0ebd7",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e8dcf7",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f5e8bd",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#15803d", "#a16207", "#be123c", "#0e7490", "#7e22ce", "#c2410c", "#047857", "#b45309"},
		},
		{
			Name:          "seoul-itaewon",
			DisplayName:   "Seoul Itaewon Dark",
			Bg:            "#141524",
			SidebarBg:     "#0f101c",
			HeaderBg:      "#0a0b14",
			TabBarBg:      "#0f101c",
			ButtonBg:      "#252740",
			ButtonFg:      "#f6f4ff",
			TabInactiveBg: "#1c1e33",
			Border:        "#353859",
			FocusBorder:   "#eab308",
			Text:          "#e3e4f5",
			BrightText:    "#ffffff",
			MutedText:     "#989ab8",
			DimText:       "#707291",
			SelectionBg:   "#7e22ce",
			SelectionDim:  "#21233b",
			SelectionFg:   "#ffffff",
			Accent:        "#eab308",
			Success:       "#34d399",
			Warning:       "#eab308",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#c084fc",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#142c27",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351925",
			DiffHunk:      "#c084fc",
			DiffHunkBg:    "#281d3d",
			BranchBadgeBg: "#183830",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#32224c",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3a3116",
			TagBadgeFg:    "#facc15",
			GraphColors:   [8]string{"#eab308", "#c084fc", "#38bdf8", "#fb7185", "#34d399", "#fb923c", "#f472b6", "#fde047"},
		},
		{
			Name:          "seoul-itaewon-light",
			DisplayName:   "Seoul Itaewon Light",
			Bg:            "#f8f7fb",
			SidebarBg:     "#efedf6",
			HeaderBg:      "#e5e2f0",
			TabBarBg:      "#efedf6",
			ButtonBg:      "#d8d3ea",
			ButtonFg:      "#1e1c36",
			TabInactiveBg: "#e9e6f3",
			Border:        "#beb9d9",
			FocusBorder:   "#7e22ce",
			Text:          "#22203b",
			BrightText:    "#100f21",
			MutedText:     "#565475",
			DimText:       "#767494",
			SelectionBg:   "#7e22ce",
			SelectionDim:  "#e5dbf5",
			SelectionFg:   "#ffffff",
			Accent:        "#92400e",
			Success:       "#0f766e",
			Warning:       "#a16207",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#7e22ce",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d7f0eb",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#7e22ce",
			DiffHunkBg:    "#e8ddf8",
			BranchBadgeBg: "#d1ebe6",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e7dbf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f6e7c2",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#a16207", "#7e22ce", "#0284c7", "#be123c", "#0f766e", "#c2410c", "#db2777", "#92400e"},
		},
		{
			Name:          "seoul-hongdae",
			DisplayName:   "Seoul Hongdae Dark",
			Bg:            "#191424",
			SidebarBg:     "#130f1c",
			HeaderBg:      "#0e0b15",
			TabBarBg:      "#130f1c",
			ButtonBg:      "#2e2442",
			ButtonFg:      "#faf5ff",
			TabInactiveBg: "#231c33",
			Border:        "#403359",
			FocusBorder:   "#f472b6",
			Text:          "#ede6fa",
			BrightText:    "#ffffff",
			MutedText:     "#a497bd",
			DimText:       "#7b6e94",
			SelectionBg:   "#db2777",
			SelectionDim:  "#2a203d",
			SelectionFg:   "#ffffff",
			Accent:        "#f472b6",
			Success:       "#a3e635",
			Warning:       "#facc15",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#c084fc",
			DiffAdd:       "#a3e635",
			DiffAddBg:     "#1d2e18",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#381926",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#18293d",
			BranchBadgeBg: "#243b1c",
			BranchBadgeFg: "#a3e635",
			RemoteBadgeBg: "#32224d",
			RemoteBadgeFg: "#c084fc",
			TagBadgeBg:    "#3d2138",
			TagBadgeFg:    "#f472b6",
			GraphColors:   [8]string{"#f472b6", "#38bdf8", "#a3e635", "#c084fc", "#facc15", "#fb923c", "#fb7185", "#22d3ee"},
		},
		{
			Name:          "seoul-hongdae-light",
			DisplayName:   "Seoul Hongdae Light",
			Bg:            "#faf6fc",
			SidebarBg:     "#f2ebf7",
			HeaderBg:      "#e9def2",
			TabBarBg:      "#f2ebf7",
			ButtonBg:      "#dfd0eb",
			ButtonFg:      "#251636",
			TabInactiveBg: "#ece2f3",
			Border:        "#c9b6db",
			FocusBorder:   "#db2777",
			Text:          "#2a1c3b",
			BrightText:    "#160d24",
			MutedText:     "#5e4d75",
			DimText:       "#7e6d94",
			SelectionBg:   "#db2777",
			SelectionDim:  "#f3d8ea",
			SelectionFg:   "#ffffff",
			Accent:        "#be185d",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#7e22ce",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#daf0df",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fae0e5",
			DiffHunk:      "#0284c7",
			DiffHunkBg:    "#d8ebfa",
			BranchBadgeBg: "#d4ecd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#ebdcf8",
			RemoteBadgeFg: "#7e22ce",
			TagBadgeBg:    "#f8dce9",
			TagBadgeFg:    "#9d174d",
			GraphColors:   [8]string{"#be185d", "#0284c7", "#15803d", "#7e22ce", "#b45309", "#c2410c", "#be123c", "#0891b2"},
		},
		{
			Name:          "seoul-cheonggyecheon",
			DisplayName:   "Seoul Cheonggyecheon Dark",
			Bg:            "#131b24",
			SidebarBg:     "#0e151d",
			HeaderBg:      "#0a0f16",
			TabBarBg:      "#0e151d",
			ButtonBg:      "#223040",
			ButtonFg:      "#f0f7fa",
			TabInactiveBg: "#1a2633",
			Border:        "#2f4154",
			FocusBorder:   "#fbbf24",
			Text:          "#dce8f2",
			BrightText:    "#ffffff",
			MutedText:     "#8ea3b8",
			DimText:       "#6a7f94",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#1b2938",
			SelectionFg:   "#ffffff",
			Accent:        "#2dd4bf",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#2dd4bf",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#132d27",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341a24",
			DiffHunk:      "#fbbf24",
			DiffHunkBg:    "#2d2718",
			BranchBadgeBg: "#173a32",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#272647",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3c3219",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#fbbf24", "#2dd4bf", "#60a5fa", "#a78bfa", "#fb923c", "#34d399", "#fb7185", "#38bdf8"},
		},
		{
			Name:          "seoul-cheonggyecheon-light",
			DisplayName:   "Seoul Cheonggyecheon Light",
			Bg:            "#f4f8fb",
			SidebarBg:     "#e9f0f5",
			HeaderBg:      "#dde7ee",
			TabBarBg:      "#e9f0f5",
			ButtonBg:      "#cfe0ea",
			ButtonFg:      "#122330",
			TabInactiveBg: "#e0eaf1",
			Border:        "#b2c6d4",
			FocusBorder:   "#0f766e",
			Text:          "#1a2b38",
			BrightText:    "#0b1721",
			MutedText:     "#4c6070",
			DimText:       "#6c808f",
			SelectionBg:   "#0f766e",
			SelectionDim:  "#cde8e4",
			SelectionFg:   "#ffffff",
			Accent:        "#0f766e",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#be123c",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3efe9",
			DiffDel:       "#be123c",
			DiffDelBg:     "#fbe0e5",
			DiffHunk:      "#b45309",
			DiffHunkBg:    "#f5e8cc",
			BranchBadgeBg: "#ceebe5",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5dcf7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f6e6c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#b45309", "#0f766e", "#2563eb", "#6d28d9", "#c2410c", "#0d9488", "#be123c", "#0284c7"},
		},
		{
			Name:          "seoul-jamsil-dark",
			DisplayName:   "Seoul Jamsil Dark",
			Bg:            "#101624",
			SidebarBg:     "#0c111c",
			HeaderBg:      "#080c14",
			TabBarBg:      "#0c111c",
			ButtonBg:      "#1f2b42",
			ButtonFg:      "#f0f6ff",
			TabInactiveBg: "#182136",
			Border:        "#2c3c5c",
			FocusBorder:   "#60a5fa",
			Text:          "#dce8fa",
			BrightText:    "#ffffff",
			MutedText:     "#8da3c4",
			DimText:       "#687d9c",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#19243b",
			SelectionFg:   "#ffffff",
			Accent:        "#60a5fa",
			Success:       "#2dd4bf",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#2dd4bf",
			DiffAddBg:     "#122d2d",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351925",
			DiffHunk:      "#60a5fa",
			DiffHunkBg:    "#152745",
			BranchBadgeBg: "#163939",
			BranchBadgeFg: "#2dd4bf",
			RemoteBadgeBg: "#272547",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3a2e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#60a5fa", "#2dd4bf", "#a78bfa", "#fb923c", "#38bdf8", "#fbbf24", "#fb7185", "#34d399"},
		},
		{
			Name:          "seoul-jamsil",
			DisplayName:   "Seoul Jamsil Light",
			Bg:            "#f5f8fc",
			SidebarBg:     "#ebf1f8",
			HeaderBg:      "#dfe8f2",
			TabBarBg:      "#ebf1f8",
			ButtonBg:      "#d1deed",
			ButtonFg:      "#132136",
			TabInactiveBg: "#e0e9f4",
			Border:        "#b5c6dc",
			FocusBorder:   "#2563eb",
			Text:          "#1c2b40",
			BrightText:    "#0b1626",
			MutedText:     "#4c607a",
			DimText:       "#6d819c",
			SelectionBg:   "#2563eb",
			SelectionDim:  "#cfe0f5",
			SelectionFg:   "#ffffff",
			Accent:        "#2563eb",
			Success:       "#0d9488",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d3f0ec",
			DiffDel:       "#dc2626",
			DiffDelBg:     "#fbe0e0",
			DiffHunk:      "#2563eb",
			DiffHunkBg:    "#d5e4fa",
			BranchBadgeBg: "#ceece7",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5dcf8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f8e5c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#2563eb", "#0d9488", "#6d28d9", "#c2410c", "#0284c7", "#b45309", "#dc2626", "#059669"},
		},
		{
			Name:          "jeju-seongsan-dark",
			DisplayName:   "Jeju Seongsan Dark",
			Bg:            "#151814",
			SidebarBg:     "#10130f",
			HeaderBg:      "#0b0d0a",
			TabBarBg:      "#10130f",
			ButtonBg:      "#272d24",
			ButtonFg:      "#f4f7ef",
			TabInactiveBg: "#1e231c",
			Border:        "#374033",
			FocusBorder:   "#34d399",
			Text:          "#e4eadc",
			BrightText:    "#fbfdf8",
			MutedText:     "#98a391",
			DimText:       "#727d6b",
			SelectionBg:   "#059669",
			SelectionDim:  "#21281f",
			SelectionFg:   "#ffffff",
			Accent:        "#fbbf24",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#2dd4bf",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#142e22",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351920",
			DiffHunk:      "#fbbf24",
			DiffHunkBg:    "#2f2816",
			BranchBadgeBg: "#193c2b",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#2a2745",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#3d3217",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#fbbf24", "#34d399", "#94a3b8", "#2dd4bf", "#fb923c", "#a78bfa", "#fb7185", "#4ade80"},
		},
		{
			Name:          "jeju-seongsan",
			DisplayName:   "Jeju Seongsan Light",
			Bg:            "#faf9f2",
			SidebarBg:     "#f2f0e4",
			HeaderBg:      "#eae7d7",
			TabBarBg:      "#f2f0e4",
			ButtonBg:      "#e0dcc8",
			ButtonFg:      "#21251d",
			TabInactiveBg: "#ebe8d8",
			Border:        "#c7c2aa",
			FocusBorder:   "#059669",
			Text:          "#262b21",
			BrightText:    "#11160e",
			MutedText:     "#596150",
			DimText:       "#798270",
			SelectionBg:   "#059669",
			SelectionDim:  "#d5ebde",
			SelectionFg:   "#ffffff",
			Accent:        "#059669",
			Success:       "#047857",
			Warning:       "#a16207",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#6d28d9",
			DiffAdd:       "#047857",
			DiffAddBg:     "#d6f0e2",
			DiffDel:       "#dc2626",
			DiffDelBg:     "#fbe0de",
			DiffHunk:      "#a16207",
			DiffHunkBg:    "#f5ecc8",
			BranchBadgeBg: "#d1ecdd",
			BranchBadgeFg: "#047857",
			RemoteBadgeBg: "#e6def5",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f5e8ba",
			TagBadgeFg:    "#854d0e",
			GraphColors:   [8]string{"#ca8a04", "#059669", "#334155", "#0e7490", "#c2410c", "#6d28d9", "#dc2626", "#047857"},
		},
		{
			Name:          "jeju-hyeopjae-dark",
			DisplayName:   "Jeju Hyeopjae Dark",
			Bg:            "#0f1c1d",
			SidebarBg:     "#0b1516",
			HeaderBg:      "#070f10",
			TabBarBg:      "#0b1516",
			ButtonBg:      "#1d3335",
			ButtonFg:      "#eefafa",
			TabInactiveBg: "#162729",
			Border:        "#2a474a",
			FocusBorder:   "#2dd4bf",
			Text:          "#d8f0f0",
			BrightText:    "#ffffff",
			MutedText:     "#87abae",
			DimText:       "#64868a",
			SelectionBg:   "#0d9488",
			SelectionDim:  "#182c2e",
			SelectionFg:   "#ffffff",
			Accent:        "#2dd4bf",
			Success:       "#34d399",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#34d399",
			DiffAddBg:     "#112e2a",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#341823",
			DiffHunk:      "#38bdf8",
			DiffHunkBg:    "#132b3d",
			BranchBadgeBg: "#153b35",
			BranchBadgeFg: "#34d399",
			RemoteBadgeBg: "#262847",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#392f18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#2dd4bf", "#38bdf8", "#34d399", "#fbbf24", "#a78bfa", "#fb923c", "#fb7185", "#22d3ee"},
		},
		{
			Name:          "jeju-hyeopjae",
			DisplayName:   "Jeju Hyeopjae Light",
			Bg:            "#f4fbfb",
			SidebarBg:     "#e8f5f5",
			HeaderBg:      "#dceeee",
			TabBarBg:      "#e8f5f5",
			ButtonBg:      "#cde6e6",
			ButtonFg:      "#10292b",
			TabInactiveBg: "#ddf0f0",
			Border:        "#add1d1",
			FocusBorder:   "#0d9488",
			Text:          "#163638",
			BrightText:    "#082022",
			MutedText:     "#486b6e",
			DimText:       "#698c8f",
			SelectionBg:   "#0d9488",
			SelectionDim:  "#cceae7",
			SelectionFg:   "#ffffff",
			Accent:        "#0d9488",
			Success:       "#0f766e",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d0f0eb",
			DiffDel:       "#dc2626",
			DiffDelBg:     "#fbe1e1",
			DiffHunk:      "#0284c7",
			DiffHunkBg:    "#d4eaf9",
			BranchBadgeBg: "#ccece7",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e5ddf8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f8e5c4",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#0d9488", "#0284c7", "#059669", "#b45309", "#6d28d9", "#c2410c", "#dc2626", "#0891b2"},
		},
		{
			Name:          "gyeongju-wolji",
			DisplayName:   "Gyeongju Wolji Dark",
			Bg:            "#131722",
			SidebarBg:     "#0e121b",
			HeaderBg:      "#0a0d14",
			TabBarBg:      "#0e121b",
			ButtonBg:      "#232a3d",
			ButtonFg:      "#f9f3e3",
			TabInactiveBg: "#1b2130",
			Border:        "#313b54",
			FocusBorder:   "#f5b942",
			Text:          "#e5e0d5",
			BrightText:    "#fffbf0",
			MutedText:     "#949cad",
			DimText:       "#6e778a",
			SelectionBg:   "#9a6c16",
			SelectionDim:  "#1e2436",
			SelectionFg:   "#ffffff",
			Accent:        "#f5b942",
			Success:       "#38b2ac",
			Warning:       "#f5b942",
			Danger:        "#f87171",
			Orange:        "#fb923c",
			Cyan:          "#4fd1c5",
			Purple:        "#b794f4",
			DiffAdd:       "#38b2ac",
			DiffAddBg:     "#142d2d",
			DiffDel:       "#f87171",
			DiffDelBg:     "#351b21",
			DiffHunk:      "#f5b942",
			DiffHunkBg:    "#2e2618",
			BranchBadgeBg: "#183a39",
			BranchBadgeFg: "#4fd1c5",
			RemoteBadgeBg: "#292647",
			RemoteBadgeFg: "#b794f4",
			TagBadgeBg:    "#3b3019",
			TagBadgeFg:    "#f5b942",
			GraphColors:   [8]string{"#f5b942", "#38b2ac", "#b794f4", "#60a5fa", "#fb923c", "#4fd1c5", "#f87171", "#fde68a"},
		},
		{
			Name:          "gyeongju-wolji-light",
			DisplayName:   "Gyeongju Wolji Light",
			Bg:            "#faf7ef",
			SidebarBg:     "#f2ede0",
			HeaderBg:      "#e8e1d0",
			TabBarBg:      "#f2ede0",
			ButtonBg:      "#dfd5bf",
			ButtonFg:      "#241f14",
			TabInactiveBg: "#ece5d4",
			Border:        "#c9bda2",
			FocusBorder:   "#9a6c16",
			Text:          "#29241a",
			BrightText:    "#14110b",
			MutedText:     "#5d5748",
			DimText:       "#7d7666",
			SelectionBg:   "#9a6c16",
			SelectionDim:  "#efe4c8",
			SelectionFg:   "#ffffff",
			Accent:        "#9a6c16",
			Success:       "#0f766e",
			Warning:       "#9a6c16",
			Danger:        "#c81e1e",
			Orange:        "#c2410c",
			Cyan:          "#0e7490",
			Purple:        "#6d28d9",
			DiffAdd:       "#0f766e",
			DiffAddBg:     "#d8efe9",
			DiffDel:       "#c81e1e",
			DiffDelBg:     "#fae0e0",
			DiffHunk:      "#9a6c16",
			DiffHunkBg:    "#f4e8ca",
			BranchBadgeBg: "#d2ebe4",
			BranchBadgeFg: "#0f766e",
			RemoteBadgeBg: "#e7dff7",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f4e4bf",
			TagBadgeFg:    "#7c520d",
			GraphColors:   [8]string{"#9a6c16", "#0f766e", "#6d28d9", "#1d4ed8", "#c2410c", "#0e7490", "#c81e1e", "#b45309"},
		},
		{
			Name:          "gangneung-gyeongpo-dark",
			DisplayName:   "Gangneung Gyeongpo Dark",
			Bg:            "#101622",
			SidebarBg:     "#0c111b",
			HeaderBg:      "#080c14",
			TabBarBg:      "#0c111b",
			ButtonBg:      "#1f2b40",
			ButtonFg:      "#eff5fc",
			TabInactiveBg: "#182233",
			Border:        "#2c3c57",
			FocusBorder:   "#60a5fa",
			Text:          "#dce7f5",
			BrightText:    "#ffffff",
			MutedText:     "#8ca1bd",
			DimText:       "#677b96",
			SelectionBg:   "#1d4ed8",
			SelectionDim:  "#192438",
			SelectionFg:   "#ffffff",
			Accent:        "#60a5fa",
			Success:       "#4ade80",
			Warning:       "#fbbf24",
			Danger:        "#fb7185",
			Orange:        "#fb923c",
			Cyan:          "#38bdf8",
			Purple:        "#a78bfa",
			DiffAdd:       "#4ade80",
			DiffAddBg:     "#132d22",
			DiffDel:       "#fb7185",
			DiffDelBg:     "#351924",
			DiffHunk:      "#60a5fa",
			DiffHunkBg:    "#152642",
			BranchBadgeBg: "#173b2b",
			BranchBadgeFg: "#4ade80",
			RemoteBadgeBg: "#272547",
			RemoteBadgeFg: "#a78bfa",
			TagBadgeBg:    "#392e18",
			TagBadgeFg:    "#fbbf24",
			GraphColors:   [8]string{"#60a5fa", "#4ade80", "#38bdf8", "#fbbf24", "#a78bfa", "#fb923c", "#fb7185", "#2dd4bf"},
		},
		{
			Name:          "gangneung-gyeongpo",
			DisplayName:   "Gangneung Gyeongpo Light",
			Bg:            "#f4f7fb",
			SidebarBg:     "#e9eff7",
			HeaderBg:      "#dde6f2",
			TabBarBg:      "#e9eff7",
			ButtonBg:      "#cfdceb",
			ButtonFg:      "#142238",
			TabInactiveBg: "#dfe8f3",
			Border:        "#b3c4d9",
			FocusBorder:   "#1d4ed8",
			Text:          "#1b2a40",
			BrightText:    "#0b1629",
			MutedText:     "#4c5f78",
			DimText:       "#6c7f99",
			SelectionBg:   "#1d4ed8",
			SelectionDim:  "#cfe0f7",
			SelectionFg:   "#ffffff",
			Accent:        "#1d4ed8",
			Success:       "#15803d",
			Warning:       "#b45309",
			Danger:        "#dc2626",
			Orange:        "#c2410c",
			Cyan:          "#0284c7",
			Purple:        "#6d28d9",
			DiffAdd:       "#15803d",
			DiffAddBg:     "#d7f0de",
			DiffDel:       "#dc2626",
			DiffDelBg:     "#fbe0e0",
			DiffHunk:      "#1d4ed8",
			DiffHunkBg:    "#d6e4fa",
			BranchBadgeBg: "#d1ecd9",
			BranchBadgeFg: "#15803d",
			RemoteBadgeBg: "#e5dcf8",
			RemoteBadgeFg: "#6d28d9",
			TagBadgeBg:    "#f7e5c3",
			TagBadgeFg:    "#92400e",
			GraphColors:   [8]string{"#1d4ed8", "#15803d", "#0284c7", "#b45309", "#6d28d9", "#c2410c", "#dc2626", "#0d9488"},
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

// PickRandomThemeForTime picks a random theme appropriate for the time of day:
// light themes during daytime (07:00-18:59) and dark themes during nighttime (19:00-06:59).
// It falls back to all themes if the filtered pool is empty, and returns (Theme{}, false)
// if themes is empty.
func PickRandomThemeForTime(themes []Theme, now time.Time, rng *rand.Rand) (Theme, bool) {
	if len(themes) == 0 {
		return Theme{}, false
	}
	isDay := now.Hour() >= 7 && now.Hour() < 19
	pool := make([]Theme, 0, len(themes))
	for _, t := range themes {
		if isLightHex(t.Bg) == isDay {
			pool = append(pool, t)
		}
	}
	if len(pool) == 0 {
		pool = themes
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	return pool[rng.Intn(len(pool))], true
}

// themeTerminalBackgroundHex returns the hex color used to synchronize the host
// terminal background (matching StyleStatusBar's HeaderBg, falling back to Bg,
// or "" if both are empty).
func themeTerminalBackgroundHex(t Theme) string {
	if hex := strings.TrimSpace(t.HeaderBg); hex != "" {
		return hex
	}
	if hex := strings.TrimSpace(t.Bg); hex != "" {
		return hex
	}
	return ""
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

type bgANSICacheKey struct {
	profile any
	bg      string
}

var bgANSIPrefixCache sync.Map

// bgANSIPrefix returns the ANSI SGR background escape prefix for bg.
func bgANSIPrefix(bg lipgloss.Color) string {
	key := bgANSICacheKey{profile: lipgloss.ColorProfile(), bg: string(bg)}
	if v, ok := bgANSIPrefixCache.Load(key); ok {
		return v.(string)
	}
	prefix := computeBgANSIPrefix(bg)
	bgANSIPrefixCache.Store(key, prefix)
	return prefix
}

func computeBgANSIPrefix(bg lipgloss.Color) string {
	if bg == "" {
		return ""
	}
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
	var out strings.Builder
	out.Grow(len(s) + len(bgANSI)*2 + 8)
	rem := s
	first := true
	for {
		if !first {
			out.WriteByte('\n')
		}
		first = false
		var line string
		if nl := strings.IndexByte(rem, '\n'); nl >= 0 {
			line = rem[:nl]
			rem = rem[nl+1:]
		} else {
			line = rem
			rem = ""
			paintSolidBgLine(&out, line, bgANSI)
			break
		}
		paintSolidBgLine(&out, line, bgANSI)
	}
	return out.String()
}

func paintSolidBgLine(out *strings.Builder, line, bgANSI string) {
	out.WriteString(bgANSI)
	i := 0
	for i < len(line) {
		if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && ((line[j] >= '0' && line[j] <= '9') || line[j] == ';') {
				j++
			}
			if j < len(line) && line[j] == 'm' {
				out.WriteString(line[i : j+1])
				params := line[i+2 : j]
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

func nextSGRToken(params string, pos int) (tok string, next int, ok bool) {
	if pos > len(params) {
		return "", pos, false
	}
	rem := params[pos:]
	if semi := strings.IndexByte(rem, ';'); semi >= 0 {
		return rem[:semi], pos + semi + 1, true
	}
	return rem, len(params) + 1, true
}

func skipSGRTokens(params string, pos, count int) int {
	for i := 0; i < count; i++ {
		_, next, ok := nextSGRToken(params, pos)
		if !ok {
			return next
		}
		pos = next
	}
	return pos
}

func sgrResetsBg(params string) bool {
	if params == "" {
		return true
	}
	resets := false
	pos := 0
	for {
		p, next, ok := nextSGRToken(params, pos)
		if !ok {
			break
		}
		pos = next
		switch p {
		case "", "0", "49":
			resets = true
		case "38":
			if nextTok, after, hasNext := nextSGRToken(params, pos); hasNext {
				if nextTok == "2" {
					pos = skipSGRTokens(params, after, 3)
				} else if nextTok == "5" {
					pos = skipSGRTokens(params, after, 1)
				}
			}
		case "48":
			resets = false
			if nextTok, after, hasNext := nextSGRToken(params, pos); hasNext {
				if nextTok == "2" {
					pos = skipSGRTokens(params, after, 3)
				} else if nextTok == "5" {
					pos = skipSGRTokens(params, after, 1)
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
