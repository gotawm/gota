// SPDX-License-Identifier: GPL-3.0-or-later

package backend

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
)

// Runner is shared session/stream validation for backend implementations. Its
// zero value is ready. Do not copy it after use. Only the admission state is
// atomic: the driver and handler must run serially on the calling goroutine.
type Runner struct{ state atomic.Uint32 }

// Run calls drive once. drive owns initialization/cleanup and must not retain
// the checked handler or invoke it from another goroutine or a native callback.
// It must stop on handler error and apply each command before further dispatch.
func (r *Runner) Run(ctx context.Context, handle Handler, drive func(context.Context, Handler) error) error {
	if !r.state.CompareAndSwap(0, 1) {
		if r.state.Load() == 1 {
			return ErrRunning
		}
		return ErrStopped
	}
	defer r.state.Store(2)
	if ctx == nil || handle == nil || drive == nil {
		return ErrInvalidArgument
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	stream := eventStream{surfaces: make(map[SurfaceID]surfaceState), outputs: make(map[OutputID]bool)}
	var deliveryErr error
	err := drive(ctx, func(event Event) (Command, error) {
		if deliveryErr != nil {
			return nil, deliveryErr
		}
		if deliveryErr = ctx.Err(); deliveryErr != nil {
			return nil, deliveryErr
		}
		if deliveryErr = stream.accept(event); deliveryErr != nil {
			return nil, deliveryErr
		}
		command, err := handle(event)
		if err != nil {
			deliveryErr = fmt.Errorf("handle backend event: %w", err)
			return nil, deliveryErr
		}
		if command != nil {
			configure, ok := command.(ConfigureSurface)
			request, requested := event.(SurfaceConfigureRequested)
			if !ok || !requested || configure.ID != request.ID || configure.Width < 0 || configure.Height < 0 {
				deliveryErr = ErrInvalidCommand
				return nil, deliveryErr
			}
		}
		return command, nil
	})
	if deliveryErr != nil {
		if err != nil {
			if errors.Is(err, deliveryErr) {
				return err
			}
			return errors.Join(deliveryErr, err)
		}
		return deliveryErr
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !stream.started {
		return fmt.Errorf("%w: missing Started", ErrInvalidEvent)
	}
	return nil
}

type surfaceState uint8

const (
	created surfaceState = iota + 1
	configureRequested
	mapped
	unmapped
)

// These records validate notifications, not window-management policy. Dead
// objects are removed; high-water IDs prevent reuse without retaining history.
type eventStream struct {
	started     bool
	surfaces    map[SurfaceID]surfaceState
	outputs     map[OutputID]bool
	lastSurface SurfaceID
	lastOutput  OutputID
}

func (s *eventStream) accept(event Event) error {
	invalid := func() error { return fmt.Errorf("%w: %T", ErrInvalidEvent, event) }
	if e, ok := event.(Started); ok {
		if s.started || e.Socket == "" {
			return invalid()
		}
		s.started = true
		return nil
	}
	if !s.started {
		return invalid()
	}
	switch e := event.(type) {
	case OutputAdded:
		if e.ID == 0 || e.ID <= s.lastOutput {
			return invalid()
		}
		s.lastOutput, s.outputs[e.ID] = e.ID, true
	case OutputRemoved:
		if !s.outputs[e.ID] {
			return invalid()
		}
		delete(s.outputs, e.ID)
	case SurfaceCreated:
		if e.ID == 0 || e.ID <= s.lastSurface {
			return invalid()
		}
		s.lastSurface, s.surfaces[e.ID] = e.ID, created
	case SurfaceConfigureRequested:
		if state := s.surfaces[e.ID]; state != created && state != unmapped {
			return invalid()
		}
		s.surfaces[e.ID] = configureRequested
	case SurfaceMapped:
		if s.surfaces[e.ID] != configureRequested {
			return invalid()
		}
		s.surfaces[e.ID] = mapped
	case SurfaceUnmapped:
		if s.surfaces[e.ID] != mapped {
			return invalid()
		}
		s.surfaces[e.ID] = unmapped
	case SurfaceDestroyed:
		if state := s.surfaces[e.ID]; state == 0 || state == mapped {
			return invalid()
		}
		delete(s.surfaces, e.ID)
	default:
		return invalid()
	}
	return nil
}
