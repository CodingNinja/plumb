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

// ScoreFixture is one backend's score store over one repository's index.
type ScoreFixture struct {
	Writer store.ScoreWriter
	Reader store.ScoreReader
	// Docs is the document store of the same repository and database: the suite creates documents and snapshot
	// documents through it (the score store never inserts a document), and reads the shared change feed.
	Docs DocumentFixture
}

// RunScoreStore runs the store.ScoreWriter and store.ScoreReader contract against fresh fixtures from open.
func RunScoreStore(t *testing.T, open func(t *testing.T) ScoreFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *ScoreFixture)
	}{
		{"ClassificationRoundTrip", scClassification},
		{"ClassificationNeverInserts", scClassificationMissing},
		{"BeginL2DefaultsThenSetters", scBeginL2},
		{"CompletionBeforeBeginL2", scCompletionBeforeBeginL2},
		{"SetterNeedsBeginL2", scNeedsBegin},
		{"PrepareL2KeepsValuesAndResetL2ColumnsResetsOnlyThose", scPrepareAndReset},
		{"SetterNeverTouchesAnotherGroup", scGroups},
		{"ExplanationsMerge", scExplanations},
		{"TopicClustersReplace", scClusters},
		{"ComponentsReplace", scComponents},
		{"PagedOver2500Documents", scPaged},
		{"OneFeedRowPerGroupPerUnit", scFeed},
		{"RolledBackUnitLeavesNoFeedRow", scRollback},
		{"InvalidInput", scInvalid},
		{"UnknownSnapshot", scUnknownSnapshot},
		{"NoRowIDsInExportedTypes", scNoRowIDs},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			c.run(t, &fx)
		})
	}
}

var scKey = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}

// scAbsent is a document the snapshot does not have: scSetup stores it, but puts it in no snapshot.
func scAbsent(t *testing.T) store.DocumentRecord { return dcDoc(t, 9000) }

// ScoreSetup creates the snapshots and n unclassified documents in the default snapshot the way the docs pass leaves
// them, and returns their uids in order; exported for backend tests that need the same fixture.
func ScoreSetup(t *testing.T, f *ScoreFixture, n int) []core.DocUID { return scSetup(t, f, n) }

// scSetup creates the snapshots and n documents in the default snapshot, as the docs pass leaves them (unclassified).
func scSetup(t *testing.T, f *ScoreFixture, n int) []core.DocUID {
	t.Helper()
	d := &f.Docs
	dcSetup(t, d, 3)
	dcContent(t, d, 1)
	docs := make([]store.DocumentRecord, n, n+1)
	recs := make([]store.SnapshotDocumentRecord, n)
	uids := make([]core.DocUID, n)
	for i := range docs {
		docs[i] = dcDoc(t, i)
		recs[i] = store.SnapshotDocumentRecord{Doc: docs[i].UID, Path: docs[i].OriginPath, Content: ctOID(t, 1), Status: store.FileClean}
		uids[i] = docs[i].UID
	}
	dcPutDocs(t, d, append(docs, scAbsent(t))...)
	dcPutSnap(t, d, scKey, recs...)
	slices.SortFunc(uids, func(a, b core.DocUID) int { return strings.Compare(a.String(), b.String()) })
	return uids
}

func scUpdate(t *testing.T, f *ScoreFixture, what string, fn func(store.ScoreTx) error) {
	t.Helper()
	NoErr(t, f.Writer.Update(t.Context(), fn), what)
}

func scBegin(t *testing.T, f *ScoreFixture, key store.SnapshotKey) {
	t.Helper()
	scUpdate(t, f, "BeginL2", func(tx store.ScoreTx) error { return tx.BeginL2(key, Epoch.Add(time.Hour), "hash-1") })
}

func scDocScores(t *testing.T, f *ScoreFixture, key store.SnapshotKey, limit int) []store.DocScoreRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return f.Reader.DocScores(t.Context(), key, p)
	})
}

func scClassifications(t *testing.T, f *ScoreFixture, key store.SnapshotKey, limit int) []store.DocClassification {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.DocClassification, store.Cursor, error) {
		return f.Reader.Classifications(t.Context(), key, p)
	})
}

func scClusters2(t *testing.T, f *ScoreFixture, limit int) []store.TopicCluster {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.TopicCluster, store.Cursor, error) {
		return f.Reader.TopicClusters(t.Context(), scKey, p)
	})
}

func scSeq[T any](items ...T) func(func(T) bool) { return slices.Values(items) }

//go:fix inline

//go:fix inline

func scClassification(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 3)
	got := scClassifications(t, f, scKey, 10)
	if len(got) != 3 {
		t.Fatalf("Classifications returned %d, want 3", len(got))
	}
	for i, c := range got {
		want := store.DocClassification{
			Doc: uids[i], Intent: store.DefaultIntent, IntentBasis: store.DefaultIntentBasis,
			Stance: store.DefaultStance, LifecycleBase: store.DefaultLifecycleBase, LifecycleBaseBasis: store.DefaultLifecycleBasis,
		}
		if c != want {
			t.Fatalf("a new row reads %+v, want the unclassified defaults %+v", c, want)
		}
	}
	want := []store.DocClassification{
		{Doc: uids[0], Intent: "decision", IntentConfidence: 0.75, IntentBasis: "path", Stance: "future", LifecycleBase: "completed", LifecycleBaseBasis: "checkbox"},
		{Doc: uids[2], Intent: "plan", IntentConfidence: 1, IntentBasis: "frontmatter", Stance: "past", LifecycleBase: "archived", LifecycleBaseBasis: "frontmatter"},
	}
	mark := idxFeed(t, f.Docs.Index)
	scUpdate(t, f, "SetL1Classification", func(tx store.ScoreTx) error { return tx.SetL1Classification(scKey, scSeq(want...)) })
	got = scClassifications(t, f, scKey, 2)
	if len(got) != 3 || got[0] != want[0] || got[2] != want[1] || got[1].Intent != store.DefaultIntent {
		t.Fatalf("classifications after the set: %+v", got)
	}
	// Setting again with the same rows changes nothing.
	scUpdate(t, f, "SetL1Classification again", func(tx store.ScoreTx) error { return tx.SetL1Classification(scKey, scSeq(want...)) })
	if again := scClassifications(t, f, scKey, 100); !reflect.DeepEqual(again, got) {
		t.Fatalf("a second identical set changed the rows: %+v", again)
	}
	idxWantFeed(t, f.Docs.Index, mark(), "scores", "classification", "primary", store.OpUpsert)
	// The docs pass keeps the classification of an existing row when its record leaves the group empty.
	d := dcDoc(t, 0)
	dcPutSnap(t, &f.Docs, scKey, store.SnapshotDocumentRecord{Doc: d.UID, Path: d.OriginPath, Content: ctOID(t, 1), Status: store.FileClean})
	if now := scClassifications(t, f, scKey, 100); now[0] != want[0] && now[0].Doc == uids[0] {
		t.Fatalf("a bare docs write replaced the classification: %+v", now[0])
	}
}

func scClassificationMissing(t *testing.T, f *ScoreFixture) {
	scSetup(t, f, 2)
	absent := scAbsent(t)
	mark := idxFeed(t, f.Docs.Index)
	err := f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.SetL1Classification(scKey, scSeq(store.DocClassification{
			Doc: absent.UID, Intent: "plan", IntentConfidence: 0.5,
			IntentBasis: "path", Stance: "current", LifecycleBase: "active", LifecycleBaseBasis: "x",
		}))
	})
	IsErr(t, err, store.ErrNotFound, "SetL1Classification of a document the snapshot lacks")
	if n := len(scClassifications(t, f, scKey, 100)); n != 2 {
		t.Fatalf("the snapshot has %d documents after a failed set, want 2: a set must never insert", n)
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a failed set left %d feed rows", len(rows))
	}
}

// scCompletionBeforeBeginL2: completion is L1, so it is set before any L2 pass; BeginL2 then keeps it.
func scCompletionBeforeBeginL2(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 2)
	scUpdate(t, f, "SetCompletion before BeginL2", func(tx store.ScoreTx) error {
		return tx.SetCompletion(scKey, scSeq(store.CompletionScore{Doc: uids[0], Completion: new(0.75)}))
	})
	scBegin(t, f, scKey)
	got := scDocScores(t, f, scKey, 10)
	if len(got) != 2 || got[0].Completion == nil || *got[0].Completion != 0.75 || got[1].Completion != nil {
		t.Fatalf("completion after BeginL2 = %+v, want 0.75 on the first document only", got)
	}
	absent := scAbsent(t)
	err := f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.SetCompletion(scKey, scSeq(store.CompletionScore{Doc: absent.UID, Completion: new(0.5)}))
	})
	IsErr(t, err, store.ErrNotFound, "SetCompletion of a document the snapshot lacks")
}

func scBeginL2(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 3)
	if _, err := f.Reader.RunMeta(t.Context(), scKey); err == nil {
		t.Fatal("RunMeta before any L2 pass succeeded")
	} else {
		IsErr(t, err, store.ErrNotFound, "RunMeta before BeginL2")
	}
	// Completion is L1: set it, begin L2 twice, and it stays.
	scBegin(t, f, scKey)
	scUpdate(t, f, "SetCompletion", func(tx store.ScoreTx) error {
		return tx.SetCompletion(scKey, scSeq(store.CompletionScore{Doc: uids[1], Completion: new(0.5)}))
	})
	asOf := Epoch.Add(2 * time.Hour)
	scUpdate(t, f, "BeginL2 again", func(tx store.ScoreTx) error { return tx.BeginL2(scKey, asOf, "hash-2") })
	got := scDocScores(t, f, scKey, 2)
	if len(got) != 3 {
		t.Fatalf("DocScores returned %d rows, want 3", len(got))
	}
	for i := range got {
		want := store.DocScoreDefaults
		want.Doc, want.AsOf = uids[i], asOf
		if i == 1 {
			want.Completion = new(0.5)
		}
		if !reflect.DeepEqual(got[i], want) {
			t.Fatalf("row %d = %+v\nwant the defaults %+v", i, got[i], want)
		}
	}
	m, err := f.Reader.RunMeta(t.Context(), scKey)
	NoErr(t, err, "RunMeta")
	if !m.AsOf.Equal(asOf) || m.LedgerHash != "hash-2" {
		t.Fatalf("RunMeta = %+v, want as_of %v and hash-2", m, asOf)
	}
	// Setters change their group only.
	scUpdate(t, f, "setters", func(tx store.ScoreTx) error {
		return tx.SetFreshness(scKey, scSeq(store.FreshnessScore{
			Doc: uids[0], AgeDays: 12.5, BaselineKind: store.BaselineLastChange,
			BaselineCommit: IdxOID(t, 1), Freshness: new(80), Band: store.BandFresh,
		}))
	})
	got = scDocScores(t, f, scKey, 100)
	if got[0].AgeDays != 12.5 || got[0].Freshness == nil || *got[0].Freshness != 80 || got[0].Band != store.BandFresh ||
		got[0].BaselineCommit != IdxOID(t, 1) || got[0].BaselineKind != store.BaselineLastChange || got[0].Validity != store.ValidityUnknown {
		t.Fatalf("freshness row = %+v", got[0])
	}
	// A new pass resets what the engines wrote.
	scBegin(t, f, scKey)
	got = scDocScores(t, f, scKey, 100)
	if got[0].Freshness != nil || got[0].Band != store.BandUnknown || got[0].AgeDays != 0 {
		t.Fatalf("BeginL2 did not reset the freshness group: %+v", got[0])
	}
}

// scPrepareAndReset: PrepareL2 keeps every value and moves as_of (the staged L2 write, fp-31b); ResetL2Columns
// returns only the named columns to what BeginL2 gives them and refuses any other column.
func scPrepareAndReset(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 2)
	scUpdate(t, f, "PrepareL2 first", func(tx store.ScoreTx) error { return tx.PrepareL2(scKey, Epoch.Add(time.Hour), "hash-1") })
	if rows := scDocScores(t, f, scKey, 10); len(rows) != 2 || rows[0].Band != store.BandUnknown {
		t.Fatalf("PrepareL2 on a new snapshot = %+v, want a default row per document", rows)
	}
	scUpdate(t, f, "setters", func(tx store.ScoreTx) error {
		return errorsJoin(
			tx.SetFreshness(scKey, scSeq(store.FreshnessScore{Doc: uids[0], AgeDays: 4, BaselineKind: store.BaselineLastChange, Freshness: new(70), Band: store.BandFresh, Explanation: `{"f":1}`})),
			tx.SetAuthority(scKey, scSeq(store.AuthorityScore{Doc: uids[1], Authority: 90, Explanation: `{"a":1}`})),
			tx.SetRanks(scKey, scSeq(store.DocRank{Doc: uids[1], AuthorityRank: new(1)})))
	})
	before := scDocScores(t, f, scKey, 10)
	asOf := Epoch.Add(30 * time.Hour)
	scUpdate(t, f, "PrepareL2 again", func(tx store.ScoreTx) error { return tx.PrepareL2(scKey, asOf, "hash-2") })
	after := scDocScores(t, f, scKey, 10)
	for i := range before {
		before[i].AsOf = asOf
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("PrepareL2 changed more than as_of:\n%+v\nwant\n%+v", after, before)
	}
	scUpdate(t, f, "ResetL2Columns", func(tx store.ScoreTx) error {
		return tx.ResetL2Columns(scKey, []engine.Column{"doc_scores.age_days", "doc_scores.baseline_kind", "doc_scores.baseline_commit_oid",
			"doc_scores.freshness", "doc_scores.freshness_band", "doc_scores.authority_rank"})
	})
	got := scDocScores(t, f, scKey, 10)
	want := slices.Clone(after)
	want[0].AgeDays, want[0].BaselineKind, want[0].BaselineCommit, want[0].Freshness, want[0].Band = 0, store.BaselineCreation, core.ObjectID{}, nil, store.BandUnknown
	want[1].AuthorityRank = nil
	want[0].Explanation = got[0].Explanation
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ResetL2Columns rows = %+v\nwant %+v", got, want)
	}
	if e := strings.ReplaceAll(got[0].Explanation, " ", ""); e != "{}" {
		t.Fatalf("the freshness explanation survived its reset: %s", got[0].Explanation)
	}
	err := f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.ResetL2Columns(scKey, []engine.Column{"doc_scores.completion"})
	})
	if err == nil {
		t.Fatal("ResetL2Columns accepted doc_scores.completion, an L1 column")
	}
}

func scNeedsBegin(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 1)
	err := f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: uids[0], Validity: store.ValidityDrifted}))
	})
	IsErr(t, err, store.ErrNotFound, "SetValidity before BeginL2")
	if rows := scDocScores(t, f, scKey, 10); len(rows) != 0 {
		t.Fatalf("DocScores before BeginL2 returned %d rows", len(rows))
	}
}

func scGroups(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 2)
	scBegin(t, f, scKey)
	d := uids[0]
	base := scDocScores(t, f, scKey, 10)
	cls := scClassifications(t, f, scKey, 10)
	cases := []struct {
		name  string
		set   func(store.ScoreTx) error
		check func(*store.DocScoreRecord) // the expected change to the row of d
	}{
		{"freshness", func(tx store.ScoreTx) error {
			return tx.SetFreshness(scKey, scSeq(store.FreshnessScore{Doc: d, AgeDays: 3, BaselineKind: store.BaselineVerification, Freshness: new(9), Band: store.BandStale}))
		}, func(r *store.DocScoreRecord) {
			r.AgeDays, r.BaselineKind, r.Freshness, r.Band = 3, store.BaselineVerification, new(9), store.BandStale
		}},
		{"validity", func(tx store.ScoreTx) error {
			return tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: d, Validity: store.ValidityDrifted}))
		}, func(r *store.DocScoreRecord) { r.Validity = store.ValidityDrifted }},
		{"authority", func(tx store.ScoreTx) error {
			return tx.SetAuthority(scKey, scSeq(store.AuthorityScore{Doc: d, Authority: 77}))
		}, func(r *store.DocScoreRecord) { r.Authority = 77 }},
		{"decay", func(tx store.ScoreTx) error {
			return tx.SetDecay(scKey, scSeq(store.DecayScore{Doc: d, DecaySensitivity: new(0.25), DecayRisk: new(0.5)}))
		}, func(r *store.DocScoreRecord) { r.DecaySensitivity, r.DecayRisk = new(0.25), new(0.5) }},
		{"completion", func(tx store.ScoreTx) error {
			return tx.SetCompletion(scKey, scSeq(store.CompletionScore{Doc: d, Completion: new(1.0)}))
		}, func(r *store.DocScoreRecord) { r.Completion = new(1.0) }},
		{"ranks", func(tx store.ScoreTx) error {
			return tx.SetRanks(scKey, scSeq(store.DocRank{Doc: d, AuthorityRank: new(2)}))
		}, func(r *store.DocScoreRecord) { r.AuthorityRank = new(2) }},
		{"lifecycle", func(tx store.ScoreTx) error {
			return tx.SetLifecycleL2(scKey, scSeq(store.LifecycleL2{Doc: d, Judged: "active", Final: store.FinalNeedsReview, FinalBasis: "stale", IsSessionArtifact: true}))
		}, func(*store.DocScoreRecord) {}},
		{"labels", func(tx store.ScoreTx) error {
			return tx.SetAuthorityLabels(scKey, scSeq(store.AuthorityLabel{Doc: d, Label: store.LabelProposal, Contested: true}))
		}, func(*store.DocScoreRecord) {}},
	}
	for _, c := range cases {
		scUpdate(t, f, c.name, c.set)
		want := slices.Clone(base)
		c.check(&want[0])
		got := scDocScores(t, f, scKey, 10)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: rows = %+v\nwant %+v: a setter touched another group or document", c.name, got, want)
		}
		if after := scClassifications(t, f, scKey, 10); !reflect.DeepEqual(after, cls) {
			t.Fatalf("%s changed the L1 classification: %+v", c.name, after)
		}
		scBegin(t, f, scKey)
		base = scDocScores(t, f, scKey, 10)
		for i := range base {
			base[i].AsOf = want[i].AsOf
		}
		if got := scDocScores(t, f, scKey, 10); !reflect.DeepEqual(got, base) {
			t.Fatalf("%s: BeginL2 did not return to the defaults", c.name)
		}
	}
}

func scExplanations(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 1)
	scBegin(t, f, scKey)
	scUpdate(t, f, "explanations", func(tx store.ScoreTx) error {
		return errorsJoin(
			tx.SetFreshness(scKey, scSeq(store.FreshnessScore{Doc: uids[0], BaselineKind: store.BaselineCreation, Band: store.BandUnknown, Explanation: `{"age":1}`})),
			tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: uids[0], Validity: store.ValidityUnknown, Explanation: `{"why":"x"}`})),
			tx.SetAuthority(scKey, scSeq(store.AuthorityScore{Doc: uids[0], Authority: 50, Explanation: `[1,2]`})))
	})
	got := scDocScores(t, f, scKey, 10)[0].Explanation
	for _, part := range []string{`"freshness":{"age":1}`, `"validity":{"why":"x"}`, `"authority":[1,2]`} {
		if !strings.Contains(strings.ReplaceAll(got, " ", ""), part) {
			t.Fatalf("explanation %s lacks %s", got, part)
		}
	}
	// A setter with no explanation keeps the merged ones.
	scUpdate(t, f, "validity again", func(tx store.ScoreTx) error {
		return tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: uids[0], Validity: store.ValidityDrifted}))
	})
	if after := scDocScores(t, f, scKey, 10)[0].Explanation; after != got {
		t.Fatalf("a setter without explanation changed it: %s -> %s", got, after)
	}
}

func errorsJoin(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func scKeyOf(n int) string { return fmt.Sprintf("%032x", n+1) }

func scCluster(n int, kind store.ClusterKind, members ...core.DocUID) store.TopicCluster {
	c := store.TopicCluster{
		Key: scKeyOf(n), Kind: kind, Label: fmt.Sprintf("topic %d", n), AuthorityGap: new(n), IsContested: n%2 == 1,
		Explanation: `{"n":1}`,
	}
	for i, m := range members {
		role := store.RoleMember
		if i == 0 {
			role, c.Canonical = store.RoleCanonical, m
		}
		c.Members = append(c.Members, store.ClusterMember{Doc: m, Similarity: new(0.5 + float64(i)/10), Role: role})
	}
	slices.SortFunc(c.Members, func(a, b store.ClusterMember) int { return strings.Compare(a.Doc.String(), b.Doc.String()) })
	return c
}

func scClusters(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 4)
	scBegin(t, f, scKey)
	a := scCluster(1, store.ClusterNearDuplicate, uids[0], uids[1])
	b := scCluster(2, store.ClusterSameTopic, uids[2])
	b.Canonical, b.AuthorityGap = core.DocUID{}, nil
	scUpdate(t, f, "ReplaceTopicClusters", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{b, a}) })
	got := scClusters2(t, f, 1)
	if want := []store.TopicCluster{a, b}; !reflect.DeepEqual(got, want) {
		t.Fatalf("clusters = %+v\nwant %+v", got, want)
	}
	scUpdate(t, f, "SetRanks", func(tx store.ScoreTx) error {
		return tx.SetRanks(scKey, scSeq(store.DocRank{Doc: uids[1], AuthorityRank: new(1), TopicCluster: a.Key}))
	})
	if r := scDocScores(t, f, scKey, 10)[1]; r.TopicCluster != a.Key || r.AuthorityRank == nil || *r.AuthorityRank != 1 {
		t.Fatalf("rank row = %+v", r)
	}
	// A replace changes the clusters wholesale, and a rank that named an old cluster no longer does.
	c := scCluster(3, store.ClusterExactDuplicate, uids[3], uids[0])
	scUpdate(t, f, "replace", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{c}) })
	if got := scClusters2(t, f, 10); !reflect.DeepEqual(got, []store.TopicCluster{c}) {
		t.Fatalf("clusters after a replace = %+v", got)
	}
	if r := scDocScores(t, f, scKey, 10)[1]; r.TopicCluster != "" {
		t.Fatalf("a rank still names a replaced cluster: %q", r.TopicCluster)
	}
	// A rank can name only a stored cluster.
	err := f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.SetRanks(scKey, scSeq(store.DocRank{Doc: uids[1], TopicCluster: a.Key}))
	})
	IsErr(t, err, store.ErrNotFound, "SetRanks of a replaced cluster")
	// A member the snapshot lacks fails the whole replace and keeps the old clusters.
	absent := scAbsent(t)
	err = f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{scCluster(4, store.ClusterSameTopic, absent.UID)})
	})
	IsErr(t, err, store.ErrNotFound, "ReplaceTopicClusters with an unknown member")
	if got := scClusters2(t, f, 10); !reflect.DeepEqual(got, []store.TopicCluster{c}) {
		t.Fatalf("a failed replace changed the clusters: %+v", got)
	}
	scUpdate(t, f, "replace with none", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, nil) })
	if got := scClusters2(t, f, 10); len(got) != 0 {
		t.Fatalf("%d clusters after an empty replace", len(got))
	}
}

func scNode(kind engine.NodeKind, id string) engine.Node { return engine.Node{Kind: kind, ID: id} }

func scComponents(t *testing.T, f *ScoreFixture) {
	scSetup(t, f, 1)
	c1 := store.Component{ID: 1, Nodes: []engine.Node{scNode(engine.NodeDoc, "b"), scNode(engine.NodeDoc, "a"), scNode(engine.NodeFile, "x.go")}}
	c2 := store.Component{ID: 2, Nodes: []engine.Node{scNode(engine.NodeDoc, "c")}}
	is := store.Island{Component: 2, DocCount: 1, FileCount: 0, Newest: Epoch, Oldest: Epoch.Add(-time.Hour), Label: "lonely", Explanation: `{"k":1}`}
	bare := store.Island{Component: 1, DocCount: 2, FileCount: 1, Explanation: "{}"}
	scUpdate(t, f, "ReplaceComponents", func(tx store.ScoreTx) error {
		return tx.ReplaceComponents(scKey, []store.Component{c2, c1}, []store.Island{is, bare})
	})
	nodes := idxAll(t, 2, func(p store.Page) ([]engine.Node, store.Cursor, error) {
		return f.Reader.Components(t.Context(), scKey, 1, p)
	})
	if want := []engine.Node{scNode(engine.NodeDoc, "a"), scNode(engine.NodeDoc, "b"), scNode(engine.NodeFile, "x.go")}; !reflect.DeepEqual(nodes, want) {
		t.Fatalf("component 1 nodes = %v, want %v", nodes, want)
	}
	islands := idxAll(t, 1, func(p store.Page) ([]store.Island, store.Cursor, error) {
		return f.Reader.Islands(t.Context(), scKey, p)
	})
	if want := []store.Island{bare, is}; !reflect.DeepEqual(islands, want) {
		t.Fatalf("islands = %+v, want %+v", islands, want)
	}
	scUpdate(t, f, "replace again", func(tx store.ScoreTx) error {
		return tx.ReplaceComponents(scKey, []store.Component{c2}, nil)
	})
	if n := idxAll(t, 5, func(p store.Page) ([]engine.Node, store.Cursor, error) {
		return f.Reader.Components(t.Context(), scKey, 1, p)
	}); len(n) != 0 {
		t.Fatalf("component 1 still has %d nodes after a replace without it", len(n))
	}
	if i := idxAll(t, 5, func(p store.Page) ([]store.Island, store.Cursor, error) {
		return f.Reader.Islands(t.Context(), scKey, p)
	}); len(i) != 0 {
		t.Fatalf("%d islands after a replace without any", len(i))
	}
}

// scPaged writes 2,500 documents: BeginL2 and every group setter go through units of at most 500 documents.
func scPaged(t *testing.T, f *ScoreFixture) {
	const n = 2500
	uids := scSetup(t, f, n)
	cls := scClassifications(t, f, scKey, 500)
	if len(cls) != n {
		t.Fatalf("Classifications returned %d, want %d", len(cls), n)
	}
	for i := range cls {
		if cls[i].Doc != uids[i] {
			t.Fatalf("classification %d is %s, want %s (sorted by document uid)", i, cls[i].Doc, uids[i])
		}
	}
	mark := idxFeed(t, f.Docs.Index)
	scBegin(t, f, scKey)
	rows := scDocScores(t, f, scKey, 300)
	if len(rows) != n {
		t.Fatalf("DocScores returned %d rows after BeginL2, want %d", len(rows), n)
	}
	if got := countFeed(mark(), "scores", "l2"); got != 1 {
		t.Fatalf("BeginL2 wrote %d l2 feed rows, want 1", got)
	}
	mark = idxFeed(t, f.Docs.Index)
	all := make([]store.FreshnessScore, n)
	for i := range all {
		all[i] = store.FreshnessScore{Doc: uids[i], AgeDays: float64(i), BaselineKind: store.BaselineLastChange, Band: store.BandFresh, Freshness: new(i % 100)}
	}
	scUpdate(t, f, "SetFreshness", func(tx store.ScoreTx) error { return tx.SetFreshness(scKey, slicesValues(all)) })
	if got := countFeed(mark(), "scores", "freshness"); got != n/store.ScoreUnitRows {
		t.Fatalf("2,500 documents wrote %d freshness feed rows, want %d (one per unit of %d)", got, n/store.ScoreUnitRows, store.ScoreUnitRows)
	}
	rows = scDocScores(t, f, scKey, 500)
	for i := range rows {
		if rows[i].AgeDays != float64(i) || rows[i].Doc != uids[i] {
			t.Fatalf("row %d = %+v", i, rows[i])
		}
	}
}

func slicesValues[T any](s []T) func(func(T) bool) { return slices.Values(s) }

func countFeed(changes []store.Change, kind, id string) int {
	n := 0
	for i := range changes {
		if changes[i].EntityKind == kind && changes[i].EntityID == id {
			n++
		}
	}
	return n
}

func scFeed(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 2)
	mark := idxFeed(t, f.Docs.Index)
	scBegin(t, f, scKey)
	scUpdate(t, f, "groups", func(tx store.ScoreTx) error {
		return errorsJoin(
			tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: uids[0], Validity: store.ValidityDrifted}, store.ValidityScore{Doc: uids[1], Validity: store.ValidityUnknown})),
			tx.SetAuthorityLabels(scKey, scSeq(store.AuthorityLabel{Doc: uids[0], Label: store.LabelCurrent})),
			tx.ReplaceTopicClusters(scKey, []store.TopicCluster{scCluster(1, store.ClusterSameTopic, uids[0])}),
			tx.ReplaceComponents(scKey, []store.Component{{ID: 1, Nodes: []engine.Node{scNode(engine.NodeDoc, "a")}}}, nil))
	})
	rows := mark()
	for _, want := range []string{"l2", "validity", "labels", "topic_clusters", "components"} {
		idxWantFeed(t, f.Docs.Index, rows, "scores", want, "primary", store.OpUpsert)
	}
	if got := countFeed(rows, "scores", "validity"); got != 1 {
		t.Fatalf("two documents of one group wrote %d feed rows, want 1", got)
	}
	for i := range rows {
		if rows[i].EntityKind == "scores" && strings.Contains(rows[i].EntityID, uids[0].String()) {
			t.Fatalf("a feed row names a document: %+v", rows[i])
		}
	}
}

func scRollback(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 2)
	scBegin(t, f, scKey)
	absent := scAbsent(t)
	mark := idxFeed(t, f.Docs.Index)
	// One call fails when applied, in the same unit as the call before it.
	err := f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return errorsJoin(
			tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: uids[0], Validity: store.ValidityDrifted})),
			tx.SetAuthority(scKey, scSeq(store.AuthorityScore{Doc: absent.UID, Authority: 10})))
	})
	IsErr(t, err, store.ErrNotFound, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a rolled-back unit left %d feed rows", len(rows))
	}
	if r := scDocScores(t, f, scKey, 10)[0]; r.Validity != store.ValidityUnknown {
		t.Fatalf("a rolled-back unit wrote validity %q", r.Validity)
	}
	boom := errors.New("boom")
	err = f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		NoErr(t, tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: uids[0], Validity: store.ValidityDrifted})), "SetValidity")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a failed function left %d feed rows", len(rows))
	}
}

func scInvalid(t *testing.T, f *ScoreFixture) {
	uids := scSetup(t, f, 2)
	scBegin(t, f, scKey)
	d := uids[0]
	bad := scCluster(1, store.ClusterSameTopic, uids[0])
	twice := scCluster(2, store.ClusterSameTopic, uids[0], uids[0])
	empty := scCluster(3, store.ClusterSameTopic)
	short := scCluster(4, store.ClusterSameTopic, uids[0])
	short.Key = "abc"
	kind := scCluster(5, "weird", uids[0])
	role := scCluster(6, store.ClusterSameTopic, uids[0])
	role.Members[0].Role = "boss"
	huge := scCluster(7, store.ClusterSameTopic, uids[0])
	huge.Members = make([]store.ClusterMember, store.MaxClusterMembers+1)
	for i := range huge.Members {
		huge.Members[i] = store.ClusterMember{Doc: uids[0], Role: store.RoleMember}
	}
	n1 := scNode(engine.NodeDoc, "a")
	for _, c := range []struct {
		name string
		fn   func(store.ScoreTx) error
	}{
		{"unknown snapshot kind", func(tx store.ScoreTx) error {
			return tx.BeginL2(store.SnapshotKey{Kind: "bogus", Name: "x"}, Epoch, "h")
		}},
		{"BeginL2 without as_of", func(tx store.ScoreTx) error { return tx.BeginL2(scKey, time.Time{}, "h") }},
		{"classification without a doc", func(tx store.ScoreTx) error {
			return tx.SetL1Classification(scKey, scSeq(store.DocClassification{Intent: "plan", IntentBasis: "path", Stance: "current", LifecycleBase: "active", LifecycleBaseBasis: "x"}))
		}},
		{"classification with bad stance", func(tx store.ScoreTx) error {
			return tx.SetL1Classification(scKey, scSeq(store.DocClassification{Doc: d, Intent: "plan", IntentBasis: "path", Stance: "sideways", LifecycleBase: "active", LifecycleBaseBasis: "x"}))
		}},
		{"classification with confidence 2", func(tx store.ScoreTx) error {
			return tx.SetL1Classification(scKey, scSeq(store.DocClassification{Doc: d, Intent: "plan", IntentConfidence: 2, IntentBasis: "path", Stance: "current", LifecycleBase: "active", LifecycleBaseBasis: "x"}))
		}},
		{"freshness with a bad band", func(tx store.ScoreTx) error {
			return tx.SetFreshness(scKey, scSeq(store.FreshnessScore{Doc: d, BaselineKind: store.BaselineCreation, Band: "mouldy"}))
		}},
		{"freshness with bad JSON", func(tx store.ScoreTx) error {
			return tx.SetFreshness(scKey, scSeq(store.FreshnessScore{Doc: d, BaselineKind: store.BaselineCreation, Band: store.BandFresh, Explanation: "{"}))
		}},
		{"validity unknown value", func(tx store.ScoreTx) error {
			return tx.SetValidity(scKey, scSeq(store.ValidityScore{Doc: d, Validity: "fine"}))
		}},
		{"authority 101", func(tx store.ScoreTx) error {
			return tx.SetAuthority(scKey, scSeq(store.AuthorityScore{Doc: d, Authority: 101}))
		}},
		{"lifecycle bad final", func(tx store.ScoreTx) error {
			return tx.SetLifecycleL2(scKey, scSeq(store.LifecycleL2{Doc: d, Judged: "active", Final: "zombie"}))
		}},
		{"label bad", func(tx store.ScoreTx) error {
			return tx.SetAuthorityLabels(scKey, scSeq(store.AuthorityLabel{Doc: d, Label: "gospel"}))
		}},
		{"cluster duplicate member", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{twice}) }},
		{"cluster without members", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{empty}) }},
		{"cluster short key", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{short}) }},
		{"cluster bad kind", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{kind}) }},
		{"cluster bad role", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{role}) }},
		{"cluster too many members", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{huge}) }},
		{"duplicate cluster key", func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(scKey, []store.TopicCluster{bad, bad}) }},
		{"component twice", func(tx store.ScoreTx) error {
			return tx.ReplaceComponents(scKey, []store.Component{{ID: 1, Nodes: []engine.Node{n1}}, {ID: 1}}, nil)
		}},
		{"node in two components", func(tx store.ScoreTx) error {
			return tx.ReplaceComponents(scKey, []store.Component{{ID: 1, Nodes: []engine.Node{n1}}, {ID: 2, Nodes: []engine.Node{n1}}}, nil)
		}},
		{"island without a component", func(tx store.ScoreTx) error {
			return tx.ReplaceComponents(scKey, []store.Component{{ID: 1, Nodes: []engine.Node{n1}}}, []store.Island{{Component: 9}})
		}},
		{"invalid node", func(tx store.ScoreTx) error {
			return tx.ReplaceComponents(scKey, []store.Component{{ID: 1, Nodes: []engine.Node{{Kind: "nope", ID: "x"}}}}, nil)
		}},
	} {
		mark := idxFeed(t, f.Docs.Index)
		if err := f.Writer.Update(t.Context(), c.fn); err == nil {
			t.Errorf("%s: Update succeeded", c.name)
		}
		if rows := mark(); len(rows) != 0 {
			t.Errorf("%s left %d feed rows", c.name, len(rows))
		}
	}
	if _, _, err := f.Reader.Classifications(t.Context(), scKey, store.Page{Cursor: "bogus"}); err == nil {
		t.Error("a foreign cursor was accepted")
	}
	_, cur, err := f.Reader.Classifications(t.Context(), scKey, store.Page{Limit: 1})
	NoErr(t, err, "Classifications")
	_, _, err = f.Reader.DocScores(t.Context(), scKey, store.Page{Cursor: cur})
	IsErr(t, err, store.ErrInvalidCursor, "a cursor of another list")
}

func scUnknownSnapshot(t *testing.T, f *ScoreFixture) {
	scSetup(t, f, 1)
	gone := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/gone"}
	_, _, err := f.Reader.Classifications(t.Context(), gone, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Classifications")
	_, _, err = f.Reader.DocScores(t.Context(), gone, store.Page{})
	IsErr(t, err, store.ErrNotFound, "DocScores")
	_, _, err = f.Reader.TopicClusters(t.Context(), gone, store.Page{})
	IsErr(t, err, store.ErrNotFound, "TopicClusters")
	_, _, err = f.Reader.Components(t.Context(), gone, 1, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Components")
	_, _, err = f.Reader.Islands(t.Context(), gone, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Islands")
	_, err = f.Reader.RunMeta(t.Context(), gone)
	IsErr(t, err, store.ErrNotFound, "RunMeta")
	err = f.Writer.Update(t.Context(), func(tx store.ScoreTx) error { return tx.BeginL2(gone, Epoch, "h") })
	IsErr(t, err, store.ErrNotFound, "BeginL2")
	err = f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.ReplaceComponents(gone, nil, nil)
	})
	IsErr(t, err, store.ErrNotFound, "ReplaceComponents")
}

func scNoRowIDs(t *testing.T, _ *ScoreFixture) {
	for _, v := range []any{
		store.DocClassification{},
		store.DocScoreRecord{},
		store.TopicCluster{},
		store.ClusterMember{},
		store.Island{},
		store.RunMeta{},
		store.FreshnessScore{},
		store.DocRank{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch fld.Name {
			case "ID", "Id", "RowID", "Rowid", "ClusterID", "SnapshotID", "DocID", "TopicClusterID":
				t.Errorf("%s has the row id field %s", ty.Name(), fld.Name)
			}
		}
	}
	// A component id is the engine's ordinal (S8), not a database id; it is the one integer that names a component.
	if _, ok := reflect.TypeFor[store.Component]().FieldByName("ID"); !ok {
		t.Error("store.Component lost its engine-assigned ID")
	}
}
