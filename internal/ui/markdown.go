package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stefankn/moth/internal/markdown"
)

var (
	codeBg      = lipgloss.Color("236")
	h1Style     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightBlue)
	headStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Blue)
	markStyle   = lipgloss.NewStyle().Faint(true) // "#" marks, bullets, quote bars, rules, fences
	quoteStyle  = lipgloss.NewStyle().Faint(true).Italic(true)
	codeStyle   = lipgloss.NewStyle().Background(codeBg)
	linkStyle   = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Cyan)
	doneStyle   = lipgloss.NewStyle().Faint(true).Strikethrough(true)
	plainStyle  = lipgloss.NewStyle()
	bulletGlyph = "•"
)

// styledLines turns source line i, parsed as ln, into styled screen lines.
// Todo items are handled by the caller.
func (m *Model) styledLines(i int, ln markdown.Line) []screenLine {
	indent := expandTabs(ln.Indent)
	switch ln.Kind {
	case markdown.Blank:
		return []screenLine{{src: i}}
	case markdown.Heading:
		style := headStyle
		if ln.Level == 1 {
			style = h1Style
		}
		return m.wrapStyled(i, markStyle.Render(ln.Marker+" "), renderSpans(ln.Text, style), false)
	case markdown.Bullet:
		return m.wrapStyled(i, indent+markStyle.Render(bulletGlyph)+" ", renderSpans(ln.Text, plainStyle), false)
	case markdown.Numbered:
		return m.wrapStyled(i, indent+markStyle.Render(ln.Marker)+" ", renderSpans(ln.Text, plainStyle), false)
	case markdown.Quote:
		return m.wrapStyled(i, indent+markStyle.Render("│")+" ", renderSpans(ln.Text, quoteStyle), false)
	case markdown.Rule:
		return []screenLine{{src: i, text: markStyle.Render(strings.Repeat("─", m.noteWidth()))}}
	case markdown.Fence:
		return m.wrapPlain(i, expandTabs(ln.Text), markStyle)
	case markdown.CodeBlock:
		return m.wrapPlain(i, expandTabs(ln.Text), codeStyle)
	default:
		return m.wrapStyled(i, "", renderSpans(ln.Text, plainStyle), false)
	}
}

// todoLines draws a todo item with inline styling; finished items are dimmed
// and crossed out.
func (m *Model) todoLines(i int, ln markdown.Line, prefix string) []screenLine {
	base := plainStyle
	if ln.Item.Done() {
		base = doneStyle
		prefix = markStyle.Render(prefix)
	}
	lines := m.wrapStyled(i, prefix, renderSpans(ln.Item.Text, base), true)
	for k := range lines {
		lines[k].done = ln.Item.Done()
	}
	return lines
}

// wrapStyled wraps styled text to fit after prefix; continuation lines are
// indented to line up with the text.
func (m *Model) wrapStyled(i int, prefix, text string, item bool) []screenLine {
	pw := lipgloss.Width(prefix)
	pad := strings.Repeat(" ", pw)
	var out []screenLine
	for k, part := range strings.Split(lipgloss.Wrap(text, max(1, m.noteWidth()-pw), ""), "\n") {
		p := prefix
		if k > 0 {
			p = pad
		}
		out = append(out, screenLine{src: i, prefix: p, text: part, item: item})
	}
	return out
}

// wrapPlain wraps text as it is (no inline markup) and styles each part.
func (m *Model) wrapPlain(i int, text string, style lipgloss.Style) []screenLine {
	var out []screenLine
	for part := range strings.SplitSeq(lipgloss.Wrap(text, m.noteWidth(), ""), "\n") {
		out = append(out, screenLine{src: i, text: style.Render(part)})
	}
	return out
}

// renderSpans styles text's inline markup on top of base, hiding the markers.
func renderSpans(text string, base lipgloss.Style) string {
	var b strings.Builder
	for _, sp := range markdown.Spans(text) {
		if sp.Marker {
			continue
		}
		st := base
		if sp.Style&markdown.Bold != 0 {
			st = st.Bold(true)
		}
		if sp.Style&markdown.Italic != 0 {
			st = st.Italic(true)
		}
		if sp.Style&markdown.Strike != 0 {
			st = st.Strikethrough(true)
		}
		if sp.Style&markdown.Code != 0 {
			st = st.Background(codeBg)
		}
		if sp.Style&markdown.Link != 0 {
			st = st.Inherit(linkStyle).Hyperlink(sp.URL)
		}
		b.WriteString(st.Render(sp.Text))
	}
	return b.String()
}
