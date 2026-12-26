package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/opener"
	"github.com/stefankn/moth/internal/store"
)

// fakeOpener records what it was asked to open and "edits" the file by
// writing write (if not nil) before reporting the editor as closed. With
// stayOpen it reports nothing, like a Rex pane still open; the test then
// sends opener.EditorClosedMsg itself.
type fakeOpener struct {
	path     string
	line     int
	calls    int
	write    *string
	err      error
	stayOpen bool
}

func (f *fakeOpener) Open(path string, line int) tea.Cmd {
	f.path, f.line = path, line
	f.calls++
	if f.stayOpen {
		return nil
	}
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
	"space":     {Code: tea.KeySpace, Text: " "},
	"ctrl+j":    {Code: 'j', Mod: tea.ModCtrl},
	"ctrl+k":    {Code: 'k', Mod: tea.ModCtrl},
	"ctrl+n":    {Code: 'n', Mod: tea.ModCtrl},
	"ctrl+p":    {Code: 'p', Mod: tea.ModCtrl},
	"ctrl+h":    {Code: 'h', Mod: tea.ModCtrl},
	"ctrl+l":    {Code: 'l', Mod: tea.ModCtrl},
	"down":      {Code: tea.KeyDown},
	"up":        {Code: tea.KeyUp},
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

func TestCursorAndScroll(t *testing.T) {
	m, _, _ := newModel(t, 40, 5, "B", "A\n1\n2\n3\n4\n5\n6\n7\n8\n9") // 4 body rows, 10 lines
	check := func(step string, cursor, offset int) {
		t.Helper()
		if m.cursor != cursor || m.offset != offset {
			t.Errorf("%s: cursor = %d, offset = %d; want %d, %d", step, m.cursor, m.offset, cursor, offset)
		}
	}

	m, _ = press(t, m, "k")
	check("k at top", 0, 0)
	m, _ = press(t, m, "jjj")
	check("jjj", 3, 0)
	m, _ = press(t, m, "j")
	check("j past the screen", 4, 1)
	m, _ = press(t, m, "G")
	check("G", 9, 6)
	m, _ = press(t, m, "j")
	check("j at bottom", 9, 6)
	m, _ = press(t, m, "kkkkk")
	check("kkkkk", 4, 4)
	m, _ = press(t, m, "g")
	check("g", 0, 0)
	m, _ = press(t, m, "G]n")
	check("after ]n", 0, 0)
}

func TestCursorHighlighted(t *testing.T) {
	m, _, _ := newModel(t, 20, 5, "one\ntwo")
	m, _ = press(t, m, "j")
	rows := strings.Split(m.render(), "\n")
	if strings.Contains(rows[0], "\x1b[") || !strings.Contains(rows[1], "\x1b[") {
		t.Errorf("cursor highlight on the wrong row: %q", rows[:2])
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

func TestWrapping(t *testing.T) {
	m, _, _ := newModel(t, 10, 8, "short\n"+strings.Repeat("x", 25)+"\n- [x] done item here\n\tlast")
	var src []int
	var rows []string
	for _, sl := range m.screen {
		src = append(src, sl.src)
		rows = append(rows, ansi.Strip(sl.prefix+sl.text))
	}
	wantSrc := []int{0, 1, 1, 1, 2, 2, 2, 3}
	wantRows := []string{"short", "xxxxxxxxxx", "xxxxxxxxxx", "xxxxx", "☑ done", "  item", "  here", "    last"}
	if len(src) != len(wantSrc) {
		t.Fatalf("src = %v, want %v\nrows = %q", src, wantSrc, rows)
	}
	for i := range wantSrc {
		if src[i] != wantSrc[i] || rows[i] != wantRows[i] {
			t.Fatalf("got src %v rows %q\nwant src %v rows %q", src, rows, wantSrc, wantRows)
		}
	}
	if !m.screen[4].done || m.screen[0].item {
		t.Errorf("item flags wrong: %+v", m.screen)
	}
}

func TestEditOpensAtCursorLine(t *testing.T) {
	m, s, f := newModel(t, 10, 3, "one\n"+strings.Repeat("x", 25)+"\nthree\nfour")
	m, _ = press(t, m, "jj") // cursor on "three"; screen: one, xxx, xxx, xxx, three, four
	offset := m.offset
	m, _ = press(t, m, "e")
	if f.path != filepath.Join(s.Dir, "a.md") {
		t.Errorf("opened %q", f.path)
	}
	if f.line != 3 {
		t.Errorf("opened at line %d, want 3", f.line)
	}
	if m.cursor != 2 || m.offset != offset {
		t.Errorf("unchanged note lost its position: cursor = %d, offset = %d (was %d)", m.cursor, m.offset, offset)
	}
}

func TestCursorClampedAfterEdit(t *testing.T) {
	m, _, f := newModel(t, 40, 10, "a\nb\nc\nd")
	m, _ = press(t, m, "G")
	body := "a\nb"
	f.write = &body
	m, _ = press(t, m, "e")
	if m.cursor != 1 {
		t.Errorf("cursor = %d, want 1", m.cursor)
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
	if m.cmdline != "del" || !strings.HasPrefix(ansi.Strip(m.statusLine()), ":del") {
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

// --- todos -------------------------------------------------------------------

// bodyOnDisk reads the current note's file.
func bodyOnDisk(t *testing.T, m Model) string {
	t.Helper()
	data, err := os.ReadFile(m.notes[m.idx].Path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const groceries = "# Groceries\n- [ ] milk\n- [x] bread\n"

func TestToggle(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jx")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] milk\n- [x] bread\n" {
		t.Errorf("after x: %q", got)
	}
	m, _ = press(t, m, "j", "enter")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] milk\n- [ ] bread\n" {
		t.Errorf("after enter: %q", got)
	}
	m, _ = press(t, m, "gx") // title line: nothing happens
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] milk\n- [ ] bread\n" {
		t.Errorf("x on a text line changed the note: %q", got)
	}
}

func TestDeleteItem(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jdd")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] bread\n" {
		t.Errorf("after dd: %q", got)
	}
	if m.cursor != 1 {
		t.Errorf("cursor = %d, want 1", m.cursor)
	}
	m, _ = press(t, m, "gdd") // title line: nothing happens
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] bread\n" {
		t.Errorf("dd on a text line changed the note: %q", got)
	}
}

func TestMoveItem(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jJ")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] bread\n- [ ] milk\n" {
		t.Errorf("after J: %q", got)
	}
	if m.cursor != 2 {
		t.Errorf("cursor did not follow the item: %d", m.cursor)
	}
	m, _ = press(t, m, "K")
	if got := bodyOnDisk(t, m); got != groceries {
		t.Errorf("after K: %q", got)
	}
}

func TestAddItem(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jo")
	if m.mode != modeInput {
		t.Fatalf("o did not start input")
	}
	m, _ = press(t, m, "eggs", "enter") // keys typed in input mode don't trigger e
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [ ] milk\n- [ ] eggs\n- [x] bread\n" {
		t.Errorf("after o: %q", got)
	}
	if m.cursor != 2 || m.mode != modeNormal {
		t.Errorf("cursor = %d, mode = %d", m.cursor, m.mode)
	}

	m, _ = press(t, m, "O", "butter", "enter")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [ ] milk\n- [ ] butter\n- [ ] eggs\n- [x] bread\n" {
		t.Errorf("after O: %q", got)
	}
}

func TestAddItemOnTextLine(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, "# Plans\nsome text\n")
	m, _ = press(t, m, "o", "first", "enter")
	if got := bodyOnDisk(t, m); got != "# Plans\n- [ ] first\nsome text\n" {
		t.Errorf("got %q", got)
	}
}

func TestAddItemCancelled(t *testing.T) {
	for _, keys := range [][]string{{"o", "eggs", "esc"}, {"o", "  ", "enter"}} {
		m, _, _ := newModel(t, 60, 10, groceries)
		m, _ = press(t, m, keys...)
		if got := bodyOnDisk(t, m); got != groceries || m.mode != modeNormal {
			t.Errorf("%q: body = %q, mode = %d", keys, got, m.mode)
		}
	}
}

func TestAddInputRow(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jo")
	var inputAt = -1
	for i, sl := range m.screen {
		if sl.input {
			inputAt = i
		}
	}
	if inputAt != 2 || len(m.screen) != 4 {
		t.Errorf("input row at %d of %d screen lines, want 2 of 4", inputAt, len(m.screen))
	}
	if !strings.Contains(m.statusLine(), "enter save") {
		t.Errorf("status = %q", m.statusLine())
	}
}

func TestRename(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	m, _ = press(t, m, "jr")
	if m.input.Value() != "milk" {
		t.Errorf("input starts with %q, want milk", m.input.Value())
	}
	m, _ = press(t, m, "backspace", "backspace", "backspace", "backspace", "oat milk", "enter")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [ ] oat milk\n- [x] bread\n" {
		t.Errorf("after r: %q", got)
	}

	m, _ = press(t, m, "cc", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "enter")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [ ] oat milk\n- [x] bread\n" {
		t.Errorf("empty rename changed the text: %q", got)
	}

	m, _ = press(t, m, "gr") // title line
	if m.mode != modeNormal {
		t.Errorf("r on a text line started input")
	}
}

func TestConvertLine(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, "# Plans\nmilk\n- bread\n\n")
	m, _ = press(t, m, "j", "space", "t", "j", "space", "t")
	if got := bodyOnDisk(t, m); got != "# Plans\n- [ ] milk\n- [ ] bread\n\n" {
		t.Errorf("got %q", got)
	}

	// A converted blank line asks for its text right away.
	m, _ = press(t, m, "j", "space", "t")
	if m.mode != modeInput || m.inputKind != inputRename {
		t.Fatalf("mode = %d, kind = %d", m.mode, m.inputKind)
	}
	m, _ = press(t, m, "eggs", "enter")
	if got := bodyOnDisk(t, m); got != "# Plans\n- [ ] milk\n- [ ] bread\n- [ ] eggs\n" {
		t.Errorf("got %q", got)
	}
}

func TestAddToEmptyNote(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, "")
	m, _ = press(t, m, "o", "first", "enter")
	if got := bodyOnDisk(t, m); got != "- [ ] first\n" {
		t.Errorf("got %q", got)
	}
}

func TestConflictReloads(t *testing.T) {
	m, _, _ := newModel(t, 60, 10, groceries)
	path := m.notes[m.idx].Path
	outside := "# Groceries\n- [ ] milk\n- [ ] honey\n- [x] bread\n"
	if err := os.WriteFile(path, []byte(outside), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}

	m, _ = press(t, m, "jx")
	if got := bodyOnDisk(t, m); got != outside {
		t.Errorf("outside edit overwritten: %q", got)
	}
	if !m.isError || !strings.Contains(m.message, "changed on disk") {
		t.Errorf("message = %q", m.message)
	}
	if m.notes[m.idx].Body != outside || len(m.src) != 4 {
		t.Errorf("note not reloaded: %q", m.notes[m.idx].Body)
	}

	// The next action works on the reloaded note.
	m, _ = press(t, m, "x")
	if got := bodyOnDisk(t, m); got != "# Groceries\n- [x] milk\n- [ ] honey\n- [x] bread\n" {
		t.Errorf("after retry: %q", got)
	}
}

func TestRenderTodo(t *testing.T) {
	m, _, _ := newModel(t, 80, 5, groceries)
	out := m.render()
	if !strings.Contains(out, "☐") || !strings.Contains(out, "☑") || strings.Contains(out, "[ ]") {
		t.Errorf("checkboxes not rendered:\n%s", out)
	}
	m, _ = press(t, m, "j")
	if !strings.Contains(m.statusLine(), "x toggle") {
		t.Errorf("status on a todo line = %q", m.statusLine())
	}
}

func TestConvertBlankLineCancelled(t *testing.T) {
	for _, keys := range [][]string{{"esc"}, {"enter"}} {
		m, _, _ := newModel(t, 60, 10, "# Plans\n\nmore\n")
		m, _ = press(t, m, "j", "space", "t")
		m, _ = press(t, m, keys...)
		if got := bodyOnDisk(t, m); got != "# Plans\n\nmore\n" {
			t.Errorf("%q: conversion not undone: %q", keys, got)
		}
		if m.mode != modeNormal || m.undoOnCancel {
			t.Errorf("%q: mode = %d, undoOnCancel = %v", keys, m.mode, m.undoOnCancel)
		}
	}
}
