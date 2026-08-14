# qtyper design

## Purpose

qtyper queues text (typically Claude Code prompts) to be typed into a
running terminal session at a specific time. The main use case: Claude
Code sessions are capped by a 5-hour window; qtyper lets you queue a
continuation prompt to fire once that window has passed, without
babysitting a clock.

## Non-goals

- qtyper does not manage or own the target terminal session's process.
- qtyper does not interpret or validate the text it sends — it's a
  literal keystroke injector, not a Claude Code client.
- No multi-session / multi-queue support in v1 — one target pane, one
  queue.

## Architecture

qtyper does not spawn or hold a pty itself. The target session (e.g.
Claude Code running in a shell) runs in an ordinary tmux pane, which
already handles surviving closed terminals, dropped SSH connections,
and sleep — the exact resilience the "resume after 5 hours" use case
needs. qtyper runs as another pane in the same tmux session (or
window), showing only the queue/schedule UI — literally "a terminal
window next to a second window."

At fire time, qtyper sends the queued text into the target pane via
`tmux send-keys -l <text>` followed by `Enter`.

This was chosen over two alternatives considered during design:

- **qtyper owns the pty directly** (via a Go pty library): simpler
  dependency footprint (no tmux required), but the target session dies
  if qtyper stops running — a closed laptop lid kills the session
  qtyper is supposed to be resuming. Rejected: fights the core use
  case.
- **Daemon + reattachable client, still owning the pty directly**:
  gets tmux-like resilience without a tmux dependency, but requires
  building detach/reattach and IPC from scratch. Rejected: reimplements
  tmux, badly, for no real benefit over just using tmux.

## Components

- **`queue`** — `Entry{ID, FireTime, Text, Status}` where `Status` is
  `pending | sent | failed`. `Queue` supports add/remove/list and
  persists to JSON via atomic write (temp file + rename) at
  `~/.local/share/qtyper/queue.json`.
- **`tmux`** — wraps `exec.Command("tmux", ...)`:
  - `Sender`: sends literal text to a target pane
    (`tmux send-keys -l -- <text>` then `tmux send-keys Enter`).
  - `PaneLister`: lists panes (`tmux list-panes -a`) to support an
    interactive target picker.
- **`scheduler`** — owns a `Queue`, a `Sender`, and a `Clock`
  interface (for testability). Runs a wake loop keyed on the nearest
  pending `FireTime`; on fire, sends the entry's text, marks it
  `sent` or `failed`, persists, and recalculates the next wake.
- **`ui`** — bubbletea model(s): a queue list (time, text preview,
  status) and an add/edit form (time/duration input + multiline text
  input). No terminal-output rendering — that's the adjacent tmux
  pane's job, not qtyper's.
- **`main`** — resolves the target pane (via `--target
  session:window.pane`, or an interactive picker on first run if
  omitted), wires `queue` + `tmux` + `scheduler` together, runs the
  scheduler as a goroutine feeding events into the bubbletea program
  via `tea.Program.Send`.

## Data model & time input

```go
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
}
```

When adding an entry, the time field accepts either:

- an absolute time (`15:04`, or a full date-time for scheduling beyond
  today), or
- a relative duration (`5h`, `90m`).

Both are resolved to an absolute `FireTime` at save time — the
scheduler only ever deals with absolute timestamps, never re-parses
relative input.

`Text` may be multiline (a full prompt). It is sent with
`tmux send-keys -l` (literal mode, so characters aren't reinterpreted
as key names), followed by a separate `Enter` key event.

## Scheduler behavior & error handling

On startup, qtyper loads the persisted queue. Any `pending` entry
whose `FireTime` has already passed (app was closed, machine slept,
etc.) fires immediately as a catch-up: firing late is preferable to
silently dropping it, since the goal is resuming a session rather than
precise timing. Otherwise the scheduler sleeps until the next
`FireTime`, fires, marks the entry `sent`, persists, and recalculates.

If the target tmux pane no longer exists at fire time (closed/killed),
the entry is marked `failed` with the error surfaced in the UI. qtyper
does not crash or silently retry; you see the failure and can requeue
by hand.

If qtyper is started outside tmux and no `--target` is given, it
errors out immediately with a clear message rather than guessing a
target.

## Testing

- `queue`: round-trip save/load, atomic-write safety, add/remove.
- Time parsing: table-driven tests for absolute and relative inputs
  resolving to the expected `FireTime`.
- `scheduler`: driven by a fake `Clock` and a mock `Sender` (no real
  sleeping in tests). Covers on-time firing, catch-up-on-startup for
  overdue entries, and marking `failed` when the sender errors.
- `tmux.Sender` / `PaneLister`: unit-tested by asserting the
  constructed `exec.Cmd` args (target, `-l`, text, `Enter`) rather than
  shelling out to a real tmux.
- Manual integration pass: real tmux session, two panes, queue a
  short relative-delay entry targeting the other pane, confirm it
  types and submits correctly — including a multiline prompt.
