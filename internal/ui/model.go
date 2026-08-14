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
