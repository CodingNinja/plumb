package files

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"plumb.app/backend/internal/store/storetest"
)

// excluded reports whether path carries the Time Machine exclusion attribute.
func excluded(path string) bool {
	n, err := unix.Getxattr(path, backupExcludeAttr, nil)
	return err == nil && n > 0
}

// tmutilExcluded asks the system (it also reports paths inside system-excluded folders such as the temp directory, so
// it only confirms positives; the ledger is checked by attribute): `tmutil isexcluded` prints [Excluded] for an excluded path.
func tmutilExcluded(t *testing.T, path string) bool {
	t.Helper()
	tm, err := exec.LookPath("tmutil")
	if err != nil {
		t.Skip("tmutil not available")
	}
	cmd := exec.CommandContext(t.Context(), tm, "isexcluded", path) //nolint:gosec // tm is the system tmutil found by LookPath
	out, err := cmd.Output()
	storetest.NoErr(t, err, "tmutil isexcluded")
	return strings.Contains(string(out), "[Excluded]")
}

func TestBackupExclusion(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	f := openFiles(t, l)
	_, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")

	derived := func(base string) []string { return append([]string{base}, siblings(base)[:2]...) }
	check := func(when string) {
		t.Helper()
		for _, base := range []string{l.CachePath(), l.ActivityPath()} {
			for _, p := range derived(base) {
				if !exists(p) {
					t.Errorf("%s: %s does not exist", when, p)
					continue
				}
				if !excluded(p) {
					t.Errorf("%s: %s is not excluded from backup", when, p)
				}
			}
		}
		if !excluded(l.RepoDir(id)) {
			t.Errorf("%s: %s is not excluded from backup", when, l.RepoDir(id))
		}
	}
	check("first open")
	if !tmutilExcluded(t, l.CachePath()) || !tmutilExcluded(t, l.ActivityPath()) || !tmutilExcluded(t, l.RepoDir(id)) {
		t.Error("tmutil does not report the derived files as excluded")
	}
	for _, p := range append([]string{l.LedgerPath()}, siblings(l.LedgerPath())...) {
		if exists(p) && excluded(p) {
			t.Errorf("the ledger file %s is excluded from backup", p)
		}
	}

	// SQLite recreates -wal and -shm and a new file inherits nothing: delete them, then open again.
	storetest.NoErr(t, f.Close(), "Close")
	for _, base := range []string{l.CachePath(), l.ActivityPath()} {
		for _, p := range siblings(base) {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
	f2, err := Open(t.Context(), l, deps())
	storetest.NoErr(t, err, "reopen")
	t.Cleanup(func() { _ = f2.Close() })
	check("after the -wal was recreated")
}

// TestExclusionValueMatchesTmutil proves the attribute value is what the system itself writes: `tmutil
// addexclusion` on a scratch file produces the same bytes as excludeFromBackup.
func TestExclusionValueMatchesTmutil(t *testing.T) {
	t.Parallel()
	tm, err := exec.LookPath("tmutil")
	if err != nil {
		t.Skip("tmutil not available")
	}
	dir := t.TempDir()
	theirs, ours := filepath.Join(dir, "theirs"), filepath.Join(dir, "ours")
	for _, p := range []string{theirs, ours} {
		storetest.NoErr(t, os.WriteFile(p, nil, 0o600), "write")
	}
	cmd := exec.CommandContext(t.Context(), tm, "addexclusion", theirs) //nolint:gosec // tm is the system tmutil found by LookPath
	storetest.NoErr(t, cmd.Run(), "tmutil addexclusion")
	storetest.NoErr(t, excludeFromBackup(ours), "excludeFromBackup")
	read := func(p string) []byte {
		buf := make([]byte, 512)
		n, err := unix.Getxattr(p, backupExcludeAttr, buf)
		storetest.NoErr(t, err, "Getxattr "+p)
		return buf[:n]
	}
	if !bytes.Equal(read(theirs), read(ours)) {
		t.Fatalf("attribute differs from tmutil's: %x vs %x", read(ours), read(theirs))
	}
}
