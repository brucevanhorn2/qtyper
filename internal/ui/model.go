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
		if msg.Entry.Status == queue.StatusFailed {
			m.err = fmt.Sprintf("entry %q failed: %s", entryPreview(msg.Entry.Text), msg.Entry.Error)
		}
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
		m.err = ""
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
			fmt.Fprintf(&b, "%s%s  [%s]  %s\n", cursor, e.FireTime.Format("2006-01-02 15:04"), e.Status, entryPreview(e.Text))
		}
		b.WriteString("\n(a) add  (d) delete  (q) quit\n")
	}

	if m.err != "" {
		fmt.Fprintf(&b, "\nerror: %s\n", m.err)
	}
	return b.String()
}

// entryPreview returns a single-line preview of entry text, truncating at
// the first newline so multi-line prompts don't blow up the list/error
// display.
func entryPreview(text string) string {
	if idx := strings.IndexByte(text, '\n'); idx != -1 {
		return text[:idx] + "..."
	}
	return text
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
