//go:build linux && cgo && wlroots_poc

// SPDX-License-Identifier: GPL-3.0-or-later

// Package experiment adapts the validated native probe to the backend contract.
// It remains isolated from the production executable.
package experiment

/*
#cgo pkg-config: wlroots-0.20 wayland-server pixman-1
#cgo CFLAGS: -DWLR_USE_UNSTABLE -Wall -Wextra -Wno-unused-parameter
#include "bridge.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/cgo"

	"github.com/gotawm/gota/internal/backend"
)

// Backend is a single-use experimental adapter. New allocates no native resources.
type Backend struct {
	runner backend.Runner
	log    io.Writer
}

var _ backend.Backend = (*Backend)(nil)

// New constructs a ready adapter. log must return promptly; nil discards logs.
func New(log io.Writer) *Backend {
	if log == nil {
		log = io.Discard
	}
	return &Backend{log: log}
}

func (b *Backend) Run(ctx context.Context, handle backend.Handler) error {
	return b.runner.Run(ctx, handle, b.run)
}

const pendingEventLimit = 256

type probe struct {
	native      *C.struct_gota_probe
	log         io.Writer
	mapped      uint64
	events      [pendingEventLimit]backend.Event
	next, count int
	eventErr    error
}

// All native operations, callbacks, delivery and cleanup belong to this thread.
// Native dispatch waits at most 50ms; initialization may block for longer.
func (b *Backend) run(ctx context.Context, emit backend.Handler) (result error) {
	if os.Geteuid() == 0 {
		return errors.New("run the nested experiment as a regular user")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		return errors.New("nested testing requires host WAYLAND_DISPLAY and XDG_RUNTIME_DIR")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	log := b.log
	if log == nil {
		log = io.Discard
	}
	p := &probe{log: log}
	handle := cgo.NewHandle(p)
	defer handle.Delete() // After native destruction and its final callbacks.
	p.native = C.gota_probe_create(C.uintptr_t(handle))
	if p.native == nil {
		return errors.New("allocate native probe")
	}
	started := false
	defer func() {
		p.flushLogs()
		if started {
			fmt.Fprintf(log, "scene_commits=%d mapped_surfaces=%d\n", uint64(C.gota_probe_frames(p.native)), p.mapped)
		}
		C.gota_probe_destroy(p.native)
		p.native = nil
		// Cleanup callbacks may still enqueue immutable notifications. Log them
		// outside C, but do not invoke the consumer during teardown.
		p.flushLogs()
		if p.eventErr != nil && !errors.Is(result, p.eventErr) {
			result = errors.Join(result, p.eventErr)
		}
	}()
	if err := p.err(); err != nil {
		return err
	}
	if !bool(C.gota_probe_start(p.native)) {
		return p.err()
	}
	started = true
	if _, err := emit(backend.Started{Socket: C.GoString(C.gota_probe_socket(p.native))}); err != nil {
		return err
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := p.deliver(emit); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !bool(C.gota_probe_dispatch(p.native)) {
			// Preserve notifications already observed (e.g. output removal)
			// before reporting a fatal native dispatch error.
			return errors.Join(p.err(), p.deliver(emit))
		}
	}
}

func (p *probe) err() error {
	if message := C.gota_probe_error(p.native); message != nil {
		return fmt.Errorf("wlroots experiment: %s", C.GoString(message))
	}
	return nil
}

func (p *probe) enqueue(event backend.Event) {
	if p.eventErr != nil {
		return
	}
	if p.count == len(p.events) {
		p.eventErr = backend.ErrEventOverflow
		return
	}
	p.events[p.count] = event
	p.count++
}

func (p *probe) deliver(emit backend.Handler) error {
	if p.eventErr != nil {
		return p.eventErr
	}
	for p.next < p.count {
		event := p.events[p.next]
		p.events[p.next] = nil
		p.next++
		p.logEvent(event)
		command, err := emit(event)
		if err != nil {
			return err
		}
		if configure, ok := command.(backend.ConfigureSurface); ok {
			// Lookup is in C-owned live objects; a surface can disappear between
			// native observation and delivery. Never retain a borrowed pointer.
			if bool(C.gota_probe_configure(p.native, C.uint64_t(configure.ID), C.int(configure.Width), C.int(configure.Height))) {
				fmt.Fprintf(p.log, "surface=%d configure\n", configure.ID)
			}
		}
		if p.eventErr != nil {
			return p.eventErr
		}
	}
	p.next, p.count = 0, 0
	return nil
}

func (p *probe) logEvent(event backend.Event) {
	switch e := event.(type) {
	case backend.SurfaceMapped:
		p.mapped++
		fmt.Fprintf(p.log, "surface=%d map\n", e.ID)
	case backend.SurfaceUnmapped:
		fmt.Fprintf(p.log, "surface=%d unmap\n", e.ID)
	case backend.SurfaceDestroyed:
		fmt.Fprintf(p.log, "surface=%d destroy\n", e.ID)
	}
}

func (p *probe) flushLogs() {
	for p.next < p.count {
		p.logEvent(p.events[p.next])
		p.events[p.next] = nil
		p.next++
	}
	p.next, p.count = 0, 0
}

// Run preserves the Phase 01 executable's callback and normal cancellation exit.
// Both entry points share the same C bridge and owner loop.
func Run(ctx context.Context, log io.Writer, ready func(string)) error {
	if ready == nil {
		return backend.ErrInvalidArgument
	}
	err := New(log).Run(ctx, func(event backend.Event) (backend.Command, error) {
		switch e := event.(type) {
		case backend.Started:
			ready(e.Socket)
		case backend.SurfaceConfigureRequested:
			return backend.ConfigureSurface{ID: e.ID}, nil
		}
		return nil, nil
	})
	if err == context.Canceled || err == context.DeadlineExceeded {
		return nil
	}
	return err
}

//export gotaProbeEvent
func gotaProbeEvent(handle C.uintptr_t, event C.int, id C.uint64_t) {
	p := cgo.Handle(handle).Value().(*probe)
	surface := backend.SurfaceID(id)
	switch event {
	case C.GOTA_CREATED:
		p.enqueue(backend.SurfaceCreated{ID: surface})
	case C.GOTA_INITIAL_COMMIT:
		p.enqueue(backend.SurfaceConfigureRequested{ID: surface})
	case C.GOTA_MAP:
		p.enqueue(backend.SurfaceMapped{ID: surface})
	case C.GOTA_UNMAP:
		p.enqueue(backend.SurfaceUnmapped{ID: surface})
	case C.GOTA_DESTROY:
		p.enqueue(backend.SurfaceDestroyed{ID: surface})
	case C.GOTA_OUTPUT_ADDED:
		p.enqueue(backend.OutputAdded{ID: backend.OutputID(id)})
	case C.GOTA_OUTPUT_REMOVED:
		p.enqueue(backend.OutputRemoved{ID: backend.OutputID(id)})
	default:
		p.eventErr = fmt.Errorf("%w: unknown native event %d", backend.ErrInvalidEvent, event)
	}
}
