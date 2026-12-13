// SPDX-License-Identifier: GPL-3.0-or-later

// Package backend defines the Go boundary between native mechanisms and policy.
package backend

import (
	"context"
	"errors"
)

var (
	ErrRunning         = errors.New("backend is already running")
	ErrStopped         = errors.New("backend has stopped; create a new instance")
	ErrInvalidArgument = errors.New("invalid backend argument")
	ErrInvalidEvent    = errors.New("invalid backend event sequence")
	ErrInvalidCommand  = errors.New("invalid backend command")
	ErrEventOverflow   = errors.New("native event buffer overflow")
)

// Backend is a single-use session. Run initializes, starts, dispatches and then
// cleans up before returning. Cancel ctx to stop; repeated cancellation is safe.
// A concurrent/reentrant Run returns ErrRunning; any later Run returns ErrStopped.
// Cancellation without another failure returns ctx.Err(). Other errors are
// returned with their identity preserved. No events are delivered after return.
type Backend interface {
	Run(ctx context.Context, handle Handler) error
}

// Handler runs synchronously on Run's goroutine, outside native callbacks.
// It must return promptly, must not wait for progress from the same backend, and
// must not call native operations. It may return one ConfigureSurface response
// to SurfaceConfigureRequested, or nil. An error terminates delivery and Run.
// Events are immutable Go values and may be retained; commands are copied values.
type Handler func(Event) (Command, error)

// IDs are nonzero, monotonically allocated per kind within one Run. They are
// never native pointers and must not be used across sessions or after Run returns.
// Current surface notifications represent xdg toplevels, not every wl_surface.
type SurfaceID uint64
type OutputID uint64

// Event is a closed set of value notifications, in native observation order.
// Started is first. Shutdown invalidates all remaining IDs; it need not synthesize
// destroy/remove events for objects still live when delivery stops.
type Event interface{ backendEvent() }

type Started struct{ Socket string }
type OutputAdded struct{ ID OutputID }
type OutputRemoved struct{ ID OutputID }
type SurfaceCreated struct{ ID SurfaceID }
type SurfaceConfigureRequested struct{ ID SurfaceID }
type SurfaceMapped struct{ ID SurfaceID }
type SurfaceUnmapped struct{ ID SurfaceID }
type SurfaceDestroyed struct{ ID SurfaceID }

func (Started) backendEvent()                   {}
func (OutputAdded) backendEvent()               {}
func (OutputRemoved) backendEvent()             {}
func (SurfaceCreated) backendEvent()            {}
func (SurfaceConfigureRequested) backendEvent() {}
func (SurfaceMapped) backendEvent()             {}
func (SurfaceUnmapped) backendEvent()           {}
func (SurfaceDestroyed) backendEvent()          {}

type Command interface{ backendCommand() }

// ConfigureSurface responds only to the current SurfaceConfigureRequested ID.
// Sizes are nonnegative logical dimensions; 0 lets the client choose. This is
// not a general resize API. If the surface disappeared during native dispatch,
// the backend safely ignores the obsolete response instead of using a stale
// native object. Returning nil leaves the configure request unanswered.
type ConfigureSurface struct {
	ID            SurfaceID
	Width, Height int32
}

func (ConfigureSurface) backendCommand() {}
