package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestPprofOnUnixSocketOnly(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Setenv(pprofEnv, "")
	startPprof(log)() // off by default: nothing to stop

	sock := filepath.Join(t.TempDir(), "p.sock")
	t.Setenv(pprofEnv, sock)
	stop := startPprof(log)
	defer stop()
	c := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}
	resp, err := c.Get("http://pprof/debug/pprof/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	stop()
	if _, err := os.Stat(sock); err == nil {
		t.Fatal("socket left behind")
	}
	t.Setenv(pprofEnv, "localhost:6060") // never TCP
	startPprof(log)()
}
