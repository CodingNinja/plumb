package index_test

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

func openClaimDB(t *testing.T) (storetest.ClaimFixture, *infra.DB) {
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
	c, err := recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	d, err := recindex.NewDocuments(db, id.String())
	storetest.NoErr(t, err, "NewDocuments")
	cl, err := recindex.NewClaims(db, id.String())
	storetest.NoErr(t, err, "NewClaims")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.ClaimFixture{
		Writer: cl, Reader: cl, Contents: c, Docs: d,
		Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id},
	}, db
}

func TestContractClaimStore(t *testing.T) {
	t.Parallel()
	storetest.RunClaimStore(t, func(t *testing.T) storetest.ClaimFixture {
		f, _ := openClaimDB(t)
		return f
	})
}

// Replacing evidence, and the claims it hangs on, leaves no orphan evidence rows and keeps rows other tables own.
func TestClaimEvidenceRowsAreNotLeaked(t *testing.T) {
	t.Parallel()
	f, db := openClaimDB(t)
	storetest.ClaimSetup(t, &f)
	count := func() (n int) {
		storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT count(*) FROM evidence`).Scan(&n), "count")
		return n
	}
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO evidence(kind, snapshot_id, path, layer, rule_id)
			SELECT 'link', id, 'a.md', 'L1', 'links@1' FROM snapshots LIMIT 1`)
		return err
	}), "foreign evidence")
	a := storetest.ClaimRecordForTest(t, 1, 0)
	ref := store.ClaimRef{Doc: a.Doc, ClaimKey: a.ClaimKey}
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	ev := func(n int) []store.ClaimEvidenceRecord {
		out := make([]store.ClaimEvidenceRecord, n)
		for i := range out {
			out[i] = store.ClaimEvidenceRecord{
				Evidence: engine.Evidence{Kind: engine.EvidenceLink, Path: "a.go"}, Stance: "mentions", Tier: engine.Direct, Confidence: 1,
			}
		}
		return out
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, func(yield func(store.ClaimRecord) bool) { yield(a) })
	}), "claims")
	put := func(layer engine.Layer, n int) {
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
			return tx.ReplaceEvidence(key, ref, layer, ev(n))
		}), "evidence")
	}
	put(engine.L1, 3)
	put(engine.L2, 2)
	if n := count(); n != 6 {
		t.Fatalf("%d evidence rows, want 6", n)
	}
	put(engine.L1, 1)
	if n := count(); n != 4 {
		t.Fatalf("%d evidence rows after a smaller L1 replace, want 4", n)
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, func(func(store.ClaimRecord) bool) {})
	}), "drop claims")
	if n := count(); n != 1 {
		t.Fatalf("%d evidence rows after the claims went, want the 1 foreign row", n)
	}
}
