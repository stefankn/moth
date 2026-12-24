# moth development commands. Run `just` to list them.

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

# Build the moth binary
build:
    go build -o moth .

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

# Tidy go.mod and go.sum
tidy:
    go mod tidy

# Remove the binary and the demo notes
clean:
    rm -f moth
    rm -rf "${TMPDIR:-/tmp}/moth-demo"
