package queue

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Store struct {
	Path string
}

func NewStore(path string) *Store {
	return &Store{Path: path}
}

// DefaultPath returns the default queue file location under the user's
// XDG data directory: ~/.local/share/qtyper/queue.json.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "qtyper", "queue.json"), nil
}

// Load reads the queue from disk. A missing file is not an error - it
// returns an empty queue, since that's the normal state on first run.
func (s *Store) Load() (*Queue, error) {
	data, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}

	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}

	q := New()
	for _, e := range entries {
		q.Add(e)
	}
	return q, nil
}

// Save writes the queue to disk atomically: it writes to a temp file in
// the same directory, then renames it into place, so a crash mid-write
// never leaves a corrupt queue file.
func (s *Store) Save(q *Queue) error {
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(q.List(), "", "  ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "queue-*.json.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}

	return os.Rename(tmpPath, s.Path)
}
