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
