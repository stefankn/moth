package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/stefankn/moth/internal/config"
)

// styles are all the styles moth draws with, built from a theme. Keep them
// here, not in package variables, so a theme reaches every part of the UI.
type styles struct {
	bar, hints, errBar lipgloss.Style // bottom bar, its key hints, an error on it
	cursor             lipgloss.Style // cursor line, selected picker row, focused sidebar entry

	h1, head, mark, quote, code, link, done lipgloss.Style // markdown
	codeBg                                  color.Color

	match     lipgloss.Style // matched letters in the picker
	pickerBox lipgloss.Style
	current   lipgloss.Style // the current note's title in the sidebar
	separator lipgloss.Style // between sidebar entries
	border    string         // the sidebar's │, rendered

	muted color.Color // nil: muted text is drawn faint
}

// WithTheme draws moth with the colours from t; empty slots keep their
// defaults.
func (m Model) WithTheme(t config.Theme) Model {
	m.st = newStyles(t)
	m.rewrap()
	return m
}

// newStyles builds the styles for t. The defaults are ANSI colours, so they
// follow the terminal's own palette, except for the subtle greys (cursor
// line, code, separators), which ANSI doesn't have.
func newStyles(t config.Theme) styles {
	var st styles
	st.muted = colour(t.Muted, "")
	plain := lipgloss.NewStyle()

	st.bar = plain.Background(colour(t.BarBG, "8"))
	if fg := colour(t.BarFG, ""); fg != nil {
		st.bar = st.bar.Foreground(fg)
	}
	st.hints = st.bar.Foreground(colour(t.Hints, "7"))
	st.errBar = st.bar.Foreground(colour(t.Error, "1")).Bold(true)
	st.cursor = plain.Background(colour(t.CursorBG, "237"))

	if t.Accent == "" { // level 1 headings stand out a little more by default
		st.h1 = plain.Bold(true).Foreground(lipgloss.BrightBlue)
		st.head = plain.Bold(true).Foreground(lipgloss.Blue)
	} else {
		st.h1 = plain.Bold(true).Foreground(colour(t.Accent, ""))
		st.head = st.h1
	}
	st.mark = st.mute(plain) // "#" marks, bullets, quote bars, rules, fences
	st.quote = st.mute(plain.Italic(true))
	st.done = st.mute(plain.Strikethrough(true))
	st.codeBg = colour(t.CodeBG, "236")
	st.code = plain.Background(st.codeBg)
	st.link = plain.Underline(true).Foreground(colour(t.Link, "6"))

	st.match = plain.Bold(true).Foreground(colour(t.Match, "5"))
	st.pickerBox = plain.Border(lipgloss.RoundedBorder()).Padding(0, 1)
	st.current = plain.Bold(true).Foreground(colour(t.Accent, "4"))
	st.separator = plain.Foreground(colour(t.Muted, "238"))
	if st.muted != nil {
		st.pickerBox = st.pickerBox.BorderForeground(st.muted)
	}
	st.border = st.mark.Render("│")
	return st
}

// mute draws base in the muted colour, or faint if the theme has none.
func (st styles) mute(base lipgloss.Style) lipgloss.Style {
	if st.muted != nil {
		return base.Foreground(st.muted)
	}
	return base.Faint(true)
}

// colour turns a theme value ("#rrggbb" or an ANSI number, already checked
// by config) into a colour, using def when it is empty; nil if both are.
func colour(v, def string) color.Color {
	if v == "" {
		v = def
	}
	if v == "" {
		return nil
	}
	return lipgloss.Color(v)
}
