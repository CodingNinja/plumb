package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

func demoData(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "fixtures-demo"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDemoFlagErrors(t *testing.T) {
	for _, env := range demoFlags {
		t.Setenv(env.env, "")
	}
	data := demoData(t)
	cases := [][]string{
		{"-mode", "demo"},
		{"-demo-events", "1s"},
		{"-mode", "standalone", "-demo-data", data},
		{"-mode", "demo", "-demo-data", data, "-demo-clock", "yesterday"},
		{"-mode", "demo", "-demo-data", data, "-demo-events", "0s"},
		{"-mode", "demo", "-demo-data", data, "-demo-events", "soon"},
		{"-mode", "demo", "-demo-data", data, "-demo-latency", "-1s"},
		{"-mode", "demo", "-demo-data", data, "-demo-fail", "system.ping"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), args, &stdout, &stderr); code != 2 || stderr.Len() == 0 {
			t.Errorf("run(%q) = %d, stderr %q; want 2 and a message", args, code, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-mode", "demo", "-demo-data", data, "-demo-fail", "no.such=unavailable", "-data", t.TempDir()}, &stdout, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "not a catalogue method") {
		t.Errorf("-demo-fail with an unknown method: %d %q", code, stderr.String())
	}
}

func TestDemoConfigLayers(t *testing.T) {
	var o demoOptions
	o.data = "d"
	cfg, err := o.config()
	if err != nil || cfg.Events != host.DefaultEventInterval || cfg.Live || !cfg.Start.IsZero() || cfg.Latency != 0 || len(cfg.Fail) != 0 {
		t.Errorf("defaults: %+v %v", cfg, err)
	}
	o = demoOptions{data: "d", clock: "2026-11-01T10:00:00+01:00", events: "off", latency: "150ms", fail: "system.ping=unavailable"}
	cfg, err = o.config()
	if err != nil || !cfg.Start.Equal(time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)) || cfg.Events != 0 || cfg.Latency != 150*time.Millisecond ||
		cfg.Fail[gen.MethodSystemPing] != gen.PlumbCodeUnavailable {
		t.Errorf("explicit: %+v %v", cfg, err)
	}
	if cfg, _ := (&demoOptions{data: "d", clock: "live"}).config(); !cfg.Live {
		t.Error("-demo-clock live")
	}
	// Environment < flags.
	t.Setenv("PLUMB_DEMO_EVENTS", "off")
	t.Setenv("PLUMB_DEMO_DATA", "/from/env")
	t.Setenv("PLUMB_DEMO_LATENCY", "")
	t.Setenv("PLUMB_DEMO_CLOCK", "")
	t.Setenv("PLUMB_DEMO_FAIL", "")
	fs := newFlagSet()
	var opts demoOptions
	opts.define(fs)
	if err := fs.Parse([]string{"-demo-events", "750ms"}); err != nil {
		t.Fatal(err)
	}
	cfg, err = opts.config()
	if err != nil || opts.data != "/from/env" || cfg.Events != 750*time.Millisecond {
		t.Errorf("layers: data %q events %v err %v", opts.data, cfg.Events, err)
	}
}

func TestOpenDemoRefusesOtherDirectories(t *testing.T) {
	empty := t.TempDir()
	if _, err := openDemo(&host.Config{}, empty); err == nil || !strings.Contains(err.Error(), "not a demo world") {
		t.Errorf("no manifest: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "manifest.json"), []byte(`{"kind":"something-else"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openDemo(&host.Config{}, other); err == nil || !strings.Contains(err.Error(), `kind "something-else"`) {
		t.Errorf("wrong kind: %v", err)
	}
	if _, err := openDemo(&host.Config{}, filepath.Join(empty, "missing")); err == nil {
		t.Error("a missing directory was accepted")
	}
	h, err := openDemo(&host.Config{}, demoData(t))
	if err != nil {
		t.Fatalf("fixtures-demo: %v", err)
	}
	if got := h.World().Manifest.Kind; got != "plumb-demo" {
		t.Errorf("world kind %q", got)
	}
}

// TestServeDemoMode runs plumbd -mode demo on its own socket (-socket, as the UI tests do): the welcome has
// feature demo and a build ending in +demo, and system.ping works.
func TestServeDemoMode(t *testing.T) {
	data := demoData(t)
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stdout, stderr syncBuffer
	exited := make(chan int, 1)
	args := []string{"-mode", "demo", "-demo-data", data, "-demo-events", "off", "-data", "data", "-socket", filepath.Join("sock", "s.sock")}
	go func() { exited <- run(ctx, args, &stdout, &stderr) }()
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(stderr.String())
		}
	})
	c := dialWhenUp(t, filepath.Join("sock", "s.sock"), exited)
	defer func() { _ = c.CloseNow() }()
	welcome := call(t, c, `{"jsonrpc":"2.0","id":"1","method":"session.hello","params":{"client":{"name":"test","version":"1","platform":"macos","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":["demo"]},"capabilities":["open_in_editor","render_mermaid","native_notifications"]}}`)
	result := welcome["result"].(map[string]any)
	features, _ := result["features"].([]any)
	if !slices.Contains(features, any("demo")) {
		t.Errorf("features = %v, want demo", features)
	}
	if build := result["server"].(map[string]any)["build"].(string); !strings.HasSuffix(build, "+demo") {
		t.Errorf("server.build = %q, want a +demo suffix", build)
	}
	if reply := call(t, c, `{"jsonrpc":"2.0","id":"2","method":"system.ping","params":{"nonce":"n"}}`); reply["result"] == nil {
		t.Fatalf("ping reply %v", reply)
	}
	cancel()
	_, _, err := c.Read(t.Context())
	if got := websocket.CloseStatus(err); got != websocket.StatusCode(gen.CloseDaemonRestarting) {
		t.Fatalf("after shutdown: %v (close %d), want 4503", err, got)
	}
	if code := <-exited; code != 0 {
		t.Fatalf("run = %d, stderr %s", code, stderr.String())
	}
	log := stderr.String()
	for _, want := range []string{"mode=demo", "data=data", "demo_clock=2026-10-23T09:00:00", "demo_events=off"} {
		if !strings.Contains(log, want) {
			t.Errorf("start log lacks %q:\n%s", want, log)
		}
	}
}
