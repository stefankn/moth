# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

moth is a terminal (TUI) app for markdown notes and todo lists, written in Go with Bubble Tea. Decisions, keybindings and milestones live in `docs/roadmap.md`; read it before starting new features and keep it updated when they're done.

## Commands

```sh
go run .                                   # run against ~/.local/share/moth
MOTH_DIR=/tmp/notes go run .               # run against another notes folder
go build -o moth .                         # binary (ignored by git)
go test ./...                              # all tests
go test ./internal/ui -run TestDeleteConfirmed -v   # a single test
go vet ./... && gofmt -l .                 # lint; gofmt -l must print nothing
```

The editor comes from `MOTH_EDITOR`, then `$VISUAL`, then `$EDITOR`, then `vi`. To smoke-test the TUI without a person at the keyboard, run it in a pseudo-terminal and pipe keys in, with `MOTH_EDITOR` set to a script:
`(sleep 1.5; printf 'e'; sleep 1; printf 'q') | MOTH_DIR=... MOTH_EDITOR=./fake.sh script -q out.txt ./moth`

## Architecture

- `internal/store`: notes are `<id>.md` files in a single folder. The ID is a timestamp (`20061224-150405`, with `-2`, `-3`, … added on collision), so renaming a title never renames the file. The title is the first non-empty line with leading `#`s removed, and there is no frontmatter. `List` sorts newest first by file modification time. `Save` writes a temp file and renames it over the original. Keep this package free of UI code.
- `internal/opener`: `Opener.Open(path, line) tea.Cmd` must eventually send `opener.EditorClosedMsg`. `ExecOpener` suspends the TUI with `tea.ExecProcess`. The editor runs as `sh -c '<editor> "$@"' moth <args>`, so editor flags work and paths are never re-split. Helix gets `file:line`; other editors get `+line file`. Openers for other terminals (planned: Rex split or floating panes) go behind the same interface.
- `internal/ui`: a single value-type `Model` (Bubble Tea's Elm-style model/update/view). Keys are dispatched by `mode`: normal, `:` command line, or delete confirmation. Two-key sequences such as `]n` use the `pending` field. The UI holds the `*store.Store` and calls `reload(id, fallback)` after any change on disk, which re-lists notes and re-selects by ID. `rewrap` keeps `srcLine` (screen line → original line number) so `e` can open the editor at the line shown on screen. Messages on the status row are cleared by the next key press in normal mode.
- `internal/config`: only resolves the notes folder (`MOTH_DIR`, with `~` expanded) for now.

## Conventions

- Bubble Tea and Lip Gloss are **v2**, imported from `charm.land/bubbletea/v2` and `charm.land/lipgloss/v2`, not the `github.com/charmbracelet/...` v1 paths. In v2, keys arrive as `tea.KeyPressMsg` (match on `msg.String()`, read typed text from `msg.Text`), `View()` returns a `tea.View`, and the alternate screen is turned on with `v.AltScreen = true`.
- UI tests use a real store in `t.TempDir()` and the `fakeOpener` in `ui_test.go`. That opener writes the file instead of starting an editor and returns `EditorClosedMsg` immediately. The `press` helper types plain strings one rune at a time and sends names like `"enter"`, `"esc"`, `"backspace"` and `"ctrl+c"` as single keys. It also feeds editor-closed messages back into the model.
- Planned todo editing must change only the lines it touches and leave the rest of the file exactly as it was (see the roadmap).
