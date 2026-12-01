package index_test

import (
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// A (content, doc) pair may hold MaxDocClaims claims and no more; a refused write stores nothing.
func TestClaimsDocBound(t *testing.T) {
	t.Parallel()
	f, _ := openClaimDB(t)
	storetest.ClaimSetup(t, &f)
	base := storetest.ClaimRecordForTest(t, 1, 0)
	gen := func(n int) []store.ClaimRecord {
		out := make([]store.ClaimRecord, n)
		for i := range out {
			c := base
			c.ClaimKey = fmt.Sprintf("k-%05d", i)
			c.StartByte, c.EndByte = i*10, i*10+5
			out[i] = c
		}
		return out
	}
	put := func(n int) error {
		return f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
			return tx.ReplaceDocClaims(base.Content, base.Doc, slices.Values(gen(n)))
		})
	}
	storetest.NoErr(t, put(store.MaxDocClaims), "exactly the maximum")
	if err := put(store.MaxDocClaims + 1); err == nil {
		t.Fatal("MaxDocClaims+1 claims were accepted")
	}
	n := 0
	cur := store.Cursor("")
	for {
		page, next, err := f.Reader.ClaimsOfDoc(t.Context(), base.Content, base.Doc, store.Page{Limit: store.MaxLimit, Cursor: cur})
		storetest.NoErr(t, err, "ClaimsOfDoc")
		n += len(page)
		if next == "" {
			break
		}
		cur = next
	}
	if n != store.MaxDocClaims {
		t.Fatalf("a refused replace changed the stored claims: %d, want %d", n, store.MaxDocClaims)
	}
}

// A vocabulary may hold MaxVocab labels and no more.
func TestVocabBound(t *testing.T) {
	t.Parallel()
	f, _ := openClaimDB(t)
	storetest.ClaimSetup(t, &f)
	gen := func(n int) []store.VocabRecord {
		out := make([]store.VocabRecord, n)
		for i := range out {
			out[i] = store.VocabRecord{Label: fmt.Sprintf("L%05d", i), MapsTo: store.MapsHedged, Occurrences: 1, DocCount: 1}
		}
		return out
	}
	put := func(n int) error {
		return f.Writer.Update(t.Context(), func(tx store.ClaimTx) error { return tx.ReplaceVocab(f.Index.RepoID, gen(n)) })
	}
	storetest.NoErr(t, put(store.MaxVocab), "exactly the maximum")
	if err := put(store.MaxVocab + 1); err == nil {
		t.Fatal("MaxVocab+1 labels were accepted")
	}
	got, _, err := f.Reader.Vocab(t.Context(), f.Index.RepoID, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Vocab")
	if len(got) != min(store.MaxVocab, store.MaxLimit) {
		t.Fatalf("a refused replace changed the vocabulary: %d labels", len(got))
	}
}

// Exactly MaxClaimEvidence rows are accepted per layer, are read back L1 first, and keep their written order.
func TestClaimEvidenceMaxAndOrder(t *testing.T) {
	t.Parallel()
	f, _ := openClaimDB(t)
	storetest.ClaimSetup(t, &f)
	a := storetest.ClaimRecordForTest(t, 1, 0)
	ref := store.ClaimRef{Doc: a.Doc, ClaimKey: a.ClaimKey}
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, slices.Values([]store.ClaimRecord{a}))
	}), "claims")
	mk := func(prefix string, n int) []store.ClaimEvidenceRecord {
		out := make([]store.ClaimEvidenceRecord, n)
		for i := range out {
			out[i] = store.ClaimEvidenceRecord{
				Evidence: engine.Evidence{Kind: engine.EvidenceLink, Path: fmt.Sprintf("%s%03d.go", prefix, i)},
				Stance:   "supports", Tier: engine.Direct, Confidence: 0.5,
			}
		}
		return out
	}
	// L2 is written first, so reading L1 first is the store's order, not insertion order.
	for _, s := range []struct {
		layer engine.Layer
		p     string
	}{{engine.L2, "b"}, {engine.L1, "a"}} {
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
			return tx.ReplaceEvidence(key, ref, s.layer, mk(s.p, store.MaxClaimEvidence))
		}), "evidence "+string(s.layer))
	}
	var got []store.ClaimEvidenceRecord
	cur := store.Cursor("")
	for {
		page, next, err := f.Reader.Evidence(t.Context(), key, ref, store.Page{Limit: 30, Cursor: cur})
		storetest.NoErr(t, err, "Evidence")
		got = append(got, page...)
		if next == "" {
			break
		}
		cur = next
	}
	if len(got) != 2*store.MaxClaimEvidence {
		t.Fatalf("%d evidence rows, want %d", len(got), 2*store.MaxClaimEvidence)
	}
	for i, e := range got {
		wantLayer, p := engine.L1, "a"
		if i >= store.MaxClaimEvidence {
			wantLayer, p = engine.L2, "b"
		}
		want := fmt.Sprintf("%s%03d.go", p, i%store.MaxClaimEvidence)
		if e.Layer != wantLayer || e.Evidence.Path != want {
			t.Fatalf("row %d = layer %s path %s, want %s %s", i, e.Layer, e.Evidence.Path, wantLayer, want)
		}
	}
}

// Replacing a doc's claims with different ones drops the states and refutations of the claims it replaces; a
// replace with the same claims (a second snapshot holding the content) keeps them (fp-27a).
func TestReplaceClaimsDropsStatesAndRefutations(t *testing.T) {
	t.Parallel()
	f, _ := openClaimDB(t)
	storetest.ClaimSetup(t, &f)
	a := storetest.ClaimRecordForTest(t, 1, 0)
	ref := store.ClaimRef{Doc: a.Doc, ClaimKey: a.ClaimKey}
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	upd := func(fn func(store.ClaimTx) error) {
		t.Helper()
		storetest.NoErr(t, f.Writer.Update(t.Context(), fn), "Update")
	}
	upd(func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, slices.Values([]store.ClaimRecord{a}))
	})
	upd(func(tx store.ClaimTx) error {
		if err := tx.ReplaceStates(key, slices.Values([]store.ClaimStateRecord{{Claim: ref, State: store.StateDrifted, Basis: engine.Observed}})); err != nil {
			return err
		}
		return tx.ReplaceRefutations(key, slices.Values([]store.ClaimRefutation{{Claim: ref, RefutationID: "r1", Match: store.MatchPatternKey}}))
	})
	if s, _, err := f.Reader.States(t.Context(), key, store.ClaimStateFilter{States: []store.ClaimState{store.StateDrifted}}, store.Page{}); err != nil || len(s) != 1 {
		t.Fatalf("states = %v, %v; want 1", s, err)
	}
	upd(func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, slices.Values([]store.ClaimRecord{a}))
	})
	s, _, err := f.Reader.States(t.Context(), key, store.ClaimStateFilter{}, store.Page{})
	storetest.NoErr(t, err, "States")
	r, _, err := f.Reader.Refutations(t.Context(), key, store.Page{})
	storetest.NoErr(t, err, "Refutations")
	if len(s) != 1 || len(r) != 1 {
		t.Fatalf("after replacing the same claims: %d states and %d refutations, want 1 and 1", len(s), len(r))
	}
	changed := a
	changed.Text += " (reworded)"
	upd(func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(a.Content, a.Doc, slices.Values([]store.ClaimRecord{changed}))
	})
	s, _, err = f.Reader.States(t.Context(), key, store.ClaimStateFilter{}, store.Page{})
	storetest.NoErr(t, err, "States")
	r, _, err = f.Reader.Refutations(t.Context(), key, store.Page{})
	storetest.NoErr(t, err, "Refutations")
	if len(s) != 0 || len(r) != 0 {
		t.Fatalf("after a claims replace: %d states and %d refutations remain, want none", len(s), len(r))
	}
}
