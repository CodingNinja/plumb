package derive_test

import (
	"reflect"
	"strings"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	mdadapter "plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func TestClaimsSpecValidates(t *testing.T) {
	specs := []engine.Spec{namedEngine(t, "claims").Spec(), writerOf("intent", engine.L1, "snapshot_documents.intent")}
	ordered, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if ordered[0].Name != "intent" {
		t.Errorf("run order = %v", ordered)
	}
}

type claimsDoc struct {
	path, intent, body, lang string
}

type claimsFixture struct {
	h    *derivetest.Harness
	docs map[string]derivetest.SeededDoc
	cs   *recindex.Claims
}

func newClaimsFixture(t *testing.T, docs ...claimsDoc) *claimsFixture {
	t.Helper()
	out := map[string]adapter.Output{}
	for _, d := range docs {
		p, err := core.ParseRepoPath(d.path)
		storetest.NoErr(t, err, "path")
		o, err := mdadapter.Adapter{}.Extract(t.Context(), adapter.Input{Path: p, Bytes: []byte(d.body)})
		storetest.NoErr(t, err, "Extract "+d.path)
		if d.lang != "" {
			o.Content.Language = d.lang
		}
		out[d.path] = o
	}
	h := derivetest.New(t, derivetest.Options{Extracted: out})
	specs := make([]derivetest.DocSpec, 0, len(docs))
	for _, d := range docs {
		specs = append(specs, derivetest.DocSpec{Path: d.path, Body: d.body, Intent: d.intent})
	}
	seeded := h.Seed(specs...)
	f := &claimsFixture{h: h, docs: map[string]derivetest.SeededDoc{}}
	for _, s := range seeded {
		f.docs[s.Path.String()] = s
	}
	cs, err := recindex.NewClaims(h.Env(engine.L1).IndexDB, h.RepoID.String())
	storetest.NoErr(t, err, "NewClaims")
	f.cs = cs
	return f
}

func (f *claimsFixture) run(t *testing.T, dirty *derive.DirtySet) {
	t.Helper()
	e := namedEngine(t, "claims")
	env := f.h.Env(engine.L1)
	env.Dirty = dirty
	storetest.NoErr(t, e.Run(t.Context(), env), "Run claims")
}

func (f *claimsFixture) rows(t *testing.T, path string) []store.ClaimRecord {
	t.Helper()
	d := f.docs[path]
	rows, _, err := f.cs.ClaimsOfDoc(t.Context(), d.Content, d.UID, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "ClaimsOfDoc "+path)
	return rows
}

// labelNotes are session notes (not a claims intent) that make READ an adopted label: 3 + 3 occurrences in 2 docs.
var labelNotes = []claimsDoc{
	{path: "notes/n1.md", intent: "session_notes", body: "# N1\n\n- [READ] one.\n- [READ] two.\n- [READ] three.\n"},
	{path: "notes/n2.md", intent: "session_notes", body: "# N2\n\n- [READ] four.\n- [READ] five.\n- [READ] six.\n"},
}

func TestClaimsRowsVocabAndLanguages(t *testing.T) {
	docs := append([]claimsDoc{
		{path: "docs/can.md", intent: "specification", body: "# CAN\n\nThe `0x1F0` frame broadcasts at 10 Hz.\n\n- [READ] The gateway probably runs `gw-2`.\n"},
		{path: "docs/de.md", intent: "architecture", lang: "de", body: "# DE\n\nDer Rahmen `0x1F0` sendet mit 10 Hz.\n"},
		{path: "docs/plan.md", intent: "meeting_notes", body: "# Plan\n\nThe `0x1F0` frame broadcasts at 10 Hz.\n"},
	}, labelNotes...)
	f := newClaimsFixture(t, docs...)
	f.run(t, nil)

	rows := f.rows(t, "docs/can.md")
	if len(rows) != 2 {
		t.Fatalf("can.md rows = %+v", rows)
	}
	var gw *store.ClaimRecord
	for i := range rows {
		if strings.Contains(rows[i].Text, "gw-2") {
			gw = &rows[i]
		}
	}
	if gw == nil || gw.Assertion != store.AssertionAsserted || gw.Source != store.SourceRepoVocabulary || gw.EpistemicLabel != "READ" {
		t.Errorf("READ-labelled hedged claim = %+v, want asserted by the repo vocabulary", gw)
	}
	if gw != nil && (gw.Subject != "the gateway" || gw.Predicate != "runs" || gw.PatternKey == "") {
		t.Errorf("SPO = %q|%q|%q %q", gw.Subject, gw.Predicate, gw.Object, gw.PatternKey)
	}
	if got := f.rows(t, "docs/de.md"); len(got) != 0 {
		t.Errorf("German doc has claims: %+v", got)
	}
	if got := f.rows(t, "docs/plan.md"); len(got) != 0 {
		t.Errorf("plan (not a claims intent) has claims: %+v", got)
	}

	vocab, _, err := f.cs.Vocab(t.Context(), f.h.RepoID, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Vocab")
	if len(vocab) != 1 || vocab[0].Label != "READ" || !vocab[0].Adopted || vocab[0].Occurrences != 7 || vocab[0].DocCount != 3 {
		t.Errorf("vocab = %+v", vocab)
	}

	// Determinism: a second full run writes the same rows.
	f.run(t, nil)
	if again := f.rows(t, "docs/can.md"); !reflect.DeepEqual(again, rows) {
		t.Errorf("second run differs:\n%+v\n%+v", again, rows)
	}
}

func TestClaimsDirtySetAndRelabel(t *testing.T) {
	docs := []claimsDoc{
		{path: "docs/a.md", intent: "architecture", body: "# A\n\n[READ] The bus probably uses `can0`.\n"},
		{path: "docs/b.md", intent: "architecture", body: "# B\n\nThe loader uses `boot2`.\n"},
		labelNotes[0],
	}
	f := newClaimsFixture(t, docs...)
	f.run(t, nil)
	if r := f.rows(t, "docs/a.md"); len(r) != 1 || r[0].Assertion != store.AssertionHedged || r[0].Source != store.SourceLexicon {
		t.Fatalf("READ not adopted yet (4 in 2 docs): %+v", r)
	}

	// Only b is dirty and nothing about labels changed: only b is re-extracted.
	before, _ := f.h.Extractor.Calls()
	f.run(t, derive.NewDirtySet([]core.DocUID{f.docs["docs/b.md"].UID}, nil))
	after, _ := f.h.Extractor.Calls()
	if after-before != 1 {
		t.Errorf("incremental run extracted %d documents, want 1", after-before)
	}

	// A new note makes READ adopted: only the note is dirty, but a carries the label, so it is re-derived.
	n2 := labelNotes[1]
	for _, d := range f.h.Seed(derivetest.DocSpec{Path: n2.path, Body: n2.body, Intent: n2.intent}) {
		f.docs[d.Path.String()] = d
	}
	f.run(t, derive.NewDirtySet([]core.DocUID{f.docs[n2.path].UID}, nil))
	if r := f.rows(t, "docs/a.md"); len(r) != 1 || r[0].Assertion != store.AssertionAsserted || r[0].Source != store.SourceRepoVocabulary {
		t.Fatalf("READ adopted: %+v", r)
	}
}
