// Package config resolves moth's settings.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NotesDir returns the directory notes are stored in: $MOTH_DIR if set,
// otherwise ~/.local/share/moth.
func NotesDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home dir: %w", err)
	}
	if dir := os.Getenv("MOTH_DIR"); dir != "" {
		return expandHome(dir, home), nil
	}
	return filepath.Join(home, ".local", "share", "moth"), nil
}

func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}
