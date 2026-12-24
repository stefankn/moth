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
	_, err = tea.NewProgram(ui.New(s, o, notes)).Run()
	return err
}
