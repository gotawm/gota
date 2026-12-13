# AGENTS.md — Gota

## 1. Project identity

- Repository: `https://github.com/gotawm/gota`; Go module: `github.com/gotawm/gota`.
- Gota is an experimental, modular, native Wayland compositor written primarily in Go for Linux.
- Motto: **Simple by default. Powerful by choice.**
- License: `GPL-3.0-or-later`.
- Design goals: ready to use, lightweight, keyboard-first, mouse-friendly, accessible, configurable and extensible.
- Planned desktop experience: optional bar, dock, launcher, notifications, lock screen, graphical settings and first-run wizard. Components must be replaceable.
- Wayland only as a native session. XWayland is a future compatibility feature for X11 clients, not a separate X11 window manager.

## 2. Before making changes

- Read this file, any applicable nested `AGENTS.md`, `README.md`, and relevant existing code, tests and documentation.
- Consult `docs/architecture.md`, `docs/roadmap.md`, `docs/development.md`, `docs/adr/` and `CONTRIBUTING.md` when available. These files may not exist during bootstrap; do not assume their contents.
- Inspect `git status --short`, the build configuration and the actual dependency versions. Preserve unrelated changes.
- Identify the requested issue, milestone and acceptance criteria. Work on one coherent change; do not implement unrelated future features.
- For nontrivial tasks, outline a short plan, then implement and verify it. Record significant architectural decisions as ADRs.
- Treat existing code as evidence of current behavior, not as authorization to ignore approved architecture. Report meaningful conflicts instead of silently changing project direction.

## 3. Current milestone: v0.1.0 — Foundation

The immediate goal is a minimal **real** Wayland compositor, runnable inside an existing Wayland session without replacing the user's desktop.

- Bootstrap the Go module, executable, build tooling, license, tests and basic CI.
- Investigate existing Go bindings and a thin CGO bridge to wlroots; validate a real native integration before committing to a backend API.
- Establish a Wayland display/socket, event loop, backend, renderer, allocator and output as required by the selected wlroots version.
- Support a native `xdg-shell` client: configure, map, render, unmap and destroy; handle resizing and frame callbacks correctly.
- Support basic keyboard and pointer events, seat capabilities and window focus.
- Provide graceful shutdown, actionable errors and documented build/run instructions for nested testing.
- Verify with an actual Wayland client. A mock backend, screenshot or CLI banner alone does not satisfy this milestone.
- Defer production DRM/KMS sessions, advanced layouts, XWayland, full KDL, IPC, desktop shell and graphical onboarding unless explicitly requested for a prerequisite.

## 4. Architecture and repository boundaries

Use a single Go module and a modular monorepo. Create packages only when they have a concrete responsibility; the paths below are a target structure, not a requirement to generate empty directories.

| Path | Responsibility |
| --- | --- |
| `cmd/gota/` | Compositor entry point and process lifecycle |
| `cmd/gotactl/` | Future CLI client |
| `internal/backend/` | Minimal backend contracts and test doubles |
| `internal/backend/wlroots/` | Native integration, CGO, C shims and resource ownership |
| `internal/compositor/` | Event coordination and window-management policy |
| `internal/geometry/`, `internal/window/`, `internal/workspace/` | Pure Go models and state |
| `internal/layout/` | Pure Go layout algorithms and layout-specific state |
| `internal/output/`, `internal/input/`, `internal/keybind/` | Output/input policy and actions |
| `internal/config/`, `internal/ipc/` | Future configuration and control protocol |
| `internal/shell/`, `cmd/gota-*/` | Future optional desktop components |
| `configs/`, `assets/branding/`, `docs/adr/` | Defaults, official branding and design decisions |
| `contrib/`, `packaging/`, `scripts/`, `tests/` | Integration assets, packages, tooling and integration tests |

- Keep Go window-management policy independent of native wlroots types; isolate `import "C"`, native pointers and ABI details within the native backend boundary.
- Pass typed Go events and commands across boundaries. Use stable identifiers rather than exposing raw native pointers to the core.
- Keep layout logic deterministic and testable without a display server. Separate logical coordinates from physical pixels and account for scaling, transforms and reserved areas when relevant.
- Avoid cyclic dependencies, global mutable state, speculative abstractions and unnecessary interfaces. Introduce contracts around real use cases.
- The compositor owns authoritative state. Future bar, dock, launcher and settings processes communicate through documented IPC/Wayland protocols rather than sharing mutable internals.

## 5. Wayland, wlroots and CGO

- Go + a thin CGO layer over wlroots is the preferred approach, not a validated dependency choice. Compare existing bindings, maintenance, ABI coverage, licenses and a working nested proof of concept. Record the selected version and rationale in an ADR.
- Check the actual upstream headers, protocol XML and version-matched TinyWL example before using native APIs. Never invent symbols or assume a binding supports the installed wlroots release.
- Keep C limited to necessary native integration and glue; implement window policy, layouts and configuration in Go.
- Use a single owner for compositor event-loop state and native operations. Pin the owning goroutine with `runtime.LockOSThread` where the native threading model requires it; marshal cross-thread work to the loop and wake it safely.
- Do not let C retain unpinned Go pointers. Use `runtime/cgo.Handle` or C-owned callback context with a documented lifetime; release handles only after native callbacks cannot use them. Never cast a handle integer directly to a Go pointer.
- Document ownership and destruction order for native resources. Remove listeners before destroying their owners; handle partial initialization, repeated teardown and callback lifetime correctly.
- Keep protocol state transitions, input serials, client configure/acknowledge flow and output/frame scheduling correct. Treat client input as untrusted.
- Develop in nested Wayland or headless environments first. Do not overwrite the active `WAYLAND_DISPLAY`, launch as root, change display-manager settings or install system-wide without explicit approval.
- Fedora and Arch Linux are initial target distributions. Test AMD and NVIDIA hardware when available; do not claim compatibility without evidence.

## 6. Long-term product rules

- Planned layouts: `scrolling`, `dwindle`, `floating`, `nerd`, `monocle` and `grid`. Support per-workspace layouts and switching at runtime. Nerd's exact behavior is not finalized; design it before implementation.
- Layouts may own state (e.g., scroll offsets, columns and split trees). Do not force every layout into a stateless rectangle function. Keep floating windows and fullscreen behavior coherent across layout switches.
- Prefer KDL for declarative configuration under XDG paths, with `~/.config/gota/config.kdl` as the default. Validate first, then apply changes atomically; keep the last valid configuration on reload failure.
- Niri-inspired readability is a goal, not a promise of configuration compatibility. A future importer may be evaluated separately.
- Future IPC: versioned, documented protocol over a user-private Unix socket in `$XDG_RUNTIME_DIR`; validate requests, bound resource usage and restrict access. JSON is the initial proposed encoding.
- The first-run wizard should expose layout, bar/dock visibility and placement, default keybindings and configuration locations. Defaults must remain useful without the wizard or optional shell processes.
- GTK4 bindings for Go are a candidate for graphical tools, not a finalized dependency. Avoid Electron and unnecessary heavyweight runtimes.

## 7. Code and dependency standards

- Use idiomatic Go, `gofmt`, clear names, small cohesive packages, explicit error handling and contextual error wrapping. Use `log/slog` where structured logging is useful.
- Use concurrency only when needed. Bound goroutines and channels, document ownership, and ensure cancellation and shutdown do not leak resources.
- Avoid panics, `log.Fatal` and `os.Exit` in library packages for recoverable failures. Return errors to the entry point; keep cleanup effective.
- Prefer the standard library. New dependencies require a concrete purpose, maintenance and license review, and a documented version when relevant. Keep `go.mod` and `go.sum` consistent.
- Use Go and the necessary native C toolchain; use POSIX shell or Bash for small build tasks. Do not introduce another runtime or build system without a justified need.
- Write public code, comments, documentation, CLI messages, issues and commit messages in English. Explain non-obvious invariants rather than restating code.
- Do not add placeholders masquerading as implemented features, disable safety checks to pass builds, or suppress tests to conceal failures.

## 8. Testing and verification

- For Go changes, run `gofmt` on modified files, `go test ./...` and `go vet ./...` when dependencies permit. Run the relevant build target and `go test -race` for applicable Go packages on a supported environment.
- Use repository Makefile targets when they exist. Do not invent targets or claim they ran. If native dependencies are absent, run independent pure Go tests and report the blocked native checks.
- Cover geometry, layout/state transitions, focus, workspace behavior, config validation and IPC parsing with table-driven tests when those components exist.
- Add regression tests for fixed bugs. Test native lifecycle, failed initialization and shutdown; use native diagnostics where applicable because Go's race detector does not prove C-side safety.
- Native integration tests must exercise a real backend/client, preferably in a nested session or a suitable headless test harness. Keep mock tests distinct from real integration tests.
- CI should separate pure Go checks from native builds/integration checks. Document native prerequisites, supported versions and reproducible commands.
- Never report a test as passing unless it was actually executed successfully. Report skipped tests, environment limitations and manual checks still needed.

## 9. Licensing, security and branding

- Preserve the official GPLv3 text in `LICENSE`. Mark new original source files with `SPDX-License-Identifier: GPL-3.0-or-later` using the language's comment syntax where supported.
- Preserve third-party copyright notices and licenses. Do not relabel upstream code or copy code from incompatible or unknown licenses. Track attribution and review GPL compatibility before inclusion.
- Do not commit credentials, private keys, personal paths, user configs or build artifacts. Avoid logging sensitive input, environment data and client contents.
- Keep privileges minimal; do not bypass session permissions or Wayland security boundaries. Require explicit authorization for invasive system changes.
- Preserve the official Gota droplet/tiling logo and primary color `#00ADD8` in `assets/branding/` when present. Do not redesign branding without approval.

## 10. Git and completion rules

- Main branch: `main`. Suggested branches: `feat/`, `fix/`, `docs/`, `refactor/`, `exp/`.
- Use scoped Conventional Commits, e.g. `feat(backend): initialize nested Wayland session`.
- Keep diffs focused and update relevant docs, tests and examples. Use `Closes #<issue>` only when the change satisfies the entire issue and the issue number is verified.
- Do not commit, push, merge, publish releases, close issues or modify GitHub Projects unless explicitly requested. Never force-push or discard unrelated work.
- Before finishing: review the diff, check acceptance criteria, ensure tests/builds are appropriate, and update documentation if behavior changed.
- Final report: summarize changes, list actual verification commands and results, identify blockers or unverified behavior, and note the next logical step if relevant.

## References for native work

- Wayland documentation: https://wayland.freedesktop.org/docs/html/
- wlroots upstream: https://gitlab.freedesktop.org/wlroots/wlroots
- Existing Go bindings to evaluate: https://github.com/swaywm/go-wlroots
- CGO rules: https://pkg.go.dev/cmd/cgo
- Callback handles: https://pkg.go.dev/runtime/cgo
- XDG Base Directory Specification: https://specifications.freedesktop.org/basedir-spec/latest/
