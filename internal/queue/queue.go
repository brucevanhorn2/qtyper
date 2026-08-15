package queue

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type Status string

const (
	StatusPending Status = "pending"
	StatusSent    Status = "sent"
	StatusFailed  Status = "failed"
)

type Entry struct {
	ID       string
	FireTime time.Time
	Text     string
	Status   Status
	Error    string
}

type Queue struct {
	mu      sync.Mutex
	entries []Entry
}

func New() *Queue {
	return &Queue{}
}

func (q *Queue) Add(e Entry) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.entries = append(q.entries, e)
}

func (q *Queue) Remove(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, e := range q.entries {
		if e.ID == id {
			q.entries = append(q.entries[:i], q.entries[i+1:]...)
			return true
		}
	}
	return false
}

func (q *Queue) Update(e Entry) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, existing := range q.entries {
		if existing.ID == e.ID {
			q.entries[i] = e
			return true
		}
	}
	return false
}

func (q *Queue) Get(id string) (Entry, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// List returns a copy of all entries sorted by FireTime ascending.
func (q *Queue) List() []Entry {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Entry, len(q.entries))
	copy(out, q.entries)
	sort.Slice(out, func(i, j int) bool {
		return out[i].FireTime.Before(out[j].FireTime)
	})
	return out
}

// NewID returns a unique identifier for a new Entry.
func NewID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
