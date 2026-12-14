//go:build !linux || !cgo || (!wlroots && !wlroots_poc)

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"io"

	"github.com/gotawm/gota/internal/backend"
)

func newNativeBackend(io.Writer) (backend.Backend, error) {
	return nil, errors.New("native Wayland is unavailable in this build; use Linux, CGO and make native-build with wlroots 0.20.2 development files")
}
