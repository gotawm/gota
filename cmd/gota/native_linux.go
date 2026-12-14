//go:build linux && cgo && (wlroots || wlroots_poc)

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/wlroots"
)

func newNativeBackend(log io.Writer) (backend.Backend, error) { return wlroots.New(log), nil }
