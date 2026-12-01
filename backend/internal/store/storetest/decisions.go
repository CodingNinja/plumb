package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// DecisionFixture is one backend's decision store over one repository's index.
type DecisionFixture struct {
	Writer store.DecisionWriter
	Reader store.DecisionReader
	// Docs and Contents write the documents and contents that decisions are sourced from and that snapshots hold.
	Docs     store.DocumentWriter
	Contents store.ContentWriter
	// Index is the index store of the same repository and database: the suite creates commits and snapshots
	// through it, and reads the shared change feed.
	Index IndexFixture
}

// RunDecisionStore runs the store.DecisionWriter and store.DecisionReader contract against fresh fixtures from open.
func RunDecisionStore(t *testing.T, open func(t *testing.T) DecisionFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *DecisionFixture)
	}{
		{"ContentRoundTripAndVisibility", dsContentRoundTrip},
		{"ReplacePerContent", dsReplacePerContent},
		{"RepoRowsWithExplicitVisibility", dsRepoRows},
		{"FiltersAndPaging", dsFilters},
		{"Ideas", dsIdeas},
		{"PriorCorpus", dsPriorCorpus},
		{"Effective", dsEffective},
		{"FeedRows", dsFeed},
		{"InvalidInput", dsInvalid},
		{"NoRowIDsInExportedTypes", dsNoRowIDs},
	}
	cases = append(cases, dsExtraCases...)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			c.run(t, &fx)
		})
	}
}

var (
	dsDefault = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	dsFeature = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
)

// dsSetup creates the snapshots, contents 1..3, and puts content 1 and 3 into the default snapshot and content 2
// into the feature one (one document each).
func dsSetup(t *testing.T, f *DecisionFixture) {
	t.Helper()
	d := DocumentFixture{Writer: f.Docs, Contents: f.Contents, Index: f.Index}
	dcSetup(t, &d, 4)
	dcContent(t, &d, 1, 2, 3)
	a, b, c := dcDoc(t, 1), dcDoc(t, 2), dcDoc(t, 3)
	dcPutDocs(t, &d, a, b, c)
	dcPutSnap(t, &d, dsDefault, dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &c, 3, store.FileClean))
	dcPutSnap(t, &d, dsFeature, dcSnapDoc(t, &b, 2, store.FileClean))
}

func dsDecision(t *testing.T, key string, content int, status store.DecisionStatus) store.DecisionRecord {
	t.Helper()
	d := store.DecisionRecord{
		Key: key, Title: "Title of " + key, Status: status, SourceKind: store.SourceADR, Basis: engine.Observed,
		SourcePath: "docs/adr/" + key + ".md", SourceLine: 3, SourceDocID: "doc-1", SourceAnchor: "decision",
		Question: "Which?", Context: "ctx", Decision: "dec", Consequences: "cons", Rationale: "because",
		Assumptions: `[{"text":"a","state":"holds"}]`, SupersededBy: "adr:0099", Subsystem: "core", AICacheKey: "k1",
		DecidedAt: Epoch.Add(time.Hour), DecidedCommit: IdxOID(t, 1),
		Options: []store.DecisionOption{
			{Title: "A", Outcome: store.OptionChosen, Pros: "p", Cons: "c", Reason: "r", SubjectTokens: `["a"]`},
			{Title: "B", Outcome: store.OptionRejected, Reason: "too slow"},
		},
	}
	if content > 0 {
		d.SourceContent = ctOID(t, content)
	}
	return d
}

func dsIdea(t *testing.T, key string, content int, status store.IdeaStatus) store.IdeaRecord {
	t.Helper()
	i := store.IdeaRecord{
		Key: key, Title: "Idea " + key, Summary: "s", Status: status, Extractor: "rule:alternatives-section@1",
		Basis: engine.Inferred, SourceDocID: "doc-1", SourceAnchor: "alt", SourceLine: 9, Reasoning: "r", WhyNot: "w",
		RevisitWhen: "later", RelatedDecision: "adr:0001", Subsystem: "core", RelatedPaths: `["a.go"]`, AICacheKey: "k2",
		SourceCommit: IdxOID(t, 2),
	}
	if content > 0 {
		i.SourceContent = ctOID(t, content)
	}
	return i
}

func dsReplace(t *testing.T, f *DecisionFixture, content int, ds ...store.DecisionRecord) {
	t.Helper()
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceDecisionsForContent(ctOID(t, content), slices.Values(ds))
	}), "ReplaceDecisionsForContent")
}

func dsKeys(ds []store.DecisionRecord) []string {
	var out []string
	for i := range ds {
		out = append(out, ds[i].Key)
	}
	return out
}

func dsVisible(t *testing.T, f *DecisionFixture, key store.SnapshotKey, flt store.DecisionFilter) []store.DecisionRecord {
	t.Helper()
	return idxAll(t, 2, func(p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
		return f.Reader.Visible(t.Context(), key, flt, p)
	})
}

func dsWantKeys(t *testing.T, what string, got []store.DecisionRecord, want ...string) {
	t.Helper()
	if g := dsKeys(got); !slices.Equal(g, want) {
		t.Fatalf("%s = %v, want %v", what, g, want)
	}
}

func dsContentRoundTrip(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	a, b := dsDecision(t, "adr:0001", 1, store.DecisionAccepted), dsDecision(t, "adr:0002", 1, store.DecisionRejected)
	other := dsDecision(t, "adr:0001", 2, store.DecisionProposed)
	dsReplace(t, f, 1, a, b)
	dsReplace(t, f, 2, other)
	// The default snapshot holds content 1 and 3, the feature one content 2: each sees only its own decisions, and
	// the same key from two contents is two rows.
	got := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	dsWantKeys(t, "default Visible", got, "adr:0001", "adr:0002")
	want := a
	want.Options = nil
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("Visible[0] = %+v\nwant       %+v", got[0], want)
	}
	feat := dsVisible(t, f, dsFeature, store.DecisionFilter{})
	dsWantKeys(t, "feature Visible", feat, "adr:0001")
	if feat[0].Status != store.DecisionProposed {
		t.Fatalf("feature sees %v, want the content-2 row", feat[0].Status)
	}
	dec, err := f.Reader.Decision(t.Context(), dsDefault, "adr:0001")
	NoErr(t, err, "Decision")
	if !reflect.DeepEqual(dec, a) {
		t.Fatalf("Decision = %+v\nwant     %+v", dec, a)
	}
	opts, err := f.Reader.Options(t.Context(), dsDefault, "adr:0002")
	NoErr(t, err, "Options")
	if !reflect.DeepEqual(opts, b.Options) {
		t.Fatalf("Options = %+v, want %+v", opts, b.Options)
	}
	_, err = f.Reader.Decision(t.Context(), dsDefault, "adr:9999")
	IsErr(t, err, store.ErrNotFound, "unknown decision")
	_, err = f.Reader.Decision(t.Context(), dsFeature, "adr:0002")
	IsErr(t, err, store.ErrNotFound, "decision of another snapshot")
	_, err = f.Reader.Options(t.Context(), dsFeature, "adr:0002")
	IsErr(t, err, store.ErrNotFound, "options of another snapshot")
	_, _, err = f.Reader.Visible(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, store.DecisionFilter{}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "unknown snapshot")
	// A decision of a content no snapshot holds is visible nowhere.
	dsReplace(t, f, 3, dsDecision(t, "adr:0003", 3, store.DecisionAccepted))
	dsWantKeys(t, "after content 3", dsVisible(t, f, dsDefault, store.DecisionFilter{}), "adr:0001", "adr:0002", "adr:0003")
}

func dsReplacePerContent(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	dsReplace(t, f, 1, dsDecision(t, "adr:0001", 1, store.DecisionAccepted), dsDecision(t, "adr:0002", 1, store.DecisionAccepted))
	dsReplace(t, f, 3, dsDecision(t, "adr:0003", 3, store.DecisionAccepted))
	// Replacing content 1 drops what it no longer has, with its options, and leaves content 3 alone.
	changed := dsDecision(t, "adr:0001", 1, store.DecisionSuperseded)
	changed.Options = changed.Options[:1]
	dsReplace(t, f, 1, changed)
	got := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	dsWantKeys(t, "after replace", got, "adr:0001", "adr:0003")
	dec, err := f.Reader.Decision(t.Context(), dsDefault, "adr:0001")
	NoErr(t, err, "Decision")
	if dec.Status != store.DecisionSuperseded || len(dec.Options) != 1 {
		t.Fatalf("replaced decision = %v with %d options", dec.Status, len(dec.Options))
	}
	// A rerun changes nothing; an empty replace removes the content's decisions.
	dsReplace(t, f, 1, changed)
	dsWantKeys(t, "after rerun", dsVisible(t, f, dsDefault, store.DecisionFilter{}), "adr:0001", "adr:0003")
	dsReplace(t, f, 1)
	dsWantKeys(t, "after empty replace", dsVisible(t, f, dsDefault, store.DecisionFilter{}), "adr:0003")
}

func dsRepoRows(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	trailer := func(n int) store.DecisionRecord {
		d := dsDecision(t, fmt.Sprintf("commit:%040x", n), 0, store.DecisionAccepted)
		d.SourceKind, d.SourcePath, d.Basis = store.SourceCommitTrailer, "", engine.Attested
		return d
	}
	agent := dsDecision(t, "ledger:0001", 0, store.DecisionProposed)
	agent.SourceKind = store.SourceAgent
	kinds := []store.DecisionSourceKind{store.SourceCommitTrailer, store.SourceCommitPattern}
	replace := func(rows []store.DecisionRecord, vis ...store.Visibility) {
		NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
			return tx.ReplaceRepoDecisions(kinds, slices.Values(rows), vis)
		}), "ReplaceRepoDecisions")
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceRepoDecisions([]store.DecisionSourceKind{store.SourceAgent}, slices.Values([]store.DecisionRecord{agent}),
			[]store.Visibility{{Snapshot: dsDefault, Keys: []string{agent.Key}}, {Snapshot: dsFeature, Keys: []string{agent.Key}}})
	}), "agent rows")
	t1, t2 := trailer(1), trailer(2)
	replace([]store.DecisionRecord{t1, t2},
		store.Visibility{Snapshot: dsDefault, Keys: []string{t1.Key, t2.Key}}, store.Visibility{Snapshot: dsFeature, Keys: []string{t1.Key}})
	dsWantKeys(t, "default", dsVisible(t, f, dsDefault, store.DecisionFilter{}), t1.Key, t2.Key, agent.Key)
	dsWantKeys(t, "feature", dsVisible(t, f, dsFeature, store.DecisionFilter{}), t1.Key, agent.Key)
	// Replacing the trailer rows changes their visibility and leaves the agent rows alone.
	replace([]store.DecisionRecord{t2}, store.Visibility{Snapshot: dsFeature, Keys: []string{t2.Key}})
	dsWantKeys(t, "default after", dsVisible(t, f, dsDefault, store.DecisionFilter{}), agent.Key)
	dsWantKeys(t, "feature after", dsVisible(t, f, dsFeature, store.DecisionFilter{}), t2.Key, agent.Key)
	// A row without visibility is visible nowhere.
	replace([]store.DecisionRecord{t1})
	dsWantKeys(t, "no visibility", dsVisible(t, f, dsFeature, store.DecisionFilter{}), agent.Key)
	dec, err := f.Reader.Decision(t.Context(), dsDefault, agent.Key)
	NoErr(t, err, "Decision")
	if !dec.SourceContent.IsZero() || len(dec.Options) != 2 {
		t.Fatalf("agent decision = %+v", dec)
	}
}

func dsFilters(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	a, b, c := dsDecision(t, "adr:0001", 1, store.DecisionAccepted), dsDecision(t, "adr:0002", 1, store.DecisionRejected), dsDecision(t, "adr:0003", 1, store.DecisionAccepted)
	b.Subsystem = "ui"
	c.SourceKind = store.SourceCodeComment
	dsReplace(t, f, 1, c, a, b)
	for _, tc := range []struct {
		name string
		flt  store.DecisionFilter
		want []string
	}{
		{"all", store.DecisionFilter{}, []string{"adr:0001", "adr:0002", "adr:0003"}},
		{"status", store.DecisionFilter{Statuses: []store.DecisionStatus{store.DecisionAccepted}}, []string{"adr:0001", "adr:0003"}},
		{"statuses", store.DecisionFilter{Statuses: []store.DecisionStatus{store.DecisionAccepted, store.DecisionRejected}}, []string{"adr:0001", "adr:0002", "adr:0003"}},
		{"subsystem", store.DecisionFilter{Subsystem: "ui"}, []string{"adr:0002"}},
		{"kinds", store.DecisionFilter{Kinds: []store.DecisionSourceKind{store.SourceCodeComment}}, []string{"adr:0003"}},
		{"combined", store.DecisionFilter{Statuses: []store.DecisionStatus{store.DecisionAccepted}, Subsystem: "core"}, []string{"adr:0001", "adr:0003"}},
		{"none", store.DecisionFilter{Subsystem: "nope"}, nil},
	} {
		dsWantKeys(t, tc.name, dsVisible(t, f, dsDefault, tc.flt), tc.want...)
	}
	first, cur, err := f.Reader.Visible(t.Context(), dsDefault, store.DecisionFilter{}, store.Page{Limit: 2})
	NoErr(t, err, "page 1")
	rest, end, err := f.Reader.Visible(t.Context(), dsDefault, store.DecisionFilter{}, store.Page{Cursor: cur, Limit: 2})
	NoErr(t, err, "page 2")
	if len(first) != 2 || cur == "" || len(rest) != 1 || end != "" {
		t.Fatalf("pages = %d (%q) then %d (%q)", len(first), cur, len(rest), end)
	}
	_, _, err = f.Reader.Visible(t.Context(), dsDefault, store.DecisionFilter{}, store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "junk cursor")
	_, _, err = f.Reader.Visible(t.Context(), dsDefault, store.DecisionFilter{Statuses: []store.DecisionStatus{"bogus"}}, store.Page{})
	if err == nil {
		t.Fatal("unknown status filter accepted")
	}
}

func dsIdeas(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	a, b := dsIdea(t, "idea:a", 1, store.IdeaRejected), dsIdea(t, "idea:b", 1, store.IdeaProposed)
	b.Subsystem = "ui"
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{b, a}))
	}), "ReplaceIdeasForContent")
	commitIdea := dsIdea(t, "idea:c", 0, store.IdeaAbandoned)
	commitIdea.Extractor = "agent"
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceRepoIdeas([]string{"agent"}, slices.Values([]store.IdeaRecord{commitIdea}),
			[]store.Visibility{{Snapshot: dsDefault, Keys: []string{"idea:c"}}})
	}), "ReplaceRepoIdeas")
	list := func(key store.SnapshotKey, flt store.IdeaFilter) []string {
		got := idxAll(t, 1, func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
			return f.Reader.Ideas(t.Context(), key, flt, p)
		})
		var keys []string
		for i := range got {
			keys = append(keys, got[i].Key)
		}
		return keys
	}
	if got := list(dsDefault, store.IdeaFilter{}); !slices.Equal(got, []string{"idea:a", "idea:b", "idea:c"}) {
		t.Fatalf("Ideas = %v", got)
	}
	if got := list(dsFeature, store.IdeaFilter{}); got != nil {
		t.Fatalf("feature Ideas = %v, want none", got)
	}
	if got := list(dsDefault, store.IdeaFilter{Statuses: []store.IdeaStatus{store.IdeaRejected, store.IdeaAbandoned}}); !slices.Equal(got, []string{"idea:a", "idea:c"}) {
		t.Fatalf("status filter = %v", got)
	}
	if got := list(dsDefault, store.IdeaFilter{Subsystem: "ui"}); !slices.Equal(got, []string{"idea:b"}) {
		t.Fatalf("subsystem filter = %v", got)
	}
	got, _, err := f.Reader.Ideas(t.Context(), dsDefault, store.IdeaFilter{Statuses: []store.IdeaStatus{store.IdeaRejected}}, store.Page{})
	NoErr(t, err, "Ideas")
	if len(got) != 1 || !reflect.DeepEqual(got[0], a) {
		t.Fatalf("idea = %+v\nwant %+v", got, a)
	}
	// Replacing the repository's agent ideas leaves the content ideas, and drops the old visibility.
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceRepoIdeas([]string{"agent"}, slices.Values([]store.IdeaRecord{}), nil)
	}), "empty ReplaceRepoIdeas")
	if got := list(dsDefault, store.IdeaFilter{}); !slices.Equal(got, []string{"idea:a", "idea:b"}) {
		t.Fatalf("Ideas after = %v", got)
	}
}

func dsPriorCorpus(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	var ds []store.DecisionRecord
	for i, s := range []store.DecisionStatus{
		store.DecisionAccepted, store.DecisionRejected, store.DecisionDeferred, store.DecisionSuperseded, store.DecisionReverted,
		store.DecisionProposed, store.DecisionUnknown,
	} {
		ds = append(ds, dsDecision(t, fmt.Sprintf("adr:%04d", i), 1, s))
	}
	dsReplace(t, f, 1, ds...)
	dsReplace(t, f, 2, dsDecision(t, "adr:feature", 2, store.DecisionRejected))
	var is []store.IdeaRecord
	for i, s := range []store.IdeaStatus{store.IdeaRejected, store.IdeaAbandoned, store.IdeaDeferred, store.IdeaProposed, store.IdeaImplemented, store.IdeaOpenQuestion} {
		is = append(is, dsIdea(t, fmt.Sprintf("idea:%d", i), 1, s))
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values(is))
	}), "ideas")
	pc, err := f.Reader.PriorCorpus(t.Context(), dsDefault)
	NoErr(t, err, "PriorCorpus")
	dsWantKeys(t, "corpus decisions", pc.Decisions, "adr:0001", "adr:0002", "adr:0003", "adr:0004")
	if len(pc.Decisions[0].Options) != 2 {
		t.Fatalf("corpus decision has %d options, want 2", len(pc.Decisions[0].Options))
	}
	// Every other decision turned option B down, so its options are prior decisions too.
	dsWantKeys(t, "corpus weighed decisions", pc.Weighed, "adr:0000", "adr:0005", "adr:0006")
	if len(pc.Weighed[0].Options) != 2 {
		t.Fatalf("weighed decision has %d options, want 2", len(pc.Weighed[0].Options))
	}
	if len(pc.Ideas) != 3 || pc.Ideas[0].Key != "idea:0" || pc.Truncated {
		t.Fatalf("corpus ideas = %d truncated %v", len(pc.Ideas), pc.Truncated)
	}
	pc, err = f.Reader.PriorCorpus(t.Context(), dsFeature)
	NoErr(t, err, "PriorCorpus feature")
	dsWantKeys(t, "feature corpus", pc.Decisions, "adr:feature")
	_, err = f.Reader.PriorCorpus(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"})
	IsErr(t, err, store.ErrNotFound, "unknown snapshot")
}

func dsEffective(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	rows := []store.EffectiveDecision{
		{Key: "ledger:2", EffectiveBasis: engine.Judged, Status: store.DecisionAccepted, AcceptedAt: Epoch.Add(time.Minute)},
		{Key: "adr:0001", EffectiveBasis: engine.Observed, Status: store.DecisionRejected},
	}
	put := func(rows []store.EffectiveDecision) {
		NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error { return tx.ReplaceEffective(slices.Values(rows)) }), "ReplaceEffective")
	}
	put(rows)
	got := idxAll(t, 1, func(p store.Page) ([]store.EffectiveDecision, store.Cursor, error) {
		return f.Reader.Effective(t.Context(), p)
	})
	want := []store.EffectiveDecision{rows[1], rows[0]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Effective = %+v\nwant      %+v", got, want)
	}
	put(rows[:1])
	got = idxAll(t, 5, func(p store.Page) ([]store.EffectiveDecision, store.Cursor, error) {
		return f.Reader.Effective(t.Context(), p)
	})
	if len(got) != 1 || got[0].Key != "ledger:2" {
		t.Fatalf("Effective after replace = %+v", got)
	}
}

func dsFeed(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	mark := idxFeed(t, f.Index)
	dsReplace(t, f, 1, dsDecision(t, "adr:0001", 1, store.DecisionAccepted))
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return errors.Join(
			tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{dsIdea(t, "idea:a", 1, store.IdeaProposed)})),
			tx.ReplaceEffective(slices.Values([]store.EffectiveDecision{{Key: "k", EffectiveBasis: engine.Judged, Status: store.DecisionAccepted}})))
	}), "update")
	dsReplace(t, f, 1)
	feed := mark()
	oid := ctOID(t, 1).String()
	idxWantFeed(t, f.Index, feed, "decisions", "content:"+oid, "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, feed, "decisions", "content:"+oid, "primary", store.OpDelete)
	idxWantFeed(t, f.Index, feed, "ideas", "content:"+oid, "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, feed, "decision_effective", "repo", "primary", store.OpUpsert)
}

func dsInvalid(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	good := dsDecision(t, "adr:0001", 1, store.DecisionAccepted)
	dsReplace(t, f, 1, good)
	bad := func(name string, mut func(*store.DecisionRecord)) {
		d := dsDecision(t, "adr:0002", 1, store.DecisionAccepted)
		mut(&d)
		err := f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
			return tx.ReplaceDecisionsForContent(ctOID(t, 1), slices.Values([]store.DecisionRecord{good, d}))
		})
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	bad("judged basis", func(d *store.DecisionRecord) { d.Basis = engine.Judged })
	bad("no basis", func(d *store.DecisionRecord) { d.Basis = "" })
	bad("status", func(d *store.DecisionRecord) { d.Status = "maybe" })
	bad("source kind", func(d *store.DecisionRecord) { d.SourceKind = "rumour" })
	bad("contentless kind with content", func(d *store.DecisionRecord) { d.SourceKind = store.SourceAgent })
	bad("other content", func(d *store.DecisionRecord) { d.SourceContent = ctOID(t, 2) })
	bad("no key", func(d *store.DecisionRecord) { d.Key = "" })
	bad("no title", func(d *store.DecisionRecord) { d.Title = "" })
	bad("duplicate key", func(d *store.DecisionRecord) { d.Key = good.Key })
	bad("option outcome", func(d *store.DecisionRecord) { d.Options[0].Outcome = "meh" })
	bad("too many options", func(d *store.DecisionRecord) {
		d.Options = slices.Repeat([]store.DecisionOption{{Title: "x", Outcome: store.OptionConsidered}}, store.MaxDecisionOptions+1)
	})
	// A rejected replace leaves what was stored.
	dsWantKeys(t, "after rejects", dsVisible(t, f, dsDefault, store.DecisionFilter{}), "adr:0001")
	err := f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceDecisionsForContent(core.ContentOID{}, slices.Values([]store.DecisionRecord{good}))
	})
	if err == nil {
		t.Error("zero content oid accepted")
	}
	err = f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceDecisionsForContent(ctOID(t, 77), slices.Values([]store.DecisionRecord{good}))
	})
	IsErr(t, err, store.ErrNotFound, "unknown content")
	agent := dsDecision(t, "ledger:1", 0, store.DecisionProposed)
	agent.SourceKind = store.SourceAgent
	repoReplace := func(kinds []store.DecisionSourceKind, d store.DecisionRecord, vis ...store.Visibility) error {
		return f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
			return tx.ReplaceRepoDecisions(kinds, slices.Values([]store.DecisionRecord{d}), vis)
		})
	}
	agentKinds := []store.DecisionSourceKind{store.SourceAgent}
	if err := repoReplace(agentKinds, agent, store.Visibility{Snapshot: dsDefault, Keys: []string{"ledger:other"}}); err == nil {
		t.Error("visibility for an unwritten key accepted")
	}
	err = repoReplace(agentKinds, agent, store.Visibility{Snapshot: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, Keys: []string{"ledger:1"}})
	IsErr(t, err, store.ErrNotFound, "visibility in an unknown snapshot")
	if err := repoReplace([]store.DecisionSourceKind{store.SourceADR}, good); err == nil {
		t.Error("a content kind in a repository replace accepted")
	}
	if err := repoReplace([]store.DecisionSourceKind{store.SourceCommitTrailer}, agent); err == nil {
		t.Error("a decision of a kind outside the replaced kinds accepted")
	}
	if err := repoReplace(nil, agent); err == nil {
		t.Error("no kinds accepted")
	}
	err = f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceEffective(slices.Values([]store.EffectiveDecision{{Key: "k", EffectiveBasis: "x", Status: store.DecisionAccepted}}))
	})
	if err == nil {
		t.Error("effective row with an unknown basis accepted")
	}
	err = f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		i := dsIdea(t, "idea:a", 1, store.IdeaProposed)
		i.Extractor = ""
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{i}))
	})
	if err == nil {
		t.Error("idea without an extractor accepted")
	}
}

func dsNoRowIDs(t *testing.T, _ *DecisionFixture) {
	for _, v := range []any{
		store.DecisionRecord{}, store.DecisionOption{}, store.IdeaRecord{}, store.EffectiveDecision{}, store.Visibility{},
		store.DecisionFilter{}, store.IdeaFilter{}, store.PriorCorpus{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "DecisionID", "IdeaID", "SnapshotID", "ContentID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
		}
	}
}
