# qtyper Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build qtyper: a Go TUI that queues text to be typed into a running tmux pane at a scheduled time, so a Claude Code session can be resumed after its usage window without babysitting a clock.

**Architecture:** A single Go binary (bubbletea TUI) that never owns a pty itself. The target session runs in an ordinary tmux pane; qtyper runs as another pane in the same tmux session showing only the queue. At fire time it shells out to `tmux send-keys` to type the queued text into the target pane. The queue persists to disk so pending entries survive restarting qtyper.

**Tech Stack:** Go (module `github.com/brucevanhorn2/qtyper`), `github.com/charmbracelet/bubbletea` + `github.com/charmbracelet/bubbles` (textinput, textarea) for the TUI, stdlib `os/exec` + `encoding/json`. Requires `tmux` on the host.

**Spec:** `docs/superpowers/specs/2026-08-14-qtyper-design.md`

## Global Constraints

- Module path: `github.com/brucevanhorn2/qtyper`; `go.mod` directive `go 1.23` (installed toolchain: go1.26.5).
- Requires tmux to be installed and a reachable tmux server; the target session must run inside a tmux pane.
- v1 supports exactly one target pane and one queue — no multi-session support (per spec's non-goals).
- Queue persists as JSON at `~/.local/share/qtyper/queue.json`, written atomically (temp file + rename).
- Text is sent to the target pane via `tmux send-keys -l` (literal mode) followed by a **separate** `Enter` key event — never raw `send-keys` with unescaped text.
- qtyper does not interpret or validate queued text — it's a literal keystroke injector (spec non-goal: not a Claude Code client).

---

## File Structure

```
go.mod
go.sum
cmd/qtyper/main.go
cmd/qtyper/main_test.go
internal/queue/queue.go
internal/queue/queue_test.go
internal/queue/time.go
internal/queue/time_test.go
internal/queue/store.go
internal/queue/store_test.go
internal/tmuxsend/sender.go
internal/tmuxsend/sender_test.go
internal/tmuxsend/panes.go
internal/tmuxsend/panes_test.go
internal/scheduler/scheduler.go
internal/scheduler/scheduler_test.go
internal/ui/model.go
internal/ui/model_test.go
README.md (extended with usage instructions)
```

---

### Task 1: Queue core (`internal/queue`)

**Files:**
- Create: `go.mod`
- Create: `internal/queue/queue.go`
- Test: `internal/queue/queue_test.go`

**Interfaces:**
- Produces: `type Status string` with `StatusPending`, `StatusSent`, `StatusFailed`; `type Entry struct{ ID string; FireTime time.Time; Text string; Status Status; Error string }`; `func New() *Queue`; `func (q *Queue) Add(e Entry)`; `func (q *Queue) Remove(id string) bool`; `func (q *Queue) Update(e Entry) bool`; `func (q *Queue) Get(id string) (Entry, bool)`; `func (q *Queue) List() []Entry` (sorted by `FireTime` ascending); `func NewID() string`.

- [ ] **Step 1: Initialize the Go module**

Run: `go mod init github.com/brucevanhorn2/qtyper`

Then edit `go.mod` so the version line reads `go 1.23`.

- [ ] **Step 2: Write the failing test**

Create `internal/queue/queue_test.go`:

```go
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
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./internal/queue/... -v`
Expected: FAIL (package `queue` / types don't exist yet)

- [ ] **Step 4: Write the implementation**

Create `internal/queue/queue.go`:

```go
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
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./internal/queue/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod internal/queue/queue.go internal/queue/queue_test.go
git commit -m "feat: add queue core types"
```

---

### Task 2: Fire-time parsing (`internal/queue/time.go`)

**Files:**
- Create: `internal/queue/time.go`
- Test: `internal/queue/time_test.go`

**Interfaces:**
- Consumes: nothing beyond stdlib `time`.
- Produces: `func ParseFireTime(input string, now time.Time) (time.Time, error)` — used by Task 8 (add-entry form).

- [ ] **Step 1: Write the failing test**

Create `internal/queue/time_test.go`:

```go
package queue

import (
	"testing"
	"time"
)

func TestParseFireTimeRelative(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	got, err := ParseFireTime("5h", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := now.Add(5 * time.Hour)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseFireTimeAbsoluteTimeOnlyFuture(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	got, err := ParseFireTime("15:04", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := time.Date(2026, 8, 14, 15, 4, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseFireTimeAbsoluteTimeOnlyRollsToTomorrow(t *testing.T) {
	now := time.Date(2026, 8, 14, 20, 0, 0, 0, time.UTC)
	got, err := ParseFireTime("09:00", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := time.Date(2026, 8, 15, 9, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseFireTimeAbsoluteDateTime(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	got, err := ParseFireTime("2026-08-20 09:30", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := time.Date(2026, 8, 20, 9, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseFireTimeInvalid(t *testing.T) {
	_, err := ParseFireTime("not a time", time.Now())
	if err == nil {
		t.Fatal("expected error for unparseable input")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/queue/... -run TestParseFireTime -v`
Expected: FAIL (`ParseFireTime` undefined)

- [ ] **Step 3: Write the implementation**

Create `internal/queue/time.go`:

```go
package queue

import (
	"fmt"
	"time"
)

const (
	layoutTimeOnly = "15:04"
	layoutDateTime = "2006-01-02 15:04"
)

// ParseFireTime resolves user input into an absolute FireTime relative to
// now. Input may be a relative duration ("5h", "90m") or an absolute time:
// "15:04" (today, or tomorrow if that time has already passed) or
// "2006-01-02 15:04" (a specific date and time).
func ParseFireTime(input string, now time.Time) (time.Time, error) {
	if d, err := time.ParseDuration(input); err == nil {
		return now.Add(d), nil
	}

	if t, err := time.ParseInLocation(layoutTimeOnly, input, now.Location()); err == nil {
		result := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if result.Before(now) {
			result = result.AddDate(0, 0, 1)
		}
		return result, nil
	}

	if t, err := time.ParseInLocation(layoutDateTime, input, now.Location()); err == nil {
		return t, nil
	}

	return time.Time{}, fmt.Errorf("qtyper: could not parse time %q (expected a duration like \"5h\", a time like \"15:04\", or \"2006-01-02 15:04\")", input)
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/queue/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/queue/time.go internal/queue/time_test.go
git commit -m "feat: add fire-time parsing"
```

---

### Task 3: Queue persistence (`internal/queue/store.go`)

**Files:**
- Create: `internal/queue/store.go`
- Test: `internal/queue/store_test.go`

**Interfaces:**
- Consumes: `queue.Entry`, `queue.New()`, `(*Queue).Add`, `(*Queue).Get`, `(*Queue).List` from Task 1.
- Produces: `type Store struct{ Path string }`; `func NewStore(path string) *Store`; `func DefaultPath() (string, error)`; `func (s *Store) Load() (*Queue, error)`; `func (s *Store) Save(q *Queue) error` — used by Task 6 (scheduler) and Task 9 (main).

- [ ] **Step 1: Write the failing test**

Create `internal/queue/store_test.go`:

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/queue/... -run TestStore -v`
Expected: FAIL (`Store` / `NewStore` undefined)

- [ ] **Step 3: Write the implementation**

Create `internal/queue/store.go`:

```go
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
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/queue/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/queue/store.go internal/queue/store_test.go
git commit -m "feat: add queue persistence"
```

---

### Task 4: tmux Sender (`internal/tmuxsend/sender.go`)

**Files:**
- Create: `internal/tmuxsend/sender.go`
- Test: `internal/tmuxsend/sender_test.go`

**Interfaces:**
- Produces: `type Runner func(name string, args ...string) error`; `func DefaultRunner(name string, args ...string) error`; `type Sender struct{ Target string; Runner Runner }`; `func NewSender(target string) *Sender`; `func (s *Sender) Send(text string) error` — satisfies the `Sender` interface consumed by Task 6 (scheduler) and used directly by Task 9 (main).

- [ ] **Step 1: Write the failing test**

Create `internal/tmuxsend/sender_test.go`:

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/tmuxsend/... -v`
Expected: FAIL (package doesn't exist yet)

- [ ] **Step 3: Write the implementation**

Create `internal/tmuxsend/sender.go`:

```go
package tmuxsend

import "os/exec"

// Runner executes an external command, discarding its output. It exists
// so tests can inject a fake instead of shelling out to a real tmux.
type Runner func(name string, args ...string) error

// DefaultRunner runs the command for real via os/exec.
func DefaultRunner(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}

// Sender types text into a tmux pane via `tmux send-keys`.
type Sender struct {
	Target string
	Runner Runner
}

// NewSender returns a Sender that types into the given tmux target pane
// (e.g. "main:0.1", in session:window.pane form).
func NewSender(target string) *Sender {
	return &Sender{Target: target, Runner: DefaultRunner}
}

// Send types text into the target pane literally (so special characters
// aren't reinterpreted as tmux key names), then presses Enter.
func (s *Sender) Send(text string) error {
	if err := s.Runner("tmux", "send-keys", "-t", s.Target, "-l", "--", text); err != nil {
		return err
	}
	return s.Runner("tmux", "send-keys", "-t", s.Target, "Enter")
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/tmuxsend/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/tmuxsend/sender.go internal/tmuxsend/sender_test.go
git commit -m "feat: add tmux keystroke sender"
```

---

### Task 5: tmux pane listing (`internal/tmuxsend/panes.go`)

**Files:**
- Create: `internal/tmuxsend/panes.go`
- Test: `internal/tmuxsend/panes_test.go`

**Interfaces:**
- Produces: `type OutputRunner func(name string, args ...string) ([]byte, error)`; `func DefaultOutputRunner(name string, args ...string) ([]byte, error)`; `type Pane struct{ ID, Command, Title string }`; `func ListPanes(run OutputRunner) ([]Pane, error)` — used by Task 9 (main) for the interactive target picker.

- [ ] **Step 1: Write the failing test**

Create `internal/tmuxsend/panes_test.go`:

```go
package tmuxsend

import (
	"errors"
	"testing"
)

func TestListPanesParsesOutput(t *testing.T) {
	fakeOutput := "main:0.0\tbash\t\nmain:0.1\tclaude\twork\n"
	run := func(name string, args ...string) ([]byte, error) {
		return []byte(fakeOutput), nil
	}

	panes, err := ListPanes(run)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []Pane{
		{ID: "main:0.0", Command: "bash", Title: ""},
		{ID: "main:0.1", Command: "claude", Title: "work"},
	}
	if len(panes) != len(want) {
		t.Fatalf("got %d panes, want %d", len(panes), len(want))
	}
	for i := range want {
		if panes[i] != want[i] {
			t.Fatalf("pane %d: got %+v, want %+v", i, panes[i], want[i])
		}
	}
}

func TestListPanesPropagatesRunnerError(t *testing.T) {
	run := func(name string, args ...string) ([]byte, error) {
		return nil, errors.New("no server running")
	}

	if _, err := ListPanes(run); err == nil {
		t.Fatal("expected error when tmux command fails")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/tmuxsend/... -run TestListPanes -v`
Expected: FAIL (`ListPanes` undefined)

- [ ] **Step 3: Write the implementation**

Create `internal/tmuxsend/panes.go`:

```go
package tmuxsend

import (
	"fmt"
	"os/exec"
	"strings"
)

// OutputRunner executes an external command and returns its stdout. It
// exists so tests can inject fake tmux output.
type OutputRunner func(name string, args ...string) ([]byte, error)

// DefaultOutputRunner runs the command for real via os/exec.
func DefaultOutputRunner(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// Pane describes a tmux pane that could be used as a send-keys target.
type Pane struct {
	ID      string // session:window.pane, the -t target format
	Command string // the program currently running in the pane
	Title   string
}

const paneFormat = "#{session_name}:#{window_index}.#{pane_index}\t#{pane_current_command}\t#{pane_title}"

// ListPanes returns every pane across every tmux session on the default
// server.
func ListPanes(run OutputRunner) ([]Pane, error) {
	out, err := run("tmux", "list-panes", "-a", "-F", paneFormat)
	if err != nil {
		return nil, fmt.Errorf("qtyper: could not list tmux panes (is tmux running?): %w", err)
	}

	var panes []Pane
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		panes = append(panes, Pane{ID: fields[0], Command: fields[1], Title: fields[2]})
	}
	return panes, nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/tmuxsend/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/tmuxsend/panes.go internal/tmuxsend/panes_test.go
git commit -m "feat: add tmux pane listing"
```

---

### Task 6: Scheduler (`internal/scheduler`)

**Files:**
- Create: `internal/scheduler/scheduler.go`
- Test: `internal/scheduler/scheduler_test.go`

**Interfaces:**
- Consumes: `queue.Entry`, `queue.Status*`, `queue.New`, `(*queue.Queue).List/.Update` from Task 1; structurally satisfied by `tmuxsend.Sender` (Task 4) and `queue.Store` (Task 3) at wiring time (Task 9) — this package defines its own `Sender`/`Store` interfaces per Go convention (consumer defines the interface).
- Produces: `type Sender interface{ Send(text string) error }`; `type Store interface{ Save(q *queue.Queue) error }`; `func New(q *queue.Queue, sender Sender, store Store) *Scheduler`; `func (s *Scheduler) Tick(now time.Time) []queue.Entry`; `func (s *Scheduler) Run(ctx context.Context, interval time.Duration, onFire func(queue.Entry))` — used by Task 9 (main).

**Implementation note:** the spec describes "a wake loop keyed on the nearest FireTime." This implements that behavior via a 1-second poll (`Tick`) instead of a precise per-entry timer — functionally equivalent for this use case (prompts scheduled hours apart; a few seconds of slop is irrelevant) and far simpler to test deterministically, since `Tick(now)` is a pure function of an injected timestamp rather than requiring a fake-clock/channel harness.

- [ ] **Step 1: Write the failing test**

Create `internal/scheduler/scheduler_test.go`:

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/scheduler/... -v`
Expected: FAIL (package doesn't exist yet)

- [ ] **Step 3: Write the implementation**

Create `internal/scheduler/scheduler.go`:

```go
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

// Tick fires every pending entry whose FireTime is at or before now,
// marking each Sent or Failed, and persists the queue if anything fired.
// It returns the entries that were fired.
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
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/scheduler/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/scheduler/scheduler.go internal/scheduler/scheduler_test.go
git commit -m "feat: add scheduler"
```

---

### Task 7: UI — queue list view (`internal/ui`)

**Files:**
- Create: `internal/ui/model.go`
- Test: `internal/ui/model_test.go`

**Interfaces:**
- Consumes: `queue.Entry`, `queue.Status*`, `(*queue.Queue).List/.Remove` from Task 1.
- Produces: `type EntryFiredMsg struct{ Entry queue.Entry }`; `type Model struct{...}` (bubbletea `tea.Model`); `func New(q *queue.Queue, now func() time.Time, persist func() error) Model` — the `now` parameter is unused until Task 8 wires it into the add-entry form, but is part of the signature from the start so Task 8 doesn't have to change every call site. Consumed by Task 9 (main).

- [ ] **Step 1: Add the bubbletea dependency**

Run: `go get github.com/charmbracelet/bubbletea`

- [ ] **Step 2: Write the failing test**

Create `internal/ui/model_test.go`:

```go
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
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./internal/ui/... -v`
Expected: FAIL (package doesn't exist yet)

- [ ] **Step 4: Write the implementation**

Create `internal/ui/model.go`:

```go
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/brucevanhorn2/qtyper/internal/queue"
)

// EntryFiredMsg is sent by the scheduler when an entry fires, so the UI
// refreshes to show its new status.
type EntryFiredMsg struct {
	Entry queue.Entry
}

type Model struct {
	Queue   *queue.Queue
	cursor  int
	now     func() time.Time
	persist func() error
	err     string
}

func New(q *queue.Queue, now func() time.Time, persist func() error) Model {
	return Model{Queue: q, now: now, persist: persist}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case EntryFiredMsg:
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			entries := m.Queue.List()
			if m.cursor < len(entries)-1 {
				m.cursor++
			}
		case "d":
			entries := m.Queue.List()
			if m.cursor < len(entries) {
				m.Queue.Remove(entries[m.cursor].ID)
				if m.cursor >= len(m.Queue.List()) && m.cursor > 0 {
					m.cursor--
				}
				m = m.tryPersist()
			}
		}
	}
	return m, nil
}

func (m Model) tryPersist() Model {
	if m.persist != nil {
		if err := m.persist(); err != nil {
			m.err = err.Error()
		}
	}
	return m
}

func (m Model) View() string {
	var b strings.Builder
	entries := m.Queue.List()

	if len(entries) == 0 {
		b.WriteString("No queued entries. Press 'a' to add one, 'q' to quit.\n")
	} else {
		for i, e := range entries {
			cursor := "  "
			if i == m.cursor {
				cursor = "> "
			}
			preview := e.Text
			if idx := strings.IndexByte(preview, '\n'); idx != -1 {
				preview = preview[:idx] + "..."
			}
			fmt.Fprintf(&b, "%s%s  [%s]  %s\n", cursor, e.FireTime.Format("2006-01-02 15:04"), e.Status, preview)
		}
		b.WriteString("\n(a) add  (d) delete  (q) quit\n")
	}

	if m.err != "" {
		fmt.Fprintf(&b, "\nerror: %s\n", m.err)
	}

	return b.String()
}
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./internal/ui/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/ui/model.go internal/ui/model_test.go
git commit -m "feat: add queue list UI"
```

---

### Task 8: UI — add-entry form

**Files:**
- Modify: `internal/ui/model.go` (full replacement, shown below)
- Modify: `internal/ui/model_test.go` (append new tests, shown below)

**Interfaces:**
- Consumes: `queue.ParseFireTime` (Task 2), `queue.NewID` (Task 1), everything from Task 7.
- Produces: no new exported names; `Model`'s `New` signature is unchanged from Task 7.

- [ ] **Step 1: Add the bubbles dependency**

Run: `go get github.com/charmbracelet/bubbles`

- [ ] **Step 2: Write the failing tests**

Append to `internal/ui/model_test.go`:

```go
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

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)

	if m.mode != modeList {
		t.Fatal("expected esc to return to list mode")
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `go test ./internal/ui/... -v`
Expected: FAIL (`mode`, `modeAdd`, `focusTime`, `timeInput`, `textArea` undefined)

- [ ] **Step 4: Replace the implementation**

Replace the full contents of `internal/ui/model.go`:

```go
package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/brucevanhorn2/qtyper/internal/queue"
)

type mode int

const (
	modeList mode = iota
	modeAdd
)

// EntryFiredMsg is sent by the scheduler when an entry fires, so the UI
// refreshes to show its new status.
type EntryFiredMsg struct {
	Entry queue.Entry
}

type Model struct {
	Queue     *queue.Queue
	cursor    int
	now       func() time.Time
	persist   func() error
	err       string
	mode      mode
	timeInput textinput.Model
	textArea  textarea.Model
	focusTime bool
}

func New(q *queue.Queue, now func() time.Time, persist func() error) Model {
	ti := textinput.New()
	ti.Placeholder = "5h, 15:04, or 2026-08-20 09:30"

	ta := textarea.New()
	ta.Placeholder = "Prompt text..."

	return Model{
		Queue:     q,
		now:       now,
		persist:   persist,
		timeInput: ti,
		textArea:  ta,
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case EntryFiredMsg:
		return m, nil
	case tea.KeyMsg:
		if m.mode == modeAdd {
			return m.updateAdd(msg)
		}
		return m.updateList(msg)
	}
	return m, nil
}

func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		entries := m.Queue.List()
		if m.cursor < len(entries)-1 {
			m.cursor++
		}
	case "d":
		entries := m.Queue.List()
		if m.cursor < len(entries) {
			m.Queue.Remove(entries[m.cursor].ID)
			if m.cursor >= len(m.Queue.List()) && m.cursor > 0 {
				m.cursor--
			}
			m = m.tryPersist()
		}
	case "a":
		m.mode = modeAdd
		m.focusTime = true
		m.timeInput.SetValue("")
		m.textArea.SetValue("")
		m.err = ""
		m.timeInput.Focus()
		m.textArea.Blur()
	}
	return m, nil
}

func (m Model) updateAdd(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		m.timeInput.Blur()
		m.textArea.Blur()
		return m, nil
	case "tab":
		m.focusTime = !m.focusTime
		if m.focusTime {
			m.timeInput.Focus()
			m.textArea.Blur()
		} else {
			m.timeInput.Blur()
			m.textArea.Focus()
		}
		return m, nil
	case "ctrl+s":
		return m.submitAdd()
	}

	var cmd tea.Cmd
	if m.focusTime {
		m.timeInput, cmd = m.timeInput.Update(msg)
	} else {
		m.textArea, cmd = m.textArea.Update(msg)
	}
	return m, cmd
}

func (m Model) submitAdd() (tea.Model, tea.Cmd) {
	fireTime, err := queue.ParseFireTime(m.timeInput.Value(), m.now())
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	if strings.TrimSpace(m.textArea.Value()) == "" {
		m.err = "qtyper: prompt text cannot be empty"
		return m, nil
	}

	m.Queue.Add(queue.Entry{
		ID:       queue.NewID(),
		FireTime: fireTime,
		Text:     m.textArea.Value(),
		Status:   queue.StatusPending,
	})
	m = m.tryPersist()

	m.mode = modeList
	m.timeInput.Blur()
	m.textArea.Blur()
	m.err = ""
	return m, nil
}

func (m Model) tryPersist() Model {
	if m.persist != nil {
		if err := m.persist(); err != nil {
			m.err = err.Error()
		}
	}
	return m
}

func (m Model) View() string {
	if m.mode == modeAdd {
		return m.viewAdd()
	}
	return m.viewList()
}

func (m Model) viewList() string {
	var b strings.Builder
	entries := m.Queue.List()

	if len(entries) == 0 {
		b.WriteString("No queued entries. Press 'a' to add one, 'q' to quit.\n")
	} else {
		for i, e := range entries {
			cursor := "  "
			if i == m.cursor {
				cursor = "> "
			}
			preview := e.Text
			if idx := strings.IndexByte(preview, '\n'); idx != -1 {
				preview = preview[:idx] + "..."
			}
			fmt.Fprintf(&b, "%s%s  [%s]  %s\n", cursor, e.FireTime.Format("2006-01-02 15:04"), e.Status, preview)
		}
		b.WriteString("\n(a) add  (d) delete  (q) quit\n")
	}

	if m.err != "" {
		fmt.Fprintf(&b, "\nerror: %s\n", m.err)
	}
	return b.String()
}

func (m Model) viewAdd() string {
	var b strings.Builder
	b.WriteString("Add queue entry (tab to switch fields, ctrl+s to save, esc to cancel)\n\n")
	fmt.Fprintf(&b, "When: %s\n\n", m.timeInput.View())
	fmt.Fprintf(&b, "Text:\n%s\n", m.textArea.View())
	if m.err != "" {
		fmt.Fprintf(&b, "\nerror: %s\n", m.err)
	}
	return b.String()
}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./internal/ui/... -v`
Expected: PASS (all tests from Task 7 and Task 8)

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/ui/model.go internal/ui/model_test.go
git commit -m "feat: add queue entry form to UI"
```

---

### Task 9: Wire the binary (`cmd/qtyper`) and document usage

**Files:**
- Create: `cmd/qtyper/main.go`
- Test: `cmd/qtyper/main_test.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: `queue.DefaultPath`, `queue.NewStore`, `(*queue.Store).Load/.Save` (Task 3); `tmuxsend.NewSender`, `tmuxsend.ListPanes`, `tmuxsend.DefaultOutputRunner` (Tasks 4-5); `scheduler.New`, `(*Scheduler).Run` (Task 6); `ui.New`, `ui.EntryFiredMsg` (Tasks 7-8).
- Produces: the `qtyper` binary (`package main`); `func resolveTarget(target string) (string, error)` (unexported, used only within `main`).

- [ ] **Step 1: Write the failing test**

Create `cmd/qtyper/main_test.go`:

```go
package main

import "testing"

func TestResolveTargetReturnsGivenTargetWithoutPrompting(t *testing.T) {
	got, err := resolveTarget("main:0.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "main:0.1" {
		t.Fatalf("got %q, want %q", got, "main:0.1")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./cmd/qtyper/... -v`
Expected: FAIL (package/`resolveTarget` don't exist yet)

- [ ] **Step 3: Write the implementation**

Create `cmd/qtyper/main.go`:

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/brucevanhorn2/qtyper/internal/queue"
	"github.com/brucevanhorn2/qtyper/internal/scheduler"
	"github.com/brucevanhorn2/qtyper/internal/tmuxsend"
	"github.com/brucevanhorn2/qtyper/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "qtyper:", err)
		os.Exit(1)
	}
}

func run() error {
	target := flag.String("target", "", "tmux target pane (session:window.pane); prompts interactively if omitted")
	flag.Parse()

	resolvedTarget, err := resolveTarget(*target)
	if err != nil {
		return err
	}

	path, err := queue.DefaultPath()
	if err != nil {
		return err
	}
	store := queue.NewStore(path)
	q, err := store.Load()
	if err != nil {
		return fmt.Errorf("loading queue from %s: %w", path, err)
	}

	sender := tmuxsend.NewSender(resolvedTarget)
	sched := scheduler.New(q, sender, store)

	model := ui.New(q, time.Now, func() error { return store.Save(q) })
	program := tea.NewProgram(model)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Run(ctx, time.Second, func(e queue.Entry) {
		program.Send(ui.EntryFiredMsg{Entry: e})
	})

	_, err = program.Run()
	return err
}

// resolveTarget returns the given target pane if non-empty, or prompts
// the user to pick one from the running tmux panes.
func resolveTarget(target string) (string, error) {
	if target != "" {
		return target, nil
	}

	panes, err := tmuxsend.ListPanes(tmuxsend.DefaultOutputRunner)
	if err != nil {
		return "", fmt.Errorf("%w (pass --target session:window.pane, or run inside tmux)", err)
	}
	if len(panes) == 0 {
		return "", fmt.Errorf("qtyper: no tmux panes found; start a tmux session first")
	}

	fmt.Println("Select a target tmux pane:")
	for i, p := range panes {
		fmt.Printf("  %d) %s  [%s]  %s\n", i+1, p.ID, p.Command, p.Title)
	}
	fmt.Print("> ")

	var choice int
	if _, err := fmt.Scanln(&choice); err != nil {
		return "", fmt.Errorf("qtyper: could not read selection: %w", err)
	}
	if choice < 1 || choice > len(panes) {
		return "", fmt.Errorf("qtyper: %d is not a valid selection", choice)
	}
	return panes[choice-1].ID, nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./cmd/qtyper/... -v`
Expected: PASS

- [ ] **Step 5: Build the binary**

Run: `go build ./...`
Expected: builds with no errors, produces no output.

- [ ] **Step 6: Run the full test suite**

Run: `go test ./...`
Expected: PASS across every package.

- [ ] **Step 7: Update the README**

Replace the full contents of `README.md`:

`````markdown
# qtyper
runs terminal commands at specific times mainly for certain agentic tools that have time windows

## Usage

Run a target session (e.g. `claude`) in one tmux pane, and `qtyper` in
another pane in the same tmux session:

```sh
qtyper --target main:0.1
```

If you omit `--target`, qtyper lists the tmux panes it can find and asks
you to pick one interactively.

Inside qtyper:

- `a` — add a queue entry (time or duration, then the prompt text)
- `d` — delete the entry under the cursor
- `q` — quit
- while adding: `tab` switches between the time field and the text
  field, `ctrl+s` saves, `esc` cancels

Time can be a relative duration (`5h`, `90m`) or an absolute time
(`15:04`, or `2026-08-20 09:30`). At the scheduled time, qtyper types
the entry's text into the target pane via `tmux send-keys` and presses
Enter. The queue is saved to `~/.local/share/qtyper/queue.json`, so
pending entries survive restarting qtyper.
`````

- [ ] **Step 8: Manual integration check**

This step has no automated test — verify by hand:

1. Start a tmux session with two panes: `tmux new-session -s qtest \; split-window -h`
2. In pane 0, run `bash` (or leave the default shell) so you have something to type into.
3. Note its target with `tmux list-panes -a -F '#{session_name}:#{window_index}.#{pane_index} #{pane_current_command}'` and identify pane 0's ID (e.g. `qtest:0.0`).
4. In pane 1, run `go run ./cmd/qtyper --target qtest:0.0`.
5. Press `a`, enter `10s` in the time field, `tab`, type a multiline prompt (`echo hello<Enter>echo world`), `ctrl+s`.
6. Wait ~10 seconds and confirm the text appears and executes in pane 0.
7. Quit qtyper (`q`), rerun it with the same `--target`, add another entry, kill qtyper (`ctrl+c` from outside, or close the pane) before it fires, then rerun it again and confirm the entry is still queued (persistence) and fires (possibly immediately, as a catch-up, if its time has already passed).

- [ ] **Step 9: Commit**

```bash
git add cmd/qtyper/main.go cmd/qtyper/main_test.go README.md go.mod go.sum
git commit -m "feat: wire qtyper binary and document usage"
```
