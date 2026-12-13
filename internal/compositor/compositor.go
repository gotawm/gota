// SPDX-License-Identifier: GPL-3.0-or-later

// Package compositor coordinates backend events and Go policy. It has no native
// imports. This initial boundary only chooses the client-selected initial size.
package compositor

import (
	"context"
	"fmt"

	"github.com/gotawm/gota/internal/backend"
)

func Run(ctx context.Context, session backend.Backend) error {
	if session == nil {
		return backend.ErrInvalidArgument
	}
	err := session.Run(ctx, func(event backend.Event) (backend.Command, error) {
		if request, ok := event.(backend.SurfaceConfigureRequested); ok {
			return backend.ConfigureSurface{ID: request.ID}, nil
		}
		return nil, nil
	})
	if err != nil {
		return fmt.Errorf("compositor session: %w", err)
	}
	return nil
}
