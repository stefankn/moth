package opener

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEditorLookupOrder(t *testing.T) {
	tests := []struct {
		moth, visual, editor, want string
	}{
		{"", "", "", "vi"},
		{"", "", "nano", "nano"},
		{"", "nvim", "nano", "nvim"},
		{"hx", "nvim", "nano", "hx"},
		{"  ", "", "nano", "nano"}, // blank counts as unset
	}
	for _, tt := range tests {
		t.Setenv("MOTH_EDITOR", tt.moth)
		t.Setenv("VISUAL", tt.visual)
		t.Setenv("EDITOR", tt.editor)
		if got := Editor(); got != tt.want {
			t.Errorf("Editor() with %q/%q/%q = %q, want %q", tt.moth, tt.visual, tt.editor, got, tt.want)
		}
	}
}

func TestArgs(t *testing.T) {
	tests := []struct {
		editor string
		line   int
		want   []string
	}{
		{"vim", 1, []string{"n.md"}},
		{"vim", 0, []string{"n.md"}},
		{"vim", 12, []string{"+12", "n.md"}},
		{"nvim -u min.vim", 3, []string{"+3", "n.md"}},
		{"hx", 7, []string{"n.md:7"}},
		{"/opt/homebrew/bin/hx", 7, []string{"n.md:7"}},
		{"helix --config x.toml", 2, []string{"n.md:2"}},
		{"hx", 1, []string{"n.md"}},
	}
	for _, tt := range tests {
		if got := Args(tt.editor, "n.md", tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("Args(%q, %d) = %q, want %q", tt.editor, tt.line, got, tt.want)
		}
	}
}

// TestCommandQuoting runs a fake editor that records its arguments, to check
// that editor flags are passed through and a path with spaces stays one argument.
func TestCommandQuoting(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "args.txt")
	fake := filepath.Join(dir, "fake editor.sh")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > \"$OUT\"\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OUT", out)

	path := filepath.Join(dir, "my note.md")
	editor := `"` + fake + `" --flag`
	if err := Command(editor, path, 5).Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"--flag", "+5", path}
	if !slices.Equal(got, want) {
		t.Errorf("editor got args %q, want %q", got, want)
	}
}
