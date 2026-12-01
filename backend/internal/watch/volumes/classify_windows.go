package volumes

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"plumb.app/backend/internal/core/repo"
)

const nativeMode = repo.WatchRDCW

func classify(root string) (repo.VolumeKind, error) {
	vol := filepath.VolumeName(root)
	driveType := windows.DRIVE_UNKNOWN
	if vol != "" && !isUNC(root) {
		p, err := windows.UTF16PtrFromString(vol + `\`)
		if err != nil {
			return "", err
		}
		driveType = int(windows.GetDriveType(p))
	}
	return windowsKind(root, uint32(driveType), cloudSyncRoots()), nil
}

// cloudSyncRoots lists the OneDrive sync roots the shell exports in the environment.
func cloudSyncRoots() []string {
	var roots []string
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if v := os.Getenv(name); v != "" {
			roots = append(roots, v)
		}
	}
	return roots
}

// isPlaceholder reads the attributes with GetFileAttributes, which does not recall the file.
func isPlaceholder(path string) (bool, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return false, err
	}
	return windowsPlaceholder(attrs), nil
}
