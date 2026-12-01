package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// ClaimFixture is one backend's claims store over one repository's index.
type ClaimFixture struct {
	Writer store.ClaimWriter
	Reader store.ClaimReader
	// Contents and Docs write the contents and documents (with their snapshot rows) the claims hang on.
	Contents store.ContentWriter
	Docs     store.DocumentWriter
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
}

// RunClaimStore runs the store.ClaimWriter and store.ClaimReader contract against fresh fixtures from open.
func RunClaimStore(t *testing.T, open func(t *testing.T) ClaimFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *ClaimFixture)
	}{
		{"RoundTrip", clRoundTrip},
		{"ReplaceIsolationPerDoc", clIsolationDoc},
		{"ReplaceIsDeterministicAndDropsStale", clReplaceStale},
		{"VocabRoundTrip", clVocab},
		{"EvidenceLayersAreIsolated", clEvidence},
		{"StatesAndRefutations", clStates},
		{"SnapshotTablesAreIsolatedPerSnapshot", clSnapshotIsolation},
		{"ClaimsPagedWithTies", clPaged},
		{"LookupsByKeyPatternSubject", clLookups},
		{"OneFeedRowPerReplace", clFeedRows},
		{"RolledBackUnitLeavesNoFeedRow", clRollback},
		{"InvalidInput", clInvalid},
		{"NotFound", clNotFound},
		{"CursorsAreListBound", clCursors},
		{"NoRowIDsInExportedTypes", clNoRowIDs},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			ClaimSetup(t, &fx)
			c.run(t, &fx)
		})
	}
}

var (
	clDefault = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	clFeature = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
)

const clDocs = 5

// clDocFixture borrows the document suite's helpers.
func clDocFixture(f *ClaimFixture) *DocumentFixture {
	return &DocumentFixture{Writer: f.Docs, Contents: f.Contents, Index: f.Index}
}

// ClaimSetup creates the snapshots (the default main and the feature branch), clDocs contents and documents, and
// puts document n with content n into both snapshots; exported for backend tests that need the same fixture.
func ClaimSetup(t *testing.T, f *ClaimFixture) {
	t.Helper()
	df := clDocFixture(f)
	dcSetup(t, df, 3)
	ns := make([]int, 0, clDocs)
	docs := make([]store.DocumentRecord, 0, clDocs)
	for n := 1; n <= clDocs; n++ {
		ns = append(ns, n)
		docs = append(docs, dcDoc(t, n))
	}
	dcContent(t, df, ns...)
	dcPutDocs(t, df, docs...)
	for _, key := range []store.SnapshotKey{clDefault, clFeature} {
		var recs []store.SnapshotDocumentRecord
		for i := range docs {
			recs = append(recs, dcSnapDoc(t, &docs[i], i+1, store.FileClean))
		}
		dcPutSnap(t, df, key, recs...)
	}
}

func clDoc(t *testing.T, n int) core.DocUID { return dcDoc(t, n).UID }

// clClaim is claim k of document n under content n. Every optional field is set when k is even.
func clClaim(t *testing.T, n, k int) store.ClaimRecord {
	t.Helper()
	c := store.ClaimRecord{
		Doc: clDoc(t, n), Content: ctOID(t, n), SectionOrdinal: store.NoParent,
		ClaimKey: fmt.Sprintf("ck-%d-%04d", n, k), ValueSignature: fmt.Sprintf("vs-%d", k), Text: fmt.Sprintf("The rate is %d Hz.", k),
		Assertion: store.AssertionAsserted, StartByte: k * 100, EndByte: k*100 + 40, Source: store.SourceLexicon,
		Extractor: "rule:checkable-sentence@1", Basis: engine.Observed,
	}
	if k%2 == 0 {
		c.SectionOrdinal = k % 3
		c.Tokens = []store.CheckableToken{{Kind: "number_unit", Value: "20 Hz"}, {Kind: "identifier", Value: "rate"}}
		c.Assertion, c.HedgeCues, c.Source = store.AssertionHedged, []string{"probably", "nearest relative"}, store.SourceRepoVocabulary
		c.QuotePrefix, c.QuoteSuffix, c.EpistemicLabel = "prefix ", " suffix", "INFERRED"
		c.Subject, c.Predicate, c.Object = "the rate", "is", "20 hz"
		c.PatternKey = "the rate\x1fis\x1f20 hz"
	}
	return c
}

func clReplace(t *testing.T, f *ClaimFixture, n int, recs ...store.ClaimRecord) {
	t.Helper()
	NoErr(t, clReplaceErr(t, f, n, recs...), "ReplaceDocClaims")
}

func clReplaceErr(t *testing.T, f *ClaimFixture, n int, recs ...store.ClaimRecord) error {
	t.Helper()
	return f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(ctOID(t, n), clDoc(t, n), slices.Values(recs))
	})
}

func clOf(t *testing.T, f *ClaimFixture, n, limit int) []store.ClaimRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
		return f.Reader.ClaimsOfDoc(t.Context(), ctOID(t, n), clDoc(t, n), p)
	})
}

func clRef(t *testing.T, c *store.ClaimRecord) store.ClaimRef {
	t.Helper()
	return store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}
}

func clRoundTrip(t *testing.T, f *ClaimFixture) {
	a, b := clClaim(t, 1, 0), clClaim(t, 1, 1)
	// Two claims with one claim key: the ordinal ranks them by start byte.
	c, d := clClaim(t, 1, 2), clClaim(t, 1, 2)
	d.StartByte, d.EndByte, d.Ordinal = 900, 940, 1
	clReplace(t, f, 1, d, c, b, a)
	got := clOf(t, f, 1, 3)
	want := []store.ClaimRecord{a, b, c, d}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip differs:\n got %+v\nwant %+v", got, want)
	}
	// The same replace again changes nothing.
	clReplace(t, f, 1, a, b, c, d)
	if again := clOf(t, f, 1, 100); !reflect.DeepEqual(again, want) {
		t.Fatalf("a repeated replace changed the claims:\n got %+v\nwant %+v", again, want)
	}
	if other := clOf(t, f, 2, 100); len(other) != 0 {
		t.Fatalf("doc 2 has %d claims", len(other))
	}
}

func clIsolationDoc(t *testing.T, f *ClaimFixture) {
	clReplace(t, f, 1, clClaim(t, 1, 0), clClaim(t, 1, 1))
	clReplace(t, f, 2, clClaim(t, 2, 0))
	// The same doc under another content is a different row set (content-addressed rows).
	other := clClaim(t, 1, 5)
	other.Content = ctOID(t, 2)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(ctOID(t, 2), clDoc(t, 1), slices.Values([]store.ClaimRecord{other}))
	}), "ReplaceDocClaims of doc 1 under content 2")
	clReplace(t, f, 1, clClaim(t, 1, 3))
	if got := clOf(t, f, 1, 10); len(got) != 1 || got[0].ClaimKey != clClaim(t, 1, 3).ClaimKey {
		t.Fatalf("doc 1 claims = %+v after a replace", got)
	}
	if got := clOf(t, f, 2, 10); len(got) != 1 || !reflect.DeepEqual(got[0], clClaim(t, 2, 0)) {
		t.Fatalf("doc 2 claims changed by a replace of doc 1: %+v", got)
	}
	got, _, err := f.Reader.ClaimsOfDoc(t.Context(), ctOID(t, 2), clDoc(t, 1), store.Page{})
	NoErr(t, err, "ClaimsOfDoc")
	if len(got) != 1 || !reflect.DeepEqual(got[0], other) {
		t.Fatalf("doc 1 under content 2 = %+v, want its own claim %+v", got, other)
	}
	clReplace(t, f, 1)
	if got := clOf(t, f, 1, 10); len(got) != 0 {
		t.Fatalf("an empty replace left %d claims", len(got))
	}
}

func clReplaceStale(t *testing.T, f *ClaimFixture) {
	var recs []store.ClaimRecord
	for k := range 1200 { // three units
		recs = append(recs, clClaim(t, 1, k))
	}
	clReplace(t, f, 1, recs...)
	if got := clOf(t, f, 1, 1000); len(got) != 1200 {
		t.Fatalf("%d claims after a replace of 1200", len(got))
	}
	clReplace(t, f, 1, recs[:10]...)
	if got := clOf(t, f, 1, 1000); len(got) != 10 {
		t.Fatalf("%d claims after a smaller replace, want 10", len(got))
	}
}

func clVocab(t *testing.T, f *ClaimFixture) {
	id := f.Index.RepoID
	a := store.VocabRecord{Label: "INFERRED", MapsTo: store.MapsHedged, Occurrences: 6, DocCount: 2, Adopted: true,
		Examples: []store.VocabExample{{Path: "docs/a.md", Line: 3}, {Path: "docs/b.md", Line: 9}}}
	b := store.VocabRecord{Label: "READ", MapsTo: store.MapsAsserted, Occurrences: 1, DocCount: 1}
	put := func(labels ...store.VocabRecord) {
		NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error { return tx.ReplaceVocab(id, labels) }), "ReplaceVocab")
	}
	put(b, a)
	got := idxAll(t, 1, func(p store.Page) ([]store.VocabRecord, store.Cursor, error) {
		return f.Reader.Vocab(t.Context(), id, p)
	})
	if !reflect.DeepEqual(got, []store.VocabRecord{a, b}) {
		t.Fatalf("vocab = %+v, want %+v and %+v", got, a, b)
	}
	put(b)
	got = idxAll(t, 10, func(p store.Page) ([]store.VocabRecord, store.Cursor, error) {
		return f.Reader.Vocab(t.Context(), id, p)
	})
	if !reflect.DeepEqual(got, []store.VocabRecord{b}) {
		t.Fatalf("vocab after a replace = %+v, want %+v", got, b)
	}
	put()
	got = idxAll(t, 10, func(p store.Page) ([]store.VocabRecord, store.Cursor, error) {
		return f.Reader.Vocab(t.Context(), id, p)
	})
	if len(got) != 0 {
		t.Fatalf("vocab after an empty replace = %+v", got)
	}
}

func clEv(n int) store.ClaimEvidenceRecord {
	return store.ClaimEvidenceRecord{
		Evidence: engine.Evidence{Kind: engine.EvidenceLink, Path: "src/a.go", ContentOID: "c0", StartLine: n + 1, EndLine: n + 2,
			Excerpt: fmt.Sprintf("rate = %d", n), Detail: []byte(`{"k":1}`)},
		Stance: "supports", Tier: engine.Direct, Confidence: 0.75,
	}
}

func clEvOf(t *testing.T, f *ClaimFixture, key store.SnapshotKey, ref store.ClaimRef, limit int) []store.ClaimEvidenceRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.ClaimEvidenceRecord, store.Cursor, error) {
		return f.Reader.Evidence(t.Context(), key, ref, p)
	})
}

func clReplaceEv(t *testing.T, f *ClaimFixture, key store.SnapshotKey, ref store.ClaimRef, layer engine.Layer, ev ...store.ClaimEvidenceRecord) error {
	t.Helper()
	return f.Writer.Update(t.Context(), func(tx store.ClaimTx) error { return tx.ReplaceEvidence(key, ref, layer, ev) })
}

func clEvidence(t *testing.T, f *ClaimFixture) {
	a, b := clClaim(t, 1, 0), clClaim(t, 1, 1)
	clReplace(t, f, 1, a, b)
	ra, rb := clRef(t, &a), clRef(t, &b)
	l1a, l1b := clEv(1), clEv(2)
	NoErr(t, clReplaceEv(t, f, clDefault, ra, engine.L1, l1a, l1b), "L1 evidence")
	l2 := clEv(3)
	l2.Stance, l2.Tier, l2.Evidence.Kind = "contradicts", engine.Semantic, engine.EvidenceVerification
	NoErr(t, clReplaceEv(t, f, clDefault, ra, engine.L2, l2), "L2 evidence")
	NoErr(t, clReplaceEv(t, f, clDefault, rb, engine.L1, l1a), "L1 evidence of b")
	want := func(layer engine.Layer, e store.ClaimEvidenceRecord) store.ClaimEvidenceRecord {
		e.Layer = layer
		return e
	}
	got := clEvOf(t, f, clDefault, ra, 2)
	if w := []store.ClaimEvidenceRecord{want(engine.L1, l1a), want(engine.L1, l1b), want(engine.L2, l2)}; !reflect.DeepEqual(got, w) {
		t.Fatalf("evidence differs:\n got %+v\nwant %+v", got, w)
	}
	// Replacing L1 keeps L2, and the other claim and snapshot.
	fresh := clEv(9)
	NoErr(t, clReplaceEv(t, f, clDefault, ra, engine.L1, fresh), "replace L1")
	got = clEvOf(t, f, clDefault, ra, 10)
	if w := []store.ClaimEvidenceRecord{want(engine.L1, fresh), want(engine.L2, l2)}; !reflect.DeepEqual(got, w) {
		t.Fatalf("evidence after an L1 replace:\n got %+v\nwant %+v", got, w)
	}
	if got := clEvOf(t, f, clDefault, rb, 10); len(got) != 1 {
		t.Fatalf("claim b has %d evidence rows, want 1", len(got))
	}
	// Replacing L2 with nothing keeps L1.
	NoErr(t, clReplaceEv(t, f, clDefault, ra, engine.L2), "empty L2 replace")
	if got := clEvOf(t, f, clDefault, ra, 10); len(got) != 1 || got[0].Layer != engine.L1 {
		t.Fatalf("evidence after an empty L2 replace = %+v", got)
	}
	if got := clEvOf(t, f, clFeature, ra, 10); len(got) != 0 {
		t.Fatalf("the feature snapshot has %d evidence rows", len(got))
	}
	// Re-extracting the doc's claims drops the evidence of the claims it replaces.
	clReplace(t, f, 1, a)
	if got := clEvOf(t, f, clDefault, ra, 10); len(got) != 0 {
		t.Fatalf("a replaced claim kept %d evidence rows", len(got))
	}
}

func clStateRec(ref store.ClaimRef, st store.ClaimState) store.ClaimStateRecord {
	return store.ClaimStateRecord{Claim: ref, State: st, Basis: engine.Observed}
}

func clStatesOf(t *testing.T, f *ClaimFixture, key store.SnapshotKey, flt store.ClaimStateFilter, limit int) []store.ClaimStateRecord { //nolint:gocritic // hugeParam: a test helper called with literals.
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.ClaimStateRecord, store.Cursor, error) {
		return f.Reader.States(t.Context(), key, flt, p)
	})
}

func clRefutesOf(t *testing.T, f *ClaimFixture, key store.SnapshotKey, limit int) []store.ClaimRefutation {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.ClaimRefutation, store.Cursor, error) {
		return f.Reader.Refutations(t.Context(), key, p)
	})
}

func clStates(t *testing.T, f *ClaimFixture) {
	a, b, c := clClaim(t, 1, 0), clClaim(t, 1, 1), clClaim(t, 2, 0)
	clReplace(t, f, 1, a, b)
	clReplace(t, f, 2, c)
	ra, rb, rc := clRef(t, &a), clRef(t, &b), clRef(t, &c)
	sa, sb, sc := clStateRec(ra, store.StateVerified), clStateRec(rb, store.StateDrifted), clStateRec(rc, store.StateContradicted)
	sb.Basis, sb.JudgementCacheKey = engine.Inferred, "jk-1"
	sa.Basis = engine.Judged
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{sc, sb, sa}))
	}), "ReplaceStates")
	got := clStatesOf(t, f, clDefault, store.ClaimStateFilter{}, 2)
	// Ordered by doc uid, claim key, start byte.
	want := []store.ClaimStateRecord{sa, sb, sc}
	if clDoc(t, 2).Compare(clDoc(t, 1)) < 0 {
		want = []store.ClaimStateRecord{sc, sa, sb}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("states differ:\n got %+v\nwant %+v", got, want)
	}
	if got := clStatesOf(t, f, clDefault, store.ClaimStateFilter{States: []store.ClaimState{store.StateDrifted, store.StateVerified}}, 10); len(got) != 2 {
		t.Fatalf("state filter returned %d, want 2", len(got))
	}
	if got := clStatesOf(t, f, clDefault, store.ClaimStateFilter{Doc: clDoc(t, 2)}, 10); !reflect.DeepEqual(got, []store.ClaimStateRecord{sc}) {
		t.Fatalf("doc filter returned %+v", got)
	}
	ref1 := store.ClaimRefutation{Claim: ra, RefutationID: "rf-2", Match: store.MatchPatternKey}
	ref2 := store.ClaimRefutation{Claim: ra, RefutationID: "rf-1", Match: store.MatchParaphrase}
	ref3 := store.ClaimRefutation{Claim: rc, RefutationID: "rf-1", Match: store.MatchSubjectObject}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceRefutations(clDefault, slices.Values([]store.ClaimRefutation{ref3, ref1, ref2}))
	}), "ReplaceRefutations")
	gr := clRefutesOf(t, f, clDefault, 1)
	wantR := []store.ClaimRefutation{ref2, ref1, ref3}
	if clDoc(t, 2).Compare(clDoc(t, 1)) < 0 {
		wantR = []store.ClaimRefutation{ref3, ref2, ref1}
	}
	if !reflect.DeepEqual(gr, wantR) {
		t.Fatalf("refutations differ:\n got %+v\nwant %+v", gr, wantR)
	}
	// Replacing the claims drops their states and refutations.
	clReplace(t, f, 2)
	if got := clStatesOf(t, f, clDefault, store.ClaimStateFilter{}, 10); len(got) != 2 {
		t.Fatalf("%d states after claims were replaced, want 2", len(got))
	}
	if got := clRefutesOf(t, f, clDefault, 10); len(got) != 2 {
		t.Fatalf("%d refutations after claims were replaced, want 2", len(got))
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return errors.Join(tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord(nil))),
			tx.ReplaceRefutations(clDefault, slices.Values([]store.ClaimRefutation(nil))))
	}), "empty replaces")
	if len(clStatesOf(t, f, clDefault, store.ClaimStateFilter{}, 10)) != 0 || len(clRefutesOf(t, f, clDefault, 10)) != 0 {
		t.Fatal("an empty replace left rows")
	}
}

func clSnapshotIsolation(t *testing.T, f *ClaimFixture) {
	a := clClaim(t, 1, 0)
	clReplace(t, f, 1, a)
	ra := clRef(t, &a)
	for _, key := range []store.SnapshotKey{clDefault, clFeature} {
		NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
			return errors.Join(tx.ReplaceStates(key, slices.Values([]store.ClaimStateRecord{clStateRec(ra, store.StateSupported)})),
				tx.ReplaceRefutations(key, slices.Values([]store.ClaimRefutation{{Claim: ra, RefutationID: "r", Match: store.MatchPatternKey}})),
				tx.ReplaceEvidence(key, ra, engine.L1, []store.ClaimEvidenceRecord{clEv(1)}))
		}), "writes in "+key.Name)
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return errors.Join(tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord(nil))),
			tx.ReplaceRefutations(clDefault, slices.Values([]store.ClaimRefutation(nil))),
			tx.ReplaceEvidence(clDefault, ra, engine.L1, nil))
	}), "clear the default snapshot")
	if len(clStatesOf(t, f, clFeature, store.ClaimStateFilter{}, 10)) != 1 || len(clRefutesOf(t, f, clFeature, 10)) != 1 ||
		len(clEvOf(t, f, clFeature, ra, 10)) != 1 {
		t.Fatal("clearing the default snapshot changed the feature snapshot")
	}
	if len(clStatesOf(t, f, clDefault, store.ClaimStateFilter{}, 10)) != 0 || len(clEvOf(t, f, clDefault, ra, 10)) != 0 {
		t.Fatal("the default snapshot kept rows")
	}
}

func clPaged(t *testing.T, f *ClaimFixture) {
	const perDoc = 500 // 5 docs of 500 claims: 2,500 claims
	pattern := "the rate\x1fis\x1f20 hz"
	for n := 1; n <= clDocs; n++ {
		recs := make([]store.ClaimRecord, 0, perDoc)
		for k := range perDoc {
			c := clClaim(t, n, k)
			c.ClaimKey, c.PatternKey = "shared-key", pattern // ties on every list key but the doc and the start byte
			c.Subject, c.Predicate, c.Object = "the rate", "is", "20 hz"
			recs = append(recs, c)
		}
		clReplace(t, f, n, recs...)
	}
	for name, list := range map[string]func(store.Page) ([]store.ClaimRecord, store.Cursor, error){
		"ByKey": func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return f.Reader.ClaimsByKey(t.Context(), "shared-key", p)
		},
		"ByPattern": func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return f.Reader.ClaimsByPattern(t.Context(), pattern, p)
		},
		"BySubject": func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return f.Reader.ClaimsBySubject(t.Context(), "the rate", p)
		},
	} {
		for _, limit := range []int{97, 1000} {
			got := idxAll(t, limit, list)
			if len(got) != clDocs*perDoc {
				t.Fatalf("%s limit %d: %d claims, want %d", name, limit, len(got), clDocs*perDoc)
			}
			seen := map[string]bool{}
			for i := range got {
				k := got[i].Doc.String() + "/" + fmt.Sprint(got[i].StartByte)
				if seen[k] {
					t.Fatalf("%s limit %d: claim %s listed twice", name, limit, k)
				}
				seen[k] = true
				if i > 0 && got[i-1].Doc.String() > got[i].Doc.String() {
					t.Fatalf("%s limit %d: claims out of order at %d", name, limit, i)
				}
			}
		}
	}
	// Within one doc, the 500 claims share a claim key: their ordinals are 0..499 by start byte.
	got := clOf(t, f, 3, 50)
	if len(got) != perDoc {
		t.Fatalf("doc 3 has %d claims", len(got))
	}
	for i := range got {
		if got[i].Ordinal != i {
			t.Fatalf("claim %d has ordinal %d", i, got[i].Ordinal)
		}
	}
	// An oversized limit is clamped (S10).
	page, _, err := f.Reader.ClaimsByKey(t.Context(), "shared-key", store.Page{Limit: 100000})
	NoErr(t, err, "ClaimsByKey")
	if len(page) != store.MaxLimit {
		t.Fatalf("an oversized limit returned %d claims, want %d", len(page), store.MaxLimit)
	}
}

func clLookups(t *testing.T, f *ClaimFixture) {
	// The claim key hashes the doc uid in practice; tests may share one across docs and contents (value conflicts).
	a, b := clClaim(t, 1, 0), clClaim(t, 2, 0)
	b.ClaimKey, b.ValueSignature, b.PatternKey, b.Subject = a.ClaimKey, "vs-other", "", "other"
	b.Predicate, b.Object = "", ""
	clReplace(t, f, 1, a)
	clReplace(t, f, 2, b)
	got, _, err := f.Reader.ClaimsByKey(t.Context(), a.ClaimKey, store.Page{})
	NoErr(t, err, "ClaimsByKey")
	if len(got) != 2 || got[0].ValueSignature == got[1].ValueSignature {
		t.Fatalf("ClaimsByKey = %+v, want the two claims with their own value signatures", got)
	}
	got, _, err = f.Reader.ClaimsByPattern(t.Context(), a.PatternKey, store.Page{})
	NoErr(t, err, "ClaimsByPattern")
	if len(got) != 1 || !reflect.DeepEqual(got[0], a) {
		t.Fatalf("ClaimsByPattern = %+v", got)
	}
	got, _, err = f.Reader.ClaimsBySubject(t.Context(), "other", store.Page{})
	NoErr(t, err, "ClaimsBySubject")
	if len(got) != 1 || got[0].Doc != b.Doc {
		t.Fatalf("ClaimsBySubject = %+v", got)
	}
	got, _, err = f.Reader.ClaimsByKey(t.Context(), "none", store.Page{})
	NoErr(t, err, "ClaimsByKey of nothing")
	if len(got) != 0 {
		t.Fatalf("ClaimsByKey of an unknown key = %+v", got)
	}
}

func clFeedRows(t *testing.T, f *ClaimFixture) {
	a := clClaim(t, 1, 0)
	ra := clRef(t, &a)
	mark := idxFeed(t, f.Index)
	clReplace(t, f, 1, a)
	rows := mark()
	if len(rows) != 1 {
		t.Fatalf("a claims replace wrote %d feed rows", len(rows))
	}
	idxWantFeed(t, f.Index, rows, "claims", ctOID(t, 1).String()+"/"+clDoc(t, 1).String(), "primary", store.OpUpsert)
	mark = idxFeed(t, f.Index)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return errors.Join(
			tx.ReplaceVocab(f.Index.RepoID, []store.VocabRecord{{Label: "READ", MapsTo: store.MapsAsserted, Occurrences: 1, DocCount: 1}}),
			tx.ReplaceEvidence(clDefault, ra, engine.L1, []store.ClaimEvidenceRecord{clEv(1), clEv(2)}),
			tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{clStateRec(ra, store.StateSupported)})),
			tx.ReplaceRefutations(clDefault, slices.Values([]store.ClaimRefutation{{Claim: ra, RefutationID: "r", Match: store.MatchPatternKey}})))
	}), "other replaces")
	rows = mark()
	if len(rows) != 4 {
		t.Fatalf("four replaces wrote %d feed rows", len(rows))
	}
	idxWantFeed(t, f.Index, rows, "claims", "vocab", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "claims", "evidence/"+a.Doc.String()+"/"+a.ClaimKey+"/0/L1", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "claims", "states", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "claims", "refutations", "primary", store.OpUpsert)
	mark = idxFeed(t, f.Index)
	clReplace(t, f, 1)
	rows = mark()
	idxWantFeed(t, f.Index, rows, "claims", ctOID(t, 1).String()+"/"+clDoc(t, 1).String(), "primary", store.OpDelete)
}

func clRollback(t *testing.T, f *ClaimFixture) {
	a := clClaim(t, 1, 0)
	mark := idxFeed(t, f.Index)
	ghost := store.ClaimRef{Doc: a.Doc, ClaimKey: "ghost", Ordinal: 0}
	// The second step fails when applied, in the same unit as the first.
	err := f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return errors.Join(tx.ReplaceDocClaims(ctOID(t, 1), clDoc(t, 1), slices.Values([]store.ClaimRecord{a})),
			tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{clStateRec(ghost, store.StateVerified)})))
	})
	IsErr(t, err, store.ErrNotFound, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a rolled-back unit left %d feed rows", len(rows))
	}
	if got := clOf(t, f, 1, 10); len(got) != 0 {
		t.Fatalf("a rolled-back unit left %d claims", len(got))
	}
	boom := errors.New("boom")
	err = f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		NoErr(t, tx.ReplaceDocClaims(ctOID(t, 1), clDoc(t, 1), slices.Values([]store.ClaimRecord{a})), "ReplaceDocClaims")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if rows := mark(); len(rows) != 0 || len(clOf(t, f, 1, 10)) != 0 {
		t.Fatalf("a failed function left %d feed rows", len(rows))
	}
}

func clInvalid(t *testing.T, f *ClaimFixture) {
	good := clClaim(t, 1, 0)
	mut := func(fn func(*store.ClaimRecord)) store.ClaimRecord {
		c := good
		fn(&c)
		return c
	}
	for name, c := range map[string]store.ClaimRecord{
		"no claim key":     mut(func(c *store.ClaimRecord) { c.ClaimKey = "" }),
		"no value sig":     mut(func(c *store.ClaimRecord) { c.ValueSignature = "" }),
		"no text":          mut(func(c *store.ClaimRecord) { c.Text = "" }),
		"bad assertion":    mut(func(c *store.ClaimRecord) { c.Assertion = "maybe" }),
		"bad source":       mut(func(c *store.ClaimRecord) { c.Source = "guess" }),
		"inferred basis":   mut(func(c *store.ClaimRecord) { c.Basis = engine.Inferred }),
		"no extractor":     mut(func(c *store.ClaimRecord) { c.Extractor = "" }),
		"reversed range":   mut(func(c *store.ClaimRecord) { c.StartByte, c.EndByte = 10, 5 }),
		"bad token kind":   mut(func(c *store.ClaimRecord) { c.Tokens = []store.CheckableToken{{Kind: "nope", Value: "x"}} }),
		"pattern no spo":   mut(func(c *store.ClaimRecord) { c.Subject, c.PatternKey = "", "p" }),
		"other doc":        mut(func(c *store.ClaimRecord) { c.Doc = clDoc(t, 2) }),
		"other content":    mut(func(c *store.ClaimRecord) { c.Content = ctOID(t, 2) }),
		"negative section": mut(func(c *store.ClaimRecord) { c.SectionOrdinal = -2 }),
	} {
		if err := clReplaceErr(t, f, 1, c); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := clReplaceErr(t, f, 1, good, good); !errors.Is(err, store.ErrDuplicateClaim) {
		t.Errorf("a duplicate claim: error = %v, want ErrDuplicateClaim", err)
	}
	if got := clOf(t, f, 1, 10); len(got) != 0 {
		t.Fatalf("invalid input stored %d claims", len(got))
	}
	clReplace(t, f, 1, good)
	ra := clRef(t, &good)
	for name, fn := range map[string]func(store.ClaimTx) error{
		"unknown layer": func(tx store.ClaimTx) error { return tx.ReplaceEvidence(clDefault, ra, "L9", nil) },
		"bad stance": func(tx store.ClaimTx) error {
			e := clEv(1)
			e.Stance = "x"
			return tx.ReplaceEvidence(clDefault, ra, engine.L1, []store.ClaimEvidenceRecord{e})
		},
		"bad tier": func(tx store.ClaimTx) error {
			e := clEv(1)
			e.Tier = 0
			return tx.ReplaceEvidence(clDefault, ra, engine.L1, []store.ClaimEvidenceRecord{e})
		},
		"bad confidence": func(tx store.ClaimTx) error {
			e := clEv(1)
			e.Confidence = 2
			return tx.ReplaceEvidence(clDefault, ra, engine.L1, []store.ClaimEvidenceRecord{e})
		},
		"wrong layer row": func(tx store.ClaimTx) error {
			e := clEv(1)
			e.Layer = engine.L2
			return tx.ReplaceEvidence(clDefault, ra, engine.L1, []store.ClaimEvidenceRecord{e})
		},
		"too much evidence": func(tx store.ClaimTx) error {
			return tx.ReplaceEvidence(clDefault, ra, engine.L1, make([]store.ClaimEvidenceRecord, store.MaxClaimEvidence+1))
		},
		"bad state": func(tx store.ClaimTx) error {
			return tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{{Claim: ra, State: "x", Basis: engine.Observed}}))
		},
		"bad state basis": func(tx store.ClaimTx) error {
			return tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{{Claim: ra, State: store.StateVerified, Basis: "x"}}))
		},
		"duplicate state": func(tx store.ClaimTx) error {
			s := clStateRec(ra, store.StateVerified)
			return tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{s, s}))
		},
		"no refutation id": func(tx store.ClaimTx) error {
			return tx.ReplaceRefutations(clDefault, slices.Values([]store.ClaimRefutation{{Claim: ra, Match: store.MatchPatternKey}}))
		},
		"bad match": func(tx store.ClaimTx) error {
			return tx.ReplaceRefutations(clDefault, slices.Values([]store.ClaimRefutation{{Claim: ra, RefutationID: "r", Match: "x"}}))
		},
		"no claim ref": func(tx store.ClaimTx) error {
			return tx.ReplaceStates(clDefault, slices.Values([]store.ClaimStateRecord{{State: store.StateVerified, Basis: engine.Observed}}))
		},
		"bad vocab mapping": func(tx store.ClaimTx) error {
			return tx.ReplaceVocab(f.Index.RepoID, []store.VocabRecord{{Label: "X", MapsTo: "x"}})
		},
		"duplicate label": func(tx store.ClaimTx) error {
			v := store.VocabRecord{Label: "X", MapsTo: store.MapsHedged}
			return tx.ReplaceVocab(f.Index.RepoID, []store.VocabRecord{v, v})
		},
		"too many examples": func(tx store.ClaimTx) error {
			return tx.ReplaceVocab(f.Index.RepoID, []store.VocabRecord{{Label: "X", MapsTo: store.MapsHedged, Examples: make([]store.VocabExample, 4)}})
		},
	} {
		if err := f.Writer.Update(t.Context(), fn); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func clNotFound(t *testing.T, f *ClaimFixture) {
	a := clClaim(t, 1, 0)
	ra := clRef(t, &a)
	missing := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/nope"}
	other, err := core.ParseContentOID(fmt.Sprintf("%040x", 0xdead))
	NoErr(t, err, "ParseContentOID")
	ao := a
	ao.Content = other
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(other, clDoc(t, 1), slices.Values([]store.ClaimRecord{ao}))
	}), store.ErrNotFound, "ReplaceDocClaims under an unknown content")
	// The claim does not exist yet.
	IsErr(t, clReplaceEv(t, f, clDefault, ra, engine.L1), store.ErrNotFound, "evidence of an unknown claim")
	clReplace(t, f, 1, a)
	IsErr(t, clReplaceEv(t, f, missing, ra, engine.L1), store.ErrNotFound, "evidence in an unknown snapshot")
	_, _, err = f.Reader.Evidence(t.Context(), missing, ra, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Evidence in an unknown snapshot")
	_, _, err = f.Reader.Evidence(t.Context(), clDefault, store.ClaimRef{Doc: a.Doc, ClaimKey: a.ClaimKey, Ordinal: 7}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Evidence of an unknown ordinal")
	_, _, err = f.Reader.States(t.Context(), missing, store.ClaimStateFilter{}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "States of an unknown snapshot")
	_, _, err = f.Reader.Refutations(t.Context(), missing, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Refutations of an unknown snapshot")
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceStates(missing, slices.Values([]store.ClaimStateRecord(nil)))
	}), store.ErrNotFound, "ReplaceStates in an unknown snapshot")
	// A claim of a content the snapshot does not hold under that doc is not found there.
	b := clClaim(t, 1, 3)
	b.Content = ctOID(t, 2)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(ctOID(t, 2), clDoc(t, 1), slices.Values([]store.ClaimRecord{b}))
	}), "claims of doc 1 under content 2")
	IsErr(t, clReplaceEv(t, f, clDefault, clRef(t, &b), engine.L1), store.ErrNotFound, "evidence of a claim of another content")
}

func clCursors(t *testing.T, f *ClaimFixture) {
	var recs []store.ClaimRecord
	for k := range 5 {
		recs = append(recs, clClaim(t, 1, k))
	}
	clReplace(t, f, 1, recs...)
	_, cur, err := f.Reader.ClaimsOfDoc(t.Context(), ctOID(t, 1), clDoc(t, 1), store.Page{Limit: 2})
	NoErr(t, err, "ClaimsOfDoc")
	if cur == "" {
		t.Fatal("no next cursor")
	}
	_, _, err = f.Reader.States(t.Context(), clDefault, store.ClaimStateFilter{}, store.Page{Cursor: cur})
	IsErr(t, err, store.ErrInvalidCursor, "a claims cursor in the states list")
	_, _, err = f.Reader.ClaimsByKey(t.Context(), "x", store.Page{Cursor: "garbage"})
	IsErr(t, err, store.ErrInvalidCursor, "a garbage cursor")
}

func clNoRowIDs(t *testing.T, _ *ClaimFixture) {
	for _, v := range []any{
		store.ClaimRecord{}, store.ClaimRef{}, store.VocabRecord{}, store.ClaimEvidenceRecord{},
		store.ClaimStateRecord{}, store.ClaimStateFilter{}, store.ClaimRefutation{}, store.CheckableToken{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "ClaimID", "ContentID", "EvidenceID", "SnapshotID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
		}
	}
}

// ClaimRecordForTest returns the suite's claim k of document n (content n), for backend tests of their own.
func ClaimRecordForTest(t *testing.T, n, k int) store.ClaimRecord { return clClaim(t, n, k) }
