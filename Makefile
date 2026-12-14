# SPDX-License-Identifier: GPL-3.0-or-later
# Independent Go checks and explicit native compositor builds.

.DEFAULT_GOAL := help

GO ?= go
GOFMT ?= gofmt
GOFLAGS ?=
BUILD_DIR := bin
BINARY := $(BUILD_DIR)/gota-cli
NATIVE_BINARY := $(BUILD_DIR)/gota
NATIVE_TAGS := wlroots,wlroots_poc

.PHONY: help require-module fmt fmt-check vet test test-race build run check clean native-requirements native-build native-check native-test

help: ## List available targets.
	@printf '%s\n' 'Gota development targets:'
	@printf '  %-14s %s\n' \
	  fmt        'Format Go source files' \
	  fmt-check  'Check Go formatting without editing files' \
	  vet        'Run go vet' \
	  test       'Run Go tests' \
	  test-race  'Run Go tests with the race detector (requires CGO and C compiler)' \
	  build      'Build bin/gota-cli without native support or dependencies' \
	  run        'Build and run native bin/gota (ARGS=--nested starts a session)' \
	  check      'Check formatting, vet, test and build' \
	  native-build 'Build native bin/gota and the POC (requires wlroots 0.20.2 development files)' \
	  native-check 'Vet and run native adapter unit tests without opening a display' \
	  native-test 'Run real nested Wayland/client lifecycle tests (requires Wayland session and foot)' \
	  clean      'Remove local bin/ build outputs'

require-module:
	@test -f go.mod || { printf '%s\n' 'Missing go.mod. Initialize the Gota Go module first.' >&2; exit 1; }

# Exclude generated build output, vendored code and Git metadata.
fmt: require-module
	find . -type d \( -name .git -o -name vendor -o -name bin \) -prune -o -type f -name '*.go' -exec $(GOFMT) -w {} +

fmt-check: require-module
	@files=$$(find . -type d \( -name .git -o -name vendor -o -name bin \) -prune -o -type f -name '*.go' -exec $(GOFMT) -l {} +) || exit 1; \
	if [ -n "$$files" ]; then printf 'Run make fmt for:\n%s\n' "$$files" >&2; exit 1; fi

vet: require-module
	$(GO) vet $(GOFLAGS) ./...

test: require-module
	$(GO) test $(GOFLAGS) ./...

test-race: require-module
	CGO_ENABLED=1 $(GO) test $(GOFLAGS) -race ./...

build: require-module
	mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -trimpath -o $(BINARY) ./cmd/gota

run: native-build
	./$(NATIVE_BINARY) $(ARGS)

check: fmt-check vet test build

# Opt-in native code. The default checks and CLI build need no native packages.
native-requirements: require-module
	@test "$$($(GO) env GOOS)" = linux || { printf '%s\n' 'Native Gota requires a Linux build target.' >&2; exit 1; }
	@pkg-config --exact-version=0.20.2 wlroots-0.20 || { printf '%s\n' 'Native Gota requires pkg-config wlroots-0.20 version 0.20.2 and its development dependencies.' >&2; exit 1; }

native-build: native-requirements
	mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 $(GO) build $(GOFLAGS) -tags wlroots -trimpath -o $(NATIVE_BINARY) ./cmd/gota
	CGO_ENABLED=1 $(GO) build $(GOFLAGS) -tags wlroots_poc -trimpath -o $(BUILD_DIR)/gota-wlroots-poc ./cmd/gota-wlroots-poc

native-check: native-requirements
	CGO_ENABLED=1 $(GO) vet $(GOFLAGS) -tags $(NATIVE_TAGS) ./cmd/gota ./cmd/gota-wlroots-poc ./internal/backend/wlroots/...
	GOTA_NATIVE_TEST=0 CGO_ENABLED=1 $(GO) test $(GOFLAGS) -tags $(NATIVE_TAGS) ./cmd/gota ./internal/backend/wlroots/...

# The real-client fixture uses scanner-generated bindings from the installed XML.
CLIENT_BUILD := $(BUILD_DIR)/lifecycle-client
$(CLIENT_BUILD)/client: cmd/gota/testdata/lifecycle-client.c
	mkdir -p $(CLIENT_BUILD)
	wayland-scanner client-header "$$(pkg-config --variable=pkgdatadir wayland-protocols)/stable/xdg-shell/xdg-shell.xml" $(CLIENT_BUILD)/xdg-shell-client-protocol.h
	wayland-scanner private-code "$$(pkg-config --variable=pkgdatadir wayland-protocols)/stable/xdg-shell/xdg-shell.xml" $(CLIENT_BUILD)/xdg-shell-protocol.c
	$(CC) -Wall -Wextra -Wno-unused-parameter -I$(CLIENT_BUILD) -o $@ $< $(CLIENT_BUILD)/xdg-shell-protocol.c $$(pkg-config --cflags --libs wayland-client)

native-test: native-build $(CLIENT_BUILD)/client
	# Packages with legacy tests share socket names; retain in-package concurrency tests.
	GOTA_NATIVE_TEST=1 GOTA_LIFECYCLE_CLIENT="$(abspath $(CLIENT_BUILD)/client)" GOTA_TEST_BINARY="$(abspath $(NATIVE_BINARY))" CGO_ENABLED=1 $(GO) test $(GOFLAGS) -p 1 -tags $(NATIVE_TAGS) -count=1 -v ./cmd/gota ./internal/backend/wlroots/...

clean:
	rm -rf -- ./bin
