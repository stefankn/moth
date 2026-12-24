// Package ui is moth's Bubble Tea interface.
package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/opener"
	"github.com/stefankn/moth/internal/store"
)

const tabWidth = 4

var (
	statusStyle = lipgloss.NewStyle().Reverse(true)
	hintStyle   = statusStyle.Faint(true)
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Red).Bold(true)
)

type mode int

const (
	modeNormal mode = iota
	modeCommand
	modeConfirmDelete
)

// Model shows one note at a time, full screen.
type Model struct {
	store  *store.Store
	opener opener.Opener

	notes []store.Note
	idx   int // current note

	width, height int
	offset        int      // first visible screen line
	lines         []string // current note, wrapped to width
	srcLine       []int    // original 1-based line number of each entry in lines

	mode    mode
	pending string // first key of a two-key sequence, e.g. "]"
	cmdline string // text typed after ':'

	message string // shown on the status row until the next key press
	isError bool

	editing string // ID of the note open in the editor
	created bool   // the note being edited was just made with n
	prevID  string // note to return to if a new note is left empty
}

// New returns a Model showing notes from s, edited with o.
func New(s *store.Store, o opener.Opener, notes []store.Note) Model {
	return Model{store: s, opener: o, notes: notes}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.rewrap()
	case opener.EditorClosedMsg:
		m.editorClosed(msg)
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.mode {
	case modeCommand:
		return m.commandKey(msg)
	case modeConfirmDelete:
		return m.confirmKey(key)
	}

	m.message, m.isError = "", false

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
	case "e":
		return m.editCurrent()
	case "n":
		return m.newNote()
	case ":":
		m.mode, m.cmdline = modeCommand, ""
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

// --- editing -----------------------------------------------------------------

func (m Model) editCurrent() (tea.Model, tea.Cmd) {
	if len(m.notes) == 0 {
		m.setError("No note to edit; press n to create one")
		return m, nil
	}
	n := m.notes[m.idx]
	m.editing, m.created = n.ID, false
	return m, m.opener.Open(n.Path, m.topLine())
}

func (m Model) newNote() (tea.Model, tea.Cmd) {
	n, err := m.store.Create()
	if err != nil {
		m.setError(err.Error())
		return m, nil
	}
	m.prevID = m.currentID()
	m.editing, m.created = n.ID, true
	m.reload(n.ID, 0)
	return m, m.opener.Open(n.Path, 1)
}

func (m *Model) editorClosed(msg opener.EditorClosedMsg) {
	id, created := m.editing, m.created
	m.editing, m.created = "", false

	if created {
		n, err := m.store.Load(id)
		if err == nil && strings.TrimSpace(n.Body) == "" {
			if err := m.store.Delete(id); err != nil {
				m.setError(err.Error())
			}
			m.reload(m.prevID, 0)
			if msg.Err == nil && !m.isError {
				m.message = "Empty note discarded"
			}
		} else {
			m.reload(id, 0)
		}
	} else {
		m.reload(id, 0)
	}

	if msg.Err != nil {
		m.setError("editor: " + msg.Err.Error())
	}
}

// --- command line ------------------------------------------------------------

func (m Model) commandKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
	case "enter":
		m.mode = modeNormal
		return m.runCommand(strings.TrimSpace(m.cmdline))
	case "backspace":
		if m.cmdline == "" {
			m.mode = modeNormal
		} else {
			r := []rune(m.cmdline)
			m.cmdline = string(r[:len(r)-1])
		}
	default:
		m.cmdline += msg.Text
	}
	return m, nil
}

func (m Model) runCommand(cmd string) (tea.Model, tea.Cmd) {
	m.message, m.isError = "", false
	switch cmd {
	case "":
	case "q", "quit":
		return m, tea.Quit
	case "new":
		return m.newNote()
	case "delete", "del":
		if len(m.notes) == 0 {
			m.setError("No note to delete")
		} else {
			m.mode = modeConfirmDelete
		}
	default:
		m.setError("Unknown command: " + cmd)
	}
	return m, nil
}

func (m Model) confirmKey(key string) (tea.Model, tea.Cmd) {
	m.mode = modeNormal
	if key != "y" {
		m.message = "Delete cancelled"
		return m, nil
	}
	n := m.notes[m.idx]
	if err := m.store.Delete(n.ID); err != nil {
		m.setError(err.Error())
		return m, nil
	}
	// The deleted note is gone, so the note after it moves into its index.
	m.reload("", m.idx)
	m.message = fmt.Sprintf("Deleted %q", n.Title)
	return m, nil
}

// --- state helpers -----------------------------------------------------------

// reload re-reads the notes from the store and selects the note with id,
// or the note at index fallback if id is not found. The scroll position is
// kept only when the same note stays selected.
func (m *Model) reload(id string, fallback int) {
	oldID := m.currentID()
	notes, err := m.store.List()
	if err != nil {
		m.setError(err.Error())
		return
	}
	m.notes = notes
	m.idx = max(0, min(fallback, len(notes)-1))
	for i, n := range notes {
		if id != "" && n.ID == id {
			m.idx = i
			break
		}
	}
	if m.currentID() != oldID {
		m.offset = 0
	}
	m.rewrap()
}

func (m Model) currentID() string {
	if len(m.notes) == 0 {
		return ""
	}
	return m.notes[m.idx].ID
}

func (m *Model) setError(msg string) {
	m.message, m.isError = msg, true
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

// topLine is the original line number shown at the top of the screen.
func (m Model) topLine() int {
	if m.offset >= len(m.srcLine) {
		return 1
	}
	return m.srcLine[m.offset]
}

// rewrap splits the current note into lines that fit the window width,
// remembering which original line each screen line came from.
func (m *Model) rewrap() {
	m.lines, m.srcLine = nil, nil
	if len(m.notes) == 0 || m.width <= 0 {
		m.offset = 0
		return
	}
	body := strings.ReplaceAll(m.notes[m.idx].Body, "\t", strings.Repeat(" ", tabWidth))
	body = strings.TrimRight(body, "\n")
	if body != "" {
		for i, line := range strings.Split(body, "\n") {
			for part := range strings.SplitSeq(lipgloss.Wrap(line, m.width, ""), "\n") {
				m.lines = append(m.lines, part)
				m.srcLine = append(m.srcLine, i+1)
			}
		}
	}
	m.offset = min(m.offset, m.maxOffset())
}

// --- view --------------------------------------------------------------------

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
			msg := fmt.Sprintf("No notes yet in %s, press n to create one", m.store.Dir)
			body[len(body)/2] = lipgloss.PlaceHorizontal(m.width, lipgloss.Center, ansi.Truncate(msg, m.width, "…"))
		}
	} else {
		end := min(m.offset+len(body), len(m.lines))
		copy(body, m.lines[m.offset:end])
	}

	return strings.Join(append(body, m.statusLine()), "\n")
}

func (m Model) statusLine() string {
	switch {
	case m.mode == modeCommand:
		return ansi.Truncate(":"+m.cmdline+"█", m.width, "")
	case m.mode == modeConfirmDelete:
		return m.fill(fmt.Sprintf(" Delete %q? (y/n)", m.notes[m.idx].Title), "")
	case m.isError:
		return errorStyle.Render(ansi.Truncate(" "+m.message, m.width, "…"))
	case m.message != "":
		return ansi.Truncate(" "+m.message, m.width, "…")
	}

	left := " moth"
	if len(m.notes) > 0 {
		left = fmt.Sprintf(" %s · %d/%d", m.notes[m.idx].Title, m.idx+1, len(m.notes))
	}
	if m.pending != "" {
		left += "  " + m.pending
	}
	return m.fill(left, "]n/[n note  e edit  n new  : cmd  q quit ")
}

// fill renders a full-width status bar with left text and faint right-aligned
// hints, dropping the hints and truncating left when there isn't room.
func (m Model) fill(left, hints string) string {
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(hints)
	if gap < 1 {
		line := ansi.Truncate(left, m.width, "…")
		return statusStyle.Render(line + strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
	}
	return statusStyle.Render(left+strings.Repeat(" ", gap)) + hintStyle.Render(hints)
}
