package index_test

import (
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

// An overlay given the same L1 claim evidence as its base stores no evidence of its own and shows the base's; a
// later change of the base's rows leaves what the overlay shows alone (copy on write); a repeated identical write
// writes nothing, in the default too (b2-15).
func TestOverlayClaimEvidenceIsSharedWithTheBase(t *testing.T) {
	t.Parallel()
	f, db := openClaimDB(t)
	storetest.ClaimSetup(t, &f) // main (the default) and feature (an overlay of main) show the same documents
	main := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	feature := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
	a := storetest.ClaimRecordForTest(t, 1, 0)
	ref := store.ClaimRef{Doc: a.Doc, ClaimKey: a.ClaimKey}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, slices.Values([]store.ClaimRecord{a}))
	}), "claims")
	ev := func(ns ...int) []store.ClaimEvidenceRecord {
		out := make([]store.ClaimEvidenceRecord, len(ns))
		for i, n := range ns {
			out[i] = store.ClaimEvidenceRecord{
				Evidence: engine.Evidence{Kind: engine.EvidenceSymbolMatch, Path: fmt.Sprintf("src/%d.go", n), StartLine: n,
					EndLine: n + 1, Excerpt: fmt.Sprintf("func F%d()", n), Detail: []byte(`{"n":1}`)},
				Stance: "supports", Tier: engine.Direct, Confidence: 0.9,
			}
		}
		return out
	}
	put := func(w store.ClaimWriter, key store.SnapshotKey, rows []store.ClaimEvidenceRecord) {
		t.Helper()
		storetest.NoErr(t, w.Update(t.Context(), func(tx store.ClaimTx) error {
			return tx.ReplaceEvidence(key, ref, engine.L1, rows)
		}), "ReplaceEvidence "+key.Name)
	}
	// counts is the stored rows: claim_evidence and evidence of the overlay, inherited rows, every evidence row,
	// and the feed.
	type counts struct{ overlayCE, overlayEv, inherited, evidence, feed int }
	count := func() (c counts) {
		t.Helper()
		storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT
			(SELECT count(*) FROM claim_evidence ce JOIN snapshots s ON s.id = ce.snapshot_id WHERE s.base_snapshot_id IS NOT NULL),
			(SELECT count(*) FROM evidence e JOIN snapshots s ON s.id = e.snapshot_id WHERE s.base_snapshot_id IS NOT NULL),
			(SELECT count(*) FROM claim_evidence_inherited), (SELECT count(*) FROM evidence), (SELECT count(*) FROM change_feed)`).
			Scan(&c.overlayCE, &c.overlayEv, &c.inherited, &c.evidence, &c.feed), "count")
		return c
	}
	shows := func(key store.SnapshotKey, want []store.ClaimEvidenceRecord) {
		t.Helper()
		got, _, err := f.Reader.Evidence(t.Context(), key, ref, store.Page{Limit: 10})
		storetest.NoErr(t, err, "Evidence "+key.Name)
		for i := range want {
			want[i].Layer = engine.L1
		}
		if len(got) != len(want) || (len(got) > 0 && !slices.EqualFunc(got, want, func(x, y store.ClaimEvidenceRecord) bool {
			return fmt.Sprint(x) == fmt.Sprint(y)
		})) {
			t.Fatalf("%s shows %+v, want %+v", key.Name, got, want)
		}
	}

	put(f.Writer, main, ev(1, 2))
	start := count()
	put(f.Writer, main, ev(1, 2))
	if c := count(); c != start {
		t.Fatalf("an identical rewrite of the default wrote rows: %+v, then %+v", start, c)
	}
	put(f.Writer, feature, ev(1, 2))
	c := count()
	if c.overlayCE != 0 || c.overlayEv != 0 || c.evidence != start.evidence || c.inherited != 1 {
		t.Fatalf("the overlay with the base's evidence stored rows: %+v (before %+v)", c, start)
	}
	shows(feature, ev(1, 2))
	again := count()
	put(f.Writer, feature, ev(1, 2))
	if c := count(); c != again {
		t.Fatalf("an identical rewrite of the overlay wrote rows: %+v, then %+v", again, c)
	}

	// The base changes: the overlay keeps what was written for it, now as its own copy.
	put(f.Writer, main, ev(3))
	shows(main, ev(3))
	shows(feature, ev(1, 2))
	if c := count(); c.overlayCE != 2 || c.inherited != 0 {
		t.Fatalf("after the base changed the overlay holds %+v, want its 2 rows and nothing inherited", c)
	}
	// The overlay is written the base's new rows: its copy goes, it inherits again.
	put(f.Writer, feature, ev(3))
	shows(feature, ev(3))
	if c := count(); c.overlayCE != 0 || c.overlayEv != 0 || c.inherited != 1 {
		t.Fatalf("an overlay equal to its base again holds %+v", c)
	}
	// Different evidence, and none while the base has some, are the overlay's own.
	put(f.Writer, feature, ev(4))
	shows(feature, ev(4))
	shows(main, ev(3))
	put(f.Writer, feature, nil)
	shows(feature, nil)
	if c := count(); c.overlayCE != 0 || c.inherited != 0 {
		t.Fatalf("an emptied overlay holds %+v", c)
	}

	// Stored in full (the test reference), the overlay keeps its own copy and shows the same.
	full, err := recindex.NewClaims(db, f.Index.RepoID.String(), recindex.WithFullOverlayEvidence(true))
	storetest.NoErr(t, err, "NewClaims full")
	put(full, feature, ev(3))
	shows(feature, ev(3))
	if c := count(); c.overlayCE != 1 || c.inherited != 0 {
		t.Fatalf("a full overlay holds %+v, want its own row", c)
	}
}
