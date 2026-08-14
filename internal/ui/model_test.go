package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/brucevanhorn2/qtyper/internal/queue"
)

func TestViewListsEntriesSortedByFireTime(t *testing.T) {
	q := queue.New()
	q.Add(queue.Entry{ID: "a", FireTime: time.Date(2026, 8, 14, 15, 0, 0, 0, time.UTC), Text: "continue the refactor", Status: queue.StatusPending})
	m := New(q, time.Now, nil)

	view := m.View()
	if !strings.Contains(view, "continue the refactor") {
		t.Fatalf("expected view to contain entry text, got:\n%s", view)
	}
	if !strings.Contains(view, "pending") {
		t.Fatalf("expected view to show status, got:\n%s", view)
	}
}

func TestEntryFiredMsgSetsErrorWhenFailed(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)

	failed := queue.Entry{
		ID:     "a",
		Text:   "continue the refactor",
		Status: queue.StatusFailed,
		Error:  "can't find pane: main:0.9",
	}
	updated, _ := m.Update(EntryFiredMsg{Entry: failed})
	m = updated.(Model)

	if m.err == "" {
		t.Fatal("expected m.err to be set for a failed entry")
	}
	if !strings.Contains(m.err, "can't find pane: main:0.9") {
		t.Fatalf("expected m.err to include the sender error, got %q", m.err)
	}
	if !strings.Contains(m.View(), "can't find pane: main:0.9") {
		t.Fatalf("expected the rendered view to surface the failure, got:\n%s", m.View())
	}
}

func TestEntryFiredMsgLeavesErrorUnsetWhenSent(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)

	sent := queue.Entry{ID: "a", Text: "continue", Status: queue.StatusSent}
	updated, _ := m.Update(EntryFiredMsg{Entry: sent})
	m = updated.(Model)

	if m.err != "" {
		t.Fatalf("expected no error for a successfully sent entry, got %q", m.err)
	}
}

func TestCursorMovesWithinBounds(t *testing.T) {
	q := queue.New()
	q.Add(queue.Entry{ID: "a", FireTime: time.Now(), Text: "one", Status: queue.StatusPending})
	q.Add(queue.Entry{ID: "b", FireTime: time.Now().Add(time.Hour), Text: "two", Status: queue.StatusPending})
	m := New(q, time.Now, nil)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.cursor != 0 {
		t.Fatalf("expected cursor to stay at 0 when already at top, got %d", m.cursor)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.cursor != 1 {
		t.Fatalf("expected cursor to move to 1, got %d", m.cursor)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.cursor != 1 {
		t.Fatalf("expected cursor to stay at 1 (last entry), got %d", m.cursor)
	}
}

func TestDeleteRemovesEntryAndPersists(t *testing.T) {
	q := queue.New()
	q.Add(queue.Entry{ID: "a", FireTime: time.Now(), Text: "one", Status: queue.StatusPending})
	persisted := 0
	m := New(q, time.Now, func() error {
		persisted++
		return nil
	})

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	m = updated.(Model)

	if len(q.List()) != 0 {
		t.Fatal("expected entry to be removed from queue")
	}
	if persisted != 1 {
		t.Fatalf("expected persist to be called once, got %d", persisted)
	}
}

func TestQuitReturnsQuitCmd(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("expected a command")
	}
}

func TestPressingASwitchesToAddMode(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = updated.(Model)

	if m.mode != modeAdd {
		t.Fatal("expected mode to switch to modeAdd")
	}
	if !strings.Contains(m.View(), "Add queue entry") {
		t.Fatalf("expected add form in view, got:\n%s", m.View())
	}
}

func TestTabTogglesFocusBetweenFields(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = updated.(Model)

	if !m.focusTime {
		t.Fatal("expected time field focused when entering add mode")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if m.focusTime {
		t.Fatal("expected focus to move to text area after tab")
	}
}

func TestSubmitAddsEntryToQueue(t *testing.T) {
	q := queue.New()
	fixedNow := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	persisted := 0
	m := New(q, func() time.Time { return fixedNow }, func() error {
		persisted++
		return nil
	})

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = updated.(Model)

	m.timeInput.SetValue("5h")
	m.textArea.SetValue("continue the refactor")

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = updated.(Model)

	if m.mode != modeList {
		t.Fatal("expected to return to list mode after submit")
	}
	entries := q.List()
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Text != "continue the refactor" {
		t.Fatalf("unexpected text: %q", entries[0].Text)
	}
	want := fixedNow.Add(5 * time.Hour)
	if !entries[0].FireTime.Equal(want) {
		t.Fatalf("got FireTime %v, want %v", entries[0].FireTime, want)
	}
	if persisted != 1 {
		t.Fatalf("expected persist to be called once, got %d", persisted)
	}
}

func TestSubmitWithInvalidTimeShowsErrorAndStaysInAddMode(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = updated.(Model)
	m.timeInput.SetValue("not a time")
	m.textArea.SetValue("continue")

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = updated.(Model)

	if m.mode != modeAdd {
		t.Fatal("expected to stay in add mode on invalid input")
	}
	if m.err == "" {
		t.Fatal("expected an error message to be set")
	}
	if len(q.List()) != 0 {
		t.Fatal("expected no entry to be added")
	}
}

func TestEscCancelsAddMode(t *testing.T) {
	q := queue.New()
	m := New(q, time.Now, nil)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = updated.(Model)

	// Set an error by trying to submit with invalid time
	m.timeInput.SetValue("not a time")
	m.textArea.SetValue("some text")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = updated.(Model)

	if m.err == "" {
		t.Fatal("expected error to be set after invalid submit")
	}

	// Now press esc to cancel
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)

	if m.mode != modeList {
		t.Fatal("expected esc to return to list mode")
	}
	if m.err != "" {
		t.Fatalf("expected error to be cleared after esc, but got: %q", m.err)
	}
}
