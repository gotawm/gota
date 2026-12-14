//go:build linux && cgo && (wlroots || wlroots_poc)

// SPDX-License-Identifier: GPL-3.0-or-later

// Package experiment preserves the original POC entry point using the shared backend.
package experiment

import (
	"context"
	"io"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/wlroots"
)

// Backend and New preserve the Phase 02 adapter entry point without native duplication.
type Backend = wlroots.Backend

func New(log io.Writer) *Backend { return wlroots.New(log) }

// Run preserves the POC's ready callback and successful normal cancellation.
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
