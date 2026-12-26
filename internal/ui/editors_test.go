package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stefankn/moth/internal/opener"
)

// closeEditor reports the editor for path as closed, as a Rex pane would.
func closeEditor(t *testing.T, m Model, path string) Model {
	t.Helper()
	next, _ := m.Update(opener.EditorClosedMsg{Path: path})
	return next.(Model)
}

// TestEditorsCloseIndependently: with editors in panes, moth runs on, so a
// new note and another note can be open at once and close in any order.
func TestEditorsCloseIndependently(t *testing.T) {
	m, _, f := newModel(t, 40, 5, "Alpha", "Beta") // listed Beta, Alpha
	f.stayOpen = true

	m, _ = press(t, m, "n") // new note, left empty
	fresh := f.path
	m, _ = press(t, m, "]n") // Beta
	m, _ = press(t, m, "e")
	beta := f.path
	if len(m.editing) != 2 {
		t.Fatalf("editing = %v, want two notes open", m.editing)
	}

	m = closeEditor(t, m, fresh)
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Errorf("empty new note not discarded: %v", err)
	}
	if got := m.notes[m.idx].Title; got != "Beta" {
		t.Errorf("showing %q after the other editor closed, want to stay on Beta", got)
	}
	if m.message != "Empty note discarded" {
		t.Errorf("message = %q", m.message)
	}

	if err := os.WriteFile(beta, []byte("Beta edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = closeEditor(t, m, beta)
	if got := m.notes[m.idx].Title; got != "Beta edited" || len(m.editing) != 0 {
		t.Errorf("showing %q, editing %v; want Beta edited and nothing open", got, m.editing)
	}
	if got := titles(m); len(got) != 2 {
		t.Errorf("notes = %v", got)
	}
}

// TestNewNoteStaysNewWhenEditedAgain: pressing e on a new note whose editor
// is still open must not forget that it is new, so it is still discarded.
func TestNewNoteStaysNewWhenEditedAgain(t *testing.T) {
	m, s, f := newModel(t, 40, 5, "Alpha")
	f.stayOpen = true
	m, _ = press(t, m, "n")
	fresh := f.path
	m, _ = press(t, m, "e") // the opener focuses the open pane
	m = closeEditor(t, m, fresh)

	if got := titles(m); len(got) != 1 || got[0] != "Alpha" {
		t.Errorf("notes = %v, want only Alpha", got)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, filepath.Base(fresh))); !os.IsNotExist(err) {
		t.Errorf("empty new note not discarded: %v", err)
	}
}

// TestUnknownEditorClosed: a close for a path moth isn't tracking (e.g. a
// pane from before a restart) just reloads.
func TestUnknownEditorClosed(t *testing.T) {
	m, _, _ := newModel(t, 40, 5, "Alpha", "Beta")
	m = closeEditor(t, m, "/elsewhere/x.md")
	if got := m.notes[m.idx].Title; got != "Beta" || m.isError {
		t.Errorf("showing %q (error %v), want Beta", got, m.isError)
	}
}
