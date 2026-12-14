# Gota — Architecture

> Status: pre-v0.1.0. The native backend, Go contract and explicit nested entry point are implemented as described below. Full desktop, window-management and input sections include planned functionality. Significant backend decisions are recorded in ADRs.

**Simple by default. Powerful by choice.**

## 1. Purpose and scope

Gota is a modular, native Wayland compositor for Linux, written primarily in Go. It aims to combine keyboard-driven window management with a usable desktop immediately after installation, without making optional desktop components mandatory.

The first milestone is a real compositor running nested inside an existing Wayland session. Direct hardware sessions and the full desktop experience are later milestones. Gota will not implement an independent X11 window manager; XWayland will provide compatibility with X11 clients in a future release.

### Design principles

- Keep window-management policy and layout algorithms in Go.
- Isolate native integration, resource ownership and ABI details behind a narrow boundary.
- Prefer simple, explicit state ownership over unnecessary concurrency and abstractions.
- Keep shell components optional, replaceable and isolated from the compositor process.
- Provide useful defaults and a predictable, declarative configuration experience.
- Prioritize correctness, reproducibility, security and responsiveness over feature count.

## 2. System overview

```mermaid
flowchart TD
    Clients[Wayland clients] <-->|Wayland protocols| Native[Native backend and protocol integration]
    Native <-->|Typed events and commands| Core[Go compositor core]
    Core --> Models[Window, workspace and output state]
    Core --> Layouts[Pure Go layout engine]
    Core --> Input[Input and keybinding policy]
    Native --> Host[Host Wayland compositor / later DRM and libinput]
    Shell[Optional shell processes] -.->|Wayland protocols| Native
    Shell -.->|Private Unix socket IPC| IPC[Future IPC server]
    CLI[Future gotactl] -.-> IPC
    IPC -.-> Core
    Config[Future KDL configuration] -.-> Core
```

Solid edges describe the core design; dotted edges are planned integrations. The initial implementation is considerably smaller than this diagram. wlroots handles low-level mechanisms; Gota defines the policy of the desktop. [ADR 0001](adr/0001-wayland-backend.md) selects Go + a narrow CGO bridge over wlroots 0.20.2. [ADR 0002](adr/0002-backend-interface.md) defines the minimal Go contract now used by the integrated nested session. Input, full window policy and standalone hardware sessions remain future work.

## 3. Repository organization

A single Go module, `github.com/gotawm/gota`, will contain the compositor and official tools. The following paths are a target structure, not a scaffold that must be created all at once.

| Path | Responsibility |
| --- | --- |
| `cmd/gota/` | Main executable, startup options, logging and process lifecycle |
| `cmd/gotactl/` | Future IPC command-line client |
| `internal/backend/` | Backend contracts and mock implementations |
| `internal/backend/wlroots/` | Shared nested native backend, C bridge, listeners, handles and resource lifetimes |
| `internal/compositor/` | Authoritative state, event coordination and window-management policy |
| `internal/geometry/` | Logical rectangles, points, intersections and coordinate operations |
| `internal/window/` | Possible future home for shared window models. Current lifecycle state lives in the compositor |
| `internal/workspace/` | Workspace models and window membership |
| `internal/layout/` | Layout algorithms and layout-specific state |
| `internal/output/`, `internal/input/`, `internal/keybind/` | Output and input policy, keybinding actions |
| `internal/config/`, `internal/ipc/` | Future configuration and IPC implementation |
| `internal/shell/`, `cmd/gota-*/` | Future optional desktop components |
| `configs/`, `assets/branding/` | Default configurations and official branding |
| `docs/adr/` | Architecture decision records |
| `contrib/`, `packaging/`, `scripts/`, `tests/` | Session integration, packaging, tooling and integration tests |

### Dependency boundaries

- The entry point composes the core and concrete backend. The core depends on narrowly defined backend contracts, not wlroots types.
- The backend emits typed events and accepts typed commands using stable identifiers. Native pointers never escape into layout or policy packages.
- Geometry and layout packages must be independently testable with CGO disabled. Avoid dependency cycles and package-level mutable state.
- IPC and graphical tools issue commands through the compositor rather than mutating its models directly.
- Create packages only when their responsibilities emerge from working code. Do not introduce speculative plugin systems, service containers or redundant interfaces.

## 4. Backend selection and native integration

### 4.1 Research gate

The isolated `cmd/gota-wlroots-poc` experiment passed nested Wayland/Pixman client
and lifecycle checks on Fedora 45. [ADR 0001](adr/0001-wayland-backend.md) records
the alternatives, exact dependencies, ownership and limitations. This validates
the integration approach; it does not implement the production session or input
policy. Build/test instructions are in [development.md](development.md).

[ADR 0002](adr/0002-backend-interface.md) defines the implemented single-use
`Backend.Run(context.Context, Handler) error` contract. Initialization, dispatch
and cleanup stay inside one call; context cancellation stops it. The fake and
shared native backend use the same session and stream validation. The main
executable now uses that contract for explicit nested startup.

Record the chosen wlroots version, dependency source, build detection strategy and rationale in an ADR. Use the headers, protocol XML and TinyWL example matching that version. Do not assume that historical bindings or examples compile against current libraries.

### 4.2 Startup and shutdown

The integrated `cmd/gota` accepts `--nested` only when built with native support.
Its typed Started-event decorator announces the child socket and passes all
events/responses through `internal/compositor.Run` and `backend.Backend`. CLI
help/version and argument validation do not construct or initialize a native
session. Native startup is explicit; dependency-free builds report unavailability.

The native implementation has been promoted from the experiment into
`internal/backend/wlroots`, enabled by `linux && cgo && (wlroots || wlroots_poc)`.
The research executable delegates through a compatibility wrapper; there is one
C bridge and owner loop. This changes neither ADR 0002's contract nor core policy.
The default checks build a dependency-free `bin/gota-cli`; `native-build` checks
Linux and wlroots 0.20.2 prerequisites and builds native `bin/gota` separately.

The initial backend must initialize the Wayland display, event loop, rendering/allocator infrastructure, required globals, seat, output and listening socket as appropriate to the selected API. Register handlers before accepting relevant events. A nested backend connects to the host compositor; Gota exposes a distinct socket for its own clients. Never overwrite the user's existing session environment globally.

The exact resource creation order is version-dependent and must be documented with the implementation. On failure, unwind only initialized resources. On shutdown, stop accepting new work, terminate the event loop safely, disconnect clients and destroy resources in the documented dependency order. Remove native listeners and prevent callbacks before releasing their context. Repeated stop requests must not cause double destruction.

SIGINT/SIGTERM cancel the main context. Cancellation is also checked at the safe
point after native initialization and before starting the output. Pure
cancellation returns CLI status 0 after cleanup; joined native failures retain
status 1. Native blocking calls are not forcibly interrupted. Host loss stops the
session with an actionable error; a disposable Gota parent/child test validates
this without terminating the active desktop.

### 4.3 CGO ownership and concurrency

- A single owner serializes native operations and compositor state changes. Pin the owning goroutine to its OS thread with `runtime.LockOSThread` when required by the native integration.
- Current event handlers and configure responses execute synchronously on the owner, outside native callbacks. The native callback buffer is bounded at 256 events and fails explicitly on overflow. No worker queue is implemented. Future cross-thread commands require a documented bounded queue/wake-up design. Do not block the event loop on IPC, disk access or long-running tasks.
- Do not retain unpinned Go pointers in C. Use `runtime/cgo.Handle` or C-owned callback context with an explicit lifetime. Never reinterpret a handle integer as a Go pointer.
- Document ownership for native resources, listeners, callback handles and any transferred buffers. Distinguish owned resources from borrowed references.
- Keep C shims limited to ABI adaptation, native callbacks and low-level integration. Window policy remains in Go.
- Treat Go race detector results as evidence for Go-side races only; native resource safety needs separate lifecycle tests and appropriate diagnostics.

## 5. Window lifecycle and event processing

The pure Go compositor owns one private registry per session, keyed by the
backend's existing `SurfaceID`. Each entry represents a live xdg-shell toplevel.
The bridge subscribes to `new_toplevel`, so generic surfaces, popups and
subsurfaces do not become independent windows. IDs increase within the session.

| Current state | Event | Core action |
| --- | --- | --- |
| Absent | Created | Insert the new ID as created |
| Created or unmapped | Configure requested | Mark configure pending and return `ConfigureSurface{ID: id}` |
| Configure pending | Mapped | Record mapped |
| Mapped | Unmapped | Retain the ID as unmapped |
| Created, configure pending or unmapped | Destroyed | Delete the entry |
| Any | Session returns | Clear every remaining entry |

For each mapping cycle the client commits without a buffer, receives and
acknowledges a configure serial, then commits a buffer. A null-buffer commit
unmaps the role. The next bufferless commit starts a new configure cycle for
the same ID. Destroying a mapped role produces unmap followed by destroy.
wlroots handles acknowledgements. The core's configure-pending state records a
policy response and does not claim the client has acknowledged it.
[Stable xdg-shell protocol](https://gitlab.freedesktop.org/wayland/wayland-protocols/-/blob/1.50/stable/xdg-shell/xdg-shell.xml)

The backend runner checks IDs and ordering before policy sees an event. An unknown reference, a zero ID,
a creation ID at or below its previous high-water mark, or an illegal transition terminates delivery
with `backend.ErrInvalidEvent`. Output and surface IDs have separate namespaces.
The compositor handles events and reads or updates the registry only on the
synchronous session goroutine. Future policy on that goroutine can look up a
window by ID. The map stays private and no ordering depends on map iteration.

The native backend owns role pointers, listeners, scene nodes and configure
serials. Commands are applied by live-ID lookup after dispatch. Shutdown may
suppress remaining destroy events, so registry cleanup also runs on cancellation,
backend failure and normal return. Both configure dimensions are zero, allowing
the client to choose its size. The contract exposes neither committed geometry
nor application metadata. The registry therefore stores only observed lifecycle
state. See [ADR 0002](adr/0002-backend-interface.md) for event delivery and cleanup.

## 6. Rendering and outputs

Use the selected backend's rendering facilities rather than writing a GPU renderer from scratch. A wlroots scene graph is a candidate for managing surfaces, stacking, visibility and output rendering. Renderer selection (initially evaluate GLES2) depends on the verified backend and host environment.

- Schedule output frames when necessary and perform appropriate scene rendering/commit operations.
- Deliver frame completion notifications according to the selected API and Wayland semantics; do not signal completion for arbitrary unrendered frames.
- Track output geometry, usable area, scale, transform and refresh rate separately. Use logical coordinates for layout, converting to physical pixels at the appropriate boundary.
- Keep clipping, damage handling and stacking coherent with surface state. Avoid continuous rendering when nothing requires a frame.
- Start with a nested output. Multi-output layout, physical hotplug, DRM/KMS, VRR and mixed refresh rates require later validation.
- On output removal, move or preserve windows/workspaces according to a documented policy and restore a valid focus; this policy must be designed before multi-output release.

## 7. Input, focus and actions

Input arrives through the backend and is interpreted by compositor policy. Maintain seat capabilities and distinguish keyboard focus, pointer focus and the active window. Forward appropriate client events with valid serials and timestamps. Hit-testing must respect the scene and coordinate transforms. Do not treat every key as a compositor shortcut.

In v0.1.0, implement basic keyboard and pointer delivery and a minimal focus policy sufficient to interact with a native client. Advanced keybindings, gestures, remapping and configurable actions are later work.

Future keybindings should resolve to typed actions shared by keyboard shortcuts, IPC and graphical settings. This prevents different control surfaces from implementing incompatible behavior.

## 8. Window management and layout engine

### 8.1 State model

- Outputs expose a logical usable area; panels may reserve space in future releases.
- Workspaces own window membership, an active layout and its state. Window identifiers remain stable when moving between workspaces.
- Window state distinguishes mapping, focus, floating placement, requested/committed geometry and fullscreen state where applicable.
- The core is authoritative. Layout calculations produce placements and visibility decisions rather than invoking native APIs directly.

### 8.2 Planned layouts

| Layout | Intended behavior |
| --- | --- |
| `dwindle` | Recursive binary partitioning with adjustable split ratios and gaps |
| `floating` | Freely positioned and resized windows |
| `scrolling` | Horizontal column space, viewport and focus-driven navigation |
| `nerd` | Developer-oriented arrangement; roles and exact behavior require a design ADR |
| `monocle` | One primary visible window at a time |
| `grid` | Predictable distribution of windows into a grid |

Layouts may maintain state such as a split tree, column widths, a viewport offset or selected window. A layout contract should support arranging, membership changes, focus navigation and relevant resize/move operations. Do not force every algorithm into a stateless `Arrange` function or expose native objects to layouts.

Switching layouts should preserve window identity and focus where possible. Floating and fullscreen behavior, constraints, minimum sizes, reserved areas and restoration of previous layout state need explicit rules and tests. Nerd is a proposed differentiator, not a finalized algorithm.

## 9. Configuration (planned)

KDL is the preferred format. The default configuration path is `$XDG_CONFIG_HOME/gota/config.kdl` (normally `~/.config/gota/config.kdl`). Use built-in defaults when no user configuration exists. An invalid initial file must produce actionable diagnostics and a documented recovery path.

For reload, parse and validate a candidate configuration before applying it on the owning loop. Preserve the last valid configuration on errors; apply supported changes atomically where possible and report any settings requiring restart. Do not silently rewrite user files or discard unknown user data.

The first-run wizard and settings application must share configuration validation and defaults with the compositor. Any file updates should use safe replacement and avoid destroying user comments/customizations where feasible. Niri-inspired readability is a design goal; syntax compatibility and a future importer are separate, unapproved decisions.

## 10. IPC and desktop integration (planned)

A versioned control protocol over a user-private Unix socket under `$XDG_RUNTIME_DIR` is the initial design; JSON is the proposed encoding. Define framing, request IDs, errors, compatibility, event subscriptions and resource limits before declaring a stable interface. Verify access and prevent cross-user control. Use bounded queues and handle disconnected or slow consumers without stalling rendering.

`gotactl` is a client, not an alternative source of compositor state. Read operations query snapshots; write operations dispatch validated actions. Never expose a general privileged execution mechanism to unauthenticated clients.

Desktop components run independently where feasible. They communicate through supported Wayland protocols and IPC. Protocols such as layer-shell for panels, session-lock for secure locking, and mechanisms for foreign toplevel management must be evaluated before advertising support. Screen capture and sharing require compatible portal integration and permission handling.

| Component | Intended role |
| --- | --- |
| `gota-welcome` | First-run configuration, default shortcuts and help |
| `gota-settings` | Persistent graphical settings interface |
| `gota-bar` / `gota-dock` | Optional status panel and application dock |
| `gota-launcher` | Application discovery and launch |
| `gota-notify` | Notifications |
| `gota-lock` | Secure session locking, subject to protocol and security validation |

GTK4 bindings for Go are a candidate for graphical tools, not a finalized dependency. No Electron by default. Optional tools must not prevent normal compositor startup when absent or cause the compositor to crash when they exit.

## 11. Build, packaging and verification

- Use a single Go module, Go tooling, a small Makefile and the necessary C toolchain. Document exact native versions after the research gate.
- Separate pure Go checks from native builds and integration tests in CI. Use `gofmt`, `go test`, `go vet` and applicable race tests. Do not hide missing native dependencies behind successful mock-only tests.
- Unit-test geometry, layout state, focus, workspace transitions, configuration and IPC as those features appear. Use fake backend events for policy tests, not as proof of Wayland support.
- Test real native clients in a nested session, including configure/resize, mapping, focus, keyboard/pointer delivery, disconnects, failed initialization and clean shutdown. Use headless integration where the selected backend and test environment support it.
- Fedora and Arch Linux are initial distribution targets. AMD and NVIDIA are initial hardware test targets; no compatibility guarantee is made until verified.
- Do not install system-wide, start as root or alter display-manager configuration as part of early development. Production session entry, graphics driver compatibility and packaging are later gates.

## 12. Decisions and open questions

| Decision | Status |
| --- | --- |
| Native Wayland, Go-first, Linux, modular monorepo | Project direction |
| GPL-3.0-or-later for original project code | Project direction |
| wlroots/CGO integration and exact supported ABI | Initial nested approach accepted in ADR 0001; wlroots 0.20.2 verified with Pixman |
| Native event-loop adapter and backend contract | Contract, fake and shared native backend used by integrated `gota --nested`; ADR 0002 |
| Rendering implementation | wlroots scene/Pixman validated through main and POC; GPU support unverified |
| Layout state/action API and Nerd semantics | Pending design |
| KDL parser and schema; Niri importer | Proposed / not selected |
| IPC framing and versioning | Proposed / not selected |
| GUI toolkit and desktop protocol coverage | Proposed / not selected |

Significant changes should be documented in `docs/adr/NNNN-short-title.md` with status, context, decision, alternatives, consequences and verification evidence. Update this architecture when decisions are accepted. See [AGENTS.md](../AGENTS.md) for contributor rules and [roadmap.md](roadmap.md) for release scope.

## 13. Technical references

- [Wayland documentation](https://wayland.freedesktop.org/docs/html/)
- [wayland-protocols upstream](https://gitlab.freedesktop.org/wayland/wayland-protocols)
- [xdg-shell protocol](https://wayland.app/protocols/xdg-shell)
- [wlroots upstream and TinyWL](https://gitlab.freedesktop.org/wlroots/wlroots) — consult the selected release, not an arbitrary branch.
- [go-wlroots](https://github.com/swaywm/go-wlroots) — candidate for evaluation, not an approved dependency.
- [CGO documentation](https://pkg.go.dev/cmd/cgo) and [runtime/cgo](https://pkg.go.dev/runtime/cgo)
- [XDG Base Directory Specification](https://specifications.freedesktop.org/basedir-spec/latest/)
- [KDL specification](https://kdl.dev/)
