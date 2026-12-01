package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// FindingFixture is one backend's findings store over one repository's index.
type FindingFixture struct {
	Writer store.FindingWriter
	Reader store.FindingReader
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
	// RawInsertWithoutEvidence stores a finding with no evidence row in the snapshot, bypassing the store's writer,
	// and then runs the backend's commit-time check (§9.2) in the same unit. It returns the unit's error: the
	// backend must fail the unit, which leaves nothing stored.
	RawInsertWithoutEvidence func(t *testing.T, key store.SnapshotKey) error
}

// RunFindingStore runs the store.FindingWriter and store.FindingReader contract against fresh fixtures from open.
func RunFindingStore(t *testing.T, open func(t *testing.T) FindingFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *FindingFixture)
	}{
		{"RoundTripWithEvidence", ftRoundTrip},
		{"NoEvidenceIsRefused", ftNoEvidence},
		{"NoEvidenceInLaterGroupKeepsEarlierUnits", ftNoEvidenceLaterGroup},
		{"CommitCheckCatchesRawInsert", ftCommitCheck},
		{"ReplaceDropsStaleFindings", ftReplaceStale},
		{"ReplaceIsolationPerTableAndSnapshot", ftIsolation},
		{"PreviousBeforeReplace", ftPrevious},
		{"Filters", ftFilters},
		{"FindingsPaged", ftPaged},
		{"AttentionOrder", ftAttention},
		{"OneFeedRowPerReplace", ftFeedRows},
		{"InvalidInput", ftInvalid},
		{"NoRowIDsInExportedTypes", ftNoRowIDs},
		{"OverlayShowsExactlyWhatWasWritten", ftOverlay},
		{"AtomicUpdateReplacesEveryTableTogether", ftAtomicAll},
		{"AtomicUpdateRefusedWritesNothing", ftAtomicRefused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			FindingSetup(t, &fx)
			c.run(t, &fx)
		})
	}
}

var (
	ftDefault = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	ftFeature = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
)

// FindingSetup creates the snapshots the suite uses (the default and a feature branch); exported for backend tests
// that need the same fixture.
func FindingSetup(t *testing.T, f *FindingFixture) {
	t.Helper()
	GraphSetup(t, &GraphFixture{Index: f.Index})
}

func ftEvidence(n int) []engine.Evidence {
	return []engine.Evidence{
		{Kind: engine.EvidenceLink, Path: "docs/a.md", ContentOID: "c0", StartLine: n + 1, EndLine: n + 2, Excerpt: "see [x](y)", Detail: []byte(`{"k":1}`)},
		{Kind: engine.EvidenceLocation, Path: "src/a.go", CommitOID: "d0", SymbolKey: "a.Run"},
	}
}

// ftFinding is finding n: severity cycles through the five levels, the subject is doc n%7.
func ftFinding(n int) store.FindingRecord {
	rule, _ := engine.NewRuleID("integrity.broken_link", 1)
	sevs := []engine.Severity{engine.Critical, engine.High, engine.Medium, engine.Low, engine.Info}
	return store.FindingRecord{
		Fingerprint: fmt.Sprintf("fp-%05d", n), Rule: rule, DefaultState: "confirmed", Category: engine.CategoryIntegrity,
		Severity: sevs[n%5], Subject: engine.Subject{Kind: engine.NodeDoc, ID: fmt.Sprintf("doc-%d", n%7), Path: "docs/a.md", Line: n%3 + 1},
		Title: fmt.Sprintf("Broken link %d", n), Explanation: `{"summary":"s","signals":[],"suggestion":"","fix_prompt_template":""}`,
		EvidenceHash: fmt.Sprintf("eh-%d", n), Basis: engine.Observed, FirstSeenCommit: ftOID(), DetectedAt: Epoch,
		Evidence: ftEvidence(n),
	}
}

func ftOID() core.ObjectID {
	o, err := core.ParseObjectID(fmt.Sprintf("%040x", 2))
	if err != nil {
		panic(err)
	}
	return o
}

func ftReplace(t *testing.T, f *FindingFixture, key store.SnapshotKey, recs ...store.FindingRecord) {
	t.Helper()
	NoErr(t, ftReplaceErr(t, f, key, recs...), "ReplaceFindings")
}

func ftReplaceErr(t *testing.T, f *FindingFixture, key store.SnapshotKey, recs ...store.FindingRecord) error {
	return f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceFindings(key, slices.Values(recs))
	})
}

func ftAll(t *testing.T, f *FindingFixture, key store.SnapshotKey, flt store.FindingFilter, limit int) []store.FindingRecord { //nolint:gocritic // hugeParam: a test helper called with literals.
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return f.Reader.Findings(t.Context(), key, flt, p)
	})
}

func ftRoundTrip(t *testing.T, f *FindingFixture) {
	a, b := ftFinding(0), ftFinding(1)
	b.Severity, b.DefaultState, b.Basis, b.AICacheKey = engine.Critical, "suspected", engine.Hypothesis, "ai-key"
	b.FirstSeenCommit = core.ObjectID{}
	b.Subject.Path, b.Subject.Line = "", 0
	ftReplace(t, f, ftDefault, a, b)
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10)
	// Critical first: b (critical), then a (critical too: n=0 cycles to critical), so by fingerprint.
	if len(got) != 2 || !reflect.DeepEqual(got[0], a) || !reflect.DeepEqual(got[1], b) {
		t.Fatalf("round trip differs:\n got %+v\nwant %+v and %+v", got, a, b)
	}
	one, err := f.Reader.Finding(t.Context(), ftDefault, a.Fingerprint)
	NoErr(t, err, "Finding")
	if !reflect.DeepEqual(one, a) {
		t.Fatalf("Finding differs:\n got %+v\nwant %+v", one, a)
	}
	_, err = f.Reader.Finding(t.Context(), ftDefault, "nope")
	IsErr(t, err, store.ErrNotFound, "Finding of an unknown fingerprint")
	n, err := f.Reader.WithoutEvidence(t.Context(), ftDefault)
	NoErr(t, err, "WithoutEvidence")
	if n != 0 {
		t.Fatalf("WithoutEvidence = %d, want 0", n)
	}
	// The same replace again changes nothing.
	ftReplace(t, f, ftDefault, b, a)
	if again := ftAll(t, f, ftDefault, store.FindingFilter{}, 10); !reflect.DeepEqual(again, got) {
		t.Fatalf("a repeated replace changed the findings: %+v", again)
	}
}

func ftNoEvidence(t *testing.T, f *FindingFixture) {
	keep := ftFinding(1)
	ftReplace(t, f, ftDefault, keep)
	mark := idxFeed(t, f.Index)
	bad := ftFinding(2)
	bad.Evidence = nil
	err := ftReplaceErr(t, f, ftDefault, ftFinding(3), bad)
	IsErr(t, err, store.ErrNoEvidence, "a finding with no evidence")
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10)
	if len(got) != 1 || !reflect.DeepEqual(got[0], keep) {
		t.Fatalf("a refused replace changed the findings: %+v", got)
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a refused replace left %d feed rows", len(rows))
	}
	// Into a snapshot without findings: no row at all.
	err = ftReplaceErr(t, f, ftFeature, bad)
	IsErr(t, err, store.ErrNoEvidence, "a finding with no evidence in an empty snapshot")
	if got := ftAll(t, f, ftFeature, store.FindingFilter{}, 10); len(got) != 0 {
		t.Fatalf("a refused replace stored %d findings", len(got))
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a refused replace left %d feed rows", len(rows))
	}
}

// ftNoEvidenceLaterGroup pins the documented multi-unit behaviour: a replace over store.FindingUnitRows findings is
// several units, so a bad record in a later group is refused with ErrNoEvidence while the first group (and the delete of
// the old findings) stays applied and no feed row is written; only the first group is all-or-nothing.
func ftNoEvidenceLaterGroup(t *testing.T, f *FindingFixture) {
	old := ftFinding(1)
	ftReplace(t, f, ftDefault, old)
	mark := idxFeed(t, f.Index)
	n := store.FindingUnitRows
	recs := make([]store.FindingRecord, n+1)
	for i := range recs {
		recs[i] = ftFinding(1000 + i)
	}
	recs[n].Evidence = nil
	err := ftReplaceErr(t, f, ftDefault, recs...)
	IsErr(t, err, store.ErrNoEvidence, "a finding with no evidence in the second group")
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, n+10)
	if len(got) != n {
		t.Fatalf("the first group should stay applied: %d findings, want %d", len(got), n)
	}
	for i := range got {
		if got[i].Fingerprint == old.Fingerprint {
			t.Fatalf("the old finding survived the first unit's delete")
		}
	}
	if without, err := f.Reader.WithoutEvidence(t.Context(), ftDefault); err != nil || without != 0 {
		t.Fatalf("WithoutEvidence = %d, %v; want 0", without, err)
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a refused replace left %d feed rows", len(rows))
	}
}

func ftCommitCheck(t *testing.T, f *FindingFixture) {
	if f.RawInsertWithoutEvidence == nil {
		t.Skip("the backend has no raw insert hook")
	}
	keep := ftFinding(1)
	ftReplace(t, f, ftDefault, keep)
	err := f.RawInsertWithoutEvidence(t, ftDefault)
	IsErr(t, err, store.ErrNoEvidence, "the commit-time check of a raw finding insert")
	n, err := f.Reader.WithoutEvidence(t.Context(), ftDefault)
	NoErr(t, err, "WithoutEvidence")
	if n != 0 {
		t.Fatalf("%d findings without evidence were stored", n)
	}
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10)
	if len(got) != 1 || !reflect.DeepEqual(got[0], keep) {
		t.Fatalf("a failed unit changed the findings: %+v", got)
	}
}

func ftReplaceStale(t *testing.T, f *FindingFixture) {
	ftReplace(t, f, ftDefault, ftFinding(1), ftFinding(2), ftFinding(3))
	ftReplace(t, f, ftDefault, ftFinding(2))
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10)
	if len(got) != 1 || got[0].Fingerprint != ftFinding(2).Fingerprint {
		t.Fatalf("after a smaller replace: %+v", got)
	}
	ftReplace(t, f, ftDefault)
	if got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10); len(got) != 0 {
		t.Fatalf("after an empty replace: %d findings", len(got))
	}
}

func ftIsolation(t *testing.T, f *FindingFixture) {
	ctx := t.Context()
	put := func(key store.SnapshotKey, tag string) {
		NoErr(t, f.Writer.Update(ctx, func(tx store.FindingTx) error {
			return errors.Join(
				tx.ReplaceFindings(key, slices.Values([]store.FindingRecord{ftFinding(1)})),
				tx.ReplaceSuppressionMatches(key, slices.Values([]store.SuppressionMatch{{Fingerprint: "fp-00001", SuppressionID: "s-" + tag}})),
				tx.ReplaceFingerprintAliases(key, slices.Values([]store.FingerprintAlias{{Fingerprint: "fp-00001", LedgerFingerprint: "old-" + tag}})),
				tx.ReplaceAttentionItems(key, slices.Values([]store.AttentionItem{ftItem("finding:fp-00001", 5)})))
		}), "Update "+tag)
	}
	put(ftDefault, "main")
	put(ftFeature, "feature")
	counts := func(key store.SnapshotKey) (nf, nm, na, ni int) {
		fs, _, err := f.Reader.Findings(ctx, key, store.FindingFilter{}, store.Page{})
		NoErr(t, err, "Findings")
		ms, _, err := f.Reader.SuppressionMatches(ctx, key, store.Page{})
		NoErr(t, err, "SuppressionMatches")
		as, _, err := f.Reader.Aliases(ctx, key, store.Page{})
		NoErr(t, err, "Aliases")
		is, _, err := f.Reader.AttentionItems(ctx, key, store.Page{})
		NoErr(t, err, "AttentionItems")
		return len(fs), len(ms), len(as), len(is)
	}
	// Replacing one table of one snapshot leaves the others alone.
	NoErr(t, f.Writer.Update(ctx, func(tx store.FindingTx) error {
		return tx.ReplaceSuppressionMatches(ftDefault, slices.Values([]store.SuppressionMatch{
			{Fingerprint: "fp-00001", SuppressionID: "s-a"}, {Fingerprint: "fp-00001", SuppressionID: "s-b"}, {Fingerprint: "fp-00002", SuppressionID: "s-a"},
		}))
	}), "replace matches")
	if nf, nm, na, ni := counts(ftDefault); nf != 1 || nm != 3 || na != 1 || ni != 1 {
		t.Fatalf("default after a matches replace: %d findings, %d matches, %d aliases, %d items", nf, nm, na, ni)
	}
	if nf, nm, na, ni := counts(ftFeature); nf != 1 || nm != 1 || na != 1 || ni != 1 {
		t.Fatalf("feature after a default replace: %d findings, %d matches, %d aliases, %d items", nf, nm, na, ni)
	}
	ms, _, err := f.Reader.SuppressionMatches(ctx, ftDefault, store.Page{})
	NoErr(t, err, "SuppressionMatches")
	if ms[0].SuppressionID != "s-a" || ms[1].SuppressionID != "s-b" || ms[2].Fingerprint != "fp-00002" {
		t.Fatalf("matches are not ordered by fingerprint then suppression: %+v", ms)
	}
	NoErr(t, f.Writer.Update(ctx, func(tx store.FindingTx) error {
		return errors.Join(tx.ReplaceFingerprintAliases(ftDefault, slices.Values([]store.FingerprintAlias{
			{Fingerprint: "fp-00002", LedgerFingerprint: "x"}, {Fingerprint: "fp-00001", LedgerFingerprint: "y"},
		})),
			tx.ReplaceAttentionItems(ftDefault, slices.Values([]store.AttentionItem(nil))))
	}), "replace aliases and items")
	as, _, err := f.Reader.Aliases(ctx, ftDefault, store.Page{})
	NoErr(t, err, "Aliases")
	if len(as) != 2 || as[0].Fingerprint != "fp-00001" || as[0].LedgerFingerprint != "y" {
		t.Fatalf("aliases: %+v", as)
	}
	if nf, nm, na, ni := counts(ftDefault); nf != 1 || nm != 3 || na != 2 || ni != 0 {
		t.Fatalf("default after the alias and item replace: %d, %d, %d, %d", nf, nm, na, ni)
	}
	if nf, nm, na, ni := counts(ftFeature); nf != 1 || nm != 1 || na != 1 || ni != 1 {
		t.Fatalf("feature changed: %d, %d, %d, %d", nf, nm, na, ni)
	}
}

func ftItem(key string, prio float64) store.AttentionItem {
	return store.AttentionItem{
		ItemKey: key, Kind: "finding", Priority: prio, Severity: engine.High, IsCritical: prio > 100, SessionID: "sess",
		CreatedAt: Epoch, Payload: `{"k":1}`,
	}
}

func ftPrevious(t *testing.T, f *FindingFixture) {
	ftReplace(t, f, ftDefault, ftFinding(2), ftFinding(1))
	prev, _, err := f.Reader.Previous(t.Context(), ftDefault, store.Page{})
	NoErr(t, err, "Previous")
	one, two := ftFinding(1), ftFinding(2)
	want := []store.PreviousFinding{
		{Fingerprint: one.Fingerprint, Rule: one.Rule, Severity: one.Severity, SubjectPath: one.Subject.Path, EvidenceHash: one.EvidenceHash},
		{Fingerprint: two.Fingerprint, Rule: two.Rule, Severity: two.Severity, SubjectPath: two.Subject.Path, EvidenceHash: two.EvidenceHash},
	}
	if !reflect.DeepEqual(prev, want) {
		t.Fatalf("Previous = %+v, want %+v", prev, want)
	}
	// It reads the findings stored before a replace, which is what the diff needs; after it, the new ones.
	ftReplace(t, f, ftDefault, ftFinding(3))
	after, _, err := f.Reader.Previous(t.Context(), ftDefault, store.Page{})
	NoErr(t, err, "Previous")
	if len(after) != 1 || after[0].Fingerprint != ftFinding(3).Fingerprint {
		t.Fatalf("Previous after a replace = %+v", after)
	}
	_, _, err = f.Reader.Previous(t.Context(), ftDefault, store.Page{Cursor: "bogus"})
	IsErr(t, err, store.ErrInvalidCursor, "Previous with a bad cursor")
}

func ftFilters(t *testing.T, f *FindingFixture) {
	var recs []store.FindingRecord
	for i := range 20 {
		r := ftFinding(i)
		if i%4 == 0 {
			other, _ := engine.NewRuleID("orphan.no_inbound", 2)
			r.Rule, r.Category, r.Basis = other, engine.CategoryOrphan, engine.Inferred
		}
		recs = append(recs, r)
	}
	ftReplace(t, f, ftDefault, recs...)
	count := func(flt store.FindingFilter) int {
		return len(ftAll(t, f, ftDefault, flt, 7))
	}
	cases := []struct {
		name string
		flt  store.FindingFilter
		want int
	}{
		{"none", store.FindingFilter{}, 20},
		{"rule", store.FindingFilter{Rules: []string{"orphan.no_inbound@2"}}, 5},
		{"two rules", store.FindingFilter{Rules: []string{"orphan.no_inbound@2", "integrity.broken_link@1"}}, 20},
		{"category", store.FindingFilter{Categories: []engine.Category{engine.CategoryOrphan}}, 5},
		{"severity", store.FindingFilter{Severities: []engine.Severity{engine.Critical}}, 4},
		{"severities", store.FindingFilter{Severities: []engine.Severity{engine.Critical, engine.Info}}, 8},
		{"basis", store.FindingFilter{Bases: []engine.Basis{engine.Inferred}}, 5},
		{"and", store.FindingFilter{Categories: []engine.Category{engine.CategoryOrphan}, Severities: []engine.Severity{engine.Critical}}, 1},
		{"subject", store.FindingFilter{SubjectKind: engine.NodeDoc, SubjectID: "doc-3"}, 3},
		{"unknown subject", store.FindingFilter{SubjectKind: engine.NodeDoc, SubjectID: "nope"}, 0},
	}
	for i := range cases {
		c := &cases[i]
		name := c.name
		if got := count(c.flt); got != c.want {
			t.Errorf("filter %s matched %d, want %d", name, got, c.want)
		}
	}
	_, _, err := f.Reader.Findings(t.Context(), ftDefault, store.FindingFilter{Severities: []engine.Severity{"bogus"}}, store.Page{})
	if err == nil {
		t.Error("an unknown severity filter was accepted")
	}
}

func ftPaged(t *testing.T, f *FindingFixture) {
	recs := make([]store.FindingRecord, 2500)
	for i := range recs {
		recs[i] = ftFinding(i)
	}
	ftReplace(t, f, ftDefault, recs...)
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, 700)
	if len(got) != 2500 {
		t.Fatalf("Findings returned %d, want 2500", len(got))
	}
	rank := map[engine.Severity]int{engine.Critical: 0, engine.High: 1, engine.Medium: 2, engine.Low: 3, engine.Info: 4}
	for i := range got {
		if len(got[i].Evidence) != 2 {
			t.Fatalf("finding %s has %d evidence rows, want 2", got[i].Fingerprint, len(got[i].Evidence))
		}
		if i == 0 {
			continue
		}
		p, c := got[i-1], got[i]
		if rank[p.Severity] > rank[c.Severity] || (p.Severity == c.Severity && p.Fingerprint >= c.Fingerprint) {
			t.Fatalf("finding %d is out of order or repeated: %s %s then %s %s", i, p.Severity, p.Fingerprint, c.Severity, c.Fingerprint)
		}
	}
	prev := idxAll(t, 600, func(p store.Page) ([]store.PreviousFinding, store.Cursor, error) {
		return f.Reader.Previous(t.Context(), ftDefault, p)
	})
	if len(prev) != 2500 {
		t.Fatalf("Previous returned %d, want 2500", len(prev))
	}
	_, c, err := f.Reader.Findings(t.Context(), ftDefault, store.FindingFilter{}, store.Page{Limit: 5})
	NoErr(t, err, "Findings")
	_, _, err = f.Reader.Previous(t.Context(), ftDefault, store.Page{Cursor: c})
	IsErr(t, err, store.ErrInvalidCursor, "a findings cursor given to Previous")
	n, err := f.Reader.WithoutEvidence(t.Context(), ftDefault)
	NoErr(t, err, "WithoutEvidence")
	if n != 0 {
		t.Fatalf("WithoutEvidence = %d after 2500 findings", n)
	}
}

func ftAttention(t *testing.T, f *FindingFixture) {
	var items []store.AttentionItem
	for i := range 30 {
		it := ftItem(fmt.Sprintf("finding:fp-%02d", i), float64(i%4)+0.5)
		if i == 0 {
			it.Severity, it.SessionID = "", ""
		}
		items = append(items, it)
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceAttentionItems(ftDefault, slices.Values(items))
	}), "ReplaceAttentionItems")
	got := idxAll(t, 4, func(p store.Page) ([]store.AttentionItem, store.Cursor, error) {
		return f.Reader.AttentionItems(t.Context(), ftDefault, p)
	})
	if len(got) != 30 || got[0].Priority != 3.5 || got[29].Priority != 0.5 {
		t.Fatalf("AttentionItems: %d items, first priority %v", len(got), got[0].Priority)
	}
	for i := 1; i < len(got); i++ {
		p, c := got[i-1], got[i]
		if p.Priority < c.Priority || (p.Priority == c.Priority && p.ItemKey >= c.ItemKey) {
			t.Fatalf("item %d out of order: %v %s then %v %s", i, p.Priority, p.ItemKey, c.Priority, c.ItemKey)
		}
	}
	i0 := slices.IndexFunc(got, func(it store.AttentionItem) bool { return it.ItemKey == "finding:fp-00" })
	if want := items[0]; !reflect.DeepEqual(got[i0], want) {
		t.Fatalf("round trip differs:\n got %+v\nwant %+v", got[i0], want)
	}
}

func ftFeedRows(t *testing.T, f *FindingFixture) {
	mark := idxFeed(t, f.Index)
	ftReplace(t, f, ftDefault, ftFinding(1), ftFinding(2))
	ftReplace(t, f, ftFeature, ftFinding(1))
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
		return errors.Join(
			tx.ReplaceSuppressionMatches(ftDefault, slices.Values([]store.SuppressionMatch{{Fingerprint: "fp-00001", SuppressionID: "s"}})),
			tx.ReplaceFingerprintAliases(ftDefault, slices.Values([]store.FingerprintAlias{{Fingerprint: "fp-00001", LedgerFingerprint: "x"}})),
			tx.ReplaceAttentionItems(ftDefault, slices.Values([]store.AttentionItem{ftItem("finding:fp-00001", 1)})))
	}), "Update")
	rows := mark()
	if len(rows) != 5 {
		t.Fatalf("five replaces wrote %d feed rows, want 5", len(rows))
	}
	idxWantFeed(t, f.Index, rows, "findings", "findings", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "findings", "findings", ftFeature.ViewID(), store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "findings", "suppression_matches", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "findings", "fingerprint_aliases", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "attention", "items", "primary", store.OpUpsert)
	for i := range rows {
		if rows[i].ContentHash == "" {
			t.Fatalf("feed row %d has no content hash", i)
		}
	}
	first := rows[0].ContentHash
	ftReplace(t, f, ftDefault, ftFinding(1))
	got := mark()
	if len(got) != 6 || got[5].ContentHash == first {
		t.Fatalf("a changed replace must write one row with a new hash: %d rows", len(got))
	}
	ftReplace(t, f, ftDefault)
	if got := mark(); len(got) != 7 || got[6].Op != store.OpDelete {
		t.Fatalf("an empty replace must write one delete row: %d rows", len(got))
	}
}

func ftInvalid(t *testing.T, f *FindingFixture) {
	ok := ftFinding(1)
	mut := func(fn func(*store.FindingRecord)) store.FindingRecord {
		r := ok
		r.Evidence = ftEvidence(1)
		fn(&r)
		return r
	}
	many := make([]engine.Evidence, store.MaxFindingEvidence+1)
	for i := range many {
		many[i] = engine.Evidence{Kind: engine.EvidenceLink, Path: "a.md"}
	}
	for name, r := range map[string]store.FindingRecord{ //nolint:gocritic // rangeValCopy: a small test table.
		"no fingerprint":     mut(func(r *store.FindingRecord) { r.Fingerprint = "" }),
		"zero rule":          mut(func(r *store.FindingRecord) { r.Rule = engine.RuleID{} }),
		"unknown category":   mut(func(r *store.FindingRecord) { r.Category = "bogus" }),
		"unknown severity":   mut(func(r *store.FindingRecord) { r.Severity = "bogus" }),
		"attested basis":     mut(func(r *store.FindingRecord) { r.Basis = engine.Attested }),
		"unknown state":      mut(func(r *store.FindingRecord) { r.DefaultState = "open" }),
		"unknown subject":    mut(func(r *store.FindingRecord) { r.Subject.Kind = "bogus" }),
		"empty subject id":   mut(func(r *store.FindingRecord) { r.Subject.ID = "" }),
		"explanation":        mut(func(r *store.FindingRecord) { r.Explanation = "not json" }),
		"no detection time":  mut(func(r *store.FindingRecord) { r.DetectedAt = time.Time{} }),
		"unknown evidence":   mut(func(r *store.FindingRecord) { r.Evidence[0].Kind = "bogus" }),
		"too much evidence":  mut(func(r *store.FindingRecord) { r.Evidence = many }),
		"negative ev. line":  mut(func(r *store.FindingRecord) { r.Evidence[0].StartLine = -1 }),
		"no evidence at all": mut(func(r *store.FindingRecord) { r.Evidence = nil }),
	} {
		if err := ftReplaceErr(t, f, ftDefault, r); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	twice := ftFinding(2)
	if err := ftReplaceErr(t, f, ftDefault, twice, twice); err == nil {
		t.Error("a duplicate fingerprint was accepted")
	}
	missing := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/nope"}
	IsErr(t, ftReplaceErr(t, f, missing, ftFinding(1)), store.ErrNotFound, "ReplaceFindings in an unknown snapshot")
	_, _, err := f.Reader.Findings(t.Context(), missing, store.FindingFilter{}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Findings of an unknown snapshot")
	_, err = f.Reader.WithoutEvidence(t.Context(), missing)
	IsErr(t, err, store.ErrNotFound, "WithoutEvidence of an unknown snapshot")
	err = f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceAttentionItems(ftDefault, slices.Values([]store.AttentionItem{{ItemKey: "x"}}))
	})
	if err == nil {
		t.Error("an attention item without a kind was accepted")
	}
	if got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10); len(got) != 0 {
		t.Fatalf("invalid input stored %d findings", len(got))
	}
}

func ftNoRowIDs(t *testing.T, _ *FindingFixture) {
	for _, v := range []any{
		store.FindingRecord{},
		store.FindingFilter{},
		store.PreviousFinding{},
		store.SuppressionMatch{},
		store.FingerprintAlias{},
		store.AttentionItem{},
		engine.Evidence{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "FindingID", "EvidenceID", "SnapshotID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
		}
	}
}

// FindingRecordForTest returns the suite's finding n (two evidence rows), for backend tests of their own.
func FindingRecordForTest(n int) store.FindingRecord { return ftFinding(n) }

// OverlaySetForTest is the overlay case of the contract: the base's 14 findings (subjects doc-0..doc-6, two each)
// and the set written to the overlay, which keeps doc-2..doc-5 as they are, changes one finding of doc-0, drops
// one of doc-1 and adds one to doc-6.
func OverlaySetForTest() (base, overlay []store.FindingRecord) {
	for n := range 14 {
		base = append(base, ftFinding(n))
	}
	changed := ftFinding(7)
	changed.Title = "Changed in the overlay"
	overlay = slices.Concat(base[:7], []store.FindingRecord{changed}, base[9:], []store.FindingRecord{ftFinding(20)})
	return base, overlay
}

// ftOverlay: whatever an overlay inherits from its base (§10.2), it reads exactly the set written to it.
func ftOverlay(t *testing.T, f *FindingFixture) {
	base, written := OverlaySetForTest()
	ftReplace(t, f, ftDefault, base...)
	ftReplace(t, f, ftFeature, written...)
	rank := map[engine.Severity]int{engine.Critical: 0, engine.High: 1, engine.Medium: 2, engine.Low: 3, engine.Info: 4}
	sorted := func(rs []store.FindingRecord) []store.FindingRecord {
		out := slices.Clone(rs)
		slices.SortFunc(out, func(a, b store.FindingRecord) int {
			if d := rank[a.Severity] - rank[b.Severity]; d != 0 {
				return d
			}
			return strings.Compare(a.Fingerprint, b.Fingerprint)
		})
		return out
	}
	if got, want := ftAll(t, f, ftFeature, store.FindingFilter{}, 5), sorted(written); !reflect.DeepEqual(got, want) {
		t.Fatalf("overlay findings differ from the set written:\n got %+v\nwant %+v", got, want)
	}
	if got, want := ftAll(t, f, ftDefault, store.FindingFilter{}, 5), sorted(base); !reflect.DeepEqual(got, want) {
		t.Fatal("writing the overlay changed the base's findings")
	}
	_, err := f.Reader.Finding(t.Context(), ftFeature, base[8].Fingerprint)
	IsErr(t, err, store.ErrNotFound, "a base finding the overlay dropped")
	one, err := f.Reader.Finding(t.Context(), ftFeature, base[3].Fingerprint)
	NoErr(t, err, "Finding of a kept finding")
	if !reflect.DeepEqual(one, base[3]) {
		t.Fatalf("kept finding differs: %+v", one)
	}
	prev := idxAll(t, 4, func(p store.Page) ([]store.PreviousFinding, store.Cursor, error) {
		return f.Reader.Previous(t.Context(), ftFeature, p)
	})
	var fps, want []string
	for i := range prev {
		fps = append(fps, prev[i].Fingerprint)
	}
	for i := range written {
		want = append(want, written[i].Fingerprint)
	}
	slices.Sort(want)
	if !slices.Equal(fps, want) {
		t.Fatalf("Previous of the overlay %v, want %v", fps, want)
	}
	n, err := f.Reader.WithoutEvidence(t.Context(), ftFeature)
	NoErr(t, err, "WithoutEvidence")
	if n != 0 {
		t.Fatalf("%d overlay findings without evidence", n)
	}
	// Replacing the overlay with nothing shows nothing, inherited or not.
	ftReplace(t, f, ftFeature)
	if got := ftAll(t, f, ftFeature, store.FindingFilter{}, 5); len(got) != 0 {
		t.Fatalf("an emptied overlay shows %d findings", len(got))
	}
}

// ftAtomic returns the writer's atomic form, skipping the case for a backend that has none (the swap then falls
// back to Update, which can leave a partial set when a later unit fails).
func ftAtomic(t *testing.T, f *FindingFixture) store.AtomicFindingWriter {
	t.Helper()
	a, ok := f.Writer.(store.AtomicFindingWriter)
	if !ok {
		t.Skip("the backend has no AtomicFindingWriter")
	}
	return a
}

// ftAtomicAll: one UpdateAtomic replaces findings, matches, aliases and attention items together, as the staged
// swap of a finished snapshot does (b2-46).
func ftAtomicAll(t *testing.T, f *FindingFixture) {
	a := ftAtomic(t, f)
	ftReplace(t, f, ftDefault, ftFinding(1))
	NoErr(t, a.UpdateAtomic(t.Context(), func(tx store.FindingTx) error {
		return errors.Join(
			tx.ReplaceFindings(ftDefault, slices.Values([]store.FindingRecord{ftFinding(2), ftFinding(3)})),
			tx.ReplaceSuppressionMatches(ftDefault, slices.Values([]store.SuppressionMatch{{Fingerprint: "fp-00002", SuppressionID: "s"}})),
			tx.ReplaceFingerprintAliases(ftDefault, slices.Values([]store.FingerprintAlias{{Fingerprint: "fp-00002", LedgerFingerprint: "old"}})),
			tx.ReplaceAttentionItems(ftDefault, slices.Values([]store.AttentionItem{ftItem("finding:fp-00002", 5)})))
	}), "UpdateAtomic")
	got := ftAll(t, f, ftDefault, store.FindingFilter{}, 10)
	if len(got) != 2 {
		t.Fatalf("findings after the atomic replace: %+v", got)
	}
	for _, fd := range got {
		if fd.Fingerprint == ftFinding(1).Fingerprint {
			t.Fatal("the replaced finding survived")
		}
	}
	ms, _, err := f.Reader.SuppressionMatches(t.Context(), ftDefault, store.Page{})
	NoErr(t, err, "SuppressionMatches")
	as, _, err := f.Reader.Aliases(t.Context(), ftDefault, store.Page{})
	NoErr(t, err, "Aliases")
	is, _, err := f.Reader.AttentionItems(t.Context(), ftDefault, store.Page{})
	NoErr(t, err, "AttentionItems")
	if len(ms) != 1 || len(as) != 1 || len(is) != 1 {
		t.Fatalf("matches %d, aliases %d, items %d; want one each", len(ms), len(as), len(is))
	}
}

// ftAtomicRefused: unlike Update (whose earlier units stay applied), UpdateAtomic with a refused finding in a late
// unit leaves every table as it was, and the change feed untouched: nobody ever sees half of a swap.
func ftAtomicRefused(t *testing.T, f *FindingFixture) {
	a := ftAtomic(t, f)
	old := ftFinding(1)
	ftReplace(t, f, ftDefault, old)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceAttentionItems(ftDefault, slices.Values([]store.AttentionItem{ftItem("finding:old", 1)}))
	}), "previous attention")
	mark := idxFeed(t, f.Index)

	n := store.FindingUnitRows
	recs := make([]store.FindingRecord, n+1)
	for i := range recs {
		recs[i] = ftFinding(1000 + i)
	}
	recs[n].Evidence = nil
	err := a.UpdateAtomic(t.Context(), func(tx store.FindingTx) error {
		return errors.Join(
			tx.ReplaceAttentionItems(ftDefault, slices.Values([]store.AttentionItem{ftItem("finding:new", 2)})),
			tx.ReplaceFindings(ftDefault, slices.Values(recs)))
	})
	IsErr(t, err, store.ErrNoEvidence, "a finding with no evidence in the second group")

	got := ftAll(t, f, ftDefault, store.FindingFilter{}, n+10)
	if len(got) != 1 || got[0].Fingerprint != old.Fingerprint {
		t.Fatalf("a refused atomic update changed the findings: %d rows", len(got))
	}
	is, _, err := f.Reader.AttentionItems(t.Context(), ftDefault, store.Page{})
	NoErr(t, err, "AttentionItems")
	if len(is) != 1 || is[0].ItemKey != "finding:old" {
		t.Fatalf("a refused atomic update changed the attention items: %+v", is)
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a refused atomic update left %d feed rows", len(rows))
	}
}
