package agent

// Profile is what an application tells the agent about itself.
type Profile struct {
	// Guide opens a full prompt: who the assistant is, what each mode allows
	// and how the application works.
	Guide func(ChatContext) string
	// Commands picks the runnable commands out of a reply. Nil proposes none.
	Commands func(text string) []string
	// AGYSettings is agy's allow list outside auto mode.
	AGYSettings string
	// NoLocalTools turns Claude Code's tools off. Codex and Antigravity have no
	// such switch and can still read this machine's files; OpenCode ignores it.
	NoLocalTools bool
}

// Section is a titled block of application state sent with a full prompt.
type Section struct {
	Title    string
	Body     string
	MaxBytes int
	Cut      string // marks a body that was cut short
}

func (p Profile) commands(text string) []string {
	if p.Commands == nil {
		return nil
	}
	return p.Commands(text)
}

// BuildPrompt is the full prompt of a turn that resumes no session.
func BuildPrompt(c ChatContext, history []ChatMessage) string { return buildChatPrompt(c, history) }
