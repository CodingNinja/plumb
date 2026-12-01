package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// DirectiveFixture is one backend's directive store over one repository's index.
type DirectiveFixture struct {
	Writer store.DirectiveWriter
	Reader store.DirectiveReader
	// Documents and Contents write the documents and contents that directives and snapshots refer to.
	Documents store.DocumentWriter
	Contents  store.ContentWriter
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
}

// docs returns the document fixture over the same stores, to reuse the document suite's builders.
func (f *DirectiveFixture) docs() *DocumentFixture {
	return &DocumentFixture{Writer: f.Documents, Contents: f.Contents, Index: f.Index}
}

// RunDirectiveStore runs the store.DirectiveWriter and store.DirectiveReader contract against fresh fixtures from open.
func RunDirectiveStore(t *testing.T, open func(t *testing.T) DirectiveFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *DirectiveFixture)
	}{
		{"RoundTrip", dvRoundTrip},
		{"ReplaceIsolationPerContentAndDoc", dvIsolation},
		{"SnapshotReadsAndFilters", dvSnapshotReads},
		{"PagedWithTies", dvPaged},
		{"StacksRoundTrip", dvStacks},
		{"StacksFiltersAndPaging", dvStackFilters},
		{"FeedRows", dvFeed},
		{"RolledBackUnitLeavesNoFeedRow", dvRollback},
		{"InvalidInput", dvInvalid},
		{"NotFound", dvNotFound},
		{"NoRowIDsInExportedTypes", dvNoRowIDs},
		{"Bounds", dvBounds},
		{"DeterministicAnyOrder", dvDeterministic},
		{"ReplaceSemantics", dvReplaceSemantics},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			df := fx.docs()
			dcSetup(t, df, 3)
			dcContent(t, df, 1, 2, 3)
			docs := []store.DocumentRecord{dcDoc(t, 1), dcDoc(t, 2), dcDoc(t, 3)}
			dcPutDocs(t, df, docs...)
			dcPutSnap(t, df, gtDefault, dcSnapDoc(t, &docs[0], 1, store.FileClean), dcSnapDoc(t, &docs[1], 2, store.FileClean))
			dcPutSnap(t, df, gtFeature, dcSnapDoc(t, &docs[0], 1, store.FileClean), dcSnapDoc(t, &docs[2], 3, store.FileClean))
			c.run(t, &fx)
		})
	}
}

func dvDoc(t *testing.T, n int) core.DocUID {
	t.Helper()
	d := dcDoc(t, n)
	return d.UID
}

// dvRecord is a directive with every field set.
func dvRecord(key string, line int, agents ...string) store.DirectiveRecord {
	if len(agents) == 0 {
		agents = []string{store.AnyAgent}
	}
	return store.DirectiveRecord{
		Key: key, Text: "Always run " + key, Line: line, Modality: store.ModalityMust, Subject: "tests",
		SubjectTokens: []string{"go", "make"}, ScopeGlob: "backend/**", Agents: agents, IsAbsolute: true, Origin: "agent",
		OriginTime: Epoch.Add(time.Hour), RuleID: "directives@1",
	}
}

func dvPut(t *testing.T, f *DirectiveFixture, n int, doc int, recs ...store.DirectiveRecord) {
	t.Helper()
	NoErr(t, dvPutErr(t, f, n, doc, recs...), "ReplaceDocDirectives")
}

func dvPutErr(t *testing.T, f *DirectiveFixture, n int, doc int, recs ...store.DirectiveRecord) error {
	return f.Writer.Update(t.Context(), func(tx store.DirectiveTx) error {
		return tx.ReplaceDocDirectives(ctOID(t, n), dvDoc(t, doc), slices.Values(recs))
	})
}

func dvOfDoc(t *testing.T, f *DirectiveFixture, n, doc, limit int) []store.DirectiveRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.DirectiveRecord, store.Cursor, error) {
		return f.Reader.DirectivesOfDoc(t.Context(), ctOID(t, n), dvDoc(t, doc), p)
	})
}

func dvIn(t *testing.T, f *DirectiveFixture, key store.SnapshotKey, flt store.DirectiveFilter, limit int) []store.DirectiveRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.DirectiveRecord, store.Cursor, error) {
		return f.Reader.Directives(t.Context(), key, flt, p)
	})
}

// want fills in what the store adds on read.
func dvWant(t *testing.T, n, doc int, r store.DirectiveRecord) store.DirectiveRecord { //nolint:gocritic // hugeParam: a test builder.
	r.ContentOID, r.Doc = ctOID(t, n), dvDoc(t, doc)
	return r
}

func dvRoundTrip(t *testing.T, f *DirectiveFixture) {
	a, b := dvRecord("k-b", 9, "claude-code", "cursor"), dvRecord("k-a", 3)
	b.OriginCommit = IdxOID(t, 1)
	min := store.DirectiveRecord{Key: "k-min", Text: "Prefer small PRs", Line: 20, Modality: store.ModalityPrefer,
		SubjectTokens: []string{}, Agents: []string{store.AnyAgent}, RuleID: "directives@1"}
	dvPut(t, f, 1, 1, a, b, min)
	got := dvOfDoc(t, f, 1, 1, 10)
	want := []store.DirectiveRecord{dvWant(t, 1, 1, b), dvWant(t, 1, 1, a), dvWant(t, 1, 1, min)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip differs:\n got %+v\nwant %+v", got, want)
	}
	// No agents on write means every agent.
	noAgents := dvRecord("k-none", 1)
	noAgents.Agents = nil
	dvPut(t, f, 1, 1, noAgents)
	if got := dvOfDoc(t, f, 1, 1, 10); len(got) != 1 || !slices.Equal(got[0].Agents, []string{store.AnyAgent}) {
		t.Fatalf("no agents read back as %+v", got)
	}
	dvPut(t, f, 1, 1, a, b, min)
	again := dvOfDoc(t, f, 1, 1, 10)
	if !reflect.DeepEqual(again, want) {
		t.Fatalf("an idempotent replace changed the rows: %+v", again)
	}
	dvPut(t, f, 1, 1)
	if n := len(dvOfDoc(t, f, 1, 1, 10)); n != 0 {
		t.Fatalf("%d directives after an empty replace", n)
	}
}

func dvIsolation(t *testing.T, f *DirectiveFixture) {
	dvPut(t, f, 1, 1, dvRecord("a", 1), dvRecord("b", 2))
	dvPut(t, f, 1, 2, dvRecord("c", 1)) // the same content under another document
	dvPut(t, f, 2, 1, dvRecord("d", 1)) // the same document over another content
	dvPut(t, f, 1, 1, dvRecord("e", 5))
	if got := dvOfDoc(t, f, 1, 1, 10); len(got) != 1 || got[0].Key != "e" {
		t.Fatalf("(c1, d1) after its replace = %+v", got)
	}
	if got := dvOfDoc(t, f, 1, 2, 10); len(got) != 1 || got[0].Key != "c" {
		t.Fatalf("(c1, d2) was disturbed: %+v", got)
	}
	if got := dvOfDoc(t, f, 2, 1, 10); len(got) != 1 || got[0].Key != "d" {
		t.Fatalf("(c2, d1) was disturbed: %+v", got)
	}
}

func dvSnapshotReads(t *testing.T, f *DirectiveFixture) {
	cc := dvRecord("cc", 1, "claude-code")
	cur := dvRecord("cur", 2, "cursor")
	all := dvRecord("all", 3)
	all.ScopeGlob = ""
	dvPut(t, f, 1, 1, cc, cur, all)
	dvPut(t, f, 2, 2, dvRecord("two", 1))
	dvPut(t, f, 3, 3, dvRecord("three", 1))
	dvPut(t, f, 1, 2, dvRecord("stale", 1)) // doc 2 does not hold content 1 in any snapshot
	keys := func(key store.SnapshotKey, flt store.DirectiveFilter) []string {
		var out []string
		for _, d := range dvIn(t, f, key, flt, 2) {
			out = append(out, d.Key)
		}
		return out
	}
	order := func(keys ...string) []string { return keys }
	if got := keys(gtDefault, store.DirectiveFilter{}); len(got) != 4 || !slices.Contains(got, "two") || slices.Contains(got, "three") || slices.Contains(got, "stale") {
		t.Fatalf("default snapshot directives = %v", got)
	}
	if got := keys(gtFeature, store.DirectiveFilter{}); len(got) != 4 || !slices.Contains(got, "three") || slices.Contains(got, "two") {
		t.Fatalf("feature snapshot directives = %v", got)
	}
	if got := keys(gtDefault, store.DirectiveFilter{Agent: "claude-code"}); !slices.Equal(slices.Sorted(slices.Values(got)), order("all", "cc", "two")) {
		t.Fatalf("claude-code directives = %v, want its own and the any-agent ones", got)
	}
	if got := keys(gtDefault, store.DirectiveFilter{Agent: "cursor"}); !slices.Equal(slices.Sorted(slices.Values(got)), order("all", "cur", "two")) {
		t.Fatalf("cursor directives = %v", got)
	}
	none, scope := "", "backend/**"
	if got := keys(gtDefault, store.DirectiveFilter{Scope: &none}); !slices.Equal(got, order("all")) {
		t.Fatalf("unscoped directives = %v", got)
	}
	if got := keys(gtDefault, store.DirectiveFilter{Scope: &scope, Agent: "cursor"}); !slices.Equal(slices.Sorted(slices.Values(got)), order("cur", "two")) {
		t.Fatalf("scoped cursor directives = %v", got)
	}
	other := "frontend/**"
	if got := keys(gtDefault, store.DirectiveFilter{Scope: &other}); len(got) != 0 {
		t.Fatalf("an unused scope matched %v", got)
	}
}

func dvPaged(t *testing.T, f *DirectiveFixture) {
	const n = 1200
	recs := make([]store.DirectiveRecord, 0, n)
	for i := range n {
		// Three directives share each line, so the line alone does not order them.
		recs = append(recs, dvRecord(fmt.Sprintf("key-%04d", i), i/3+1))
	}
	dvPut(t, f, 1, 1, recs...)
	got := dvOfDoc(t, f, 1, 1, 97)
	if len(got) != n {
		t.Fatalf("DirectivesOfDoc returned %d of %d", len(got), n)
	}
	for i := range got {
		if got[i].Key != recs[i].Key {
			t.Fatalf("row %d is %s, want %s", i, got[i].Key, recs[i].Key)
		}
	}
	if snap := dvIn(t, f, gtDefault, store.DirectiveFilter{}, 250); len(snap) != n {
		t.Fatalf("Directives returned %d of %d", len(snap), n)
	}
	// The default limit bounds a page, and a cursor of another list is refused.
	page, _, err := f.Reader.DirectivesOfDoc(t.Context(), ctOID(t, 1), dvDoc(t, 1), store.Page{})
	NoErr(t, err, "DirectivesOfDoc")
	if len(page) != store.DefaultLimit {
		t.Fatalf("default page has %d rows, want %d", len(page), store.DefaultLimit)
	}
	_, cur, err := f.Reader.DirectivesOfDoc(t.Context(), ctOID(t, 1), dvDoc(t, 1), store.Page{Limit: 5})
	NoErr(t, err, "DirectivesOfDoc")
	_, _, err = f.Reader.Directives(t.Context(), gtDefault, store.DirectiveFilter{}, store.Page{Cursor: cur})
	IsErr(t, err, store.ErrInvalidCursor, "a cursor of another list")
	_, _, err = f.Reader.Directives(t.Context(), gtDefault, store.DirectiveFilter{}, store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "a junk cursor")
}

func dvStack(agent, dir string, docs ...int) func(t *testing.T) store.StackRecord {
	return func(t *testing.T) store.StackRecord {
		s := store.StackRecord{Agent: agent, Directory: dir, TokensEst: 100 * len(docs)}
		for _, d := range docs {
			s.Entries = append(s.Entries, store.StackEntry{Doc: dvDoc(t, d), Path: fmt.Sprintf("docs/n%04d.md", d),
				TokensEst: 100, Imports: []string{"docs/x.md"}, BrokenImports: []string{}})
		}
		return s
	}
}

func dvReplaceStacks(t *testing.T, f *DirectiveFixture, key store.SnapshotKey, stacks ...store.StackRecord) error {
	return f.Writer.Update(t.Context(), func(tx store.DirectiveTx) error {
		return tx.ReplaceStacks(key, slices.Values(stacks))
	})
}

func dvAllStacks(t *testing.T, f *DirectiveFixture, key store.SnapshotKey, agent, dir string, limit int) []store.StackRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.StackRecord, store.Cursor, error) {
		return f.Reader.Stacks(t.Context(), key, agent, dir, p)
	})
}

func dvStacks(t *testing.T, f *DirectiveFixture) {
	a, b := dvStack("claude-code", "backend", 1, 2)(t), dvStack("claude-code", "", 1)(t)
	empty := dvStack("cursor", "backend")(t)
	empty.Entries = nil
	NoErr(t, dvReplaceStacks(t, f, gtDefault, a, b, empty), "ReplaceStacks")
	got := dvAllStacks(t, f, gtDefault, "", "", 10)
	if len(got) != 3 || !reflect.DeepEqual(got[0], b) || !reflect.DeepEqual(got[1], a) || got[2].Agent != "cursor" || len(got[2].Entries) != 0 {
		t.Fatalf("stacks read back as %+v", got)
	}
	// Stacks belong to a snapshot; a replace replaces all of the snapshot's.
	NoErr(t, dvReplaceStacks(t, f, gtFeature, dvStack("claude-code", "docs", 3)(t)), "ReplaceStacks feature")
	c := dvStack("claude-code", "backend", 2)(t)
	NoErr(t, dvReplaceStacks(t, f, gtDefault, c), "ReplaceStacks again")
	if got := dvAllStacks(t, f, gtDefault, "", "", 10); len(got) != 1 || !reflect.DeepEqual(got[0], c) {
		t.Fatalf("after a replace the stacks are %+v", got)
	}
	if got := dvAllStacks(t, f, gtFeature, "", "", 10); len(got) != 1 || got[0].Directory != "docs" {
		t.Fatalf("another snapshot's stacks changed: %+v", got)
	}
	NoErr(t, dvReplaceStacks(t, f, gtDefault), "ReplaceStacks empty")
	if got := dvAllStacks(t, f, gtDefault, "", "", 10); len(got) != 0 {
		t.Fatalf("%d stacks after an empty replace", len(got))
	}
}

func dvStackFilters(t *testing.T, f *DirectiveFixture) {
	var stacks []store.StackRecord
	for _, agent := range []string{"claude-code", "codex", "cursor"} {
		for i := range 40 {
			stacks = append(stacks, dvStack(agent, fmt.Sprintf("dir/%03d", i), 1)(t))
		}
	}
	NoErr(t, dvReplaceStacks(t, f, gtDefault, stacks...), "ReplaceStacks")
	if got := dvAllStacks(t, f, gtDefault, "", "", 7); len(got) != 120 {
		t.Fatalf("paged stacks = %d, want 120", len(got))
	}
	if got := dvAllStacks(t, f, gtDefault, "codex", "", 7); len(got) != 40 || got[0].Agent != "codex" || got[0].Directory != "dir/000" {
		t.Fatalf("codex stacks = %d, first %+v", len(got), got[0])
	}
	if got := dvAllStacks(t, f, gtDefault, "", "dir/005", 7); len(got) != 3 {
		t.Fatalf("directory dir/005 has %d stacks, want 3", len(got))
	}
	if got := dvAllStacks(t, f, gtDefault, "cursor", "dir/005", 7); len(got) != 1 {
		t.Fatalf("cursor in dir/005 has %d stacks, want 1", len(got))
	}
}

func dvFeed(t *testing.T, f *DirectiveFixture) {
	mark := idxFeed(t, f.Index)
	doc := ctOID(t, 1).String() + "/" + dvDoc(t, 1).String()
	dvPut(t, f, 1, 1, dvRecord("a", 1), dvRecord("b", 2))
	dvPut(t, f, 1, 1, dvRecord("a", 1))
	rows := mark()
	if len(rows) != 2 || rows[0].ContentHash == "" || rows[0].ContentHash == rows[1].ContentHash {
		t.Fatalf("two replaces wrote %+v, want two rows with different hashes", rows)
	}
	idxWantFeed(t, f.Index, rows, "directives", doc, "primary", store.OpUpsert)
	dvPut(t, f, 1, 1)
	if rows := mark(); len(rows) != 3 || rows[2].Op != store.OpDelete {
		t.Fatalf("an empty replace must write one delete row: %+v", rows)
	}
	NoErr(t, dvReplaceStacks(t, f, gtDefault, dvStack("claude-code", "", 1)(t)), "ReplaceStacks")
	NoErr(t, dvReplaceStacks(t, f, gtFeature, dvStack("claude-code", "", 1)(t)), "ReplaceStacks")
	rows = mark()
	idxWantFeed(t, f.Index, rows, "instruction_stacks", "branch:refs/heads/main", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "instruction_stacks", "branch:refs/heads/feature", gtFeature.ViewID(), store.OpUpsert)
}

func dvRollback(t *testing.T, f *DirectiveFixture) {
	mark := idxFeed(t, f.Index)
	dvPut(t, f, 1, 1, dvRecord("a", 1))
	before := len(mark())
	bad := dvRecord("bad", 9)
	bad.Modality = "bogus"
	if err := dvPutErr(t, f, 1, 1, dvRecord("b", 2), bad); err == nil {
		t.Fatal("a replace with an invalid directive succeeded")
	}
	if rows := mark(); len(rows) != before {
		t.Fatalf("a rolled-back replace left %d feed rows", len(rows)-before)
	}
	if got := dvOfDoc(t, f, 1, 1, 10); len(got) != 1 || got[0].Key != "a" {
		t.Fatalf("a rolled-back replace changed the rows: %+v", got)
	}
	boom := errors.New("boom")
	err := f.Writer.Update(t.Context(), func(tx store.DirectiveTx) error {
		NoErr(t, tx.ReplaceDocDirectives(ctOID(t, 1), dvDoc(t, 1), slices.Values([]store.DirectiveRecord{})), "ReplaceDocDirectives")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if len(mark()) != before || len(dvOfDoc(t, f, 1, 1, 10)) != 1 {
		t.Fatal("a failed function wrote something")
	}
	if err := dvReplaceStacks(t, f, gtDefault, dvStack("claude-code", "", 1)(t), dvStack("claude-code", "", 2)(t)); err == nil {
		t.Fatal("two stacks with one natural key were accepted")
	}
	if got := dvAllStacks(t, f, gtDefault, "", "", 10); len(got) != 0 {
		t.Fatalf("a rejected stack replace left %d stacks", len(got))
	}
}

func dvInvalid(t *testing.T, f *DirectiveFixture) {
	ok := dvRecord("k", 1)
	mut := func(fn func(*store.DirectiveRecord)) store.DirectiveRecord { r := ok; fn(&r); return r }
	for name, r := range map[string]store.DirectiveRecord{ //nolint:gocritic // rangeValCopy: a small test table.
		"no key":           mut(func(r *store.DirectiveRecord) { r.Key = "" }),
		"no text":          mut(func(r *store.DirectiveRecord) { r.Text = "" }),
		"line zero":        mut(func(r *store.DirectiveRecord) { r.Line = 0 }),
		"unknown modality": mut(func(r *store.DirectiveRecord) { r.Modality = "might" }),
		"unknown origin":   mut(func(r *store.DirectiveRecord) { r.Origin = "robot" }),
		"no rule":          mut(func(r *store.DirectiveRecord) { r.RuleID = "" }),
		"empty agent":      mut(func(r *store.DirectiveRecord) { r.Agents = []string{""} }),
	} {
		if err := dvPutErr(t, f, 1, 1, r); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := dvPutErr(t, f, 1, 1, ok, ok); err == nil {
		t.Error("a duplicate (key, line) was accepted")
	}
	if err := f.Writer.Update(t.Context(), func(tx store.DirectiveTx) error {
		return tx.ReplaceDocDirectives(ctOID(t, 1), core.DocUID{}, slices.Values([]store.DirectiveRecord{ok}))
	}); err == nil {
		t.Error("a zero doc uid was accepted")
	}
	bad := dvStack("claude-code", "", 1)(t)
	bad.Entries[0].Path = ""
	for name, s := range map[string]store.StackRecord{
		"no agent":     {Directory: "x"},
		"no path":      bad,
		"negative est": {Agent: "a", TokensEst: -1},
	} {
		if err := dvReplaceStacks(t, f, gtDefault, s); err == nil {
			t.Errorf("stack with %s was accepted", name)
		}
	}
	if n := len(dvOfDoc(t, f, 1, 1, 10)); n != 0 {
		t.Fatalf("invalid input left %d directives", n)
	}
}

func dvNotFound(t *testing.T, f *DirectiveFixture) {
	unknown := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	IsErr(t, dvPutErr(t, f, 99, 1, dvRecord("a", 1)), store.ErrNotFound, "a replace for an unknown content")
	IsErr(t, dvReplaceStacks(t, f, unknown), store.ErrNotFound, "stacks of an unknown snapshot")
	_, _, err := f.Reader.DirectivesOfDoc(t.Context(), ctOID(t, 99), dvDoc(t, 1), store.Page{})
	IsErr(t, err, store.ErrNotFound, "DirectivesOfDoc of an unknown content")
	_, _, err = f.Reader.Directives(t.Context(), unknown, store.DirectiveFilter{}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Directives of an unknown snapshot")
	_, _, err = f.Reader.Stacks(t.Context(), unknown, "", "", store.Page{})
	IsErr(t, err, store.ErrNotFound, "Stacks of an unknown snapshot")
	// A known content with no directives is empty, not an error.
	if got := dvOfDoc(t, f, 3, 3, 10); len(got) != 0 {
		t.Fatalf("a content without directives returned %+v", got)
	}
}

func dvNoRowIDs(t *testing.T, _ *DirectiveFixture) {
	for _, v := range []any{store.DirectiveRecord{}, store.DirectiveFilter{}, store.StackRecord{}, store.StackEntry{}} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "ContentID", "SnapshotID", "DirectiveID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
		}
	}
}
