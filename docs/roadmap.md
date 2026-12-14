# Gota — Development Roadmap

**Simple by default. Powerful by choice.**

> Status: planned. Gota is in early development. Milestones are scope and quality targets, not release-date commitments. This roadmap does not assert that any functionality has been implemented or tested.

Repository: [gotawm/gota](https://github.com/gotawm/gota) · License: `GPL-3.0-or-later`

## 1. Product direction

Gota aims to provide a native Wayland desktop written primarily in Go, with multiple layouts, straightforward configuration and an optional integrated desktop experience. The compositor should be useful without its graphical tools, while a first-run wizard and sensible defaults make it approachable for new users.

Development proceeds from a real, testable compositor to window management, configuration, desktop integration and finally daily-driver stability. Do not build the shell before the core is reliable. Avoid speculative abstractions and do not expand a milestone without documenting the change.

## 2. Release overview

| Milestone | Name | Main outcome |
| --- | --- | --- |
| v0.1.0 | Foundation | Real nested Wayland compositor and native client interaction |
| v0.2.0 | Window Management | Workspaces, focus, Dwindle, Floating and multiple outputs |
| v0.3.0 | Layout Engine | Scrolling, Nerd, Grid, Monocle and runtime layout switching |
| v0.4.0 | Configuration | KDL, configurable actions, rules, hot reload, IPC and gotactl |
| v0.5.0 | Desktop Integration | XWayland, portals, desktop protocols and session integration |
| v0.6.0 | Gota Shell | Optional bar, dock, launcher, notifications and lock screen |
| v0.7.0 | Ready to Use | First-run wizard, graphical settings and presets |
| v0.8.0 | Performance | Animations, gestures, responsiveness and graphics improvements |
| v0.9.0 | Beta | Packaging, hardware testing, documentation and stability |
| v1.0.0 | First Stable Release | Documented, supported daily-driver experience |

## 3. Current milestone — v0.1.0: Foundation

### Objective

Build a minimal real Wayland compositor in Go that can run nested inside an existing Wayland session, display a native client and accept basic input without disrupting the host desktop.

### Scope and issue order

The titles below align with the initial GitHub Projects tasks. Statuses and issue numbers are tracked in GitHub rather than duplicated here. The order is a suggested dependency sequence; documentation and experiments can overlap where useful.

| Order | Issue / work item | Priority | Area | Suggested size |
| --- | --- | --- | --- | --- |
| 1 | Initialize project structure | High | Infrastructure | S |
| 2 | Create AGENTS.md | High | Docs | S |
| 3 | Investigate wlroots bindings | High | Backend | M |
| 4 | Document initial architecture | Medium | Docs | S |
| 5 | Design backend interface | High | Backend | M |
| 6 | Implement nested Wayland session | High | Backend | L |
| 7 | Implement basic window lifecycle | High | Core | L |
| 8 | Implement keyboard and pointer input | High | Core | L |
| 9 | Verify native lifecycle and graceful shutdown | High | Backend | M |
| 10 | Release v0.1.0 | High | Infrastructure | S |

Items 9 and 10 are proposed verification/release tasks to add if not already covered by existing issues. The initial architecture document is a draft and should be updated after the backend research. Do not finalize the backend contract before testing real native integration.

### Research exit gate

- [x] Compare existing Go bindings with a minimal custom CGO bridge.
- [x] Validate the selected approach against actual wlroots headers and dependencies.
- [x] Demonstrate a real nested native integration, not only a mock or successful Go compilation.
- [x] Review dependency licensing and record the chosen versions and integration approach in an ADR.
- [x] Define the smallest backend contract justified by the experiment.

Evidence and remaining limits are recorded in [ADR 0001](adr/0001-wayland-backend.md).
[ADR 0002](adr/0002-backend-interface.md) records the contract, fake, pure Go
compositor boundary and native adapter validation. The main executable now starts
an explicit nested session through that contract, with real client and shutdown
checks. The Go core tracks multiple toplevels through creation, configure, map,
unmap, remap and destruction. Two-client nested tests cover independent lifetimes.
The next issue is keyboard and pointer input with basic focus. General resizing
and broader release validation remain open.

If the preferred wlroots approach is not viable, document the blocker and evaluate alternatives before proceeding. Do not silently change the project language or promise a backend that cannot be built.

### Release acceptance criteria

- [x] Go module, license, minimal build tooling and basic CI are present.
- [x] A documented build works on the verified Linux development environment with explicit native prerequisites.
- [x] Gota starts inside an existing Wayland session and exposes its own usable Wayland socket.
- [x] At least one real native `xdg-shell` client connects, maps and renders correctly in the tested nested/Pixman scenario (protocol/render evidence; Phase 03 visual review remains manual).
- [ ] Client configure/acknowledge/commit, resizing and frame callbacks work for the supported test scenario.
- [ ] Keyboard and pointer events reach the client and focus behaves correctly for the supported scenario.
- [ ] Client unmap, destruction, reconnect/relaunch and compositor shutdown do not leave invalid state or obvious resource leaks in tested scenarios.
- [x] Partial initialization failures and normal shutdown produce actionable diagnostics and clean up resources in tested cases.
- [x] Pure Go tests and applicable native integration checks are executed and documented separately.
- [x] README and development instructions clearly identify the release as experimental and document known limitations.

### Explicit non-goals

Production DRM/KMS sessions, advanced layouts, multi-monitor policy, XWayland, full KDL parsing, configurable keybindings, IPC, desktop shell, GUI onboarding, advanced animations and distribution packages are not required for v0.1.0. A minimal internal placement/focus policy is allowed when required for the native client demonstration.

## 4. v0.2.0 — Window Management

**Objective:** turn the prototype into a usable window-management core in a test environment.

- [ ] Implement Dwindle and Floating layouts.
- [ ] Implement workspace management and navigation.
- [ ] Add focus history, window movement/resizing and basic fullscreen behavior.
- [ ] Support multiple outputs, logical geometry and initial output removal behavior.
- [ ] Add basic internal actions and regression tests for state transitions.

**Exit gate:** multiple real client windows can be opened, focused, moved, resized, closed and arranged predictably across workspaces and supported test outputs. Floating and tiled states remain coherent. Physical multi-monitor support depends on the backend and session integration and must not be claimed based only on nested outputs.

## 5. v0.3.0 — Layout Engine

**Objective:** establish Gota's multi-layout identity.

- [ ] Implement Scrolling with columns, viewport navigation and adjustable widths.
- [ ] Design Nerd layout and record an ADR covering application roles, placement, overflow and fallback behavior.
- [ ] Implement the accepted Nerd design.
- [ ] Implement Grid and Monocle.
- [ ] Add per-workspace layout selection and dynamic switching.
- [ ] Test window constraints, layout state preservation, focus navigation and edge cases.

**Exit gate:** all six planned layouts are usable in supported scenarios, with deterministic tests and no native backend dependency in the layout algorithms. If Nerd's design is not settled, explicitly revise the milestone rather than presenting a placeholder as complete.

## 6. v0.4.0 — Configuration

**Objective:** make Gota configurable and scriptable.

- [ ] Select a maintained KDL parser and document the schema and supported syntax.
- [ ] Implement built-in defaults, XDG paths and actionable validation diagnostics.
- [ ] Implement keybindings, actions and application/window rules.
- [ ] Implement safe configuration reload with last-known-good behavior.
- [ ] Implement a versioned, documented user-private IPC protocol and `gotactl`.
- [ ] Provide default configuration, examples and keybinding documentation.

**Exit gate:** users can change supported settings without restarting the session, invalid reloads do not corrupt working state, and external clients can safely query/control documented functions. Niri configuration compatibility is not a release requirement; an importer may be considered separately.

## 7. v0.5.0 — Desktop Integration

**Objective:** establish the infrastructure for a usable standalone Linux desktop.

- [ ] Implement and test a direct Wayland session using DRM/KMS and libinput where applicable.
- [ ] Integrate XWayland for legacy X11 applications.
- [ ] Evaluate and implement required desktop protocols, including panel and secure session-lock support.
- [ ] Establish session lifecycle, environment and desktop-entry integration.
- [ ] Integrate appropriate XDG portals for screenshots, screen sharing and desktop interactions.
- [ ] Test input, output hotplug and mixed client scenarios on verified environments.

**Exit gate:** Gota can start a documented standalone session on at least one verified target configuration and support the desktop integration needed by the subsequent shell milestone. Screen sharing and locking must meet their permission/security requirements before being advertised. This does not imply universal hardware support.

## 8. v0.6.0 — Gota Shell

**Objective:** offer an optional collection of desktop components without making the compositor monolithic.

- [ ] Select and validate a GUI toolkit for the official tools.
- [ ] Implement `gota-bar` and `gota-dock`, with configurable position and visibility.
- [ ] Implement `gota-launcher` and `gota-notify`.
- [ ] Implement `gota-lock` using a validated secure locking mechanism.
- [ ] Document supported third-party alternatives and component lifecycle.

**Exit gate:** optional shell processes can be enabled, disabled or replaced without destabilizing the compositor. Locking is genuinely secure; a full-screen overlay is not sufficient. Core functions remain usable without the shell.

## 9. v0.7.0 — Ready to Use

**Objective:** make Gota approachable to users who have never configured a tiling compositor.

- [ ] Implement `gota-welcome` with layout selection, bar/dock options, appearance and default keybinding help.
- [ ] Implement `gota-settings` for common persistent settings.
- [ ] Provide usable default applications/actions and starter configuration presets.
- [ ] Explain configuration locations and manual customization in the wizard.
- [ ] Verify first launch with a clean user profile and recovery from invalid settings.

**Exit gate:** a new user can complete essential setup, launch applications and discover navigation shortcuts without editing a configuration file. Skipping the wizard still leaves a usable default session. The GUI and hand-edited KDL remain consistent.

## 10. v0.8.0 — Performance

**Objective:** improve responsiveness and polish using measurements rather than unsupported performance claims.

- [ ] Establish repeatable performance baselines on available hardware.
- [ ] Add configurable animations and touchpad gestures.
- [ ] Improve rendering, damage handling, frame pacing and idle behavior where measured.
- [ ] Evaluate fullscreen gaming, VRR and mixed refresh-rate behavior on supported hardware.
- [ ] Investigate memory use, startup latency and long-running session stability.

**Exit gate:** documented measurements and regression checks demonstrate acceptable behavior on tested configurations. Optional visual effects can be disabled. Gaming features are only advertised when verified.

## 11. v0.9.0 — Beta

**Objective:** prepare Gota for external testers and stabilize supported interfaces.

- [ ] Produce and test packaging/install/uninstall workflows for Fedora and Arch Linux.
- [ ] Validate available AMD and NVIDIA configurations and publish a tested support matrix.
- [ ] Complete installation, development, configuration and troubleshooting documentation.
- [ ] Test clean installation, upgrades, config recovery and session restart.
- [ ] Triage reported regressions and resolve release-blocking bugs.
- [ ] Review security, native resource ownership and IPC/config compatibility guarantees.

**Exit gate:** reproducible beta packages, a documented support matrix, clear known limitations and a stable release candidate scope. Debian and other distributions are future targets unless separately validated.

## 12. v1.0.0 — First Stable Release

**Objective:** deliver a daily-driver desktop for documented, supported environments.

- [ ] Meet the accepted release gates of preceding milestones or document approved scope changes.
- [ ] Resolve known release-blocking correctness and security issues.
- [ ] Complete release testing on supported distributions and hardware configurations.
- [ ] Publish versioned packages, changelog, migration guidance and stable user documentation.
- [ ] Define the compatibility policy for configuration and IPC.
- [ ] Document issue reporting, maintenance expectations and upgrade/recovery paths.

**Exit gate:** the documented supported desktop experience works reliably enough for daily use, with honest limitations and a maintenance path. Stability does not mean feature parity with every other compositor or support for every GPU.

## 13. Project management

Use the organization-level **Gota Roadmap** GitHub Project and issues in `gotawm/gota` as the operational source of truth. This file records the intended release scope and dependency order, not live task status.

| Status | Meaning |
| --- | --- |
| Backlog | Planned or blocked by prerequisites |
| Ready | Clearly scoped, actionable and not blocked |
| In progress | Actively being developed |
| In review | Implementation awaiting verification or review |
| Done | Acceptance criteria met and required checks completed |

Each issue should identify its objective, acceptance criteria, milestone, area, priority and estimated size where useful. Use GitHub's existing issue types, assignees and labels. Keep work in progress small; target at most two concurrent implementation tasks for the initial team. Record dependencies and use sub-issues to split large work items. Keep later milestones flexible rather than creating every future task immediately.

### Priority

- **Urgent:** blocking defect or critical security/correctness issue.
- **High:** necessary for a release or important prerequisite.
- **Medium:** valuable but not currently blocking.
- **Low:** minor improvement or nonessential polish.

### Definition of done

- Acceptance criteria are met and the change respects the approved milestone scope.
- Tests, builds and manual checks appropriate to the change were actually run, with blockers or skipped checks disclosed.
- Relevant documentation and ADRs are updated; no unrelated changes are bundled.
- Licensing, dependency and native ownership concerns have been reviewed as applicable.
- The change has been reviewed and merged or otherwise accepted by the maintainer; issues are closed only when the work is truly complete.

### Releases and scope changes

Use Semantic Versioning for tags such as `v0.1.0`; pre-1.0 interfaces may change and breaking changes should be documented. Use `CHANGELOG.md` and release notes for completed changes, verified environments and known limitations. Do not assign dates until there is a credible estimate. When research invalidates a planned design, update the ADR, architecture, roadmap and affected GitHub milestone/issues explicitly.

## 14. Beyond v1.0

Possible follow-up work includes additional distribution packages, themes, community integrations, a separate SDK, a Niri configuration importer and further protocol/hardware coverage. These are ideas, not promised features. Evaluate each against the project's simplicity, modularity and free-software goals.

See [architecture.md](architecture.md) for technical design and [AGENTS.md](../AGENTS.md) for development rules.
