set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

default: help

# List available recipes.
help:
    @just --list

# Download Go modules, pinned Go tools, and install frontend dependencies.
setup:
    cd backend && go mod download
    go -C backend/tools mod download
    bun install

# Generate Go strict server/models, embedded schemas, and TypeScript API types from openapi/openapi.yaml.
generate-api:
    mkdir -p backend/internal/api/generated backend/api/generated backend/internal/schemas/files
    cp openapi/openapi.yaml backend/api/generated/openapi.yaml
    cp schemas/*.json backend/internal/schemas/files/
    go -C backend/tools tool oapi-codegen -config ../../openapi/oapi-codegen.yaml -o ../internal/api/generated/api.gen.go ../../openapi/openapi.yaml
    bun run generate:api

# Verify generated OpenAPI Go and TypeScript artifacts are up to date.
check-api-generated: generate-api
    git diff --exit-code -- backend/internal/api/generated/api.gen.go backend/internal/schemas/files frontend/src/api/generated/schema.d.ts

# Validate static OpenAPI contract structure and operation invariants.
check-openapi:
    cd backend && go run ./cmd/openapi-check -spec ../openapi/openapi.yaml

# Enforce 100% AI-Native Parity between OpenAPI operations, gforge CLI, and MCP tools.
check-ai-native-parity:
    python3 -B checks/backend/check_ai_native_parity.py

# Enforce 500-line ceiling on non-generated backend Go source files.
check-backend-size:
    python3 -B checks/backend/check_file_size_budget.py

# Run pinned golangci-lint strict static analysis on backend.
lint-backend:
    cd backend && go tool -modfile=tools/go.mod golangci-lint run ./...

# Run Go vet and race-detector unit tests.
test-backend:
    cd backend && go vet ./...
    cd backend && CGO_ENABLED=0 go test -count=1 ./...
    cd backend && go test -race -count=1 ./...

# Run full frontend governance, lint, format, stylelint, unit tests, and build.
check-frontend:
    cd frontend && bun run check:all

# Run Go Studio backend in foreground development mode.
dev-backend port="4173":
    cd backend && go run ./cmd/gforge daemon run --foreground --port {{port}}

# Run React frontend dev server (proxies /api and /mcp to :4173).
dev-web:
    cd frontend && bun run dev

# Build React frontend and sync assets into backend embedded webui directory.
build-web:
    cd frontend && bun run build
    find backend/internal/webui/dist -mindepth 1 ! -name 'index.html' -exec rm -rf {} +
    cp -r frontend/dist/. backend/internal/webui/dist/

# Restore tracked placeholder under backend/internal/webui/dist/.
clean-web-embed:
    find backend/internal/webui/dist -mindepth 1 ! -name 'index.html' -exec rm -rf {} +
    if git rev-parse --is-inside-work-tree >/dev/null 2>&1 && git ls-files --error-unmatch backend/internal/webui/dist/index.html >/dev/null 2>&1; then \
      git checkout -- backend/internal/webui/dist/index.html; \
    fi

# Build static Linux Go binary with embedded React SPA.
build: build-web
    mkdir -p backend/bin
    tag="$(git describe --tags --exact-match 2>/dev/null || true)"; \
    if [ -z "$tag" ]; then \
      short_sha="$(git rev-parse --verify --short HEAD 2>/dev/null || echo dev)"; \
      tag="v0.1.0-dev+${short_sha}"; \
    fi; \
    commit="$(git rev-parse --verify HEAD 2>/dev/null || echo unknown)"; \
    built="$(date -u +%Y-%m-%dT%H:%M:%SZ)"; \
    cd backend && CGO_ENABLED=0 go build -trimpath \
      -ldflags="-s -w -X main.version=${tag} -X main.gitCommit=${commit} -X main.buildTime=${built}" \
      -o bin/gforge ./cmd/gforge

# Cross-compile static Windows amd64 binary with embedded React SPA.
build-windows: build-web
    mkdir -p backend/bin
    cd backend && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/gforge-windows-amd64.exe ./cmd/gforge

# Install gforge static binary into dir (default: ~/.local/bin).
install dir="$HOME/.local/bin": build
    mkdir -p "{{dir}}"
    install -m 0755 backend/bin/gforge "{{dir}}/gforge"
    "{{dir}}/gforge" version

# Full local validation gate.
check: check-openapi check-ai-native-parity check-backend-size lint-backend test-backend check-frontend build build-windows
