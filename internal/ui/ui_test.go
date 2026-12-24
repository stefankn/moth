package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/store"
)

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		var msg tea.KeyPressMsg
		if k == "ctrl+c" {
			msg = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
		} else {
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func sized(m Model, w, h int) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func testNotes() []store.Note {
	return []store.Note{
		{ID: "a", Title: "A", Body: "A\n1\n2\n3\n4\n5\n6\n7\n8\n9"},
		{ID: "b", Title: "B", Body: "B"},
		{ID: "c", Title: "C", Body: "C"},
	}
}

func TestSwitchNotesWraps(t *testing.T) {
	m := sized(New("/notes", testNotes()), 40, 5)

	m = press(t, m, "]", "n")
	if m.idx != 1 {
		t.Fatalf("after ]n idx = %d, want 1", m.idx)
	}
	m = press(t, m, "]", "n", "]", "n")
	if m.idx != 0 {
		t.Fatalf("]n past the end: idx = %d, want 0", m.idx)
	}
	m = press(t, m, "[", "n")
	if m.idx != 2 {
		t.Fatalf("[n past the start: idx = %d, want 2", m.idx)
	}
}

func TestPendingKeyIsCleared(t *testing.T) {
	m := sized(New("/notes", testNotes()), 40, 5)
	m = press(t, m, "]", "x", "n")
	if m.idx != 0 || m.pending != "" {
		t.Errorf("idx = %d, pending = %q; want 0, empty", m.idx, m.pending)
	}
}

func TestScroll(t *testing.T) {
	m := sized(New("/notes", testNotes()), 40, 5) // 4 body rows, 10 lines

	m = press(t, m, "k")
	if m.offset != 0 {
		t.Errorf("k at top: offset = %d, want 0", m.offset)
	}
	m = press(t, m, "j", "j")
	if m.offset != 2 {
		t.Errorf("jj: offset = %d, want 2", m.offset)
	}
	m = press(t, m, "G")
	if m.offset != 6 {
		t.Errorf("G: offset = %d, want 6", m.offset)
	}
	m = press(t, m, "j")
	if m.offset != 6 {
		t.Errorf("j at bottom: offset = %d, want 6", m.offset)
	}
	m = press(t, m, "g")
	if m.offset != 0 {
		t.Errorf("g: offset = %d, want 0", m.offset)
	}

	// Switching notes scrolls back to the top.
	m = press(t, m, "G", "]", "n")
	if m.offset != 0 {
		t.Errorf("after ]n: offset = %d, want 0", m.offset)
	}
}

func TestRenderFitsWindow(t *testing.T) {
	notes := []store.Note{{ID: "a", Title: "A very long title", Body: strings.Repeat("word ", 50)}}
	m := sized(New("/notes", notes), 20, 6)
	rows := strings.Split(m.render(), "\n")
	if len(rows) != 6 {
		t.Fatalf("got %d rows, want 6", len(rows))
	}
	if !strings.Contains(rows[5], "1/1") && !strings.Contains(rows[5], "…") {
		t.Errorf("status line = %q", rows[5])
	}
}

func TestEmptyState(t *testing.T) {
	m := sized(New("/notes", nil), 40, 5)
	if !strings.Contains(m.render(), "No notes yet in /notes") {
		t.Errorf("empty state missing:\n%s", m.render())
	}
	m = press(t, m, "]", "n", "j", "G")
	if m.idx != 0 || m.offset != 0 {
		t.Errorf("keys changed empty model: idx=%d offset=%d", m.idx, m.offset)
	}
}

func TestQuit(t *testing.T) {
	m := sized(New("/notes", testNotes()), 40, 5)
	for _, k := range []string{"q", "ctrl+c"} {
		var msg tea.KeyPressMsg
		if k == "q" {
			msg = tea.KeyPressMsg{Code: 'q', Text: "q"}
		} else {
			msg = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
		}
		_, cmd := m.Update(msg)
		if cmd == nil {
			t.Fatalf("%s: no command", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s did not quit", k)
		}
	}
}
