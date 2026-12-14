// SPDX-License-Identifier: GPL-3.0-or-later

package compositor

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/fake"
)

// Inspect the registry synchronously, after policy and before the next event.
type observed struct {
	backend.Backend
	after func(backend.Event)
}

func (b observed) Run(ctx context.Context, handle backend.Handler) error {
	return b.Backend.Run(ctx, func(event backend.Event) (backend.Command, error) {
		command, err := handle(event)
		b.after(event)
		return command, err
	})
}

func TestWindowsAcrossMappingCycles(t *testing.T) {
	steps := []struct {
		event backend.Event
		want  windows
	}{
		{backend.SurfaceCreated{ID: 1}, windows{1: created}},
		{backend.SurfaceConfigureRequested{ID: 1}, windows{1: configurePending}},
		{backend.SurfaceMapped{ID: 1}, windows{1: mapped}},
		{backend.SurfaceCreated{ID: 2}, windows{1: mapped, 2: created}},
		{backend.SurfaceConfigureRequested{ID: 2}, windows{1: mapped, 2: configurePending}},
		{backend.SurfaceUnmapped{ID: 1}, windows{1: unmapped, 2: configurePending}},
		{backend.SurfaceMapped{ID: 2}, windows{1: unmapped, 2: mapped}},
		{backend.SurfaceConfigureRequested{ID: 1}, windows{1: configurePending, 2: mapped}},
		{backend.SurfaceMapped{ID: 1}, windows{1: mapped, 2: mapped}},
		{backend.SurfaceUnmapped{ID: 2}, windows{1: mapped, 2: unmapped}},
		{backend.SurfaceDestroyed{ID: 2}, windows{1: mapped}},
		{backend.SurfaceCreated{ID: 3}, windows{1: mapped, 3: created}},
		{backend.SurfaceDestroyed{ID: 3}, windows{1: mapped}},
		{backend.SurfaceCreated{ID: 4}, windows{1: mapped, 4: created}},
		{backend.SurfaceConfigureRequested{ID: 4}, windows{1: mapped, 4: configurePending}},
		{backend.SurfaceDestroyed{ID: 4}, windows{1: mapped}},
		{backend.SurfaceUnmapped{ID: 1}, windows{1: unmapped}},
		{backend.SurfaceDestroyed{ID: 1}, windows{}},
	}
	var events []backend.Event
	for _, step := range steps {
		events = append(events, step.event)
	}
	b := fake.New(fake.Config{Events: events})
	w := make(windows)
	i := 0
	err := w.run(t.Context(), observed{b, func(event backend.Event) {
		if _, ok := event.(backend.Started); ok {
			return
		}
		if i >= len(steps) || event != steps[i].event || !maps.Equal(w, steps[i].want) {
			t.Fatalf("step %d: event %v windows %v", i, event, w)
		}
		i++
	}})
	if err != nil || i != len(steps) {
		t.Fatalf("steps=%d err=%v", i, err)
	}
	if !slices.Equal(b.Commands(), []backend.ConfigureSurface{{ID: 1}, {ID: 2}, {ID: 1}, {ID: 4}}) {
		t.Fatal(b.Commands())
	}
}

func TestWindowRegistryDiscardedOnReturn(t *testing.T) {
	failure := errors.New("injected")
	create := backend.SurfaceCreated{ID: 7}
	request := backend.SurfaceConfigureRequested{ID: 7}
	show := backend.SurfaceMapped{ID: 7}
	for _, tc := range []struct {
		name   string
		config fake.Config
		cancel bool
		want   error
		valid  int
	}{
		{"stop with mapped window", fake.Config{Events: []backend.Event{create, request, show}}, false, nil, 3},
		{"cancel with mapped window", fake.Config{Events: []backend.Event{create, request, show}, WaitForCancellation: true}, true, context.Canceled, 3},
		{"dispatch failure", fake.Config{Events: []backend.Event{create, request, show}, DispatchError: failure}, false, failure, 3},
		{"configure failure", fake.Config{Events: []backend.Event{create, request}, ConfigureError: failure}, false, failure, 2},
		{"duplicate create", fake.Config{Events: []backend.Event{create, create}}, false, backend.ErrInvalidEvent, 1},
		{"zero ID", fake.Config{Events: []backend.Event{backend.SurfaceCreated{}}}, false, backend.ErrInvalidEvent, 0},
		{"map before configure", fake.Config{Events: []backend.Event{create, show}}, false, backend.ErrInvalidEvent, 1},
		{"stale notification", fake.Config{Events: []backend.Event{create, backend.SurfaceDestroyed{ID: 7}, request}}, false, backend.ErrInvalidEvent, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			w := make(windows)
			n := 0
			err := w.run(ctx, observed{fake.New(tc.config), func(e backend.Event) {
				if _, ok := e.(backend.Started); ok {
					return
				}
				n++
				if tc.cancel && e == show {
					cancel()
				}
			}})
			if !errors.Is(err, tc.want) || len(w) != 0 || n != tc.valid {
				t.Fatalf("err=%v windows=%v delivered=%d", err, w, n)
			}
		})
	}
}
