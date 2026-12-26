# moth development commands. Run `just` to list them.

version := env("VERSION", "dev")
commit  := `git rev-parse --short HEAD 2>/dev/null || echo none`
date    := `date -u +%Y-%m-%dT%H:%M:%SZ`
ldflags := "-X main.version=" + version + " -X main.commit=" + commit + " -X main.date=" + date

[private]
default:
    @just --list

# Run moth (pass a notes folder to use instead of the default, e.g. `just run /tmp/notes`)
run dir="":
    {{ if dir == "" { "" } else { "MOTH_DIR=" + quote(dir) } }} go run .

# Run moth against a scratch notes folder with a few sample notes
demo:
    #!/bin/sh
    set -eu
    dir="${TMPDIR:-/tmp}/moth-demo"
    if [ ! -d "$dir" ]; then
        mkdir -p "$dir"
        printf '# Groceries\n\n- [ ] milk\n- [x] bread\n  - [ ] sourdough\n- [ ] eggs\n' > "$dir/20260101-090000.md"
        printf '# Ideas\n\nA terminal app for notes and todos.\n\n- [ ] quick capture\n- [ ] fuzzy picker\n' > "$dir/20260101-100000.md"
    fi
    echo "notes: $dir"
    MOTH_DIR="$dir" go run .

# Build the moth binary (override the version with `VERSION=0.1.0 just build`)
build:
    go build -trimpath -ldflags "{{ ldflags }}" -o moth .

# Run the tests (pass extra flags, e.g. `just test -v ./internal/todo`)
test *args="./...":
    go test {{ args }}

# Run tests matching a name, e.g. `just test-one TestMoveItem`
test-one name pkg="./...":
    go test {{ pkg }} -run {{ quote(name) }} -v

# Check formatting and run go vet
lint:
    @test -z "$(gofmt -l .)" || { echo "not gofmt'ed:"; gofmt -l .; exit 1; }
    go vet ./...

# Format all Go files
fmt:
    gofmt -w .

# Lint and test: run before committing
check: lint test

# Run every check CI runs (tidy go.mod, lint, tests with the race detector)
ci:
    go mod tidy -diff
    @just lint
    go test -race ./...

# Tidy go.mod and go.sum
tidy:
    go mod tidy

# Remove the binary, the release build and the demo notes
clean:
    rm -f moth
    rm -rf dist
    rm -rf "${TMPDIR:-/tmp}/moth-demo"

# Check the release config and build a snapshot into dist/ (publishes nothing)
release-check:
    goreleaser check
    goreleaser release --snapshot --clean

# Tag a release and push the tag, which starts the release workflow, e.g. `just release 0.1.0`
[positional-arguments]
release version:
    #!/usr/bin/env bash
    set -euo pipefail
    die() { echo "release: $*" >&2; exit 1; }

    v="${1#v}"
    [[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "invalid version '$1': use X.Y.Z, e.g. 0.1.0"
    tag="v$v"

    branch=$(git rev-parse --abbrev-ref HEAD)
    [[ "$branch" == main ]] || die "on branch '$branch'; releases are tagged from main"
    [[ -z "$(git status --porcelain)" ]] || die "there are uncommitted changes; commit or stash them first"
    git rev-parse -q --verify "refs/tags/$tag" >/dev/null && die "tag $tag already exists"
    git fetch --quiet origin main
    [[ "$(git rev-parse HEAD)" == "$(git rev-parse origin/main)" ]] || die "main differs from origin/main; push or pull first"
    [[ -z "$(git ls-remote --tags origin "refs/tags/$tag")" ]] || die "tag $tag already exists on origin"

    just ci
    goreleaser check

    read -r -p "Tag $tag at $(git rev-parse --short HEAD) and push it to origin? [y/N] " answer
    [[ "$answer" == [yY] ]] || die "cancelled; no tag created"
    git tag -a "$tag" -m "moth $tag"
    git push origin "$tag"
    echo "Pushed $tag. Follow the release at https://github.com/stefankn/moth/actions"
