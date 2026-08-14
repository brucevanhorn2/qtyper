package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/brucevanhorn2/qtyper/internal/queue"
)

type fakeSender struct {
	sent []string
	err  error
}

func (f *fakeSender) Send(text string) error {
	f.sent = append(f.sent, text)
	return f.err
}

type fakeStore struct {
	saves int
}

func (f *fakeStore) Save(q *queue.Queue) error {
	f.saves++
	return nil
}

func TestTickFiresDueEntriesOnly(t *testing.T) {
	q := queue.New()
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	due := queue.Entry{ID: "due", FireTime: now, Text: "continue", Status: queue.StatusPending}
	future := queue.Entry{ID: "future", FireTime: now.Add(time.Hour), Text: "later", Status: queue.StatusPending}
	q.Add(due)
	q.Add(future)

	sender := &fakeSender{}
	store := &fakeStore{}
	sched := New(q, sender, store)

	fired := sched.Tick(now)

	if len(fired) != 1 || fired[0].ID != "due" {
		t.Fatalf("expected only \"due\" to fire, got %+v", fired)
	}
	if len(sender.sent) != 1 || sender.sent[0] != "continue" {
		t.Fatalf("expected sender to receive \"continue\", got %v", sender.sent)
	}
	if store.saves != 1 {
		t.Fatalf("expected 1 save, got %d", store.saves)
	}

	got, _ := q.Get("due")
	if got.Status != queue.StatusSent {
		t.Fatalf("expected due entry to be marked sent, got %s", got.Status)
	}
	stillFuture, _ := q.Get("future")
	if stillFuture.Status != queue.StatusPending {
		t.Fatalf("expected future entry to remain pending, got %s", stillFuture.Status)
	}
}

func TestTickMarksFailedOnSenderError(t *testing.T) {
	q := queue.New()
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	q.Add(queue.Entry{ID: "a", FireTime: now, Text: "continue", Status: queue.StatusPending})

	sender := &fakeSender{err: errors.New("pane not found")}
	sched := New(q, sender, &fakeStore{})

	fired := sched.Tick(now)
	if len(fired) != 1 {
		t.Fatalf("expected 1 fired entry, got %d", len(fired))
	}
	if fired[0].Status != queue.StatusFailed {
		t.Fatalf("expected status failed, got %s", fired[0].Status)
	}
	if fired[0].Error == "" {
		t.Fatal("expected error message to be set")
	}
}

func TestTickIsCatchUpSafeForOverdueEntries(t *testing.T) {
	q := queue.New()
	scheduledFor := time.Date(2026, 8, 14, 9, 0, 0, 0, time.UTC)
	muchLater := scheduledFor.Add(3 * time.Hour)
	q.Add(queue.Entry{ID: "overdue", FireTime: scheduledFor, Text: "continue", Status: queue.StatusPending})

	sender := &fakeSender{}
	sched := New(q, sender, &fakeStore{})

	fired := sched.Tick(muchLater)
	if len(fired) != 1 {
		t.Fatalf("expected the overdue entry to fire when Tick runs late, got %d fired", len(fired))
	}
}

func TestTickSkipsAlreadySentEntries(t *testing.T) {
	q := queue.New()
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	q.Add(queue.Entry{ID: "a", FireTime: now.Add(-time.Hour), Text: "x", Status: queue.StatusSent})

	sched := New(q, &fakeSender{}, &fakeStore{})
	fired := sched.Tick(now)
	if len(fired) != 0 {
		t.Fatalf("expected no entries to fire, got %d", len(fired))
	}
}
