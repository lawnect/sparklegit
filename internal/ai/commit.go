package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/lawnect/sparklegit/assistant/agent"
)

const (
	maxStatusBytes    = 4000
	maxRecentLogBytes = 2000
	maxDiffBytes      = 12000
)

// GenerateCommitMessage invokes the configured local AI CLI inside repoPath to
// generate a git commit subject and optional body from the provided git state.
func GenerateCommitMessage(ctx context.Context, agentSetting, model, repoPath, diff, statusSummary, recentLog, lang string) (subject, body string, err error) {
	prompt := buildCommitPrompt(diff, statusSummary, recentLog, lang)
	agentID, raw, err := agent.RunPrompt(ctx, agentSetting, model, repoPath, prompt)
	if err != nil {
		return "", "", err
	}

	subject, body = ParseCommitMessage(raw)
	if subject == "" {
		return "", "", fmt.Errorf("%s returned an empty commit message", agentID)
	}
	return subject, body, nil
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

	if langInstr := agent.LanguageInstruction(lang); langInstr != "" {
		b.WriteString("- ")
		b.WriteString(langInstr)
		b.WriteByte('\n')
	}

	if s := strings.TrimSpace(statusSummary); s != "" {
		b.WriteString("\nGit status:\n")
		b.WriteString(agent.TruncateText(s, maxStatusBytes, "\n... (status truncated)"))
		b.WriteByte('\n')
	}

	if l := strings.TrimSpace(recentLog); l != "" {
		b.WriteString("\nRecent commits:\n")
		b.WriteString(agent.TruncateText(l, maxRecentLogBytes, "\n... (log truncated)"))
		b.WriteByte('\n')
	}

	if d := strings.TrimSpace(diff); d != "" {
		b.WriteString("\nDiff:\n")
		b.WriteString(truncateDiff(d, maxDiffBytes))
		b.WriteByte('\n')
	}

	return b.String()
}

func truncateDiff(diff string, maxBytes int) string {
	return agent.TruncateText(diff, maxBytes, "\n... (diff truncated)")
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
