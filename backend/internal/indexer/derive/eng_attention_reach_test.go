package derive_test

import (
	"encoding/json/v2"
	"iter"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

// pp-11: the attention engine counts the documents that link to each document (links@1) and whether a root
// document (README) links to it, and stores the resulting reach in the item payload.
//
//	README.md -> docs/a.md, docs/b.md
//	docs/b.md -> docs/a.md
//	docs/c.md (nothing links here)
func TestAttentionEngineStoresReachFromLinks(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "README.md", Intent: "guide_setup", Body: "# Home\n", Links: []derivetest.LinkSpec{{Target: "docs/a.md"}, {Target: "docs/b.md"}}},
		derivetest.DocSpec{Path: "docs/a.md", Intent: "guide_setup", Body: "# A\n"},
		derivetest.DocSpec{Path: "docs/b.md", Intent: "guide_setup", Body: "# B\n", Links: []derivetest.LinkSpec{{Target: "a.md"}}},
		derivetest.DocSpec{Path: "docs/c.md", Intent: "guide_setup", Body: "# C\n"},
	)
	ok := func(target derivetest.SeededDoc) store.LinkResolution {
		return store.LinkResolution{Status: store.LinkOK, TargetDoc: target.UID, TargetFile: target.Path}
	}
	r0, r1 := ok(docs[1]), ok(docs[2])
	r0.Link, r1.Link = store.LinkKey{Ordinal: 0}, store.LinkKey{Ordinal: 1}
	h.SeedResolutions(docs[0].Content, r0, r1)
	r2 := ok(docs[1])
	r2.Link = store.LinkKey{Ordinal: 0}
	h.SeedResolutions(docs[2].Content, r2)
	storetest.NoErr(t, refsEngine(t).Run(t.Context(), h.EnvFor(ptr(refsEngine(t).Spec()))), "refs")

	items := attentionItems(t, h)
	reach := map[string]int{}
	for _, d := range docs {
		it, found := items["newdoc:"+d.UID.String()+"@"+d.Content.String()]
		if !found {
			t.Fatalf("no new-document item for %s: %v", d.Path, attentionKeys(items))
		}
		var p struct {
			Reach int `json:"reach"`
		}
		storetest.NoErr(t, json.Unmarshal([]byte(it.Payload), &p), "payload")
		reach[d.Path.String()] = p.Reach
	}
	want := map[string]int{
		// a: README and b link here (2 inbound = 1+8*log2(3) = 14) and README is a root (+25)
		"docs/a.md": attention.Reach(&attention.Doc{Inbound: 2, RootLinked: true}),
		// b: README links here (1 inbound = 9) and it is root-linked (+25)
		"docs/b.md": attention.Reach(&attention.Doc{Inbound: 1, RootLinked: true}),
		// README and c: nothing links to them
		"README.md": attention.ReachBase, "docs/c.md": attention.ReachBase,
	}
	if want["docs/a.md"] != 39 || want["docs/b.md"] != 34 {
		t.Fatalf("the formula changed: %v (update decisions/pp-11-reach.md too)", want)
	}
	for path, w := range want {
		if reach[path] != w {
			t.Errorf("reach of %s = %d, want %d", path, reach[path], w)
		}
	}
	if reach["docs/a.md"] <= reach["docs/c.md"] {
		t.Error("a document others depend on must rank above one nothing depends on")
	}
}

// The attention engine's version moved with the payload (pp-11, dw-02): old indexes must re-derive.
func TestAttentionEngineVersionCoversReach(t *testing.T) {
	if v := attentionEngineOf(t).Spec().Version; v < 2 {
		t.Errorf("attention engine version %d: reach in the payload needs version 2 or later", v)
	}
}

// dw-02 rule B: a hit of a watch Plumb suggested never becomes a Today item; a hit of a watch the person added does.
func TestAttentionKeepsSuggestedWatchHitsOutOfToday(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "docs/setup.md", Intent: "guide_setup", Body: "# Setup\n\nnpm install ioredis\n"})
	// The document was seen, so only findings can be items.
	setLedger(t, h, &ledgerview.Rows{InboxMarks: []ledgerview.InboxMark{
		{ActorID: "me", DocID: docs[0].UID.String(), SeenContentOID: docs[0].Content.String(), At: 1},
	}})
	cands, err := tripwires.Candidates([]tripwires.Hit{
		{TripwireID: "w_suggested", DecisionKey: "adr:1", Kind: "package", Pattern: "ioredis", Source: tripwires.SourceDoc,
			Path: "docs/setup.md", ContentOID: docs[0].Content.String(), Line: 3, Suggested: true},
		{TripwireID: "w_mine", DecisionKey: "adr:2", Kind: "package", Pattern: "ioredis", Source: tripwires.SourceDoc,
			Path: "docs/setup.md", ContentOID: docs[0].Content.String(), Line: 3},
	})
	storetest.NoErr(t, err, "Candidates")
	for _, c := range cands {
		storetest.NoErr(t, h.Sink.Emit(c), "emit")
	}
	runFindings(t, h)
	if n := len(allFindings(t, h)); n != 2 {
		t.Fatalf("%d findings, want both hits kept as findings (they stay on the decision page)", n)
	}
	items := attentionItems(t, h)
	if len(items) != 1 {
		t.Fatalf("Today items = %v, want only the person's own watch", attentionKeys(items))
	}
	// Which one survived: the finding whose subject is the person's decision.
	for _, r := range allFindings(t, h) {
		_, listed := items["finding:"+r.Fingerprint]
		if listed != (r.Subject.ID == "adr:2") {
			t.Errorf("finding of %s: listed in Today = %v", r.Subject.ID, listed)
		}
	}
}

// dg-01: a document of a system that other systems depend on (from the stored system graph, whatever the kind of the
// edge) and a document the stored briefing names both reach further.
//
//	system billing: docs/billing.md; system auth: docs/auth.md (auth depends on billing, and reports/web too)
//	the briefing names docs/read-first.md
func TestAttentionEngineReachFromSystemsAndBriefing(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/billing.md", Intent: "guide_setup", Body: "# Billing\n"},
		derivetest.DocSpec{Path: "docs/auth.md", Intent: "guide_setup", Body: "# Auth\n"},
		derivetest.DocSpec{Path: "docs/read-first.md", Intent: "guide_setup", Body: "# Start\n"},
		derivetest.DocSpec{Path: "docs/plain.md", Intent: "guide_setup", Body: "# Plain\n"},
	)
	x, err := h.Files.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	sw, err := recindex.NewSubsystems(x.DB(), h.RepoID.String())
	storetest.NoErr(t, err, "NewSubsystems")
	sys := func(key string) store.SubsystemRecord {
		return store.SubsystemRecord{
			Key: key, Title: key, TitleBasis: store.TitlePath, Kind: store.SubsystemDirectory,
			Status: store.SubsystemImplemented, Coverage: store.CoverageDocumented, RootPaths: []string{key},
			Derivation: store.Derivation{Rule: "test", Reasons: []string{"test"}},
		}
	}
	member := func(owner string, d derivetest.SeededDoc) store.MemberRecord {
		return store.MemberRecord{
			Owner: store.OwnerRef{Kind: store.OwnerSubsystem, Key: owner}, MemberKind: store.MemberDoc,
			MemberID: d.UID.String(), Weight: 1, Tier: engine.Direct.String(), Reason: "test",
		}
	}
	storetest.NoErr(t, sw.Update(t.Context(), func(tx store.SubsystemTx) error {
		return tx.ReplaceSubsystems(h.Key,
			slices.Values([]store.SubsystemRecord{sys("billing"), sys("auth"), sys("reports"), sys("web")}),
			slices.Values([]store.MemberRecord{member("billing", docs[0]), member("auth", docs[1])}))
	}), "ReplaceSubsystems")

	views, err := recindex.NewViews(x.DB(), h.RepoID.String())
	storetest.NoErr(t, err, "NewViews")
	// Three systems depend on billing; two of the edges are of another kind and one pair has two edges.
	graph := `{"edges":[{"from":"auth","to":"billing","kind":"links"},{"from":"auth","to":"billing","kind":"imports"},` +
		`{"from":"reports","to":"billing"},{"from":"web","to":"billing","kind":"imports"},{"from":"billing","to":"billing"}],"more":0}`
	brief := `{"read_first":["docs/read-first.md"],"most_linked":["docs/plain.md"],"agent_files":[],"systems":[]}`
	storetest.NoErr(t, views.Update(t.Context(), func(tx store.ViewTx) error {
		if err := tx.ReplaceSystemGraphs(h.Key, iter.Seq[store.SystemGraphRecord](slices.Values([]store.SystemGraphRecord{
			{Graph: []byte(graph), DecisionCounts: []byte("{}")},
		}))); err != nil {
			return err
		}
		return tx.ReplaceBriefings(h.Key, slices.Values([]store.BriefingRecord{{Stage: store.BriefingDeterministic, JSON: []byte(brief)}}))
	}), "seed graph and briefing")

	items := attentionItems(t, h)
	reach := map[string]int{}
	for _, d := range docs {
		it, found := items["newdoc:"+d.UID.String()+"@"+d.Content.String()]
		if !found {
			t.Fatalf("no new-document item for %s: %v", d.Path, attentionKeys(items))
		}
		var p struct {
			Reach int `json:"reach"`
		}
		storetest.NoErr(t, json.Unmarshal([]byte(it.Payload), &p), "payload")
		reach[d.Path.String()] = p.Reach
	}
	want := map[string]int{
		"docs/billing.md":    attention.Reach(&attention.Doc{SystemDependents: 3}), // auth, reports, web (auth once)
		"docs/auth.md":       attention.ReachBase,                                  // nothing depends on auth
		"docs/read-first.md": attention.Reach(&attention.Doc{InBriefing: true}),
		"docs/plain.md":      attention.ReachBase, // the most-linked list does not count (inbound links already do)
	}
	for path, w := range want {
		if reach[path] != w {
			t.Errorf("reach of %s = %d, want %d", path, reach[path], w)
		}
	}
	if want["docs/billing.md"] <= attention.ReachBase || want["docs/read-first.md"] <= attention.ReachBase {
		t.Fatalf("the terms add nothing: %v", want)
	}
}
