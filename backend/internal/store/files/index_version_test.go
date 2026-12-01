package files

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
)

func TestAssessAndUpgradeKeepsOnlyTheNewestBackup(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	makeStale(t, l, id)
	if v := Assess(t.Context(), l.IndexPath(id)); v.Kind != IndexInvalid || v.Reason != ReasonOlderEpoch {
		t.Fatalf("old epoch verdict = %+v, want invalid/older_epoch", v)
	}
	// An older backup from an earlier upgrade is pruned once the new one exists.
	older := filepath.Join(l.RepoDir(id), backupPrefix+"20200101-000000.sqlite")
	storetest.NoErr(t, os.WriteFile(older, []byte("x"), 0o600), "write an older backup")

	f := openFiles(t, l)
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	if v := x.Verdict(); v.Kind != IndexInvalid || !x.Stale() {
		t.Fatalf("opened verdict = %+v, want invalid and read-only", v)
	}
	backup, err := x.Upgrade(t.Context())
	storetest.NoErr(t, err, "Upgrade")
	if !exists(backup) || exists(older) || x.Stale() {
		t.Fatalf("after Upgrade: backup exists %v, older exists %v, stale %v", exists(backup), exists(older), x.Stale())
	}
	if got := scalar(t.Context(), t, x.DB().Readers(), "SELECT count(*) FROM meta WHERE key = 'marker'"); got != "0" {
		t.Fatalf("the fresh index carries the old marker (count %q)", got)
	}
	if _, err := x.Upgrade(t.Context()); err == nil {
		t.Fatal("a current index must refuse Upgrade")
	}

	// A cold index that fails puts the old results back, still invalid and readable.
	storetest.NoErr(t, x.Restore(t.Context(), backup), "Restore")
	if exists(backup) || !x.Stale() {
		t.Fatalf("after Restore: backup exists %v, stale %v", exists(backup), x.Stale())
	}
	if got := scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'marker'"); got != "old" {
		t.Fatalf("restored marker = %q, want old", got)
	}
}

func TestNewerPlumbIndexIsNeverUpgraded(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	f, err := Open(t.Context(), l, deps())
	storetest.NoErr(t, err, "Open")
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	storetest.NoErr(t, x.DB().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec("UPDATE meta SET value = '999' WHERE key = 'schema_epoch'")
		return err
	}), "make it newer")
	storetest.NoErr(t, f.Close(), "Close")

	f = openFiles(t, l)
	x, err = f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	if v := x.Verdict(); v.Kind != IndexNewer {
		t.Fatalf("verdict = %+v, want newer", v)
	}
	if _, err := x.Upgrade(t.Context()); err != ErrNewerIndex {
		t.Fatalf("Upgrade error = %v, want ErrNewerIndex", err)
	}
}
