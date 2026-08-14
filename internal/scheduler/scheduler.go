package scheduler

import (
	"context"
	"time"

	"github.com/brucevanhorn2/qtyper/internal/queue"
)

// Sender delivers an entry's text to the target session.
type Sender interface {
	Send(text string) error
}

// Store persists the queue after it changes.
type Store interface {
	Save(q *queue.Queue) error
}

// Scheduler fires queue entries whose FireTime has arrived.
type Scheduler struct {
	Queue  *queue.Queue
	Sender Sender
	Store  Store
}

func New(q *queue.Queue, sender Sender, store Store) *Scheduler {
	return &Scheduler{Queue: q, Sender: sender, Store: store}
}

// Tick fires at most one pending entry whose FireTime is at or before now
// - the earliest due one, per queue.List's FireTime ordering - marking it
// Sent or Failed, and persists the queue if it fired. It returns a slice
// containing the fired entry, or nil if none was due.
//
// Firing only one entry per Tick paces catch-up: if several entries are
// overdue (e.g. after qtyper was closed past multiple FireTimes), they
// fire one per polling interval (see Run) instead of all back-to-back,
// giving the target session time to settle between keystroke injections
// instead of risking garbled or interleaved input.
func (s *Scheduler) Tick(now time.Time) []queue.Entry {
	var fired []queue.Entry
	for _, e := range s.Queue.List() {
		if e.Status != queue.StatusPending || e.FireTime.After(now) {
			continue
		}

		if err := s.Sender.Send(e.Text); err != nil {
			e.Status = queue.StatusFailed
			e.Error = err.Error()
		} else {
			e.Status = queue.StatusSent
		}
		s.Queue.Update(e)
		fired = append(fired, e)
		break
	}

	if len(fired) > 0 {
		s.Store.Save(s.Queue)
	}
	return fired
}

// Run polls Tick once per interval until ctx is cancelled, invoking onFire
// for each fired entry. It fires any already-overdue entries immediately
// on startup, which is what makes qtyper "catch up" if it was closed past
// a queued entry's FireTime.
func (s *Scheduler) Run(ctx context.Context, interval time.Duration, onFire func(queue.Entry)) {
	notify := func(fired []queue.Entry) {
		for _, e := range fired {
			if onFire != nil {
				onFire(e)
			}
		}
	}

	notify(s.Tick(time.Now()))

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			notify(s.Tick(time.Now()))
		}
	}
}
