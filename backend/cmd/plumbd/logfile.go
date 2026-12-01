package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
)

// logFileEnv names the log file in place of the default; flag -log-file wins over it.
const logFileEnv = "PLUMB_LOG_FILE"

// logRotateBytes is the size past which the log is moved to <name>.1 when plumbd starts, so one log never grows
// without bound and the previous run's tail is still there to read.
const logRotateBytes = 10 << 20

// logFilePath is where plumbd writes its log. The Mac app's plumbd (the default data directory) logs to
// ~/Library/Logs/Plumb/plumbd.log, where Console and every Mac developer look; any other data directory (a dogfood
// or test daemon, another OS) keeps its log beside its data, in <data>/logs/plumbd.log.
func logFilePath(flagValue, dataDir string, defaultData bool) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv(logFileEnv); env != "" {
		return env
	}
	if defaultData && runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Logs", "Plumb", "plumbd.log")
		}
	}
	return filepath.Join(dataDir, "logs", "plumbd.log")
}

// openLog opens the log file for appending (rotating a big one first) and returns the writer plumbd logs to.
//
// Under launchd the process's stdout and stderr are /dev/null. Then the file takes their place (fd 1 and 2 are
// pointed at it), so whatever reaches them, the log, a panic or a runtime crash, lands in the file. Run from a
// terminal or with a pipe, the log goes to stderr as before and also to the file. A crash's report is copied to
// the file too (debug.SetCrashOutput). If the file cannot be opened, plumbd logs to stderr only and says why.
func openLog(path string, stderr io.Writer) (io.Writer, func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return stderr, func() {}, err
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() > logRotateBytes {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return stderr, func() {}, err
	}
	_, _ = fmt.Fprintf(f, "\n")
	if stderr == io.Writer(os.Stderr) && isDevNull(os.Stderr) {
		if err := redirectStdio(f); err == nil {
			_ = f.Close()
			return os.Stderr, func() {}, nil
		}
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	return io.MultiWriter(stderr, f), func() { _ = f.Close() }, nil
}

// isDevNull reports whether f is the null device (launchd's default for a LaunchAgent's stdout and stderr).
func isDevNull(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	null, err := os.Stat(os.DevNull)
	if err != nil {
		return false
	}
	return os.SameFile(fi, null)
}

var errNoRedirect = errors.New("plumbd: this platform cannot point stdout and stderr at the log")
