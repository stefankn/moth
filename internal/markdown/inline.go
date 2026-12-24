package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Style is a set of inline styles.
type Style uint8

const (
	Bold Style = 1 << iota
	Italic
	Strike
	Code
	Link
)

// Span is a piece of inline text with the styles that apply to it.
type Span struct {
	Text   string
	Style  Style
	URL    string // for Link spans
	Marker bool   // markup such as "**", "`" or "](url)"; the UI may hide it
}

// delimiters, longest first, so "**" is tried before "*".
var delimiters = []struct {
	d     string
	style Style
}{
	{"**", Bold}, {"__", Bold}, {"~~", Strike}, {"*", Italic}, {"_", Italic},
}

// Spans splits text into spans. Unmatched markup stays plain text, and
// nothing inside `code` is parsed further.
func Spans(text string) []Span {
	var out []Span
	parseInline(text, 0, "", &out)
	return out
}

func parseInline(s string, style Style, url string, out *[]Span) {
	plain := 0 // start of the pending plain text
	flush := func(end int) {
		if end > plain {
			addSpan(out, Span{Text: s[plain:end], Style: style, URL: url})
		}
	}

	for i := 0; i < len(s); {
		if end, ok := codeSpan(s, i); ok {
			flush(i)
			n := backticks(s, i)
			addSpan(out, Span{Text: s[i : i+n], Style: style, URL: url, Marker: true})
			addSpan(out, Span{Text: s[i+n : end-n], Style: style | Code, URL: url})
			addSpan(out, Span{Text: s[end-n : end], Style: style, URL: url, Marker: true})
			i, plain = end, end
			continue
		}
		if style&Link == 0 {
			if textEnd, urlStart, end, ok := link(s, i); ok {
				flush(i)
				addSpan(out, Span{Text: "[", Style: style, Marker: true})
				parseInline(s[i+1:textEnd], style|Link, s[urlStart:end-1], out)
				addSpan(out, Span{Text: s[textEnd:end], Style: style, Marker: true})
				i, plain = end, end
				continue
			}
		}
		if d, st, end, ok := emphasis(s, i); ok {
			flush(i)
			addSpan(out, Span{Text: d, Style: style, URL: url, Marker: true})
			parseInline(s[i+len(d):end], style|st, url, out)
			addSpan(out, Span{Text: d, Style: style, URL: url, Marker: true})
			i = end + len(d)
			plain = i
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	flush(len(s))
}

// addSpan appends sp, merging it into the previous span if they look the same.
func addSpan(out *[]Span, sp Span) {
	if sp.Text == "" {
		return
	}
	if n := len(*out); n > 0 {
		last := &(*out)[n-1]
		if !last.Marker && !sp.Marker && last.Style == sp.Style && last.URL == sp.URL {
			last.Text += sp.Text
			return
		}
	}
	*out = append(*out, sp)
}

func backticks(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

// codeSpan reports whether a code span starts at i and returns its end
// (after the closing backticks, which match the opening ones in number).
func codeSpan(s string, i int) (int, bool) {
	n := backticks(s, i)
	if n == 0 {
		return 0, false
	}
	for j := i + n; j < len(s); {
		k := strings.IndexByte(s[j:], '`')
		if k < 0 {
			return 0, false
		}
		j += k
		m := backticks(s, j)
		if m == n && j > i+n {
			return j + n, true
		}
		j += m
	}
	return 0, false
}

// link reports whether "[text](url)" starts at i. It returns the index of
// the "]", the start of the url and the end of the link.
func link(s string, i int) (textEnd, urlStart, end int, ok bool) {
	if s[i] != '[' {
		return 0, 0, 0, false
	}
	depth := 0
	for j := i; j < len(s); j++ {
		if e, isCode := codeSpan(s, j); isCode {
			j = e - 1
			continue
		}
		switch s[j] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if j == i+1 || j+1 >= len(s) || s[j+1] != '(' {
					return 0, 0, 0, false
				}
				close := strings.IndexByte(s[j+2:], ')')
				if close <= 0 {
					return 0, 0, 0, false
				}
				return j, j + 2, j + 2 + close + 1, true
			}
		}
	}
	return 0, 0, 0, false
}

// emphasis reports whether bold, italic or strikethrough starts at i. It
// returns the delimiter, its style and where the closing delimiter starts.
func emphasis(s string, i int) (string, Style, int, bool) {
	for _, dl := range delimiters {
		if !strings.HasPrefix(s[i:], dl.d) || !canOpen(s, i, dl.d) {
			continue
		}
		if end, ok := findClose(s, i+len(dl.d), dl.d); ok && end > i+len(dl.d) {
			return dl.d, dl.style, end, true
		}
	}
	return "", 0, 0, false
}

// findClose finds the closing delimiter d at or after from, skipping over
// code spans and nested emphasis with other delimiters.
func findClose(s string, from int, d string) (int, bool) {
	for k := from; k < len(s); {
		if end, ok := codeSpan(s, k); ok {
			k = end
			continue
		}
		if strings.HasPrefix(s[k:], d) && canClose(s, k, d) {
			// A single "*" or "_" at a doubled delimiter: if that opens a
			// nested bold that closes later ("*a **b** c*"), skip over it;
			// otherwise close here ("**bold *italic***").
			dd := d + d
			if len(d) == 1 && strings.HasPrefix(s[k:], dd) && canOpen(s, k, dd) {
				if end, ok := findClose(s, k+2, dd); ok && end > k+2 {
					k = end + 2
					continue
				}
			}
			return k, true
		}
		if nd, _, end, ok := emphasis(s, k); ok && nd != d {
			k = end + len(nd)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[k:])
		k += size
	}
	return 0, false
}

// canOpen: the delimiter at i is followed by a non-space character, and an
// "_" does not start inside a word (so snake_case stays plain).
func canOpen(s string, i int, d string) bool {
	next := i + len(d)
	if next >= len(s) || isSpace(s, next) {
		return false
	}
	if d[0] == '_' && i > 0 && isWordBefore(s, i) {
		return false
	}
	return true
}

// canClose: the delimiter at k follows a non-space character, and an "_" is
// not followed by a word character.
func canClose(s string, k int, d string) bool {
	if k == 0 || isSpaceBefore(s, k) {
		return false
	}
	if d[0] == '_' && k+len(d) < len(s) && isWord(s, k+len(d)) {
		return false
	}
	return true
}

func isSpace(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r)
}

func isSpaceBefore(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsSpace(r)
}

func isWord(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isWordBefore(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
