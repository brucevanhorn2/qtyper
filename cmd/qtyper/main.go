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
