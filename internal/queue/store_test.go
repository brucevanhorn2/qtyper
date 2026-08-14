package queue

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestStoreSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "queue.json")
	store := NewStore(path)

	q := New()
	q.Add(Entry{ID: "a", FireTime: time.Date(2026, 8, 14, 15, 0, 0, 0, time.UTC), Text: "continue", Status: StatusPending})

	if err := store.Save(q); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	got, ok := loaded.Get("a")
	if !ok {
		t.Fatal("expected entry \"a\" to be loaded")
	}
	if got.Text != "continue" || got.Status != StatusPending {
		t.Fatalf("loaded entry mismatch: %+v", got)
	}
	if !got.FireTime.Equal(time.Date(2026, 8, 14, 15, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected FireTime: %v", got.FireTime)
	}
}

func TestStoreLoadMissingFileReturnsEmptyQueue(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "does-not-exist.json"))

	q, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(q.List()) != 0 {
		t.Fatal("expected empty queue for missing file")
	}
}

func TestStoreSaveCreatesParentDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "queue.json")
	store := NewStore(path)

	if err := store.Save(New()); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if _, err := store.Load(); err != nil {
		t.Fatalf("Load after Save failed: %v", err)
	}
}

// TestConcurrentSaveDoesNotCorruptFile exercises the race described in the
// final-review finding: two goroutines (e.g. the UI and the scheduler)
// calling Store.Save concurrently must not interleave their writes. Each
// goroutine here saves a queue with exactly one entry, so regardless of
// which goroutine's snapshot ends up on disk, the loaded file must be
// valid JSON containing exactly one entry - never a torn/corrupt mix of
// two writes. Run with `go test -race` to also catch the underlying
// write-write race directly.
func TestConcurrentSaveDoesNotCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "queue.json")
	store := NewStore(path)

	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			q := New()
			q.Add(Entry{
				ID:       fmt.Sprintf("e%d", i),
				FireTime: time.Now(),
				Text:     "x",
				Status:   StatusPending,
			})
			if err := store.Save(q); err != nil {
				t.Errorf("Save failed: %v", err)
			}
		}(i)
	}
	wg.Wait()

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed after concurrent saves: %v", err)
	}
	if len(loaded.List()) != 1 {
		t.Fatalf("expected exactly 1 entry (last writer wins, no corruption), got %d: %+v", len(loaded.List()), loaded.List())
	}
}
