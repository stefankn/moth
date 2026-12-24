// Package opener opens notes in the user's external editor.
package opener

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// EditorClosedMsg is sent when the editor for Path has exited.
type EditorClosedMsg struct {
	Path string
	Err  error
}

// Opener opens a file in an editor, starting at line (1-based).
// The returned command sends an EditorClosedMsg when editing is done.
type Opener interface {
	Open(path string, line int) tea.Cmd
}

// Editor returns the editor command to use: the first of $MOTH_EDITOR,
// $VISUAL and $EDITOR that is set, or "vi".
func Editor() string {
	for _, env := range []string{"MOTH_EDITOR", "VISUAL", "EDITOR"} {
		if e := strings.TrimSpace(os.Getenv(env)); e != "" {
			return e
		}
	}
	return "vi"
}

// Args returns the arguments that open path at line in editor.
// Helix takes "file:line"; vi-like editors (and most others) take "+line file".
func Args(editor, path string, line int) []string {
	if line <= 1 {
		return []string{path}
	}
	n := strconv.Itoa(line)
	switch editorName(editor) {
	case "hx", "helix":
		return []string{path + ":" + n}
	default:
		return []string{"+" + n, path}
	}
}

// Command builds the process that runs editor on path. The editor string goes
// through sh, so it may contain flags; the file arguments are passed
// separately and never re-split.
func Command(editor, path string, line int) *exec.Cmd {
	args := append([]string{"-c", editor + ` "$@"`, "moth"}, Args(editor, path, line)...)
	return exec.Command("sh", args...)
}

func editorName(editor string) string {
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return ""
	}
	return filepath.Base(fields[0])
}

// ExecOpener runs the editor in moth's terminal; moth pauses until it exits.
type ExecOpener struct {
	Editor string
}

func (o ExecOpener) Open(path string, line int) tea.Cmd {
	return tea.ExecProcess(Command(o.Editor, path, line), func(err error) tea.Msg {
		return EditorClosedMsg{Path: path, Err: err}
	})
}
