// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/fake"
)

func TestCLIArguments(t *testing.T) {
	for _, test := range []struct {
		name   string
		args   []string
		status int
		text   string
	}{
		{"default", nil, 0, "Usage: gota"},
		{"help", []string{"--help"}, 0, "--nested"},
		{"short help", []string{"-h"}, 0, "Usage: gota"},
		{"version", []string{"--version"}, 0, "Gota " + version},
		{"unknown", []string{"--unknown"}, 2, "flag provided but not defined"},
		{"positional", []string{"nested"}, 2, "positional arguments"},
		{"trailing", []string{"--version", "extra"}, 2, "positional arguments"},
		{"mixed", []string{"--nested", "--version"}, 2, "exactly one"},
		{"mixed help", []string{"--help", "--nested"}, 2, "exactly one"},
		{"disabled action", []string{"--nested=false"}, 2, "exactly one"},
		{"invalid boolean", []string{"--nested=bad"}, 2, "invalid boolean"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			calls := 0
			code := run(context.Background(), test.args, &out, &stderr, func(io.Writer) (backend.Backend, error) { calls++; return nil, errors.New("must not initialize") })
			if code != test.status || !strings.Contains(out.String()+stderr.String(), test.text) || calls != 0 {
				t.Fatalf("status=%d factory calls=%d stdout=%q stderr=%q", code, calls, &out, &stderr)
			}
			if test.status == 0 && stderr.Len() != 0 {
				t.Fatalf("unexpected stderr: %s", &stderr)
			}
		})
	}
}

func TestCLIUsesCompositorContract(t *testing.T) {
	b := fake.New(fake.Config{Events: []backend.Event{backend.OutputAdded{ID: 1}, backend.SurfaceCreated{ID: 5}, backend.SurfaceConfigureRequested{ID: 5}, backend.SurfaceMapped{ID: 5}, backend.SurfaceUnmapped{ID: 5}, backend.SurfaceDestroyed{ID: 5}}})
	var out, stderr bytes.Buffer
	calls := 0
	code := run(context.Background(), []string{"--nested"}, &out, &stderr, func(log io.Writer) (backend.Backend, error) {
		calls++
		if log != &stderr {
			t.Error("wrong log destination")
		}
		return b, nil
	})
	if code != 0 || calls != 1 || out.String() != "GOTA_WAYLAND_DISPLAY=fake-wayland\n" || stderr.Len() != 0 {
		t.Fatalf("status=%d out=%q err=%q", code, &out, &stderr)
	}
	if !reflect.DeepEqual(b.Commands(), []backend.ConfigureSurface{{ID: 5}}) {
		t.Fatalf("core configure not applied: %v", b.Commands())
	}
}

func TestCLIFailures(t *testing.T) {
	for _, test := range []struct {
		name   string
		create backendFactory
	}{
		{"factory", func(io.Writer) (backend.Backend, error) { return nil, errors.New("factory failure") }},
		{"initialization", func(io.Writer) (backend.Backend, error) {
			return fake.New(fake.Config{InitializeError: errors.New("initialization failure")}), nil
		}},
		{"dispatch", func(io.Writer) (backend.Backend, error) {
			return fake.New(fake.Config{DispatchError: errors.New("dispatch failure")}), nil
		}},
		{"nil backend", func(io.Writer) (backend.Backend, error) { return nil, nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := run(context.Background(), []string{"--nested"}, &out, &stderr, test.create); code != 1 || stderr.Len() == 0 {
				t.Fatalf("status=%d err=%q", code, &stderr)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestCLIOutputFailure(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"--help"}, {"--nested"}} {
		var stderr bytes.Buffer
		b := fake.New(fake.Config{Events: []backend.Event{backend.SurfaceCreated{ID: 1}, backend.SurfaceConfigureRequested{ID: 1}}})
		code := run(context.Background(), args, failingWriter{}, &stderr, func(io.Writer) (backend.Backend, error) { return b, nil })
		if code != 1 || !strings.Contains(stderr.String(), "closed pipe") || len(b.Commands()) != 0 {
			t.Fatalf("status=%d err=%q", code, &stderr)
		}
	}
}

type startupBackend struct {
	entered chan struct{}
	failure error
}

func (b startupBackend) Run(ctx context.Context, _ backend.Handler) error {
	close(b.entered)
	<-ctx.Done()
	return errors.Join(ctx.Err(), b.failure)
}

func TestCLICancellationDuringStartup(t *testing.T) {
	for _, failure := range []error{nil, errors.New("native failure during cancellation")} {
		ctx, cancel := context.WithCancel(context.Background())
		entered := make(chan struct{})
		done := make(chan int, 1)
		var out, stderr bytes.Buffer
		go func() {
			done <- run(ctx, []string{"--nested"}, &out, &stderr, func(io.Writer) (backend.Backend, error) { return startupBackend{entered, failure}, nil })
		}()
		select {
		case <-entered:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("startup not entered")
		}
		cancel()
		cancel()
		select {
		case code := <-done:
			want := 0
			if failure != nil {
				want = 1
			}
			if code != want || out.Len() != 0 {
				t.Fatalf("status=%d want=%d stdout=%q err=%q", code, want, &out, &stderr)
			}
		case <-time.After(time.Second):
			t.Fatal("shutdown blocked")
		}
	}
}

func TestCancellationOnly(t *testing.T) {
	for _, test := range []struct {
		err  error
		want bool
	}{
		{nil, false}, {context.Canceled, true}, {context.DeadlineExceeded, true},
		{fmt.Errorf("wrapped: %w", context.Canceled), true},
		{errors.Join(context.Canceled, context.DeadlineExceeded), true},
		{errors.Join(context.Canceled, errors.New("native fault")), false},
		{errors.New("native fault"), false},
	} {
		if got := cancellationOnly(test.err); got != test.want {
			t.Errorf("%v: got %v", test.err, got)
		}
	}
}
