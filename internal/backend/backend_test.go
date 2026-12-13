// SPDX-License-Identifier: GPL-3.0-or-later

package backend_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/fake"
)

func ignore(backend.Event) (backend.Command, error) { return nil, nil }

func TestOrderedLifecycle(t *testing.T) {
	events := []backend.Event{
		backend.OutputAdded{ID: 1}, backend.SurfaceCreated{ID: 1},
		backend.SurfaceConfigureRequested{ID: 1}, backend.SurfaceMapped{ID: 1},
		backend.SurfaceUnmapped{ID: 1}, backend.SurfaceConfigureRequested{ID: 1},
		backend.SurfaceMapped{ID: 1}, backend.SurfaceUnmapped{ID: 1},
		backend.SurfaceDestroyed{ID: 1}, backend.SurfaceCreated{ID: 2},
		backend.SurfaceDestroyed{ID: 2}, backend.OutputRemoved{ID: 1},
	}
	b := fake.New(fake.Config{Events: events})
	var received []backend.Event
	err := b.Run(context.Background(), func(event backend.Event) (backend.Command, error) {
		received = append(received, event)
		if e, ok := event.(backend.SurfaceConfigureRequested); ok {
			return backend.ConfigureSurface{ID: e.ID, Width: 640, Height: 400}, nil
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := append([]backend.Event{backend.Started{Socket: "fake-wayland"}}, events...)
	if !reflect.DeepEqual(received, want) {
		t.Fatalf("received %v, want %v", received, want)
	}
	command := backend.ConfigureSurface{ID: 1, Width: 640, Height: 400}
	if !reflect.DeepEqual(b.Commands(), []backend.ConfigureSurface{command, command}) {
		t.Fatalf("commands: %v", b.Commands())
	}
	if err := b.Run(context.Background(), ignore); !errors.Is(err, backend.ErrStopped) {
		t.Fatalf("restart: %v", err)
	}
}

func TestInvalidEventSequences(t *testing.T) {
	created := backend.SurfaceCreated{ID: 1}
	request := backend.SurfaceConfigureRequested{ID: 1}
	mapped := backend.SurfaceMapped{ID: 1}
	tests := []struct {
		name   string
		events []backend.Event
	}{
		{"duplicate start", []backend.Event{backend.Started{Socket: "another"}}},
		{"nil", []backend.Event{nil}},
		{"pointer value", []backend.Event{&created}},
		{"zero surface", []backend.Event{backend.SurfaceCreated{}}},
		{"duplicate surface", []backend.Event{created, created}},
		{"reused surface", []backend.Event{created, backend.SurfaceDestroyed{ID: 1}, created}},
		{"map unknown", []backend.Event{mapped}},
		{"map before configure", []backend.Event{created, mapped}},
		{"unmap before map", []backend.Event{created, backend.SurfaceUnmapped{ID: 1}}},
		{"destroy unknown", []backend.Event{backend.SurfaceDestroyed{ID: 1}}},
		{"destroy while mapped", []backend.Event{created, request, mapped, backend.SurfaceDestroyed{ID: 1}}},
		{"configure while mapped", []backend.Event{created, request, mapped, request}},
		{"zero output", []backend.Event{backend.OutputAdded{}}},
		{"remove unknown output", []backend.Event{backend.OutputRemoved{ID: 1}}},
		{"reused output", []backend.Event{backend.OutputAdded{ID: 1}, backend.OutputRemoved{ID: 1}, backend.OutputAdded{ID: 1}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := fake.New(fake.Config{Events: test.events})
			if err := b.Run(context.Background(), ignore); !errors.Is(err, backend.ErrInvalidEvent) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestCommandValidation(t *testing.T) {
	for _, test := range []struct {
		name    string
		command backend.Command
	}{
		{"wrong surface", backend.ConfigureSurface{ID: 2}},
		{"negative width", backend.ConfigureSurface{ID: 1, Width: -1}},
		{"negative height", backend.ConfigureSurface{ID: 1, Height: -1}},
		{"pointer command", &backend.ConfigureSurface{ID: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := fake.New(fake.Config{Events: []backend.Event{backend.SurfaceCreated{ID: 1}, backend.SurfaceConfigureRequested{ID: 1}}})
			err := b.Run(context.Background(), func(event backend.Event) (backend.Command, error) {
				if _, ok := event.(backend.SurfaceConfigureRequested); ok {
					return test.command, nil
				}
				return nil, nil
			})
			if !errors.Is(err, backend.ErrInvalidCommand) || len(b.Commands()) != 0 {
				t.Fatalf("error=%v commands=%v", err, b.Commands())
			}
		})
	}
	t.Run("outside configure request", func(t *testing.T) {
		b := fake.New(fake.Config{})
		err := b.Run(context.Background(), func(backend.Event) (backend.Command, error) { return backend.ConfigureSurface{ID: 1}, nil })
		if !errors.Is(err, backend.ErrInvalidCommand) {
			t.Fatal(err)
		}
	})
}

func TestErrorPropagation(t *testing.T) {
	cause := errors.New("injected failure")
	for _, test := range []struct {
		name    string
		config  fake.Config
		handler backend.Handler
		calls   int
	}{
		{"initialization", fake.Config{InitializeError: cause}, ignore, 0},
		{"dispatch", fake.Config{DispatchError: cause}, ignore, 1},
		{"handler", fake.Config{Events: []backend.Event{backend.SurfaceCreated{ID: 1}}}, func(backend.Event) (backend.Command, error) { return nil, cause }, 1},
		{"configure", fake.Config{ConfigureError: cause, Events: []backend.Event{backend.SurfaceCreated{ID: 1}, backend.SurfaceConfigureRequested{ID: 1}}}, func(e backend.Event) (backend.Command, error) {
			if request, ok := e.(backend.SurfaceConfigureRequested); ok {
				return backend.ConfigureSurface{ID: request.ID}, nil
			}
			return nil, nil
		}, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := fake.New(test.config)
			calls := 0
			err := b.Run(context.Background(), func(e backend.Event) (backend.Command, error) { calls++; return test.handler(e) })
			if !errors.Is(err, cause) || calls != test.calls {
				t.Fatalf("error=%v calls=%d", err, calls)
			}
			if err := b.Run(context.Background(), ignore); !errors.Is(err, backend.ErrStopped) {
				t.Fatal(err)
			}
		})
	}
}

func TestConcurrentReentrantRunAndCancellation(t *testing.T) {
	b := fake.New(fake.Config{WaitForCancellation: true})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{})
	done := make(chan error, 1)
	var reentrant error
	calls := 0
	go func() {
		done <- b.Run(ctx, func(backend.Event) (backend.Command, error) {
			calls++
			reentrant = b.Run(ctx, ignore)
			close(entered)
			return nil, nil
		})
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("handler did not start")
	}
	if !errors.Is(reentrant, backend.ErrRunning) {
		t.Fatalf("reentrant: %v", reentrant)
	}
	if err := b.Run(ctx, ignore); !errors.Is(err, backend.ErrRunning) {
		t.Fatalf("concurrent: %v", err)
	}
	cancel()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not finish")
	}
	if calls != 1 {
		t.Fatalf("unexpected events: %d", calls)
	}
	if err := b.Run(ctx, ignore); !errors.Is(err, backend.ErrStopped) {
		t.Fatalf("after cancellation: %v", err)
	}
	if calls != 1 {
		t.Fatal("event after shutdown")
	}
}

func TestCanceledBeforeInitialization(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := fake.New(fake.Config{InitializeError: errors.New("must not initialize")})
	if err := b.Run(ctx, ignore); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	deadline, stop := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer stop()
	if err := fake.New(fake.Config{}).Run(deadline, ignore); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestCancellationStopsPendingEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := fake.New(fake.Config{Events: []backend.Event{backend.SurfaceCreated{ID: 1}}})
	calls := 0
	err := b.Run(ctx, func(backend.Event) (backend.Command, error) { calls++; cancel(); return nil, nil })
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("error=%v calls=%d", err, calls)
	}
}

func TestRunnerRejectsInvalidArguments(t *testing.T) {
	for _, test := range []struct {
		name   string
		ctx    context.Context
		handle backend.Handler
	}{
		{"nil context", nil, ignore}, {"nil handler", context.Background(), nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := fake.New(fake.Config{})
			if err := b.Run(test.ctx, test.handle); !errors.Is(err, backend.ErrInvalidArgument) {
				t.Fatal(err)
			}
			if err := b.Run(context.Background(), ignore); !errors.Is(err, backend.ErrStopped) {
				t.Fatal(err)
			}
		})
	}
}

func TestRunnerLatchesHandlerErrorAndWaitsForCleanup(t *testing.T) {
	cause, cleanupErr := errors.New("handler"), errors.New("cleanup")
	var runner backend.Runner
	cleaned, calls := false, 0
	err := runner.Run(context.Background(), func(backend.Event) (backend.Command, error) { calls++; return nil, cause }, func(ctx context.Context, emit backend.Handler) error {
		defer func() { cleaned = true }()
		_, first := emit(backend.Started{Socket: "test"})
		_, second := emit(backend.SurfaceCreated{ID: 1})
		if !errors.Is(first, cause) || !errors.Is(second, cause) {
			t.Error("delivery failure not latched")
		}
		return cleanupErr
	})
	if !cleaned || calls != 1 || !errors.Is(err, cause) || !errors.Is(err, cleanupErr) {
		t.Fatalf("cleaned=%v calls=%d err=%v", cleaned, calls, err)
	}
}

func TestRunnerRequiresStarted(t *testing.T) {
	for _, events := range [][]backend.Event{nil, {backend.OutputAdded{ID: 1}}, {backend.Started{}}} {
		var runner backend.Runner
		err := runner.Run(context.Background(), ignore, func(ctx context.Context, emit backend.Handler) error {
			for _, event := range events {
				if _, err := emit(event); err != nil {
					return err
				}
			}
			return nil
		})
		if !errors.Is(err, backend.ErrInvalidEvent) {
			t.Fatal(err)
		}
	}
}
