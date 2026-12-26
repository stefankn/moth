# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

moth is a terminal (TUI) app for markdown notes and todo lists, written in Go with Bubble Tea. Decisions, keybindings and milestones live in `docs/roadmap.md`; read it before starting new features and keep it updated when they're done.

## Commands

The `justfile` wraps the common commands. Run `just` to list them; `just check` (gofmt check, vet, tests) is the one to run before committing, and `just demo` runs moth against a scratch folder with sample notes. `just ci` adds `go mod tidy -diff` and the race detector, as the CI workflow does.

Releases: `just release X.Y.Z` checks the repo is a clean, pushed `main`, runs `just ci`, asks, then pushes a `vX.Y.Z` tag. `.github/workflows/release.yml` then runs GoReleaser (`.goreleaser.yaml`): macOS arm64 and amd64 builds, signed and notarized when the `MACOS_*` secrets are set, a GitHub release, and the `moth` cask in `stefankn/homebrew-tap`. `just release-check` builds a snapshot into `dist/` without publishing. The version is set with `-ldflags -X main.version/commit/date` (`moth --version`); without ldflags, `versionString` falls back to Go's embedded build info.

The underlying commands:

```sh
go run .                                   # run against ~/.local/share/moth
MOTH_DIR=/tmp/notes go run .               # run against another notes folder
go build -o moth .                         # binary (ignored by git)
go test ./...                              # all tests
go test ./internal/ui -run TestDeleteConfirmed -v   # a single test
go vet ./... && gofmt -l .                 # lint; gofmt -l must print nothing
```

The editor comes from `MOTH_EDITOR`, then `editor` in the config file, then `$VISUAL`, then `$EDITOR`, then `vi`. `MOTH_OPENER=exec` forces the in-terminal editor even inside Rex. To smoke-test the TUI without a person at the keyboard, run it in a pseudo-terminal and pipe keys in, with `MOTH_EDITOR` set to a script:
`(sleep 1.5; printf 'e'; sleep 1; printf 'q') | MOTH_DIR=... MOTH_EDITOR=./fake.sh script -q out.txt ./moth`

## Architecture

- `internal/store`: notes are `<id>.md` files in a single folder. The ID is a timestamp (`20061224-150405`, with `-2`, `-3`, … added on collision), so renaming a title never renames the file. The title is the first non-empty line with leading `#`s removed, and there is no frontmatter. `List` sorts newest first by file modification time. `Save` writes a temp file and renames it over the original. Keep this package free of UI code.
- `internal/opener`: `Opener.Open(path, line) tea.Cmd` must eventually send `opener.EditorClosedMsg`. `ExecOpener` suspends the TUI with `tea.ExecProcess`. The editor runs as `sh -c '<editor> "$@"' moth <args>`, so editor flags work and paths are never re-split. Helix gets `file:line`; other editors get `+line file`.
  - `RexOpener` (`rex.go`) opens the editor in a Rex split (`rex split`) or floating pane (`rex api call session.new_layer`; the CLI has no float command), then blocks on `rex wait <pane> --json` and refocuses `$REX_BLOCK`. All `rex` calls go through a `Runner` func, which tests replace with a fake. It keeps path → pane under a mutex so a second `Open` of the same note focuses the pane.
  - `Choose` picks the opener from the setting (`auto` = `rex-float` when `TERM_PROGRAM=rex`, `REX_BLOCK` is set and `rex` is on `PATH`), falling back to `ExecOpener` with a status-line note.
- `internal/todo`: pure functions over a note body that address lines by 0-based index into `todo.Lines(body)`, the same indexing as the UI cursor. Internally a body is split into lines, each keeping its own ending, so untouched lines, `\r\n` endings and a missing final newline come back byte for byte. An item's "block" is the item plus the following non-blank lines indented deeper, and `Delete` and `Move` act on whole blocks.
- `internal/ui`: a single value-type `Model` (Bubble Tea's Elm-style model/update/view), split across `ui.go` (state, key dispatch, editor and command line), `todos.go` (todo actions and single-line input), `view.go` (wrapping and rendering), `markdown.go` (line styling), `sidebar.go` (the notes list beside the note) and `picker.go` (the `<space><space>` note picker: fuzzy matching, its keys, and a box drawn over the note with Lip Gloss layers).
  - Keys are dispatched by `mode`: normal, `:` command line, delete confirmation, text input, or picker. Two-key sequences (`]n`, `dd`, `cc`, `<space>t`) use `pending` and the `prefixKeys` set.
  - `cursor` indexes `src` (the note's lines). `rewrap` builds `screen` (wrapped rows, each pointing back to its `src` line; add/rename input rows are inserted here) and calls `ensureVisible` to set `offset`.
  - Every todo change goes through `apply`, which saves with `store.SaveIfUnchanged`. On `ErrConflict` it reloads instead of overwriting.
  - With a Rex opener moth keeps running while notes are edited, so `editing` maps a path to its `editSession` (several can be open), and `editorClosed` finds it by `msg.Path` and stays on the note being shown. `fakeOpener.stayOpen` lets tests close editors themselves.
  - `reload(id, fallback)` re-lists notes after changes on disk and re-selects by ID, keeping the cursor only if the same note stays selected.
  - `changes.go`: `WithChanges` hooks up a `watch.Watcher`. `waitForChange` is a blocking command that turns a signal into `notesChangedMsg`, and it is re-issued after each one (nil when not watching, as in tests). `notesChanged` ignores a change if every note's ID and modification time are already known, which covers moth's own saves, so `apply` must keep `m.notes[m.idx].Modified` up to date. It also adjusts the input, picker and delete confirmation.
  - Sidebar: `sidebar` is the setting, `sidebarShown()` adds the 70-column minimum, `sidebarRight` puts it after the note (`joinSidebar` pads note rows to `noteWidth()` first), `focusKeys()` gives the direction-aware focus keys, and `focusSidebar` sends normal-mode keys to `sidebarKey` (two-key sequences are handled first, in `handleKey`). Everything that wraps or pads the note uses `noteWidth()` (the text width), never `m.width`; `noteArea()` is the note plus its side padding (`notePad()`). `bodyHeight()` already leaves out the status line and the top padding row (`padTop()`). `render` builds note rows, then `padNote`, `joinSidebar` and `topRows`. UI tests start with padding off; `WithPadding` turns it on. Each note is an entry of `entryHeight()` rows (title, `preview` lines from `previewLines` and a separator; just the title with previews off or if a whole entry doesn't fit); `sideTop` counts entries. `rewrap` also scrolls the list (`keepSidebarVisible`), and `render` adds it in front of each row with `joinSidebar`. UI tests start with the sidebar off (`newModel`); `sidebarModel` turns it on without previews, `previewModel` with them.
  - Messages on the status row are cleared by the next key press in normal mode.
- `internal/markdown`: `Parse(lines)` gives one `Line` per source line, so it uses the same indexes as the cursor. Only fenced code blocks carry state across lines. `Spans(text)` splits inline markup, keeping markers as their own spans; joining all span texts gives back the input. Unmatched markup stays plain, `_` doesn't work inside words, and `findClose` skips nested emphasis. Go's `regexp` has no backreferences.
- Rendering: `rewrap` styles every line except the cursor line, which is drawn raw (`showsRaw`). Moving the cursor therefore re-runs `rewrap`, because the raw line can wrap differently. Screen lines other than the cursor line hold pre-styled text, and `renderLine` only adds the cursor highlight. Tests compare `ansi.Strip`ped output.
- `internal/watch`: fsnotify on the notes folder. Events are filtered by `relevant` (`*.md`, not starting with `.`, not a folder, not chmod-only) and batched until 150ms of quiet. Signals go on a channel with room for one, so unreceived signals merge. Its tests use a real temp folder with short timings and generous timeouts.
- Styles: all of them live in the `styles` value `m.st`, built by `newStyles` in `theme.go` from a `config.Theme` (`WithTheme`). Never add package-level style variables, or the theme won't reach them. Use `m.st.mute(base)` instead of `Faint(true)` for muted text, so a theme's `muted` colour applies.
- `internal/config`: `Load` reads the optional TOML file (`$MOTH_CONFIG`, `$XDG_CONFIG_HOME/moth/config.toml` or `~/.config/moth/config.toml`), then applies env vars. Unknown keys and bad values are errors. `[theme]` colours are normalized (names and `#rgb` become an ANSI number or `#rrggbb`), so the UI passes them straight to `lipgloss.Color`. A missing default file is fine, a missing `$MOTH_CONFIG` is not. Its tests clear every env var it reads in `setup`.

## Conventions

- Bubble Tea and Lip Gloss are **v2**, imported from `charm.land/bubbletea/v2` and `charm.land/lipgloss/v2`, not the `github.com/charmbracelet/...` v1 paths. In v2, keys arrive as `tea.KeyPressMsg` (match on `msg.String()`, read typed text from `msg.Text`), `View()` returns a `tea.View`, and the alternate screen is turned on with `v.AltScreen = true`.
- UI tests use a real store in `t.TempDir()` and the `fakeOpener` in `ui_test.go`. That opener writes the file instead of starting an editor and returns `EditorClosedMsg` immediately. The `press` helper types plain strings one rune at a time and sends names like `"enter"`, `"esc"`, `"backspace"`, `"space"` and `"ctrl+c"` as single keys. It runs each returned command synchronously, so a command that sleeps (e.g. a cursor-blink tick) stalls the tests. That's one reason text inputs (made by `newInput`) have cursor blink turned off. `Model.now` can be replaced to make ages in the picker predictable.
- Todo operations must change only the lines they touch and leave the rest of the file exactly as it was; add a case to `TestOtherLinesUntouched` or the per-operation tables when changing `todo`.
- In the pseudo-terminal smoke test, remember that keys typed while the text input is open go into the input (e.g. a trailing `q` won't quit). To test watching, change a note from a background subshell while moth runs. Bubble Tea's renderer redraws only changed cells, so search the captured output for short pieces (e.g. `2/2`), not whole status lines.
- UI tests for outside changes write files with `os.WriteFile` plus `os.Chtimes` to a different time, then send `notesChangedMsg{}` directly.
