package markdown

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseKinds(t *testing.T) {
	tests := []struct {
		line   string
		kind   Kind
		marker string
		text   string
	}{
		{"", Blank, "", ""},
		{"   ", Blank, "", ""},
		{"plain text", Text, "", "plain text"},
		{"# Title", Heading, "#", "Title"},
		{"### Third level  ", Heading, "###", "Third level"},
		{"######", Heading, "######", ""},
		{"####### seven", Text, "", "####### seven"},
		{"#hashtag", Text, "", "#hashtag"},
		{"- item", Bullet, "-", "item"},
		{"  * nested", Bullet, "*", "nested"},
		{"+ plus", Bullet, "+", "plus"},
		{"1. first", Numbered, "1.", "first"},
		{"12) twelfth", Numbered, "12)", "twelfth"},
		{"- [ ] todo", Todo, "-", "todo"},
		{"- [x] done", Todo, "-", "done"},
		{"> quoted", Quote, ">", "quoted"},
		{">no space", Quote, ">", "no space"},
		{"---", Rule, "", ""},
		{"* * *", Rule, "", ""},
		{"___", Rule, "", ""},
		{"--", Text, "", "--"},
		{"-not a bullet", Text, "", "-not a bullet"},
	}
	for _, tt := range tests {
		got := Parse([]string{tt.line})[0]
		if got.Kind != tt.kind || got.Marker != tt.marker || got.Text != tt.text {
			t.Errorf("Parse(%q) = kind %d marker %q text %q; want %d %q %q", tt.line, got.Kind, got.Marker, got.Text, tt.kind, tt.marker, tt.text)
		}
	}
}

func TestParseLevelsAndIndent(t *testing.T) {
	got := Parse([]string{"## Two", "\t- tab", "  > quote", "    1. deep"})
	if got[0].Level != 2 {
		t.Errorf("level = %d", got[0].Level)
	}
	for i, want := range []string{"", "\t", "  ", "    "} {
		if got[i].Indent != want {
			t.Errorf("line %d indent = %q, want %q", i, got[i].Indent, want)
		}
	}
	if got[0].Kind != Heading || got[1].Kind != Bullet || got[2].Kind != Quote || got[3].Kind != Numbered {
		t.Errorf("kinds = %v", got)
	}
}

func kinds(lines []Line) string {
	names := map[Kind]string{Text: "text", Blank: "blank", Heading: "heading", Bullet: "bullet", Todo: "todo", Fence: "fence", CodeBlock: "code", Rule: "rule"}
	var out []string
	for _, l := range lines {
		out = append(out, names[l.Kind])
	}
	return strings.Join(out, " ")
}

func TestFences(t *testing.T) {
	tests := []struct {
		lines []string
		want  string
	}{
		{[]string{"```go", "# not a heading", "- not a bullet", "```", "# heading"}, "fence code code fence heading"},
		{[]string{"~~~", "code", "~~~"}, "fence code fence"},
		{[]string{"```", "code", "~~~", "still code", "```"}, "fence code code code fence"},
		{[]string{"````", "```", "````"}, "fence code fence"},
		{[]string{"```", "unclosed", "", "- still code"}, "fence code code code"},
		{[]string{"```", "```` not a close", "after"}, "fence code code"},
	}
	for _, tt := range tests {
		if got := kinds(Parse(tt.lines)); got != tt.want {
			t.Errorf("Parse(%q) = %s, want %s", tt.lines, got, tt.want)
		}
	}
}

// show writes spans compactly: markers in {}, styles as a suffix.
func show(spans []Span) string {
	var b strings.Builder
	for _, sp := range spans {
		if sp.Marker {
			fmt.Fprintf(&b, "{%s}", sp.Text)
			continue
		}
		b.WriteString(sp.Text)
		var flags string
		for _, f := range []struct {
			s Style
			c string
		}{{Bold, "B"}, {Italic, "I"}, {Strike, "S"}, {Code, "C"}, {Link, "L"}} {
			if sp.Style&f.s != 0 {
				flags += f.c
			}
		}
		if flags != "" {
			b.WriteString("/" + flags)
		}
		if sp.URL != "" {
			b.WriteString("@" + sp.URL)
		}
		b.WriteString("|")
	}
	return b.String()
}

func TestSpans(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain", "plain|"},
		{"a **bold** b", "a |{**}bold/B|{**} b|"},
		{"__bold__", "{__}bold/B|{__}"},
		{"an *italic* word", "an |{*}italic/I|{*} word|"},
		{"_italic_", "{_}italic/I|{_}"},
		{"~~gone~~", "{~~}gone/S|{~~}"},
		{"use `x*y*z` here", "use |{`}x*y*z/C|{`} here|"},
		{"``a ` b``", "{``}a ` b/C|{``}"},
		{"[moth](https://example.com)", "{[}moth/L@https://example.com|{](https://example.com)}"},
		{"[a [b] c](u)", "{[}a [b] c/L@u|{](u)}"},
		{"[**bold** link](u)", "{[}{**}bold/BL@u|{**} link/L@u|{](u)}"},
		{"**bold *italic***", "{**}bold /B|{*}italic/BI|{*}{**}"},
		{"*a **b** c*", "{*}a /I|{**}b/BI|{**} c/I|{*}"},
		{"***both***", "{**}{*}both/BI|{*}{**}"},
		// Unmatched or invalid markup stays plain.
		{"2 * 3 * 4", "2 * 3 * 4|"},
		{"snake_case_name", "snake_case_name|"},
		{"**", "**|"},
		{"****", "****|"},
		{"* not italic*", "* not italic*|"},
		{"`unclosed", "`unclosed|"},
		{"[no url]", "[no url]|"},
		{"[](empty)", "[](empty)|"},
		{"**unclosed bold", "**unclosed bold|"},
		{"café **été**", "café |{**}été/B|{**}"},
	}
	for _, tt := range tests {
		if got := show(Spans(tt.in)); got != tt.want {
			t.Errorf("Spans(%q)\n got %s\nwant %s", tt.in, got, tt.want)
		}
	}
}

func TestSpansKeepText(t *testing.T) {
	// Joining all spans, markers included, gives back the input.
	for _, in := range []string{"a **b** *c* `d` ~~e~~ [f](g) h_i_j", "**x *y***", "[[x]](y)", "* *"} {
		var b strings.Builder
		for _, sp := range Spans(in) {
			b.WriteString(sp.Text)
		}
		if b.String() != in {
			t.Errorf("spans of %q join to %q", in, b.String())
		}
	}
}
