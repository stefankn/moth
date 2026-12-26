// Package ui is moth's Bubble Tea interface.
package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/config"
	"github.com/stefankn/moth/internal/opener"
	"github.com/stefankn/moth/internal/store"
	"github.com/stefankn/moth/internal/todo"
)

type mode int

const (
	modeNormal mode = iota
	modeCommand
	modeConfirmDelete
	modeInput  // single-line input for adding or renaming a todo
	modePicker // fuzzy note picker
)

type inputKind int

const (
	inputBelow inputKind = iota
	inputAbove
	inputRename
)

// prefixKeys start a two-key sequence such as "]n", "dd" or "<space>t".
var prefixKeys = map[string]bool{"]": true, "[": true, "d": true, "c": true, "space": true}

// Model shows one note at a time, full screen, with a line cursor.
type Model struct {
	store  *store.Store
	opener opener.Opener

	notes []store.Note
	idx   int // current note

	width, height int
	src           []string     // current note split into lines
	screen        []screenLine // src wrapped to the window width
	offset        int          // first visible screen line
	cursor        int          // current line, index into src

	mode    mode
	pending string // first key of a two-key sequence
	cmdline string // text typed after ':'

	picker picker
	st     styles // colours from the theme

	sidebar      bool // show the notes list beside the note (when wide enough)
	focusSidebar bool // keys go to the notes list
	sidebarRight bool // the notes list is on the right of the note
	padding      int  // blank columns on each side of the note (see notePad)
	sideTop      int  // first note shown in the list
	preview      int  // lines of each note shown under its title in the list

	now func() time.Time // replaceable in tests

	changes   <-chan struct{} // notes folder changed (nil: not watching)
	watchErrs <-chan error

	input     textinput.Model
	inputKind inputKind
	inputAt   int // rename: the line being renamed; add: where the new line goes

	undoOnCancel bool   // cancelling the input restores undoBody (after <space>t on a blank line)
	undoBody     string // the note's text before that conversion

	message string // shown on the status row until the next key press
	isError bool

	editing map[string]editSession // notes open in an editor, by path
	prevID  string                 // note to return to if a new note is left empty
}

// editSession is a note open in the external editor. With the exec opener
// there is at most one; Rex panes let moth run on, so there can be several.
type editSession struct {
	id      string
	created bool // made with n: discard it if it is left empty
}

// New returns a Model showing notes from s, edited with o.
func New(s *store.Store, o opener.Opener, notes []store.Note) Model {
	return Model{store: s, opener: o, notes: notes, now: time.Now, st: newStyles(config.Theme{}), editing: map[string]editSession{}}
}

func (m Model) Init() tea.Cmd { return m.waitForChange() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.rewrap()
		return m, nil
	case notesChangedMsg:
		m.notesChanged()
		return m, m.waitForChange()
	case watchErrorMsg:
		m.setError("Watching notes folder: " + msg.err.Error())
		return m, m.waitForChange()
	case opener.EditorClosedMsg:
		m.editorClosed(msg)
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	var cmd tea.Cmd
	switch m.mode { // other messages for the focused input, e.g. paste
	case modeInput:
		m.input, cmd = m.input.Update(msg)
	case modePicker:
		before := m.picker.input.Value()
		m.picker.input, cmd = m.picker.input.Update(msg)
		m.picker.queryChanged(before, m.notes)
	}
	return m, cmd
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
	case modeInput:
		return m.inputKey(msg)
	case modePicker:
		return m.pickerKey(msg)
	}

	m.message, m.isError = "", false

	if m.pending != "" {
		seq := m.pending + " " + key
		m.pending = ""
		switch seq {
		case "] n":
			m.switchNote(1)
		case "[ n":
			m.switchNote(-1)
		case "space space", "space f":
			return m.openPicker()
		case "space s":
			m.toggleSidebar()
		case "d d":
			if m.sidebarFocused() {
				return m.askDelete()
			}
			m.deleteItem()
		}
		if m.sidebarFocused() { // the rest act on the note's lines
			return m, nil
		}
		switch seq {
		case "c c":
			return m.startRename()
		case "space t":
			return m.convertLine()
		}
		return m, nil
	}

	if prefixKeys[key] {
		m.pending = key
		return m, nil
	}

	toList, toNote, _ := m.focusKeys()
	switch key {
	case toList:
		if m.sidebarShown() && !m.focusSidebar {
			m.focusSidebar = true
			m.rewrap() // the cursor line is not drawn raw while the list has focus
		}
		return m, nil
	case toNote:
		if m.focusSidebar {
			m.focusSidebar = false
			m.rewrap()
		}
		return m, nil
	}
	if m.sidebarFocused() {
		return m.sidebarKey(key)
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
	case "j", "down":
		m.moveCursor(1)
	case "k", "up":
		m.moveCursor(-1)
	case "g", "home":
		m.moveCursor(-len(m.src))
	case "G", "end":
		m.moveCursor(len(m.src))
	case "x", "enter":
		m.toggleItem()
	case "r":
		return m.startRename()
	case "o":
		return m.startAdd(inputBelow)
	case "O":
		return m.startAdd(inputAbove)
	case "J":
		m.moveItem(1)
	case "K":
		m.moveItem(-1)
	}
	return m, nil
}

// --- editing in the external editor -----------------------------------------

func (m Model) editCurrent() (tea.Model, tea.Cmd) {
	if len(m.notes) == 0 {
		m.setError("No note to edit; press n to create one")
		return m, nil
	}
	n := m.notes[m.idx]
	if _, open := m.editing[n.Path]; !open { // keep created if it is a new note
		m.editing[n.Path] = editSession{id: n.ID}
	}
	return m, m.opener.Open(n.Path, m.cursor+1)
}

func (m Model) newNote() (tea.Model, tea.Cmd) {
	n, err := m.store.Create()
	if err != nil {
		m.setError(err.Error())
		return m, nil
	}
	m.prevID = m.currentID()
	m.editing[n.Path] = editSession{id: n.ID, created: true}
	m.reload(n.ID, 0)
	return m, m.opener.Open(n.Path, 1)
}

func (m *Model) editorClosed(msg opener.EditorClosedMsg) {
	ed, ok := m.editing[msg.Path]
	delete(m.editing, msg.Path)

	// Stay on the note being shown: with the exec opener that is the edited
	// note, with a Rex pane the user may have moved on while editing.
	show := m.currentID()
	if ok && ed.created {
		n, err := m.store.Load(ed.id)
		if err == nil && strings.TrimSpace(n.Body) == "" {
			if err := m.store.Delete(ed.id); err != nil {
				m.setError(err.Error())
			}
			if show == ed.id {
				show = m.prevID
			}
			if msg.Err == nil && !m.isError {
				m.message = "Empty note discarded"
			}
		}
	}
	m.reload(show, 0)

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
		return m.askDelete()
	default:
		m.setError("Unknown command: " + cmd)
	}
	return m, nil
}

// askDelete asks for a y/n confirmation before deleting the current note.
func (m Model) askDelete() (tea.Model, tea.Cmd) {
	if len(m.notes) == 0 {
		m.setError("No note to delete")
	} else {
		m.mode = modeConfirmDelete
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
// or the note at index fallback if id is not found. The cursor and scroll
// position are kept only when the same note stays selected.
func (m *Model) reload(id string, fallback int) {
	notes, err := m.store.List()
	if err != nil {
		m.setError(err.Error())
		return
	}
	m.useNotes(notes, id, fallback)
}

// useNotes replaces the notes with a freshly listed set; see reload.
func (m *Model) useNotes(notes []store.Note, id string, fallback int) {
	oldID := m.currentID()
	m.notes = notes
	m.idx = max(0, min(fallback, len(notes)-1))
	for i, n := range notes {
		if id != "" && n.ID == id {
			m.idx = i
			break
		}
	}
	if m.currentID() != oldID {
		m.offset, m.cursor = 0, 0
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
	m.offset, m.cursor = 0, 0
	m.rewrap()
}

func (m *Model) moveCursor(delta int) {
	m.cursor = max(0, min(m.cursor+delta, len(m.src)-1))
	m.rewrap() // the cursor line is drawn raw, which can change the wrapping
}

// bodyHeight is the rows for the note and the sidebar: all but the status
// line and the top padding.
func (m Model) bodyHeight() int { return max(0, m.height-1-m.padTop()) }

// ensureVisible scrolls so that all screen lines of the cursor line are
// visible (or at least its first one, if it is taller than the screen).
func (m *Model) ensureVisible() {
	first, last := -1, -1
	for i, sl := range m.screen {
		if sl.src == m.cursor || (sl.input && m.inputKind != inputRename) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		m.offset = 0
		return
	}
	h := m.bodyHeight()
	if last >= m.offset+h {
		m.offset = last - h + 1
	}
	if first < m.offset || last-first >= h {
		m.offset = first
	}
	m.offset = max(0, min(m.offset, max(0, len(m.screen)-h)))
}

// currentItem returns the todo item on the cursor line, if there is one.
func (m Model) currentItem() (todo.Item, bool) {
	if m.cursor >= len(m.src) {
		return todo.Item{}, false
	}
	return todo.Parse(m.src[m.cursor])
}
