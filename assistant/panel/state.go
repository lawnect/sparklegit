// Package panel is the assistant's side panel: its state, its rendering and
// the steps of a conversation, shared by the applications that dock it.
package panel

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

// Hit is a clickable cell, relative to the panel.
type Hit struct {
	X1, X2 int
	Y      int
	ID     string
}

// Chip is a jump offered under a reply.
type Chip struct {
	Pill string
	Hit  NavHit
}

type Entry struct {
	Role          string            `json:"role"` // "user", "assistant", "command", "error"
	Content       string            `json:"content"`
	Command       string            `json:"command,omitempty"`
	SuggestedCmds []string          `json:"suggested_cmds,omitempty"`
	CmdStates     map[string]string `json:"cmd_states,omitempty"`
	CmdErrors     map[string]string `json:"cmd_errors,omitempty"`
	ElapsedMs     int64             `json:"elapsed_ms,omitempty"`
	CompletedAt   time.Time         `json:"completed_at,omitempty"`
}

type Session struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	UpdatedAt    time.Time `json:"updated_at"`
	CLISessionID string    `json:"cli_session_id,omitempty"`
	Entries      []Entry   `json:"entries"`
}

type CmdHit struct {
	Line    int
	X1      int
	X2      int
	MsgIdx  int
	CmdIdx  int
	Action  string // "approve", "reject", "starter"
	Command string
}

type NavChip struct {
	Kind    string // "commit", "issue", "pr", "file"
	Hash    string
	Short   string
	RelPath string
	Number  int
}

type NavHit struct {
	Line    int
	X1      int
	X2      int
	Kind    string // "commit", "issue", "pr", "file"
	Hash    string
	RelPath string
	Number  int
}

type BatchResult struct {
	Command string
	Status  string // "success", "error"
	Output  string
}

// Core is everything a chat holds apart from its stream.
type Core struct {
	Entries          []Entry
	SuggestedCmds    []string
	Sessions         []Session
	CurrentSessionID string
	CLISessionID     string
	HistoryOpen      bool
	HistoryCursor    int
	HistoryOffset    int
	HistBoxX1        int
	HistBoxY1        int
	HistBoxX2        int
	HistBoxY2        int
	HistListY        int
	HistListH        int
	HistSBX          int
	Loading          bool
	RunningCmd       bool
	BatchMsgIdx      int
	BatchQueue       []int
	BatchResults     []BatchResult
	ExplicitNewChat  bool
	StreamText       string
	StreamTool       string
	Cancel           context.CancelFunc
	VP               viewport.Model
	Input            textinput.Model
	Gen              int
	VPTopY           int
	VPHeight         int
	SBRelX           int
	InputBoxY1       int
	InputBoxY2       int
	InputTextX1      int
	InputTextX2      int
	ScreenX          int
	ScreenY          int
	BoxX1            int
	BoxY1            int
	BoxX2            int
	BoxY2            int
	PaneW            int
	PaneH            int
	PaneRelHits      []Hit
	VPCmdHits        []CmdHit
	VPNavHits        []NavHit
	VPStarterHits    []CmdHit
	LastNavClickKey  string
	LastNavClickTime time.Time
	LastWidth        int
	LastCount        int
	LastLoading      bool
	LastRunning      bool
	LastTheme        string
	LastTrans        bool
	LastLang         string
	LastWordWrap     bool
	LastAgentSetting string
	LastAgentBadge   string
	LastStarterSig   string
	LastSpinnerFrame string
	LastStreamLen    int
	LastStreamTool   string
	LastCmdSig       string
	LastAutoMode     bool
	LastDataSig      string
	ResolvedAgentID  string
	ContentDirty     bool
}

// State is a chat together with the channel its reply arrives on.
type State[M any] struct {
	Core
	StreamCh chan M
}

// New is an empty chat around an input.
func New[M any](input textinput.Model) State[M] {
	input.CharLimit = 500
	input.Width = 56
	return State[M]{Core: Core{VP: viewport.New(66, 12), Input: input, ContentDirty: true}}
}

// Colors are the palette the panel is drawn with.
type Colors struct {
	Purple, Blue, Cyan, Green, Red                     lipgloss.Color
	Text, TextBright, TextMuted, TextDim               lipgloss.Color
	SidebarBg, ButtonBg, ButtonFg, PanelHeaderBg       lipgloss.Color
	Border, BorderActive, SelectionBg, SelectionFg     lipgloss.Color
	SelectionDim, DiffHunkBg, DiffAddBg, BadgeRemoteBg lipgloss.Color
}

// Strings are the panel's labels in the current language.
type Strings struct {
	AssistantTitle, NewChat, NoSavedChats, AskRepo, ChatPlaceholder, AutoRun string
}

// Look is how one application draws the panel: its palette, labels and
// drawing helpers, so that it matches the rest of that application.
type Look struct {
	Colors      Colors
	Strings     Strings
	Text        func(key string) string // the less common labels
	Transparent bool
	Focused     bool
	WordWrap    bool
	ThemeName   string
	Lang        string
	Spinner     string // the current frame
	AutoRun     bool
	// FullCommands wraps a proposed command instead of cutting it short.
	FullCommands bool
	// DataSig changes when what chips and starters are made from changes.
	DataSig  string
	Badge    func() string
	Starters func() []string
	Chips    func(reply string, width int) []Chip

	Surface   func(fg, bg lipgloss.Color) lipgloss.Style
	Pad       func(s string, w int, bg lipgloss.Color) string
	PadStyled func(s string, w int, bg lipgloss.Color) string
	PadText   func(s string, w int) string
	Center    func(s string, w int, bg lipgloss.Color) string
	Opaque    func(s string, bg lipgloss.Color) string
	Solid     func(s string, bg lipgloss.Color) string
	Join      func(lines []string, w, h int, bg lipgloss.Color) string
	Truncate  func(s string, w int) string
	Wrap      func(s string, w int) []string
	Pill      func(icon, label string, fg lipgloss.Color, active bool) string
	Scrollbar func(height, total, offset, visible int, bg lipgloss.Color) []string
	Markdown  func(src string, width int) []string
	RelTime   func(time.Time) string
}

func (l *Look) chips(reply string, width int) []Chip {
	if l.Chips == nil {
		return nil
	}
	return l.Chips(reply, width)
}
