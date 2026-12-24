package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Generous timeouts so a slow or busy machine doesn't make the tests flaky.
const (
	testQuiet   = 50 * time.Millisecond
	waitTimeout = 3 * time.Second
	noSignalFor = 400 * time.Millisecond
)

func TestRelevant(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		op   fsnotify.Op
		want bool
	}{
		{"20261224-140312.md", fsnotify.Write, true},
		{"a.md", fsnotify.Create, true},
		{"a.md", fsnotify.Remove, true},
		{"a.md", fsnotify.Rename, true},
		{"a.md", fsnotify.Write | fsnotify.Chmod, true},
		{"a.md", fsnotify.Chmod, false},
		{".moth-123.tmp", fsnotify.Create, false},
		{".a.md.swp", fsnotify.Write, false},
		{".hidden.md", fsnotify.Write, false},
		{"a.md~", fsnotify.Create, false},
		{"4913", fsnotify.Create, false},
		{"notes.txt", fsnotify.Write, false},
		{"sub.md", fsnotify.Create, false}, // a folder
	}
	for _, tt := range tests {
		ev := fsnotify.Event{Name: filepath.Join(dir, tt.name), Op: tt.op}
		if got := relevant(ev); got != tt.want {
			t.Errorf("relevant(%s %s) = %v, want %v", tt.op, tt.name, got, tt.want)
		}
	}
}

func startTest(t *testing.T) (*Watcher, string) {
	t.Helper()
	dir := t.TempDir()
	w, err := start(dir, testQuiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, dir
}

func expectSignal(t *testing.T, w *Watcher) {
	t.Helper()
	select {
	case <-w.Changes():
	case err := <-w.Errors():
		t.Fatalf("watch error: %v", err)
	case <-time.After(waitTimeout):
		t.Fatal("no change signal")
	}
}

func expectNoSignal(t *testing.T, w *Watcher) {
	t.Helper()
	select {
	case <-w.Changes():
		t.Fatal("unexpected change signal")
	case <-time.After(noSignalFor):
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSignalOnWrite(t *testing.T) {
	w, dir := startTest(t)
	write(t, filepath.Join(dir, "a.md"), "hello")
	expectSignal(t, w)
	expectNoSignal(t, w)

	if err := os.Remove(filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	expectSignal(t, w)
}

func TestQuickWritesGiveOneSignal(t *testing.T) {
	w, dir := startTest(t)
	path := filepath.Join(dir, "a.md")
	for i := range 5 {
		write(t, path, string(rune('a'+i)))
		time.Sleep(testQuiet / 5)
	}
	expectSignal(t, w)
	expectNoSignal(t, w)
}

func TestUnreceivedSignalsMerge(t *testing.T) {
	w, dir := startTest(t)
	write(t, filepath.Join(dir, "a.md"), "one")
	time.Sleep(4 * testQuiet) // first signal sent, not received yet
	write(t, filepath.Join(dir, "b.md"), "two")
	time.Sleep(4 * testQuiet)
	expectSignal(t, w)
	expectNoSignal(t, w)
}

func TestIgnoredFiles(t *testing.T) {
	w, dir := startTest(t)
	write(t, filepath.Join(dir, ".moth-1.tmp"), "x")
	write(t, filepath.Join(dir, "notes.txt"), "x")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	expectNoSignal(t, w)
}

func TestAtomicSaveIsSeen(t *testing.T) {
	// moth (and many editors) write a temp file and rename it over the note.
	w, dir := startTest(t)
	write(t, filepath.Join(dir, "a.md"), "one")
	expectSignal(t, w)

	tmp := filepath.Join(dir, ".moth-2.tmp")
	write(t, tmp, "two")
	if err := os.Rename(tmp, filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	expectSignal(t, w)
}

func TestStartMissingDir(t *testing.T) {
	if _, err := Start(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("Start on a missing folder succeeded")
	}
}
