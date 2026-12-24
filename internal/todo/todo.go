// Package todo reads and changes GitHub-style task list items ("- [ ] text")
// in a markdown body. Every operation changes only the lines it is about:
// all other lines, line endings and the presence of a final newline are kept
// exactly as they were.
//
// Lines are addressed by 0-based index into Lines(body).
package todo

import (
	"regexp"
	"strings"
)

// tabWidth is used when comparing indentation that mixes tabs and spaces.
const tabWidth = 4

var (
	itemRe = regexp.MustCompile(`^([ \t]*)([-*+]|\d{1,9}[.)])([ \t]+)\[([ xX])\]([ \t]*)(.*)$`)
	listRe = regexp.MustCompile(`^([ \t]*)([-*+]|\d{1,9}[.)])([ \t]+)(.*)$`)
)

// Item is one parsed task line. String rebuilds the original line exactly
// when nothing has been changed.
type Item struct {
	Indent string // leading whitespace
	Marker string // "-", "*", "+", "1." or "1)"
	Gap    string // whitespace between marker and "["
	Box    byte   // ' ', 'x' or 'X'
	Sep    string // whitespace between "]" and the text
	Text   string
}

// Done reports whether the item is checked.
func (it Item) Done() bool { return it.Box != ' ' }

func (it Item) String() string {
	return it.Indent + it.Marker + it.Gap + "[" + string(it.Box) + "]" + it.Sep + it.Text
}

// Parse reports whether line is a task item and returns its parts.
func Parse(line string) (Item, bool) {
	m := itemRe.FindStringSubmatch(line)
	if m == nil {
		return Item{}, false
	}
	return Item{Indent: m[1], Marker: m[2], Gap: m[3], Box: m[4][0], Sep: m[5], Text: m[6]}, true
}

// Lines splits body into lines without their line endings. A final line
// ending does not produce an extra empty line.
func Lines(body string) []string { return split(body).lines }

// Toggle checks or unchecks the item on line i.
func Toggle(body string, i int) (string, bool) {
	d := split(body)
	it, ok := d.item(i)
	if !ok {
		return body, false
	}
	if it.Done() {
		it.Box = ' '
	} else {
		it.Box = 'x'
	}
	d.lines[i] = it.String()
	return d.join(), true
}

// Rename replaces the text of the item on line i.
func Rename(body string, i int, text string) (string, bool) {
	d := split(body)
	it, ok := d.item(i)
	if !ok {
		return body, false
	}
	it.Text = text
	if it.Sep == "" && text != "" {
		it.Sep = " "
	}
	d.lines[i] = it.String()
	return d.join(), true
}

// Delete removes the item on line i together with its nested lines.
// It returns the line the cursor should move to.
func Delete(body string, i int) (string, int, bool) {
	d := split(body)
	if _, ok := d.item(i); !ok {
		return body, i, false
	}
	d.remove(i, d.blockEnd(i))
	return d.join(), max(0, min(i, len(d.lines)-1)), true
}

// BelowIndex is the line a new item added below line i is inserted at:
// after the item's nested lines, or right after a non-item line.
func BelowIndex(body string, i int) int {
	d := split(body)
	if len(d.lines) == 0 {
		return 0
	}
	i = clamp(i, len(d.lines))
	if _, ok := d.item(i); ok {
		return d.blockEnd(i)
	}
	return i + 1
}

// NewItem returns the line for a new item with text, in the same style
// (indent and marker) as the item on line i, or "- [ ] " if line i is not
// an item.
func NewItem(body string, i int, text string) string {
	it, ok := split(body).item(i)
	if !ok {
		it = Item{Marker: "-", Gap: " "}
	}
	return Item{Indent: it.Indent, Marker: it.Marker, Gap: it.Gap, Box: ' ', Sep: " ", Text: text}.String()
}

// InsertBelow adds a new item with text below line i (see BelowIndex) and
// returns the new item's line.
func InsertBelow(body string, i int, text string) (string, int) {
	at := BelowIndex(body, i)
	return insert(body, at, NewItem(body, i, text))
}

// InsertAbove adds a new item with text directly above line i and returns
// the new item's line.
func InsertAbove(body string, i int, text string) (string, int) {
	d := split(body)
	at := 0
	if len(d.lines) > 0 {
		at = clamp(i, len(d.lines))
	}
	return insert(body, at, NewItem(body, i, text))
}

func insert(body string, at int, line string) (string, int) {
	d := split(body)
	d.insert(at, line)
	return d.join(), at
}

// Move swaps the item on line i (with its nested lines) with the next
// (delta > 0) or previous (delta < 0) item at the same indentation.
// It returns the item's new line.
func Move(body string, i, delta int) (string, int, bool) {
	d := split(body)
	if _, ok := d.item(i); !ok || delta == 0 {
		return body, i, false
	}
	end := d.blockEnd(i)
	if delta > 0 {
		if !d.isSibling(end, i) {
			return body, i, false
		}
		next := d.blockEnd(end)
		d.swap(i, end, next)
		return d.join(), i + (next - end), true
	}

	prev := i - 1
	for prev >= 0 && strings.TrimSpace(d.lines[prev]) != "" && d.indent(prev) > d.indent(i) {
		prev--
	}
	if prev < 0 || !d.isSibling(prev, i) || d.blockEnd(prev) != i {
		return body, i, false
	}
	d.swap(prev, i, end)
	return d.join(), prev, true
}

// Convert turns line i into a task item: "text" becomes "- [ ] text" and a
// list item "- text" becomes "- [ ] text", keeping the indentation.
// A line that already is an item is left unchanged.
func Convert(body string, i int) (string, bool) {
	d := split(body)
	if len(d.lines) == 0 {
		d.insert(0, "- [ ] ")
		return d.join(), true
	}
	if i < 0 || i >= len(d.lines) {
		return body, false
	}
	line := d.lines[i]
	if _, ok := Parse(line); ok {
		return body, false
	}
	if m := listRe.FindStringSubmatch(line); m != nil {
		d.lines[i] = m[1] + m[2] + m[3] + "[ ] " + m[4]
	} else {
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		d.lines[i] = indent + "- [ ] " + strings.TrimSpace(line)
	}
	return d.join(), true
}

// --- document helpers -------------------------------------------------------

// doc is a body split into lines, with each line's own ending ("\n",
// "\r\n", or "" for a last line without one).
type doc struct {
	lines []string
	ends  []string
}

func split(body string) doc {
	var d doc
	for body != "" {
		i := strings.IndexByte(body, '\n')
		if i < 0 {
			d.lines = append(d.lines, body)
			d.ends = append(d.ends, "")
			break
		}
		line, end := body[:i], "\n"
		if strings.HasSuffix(line, "\r") {
			line, end = line[:len(line)-1], "\r\n"
		}
		d.lines = append(d.lines, line)
		d.ends = append(d.ends, end)
		body = body[i+1:]
	}
	return d
}

func (d doc) join() string {
	var b strings.Builder
	for i, l := range d.lines {
		b.WriteString(l)
		b.WriteString(d.ends[i])
	}
	return b.String()
}

// eol is the line ending used for new lines: the body's first one, or "\n".
func (d doc) eol() string {
	for _, e := range d.ends {
		if e != "" {
			return e
		}
	}
	return "\n"
}

func (d *doc) insert(at int, line string) {
	end := d.eol()
	if at > 0 && d.ends[at-1] != "" {
		end = d.ends[at-1] // match the line above
	}
	if at == len(d.lines) && at > 0 && d.ends[at-1] == "" {
		// Appending after a last line without a final newline: keep it that way.
		d.ends[at-1], end = end, ""
	}
	d.lines = append(d.lines[:at], append([]string{line}, d.lines[at:]...)...)
	d.ends = append(d.ends[:at], append([]string{end}, d.ends[at:]...)...)
}

// remove deletes lines [from, to).
func (d *doc) remove(from, to int) {
	if to == len(d.lines) && from > 0 && d.ends[to-1] == "" {
		d.ends[from-1] = ""
	}
	d.lines = append(d.lines[:from], d.lines[to:]...)
	d.ends = append(d.ends[:from], d.ends[to:]...)
}

// swap exchanges the blocks [a, b) and [b, c). Line endings stay in place.
func (d *doc) swap(a, b, c int) {
	moved := append(append([]string{}, d.lines[b:c]...), d.lines[a:b]...)
	copy(d.lines[a:c], moved)
}

func (d doc) item(i int) (Item, bool) {
	if i < 0 || i >= len(d.lines) {
		return Item{}, false
	}
	return Parse(d.lines[i])
}

// blockEnd returns the index after the item on line i and the lines nested
// under it (non-blank lines indented deeper than the item).
func (d doc) blockEnd(i int) int {
	j := i + 1
	for j < len(d.lines) && strings.TrimSpace(d.lines[j]) != "" && d.indent(j) > d.indent(i) {
		j++
	}
	return j
}

// isSibling reports whether line j is an item at the same indent as line i.
func (d doc) isSibling(j, i int) bool {
	_, ok := d.item(j)
	return ok && d.indent(j) == d.indent(i)
}

func (d doc) indent(i int) int {
	w := 0
	for _, r := range d.lines[i] {
		switch r {
		case ' ':
			w++
		case '\t':
			w += tabWidth
		default:
			return w
		}
	}
	return w
}

func clamp(i, n int) int { return max(0, min(i, n-1)) }
