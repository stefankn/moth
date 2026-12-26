// Package config resolves moth's settings from the environment, an optional
// config file and built-in defaults, in that order of precedence.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Openers are the values the opener setting accepts.
var Openers = []string{"auto", "exec", "rex-split", "rex-float"}

// Config is moth's resolved configuration.
type Config struct {
	NotesDir string
	Editor   string
	Opener   string // one of Openers
	Layout   string // "sidebar" (notes list beside the note) or "full"
	Preview  int    // lines of each note shown under its title in the sidebar, 0–5
	Position string // where the sidebar goes: "left" or "right"
	Padding  int    // blank columns on each side of the note, 0–8
	Rex      Rex
	Theme    Theme
	File     string // the config file that was read, "" if none
}

// Theme holds the UI's colour slots. Each is "" (use the default), a hex
// colour "#rrggbb" or an ANSI colour number "0"–"255"; colour names and
// "#rgb" in the config file are turned into one of those.
type Theme struct {
	BarFG    string `toml:"bar_fg"`    // bottom bar text
	BarBG    string `toml:"bar_bg"`    // bottom bar background
	Hints    string `toml:"hints"`     // key hints on the bar
	Accent   string `toml:"accent"`    // headings, the current note in the sidebar
	Link     string `toml:"link"`      // links
	Match    string `toml:"match"`     // matched letters in the picker
	Error    string `toml:"error"`     // errors on the bar
	CursorBG string `toml:"cursor_bg"` // cursor line, selected picker row, focused sidebar entry
	CodeBG   string `toml:"code_bg"`   // inline code and code blocks
	Muted    string `toml:"muted"`     // previews, ages, separators, borders, markers, finished todos
}

// Rex holds the settings for editing in Rex panes.
type Rex struct {
	Split string     // where a split pane goes: right, left, above or below
	Ratio int        // the split pane's share of the space, in percent
	Float [4]float64 // a floating pane's x, y, width and height, as fractions of the window
}

// file mirrors config.toml; nil means the key was not set.
type file struct {
	NotesDir *string `toml:"notes_dir"`
	Editor   *string `toml:"editor"`
	Opener   *string `toml:"opener"`
	Layout   *string `toml:"layout"`
	Preview  *int    `toml:"sidebar_preview"`
	Position *string `toml:"sidebar_position"`
	Padding  *int    `toml:"note_padding"`
	Rex      struct {
		Split *string    `toml:"split"`
		Ratio *int       `toml:"ratio"`
		Float *[]float64 `toml:"float"`
	} `toml:"rex"`
	Theme Theme `toml:"theme"`
}

// Load reads the config file, if there is one, and applies the environment.
func Load() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("find home dir: %w", err)
	}
	cfg := Config{
		NotesDir: filepath.Join(home, ".local", "share", "moth"),
		Opener:   "auto",
		Layout:   "sidebar",
		Preview:  2,
		Position: "left",
		Padding:  4,
		Rex:      Rex{Split: "right", Ratio: 50, Float: [4]float64{0.15, 0.1, 0.7, 0.8}},
	}

	path, explicit := Path(home)
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := cfg.apply(data, home); err != nil {
			return Config{}, fmt.Errorf("%s: %w", path, err)
		}
		cfg.File = path
	case errors.Is(err, fs.ErrNotExist) && !explicit:
		// No config file: defaults and environment only.
	default:
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	if dir := env("MOTH_DIR"); dir != "" {
		cfg.NotesDir = expandHome(dir, home)
	}
	cfg.Editor = editor(cfg.Editor)
	if o := env("MOTH_OPENER"); o != "" {
		if err := checkOpener(o); err != nil {
			return Config{}, fmt.Errorf("MOTH_OPENER: %w", err)
		}
		cfg.Opener = o
	}
	return cfg, nil
}

// Path returns where the config file is looked for: $MOTH_CONFIG (explicit,
// so it must exist), else $XDG_CONFIG_HOME/moth/config.toml, else
// ~/.config/moth/config.toml.
func Path(home string) (path string, explicit bool) {
	if p := env("MOTH_CONFIG"); p != "" {
		return expandHome(p, home), true
	}
	if x := env("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "moth", "config.toml"), false
	}
	return filepath.Join(home, ".config", "moth", "config.toml"), false
}

func (cfg *Config) apply(data []byte, home string) error {
	var f file
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		return err
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		names := make([]string, len(keys))
		for i, k := range keys {
			names[i] = k.String()
		}
		return fmt.Errorf("unknown setting %s", strings.Join(names, ", "))
	}

	if f.NotesDir != nil {
		if strings.TrimSpace(*f.NotesDir) == "" {
			return errors.New("notes_dir: must not be empty")
		}
		cfg.NotesDir = expandHome(*f.NotesDir, home)
	}
	if f.Editor != nil {
		cfg.Editor = strings.TrimSpace(*f.Editor)
	}
	if f.Opener != nil {
		if err := checkOpener(*f.Opener); err != nil {
			return fmt.Errorf("opener: %w", err)
		}
		cfg.Opener = *f.Opener
	}
	if l := f.Layout; l != nil {
		if *l != "sidebar" && *l != "full" {
			return fmt.Errorf("layout: %q is not sidebar or full", *l)
		}
		cfg.Layout = *l
	}
	if p := f.Padding; p != nil {
		if *p < 0 || *p > 8 {
			return fmt.Errorf("note_padding: %d is not between 0 and 8", *p)
		}
		cfg.Padding = *p
	}
	if p := f.Position; p != nil {
		if *p != "left" && *p != "right" {
			return fmt.Errorf("sidebar_position: %q is not left or right", *p)
		}
		cfg.Position = *p
	}
	if p := f.Preview; p != nil {
		if *p < 0 || *p > 5 {
			return fmt.Errorf("sidebar_preview: %d is not between 0 and 5", *p)
		}
		cfg.Preview = *p
	}
	if err := f.Theme.normalize(); err != nil {
		return err
	}
	cfg.Theme = f.Theme
	if s := f.Rex.Split; s != nil {
		switch *s {
		case "right", "left", "above", "below":
			cfg.Rex.Split = *s
		default:
			return fmt.Errorf("rex.split: %q is not right, left, above or below", *s)
		}
	}
	if r := f.Rex.Ratio; r != nil {
		if *r < 1 || *r > 99 {
			return fmt.Errorf("rex.ratio: %d is not between 1 and 99", *r)
		}
		cfg.Rex.Ratio = *r
	}
	if fl := f.Rex.Float; fl != nil {
		b, err := checkBounds(*fl)
		if err != nil {
			return fmt.Errorf("rex.float: %w", err)
		}
		cfg.Rex.Float = b
	}
	return nil
}

func checkOpener(o string) error {
	if slices.Contains(Openers, o) {
		return nil
	}
	return fmt.Errorf("%q is not one of %s", o, strings.Join(Openers, ", "))
}

// checkBounds accepts [x, y, w, h] fractions that fit inside the window.
func checkBounds(v []float64) ([4]float64, error) {
	var b [4]float64
	if len(v) != 4 {
		return b, fmt.Errorf("want [x, y, width, height], got %d numbers", len(v))
	}
	copy(b[:], v)
	x, y, w, h := b[0], b[1], b[2], b[3]
	if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > 1 || y+h > 1 {
		return b, fmt.Errorf("%v does not fit in the window (fractions from 0 to 1)", v)
	}
	return b, nil
}

// editor picks the editor: $MOTH_EDITOR, then the config file's editor, then
// $VISUAL, $EDITOR and finally vi. Blank values count as unset.
func editor(fromFile string) string {
	for _, e := range []string{env("MOTH_EDITOR"), fromFile, env("VISUAL"), env("EDITOR")} {
		if e != "" {
			return e
		}
	}
	return "vi"
}

func env(name string) string { return strings.TrimSpace(os.Getenv(name)) }

func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}

// colourNames are the ANSI colour names a theme accepts, by number.
var colourNames = map[string]int{
	"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7,
	"bright-black": 8, "bright-red": 9, "bright-green": 10, "bright-yellow": 11,
	"bright-blue": 12, "bright-magenta": 13, "bright-cyan": 14, "bright-white": 15,
}

// normalize checks every slot and rewrites names and "#rgb" so the UI only
// sees "#rrggbb" or an ANSI number.
func (t *Theme) normalize() error {
	slots := []struct {
		key string
		val *string
	}{
		{"bar_fg", &t.BarFG}, {"bar_bg", &t.BarBG}, {"hints", &t.Hints}, {"accent", &t.Accent},
		{"link", &t.Link}, {"match", &t.Match}, {"error", &t.Error},
		{"cursor_bg", &t.CursorBG}, {"code_bg", &t.CodeBG}, {"muted", &t.Muted},
	}
	for _, s := range slots {
		c, err := parseColour(*s.val)
		if err != nil {
			return fmt.Errorf("theme.%s: %w", s.key, err)
		}
		*s.val = c
	}
	return nil
}

func parseColour(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "", nil
	}
	if n, ok := colourNames[v]; ok {
		return strconv.Itoa(n), nil
	}
	if hex, ok := strings.CutPrefix(v, "#"); ok {
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if _, err := strconv.ParseUint(hex, 16, 32); err == nil && len(hex) == 6 {
			return "#" + hex, nil
		}
		return "", fmt.Errorf("%q is not a hex colour like #1e1e2e", v)
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 255 {
		return strconv.Itoa(n), nil
	}
	return "", fmt.Errorf("%q is not a hex colour, an ANSI number (0–255) or a colour name like blue or bright-black", v)
}
