package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// sidebarModel is newModel with the notes list turned on.
func sidebarModel(t *testing.T, w, h int, bodies ...string) (Model, *fakeOpener) {
	t.Helper()
	m, _, f := newModel(t, w, h, bodies...)
	m.now = func() time.Time { return time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC) }
	return m.WithSidebar(true), f
}

// screenRows renders m without styling, one string per row.
func screenRows(m Model) []string {
	return strings.Split(ansi.Strip(m.render()), "\n")
}

func TestSidebarWidths(t *testing.T) {
	tests := []struct {
		window, side, note int
	}{
		{69, 0, 69}, // too narrow: hidden
		{70, 20, 49},
		{100, 25, 74},
		{200, 36, 163},
	}
	for _, tt := range tests {
		m, _ := sidebarModel(t, tt.window, 10, "A")
		if m.sidebarWidth() != tt.side || m.noteWidth() != tt.note {
			t.Errorf("window %d: sidebar %d, note %d; want %d, %d",
				tt.window, m.sidebarWidth(), m.noteWidth(), tt.side, tt.note)
		}
	}
	m, _, _ := newModel(t, 100, 10, "A") // sidebar off
	if m.sidebarWidth() != 0 || m.noteWidth() != 100 {
		t.Errorf("sidebar off: sidebar %d, note %d", m.sidebarWidth(), m.noteWidth())
	}
}

func TestSidebarNoteWrapsNarrower(t *testing.T) {
	m, _ := sidebarModel(t, 80, 10, "title\n"+strings.Repeat("x", 70))
	for _, sl := range m.screen {
		if w := lipgloss.Width(sl.prefix + sl.text); w > m.noteWidth() {
			t.Errorf("screen line %q is %d wide, note width is %d", ansi.Strip(sl.text), w, m.noteWidth())
		}
	}
	if len(m.screen) != 3 {
		t.Errorf("%d screen lines, want 3 (70 x's wrap to 59 columns)", len(m.screen))
	}
}

func TestSidebarRendering(t *testing.T) {
	// Listed newest first: Ideas (b), then a long Groceries title (a).
	m, _ := sidebarModel(t, 80, 5, "Groceries for the whole long week\n- [x] milk\n- [ ] bread", "Ideas")
	rows := screenRows(m)
	if len(rows) != 5 {
		t.Fatalf("%d rows, want 5", len(rows))
	}
	if want := " Ideas           2h │Ideas"; strings.TrimRight(rows[0], " ") != want {
		t.Errorf("row 0 = %q, want %q", rows[0], want)
	}
	if !strings.HasPrefix(rows[1], " Groceries") || !strings.Contains(rows[1], "… 1/2 3h │") {
		t.Errorf("row 1 = %q, want a truncated title with progress and age", rows[1])
	}
	for i, r := range rows[:4] {
		if got := strings.Index(r, "│"); lipgloss.Width(r[:got]) != m.sidebarWidth() {
			t.Errorf("row %d: border at column %d, want %d: %q", i, lipgloss.Width(r[:got]), m.sidebarWidth(), r)
		}
	}
}

func TestSidebarFocusAndPreview(t *testing.T) {
	m, _ := sidebarModel(t, 80, 10, "A\n- [ ] one", "B", "C") // listed C, B, A
	m, _ = press(t, m, "j")                                   // cursor moves in the note
	m, _ = press(t, m, "ctrl+h")
	if !m.sidebarFocused() {
		t.Fatal("ctrl+h didn't focus the sidebar")
	}
	if !strings.Contains(m.statusLine(), "enter open") {
		t.Errorf("status line %q, want sidebar hints", ansi.Strip(m.statusLine()))
	}

	m, _ = press(t, m, "j")
	if got := m.notes[m.idx].Title; got != "B" || m.cursor != 0 {
		t.Errorf("j selected %q, cursor %d; want B, 0", got, m.cursor)
	}
	m, _ = press(t, m, "G")
	if got := m.notes[m.idx].Title; got != "A" {
		t.Errorf("G selected %q, want A", got)
	}
	m, _ = press(t, m, "j") // stays at the end, no wrapping
	if got := m.notes[m.idx].Title; got != "A" {
		t.Errorf("j at the end selected %q, want A", got)
	}

	// Todo keys don't act on the note while the list has focus.
	body := m.notes[m.idx].Body
	m, _ = press(t, m, "j", "x", "o")
	if m.notes[m.idx].Body != body || m.mode != modeNormal {
		t.Errorf("todo keys changed the note: %q, mode %d", m.notes[m.idx].Body, m.mode)
	}

	m, _ = press(t, m, "enter")
	if m.sidebarFocused() {
		t.Fatal("enter didn't focus the note")
	}
	m, _ = press(t, m, "j", "x")
	if !strings.Contains(m.notes[m.idx].Body, "- [x] one") {
		t.Errorf("x in the note didn't toggle: %q", m.notes[m.idx].Body)
	}
	m, _ = press(t, m, "ctrl+h", "ctrl+l")
	if m.sidebarFocused() {
		t.Error("ctrl+l didn't focus the note")
	}
}

func TestSidebarNoRawLineWhileFocused(t *testing.T) {
	m, _ := sidebarModel(t, 80, 10, "**bold** text")
	if !m.showsRaw(0) {
		t.Fatal("cursor line should be raw with the note focused")
	}
	m, _ = press(t, m, "ctrl+h")
	if m.showsRaw(0) {
		t.Error("cursor line drawn raw while the sidebar has focus")
	}
}

func TestSidebarEditAndDelete(t *testing.T) {
	m, f := sidebarModel(t, 80, 10, "A", "B") // listed B, A
	m, _ = press(t, m, "ctrl+h", "j", "e")
	if !strings.HasSuffix(f.path, "a.md") || f.line != 1 {
		t.Errorf("e opened %q at %d, want a.md at 1", f.path, f.line)
	}

	m, _ = press(t, m, "d", "d")
	if m.mode != modeConfirmDelete {
		t.Fatalf("dd in the sidebar: mode %d, want delete confirmation", m.mode)
	}
	m, _ = press(t, m, "y")
	if got := titles(m); len(got) != 1 || got[0] != "B" {
		t.Errorf("notes = %v, want only B", got)
	}
	if _, err := os.Stat(f.path); !os.IsNotExist(err) {
		t.Errorf("a.md still there: %v", err)
	}
	if !m.sidebarFocused() {
		t.Error("deleting moved focus away from the sidebar")
	}
}

func TestSidebarToggle(t *testing.T) {
	m, _ := sidebarModel(t, 80, 10, "A")
	m, _ = press(t, m, "ctrl+h", "space", "s")
	if m.sidebarShown() || m.focusSidebar || m.noteWidth() != 80 {
		t.Errorf("after <space>s: shown %v, focused %v, note width %d", m.sidebarShown(), m.focusSidebar, m.noteWidth())
	}
	if strings.Contains(screenRows(m)[0], "│") {
		t.Error("border still drawn with the sidebar off")
	}
	m, _ = press(t, m, "space", "s")
	if !m.sidebarShown() {
		t.Error("<space>s didn't turn the sidebar back on")
	}

	narrow, _ := sidebarModel(t, 60, 10, "A")
	narrow, _ = press(t, narrow, "space", "s", "space", "s")
	if narrow.message != "Window too narrow for the sidebar" {
		t.Errorf("message = %q", narrow.message)
	}
}

func TestSidebarHiddenWhenNarrow(t *testing.T) {
	m, _ := sidebarModel(t, 60, 10, "A\nB")
	m, _ = press(t, m, "ctrl+h", "j")
	if m.sidebarFocused() || m.cursor != 1 {
		t.Errorf("narrow window: focused %v, cursor %d; want the note to get the keys", m.sidebarFocused(), m.cursor)
	}
	// Widening brings it back.
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})
	m = next.(Model)
	if !m.sidebarShown() || m.noteWidth() != 74 {
		t.Errorf("after widening: shown %v, note width %d", m.sidebarShown(), m.noteWidth())
	}
}

func TestSidebarScrolls(t *testing.T) {
	m, _ := sidebarModel(t, 80, 4, "1", "2", "3", "4", "5", "6") // 3 rows; listed 6..1
	m, _ = press(t, m, "ctrl+h", "G")
	if m.sideTop != 3 {
		t.Errorf("sideTop = %d after G, want 3", m.sideTop)
	}
	rows := screenRows(m)
	if !strings.HasPrefix(rows[2], " 1 ") {
		t.Errorf("last row = %q, want note 1", rows[2])
	}
	m, _ = press(t, m, "g")
	if m.sideTop != 0 {
		t.Errorf("sideTop = %d after g, want 0", m.sideTop)
	}
}

func TestSidebarFollowsChanges(t *testing.T) {
	m, s, _ := newModel(t, 80, 10, "A", "B") // listed B, A
	m = m.WithSidebar(true)
	m, _ = press(t, m, "ctrl+h", "j") // A
	writeOutside(t, s, "c", "Fresh", later)
	m = changed(t, m)
	if got := m.notes[m.idx].Title; got != "A" || !m.sidebarFocused() {
		t.Errorf("selected %q (focused %v), want A still selected", got, m.sidebarFocused())
	}
	if rows := screenRows(m); !strings.HasPrefix(rows[0], " Fresh") {
		t.Errorf("row 0 = %q, want the new note first", rows[0])
	}
}

func TestSidebarOnTheRight(t *testing.T) {
	m, _ := sidebarModel(t, 80, 5, "A\n- [ ] one", "B") // listed B, A
	m = m.WithSidebarRight(true)
	rows := screenRows(m)
	for i, r := range rows[:4] {
		border := strings.Index(r, "│")
		if border < 0 || lipgloss.Width(r[:border]) != m.noteWidth() {
			t.Errorf("row %d: border not after the note (%d columns): %q", i, m.noteWidth(), r)
		}
	}
	if !strings.HasPrefix(rows[0], "B") || !strings.Contains(rows[0], "│ B ") {
		t.Errorf("row 0 = %q, want the note on the left and the list on the right", rows[0])
	}

	// The focus keys follow the side: ctrl+l to the list, ctrl+h or h back.
	m, _ = press(t, m, "ctrl+h")
	if m.sidebarFocused() {
		t.Error("ctrl+h focused the list on the right")
	}
	m, _ = press(t, m, "ctrl+l")
	if !m.sidebarFocused() {
		t.Fatal("ctrl+l didn't focus the list on the right")
	}
	if !strings.Contains(m.statusLine(), "ctrl+h note") {
		t.Errorf("hints %q, want ctrl+h to go back", ansi.Strip(m.statusLine()))
	}
	m, _ = press(t, m, "l") // not the way back on this side
	if !m.sidebarFocused() {
		t.Error("l left the list on the right")
	}
	m, _ = press(t, m, "h")
	if m.sidebarFocused() {
		t.Error("h didn't return to the note")
	}
	m, _ = press(t, m, "ctrl+l", "ctrl+h")
	if m.sidebarFocused() {
		t.Error("ctrl+h didn't return to the note")
	}
}
