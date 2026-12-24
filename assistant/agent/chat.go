package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	maxChatHistoryTurns = 10
	maxChatMessageBytes = 4000
	maxUIContextBytes   = 2500
	defaultChatTimeout  = 15 * time.Minute
)

// ChatContext carries the application and its live state for a chat turn.
type ChatContext struct {
	AgentSetting string
	Model        string
	Dir          string // where the CLI runs
	Branch       string
	Sections     []Section
	UIContext    string
	Lang         string
	SessionID    string
	AutoMode     bool
	Profile      Profile
}

// ChatMessage represents a single turn in a Git AI Helper conversation.
type ChatMessage struct {
	Role      string `json:"role,omitempty"` // "user", "assistant", "system"
	Content   string `json:"content,omitempty"`
	ElapsedMs int64  `json:"elapsed_ms,omitempty"`
}

// ChatReply holds the assistant's cleaned explanation, any safe git commands
// proposed in fenced code blocks, and the provider's native session ID if any.
type ChatReply struct {
	Text          string   // clean explanation for the user
	SuggestedCmds []string // parsed safe `git ...` commands proposed by the agent
	SessionID     string   // provider native session/conversation/thread ID
}

// ChatResponse is an alias for ChatReply.
type ChatResponse = ChatReply

// ChatStreamEvent represents a single incremental update emitted by SendChatStream.
type ChatStreamEvent struct {
	DeltaText  string // incremental text chunk to append
	ReplaceAll string // if non-empty, full accumulated text so far (for non-delta full-message snapshots)
	ToolStatus string // optional live tool indicator e.g. "Read", "Edit", "Bash"
	SessionID  string // extracted session/conversation/thread ID
	Done       bool
	Err        error
}

// SendChat invokes the configured local AI CLI inside chatCtx.Dir. When
// chatCtx.SessionID is set, it resumes the native CLI session with a lean
// follow-up prompt (live UI context delta + latest user message) and falls back
// once to a stateless full-prompt invocation if resuming fails.
func SendChat(ctx context.Context, chatCtx ChatContext, history []ChatMessage) (ChatReply, error) {
	return sendChatInternal(ctx, chatCtx, history, false, nil)
}

// SendChatStream invokes the configured local AI CLI in streaming mode inside
// chatCtx.Dir, emitting incremental ChatStreamEvent updates to onEvent
// as stdout NDJSON lines arrive. If a resumed stream exits non-zero before
// emitting any text, SendChatStream clears SessionID and retries once without
// the resume flag.
func SendChatStream(ctx context.Context, agentCfg, model string, chatCtx ChatContext, history []ChatMessage, onEvent func(ChatStreamEvent)) (ChatReply, error) {
	if strings.TrimSpace(agentCfg) != "" {
		chatCtx.AgentSetting = agentCfg
	}
	if strings.TrimSpace(model) != "" {
		chatCtx.Model = model
	}
	return sendChatInternal(ctx, chatCtx, history, true, onEvent)
}

func sendChatInternal(ctx context.Context, chatCtx ChatContext, history []ChatMessage, stream bool, onEvent func(ChatStreamEvent)) (ChatReply, error) {
	emit := func(ev ChatStreamEvent) {
		if onEvent != nil {
			onEvent(ev)
		}
	}

	agentID, err := ResolveAgent(chatCtx.AgentSetting)
	if err != nil {
		if stream {
			emit(ChatStreamEvent{Done: true, Err: err})
		}
		return ChatReply{}, err
	}
	spec, ok := findSpec(agentID)
	if !ok {
		err = fmt.Errorf("internal error: missing spec for agent %q", agentID)
		if stream {
			emit(ChatStreamEvent{Done: true, Err: err})
		}
		return ChatReply{}, err
	}

	sessionID := strings.TrimSpace(chatCtx.SessionID)
	if sessionID != "" && !isValidSessionID(sessionID) {
		sessionID = ""
	}

	prompt := ""
	if sessionID != "" {
		prompt = buildFollowUpPrompt(chatCtx, history)
		if prompt == "" {
			sessionID = ""
		}
	}
	if sessionID == "" {
		prompt = buildChatPrompt(chatCtx, history)
	}

	args, err := buildChatArgsForMode(agentID, chatCtx.Model, sessionID, prompt, stream, chatCtx.AutoMode, chatCtx.Profile)
	if err != nil {
		if stream {
			emit(ChatStreamEvent{Done: true, Err: err})
		}
		return ChatReply{}, err
	}

	if !stream {
		raw, runErr := runCLICommand(ctx, agentID, spec.binary, args, chatCtx.Dir)
		if runErr != nil && sessionID != "" {
			if ctx != nil && ctx.Err() != nil {
				return ChatReply{}, runErr
			}
			// Resume failed (e.g. expired or invalid session ID): clear SessionID
			// and retry once without resume using the full stateless prompt.
			sessionID = ""
			fullPrompt := buildChatPrompt(chatCtx, history)
			fallbackArgs, argErr := buildChatArgsForMode(agentID, chatCtx.Model, "", fullPrompt, false, chatCtx.AutoMode, chatCtx.Profile)
			if argErr != nil {
				return ChatReply{}, argErr
			}
			raw, runErr = runCLICommand(ctx, agentID, spec.binary, fallbackArgs, chatCtx.Dir)
		}
		if runErr != nil {
			return ChatReply{}, runErr
		}

		parsedText, parsedSessionID := parseAgentChatOutput(agentID, raw)
		if parsedSessionID == "" {
			parsedSessionID = sessionID
		}

		cleanText := normalizeChatText(parsedText)
		if cleanText == "" {
			return ChatReply{}, fmt.Errorf("%s returned an empty response", agentID)
		}

		return ChatReply{
			Text:          cleanText,
			SuggestedCmds: chatCtx.Profile.commands(cleanText),
			SessionID:     parsedSessionID,
		}, nil
	}

	parsedText, parsedSessionID, emittedText, runErr := runChatStream(ctx, agentID, spec.binary, args, chatCtx.Dir, onEvent)
	if runErr != nil && sessionID != "" && !emittedText {
		if ctx != nil && ctx.Err() != nil {
			emit(ChatStreamEvent{Done: true, Err: runErr})
			return ChatReply{}, runErr
		}
		// Resume failed before emitting text: clear SessionID and retry once
		// without the resume flag using the full stateless prompt.
		sessionID = ""
		fullPrompt := buildChatPrompt(chatCtx, history)
		fallbackArgs, argErr := buildChatArgsForMode(agentID, chatCtx.Model, "", fullPrompt, true, chatCtx.AutoMode, chatCtx.Profile)
		if argErr != nil {
			emit(ChatStreamEvent{Done: true, Err: argErr})
			return ChatReply{}, argErr
		}
		parsedText, parsedSessionID, _, runErr = runChatStream(ctx, agentID, spec.binary, fallbackArgs, chatCtx.Dir, onEvent)
	}
	if runErr != nil {
		emit(ChatStreamEvent{Done: true, Err: runErr})
		return ChatReply{}, runErr
	}

	if parsedSessionID == "" {
		parsedSessionID = sessionID
	}

	cleanText := normalizeChatText(parsedText)
	if cleanText == "" {
		err = fmt.Errorf("%s returned an empty response", agentID)
		emit(ChatStreamEvent{SessionID: parsedSessionID, Done: true, Err: err})
		return ChatReply{}, err
	}

	emit(ChatStreamEvent{
		SessionID: parsedSessionID,
		Done:      true,
	})

	return ChatReply{
		Text:          cleanText,
		SuggestedCmds: chatCtx.Profile.commands(cleanText),
		SessionID:     parsedSessionID,
	}, nil
}

func buildChatPrompt(chatCtx ChatContext, history []ChatMessage) string {
	var b strings.Builder

	if chatCtx.Profile.Guide != nil {
		b.WriteString(chatCtx.Profile.Guide(chatCtx))
	}

	if uiCtx := strings.TrimSpace(chatCtx.UIContext); uiCtx != "" {
		b.WriteString("\nLive UI screen context:\n")
		b.WriteString(TruncateText(uiCtx, maxUIContextBytes, "\n... (ui context truncated)"))
		b.WriteByte('\n')
	}

	for _, sec := range chatCtx.Sections {
		if body := strings.TrimSpace(sec.Body); body != "" {
			b.WriteString("\n" + sec.Title + ":\n")
			b.WriteString(TruncateText(body, sec.MaxBytes, sec.Cut))
			b.WriteByte('\n')
		}
	}

	recent := recentChatHistory(history, maxChatHistoryTurns)
	if len(recent) > 0 {
		b.WriteString("\nConversation:\n")
		for _, msg := range recent {
			b.WriteString(chatRoleLabel(msg.Role))
			b.WriteString(": ")
			b.WriteString(TruncateText(strings.TrimSpace(msg.Content), maxChatMessageBytes, "\n... (message truncated)"))
			b.WriteByte('\n')
		}
	}

	b.WriteString("\nRespond concisely to the user.\n")
	return b.String()
}

func buildFollowUpPrompt(chatCtx ChatContext, history []ChatMessage) string {
	var b strings.Builder

	if uiCtx := strings.TrimSpace(chatCtx.UIContext); uiCtx != "" {
		b.WriteString("Live UI screen context:\n")
		b.WriteString(TruncateText(uiCtx, maxUIContextBytes, "\n... (ui context truncated)"))
		b.WriteString("\n\n")
	}

	trailingSystems := trailingSystemMessages(history)
	for _, msg := range trailingSystems {
		b.WriteString(chatRoleLabel(msg.Role))
		b.WriteString(": ")
		b.WriteString(TruncateText(strings.TrimSpace(msg.Content), maxChatMessageBytes, "\n... (message truncated)"))
		b.WriteByte('\n')
	}
	if len(trailingSystems) > 0 {
		b.WriteByte('\n')
	}

	if latest := latestUserMessage(history); latest != "" {
		b.WriteString(TruncateText(latest, maxChatMessageBytes, "\n... (message truncated)"))
	}

	return strings.TrimSpace(b.String())
}

func trailingSystemMessages(history []ChatMessage) []ChatMessage {
	if len(history) == 0 {
		return nil
	}
	start := 0
	for i := len(history) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(history[i].Role), "assistant") {
			start = i + 1
			break
		}
	}
	var out []ChatMessage
	for _, msg := range history[start:] {
		if strings.EqualFold(strings.TrimSpace(msg.Role), "system") && strings.TrimSpace(msg.Content) != "" {
			out = append(out, msg)
		}
	}
	return out
}

func latestUserMessage(history []ChatMessage) string {
	for i := len(history) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(history[i].Role), "user") {
			if c := strings.TrimSpace(history[i].Content); c != "" {
				return c
			}
		}
	}
	for i := len(history) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(history[i].Role), "system") {
			continue
		}
		if c := strings.TrimSpace(history[i].Content); c != "" {
			return c
		}
	}
	return ""
}

func isValidSessionID(id string) bool {
	if id == "" || strings.HasPrefix(id, "-") {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c <= 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

func buildChatArgs(agentID, model, sessionID, prompt string) ([]string, error) {
	return buildChatArgsForMode(agentID, model, sessionID, prompt, false, false, Profile{})
}

func buildChatArgsForMode(agentID, model, sessionID, prompt string, stream, autoMode bool, profile Profile) ([]string, error) {
	id := strings.ToLower(strings.TrimSpace(agentID))
	if _, ok := findSpec(id); !ok {
		return nil, fmt.Errorf("unknown AI agent %q", agentID)
	}

	m := strings.TrimSpace(model)
	hasModel := m != "" && !strings.EqualFold(m, ModelDefault)
	if hasModel && !isValidModelName(m) {
		return nil, fmt.Errorf("invalid model name %q", m)
	}

	sid := strings.TrimSpace(sessionID)
	if sid != "" && !isValidSessionID(sid) {
		return nil, fmt.Errorf("invalid session ID %q", sid)
	}

	switch id {
	case "claude":
		var args []string
		if profile.NoLocalTools {
			// No tools at all, the user's MCP servers included.
			args = []string{"--tools", "", "--strict-mcp-config"}
		} else if autoMode {
			args = []string{
				"--permission-mode", "acceptEdits",
				"--allowedTools", "Read,Edit,Write,Glob,Grep,Bash",
			}
		} else {
			args = []string{
				"--tools", "Read,Glob,Grep",
				"--permission-mode", "plan",
			}
		}
		if hasModel {
			args = append(args, "--model", m)
		}
		if stream {
			args = append(args, "-p", prompt, "--output-format", "stream-json", "--verbose", "--include-partial-messages")
		} else {
			args = append(args, "-p", prompt, "--output-format", "json")
		}
		if sid != "" {
			args = append(args, "--resume", sid)
		}
		return args, nil

	case "agy":
		outFmt := "json"
		if stream {
			outFmt = "stream-json"
		}
		var args []string
		if autoMode {
			args = []string{"--mode", "accept-edits", "--dangerously-skip-permissions", "-p", prompt, "--output-format", outFmt}
		} else {
			args = []string{"--settings", profile.AGYSettings, "-p", prompt, "--output-format", outFmt}
		}
		if sid != "" {
			args = append(args, "--conversation", sid)
		}
		if hasModel {
			args = append(args, "--model", m)
		}
		return args, nil

	case "codex":
		sandboxMode := "read-only"
		if autoMode {
			sandboxMode = "workspace-write"
		}
		args := []string{"exec", "--sandbox", sandboxMode}
		if profile.NoLocalTools {
			args = append(args, "--skip-git-repo-check") // Dir is a scratch folder
		}
		if sid != "" {
			args = append(args, "resume")
		}
		args = append(args, "--json")
		if hasModel {
			args = append(args, "--model", m)
		}
		if sid != "" {
			args = append(args, sid)
		}
		args = append(args, prompt)
		return args, nil

	case "opencode":
		args := []string{"run", "--format", "json"}
		if sid != "" {
			args = append(args, "--session", sid)
		}
		if hasModel {
			args = append(args, "--model", m)
		}
		args = append(args, prompt)
		return args, nil

	default:
		return BuildArgs(id, model, prompt)
	}
}

const maxStreamLineBytes = 2 * 1024 * 1024 // 2 MiB

type streamState struct {
	accumulated          strings.Builder
	lastSnapshot         string
	finalResultText      string
	sessionID            string
	lastError            string
	hasDeltaStream       bool
	emittedAnyText       bool
	sawJSON              bool
	toolRanSinceLastText bool
	seenToolIDs          map[string]struct{}
}

func (s *streamState) recordToolDelta(dedupKey, toolName, summary string) (string, bool) {
	if dedupKey != "" {
		if s.seenToolIDs == nil {
			s.seenToolIDs = make(map[string]struct{})
		}
		if _, exists := s.seenToolIDs[dedupKey]; exists {
			return "", false
		}
		s.seenToolIDs[dedupKey] = struct{}{}
	}
	if summary == "" {
		summary = strings.TrimSpace(toolName)
	}
	if summary == "" {
		return "", false
	}
	prefix := "\n\n⚙ "
	if strings.HasSuffix(s.accumulated.String(), "\n\n") {
		prefix = "⚙ "
	}
	delta := prefix + summary + "\n\n"
	s.accumulated.WriteString(delta)
	s.emittedAnyText = true
	s.toolRanSinceLastText = false
	return delta, true
}

func (s *streamState) finalText() string {
	if s.accumulated.Len() > 0 {
		return s.accumulated.String()
	}
	if s.finalResultText != "" {
		return s.finalResultText
	}
	return s.lastSnapshot
}

func runChatStream(ctx context.Context, agentID, binary string, args []string, repoPath string, onEvent func(ChatStreamEvent)) (text string, sessionID string, emittedText bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, defaultChatTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, args...)
	if strings.TrimSpace(repoPath) != "" {
		cmd.Dir = repoPath
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", "", false, fmt.Errorf("%s stdout pipe failed: %w", agentID, err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return "", "", false, fmt.Errorf("%s failed to start: %w", agentID, err)
	}

	state := &streamState{}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxStreamLineBytes)
	for scanner.Scan() {
		events := parseStreamLine(agentID, state, scanner.Text())
		if onEvent != nil {
			for _, ev := range events {
				onEvent(ev)
			}
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()

	if waitErr != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return state.finalText(), state.sessionID, state.emittedAnyText, fmt.Errorf("%s timed out after %s", agentID, defaultChatTimeout)
		}
		var details []string
		if detail := strings.TrimSpace(state.lastError); detail != "" {
			details = append(details, detail)
		}
		if detail := strings.TrimSpace(stderrBuf.String()); detail != "" {
			details = append(details, detail)
		}
		if len(details) > 0 {
			return state.finalText(), state.sessionID, state.emittedAnyText, fmt.Errorf("%s failed: %w: %s", agentID, waitErr, strings.Join(details, "\n"))
		}
		return state.finalText(), state.sessionID, state.emittedAnyText, fmt.Errorf("%s failed: %w", agentID, waitErr)
	}
	if scanErr != nil {
		return state.finalText(), state.sessionID, state.emittedAnyText, fmt.Errorf("%s stream read failed: %w", agentID, scanErr)
	}
	if detail := strings.TrimSpace(state.lastError); detail != "" && state.accumulated.Len() == 0 {
		return state.finalText(), state.sessionID, state.emittedAnyText, fmt.Errorf("%s failed: %s", agentID, detail)
	}

	return state.finalText(), state.sessionID, state.emittedAnyText, nil
}

func parseStreamLine(agentID string, state *streamState, rawLine string) []ChatStreamEvent {
	if state == nil {
		state = &streamState{}
	}
	cleaned := stripANSI(strings.TrimSuffix(rawLine, "\r"))
	trimmed := strings.TrimSpace(cleaned)

	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj != nil {
			state.sawJSON = true
			switch strings.ToLower(strings.TrimSpace(agentID)) {
			case "claude":
				return parseClaudeStreamObj(state, obj)
			case "agy":
				return parseAgyStreamObj(state, obj)
			case "codex":
				return parseCodexStreamObj(state, obj)
			case "opencode":
				return parseOpenCodeStreamObj(state, obj)
			default:
				return parseGenericStreamObj(state, obj)
			}
		}
	}

	// Plain-text fallback line (non-JSON CLI or plain text output).
	if state.sawJSON && trimmed == "" {
		return nil
	}
	if trimmed == "" && !state.emittedAnyText {
		return nil
	}
	delta := cleaned
	if state.emittedAnyText {
		delta = "\n" + cleaned
	}
	state.accumulated.WriteString(delta)
	state.emittedAnyText = true
	return []ChatStreamEvent{{
		DeltaText: delta,
		SessionID: state.sessionID,
	}}
}

func parseClaudeStreamObj(state *streamState, obj map[string]any) []ChatStreamEvent {
	var events []ChatStreamEvent
	prevSess := state.sessionID
	if sid := extractStringField(obj, "session_id", "sessionId", "sessionID"); sid != "" {
		state.sessionID = sid
	}
	if state.sessionID != "" && state.sessionID != prevSess {
		events = append(events, ChatStreamEvent{SessionID: state.sessionID})
	}

	topType := extractStringField(obj, "type")
	if topType == "stream_event" {
		if inner, ok := obj["event"].(map[string]any); ok {
			return append(events, parseClaudeStreamEventPayload(state, inner)...)
		}
		return events
	}
	if topType == "content_block_start" || topType == "content_block_delta" {
		return append(events, parseClaudeStreamEventPayload(state, obj)...)
	}

	if topType == "assistant" {
		if msg, ok := obj["message"].(map[string]any); ok {
			if role := extractStringField(msg, "role"); role != "" && role != "assistant" {
				return events
			}
			snapshot, toolUses := extractContentBlocksAndTools(msg["content"])
			for _, tu := range toolUses {
				dedupKey := ""
				if tu.id != "" {
					dedupKey = "claude:" + tu.id
				}
				summary := formatToolSummary(tu.name, tu.input)
				if delta, ok := state.recordToolDelta(dedupKey, tu.name, summary); ok {
					events = append(events, ChatStreamEvent{
						DeltaText:  delta,
						ToolStatus: tu.name,
						SessionID:  state.sessionID,
					})
				} else if !state.hasDeltaStream && tu.name != "" {
					events = append(events, ChatStreamEvent{
						ToolStatus: tu.name,
						SessionID:  state.sessionID,
					})
				}
			}
			if !state.hasDeltaStream && snapshot != "" && snapshot != state.lastSnapshot {
				state.lastSnapshot = snapshot
				state.emittedAnyText = true
				if state.accumulated.Len() > 0 {
					state.accumulated.WriteString(snapshot)
				}
				events = append(events, ChatStreamEvent{
					ReplaceAll: snapshot,
					SessionID:  state.sessionID,
				})
			}
		}
		return events
	}

	if topType == "result" || topType == "" {
		if resText := extractTextFields(obj, "result", "text"); resText != "" {
			state.finalResultText = resText
			if !state.emittedAnyText {
				state.accumulated.WriteString(resText)
				state.emittedAnyText = true
				events = append(events, ChatStreamEvent{
					DeltaText: resText,
					SessionID: state.sessionID,
				})
			}
		}
		return events
	}

	return events
}

func parseClaudeStreamEventPayload(state *streamState, ev map[string]any) []ChatStreamEvent {
	evType := extractStringField(ev, "type")
	switch evType {
	case "content_block_start":
		cb, ok := ev["content_block"].(map[string]any)
		if !ok {
			return nil
		}
		cbType := extractStringField(cb, "type")
		if cbType == "tool_use" {
			state.toolRanSinceLastText = true
			if name := extractStringField(cb, "name"); name != "" {
				return []ChatStreamEvent{{
					ToolStatus: name,
					SessionID:  state.sessionID,
				}}
			}
		} else if cbType == "text" && state.accumulated.Len() > 0 {
			acc := state.accumulated.String()
			var sep string
			if state.toolRanSinceLastText {
				if !strings.HasSuffix(acc, "\n\n") {
					if strings.HasSuffix(acc, "\n") {
						sep = "\n"
					} else {
						sep = "\n\n"
					}
				}
				state.toolRanSinceLastText = false
			} else if !strings.HasSuffix(acc, "\n") {
				sep = "\n"
			}
			if sep != "" {
				state.accumulated.WriteString(sep)
				return []ChatStreamEvent{{
					DeltaText: sep,
					SessionID: state.sessionID,
				}}
			}
		}
	case "content_block_delta":
		delta, ok := ev["delta"].(map[string]any)
		if !ok {
			return nil
		}
		deltaType := extractStringField(delta, "type")
		if deltaType == "" || deltaType == "text_delta" {
			if rawText, ok := delta["text"].(string); ok && rawText != "" {
				state.hasDeltaStream = true
				state.emittedAnyText = true
				state.accumulated.WriteString(rawText)
				return []ChatStreamEvent{{
					DeltaText: rawText,
					SessionID: state.sessionID,
				}}
			}
		}
	}
	return nil
}

type streamToolUse struct {
	id    string
	name  string
	input map[string]any
}

const maxToolSummaryDetailRunes = 60

func formatToolSummary(toolName string, input map[string]any) string {
	name := strings.TrimSpace(toolName)
	if name == "" {
		name = "Tool"
	}
	displayName, detail := formatToolNameAndDetail(name, input)
	if detail == "" {
		return displayName
	}
	return displayName + ": " + detail
}

func formatToolNameAndDetail(toolName string, input map[string]any) (displayName, detail string) {
	displayName = toolName
	var raw string
	switch toolName {
	case "run_command":
		displayName = "Bash"
		raw = extractStringField(input, "CommandLine", "command")
	case "view_file", "read_file":
		displayName = "Read"
		raw = extractStringField(input, "AbsolutePath", "Path", "TargetFile", "file_path", "path", "file")
	case "write_to_file", "write_file":
		displayName = "Write"
		raw = extractStringField(input, "TargetFile", "Path", "file_path", "path", "file")
	case "replace_file_content", "multi_replace_file_content", "edit_file":
		displayName = "Edit"
		raw = extractStringField(input, "TargetFile", "Path", "file_path", "path", "file")
	case "grep_search":
		displayName = "Grep"
		raw = extractStringField(input, "Query", "SearchPath", "query", "pattern", "path")
	case "find_by_name":
		displayName = "Find"
		raw = extractStringField(input, "SearchDirectory", "DirectoryPath", "Pattern", "pattern", "path")
	case "list_dir":
		displayName = "List"
		raw = extractStringField(input, "SearchDirectory", "DirectoryPath", "Pattern", "path", "pattern")
	}
	if raw != "" {
		return displayName, truncateSingleLine(raw, maxToolSummaryDetailRunes)
	}
	return displayName, extractToolDetail(input)
}

func extractToolDetail(input map[string]any) string {
	if len(input) == 0 {
		return ""
	}
	raw := extractStringField(input,
		"command",
		"CommandLine",
		"file_path",
		"AbsolutePath",
		"TargetFile",
		"Path",
		"path",
		"file",
		"pattern",
		"Pattern",
		"query",
		"Query",
		"SearchPath",
		"SearchDirectory",
		"DirectoryPath",
		"url",
		"description",
	)
	if raw == "" {
		return ""
	}
	return truncateSingleLine(raw, maxToolSummaryDetailRunes)
}

func truncateSingleLine(s string, maxRunes int) string {
	single := strings.Join(strings.Fields(s), " ")
	if maxRunes <= 0 {
		return single
	}
	runes := []rune(single)
	if len(runes) <= maxRunes {
		return single
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func extractContentBlocksAndTools(v any) (text string, tools []streamToolUse) {
	switch val := v.(type) {
	case string:
		if strings.TrimSpace(val) != "" {
			return val, nil
		}
	case []any:
		var parts []string
		for _, elem := range val {
			elemMap, ok := elem.(map[string]any)
			if !ok {
				if t := extractTextValue(elem); t != "" {
					parts = append(parts, t)
				}
				continue
			}
			elemType := extractStringField(elemMap, "type")
			switch elemType {
			case "tool_use":
				if name := extractStringField(elemMap, "name"); name != "" {
					input, _ := elemMap["input"].(map[string]any)
					tools = append(tools, streamToolUse{
						id:    extractStringField(elemMap, "id"),
						name:  name,
						input: input,
					})
				}
			case "reasoning", "thinking":
				continue
			default:
				if t := extractTextValue(elemMap); t != "" {
					parts = append(parts, t)
				}
			}
		}
		if len(parts) > 0 {
			text = strings.Join(parts, "\n")
		}
	}
	return text, tools
}

func parseAgyStreamObj(state *streamState, obj map[string]any) []ChatStreamEvent {
	var events []ChatStreamEvent
	prevSess := state.sessionID
	evName := extractStringField(obj, "event")

	if sid := extractStringField(obj, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
		state.sessionID = sid
	}
	switch evName {
	case "init":
		if initMap, ok := obj["init"].(map[string]any); ok {
			if sid := extractStringField(initMap, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
				state.sessionID = sid
			}
		}
	case "step_update":
		if stepUpdate, ok := obj["step_update"].(map[string]any); ok {
			if sid := extractStringField(stepUpdate, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
				state.sessionID = sid
			}
		}
	case "result":
		if resMap, ok := obj["result"].(map[string]any); ok {
			if sid := extractStringField(resMap, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
				state.sessionID = sid
			}
		}
	}

	if state.sessionID != "" && state.sessionID != prevSess {
		events = append(events, ChatStreamEvent{SessionID: state.sessionID})
	}

	switch evName {
	case "init":
		return events

	case "step_update":
		stepUpdate, ok := obj["step_update"].(map[string]any)
		if !ok {
			return events
		}
		stepType := extractStringField(stepUpdate, "step_type")
		switch stepType {
		case "agent_response":
			if textDelta, ok := stepUpdate["text_delta"].(string); ok && textDelta != "" {
				state.hasDeltaStream = true
				state.emittedAnyText = true
				var sep string
				if state.toolRanSinceLastText {
					if state.accumulated.Len() > 0 {
						acc := state.accumulated.String()
						if !strings.HasSuffix(acc, "\n\n") {
							if strings.HasSuffix(acc, "\n") {
								sep = "\n"
							} else {
								sep = "\n\n"
							}
						}
					}
					state.toolRanSinceLastText = false
				}
				delta := sep + textDelta
				state.accumulated.WriteString(delta)
				events = append(events, ChatStreamEvent{DeltaText: delta, SessionID: state.sessionID})
			}
		case "tool":
			toolInfo, _ := stepUpdate["tool_info"].(map[string]any)
			toolName := extractStringField(stepUpdate, "tool_name", "toolName", "name", "tool")
			if toolName == "" && toolInfo != nil {
				toolName = extractStringField(toolInfo, "name", "tool_name", "toolName", "tool")
			}
			var params map[string]any
			if toolInfo != nil {
				if p, ok := toolInfo["parameters"].(map[string]any); ok {
					params = p
				} else if p, ok := toolInfo["input"].(map[string]any); ok {
					params = p
				} else if p, ok := toolInfo["arguments"].(map[string]any); ok {
					params = p
				}
			}
			if params == nil {
				params = stepUpdate
			}
			dedupKey := ""
			if stepIdx, ok := stepUpdate["step_index"]; ok && stepIdx != nil {
				dedupKey = fmt.Sprintf("agy:step:%v:%s", stepIdx, toolName)
			}
			if toolName != "" {
				summary := formatToolSummary(toolName, params)
				ev := ChatStreamEvent{ToolStatus: toolName, SessionID: state.sessionID}
				if delta, ok := state.recordToolDelta(dedupKey, toolName, summary); ok {
					ev.DeltaText = delta
				}
				state.toolRanSinceLastText = true
				events = append(events, ev)
			}
		}
		return events

	case "result":
		if resMap, ok := obj["result"].(map[string]any); ok {
			if t := extractTextFields(resMap, "response", "text", "content", "result", "message"); t != "" {
				state.finalResultText = t
				if !state.emittedAnyText {
					state.accumulated.WriteString(t)
					state.emittedAnyText = true
					events = append(events, ChatStreamEvent{DeltaText: t, SessionID: state.sessionID})
				}
			}
			return events
		}
	}

	evType := extractStringField(obj, "type")
	if evType == "stream_event" {
		if inner, ok := obj["event"].(map[string]any); ok {
			return append(events, parseClaudeStreamEventPayload(state, inner)...)
		}
	}
	if evType == "content_block_start" || evType == "content_block_delta" {
		return append(events, parseClaudeStreamEventPayload(state, obj)...)
	}

	if evType == "tool_use" || evType == "tool_call" {
		if name := extractStringField(obj, "name", "tool", "tool_name", "toolName"); name != "" {
			dedupKey := ""
			if id := extractStringField(obj, "id", "tool_call_id", "call_id"); id != "" {
				dedupKey = "agy:" + id
			}
			input, _ := obj["input"].(map[string]any)
			if input == nil {
				input, _ = obj["arguments"].(map[string]any)
			}
			if input == nil {
				input = obj
			}
			summary := formatToolSummary(name, input)
			ev := ChatStreamEvent{ToolStatus: name, SessionID: state.sessionID}
			if delta, ok := state.recordToolDelta(dedupKey, name, summary); ok {
				ev.DeltaText = delta
			}
			return append(events, ev)
		}
	} else if toolName := extractStringField(obj, "tool_name", "toolName", "tool"); toolName != "" {
		events = append(events, ChatStreamEvent{ToolStatus: toolName, SessionID: state.sessionID})
	}

	if d, ok := obj["delta"].(string); ok && d != "" {
		state.hasDeltaStream = true
		state.emittedAnyText = true
		state.accumulated.WriteString(d)
		return append(events, ChatStreamEvent{DeltaText: d, SessionID: state.sessionID})
	}
	if dMap, ok := obj["delta"].(map[string]any); ok {
		if d, ok := dMap["text"].(string); ok && d != "" {
			state.hasDeltaStream = true
			state.emittedAnyText = true
			state.accumulated.WriteString(d)
			return append(events, ChatStreamEvent{DeltaText: d, SessionID: state.sessionID})
		}
	}

	if evType == "result" || evType == "done" || evType == "final" {
		if t := extractTextFields(obj, "result", "response", "text", "content", "message"); t != "" {
			state.finalResultText = t
			if !state.emittedAnyText {
				state.accumulated.WriteString(t)
				state.emittedAnyText = true
				events = append(events, ChatStreamEvent{DeltaText: t, SessionID: state.sessionID})
			}
		}
		return events
	}

	if evType == "assistant" || evType == "message" {
		if t := extractTextFields(obj, "text", "content", "response", "message"); t != "" && !state.hasDeltaStream && t != state.lastSnapshot {
			state.lastSnapshot = t
			state.emittedAnyText = true
			events = append(events, ChatStreamEvent{ReplaceAll: t, SessionID: state.sessionID})
		}
		return events
	}

	if t := extractTextFields(obj, "text", "response", "content", "result", "message"); t != "" {
		if !state.hasDeltaStream {
			if state.emittedAnyText && !strings.HasSuffix(state.accumulated.String(), "\n") && !strings.HasPrefix(t, "\n") {
				state.accumulated.WriteByte('\n')
				t = "\n" + t
			}
			state.accumulated.WriteString(t)
			state.emittedAnyText = true
			events = append(events, ChatStreamEvent{DeltaText: t, SessionID: state.sessionID})
		}
	}
	return events
}

func parseCodexStreamObj(state *streamState, obj map[string]any) []ChatStreamEvent {
	var events []ChatStreamEvent
	eventType := extractStringField(obj, "type")

	prevSess := state.sessionID
	if sid := extractStringField(obj, "thread_id", "threadId", "session_id", "sessionId", "sessionID"); sid != "" {
		state.sessionID = sid
	} else if eventType == "thread.started" {
		if threadMap, ok := obj["thread"].(map[string]any); ok {
			if sid := extractStringField(threadMap, "id", "thread_id", "threadId"); sid != "" {
				state.sessionID = sid
			}
		}
	}
	if state.sessionID != "" && state.sessionID != prevSess {
		events = append(events, ChatStreamEvent{SessionID: state.sessionID})
	}

	if d, ok := obj["delta"].(string); ok && d != "" {
		state.hasDeltaStream = true
		state.emittedAnyText = true
		state.accumulated.WriteString(d)
		return append(events, ChatStreamEvent{DeltaText: d, SessionID: state.sessionID})
	}

	if item, ok := obj["item"].(map[string]any); ok {
		itemType := extractStringField(item, "type")
		itemRole := extractStringField(item, "role")
		if toolLabel := codexToolLabel(itemType, item); toolLabel != "" {
			if eventType == "item.started" || eventType == "item.completed" || eventType == "" {
				summary := codexToolSummary(itemType, toolLabel, item)
				dedupKey := "codex-anon:" + summary
				if id := extractStringField(item, "id"); id != "" {
					dedupKey = "codex:" + id
				}
				ev := ChatStreamEvent{ToolStatus: toolLabel, SessionID: state.sessionID}
				if delta, ok := state.recordToolDelta(dedupKey, toolLabel, summary); ok {
					ev.DeltaText = delta
				}
				events = append(events, ev)
			}
			return events
		}
		if isIgnoredCodexItemType(itemType) {
			return events
		}
		if itemRole != "" && itemRole != "assistant" {
			return events
		}
		if itemType == "" || itemType == "agent_message" || itemType == "assistant_message" || itemType == "message" {
			if t := extractTextFields(item, "text", "content", "message", "result"); t != "" && !state.hasDeltaStream {
				delta := t
				if state.accumulated.Len() > 0 && !strings.HasSuffix(state.accumulated.String(), "\n") {
					delta = "\n\n" + t
				}
				state.accumulated.WriteString(delta)
				state.finalResultText = t
				state.emittedAnyText = true
				events = append(events, ChatStreamEvent{DeltaText: delta, SessionID: state.sessionID})
			}
		}
		return events
	}

	switch eventType {
	case "thread.started", "turn.started", "turn.completed", "reasoning", "thinking":
		return events
	}
	if role := extractStringField(obj, "role"); role != "" && role != "assistant" {
		return events
	}
	if t := extractTextFields(obj, "agent_message", "message", "result", "text", "content"); t != "" && !state.hasDeltaStream {
		state.accumulated.WriteString(t)
		state.emittedAnyText = true
		events = append(events, ChatStreamEvent{DeltaText: t, SessionID: state.sessionID})
	}
	return events
}

func codexToolLabel(itemType string, item map[string]any) string {
	switch itemType {
	case "command_execution":
		return "Bash"
	case "file_change":
		return "Edit"
	case "web_search":
		return "WebSearch"
	case "mcp_tool_call", "tool_call", "function_call":
		if name := extractStringField(item, "tool", "name"); name != "" {
			return name
		}
		return "Tool"
	default:
		return ""
	}
}

func codexToolSummary(itemType, toolLabel string, item map[string]any) string {
	var detail string
	switch itemType {
	case "command_execution":
		detail = extractStringField(item, "command")
	case "file_change":
		detail = extractStringField(item, "file_path", "path", "file")
		if detail == "" {
			if changes, ok := item["changes"].([]any); ok && len(changes) > 0 {
				if first, ok := changes[0].(map[string]any); ok {
					detail = extractStringField(first, "path", "file_path", "file")
				}
			}
		}
	case "web_search":
		detail = extractStringField(item, "query")
	default:
		if argsMap, ok := item["arguments"].(map[string]any); ok {
			detail = extractToolDetail(argsMap)
		} else if inputMap, ok := item["input"].(map[string]any); ok {
			detail = extractToolDetail(inputMap)
		} else {
			detail = extractToolDetail(item)
		}
	}
	if detail == "" {
		return toolLabel
	}
	return toolLabel + ": " + truncateSingleLine(detail, maxToolSummaryDetailRunes)
}

func parseOpenCodeStreamObj(state *streamState, obj map[string]any) []ChatStreamEvent {
	var events []ChatStreamEvent
	eventType := extractStringField(obj, "type")

	prevSess := state.sessionID
	if sid := extractStringField(obj, "sessionID", "session_id", "sessionId"); sid != "" {
		state.sessionID = sid
	} else if part, ok := obj["part"].(map[string]any); ok {
		if sid := extractStringField(part, "sessionID", "session_id", "sessionId"); sid != "" {
			state.sessionID = sid
		}
	}
	if state.sessionID != "" && state.sessionID != prevSess {
		events = append(events, ChatStreamEvent{SessionID: state.sessionID})
	}

	if eventType == "error" {
		if detail := extractOpenCodeError(obj); detail != "" {
			state.lastError = detail
		}
		return events
	}
	if eventType == "reasoning" || eventType == "thinking" {
		return events
	}
	if eventType == "tool_use" {
		name := extractStringField(obj, "tool", "name")
		part, _ := obj["part"].(map[string]any)
		if name == "" && part != nil {
			name = extractStringField(part, "tool", "name")
		}
		if name == "" {
			name = "Tool"
		}
		summary := formatToolSummary(name, extractOpenCodeToolInput(obj, part))
		dedupKey := ""
		if id := extractOpenCodeToolID(obj, part); id != "" {
			dedupKey = "opencode:" + id
		}
		ev := ChatStreamEvent{ToolStatus: name, SessionID: state.sessionID}
		if delta, ok := state.recordToolDelta(dedupKey, name, summary); ok {
			ev.DeltaText = delta
		}
		return append(events, ev)
	}

	if part, ok := obj["part"].(map[string]any); ok {
		partType := extractStringField(part, "type")
		switch partType {
		case "reasoning", "thinking", "step-start", "step-finish":
			return events
		case "tool", "tool-invocation":
			name := extractStringField(part, "tool", "name")
			if name == "" {
				name = "Tool"
			}
			summary := formatToolSummary(name, extractOpenCodeToolInput(obj, part))
			dedupKey := ""
			if id := extractOpenCodeToolID(obj, part); id != "" {
				dedupKey = "opencode:" + id
			}
			ev := ChatStreamEvent{ToolStatus: name, SessionID: state.sessionID}
			if delta, ok := state.recordToolDelta(dedupKey, name, summary); ok {
				ev.DeltaText = delta
			}
			return append(events, ev)
		}
		if t := extractTextFields(part, "text", "content", "result"); t != "" {
			delta := t
			if state.accumulated.Len() > 0 && !strings.HasSuffix(state.accumulated.String(), "\n") {
				delta = "\n" + t
			}
			state.accumulated.WriteString(delta)
			state.emittedAnyText = true
			return append(events, ChatStreamEvent{DeltaText: delta, SessionID: state.sessionID})
		}
	}

	if d, ok := obj["delta"].(string); ok && d != "" {
		state.hasDeltaStream = true
		state.emittedAnyText = true
		state.accumulated.WriteString(d)
		return append(events, ChatStreamEvent{DeltaText: d, SessionID: state.sessionID})
	}

	if t := extractTextFields(obj, "text", "content", "result", "response", "message"); t != "" {
		delta := t
		if state.accumulated.Len() > 0 && !strings.HasSuffix(state.accumulated.String(), "\n") {
			delta = "\n" + t
		}
		state.accumulated.WriteString(delta)
		state.emittedAnyText = true
		events = append(events, ChatStreamEvent{DeltaText: delta, SessionID: state.sessionID})
	}
	return events
}

func extractOpenCodeError(obj map[string]any) string {
	raw, ok := obj["error"]
	if !ok || raw == nil {
		raw, ok = obj["message"]
		if !ok {
			return ""
		}
	}
	if s, ok := raw.(string); ok {
		return strings.TrimSpace(s)
	}
	errObj, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	if msg := extractStringField(errObj, "message", "msg"); msg != "" {
		return strings.TrimSpace(msg)
	}
	if data, ok := errObj["data"].(map[string]any); ok {
		if msg := extractStringField(data, "message", "msg"); msg != "" {
			return strings.TrimSpace(msg)
		}
	}
	if resp, ok := errObj["response"].(map[string]any); ok {
		if body := extractStringField(resp, "body"); body != "" {
			var bodyObj map[string]any
			if json.Unmarshal([]byte(body), &bodyObj) == nil {
				if inner, ok := bodyObj["error"].(map[string]any); ok {
					if msg := extractStringField(inner, "message", "code"); msg != "" {
						return strings.TrimSpace(msg)
					}
				}
			}
		}
	}
	if name := extractStringField(errObj, "type", "name", "code", "detail"); name != "" {
		return strings.TrimSpace(name)
	}
	return ""
}

func extractAgentErrorDetail(agentID, raw string) string {
	if !strings.EqualFold(strings.TrimSpace(agentID), "opencode") {
		return ""
	}
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(stripANSI(line))
		if !strings.HasPrefix(trimmed, "{") {
			continue
		}
		var obj map[string]any
		if json.Unmarshal([]byte(trimmed), &obj) != nil || obj == nil {
			continue
		}
		if strings.EqualFold(extractStringField(obj, "type"), "error") {
			if detail := extractOpenCodeError(obj); detail != "" {
				return detail
			}
		}
	}
	return ""
}

func extractOpenCodeToolID(obj, part map[string]any) string {
	if part != nil {
		if id := extractStringField(part, "callID", "call_id", "id"); id != "" {
			return id
		}
	}
	return extractStringField(obj, "callID", "call_id", "id")
}

func extractOpenCodeToolInput(obj, part map[string]any) map[string]any {
	if part != nil {
		if st, ok := part["state"].(map[string]any); ok {
			if in, ok := st["input"].(map[string]any); ok {
				return in
			}
		}
		if in, ok := part["input"].(map[string]any); ok {
			return in
		}
	}
	if in, ok := obj["input"].(map[string]any); ok {
		return in
	}
	return nil
}

func parseGenericStreamObj(state *streamState, obj map[string]any) []ChatStreamEvent {
	var events []ChatStreamEvent
	prevSess := state.sessionID
	if sid := extractStringField(obj, "session_id", "sessionId", "sessionID", "conversation_id", "conversationId", "thread_id", "threadId"); sid != "" {
		state.sessionID = sid
	}
	if state.sessionID != "" && state.sessionID != prevSess {
		events = append(events, ChatStreamEvent{SessionID: state.sessionID})
	}
	if d, ok := obj["delta"].(string); ok && d != "" {
		state.hasDeltaStream = true
		state.emittedAnyText = true
		state.accumulated.WriteString(d)
		return append(events, ChatStreamEvent{DeltaText: d, SessionID: state.sessionID})
	}
	if t := extractTextFields(obj, "result", "text", "response", "content", "message"); t != "" {
		state.accumulated.WriteString(t)
		state.emittedAnyText = true
		events = append(events, ChatStreamEvent{DeltaText: t, SessionID: state.sessionID})
	}
	return events
}

func runCLICommand(ctx context.Context, agentID, binary string, args []string, repoPath string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, defaultChatTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, args...)
	if strings.TrimSpace(repoPath) != "" {
		cmd.Dir = repoPath
	}

	out, err := cmd.Output()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("%s timed out after %s", agentID, defaultChatTimeout)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			detail := strings.TrimSpace(string(exitErr.Stderr))
			if detail == "" {
				detail = extractAgentErrorDetail(agentID, string(out))
			}
			if detail != "" {
				return "", fmt.Errorf("%s failed: %w: %s", agentID, err, detail)
			}
		}
		return "", fmt.Errorf("%s failed: %w", agentID, err)
	}

	return string(out), nil
}

func parseAgentChatOutput(agentID, raw string) (text string, sessionID string) {
	cleaned := strings.TrimSpace(stripANSI(raw))
	if cleaned == "" {
		return "", ""
	}

	objs, nonJSONLines := parseJSONObjects(cleaned)
	if len(objs) == 0 {
		return raw, ""
	}

	switch strings.ToLower(strings.TrimSpace(agentID)) {
	case "claude":
		text, sessionID = extractClaudeJSON(objs)
	case "agy":
		text, sessionID = extractAgyJSON(objs)
	case "codex":
		text, sessionID = extractCodexJSON(objs)
	case "opencode":
		text, sessionID = extractOpenCodeJSON(objs)
	default:
		text, sessionID = extractGenericJSON(objs)
	}

	if text == "" && sessionID == "" && nonJSONLines > 0 {
		return raw, ""
	}
	return text, sessionID
}

func parseJSONObjects(cleaned string) ([]map[string]any, int) {
	var single map[string]any
	if err := json.Unmarshal([]byte(cleaned), &single); err == nil && single != nil {
		return []map[string]any{single}, 0
	}

	if strings.HasPrefix(cleaned, "[") {
		var arr []map[string]any
		if err := json.Unmarshal([]byte(cleaned), &arr); err == nil && len(arr) > 0 {
			objs := make([]map[string]any, 0, len(arr))
			for _, obj := range arr {
				if obj != nil {
					objs = append(objs, obj)
				}
			}
			if len(objs) > 0 {
				return objs, 0
			}
		}
	}

	normalized := strings.ReplaceAll(cleaned, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	var objs []map[string]any
	nonJSONLines := 0
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "{") {
			var obj map[string]any
			if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj != nil {
				objs = append(objs, obj)
				continue
			}
		}
		nonJSONLines++
	}
	return objs, nonJSONLines
}

func extractClaudeJSON(objs []map[string]any) (text, sessionID string) {
	for _, obj := range objs {
		if sid := extractStringField(obj, "session_id", "sessionId", "sessionID"); sid != "" {
			sessionID = sid
		}
		if t := extractTextFields(obj, "result", "text"); t != "" {
			text = t
			continue
		}
		if msg, ok := obj["message"]; ok {
			if msgMap, ok := msg.(map[string]any); ok {
				if role := extractStringField(msgMap, "role"); role != "" && role != "assistant" {
					continue
				}
			}
			if t := extractTextValue(msg); t != "" {
				text = t
				continue
			}
		}
		if t := extractTextValue(obj["content"]); t != "" {
			text = t
		}
	}
	return text, sessionID
}

func extractAgyJSON(objs []map[string]any) (text, sessionID string) {
	for _, obj := range objs {
		if sid := extractStringField(obj, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
			sessionID = sid
		}
		evName := extractStringField(obj, "event")
		switch evName {
		case "init":
			if initMap, ok := obj["init"].(map[string]any); ok {
				if sid := extractStringField(initMap, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
					sessionID = sid
				}
			}
			continue
		case "step_update":
			if stepMap, ok := obj["step_update"].(map[string]any); ok {
				if sid := extractStringField(stepMap, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
					sessionID = sid
				}
			}
			continue
		case "result":
			if resMap, ok := obj["result"].(map[string]any); ok {
				if sid := extractStringField(resMap, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
					sessionID = sid
				}
				if t := extractTextFields(resMap, "response", "text", "content", "result", "message"); t != "" {
					text = t
				}
				continue
			}
		}
		if resMap, ok := obj["result"].(map[string]any); ok {
			if sid := extractStringField(resMap, "conversation_id", "conversationId", "conversationID", "session_id", "sessionId", "sessionID"); sid != "" {
				sessionID = sid
			}
			if t := extractTextFields(resMap, "response", "text", "content", "result", "message"); t != "" {
				text = t
				continue
			}
		}
		if t := extractTextFields(obj, "result", "response", "text", "content", "message"); t != "" {
			text = t
		}
	}
	return text, sessionID
}

func extractCodexJSON(objs []map[string]any) (text, sessionID string) {
	for _, obj := range objs {
		eventType := extractStringField(obj, "type")
		if sid := extractStringField(obj, "thread_id", "threadId", "session_id", "sessionId", "sessionID"); sid != "" {
			sessionID = sid
		} else if eventType == "thread.started" {
			if threadMap, ok := obj["thread"].(map[string]any); ok {
				if sid := extractStringField(threadMap, "id", "thread_id", "threadId"); sid != "" {
					sessionID = sid
				}
			}
		}

		if item, ok := obj["item"].(map[string]any); ok {
			itemType := extractStringField(item, "type")
			itemRole := extractStringField(item, "role")
			if isIgnoredCodexItemType(itemType) {
				continue
			}
			if itemRole != "" && itemRole != "assistant" {
				continue
			}
			if itemType == "" || itemType == "agent_message" || itemType == "assistant_message" || itemType == "message" {
				if t := extractTextFields(item, "text", "content", "message", "result"); t != "" {
					text = t
				}
			}
			continue
		}

		switch eventType {
		case "thread.started", "turn.started", "turn.completed", "reasoning", "thinking":
			continue
		}
		if role := extractStringField(obj, "role"); role != "" && role != "assistant" {
			continue
		}
		if t := extractTextFields(obj, "agent_message", "message", "result", "text", "content"); t != "" {
			text = t
		}
	}
	return text, sessionID
}

func isIgnoredCodexItemType(itemType string) bool {
	switch itemType {
	case "reasoning", "thinking", "command_execution", "tool_call", "function_call", "file_change", "mcp_tool_call", "web_search":
		return true
	default:
		return false
	}
}

func extractOpenCodeJSON(objs []map[string]any) (text, sessionID string) {
	var parts []string
	var fallbackText string

	for _, obj := range objs {
		eventType := extractStringField(obj, "type")
		if sid := extractStringField(obj, "sessionID", "session_id", "sessionId"); sid != "" {
			sessionID = sid
		} else if part, ok := obj["part"].(map[string]any); ok {
			if sid := extractStringField(part, "sessionID", "session_id", "sessionId"); sid != "" {
				sessionID = sid
			}
		}

		if eventType == "reasoning" || eventType == "thinking" || eventType == "tool_use" {
			continue
		}

		if part, ok := obj["part"].(map[string]any); ok {
			partType := extractStringField(part, "type")
			if partType == "reasoning" || partType == "thinking" || partType == "step-start" || partType == "step-finish" || partType == "tool" || partType == "tool-invocation" {
				continue
			}
			if t := extractTextFields(part, "text", "content", "result"); t != "" {
				parts = append(parts, t)
				continue
			}
		}

		if t := extractTextFields(obj, "text", "content", "result", "response", "message"); t != "" {
			fallbackText = t
		}
	}

	if len(parts) > 0 {
		return strings.Join(parts, "\n"), sessionID
	}
	return fallbackText, sessionID
}

func extractGenericJSON(objs []map[string]any) (text, sessionID string) {
	for _, obj := range objs {
		if sid := extractStringField(obj, "session_id", "sessionId", "sessionID", "conversation_id", "conversationId", "thread_id", "threadId"); sid != "" {
			sessionID = sid
		}
		if t := extractTextFields(obj, "result", "text", "response", "content", "message"); t != "" {
			text = t
		}
	}
	return text, sessionID
}

func extractStringField(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k]; ok {
			if s, ok := v.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func extractTextFields(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k]; ok {
			if t := extractTextValue(v); t != "" {
				return t
			}
		}
	}
	return ""
}

func extractTextValue(v any) string {
	switch val := v.(type) {
	case string:
		if strings.TrimSpace(val) != "" {
			return val
		}
	case []any:
		var parts []string
		for _, elem := range val {
			if t := extractTextValue(elem); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	case map[string]any:
		elemType := extractStringField(val, "type")
		if elemType == "reasoning" || elemType == "thinking" {
			return ""
		}
		return extractTextFields(val, "text", "result", "response", "content", "message")
	}
	return ""
}

func ChatLanguageInstruction(lang string) string {
	name := languageDisplayName(lang)
	if name == "" {
		return "Respond concisely in the user's language (default to English if unclear)."
	}
	return fmt.Sprintf("Respond concisely in %s.", name)
}

func recentChatHistory(history []ChatMessage, limit int) []ChatMessage {
	if limit <= 0 || len(history) == 0 {
		return nil
	}
	nonEmpty := make([]ChatMessage, 0, len(history))
	for _, msg := range history {
		if strings.TrimSpace(msg.Content) == "" {
			continue
		}
		nonEmpty = append(nonEmpty, msg)
	}
	if len(nonEmpty) > limit {
		nonEmpty = nonEmpty[len(nonEmpty)-limit:]
	}
	return nonEmpty
}

func chatRoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "assistant":
		return "Assistant"
	case "system":
		return "System"
	default:
		return "User"
	}
}

func normalizeChatText(raw string) string {
	s := stripANSI(raw)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

func ParseOpeningFence(trimmedLine string) (fenceLen int, tag string, ok bool) {
	for fenceLen < len(trimmedLine) && trimmedLine[fenceLen] == '`' {
		fenceLen++
	}
	if fenceLen < 3 {
		return 0, "", false
	}
	rest := strings.TrimSpace(trimmedLine[fenceLen:])
	// Markdown backtick info strings cannot contain backticks.
	if strings.ContainsRune(rest, '`') {
		return 0, "", false
	}
	if fields := strings.Fields(rest); len(fields) > 0 {
		tag = strings.ToLower(fields[0])
	}
	return fenceLen, tag, true
}

func IsClosingFence(trimmedLine string, minLen int) bool {
	if len(trimmedLine) < minLen {
		return false
	}
	return strings.Trim(trimmedLine, "`") == ""
}
