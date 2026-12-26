package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/store"
	"github.com/stefankn/moth/internal/todo"
)

const (
	sidebarMinWidth  = 20 // columns for the notes list, not counting the border
	sidebarMaxWidth  = 36
	sidebarMinWindow = 70 // narrower windows hide the sidebar
	hintsSidebar     = "j/k note  enter open  n new  dd del  e edit  ctrl+l note "
)

var (
	sidebarBorder  = dimStyle.Render("│")
	sidebarCurrent = lipgloss.NewStyle().Bold(true)
)

// WithSidebar sets whether the notes list is shown beside the note.
func (m Model) WithSidebar(on bool) Model {
	m.sidebar = on
	m.rewrap()
	return m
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
func (m Model) noteWidth() int {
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
	case "enter", "l", "esc":
		m.focusSidebar = false
		m.rewrap()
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

// keepSidebarVisible scrolls the notes list so the current note is on screen.
func (m *Model) keepSidebarVisible() {
	rows := m.bodyHeight()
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
func (m Model) renderSidebar(rows int) []string {
	w := m.sidebarWidth()
	out := make([]string, rows)
	for r := range out {
		i := m.sideTop + r
		if i >= len(m.notes) {
			out[r] = strings.Repeat(" ", w)
			continue
		}
		out[r] = m.renderSidebarRow(m.notes[i], i == m.idx, w)
	}
	return out
}

// renderSidebarRow draws one note: its title on the left, todo progress
// and age on the right. The current note is bold, and also highlighted
// while the list has focus.
func (m Model) renderSidebarRow(n store.Note, current bool, w int) string {
	base := lipgloss.NewStyle()
	if current && m.sidebarFocused() {
		base = cursorStyle
	}
	titleStyle := base
	if current {
		titleStyle = base.Inherit(sidebarCurrent)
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
		base.Faint(true).Render(right) + base.Render(" ")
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

// joinSidebar puts the notes list and its border in front of each note row.
func (m Model) joinSidebar(rows []string) []string {
	if !m.sidebarShown() {
		return rows
	}
	side := m.renderSidebar(len(rows))
	for i := range rows {
		rows[i] = side[i] + sidebarBorder + rows[i]
	}
	return rows
}
