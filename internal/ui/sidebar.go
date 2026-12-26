package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/markdown"
	"github.com/stefankn/moth/internal/store"
	"github.com/stefankn/moth/internal/todo"
)

const (
	sidebarMinWidth  = 20 // columns for the notes list, not counting the border
	sidebarMaxWidth  = 36
	sidebarMinWindow = 70 // narrower windows hide the sidebar
)

// WithSidebar sets whether the notes list is shown beside the note.
func (m Model) WithSidebar(on bool) Model {
	m.sidebar = on
	m.rewrap()
	return m
}

// WithSidebarRight puts the notes list on the right of the note instead of
// the left.
func (m Model) WithSidebarRight(right bool) Model {
	m.sidebarRight = right
	m.rewrap()
	return m
}

// focusKeys are the keys that move focus to the notes list and back to the
// note: ctrl+h points left and ctrl+l right, so they follow the list's side.
// back is the plain key that also returns to the note from the list.
func (m Model) focusKeys() (toList, toNote, back string) {
	if m.sidebarRight {
		return "ctrl+l", "ctrl+h", "h"
	}
	return "ctrl+h", "ctrl+l", "l"
}

// sidebarHints are the status line hints while the list has focus.
func (m Model) sidebarHints() string {
	_, toNote, _ := m.focusKeys()
	return "j/k note  enter open  n new  dd del  e edit  " + toNote + " note "
}

// WithPreview sets how many lines of each note the sidebar shows under its
// title.
func (m Model) WithPreview(lines int) Model {
	m.preview = max(0, lines)
	m.rewrap()
	return m
}

// entryHeight is how many rows one note takes in the list: its title, the
// preview lines and a separator, or just the title when previews are off or
// a whole entry doesn't fit.
func (m Model) entryHeight() int {
	if m.preview == 0 {
		return 1
	}
	if h := 1 + m.preview + 1; h <= m.bodyHeight() {
		return h
	}
	return 1
}

// sidebarShown reports whether the notes list is on screen: it is turned on
// and the window is wide enough.
func (m Model) sidebarShown() bool { return m.sidebar && m.width >= sidebarMinWindow }

// sidebarFocused reports whether keys go to the notes list.
func (m Model) sidebarFocused() bool { return m.focusSidebar && m.sidebarShown() }

// sidebarWidth is the width of the notes list without its border, 0 if hidden.
func (m Model) sidebarWidth() int {
	if !m.sidebarShown() {
		return 0
	}
	return max(sidebarMinWidth, min(sidebarMaxWidth, m.width/4))
}

// noteWidth is the width the note is wrapped to.
func (m Model) noteWidth() int { return m.noteArea() - 2*m.notePad() }

// noteArea is the width beside the sidebar: the note plus its padding.
func (m Model) noteArea() int {
	if w := m.sidebarWidth(); w > 0 {
		return m.width - w - 1 // the border
	}
	return m.width
}

func (m *Model) toggleSidebar() {
	m.sidebar = !m.sidebar
	if !m.sidebar {
		m.focusSidebar = false
	} else if !m.sidebarShown() {
		m.message = "Window too narrow for the sidebar"
	}
	m.rewrap()
}

// sidebarKey handles a key while the notes list has focus (normal mode,
// no pending prefix).
func (m Model) sidebarKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q":
		return m, tea.Quit
	case ":":
		m.mode, m.cmdline = modeCommand, ""
	case "n":
		return m.newNote()
	case "e":
		return m.editCurrent()
	case "j", "down":
		m.selectNote(m.idx + 1)
	case "k", "up":
		m.selectNote(m.idx - 1)
	case "g", "home":
		m.selectNote(0)
	case "G", "end":
		m.selectNote(len(m.notes) - 1)
	case "enter", "esc":
		m.focusSidebar = false
		m.rewrap()
	default:
		if _, _, back := m.focusKeys(); key == back {
			m.focusSidebar = false
			m.rewrap()
		}
	}
	return m, nil
}

// selectNote shows note i (clamped, no wrapping) from the top.
func (m *Model) selectNote(i int) {
	if len(m.notes) == 0 {
		return
	}
	i = max(0, min(i, len(m.notes)-1))
	if i == m.idx {
		return
	}
	m.idx, m.offset, m.cursor = i, 0, 0
	m.rewrap()
}

// keepSidebarVisible scrolls the notes list, a whole entry at a time, so the
// current note is on screen.
func (m *Model) keepSidebarVisible() {
	rows := m.bodyHeight() / m.entryHeight() // entries that fit
	if rows <= 0 {
		m.sideTop = 0
		return
	}
	if m.idx < m.sideTop {
		m.sideTop = m.idx
	}
	if m.idx >= m.sideTop+rows {
		m.sideTop = m.idx - rows + 1
	}
	m.sideTop = max(0, min(m.sideTop, len(m.notes)-rows))
}

// renderSidebar returns the notes list as rows of exactly the sidebar width.
// A last entry that only partly fits is cut off at the bottom.
func (m Model) renderSidebar(rows int) []string {
	w := m.sidebarWidth()
	out := make([]string, 0, rows+m.entryHeight())
	for i := m.sideTop; len(out) < rows; i++ {
		if i >= len(m.notes) {
			out = append(out, strings.Repeat(" ", w))
			continue
		}
		out = append(out, m.renderEntry(m.notes[i], i == m.idx, w)...)
	}
	return out[:rows]
}

// renderEntry draws one note: its title row, then its preview rows, all
// highlighted together when it is the current note and the list has focus.
func (m Model) renderEntry(n store.Note, current bool, w int) []string {
	rows := []string{m.renderSidebarRow(n, current, w)}
	if m.entryHeight() == 1 {
		return rows
	}
	base := lipgloss.NewStyle()
	if current && m.sidebarFocused() {
		base = m.st.cursor
	}
	room := max(1, w-2) // a space on each side, lined up with the title
	preview := previewLines(n.Body, m.preview)
	for k := range m.preview {
		text := ""
		if k < len(preview) {
			text = ansi.Truncate(preview[k], room, "…")
		}
		rows = append(rows, base.Render(" ")+m.st.mute(base).Render(text)+
			base.Render(strings.Repeat(" ", max(0, w-1-lipgloss.Width(text)))))
	}
	return append(rows, m.sidebarSeparator(w))
}

// sidebarSeparator is the faint line under each entry, inset by a space on
// each side so it doesn't touch the border.
func (m Model) sidebarSeparator(w int) string {
	return " " + m.st.separator.Render(strings.Repeat("─", max(0, w-2))) + " "
}

// previewLines returns up to n lines of body after its title, as plain
// text: blank lines, rules and code fences are skipped, markdown markers
// are dropped, and list items, quotes and todos keep a short marker.
func previewLines(body string, n int) []string {
	if n <= 0 {
		return nil
	}
	lines := todo.Lines(body)
	var out []string
	titled := false
	for i, ln := range markdown.Parse(lines) {
		if !titled { // the title is the first line with text, as store.Title has it
			titled = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(lines[i]), "#")) != ""
			continue
		}
		var s string
		switch ln.Kind {
		case markdown.Blank, markdown.Rule, markdown.Fence:
			continue
		case markdown.CodeBlock:
			s = expandTabs(ln.Text)
		case markdown.Bullet:
			s = "• " + plainText(ln.Text)
		case markdown.Numbered:
			s = ln.Marker + " " + plainText(ln.Text)
		case markdown.Quote:
			s = "│ " + plainText(ln.Text)
		case markdown.Todo:
			box := boxOpen
			if ln.Item.Done() {
				box = boxDone
			}
			s = box + " " + plainText(ln.Item.Text)
		default: // text and headings
			s = plainText(ln.Text)
		}
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if out = append(out, s); len(out) == n {
			break
		}
	}
	return out
}

// plainText is text without its inline markdown markers.
func plainText(text string) string {
	var b strings.Builder
	for _, sp := range markdown.Spans(text) {
		if !sp.Marker {
			b.WriteString(sp.Text)
		}
	}
	return b.String()
}

// renderSidebarRow draws one note: its title on the left, todo progress
// and age on the right. The current note is bold, and also highlighted
// while the list has focus.
func (m Model) renderSidebarRow(n store.Note, current bool, w int) string {
	base := lipgloss.NewStyle()
	if current && m.sidebarFocused() {
		base = m.st.cursor
	}
	titleStyle := base
	if current {
		titleStyle = base.Inherit(m.st.current)
	}

	right := formatAge(m.now(), n.Modified)
	if done, total := progress(n.Body); total > 0 {
		right = fmt.Sprintf("%d/%d %s", done, total, right)
	}
	inner := w - 2 // a space on each side
	room := inner - lipgloss.Width(right) - 1
	if room < 6 {
		right, room = "", inner
	}
	title := ansi.Truncate(n.Title, room, "…")
	gap := inner - lipgloss.Width(title) - lipgloss.Width(right)

	return base.Render(" ") + titleStyle.Render(title) +
		base.Render(strings.Repeat(" ", max(0, gap))) +
		m.st.mute(base).Render(right) + base.Render(" ")
}

// progress counts the finished and all todo items in body.
func progress(body string) (done, total int) {
	for _, line := range todo.Lines(body) {
		if it, ok := todo.Parse(line); ok {
			total++
			if it.Done() {
				done++
			}
		}
	}
	return done, total
}

// joinSidebar puts the notes list and its border beside each note row: in
// front of it, or after it (padded to the note width) when the list is on
// the right.
func (m Model) joinSidebar(rows []string) []string {
	if !m.sidebarShown() {
		return rows
	}
	side := m.renderSidebar(len(rows))
	for i := range rows {
		if m.sidebarRight {
			rows[i] = padTo(rows[i], m.noteArea()) + m.st.border + side[i]
		} else {
			rows[i] = side[i] + m.st.border + rows[i]
		}
	}
	return rows
}
