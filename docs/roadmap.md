# moth roadmap

moth is a terminal (TUI) app for notes and todo lists, inspired by Antinote. It lets you switch between notes quickly and makes todo lists easy to create and work with. It uses vim-like keys and is written in Go.

## Decisions so far

### Stack

- **Go**, module `github.com/stefankn/moth`
- [Bubble Tea](https://github.com/charmbracelet/bubbletea): the app loop (Elm-style model/update/view)
- [Lip Gloss](https://github.com/charmbracelet/lipgloss): styling
- [Bubbles](https://github.com/charmbracelet/bubbles): ready-made components (single-line text input, list, viewport)
- [Glamour](https://github.com/charmbracelet/glamour): renders markdown in the note viewer
- [sahilm/fuzzy](https://github.com/sahilm/fuzzy): fuzzy note picker (later)
- [fsnotify](https://github.com/fsnotify/fsnotify): watches the notes folder for changes (later)

### Storage: plain markdown files

- One note is one `.md` file, all in a single folder. The default is `~/.local/share/moth/`; it can be overridden with the `MOTH_DIR` env var or config.
- File names are stable IDs such as `20261224-140312.md`, so renaming a title never renames the file.
- The **first line of a note is its title**, as in Antinote. There is no frontmatter.
- Todos use the standard GitHub-style task syntax: `- [ ] task` / `- [x] done`.
- Notes are sorted by last-modified time, most recent first.
- Writes are atomic: write to a temp file, then rename it over the original.
- When moth changes a todo, it only rewrites the lines it changed. The rest of the file stays exactly as it was.

### Editing: in an external editor

moth **does not include its own text editor**. Notes are written in the user's own editor (Helix, Vim, Neovim, …).

- Editor lookup order: `MOTH_EDITOR` → `$VISUAL` → `$EDITOR` → `vi`
- The editor command runs through `sh -c`, so values with arguments (e.g. `nvim -u minimal.vim`) work.
- When possible, the editor opens at the line currently selected in moth (`+line`, or `file:line` for Helix).
- New notes open straight in the editor.

**Hybrid: moth handles todo actions itself.** These small, quick actions don't need an editor:

| Key | Action |
|---|---|
| `j` / `k` | move between items |
| `space` / `x` | toggle done |
| `a` / `o` | add item (single-line input) |
| `cc` / `r` | rename item (single-line input) |
| `dd` | delete item |
| `J` / `K` | move item down / up |
| `e` | open the whole note in the external editor |

How a note is shown:
- **Plain note:** rendered markdown, scrollable. Press `e` to edit.
- **Todo list** (the note contains task-list lines): an interactive list with the actions above.

### Opening the editor: the `Opener` interface

How moth opens the editor is behind a small interface, so different terminals and multiplexers can each have their own implementation:

```go
type Opener interface {
    Open(path string, line int) (wait func() error, err error)
}
```

- **`ExecOpener`** (default): uses `tea.ExecProcess` to pause moth, run the editor in its place, and re-read the note when the editor exits.
- **`RexOpener`** (later): opens the editor in a new split or floating pane in the Rex terminal while moth keeps running.
- Config: `opener = "auto" | "exec" | "rex-split" | "rex-float"`. `auto` uses Rex when it is detected and falls back to exec otherwise.
- Others can be added the same way later: tmux, zellij, kitty, wezterm.

**Detecting Rex:** `TERM_PROGRAM == "rex"`, plus the `rex` binary found on `PATH` or in `$REX_BIN_DIR`. `REX_BLOCK` identifies the current pane, so a new pane can open next to moth.

When the editor runs in a separate pane, moth needs to notice changes some other way. It will do this by **watching the notes folder** (fsnotify), which also picks up edits made outside moth.

### Global keybindings (draft)

| Key | Action |
|---|---|
| `]n` / `[n` (or `gt` / `gT`) | next / previous note |
| `n` or `<space>n` | new note (opens the editor) |
| `<space><space>` / `<space>f` | fuzzy note picker |
| `<space>t` | turn the current line(s) into todos |
| `:delete` | delete the note (with confirmation) |
| `:q` / `q` | quit |

### Layout

The starting layout is one note full screen (as in Antinote), with a pop-up picker for switching notes, and a status line showing the note title and position (e.g. `3/12`).

## Code layout

```
main.go
internal/
  store/    # Note type, List/Load/Save/Delete, atomic writes (no UI code)
  todo/     # parse task lines; toggle/add/move/delete without touching the rest of the file (heavily tested)
  opener/   # Opener interface, ExecOpener, later RexOpener and others
  ui/       # Bubble Tea app: note viewer, todo list view, picker, status line
  config/   # notes folder, editor, opener, keymap overrides
```

The main idea: `store` and `todo` have no UI code and are unit tested. The UI only translates key presses into these operations and draws the result.

## Milestones

### 1. Store and navigation
- [ ] `git init`, basic project setup
- [ ] `store`: list, load and save notes in the notes folder; atomic writes
- [ ] Read-only TUI: show a note, switch with `]n` / `[n`, status line

### 2. External editor
- [ ] Editor lookup (`MOTH_EDITOR` / `$VISUAL` / `$EDITOR` / `vi`)
- [ ] `Opener` interface and `ExecOpener`
- [ ] `e` opens the current note, `n` creates a new note and opens it
- [ ] Re-read the note after the editor exits
- [ ] `:delete` with confirmation

### 3. Todos
- [ ] `todo` package: parse, toggle, add, rename, move, delete (only the changed lines are rewritten)
- [ ] Interactive todo list view with the keys above
- [ ] Finished items crossed out
- [ ] `<space>t` turns line(s) into todos

### 4. Navigation and polish
- [ ] Fuzzy note picker
- [ ] Markdown rendering with Glamour for plain notes
- [ ] Config file (notes folder, editor, opener, keymap)
- [ ] Watch the notes folder with fsnotify so outside edits show up live

### 5. Terminal integrations
- [ ] `RexOpener`: split pane and floating pane
- [ ] `auto` opener detection
- [ ] Possibly tmux / zellij / kitty / wezterm openers

## Open questions

- **Rex CLI:** the exact commands for split and floating panes, whether a split can be placed relative to `REX_BLOCK`, whether moth can be told when a pane closes, and whether an existing editor pane can be focused instead of opening a second one. To check, the sandbox must allow `~/Library/Application Support/com.superlogical.rex` and `~/Library/Application Support/rex`.
- Quick-capture mode (a one-line input that adds a todo without opening a note)?
- Sidebar layout with a list of notes as an alternative to full screen plus the picker?
- Antinote-style trigger keywords (e.g. a first line of `todo` turns the note into a list)?
