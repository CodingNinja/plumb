//go:build !darwin && !linux && !windows

package volumes

import "plumb.app/backend/internal/core/repo"

// No native backend on this OS (see watch/other.go): everything is polled.
const nativeMode = repo.WatchPolling

func classify(string) (repo.VolumeKind, error) { return repo.VolumeLocal, nil }

func isPlaceholder(string) (bool, error) { return false, nil }
