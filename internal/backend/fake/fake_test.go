// SPDX-License-Identifier: GPL-3.0-or-later

package fake_test

import (
	"context"
	"testing"

	"github.com/gotawm/gota/internal/backend"
	"github.com/gotawm/gota/internal/backend/fake"
)

func TestScriptAndCommandOwnership(t *testing.T) {
	events := []backend.Event{backend.SurfaceCreated{ID: 1}, backend.SurfaceConfigureRequested{ID: 1}}
	b := fake.New(fake.Config{Events: events})
	events[0] = backend.SurfaceCreated{ID: 99}
	var retained backend.Event
	err := b.Run(context.Background(), func(event backend.Event) (backend.Command, error) {
		if e, ok := event.(backend.SurfaceConfigureRequested); ok {
			retained = e
			return backend.ConfigureSurface{ID: e.ID}, nil
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	commands := b.Commands()
	if len(commands) != 1 || commands[0].ID != 1 {
		t.Fatalf("commands=%v", commands)
	}
	commands[0].ID = 99
	if b.Commands()[0].ID != 1 || retained != (backend.SurfaceConfigureRequested{ID: 1}) {
		t.Fatal("borrowed data escaped")
	}
}
