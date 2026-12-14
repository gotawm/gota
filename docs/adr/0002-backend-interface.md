# ADR 0002: A single-use backend session with synchronous Go events

- Status: **Accepted** for the initial Foundation contract.
- Date: 2026-12-13
- Milestone: v0.1.0 — Foundation
- Work item: Design backend interface (no issue number verified).
- Builds on [ADR 0001](0001-wayland-backend.md).

Implementation update: Phase 03 promoted the native owner/bridge into
`internal/backend/wlroots` and retained `experiment` as a compatibility wrapper.
The contract in this decision is unchanged; `cmd/gota --nested` now uses it.
Current build/verification commands are in
[development.md](../development.md#integrated-nested-session-phase-03).

## Context and requirements

The custom bridge to wlroots 0.20.2 is already validated. The maintainer also
reported reproducing the experiment on Fedora 45, visually verifying a foot
window containing Hello, Gota!, and installing native development dependencies.
This phase defines a Go boundary supported by that experiment. It does not repeat
backend selection or integrate a production session into main.

Required: initialization/start, dispatch, cancellation, deterministic cleanup,
typed surface/output IDs and notifications, error propagation, initial configure
policy in Go, a deterministic fake and a pure Go compositor boundary. Default
checks must work without CGO or native dependencies. Native pointers must stay in
the backend; callbacks must not execute consumer code or block on event queues.

## Alternatives and decision

| Alternative | Assessment |
| --- | --- |
| Separate Init/Start/Dispatch/Stop/Close methods | More invalid transitions and opportunities to move native calls between threads. No demonstrated independent use for these methods. |
| Backend worker plus event/command channels | Queues, cancellation handshakes and worker lifetime management before a cross-thread command requirement exists. |
| Consumer calls from CGO callbacks | Policy can block or reenter native dispatch; cleanup and callback lifetimes become harder to reason about. |
| Wrap all wlroots objects | Exposes ABI/lifetime details and speculative capabilities to policy. |
| One blocking Run, synchronous events between native calls | Selected. Matches the owner loop, supplies explicit backpressure and contains cleanup in one lexical scope. |

## Selected interface

The actual compositor-facing contract in internal/backend is:

```go
type Backend interface {
    Run(ctx context.Context, handle Handler) error
}

type Handler func(Event) (Command, error)
type SurfaceID uint64
type OutputID uint64

type ConfigureSurface struct {
    ID SurfaceID
    Width, Height int32
}
```

Event and Command are closed interfaces implemented by backend value types.
Events are Started{Socket string}, OutputAdded{ID OutputID},
OutputRemoved{ID OutputID}, and SurfaceCreated, SurfaceConfigureRequested,
SurfaceMapped, SurfaceUnmapped, SurfaceDestroyed, each with ID SurfaceID.
Pointer event/command forms, nil events and unknown variants are rejected.
A nil command means no action.
Current surface notifications represent xdg toplevels, not every wl_surface,
subsurface or popup.

ConfigureSurface must answer the current configure request with the same ID and
nonnegative logical dimensions; zero allows client choice. Mismatched IDs,
negative sizes or commands on other events return ErrInvalidCommand. This is an
initial/remap configure response, not a general resize API. If the native surface
has disappeared within the dispatch batch, C's live-ID lookup safely ignores the
obsolete response. No saved native pointer is used.

backend.Runner shares admission, stream and response validation between the fake
and native adapter. Its driver function is implementation plumbing, not another
compositor interface. Its ID/state records validate notifications, not placement,
focus or workspaces.

compositor.Run(ctx context.Context, session backend.Backend) error is the initial
pure Go consumer. It responds to configure requests with client-selected size and
wraps errors. Other events need no policy yet. No window models, layout/input API,
geometry abstraction or optional desktop component API is added.

## Lifecycle model

Ready (Go construction, no native effects) transitions to Running on the first
admitted Run, and to Stopped when that call returns after cleanup. Every admitted
call consumes the instance, including nil arguments, pre-cancellation and failed
initialization. While its owner is active, concurrent/reentrant calls return
ErrRunning without native access. Once it finishes, calls return ErrStopped.
Restart requires a new instance.

Initialization/start occur inside Run. Started is delivered exactly once, only
after successful startup, and contains the distinct socket. Initialization
failure delivers no events. The native adapter normally runs until cancellation
or error; a fake script may finish normally and return nil.

There is no separate Stop/Close method or terminal event. Cancel the context to
stop; repeated cancellation is harmless. Return from the owning Run is the
terminal boundary and guarantees cleanup is complete. Remaining IDs become
invalid even when shutdown did not deliver their destroy/remove notifications.

## Event delivery and backpressure

The Run goroutine produces and consumes events serially. Started is always first;
then native observations are delivered FIFO, including ordering between objects.
IDs are nonzero and monotonically allocated per kind within a session, never
reused after destruction. Events and commands are immutable Go values; they may
be retained without borrowing native storage or strings.

A surface is created, may request configure and map, may unmap and request
configure/map again, then is destroyed. Destruction before mapping is valid;
mapped surfaces must unmap first. Output addition precedes removal. Stream
validation rejects illegal notification sequences. It does not emulate the
Wayland configure/acknowledge/buffer protocol.

CGO callbacks translate into a fixed **256-entry** Go event buffer. They do not
call consumers, write arbitrary logs or apply responses. After native dispatch
returns, events are delivered and validated responses applied on the owner
thread before further dispatch. Overflow latches ErrEventOverflow, stops delivery
and terminates with cleanup; event loss cannot hide behind a successful return.
Native dispatch itself must finish returning before that error can be acted on.

Synchronous handlers provide backpressure without an event channel. Handlers and
the optional log writer must return promptly and must not wait for progress from
this session. A handler may cancel its context. Arbitrary blocking consumer code
cannot be forcibly interrupted and must bound its own work.

## Threading and resource ownership

experiment.New(log io.Writer) *experiment.Backend is the opt-in adapter under
linux && cgo && wlroots_poc. There is one C bridge and one Go owner loop.
Legacy experiment.Run and cmd/gota-wlroots-poc use the same adapter, preserving
the ready callback and successful timeout/signal exit behavior.

The native owner calls runtime.LockOSThread before initialization and unlocks
after destruction and handle deletion. Only the Run admission state is atomic;
event state and native operations need no mutex. There is no backend worker.
C owns native objects and listeners and retains only an integer cgo.Handle,
never a Go pointer. Callbacks use it to enqueue copied values.

On failure/cancellation the owner stops consumer delivery, drains private logs,
destroys clients while callback context is valid, removes view listeners/trees
and the new-toplevel listener, destroys scene/backend/outputs, allocator, renderer
and display, then frees the C context. Cleanup callbacks may enqueue private
notifications; these are logged outside C and never sent to the consumer.
Finally the Go handle is deleted, the thread unlocked and admission set Stopped.
The same order unwinds partial initialization. No callback can use a deleted handle.

## Shutdown and errors

Cancellation is checked before initialization, between dispatch calls and before
each consumer event. Dispatch retains the 50ms timeout. This is not a hard
shutdown deadline: native initialization/work and handlers can take longer.
There is no cross-thread native termination or session worker to leak.

The contract returns context.Canceled or context.DeadlineExceeded after cleanup
when cancellation is the cause. The legacy POC wrapper converts only those plain
results to nil for compatibility. Other failures remain errors.

The first delivery failure is latched; later delivery attempts cannot call the
consumer. Handler errors are wrapped with %w. Independent delivery/cleanup errors
may be joined. Driver errors are preserved; if no failure is reported, canceled
context determines the result. Use errors.Is. Fatal native dispatch drains
already observed notifications (e.g. output removal) before reporting its error,
unless delivery fails or cancellation has been observed. No event is delivered
after the owning Run returns.

## Packages and architectural consequences

| Package | Responsibility |
| --- | --- |
| internal/backend | Contract, typed values/errors, admission and stream validation |
| internal/backend/fake | Copied script, injected init/dispatch/configure failures, response inspection and optional context wait |
| internal/compositor | Initial configure policy through the contract, without native imports |
| internal/backend/wlroots/experiment | Adapter, bounded callback buffer, native owner and original bridge |
| cmd/gota-wlroots-poc | Existing manual executable; main Gota is unchanged |

The fake emits Started automatically, runs synchronously and optionally waits
on ctx.Done() without spawning a goroutine. Commands() returns copies for test
inspection only after the owning Run completes; a competing call returning
ErrRunning does not synchronize that inspection.

There are no new Go dependencies, plugin/event frameworks or production native
implementation. This internal pre-1.0 contract can grow when real needs emerge.

## Testing strategy and verification evidence

Pure Go tests cover initialization, ordered lifecycle with a scripted remap,
invalid events/commands, copied data, injected errors, nil arguments,
pre-cancellation/deadline, cancellation in delivery, concurrent/reentrant calls,
repeated cancellation, rejected restart, latched errors and cleanup ordering.
The compositor is tested with the fake. Channels/context coordinate concurrent
tests; timeouts bound waits.

Five new native contract tests exercise a real foot client through compositor.Run,
retained event ordering, initialization/consumer failures, concurrent/reentrant
Run, and cancellation with a connected client. They check socket/lock removal
and suppression of consumer calls during teardown. Two display-independent
adapter tests check buffer FIFO/reuse and overflow. The original five POC
integration tests remain unchanged.

Verified environment: Fedora 45 x86_64, Go 1.27.5, GCC 16.2.1, installed wlroots
0.20.2, Wayland 1.26.0 and Pixman 0.46.2. Current protocol metadata is 1.50;
Phase 01 used SDK version 1.49. This phase used installed development files,
without the temporary SDK or dependency installation.

All five original regressions, five native contract tests and two buffer tests
passed, also with the race detector and GOEXPERIMENT=cgocheck2. Pure Go formatting,
vet, tests, race/build checks and CGO-disabled checks passed. Reproduction and
actual command results are in [development.md](../development.md#backend-interface-validation-phase-02).

## Known limitations and remaining work

The adapter still has one nested output, no input/focus policy, no general resize
or popup support, and no production session integration. Output metadata/state
changes and commands from other goroutines are not exposed. Native resize/remap,
output close/host loss and native sanitizers need broader tests; scripted fake
remapping is not native remap evidence. The fixed buffer deliberately fails on
large native bursts; supporting larger workloads requires measured limits or a
safe dispatch strategy. Go race/pointer checks do not establish C memory safety.

Next issue: **Implement nested Wayland session** using this contract. Full window
lifecycle and basic input remain separate roadmap work. Keep the experiment as
a regression reference.
