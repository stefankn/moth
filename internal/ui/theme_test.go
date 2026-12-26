package ui

import (
	"strings"
	"testing"

	"github.com/stefankn/moth/internal/config"
)

// Escape-code fragments Lip Gloss writes for the colours used below.
const (
	defaultBarBG    = "100"              // ANSI 8, bright black background
	defaultCursorBG = "48;5;237"         // the default cursor line
	barBG           = "48;2;17;34;51"    // #112233
	cursorBG        = "48;2;68;85;102"   // #445566
	accentFG        = "38;2;255;0;0"     // #ff0000
	mutedFG         = "38;2;136;136;136" // #888888
)

func TestDefaultTheme(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "# Title\ntext")
	if bar := m.statusLine(); !strings.Contains(bar, defaultBarBG) {
		t.Errorf("status line %q, want the bright black background", bar)
	}
	if row := m.render(); !strings.Contains(row, defaultCursorBG) {
		t.Errorf("render %q, want the default cursor line background", row)
	}
}

func TestThemeColours(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "text\n# Title")
	m = m.WithTheme(config.Theme{BarBG: "#112233", CursorBG: "#445566", Accent: "#ff0000"})
	out := m.render()
	for _, want := range []string{barBG, cursorBG, accentFG} {
		if !strings.Contains(out, want) {
			t.Errorf("render doesn't contain %q:\n%q", want, out)
		}
	}
	if strings.Contains(out, defaultCursorBG) || strings.Contains(m.statusLine(), defaultBarBG+"m") {
		t.Error("default colours still used for themed slots")
	}
}

func TestThemeKeepsDefaultsForEmptySlots(t *testing.T) {
	m, _, _ := newModel(t, 60, 5, "text")
	m = m.WithTheme(config.Theme{BarBG: "#112233"})
	if out := m.render(); !strings.Contains(out, defaultCursorBG) || !strings.Contains(out, barBG) {
		t.Errorf("render %q, want the themed bar and the default cursor line", out)
	}
}

func TestThemeMuted(t *testing.T) {
	m := previewModel(t, 80, 10, 2, "A\nsome preview")
	if out := m.render(); strings.Contains(out, mutedFG) {
		t.Fatal("muted colour used without a theme")
	}
	m = m.WithTheme(config.Theme{Muted: "#888888"})
	side := strings.Join(m.renderSidebar(4), "\n")
	if !strings.Contains(side, mutedFG) {
		t.Errorf("sidebar %q, want previews, ages and separators in the muted colour", side)
	}
}
