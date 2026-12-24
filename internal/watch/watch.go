// Package watch reports changes to the notes in a folder.
//
// Editors save files in many small steps (temp files, renames, several
// writes), so events are batched: one signal is sent once the folder has
// been quiet for a short while.
package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// quiet is how long the folder must be unchanged before a signal is sent.
const quiet = 150 * time.Millisecond

// Watcher watches one folder (not its subfolders) for changes to notes.
type Watcher struct {
	fs      *fsnotify.Watcher
	changes chan struct{}
	errors  chan error
	done    chan struct{}
}

// Start watches dir until Close is called.
func Start(dir string) (*Watcher, error) {
	return start(dir, quiet)
}

func start(dir string, quiet time.Duration) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", dir, err)
	}
	if err := fsw.Add(dir); err != nil {
		fsw.Close()
		return nil, fmt.Errorf("watch %s: %w", dir, err)
	}
	w := &Watcher{
		fs:      fsw,
		changes: make(chan struct{}, 1),
		errors:  make(chan error, 1),
		done:    make(chan struct{}),
	}
	go w.loop(quiet)
	return w, nil
}

// Changes receives a signal after notes in the folder were created, changed,
// removed or renamed. Changes that happen before a signal is received are
// merged into it.
func (w *Watcher) Changes() <-chan struct{} { return w.changes }

// Errors receives errors reported while watching. Watching continues.
func (w *Watcher) Errors() <-chan error { return w.errors }

// Close stops watching.
func (w *Watcher) Close() error {
	close(w.done)
	return w.fs.Close()
}

func (w *Watcher) loop(quiet time.Duration) {
	timer := time.NewTimer(quiet)
	timer.Stop()
	for {
		select {
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if relevant(ev) {
				timer.Reset(quiet)
			}
		case <-timer.C:
			select {
			case w.changes <- struct{}{}:
			default: // a signal is already waiting
			}
		case err, ok := <-w.fs.Errors:
			if !ok {
				return
			}
			select {
			case w.errors <- err:
			default:
			}
		case <-w.done:
			timer.Stop()
			return
		}
	}
}

// relevant reports whether ev is about a note: a *.md file whose name
// doesn't start with "." (which skips moth's own temp files and editor swap
// files). Permission-only changes and folders are ignored.
func relevant(ev fsnotify.Event) bool {
	if ev.Op&^fsnotify.Chmod == 0 {
		return false
	}
	name := filepath.Base(ev.Name)
	if !strings.HasSuffix(name, ".md") || strings.HasPrefix(name, ".") {
		return false
	}
	if info, err := os.Lstat(ev.Name); err == nil && info.IsDir() {
		return false
	}
	return true
}
