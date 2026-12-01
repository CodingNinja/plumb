package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// dsExtraCases are the additional contract cases of the decision store (m5-04t): paging, duplicates, ordering,
// corpus bounds, idea paths and determinism.
var dsExtraCases = []struct {
	name string
	run  func(*testing.T, *DecisionFixture)
}{
	{"SameContentAtTwoPathsNotDuplicated", dsTwoPaths},
	{"SameKeyInTwoContentsFirstWins", dsSameKeyTwoContents},
	{"LookupsNotFound", dsLookupsNotFound},
	{"OptionsOrderAndPaging", dsOptionsOrderPaging},
	{"PriorCorpusCap", dsPriorCorpusCap},
	{"RepoIdeas", dsRepoIdeas},
	{"InvalidIdeasAndEffective", dsInvalidIdeas},
	{"WriteOrderDeterminism", dsDeterminism},
	{"UnknownSnapshotReads", dsUnknownSnapshot},
	{"SetSystemsChangesOnlyTheSystem", dsSetSystems},
}

func dsTwoPaths(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	d := DocumentFixture{Writer: f.Docs, Contents: f.Contents, Index: f.Index}
	a, b := dcDoc(t, 1), dcDoc(t, 2)
	dcPutSnap(t, &d, dsDefault, dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &b, 1, store.FileClean))
	dsReplace(t, f, 1, dsDecision(t, "adr:0001", 1, store.DecisionAccepted))
	got := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	dsWantKeys(t, "two paths", got, "adr:0001")
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{dsIdea(t, "idea:a", 1, store.IdeaRejected)}))
	}), "ideas")
	is, _, err := f.Reader.Ideas(t.Context(), dsDefault, store.IdeaFilter{}, store.Page{Limit: 10})
	NoErr(t, err, "Ideas")
	if len(is) != 1 {
		t.Fatalf("ideas at two paths = %d, want 1", len(is))
	}
	pc, err := f.Reader.PriorCorpus(t.Context(), dsDefault)
	NoErr(t, err, "PriorCorpus")
	if len(pc.Ideas) != 1 {
		t.Fatalf("corpus ideas = %d, want 1", len(pc.Ideas))
	}
}

func dsSameKeyTwoContents(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	d := DocumentFixture{Writer: f.Docs, Contents: f.Contents, Index: f.Index}
	a, c := dcDoc(t, 1), dcDoc(t, 3)
	dcPutSnap(t, &d, dsDefault, dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &c, 3, store.FileClean))
	dsReplace(t, f, 1, dsDecision(t, "adr:0001", 1, store.DecisionAccepted))
	dsReplace(t, f, 3, dsDecision(t, "adr:0001", 3, store.DecisionRejected))
	got := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	if len(got) != 2 || got[0].Key != "adr:0001" || got[1].Key != "adr:0001" {
		t.Fatalf("visible = %v", dsKeys(got))
	}
	if got[0].SourceContent.String() > got[1].SourceContent.String() {
		t.Fatalf("not ordered by content oid: %v %v", got[0].SourceContent, got[1].SourceContent)
	}
	dec, err := f.Reader.Decision(t.Context(), dsDefault, "adr:0001")
	NoErr(t, err, "Decision")
	if dec.SourceContent != got[0].SourceContent {
		t.Fatalf("Decision returned content %v, want the first in Visible order %v", dec.SourceContent, got[0].SourceContent)
	}
	opts, err := f.Reader.Options(t.Context(), dsDefault, "adr:0001")
	NoErr(t, err, "Options")
	if len(opts) != 2 {
		t.Fatalf("options = %d", len(opts))
	}
}

func dsLookupsNotFound(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	dsReplace(t, f, 1, dsDecision(t, "adr:0001", 1, store.DecisionAccepted))
	_, err := f.Reader.Decision(t.Context(), dsDefault, "adr:nope")
	IsErr(t, err, store.ErrNotFound, "unknown key")
	// Content 1 is not in the feature snapshot.
	_, err = f.Reader.Decision(t.Context(), dsFeature, "adr:0001")
	IsErr(t, err, store.ErrNotFound, "decision not visible in snapshot")
	_, err = f.Reader.Options(t.Context(), dsFeature, "adr:0001")
	if err == nil {
		if o, _ := f.Reader.Options(t.Context(), dsFeature, "adr:0001"); len(o) != 0 {
			t.Fatalf("options of an invisible decision = %d", len(o))
		}
	} else {
		IsErr(t, err, store.ErrNotFound, "options not visible")
	}
}

func dsOptionsOrderPaging(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	d := dsDecision(t, "adr:0001", 1, store.DecisionAccepted)
	d.Options = nil
	for i := range 7 {
		d.Options = append(d.Options, store.DecisionOption{Title: fmt.Sprintf("opt-%d", 9-i), Outcome: store.OptionConsidered})
	}
	dsReplace(t, f, 1, d)
	opts, err := f.Reader.Options(t.Context(), dsDefault, "adr:0001")
	NoErr(t, err, "Options")
	for i := range opts {
		if opts[i].Title != d.Options[i].Title {
			t.Fatalf("option %d = %q, want %q (ordinal order, not title order)", i, opts[i].Title, d.Options[i].Title)
		}
	}
	// Exactly MaxDecisionOptions is allowed.
	full := dsDecision(t, "adr:0002", 1, store.DecisionAccepted)
	full.Options = slices.Repeat([]store.DecisionOption{{Title: "x", Outcome: store.OptionChosen}}, store.MaxDecisionOptions)
	dsReplace(t, f, 1, d, full)
	got, err := f.Reader.Decision(t.Context(), dsDefault, "adr:0002")
	NoErr(t, err, "Decision")
	if len(got.Options) != store.MaxDecisionOptions {
		t.Fatalf("options = %d", len(got.Options))
	}
	// Paging with limit 1 yields the same as one big page and the last cursor is empty.
	var all []store.DecisionRecord
	var cur store.Cursor
	for range 5 {
		page, next, err := f.Reader.Visible(t.Context(), dsDefault, store.DecisionFilter{}, store.Page{Limit: 1, Cursor: cur})
		NoErr(t, err, "Visible")
		all = append(all, page...)
		if next == "" {
			break
		}
		cur = next
	}
	dsWantKeys(t, "paged", all, "adr:0001", "adr:0002")
	for i := range all {
		if len(all[i].Options) != 0 {
			t.Fatalf("Visible returned options for %s", all[i].Key)
		}
	}
}

func dsPriorCorpusCap(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	n := store.MaxPriorCorpus + 3
	var ds []store.DecisionRecord
	var is []store.IdeaRecord
	for i := range n {
		d := dsDecision(t, fmt.Sprintf("adr:%05d", i), 1, store.DecisionRejected)
		d.Options = d.Options[:1]
		ds = append(ds, d)
		is = append(is, dsIdea(t, fmt.Sprintf("idea:%05d", i), 1, store.IdeaAbandoned))
	}
	dsReplace(t, f, 1, ds...)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values(is))
	}), "ideas")
	pc, err := f.Reader.PriorCorpus(t.Context(), dsDefault)
	NoErr(t, err, "PriorCorpus")
	if len(pc.Decisions) != store.MaxPriorCorpus || len(pc.Ideas) != store.MaxPriorCorpus || !pc.Truncated {
		t.Fatalf("corpus = %d decisions, %d ideas, truncated %v", len(pc.Decisions), len(pc.Ideas), pc.Truncated)
	}
	if pc.Decisions[0].Key != "adr:00000" || pc.Decisions[len(pc.Decisions)-1].Key != fmt.Sprintf("adr:%05d", store.MaxPriorCorpus-1) {
		t.Fatalf("corpus is not the first %d in key order", store.MaxPriorCorpus)
	}
	if len(pc.Decisions[0].Options) != 1 {
		t.Fatalf("corpus options = %d", len(pc.Decisions[0].Options))
	}
}

func dsRepoIdeas(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	mk := func(key, extractor string) store.IdeaRecord {
		i := dsIdea(t, key, 0, store.IdeaDeferred)
		i.Extractor = extractor
		return i
	}
	put := func(extractors []string, rows []store.IdeaRecord, vis ...store.Visibility) error {
		return f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
			return tx.ReplaceRepoIdeas(extractors, slices.Values(rows), vis)
		})
	}
	ag, cm := mk("idea:agent", "agent"), mk("idea:commit", "rule:commit-pattern@1")
	NoErr(t, put([]string{"agent"}, []store.IdeaRecord{ag}, store.Visibility{Snapshot: dsDefault, Keys: []string{ag.Key}}), "agent ideas")
	NoErr(t, put([]string{"rule:commit-pattern@1"}, []store.IdeaRecord{cm},
		store.Visibility{Snapshot: dsDefault, Keys: []string{cm.Key}}, store.Visibility{Snapshot: dsFeature, Keys: []string{cm.Key}}), "commit ideas")
	list := func(k store.SnapshotKey) []string {
		is, _, err := f.Reader.Ideas(t.Context(), k, store.IdeaFilter{}, store.Page{Limit: 10})
		NoErr(t, err, "Ideas")
		var out []string
		for _, i := range is {
			out = append(out, i.Key)
		}
		return out
	}
	if g := list(dsDefault); !slices.Equal(g, []string{"idea:agent", "idea:commit"}) {
		t.Fatalf("default ideas = %v", g)
	}
	if g := list(dsFeature); !slices.Equal(g, []string{"idea:commit"}) {
		t.Fatalf("feature ideas = %v", g)
	}
	// Replacing one extractor leaves the other; no visibility makes it visible nowhere.
	NoErr(t, put([]string{"rule:commit-pattern@1"}, []store.IdeaRecord{cm}), "no visibility")
	if g := list(dsDefault); !slices.Equal(g, []string{"idea:agent"}) {
		t.Fatalf("after replace ideas = %v", g)
	}
	NoErr(t, put([]string{"agent"}, nil), "empty replace")
	if g := list(dsDefault); len(g) != 0 {
		t.Fatalf("after empty replace = %v", g)
	}
	if put([]string{"agent"}, []store.IdeaRecord{cm}) == nil {
		t.Error("idea with an extractor outside the replaced ones accepted")
	}
	if put(nil, []store.IdeaRecord{ag}) == nil {
		t.Error("no extractors accepted")
	}
	if put([]string{"agent"}, []store.IdeaRecord{ag}, store.Visibility{Snapshot: dsDefault, Keys: []string{"idea:zzz"}}) == nil {
		t.Error("visibility for an unwritten idea accepted")
	}
	withContent := dsIdea(t, "idea:c", 1, store.IdeaProposed)
	withContent.Extractor = "agent"
	if put([]string{"agent"}, []store.IdeaRecord{withContent}) == nil {
		t.Error("repo idea with source content accepted")
	}
}

func dsInvalidIdeas(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	good := dsIdea(t, "idea:a", 1, store.IdeaProposed)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{good}))
	}), "good")
	bad := func(name string, mut func(*store.IdeaRecord)) {
		i := dsIdea(t, "idea:b", 1, store.IdeaProposed)
		mut(&i)
		err := f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
			return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{good, i}))
		})
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	bad("judged basis", func(i *store.IdeaRecord) { i.Basis = engine.Judged })
	bad("no basis", func(i *store.IdeaRecord) { i.Basis = "" })
	bad("status", func(i *store.IdeaRecord) { i.Status = "nope" })
	bad("no key", func(i *store.IdeaRecord) { i.Key = "" })
	bad("no title", func(i *store.IdeaRecord) { i.Title = "" })
	bad("duplicate key", func(i *store.IdeaRecord) { i.Key = good.Key })
	bad("other content", func(i *store.IdeaRecord) { i.SourceContent = ctOID(t, 2) })
	is, _, err := f.Reader.Ideas(t.Context(), dsDefault, store.IdeaFilter{}, store.Page{Limit: 10})
	NoErr(t, err, "Ideas")
	if len(is) != 1 || is[0].Key != "idea:a" {
		t.Fatalf("ideas after rejects = %d", len(is))
	}
	err = f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 77), slices.Values([]store.IdeaRecord{good}))
	})
	IsErr(t, err, store.ErrNotFound, "unknown content")
	// Effective: no key and a duplicate key are rejected; an error in fn writes nothing.
	for name, rows := range map[string][]store.EffectiveDecision{
		"no key":    {{EffectiveBasis: engine.Observed, Status: store.DecisionAccepted}},
		"duplicate": {{Key: "k", EffectiveBasis: engine.Observed, Status: store.DecisionAccepted}, {Key: "k", EffectiveBasis: engine.Judged, Status: store.DecisionAccepted}},
		"status":    {{Key: "k", EffectiveBasis: engine.Observed, Status: "maybe"}},
	} {
		err := f.Writer.Update(t.Context(), func(tx store.DecisionTx) error { return tx.ReplaceEffective(slices.Values(rows)) })
		if err == nil {
			t.Errorf("effective %s accepted", name)
		}
	}
	eff, _, err := f.Reader.Effective(t.Context(), store.Page{Limit: 10})
	NoErr(t, err, "Effective")
	if len(eff) != 0 {
		t.Fatalf("effective after rejects = %d", len(eff))
	}
	errBoom := fmt.Errorf("boom")
	err = f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		NoErr(t, tx.ReplaceDecisionsForContent(ctOID(t, 1), slices.Values([]store.DecisionRecord{dsDecision(t, "adr:0001", 1, store.DecisionAccepted)})), "record")
		return errBoom
	})
	if err == nil {
		t.Fatal("fn error swallowed")
	}
	dsWantKeys(t, "after fn error", dsVisible(t, f, dsDefault, store.DecisionFilter{}))
}

func dsDeterminism(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	ds := []store.DecisionRecord{
		dsDecision(t, "adr:0003", 1, store.DecisionAccepted), dsDecision(t, "adr:0001", 1, store.DecisionRejected),
		dsDecision(t, "adr:0002", 1, store.DecisionDeferred),
	}
	dsReplace(t, f, 1, ds...)
	a := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	dsWantKeys(t, "sorted regardless of write order", a, "adr:0001", "adr:0002", "adr:0003")
	slices.Reverse(ds)
	dsReplace(t, f, 1, ds...)
	b := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	dsWantKeys(t, "after reordered rewrite", b, "adr:0001", "adr:0002", "adr:0003")
	for i := range a {
		if a[i].Status != b[i].Status || a[i].Title != b[i].Title {
			t.Fatalf("row %s differs after rewrite", a[i].Key)
		}
	}
	p1, err := f.Reader.PriorCorpus(t.Context(), dsDefault)
	NoErr(t, err, "PriorCorpus 1")
	p2, err := f.Reader.PriorCorpus(t.Context(), dsDefault)
	NoErr(t, err, "PriorCorpus 2")
	dsWantKeys(t, "corpus", p1.Decisions, "adr:0001", "adr:0002")
	dsWantKeys(t, "corpus again", p2.Decisions, "adr:0001", "adr:0002")
	// Filter combos: status AND subsystem, kinds OR.
	x := dsDecision(t, "adr:0004", 1, store.DecisionAccepted)
	x.Subsystem, x.SourceKind = "ui", store.SourceDocSection
	dsReplace(t, f, 1, append(ds, x)...)
	dsWantKeys(t, "status and subsystem", dsVisible(t, f, dsDefault, store.DecisionFilter{Statuses: []store.DecisionStatus{store.DecisionAccepted}, Subsystem: "ui"}), "adr:0004")
	dsWantKeys(t, "kinds or", dsVisible(t, f, dsDefault, store.DecisionFilter{Kinds: []store.DecisionSourceKind{store.SourceDocSection, store.SourceCodeComment}}), "adr:0004")
	dsWantKeys(t, "no match", dsVisible(t, f, dsDefault, store.DecisionFilter{Statuses: []store.DecisionStatus{store.DecisionReverted}}))
}

func dsUnknownSnapshot(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	none := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	_, _, err := f.Reader.Visible(t.Context(), none, store.DecisionFilter{}, store.Page{Limit: 5})
	IsErr(t, err, store.ErrNotFound, "Visible")
	_, err = f.Reader.Decision(t.Context(), none, "adr:0001")
	IsErr(t, err, store.ErrNotFound, "Decision")
	_, _, err = f.Reader.Ideas(t.Context(), none, store.IdeaFilter{}, store.Page{Limit: 5})
	IsErr(t, err, store.ErrNotFound, "Ideas")
	// An empty store: lists are empty, not errors.
	got, next, err := f.Reader.Visible(t.Context(), dsDefault, store.DecisionFilter{}, store.Page{Limit: 5})
	NoErr(t, err, "Visible empty")
	if len(got) != 0 || next != "" {
		t.Fatalf("empty store returned %d rows, cursor %q", len(got), next)
	}
}

// dsSetSystems (pp-05, pp-06): SetDecisionSystems and SetIdeaSystems change the system of every row of a key and
// nothing else; "" clears it; a key without a row is ignored; an empty key is refused.
func dsSetSystems(t *testing.T, f *DecisionFixture) {
	dsSetup(t, f)
	d := DocumentFixture{Writer: f.Docs, Contents: f.Contents, Index: f.Index}
	a, c := dcDoc(t, 1), dcDoc(t, 3)
	dcPutSnap(t, &d, dsDefault, dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &c, 3, store.FileClean))
	dsReplace(t, f, 1, dsDecision(t, "adr:0001", 1, store.DecisionAccepted))
	dsReplace(t, f, 3, dsDecision(t, "adr:0001", 3, store.DecisionAccepted), dsDecision(t, "adr:0002", 3, store.DecisionAccepted))
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.ReplaceIdeasForContent(ctOID(t, 1), slices.Values([]store.IdeaRecord{dsIdea(t, "idea:a", 1, store.IdeaRejected)}))
	}), "ideas")

	before := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return errors.Join(
			tx.SetDecisionSystems([]store.DecisionSystem{{Key: "adr:0001", System: "billing"}, {Key: "adr:0002", System: ""}, {Key: "adr:ghost", System: "x"}}),
			tx.SetIdeaSystems([]store.DecisionSystem{{Key: "idea:a", System: "auth"}}))
	}), "set systems")
	after := dsVisible(t, f, dsDefault, store.DecisionFilter{})
	if len(after) != len(before) {
		t.Fatalf("rows %d, want %d", len(after), len(before))
	}
	for i := range after {
		want := map[string]string{"adr:0001": "billing", "adr:0002": ""}[after[i].Key]
		if after[i].Subsystem != want {
			t.Errorf("%s (content %s): system %q, want %q (every row of the key)", after[i].Key, after[i].SourceContent, after[i].Subsystem, want)
		}
		b := before[i]
		b.Subsystem = after[i].Subsystem
		if !reflect.DeepEqual(b, after[i]) {
			t.Errorf("%s: something besides the system changed:\n before %+v\n after  %+v", after[i].Key, before[i], after[i])
		}
	}
	got := dsVisible(t, f, dsDefault, store.DecisionFilter{Subsystem: "billing"})
	if len(got) != 2 {
		t.Errorf("filter by the new system found %d rows, want 2", len(got))
	}
	is, _, err := f.Reader.Ideas(t.Context(), dsDefault, store.IdeaFilter{Subsystem: "auth"}, store.Page{Limit: 10})
	NoErr(t, err, "Ideas")
	if len(is) != 1 || is[0].Key != "idea:a" {
		t.Errorf("ideas by system: %+v", is)
	}

	// Setting the same value again, and clearing, both work; an empty key is refused and writes nothing.
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.SetDecisionSystems([]store.DecisionSystem{{Key: "adr:0001", System: "billing"}, {Key: "adr:0001", System: ""}})
	}), "clear")
	for _, d := range dsVisible(t, f, dsDefault, store.DecisionFilter{}) {
		if d.Subsystem != "" {
			t.Errorf("%s still in %q after the clear", d.Key, d.Subsystem)
		}
	}
	err = f.Writer.Update(t.Context(), func(tx store.DecisionTx) error {
		return tx.SetDecisionSystems([]store.DecisionSystem{{Key: "adr:0001", System: "x"}, {Key: "", System: "y"}})
	})
	if err == nil {
		t.Error("an empty decision key was accepted")
	}
	for _, d := range dsVisible(t, f, dsDefault, store.DecisionFilter{}) {
		if d.Subsystem != "" {
			t.Errorf("a refused update changed %s to %q", d.Key, d.Subsystem)
		}
	}
}
