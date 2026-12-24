package panel

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MaxSessions is how many saved chats are kept.
const MaxSessions = 50

func (e Entry) clone() Entry {
	cp := e
	if len(e.SuggestedCmds) > 0 {
		cp.SuggestedCmds = append([]string(nil), e.SuggestedCmds...)
	}
	if len(e.CmdStates) > 0 {
		cp.CmdStates = make(map[string]string, len(e.CmdStates))
		for k, v := range e.CmdStates {
			cp.CmdStates[k] = v
		}
	}
	if len(e.CmdErrors) > 0 {
		cp.CmdErrors = make(map[string]string, len(e.CmdErrors))
		for k, v := range e.CmdErrors {
			cp.CmdErrors[k] = v
		}
	}
	return cp
}

func sortSessions(s []Session) []Session {
	sort.SliceStable(s, func(i, j int) bool { return s[i].UpdatedAt.After(s[j].UpdatedAt) })
	if len(s) > MaxSessions {
		s = s[:MaxSessions]
	}
	return s
}

// Save puts the current chat into the history, titled by its first question,
// or fallback.
func (st *Core) Save(fallback string, truncate func(string, int) string) {
	if len(st.Entries) == 0 {
		return
	}
	if st.CurrentSessionID == "" {
		st.CurrentSessionID = fmt.Sprintf("chat-%d", time.Now().UnixNano())
	}
	title := ""
	for _, e := range st.Entries {
		if e.Role == "user" && strings.TrimSpace(e.Content) != "" {
			title = strings.Join(strings.Fields(e.Content), " ")
			break
		}
	}
	if title == "" {
		title = fallback
	}
	entries := make([]Entry, len(st.Entries))
	for i, e := range st.Entries {
		entries[i] = e.clone()
	}
	sess := Session{ID: st.CurrentSessionID, Title: truncate(title, 64), UpdatedAt: time.Now(), CLISessionID: st.CLISessionID, Entries: entries}
	for i := range st.Sessions {
		if st.Sessions[i].ID == sess.ID {
			st.Sessions[i] = sess
			st.Sessions = sortSessions(st.Sessions)
			return
		}
	}
	st.Sessions = sortSessions(append([]Session{sess}, st.Sessions...))
}

// Restore takes a saved history, unless there is one already. It reports
// whether the newest chat should be opened.
func (st *Core) Restore(raw []byte) bool {
	if len(raw) == 0 || len(st.Sessions) > 0 {
		return false
	}
	var sessions []Session
	if json.Unmarshal(raw, &sessions) != nil || len(sessions) == 0 {
		return false
	}
	st.Sessions = sortSessions(sessions)
	return len(st.Entries) == 0 && !st.Loading && !st.RunningCmd && !st.ExplicitNewChat
}

// ForgetBatch drops the commands queued to run.
func (st *Core) ForgetBatch() {
	st.BatchMsgIdx, st.BatchQueue, st.BatchResults = -1, nil, nil
}

// EndStream marks the reply as over.
func (st *Core) EndStream() {
	st.Loading, st.StreamText, st.StreamTool = false, "", ""
}

// Load opens saved chat idx.
func (st *Core) Load(idx int, fallback string, truncate func(string, int) string) bool {
	if idx < 0 || idx >= len(st.Sessions) {
		return false
	}
	target := st.Sessions[idx]
	if target.ID != st.CurrentSessionID && len(st.Entries) > 0 {
		st.Save(fallback, truncate)
	}
	entries := make([]Entry, len(target.Entries))
	var last []string
	for i, e := range target.Entries {
		entries[i] = e.clone()
		if e.Role == "assistant" {
			last = entries[i].SuggestedCmds
		}
	}
	st.Gen++
	st.ExplicitNewChat, st.RunningCmd = false, false
	st.ForgetBatch()
	st.EndStream()
	st.CurrentSessionID, st.CLISessionID = target.ID, target.CLISessionID
	st.Entries, st.SuggestedCmds = entries, last
	st.HistoryOpen, st.ContentDirty = false, true
	st.VP.GotoBottom()
	return true
}

// Reset starts a new chat; the caller saves the old one first.
func (st *Core) Reset() {
	st.Gen++
	st.ExplicitNewChat = true
	st.CurrentSessionID, st.CLISessionID = "", ""
	st.HistoryOpen, st.RunningCmd = false, false
	st.Entries, st.SuggestedCmds = nil, nil
	st.VPCmdHits, st.VPNavHits, st.VPStarterHits = nil, nil, nil
	st.ForgetBatch()
	st.EndStream()
	st.ContentDirty = true
	st.VP.SetContent("")
	st.VP.GotoTop()
}

// Pending are the commands of entry msgIdx that still wait for an answer.
func (st *Core) Pending(msgIdx int) []int {
	if msgIdx < 0 || msgIdx >= len(st.Entries) {
		return nil
	}
	e := st.Entries[msgIdx]
	var out []int
	for i, cmd := range e.SuggestedCmds {
		if s := e.CmdStates[strconv.Itoa(i)]; strings.TrimSpace(cmd) != "" && (s == "" || s == "pending") {
			out = append(out, i)
		}
	}
	return out
}

// Start marks a command of an entry as running and returns it.
func (st *Core) Start(msgIdx, cmdIdx int) (string, bool) {
	if msgIdx < 0 || msgIdx >= len(st.Entries) {
		return "", false
	}
	e := &st.Entries[msgIdx]
	if cmdIdx < 0 || cmdIdx >= len(e.SuggestedCmds) {
		return "", false
	}
	line := strings.TrimSpace(e.SuggestedCmds[cmdIdx])
	if line == "" {
		return "", false
	}
	if e.CmdStates == nil {
		e.CmdStates = map[string]string{}
	}
	key := strconv.Itoa(cmdIdx)
	e.CmdStates[key] = "running"
	delete(e.CmdErrors, key)
	return line, true
}

// Reject turns down every waiting command of an entry and returns them.
func (st *Core) Reject(msgIdx int) []string {
	var out []string
	for _, i := range st.Pending(msgIdx) {
		e := &st.Entries[msgIdx]
		if e.CmdStates == nil {
			e.CmdStates = map[string]string{}
		}
		e.CmdStates[strconv.Itoa(i)] = "rejected"
		out = append(out, strings.TrimSpace(e.SuggestedCmds[i]))
	}
	if len(out) > 0 {
		st.ContentDirty = true
	}
	return out
}

// TruncateBytes cuts s to max bytes without splitting a character.
func TruncateBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && s[max]&0xc0 == 0x80 {
		max--
	}
	return s[:max] + "\n... (truncated)"
}

// BatchNote tells the agent what became of the commands it proposed: status is
// "success", "error" or "rejected".
func BatchNote(status string, results []BatchResult, rejected []string) string {
	var b strings.Builder
	if status == "rejected" {
		b.WriteString("<command_results status=\"rejected\">\n")
		for _, c := range rejected {
			fmt.Fprintf(&b, "<command>%s</command>\n", c)
		}
		b.WriteString("</command_results>\nThe user declined to run these commands. Acknowledge briefly or ask how they'd like to proceed.")
		return b.String()
	}
	b.WriteString("<command_results status=\"" + status + "\">\n")
	for _, r := range results {
		fmt.Fprintf(&b, "<result command=%q status=%q>%s</result>\n", r.Command, r.Status, TruncateBytes(strings.TrimSpace(r.Output), 900))
	}
	b.WriteString("</command_results>\n")
	if status == "error" {
		b.WriteString("Execution stopped due to an error. Briefly explain why or propose a fix.")
	} else {
		b.WriteString("All approved commands succeeded. Briefly confirm or continue to the next step.")
	}
	return b.String()
}
