# SPDX-License-Identifier: GPL-3.0-or-later
# Bootstrap tooling and opt-in native backend experiment.

.DEFAULT_GOAL := help

GO ?= go
GOFMT ?= gofmt
GOFLAGS ?=
BUILD_DIR := bin
BINARY := $(BUILD_DIR)/gota

.PHONY: help require-module fmt fmt-check vet test test-race build run check clean native-build native-check native-test

help: ## List available targets.
	@printf '%s\n' 'Gota development targets:'
	@printf '  %-14s %s\n' \
	  fmt        'Format Go source files' \
	  fmt-check  'Check Go formatting without editing files' \
	  vet        'Run go vet' \
	  test       'Run Go tests' \
	  test-race  'Run Go tests with the race detector (requires CGO and C compiler)' \
	  build      'Build bin/gota' \
	  run        'Run Gota from source (use a nested session during development)' \
	  check      'Check formatting, vet, test and build' \
	  native-build 'Build isolated wlroots 0.20.2 experiment (requires native development files)' \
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
	$(GO) build $(GOFLAGS) -trimpath -o $(BINARY) ./cmd/gota

run: require-module
	$(GO) run $(GOFLAGS) ./cmd/gota $(ARGS)

check: fmt-check vet test build

# Opt-in experiment. Default checks and cmd/gota remain backend-independent.
native-build: require-module
	mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 $(GO) build $(GOFLAGS) -tags wlroots_poc -trimpath -o $(BUILD_DIR)/gota-wlroots-poc ./cmd/gota-wlroots-poc

native-check: require-module
	CGO_ENABLED=1 $(GO) vet $(GOFLAGS) -tags wlroots_poc ./cmd/gota-wlroots-poc ./internal/backend/wlroots/experiment
	GOTA_NATIVE_TEST=0 CGO_ENABLED=1 $(GO) test $(GOFLAGS) -tags wlroots_poc ./internal/backend/wlroots/experiment

native-test: require-module
	GOTA_NATIVE_TEST=1 CGO_ENABLED=1 $(GO) test $(GOFLAGS) -tags wlroots_poc -count=1 -v ./internal/backend/wlroots/experiment

clean:
	rm -rf -- ./bin
