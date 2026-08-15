package tmuxsend

import (
	"fmt"
	"os/exec"
	"strings"
)

// OutputRunner executes an external command and returns its stdout. It
// exists so tests can inject fake tmux output.
type OutputRunner func(name string, args ...string) ([]byte, error)

// DefaultOutputRunner runs the command for real via os/exec, including
// stderr text in the returned error so failures are diagnosable (Output's
// *exec.ExitError populates Stderr, but err.Error() doesn't include it).
func DefaultOutputRunner(name string, args ...string) ([]byte, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			if msg := strings.TrimSpace(string(exitErr.Stderr)); msg != "" {
				return out, fmt.Errorf("%w: %s", err, msg)
			}
		}
		return out, err
	}
	return out, nil
}

// Pane describes a tmux pane that could be used as a send-keys target.
type Pane struct {
	ID      string // session:window.pane, the -t target format
	Command string // the program currently running in the pane
	Title   string
}

const paneFormat = "#{session_name}:#{window_index}.#{pane_index}\t#{pane_current_command}\t#{pane_title}"

// ListPanes returns every pane across every tmux session on the default
// server.
func ListPanes(run OutputRunner) ([]Pane, error) {
	out, err := run("tmux", "list-panes", "-a", "-F", paneFormat)
	if err != nil {
		return nil, fmt.Errorf("could not list tmux panes (is tmux running?): %w", err)
	}

	var panes []Pane
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		panes = append(panes, Pane{ID: fields[0], Command: fields[1], Title: fields[2]})
	}
	return panes, nil
}
