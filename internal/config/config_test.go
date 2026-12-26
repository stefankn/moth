package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setup gives each test a fresh home and clears every variable Load reads.
func setup(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, v := range []string{"MOTH_CONFIG", "XDG_CONFIG_HOME", "MOTH_DIR", "MOTH_EDITOR", "VISUAL", "EDITOR", "MOTH_OPENER"} {
		t.Setenv(v, "")
	}
	return home
}

func writeConfig(t *testing.T, home, body string) string {
	t.Helper()
	path := filepath.Join(home, ".config", "moth", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaults(t *testing.T) {
	home := setup(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		NotesDir: filepath.Join(home, ".local", "share", "moth"),
		Editor:   "vi",
		Opener:   "auto",
		Layout:   "sidebar",
		Preview:  2,
		Position: "left",
		Padding:  4,
		Rex:      Rex{Split: "right", Ratio: 50, Float: [4]float64{0.15, 0.1, 0.7, 0.8}},
	}
	if cfg != want {
		t.Errorf("Load() = %+v, want %+v", cfg, want)
	}
}

func TestNotesDirFromEnv(t *testing.T) {
	home := setup(t)
	tests := []struct{ env, want string }{
		{"/tmp/notes", "/tmp/notes"},
		{"~/notes", filepath.Join(home, "notes")},
		{"~", home},
	}
	for _, tt := range tests {
		t.Setenv("MOTH_DIR", tt.env)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.NotesDir != tt.want {
			t.Errorf("MOTH_DIR=%q: NotesDir = %q, want %q", tt.env, cfg.NotesDir, tt.want)
		}
	}
}

func TestConfigFile(t *testing.T) {
	home := setup(t)
	path := writeConfig(t, home, `
notes_dir = "~/notes"
editor = "hx"
opener = "rex-split"
layout = "full"
sidebar_preview = 0
sidebar_position = "right"
note_padding = 3

[rex]
split = "below"
ratio = 30
float = [0.2, 0.2, 0.6, 0.6]
`)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		NotesDir: filepath.Join(home, "notes"),
		Editor:   "hx",
		Opener:   "rex-split",
		Layout:   "full",
		Preview:  0,
		Position: "right",
		Padding:  3,
		Rex:      Rex{Split: "below", Ratio: 30, Float: [4]float64{0.2, 0.2, 0.6, 0.6}},
		File:     path,
	}
	if cfg != want {
		t.Errorf("Load() = %+v, want %+v", cfg, want)
	}
}

func TestEnvOverridesFile(t *testing.T) {
	home := setup(t)
	writeConfig(t, home, "notes_dir = \"/from/file\"\nopener = \"exec\"\n")
	t.Setenv("MOTH_DIR", "/from/env")
	t.Setenv("MOTH_OPENER", "rex-float")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NotesDir != "/from/env" || cfg.Opener != "rex-float" {
		t.Errorf("got NotesDir %q, Opener %q; want the env values", cfg.NotesDir, cfg.Opener)
	}
}

func TestEditorOrder(t *testing.T) {
	tests := []struct {
		moth, file, visual, editor, want string
	}{
		{"", "", "", "", "vi"},
		{"", "", "", "nano", "nano"},
		{"", "", "nvim", "nano", "nvim"},
		{"", "hx", "nvim", "nano", "hx"}, // the config file beats $VISUAL and $EDITOR
		{"vim", "hx", "nvim", "nano", "vim"},
		{"  ", "", "", "nano", "nano"}, // blank counts as unset
	}
	for _, tt := range tests {
		home := setup(t)
		if tt.file != "" {
			writeConfig(t, home, "editor = \""+tt.file+"\"\n")
		}
		t.Setenv("MOTH_EDITOR", tt.moth)
		t.Setenv("VISUAL", tt.visual)
		t.Setenv("EDITOR", tt.editor)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Editor != tt.want {
			t.Errorf("%+v: Editor = %q, want %q", tt, cfg.Editor, tt.want)
		}
	}
}

func TestConfigPath(t *testing.T) {
	home := setup(t)
	if p, explicit := Path(home); p != filepath.Join(home, ".config", "moth", "config.toml") || explicit {
		t.Errorf("default Path = %q, %v", p, explicit)
	}
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if p, _ := Path(home); p != "/xdg/moth/config.toml" {
		t.Errorf("XDG Path = %q", p)
	}
	t.Setenv("MOTH_CONFIG", "~/moth.toml")
	if p, explicit := Path(home); p != filepath.Join(home, "moth.toml") || !explicit {
		t.Errorf("MOTH_CONFIG Path = %q, %v", p, explicit)
	}
}

func TestMissingExplicitConfig(t *testing.T) {
	home := setup(t)
	t.Setenv("MOTH_CONFIG", filepath.Join(home, "nope.toml"))
	if _, err := Load(); err == nil {
		t.Error("Load() with a missing $MOTH_CONFIG: want an error")
	}
}

func TestBadConfig(t *testing.T) {
	tests := []struct{ body, want string }{
		{"notes_dir = ", "notes_dir"}, // TOML syntax error
		{"colour = \"red\"\n", "unknown setting colour"},
		{"[rex]\nsize = 3\n", "unknown setting rex.size"},
		{"opener = \"tmux\"\n", "opener"},
		{"layout = \"split\"\n", "layout"},
		{"sidebar_preview = -1\n", "sidebar_preview"},
		{"sidebar_preview = 6\n", "sidebar_preview"},
		{"sidebar_position = \"top\"\n", "sidebar_position"},
		{"note_padding = 9\n", "note_padding"},
		{"notes_dir = \"\"\n", "notes_dir"},
		{"[rex]\nsplit = \"up\"\n", "rex.split"},
		{"[rex]\nratio = 0\n", "rex.ratio"},
		{"[rex]\nratio = 100\n", "rex.ratio"},
		{"[rex]\nfloat = [0.1, 0.1, 0.5]\n", "rex.float"},
		{"[rex]\nfloat = [0.5, 0.1, 0.6, 0.5]\n", "rex.float"},
		{"[rex]\nfloat = [0.1, 0.1, 0, 0.5]\n", "rex.float"},
	}
	for _, tt := range tests {
		home := setup(t)
		writeConfig(t, home, tt.body)
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: error %v, want one mentioning %q", tt.body, err, tt.want)
		}
	}
}

func TestBadOpenerEnv(t *testing.T) {
	setup(t)
	t.Setenv("MOTH_OPENER", "tmux")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MOTH_OPENER") {
		t.Errorf("error %v, want one mentioning MOTH_OPENER", err)
	}
}

func TestTheme(t *testing.T) {
	home := setup(t)
	writeConfig(t, home, `
[theme]
bar_fg = "#E0DEF4"
bar_bg = "#123"
hints = "bright-black"
accent = "4"
muted = " 244 "
`)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Theme{BarFG: "#e0def4", BarBG: "#112233", Hints: "8", Accent: "4", Muted: "244"}
	if cfg.Theme != want {
		t.Errorf("Theme = %+v, want %+v", cfg.Theme, want)
	}
}

func TestThemeDefaultsEmpty(t *testing.T) {
	home := setup(t)
	writeConfig(t, home, "[theme]\n")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != (Theme{}) {
		t.Errorf("Theme = %+v, want all defaults", cfg.Theme)
	}
}

func TestBadTheme(t *testing.T) {
	tests := []struct{ body, want string }{
		{"[theme]\nbar_bg = \"#12345\"\n", "theme.bar_bg"},
		{"[theme]\naccent = \"#ggghhh\"\n", "theme.accent"},
		{"[theme]\nlink = \"256\"\n", "theme.link"},
		{"[theme]\nerror = \"orange\"\n", "theme.error"},
		{"[theme]\nbackground = \"#000000\"\n", "unknown setting theme.background"},
	}
	for _, tt := range tests {
		home := setup(t)
		writeConfig(t, home, tt.body)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: error %v, want one mentioning %q", tt.body, err, tt.want)
		}
	}
}
