package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/markdown"
	"github.com/stefankn/moth/internal/todo"
)

const (
	tabWidth  = 4
	boxOpen   = "☐"
	boxDone   = "☑"
	hintsItem = "x toggle  o/O add  r rename  dd del  J/K move  e edit "
	hintsText = "]n/[n note  o add  ␣t todo  e edit  n new  : cmd  q quit "
	hintsEdit = "enter save  esc cancel "
)

// screenLine is one row of the note as shown on screen.
type screenLine struct {
	src    int    // index into Model.src, or -1 for the input row of a new item
	prefix string // indent and checkbox of a todo item ("" for other lines)
	text   string
	item   bool // part of a todo item
	done   bool // part of a finished todo item
	input  bool // shows the single-line input
}

// rewrap splits the current note into lines and wraps them to the window
// width. Todo items are shown with a checkbox symbol and their wrapped text
// lines up under the first line's text.
func (m *Model) rewrap() {
	m.src, m.screen = nil, nil
	if len(m.notes) > 0 {
		m.src = todo.Lines(m.notes[m.idx].Body)
	}
	m.cursor = max(0, min(m.cursor, len(m.src)-1))
	m.keepSidebarVisible()
	if m.width <= 0 {
		return
	}
	width := m.noteWidth()

	adding := m.mode == modeInput && m.inputKind != inputRename
	addRow := func() {
		prefix := boxOpen + " "
		if it, ok := m.currentItem(); ok {
			prefix = expandTabs(it.Indent) + prefix
		}
		m.screen = append(m.screen, screenLine{src: -1, prefix: prefix, item: true, input: true})
		m.input.SetWidth(max(1, width-lipgloss.Width(prefix)-1))
	}

	parsed := markdown.Parse(m.src)
	for i, line := range m.src {
		if adding && m.inputAt == i {
			addRow()
		}
		ln := parsed[i]
		raw := m.showsRaw(i) // the cursor line shows its markdown as written
		if ln.Kind != markdown.Todo {
			if !raw {
				m.screen = append(m.screen, m.styledLines(i, ln)...)
				continue
			}
			for part := range strings.SplitSeq(lipgloss.Wrap(expandTabs(line), width, ""), "\n") {
				m.screen = append(m.screen, screenLine{src: i, text: part})
			}
			continue
		}

		it := ln.Item
		box := boxOpen
		if it.Done() {
			box = boxDone
		}
		prefix := expandTabs(it.Indent) + box + " "
		if m.mode == modeInput && m.inputKind == inputRename && m.inputAt == i {
			m.screen = append(m.screen, screenLine{src: i, prefix: prefix, item: true, input: true})
			m.input.SetWidth(max(1, width-lipgloss.Width(prefix)-1))
			continue
		}
		if !raw {
			m.screen = append(m.screen, m.todoLines(i, ln, prefix)...)
			continue
		}
		pad := strings.Repeat(" ", lipgloss.Width(prefix))
		textWidth := max(1, width-len(pad))
		parts := strings.Split(lipgloss.Wrap(expandTabs(it.Text), textWidth, ""), "\n")
		for k, part := range parts {
			p := prefix
			if k > 0 {
				p = pad
			}
			m.screen = append(m.screen, screenLine{src: i, prefix: p, text: part, item: true, done: it.Done()})
		}
	}
	if adding && m.inputAt >= len(m.src) {
		addRow()
	}
	m.ensureVisible()
}

func expandTabs(s string) string { return strings.ReplaceAll(s, "\t", strings.Repeat(" ", tabWidth)) }

// showsRaw reports whether line i is drawn as its plain markdown source: the
// highlighted cursor line is, so you see what e will open. While the notes
// list has focus the note has no cursor line and is fully styled.
func (m Model) showsRaw(i int) bool {
	return i == m.cursor && m.mode != modeInput && !m.sidebarFocused()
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

	rows := make([]string, m.bodyHeight())
	if len(m.notes) == 0 {
		if len(rows) > 0 {
			msg := fmt.Sprintf("No notes yet in %s, press n to create one", m.store.Dir)
			w := m.noteWidth()
			rows[len(rows)/2] = lipgloss.PlaceHorizontal(w, lipgloss.Center, ansi.Truncate(msg, w, "…"))
		}
	} else {
		for i := range rows {
			if m.offset+i >= len(m.screen) {
				break
			}
			rows[i] = m.renderLine(m.screen[m.offset+i])
		}
	}

	body := append(m.topRows(), m.joinSidebar(m.padNote(rows))...)
	out := strings.Join(append(body, m.statusLine()), "\n")
	if m.mode == modePicker {
		out = m.overlayPicker(out)
	}
	return out
}

// minNoteText is the narrowest the note's text gets before padding shrinks.
const minNoteText = 20

// WithPadding sets the blank columns on each side of the note; any padding
// also adds a blank row above the note and the sidebar.
func (m Model) WithPadding(cols int) Model {
	m.padding = max(0, cols)
	m.rewrap()
	return m
}

// notePad is the padding on each side of the note, reduced in narrow windows
// so the text keeps at least minNoteText columns.
func (m Model) notePad() int {
	if m.padding <= 0 {
		return 0
	}
	return max(0, min(m.padding, (m.noteArea()-minNoteText)/2))
}

// padTop is the number of blank rows above the note and the sidebar.
func (m Model) padTop() int {
	if m.padding > 0 && m.height >= 8 {
		return 1
	}
	return 0
}

// padNote puts the side padding around each note row.
func (m Model) padNote(rows []string) []string {
	p := m.notePad()
	if p == 0 {
		return rows
	}
	side := strings.Repeat(" ", p)
	for i, r := range rows {
		rows[i] = side + padTo(r, m.noteWidth()) + side
	}
	return rows
}

// topRows are the blank rows above the body, with the sidebar border
// continuing through them.
func (m Model) topRows() []string {
	rows := make([]string, m.padTop())
	for i := range rows {
		if !m.sidebarShown() {
			continue
		}
		list := strings.Repeat(" ", m.sidebarWidth())
		if m.sidebarRight {
			rows[i] = strings.Repeat(" ", m.noteArea()) + m.st.border + list
		} else {
			rows[i] = list + m.st.border
		}
	}
	return rows
}

func (m Model) renderLine(sl screenLine) string {
	if sl.input {
		return sl.prefix + m.input.View()
	}

	if !m.showsRaw(sl.src) {
		return sl.prefix + sl.text // already styled by rewrap
	}

	// The cursor line: plain text on the highlight.
	base := m.st.cursor
	prefixStyle, textStyle := base, base
	if sl.done {
		prefixStyle = m.st.mute(base)
		textStyle = m.st.mute(base).Strikethrough(true)
	}

	out := prefixStyle.Render(sl.prefix) + textStyle.Render(sl.text)
	if pad := m.noteWidth() - lipgloss.Width(sl.prefix+sl.text); pad > 0 {
		out += base.Render(strings.Repeat(" ", pad))
	}
	return out
}

func (m Model) statusLine() string {
	switch {
	case m.mode == modeCommand:
		return m.fillStyled(":"+m.cmdline+"█", m.st.bar)
	case m.mode == modeConfirmDelete:
		return m.fill(fmt.Sprintf(" Delete %q? (y/n)", m.notes[m.idx].Title), "")
	case m.isError:
		return m.fillStyled(" "+m.message, m.st.errBar)
	case m.message != "":
		return m.fillStyled(" "+m.message, m.st.bar)
	}

	left := " moth"
	if len(m.notes) > 0 {
		left = fmt.Sprintf(" %s · %d/%d", m.notes[m.idx].Title, m.idx+1, len(m.notes))
	}
	if m.pending != "" {
		left += "  " + strings.Replace(m.pending, "space", "␣", 1)
	}

	hints := hintsText
	switch m.mode {
	case modePicker:
		hints = hintsPicker
	case modeInput:
		hints = hintsEdit
	default:
		if m.sidebarFocused() {
			hints = m.sidebarHints()
			break
		}
		if _, ok := m.currentItem(); ok {
			hints = hintsItem
		}
	}
	return m.fill(left, hints)
}

// fill renders a full-width status bar with left text and faint right-aligned
// hints, dropping the hints and truncating left when there isn't room.
func (m Model) fill(left, hints string) string {
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(hints)
	if gap < 1 {
		return m.fillStyled(left, m.st.bar)
	}
	return m.st.bar.Render(left+strings.Repeat(" ", gap)) + m.st.hints.Render(hints)
}

// fillStyled renders text in style across the full width, cut off with …
// when it doesn't fit.
func (m Model) fillStyled(text string, style lipgloss.Style) string {
	line := ansi.Truncate(text, m.width, "…")
	return style.Render(line + strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
}
