// Package volumes knows what kind of volume a repository lives on and whether a file's content is on this machine.
//
// Classify says whether a root is local, on the network, external, in iCloud Drive or in a cloud-files folder, and how
// to watch it (§10.1): network volumes are polled, everything else uses the OS backend. Availability says whether the
// root's volume is mounted (an unmounted volume is offline, never deleted). IsPlaceholder reports, from metadata
// alone, that a file's bytes are not on disk, so that callers skip it with availability dataless instead of
// triggering a download (§10.17). Nothing here opens, reads or writes a file.
//
// The OS-specific parts are one file per OS (classify_darwin.go, classify_linux.go, classify_windows.go,
// classify_other.go). They only gather raw facts and hand them to the pure mapping functions in mapping.go, which
// are tested on every OS.
package volumes

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"plumb.app/backend/internal/core/repo"
)

// StatusPollingLabel is the status label key for a polled volume. It is a key only; the UI copy is M7.
const StatusPollingLabel = "Watched by polling (network volume)"

// Classify reports the kind of volume root is on and the watch mode to use for it. root must exist: the volume's
// facts come from the file system, so an unmounted volume is an error here (ask Availability first).
func Classify(ctx context.Context, root string) (repo.VolumeKind, repo.WatchMode, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", "", fmt.Errorf("volumes: classify %q: %w", root, err)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	} else if !os.IsNotExist(err) {
		return "", "", fmt.Errorf("volumes: classify %q: %w", root, err)
	}
	kind, err := classify(abs)
	if err != nil {
		return "", "", fmt.Errorf("volumes: classify %q: %w", root, err)
	}
	return kind, WatchModeFor(kind), nil
}

// WatchModeFor returns how a volume of the given kind is watched: network volumes by polling, every other kind by the
// OS backend.
func WatchModeFor(kind repo.VolumeKind) repo.WatchMode {
	if kind == repo.VolumeNetwork {
		return repo.WatchPolling
	}
	return nativeMode
}

// Availability reports whether root's volume is mounted: repo.OfflineVolume when it is not (the repository is then
// offline, never deleted, §10.1), repo.Present otherwise. A root that is gone from a mounted volume is not this
// package's concern: it reports Present and the caller finds the missing directory itself.
func Availability(root string) repo.Availability {
	return availability(root, pathExists)
}

// IsPlaceholder reports whether the file at path is a placeholder whose content is not on this machine (an iCloud
// Drive or File Provider dataless file on macOS; a cloud-files placeholder on Windows). It reads metadata only and
// never opens the file, so it never starts a download. Callers skip such files with availability dataless.
func IsPlaceholder(path string) (bool, error) {
	return isPlaceholder(path)
}

// pathExists reports whether the mount point p is really mounted, not merely a leftover directory.
func pathExists(p string) bool {
	st, err := os.Stat(p)
	if err != nil {
		return !os.IsNotExist(err)
	}
	return mountedDir(p, st)
}
