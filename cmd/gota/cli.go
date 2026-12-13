// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/compositor"
)

const usage = `Usage: gota [--help | --version | --nested]

Simple by default. Powerful by choice.

  --help, -h  Show this help (also the default with no arguments)
  --version   Print the Gota version
  --nested    Start a native session inside the current Wayland session

Native sessions require Linux, CGO and wlroots 0.20.2; build with make native-build.
Use the announced child socket only in client-specific WAYLAND_DISPLAY overrides.
Stop a session with Ctrl-C or SIGTERM.
`

type backendFactory func(io.Writer) (backend.Backend, error)

func run(ctx context.Context, args []string, stdout, stderr io.Writer, create backendFactory) int {
	flags := flag.NewFlagSet("gota", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	var help, showVersion, nested bool
	flags.BoolVar(&help, "help", false, "show help")
	flags.BoolVar(&help, "h", false, "show help")
	flags.BoolVar(&showVersion, "version", false, "show version")
	flags.BoolVar(&nested, "nested", false, "start nested Wayland")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	choices := 0
	for _, selected := range []bool{help, showVersion, nested} {
		if selected {
			choices++
		}
	}
	if flags.NArg() != 0 || choices > 1 || (len(args) > 0 && choices == 0) {
		fmt.Fprintln(stderr, "choose exactly one of --help, --version or --nested; positional arguments are not supported")
		return 2
	}
	if help || len(args) == 0 {
		if _, err := fmt.Fprint(stdout, usage); err != nil {
			return report(stderr, err)
		}
		return 0
	}
	if showVersion {
		if _, err := fmt.Fprintf(stdout, "Gota %s\n", version); err != nil {
			return report(stderr, err)
		}
		return 0
	}
	session, err := create(stderr)
	if err != nil {
		return report(stderr, err)
	}
	err = compositor.Run(ctx, announcedBackend{Backend: session, output: stdout})
	if err == nil || (ctx.Err() != nil && cancellationOnly(err)) {
		return 0
	}
	return report(stderr, err)
}

func report(output io.Writer, err error) int {
	fmt.Fprintf(output, "gota: %v\n", err)
	return 1
}

// This decorator announces a typed Started event, then forwards every event and
// command through the core. It does not expose native details or add policy.
type announcedBackend struct {
	backend.Backend
	output io.Writer
}

func (b announcedBackend) Run(ctx context.Context, handle backend.Handler) error {
	if b.Backend == nil {
		return backend.ErrInvalidArgument
	}
	return b.Backend.Run(ctx, func(event backend.Event) (backend.Command, error) {
		if started, ok := event.(backend.Started); ok {
			if _, err := fmt.Fprintf(b.output, "GOTA_WAYLAND_DISPLAY=%s\n", started.Socket); err != nil {
				return nil, fmt.Errorf("announce child socket: %w", err)
			}
		}
		return handle(event)
	})
}

// Cancellation is successful only if every error leaf is cancellation. A joined
// native failure must retain its nonzero status even when a signal also arrived.
func cancellationOnly(err error) bool {
	if err == context.Canceled || err == context.DeadlineExceeded {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !cancellationOnly(child) {
				return false
			}
		}
		return true
	}
	if child := errors.Unwrap(err); child != nil {
		return cancellationOnly(child)
	}
	return false
}
