# Changelog

All notable changes to Gota will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Gota is currently in early development. No stable release is available.

## [Unreleased]

### Added

- A session-owned Go registry for xdg toplevel lifecycle state, including remapping
  under the same ID and cleanup on backend failure or cancellation.
- A controlled Wayland client test that renders two independent toplevels and
  remaps the surviving one through the integrated executable.

- Initial project documentation covering architecture, development guidelines,
  release milestones, contributions, community conduct, and security reporting.
- Initial build and continuous integration configuration for Go development.
- A backend-independent, single-use session contract with typed lifecycle events,
  initial configure responses, a deterministic fake and a pure Go compositor boundary.
- Native contract validation through the existing wlroots experiment, with bounded
  callback buffering and lifecycle/error/cancellation regression tests.
- ADR 0002 documenting backend ownership, event delivery and shutdown semantics.
- Explicit `gota --nested` startup through the Go compositor and backend contract,
  with child socket announcement, native foot rendering and SIGINT/SIGTERM shutdown.
- Help/version and argument validation without native session initialization,
  clear errors in builds without native support, and executable-level integration tests.
- Native startup-cancellation and disposable-host-loss checks, including socket
  and lock cleanup without disturbing the active desktop session.

### Changed

- `make native-build` builds functional `bin/gota` plus the retained POC. The
  dependency-free `make build` now writes `bin/gota-cli`, preserving native builds.
- The native bridge and owner loop live in `internal/backend/wlroots`; the
  experimental package delegates to this single implementation.

<!-- Record completed, user-relevant changes here under Added, Changed,
Deprecated, Removed, Fixed, or Security. Do not record planned features as
implemented. When releasing, move verified entries into a dated version section,
add its comparison link, and start a new Unreleased section. -->

[Unreleased]: https://github.com/gotawm/gota/commits/main/
