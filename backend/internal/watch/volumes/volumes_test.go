package volumes

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"plumb.app/backend/internal/core/repo"
)

func TestClassifyTempDirIsLocal(t *testing.T) {
	dir := t.TempDir()
	kind, mode, err := Classify(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	// A temp dir is on the machine's own disk, except on a CI runner whose temp is on an unusual mount; allow external.
	if kind != repo.VolumeLocal && kind != repo.VolumeExternal {
		t.Errorf("Classify(%q) kind = %q, want local", dir, kind)
	}
	if kind == repo.VolumeLocal && mode == repo.WatchPolling && runtime.GOOS != "plan9" {
		t.Errorf("a local volume must use the OS backend, got %q", mode)
	}
	if !mode.Valid() || !kind.Valid() {
		t.Errorf("invalid results %q %q", kind, mode)
	}
}

func TestClassifyErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := Classify(ctx, t.TempDir()); err == nil {
		t.Error("cancelled context: want an error")
	}
	if _, _, err := Classify(context.Background(), filepath.Join(t.TempDir(), "missing", "dir")); err == nil {
		t.Error("missing root: want an error")
	}
}

func TestWatchModeFor(t *testing.T) {
	if WatchModeFor(repo.VolumeNetwork) != repo.WatchPolling {
		t.Error("network volumes are polled")
	}
	for _, k := range []repo.VolumeKind{repo.VolumeLocal, repo.VolumeExternal, repo.VolumeICloudDrive, repo.VolumeCloudFiles} {
		if WatchModeFor(k) != nativeMode {
			t.Errorf("%s: want the OS backend", k)
		}
	}
}

func TestAvailabilityOfTempDir(t *testing.T) {
	if got := Availability(t.TempDir()); got != repo.Present {
		t.Errorf("Availability = %q, want present", got)
	}
}

func TestRegularFileIsNotPlaceholder(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.md")
	if err := os.WriteFile(p, []byte("# hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := IsPlaceholder(p)
	if err != nil || got {
		t.Errorf("IsPlaceholder(regular file) = %v, %v; want false, nil", got, err)
	}
	if _, err := IsPlaceholder(filepath.Join(filepath.Dir(p), "missing")); err == nil {
		t.Error("missing file: want an error")
	}
}

func TestPathExistsEmptyLeftoverMountPoint(t *testing.T) {
	// A leftover empty directory on the same device as its parent is an unmounted mount point.
	root := t.TempDir()
	mp := filepath.Join(root, "mnt", "usb")
	if err := os.MkdirAll(mp, 0o750); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && pathExists(mp) {
		t.Errorf("empty same-device directory reported mounted")
	}
	if err := os.WriteFile(filepath.Join(mp, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !pathExists(mp) {
		t.Errorf("non-empty directory reported unmounted")
	}
	if pathExists(filepath.Join(root, "nope")) {
		t.Errorf("missing directory reported mounted")
	}
}
