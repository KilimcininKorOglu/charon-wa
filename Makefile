.PHONY: build build-api build-worker build-linux build-windows build-darwin build-all goreleaser licenses clean run dev dev-build fmt vet test lint check-zig help

BUILD_DIR=bin
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_DATE=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS=-s -w -X 'main.version=$(VERSION)' -X 'main.commit=$(COMMIT)' -X 'main.buildDate=$(BUILD_DATE)'

# Build both binaries for current OS/arch
build: build-api build-worker

build-api:
	@mkdir -p $(BUILD_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon .

build-worker:
	@mkdir -p $(BUILD_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker ./cmd/worker/

# Cross-platform builds (requires zig: brew install zig)
check-zig:
	@which zig > /dev/null 2>&1 || (echo "ERROR: zig is required for cross-compilation. Install with: brew install zig" && exit 1)

build-linux: check-zig
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon_linux_amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker_linux_amd64 ./cmd/worker/
	CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC="zig cc -target aarch64-linux" CXX="zig c++ -target aarch64-linux" go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon_linux_arm64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker_linux_arm64 ./cmd/worker/

build-windows: check-zig
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows" CXX="zig c++ -target x86_64-windows" go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon_windows_amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker_windows_amd64.exe ./cmd/worker/

build-darwin: check-zig
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 CC="zig cc -target x86_64-macos" CXX="zig c++ -target x86_64-macos" go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon_darwin_amd64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker_darwin_amd64 ./cmd/worker/
	CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 CC="zig cc -target aarch64-macos" CXX="zig c++ -target aarch64-macos" go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon_darwin_arm64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker_darwin_arm64 ./cmd/worker/

build-all: build-linux build-windows build-darwin

# Releases build inside goreleaser-cross, which carries a C compiler for every
# target. GOTOOLCHAIN=auto makes Go download the go.mod version when the image
# is older. The entrypoint is replaced, because the original one passes
# GITHUB_TOKEN to docker login, which this release does not need.
# The default arguments build everything and publish nothing.
GORELEASER_IMAGE=ghcr.io/goreleaser/goreleaser-cross:v1.27.3-8@sha256:784bb2cfc5178c42b21e8897a34b4703e7cd88548c9d0c3a4eef92544ea916bc
GORELEASER_ARGS ?= release --snapshot --clean

goreleaser:
	docker run --rm -v "$(CURDIR)":/src -w /src \
		-e GITHUB_TOKEN -e GOTOOLCHAIN=auto \
		-e GIT_CONFIG_COUNT=1 -e GIT_CONFIG_KEY_0=safe.directory -e GIT_CONFIG_VALUE_0=/src \
		--entrypoint goreleaser $(GORELEASER_IMAGE) $(GORELEASER_ARGS)

# Collects the license texts of Go and of every module in the released binaries,
# because their licenses require the text beside a binary. The platforms and the
# two binaries use different modules, so the list covers all of them. Fails when
# a component has no license file. Homebrew keeps the license of Go one
# directory above GOROOT. webp-go links prebuilt libwebp archives without their
# license, so LIBWEBP_VERSION must match the version inside webp-go.
LICENSES_FILE=$(BUILD_DIR)/THIRD_PARTY_LICENSES.txt
LIBWEBP_VERSION=1.6.0

licenses:
	@mkdir -p $(BUILD_DIR)
	@set -e; export LC_ALL=C; out=$(LICENSES_FILE); \
	goroot=$$(go env GOROOT); [ -f "$$goroot/LICENSE" ] || goroot=$$goroot/..; \
	mods=$$(for t in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64; do \
		for b in "1 ." "0 ./cmd/worker/"; do \
			CGO_ENABLED=$${b%% *} GOOS=$${t%/*} GOARCH=$${t#*/} go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' "$${b#* }" || exit 1; \
		done || exit 1; \
	done); \
	{ echo "Go standard library $$(go env GOVERSION)|$$goroot"; echo "$$mods" | sort -u; } | \
	while IFS='|' read -r name dir; do \
		[ -n "$$name" ] || continue; \
		files=$$(find "$$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) ! -name '*.go' | sort); \
		[ -n "$$files" ] || { echo "No license file found: $$name" >&2; exit 1; }; \
		printf '%s\n%s\n%s\n\n' "================================================================" "$$name" "================================================================"; \
		echo "$$files" | while read -r f; do cat "$$f"; echo; done; \
	done > $$out.tmp; \
	printf '%s\n%s\n%s\n\n' "================================================================" "libwebp $(LIBWEBP_VERSION)" "================================================================" >> $$out.tmp; \
	for f in COPYING PATENTS; do \
		curl -fsSL --retry 3 "https://raw.githubusercontent.com/webmproject/libwebp/v$(LIBWEBP_VERSION)/$$f" >> $$out.tmp; \
		echo >> $$out.tmp; \
	done; \
	mv $$out.tmp $$out; \
	echo "License texts written: $$out"

clean:
	rm -rf $(BUILD_DIR)
	go clean

run: build
	./$(BUILD_DIR)/charon

# Local development: the host compiles the Linux binaries, the containers only
# run them. DEV_ARCH must match the Docker engine architecture.
DEV_ARCH ?= arm64

# The API links against musl, because the dev containers run on alpine.
dev-build: check-zig
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=linux GOARCH=$(DEV_ARCH) CC="zig cc -target aarch64-linux-musl" CXX="zig c++ -target aarch64-linux-musl" go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/charon_linux_$(DEV_ARCH) .
	CGO_ENABLED=0 GOOS=linux GOARCH=$(DEV_ARCH) go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/worker_linux_$(DEV_ARCH) ./cmd/worker/

# Rebuild on the host, then recreate the containers that run the binaries.
# `restart` would reuse the old container, so a changed environment in
# docker-compose.local.yml or .env.docker would silently not apply.
dev: dev-build
	docker compose -f docker-compose.local.yml up -d --force-recreate api worker

fmt:
	go fmt ./...

vet:
	go vet ./...

test:
	go test ./... -v -count=1

lint: fmt vet

help:
	@echo "Available targets:"
	@echo "  build          - Build both binaries (current OS/arch)"
	@echo "  build-api      - Build API server only"
	@echo "  build-worker   - Build worker only"
	@echo "  build-linux    - Cross-compile for Linux (amd64 + arm64)"
	@echo "  build-windows  - Cross-compile for Windows (amd64)"
	@echo "  build-darwin   - Cross-compile for macOS (amd64 + arm64)"
	@echo "  build-all      - Cross-compile for all platforms"
	@echo "  goreleaser     - Build the release archives in Docker without publishing"
	@echo "  licenses       - Collect the license texts of the linked modules in bin/"
	@echo "  clean          - Remove build artifacts"
	@echo "  run            - Build and run the API server"
	@echo "  dev-build      - Cross-compile the Linux dev binaries on the host"
	@echo "  dev            - dev-build, then restart the api and worker containers"
	@echo "  fmt            - Format code"
	@echo "  vet            - Run go vet"
	@echo "  lint           - Run fmt and vet"
	@echo ""
	@echo "Cross-compilation requires zig: brew install zig"
	@echo "CI releases use goreleaser-cross (no zig needed)."
