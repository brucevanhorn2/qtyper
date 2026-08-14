package tmuxsend

import "os/exec"

// Runner executes an external command, discarding its output. It exists
// so tests can inject a fake instead of shelling out to a real tmux.
type Runner func(name string, args ...string) error

// DefaultRunner runs the command for real via os/exec.
func DefaultRunner(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}

// Sender types text into a tmux pane via `tmux send-keys`.
type Sender struct {
	Target string
	Runner Runner
}

// NewSender returns a Sender that types into the given tmux target pane
// (e.g. "main:0.1", in session:window.pane form).
func NewSender(target string) *Sender {
	return &Sender{Target: target, Runner: DefaultRunner}
}

// Send types text into the target pane literally (so special characters
// aren't reinterpreted as tmux key names), then presses Enter.
func (s *Sender) Send(text string) error {
	if err := s.Runner("tmux", "send-keys", "-t", s.Target, "-l", "--", text); err != nil {
		return err
	}
	return s.Runner("tmux", "send-keys", "-t", s.Target, "Enter")
}
