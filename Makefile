.DEFAULT_GOAL := help

BINARY      := ospaman
BIN_DIR     := ./bin
DIST_DIR    := ./dist
PKG         := ./cmd/ospaman
VERSION_MOD := github.com/ggthedev/ospaman/internal/version

VERSION     ?= $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//' | grep . || tr -d '[:space:]' < VERSION 2>/dev/null || echo "0.1.0")
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE  ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS     := -s -w -X '$(VERSION_MOD).Version=$(VERSION)' -X '$(VERSION_MOD).Commit=$(COMMIT)' -X '$(VERSION_MOD).BuildDate=$(BUILD_DATE)'

.PHONY: help version build build-all run audit test coverage lint fmt fmt-check vuln notices pkg-dry pkg demo-image demo test-scripts docs doc-gen smoke smoke-docker check pr-draft release-dry hooks install clean

help: ## Show available make targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-14s\033[0m %s\n", $$1, $$2}'

version: ## Print resolved SemVer, commit, and build date
	@echo "version=$(VERSION) commit=$(COMMIT) date=$(BUILD_DATE)"

build: ## Build binary for current OS/arch into ./bin/ospaman
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(PKG)

build-all: ## Cross-compile macOS & Linux (amd64/arm64) binaries + SHA256SUMS into ./dist/
	@mkdir -p $(DIST_DIR)
	@for target in "darwin/amd64" "darwin/arm64" "linux/amd64" "linux/arm64"; do \
		os="$${target%/*}"; arch="$${target#*/}"; \
		out="$(DIST_DIR)/$(BINARY)-v$(VERSION)-$${os}-$${arch}"; \
		echo "Building $$out..."; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o "$$out" $(PKG) || exit 1; \
	done
	@cp -f LICENSE NOTICE THIRD_PARTY_NOTICES.md $(DIST_DIR)/
	@cd $(DIST_DIR) && (shasum -a 256 $(BINARY)-* 2>/dev/null || sha256sum $(BINARY)-*) > SHA256SUMS

run: build ## Build and launch the interactive TUI
	$(BIN_DIR)/$(BINARY)

audit: build ## Run non-interactive PATH audit report
	$(BIN_DIR)/$(BINARY) --audit

test: ## Run Go unit tests with race detector
	go test -race ./...

coverage: ## Generate coverage.out and print function summary
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 15

lint: ## Run go vet static analysis
	go vet ./...

fmt: ## Format all Go files with gofmt
	gofmt -w .

fmt-check: ## Fail if any Go file is not gofmt-formatted (does not modify files)
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed for:"; echo "$$out"; exit 1; fi

pkg-dry: build-all ## Rehearse the macOS installer package unsigned (needs macOS; cannot be notarized)
	@VERSION=$(VERSION) DIST=$(DIST_DIR) ./scripts/build-pkg.sh build --unsigned

pkg: build-all ## Build, notarize and verify the signed macOS installer (see scripts/build-pkg.sh for the environment)
	@VERSION=$(VERSION) DIST=$(DIST_DIR) ./scripts/build-pkg.sh all

demo-image: ## Build the throwaway Linux image used to record the README demo (needs Docker)
	@arch="$$(docker version -f '{{.Server.Arch}}')"; ctx="$$(mktemp -d)"; \
	GOOS=linux GOARCH="$$arch" CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o "$$ctx/ospaman" $(PKG) && \
	cp docs/demo/Dockerfile docs/demo/run.sh "$$ctx/" && \
	docker build -q -t ospaman-demo "$$ctx" >/dev/null && echo "built image ospaman-demo ($$arch)"; \
	rc=$$?; rm -rf "$$ctx"; exit $$rc

demo: demo-image ## Render docs/demo/demo.gif from docs/demo/demo.tape (needs Docker and vhs)
	@command -v vhs >/dev/null || { echo "demo: vhs is not installed (brew install vhs)" >&2; exit 1; }
	@vhs docs/demo/demo.tape

notices: ## Regenerate THIRD_PARTY_NOTICES.md from the modules compiled into the binary
	@./scripts/gen-notices.sh

vuln: ## Scan for known vulnerabilities with govulncheck
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

docs: ## Verify Go package docs and CLI help output
	@for pkg in $$(go list ./internal/...); do go doc "$$pkg" >/dev/null || exit 1; done; echo "Go package docs OK"
	@$(MAKE) -s build && $(BIN_DIR)/$(BINARY) --help >/dev/null 2>&1 && echo "CLI help OK"

doc-gen: build ## Generate CLI & package API reference into docs/generated/
	@mkdir -p docs/generated
	@echo "# CLI Reference\n\n\`\`\`" > docs/generated/cli.md
	@$(BIN_DIR)/$(BINARY) --help >> docs/generated/cli.md 2>&1 || true
	@echo "\`\`\`" >> docs/generated/cli.md
	@echo "# Go Package Reference\n" > docs/generated/packages.md
	@for pkg in $$(go list ./internal/...); do \
		echo "## $$pkg\n\n\`\`\`go" >> docs/generated/packages.md; \
		go doc "$$pkg" >> docs/generated/packages.md; \
		echo "\`\`\`\n" >> docs/generated/packages.md; \
	done
	@echo "Generated docs/generated/cli.md and docs/generated/packages.md"

test-scripts: ## Test the release helper scripts (the certificate import test needs macOS)
	@./scripts/test-import-p12.sh

smoke: build ## Run CLI smoke tests against built binary (override with BIN=...)
	@./scripts/smoke-test.sh "$${BIN:-$(BIN_DIR)/$(BINARY)}"

smoke-docker: build-all ## Run Linux smoke & curl-install tests inside Docker container
	@./scripts/smoke-docker.sh $(DIST_DIR)

check: fmt-check lint test test-scripts docs smoke ## Run full CI verification gate (fmt-check, lint, test, test-scripts, docs, smoke)

pr-draft: ## PR/MR body from the branch's commits (into develop; on develop, into main). Override: BASE=<branch>
	@./scripts/gen-pr.sh $(BASE)

release-dry: ## Preview next SemVer bump and release notes from commits
	@./scripts/semver.sh --dry-run
	@./scripts/gen-pr.sh main

hooks: ## Install local git commit-msg hook for Conventional Commits
	@./scripts/install-hooks.sh

install: build ## Install ospaman into GOPATH/bin or /usr/local/bin
	@install_dir="$$(go env GOPATH)/bin"; \
	mkdir -p "$$install_dir"; \
	cp $(BIN_DIR)/$(BINARY) "$$install_dir/$(BINARY)"; \
	echo "Installed to $$install_dir/$(BINARY)"

clean: ## Remove build artifacts and coverage files
	rm -rf $(BIN_DIR) $(DIST_DIR) coverage.out coverage.html
