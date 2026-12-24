package panel

import (
	"strings"
	"testing"
)

// What a card shows of a command is all of it.
func TestHardWrapKeepsEverything(t *testing.T) {
	cmd := "for f in /var/log/*.log; do\n\ttail -n 3 \"$f\"  # 로그 확인\ndone && echo " + strings.Repeat("x", 90)
	got := strings.Join(hardWrap(cmd, 20), "")
	want := strings.ReplaceAll(strings.ReplaceAll(cmd, "\n", ""), "\t", "    ")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, l := range hardWrap(cmd, 20) {
		if len([]rune(l)) > 20 {
			t.Fatalf("too wide: %q", l)
		}
	}
}

func TestRejectAnswersEveryWaitingCommand(t *testing.T) {
	st := &Core{Entries: []Entry{{SuggestedCmds: []string{"a", "b"}, CmdStates: map[string]string{"0": "done"}}}}
	if got := st.Reject(0); len(got) != 1 || got[0] != "b" {
		t.Fatalf("rejected %v", got)
	}
	if len(st.Pending(0)) != 0 {
		t.Fatal("still waiting")
	}
}
