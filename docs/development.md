# Development

Gota's normal executable is still the bootstrap program. The separate
`gota-wlroots-poc` executable validates native integration for the backend research
issue. See [ADR 0001](adr/0001-wayland-backend.md) for the backend selection and
[ADR 0002](adr/0002-backend-interface.md) for the implemented Go session contract,
fake, compositor boundary and native adapter.

## Independent Go checks

Use Go 1.27.5 or newer, as required by `go.mod`:

```sh
make fmt-check
make vet
make test
make test-race
make build
make check
```

`make test-race` needs CGO and a C compiler. Other default targets work with
`CGO_ENABLED=0`; they exclude the experimental native packages. Currently the
bootstrap package has no unit tests; backend, fake and compositor unit tests now
run in the default checks. The GitHub workflow checks these pure Go packages;
it does not validate native integration.

## Native prerequisites on Fedora

The verified host was Fedora 45 x86_64, with Go 1.27.5, GCC 16.2.1, pkgconf 2.5.1,
wlroots 0.20.2-2.fc45, Wayland 1.26.0, Pixman 0.46.2, libdrm 2.4.134 and
xkbcommon 1.13.1. Protocol headers/XML came from wayland-protocols-devel 1.49.
The real client test used foot 1.28.0. These are observations, not a promise that
all future Fedora releases provide the same ABI.

For a normal development installation, the following is a manual setup command
for the user to choose to run. **No package installation or sudo command was run
during this research.** DNF will resolve the native development dependencies:

```sh
sudo dnf install golang gcc pkgconf-pkg-config \
  wlroots-devel-0.20.2-2.fc45.x86_64 wayland-devel pixman-devel \
  libdrm-devel libxkbcommon-devel wayland-protocols-devel foot
```

Check the actual versions before building:

```sh
go version
go env CGO_ENABLED CC
pkg-config --modversion wlroots-0.20 wayland-server pixman-1
pkg-config --cflags --libs wlroots-0.20 wayland-server pixman-1
```

The experiment pins wlroots **0.20.2**, including a compile-time header check;
it does not accept 0.18, 0.19 or an unreviewed newer version. There are no new Go
module dependencies. Installing `wlroots-devel` does not mean Gota will use its
DRM or X11 backends: the experiment explicitly creates only a Wayland backend.

Arch's package API reported `wlroots0.20` 0.20.2-1 at research time. Arch builds
and execution were not tested. AMD and NVIDIA support, GLES2 and Vulkan remain
unverified; use the Pixman commands below to reproduce this research path.

## Build and nested execution

Run as a regular user inside an existing Wayland session, with its original
`WAYLAND_DISPLAY` and a valid user-owned `XDG_RUNTIME_DIR`. Do not export Gota's
socket over the host display variable, launch as root or change session settings.

```sh
make native-build
make native-check
WLR_RENDERER=pixman ./bin/gota-wlroots-poc -duration 30s
```

`native-check` runs native vet and the two display-independent adapter buffer
tests, explicitly disabling real integration tests with `GOTA_NATIVE_TEST=0`.
`native-test` explicitly enables all integration tests. A missing
development package is a build error, not a successful fallback.

The probe prints `GOTA_POC_SOCKET=wayland-N` after starting one nested output.
In another terminal, substitute the **printed child socket** in a command-local
environment override; leave the first terminal's host environment unchanged:

```sh
env WAYLAND_DISPLAY=wayland-N wayland-info
env WAYLAND_DISPLAY=wayland-N foot --config=/dev/null -- sh -c \
  'printf "Gota native client probe\n"; sleep 5'
```

The manual `wayland-info` example is provided for registry inspection; it was
not part of the executed verification. The automated test actually ran foot and
checked its protocol trace. A nested window opens, but this experiment has no
input forwarding or focus management. It advertises a seat with no capabilities.
It exits after the duration, Ctrl-C or SIGTERM, destroying its socket and native
resources. Logs contain surface IDs/lifecycle events and scene commit-call counts,
not arbitrary client content. Counts do not represent pixel correctness or an
exact number of physical presentations.

The separate SIGTERM smoke check used this sequence after `native-build` (it
exited with status 0 and removed the socket and lock):

```sh
WLR_RENDERER=pixman ./bin/gota-wlroots-poc -duration 30s > /tmp/gota-signal.stdout &
gota_pid=$!
# Wait up to two seconds for the socket announcement.
for gota_attempt in $(seq 1 100); do
  if rg -q '^GOTA_POC_SOCKET=' /tmp/gota-signal.stdout; then break; fi
  sleep 0.02
done
gota_socket=$(sed -n 's/^GOTA_POC_SOCKET=//p' /tmp/gota-signal.stdout)
test -n "$gota_socket"
kill -TERM "$gota_pid"
wait "$gota_pid"
test ! -e "$XDG_RUNTIME_DIR/$gota_socket"
test ! -e "$XDG_RUNTIME_DIR/$gota_socket.lock"
```

## Native integration tests and diagnostics

```sh
WLR_RENDERER=pixman make native-test
GOEXPERIMENT=cgocheck2 WLR_RENDERER=pixman make native-test GOFLAGS=-race
```

These are real native tests, not mocks. They open nested outputs and controlled
foot clients. The suite verifies repeated startup/cancellation, distinct socket
creation and removal, initial configure/acknowledge, map, buffer attachment,
surface-specific frame callback completion, unmap/destroy, a missing host, socket
failure after partial initialization, and server shutdown with a connected
client. The failure tests intentionally generate native error messages.
Environment changes for failure cases are confined to the test process.

The race detector checks Go execution; `cgocheck2` additionally checks CGO pointer
rules. Neither proves native memory safety. An attempted diagnostic command was:

```sh
WLR_RENDERER=pixman make native-test GOFLAGS=-asan
```

It **failed to link** because `/usr/lib64/libasan.so.8.0.0` was absent, so no ASan
tests executed. Re-run on a compiler/runtime environment with matching libasan.
The system wlroots library would also need instrumentation for complete upstream
ASan coverage. Allocation-failure injection, leak diagnostics, output close/host
loss, resize/remap, popups and input tests remain future work.

## Reproducing the temporary development SDK (Phase 01 history)

The host already had the wlroots 0.20.2 runtime and Wayland development files,
but lacked wlroots headers. Research used ordinary Fedora RPM payloads extracted
under `/tmp`, with unmodified pkg-config metadata. This did not register/install
packages, replace libraries or require root. It is an alternative to the manual
installation above, not a portable replacement for a distribution development
environment. Runtime libraries must already match the headers.

The following records the exact RPM versions fetched from cached Fedora
repository locations. These mirror URLs were accessible during research; future
repository retention is not guaranteed. Required local tools are curl, rpm2cpio,
cpio, Go, GCC and pkg-config. Download/extract from a fresh temporary directory:

```sh
gota_sdk=$(mktemp -d /tmp/gota-sdk.XXXXXX)
mkdir -p "$gota_sdk/rpms"
gota_release=https://fedora.c3sl.ufpr.br/linux/releases/45/Everything/x86_64/os/Packages
for gota_package in \
  w/wlroots-devel-0.20.2-2.fc45.x86_64 \
  l/libdrm-devel-2.4.134-2.fc45.x86_64 \
  l/libxkbcommon-devel-1.13.1-4.fc45.x86_64 \
  w/wayland-protocols-devel-1.49-2.fc45.noarch \
  l/lcms2-devel-2.16-8.fc45.x86_64 \
  l/libdisplay-info-devel-0.3.0-2.fc45.x86_64 \
  l/libglvnd-devel-1.7.0-10.fc45.x86_64 \
  l/libinput-devel-1.32.0-1.fc45.x86_64 \
  l/libliftoff-devel-0.5.0-6.fc45.x86_64 \
  l/libseat-devel-0.9.3-2.fc45.x86_64 \
  x/xcb-util-errors-devel-1.0.1-8.fc45.x86_64 \
  x/xcb-util-renderutil-devel-0.3.10-10.fc45.x86_64 \
  x/xcb-util-wm-devel-0.4.2-10.fc45.x86_64
do
  curl -fL "$gota_release/$gota_package.rpm" \
    -o "$gota_sdk/rpms/${gota_package##*/}.rpm" || exit 1
done
gota_updates=https://fedora.c3sl.ufpr.br/linux/updates/45/Everything/x86_64/Packages
for gota_package in \
  s/systemd-devel-262.2-1.fc45.x86_64 \
  v/vulkan-headers-1.4.363.0-1.fc45.noarch \
  v/vulkan-loader-devel-1.4.363.0-1.fc45.x86_64 \
  m/mesa-libgbm-devel-26.2.8-1.fc45.x86_64
do
  curl -fL "$gota_updates/$gota_package.rpm" \
    -o "$gota_sdk/rpms/${gota_package##*/}.rpm" || exit 1
done
(
  cd "$gota_sdk" || exit 1
  for gota_rpm in rpms/*.rpm; do
    rpm2cpio "$gota_rpm" | cpio -idm --quiet || exit 1
  done
)
export PKG_CONFIG_PATH="$gota_sdk/usr/lib64/pkgconfig:$gota_sdk/usr/share/pkgconfig"
export CGO_CPPFLAGS="-I$gota_sdk/usr/include -I$gota_sdk/usr/include/wlroots-0.20 -I$gota_sdk/usr/include/libdrm"
export GOCACHE=/tmp/gota-go-cache
make native-build native-check
WLR_RENDERER=pixman make native-test
GOEXPERIMENT=cgocheck2 WLR_RENDERER=pixman make native-test GOFLAGS=-race
```

The original SDK directory was `/tmp/gota-native-sdk`. Only header/metadata
paths were added; no `LD_LIBRARY_PATH` override or substitute runtime was used.
The `.pc` file's private dependency metadata explains why development payloads
for optional system features are in the list, even though Gota only exercises
the nested/Pixman path. The combined recipe above records the individual
download/extraction steps used, rather than claiming a tested system install.

## Recorded verification results (Phase 01)

On the recorded Fedora environment:

| Executed command | Result |
| --- | --- |
| `make fmt-check`, `make vet`, `make test`, `make test-race`, `make build` | Passed; bootstrap test/race commands report no test files |
| `make check` | Passed |
| `CGO_ENABLED=0 make check` | Passed; native packages excluded |
| `make native-build native-check` with temporary SDK environment | Passed; integration tests skipped by native-check |
| `WLR_RENDERER=pixman ./bin/gota-wlroots-poc -duration 1s` | Exit 0, distinct socket and three successful scene commit calls |
| SIGTERM smoke sequence above | Exit 0; child socket and lock removed |
| `WLR_RENDERER=pixman make native-test` with SDK | All five real native tests passed; natural foot exit observed configure/map/unmap/destroy and eight successful scene commit calls |
| `GOEXPERIMENT=cgocheck2 WLR_RENDERER=pixman make native-test GOFLAGS=-race` with SDK | Passed |
| `WLR_RENDERER=pixman make native-test GOFLAGS=-asan` with SDK | Blocked at link, missing libasan runtime; tests not run |

This completed backend feasibility research, not v0.1.0. The following section
records the subsequent interface work. Production nested session integration,
complete window lifecycle and keyboard/pointer behavior remain future work.

## Backend interface validation (Phase 02)

`internal/backend` defines a single-use `Run(context.Context, Handler) error`.
The context requests shutdown. The synchronous handler receives typed values and
may return a matching `ConfigureSurface` response to a configure request. The
pure Go fake and native experiment share lifecycle/stream validation. The core
only chooses client-selected initial dimensions; it implements no window policy.
See ADR 0002 for the full signatures and rules.

Native callbacks now only enqueue copied values in a 256-entry buffer. Consumers,
logging and native configure responses execute after native calls return, on the
same locked owner thread. Overflow fails the session with `ErrEventOverflow`.
Return from the owning Run follows cleanup; repeated cancellation is safe,
concurrent/reentrant Run returns `ErrRunning`, and restart returns `ErrStopped`.
The legacy POC command still treats normal cancellation as successful termination.

The native development files are now installed on the maintainer's Fedora system.
This phase verified pkg-config versions wlroots 0.20.2, Wayland 1.26.0, Pixman
0.46.2, wayland-protocols 1.50, libdrm 2.4.134 and xkbcommon 1.13.1, with Go
1.27.5 and GCC 16.2.1. No SDK path overrides or package installation were used.
The maintainer reported visual verification of the Phase 01 foot window with
Hello, Gota!; Phase 02 automated checks use protocol/lifecycle evidence.

Run from the repository root as a regular user in the existing Wayland session:

```sh
make fmt-check
make vet
make test
make test-race
make check
CGO_ENABLED=0 make check
make native-build native-check
WLR_RENDERER=pixman make native-test
GOEXPERIMENT=cgocheck2 WLR_RENDERER=pixman make native-test GOFLAGS=-race
```

All commands above passed. The agent used `GOCACHE=/tmp/gota-go-cache` for its
writable cache; this does not change dependencies or select another native SDK.
`make check` includes building the bootstrap executable. Default test/race now
exercise the backend/fake/core packages, with no native imports or active display.

| Verification | Actual result |
| --- | --- |
| Pure Go tests | Passed: ordering/transitions, copied data, initial configure policy, injected failures, cancellation/deadlines, concurrent/reentrant calls and terminal behavior |
| Native check without a display | Two buffer tests passed; ten real integration tests skipped explicitly |
| Five original POC tests | Passed unchanged, including real foot frames, failure cleanup and live-client shutdown |
| Five new native contract tests | Passed: foot through the pure Go compositor, exact typed ordering, cancellation with connected client, handler failure, concurrent/reentrant calls and initialization failure |
| Native race + cgocheck2 | All twelve tests passed (ten real native tests and two buffer tests) |

Native contract tests cancel on observed lifecycle events where possible. Their
client and synchronization waits have timeouts; the adapter has no worker thread
or asynchronous event channel. Resource checks cover socket and lock removal.
No consumer events are emitted during cleanup or after terminal return. The fake
can script remap notifications, which is not evidence of native remap support.

Native initialization and consumer work can exceed the dispatch poll interval;
handlers/log writers must not block waiting on this session. AddressSanitizer was
not rerun in Phase 02. Prior missing-runtime evidence is historical; native memory
sanitizer coverage, host-loss/output-close scenarios, native resize/remap, input
and GPU compatibility remain unverified or incomplete.

Next issue: **Implement nested Wayland session** using this contract, preserving
the experiment as a regression reference.
