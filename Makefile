.PHONY: build-web build test lint lint-go lint-web vet goreleaser-snapshot clean

GO ?= go
NPM ?= npm
BINARY ?= agentcity
WEB_DIR ?= web

build-web:
	cd $(WEB_DIR) && $(NPM) ci && $(NPM) run build
	@rm -rf internal/localserver/webdist
	@mkdir -p internal/localserver/webdist
	@rm -rf internal/localserver/webdist/assets
	@cp -R $(WEB_DIR)/dist/. internal/localserver/webdist/
	@find internal/localserver/webdist -name '*.map' -delete
	@touch internal/localserver/webdist/.gitkeep

build: build-web
	CGO_ENABLED=0 $(GO) build -ldflags "-s -w -X main.version=dev -X main.commit=none -X main.date=unknown -X github.com/fortune710/agentcity/internal/logging.embeddedPostHogToken=$(POSTHOG_PROJECT_TOKEN)" -o $(BINARY) ./cmd/agentcity
	@size=$$(wc -c < $(BINARY)); \
	if [ "$$size" -gt 26214400 ]; then \
		echo "binary exceeds 25MB ($$size bytes)"; exit 1; \
	fi

GO_PACKAGES = $(shell $(GO) list ./... | grep -v /node_modules/)

test:
	$(GO) test -race -count=1 $(GO_PACKAGES)
	cd $(WEB_DIR) && $(NPM) ci && $(NPM) run test -- --run

vet:
	$(GO) vet $(GO_PACKAGES)

lint-go: vet
	golangci-lint run $(GO_PACKAGES)
	@if command -v shellcheck >/dev/null 2>&1; then shellcheck scripts/install.sh; else echo "shellcheck not installed; skip"; fi

lint-web:
	cd $(WEB_DIR) && $(NPM) ci && $(NPM) run lint && $(NPM) run typecheck

lint: lint-go lint-web

goreleaser-snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -f $(BINARY)
	rm -rf dist $(WEB_DIR)/dist internal/localserver/webdist/*
	touch internal/localserver/webdist/.gitkeep
