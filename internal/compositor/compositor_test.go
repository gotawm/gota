// SPDX-License-Identifier: GPL-3.0-or-later

package compositor_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/fake"
	"github.com/gotawm/gota/internal/compositor"
)

func TestInitialConfigurePolicy(t *testing.T) {
	b := fake.New(fake.Config{Events: []backend.Event{
		backend.OutputAdded{ID: 1}, backend.SurfaceCreated{ID: 7},
		backend.SurfaceConfigureRequested{ID: 7}, backend.SurfaceMapped{ID: 7},
		backend.SurfaceUnmapped{ID: 7}, backend.SurfaceDestroyed{ID: 7}, backend.OutputRemoved{ID: 1},
	}})
	if err := compositor.Run(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Commands(), []backend.ConfigureSurface{{ID: 7}}) {
		t.Fatalf("commands=%v", b.Commands())
	}
}

func TestSessionFailure(t *testing.T) {
	cause := errors.New("initialization")
	if err := compositor.Run(context.Background(), fake.New(fake.Config{InitializeError: cause})); !errors.Is(err, cause) {
		t.Fatal(err)
	}
	if err := compositor.Run(context.Background(), nil); !errors.Is(err, backend.ErrInvalidArgument) {
		t.Fatal(err)
	}
}
