package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stefankn/moth/internal/store"
)

// notesChangedMsg means notes in the folder changed on disk.
type notesChangedMsg struct{}

// watchErrorMsg is an error from watching the notes folder.
type watchErrorMsg struct{ err error }

// WithChanges makes the model reload when changes receives a signal, and
// show errors from errs. Both usually come from a watch.Watcher.
func (m Model) WithChanges(changes <-chan struct{}, errs <-chan error) Model {
	m.changes, m.watchErrs = changes, errs
	return m
}

// WithError shows msg as an error on the status line at startup.
func (m Model) WithError(msg string) Model {
	m.setError(msg)
	return m
}

// waitForChange waits for the next change or error. It returns nil when not
// watching.
func (m Model) waitForChange() tea.Cmd {
	if m.changes == nil {
		return nil
	}
	changes, errs := m.changes, m.watchErrs
	return func() tea.Msg {
		select {
		case _, ok := <-changes:
			if !ok {
				return nil
			}
			return notesChangedMsg{}
		case err, ok := <-errs:
			if !ok {
				return nil
			}
			return watchErrorMsg{err}
		}
	}
}

// notesChanged reloads the notes after a change on disk, keeping the current
// note, cursor and scroll position where possible. Changes moth made itself
// (every note has the ID and modification time moth already knows) are
// ignored.
func (m *Model) notesChanged() {
	notes, err := m.store.List()
	if err != nil {
		m.setError(err.Error())
		return
	}
	if sameNotes(m.notes, notes) {
		return
	}

	oldID, oldBody := m.currentID(), m.body()
	pickedID := ""
	if m.mode == modePicker && len(m.picker.results) > 0 {
		pickedID = m.notes[m.picker.results[m.picker.sel].note].ID
	}

	m.useNotes(notes, oldID, m.idx)
	gone := oldID != "" && m.currentID() != oldID
	changed := gone || m.body() != oldBody

	switch m.mode {
	case modeInput:
		if changed {
			m.endInput() // also drops a pending <space>t undo: it is out of date
			m.setError("Note changed on disk")
			return
		}
	case modeConfirmDelete:
		if gone {
			m.mode = modeNormal
		}
	case modePicker:
		m.refreshPicker(pickedID)
	}
	if gone {
		m.message, m.isError = "Note deleted on disk", false
	}
}

// refreshPicker re-runs the picker's query on the current notes and selects
// the note with id again, or the top result if it is gone.
func (m *Model) refreshPicker(id string) {
	p := &m.picker
	p.results = matchNotes(m.notes, p.input.Value())
	p.sel, p.top = 0, 0
	for i, r := range p.results {
		if m.notes[r.note].ID == id {
			p.sel = i
			break
		}
	}
	p.scrollToSel(m.pickerRows())
}

// sameNotes reports whether a and b hold the same notes with the same
// modification times, in any order.
func sameNotes(a, b []store.Note) bool {
	if len(a) != len(b) {
		return false
	}
	mod := make(map[string]time.Time, len(a))
	for _, n := range a {
		mod[n.ID] = n.Modified
	}
	for _, n := range b {
		if t, ok := mod[n.ID]; !ok || !t.Equal(n.Modified) {
			return false
		}
	}
	return true
}
