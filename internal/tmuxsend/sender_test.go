package tmuxsend

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSenderSendsLiteralTextThenEnter(t *testing.T) {
	var calls [][]string
	sender := &Sender{
		Target: "main:0.1",
		Runner: func(name string, args ...string) error {
			call := append([]string{name}, args...)
			calls = append(calls, call)
			return nil
		},
	}

	if err := sender.Send("hello\nworld"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := [][]string{
		{"tmux", "send-keys", "-t", "main:0.1", "-l", "--", "hello\nworld"},
		{"tmux", "send-keys", "-t", "main:0.1", "Enter"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("got calls %#v, want %#v", calls, want)
	}
}

func TestSenderEscapesTrailingSemicolon(t *testing.T) {
	var calls [][]string
	sender := &Sender{
		Target: "main:0.1",
		Runner: func(name string, args ...string) error {
			call := append([]string{name}, args...)
			calls = append(calls, call)
			return nil
		},
	}

	if err := sender.Send("fix the bug;"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"tmux", "send-keys", "-t", "main:0.1", "-l", "--", "fix the bug\\;"}
	if !reflect.DeepEqual(calls[0], want) {
		t.Fatalf("got call %#v, want %#v", calls[0], want)
	}
}

func TestEscapeTrailingSemicolon(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"no trailing semicolon", "fix the bug", "fix the bug"},
		{"trailing semicolon escaped", "fix the bug;", "fix the bug\\;"},
		{"only trailing semicolon protected", "double;;", "double;\\;"},
		{"mid-string semicolon left alone", "a ; b", "a ; b"},
		{"pre-existing trailing backslash-semicolon doubled", "run\\;", "run\\\\\\;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escapeTrailingSemicolon(tt.in); got != tt.want {
				t.Fatalf("escapeTrailingSemicolon(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSenderStopsAfterFirstError(t *testing.T) {
	callCount := 0
	sender := &Sender{
		Target: "main:0.1",
		Runner: func(name string, args ...string) error {
			callCount++
			return errors.New("boom")
		},
	}

	err := sender.Send("hi")
	if err == nil {
		t.Fatal("expected error")
	}
	if callCount != 1 {
		t.Fatalf("expected Runner to be called once, got %d", callCount)
	}
}

func TestDefaultRunnerIncludesStderrInError(t *testing.T) {
	err := DefaultRunner("sh", "-c", "echo boom >&2; exit 1")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected error to include stderr output, got %v", err)
	}
}

func TestDefaultRunnerSucceedsSilently(t *testing.T) {
	if err := DefaultRunner("true"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
