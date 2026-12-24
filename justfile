# justfile for go-dws project
# Run with: just <command>
# List all commands: just --list

# Default recipe - show available commands
default:
    @just --list

# Build the dwscript CLI binary
build:
    go build -o bin/dwscript ./cmd/dwscript

# Format all Go code
fmt:
    go fmt ./...
    goimports -w .

# Check if code is formatted (for CI)
check-fmt:
    #!/usr/bin/env sh
    test -z "$(gofmt -l .)" || (echo "Files need formatting:" && gofmt -l . && exit 1)

# Run linter (golangci-lint)
lint:
    golangci-lint run

# Fix linter issues automatically where possible
lint-fix:
    golangci-lint run --fix

# Run all tests
test:
    go test ./...

# Run tests with coverage
test-coverage:
    go test -coverprofile=coverage.out ./...
    go tool cover -html=coverage.out -o coverage.html

# Run tests with verbose output
test-verbose:
    go test -v ./...

# Run unit tests with race detection (for CI)
test-unit:
    go test -v -race ./...

# Check registered suites, source files, pass counts and individual interpreter passes
fixture-check:
    go test ./internal/interp -run TestDWScriptFixtures

# Refresh the count, pass and source baselines and TEST_STATUS.md from the same run
fixture-update:
    FIXTURE_UPDATE_BASELINE=1 go test ./internal/interp -run TestDWScriptFixtures

# Print the ground-truth per-category compatibility report (CLI-based, does not skip anything)
fixture-report *ARGS: build
    go run ./cmd/fixture-report --build=false {{ARGS}}

# Clean build artifacts
clean:
    rm -rf bin/
    rm -f coverage.out coverage.html

# Tidy dependencies
tidy:
    go mod tidy

# Check if go.mod and go.sum are tidy (for CI)
check-tidy:
    @echo "Checking if go.mod is tidy..."
    @go mod tidy
    @git diff --exit-code go.mod go.sum || (echo "go.mod or go.sum needs tidying. Run 'go mod tidy' and commit the changes." && exit 1)
    @echo "go.mod and go.sum are tidy!"

# Install development tools
# golangci-lint is installed via `go install` (verified through the Go module
# checksum database) because the release-asset installer failed checksum
# verification for multiple versions on CI runners (2026-07-04).
# goimports is pinned to x/tools v0.42.0, the last release supporting Go 1.24
# (CI runs Go 1.24 with GOTOOLCHAIN=local; v0.43+ require newer Go).
install-tools:
    go install golang.org/x/tools/cmd/goimports@v0.42.0
    go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.1

# Install development dependencies (formatters and linters) - alias for install-tools
setup-deps: install-tools

# Run the CLI with help
help:
    ./bin/dwscript --help

# Full development setup
setup: tidy install-tools

# Quick development cycle: format, lint, test, build
dev: fmt lint test build

# CI pipeline: format check, lint, test with coverage
ci: lint test-coverage

# Run lexer on a test file
lex file="testdata/hello.dws":
    ./bin/dwscript lex {{file}}

# Run parser on a test file  
parse file="testdata/hello.dws":
    ./bin/dwscript parse {{file}}

# Run interpreter on a test file (Stage 3+)
run file="testdata/hello.dws":
    ./bin/dwscript run {{file}}

# === WebAssembly Build Targets (Stage 10.15) ===

# Build WASM binary (modes: monolithic, modular, hybrid)
wasm mode="monolithic":
    @echo "Building WASM ({{mode}} mode)..."
    @./build/wasm/build.sh {{mode}}

# Build WASM binary with optimization
wasm-opt mode="monolithic":
    @echo "Building optimized WASM ({{mode}} mode)..."
    @OPTIMIZE=true ./build/wasm/build.sh {{mode}}

# Test WASM build (compile only, no execution)
wasm-test:
    @echo "Testing WASM build..."
    @GOOS=js GOARCH=wasm go build -o /tmp/dwscript-test.wasm ./cmd/dwscript-wasm
    @echo "✓ WASM compiles successfully"
    @rm /tmp/dwscript-test.wasm

# Run the js/wasm-tagged Go tests under Node (needs node on PATH)
wasm-test-unit:
    @echo "Running js/wasm Go tests under Node..."
    @GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./pkg/wasm/... ./pkg/platform/wasm/...

# Node smoke test of the JavaScript-facing API (custom filesystem contract)
wasm-smoke:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Building WASM for the Node smoke test..."
    WASM=$(mktemp -t dwscript-smoke-XXXXXX.wasm)
    trap 'rm -f "$WASM"' EXIT
    GOOS=js GOARCH=wasm go build -o "$WASM" ./cmd/dwscript-wasm
    node build/wasm/smoke-fs.mjs "$WASM" "$(go env GOROOT)/lib/wasm/wasm_exec.js"

# Optimize existing WASM binary
wasm-optimize file="build/wasm/dist/dwscript.wasm":
    @echo "Optimizing WASM binary..."
    @./build/wasm/optimize.sh {{file}}

# Clean WASM build artifacts
wasm-clean:
    @echo "Cleaning WASM build artifacts..."
    @rm -rf build/wasm/dist
    @echo "✓ Clean complete"

# Show WASM binary size
wasm-size file="build/wasm/dist/dwscript.wasm":
    #!/usr/bin/env bash
    set -e
    if [ -f {{file}} ]; then
        SIZE=$(stat -f%z {{file}} 2>/dev/null || stat -c%s {{file}})
        SIZE_MB=$(echo "scale=2; $SIZE / 1048576" | bc)
        echo "WASM binary size: $SIZE_MB MB ($SIZE bytes)"
    else
        echo "Error: WASM binary not found at {{file}}"
        echo "Run 'just wasm' first"
        exit 1
    fi

# Full WASM build pipeline (build, optimize, show size)
wasm-all mode="monolithic": (wasm mode) (wasm-optimize "build/wasm/dist/dwscript.wasm") (wasm-size "build/wasm/dist/dwscript.wasm")
fix:
    just lint-fix
    just fmt
