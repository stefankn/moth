package todo

import (
	"slices"
	"testing"
)

func TestParseRoundTrip(t *testing.T) {
	items := []string{
		"- [ ] milk",
		"- [x] bread",
		"* [X] shouted",
		"+ [ ] plus",
		"1. [ ] numbered",
		"12) [x] paren",
		"  - [ ] nested",
		"\t- [ ] tab",
		"-   [ ]   wide gaps",
		"- [ ]",
		"- [ ] ",
		"- [ ] trailing space ",
	}
	for _, line := range items {
		it, ok := Parse(line)
		if !ok {
			t.Errorf("Parse(%q) failed", line)
			continue
		}
		if got := it.String(); got != line {
			t.Errorf("Parse(%q).String() = %q", line, got)
		}
	}

	notItems := []string{"", "milk", "- milk", "-[ ] no gap", "- [] empty box", "- [y] other", "[ ] no marker", "# - [ ] heading"}
	for _, line := range notItems {
		if _, ok := Parse(line); ok {
			t.Errorf("Parse(%q) succeeded", line)
		}
	}
}

func TestParseFields(t *testing.T) {
	it, _ := Parse("  1. [X] Buy milk")
	want := Item{Indent: "  ", Marker: "1.", Gap: " ", Box: 'X', Sep: " ", Text: "Buy milk"}
	if it != want {
		t.Errorf("got %+v, want %+v", it, want)
	}
	if !it.Done() {
		t.Error("[X] not done")
	}
}

func TestLines(t *testing.T) {
	tests := []struct {
		body string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},
		{"a\n\n", []string{"a", ""}},
		{"a\r\nb\r\n", []string{"a", "b"}},
		{"a\nb", []string{"a", "b"}},
	}
	for _, tt := range tests {
		if got := Lines(tt.body); !slices.Equal(got, tt.want) {
			t.Errorf("Lines(%q) = %q, want %q", tt.body, got, tt.want)
		}
	}
}

func TestToggle(t *testing.T) {
	tests := []struct {
		body string
		i    int
		want string
		ok   bool
	}{
		{"# T\n- [ ] a\n- [x] b\n", 1, "# T\n- [x] a\n- [x] b\n", true},
		{"# T\n- [ ] a\n- [x] b\n", 2, "# T\n- [ ] a\n- [ ] b\n", true},
		{"* [X] a", 0, "* [ ] a", true},
		{"- [ ] a\r\n- [ ] b\r\n", 1, "- [ ] a\r\n- [x] b\r\n", true},
		{"- [ ] a", 0, "- [x] a", true}, // no final newline stays that way
		{"# T\n- [ ] a\n", 0, "# T\n- [ ] a\n", false},
		{"- [ ] a\n", 5, "- [ ] a\n", false},
		{"- [ ] a\n", -1, "- [ ] a\n", false},
	}
	for _, tt := range tests {
		got, ok := Toggle(tt.body, tt.i)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Toggle(%q, %d) = %q, %v; want %q, %v", tt.body, tt.i, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRename(t *testing.T) {
	tests := []struct {
		body, text, want string
		ok               bool
	}{
		{"- [ ] old\nrest\n", "new", "- [ ] new\nrest\n", true},
		{"  1) [x]   old", "new", "  1) [x]   new", true},
		{"- [ ]", "new", "- [ ] new", true},
		{"text\n", "new", "text\n", false},
	}
	for _, tt := range tests {
		got, ok := Rename(tt.body, 0, tt.text)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Rename(%q, %q) = %q, %v; want %q, %v", tt.body, tt.text, got, ok, tt.want, tt.ok)
		}
	}
}

func TestDelete(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		i          int
		want       string
		wantCursor int
		ok         bool
	}{
		{"middle", "- [ ] a\n- [ ] b\n- [ ] c\n", 1, "- [ ] a\n- [ ] c\n", 1, true},
		{"last", "- [ ] a\n- [ ] b\n", 1, "- [ ] a\n", 0, true},
		{"with children", "- [ ] a\n  - [ ] a1\n  note\n- [ ] b\n", 0, "- [ ] b\n", 0, true},
		{"child only", "- [ ] a\n  - [ ] a1\n  - [ ] a2\n", 1, "- [ ] a\n  - [ ] a2\n", 1, true},
		{"blank ends block", "- [ ] a\n\n  indented\n", 0, "\n  indented\n", 0, true},
		{"last without newline", "- [ ] a\n- [ ] b", 1, "- [ ] a", 0, true},
		{"only item", "- [ ] a\n", 0, "", 0, true},
		{"crlf", "x\r\n- [ ] a\r\ny\r\n", 1, "x\r\ny\r\n", 1, true},
		{"not an item", "text\n", 0, "text\n", 0, false},
	}
	for _, tt := range tests {
		got, cur, ok := Delete(tt.body, tt.i)
		if got != tt.want || cur != tt.wantCursor || ok != tt.ok {
			t.Errorf("%s: Delete = %q, %d, %v; want %q, %d, %v", tt.name, got, cur, ok, tt.want, tt.wantCursor, tt.ok)
		}
	}
}

func TestInsertBelow(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		i       int
		want    string
		wantIdx int
	}{
		{"after item", "- [ ] a\n- [ ] b\n", 0, "- [ ] a\n- [ ] new\n- [ ] b\n", 1},
		{"copies style", "  * [x] a\n", 0, "  * [x] a\n  * [ ] new\n", 1},
		{"numbered", "1. [ ] a\n", 0, "1. [ ] a\n1. [ ] new\n", 1},
		{"after children", "- [ ] a\n  - [ ] a1\n- [ ] b\n", 0, "- [ ] a\n  - [ ] a1\n- [ ] new\n- [ ] b\n", 2},
		{"non-item line", "# Title\nbody\n", 0, "# Title\n- [ ] new\nbody\n", 1},
		{"empty body", "", 0, "- [ ] new\n", 0},
		{"end without newline", "- [ ] a", 0, "- [ ] a\n- [ ] new", 1},
		{"crlf", "- [ ] a\r\n", 0, "- [ ] a\r\n- [ ] new\r\n", 1},
	}
	for _, tt := range tests {
		got, idx := InsertBelow(tt.body, tt.i, "new")
		if got != tt.want || idx != tt.wantIdx {
			t.Errorf("%s: InsertBelow = %q, %d; want %q, %d", tt.name, got, idx, tt.want, tt.wantIdx)
		}
	}
}

func TestInsertAbove(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		i       int
		want    string
		wantIdx int
	}{
		{"above item", "- [ ] a\n- [ ] b\n", 1, "- [ ] a\n- [ ] new\n- [ ] b\n", 1},
		{"above first", "  - [ ] a\n", 0, "  - [ ] new\n  - [ ] a\n", 0},
		{"non-item line", "# Title\nbody", 1, "# Title\n- [ ] new\nbody", 1},
		{"empty body", "", 0, "- [ ] new\n", 0},
	}
	for _, tt := range tests {
		got, idx := InsertAbove(tt.body, tt.i, "new")
		if got != tt.want || idx != tt.wantIdx {
			t.Errorf("%s: InsertAbove = %q, %d; want %q, %d", tt.name, got, idx, tt.want, tt.wantIdx)
		}
	}
}

func TestMove(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		i       int
		delta   int
		want    string
		wantIdx int
		ok      bool
	}{
		{"down", "- [ ] a\n- [ ] b\n- [ ] c\n", 0, 1, "- [ ] b\n- [ ] a\n- [ ] c\n", 1, true},
		{"up", "- [ ] a\n- [ ] b\n- [ ] c\n", 2, -1, "- [ ] a\n- [ ] c\n- [ ] b\n", 1, true},
		{"down at end", "- [ ] a\n- [ ] b\n", 1, 1, "- [ ] a\n- [ ] b\n", 1, false},
		{"up at start", "# T\n- [ ] a\n", 1, -1, "# T\n- [ ] a\n", 1, false},
		{"down with children", "- [ ] a\n  - [ ] a1\n- [ ] b\n  - [ ] b1\n", 0, 1, "- [ ] b\n  - [ ] b1\n- [ ] a\n  - [ ] a1\n", 2, true},
		{"up over children", "- [ ] a\n  - [ ] a1\n  - [ ] a2\n- [ ] b\n", 3, -1, "- [ ] b\n- [ ] a\n  - [ ] a1\n  - [ ] a2\n", 0, true},
		{"child stays in parent", "- [ ] a\n  - [ ] a1\n- [ ] b\n", 1, 1, "- [ ] a\n  - [ ] a1\n- [ ] b\n", 1, false},
		{"children swap", "- [ ] a\n  - [ ] a1\n  - [ ] a2\n", 2, -1, "- [ ] a\n  - [ ] a2\n  - [ ] a1\n", 1, true},
		{"not across text", "- [ ] a\ntext\n- [ ] b\n", 0, 1, "- [ ] a\ntext\n- [ ] b\n", 0, false},
		{"not across blank", "- [ ] a\n\n- [ ] b\n", 2, -1, "- [ ] a\n\n- [ ] b\n", 2, false},
		{"last without newline", "- [ ] a\n- [ ] b", 1, -1, "- [ ] b\n- [ ] a", 0, true},
		{"crlf", "- [ ] a\r\n- [ ] b\r\n", 0, 1, "- [ ] b\r\n- [ ] a\r\n", 1, true},
		{"not an item", "text\n- [ ] a\n", 0, 1, "text\n- [ ] a\n", 0, false},
	}
	for _, tt := range tests {
		got, idx, ok := Move(tt.body, tt.i, tt.delta)
		if got != tt.want || idx != tt.wantIdx || ok != tt.ok {
			t.Errorf("%s: Move = %q, %d, %v; want %q, %d, %v", tt.name, got, idx, ok, tt.want, tt.wantIdx, tt.ok)
		}
	}
}

func TestConvert(t *testing.T) {
	tests := []struct {
		body string
		i    int
		want string
		ok   bool
	}{
		{"milk\n", 0, "- [ ] milk\n", true},
		{"  milk  \n", 0, "  - [ ] milk\n", true},
		{"- milk\n", 0, "- [ ] milk\n", true},
		{"  2) milk", 0, "  2) [ ] milk", true},
		{"# T\n\n", 1, "# T\n- [ ] \n", true},
		{"", 0, "- [ ] \n", true},
		{"- [ ] milk\n", 0, "- [ ] milk\n", false},
		{"a\n", 3, "a\n", false},
	}
	for _, tt := range tests {
		got, ok := Convert(tt.body, tt.i)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Convert(%q, %d) = %q, %v; want %q, %v", tt.body, tt.i, got, ok, tt.want, tt.ok)
		}
	}
}

func TestOtherLinesUntouched(t *testing.T) {
	// Odd but valid content around the item must survive every operation.
	body := "# Title  \r\n\tcode\twith tabs\n\n- [ ] a\n- [ ] b\nno final newline"
	check := func(name, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	got, _ := Toggle(body, 3)
	check("toggle", got, "# Title  \r\n\tcode\twith tabs\n\n- [x] a\n- [ ] b\nno final newline")
	got, _, _ = Move(body, 3, 1)
	check("move", got, "# Title  \r\n\tcode\twith tabs\n\n- [ ] b\n- [ ] a\nno final newline")
	got, _ = InsertBelow(body, 4, "c")
	check("insert", got, "# Title  \r\n\tcode\twith tabs\n\n- [ ] a\n- [ ] b\n- [ ] c\nno final newline")
}
