# ADR 0001: Go with a narrow CGO bridge to wlroots

- Status: **Accepted for the initial nested backend**. The Go contract was
  subsequently defined in [ADR 0002](0002-backend-interface.md).
- Date: 2026-12-12
- Milestone: v0.1.0 — Foundation
- Work item: Investigate wlroots bindings (no issue number verified).

The verification below records Phase 01. Phase 03 promoted the same bridge to
`internal/backend/wlroots` and integrated it into `cmd/gota`; see the current
[development instructions](../development.md#integrated-nested-session-phase-03).

## Context and requirements

Gota needs a real native Wayland compositor, primarily implemented in Go. Window
state, focus, layout, configuration and future IPC belong in Go. A library may
provide protocol machinery, native input/output and rendering. The first target
is one nested Wayland output inside the user's existing session; DRM/KMS and
XWayland are outside this decision's validation scope.

The choice must support native xdg-shell surfaces, an event loop, renderer and
allocator, deterministic resource ownership, legal CGO callbacks and an
independent pure Go development path. Neither a successful build nor an existing
binding's README alone proves this integration. No production interface should
be frozen during research.

## Considered alternatives and source review

Sources were retrieved on 2026-12-12 local time (2026-12-13 UTC). Upstream source,
release headers, TinyWL and protocol XML were inspected. Network access worked
after requesting access outside the command sandbox; some pages failed through
the web reader but their original sources were retrieved with curl. Third-party
candidates were source-reviewed, **not built or executed** in this experiment.

| Option | Maintenance and version evidence | Coverage and cost | Assessment |
| --- | --- | --- | --- |
| [swaywm/go-wlroots](https://github.com/swaywm/go-wlroots/tree/368024c750affcb9490feed497a7898a8fb469fb) | Latest reviewed commit `368024c750af`, 2025-05-23. README declares limited future maintenance. `wlroots/wlroots.go` and `backend.go` request **wlroots-0.18**, despite README saying 0.17. Module requires Go 1.23.0, toolchain 1.24.2, x/sys v0.33.0. | TinyWL-oriented bindings include display, backend, renderer/allocator, outputs, seat, xdg-shell and scene APIs. Adapting them to 0.20 would be Gota's responsibility. | Useful reference; do not select an older ABI and a broad binding port as a prerequisite. |
| [deedles.dev/wlr](https://github.com/DeedleFake/wlr/tree/fb0cc1b1949384289eb96016a8cb9c9d313da5be) | Reviewed commit `fb0cc1b19493`, 2026-10-01. Source requests **wlroots-0.20**. Go 1.25.7 and x/image v0.36.0. README makes Kawa's needs the feature driver. | Display/event sources, backend, renderer, allocator, render passes, input, seat, xdg-shell and several extensions. No scene wrapper was found in the reviewed tree. Some wrappers discard native failure results (e.g. renderer display initialization). | Viable current-ABI alternative, but requires ownership/error auditing and additions for Gota's scene approach. Reconsider if maintaining our bridge becomes more costly. |
| [Kawa](https://github.com/DeedleFake/kawa/tree/5bdd2349a50265cf8109abfba29d3beb05647323) | Reviewed commit `5bdd2349a502`, 2026-12-07. Go 1.27.1; pins the above wlr revision. | Real Go compositor source, including owner-thread locking, event-loop wake-up and explicit teardown. It is an application with its own policy and dependencies, not a neutral compositor library. | Evidence that Go ownership/policy is practical; do not import an entire desktop policy. |
| Custom narrow CGO bridge | Gota maintains only the native operations it uses; this experiment pins **0.20.2**. No Go module dependency added. | Direct access to wlroots rendering/allocator, scene and nested Wayland APIs, with explicit checks. Gota owns ABI updates, listeners and C safety review. | Selected, based on the working experiment below. |
| Pure Go Wayland libraries | [rajveermalviya/go-wayland](https://github.com/rajveermalviya/go-wayland) is archived (2025-03-20) and documents client-only support. [dkolbly/wl](https://github.com/dkolbly/wl) last pushed in 2018; reviewed source contains client/UI bindings. [neurlang/wayland](https://github.com/neurlang/wayland) describes a client UI library. | These are not substitutes for a compositor backend. No ready server/renderer/allocator/nested-output stack was established from their reviewed scope. A pure Go server would also need buffer import, rendering and input/output integration. | Reject for this milestone; do not mistake protocol client bindings for server support. |

Smithay is a relevant Rust compositor toolkit, but introducing a Rust-to-C-to-Go
boundary adds another toolchain and ownership layer. No significant blocker in
the preferred approach warranted a detailed alternative-backend investigation.

### Native ownership, callbacks and event loops

Both Go wlroots bindings still require CGO and the matching native development
packages. They do not remove wlroots' unstable API or renderer thread affinity.
`go-wlroots` uses a global listener manager keyed by native pointers and allocated
C listeners; object destruction removes registrations. `wlr/listener.go` instead
stores integer `runtime/cgo.Handle` values in C allocations and requires callers
to destroy listeners. Value copies of native wrappers still need careful lifetime
discipline; a Go wrapper is not a separately owned native object. These mechanisms
must not be treated as automatic memory safety.

All three wlroots integration choices can use the native nested Wayland backend
and renderer/allocator machinery, subject to binding coverage. The upstream
binding's auto-created backend does not establish a nested-only safety contract.
The reviewed fork includes the native Wayland header, but no explicit nested
constructor wrapper was found; its constructor also uses auto-detection. Gota's experiment calls
`wlr_wl_backend_create(loop, NULL)` explicitly and requests one
`wlr_wl_output_create`; it cannot fall back to DRM or X11. The release header
specifies that requesting an output before backend start queues its creation and
returns NULL; the experiment relies on `new_output`, not that return value.

One locked Go goroutine owns native initialization, dispatch, callbacks and
teardown. C retains only an integer handle and C-owned listener/context objects.
Callbacks carry an event code and monotonically assigned surface ID into Go;
native pointers remain in the experimental backend package. Go decides the
initial configure size (0,0, allowing client choice). wlroots handles the
configure/acknowledge protocol machinery and scene surface/buffer tracking.

Cancellation is polled between native event-loop dispatch calls with a 50ms
timeout. No worker calls native termination concurrently. This deliberately small
experiment does not establish the future command queue/wake-up API, and native
initialization itself is not interruptible at that polling interval.

## Decision and rationale

Use a **narrow custom CGO integration over wlroots**, initially targeting the
verified 0.20.2 release. Keep original C limited to native allocation, listeners,
protocol/render operations and destruction. Keep policy and authoritative state
in Go. Do not copy TinyWL wholesale or wrap a complete C compositor in Go.

This avoids committing Gota to either an older broad binding or a fork whose
scope follows another compositor. It trades that dependency for a small bridge
whose ownership rules can be reviewed alongside each native feature. The
experiment validates the native path, not a stable backend API. Add typed Go
events/commands only as actual policy needs emerge.

## Dependency versions and distribution compatibility

| Component | Verified environment or source requirement |
| --- | --- |
| Host | Fedora Linux 45, x86_64, existing Wayland session |
| Go / CGO / compiler | Go 1.27.5-X:nodwarf5; CGO_ENABLED=1; GCC 16.2.1; pkgconf 2.5.1 |
| wlroots | Installed runtime and extracted matching Fedora headers: **0.20.2-2.fc45**; pkg-config name `wlroots-0.20` |
| Wayland | Installed server/client/development files **1.26.0**; wlroots requires >=1.24.0 |
| wayland-protocols | Extracted development headers/XML **1.49-2.fc45**; wlroots requires >=1.47 |
| libdrm / xkbcommon / Pixman | Runtime and matching development files **2.4.134 / 1.13.1 / 0.46.2**; upstream minimums **2.4.129 / 1.8.0 / 0.43.0** |
| Client | foot **1.28.0** |

The minimum versions above come from the **0.20.2** `meson.build`, protocol build
file and Fedora's matching `.pc` file. The experiment rejects other wlroots
header versions at compile time; changing the pin requires review/testing, not
just a pkg-config rename. Fedora's `.pc` metadata also references its optional
renderer/backend build dependencies, so transitive development metadata must be
available even for a small dynamically linked consumer.

Fedora cached repository metadata offered wlroots 0.18.3, 0.19.3 and 0.20.2 as
separate development variants. Only 0.20.2 was tested. The
[Arch package API](https://archlinux.org/packages/extra/x86_64/wlroots0.20/json/)
reported `wlroots0.20` **0.20.2-1**, MIT, with Wayland and renderer dependencies.
This is availability evidence, **not an Arch execution test**. Versioned
pkg-config detection is preferable to unversioned `wlroots`. No AMD/NVIDIA,
GLES2, Vulkan, DMA-BUF or direct hardware compatibility claim follows from this
Pixman nested test.

## License considerations

Gota's GPL-3.0-or-later license and official LICENSE remain unchanged. Reviewed
wlroots, go-wlroots, wlr and Kawa license texts are MIT/Expat-style; the two
reviewed pure Go client implementations use BSD-2-Clause. These permissive
licenses are GPL-compatible with their notice obligations; see the
[GNU license list](https://www.gnu.org/licenses/license-list.html#Expat) and
[BSD-2-Clause entry](https://www.gnu.org/licenses/license-list.html#FreeBSD).
The installed Wayland license notice was also inspected. No third-party source
was vendored or relabeled; new bridge files are original GPL-3.0-or-later code.
Upstream examples were API/lifecycle references. A future distributed native
build must preserve notices and audit the libraries/protocol-generated material
actually shipped; the system's complete optional dependency closure is not
relicensed by this ADR.

## Verification evidence

The opt-in executable is `cmd/gota-wlroots-poc`; all CGO/native pointers are in
`internal/backend/wlroots/experiment`. The `wlroots_poc` build tag keeps default
Go checks and `cmd/gota` independent of native development packages. The existing
executable remains a bootstrap banner; this is an isolated experiment.

The host lacked wlroots development files. Fedora RPM contents were downloaded
and extracted under `/tmp/gota-native-sdk`, without package installation, sudo,
system configuration changes or changing the user's shell session environment.
Unmodified pkg-config metadata and explicit include paths were used; the binary
links to the already installed native runtime. See [development.md](../development.md)
for commands and the difference from a normal installed development environment.

Executed successfully:

- CGO build, native vet and compilation of opt-in tests.
- A one-second nested run with `WLR_RENDERER=pixman`, a distinct socket, renderer,
  allocator and one output; three successful scene commit calls and clean exit.
- Real native integration tests: repeated start/cancel/cleanup; socket and lock
  removal; foot configure, map, render/frame callback, unmap and destroy; repeated
  missing-host failures; repeated socket failures after renderer/allocator/global
  initialization; shutdown while a client remains connected.
- The client trace includes configure acknowledgement, buffer attachment and
  surface frame completion. A typical natural client exit reported
  `scene_commits=8 mapped_surfaces=1`. This is protocol/render-path evidence;
  there was no pixel comparison or manual visual correctness assessment.
- Native tests with `GOEXPERIMENT=cgocheck2` and Go's race detector.
- Separate SIGTERM smoke check: process exit 0; child socket and lock removed.
- Repository formatting, vet, tests, race, build and `make check`; default checks
  also pass with CGO disabled. The bootstrap Go package has no unit tests.

AddressSanitizer was attempted but **could not link**: the system lacks
`/usr/lib64/libasan.so.8.0.0`. Its tests did not run. Go's race detector and CGO
pointer checks do not establish C-side memory safety or absence of native leaks.

## Ownership and cleanup

The probe owns its display, backend, renderer, allocator and scene. The backend
owns its output and host connection; scene/output own scene-output resources.
Display destruction releases its globals and listening socket. View contexts
borrow xdg toplevels and own listeners/scene trees until the native destroy signal.

On exit, while the Go handle is still valid: destroy clients; remove per-view
listeners and trees in destruction callbacks; remove the new-toplevel listener;
destroy the scene; destroy the backend/outputs and remove their listeners; destroy
allocator and renderer; destroy the display; free the C context; finally delete
the Go handle. This also unwinds partial initialization. The owner calls native
destruction once; repeated cancellation never repeats destruction. No finalizer
owns a native resource. Backend/output destruction callbacks invalidate borrowed
references if the host closes them.

## Consequences, limitations and remaining work

- Maintain an explicitly versioned native bridge and build environment; wlroots
  APIs are unstable. Source review and compilation are required for upgrades.
- This experiment handles one output and minimal xdg toplevels, all at the scene
  origin. It implements no layouts, workspaces, input forwarding or focus policy.
  The seat has zero capabilities. Popups, maximize/fullscreen requests, client
  resize policy and general desktop protocol coverage remain unimplemented.
- Nested output state requests are committed, but client resize/remap behavior,
  host loss and output closing need broader regression coverage. Only Pixman was
  exercised; no production DRM/KMS or hardware support was validated.
- Native tests currently require a live session and foot. Existing GitHub CI
  still runs bootstrap Go checks only. Add a reproducible native CI harness and
  address sanitizer/runtime availability before relying on native CI evidence.
- Next issue: **Design backend interface**, using this experiment's ownership,
  typed ID/event needs and owner-thread constraints. Then implement the production
  nested session and complete xdg-shell/input behavior as separate roadmap work.

## Version-matched references

- [wlroots 0.20.2 source](https://gitlab.freedesktop.org/wlroots/wlroots/-/tree/0.20.2),
  especially `include/wlr/backend/wayland.h`, renderer/allocator/scene/output
  headers, `backend/wayland/backend.c`, `types/scene/xdg_shell.c` and
  `types/xdg_shell/wlr_xdg_surface.c`.
- [TinyWL 0.20.2](https://gitlab.freedesktop.org/wlroots/wlroots/-/blob/0.20.2/tinywl/tinywl.c)
  for initialization, commit/frame and destruction ordering.
- [xdg-shell XML](https://gitlab.freedesktop.org/wayland/wayland-protocols/-/blob/1.49/stable/xdg-shell/xdg-shell.xml),
  also inspected from the extracted Fedora protocol package.
- [CGO pointer rules](https://pkg.go.dev/cmd/cgo#hdr-Passing_pointers),
  [runtime/cgo.Handle](https://pkg.go.dev/runtime/cgo#Handle),
  [Wayland server API](https://wayland.freedesktop.org/docs/html/apc.html).
