package opener

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// Runner runs the rex CLI with args and returns what it wrote to stdout.
// On failure the output is still returned, since some commands (rex wait)
// report through both.
type Runner func(args ...string) ([]byte, error)

// RexOptions configures a RexOpener.
type RexOptions struct {
	Editor string
	Float  bool       // floating pane instead of a split
	Split  string     // right, left, above or below
	Ratio  int        // split size in percent
	Bounds [4]float64 // floating pane x, y, w, h as fractions of the window
	Dir    string     // working directory for the editor
	Block  string     // moth's own pane, $REX_BLOCK
}

// RexOpener opens the editor in a Rex pane next to moth, which keeps running.
// The command returned by Open waits for the pane's program to exit.
type RexOpener struct {
	opts    RexOptions
	session string
	window  string
	run     Runner

	mu   sync.Mutex
	open map[string]string // path → editor pane; "" while the pane is starting
}

// terminalFlavor is the Rex block type for a terminal.
const terminalFlavor = "com.superlogical.terminal.shell"

// NewRex checks that Rex can be reached and finds the session and window
// moth runs in. A nil run uses the rex CLI.
func NewRex(opts RexOptions, run Runner) (*RexOpener, error) {
	if run == nil {
		run = rexCLI
	}
	out, err := run("whoami", "--json")
	if err != nil {
		return nil, err
	}
	var who struct {
		Session string `json:"session_id"`
		Window  string `json:"window_id"`
	}
	if err := json.Unmarshal(out, &who); err != nil || who.Session == "" {
		return nil, errors.New("rex whoami: no session for this terminal")
	}
	return &RexOpener{opts: opts, session: who.Session, window: who.Window, run: run, open: map[string]string{}}, nil
}

// Open opens path in a new pane, or focuses the pane already editing it.
func (r *RexOpener) Open(path string, line int) tea.Cmd {
	r.mu.Lock()
	block, busy := r.open[path]
	if !busy {
		r.open[path] = ""
	}
	r.mu.Unlock()

	if busy {
		if block == "" {
			return nil // still starting
		}
		return func() tea.Msg {
			_, _ = r.run("focus", block)
			return nil
		}
	}
	return func() tea.Msg {
		err := r.edit(path, line)
		r.mu.Lock()
		delete(r.open, path)
		r.mu.Unlock()
		return EditorClosedMsg{Path: path, Err: err}
	}
}

func (r *RexOpener) edit(path string, line int) error {
	argv := append([]string{"sh", "-c", r.opts.Editor + ` "$@"`, "moth"}, Args(r.opts.Editor, path, line)...)
	var block string
	var err error
	if r.opts.Float {
		block, err = r.float(argv)
	} else {
		block, err = r.split(argv)
	}
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.open[path] = block
	r.mu.Unlock()

	code, err := r.wait(block)
	if r.opts.Block != "" {
		_, _ = r.run("focus", r.opts.Block) // back to moth
	}
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("exit status %d", code)
	}
	return nil
}

func (r *RexOpener) split(argv []string) (string, error) {
	args := []string{"split"}
	if r.opts.Block != "" {
		args = append(args, "-b", r.opts.Block)
	}
	args = append(args,
		"--split="+r.opts.Split, "--ratio", strconv.Itoa(r.opts.Ratio),
		"--label", "moth", "-c", r.opts.Dir, "--env", "PATH", "--json", "--")
	out, err := r.run(append(args, argv...)...)
	if err != nil {
		return "", err
	}
	return firstBlock(out)
}

func (r *RexOpener) float(argv []string) (string, error) {
	req := map[string]any{
		"session_id": r.session,
		"bounds":     r.opts.Bounds,
		"focus":      true,
		"layout": map[string]any{
			"block": map[string]any{
				"flavor": terminalFlavor,
				"label":  "moth",
				"options": map[string]any{
					"command": argv,
					"cwd":     r.opts.Dir,
					"env":     map[string]string{"PATH": os.Getenv("PATH")},
				},
			},
		},
	}
	if r.window != "" {
		req["window_id"] = r.window
	}
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	out, err := r.run("api", "call", "session.new_layer", string(body))
	if err != nil {
		return "", err
	}
	return firstBlock(out)
}

// wait blocks until the pane's program exits and returns its exit status.
func (r *RexOpener) wait(block string) (int, error) {
	out, err := r.run("wait", block, "--json")
	var res struct {
		ExitCode *int `json:"exit_code"`
	}
	if json.Unmarshal(out, &res) == nil && res.ExitCode != nil {
		return *res.ExitCode, nil
	}
	if err == nil {
		err = errors.New("rex wait: no exit status")
	}
	return 0, err
}

func firstBlock(out []byte) (string, error) {
	var res struct {
		Blocks []string `json:"block_ids"`
	}
	if err := json.Unmarshal(out, &res); err != nil || len(res.Blocks) == 0 || res.Blocks[0] == "" {
		return "", errors.New("rex: no pane was created")
	}
	return res.Blocks[0], nil
}

// rexCLI runs the rex command, turning its stderr into the error message.
func rexCLI(args ...string) ([]byte, error) {
	cmd := exec.Command("rex", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		if msg != "" {
			err = fmt.Errorf("rex %s: %s", args[0], strings.TrimPrefix(msg, "Error: "))
		} else {
			err = fmt.Errorf("rex %s: %w", args[0], err)
		}
	}
	return out, err
}

// Choice is the opener moth uses, with a note for the status line when the
// requested opener isn't available.
type Choice struct {
	Opener Opener
	Note   string
}

// Settings selects and configures the opener.
type Settings struct {
	Opener string // auto, exec, rex-split or rex-float
	Rex    RexOptions
}

// Choose picks the opener: Rex panes when asked for (or, with auto, when moth
// runs in Rex) and Rex can be reached, otherwise the editor in this terminal.
func Choose(s Settings) Choice {
	return choose(s, os.Getenv, exec.LookPath, nil)
}

func choose(s Settings, getenv func(string) string, lookPath func(string) (string, error), run Runner) Choice {
	execOpener := ExecOpener{Editor: s.Rex.Editor}
	mode := s.Opener
	inRex := getenv("TERM_PROGRAM") == "rex" && getenv("REX_BLOCK") != ""
	if _, err := lookPath("rex"); err != nil {
		inRex = false
	}
	switch mode {
	case "exec":
		return Choice{Opener: execOpener}
	case "auto":
		if !inRex {
			return Choice{Opener: execOpener}
		}
		mode = "rex-float"
	}
	if !inRex {
		return Choice{Opener: execOpener, Note: "Not running in Rex; editing in this terminal"}
	}
	opts := s.Rex
	opts.Float = mode == "rex-float"
	opts.Block = getenv("REX_BLOCK")
	r, err := NewRex(opts, run)
	if err != nil {
		return Choice{Opener: execOpener, Note: "Rex unavailable (" + err.Error() + "); editing in this terminal"}
	}
	return Choice{Opener: r}
}
