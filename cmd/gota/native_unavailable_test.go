//go:build !linux || !cgo || (!wlroots && !wlroots_poc)

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestUnsupportedNativeBuild(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run(context.Background(), []string{"--nested"}, &out, &stderr, newNativeBackend); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "make native-build") {
		t.Fatalf("status=%d out=%q err=%q", code, &out, &stderr)
	}
}
