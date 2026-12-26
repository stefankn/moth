package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/stefankn/moth/internal/config"
)

const sample = `# Title
Some **bold**, *italic* and ` + "`code`" + `.
## Section
- bullet with [a link](https://example.com)
  - nested
1. numbered
> quoted
---
` + "```" + `
**not bold** in code
` + "```" + `
- [ ] task with **bold**
- [x] finished
last`

// screenText returns the screen lines of m, ANSI stripped and trailing
// spaces removed.
func screenText(m Model) []string {
	var out []string
	for _, sl := range m.screen {
		out = append(out, strings.TrimRight(ansi.Strip(sl.prefix+sl.text), " "))
	}
	return out
}

func TestMarkdownRendering(t *testing.T) {
	m, _, _ := newModel(t, 40, 30, sample)
	m, _ = press(t, m, "G") // cursor on the last line, so everything else is styled

	want := []string{
		"# Title",
		"Some bold, italic and code.",
		"## Section",
		"• bullet with a link",
		"  • nested",
		"1. numbered",
		"│ quoted",
		strings.Repeat("─", 40),
		"```",
		"**not bold** in code",
		"```",
		"☐ task with bold",
		"☑ finished",
		"last",
	}
	got := screenText(m)
	if len(got) != len(want) {
		t.Fatalf("got %d lines:\n%s", len(got), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}

	out := m.render()
	if !strings.Contains(out, "\x1b]8;;https://example.com") {
		t.Error("link is not an OSC 8 hyperlink")
	}
}

func TestCursorLineIsRaw(t *testing.T) {
	m, _, _ := newModel(t, 60, 30, sample)
	m, _ = press(t, m, "j")
	if got := screenText(m)[1]; got != "Some **bold**, *italic* and `code`." {
		t.Errorf("cursor line = %q", got)
	}
	if got := screenText(m)[0]; got != "# Title" {
		t.Errorf("heading after the cursor moved = %q", got)
	}

	m, _ = press(t, m, "jj")
	if got := screenText(m)[3]; got != "- bullet with [a link](https://example.com)" {
		t.Errorf("bullet on the cursor = %q", got)
	}
	if got := screenText(m)[1]; got != "Some bold, italic and code." {
		t.Errorf("line left by the cursor not styled again: %q", got)
	}

	// Todo items keep the checkbox on the cursor line.
	m, _ = press(t, m, "jjjjjjjj")
	if got := screenText(m)[11]; got != "☐ task with **bold**" {
		t.Errorf("todo on the cursor = %q", got)
	}
}

func TestStyledWrapping(t *testing.T) {
	m, _, _ := newModel(t, 20, 10, "top\n- a bullet that wraps over lines\n> quote that wraps too")
	got := screenText(m)
	want := []string{"top", "• a bullet that", "  wraps over lines", "│ quote that wraps", "  too"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	var src []int
	for _, sl := range m.screen {
		src = append(src, sl.src)
	}
	if want := []int{0, 1, 1, 2, 2}; len(src) != len(want) || src[1] != 1 || src[2] != 1 || src[4] != 2 {
		t.Errorf("src = %v, want %v", src, want)
	}

	// On the cursor the raw line wraps differently; the cursor stays visible.
	m, _ = press(t, m, "j")
	if got := screenText(m); got[1] != "- a bullet that" || got[2] != "wraps over lines" {
		t.Errorf("raw wrap = %q", got)
	}
}

func TestTodoKeysOnStyledNote(t *testing.T) {
	m, _, _ := newModel(t, 60, 30, sample)
	for range 11 {
		m, _ = press(t, m, "j")
	}
	m, _ = press(t, m, "x")
	if got := bodyOnDisk(t, m); !strings.Contains(got, "- [x] task with **bold**\n") {
		t.Errorf("toggle on a styled note: %q", got)
	}
	m, _ = press(t, m, "j", "J") // "finished" can't move below "last" (not an item)
	m, _ = press(t, m, "K")
	if got := bodyOnDisk(t, m); !strings.Contains(got, "- [x] finished\n- [x] task with **bold**\n") {
		t.Errorf("move on a styled note: %q", got)
	}
}

func TestRenderSpansHidesMarkers(t *testing.T) {
	got := ansi.Strip(newStyles(config.Theme{}).renderSpans("a **b** `c` ~~d~~ [e](f) _g_", plainStyle))
	if got != "a b c d e g" {
		t.Errorf("got %q", got)
	}
}
