package queue

import (
	"testing"
	"time"
)

func TestQueueAddListSorted(t *testing.T) {
	q := New()
	later := Entry{ID: "b", FireTime: time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC), Text: "later", Status: StatusPending}
	sooner := Entry{ID: "a", FireTime: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), Text: "sooner", Status: StatusPending}
	q.Add(later)
	q.Add(sooner)

	got := q.List()
	if len(got) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(got))
	}
	if got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("expected sorted by FireTime [a, b], got [%s, %s]", got[0].ID, got[1].ID)
	}
}

func TestQueueRemove(t *testing.T) {
	q := New()
	q.Add(Entry{ID: "a", FireTime: time.Now(), Text: "x", Status: StatusPending})

	if !q.Remove("a") {
		t.Fatal("expected Remove to report entry found")
	}
	if len(q.List()) != 0 {
		t.Fatal("expected entry to be removed")
	}
	if q.Remove("a") {
		t.Fatal("expected second Remove to report not found")
	}
}

func TestQueueUpdate(t *testing.T) {
	q := New()
	e := Entry{ID: "a", FireTime: time.Now(), Text: "x", Status: StatusPending}
	q.Add(e)

	e.Status = StatusSent
	if !q.Update(e) {
		t.Fatal("expected Update to report entry found")
	}

	got, ok := q.Get("a")
	if !ok {
		t.Fatal("expected entry to exist")
	}
	if got.Status != StatusSent {
		t.Fatalf("expected status %q, got %q", StatusSent, got.Status)
	}
}

func TestQueueGetMissing(t *testing.T) {
	q := New()
	if _, ok := q.Get("missing"); ok {
		t.Fatal("expected ok=false for missing entry")
	}
}
