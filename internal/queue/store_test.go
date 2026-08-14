package queue

import (
	"path/filepath"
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
