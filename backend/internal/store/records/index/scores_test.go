package index_test

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

func openScores(t *testing.T) (storetest.ScoreFixture, *infra.DB) {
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
	s, err := recindex.NewScores(db, id.String())
	storetest.NoErr(t, err, "NewScores")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.ScoreFixture{
		Writer: s, Reader: s,
		Docs: storetest.DocumentFixture{
			Writer: d, Reader: d, Contents: c,
			Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id},
		},
	}, db
}

func TestContractScoreStore(t *testing.T) {
	t.Parallel()
	storetest.RunScoreStore(t, func(t *testing.T) storetest.ScoreFixture {
		f, _ := openScores(t)
		return f
	})
}

// BeginL2 resets the L2 columns of snapshot_documents and a classification set touches none of them.
func TestL2ColumnsResetAndClassificationKeepsThem(t *testing.T) {
	t.Parallel()
	f, db := openScores(t)
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	uids := storetest.ScoreSetup(t, &f, 2)
	row := func() (judged, final, label string, contested, session int) {
		var j, fi, l *string
		storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT lifecycle_judged, lifecycle_final, authority_label,
			authority_contested, is_session_artifact FROM snapshot_documents WHERE doc_id = ?`, uids[0].String()).Scan(&j, &fi, &l, &contested, &session), "row")
		str := func(p *string) string {
			if p == nil {
				return "<null>"
			}
			return *p
		}
		return str(j), str(fi), str(l), contested, session
	}
	if j, fi, l, c, s := row(); j != "<null>" || fi != "<null>" || l != "<null>" || c != 0 || s != 0 {
		t.Fatalf("a new row has L2 values %v %v %v %v %v", j, fi, l, c, s)
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		if err := tx.BeginL2(key, storetest.Epoch, "h"); err != nil {
			return err
		}
		if err := tx.SetLifecycleL2(key, seq(store.LifecycleL2{Doc: uids[0], Judged: "completed", Final: store.FinalCompleted, FinalBasis: "b", IsSessionArtifact: true})); err != nil {
			return err
		}
		return tx.SetAuthorityLabels(key, seq(store.AuthorityLabel{Doc: uids[0], Label: store.LabelSuperseded, Contested: true}))
	}), "L2 writes")
	if j, fi, l, c, s := row(); j != "completed" || fi != "completed" || l != "superseded" || c != 1 || s != 1 {
		t.Fatalf("L2 columns = %v %v %v %v %v", j, fi, l, c, s)
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.SetL1Classification(key, seq(store.DocClassification{
			Doc: uids[0], Intent: "plan", IntentConfidence: 1, IntentBasis: "path",
			Stance: "current", LifecycleBase: "active", LifecycleBaseBasis: "x",
		}))
	}), "classification")
	if j, _, l, _, _ := row(); j != "completed" || l != "superseded" {
		t.Fatal("a classification set changed an L2 column")
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error { return tx.BeginL2(key, storetest.Epoch, "h") }), "BeginL2")
	if j, fi, l, c, s := row(); j != "<null>" || fi != "<null>" || l != "<null>" || c != 0 || s != 0 {
		t.Fatalf("BeginL2 left L2 columns %v %v %v %v %v", j, fi, l, c, s)
	}
	var intent string
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT intent FROM snapshot_documents WHERE doc_id = ?`, uids[0].String()).Scan(&intent), "intent")
	if intent != "plan" {
		t.Fatalf("BeginL2 reset the L1 intent to %q", intent)
	}
}

func seq[T any](items ...T) func(func(T) bool) {
	return func(yield func(T) bool) {
		for _, v := range items {
			if !yield(v) {
				return
			}
		}
	}
}
