package ui

import (
	"errors"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/store"
	"github.com/stefankn/moth/internal/todo"
)

// apply saves body as the current note's new text and puts the cursor on
// line cursor. If the file changed on disk since it was loaded, nothing is
// saved and the note is reloaded instead.
func (m *Model) apply(body string, cursor int) {
	if len(m.notes) == 0 {
		return
	}
	n := m.notes[m.idx]
	n.Body = body
	err := m.store.SaveIfUnchanged(&n, m.notes[m.idx].Modified)
	if errors.Is(err, store.ErrConflict) {
		m.reload(n.ID, m.idx)
		m.setError("Note changed on disk, reloaded")
		return
	}
	if err != nil {
		m.setError(err.Error())
		return
	}
	m.notes[m.idx] = n
	m.cursor = cursor
	m.rewrap()
}

func (m *Model) body() string {
	if len(m.notes) == 0 {
		return ""
	}
	return m.notes[m.idx].Body
}

func (m *Model) toggleItem() {
	if body, ok := todo.Toggle(m.body(), m.cursor); ok {
		m.apply(body, m.cursor)
	}
}

func (m *Model) deleteItem() {
	if body, cursor, ok := todo.Delete(m.body(), m.cursor); ok {
		m.apply(body, cursor)
	}
}

func (m *Model) moveItem(delta int) {
	if body, cursor, ok := todo.Move(m.body(), m.cursor, delta); ok {
		m.apply(body, cursor)
	}
}

func (m Model) convertLine() (tea.Model, tea.Cmd) {
	if len(m.notes) == 0 {
		m.setError("No note; press n to create one")
		return m, nil
	}
	before := m.body()
	body, ok := todo.Convert(before, m.cursor)
	if !ok {
		return m, nil
	}
	m.apply(body, m.cursor)
	// A converted blank line has no text yet: ask for it right away, and
	// undo the conversion if no text is given.
	if it, ok := m.currentItem(); ok && it.Text == "" && !m.isError {
		next, cmd := m.startRename()
		nm := next.(Model)
		nm.undoBody, nm.undoOnCancel = before, true
		return nm, cmd
	}
	return m, nil
}

// --- single-line input -------------------------------------------------------

func (m Model) startAdd(kind inputKind) (tea.Model, tea.Cmd) {
	if len(m.notes) == 0 {
		m.setError("No note; press n to create one")
		return m, nil
	}
	at := m.cursor
	if kind == inputBelow {
		at = todo.BelowIndex(m.body(), m.cursor)
	}
	if len(m.src) == 0 {
		at = 0
	}
	return m.startInput(kind, at, "")
}

func (m Model) startRename() (tea.Model, tea.Cmd) {
	it, ok := m.currentItem()
	if !ok {
		return m, nil
	}
	return m.startInput(inputRename, m.cursor, it.Text)
}

// newInput returns a single-line input holding value, with the cursor at
// the end. Call Focus on it to start typing.
func newInput(value string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	styles := in.Styles()
	styles.Cursor.Blink = false // a steady cursor; also keeps blink timers out of the update loop
	in.SetStyles(styles)
	in.SetValue(value)
	in.CursorEnd()
	return in
}

func (m Model) startInput(kind inputKind, at int, value string) (tea.Model, tea.Cmd) {
	m.input = newInput(value)
	cmd := m.input.Focus()
	m.mode, m.inputKind, m.inputAt = modeInput, kind, at
	m.rewrap()
	m.ensureVisible()
	return m, cmd
}

func (m Model) inputKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.cancelInput()
		return m, nil
	case "enter":
		text := strings.TrimSpace(m.input.Value())
		kind := m.inputKind
		if text == "" {
			m.cancelInput() // nothing to add; an empty rename keeps the old text
			return m, nil
		}
		m.endInput()
		switch kind {
		case inputBelow:
			body, line := todo.InsertBelow(m.body(), m.cursor, text)
			m.apply(body, line)
		case inputAbove:
			body, line := todo.InsertAbove(m.body(), m.cursor, text)
			m.apply(body, line)
		case inputRename:
			if body, ok := todo.Rename(m.body(), m.cursor, text); ok {
				m.apply(body, m.cursor)
			}
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) endInput() {
	m.mode = modeNormal
	m.undoOnCancel, m.undoBody = false, ""
	m.input.Blur()
	m.rewrap()
}

// cancelInput leaves input mode without a change, undoing a blank line's
// conversion into an item if the input was started by <space>t.
func (m *Model) cancelInput() {
	undo, body := m.undoOnCancel, m.undoBody
	m.endInput()
	if undo {
		m.apply(body, m.cursor)
	}
}
