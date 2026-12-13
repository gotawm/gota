//go:build linux && cgo && (wlroots || wlroots_poc)

// SPDX-License-Identifier: GPL-3.0-or-later

package wlroots

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/compositor"
)

func discardEvent(backend.Event) (backend.Command, error) { return nil, nil }

func requireNative(t *testing.T) {
	t.Helper()
	if os.Getenv("GOTA_NATIVE_TEST") != "1" {
		t.Skip("real nested session required; run make native-test")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		t.Fatal("native tests require an existing Wayland session")
	}
}

func assertSocketRemoved(t *testing.T, socket string) {
	t.Helper()
	if socket == "" {
		t.Fatal("no child socket")
	}
	for _, suffix := range []string{"", ".lock"} {
		if _, err := os.Stat(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), socket+suffix)); !os.IsNotExist(err) {
			t.Fatalf("resource remains: %s%s: %v", socket, suffix, err)
		}
	}
}

// Observe the contract in the harness without adding an observer API to the core.
type observedBackend struct {
	backend.Backend
	observe func(backend.Event)
}

func (b observedBackend) Run(ctx context.Context, handle backend.Handler) error {
	return b.Backend.Run(ctx, func(event backend.Event) (backend.Command, error) { b.observe(event); return handle(event) })
}

func TestNativeContractThroughCompositor(t *testing.T) {
	requireNative(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	clientCtx, stopClient := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopClient()
	b := New(nil)
	var events []backend.Event
	var socket string
	var client *exec.Cmd
	var startErr error
	err := compositor.Run(ctx, observedBackend{Backend: b, observe: func(event backend.Event) {
		events = append(events, event)
		switch e := event.(type) {
		case backend.Started:
			socket = e.Socket
			client = exec.CommandContext(clientCtx, "foot", "--config=/dev/null", "--", "sh", "-c", "printf 'Gota backend contract\\n'; sleep 1")
			client.Env = append(os.Environ(), "WAYLAND_DISPLAY="+socket)
			startErr = client.Start()
			if startErr != nil {
				cancel()
			}
		case backend.SurfaceDestroyed:
			cancel()
		}
	}})
	if startErr != nil {
		t.Fatal(startErr)
	}
	if client == nil {
		t.Fatalf("no client started: %v", err)
	}
	if clientErr := client.Wait(); clientErr != nil {
		t.Fatalf("client: %v; backend: %v", clientErr, err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected event-driven cancellation, got %v", err)
	}
	want := []backend.Event{
		backend.Started{Socket: socket}, backend.OutputAdded{ID: 1}, backend.SurfaceCreated{ID: 1},
		backend.SurfaceConfigureRequested{ID: 1}, backend.SurfaceMapped{ID: 1}, backend.SurfaceUnmapped{ID: 1}, backend.SurfaceDestroyed{ID: 1},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events=%v, want=%v", events, want)
	}
	assertSocketRemoved(t, socket)
	if err := b.Run(context.Background(), discardEvent); !errors.Is(err, backend.ErrStopped) {
		t.Fatalf("restart=%v", err)
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatal("events changed after shutdown")
	}
}

func TestNativeContractShutdownWithClient(t *testing.T) {
	requireNative(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	clientCtx, stopClient := context.WithTimeout(context.Background(), 7*time.Second)
	defer stopClient()
	b := New(nil)
	var events []backend.Event
	var socket string
	var client *exec.Cmd
	var startErr error
	err := b.Run(ctx, func(event backend.Event) (backend.Command, error) {
		events = append(events, event)
		switch e := event.(type) {
		case backend.Started:
			socket = e.Socket
			client = exec.CommandContext(clientCtx, "foot", "--config=/dev/null", "--", "sleep", "4")
			client.Env = append(os.Environ(), "WAYLAND_DISPLAY="+socket)
			startErr = client.Start()
			if startErr != nil {
				cancel()
			}
		case backend.SurfaceConfigureRequested:
			return backend.ConfigureSurface{ID: e.ID}, nil
		case backend.SurfaceMapped:
			cancel()
			cancel()
		}
		return nil, nil
	})
	if startErr != nil {
		t.Fatal(startErr)
	}
	if client == nil {
		t.Fatalf("no client: %v", err)
	}
	_ = client.Wait() // A disconnect may give the client a nonzero exit status.
	if clientCtx.Err() != nil {
		t.Fatal("client failed to exit after server shutdown")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(events) != 5 || events[4] != (backend.SurfaceMapped{ID: 1}) {
		t.Fatalf("events during cleanup or missing map: %v", events)
	}
	assertSocketRemoved(t, socket)
}

func TestNativeContractHandlerFailure(t *testing.T) {
	requireNative(t)
	cause := errors.New("consumer failure")
	b := New(nil)
	var socket string
	calls := 0
	err := b.Run(context.Background(), func(event backend.Event) (backend.Command, error) {
		calls++
		if start, ok := event.(backend.Started); ok {
			socket = start.Socket
		}
		return nil, cause
	})
	if !errors.Is(err, cause) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	assertSocketRemoved(t, socket)
	if err := b.Run(context.Background(), discardEvent); !errors.Is(err, backend.ErrStopped) {
		t.Fatal(err)
	}
}

func TestNativeContractConcurrentRun(t *testing.T) {
	requireNative(t)
	b := New(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entered, done := make(chan struct{}), make(chan error, 1)
	var socket string
	var reentrant error
	go func() {
		done <- b.Run(ctx, func(event backend.Event) (backend.Command, error) {
			if start, ok := event.(backend.Started); ok {
				socket = start.Socket
				reentrant = b.Run(ctx, discardEvent)
				close(entered)
			}
			return nil, nil
		})
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("early exit: %v", err)
	case <-time.After(6 * time.Second):
		t.Fatal("no Started")
	}
	if !errors.Is(reentrant, backend.ErrRunning) {
		t.Fatalf("reentrant=%v", reentrant)
	}
	if err := b.Run(ctx, discardEvent); !errors.Is(err, backend.ErrRunning) {
		t.Fatalf("concurrent=%v", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown stalled")
	}
	assertSocketRemoved(t, socket)
}

func TestNativeContractInitializationFailure(t *testing.T) {
	requireNative(t)
	t.Setenv("WAYLAND_DISPLAY", "gota-contract-nonexistent-host")
	b := New(nil)
	calls := 0
	err := b.Run(context.Background(), func(backend.Event) (backend.Command, error) { calls++; return nil, nil })
	if err == nil || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	if err := b.Run(context.Background(), discardEvent); !errors.Is(err, backend.ErrStopped) {
		t.Fatal(err)
	}
}

func TestPendingBufferFIFOAndReuse(t *testing.T) {
	p := &probe{log: io.Discard}
	want := []backend.Event{backend.SurfaceCreated{ID: 1}, backend.SurfaceDestroyed{ID: 1}}
	for range 2 {
		for _, event := range want {
			p.enqueue(event)
		}
		var got []backend.Event
		if err := p.deliver(func(event backend.Event) (backend.Command, error) { got = append(got, event); return nil, nil }); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) || p.count != 0 || p.next != 0 {
			t.Fatalf("events=%v count=%d next=%d", got, p.count, p.next)
		}
		for _, retained := range p.events {
			if retained != nil {
				t.Fatal("consumed event retained")
			}
		}
	}
}

func TestPendingBufferOverflow(t *testing.T) {
	p := &probe{log: io.Discard}
	for i := range pendingEventLimit + 2 {
		p.enqueue(backend.SurfaceCreated{ID: backend.SurfaceID(i + 1)})
	}
	calls := 0
	err := p.deliver(func(backend.Event) (backend.Command, error) { calls++; return nil, nil })
	if !errors.Is(err, backend.ErrEventOverflow) || p.count != pendingEventLimit || calls != 0 {
		t.Fatalf("err=%v count=%d calls=%d", err, p.count, calls)
	}
}
