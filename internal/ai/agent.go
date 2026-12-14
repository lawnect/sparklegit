package ai

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// AgentAuto automatically selects the first installed supported AI CLI.
	AgentAuto = "auto"
	// AgentOff disables AI commit message generation.
	AgentOff = "off"
	// ModelDefault instructs the selected CLI to use its own configured default model.
	ModelDefault = "default"

	maxStatusBytes    = 4000
	maxRecentLogBytes = 2000
	maxDiffBytes      = 12000
	defaultTimeout    = 60 * time.Second
	listModelsTimeout = 4 * time.Second
)

// AgentInfo describes a built-in AI CLI integration option and its local availability.
type AgentInfo struct {
	ID        string
	Name      string
	Binary    string
	Installed bool
	Hint      string
}

type cliSpec struct {
	id         string
	name       string
	binary     string
	subcmd     string
	extraArgs  []string
	promptFlag string
	hint       string
}

var cliAgents = []cliSpec{
	{
		id:         "claude",
		name:       "Claude Code",
		binary:     "claude",
		extraArgs:  []string{"--tools", ""},
		promptFlag: "-p",
		hint:       "claude -p <prompt>",
	},
	{
		id:     "codex",
		name:   "Codex",
		binary: "codex",
		subcmd: "exec",
		hint:   "codex exec <prompt>",
	},
	{
		id:         "agy",
		name:       "Antigravity",
		binary:     "agy",
		promptFlag: "-p",
		hint:       "agy -p <prompt>",
	},
	{
		id:     "opencode",
		name:   "OpenCode",
		binary: "opencode",
		subcmd: "run",
		hint:   "opencode run <prompt>",
	},
}

var (
	claudePresetModels = []string{
		"sonnet",
		"haiku",
		"opus",
		"claude-sonnet-4-6",
		"claude-haiku-4-5",
		"claude-opus-4-6",
	}
	codexPresetModels = []string{
		"gpt-5-codex",
		"gpt-5.1-codex-mini",
		"o4-mini",
		"o3",
	}
	agyFallbackModels = []string{
		"gemini-2.5-pro",
		"gemini-2.5-flash",
		"claude-sonnet-4-6",
		"claude-opus-4-6",
	}
	opencodeFallbackModels = []string{
		"anthropic/claude-sonnet-4-5",
		"openai/gpt-5",
		"google/gemini-2.5-pro",
	}
)

// Package seams for testing without mutating global environment state.
var (
	lookPath    = exec.LookPath
	userHomeDir = os.UserHomeDir
)

func isBinaryInstalled(binary string) bool {
	if binary == "" {
		return false
	}
	_, err := lookPath(binary)
	return err == nil
}

func findSpec(id string) (cliSpec, bool) {
	for _, spec := range cliAgents {
		if spec.id == id {
			return spec, true
		}
	}
	return cliSpec{}, false
}

// AgentDisplayName returns the human-friendly provider label for an agent ID.
func AgentDisplayName(id string) string {
	norm := strings.ToLower(strings.TrimSpace(id))
	switch norm {
	case "", AgentAuto:
		return "Auto"
	case AgentOff:
		return "Off"
	}
	if spec, ok := findSpec(norm); ok && spec.name != "" {
		return spec.name
	}
	return id
}

// AvailableAgents checks PATH for each built-in AI CLI agent and returns the
// full ordered list of selectable agent options (including "auto" and "off").
func AvailableAgents() []AgentInfo {
	agents := make([]AgentInfo, 0, len(cliAgents)+2)

	var firstInstalled string
	cliInfos := make([]AgentInfo, 0, len(cliAgents))
	for _, spec := range cliAgents {
		installed := isBinaryInstalled(spec.binary)
		if installed && firstInstalled == "" {
			firstInstalled = spec.id
		}
		cliInfos = append(cliInfos, AgentInfo{
			ID:        spec.id,
			Name:      spec.name,
			Binary:    spec.binary,
			Installed: installed,
			Hint:      spec.hint,
		})
	}

	autoHint := "Auto-detect first installed CLI (claude, codex, agy, opencode)"
	if firstInstalled != "" {
		autoHint = fmt.Sprintf("Auto-detect (%s)", firstInstalled)
	}
	agents = append(agents, AgentInfo{
		ID:        AgentAuto,
		Name:      "Auto",
		Binary:    "",
		Installed: firstInstalled != "",
		Hint:      autoHint,
	})
	agents = append(agents, cliInfos...)
	agents = append(agents, AgentInfo{
		ID:        AgentOff,
		Name:      "Off",
		Binary:    "",
		Installed: false,
		Hint:      "Disabled",
	})

	return agents
}

// ResolveAgent resolves an agent setting ("auto", "claude", "codex", "agy",
// "opencode", or "off") to an installed CLI agent ID, or returns a clear error
// when disabled, unknown, or not installed.
func ResolveAgent(setting string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(setting))
	if normalized == "" {
		normalized = AgentAuto
	}

	if normalized == AgentOff {
		return "", errors.New("AI commit message generation is disabled (ai_agent=off)")
	}

	if normalized == AgentAuto {
		for _, spec := range cliAgents {
			if isBinaryInstalled(spec.binary) {
				return spec.id, nil
			}
		}
		return "", errors.New("no supported AI CLI agent found in PATH (tried: claude, codex, agy, opencode)")
	}

	spec, ok := findSpec(normalized)
	if !ok {
		return "", fmt.Errorf("unknown AI agent %q (supported: auto, claude, codex, agy, opencode, off)", setting)
	}
	if !isBinaryInstalled(spec.binary) {
		return "", fmt.Errorf("AI agent %q (%s) is not installed or not in PATH", spec.id, spec.binary)
	}
	return spec.id, nil
}

// BuildArgs constructs the CLI argument list for the given resolved agent ID,
// optional model name, and prompt.
func BuildArgs(agentID, model, prompt string) ([]string, error) {
	spec, ok := findSpec(strings.ToLower(strings.TrimSpace(agentID)))
	if !ok {
		return nil, fmt.Errorf("unknown AI agent %q", agentID)
	}

	args := make([]string, 0, 5+len(spec.extraArgs))
	if spec.subcmd != "" {
		args = append(args, spec.subcmd)
	}
	args = append(args, spec.extraArgs...)
	m := strings.TrimSpace(model)
	if m != "" && !strings.EqualFold(m, ModelDefault) {
		if !isValidModelName(m) {
			return nil, fmt.Errorf("invalid model name %q", m)
		}
		args = append(args, "--model", m)
	}
	if spec.promptFlag != "" {
		args = append(args, spec.promptFlag)
	}
	args = append(args, prompt)
	return args, nil
}

func isValidModelName(m string) bool {
	if m == "" || strings.HasPrefix(m, "-") {
		return false
	}
	for i := 0; i < len(m); i++ {
		c := m[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if isAlphaNum {
			continue
		}
		switch c {
		case '.', '_', '-', '/', ':', '@':
		default:
			return false
		}
	}
	return true
}

// ListModels returns selectable models for the resolved agent, always starting
// with "default", followed by dynamically discovered and/or curated presets
// deduplicated in order.
func ListModels(ctx context.Context, agentSetting string) []string {
	result := []string{ModelDefault}

	agentID, err := ResolveAgent(agentSetting)
	if err != nil {
		return result
	}

	if ctx == nil {
		ctx = context.Background()
	}

	var candidates []string
	switch agentID {
	case "agy":
		candidates = discoverCLIModels(ctx, "agy", "models")
		if len(candidates) == 0 {
			candidates = agyFallbackModels
		}
	case "opencode":
		candidates = discoverCLIModels(ctx, "opencode", "models")
		if len(candidates) == 0 {
			candidates = opencodeFallbackModels
		}
	case "codex":
		if configured := readCodexConfigModel(); configured != "" {
			candidates = append(candidates, configured)
		}
		candidates = append(candidates, codexPresetModels...)
	case "claude":
		candidates = claudePresetModels
	}

	return appendUniqueModels(result, candidates)
}

func discoverCLIModels(ctx context.Context, binary string, args ...string) []string {
	runCtx, cancel := context.WithTimeout(ctx, listModelsTimeout)
	defer cancel()

	out, err := exec.CommandContext(runCtx, binary, args...).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	return parseModelLines(string(out))
}

func parseModelLines(raw string) []string {
	normalized := stripANSI(raw)
	normalized = strings.ReplaceAll(normalized, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")

	var models []string
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if isSeparatorLine(trimmed) {
			continue
		}
		trimmed = stripListMarker(trimmed)
		if trimmed == "" || strings.HasSuffix(trimmed, ":") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		token := strings.TrimRight(fields[0], ",")
		if strings.HasPrefix(token, "-") || !isValidModelName(token) {
			continue
		}
		if isHeaderToken(token) || strings.EqualFold(token, ModelDefault) {
			continue
		}
		models = append(models, token)
	}
	return appendUniqueModels(nil, models)
}

func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			break
		}
		next := s[i+1]
		switch next {
		case '[':
			// CSI sequence: ESC [ <params 0x30-0x3f>* <intermediates 0x20-0x2f>* <final 0x40-0x7e>
			j := i + 2
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f {
				j++
			}
			if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
				i = j
			} else {
				i = j - 1
			}
		case ']':
			// OSC sequence: ESC ] ... (BEL or ST)
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j++
					break
				}
				j++
			}
			i = j
		default:
			// 2-byte ESC sequence
			i++
		}
	}
	return b.String()
}

func isSeparatorLine(line string) bool {
	hasChar := false
	for _, r := range line {
		switch r {
		case ' ', '\t', '-', '=', '_', '─', '━', '│', '+':
		default:
			return false
		}
		if r != ' ' && r != '\t' {
			hasChar = true
		}
	}
	return hasChar
}

func stripListMarker(line string) string {
	for _, prefix := range []string{"- ", "* ", "• ", "> ", "✓ "} {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return line
}

func isHeaderToken(token string) bool {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "model", "models", "id", "name", "available", "supported":
		return true
	default:
		return false
	}
}

func readCodexConfigModel() string {
	home, err := userHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		return ""
	}
	return parseCodexConfigModel(string(data))
}

func parseCodexConfigModel(tomlContent string) string {
	content := strings.ReplaceAll(tomlContent, "\r\n", "\n")
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			// Only inspect top-level keys before the first TOML section header.
			break
		}
		key, val, ok := strings.Cut(trimmed, "=")
		if !ok || strings.TrimSpace(key) != "model" {
			continue
		}
		val = stripTOMLComment(strings.TrimSpace(val))
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		return strings.TrimSpace(val)
	}
	return ""
}

func stripTOMLComment(val string) string {
	var quote byte
	escaped := false
	for i := 0; i < len(val); i++ {
		c := val[i]
		if quote != 0 {
			if quote == '"' && !escaped && c == '\\' {
				escaped = true
				continue
			}
			if !escaped && c == quote {
				quote = 0
			}
			escaped = false
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' {
			return val[:i]
		}
	}
	return val
}

func appendUniqueModels(base, extra []string) []string {
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, m := range base {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if _, ok := seen[m]; ok {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	for _, m := range extra {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if _, ok := seen[m]; ok {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	return out
}

// GenerateCommitMessage invokes the configured local AI CLI inside repoPath to
// generate a git commit subject and optional body from the provided git state.
func GenerateCommitMessage(ctx context.Context, agentSetting, model, repoPath, diff, statusSummary, recentLog, lang string) (subject, body string, err error) {
	prompt := buildCommitPrompt(diff, statusSummary, recentLog, lang)
	agentID, raw, err := runAgentPrompt(ctx, agentSetting, model, repoPath, prompt)
	if err != nil {
		return "", "", err
	}

	subject, body = ParseCommitMessage(raw)
	if subject == "" {
		return "", "", fmt.Errorf("%s returned an empty commit message", agentID)
	}
	return subject, body, nil
}

func runAgentPrompt(ctx context.Context, agentSetting, model, repoPath, prompt string) (string, string, error) {
	agentID, err := ResolveAgent(agentSetting)
	if err != nil {
		return "", "", err
	}

	spec, ok := findSpec(agentID)
	if !ok {
		return "", "", fmt.Errorf("internal error: missing spec for agent %q", agentID)
	}

	args, err := BuildArgs(agentID, model, prompt)
	if err != nil {
		return "", "", err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, spec.binary, args...)
	if strings.TrimSpace(repoPath) != "" {
		cmd.Dir = repoPath
	}

	out, err := cmd.Output()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return "", "", fmt.Errorf("%s timed out after %s", agentID, defaultTimeout)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if detail := strings.TrimSpace(string(exitErr.Stderr)); detail != "" {
				return "", "", fmt.Errorf("%s failed: %w: %s", agentID, err, detail)
			}
		}
		return "", "", fmt.Errorf("%s failed: %w", agentID, err)
	}

	return agentID, string(out), nil
}

// ParseCommitMessage cleans raw AI CLI output by stripping markdown code fences,
// wrapping quotes, and extra whitespace, then splits the first non-empty line
// as subject and any remaining lines as body.
func ParseCommitMessage(raw string) (subject, body string) {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}

	s = stripMarkdownFences(s)
	s = strings.TrimSpace(s)
	s = stripWrappingQuotes(s)
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}

	lines := strings.Split(s, "\n")
	subjectIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			subject = stripWrappingQuotes(trimmed)
			subjectIdx = i
			break
		}
	}
	if subjectIdx < 0 || subject == "" {
		return "", ""
	}

	var bodyLines []string
	started := false
	for _, line := range lines[subjectIdx+1:] {
		trimmedRight := strings.TrimRight(line, " \t")
		if !started {
			if strings.TrimSpace(trimmedRight) == "" {
				continue
			}
			started = true
		}
		bodyLines = append(bodyLines, trimmedRight)
	}
	for len(bodyLines) > 0 && strings.TrimSpace(bodyLines[len(bodyLines)-1]) == "" {
		bodyLines = bodyLines[:len(bodyLines)-1]
	}

	body = strings.Join(bodyLines, "\n")
	return subject, body
}

func buildCommitPrompt(diff, statusSummary, recentLog, lang string) string {
	var b strings.Builder

	b.WriteString("Write a git commit message for the changes below.\n")
	b.WriteString("Output ONLY the raw commit message. Do NOT include markdown code fences, quotes, preamble, or explanation.\n")
	b.WriteString("Format:\n")
	b.WriteString("- Line 1: concise subject (<= 72 chars, imperative mood) matching the style of the recent commits.\n")
	b.WriteString("- Optional: one blank line followed by concise bullet points for key details.\n")

	if langInstr := languageInstruction(lang); langInstr != "" {
		b.WriteString("- ")
		b.WriteString(langInstr)
		b.WriteByte('\n')
	}

	if s := strings.TrimSpace(statusSummary); s != "" {
		b.WriteString("\nGit status:\n")
		b.WriteString(truncateText(s, maxStatusBytes, "\n... (status truncated)"))
		b.WriteByte('\n')
	}

	if l := strings.TrimSpace(recentLog); l != "" {
		b.WriteString("\nRecent commits:\n")
		b.WriteString(truncateText(l, maxRecentLogBytes, "\n... (log truncated)"))
		b.WriteByte('\n')
	}

	if d := strings.TrimSpace(diff); d != "" {
		b.WriteString("\nDiff:\n")
		b.WriteString(truncateDiff(d, maxDiffBytes))
		b.WriteByte('\n')
	}

	return b.String()
}

func languageDisplayName(lang string) string {
	trimmed := strings.TrimSpace(lang)
	if trimmed == "" || strings.EqualFold(trimmed, "auto") {
		return ""
	}
	switch strings.ToLower(trimmed) {
	case "en":
		return "English"
	case "ko":
		return "Korean"
	case "ja":
		return "Japanese"
	case "zh-cn", "zh_cn", "zh":
		return "Simplified Chinese"
	case "es":
		return "Spanish"
	case "fr":
		return "French"
	case "de":
		return "German"
	default:
		return trimmed
	}
}

func languageInstruction(lang string) string {
	name := languageDisplayName(lang)
	if name == "" {
		return "Match the language of the repository's recent commits (default to English if unclear)."
	}
	return fmt.Sprintf("Write the commit message in %s unless the recent commits clearly follow a different language.", name)
}

func truncateDiff(diff string, maxBytes int) string {
	return truncateText(diff, maxBytes, "\n... (diff truncated)")
}

func truncateText(text string, maxBytes int, suffix string) string {
	if maxBytes <= 0 || len(text) <= maxBytes {
		return text
	}
	cut := maxBytes
	if maxBytes > len(suffix) {
		cut = maxBytes - len(suffix)
	}
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	if nl := strings.LastIndexByte(text[:cut], '\n'); nl > cut/2 {
		cut = nl
	}
	return text[:cut] + suffix
}

func stripMarkdownFences(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) == 0 {
		return s
	}

	first := strings.TrimSpace(lines[0])
	if strings.HasPrefix(first, "```") {
		lines = lines[1:]
		if len(lines) > 0 && isClosingFence(lines[len(lines)-1]) {
			lines = lines[:len(lines)-1]
		}
		return strings.Join(lines, "\n")
	}

	if openIdx, closeIdx, ok := findPreambleFencedBlock(lines); ok {
		return strings.Join(lines[openIdx+1:closeIdx], "\n")
	}

	if len(lines) > 1 && isClosingFence(lines[len(lines)-1]) && !hasOpeningFence(lines[:len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}

	return strings.Join(lines, "\n")
}

func hasOpeningFence(lines []string) bool {
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return true
		}
	}
	return false
}

func findPreambleFencedBlock(lines []string) (openIdx, closeIdx int, ok bool) {
	openIdx = -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			openIdx = i
			break
		}
	}
	if openIdx <= 0 {
		return 0, 0, false
	}

	// Ensure preamble before the fence is short and does not already look like
	// a subject + blank line + body commit message containing a code example.
	nonEmptyCount := 0
	totalBytes := 0
	sawBlankAfterText := false
	for _, line := range lines[:openIdx] {
		trimmed := strings.TrimSpace(line)
		totalBytes += len(line) + 1
		if trimmed == "" {
			if nonEmptyCount > 0 {
				sawBlankAfterText = true
			}
			continue
		}
		if sawBlankAfterText {
			return 0, 0, false
		}
		nonEmptyCount++
		if nonEmptyCount > 2 || totalBytes > 200 {
			return 0, 0, false
		}
	}
	if totalBytes > 200 {
		return 0, 0, false
	}

	for i := openIdx + 1; i < len(lines); i++ {
		if isClosingFence(lines[i]) {
			closeIdx = i
			break
		}
	}
	if closeIdx == 0 {
		return 0, 0, false
	}
	for _, trailing := range lines[closeIdx+1:] {
		if strings.TrimSpace(trailing) != "" {
			return 0, 0, false
		}
	}
	return openIdx, closeIdx, true
}

func isClosingFence(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "```" || (len(trimmed) >= 3 && strings.Trim(trimmed, "`") == "")
}

func stripWrappingQuotes(s string) string {
	if len(s) < 2 {
		return s
	}
	first, last := s[0], s[len(s)-1]
	if first != last {
		return s
	}
	switch first {
	case '"', '\'':
		return s[1 : len(s)-1]
	case '`':
		if strings.Count(s, "`") == 2 {
			return s[1 : len(s)-1]
		}
	}
	return s
}
