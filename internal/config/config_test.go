package config

import (
	"path/filepath"
	"testing"
)

func TestNotesDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	tests := []struct{ env, want string }{
		{"", filepath.Join(home, ".local", "share", "moth")},
		{"/tmp/notes", "/tmp/notes"},
		{"~/notes", filepath.Join(home, "notes")},
		{"~", home},
	}
	for _, tt := range tests {
		t.Setenv("MOTH_DIR", tt.env)
		got, err := NotesDir()
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("MOTH_DIR=%q: NotesDir() = %q, want %q", tt.env, got, tt.want)
		}
	}
}
