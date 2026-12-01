package main

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"strings"
)

// pprofEnv names a unix socket path; when set, plumbd serves net/http/pprof on that socket only (never TCP).
const pprofEnv = "PLUMB_PPROF"

// startPprof serves pprof on the unix socket named by $PLUMB_PPROF and returns a stop func. Off (nil, no-op)
// when unset. A path that is not absolute is refused, so a value like "localhost:6060" can never open TCP.
func startPprof(log *slog.Logger) func() {
	path := os.Getenv(pprofEnv)
	if path == "" {
		return func() {}
	}
	if !strings.HasPrefix(path, "/") {
		log.Warn("pprof not started: PLUMB_PPROF must be an absolute unix socket path", slog.String("value", path))
		return func() {}
	}
	_ = os.Remove(path) // a stale socket from an earlier run
	ln, err := net.Listen("unix", path)
	if err != nil {
		log.Warn("pprof not started", slog.String("socket", path), slog.Any("err", err))
		return func() {}
	}
	_ = os.Chmod(path, 0o600)
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Warn("pprof stopped", slog.Any("err", err))
		}
	}()
	log.Info("pprof serving", slog.String("socket", path))
	return func() { _ = srv.Close(); _ = os.Remove(path) }
}
