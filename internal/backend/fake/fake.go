// SPDX-License-Identifier: GPL-3.0-or-later

// Package fake supplies deterministic session scripts, not native emulation.
package fake

import (
	"context"
	"slices"

	"github.com/gotawm/gota/internal/backend"
)

type Config struct {
	Events              []backend.Event // Started is emitted automatically before this script.
	InitializeError     error
	DispatchError       error // Returned after the script, before waiting.
	ConfigureError      error
	WaitForCancellation bool
}

type Backend struct {
	runner   backend.Runner
	config   Config
	commands []backend.ConfigureSurface
}

var _ backend.Backend = (*Backend)(nil)

func New(config Config) *Backend {
	config.Events = slices.Clone(config.Events)
	return &Backend{config: config}
}

// Commands returns a copy of applied responses. Call only after the owning Run
// has completed, not after a competing call returned ErrRunning.
func (b *Backend) Commands() []backend.ConfigureSurface { return slices.Clone(b.commands) }

func (b *Backend) Run(ctx context.Context, handle backend.Handler) error {
	return b.runner.Run(ctx, handle, func(ctx context.Context, emit backend.Handler) error {
		if b.config.InitializeError != nil {
			return b.config.InitializeError
		}
		if _, err := emit(backend.Started{Socket: "fake-wayland"}); err != nil {
			return err
		}
		for _, event := range b.config.Events {
			command, err := emit(event)
			if err != nil {
				return err
			}
			if command != nil {
				if b.config.ConfigureError != nil {
					return b.config.ConfigureError
				}
				b.commands = append(b.commands, command.(backend.ConfigureSurface))
			}
		}
		if b.config.DispatchError != nil {
			return b.config.DispatchError
		}
		if b.config.WaitForCancellation {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	})
}
