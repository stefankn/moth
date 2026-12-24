package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sahilm/fuzzy"

	"github.com/stefankn/moth/internal/store"
)

const (
	pickerMaxWidth = 60
	pickerMaxRows  = 12
	hintsPicker    = "enter open  esc close  ctrl+j/k move "
)

var (
	pickerBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	matchStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Magenta)
	dimStyle     = lipgloss.NewStyle().Faint(true)
)

// pickResult is a note that matches the picker query.
type pickResult struct {
	note    int   // index into Model.notes
	matched []int // byte offsets of the matched characters in the title
}

// picker is the state of the fuzzy note picker.
type picker struct {
	input   textinput.Model
	results []pickResult
	sel     int // selected result
	top     int // first visible result
}

// matchNotes returns the notes whose titles fuzzy-match query, best match
// first; equal matches keep the notes' order (newest first). An empty query
// matches every note.
func matchNotes(notes []store.Note, query string) []pickResult {
	if strings.TrimSpace(query) == "" {
		out := make([]pickResult, len(notes))
		for i := range notes {
			out[i] = pickResult{note: i}
		}
		return out
	}
	titles := make([]string, len(notes))
	for i, n := range notes {
		titles[i] = n.Title
	}
	var out []pickResult
	for _, m := range fuzzy.Find(query, titles) { // stable sort by score
		out = append(out, pickResult{note: m.Index, matched: m.MatchedIndexes})
	}
	return out
}

// --- keys --------------------------------------------------------------------

func (m Model) openPicker() (tea.Model, tea.Cmd) {
	if len(m.notes) == 0 {
		m.setError("No notes yet; press n to create one")
		return m, nil
	}
	m.picker = picker{input: newInput(""), results: matchNotes(m.notes, ""), sel: m.idx}
	m.mode = modePicker
	m.picker.scrollToSel(m.pickerRows())
	return m, m.picker.input.Focus()
}

func (m Model) pickerKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &m.picker
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		return m, nil
	case "enter":
		m.mode = modeNormal
		if len(p.results) > 0 {
			if note := p.results[p.sel].note; note != m.idx {
				m.idx, m.offset, m.cursor = note, 0, 0
				m.rewrap()
			}
		}
		return m, nil
	case "ctrl+j", "ctrl+n", "down":
		p.move(1, m.pickerRows())
		return m, nil
	case "ctrl+k", "ctrl+p", "up":
		p.move(-1, m.pickerRows())
		return m, nil
	case "backspace":
		if p.input.Value() == "" {
			m.mode = modeNormal
			return m, nil
		}
	}

	before := p.input.Value()
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	p.queryChanged(before, m.notes)
	return m, cmd
}

// queryChanged refreshes the results if the query is no longer before.
func (p *picker) queryChanged(before string, notes []store.Note) {
	if q := p.input.Value(); q != before {
		p.results = matchNotes(notes, q)
		p.sel, p.top = 0, 0
	}
}

// move changes the selection by delta, wrapping around at both ends.
func (p *picker) move(delta, rows int) {
	if n := len(p.results); n > 0 {
		p.sel = ((p.sel+delta)%n + n) % n
		p.scrollToSel(rows)
	}
}

func (p *picker) scrollToSel(rows int) {
	if p.sel < p.top {
		p.top = p.sel
	}
	if rows > 0 && p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
}

// --- drawing -----------------------------------------------------------------

// pickerWidth is the width of the text inside the picker box.
func (m Model) pickerWidth() int {
	outer := min(pickerMaxWidth, m.width-4)
	if outer < 12 {
		outer = m.width
	}
	return max(1, outer-4) // border and padding
}

// pickerRows is how many results fit in the picker box.
func (m Model) pickerRows() int {
	return max(0, min(pickerMaxRows, m.bodyHeight()-4)) // border, query, separator
}

// overlayPicker draws the picker box centred on top of base.
func (m Model) overlayPicker(base string) string {
	box := m.renderPicker()
	x := max(0, (m.width-lipgloss.Width(box))/2)
	y := max(0, (m.bodyHeight()-lipgloss.Height(box))/2)
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(base),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}

func (m Model) renderPicker() string {
	p := m.picker
	w := m.pickerWidth()
	p.input.SetWidth(max(1, w-3))

	lines := []string{
		padTo(ansi.Truncate("> "+p.input.View(), w, ""), w),
		dimStyle.Render(strings.Repeat("─", w)),
	}
	rows := m.pickerRows()
	if len(p.results) == 0 && rows > 0 {
		lines = append(lines, padTo(dimStyle.Render("No matching notes"), w))
	}
	for i := p.top; i < len(p.results) && i < p.top+rows; i++ {
		lines = append(lines, m.renderResult(p.results[i], i == p.sel, w))
	}
	return pickerBorder.Render(strings.Join(lines, "\n"))
}

// renderResult draws one result row of exactly width w: the title with its
// matched characters highlighted, and the note's age on the right.
func (m Model) renderResult(r pickResult, selected bool, w int) string {
	base := lipgloss.NewStyle()
	if selected {
		base = cursorStyle
	}
	n := m.notes[r.note]
	age := formatAge(m.now(), n.Modified)
	room := w - lipgloss.Width(age) - 1
	if room < 4 {
		age, room = "", w
	}

	// Truncate the plain title first, then highlight what is left.
	title := n.Title
	shown := ansi.Truncate(title, room, "…")
	truncated := shown != title
	keep := len(shown)
	if truncated {
		keep -= len("…")
	}

	matched := make(map[int]bool, len(r.matched))
	for _, b := range r.matched {
		matched[b] = true
	}
	var b strings.Builder
	for i := 0; i < keep; {
		_, size := utf8.DecodeRuneInString(title[i:])
		ch := title[i : i+size]
		if matched[i] {
			b.WriteString(base.Inherit(matchStyle).Render(ch))
		} else {
			b.WriteString(base.Render(ch))
		}
		i += size
	}
	if truncated {
		b.WriteString(base.Render("…"))
	}

	gap := w - lipgloss.Width(shown) - lipgloss.Width(age)
	b.WriteString(base.Render(strings.Repeat(" ", max(0, gap))))
	if age != "" {
		b.WriteString(base.Faint(true).Render(age))
	}
	return b.String()
}

// padTo pads s with spaces to width w.
func padTo(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

// formatAge describes how long ago t was: now, 5m, 3h, 2d, 4w, then a date.
func formatAge(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 5*7*24*time.Hour:
		return fmt.Sprintf("%dw", int(d.Hours()/(24*7)))
	case t.Year() == now.Year():
		return t.Format("Jan 2")
	default:
		return t.Format("2006-01-02")
	}
}
