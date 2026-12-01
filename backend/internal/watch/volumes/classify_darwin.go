package volumes

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"plumb.app/backend/internal/core/repo"
)

const nativeMode = repo.WatchFSEvents

func classify(root string) (repo.VolumeKind, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(root, &st); err != nil {
		return "", err
	}
	home, _ := os.UserHomeDir()
	return darwinKind(darwinFS{
		TypeName: unix.ByteSliceToString(st.Fstypename[:]),
		Flags:    st.Flags,
		MountOn:  unix.ByteSliceToString(st.Mntonname[:]),
	}, root, home), nil
}

// isPlaceholder reads st_flags from lstat, which looks at the directory entry's metadata and never materialises the
// file.
func isPlaceholder(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return false, fmt.Errorf("volumes: no stat flags for %q", path)
	}
	return darwinDataless(st.Flags), nil
}
