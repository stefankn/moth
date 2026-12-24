package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stefankn/moth/internal/store"
)

// writeOutside changes a note file the way another program would, with a
// modification time that differs from what moth has seen.
func writeOutside(t *testing.T, s *store.Store, id, body string, mod time.Time) {
	t.Helper()
	path := filepath.Join(s.Dir, id+".md")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func changed(t *testing.T, m Model) Model {
	t.Helper()
	next, _ := m.Update(notesChangedMsg{})
	return next.(Model)
}

var later = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func TestChangeKeepsCursor(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "# A\none\ntwo\nthree")
	m, _ = press(t, m, "jj")
	writeOutside(t, s, "a", "# A\none\ntwo\nthree\nfour", later)
	m = changed(t, m)
	if m.cursor != 2 || len(m.src) != 5 {
		t.Errorf("cursor = %d, lines = %d; want 2, 5", m.cursor, len(m.src))
	}

	writeOutside(t, s, "a", "# A", later.Add(time.Hour))
	m = changed(t, m)
	if m.cursor != 0 || len(m.src) != 1 {
		t.Errorf("cursor not clamped: cursor = %d, lines = %d", m.cursor, len(m.src))
	}
}

func TestChangeAddsNote(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "A", "B") // listed B, A
	m, _ = press(t, m, "]n")                 // A
	writeOutside(t, s, "c", "C", later)
	m = changed(t, m)
	if got := titles(m); !slices.Equal(got, []string{"C", "B", "A"}) {
		t.Errorf("notes = %v", got)
	}
	if m.notes[m.idx].Title != "A" || !strings.Contains(m.statusLine(), "3/3") {
		t.Errorf("selected %q, status %q", m.notes[m.idx].Title, m.statusLine())
	}
}

func TestChangeCurrentNoteDeleted(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "A", "B", "C") // listed C, B, A
	m, _ = press(t, m, "]nj")                     // B
	if err := os.Remove(filepath.Join(s.Dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	m = changed(t, m)
	if got := titles(m); !slices.Equal(got, []string{"C", "A"}) {
		t.Errorf("notes = %v", got)
	}
	if m.notes[m.idx].Title != "A" || m.cursor != 0 {
		t.Errorf("selected %q, cursor %d; want the next note A at line 0", m.notes[m.idx].Title, m.cursor)
	}
	if m.message != "Note deleted on disk" || m.isError {
		t.Errorf("message = %q, isError = %v", m.message, m.isError)
	}
}

func TestChangeLastNoteDeleted(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "A")
	if err := os.Remove(filepath.Join(s.Dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	m = changed(t, m)
	if len(m.notes) != 0 || !strings.Contains(m.render(), "No notes yet") {
		t.Errorf("notes = %v", titles(m))
	}
}

func TestOwnSaveIgnored(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, "B", groceries) // listed Groceries, B
	m, _ = press(t, m, "[n")                       // B, so a save would re-sort
	m, _ = press(t, m, "]njx")                     // toggle milk in Groceries
	before := titles(m)
	idx, cursor := m.idx, m.cursor
	m = changed(t, m)
	if !slices.Equal(titles(m), before) || m.idx != idx || m.cursor != cursor || m.message != "" {
		t.Errorf("own save caused a reload: notes = %v, idx = %d, cursor = %d, message = %q", titles(m), m.idx, m.cursor, m.message)
	}
}

func TestChangeCancelsInput(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jr", " please")
	writeOutside(t, s, "a", groceries+"- [ ] eggs\n", later)
	m = changed(t, m)
	if m.mode != modeNormal || !m.isError || m.message != "Note changed on disk" {
		t.Errorf("mode = %d, message = %q", m.mode, m.message)
	}
	if got := bodyOnDisk(t, m); got != groceries+"- [ ] eggs\n" {
		t.Errorf("outside edit lost: %q", got)
	}
}

func TestChangeToOtherNoteKeepsInput(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "Other", groceries) // listed Groceries, Other
	m, _ = press(t, m, "jr", " please")
	writeOutside(t, s, "a", "Other, edited", later)
	m = changed(t, m)
	if m.mode != modeInput || m.input.Value() != "milk please" {
		t.Fatalf("mode = %d, input = %q", m.mode, m.input.Value())
	}
	m, _ = press(t, m, "enter")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [ ] milk please\n- [x] bread\n" {
		t.Errorf("rename after reload: %q", got)
	}
}

func TestChangeCancelsConvertUndo(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "# Plans\n\nmore\n")
	m, _ = press(t, m, "j", "space", "t") // input open, undo pending
	writeOutside(t, s, "a", "# Plans\nrewritten\n", later)
	m = changed(t, m)
	if m.mode != modeNormal || m.undoOnCancel {
		t.Errorf("mode = %d, undoOnCancel = %v", m.mode, m.undoOnCancel)
	}
	if got := bodyOnDisk(t, m); got != "# Plans\nrewritten\n" {
		t.Errorf("stale undo applied: %q", got)
	}
}

func TestChangeRefreshesPicker(t *testing.T) {
	m, s, _ := newModel(t, 80, 20, "Alpha", "Beta") // listed Beta, Alpha
	m, _ = press(t, m, "space", "space", "ctrl+j")  // Alpha selected
	writeOutside(t, s, "c", "Alphabet", later)
	m = changed(t, m)
	if m.mode != modePicker {
		t.Fatalf("picker closed")
	}
	if got := resultTitles(m); !slices.Equal(got, []string{"Alphabet", "Beta", "Alpha"}) {
		t.Errorf("results = %v", got)
	}
	if got := m.notes[m.picker.results[m.picker.sel].note].Title; got != "Alpha" {
		t.Errorf("selected %q, want Alpha still", got)
	}

	if err := os.Remove(filepath.Join(s.Dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	m = changed(t, m)
	if m.picker.sel != 0 || len(m.picker.results) != 2 {
		t.Errorf("after delete: sel = %d, results = %v", m.picker.sel, resultTitles(m))
	}
}

func TestChangeCancelsDeleteConfirm(t *testing.T) {
	m, s, _ := newModel(t, 60, 10, "A", "B")
	m, _ = press(t, m, ":del", "enter")
	if err := os.Remove(filepath.Join(s.Dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	m = changed(t, m)
	if m.mode != modeNormal {
		t.Errorf("confirmation still open for a deleted note")
	}
	m, _ = press(t, m, "y") // must not delete A
	if len(m.notes) != 1 {
		t.Errorf("notes = %v", titles(m))
	}
}

func TestWaitForChange(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, "A")
	if m.Init() != nil {
		t.Error("Init returned a command without a watcher")
	}

	changes := make(chan struct{}, 1)
	errs := make(chan error, 1)
	m = m.WithChanges(changes, errs)
	changes <- struct{}{}
	if _, ok := m.Init()().(notesChangedMsg); !ok {
		t.Error("change signal not turned into notesChangedMsg")
	}

	errs <- os.ErrPermission
	msg := m.waitForChange()()
	next, cmd := m.Update(msg)
	m = next.(Model)
	if !m.isError || !strings.Contains(m.message, "permission") || cmd == nil {
		t.Errorf("message = %q, cmd = %v", m.message, cmd)
	}

	close(changes)
	if msg := m.waitForChange()(); msg != nil {
		t.Errorf("closed channel gave %T", msg)
	}
}

func TestWithError(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, "A")
	m = m.WithError("Not watching notes folder: boom")
	if !strings.Contains(m.statusLine(), "boom") {
		t.Errorf("status = %q", m.statusLine())
	}
}
