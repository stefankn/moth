// Command moth is a terminal app for notes and todo lists.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/config"
	"github.com/stefankn/moth/internal/opener"
	"github.com/stefankn/moth/internal/store"
	"github.com/stefankn/moth/internal/ui"
	"github.com/stefankn/moth/internal/watch"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "moth:", err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := config.NotesDir()
	if err != nil {
		return err
	}
	s, err := store.Open(dir)
	if err != nil {
		return err
	}
	notes, err := s.List()
	if err != nil {
		return err
	}
	o := opener.ExecOpener{Editor: opener.Editor()}
	m := ui.New(s, o, notes)

	// Without a watcher moth still works; it just doesn't see outside edits live.
	if w, err := watch.Start(dir); err != nil {
		m = m.WithError("Not watching notes folder: " + err.Error())
	} else {
		defer w.Close()
		m = m.WithChanges(w.Changes(), w.Errors())
	}

	_, err = tea.NewProgram(m).Run()
	return err
}
