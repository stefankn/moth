package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/store"
)

func notesTitled(titles ...string) []store.Note {
	var notes []store.Note
	for _, t := range titles {
		notes = append(notes, store.Note{ID: t, Title: t})
	}
	return notes
}

func resultTitles(m Model) []string {
	var out []string
	for _, r := range m.picker.results {
		out = append(out, m.notes[r.note].Title)
	}
	return out
}

func TestMatchNotes(t *testing.T) {
	notes := notesTitled("Groceries", "Ideas", "Grocery list for party", "Work log")

	all := matchNotes(notes, "  ")
	if len(all) != 4 || all[0].note != 0 || all[3].note != 3 {
		t.Errorf("empty query: %+v", all)
	}

	got := matchNotes(notes, "groc")
	if len(got) != 2 {
		t.Fatalf("groc: %+v", got)
	}
	if got[0].note != 0 || got[1].note != 2 {
		t.Errorf("groc: order %d, %d; want Groceries before the longer title", got[0].note, got[1].note)
	}
	if !slices.Equal(got[0].matched, []int{0, 1, 2, 3}) {
		t.Errorf("matched = %v", got[0].matched)
	}

	if got := matchNotes(notes, "wl"); len(got) != 1 || got[0].note != 3 {
		t.Errorf("wl: %+v", got)
	}
	if got := matchNotes(notes, "xyz"); len(got) != 0 {
		t.Errorf("xyz: %+v", got)
	}
}

func TestMatchNotesTiesKeepOrder(t *testing.T) {
	notes := notesTitled("Plan B", "Plan A") // newest first
	got := matchNotes(notes, "plan")
	if len(got) != 2 || got[0].note != 0 || got[1].note != 1 {
		t.Errorf("equal matches reordered: %+v", got)
	}
}

func TestOpenPicker(t *testing.T) {
	for _, keys := range [][]string{{"space", "space"}, {"space", "f"}} {
		m, _, _ := newModel(t, 80, 20, "A", "B", "C") // listed C, B, A
		m, _ = press(t, m, "]n")                      // B
		m, _ = press(t, m, keys...)
		if m.mode != modePicker {
			t.Fatalf("%q: mode = %d", keys, m.mode)
		}
		if got := resultTitles(m); !slices.Equal(got, []string{"C", "B", "A"}) {
			t.Errorf("%q: results = %v", keys, got)
		}
		if m.picker.sel != 1 {
			t.Errorf("%q: current note not selected: sel = %d", keys, m.picker.sel)
		}
		if !strings.Contains(m.statusLine(), "esc close") {
			t.Errorf("%q: status = %q", keys, m.statusLine())
		}
	}
}

func TestPickerFilterAndOpen(t *testing.T) {
	m, _, _ := newModel(t, 80, 20, "Work log", "Ideas", "Groceries") // listed Groceries, Ideas, Work log
	m, _ = press(t, m, "j")                                          // cursor moved, to check it resets
	m, _ = press(t, m, "space", "space", "ideas")
	if got := resultTitles(m); !slices.Equal(got, []string{"Ideas"}) {
		t.Fatalf("results = %v", got)
	}
	m, _ = press(t, m, "enter")
	if m.mode != modeNormal || m.notes[m.idx].Title != "Ideas" || m.cursor != 0 {
		t.Errorf("mode = %d, note = %q, cursor = %d", m.mode, m.notes[m.idx].Title, m.cursor)
	}
}

func TestPickerTypingDoesNotTriggerKeys(t *testing.T) {
	m, _, f := newModel(t, 80, 20, "jeq", "B")
	m, _ = press(t, m, "space", "space", "jeq")
	if m.mode != modePicker || m.picker.input.Value() != "jeq" || f.calls != 0 {
		t.Errorf("mode = %d, query = %q, editor calls = %d", m.mode, m.picker.input.Value(), f.calls)
	}
}

func TestPickerMoveWraps(t *testing.T) {
	m, _, _ := newModel(t, 80, 20, "A", "B", "C") // listed C, B, A
	m, _ = press(t, m, "space", "space")
	steps := []struct {
		key  string
		want int
	}{
		{"ctrl+j", 1}, {"down", 2}, {"ctrl+n", 0}, {"ctrl+k", 2}, {"up", 1}, {"ctrl+p", 0},
	}
	for _, s := range steps {
		m, _ = press(t, m, s.key)
		if m.picker.sel != s.want {
			t.Errorf("%s: sel = %d, want %d", s.key, m.picker.sel, s.want)
		}
	}
}

func TestPickerQueryResetsSelection(t *testing.T) {
	m, _, _ := newModel(t, 80, 20, "Alpha", "Beta", "Gamma")
	m, _ = press(t, m, "space", "space", "ctrl+j", "ctrl+j", "a")
	if m.picker.sel != 0 || m.picker.top != 0 {
		t.Errorf("sel = %d, top = %d after typing", m.picker.sel, m.picker.top)
	}
}

func TestPickerClose(t *testing.T) {
	for _, keys := range [][]string{{"esc"}, {"backspace"}, {"x", "backspace", "backspace"}} {
		m, _, _ := newModel(t, 80, 20, "A", "B")
		m, _ = press(t, m, "]n", "space", "space", "ctrl+j")
		m, _ = press(t, m, keys...)
		if m.mode != modeNormal || m.notes[m.idx].Title != "A" {
			t.Errorf("%q: mode = %d, note = %q", keys, m.mode, m.notes[m.idx].Title)
		}
	}
}

func TestPickerEnterWithoutResults(t *testing.T) {
	m, _, _ := newModel(t, 80, 20, "A", "B")
	m, _ = press(t, m, "space", "space", "zzz", "enter")
	if m.mode != modeNormal || m.idx != 0 {
		t.Errorf("mode = %d, idx = %d", m.mode, m.idx)
	}
}

func TestPickerWithoutNotes(t *testing.T) {
	m, _, _ := newModel(t, 80, 20)
	m, _ = press(t, m, "space", "space")
	if m.mode != modeNormal || !m.isError {
		t.Errorf("mode = %d, isError = %v", m.mode, m.isError)
	}
}

func TestPickerScrolls(t *testing.T) {
	var bodies []string
	for i := range 20 {
		bodies = append(bodies, string(rune('a'+i)))
	}
	m, _, _ := newModel(t, 80, 10, bodies...) // body 9 rows: 5 result rows
	m, _ = press(t, m, "space", "space")
	if rows := m.pickerRows(); rows != 5 {
		t.Fatalf("pickerRows = %d, want 5", rows)
	}
	for range 7 {
		m, _ = press(t, m, "ctrl+j")
	}
	if m.picker.sel != 7 || m.picker.top != 3 {
		t.Errorf("sel = %d, top = %d; want 7, 3", m.picker.sel, m.picker.top)
	}
	m, _ = press(t, m, "ctrl+k", "ctrl+k", "ctrl+k", "ctrl+k", "ctrl+k")
	if m.picker.sel != 2 || m.picker.top != 2 {
		t.Errorf("sel = %d, top = %d; want 2, 2", m.picker.sel, m.picker.top)
	}
}

func TestPickerRender(t *testing.T) {
	m, _, _ := newModel(t, 30, 10, "A note with a really long title", "Short")
	m.now = func() time.Time { return time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC) }
	m, _ = press(t, m, "space", "space")

	rows := strings.Split(m.render(), "\n")
	if len(rows) != 10 {
		t.Fatalf("got %d rows, want 10", len(rows))
	}
	plain := ansi.Strip(m.render())
	for i, row := range strings.Split(plain, "\n") {
		if w := ansi.StringWidth(row); w > 30 {
			t.Errorf("row %d is %d wide: %q", i, w, row)
		}
	}
	for _, want := range []string{"╭", "> ", "Short", "A note with a real…", "2h", "3h"} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q in:\n%s", want, plain)
		}
	}
}

func TestRenderResultHighlight(t *testing.T) {
	m, _, _ := newModel(t, 80, 20, "Café plans")
	r := matchNotes(m.notes, "éa")[0] // é is two bytes
	row := m.renderResult(r, true, 30)
	if got := ansi.Strip(row); !strings.HasPrefix(got, "Café plans") || ansi.StringWidth(got) != 30 {
		t.Errorf("row = %q (width %d)", got, ansi.StringWidth(got))
	}
	if !strings.Contains(row, "\x1b[") {
		t.Errorf("no styling in %q", row)
	}
}

func TestFormatAge(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{10 * time.Second, "now"},
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{50 * time.Hour, "2d"},
		{15 * 24 * time.Hour, "2w"},
		{60 * 24 * time.Hour, "Apr 16"},
		{400 * 24 * time.Hour, "2025-05-11"},
	}
	for _, tt := range tests {
		if got := formatAge(now, now.Add(-tt.ago)); got != tt.want {
			t.Errorf("formatAge(-%v) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}
