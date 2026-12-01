package index_test

import (
	"crypto/rand"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

func openFindingDB(t *testing.T, opts ...recindex.FindingsOption) (storetest.FindingFixture, *infra.DB) {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	src := ids.NewV7(clk, rand.Reader)
	id := src.New()
	x, err := recindex.New(db, id)
	storetest.NoErr(t, err, "New")
	f, err := recindex.NewFindings(db, id.String(), opts...)
	storetest.NoErr(t, err, "NewFindings")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.FindingFixture{
		Writer: f, Reader: f,
		Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id},
		RawInsertWithoutEvidence: func(t *testing.T, key store.SnapshotKey) error {
			return rawFindingWithoutEvidence(t, db, key)
		},
	}, db
}

// rawFindingWithoutEvidence inserts a finding row with no evidence row, as a buggy writer would, and runs the
// §9.2 check in the same unit.
func rawFindingWithoutEvidence(t *testing.T, db *infra.DB, key store.SnapshotKey) error {
	t.Helper()
	return db.Update(t.Context(), func(tx *infra.Tx) error {
		if _, err := tx.Exec(`INSERT INTO findings(snapshot_id, fingerprint, rule_id, rule_version, category, severity,
				default_state, subject_kind, subject_id, title, explanation, evidence_hash, basis, detected_at)
			SELECT id, 'raw', 'r.x@1', 1, 'integrity', 'low', 'confirmed', 'doc', 'd', 't', '{}', 'h', 'observed', 0
			FROM snapshots WHERE ref_name = ?`, key.Name); err != nil {
			return err
		}
		return recindex.CheckFindingEvidence(tx)
	})
}

func TestContractFindingStore(t *testing.T) {
	t.Parallel()
	storetest.RunFindingStore(t, func(t *testing.T) storetest.FindingFixture {
		f, _ := openFindingDB(t)
		return f
	})
}

// A replace removes the evidence rows of the findings it replaces and no other evidence.
func TestFindingReplaceRemovesItsEvidence(t *testing.T) {
	t.Parallel()
	f, db := openFindingDB(t)
	storetest.FindingSetup(t, &f)
	def := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	count := func() (n int) {
		storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT count(*) FROM evidence`).Scan(&n), "count")
		return n
	}
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO evidence(kind, snapshot_id, path, layer, rule_id)
			SELECT 'link', id, 'a.md', 'L1', 'links@1' FROM snapshots LIMIT 1`)
		return err
	}), "other evidence")
	rec := func(fp string) store.FindingRecord {
		r := storetest.FindingRecordForTest(1)
		r.Fingerprint = fp
		return r
	}
	put := func(recs ...store.FindingRecord) {
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
			return tx.ReplaceFindings(def, slices.Values(recs))
		}), "replace")
	}
	put(rec("a"), rec("b"))
	if n := count(); n != 5 {
		t.Fatalf("%d evidence rows after two findings, want 5", n)
	}
	put(rec("a"))
	if n := count(); n != 3 {
		t.Fatalf("%d evidence rows after a smaller replace, want 3", n)
	}
	put()
	if n := count(); n != 1 {
		t.Fatalf("%d evidence rows after an empty replace, want the 1 foreign row", n)
	}
}

// An overlay stores only the subjects whose findings differ from its base's (lead-77): of the contract's overlay set,
// doc-0 (one finding changed), doc-1 (one dropped) and doc-6 (one added), plus the inherit marker.
func TestOverlayStoresOnlyDifferingSubjects(t *testing.T) {
	t.Parallel()
	f, db := openFindingDB(t)
	storetest.FindingSetup(t, &f)
	base, overlay := storetest.OverlaySetForTest()
	def := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	feature := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
	for _, w := range []struct {
		key  store.SnapshotKey
		recs []store.FindingRecord
	}{{def, base}, {feature, overlay}} {
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
			return tx.ReplaceFindings(w.key, slices.Values(w.recs))
		}), "ReplaceFindings")
	}
	var own, subjects int
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT count(*) FROM findings f JOIN snapshots s
		ON s.id = f.snapshot_id WHERE s.base_snapshot_id IS NOT NULL`).Scan(&own), "count findings")
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT count(*) FROM overlay_recomputed`).Scan(&subjects), "count subjects")
	if own != 6 || subjects != 4 {
		t.Fatalf("overlay stores %d findings and %d recomputed rows, want 6 (doc-0 x2, doc-1, doc-6 x3) and 4", own, subjects)
	}
}
