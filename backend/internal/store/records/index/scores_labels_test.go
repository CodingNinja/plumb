package index_test

import (
	"context"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// labelReader is what the document service reaches the label and final-lifecycle columns through.
type labelReader interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
	LifecycleL2(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.LifecycleL2, bool, error)
}

// The label and final-lifecycle columns read back what the engines wrote, absent before and after BeginL2.
func TestLabelAndFinalLifecycleReadBack(t *testing.T) {
	t.Parallel()
	f, _ := openScores(t)
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	uids := storetest.ScoreSetup(t, &f, 2)
	rd, ok := f.Reader.(labelReader)
	if !ok {
		t.Fatal("the score store does not read labels")
	}
	absent := func(when string) {
		t.Helper()
		if _, ok, err := rd.AuthorityLabelOf(t.Context(), key, uids[0]); err != nil || ok {
			t.Fatalf("%s: label ok=%v err=%v", when, ok, err)
		}
		if _, ok, err := rd.LifecycleL2(t.Context(), key, uids[0]); err != nil || ok {
			t.Fatalf("%s: lifecycle ok=%v err=%v", when, ok, err)
		}
	}
	absent("a new row")
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		if err := tx.BeginL2(key, storetest.Epoch, "h"); err != nil {
			return err
		}
		if err := tx.SetLifecycleL2(key, seq(store.LifecycleL2{Doc: uids[0], Judged: "active", Final: store.FinalNeedsReview, FinalBasis: "stale", IsSessionArtifact: true})); err != nil {
			return err
		}
		return tx.SetAuthorityLabels(key, seq(store.AuthorityLabel{Doc: uids[0], Label: store.LabelSourceOfTruth, Contested: true}))
	}), "L2 writes")
	l, ok, err := rd.AuthorityLabelOf(t.Context(), key, uids[0])
	if err != nil || !ok || l.Label != store.LabelSourceOfTruth || !l.Contested || l.Doc != uids[0] {
		t.Fatalf("label = %+v ok=%v err=%v", l, ok, err)
	}
	fin, ok, err := rd.LifecycleL2(t.Context(), key, uids[0])
	if err != nil || !ok || fin.Final != store.FinalNeedsReview || fin.Judged != "active" || fin.FinalBasis != "stale" || !fin.IsSessionArtifact {
		t.Fatalf("lifecycle = %+v ok=%v err=%v", fin, ok, err)
	}
	if _, ok, err := rd.AuthorityLabelOf(t.Context(), key, uids[1]); err != nil || ok {
		t.Fatalf("an unlabelled document reads ok=%v err=%v", ok, err)
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error { return tx.BeginL2(key, storetest.Epoch, "h") }), "BeginL2")
	absent("after BeginL2")
	if _, _, err := rd.AuthorityLabelOf(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, uids[0]); err == nil {
		t.Fatal("an unknown snapshot read without an error")
	}
}
