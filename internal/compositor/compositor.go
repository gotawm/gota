// SPDX-License-Identifier: GPL-3.0-or-later

// Package compositor owns session-local window state and configure policy.
package compositor

import (
	"context"
	"fmt"

	"github.com/gotawm/gota/internal/backend"
)

type windowState uint8

const (
	created windowState = iota + 1
	configurePending
	mapped
	unmapped
)

// One entry per live xdg toplevel, including roles currently without a buffer.
// Only Run's synchronous event handler may read or update this registry.
type windows map[backend.SurfaceID]windowState

func Run(ctx context.Context, session backend.Backend) error {
	return make(windows).run(ctx, session)
}

func (w windows) run(ctx context.Context, session backend.Backend) error {
	defer clear(w) // Shutdown can end delivery with live roles in any state.
	if session == nil {
		return backend.ErrInvalidArgument
	}
	if err := session.Run(ctx, w.handle); err != nil {
		return fmt.Errorf("compositor session: %w", err)
	}
	return nil
}

// Runner validates IDs and transitions before delivery. Keep policy on the
// same goroutine and let wlroots handle configure serials and acknowledgements.
func (w windows) handle(event backend.Event) (backend.Command, error) {
	switch e := event.(type) {
	case backend.SurfaceCreated:
		w[e.ID] = created
	case backend.SurfaceConfigureRequested:
		w[e.ID] = configurePending
		return backend.ConfigureSurface{ID: e.ID}, nil
	case backend.SurfaceMapped:
		w[e.ID] = mapped
	case backend.SurfaceUnmapped:
		w[e.ID] = unmapped
	case backend.SurfaceDestroyed:
		delete(w, e.ID)
	}
	return nil, nil
}
