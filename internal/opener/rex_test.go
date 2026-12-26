package opener

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRex answers rex commands from canned replies and records every call.
type fakeRex struct {
	mu       sync.Mutex
	calls    [][]string
	waitOut  string // what rex wait prints
	waitErr  error
	splitErr error
	release  chan struct{} // if set, rex wait blocks until it is closed
}

func (f *fakeRex) run(args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	switch args[0] {
	case "whoami":
		return []byte(`{"session_id":"session:s","window_id":"window:w","block_id":"block:moth"}`), nil
	case "split":
		if f.splitErr != nil {
			return nil, f.splitErr
		}
		return []byte(`{"anchor_id":"block:moth","block_ids":["block:ed"]}`), nil
	case "api":
		return []byte(`{"layer_id":"layer:l","block_ids":["block:ed"],"revision":1}`), nil
	case "wait":
		if f.release != nil {
			<-f.release
		}
		return []byte(f.waitOut), f.waitErr
	}
	return nil, nil
}

func (f *fakeRex) commands() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func newRex(t *testing.T, f *fakeRex, float bool) *RexOpener {
	t.Helper()
	r, err := NewRex(RexOptions{
		Editor: "hx", Float: float, Split: "below", Ratio: 40,
		Bounds: [4]float64{0.1, 0.2, 0.8, 0.6}, Dir: "/notes", Block: "block:moth",
	}, f.run)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRexSplit(t *testing.T) {
	f := &fakeRex{waitOut: `{"exit_code":0}`}
	msg := newRex(t, f, false).Open("/notes/a.md", 3)()
	if closed, ok := msg.(EditorClosedMsg); !ok || closed.Path != "/notes/a.md" || closed.Err != nil {
		t.Fatalf("msg = %#v, want EditorClosedMsg for a.md without error", msg)
	}
	want := [][]string{
		{"whoami", "--json"},
		{"split", "-b", "block:moth", "--split=below", "--ratio", "40", "--label", "moth",
			"-c", "/notes", "--env", "PATH", "--json", "--",
			"sh", "-c", `hx "$@"`, "moth", "/notes/a.md:3"},
		{"wait", "block:ed", "--json"},
		{"focus", "block:moth"},
	}
	if got := f.commands(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("rex calls:\n got %q\nwant %q", got, want)
	}
}

func TestRexFloat(t *testing.T) {
	t.Setenv("PATH", "/bin:/usr/bin")
	f := &fakeRex{waitOut: `{"exit_code":0}`}
	newRex(t, f, true).Open("/notes/a.md", 1)()

	calls := f.commands()
	if len(calls) != 4 || !slices.Equal(calls[1][:3], []string{"api", "call", "session.new_layer"}) {
		t.Fatalf("rex calls = %q, want whoami, api call session.new_layer, wait, focus", calls)
	}
	var req struct {
		Session string    `json:"session_id"`
		Window  string    `json:"window_id"`
		Bounds  []float64 `json:"bounds"`
		Focus   bool      `json:"focus"`
		Layout  struct {
			Block struct {
				Flavor  string `json:"flavor"`
				Label   string `json:"label"`
				Options struct {
					Command []string          `json:"command"`
					Cwd     string            `json:"cwd"`
					Env     map[string]string `json:"env"`
				} `json:"options"`
			} `json:"block"`
		} `json:"layout"`
	}
	if err := json.Unmarshal([]byte(calls[1][3]), &req); err != nil {
		t.Fatal(err)
	}
	b := req.Layout.Block
	if req.Session != "session:s" || req.Window != "window:w" || !req.Focus ||
		!slices.Equal(req.Bounds, []float64{0.1, 0.2, 0.8, 0.6}) ||
		b.Flavor != terminalFlavor || b.Label != "moth" || b.Options.Cwd != "/notes" ||
		b.Options.Env["PATH"] != "/bin:/usr/bin" ||
		!slices.Equal(b.Options.Command, []string{"sh", "-c", `hx "$@"`, "moth", "/notes/a.md"}) {
		t.Errorf("new_layer request = %s", calls[1][3])
	}
	if !slices.Equal(calls[2], []string{"wait", "block:ed", "--json"}) {
		t.Errorf("then %q, want rex wait on the new pane", calls[2])
	}
}

func TestRexExitStatus(t *testing.T) {
	tests := []struct {
		out     string
		err     error
		wantErr string
	}{
		{`{"exit_code":0}`, nil, ""},
		{`{"exit_code":1}`, errors.New("exit status 1"), "exit status 1"}, // rex wait passes the status on
		{``, errors.New("rex wait: not found"), "rex wait: not found"},
		{`{}`, nil, "no exit status"},
	}
	for _, tt := range tests {
		f := &fakeRex{waitOut: tt.out, waitErr: tt.err}
		closed := newRex(t, f, false).Open("/notes/a.md", 1)().(EditorClosedMsg)
		got := ""
		if closed.Err != nil {
			got = closed.Err.Error()
		}
		if !strings.Contains(got, tt.wantErr) || (tt.wantErr == "") != (closed.Err == nil) {
			t.Errorf("wait %q / %v: Err = %v, want %q", tt.out, tt.err, closed.Err, tt.wantErr)
		}
	}
}

func TestRexSplitFails(t *testing.T) {
	f := &fakeRex{splitErr: errors.New("rex split: no such block")}
	r := newRex(t, f, false)
	closed := r.Open("/notes/a.md", 1)().(EditorClosedMsg)
	if closed.Err == nil || !strings.Contains(closed.Err.Error(), "no such block") {
		t.Errorf("Err = %v, want the split error", closed.Err)
	}
	if len(r.open) != 0 {
		t.Errorf("open panes = %v after a failed split, want none", r.open)
	}
}

// TestRexFocusesOpenPane: opening a note whose pane is still open focuses
// that pane instead of starting a second editor.
func TestRexFocusesOpenPane(t *testing.T) {
	f := &fakeRex{waitOut: `{"exit_code":0}`, release: make(chan struct{})}
	r := newRex(t, f, false)

	done := make(chan any)
	cmd := r.Open("/notes/a.md", 1)
	go func() { done <- cmd() }()

	// Wait until the pane is open and moth is waiting on it.
	for !slices.ContainsFunc(f.commands(), func(c []string) bool { return c[0] == "wait" }) {
		time.Sleep(time.Millisecond)
	}
	if msg := r.Open("/notes/a.md", 5)(); msg != nil {
		t.Errorf("second Open sent %#v, want nothing", msg)
	}
	calls := f.commands()
	if last := calls[len(calls)-1]; !slices.Equal(last, []string{"focus", "block:ed"}) {
		t.Errorf("second Open ran %q, want focus on the editor pane", last)
	}

	close(f.release)
	if _, ok := (<-done).(EditorClosedMsg); !ok {
		t.Fatal("first Open didn't send EditorClosedMsg")
	}
	// Once closed, the note opens in a new pane again.
	f.release = nil
	before := len(f.commands())
	r.Open("/notes/a.md", 1)()
	if c := f.commands()[before]; c[0] != "split" {
		t.Errorf("Open after close ran %q, want a new split", c)
	}
}

func TestChoose(t *testing.T) {
	inRex := map[string]string{"TERM_PROGRAM": "rex", "REX_BLOCK": "block:moth"}
	found := func(string) (string, error) { return "/bin/rex", nil }
	missing := func(string) (string, error) { return "", errors.New("not found") }
	tests := []struct {
		name    string
		setting string
		env     map[string]string
		look    func(string) (string, error)
		rex     bool // want a RexOpener
		float   bool
		note    string
	}{
		{"auto outside Rex", "auto", nil, found, false, false, ""},
		{"auto in Rex", "auto", inRex, found, true, true, ""},
		{"auto without rex CLI", "auto", inRex, missing, false, false, ""},
		{"exec in Rex", "exec", inRex, found, false, false, ""},
		{"split in Rex", "rex-split", inRex, found, true, false, ""},
		{"float in Rex", "rex-float", inRex, found, true, true, ""},
		{"split outside Rex", "rex-split", nil, found, false, false, "Not running in Rex"},
	}
	for _, tt := range tests {
		f := &fakeRex{}
		c := choose(Settings{Opener: tt.setting, Rex: RexOptions{Editor: "hx"}},
			func(k string) string { return tt.env[k] }, tt.look, f.run)
		r, isRex := c.Opener.(*RexOpener)
		if isRex != tt.rex || (isRex && (r.opts.Float != tt.float || r.opts.Block != "block:moth")) {
			t.Errorf("%s: opener = %#v, want rex=%v float=%v", tt.name, c.Opener, tt.rex, tt.float)
		}
		if !isRex && c.Opener != (ExecOpener{Editor: "hx"}) {
			t.Errorf("%s: opener = %#v, want ExecOpener with hx", tt.name, c.Opener)
		}
		if !strings.HasPrefix(c.Note, tt.note) || (tt.note == "") != (c.Note == "") {
			t.Errorf("%s: note = %q, want %q", tt.name, c.Note, tt.note)
		}
	}
}

func TestChooseRexUnreachable(t *testing.T) {
	env := map[string]string{"TERM_PROGRAM": "rex", "REX_BLOCK": "block:moth"}
	fail := func(...string) ([]byte, error) { return nil, errors.New("rex whoami: no server") }
	c := choose(Settings{Opener: "auto", Rex: RexOptions{Editor: "vi"}},
		func(k string) string { return env[k] },
		func(string) (string, error) { return "/bin/rex", nil }, fail)
	if _, ok := c.Opener.(ExecOpener); !ok || !strings.Contains(c.Note, "no server") {
		t.Errorf("got %#v / %q, want ExecOpener with a note naming the error", c.Opener, c.Note)
	}
}
