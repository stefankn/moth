package ui

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestPreviewLines(t *testing.T) {
	tests := []struct {
		name, body string
		n          int
		want       []string
	}{
		{"text after the title", "# Title\nfirst\nsecond\nthird", 2, []string{"first", "second"}},
		{"blank lines and leading blanks skipped", "\n\nTitle\n\n\nfirst\n\n  second  ", 2, []string{"first", "second"}},
		{"markers hidden", "T\nsome **bold** and `code`, see [moth](https://x.y)", 1, []string{"some bold and code, see moth"}},
		{"list items", "T\n- one\n  * nested\n3. three", 3, []string{"• one", "• nested", "3. three"}},
		{"todos", "T\n- [x] milk\n- [ ] *fresh* bread", 2, []string{"☑ milk", "☐ fresh bread"}},
		{"quotes and headings", "T\n> wise words\n## Section", 2, []string{"│ wise words", "Section"}},
		{"rules and fences skipped, code as written", "T\n---\n```go\nx := 1 // **not bold**\n```\nafter", 2, []string{"x := 1 // **not bold**", "after"}},
		{"fewer lines than asked", "T\nonly", 3, []string{"only"}},
		{"title only", "# Title\n", 2, nil},
		{"empty note", "", 2, nil},
		{"bare # is not a title", "#\nTitle\nfirst", 1, []string{"first"}},
		{"none asked", "T\nfirst", 0, nil},
	}
	for _, tt := range tests {
		if got := previewLines(tt.body, tt.n); !slices.Equal(got, tt.want) {
			t.Errorf("%s: previewLines = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func previewModel(t *testing.T, w, h, preview int, bodies ...string) Model {
	t.Helper()
	m, _ := sidebarModel(t, w, h, bodies...)
	return m.WithPreview(preview)
}

func TestPreviewRendering(t *testing.T) {
	// 80 wide: a 20-column list. Listed newest first: B, then A.
	m := previewModel(t, 80, 12, 2,
		"A\n- [ ] a todo with a rather long text\n- [x] done",
		"B\nshort")
	rows := screenRows(m)
	side := func(r int) string { return strings.TrimRight(strings.SplitN(rows[r], "│", 2)[0], " ") }

	sep := " " + strings.Repeat("─", 18)
	want := []string{" B", " short", "", sep, " A", " ☐ a todo with a r…", " ☑ done", sep}
	for r, w := range want {
		got := side(r)
		if r == 0 || r == 4 { // title rows also hold the age and progress
			if !strings.HasPrefix(got, w) {
				t.Errorf("row %d = %q, want it to start with %q", r, got, w)
			}
			continue
		}
		if got != w {
			t.Errorf("row %d = %q, want %q", r, got, w)
		}
	}
	for r := range 8 {
		if i := strings.Index(rows[r], "│"); lipgloss.Width(rows[r][:i]) != m.sidebarWidth() {
			t.Errorf("row %d: border at column %d, want %d", r, lipgloss.Width(rows[r][:i]), m.sidebarWidth())
		}
	}
}

// TestPreviewHighlight: the current note's preview rows share its highlight
// while the list has focus.
func TestPreviewHighlight(t *testing.T) {
	m := previewModel(t, 80, 10, 2, "A\none\ntwo", "B\nthree")
	m, _ = press(t, m, "ctrl+h")
	side := m.renderSidebar(8)
	bg := "48;5;237" // cursorStyle's background
	for r := range 3 {
		if !strings.Contains(side[r], bg) {
			t.Errorf("row %d of the current entry not highlighted: %q", r, side[r])
		}
	}
	for r := 3; r < 8; r++ { // the separator and the other entry
		if strings.Contains(side[r], bg) {
			t.Errorf("row %d of another entry highlighted: %q", r, side[r])
		}
	}
}

func TestPreviewScrollsByEntries(t *testing.T) {
	// Body height 8: two 4-row entries (title, 2 preview rows, separator) fit.
	m := previewModel(t, 80, 9, 2, "1\na", "2\nb", "3\nc", "4\nd", "5\ne") // listed 5..1
	m, _ = press(t, m, "ctrl+h", "G")
	if m.sideTop != 3 {
		t.Errorf("sideTop = %d after G, want 3 (entries 4 and 5 shown)", m.sideTop)
	}
	rows := screenRows(m)
	if !strings.HasPrefix(rows[4], " 1 ") || !strings.HasPrefix(rows[5], " a ") {
		t.Errorf("rows 4-5 = %q, %q; want note 1 and its preview", rows[4], rows[5])
	}
	m, _ = press(t, m, "k", "k")
	if m.sideTop != 2 {
		t.Errorf("sideTop = %d after kk, want 2", m.sideTop)
	}
}

func TestPreviewDroppedWhenTooShort(t *testing.T) {
	m := previewModel(t, 80, 4, 2, "1\na", "2\nb") // body height 3 < entry height 4
	if m.entryHeight() != 1 {
		t.Fatalf("entryHeight = %d, want 1", m.entryHeight())
	}
	rows := screenRows(m)
	if !strings.HasPrefix(rows[0], " 2 ") || !strings.HasPrefix(rows[1], " 1 ") {
		t.Errorf("rows = %q, want one row per note", rows)
	}
}

func TestPreviewOff(t *testing.T) {
	m := previewModel(t, 80, 10, 0, "1\na", "2\nb")
	if m.entryHeight() != 1 {
		t.Errorf("entryHeight = %d with previews off, want 1", m.entryHeight())
	}
	if rows := screenRows(m); !strings.HasPrefix(rows[1], " 1 ") {
		t.Errorf("row 1 = %q, want the second note", rows[1])
	}
}
