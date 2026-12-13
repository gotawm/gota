//go:build linux && cgo && wlroots_poc

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gotawm/gota/internal/backend/wlroots/experiment"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	duration := flag.Duration("duration", 15*time.Second, "stop after this duration (must be positive)")
	flag.Parse()
	if *duration <= 0 || flag.NArg() != 0 {
		return fmt.Errorf("use -duration with a positive duration and no positional arguments")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *duration)
	defer cancel()
	return experiment.Run(ctx, os.Stderr, func(socket string) {
		fmt.Printf("GOTA_POC_SOCKET=%s\n", socket)
	})
}
