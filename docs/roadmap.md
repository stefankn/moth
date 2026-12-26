# moth roadmap

moth is a terminal (TUI) app for notes and todo lists, inspired by Antinote. It lets you switch between notes quickly and makes todo lists easy to create and work with. It uses vim-like keys and is written in Go.

## Decisions so far

### Stack

- **Go**, module `github.com/stefankn/moth`
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) v2 (`charm.land/bubbletea/v2`): the app loop (Elm-style model/update/view)
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) v2 (`charm.land/lipgloss/v2`): styling
- [Bubbles](https://github.com/charmbracelet/bubbles) v2 (`charm.land/bubbles/v2`): the single-line text input for adding and renaming todo items (the `:` command line is hand-written)
- [sahilm/fuzzy](https://github.com/sahilm/fuzzy): matching in the note picker
- [fsnotify](https://github.com/fsnotify/fsnotify): watches the notes folder for changes
- [BurntSushi/toml](https://github.com/BurntSushi/toml): the config file

### Storage: plain markdown files

- One note is one `.md` file, all in a single folder. The default is `~/.local/share/moth/`; it can be overridden with `notes_dir` in the config file or the `MOTH_DIR` env var.
- File names are stable IDs such as `20261224-140312.md`, so renaming a title never renames the file.
- The **first line of a note is its title**, as in Antinote. There is no frontmatter.
- Todos use the standard GitHub-style task syntax: `- [ ] task` / `- [x] done`.
- Notes are sorted by last-modified time, most recent first.
- Writes are atomic: write to a temp file, then rename it over the original.
- When moth changes a todo, it only rewrites the lines it changed. The rest of the file stays exactly as it was (other text, indentation, marker style, `\r\n` endings, a missing final newline).
- Before saving a todo change, moth checks that the file wasn't changed on disk since it was loaded (e.g. edited in another pane). If it was, nothing is written; moth reloads the note and shows "Note changed on disk, reloaded".
- moth **watches the notes folder** (not subfolders) and reloads when notes are created, changed, removed or renamed outside it. Events are batched until the folder has been quiet for 150ms. Only `*.md` files whose name doesn't start with `.` count, so temp and swap files are ignored, and moth's own saves don't cause a reload.
  - The current note, cursor and scroll position are kept. If the current note was deleted, the next note is selected ("Note deleted on disk").
  - An open todo input is cancelled if its note changed ("Note changed on disk"); the picker re-runs its query; a delete confirmation is cancelled if its note is gone.
  - If the folder can't be watched, moth still runs and says so on the status line.

### Editing: in an external editor

moth **does not include its own text editor**. Notes are written in the user's own editor (Helix, Vim, Neovim, …).

- Editor lookup order: `MOTH_EDITOR` → `editor` in the config file → `$VISUAL` → `$EDITOR` → `vi`
- The editor runs as `sh -c '<editor> "$@"' moth <args>`, so editor values with flags (e.g. `nvim -u minimal.vim`) work and file paths are never re-split.
- The editor opens at the cursor line in moth (`+line`, or `file:line` for Helix).
- After the editor closes, moth reloads the notes and keeps the same note selected, with its cursor and scroll position.
- New notes open straight in the editor. A new note that is left empty is deleted when the editor closes.

**Hybrid: moth handles todo actions itself.** Every note has a **line cursor** (the highlighted line); there is no separate todo view. These small, quick actions don't need an editor:

| Key | Action |
|---|---|
| `j` / `k` | move the cursor (the screen scrolls to follow) |
| `x` / `enter` | toggle done (on a todo line) |
| `o` / `O` | add an item below / above (single-line input); on a text line this starts a new list |
| `r` / `cc` | rename the item (single-line input) |
| `dd` | delete the item and its nested items |
| `J` / `K` | move the item (with its nested items) down / up among items at the same indent |
| `<space>t` | turn the current line into a todo; on a blank line it asks for the text, and cancelling undoes it |
| `e` | open the whole note in the external editor at the cursor line |

In the single-line input, `enter` saves and `esc` cancels. Adding with an empty text does nothing, and renaming to an empty text keeps the old text.

`space` is a leader key (for `<space>t` and the planned `<space><space>` picker), so toggling uses `x` / `enter` rather than `space`.

How a note is shown:
- Todo items are shown as `☐ text` / `☑ text` (the file keeps `- [ ]` / `- [x]`). Finished items are crossed out and dimmed, and wrapped text lines up under the first line's text.
- Markdown is styled line by line (not with Glamour, whose whole-document output can't be mapped back to source lines, which the cursor needs):
  - headings bold and coloured with dimmed `#`; `-`/`*`/`+` bullets as `•`; numbered items as written; quotes with a dim `│`; rules as a full-width line
  - `**bold**`, `*italic*`, `~~strike~~` and `` `code` `` styled with their markers hidden; links as underlined text that supporting terminals can open (OSC 8)
  - fenced code blocks shaded and shown exactly as written
  - wrapped list items and quotes line up under their text
- The **cursor line shows its raw markdown**, so you see exactly what `e` opens (todo items keep their checkbox).
- The status line hints change depending on whether the cursor is on a todo line.

### Opening the editor: the `Opener` interface

How moth opens the editor is behind a small interface, so different terminals and multiplexers can each have their own implementation:

```go
// Open returns a Bubble Tea command; when editing is done it sends
// EditorClosedMsg{Path, Err}.
type Opener interface {
    Open(path string, line int) tea.Cmd
}
```

- **`ExecOpener`** (done): uses `tea.ExecProcess` to pause moth and run the editor in its place. `EditorClosedMsg` arrives when the editor exits.
- **`RexOpener`** (done): opens the editor in a Rex pane while moth keeps running; edits show up live through folder watching.
  - `rex-split`: `rex split -b $REX_BLOCK --split=<dir> --ratio <n> -- sh -c …`, next to moth's own pane.
  - `rex-float`: a floating pane, made with `rex api call session.new_layer` (the CLI has no float command) in moth's window; the session and window come from `rex whoami --json` at startup.
  - The pane runs the same `sh -c '<editor> "$@"'` command in the notes folder, with moth's `PATH`, labelled `moth`.
  - `rex wait <pane> --json` blocks until the editor exits and gives its `exit_code`; that becomes `EditorClosedMsg`, and focus goes back to moth's pane.
  - Pressing `e` on a note whose pane is still open focuses that pane instead of opening a second one. Different notes can be open in several panes at once; each one closes on its own (a new note left empty is still discarded).
- `opener = "auto" | "exec" | "rex-split" | "rex-float"` in the config file, or `MOTH_OPENER`. `auto` (the default) uses `rex-float` in Rex and `exec` elsewhere.
- **Detecting Rex:** `TERM_PROGRAM == "rex"`, `REX_BLOCK` set and `rex` on `PATH`. If a Rex opener is asked for outside Rex, or `rex whoami` fails, moth falls back to exec and says why on the status line.
- Others can be added the same way later: tmux, zellij, kitty, wezterm.

### Config file

`$MOTH_CONFIG`, else `$XDG_CONFIG_HOME/moth/config.toml`, else `~/.config/moth/config.toml`. It is optional; every key has a default. A config file that can't be read, has unknown keys or bad values stops moth with an error naming the key. Env vars (`MOTH_DIR`, `MOTH_EDITOR`, `MOTH_OPENER`) override it.

```toml
notes_dir = "~/notes"     # default ~/.local/share/moth
editor = "hx"             # default $VISUAL, $EDITOR, vi
opener = "auto"           # auto, exec, rex-split, rex-float
layout = "sidebar"        # sidebar or full
sidebar_preview = 2       # lines of each note shown under its title in the sidebar, 0–5
sidebar_position = "left" # left or right
note_padding = 4          # blank columns on each side of the note, 0–8; any padding adds a blank top row

[rex]
split = "right"           # right, left, above, below
ratio = 50                # split pane size in percent, 1–99
float = [0.15, 0.1, 0.7, 0.8]   # floating pane x, y, width, height as fractions of the window

[theme]                   # every slot optional: "#rrggbb", "#rgb", "0"–"255" or a name like "bright-black"
bar_fg = "…"              # bottom bar text (default: terminal text colour)
bar_bg = "…"              # bottom bar background (bright black)
hints = "…"               # key hints on the bar (white)
accent = "…"              # headings, current note in the sidebar (blue; level 1 headings bright blue)
link = "…"                # links (cyan)
match = "…"               # picker matches (magenta)
error = "…"               # errors on the bar (red)
cursor_bg = "…"           # cursor line, selected picker row, focused sidebar entry (grey 237)
code_bg = "…"             # inline code and code blocks (grey 236)
muted = "…"               # previews, ages, separators, borders, markers, finished todos (faint text)
```

**Theming:** the defaults are ANSI colours, so moth follows the terminal's own palette without any config; only the subtle greys (cursor line, code, separators) are fixed 256-colour shades. A theme sets colours only; bold, italic, underline and strikethrough stay as they are. Hex colours are reduced to what the terminal can show.

### Global keybindings

| Key | Action | Status |
|---|---|---|
| `]n` / `[n` | next / previous note (wraps around) | done |
| `j` / `k`, `g` / `G` | move the cursor, first / last line | done |
| `e` | edit the current note in the external editor | done |
| todo keys | see the table above | done |
| `n` | new note (opens the editor) | done |
| `q`, `ctrl+c` | quit | done |
| `gt` / `gT`, `<space>n` | alternatives for switching / new note | maybe |
| `<space><space>` / `<space>f` | fuzzy note picker (see below) | done |
| `<space>t` | turn the current line into a todo | done |
| `<space>s` | toggle the notes sidebar | done |
| `ctrl+h` / `ctrl+l` | focus the notes sidebar / the note (swapped with the sidebar on the right) | done |
| `<space>t` in a visual selection | turn several lines into todos | maybe |

### Command line

`:` opens a vim-style command line on the status row (`enter` runs, `esc` cancels, `backspace` on an empty line cancels). Messages and errors are shown on the status row until the next key press.

| Command | Action | Status |
|---|---|---|
| `:q`, `:quit` | quit | done |
| `:new` | new note, same as `n` | done |
| `:delete`, `:del` | delete the current note after a y/n confirmation | done |

### Layout

A status line across the bottom shows the note title and position (e.g. `3/12`) and key hints. Above it, either:

- **Sidebar** (`layout = "sidebar"`, the default): the notes list on the left, a `│` border, the note on the right; `sidebar_position = "right"` swaps the sides, and the focus keys swap with them so they keep pointing at the list. The list takes a quarter of the window, kept between 20 and 36 columns, and hides itself in windows narrower than 70 columns.
- **Full** (`layout = "full"`): one note full screen, as in Antinote.

`<space>s` toggles the sidebar while moth runs (not saved).

The note has `note_padding` blank columns on each side (default 4), shrinking in narrow windows so the text keeps at least 20 columns. Any padding also adds a blank row above the note and the list (in windows of 8 rows or more).

The notes list shows each note's title (cut off with `…`), its todo progress (`1/3`) when it has todos, and its age, in the same order as everywhere else (last modified first). Under the title come the note's first `sidebar_preview` lines (default 2) in faint text, lined up with the title, and a subtle `─` separator between notes (only with previews on):
- the lines after the title, skipping blank lines, rules and code fences; cut off with `…`, never wrapped
- as plain text: markdown markers hidden, bullets as `•`, quotes as `│`, todos as `☐`/`☑`, nested items not indented, code lines as written
- every entry has the same height (a short note leaves its rows empty), and if the window is too short for one whole entry, only titles are shown, without separators

The current note is bold, and its whole entry is highlighted while the list has focus. The list scrolls a whole entry at a time to keep it in view and follows changes on disk.

Focus is on the note or on the list:

| Key | Action |
|---|---|
| `ctrl+h` (`ctrl+l` with the list on the right) | focus the notes list |
| `ctrl+l` (`ctrl+h`), and in the list `enter` / `esc` / `l` (`h`) | focus the note |
| `j` / `k`, `g` / `G` (list) | select a note; the note side shows it straight away |
| `n`, `e`, `dd` (list) | new note, edit the selected note, delete it (y/n) |

`]n`/`[n`, the picker, `:` and `q` work with either focus. Todo keys only work with the note focused. While the list has focus the note is fully styled, with no raw cursor line.

### Note picker

`<space><space>` or `<space>f` opens a centred pop-up over the note: a search field, then the notes with their age (`5m`, `3h`, `2d`, `4w`, then the date).

- Typing filters by fuzzy-matching note titles; matched letters are highlighted. Best matches come first; equal matches keep the newest first. With an empty query, all notes are listed and the current note is selected.
- `ctrl+j` / `ctrl+n` / `down` and `ctrl+k` / `ctrl+p` / `up` move the selection (wrapping around). `j` / `k` are typed into the search field, as in fzf.
- `enter` opens the selected note; `esc`, or `backspace` on an empty query, closes the picker.

## Code layout

```
main.go
internal/
  store/    # Note type, List/Load/Save/SaveIfUnchanged/Create/Delete, atomic writes (no UI code)
  todo/     # parse task lines; toggle/add/rename/move/delete/convert without touching the rest of the file
  opener/   # Opener interface, ExecOpener, RexOpener, choosing one (auto)
  markdown/ # classifies note lines (headings, lists, quotes, code blocks …) and splits inline markup into spans (no styling)
  ui/       # Bubble Tea app: ui.go (model, keys), todos.go (todo actions, input), view.go (wrapping, rendering), markdown.go (styling), picker.go (note picker), sidebar.go (notes list), changes.go (folder changes)
  watch/    # watches the notes folder and batches events into change signals (no UI code)
  config/   # config file plus env vars: notes folder, editor, opener, layout, Rex pane settings
```

The main idea: `store` and `todo` have no UI code and are unit tested. The UI only translates key presses into these operations and draws the result.

## Milestones

### 1. Store and navigation (done)
- [x] `git init`, basic project setup
- [x] `store`: list, load and save notes in the notes folder; atomic writes
- [x] Read-only TUI: show a note, switch with `]n` / `[n`, status line

### 2. External editor (done)
- [x] Editor lookup (`MOTH_EDITOR` / `$VISUAL` / `$EDITOR` / `vi`)
- [x] `Opener` interface and `ExecOpener`
- [x] `e` opens the current note at the top visible line (the cursor line since milestone 3), `n` creates a new note and opens it
- [x] Re-read the notes after the editor exits; discard new notes left empty
- [x] `:` command line with `:q`, `:new`, `:delete` (with confirmation)
- [x] Messages and errors on the status line

### 3. Todos (done)
- [x] `todo` package: parse, toggle, add, rename, move, delete, convert (only the changed lines are rewritten)
- [x] Line cursor in every note, with the todo keys above
- [x] Single-line input (Bubbles textinput) for adding and renaming
- [x] `☐`/`☑` display; finished items crossed out and dimmed
- [x] `<space>t` turns the current line into a todo
- [x] Don't overwrite changes made on disk (reload instead)

### 4. Navigation and polish (done)
- [x] Fuzzy note picker
- [x] Markdown styling per line (instead of Glamour), with the cursor line raw
- [x] Config file (notes folder, editor, opener, Rex pane settings); keymap overrides still open
- [x] Watch the notes folder with fsnotify so outside edits show up live

### 5. Terminal integrations
- [x] `RexOpener`: split pane and floating pane
- [x] `auto` opener detection
- [ ] Possibly tmux / zellij / kitty / wezterm openers

### 6. Releases (done)
- [x] `moth --version`, set by GoReleaser through ldflags, with Go's build info as a fallback
- [x] `just release X.Y.Z` tags and pushes; a GitHub Actions workflow runs GoReleaser
- [x] macOS only (arm64 and amd64), signed and notarized, installed with `brew install stefankn/tap/moth` (a cask, no formula)
- [x] MIT license
- [ ] First release, 0.1.0 (needs the tap token and signing secrets on the repo)

## Open questions

- Keymap overrides in the config file?
- Quick-capture mode (a one-line input that adds a todo without opening a note)?
- Picker: also search note text, and create a new note from the query when nothing matches?
- Antinote-style trigger keywords (e.g. a first line of `todo` turns the note into a list)?
