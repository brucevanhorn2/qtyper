package tmuxsend

import (
	"errors"
	"testing"
)

func TestListPanesParsesOutput(t *testing.T) {
	fakeOutput := "main:0.0\tbash\t\nmain:0.1\tclaude\twork\n"
	run := func(name string, args ...string) ([]byte, error) {
		return []byte(fakeOutput), nil
	}

	panes, err := ListPanes(run)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []Pane{
		{ID: "main:0.0", Command: "bash", Title: ""},
		{ID: "main:0.1", Command: "claude", Title: "work"},
	}
	if len(panes) != len(want) {
		t.Fatalf("got %d panes, want %d", len(panes), len(want))
	}
	for i := range want {
		if panes[i] != want[i] {
			t.Fatalf("pane %d: got %+v, want %+v", i, panes[i], want[i])
		}
	}
}

func TestListPanesPropagatesRunnerError(t *testing.T) {
	run := func(name string, args ...string) ([]byte, error) {
		return nil, errors.New("no server running")
	}

	if _, err := ListPanes(run); err == nil {
		t.Fatal("expected error when tmux command fails")
	}
}
