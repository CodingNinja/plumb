package derivetest_test

import (
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func TestSeedWritesThroughTheM3bWriters(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{
			Path: "docs/a.md", Title: "Alpha", Sections: []derivetest.SectionSpec{{Heading: "One", Level: 1}, {Heading: "Two", Level: 2}},
			Links: []derivetest.LinkSpec{{Target: "b.md", Section: 2}},
		},
		derivetest.DocSpec{Path: "docs/b.md", Intent: "plan"},
	)
	// A second Seed call keeps the first call's documents.
	more := h.Seed(derivetest.DocSpec{Path: "docs/c.md"})
	if len(docs) != 2 || len(more) != 3 || len(h.DocUIDs()) != 3 {
		t.Fatalf("seeded %d, then %d documents", len(docs), len(more))
	}
	snap, _, err := h.Documents.SnapshotDocuments(t.Context(), h.Key, store.Page{})
	storetest.NoErr(t, err, "SnapshotDocuments")
	if len(snap) != 3 {
		t.Fatalf("snapshot documents = %d, want 3", len(snap))
	}
	secs, _, err := h.Contents.Sections(t.Context(), docs[0].Content, store.Page{})
	storetest.NoErr(t, err, "Sections")
	if len(secs) != 3 || secs[2].ParentOrdinal != 1 || secs[2].Heading != "Two" {
		t.Errorf("sections = %+v, want root, One, Two under One", secs)
	}
	links, _, err := h.Contents.Links(t.Context(), docs[0].Content, store.Page{})
	storetest.NoErr(t, err, "Links")
	if len(links) != 1 || links[0].TargetPath != "b.md" || links[0].SectionOrdinal != 2 {
		t.Errorf("links = %+v", links)
	}
	revs, _, err := h.Documents.Revisions(t.Context(), docs[0].UID, store.Page{})
	storetest.NoErr(t, err, "Revisions")
	if len(revs) != 1 {
		t.Errorf("revisions = %d, want 1", len(revs))
	}
	for i := range snap {
		if got, want := snap[i].Intent == "plan", snap[i].Path.String() == "docs/b.md"; got != want {
			t.Errorf("%s: intent %q", snap[i].Path, snap[i].Intent)
		}
	}
}

func TestSeedCommitAndResolutions(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	c := storetest.IdxCommit(t, 2, 2)
	h.SeedCommit(&c)
	files, _, err := h.Index.CommitFiles(t.Context(), c.Commit.OID, store.Page{})
	storetest.NoErr(t, err, "CommitFiles")
	if len(files) != 2 {
		t.Errorf("commit files = %d, want 2", len(files))
	}
	docs := h.Seed(derivetest.DocSpec{Path: "docs/a.md", Links: []derivetest.LinkSpec{{Target: "b.md"}}}, derivetest.DocSpec{Path: "docs/b.md"})
	target, _ := core.ParseRepoPath("docs/b.md")
	h.SeedResolutions(docs[0].Content, store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkOK, TargetDoc: docs[1].UID, TargetFile: target})
	res, _, err := h.Links.Resolutions(t.Context(), h.Key, store.Page{})
	storetest.NoErr(t, err, "Resolutions")
	if len(res) != 1 || res[0].TargetDoc != docs[1].UID {
		t.Errorf("resolutions = %+v", res)
	}
}

func TestEnvLayers(t *testing.T) {
	rows := &ledgerview.Rows{}
	h := derivetest.New(t, derivetest.Options{Ledger: rows})
	l1 := h.Env(engine.L1)
	if l1.L2 != nil || l1.Graph == nil || l1.Scores == nil || l1.Findings == nil || l1.Files == nil || l1.IndexDB == nil || l1.Key != h.Key {
		t.Errorf("L1 env incomplete or has an L2 part: %+v", l1)
	}
	l2 := h.Env(engine.L2)
	if l2.L2 == nil || l2.L2.Context.AsOf != storetest.Epoch.UnixMilli() || l2.L2.Context.LedgerHash != h.Ledger.Hash() || l2.L2.Ledger != h.Ledger {
		t.Errorf("L2 env = %+v", l2.L2)
	}
	if h.Ledger.Hash() != ledgerview.EmptyHash {
		t.Errorf("empty ledger hash = %s, want %s", h.Ledger.Hash(), ledgerview.EmptyHash)
	}
}

func TestCandidateSinkCapturesAndChecksOwnership(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	mine, other := engine.MustRuleID("links@1"), engine.MustRuleID("dups@1")
	spec := engine.Spec{Name: "links", Version: 1, Layer: engine.L2, Rules: []engine.RuleID{mine}}
	env := h.EnvFor(&spec)
	storetest.NoErr(t, env.Candidates.Emit(engine.Candidate{Rule: mine, SubjectKey: "a"}), "Emit owned")
	if err := env.Candidates.Emit(engine.Candidate{Rule: other}); err == nil {
		t.Error("Emit of a rule the spec does not own succeeded")
	}
	storetest.NoErr(t, h.Env(engine.L2).Candidates.Emit(engine.Candidate{Rule: other, SubjectKey: "b"}), "Emit via Env")
	got := h.Candidates()
	if len(got) != 2 || got[0].SubjectKey != "a" || got[1].SubjectKey != "b" {
		t.Errorf("Candidates = %+v, want a then b in emission order", got)
	}
	if len(env.Candidates.All()) != 2 {
		t.Errorf("All = %d candidates, want the same 2", len(env.Candidates.All()))
	}
}

func TestExtractorIsCanned(t *testing.T) {
	out := adapter.Output{}
	out.Content.Title = "Canned"
	h := derivetest.New(t, derivetest.Options{
		Extracted: map[string]adapter.Output{"docs/x.md": out}, Bytes: map[string][]byte{"docs/x.md": []byte("x")},
	})
	docs := h.Seed(derivetest.DocSpec{Path: "docs/seeded.md", Body: "# S\n"})
	ex := h.Env(engine.L1).Extractor
	x, _ := core.ParseRepoPath("docs/x.md")
	o, av, err := ex.Output(t.Context(), docs[0].Content, x)
	storetest.NoErr(t, err, "Output")
	if av != repo.Present || o.Content.Title != "Canned" {
		t.Errorf("Output = %q, %s", o.Content.Title, av)
	}
	b, av, err := ex.Bytes(t.Context(), docs[0].Content, docs[0].Path)
	storetest.NoErr(t, err, "Bytes")
	if av != repo.Present || string(b) != "# S\n" {
		t.Errorf("seeded bytes = %q, %s", b, av)
	}
	missing, _ := core.ParseRepoPath("docs/missing.md")
	if _, av, err = ex.Bytes(t.Context(), docs[0].Content, missing); err != nil || av != repo.BlobUnavailable {
		t.Errorf("unknown path = %s, %v; want blob_unavailable", av, err)
	}
	if outs, bytes := h.Extractor.Calls(); outs != 1 || bytes != 2 {
		t.Errorf("Calls = %d outputs, %d bytes; want 1, 2", outs, bytes)
	}
}
