//go:build linux && cgo && wlroots_poc

// SPDX-License-Identifier: GPL-3.0-or-later

package experiment

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func requireNative(t *testing.T) {
	t.Helper()
	if os.Getenv("GOTA_NATIVE_TEST") != "1" {
		t.Skip("real nested session required; run make native-test")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		t.Fatal("native tests require an existing Wayland session")
	}
}

func TestNativeLifecycle(t *testing.T) {
	requireNative(t)
	for range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		var log bytes.Buffer
		var socket string
		err := Run(ctx, &log, func(name string) {
			socket = name
			if name == os.Getenv("WAYLAND_DISPLAY") {
				t.Error("probe reused the host socket")
			}
			cancel() // Same owner thread; repeated cancellation is harmless.
			cancel()
		})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if socket == "" {
			t.Fatal("no socket announced")
		}
		for _, suffix := range []string{"", ".lock"} {
			if _, err := os.Stat(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), socket+suffix)); !os.IsNotExist(err) {
				t.Fatalf("socket resource left after teardown: %s%s: %v", socket, suffix, err)
			}
		}
	}
}

func TestNativeClient(t *testing.T) {
	requireNative(t)
	if _, err := exec.LookPath("foot"); err != nil {
		t.Fatal("foot is required for the real client test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var log, clientLog bytes.Buffer
	var client *exec.Cmd
	var startErr error
	clientDone := make(chan error, 1)
	err := Run(ctx, &log, func(socket string) {
		client = exec.CommandContext(ctx, "foot", "--config=/dev/null", "--", "sh", "-c", "printf 'Gota native client probe\\n'; sleep 1")
		client.Env = append(os.Environ(), "WAYLAND_DISPLAY="+socket, "WAYLAND_DEBUG=client")
		client.Stdout, client.Stderr = &clientLog, &clientLog
		startErr = client.Start()
		if startErr == nil {
			go func() { clientDone <- client.Wait() }()
		}
	})
	if startErr != nil {
		t.Fatal(startErr)
	}
	if client == nil {
		t.Fatalf("probe failed before client start: %v", err)
	}
	clientErr := <-clientDone
	if err != nil || clientErr != nil {
		t.Fatalf("probe=%v client=%v\n%s\n%s", err, clientErr, &log, &clientLog)
	}
	for _, event := range []string{" configure", " map", " unmap", " destroy", "mapped_surfaces=1"} {
		if !strings.Contains(log.String(), event) {
			t.Errorf("missing %q: %s", event, &log)
		}
	}
	for _, event := range []string{"ack_configure", "wl_surface", ".attach(", "wl_callback", ".done("} {
		if !strings.Contains(clientLog.String(), event) {
			t.Errorf("missing client protocol event %q", event)
		}
	}
	// Distinguish a rendered surface frame from wl_display.sync callbacks.
	trace := clientLog.String()
	frameRequest := regexp.MustCompile(`wl_surface[#@]\d+\.frame\(new id wl_callback[#@](\d+)\)`)
	deliveredFrame := false
	for _, frame := range frameRequest.FindAllStringSubmatchIndex(trace, -1) {
		id := trace[frame[2]:frame[3]]
		done := regexp.MustCompile(`wl_callback[#@]` + id + `\.done\(`)
		if done.MatchString(trace[frame[1]:]) {
			deliveredFrame = true
			break
		}
	}
	if !deliveredFrame {
		t.Error("no surface frame request received its frame-done callback")
	}
	if strings.Contains(log.String(), "scene_commits=0 ") {
		t.Error("no scene committed")
	}
	t.Log(strings.TrimSpace(log.String()))
}

func TestNativeFailedInitialization(t *testing.T) {
	requireNative(t)
	// Changes apply only inside this test process, never to the user's shell.
	t.Setenv("WAYLAND_DISPLAY", "gota-nonexistent-host-socket")
	for range 2 {
		err := Run(context.Background(), &bytes.Buffer{}, func(string) { t.Error("unexpected ready") })
		if err == nil || !strings.Contains(err.Error(), "connect nested Wayland backend") {
			t.Fatalf("expected actionable native initialization error, got %v", err)
		}
	}
}

func TestNativeFailedSocket(t *testing.T) {
	requireNative(t)
	host := os.Getenv("WAYLAND_DISPLAY")
	if !filepath.IsAbs(host) {
		host = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), host)
	}
	t.Setenv("WAYLAND_DISPLAY", host)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "missing-runtime-directory"))
	for range 2 {
		err := Run(context.Background(), &bytes.Buffer{}, func(string) { t.Error("unexpected ready") })
		if err == nil || !strings.Contains(err.Error(), "create distinct Wayland socket") {
			t.Fatalf("expected socket error after native initialization, got %v", err)
		}
	}
}

func TestNativeShutdownWithClient(t *testing.T) {
	requireNative(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	clientCtx, stopClient := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopClient()
	var log bytes.Buffer
	var client *exec.Cmd
	var startErr error
	err := Run(ctx, &log, func(socket string) {
		client = exec.CommandContext(clientCtx, "foot", "--config=/dev/null", "--", "sleep", "4")
		client.Env = append(os.Environ(), "WAYLAND_DISPLAY="+socket)
		startErr = client.Start()
	})
	if startErr != nil {
		t.Fatal(startErr)
	}
	if client == nil {
		t.Fatalf("probe failed before client start: %v", err)
	}
	// Disconnecting a live client may give it a nonzero exit status.
	_ = client.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if clientCtx.Err() != nil {
		t.Fatal("client did not exit after server shutdown")
	}
	for _, event := range []string{" map", " destroy"} {
		if !strings.Contains(log.String(), event) {
			t.Errorf("missing %q: %s", event, &log)
		}
	}
}
