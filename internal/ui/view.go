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

var (
	statusStyle = lipgloss.NewStyle().Reverse(true)
	hintStyle   = statusStyle.Faint(true)
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Red).Bold(true)
	cursorStyle = lipgloss.NewStyle().Background(lipgloss.Color("237"))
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

	out := strings.Join(append(m.joinSidebar(rows), m.statusLine()), "\n")
	if m.mode == modePicker {
		out = m.overlayPicker(out)
	}
	return out
}

func (m Model) renderLine(sl screenLine) string {
	if sl.input {
		return sl.prefix + m.input.View()
	}

	if !m.showsRaw(sl.src) {
		return sl.prefix + sl.text // already styled by rewrap
	}

	// The cursor line: plain text on the highlight.
	base := cursorStyle
	prefixStyle, textStyle := base, base
	if sl.done {
		prefixStyle = base.Faint(true)
		textStyle = base.Faint(true).Strikethrough(true)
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
			hints = hintsSidebar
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
		line := ansi.Truncate(left, m.width, "…")
		return statusStyle.Render(line + strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
	}
	return statusStyle.Render(left+strings.Repeat(" ", gap)) + hintStyle.Render(hints)
}
