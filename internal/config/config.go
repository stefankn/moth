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
	Rex      Rex
	File     string // the config file that was read, "" if none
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
	Rex      struct {
		Split *string    `toml:"split"`
		Ratio *int       `toml:"ratio"`
		Float *[]float64 `toml:"float"`
	} `toml:"rex"`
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
	if p := f.Preview; p != nil {
		if *p < 0 || *p > 5 {
			return fmt.Errorf("sidebar_preview: %d is not between 0 and 5", *p)
		}
		cfg.Preview = *p
	}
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
