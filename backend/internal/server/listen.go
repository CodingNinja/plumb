package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Socket and directory modes of the local door (AM1 §5.1).
const (
	SocketDirMode fs.FileMode = 0o700
	SocketMode    fs.FileMode = 0o600
)

// SocketPath is the local door's socket under a data directory: <data>/run/plumb.sock.
func SocketPath(dataDir string) string { return filepath.Join(dataDir, "run", "plumb.sock") }

// Listen opens the local door at path. It creates the directory 0700, and tightens an existing one only when it is
// the default <data>/run directory; any other existing directory (a -socket override) must already be owned by the
// daemon's user and closed to group and others, or Listen refuses rather than change the permissions of a directory
// that may be someone's home or a repository. It replaces a stale socket left by a daemon that died, refuses when a
// live daemon already listens there or when path is not a socket, and makes the socket 0600. On Windows the modes
// do not apply: the socket inherits its directory's ACL, which in the user's profile admits only that user.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	dir := filepath.Dir(path)
	_, statErr := os.Stat(dir)
	created := errors.Is(statErr, fs.ErrNotExist)
	//plumblint:ignore repowrite creates only the socket directory, 0700; an existing one is never modified unless it is the default run directory
	if err := os.MkdirAll(dir, SocketDirMode); err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" {
		if created || isDefaultRunDir(path) {
			//plumblint:ignore repowrite a directory the daemon created, or its own <data>/run directory, never a repository
			if err := os.Chmod(dir, SocketDirMode); err != nil {
				return nil, err
			}
		} else if err := requirePrivateDir(dir); err != nil {
			return nil, err
		}
	}
	if err := removeStale(ctx, path); err != nil {
		return nil, err
	}
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" {
		//plumblint:ignore repowrite the daemon's own socket in its data directory
		if err := os.Chmod(path, SocketMode); err != nil {
			_ = l.Close()
			return nil, err
		}
	}
	return l, nil
}

// ErrSocketInUse reports a socket path that another live daemon listens on.
var ErrSocketInUse = errors.New("another plumbd is listening on the socket")

// removeStale deletes the socket at path if nothing answers on it.
func removeStale(ctx context.Context, path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() != fs.ModeSocket && runtime.GOOS != "windows" {
		return fmt.Errorf("%s exists and is not a socket", path)
	}
	dctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var d net.Dialer
	if c, err := d.DialContext(dctx, "unix", path); err == nil {
		_ = c.Close()
		return fmt.Errorf("%w: %s", ErrSocketInUse, path)
	}
	//plumblint:ignore repowrite a stale socket of a dead daemon, in the daemon's own data directory
	return os.Remove(path)
}

// isDefaultRunDir reports whether path has the shape SocketPath produces: <data>/run/plumb.sock.
func isDefaultRunDir(path string) bool {
	return filepath.Base(path) == "plumb.sock" && filepath.Base(filepath.Dir(path)) == "run"
}
