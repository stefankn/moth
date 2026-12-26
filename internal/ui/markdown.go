package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stefankn/moth/internal/markdown"
)

const bulletGlyph = "•"

var plainStyle = lipgloss.NewStyle()

// styledLines turns source line i, parsed as ln, into styled screen lines.
// Todo items are handled by the caller.
func (m *Model) styledLines(i int, ln markdown.Line) []screenLine {
	indent := expandTabs(ln.Indent)
	st := m.st
	switch ln.Kind {
	case markdown.Blank:
		return []screenLine{{src: i}}
	case markdown.Heading:
		style := st.head
		if ln.Level == 1 {
			style = st.h1
		}
		return m.wrapStyled(i, st.mark.Render(ln.Marker+" "), st.renderSpans(ln.Text, style), false)
	case markdown.Bullet:
		return m.wrapStyled(i, indent+st.mark.Render(bulletGlyph)+" ", st.renderSpans(ln.Text, plainStyle), false)
	case markdown.Numbered:
		return m.wrapStyled(i, indent+st.mark.Render(ln.Marker)+" ", st.renderSpans(ln.Text, plainStyle), false)
	case markdown.Quote:
		return m.wrapStyled(i, indent+st.mark.Render("│")+" ", st.renderSpans(ln.Text, st.quote), false)
	case markdown.Rule:
		return []screenLine{{src: i, text: st.mark.Render(strings.Repeat("─", m.noteWidth()))}}
	case markdown.Fence:
		return m.wrapPlain(i, expandTabs(ln.Text), st.mark)
	case markdown.CodeBlock:
		return m.wrapPlain(i, expandTabs(ln.Text), st.code)
	default:
		return m.wrapStyled(i, "", st.renderSpans(ln.Text, plainStyle), false)
	}
}

// todoLines draws a todo item with inline styling; finished items are dimmed
// and crossed out.
func (m *Model) todoLines(i int, ln markdown.Line, prefix string) []screenLine {
	base := plainStyle
	if ln.Item.Done() {
		base = m.st.done
		prefix = m.st.mark.Render(prefix)
	}
	lines := m.wrapStyled(i, prefix, m.st.renderSpans(ln.Item.Text, base), true)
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
func (st styles) renderSpans(text string, base lipgloss.Style) string {
	var b strings.Builder
	for _, sp := range markdown.Spans(text) {
		if sp.Marker {
			continue
		}
		s := base
		if sp.Style&markdown.Bold != 0 {
			s = s.Bold(true)
		}
		if sp.Style&markdown.Italic != 0 {
			s = s.Italic(true)
		}
		if sp.Style&markdown.Strike != 0 {
			s = s.Strikethrough(true)
		}
		if sp.Style&markdown.Code != 0 {
			s = s.Background(st.codeBg)
		}
		if sp.Style&markdown.Link != 0 {
			s = s.Inherit(st.link).Hyperlink(sp.URL)
		}
		b.WriteString(s.Render(sp.Text))
	}
	return b.String()
}
