package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/opener"
	"github.com/stefankn/moth/internal/store"
)

// fakeOpener records what it was asked to open and "edits" the file by
// writing write (if not nil) before reporting the editor as closed.
type fakeOpener struct {
	path  string
	line  int
	calls int
	write *string
	err   error
}

func (f *fakeOpener) Open(path string, line int) tea.Cmd {
	f.path, f.line = path, line
	f.calls++
	return func() tea.Msg {
		if f.write != nil {
			if err := os.WriteFile(path, []byte(*f.write), 0o600); err != nil {
				panic(err)
			}
		}
		return opener.EditorClosedMsg{Path: path, Err: f.err}
	}
}

// newModel makes a store holding notes (oldest first) and a sized Model.
func newModel(t *testing.T, w, h int, bodies ...string) (Model, *store.Store, *fakeOpener) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "notes"))
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, b := range bodies {
		path := filepath.Join(s.Dir, string(rune('a'+i))+".md")
		if err := os.WriteFile(path, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
		mod := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	notes, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOpener{}
	m := New(s, f, notes)
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model), s, f
}

var specialKeys = map[string]tea.KeyPressMsg{
	"enter":     {Code: tea.KeyEnter},
	"esc":       {Code: tea.KeyEscape},
	"backspace": {Code: tea.KeyBackspace},
	"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
}

// press sends keys to m. Names in specialKeys are single keys; any other
// string is typed one character at a time. Commands that come back are run
// and editor-closed messages are fed back in; the last command is returned.
func press(t *testing.T, m Model, keys ...string) (Model, tea.Cmd) {
	t.Helper()
	var last tea.Cmd
	send := func(msg tea.Msg) {
		next, cmd := m.Update(msg)
		m = next.(Model)
		last = cmd
		if cmd == nil {
			return
		}
		if closed, ok := cmd().(opener.EditorClosedMsg); ok {
			next, _ := m.Update(closed)
			m = next.(Model)
		}
	}
	for _, k := range keys {
		if msg, ok := specialKeys[k]; ok {
			send(msg)
			continue
		}
		for _, r := range k {
			send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return m, last
}

func titles(m Model) []string {
	var out []string
	for _, n := range m.notes {
		out = append(out, n.Title)
	}
	return out
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// --- navigation (milestone 1) ----------------------------------------------

func TestSwitchNotesWraps(t *testing.T) {
	m, _, _ := newModel(t, 40, 5, "A", "B", "C") // listed C, B, A

	m, _ = press(t, m, "]n")
	if m.idx != 1 {
		t.Fatalf("after ]n idx = %d, want 1", m.idx)
	}
	m, _ = press(t, m, "]n]n")
	if m.idx != 0 {
		t.Fatalf("]n past the end: idx = %d, want 0", m.idx)
	}
	m, _ = press(t, m, "[n")
	if m.idx != 2 {
		t.Fatalf("[n past the start: idx = %d, want 2", m.idx)
	}
}

func TestPendingKeyIsCleared(t *testing.T) {
	m, _, _ := newModel(t, 40, 5, "A", "B")
	m, _ = press(t, m, "]xj")
	if m.idx != 0 || m.pending != "" {
		t.Errorf("idx = %d, pending = %q; want 0, empty", m.idx, m.pending)
	}
}

func TestScroll(t *testing.T) {
	m, _, _ := newModel(t, 40, 5, "B", "A\n1\n2\n3\n4\n5\n6\n7\n8\n9") // 4 body rows, 10 lines

	m, _ = press(t, m, "k")
	if m.offset != 0 {
		t.Errorf("k at top: offset = %d, want 0", m.offset)
	}
	m, _ = press(t, m, "jj")
	if m.offset != 2 {
		t.Errorf("jj: offset = %d, want 2", m.offset)
	}
	m, _ = press(t, m, "G")
	if m.offset != 6 {
		t.Errorf("G: offset = %d, want 6", m.offset)
	}
	m, _ = press(t, m, "j")
	if m.offset != 6 {
		t.Errorf("j at bottom: offset = %d, want 6", m.offset)
	}
	m, _ = press(t, m, "g")
	if m.offset != 0 {
		t.Errorf("g: offset = %d, want 0", m.offset)
	}
	m, _ = press(t, m, "G]n")
	if m.offset != 0 {
		t.Errorf("after ]n: offset = %d, want 0", m.offset)
	}
}

func TestRenderFitsWindow(t *testing.T) {
	m, _, _ := newModel(t, 20, 6, "A very long title\n"+strings.Repeat("word ", 50))
	rows := strings.Split(m.render(), "\n")
	if len(rows) != 6 {
		t.Fatalf("got %d rows, want 6", len(rows))
	}
	if !strings.Contains(rows[5], "…") {
		t.Errorf("status line not truncated: %q", rows[5])
	}
}

func TestEmptyState(t *testing.T) {
	m, s, _ := newModel(t, 300, 5)
	if !strings.Contains(m.render(), "No notes yet in "+s.Dir) {
		t.Errorf("empty state missing:\n%s", m.render())
	}
	m, _ = press(t, m, "]njG")
	if m.idx != 0 || m.offset != 0 {
		t.Errorf("keys changed empty model: idx=%d offset=%d", m.idx, m.offset)
	}
}

func TestQuit(t *testing.T) {
	for _, keys := range [][]string{{"q"}, {"ctrl+c"}, {":q", "enter"}, {":quit", "enter"}} {
		m, _, _ := newModel(t, 40, 5, "A")
		if _, cmd := press(t, m, keys...); !isQuit(cmd) {
			t.Errorf("%q did not quit", keys)
		}
	}
}

// --- editing -----------------------------------------------------------------

func TestWrapRemembersSourceLines(t *testing.T) {
	m, _, _ := newModel(t, 10, 5, "short\n"+strings.Repeat("x", 25)+"\nlast")
	want := []int{1, 2, 2, 2, 3}
	if len(m.srcLine) != len(want) {
		t.Fatalf("srcLine = %v, want %v", m.srcLine, want)
	}
	for i := range want {
		if m.srcLine[i] != want[i] {
			t.Fatalf("srcLine = %v, want %v", m.srcLine, want)
		}
	}
}

func TestEditOpensAtTopLine(t *testing.T) {
	m, s, f := newModel(t, 10, 3, "one\n"+strings.Repeat("x", 25)+"\nthree\nfour")
	m, _ = press(t, m, "jjj") // screen lines: one, xxx, xxx, xxx, three, four
	m, _ = press(t, m, "e")
	if f.path != filepath.Join(s.Dir, "a.md") {
		t.Errorf("opened %q", f.path)
	}
	if f.line != 2 {
		t.Errorf("opened at line %d, want 2", f.line)
	}
	if m.offset != 3 {
		t.Errorf("unchanged note lost its scroll position: offset = %d", m.offset)
	}
}

func TestEditReloadsAndKeepsSelection(t *testing.T) {
	m, _, f := newModel(t, 40, 5, "Alpha", "Beta", "Gamma") // listed Gamma, Beta, Alpha
	m, _ = press(t, m, "]n]n")                              // Alpha
	body := "Alpha edited\nmore"
	f.write = &body
	m, _ = press(t, m, "e")

	if got := m.notes[m.idx].Title; got != "Alpha edited" {
		t.Errorf("selected %q after edit, want %q", got, "Alpha edited")
	}
	if m.idx != 0 {
		t.Errorf("edited note should move to the top, idx = %d", m.idx)
	}
}

func TestEditorErrorIsShown(t *testing.T) {
	m, _, f := newModel(t, 60, 5, "A")
	f.err = errors.New("exit status 127")
	m, _ = press(t, m, "e")
	if !m.isError || !strings.Contains(m.message, "exit status 127") {
		t.Errorf("message = %q, isError = %v", m.message, m.isError)
	}
	m, _ = press(t, m, "j")
	if m.message != "" {
		t.Errorf("message not cleared by next key: %q", m.message)
	}
}

func TestEditWithoutNotes(t *testing.T) {
	m, _, f := newModel(t, 60, 5)
	m, _ = press(t, m, "e")
	if f.calls != 0 || !m.isError {
		t.Errorf("calls = %d, isError = %v", f.calls, m.isError)
	}
}

func TestNewNoteKept(t *testing.T) {
	m, s, f := newModel(t, 40, 5, "Old")
	body := "# Fresh\n"
	f.write = &body
	m, _ = press(t, m, "n")

	if f.line != 1 || filepath.Dir(f.path) != s.Dir {
		t.Errorf("opened %q at line %d", f.path, f.line)
	}
	if got := titles(m); len(got) != 2 || got[0] != "Fresh" || m.idx != 0 {
		t.Errorf("notes = %v, idx = %d", got, m.idx)
	}
}

func TestNewEmptyNoteDiscarded(t *testing.T) {
	for _, body := range []string{"", "  \n\n"} {
		m, s, f := newModel(t, 40, 5, "A", "B") // listed B, A
		m, _ = press(t, m, "]n")                // A
		b := body
		f.write = &b
		m, _ = press(t, m, "n")

		if got := titles(m); len(got) != 2 {
			t.Errorf("body %q: notes = %v, want the empty note gone", body, got)
		}
		if m.notes[m.idx].Title != "A" {
			t.Errorf("body %q: back on %q, want A", body, m.notes[m.idx].Title)
		}
		entries, _ := os.ReadDir(s.Dir)
		if len(entries) != 2 {
			t.Errorf("body %q: %d files on disk, want 2", body, len(entries))
		}
	}
}

func TestNewCommand(t *testing.T) {
	m, _, f := newModel(t, 40, 5)
	body := "Via command"
	f.write = &body
	m, _ = press(t, m, ":new", "enter")
	if got := titles(m); len(got) != 1 || got[0] != "Via command" {
		t.Errorf("notes = %v", got)
	}
}

// --- command line and delete -------------------------------------------------

func TestDeleteConfirmed(t *testing.T) {
	m, s, _ := newModel(t, 60, 5, "A", "B", "C") // listed C, B, A
	m, _ = press(t, m, "]n")                     // B
	m, _ = press(t, m, ":delete", "enter")
	if m.mode != modeConfirmDelete || !strings.Contains(m.statusLine(), `Delete "B"? (y/n)`) {
		t.Fatalf("no confirmation: mode = %d, status = %q", m.mode, m.statusLine())
	}
	m, _ = press(t, m, "y")

	if got := titles(m); len(got) != 2 || got[0] != "C" || got[1] != "A" {
		t.Errorf("notes = %v, want [C A]", got)
	}
	if m.notes[m.idx].Title != "A" {
		t.Errorf("selected %q, want the next note A", m.notes[m.idx].Title)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "b.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("b.md still on disk: %v", err)
	}
}

func TestDeleteLastNote(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "A", "B") // listed B, A
	m, _ = press(t, m, "]n", ":del", "enter", "y")
	if got := titles(m); len(got) != 1 || m.notes[m.idx].Title != "B" {
		t.Errorf("notes = %v, idx = %d", got, m.idx)
	}
	m, _ = press(t, m, ":del", "enter", "y")
	if len(m.notes) != 0 || m.idx != 0 {
		t.Errorf("notes = %v, idx = %d", titles(m), m.idx)
	}
}

func TestDeleteCancelled(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "A", "B")
	m, _ = press(t, m, ":delete", "enter", "n")
	if len(m.notes) != 2 || m.mode != modeNormal {
		t.Errorf("notes = %v, mode = %d", titles(m), m.mode)
	}
}

func TestUnknownCommand(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "A")
	m, _ = press(t, m, ":frobnicate", "enter")
	if !m.isError || m.message != "Unknown command: frobnicate" {
		t.Errorf("message = %q, isError = %v", m.message, m.isError)
	}
}

func TestCommandLineEditing(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "A")
	m, _ = press(t, m, ":dex", "backspace", "l")
	if m.cmdline != "del" || !strings.HasPrefix(m.statusLine(), ":del") {
		t.Errorf("cmdline = %q, status = %q", m.cmdline, m.statusLine())
	}

	m, _ = press(t, m, "esc")
	if m.mode != modeNormal {
		t.Errorf("esc did not leave command mode")
	}

	m, _ = press(t, m, ":", "backspace")
	if m.mode != modeNormal {
		t.Errorf("backspace on empty command line did not leave command mode")
	}

	// Keys typed in command mode don't trigger normal-mode actions.
	m, _ = press(t, m, ":jq")
	if m.mode != modeCommand || m.cmdline != "jq" {
		t.Errorf("mode = %d, cmdline = %q", m.mode, m.cmdline)
	}
}
