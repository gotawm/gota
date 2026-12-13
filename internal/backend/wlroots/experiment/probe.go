//go:build linux && cgo && wlroots_poc

// SPDX-License-Identifier: GPL-3.0-or-later

// Package experiment validates native integration; it is not a backend contract.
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
)

type probe struct {
	native *C.struct_gota_probe
	log    io.Writer
	mapped uint64
}

// Run owns all native calls on one OS thread until cleanup completes. Cancellation
// is polled at most every 50ms during dispatch; initialization can take longer.
// ready receives a copied socket name, never a native pointer. It must not block.
func Run(ctx context.Context, log io.Writer, ready func(string)) error {
	if os.Geteuid() == 0 {
		return errors.New("run the nested experiment as a regular user")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		return errors.New("nested testing requires host WAYLAND_DISPLAY and XDG_RUNTIME_DIR")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := &probe{log: log}
	handle := cgo.NewHandle(p)
	defer handle.Delete() // Runs after all native listeners have been removed.
	p.native = C.gota_probe_create(C.uintptr_t(handle))
	if p.native == nil {
		return errors.New("allocate native probe")
	}
	defer func() {
		C.gota_probe_destroy(p.native)
		p.native = nil
	}()
	if err := p.err(); err != nil {
		return err
	}
	if !bool(C.gota_probe_start(p.native)) {
		return p.err()
	}
	ready(C.GoString(C.gota_probe_socket(p.native)))
	for ctx.Err() == nil {
		if !bool(C.gota_probe_dispatch(p.native)) {
			return p.err()
		}
	}
	fmt.Fprintf(log, "scene_commits=%d mapped_surfaces=%d\n", uint64(C.gota_probe_frames(p.native)), p.mapped)
	return nil
}

func (p *probe) err() error {
	if message := C.gota_probe_error(p.native); message != nil {
		return fmt.Errorf("wlroots experiment: %s", C.GoString(message))
	}
	return nil
}

//export gotaProbeEvent
func gotaProbeEvent(handle C.uintptr_t, event C.int, id C.uint64_t) {
	p := cgo.Handle(handle).Value().(*probe)
	switch event {
	case C.GOTA_INITIAL_COMMIT:
		// Experimental Go policy: let the client choose its initial size. The
		// native scene tracks mapping and buffer lifetime, with no layouts.
		C.gota_probe_configure(p.native, id, 0, 0)
		fmt.Fprintf(p.log, "surface=%d configure\n", uint64(id))
	case C.GOTA_MAP:
		p.mapped++
		fmt.Fprintf(p.log, "surface=%d map\n", uint64(id))
	case C.GOTA_UNMAP:
		fmt.Fprintf(p.log, "surface=%d unmap\n", uint64(id))
	case C.GOTA_DESTROY:
		fmt.Fprintf(p.log, "surface=%d destroy\n", uint64(id))
	}
}
