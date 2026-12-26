// Command moth is a terminal app for notes and todo lists.
package main

import (
	"fmt"
	"os"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/config"
	"github.com/stefankn/moth/internal/opener"
	"github.com/stefankn/moth/internal/store"
	"github.com/stefankn/moth/internal/ui"
	"github.com/stefankn/moth/internal/watch"
)

// Set at release time by GoReleaser via -ldflags "-X main.version=… -X main.commit=… -X main.date=…".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version", "version":
			fmt.Println(versionString(version, commit, date, buildInfo()))
			return
		case "-h", "--help", "help":
			fmt.Println("usage: moth [--version]")
			return
		default:
			fmt.Fprintf(os.Stderr, "moth: unknown argument %q\nusage: moth [--version]\n", os.Args[1])
			os.Exit(2)
		}
	}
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

func buildInfo() *debug.BuildInfo {
	info, _ := debug.ReadBuildInfo()
	return info
}

// versionString formats the version for `moth --version`. Values left at their
// defaults (no ldflags, e.g. `go install` or `go build`) are filled in from the
// module version and VCS stamp Go embeds in the binary, when there are any.
func versionString(version, commit, date string, info *debug.BuildInfo) string {
	if info != nil {
		if version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
		for _, s := range info.Settings {
			switch {
			case s.Key == "vcs.revision" && commit == "none" && s.Value != "":
				commit = s.Value[:min(len(s.Value), 7)]
			case s.Key == "vcs.time" && date == "unknown" && s.Value != "":
				date = s.Value
			}
		}
	}
	return fmt.Sprintf("moth %s (%s, %s)", version, commit, date)
}
