<p align="center">
  <img src="docs/logo.svg" width="128" height="128" alt="moth logo: a moth in a terminal window, with a todo list on one wing and note text on the other">
</p>

<h1 align="center">moth</h1>

<p align="center">A terminal app for markdown notes and todo lists, with vim-style keys.</p>

---

moth keeps your notes as plain markdown files in one folder and gets you between them fast. Todo lists are worked on right in moth: toggle, add, rename, reorder and delete items with a key or two. Writing longer text happens in your own editor (Helix, Neovim, Vim, …), so moth doesn't come with an editor you have to learn. It's inspired by Antinote.

```
 Groceries  1/3 5m │ # Groceries
 ☑ milk            │ ☑ milk
 ☐ bread           │ ☐ bread
 ──────────────────│ ☐ coffee
 Ideas          2h │
 a moth that eats  │
 ──────────────────│
 Work log       3d │
 ☐ ship sidebar    │
 ──────────────────│
 Groceries · 1/3          x toggle  o/O add  r rename  dd del  J/K move  e edit
```

## Features

- **Plain markdown files.** One note is one `.md` file; the first line is its title. No database, no frontmatter, nothing to export. Sync the folder however you like.
- **Todo lists without an editor.** Every note has a line cursor. Toggle (`x`), add (`o`/`O`), rename (`r`), move (`J`/`K`) and delete (`dd`) items, including their nested items. Only the lines you change are rewritten.
- **Your own editor for writing.** `e` opens the note at the cursor line in `$EDITOR`, `n` starts a new note.
- **Quick switching.** A sidebar with every note and a preview of its first lines, `]n`/`[n` to step through notes, and a fuzzy picker on `<space><space>`.
- **Styled markdown.** Headings, lists, quotes, bold, italic, code and clickable links, while the cursor line shows the raw markdown you're about to edit.
- **Live.** Changes made outside moth (another editor, sync, a script) show up straight away, and moth never overwrites them.
- **Rex panes.** In the Rex terminal, the editor opens in a floating or split pane next to moth instead of taking over the screen.

## Install

With [Homebrew](https://brew.sh) on macOS:

```sh
brew install stefankn/tap/moth
```

The [releases](https://github.com/stefankn/moth/releases) also have signed macOS binaries for Apple silicon and Intel. With Go 1.27 or newer:

```sh
go install github.com/stefankn/moth@latest
```

Or from source:

```sh
git clone https://github.com/stefankn/moth
cd moth
go build -o moth .
```

Then run `moth`. Notes are stored in `~/.local/share/moth` unless you configure another folder.

## Keys

### Notes and moving around

| Key | Action |
|---|---|
| `j` / `k`, `g` / `G` | move the cursor, first / last line |
| `]n` / `[n` | next / previous note |
| `<space><space>`, `<space>f` | fuzzy note picker |
| `e` | edit the note in your editor, at the cursor line |
| `n` | new note |
| `<space>s` | show or hide the sidebar |
| `ctrl+h` / `ctrl+l` | focus the sidebar / the note (swapped when the sidebar is on the right) |
| `:` | command line: `:new`, `:delete`, `:q` |
| `q` | quit |

### Todos

| Key | Action |
|---|---|
| `x` / `enter` | toggle done |
| `o` / `O` | add an item below / above |
| `r`, `cc` | rename the item |
| `dd` | delete the item and its nested items |
| `J` / `K` | move the item down / up |
| `<space>t` | turn the current line into a todo |

Todos use the GitHub task syntax, `- [ ] task` and `- [x] done`, shown as `☐` and `☑`.

### In the sidebar

| Key | Action |
|---|---|
| `j` / `k`, `g` / `G` | select a note (it shows on the right straight away) |
| `enter`, `esc`, `l` (`h` when the sidebar is on the right) | back to the note |
| `n`, `e`, `dd` | new note, edit, delete the selected note |

### In the picker

Type to filter, `ctrl+j` / `ctrl+k` (or the arrow keys) to move, `enter` to open, `esc` to close.

## Configuration

moth works without a config file. To change the defaults, create `~/.config/moth/config.toml` (or `$XDG_CONFIG_HOME/moth/config.toml`, or point `$MOTH_CONFIG` at a file):

```toml
notes_dir = "~/notes"     # default ~/.local/share/moth
editor = "hx"             # default $VISUAL, then $EDITOR, then vi
opener = "auto"           # auto, exec, rex-split, rex-float
layout = "sidebar"        # sidebar or full
sidebar_preview = 2       # lines of each note shown in the sidebar, 0–5
sidebar_position = "left" # left or right
note_padding = 4          # blank columns on each side of the note (plus a blank top row), 0–8

[rex]
split = "right"           # right, left, above, below
ratio = 50                # split pane size in percent
float = [0.15, 0.1, 0.7, 0.8]   # floating pane x, y, width, height as fractions of the window

[theme]                   # all optional; see below
bar_bg = "#2a2422"
accent = "blue"
```

Environment variables override the file: `MOTH_DIR` (notes folder), `MOTH_EDITOR` (editor) and `MOTH_OPENER` (how the editor opens).

### Opening the editor

- `exec`: moth pauses and the editor takes over the terminal until you quit it.
- `rex-float` / `rex-split`: in the Rex terminal, the editor opens in a floating or split pane and moth keeps running beside it, updating as you save. Pressing `e` again jumps to the open pane.
- `auto` (default): `rex-float` when moth runs in Rex, `exec` everywhere else.

Editors get the cursor line as `+line file`, or `file:line` for Helix.

### Theme

Out of the box moth uses your terminal's ANSI colours, so it already matches your terminal theme. To set colours yourself, add a `[theme]` section. Each slot takes a hex colour (`"#1e1e2e"` or `"#123"`), an ANSI colour number (`"0"`–`"255"`) or a name (`black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white`, or `bright-` plus one of those). Slots you leave out keep their default.

| Slot | Used for | Default |
|---|---|---|
| `bar_fg`, `bar_bg` | the bottom bar | terminal text colour on bright black |
| `hints` | key hints on the bar | white |
| `accent` | headings, the current note in the sidebar | blue |
| `link` | links | cyan |
| `match` | matched letters in the picker | magenta |
| `error` | errors on the bar | red |
| `cursor_bg` | the cursor line, the selected row in the picker and sidebar | grey `237` |
| `code_bg` | inline code and code blocks | grey `236` |
| `muted` | previews, ages, separators, borders, list markers, finished todos | faint text |

To match a terminal theme, copy its colours from the theme's terminal config, for example:

```toml
[theme]
bar_bg    = "#2a2422"
bar_fg    = "#e6d7c3"
hints     = "#8a7a6a"
accent    = "#e0844a"
cursor_bg = "#3a302b"
muted     = "#7a6a5e"
```

## Development

The [justfile](justfile) has the common commands:

```sh
just demo     # run moth against a scratch folder with sample notes
just check    # gofmt, go vet and all tests: run before committing
just test-one TestMoveItem
just release-check   # build a release snapshot into dist/ (publishes nothing)
just release 0.1.0   # tag v0.1.0 and push it; GitHub Actions publishes the release
```

Plans, decisions and milestones live in [docs/roadmap.md](docs/roadmap.md).

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss) and [Bubbles](https://github.com/charmbracelet/bubbles).
