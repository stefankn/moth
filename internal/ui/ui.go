// Package ui is moth's Bubble Tea interface.
package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/store"
)

const tabWidth = 4

var (
	statusStyle = lipgloss.NewStyle().Reverse(true)
	hintStyle   = statusStyle.Faint(true)
)

// Model shows one note at a time, full screen.
type Model struct {
	dir   string
	notes []store.Note
	idx   int // current note

	width, height int
	offset        int      // first visible body line
	lines         []string // current note, wrapped to width

	pending string // first key of a two-key sequence, e.g. "]"
}

// New returns a Model showing notes from dir.
func New(dir string, notes []store.Note) Model {
	return Model{dir: dir, notes: notes}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.rewrap()
	case tea.KeyPressMsg:
		return m.handleKey(msg.String())
	}
	return m, nil
}

func (m Model) handleKey(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.pending != "" {
		seq := m.pending + key
		m.pending = ""
		switch seq {
		case "]n":
			m.switchNote(1)
		case "[n":
			m.switchNote(-1)
		}
		return m, nil
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "]", "[":
		m.pending = key
	case "j", "down":
		m.scroll(1)
	case "k", "up":
		m.scroll(-1)
	case "g", "home":
		m.offset = 0
	case "G", "end":
		m.offset = m.maxOffset()
	}
	return m, nil
}

// switchNote moves by delta notes, wrapping around at both ends.
func (m *Model) switchNote(delta int) {
	if len(m.notes) == 0 {
		return
	}
	m.idx = ((m.idx+delta)%len(m.notes) + len(m.notes)) % len(m.notes)
	m.offset = 0
	m.rewrap()
}

func (m *Model) scroll(delta int) {
	m.offset = max(0, min(m.offset+delta, m.maxOffset()))
}

func (m Model) bodyHeight() int { return max(0, m.height-1) } // last row is the status line

func (m Model) maxOffset() int { return max(0, len(m.lines)-m.bodyHeight()) }

// rewrap splits the current note into lines that fit the window width.
func (m *Model) rewrap() {
	m.lines = nil
	if len(m.notes) == 0 || m.width <= 0 {
		return
	}
	body := strings.ReplaceAll(m.notes[m.idx].Body, "\t", strings.Repeat(" ", tabWidth))
	body = strings.TrimRight(body, "\n")
	if body != "" {
		m.lines = strings.Split(lipgloss.Wrap(body, m.width, ""), "\n")
	}
	m.offset = min(m.offset, m.maxOffset())
}

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}

	body := make([]string, m.bodyHeight())
	if len(m.notes) == 0 {
		if len(body) > 0 {
			msg := fmt.Sprintf("No notes yet in %s", m.dir)
			body[len(body)/2] = lipgloss.PlaceHorizontal(m.width, lipgloss.Center, ansi.Truncate(msg, m.width, "…"))
		}
	} else {
		end := min(m.offset+len(body), len(m.lines))
		copy(body, m.lines[m.offset:end])
	}

	return strings.Join(append(body, m.statusLine()), "\n")
}

func (m Model) statusLine() string {
	left := " moth"
	if len(m.notes) > 0 {
		left = fmt.Sprintf(" %s · %d/%d", m.notes[m.idx].Title, m.idx+1, len(m.notes))
	}
	if m.pending != "" {
		left += "  " + m.pending
	}
	right := hintStyle.Render("]n/[n note  j/k scroll  q quit ")

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		// Not enough room: drop the hints and truncate the title.
		line := ansi.Truncate(left, m.width, "…")
		return statusStyle.Render(line + strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
	}
	return statusStyle.Render(left+strings.Repeat(" ", gap)) + right
}
