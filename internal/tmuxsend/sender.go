package tmuxsend

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Runner executes an external command, discarding its output. It exists
// so tests can inject a fake instead of shelling out to a real tmux.
type Runner func(name string, args ...string) error

// DefaultRunner runs the command for real via os/exec, capturing stderr
// so callers get a useful diagnostic (e.g. "can't find pane: main:0.9")
// instead of a bare "exit status 1".
func DefaultRunner(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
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
	if err := s.Runner("tmux", "send-keys", "-t", s.Target, "-l", "--", escapeTrailingSemicolon(text)); err != nil {
		return err
	}
	return s.Runner("tmux", "send-keys", "-t", s.Target, "Enter")
}

// escapeTrailingSemicolon protects a trailing tmux command-separator
// character. tmux splits its command line on any argument ending in an
// unescaped ';' *before* send-keys ever sees the text - even with -l and
// even behind "--" - so "fix the bug;" silently arrives in the pane as
// "fix the bug" (verified against a real tmux 3.6 server). Escaping the
// trailing ';' as '\;' makes tmux deliver it literally instead.
//
// A non-trailing ';' (e.g. "a ; b") is never split on, so it's left
// untouched.
//
// If the text already ends in one or more literal backslashes before the
// ';' (e.g. it ends in `\;`), those backslashes must also be doubled: tmux
// unescapes backslash-pairs and treats a single trailing backslash as the
// escape for the following character, so naively appending one more `\`
// would let tmux consume an existing backslash instead of - or in
// addition to - protecting the ';'. Doubling the existing run and adding
// one more backslash keeps every original backslash AND the ';' arriving
// literally in the pane.
func escapeTrailingSemicolon(text string) string {
	if !strings.HasSuffix(text, ";") {
		return text
	}

	body := text[:len(text)-1]
	backslashes := 0
	for backslashes < len(body) && body[len(body)-1-backslashes] == '\\' {
		backslashes++
	}

	prefix := body[:len(body)-backslashes]
	escape := strings.Repeat(`\`, 2*backslashes+1)
	return prefix + escape + ";"
}
