// Package store keeps notes as markdown files in a single directory.
package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const ext = ".md"

// idLayout is the time format used for new note IDs.
const idLayout = "20060102-150405"

// Note is a single markdown file in the store.
type Note struct {
	ID       string // file name without the .md extension
	Path     string
	Title    string // first non-empty line, without leading '#'s
	Body     string
	Modified time.Time
}

// Store manages notes in Dir.
type Store struct {
	Dir string

	now func() time.Time // replaceable in tests
}

// Open returns a Store for dir, creating the directory if needed.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create notes dir: %w", err)
	}
	return &Store{Dir: dir, now: time.Now}, nil
}

// List returns all notes in the store, most recently modified first.
func (s *Store) List() ([]Note, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, fmt.Errorf("read notes dir: %w", err)
	}
	var notes []Note
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ext {
			continue
		}
		n, err := s.Load(strings.TrimSuffix(e.Name(), ext))
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	sort.Slice(notes, func(i, j int) bool {
		if !notes[i].Modified.Equal(notes[j].Modified) {
			return notes[i].Modified.After(notes[j].Modified)
		}
		return notes[i].ID > notes[j].ID
	})
	return notes, nil
}

// Load reads the note with the given ID.
func (s *Store) Load(id string) (Note, error) {
	path := s.path(id)
	data, err := os.ReadFile(path)
	if err != nil {
		return Note{}, fmt.Errorf("load note %s: %w", id, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return Note{}, fmt.Errorf("stat note %s: %w", id, err)
	}
	body := string(data)
	return Note{
		ID:       id,
		Path:     path,
		Title:    Title(body),
		Body:     body,
		Modified: info.ModTime(),
	}, nil
}

// Save writes n.Body to disk atomically and updates n's Path, Title and Modified.
func (s *Store) Save(n *Note) error {
	if n.ID == "" {
		return errors.New("save note: empty ID")
	}
	path := s.path(n.ID)
	tmp, err := os.CreateTemp(s.Dir, ".moth-*.tmp")
	if err != nil {
		return fmt.Errorf("save note %s: %w", n.ID, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if _, err := tmp.WriteString(n.Body); err != nil {
		tmp.Close()
		return fmt.Errorf("save note %s: %w", n.ID, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("save note %s: %w", n.ID, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save note %s: %w", n.ID, err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("save note %s: %w", n.ID, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("save note %s: %w", n.ID, err)
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat note %s: %w", n.ID, err)
	}
	n.Path = path
	n.Title = Title(n.Body)
	n.Modified = info.ModTime()
	return nil
}

// ErrConflict is returned by SaveIfUnchanged when the file changed on disk.
var ErrConflict = errors.New("note changed on disk")

// SaveIfUnchanged saves n only if its file still has the modification time
// loaded (as read when the note was loaded or last saved). If the file was
// changed or removed in the meantime, nothing is written and ErrConflict is
// returned.
func (s *Store) SaveIfUnchanged(n *Note, loaded time.Time) error {
	info, err := os.Stat(s.path(n.ID))
	if err != nil || !info.ModTime().Equal(loaded) {
		return fmt.Errorf("save note %s: %w", n.ID, ErrConflict)
	}
	return s.Save(n)
}

// Create makes a new, empty note with a timestamp ID.
func (s *Store) Create() (Note, error) {
	base := s.now().Format(idLayout)
	for i := 1; ; i++ {
		id := base
		if i > 1 {
			id = base + "-" + strconv.Itoa(i)
		}
		// O_EXCL makes claiming the ID atomic.
		f, err := os.OpenFile(s.path(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return Note{}, fmt.Errorf("create note: %w", err)
		}
		if err := f.Close(); err != nil {
			return Note{}, fmt.Errorf("create note: %w", err)
		}
		return s.Load(id)
	}
}

// Delete removes the note with the given ID.
func (s *Store) Delete(id string) error {
	if err := os.Remove(s.path(id)); err != nil {
		return fmt.Errorf("delete note %s: %w", id, err)
	}
	return nil
}

func (s *Store) path(id string) string {
	return filepath.Join(s.Dir, id+ext)
}

// Title returns the first non-empty line of body without leading '#'s,
// or "Untitled" if there is none.
func Title(body string) string {
	for line := range strings.Lines(body) {
		t := strings.TrimSpace(line)
		t = strings.TrimSpace(strings.TrimLeft(t, "#"))
		if t != "" {
			return t
		}
	}
	return "Untitled"
}
