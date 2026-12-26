package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestNotePadding(t *testing.T) {
	m, _, _ := newModel(t, 40, 10, "Title\n"+strings.Repeat("x", 50))
	m = m.WithPadding(2)
	if m.noteWidth() != 36 || m.bodyHeight() != 8 {
		t.Fatalf("note width %d, body height %d; want 36, 8", m.noteWidth(), m.bodyHeight())
	}
	rows := screenRows(m)
	if strings.TrimSpace(rows[0]) != "" {
		t.Errorf("row 0 = %q, want the blank top row", rows[0])
	}
	want := []string{"  Title", "  " + strings.Repeat("x", 36), "  " + strings.Repeat("x", 14)}
	for i, w := range want {
		if got := strings.TrimRight(rows[1+i], " "); got != w {
			t.Errorf("row %d = %q, want %q", 1+i, got, w)
		}
	}
	for i, r := range rows[:len(rows)-1] {
		if w := lipgloss.Width(r); w != 40 && strings.TrimSpace(r) != "" {
			t.Errorf("row %d is %d wide, want 40: %q", i, w, r)
		}
	}
}

func TestNotePaddingShrinksWhenNarrow(t *testing.T) {
	tests := []struct{ width, pad int }{{40, 3}, {24, 2}, {22, 1}, {20, 0}, {12, 0}}
	for _, tt := range tests {
		m, _, _ := newModel(t, tt.width, 10, "A")
		m = m.WithPadding(3)
		if m.notePad() != tt.pad {
			t.Errorf("width %d: padding %d, want %d", tt.width, m.notePad(), tt.pad)
		}
	}
}

func TestNoTopRowWhenShort(t *testing.T) {
	m, _, _ := newModel(t, 40, 7, "A")
	m = m.WithPadding(2)
	if m.padTop() != 0 || m.bodyHeight() != 6 {
		t.Errorf("height 7: top %d, body %d; want 0, 6", m.padTop(), m.bodyHeight())
	}
}

func TestPaddingWithSidebar(t *testing.T) {
	for _, right := range []bool{false, true} {
		m, _ := sidebarModel(t, 80, 10, "Note\nbody")
		m = m.WithSidebarRight(right).WithPadding(2)
		rows := screenRows(m)
		if m.noteArea() != 59 || m.noteWidth() != 55 {
			t.Fatalf("right=%v: area %d, width %d; want 59, 55", right, m.noteArea(), m.noteWidth())
		}
		for i, r := range rows[:len(rows)-1] {
			border := strings.Index(r, "│")
			col := m.sidebarWidth()
			if right {
				col = m.noteArea()
			}
			if border < 0 || lipgloss.Width(r[:border]) != col {
				t.Errorf("right=%v row %d: border not at column %d: %q", right, i, col, r)
			}
		}
		noteRow := rows[1]
		if right {
			noteRow = noteRow[:strings.Index(noteRow, "│")]
		} else {
			noteRow = noteRow[strings.Index(noteRow, "│")+len("│"):]
		}
		if !strings.HasPrefix(noteRow, "  Note") {
			t.Errorf("right=%v: note row %q, want two columns of padding", right, noteRow)
		}
		if !strings.Contains(rows[1], " Note ") || strings.Contains(rows[0], "Note") {
			t.Errorf("right=%v: rows %q, %q; want the list to start below the top row", right, rows[0], rows[1])
		}
	}
}

func TestPaddingKeepsCursorVisible(t *testing.T) {
	m, _, _ := newModel(t, 40, 8, "1\n2\n3\n4\n5\n6\n7\n8\n9")
	m = m.WithPadding(2) // body 6 rows
	m, _ = press(t, m, "G")
	if m.offset != 3 {
		t.Errorf("offset = %d after G, want 3", m.offset)
	}
	if rows := screenRows(m); !strings.HasPrefix(rows[6], "  9") {
		t.Errorf("last body row = %q, want the cursor line", rows[6])
	}
}
