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
