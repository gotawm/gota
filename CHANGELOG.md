# Changelog

All notable changes to Gota will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Gota is currently in early development. No stable release is available.

## [Unreleased]

### Added

- Initial project documentation covering architecture, development guidelines,
  release milestones, contributions, community conduct, and security reporting.
- Initial build and continuous integration configuration for Go development.
- A backend-independent, single-use session contract with typed lifecycle events,
  initial configure responses, a deterministic fake and a pure Go compositor boundary.
- Native contract validation through the existing wlroots experiment, with bounded
  callback buffering and lifecycle/error/cancellation regression tests.
- ADR 0002 documenting backend ownership, event delivery and shutdown semantics.

<!-- Record completed, user-relevant changes here under Added, Changed,
Deprecated, Removed, Fixed, or Security. Do not record planned features as
implemented. When releasing, move verified entries into a dated version section,
add its comparison link, and start a new Unreleased section. -->

[Unreleased]: https://github.com/gotawm/gota/commits/main/
