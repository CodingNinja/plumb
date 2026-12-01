package index_test

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"slices"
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

func openGraphDB(t *testing.T) (storetest.GraphFixture, *infra.DB) {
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
	g, err := recindex.NewGraph(db, id.String())
	storetest.NoErr(t, err, "NewGraph")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.GraphFixture{
		Writer: g, Reader: g,
		Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id},
	}, db
}

func TestContractGraphStore(t *testing.T) {
	t.Parallel()
	storetest.RunGraphStore(t, func(t *testing.T) storetest.GraphFixture {
		f, _ := openGraphDB(t)
		return f
	})
}

// A replace removes the evidence of its own edges, keeps evidence a finding cites, and keeps other rules' evidence.
func TestReplaceKeepsFindingEvidence(t *testing.T) {
	t.Parallel()
	f, db := openGraphDB(t)
	def := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	storetest.GraphSetup(t, &f)
	edge := func(rule string, n int, line int) store.EdgeRecord {
		return store.EdgeRecord{Rule: rule, Layer: engine.L1, Edge: engine.Edge{
			Src: engine.Node{Kind: engine.NodeDoc, ID: "d"}, Type: engine.EdgeReferences,
			Dst: engine.Node{Kind: engine.NodeFile, ID: fmt.Sprintf("f%d", n)}, Tier: engine.Direct, Confidence: 1,
			Evidence: &engine.Evidence{Kind: engine.EvidenceLink, Path: "x.md", StartLine: line},
		}}
	}
	put := func(rule string, edges ...store.EdgeRecord) {
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.GraphTx) error {
			return tx.ReplaceRuleRows(def, rule, engine.L1, slices.Values(edges))
		}), "replace")
	}
	put("links@1", edge("links@1", 0, 1), edge("links@1", 1, 2))
	put("other@1", edge("other@1", 0, 3))
	count := func(q string) (n int) {
		storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), q).Scan(&n), "count")
		return n
	}
	if n := count(`SELECT count(*) FROM evidence`); n != 3 {
		t.Fatalf("%d evidence rows, want 3", n)
	}
	// A finding cites one of links@1's evidence rows (it would be its own L2 row in real use).
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		if _, err := tx.Exec(`INSERT INTO findings(snapshot_id, fingerprint, rule_id, rule_version, category, severity,
				default_state, subject_kind, subject_id, title, explanation, evidence_hash, basis, detected_at)
			SELECT id, 'fp', 'f@1', 1, 'integrity', 'low', 'confirmed', 'doc', 'd', 't', '{}', 'h', 'observed', 0
			FROM snapshots LIMIT 1`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO finding_evidence(finding_id, evidence_id)
			SELECT (SELECT id FROM findings), id FROM evidence WHERE rule_id = 'links@1' AND start_line = 1`)
		return err
	}), "finding")
	put("links@1")
	if n := count(`SELECT count(*) FROM evidence`); n != 2 {
		t.Fatalf("%d evidence rows after the replace, want the cited one and the other rule's", n)
	}
	if n := count(`SELECT count(*) FROM evidence WHERE start_line = 1`); n != 1 {
		t.Fatal("the evidence a finding cites was deleted")
	}
}
