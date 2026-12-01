//go:build !windows

package volumes

import (
	"os"
	"path/filepath"
	"syscall"
)

// mountedDir reports whether the directory p (already stat-ed as st) is a live mount. An unmounted external or
// network volume often leaves an empty mount-point directory (Linux /mnt/x, /run/media, sometimes /Volumes), so
// existence alone is not enough: p is mounted when its st_dev differs from its parent's. A bind mount shares the
// parent's device, so a directory with content also counts as mounted; only an empty same-device directory is a
// leftover mount point.
func mountedDir(p string, st os.FileInfo) bool {
	own, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	parent, err := os.Stat(filepath.Dir(filepath.Clean(p)))
	if err != nil {
		return true
	}
	if ps, ok := parent.Sys().(*syscall.Stat_t); !ok || own.Dev != ps.Dev {
		return true
	}
	return !st.IsDir() || dirHasEntries(p)
}

func dirHasEntries(p string) bool {
	entries, err := os.ReadDir(p)
	return err != nil || len(entries) > 0
}
