// Command plumbd is Plumb's core daemon (AM1 §3): one per user, the only writer of every database. Today it serves
// the local door, plumb.v1 over WebSocket on <data>/run/plumb.sock, until SIGINT or SIGTERM. With -mode demo it
// serves the committed demo world instead (see demo.go).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/server"
)

// version is set at link time with -ldflags "-X main.version=…"; otherwise the module build info is used.
var version = ""

// The modes (AM1 §12 S25): a mode only selects which components start. standalone runs everything in one process;
// demo runs the local door and the dispatcher on the demo host (fixtures-demo), never the store, watch or indexer.
const (
	modeStandalone = "standalone"
	modeDemo       = "demo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// options is plumbd's configuration after the layers are applied: defaults < environment < flags (AM1 §12 S32).
type options struct {
	mode    string
	dataDir string
	socket  string
	logFile string
	demo    demoOptions
	repos   repoList
	// settings are the -setting key=value flags: the flag layer of the service settings (core/settings).
	settings repoList
}

// run is plumbd without the process: flags, then serve until ctx is done.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet()
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print the version and exit")
	var o options
	flags.StringVar(&o.mode, "mode", modeStandalone, "which components start: "+modeStandalone+" or "+modeDemo)
	flags.StringVar(&o.dataDir, "data", "", "data directory (standalone: default $PLUMB_DATA_DIR, else the OS user config directory's Plumb; demo: default <temp dir>/plumb-demo)")
	flags.StringVar(&o.socket, "socket", "", "socket path (default <data>/run/plumb.sock)")
	flags.StringVar(&o.logFile, "log-file", "", "log file, also written while stderr shows the log (default $"+logFileEnv+
		", else ~/Library/Logs/Plumb/plumbd.log for the Mac app's data directory, else <data>/logs/plumbd.log)")
	o.demo.define(flags)
	defineStandalone(flags, &o.repos)
	flags.Var(&o.settings, "setting", "standalone: set a service setting, key=value (repeatable; locks it in Settings)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "plumbd: unexpected argument %q\n", flags.Arg(0))
		return 2
	}
	if *showVersion {
		_, _ = fmt.Fprintf(stdout, "plumbd %s\n", resolvedVersion())
		return 0
	}
	switch o.mode {
	case modeStandalone:
		if set := demoFlagsSet(flags); len(set) > 0 {
			_, _ = fmt.Fprintf(stderr, "plumbd: -%s needs -mode %s\n", set[0], modeDemo)
			return 2
		}
	case modeDemo:
		if len(o.repos) > 0 {
			_, _ = fmt.Fprintf(stderr, "plumbd: -repo needs -mode %s\n", modeStandalone)
			return 2
		}
	default:
		_, _ = fmt.Fprintf(stderr, "plumbd: unknown mode %q (want %s or %s)\n", o.mode, modeStandalone, modeDemo)
		return 2
	}
	level := new(slog.LevelVar) // follows service.log_level (standalone)
	dataDir, err := resolveDataDir(o.mode, o.dataDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "plumbd: no data directory: %v\n", err)
		return 1
	}
	defaultData := o.mode == modeStandalone && o.dataDir == "" && os.Getenv("PLUMB_DATA_DIR") == ""
	logPath := logFilePath(o.logFile, dataDir, defaultData)
	logOut, closeLog, logErr := openLog(logPath, stderr)
	defer closeLog()
	logger := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level}))
	if logErr != nil {
		logger.WarnContext(ctx, "plumbd: no log file; logging to stderr only", slog.String("log_file", logPath),
			slog.Any("error", logErr))
	} else {
		logger.InfoContext(ctx, "plumbd log", slog.String("log_file", logPath))
	}
	defer startPprof(logger)()
	path := socketPath(dataDir, o.socket)
	base := baseSessionConfig()
	var demo *host.Host
	var repos []string
	if o.mode == modeStandalone {
		repos = repoPaths(o.repos, os.Getenv(reposEnv))
		if err := checkDataDir(dataDir, repos); err != nil {
			_, _ = fmt.Fprintf(stderr, "plumbd: %v\n", err)
			return 2
		}
		logger.InfoContext(ctx, "plumbd starting", slog.String("mode", o.mode), slog.String("data", dataDir),
			slog.Any("repos", repos))
		sa, cfg, err := openStandalone(ctx, logger, dataDir, repos, &base, o.settings, level)
		if err != nil {
			code := 1
			if errors.Is(err, daemon.ErrDataDirInRepo) {
				code = 2
			}
			logger.ErrorContext(ctx, "plumbd failed to open", slog.Any("error", err))
			return code
		}
		base = cfg
		defer func() {
			if err := sa.close(); err != nil {
				logger.ErrorContext(ctx, "plumbd close", slog.Any("error", err))
			}
		}()
	}
	if o.mode == modeDemo {
		cfg, err := o.demo.config()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "plumbd: %v\n", err)
			return 2
		}
		cfg.Logger = logger
		if demo, err = openDemo(&cfg, o.demo.data); err != nil {
			logger.ErrorContext(ctx, "demo data refused", slog.String("demo_data", o.demo.data), slog.Any("error", err))
			return 1
		}
		base = demo.SessionConfig(&base)
	}
	if demo != nil {
		logger.InfoContext(ctx, "plumbd starting", startAttrs(o.mode, dataDir, &o.demo, demo)...)
	}
	if err := serve(ctx, logger, path, &base, demo, peerCheckMode(logger, dataDir, o.settings)); err != nil {
		logger.ErrorContext(ctx, "plumbd failed", slog.Any("error", err))
		return 1
	}
	return 0
}

func newFlagSet() *flag.FlagSet { return flag.NewFlagSet("plumbd", flag.ContinueOnError) }

// resolveDataDir layers the data directory. Demo mode never uses the user's real data directory: it ignores
// $PLUMB_DATA_DIR and defaults to <temp dir>/plumb-demo.
func resolveDataDir(mode, flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	if mode == modeDemo {
		return filepath.Join(os.TempDir(), "plumb-demo"), nil
	}
	if env := os.Getenv("PLUMB_DATA_DIR"); env != "" {
		return env, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Plumb"), nil
}

func socketPath(dataDir, socket string) string {
	if socket != "" {
		return socket
	}
	return server.SocketPath(dataDir)
}

func baseSessionConfig() session.Config {
	principal, account := server.LocalOwner(displayName())
	return session.Config{
		Server:     gen.ServerInfo{Version: resolvedVersion(), Build: build(), Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  principal,
		Account:    account,
		Authorizer: server.LocalAuthorizer(),
		Clock:      clock.System{},
	}
}

// serve runs the local door with cfg until ctx is done; demo, when set, runs its timer meanwhile.
func serve(ctx context.Context, logger *slog.Logger, path string, cfg *session.Config, demo *host.Host, peer server.PeerCheckMode) error {
	l, err := server.Listen(ctx, path)
	if err != nil {
		return err
	}
	srv := server.New(&server.Config{Logger: logger, Session: *cfg, PeerMode: peer})
	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()
	demoCtx, stopDemo := context.WithCancel(ctx)
	demoDone := make(chan struct{})
	go func() {
		defer close(demoDone)
		if demo != nil {
			demo.Run(demoCtx)
		}
	}()
	defer func() {
		stopDemo()
		<-demoDone
	}()
	logger.InfoContext(ctx, "plumbd serving", slog.String("socket", path), slog.String("version", resolvedVersion()))
	select {
	case err := <-served:
		return errors.Join(err, l.Close())
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), server.DefaultShutdownTimeout)
	defer cancel()
	err = srv.Shutdown(sctx)
	return errors.Join(err, <-served)
}

// displayName is the OS user name, the local owner's display name.
func displayName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "Local owner"
}

func resolvedVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// build is the VCS revision the binary was built from, or "unknown".
func build() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				return s.Value
			}
		}
	}
	return "unknown"
}
