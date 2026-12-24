package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "notes"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func writeNote(t *testing.T, s *Store, id, body string, mod time.Time) {
	t.Helper()
	path := filepath.Join(s.Dir, id+".md")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCreatesDir(t *testing.T) {
	s := newStore(t)
	info, err := os.Stat(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatalf("%s is not a directory", s.Dir)
	}
}

func TestListSortsNewestFirst(t *testing.T) {
	s := newStore(t)
	base := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	writeNote(t, s, "old", "old", base)
	writeNote(t, s, "new", "new", base.Add(2*time.Hour))
	writeNote(t, s, "mid-a", "a", base.Add(time.Hour))
	writeNote(t, s, "mid-b", "b", base.Add(time.Hour))
	// Ignored: other extensions and subdirectories.
	if err := os.WriteFile(filepath.Join(s.Dir, "x.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(s.Dir, "sub.md"), 0o700); err != nil {
		t.Fatal(err)
	}

	notes, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"new", "mid-b", "mid-a", "old"}
	if len(notes) != len(want) {
		t.Fatalf("got %d notes, want %d", len(notes), len(want))
	}
	for i, id := range want {
		if notes[i].ID != id {
			t.Errorf("notes[%d].ID = %q, want %q", i, notes[i].ID, id)
		}
	}
}

func TestTitle(t *testing.T) {
	tests := []struct{ body, want string }{
		{"", "Untitled"},
		{"\n  \n", "Untitled"},
		{"#", "Untitled"},
		{"Groceries\n- [ ] milk", "Groceries"},
		{"# Groceries", "Groceries"},
		{"\n\n### Plans  \nbody", "Plans"},
		{"  indented title", "indented title"},
	}
	for _, tt := range tests {
		if got := Title(tt.body); got != tt.want {
			t.Errorf("Title(%q) = %q, want %q", tt.body, got, tt.want)
		}
	}
}

func TestSaveRoundTrip(t *testing.T) {
	s := newStore(t)
	n := Note{ID: "a", Body: "# Hello\n\n- [ ] world\n"}
	if err := s.Save(&n); err != nil {
		t.Fatal(err)
	}
	if n.Title != "Hello" || n.Path != filepath.Join(s.Dir, "a.md") || n.Modified.IsZero() {
		t.Errorf("Save did not update note: %+v", n)
	}

	got, err := s.Load("a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != n.Body || got.Title != "Hello" {
		t.Errorf("Load = %+v, want body %q", got, n.Body)
	}

	// Overwrite, and make sure no temp files are left behind.
	n.Body = "changed"
	if err := s.Save(&n); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("dir has %d entries, want 1", len(entries))
	}
	got, _ = s.Load("a")
	if got.Body != "changed" {
		t.Errorf("body = %q, want %q", got.Body, "changed")
	}
}

func TestSaveIfUnchanged(t *testing.T) {
	s := newStore(t)
	writeNote(t, s, "a", "one", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	n, err := s.Load("a")
	if err != nil {
		t.Fatal(err)
	}

	// Unchanged on disk: saves and updates Modified.
	n.Body = "two"
	if err := s.SaveIfUnchanged(&n, n.Modified); err != nil {
		t.Fatal(err)
	}
	// A second save based on the updated Modified also works.
	n.Body = "three"
	if err := s.SaveIfUnchanged(&n, n.Modified); err != nil {
		t.Fatal(err)
	}

	// Changed on disk by someone else: not saved.
	writeNote(t, s, "a", "outside edit", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	n.Body = "four"
	if err := s.SaveIfUnchanged(&n, n.Modified); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if got, _ := s.Load("a"); got.Body != "outside edit" {
		t.Errorf("outside edit overwritten: %q", got.Body)
	}

	// Removed on disk: not recreated.
	if err := s.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveIfUnchanged(&n, n.Modified); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "a.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("deleted note was recreated: %v", err)
	}
}

func TestSaveEmptyID(t *testing.T) {
	s := newStore(t)
	if err := s.Save(&Note{}); err == nil {
		t.Error("Save with empty ID succeeded")
	}
}

func TestCreateUniqueIDs(t *testing.T) {
	s := newStore(t)
	fixed := time.Date(2026, 12, 24, 14, 3, 12, 0, time.Local)
	s.now = func() time.Time { return fixed }

	want := []string{"20261224-140312", "20261224-140312-2", "20261224-140312-3"}
	for _, id := range want {
		n, err := s.Create()
		if err != nil {
			t.Fatal(err)
		}
		if n.ID != id {
			t.Errorf("Create ID = %q, want %q", n.ID, id)
		}
		if n.Body != "" || n.Title != "Untitled" {
			t.Errorf("new note not empty: %+v", n)
		}
	}
}

func TestDelete(t *testing.T) {
	s := newStore(t)
	writeNote(t, s, "a", "x", time.Now())
	if err := s.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load("a"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load after Delete: err = %v, want ErrNotExist", err)
	}
	if err := s.Delete("a"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("second Delete: err = %v, want ErrNotExist", err)
	}
}
