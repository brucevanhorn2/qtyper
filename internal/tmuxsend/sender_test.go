package tmuxsend

import (
	"errors"
	"reflect"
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
