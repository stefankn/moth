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
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	s, err := store.Open(cfg.NotesDir)
	if err != nil {
		return err
	}
	notes, err := s.List()
	if err != nil {
		return err
	}
	choice := opener.Choose(opener.Settings{
		Opener: cfg.Opener,
		Rex: opener.RexOptions{
			Editor: cfg.Editor,
			Split:  cfg.Rex.Split,
			Ratio:  cfg.Rex.Ratio,
			Bounds: cfg.Rex.Float,
			Dir:    cfg.NotesDir,
		},
	})
	m := ui.New(s, choice.Opener, notes).
		WithSidebar(cfg.Layout == "sidebar").
		WithSidebarRight(cfg.Position == "right").
		WithPadding(cfg.Padding).
		WithPreview(cfg.Preview).
		WithTheme(cfg.Theme)
	if choice.Note != "" {
		m = m.WithError(choice.Note)
	}

	// Without a watcher moth still works; it just doesn't see outside edits live.
	if w, err := watch.Start(cfg.NotesDir); err != nil {
		m = m.WithError("Not watching notes folder: " + err.Error())
	} else {
		defer w.Close()
		m = m.WithChanges(w.Changes(), w.Errors())
	}

	_, err = tea.NewProgram(m).Run()
	return err
}
