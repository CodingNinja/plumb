package volumes

import (
	"golang.org/x/sys/unix"

	"plumb.app/backend/internal/core/repo"
)

const nativeMode = repo.WatchInotify

func classify(root string) (repo.VolumeKind, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(root, &st); err != nil {
		return "", err
	}
	return linuxKind(uint32(st.Type)), nil //nolint:gosec // f_type is a magic number; the width differs per architecture
}

// isPlaceholder is always false on Linux: network roots are polled, and no local file system here has placeholders.
func isPlaceholder(string) (bool, error) { return false, nil }
