//go:build linux && cgo && (wlroots || wlroots_poc)

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Notifications coalesce; the complete bounded output remains available under
// the mutex. This avoids polling/sleeps and blocking a child's output pipe.
type processOutput struct {
	mu      sync.Mutex
	data    bytes.Buffer
	changed chan struct{}
}

func (o *processOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	if o.data.Len()+len(p) > 1<<20 {
		o.mu.Unlock()
		return 0, io.ErrShortBuffer
	}
	n, err := o.data.Write(p)
	o.mu.Unlock()
	select {
	case o.changed <- struct{}{}:
	default:
	}
	return n, err
}

func (o *processOutput) snapshot() string { o.mu.Lock(); defer o.mu.Unlock(); return o.data.String() }

type testProcess struct {
	cmd         *exec.Cmd
	ctx         context.Context
	out, stderr *processOutput
	done        chan struct{}
	err         error // Read only after done closes.
	runtimeDir  string
}

func nativeExecutable(t *testing.T) string {
	t.Helper()
	if os.Getenv("GOTA_NATIVE_TEST") != "1" {
		t.Skip("run make native-test in an existing Wayland session")
	}
	path := os.Getenv("GOTA_TEST_BINARY")
	if !filepath.IsAbs(path) {
		t.Fatal("GOTA_TEST_BINARY must name the built native executable; run make native-test")
	}
	return path
}

func processEnv(overrides map[string]string) []string {
	var result []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if _, replaced := overrides[key]; !replaced && key != "WAYLAND_SOCKET" {
			result = append(result, value)
		}
	}
	for key, value := range overrides {
		if value != "" {
			result = append(result, key+"="+value)
		}
	}
	return result
}

func startProcess(t *testing.T, ctx context.Context, binary string, args []string, env map[string]string) *testProcess {
	t.Helper()
	return startProcessInput(t, ctx, binary, args, env, nil)
}

func startProcessInput(t *testing.T, ctx context.Context, binary string, args []string, env map[string]string, input *os.File) *testProcess {
	t.Helper()
	childCtx, cancel := context.WithCancel(ctx)
	p := &testProcess{cmd: exec.CommandContext(childCtx, binary, args...), ctx: childCtx, done: make(chan struct{}), out: &processOutput{changed: make(chan struct{}, 1)}, stderr: &processOutput{changed: make(chan struct{}, 1)}}
	if input != nil {
		p.cmd.Stdin = input
	}
	p.cmd.Env = processEnv(env)
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.stderr
	// Even a failing test first requests graceful native cleanup. WaitDelay
	// bounds an unresponsive child without making SIGKILL the normal timeout path.
	p.cmd.Cancel = func() error { return p.cmd.Process.Signal(syscall.SIGTERM) }
	p.cmd.WaitDelay = 2 * time.Second
	if err := p.cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	go func() { p.err = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-p.done:
		case <-time.After(2 * time.Second):
			_ = p.cmd.Process.Kill()
			t.Error("child process failed to finish")
		}
	})
	return p
}

func (p *testProcess) wait(t *testing.T) error {
	t.Helper()
	select {
	case <-p.done:
		return p.err
	case <-p.ctx.Done():
		t.Fatalf("process timeout: stdout=%s stderr=%s", p.out.snapshot(), p.stderr.snapshot())
		return p.ctx.Err()
	}
}

func (p *testProcess) await(t *testing.T, output *processOutput, predicate func(string) bool) string {
	t.Helper()
	for {
		value := output.snapshot()
		if predicate(value) {
			return value
		}
		select {
		case <-output.changed:
		case <-p.done:
			value = output.snapshot()
			if predicate(value) {
				return value
			}
			t.Fatalf("early exit (%v): stdout=%s stderr=%s", p.err, p.out.snapshot(), p.stderr.snapshot())
		case <-p.ctx.Done():
			t.Fatalf("waiting for output: stdout=%s stderr=%s", p.out.snapshot(), p.stderr.snapshot())
		}
	}
}

func childSocket(output string) string {
	end := strings.LastIndex(output, "\n")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(output[:end], "\n") {
		if socket, found := strings.CutPrefix(line, "GOTA_WAYLAND_DISPLAY="); found {
			return socket
		}
	}
	return ""
}

func (p *testProcess) socket(t *testing.T) string {
	return childSocket(p.await(t, p.out, func(s string) bool { return childSocket(s) != "" }))
}

func startSession(t *testing.T, ctx context.Context, binary, host string) *testProcess {
	t.Helper()
	if !filepath.IsAbs(host) {
		host = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), host)
	}
	runtimeDir := t.TempDir()
	p := startProcess(t, ctx, binary, []string{"--nested"}, map[string]string{"WLR_RENDERER": "pixman", "WAYLAND_DISPLAY": host, "XDG_RUNTIME_DIR": runtimeDir})
	p.runtimeDir = runtimeDir
	return p
}

func assertSocketGone(t *testing.T, p *testProcess, socket string) {
	t.Helper()
	for _, suffix := range []string{"", ".lock"} {
		if _, err := os.Stat(filepath.Join(p.runtimeDir, socket+suffix)); !os.IsNotExist(err) {
			t.Fatalf("socket resource remains: %s%s: %v", socket, suffix, err)
		}
	}
}

func signalProcess(t *testing.T, p *testProcess, signal os.Signal) {
	t.Helper()
	if err := p.cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
}

func TestNativeExecutableInformation(t *testing.T) {
	binary := nativeExecutable(t)
	for _, args := range [][]string{nil, {"--help"}, {"--version"}, {"--unknown"}, {"--nested", "--version"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		p := startProcess(t, ctx, binary, args, map[string]string{"WAYLAND_DISPLAY": "", "XDG_RUNTIME_DIR": ""})
		err := p.wait(t)
		invalid := len(args) > 0 && (args[0] == "--unknown" || len(args) > 1)
		if invalid {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Fatalf("invalid arguments: %v", err)
			}
		} else if err != nil {
			t.Fatalf("information command initialized native resources: %v: %s", err, p.stderr.snapshot())
		}
		if strings.Contains(p.out.snapshot(), "GOTA_WAYLAND_DISPLAY=") {
			t.Fatal("information command announced a session")
		}
		cancel()
	}
}

func TestNativeExecutableInitializationFailures(t *testing.T) {
	binary := nativeExecutable(t)
	host := os.Getenv("WAYLAND_DISPLAY")
	if !filepath.IsAbs(host) {
		host = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), host)
	}
	for _, test := range []struct {
		name    string
		env     map[string]string
		message string
	}{
		{"no host", map[string]string{"WAYLAND_DISPLAY": ""}, "requires host WAYLAND_DISPLAY"},
		{"missing host socket", map[string]string{"WAYLAND_DISPLAY": "gota-executable-nonexistent-host"}, "connect nested Wayland backend"},
		// The missing render node fails before creating a GPU renderer. Unknown
		// renderer names select auto; software-only GLES2 can also initialize.
		{"renderer", map[string]string{"WLR_RENDERER": "gles2", "WLR_RENDERER_FORCE_SOFTWARE": "", "WLR_RENDER_DRM_DEVICE": filepath.Join(t.TempDir(), "missing-render-node")}, "create renderer"},
		{"socket", map[string]string{"WAYLAND_DISPLAY": host, "XDG_RUNTIME_DIR": filepath.Join(t.TempDir(), "missing")}, "create distinct Wayland socket"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			if _, exists := test.env["WLR_RENDERER"]; !exists {
				test.env["WLR_RENDERER"] = "pixman"
			}
			p := startProcess(t, ctx, binary, []string{"--nested"}, test.env)
			var exit *exec.ExitError
			if err := p.wait(t); !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(p.stderr.snapshot(), test.message) || p.out.snapshot() != "" {
				t.Fatalf("exit=%v stdout=%q stderr=%q", err, p.out.snapshot(), p.stderr.snapshot())
			}
		})
	}
}

func TestNativeCanceledBeforeStartup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, stderr bytes.Buffer
	if code := run(ctx, []string{"--nested"}, &out, &stderr, newNativeBackend); code != 0 || out.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", code, &out, &stderr)
	}
}

// Cancel deterministically when the owner checks context after native resource
// initialization. No production fault-injection hook or timing sleep is needed.
type startupCheckpointContext struct {
	context.Context
	cancel context.CancelFunc
	checks atomic.Int32
}

func (c *startupCheckpointContext) Err() error {
	if c.checks.Add(1) == 2 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestNativeStartupCancellationCheckpoint(t *testing.T) {
	_ = nativeExecutable(t)
	host := os.Getenv("WAYLAND_DISPLAY")
	if !filepath.IsAbs(host) {
		host = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), host)
	}
	runtimeDir := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", host)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("WLR_RENDERER", "pixman")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	checkpoint := &startupCheckpointContext{Context: ctx, cancel: cancel}
	var out, stderr bytes.Buffer
	code := run(checkpoint, []string{"--nested"}, &out, &stderr, newNativeBackend)
	if code != 0 || out.Len() != 0 || checkpoint.checks.Load() < 2 {
		t.Fatalf("status=%d stdout=%q stderr=%q", code, &out, &stderr)
	}
	files, err := os.ReadDir(runtimeDir)
	if err != nil || len(files) != 0 {
		t.Fatalf("partial initialization resources remain: %v %v", files, err)
	}
}

var frameRequest = regexp.MustCompile(`wl_surface[#@]\d+\.frame\(new id wl_callback[#@](\d+)\)`)

func surfaceFrameDone(trace string) bool {
	for _, match := range frameRequest.FindAllStringSubmatchIndex(trace, -1) {
		id := trace[match[2]:match[3]]
		if regexp.MustCompile(`wl_callback[#@]` + id + `\.done\(`).MatchString(trace[match[1]:]) {
			return true
		}
	}
	return false
}

func TestNativeExecutableSignalsWithClient(t *testing.T) {
	binary := nativeExecutable(t)
	for _, signal := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(signal.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			host := os.Getenv("WAYLAND_DISPLAY")
			p := startSession(t, ctx, binary, host)
			socket := p.socket(t)
			if filepath.Join(p.runtimeDir, socket) == host {
				t.Fatal("host socket reused")
			}
			client := startProcess(t, ctx, "foot", []string{"--config=/dev/null", "--", "sh", "-c", "printf 'Hello, Gota!\\n'; sleep 12"}, map[string]string{"WAYLAND_DISPLAY": filepath.Join(p.runtimeDir, socket), "WAYLAND_DEBUG": "client"})
			client.await(t, client.stderr, surfaceFrameDone)
			p.await(t, p.stderr, func(s string) bool { return strings.Contains(s, "surface=1 map") })
			signalProcess(t, p, signal)
			if err := p.wait(t); err != nil {
				t.Fatalf("signal shutdown: %v: %s", err, p.stderr.snapshot())
			}
			_ = client.wait(t) // A client can report the expected display disconnect.
			assertSocketGone(t, p, socket)
			for _, event := range []string{"configure", "map", "unmap", "destroy"} {
				if !strings.Contains(p.stderr.snapshot(), "surface=1 "+event) {
					t.Errorf("missing %s: %s", event, p.stderr.snapshot())
				}
			}
			if os.Getenv("WAYLAND_DISPLAY") != host {
				t.Fatal("host environment changed")
			}
			t.Logf("%s: foot surface frame completed; exit 0; socket and lock removed", signal)
		})
	}
}

func TestNativeExecutableClientLifecycle(t *testing.T) {
	binary := nativeExecutable(t)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	p := startSession(t, ctx, binary, os.Getenv("WAYLAND_DISPLAY"))
	socket := p.socket(t)
	client := startProcess(t, ctx, "foot", []string{"--config=/dev/null", "--", "sh", "-c", "printf 'Hello, Gota!\\n'; sleep 1"}, map[string]string{"WAYLAND_DISPLAY": filepath.Join(p.runtimeDir, socket), "WAYLAND_DEBUG": "client"})
	if err := client.wait(t); err != nil {
		t.Fatalf("client: %v: %s", err, client.stderr.snapshot())
	}
	if !surfaceFrameDone(client.stderr.snapshot()) {
		t.Fatal("no surface-specific frame completion")
	}
	p.await(t, p.stderr, func(s string) bool { return strings.Contains(s, "surface=1 destroy") })
	signalProcess(t, p, syscall.SIGTERM)
	if err := p.wait(t); err != nil {
		t.Fatal(err)
	}
	assertSocketGone(t, p, socket)
}

func TestNativeExecutableHostLoss(t *testing.T) {
	binary := nativeExecutable(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Use a disposable Gota parent, never terminate the active desktop compositor.
	host := startSession(t, ctx, binary, os.Getenv("WAYLAND_DISPLAY"))
	hostSocket := host.socket(t)
	child := startSession(t, ctx, binary, filepath.Join(host.runtimeDir, hostSocket))
	childSocket := child.socket(t)
	host.await(t, host.stderr, func(s string) bool { return strings.Contains(s, "surface=1 map") })
	signalProcess(t, host, syscall.SIGTERM)
	if err := host.wait(t); err != nil {
		t.Fatalf("parent: %v", err)
	}
	var exit *exec.ExitError
	if err := child.wait(t); !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(child.stderr.snapshot(), "host Wayland backend disconnected") {
		t.Fatalf("child=%v stderr=%s", err, child.stderr.snapshot())
	}
	assertSocketGone(t, child, childSocket)
	assertSocketGone(t, host, hostSocket)
	t.Log("disposable parent stopped; native child reported host loss with exit 1 and removed its socket")
}

func TestNativeIndependentWindowsAndRemap(t *testing.T) {
	binary := nativeExecutable(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	server := startSession(t, ctx, binary, os.Getenv("WAYLAND_DISPLAY"))
	socket := server.socket(t)
	startClient := func() (*testProcess, *os.File) {
		t.Helper()
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		t.Cleanup(func() { writer.Close() })
		client := startProcessInput(t, ctx, os.Getenv("GOTA_LIFECYCLE_CLIENT"), nil,
			map[string]string{"WAYLAND_DISPLAY": filepath.Join(server.runtimeDir, socket)}, reader)
		client.await(t, client.out, func(s string) bool { return strings.Contains(s, "frame 1\n") })
		return client, writer
	}
	send := func(pipe *os.File, action string) {
		t.Helper()
		if _, err := io.WriteString(pipe, action); err != nil {
			t.Fatal(err)
		}
	}
	first, a := startClient()
	second, b := startClient()
	send(b, "q")
	if err := second.wait(t); err != nil {
		t.Fatal(err, second.stderr.snapshot())
	}
	server.await(t, server.stderr, func(s string) bool { return strings.Contains(s, "surface=2 destroy\n") })
	send(a, "r")
	first.await(t, first.out, func(s string) bool { return strings.Contains(s, "frame 2\n") })
	send(a, "q")
	if err := first.wait(t); err != nil {
		t.Fatal(err, first.stderr.snapshot())
	}
	log := server.await(t, server.stderr, func(s string) bool { return strings.Contains(s, "surface=1 destroy\n") })
	var events []string
	for line := range strings.SplitSeq(log, "\n") {
		if strings.HasPrefix(line, "surface=") {
			events = append(events, line)
		}
	}
	want := []string{"surface=1 configure", "surface=1 map", "surface=2 configure", "surface=2 map",
		"surface=2 unmap", "surface=2 destroy", "surface=1 unmap", "surface=1 configure", "surface=1 map", "surface=1 unmap", "surface=1 destroy"}
	if !slices.Equal(events, want) {
		t.Fatalf("lifecycle events: %v", events)
	}
	signalProcess(t, server, syscall.SIGTERM)
	if err := server.wait(t); err != nil {
		t.Fatal(err)
	}
	assertSocketGone(t, server, socket)
}
