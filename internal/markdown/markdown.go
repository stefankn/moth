// Package markdown classifies the lines of a note and splits text into
// inline spans. It does no styling: the UI decides how each part looks.
//
// Parsing works line by line (only fenced code blocks span lines), so every
// source line maps to exactly one Line. That keeps the UI's line cursor and
// the todo package's line indexes valid.
package markdown

import (
	"regexp"
	"strings"

	"github.com/stefankn/moth/internal/todo"
)

// Kind is what a line is.
type Kind int

const (
	Text      Kind = iota
	Blank          // empty or whitespace only
	Heading        // "# title" … "###### title"
	Bullet         // "- item", "* item", "+ item"
	Numbered       // "1. item", "1) item"
	Todo           // "- [ ] item" (see the todo package)
	Quote          // "> text"
	Rule           // "---", "***", "___"
	Fence          // the ``` or ~~~ line that opens or closes a code block
	CodeBlock      // a line inside a code block
)

// Line is one parsed source line.
type Line struct {
	Kind   Kind
	Level  int       // heading level (1–6)
	Indent string    // leading whitespace of list items and quotes
	Marker string    // "##", "-", "1.", ">" …
	Text   string    // the content after the marker; the whole line for Text and CodeBlock
	Item   todo.Item // for Todo lines
}

var (
	headingRe  = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	ruleRe     = regexp.MustCompile(`^ {0,3}(?:-(?:[ \t]*-){2,}|\*(?:[ \t]*\*){2,}|_(?:[ \t]*_){2,})[ \t]*$`)
	bulletRe   = regexp.MustCompile(`^([ \t]*)([-*+])[ \t]+(.*)$`)
	numberedRe = regexp.MustCompile(`^([ \t]*)(\d{1,9}[.)])[ \t]+(.*)$`)
	quoteRe    = regexp.MustCompile(`^([ \t]*)>[ \t]?(.*)$`)
	fenceRe    = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
)

// Parse classifies each line. lines usually come from todo.Lines.
func Parse(lines []string) []Line {
	out := make([]Line, len(lines))
	fence := "" // the open fence's marker, e.g. "```"
	for i, l := range lines {
		if fence != "" {
			if closesFence(l, fence) {
				out[i] = Line{Kind: Fence, Text: l}
				fence = ""
			} else {
				out[i] = Line{Kind: CodeBlock, Text: l}
			}
			continue
		}
		if m := fenceRe.FindStringSubmatch(l); m != nil {
			out[i] = Line{Kind: Fence, Text: l}
			fence = m[1]
			continue
		}
		out[i] = parseLine(l)
	}
	return out
}

func parseLine(l string) Line {
	if strings.TrimSpace(l) == "" {
		return Line{Kind: Blank}
	}
	if m := headingRe.FindStringSubmatch(l); m != nil {
		return Line{Kind: Heading, Level: len(m[1]), Marker: m[1], Text: m[2]}
	}
	if ruleRe.MatchString(l) {
		return Line{Kind: Rule}
	}
	if it, ok := todo.Parse(l); ok {
		return Line{Kind: Todo, Indent: it.Indent, Marker: it.Marker, Text: it.Text, Item: it}
	}
	if m := bulletRe.FindStringSubmatch(l); m != nil {
		return Line{Kind: Bullet, Indent: m[1], Marker: m[2], Text: m[3]}
	}
	if m := numberedRe.FindStringSubmatch(l); m != nil {
		return Line{Kind: Numbered, Indent: m[1], Marker: m[2], Text: m[3]}
	}
	if m := quoteRe.FindStringSubmatch(l); m != nil {
		return Line{Kind: Quote, Indent: m[1], Marker: ">", Text: m[2]}
	}
	return Line{Kind: Text, Text: l}
}

// closesFence reports whether l closes a block opened with fence: the same
// character, at least as many times, and nothing else on the line.
func closesFence(l, fence string) bool {
	t := strings.TrimSpace(l)
	return len(t) >= len(fence) && strings.Trim(t, fence[:1]) == ""
}
