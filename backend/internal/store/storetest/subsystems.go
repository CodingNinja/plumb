package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// SubsystemFixture is one backend's subsystem store over one repository's index.
type SubsystemFixture struct {
	Writer store.SubsystemWriter
	Reader store.SubsystemReader
	// Scores writes the topic clusters that topic members belong to; Documents and Contents write the documents
	// those clusters hold.
	Scores    store.ScoreWriter
	Documents store.DocumentWriter
	Contents  store.ContentWriter
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
}

func (f *SubsystemFixture) docs() *DocumentFixture {
	return &DocumentFixture{Writer: f.Documents, Contents: f.Contents, Index: f.Index}
}

// RunSubsystemStore runs the store.SubsystemWriter and store.SubsystemReader contract against fresh fixtures from open.
func RunSubsystemStore(t *testing.T, open func(t *testing.T) SubsystemFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *SubsystemFixture)
	}{
		{"RoundTrip", ssRoundTrip},
		{"ReplaceIsolationBetweenSnapshots", ssSnapshotIsolation},
		{"TopicMembers", ssTopicMembers},
		{"SubsystemOfLongestRoot", ssOf},
		{"PagedWithTies", ssPaged},
		{"FeedRows", ssFeed},
		{"RolledBackUnitLeavesNoFeedRow", ssRollback},
		{"InvalidInput", ssInvalid},
		{"NotFound", ssNotFound},
		{"NoRowIDsInExportedTypes", ssNoRowIDs},
		{"Bounds", ssBounds},
		{"DeterministicAnyOrder", ssDeterministic},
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
			dcPutSnap(t, df, gtDefault, dcSnapDoc(t, &docs[0], 1, store.FileClean), dcSnapDoc(t, &docs[1], 2, store.FileClean),
				dcSnapDoc(t, &docs[2], 3, store.FileClean))
			c.run(t, &fx)
		})
	}
}

func ssRecord(key string, roots ...string) store.SubsystemRecord {
	if len(roots) == 0 {
		roots = []string{key}
	}
	return store.SubsystemRecord{
		Key: key, Title: "System " + key, TitleBasis: store.TitleManifest, Kind: store.SubsystemModule,
		Status: store.SubsystemImplemented, Coverage: store.CoverageThin, RootPaths: roots, ManifestPath: key + "/go.mod",
		ParentKey: "parent", SourceFiles: 12, SourceLines: 3400, CanonicalDoc: "d_aaaaaaaaaaaaaaaaaaaa",
		Derivation: store.Derivation{Rule: "subsystems@1", Reasons: []string{"has go.mod", "has 12 sources"}},
	}
}

func ssMember(owner, kind, id string) store.MemberRecord {
	return store.MemberRecord{
		Owner: store.OwnerRef{Kind: store.OwnerSubsystem, Key: owner}, MemberKind: kind, MemberID: id,
		Weight: 0.75, Tier: "structural", Reason: "path under root",
	}
}

func ssReplace(t *testing.T, f *SubsystemFixture, key store.SnapshotKey, subs []store.SubsystemRecord, mem ...store.MemberRecord) error {
	return f.Writer.Update(t.Context(), func(tx store.SubsystemTx) error {
		return tx.ReplaceSubsystems(key, slices.Values(subs), slices.Values(mem))
	})
}

func ssPut(t *testing.T, f *SubsystemFixture, key store.SnapshotKey, subs []store.SubsystemRecord, mem ...store.MemberRecord) {
	t.Helper()
	NoErr(t, ssReplace(t, f, key, subs, mem...), "ReplaceSubsystems")
}

func ssList(t *testing.T, f *SubsystemFixture, key store.SnapshotKey, limit int) []store.SubsystemRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return f.Reader.Subsystems(t.Context(), key, p)
	})
}

func ssMembers(t *testing.T, f *SubsystemFixture, key store.SnapshotKey, owner store.OwnerRef, limit int) []store.MemberRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
		return f.Reader.Members(t.Context(), key, owner, p)
	})
}

func ssOwner(key string) store.OwnerRef { return store.OwnerRef{Kind: store.OwnerSubsystem, Key: key} }

func ssRoundTrip(t *testing.T, f *SubsystemFixture) {
	a, b := ssRecord("engine"), ssRecord("tools", "tools/a", "tools/b")
	b.ManifestPath, b.ParentKey, b.CanonicalDoc, b.Status, b.Kind = "", "", "", store.SubsystemPlanned, store.SubsystemDirectory
	b.Derivation = store.Derivation{Rule: "subsystems@1", Reasons: []string{}}
	m1, m2, m3 := ssMember("engine", store.MemberFile, "engine/a.go"), ssMember("engine", store.MemberDoc, "d_x"), ssMember("tools", store.MemberTest, "tools/a_test.go")
	ssPut(t, f, gtDefault, []store.SubsystemRecord{b, a}, m1, m2, m3)
	if got := ssList(t, f, gtDefault, 10); !reflect.DeepEqual(got, []store.SubsystemRecord{a, b}) {
		t.Fatalf("subsystems read back as %+v", got)
	}
	// Members are ordered by kind, then id.
	if got := ssMembers(t, f, gtDefault, ssOwner("engine"), 10); !reflect.DeepEqual(got, []store.MemberRecord{m2, m1}) {
		t.Fatalf("engine members = %+v", got)
	}
	if got := ssMembers(t, f, gtDefault, ssOwner("tools"), 10); !reflect.DeepEqual(got, []store.MemberRecord{m3}) {
		t.Fatalf("tools members = %+v", got)
	}
	ssPut(t, f, gtDefault, []store.SubsystemRecord{a, b}, m3, m2, m1)
	if got := ssMembers(t, f, gtDefault, ssOwner("engine"), 10); len(got) != 2 {
		t.Fatalf("an idempotent replace gave %d engine members", len(got))
	}
	// A replace drops the subsystems and members it no longer holds.
	ssPut(t, f, gtDefault, []store.SubsystemRecord{a}, m1)
	if got := ssList(t, f, gtDefault, 10); len(got) != 1 || got[0].Key != "engine" {
		t.Fatalf("subsystems after a smaller replace = %+v", got)
	}
	if got := ssMembers(t, f, gtDefault, ssOwner("engine"), 10); len(got) != 1 {
		t.Fatalf("engine members after a smaller replace = %+v", got)
	}
	_, _, err := f.Reader.Members(t.Context(), gtDefault, ssOwner("tools"), store.Page{})
	IsErr(t, err, store.ErrNotFound, "members of a replaced-away subsystem")
	ssPut(t, f, gtDefault, nil)
	if got := ssList(t, f, gtDefault, 10); len(got) != 0 {
		t.Fatalf("%d subsystems after an empty replace", len(got))
	}
}

func ssSnapshotIsolation(t *testing.T, f *SubsystemFixture) {
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a"), ssRecord("b")}, ssMember("a", store.MemberFile, "a/x.go"))
	ssPut(t, f, gtFeature, []store.SubsystemRecord{ssRecord("a")}, ssMember("a", store.MemberFile, "a/y.go"))
	ssPut(t, f, gtFeature, nil)
	if got := ssList(t, f, gtDefault, 10); len(got) != 2 {
		t.Fatalf("default snapshot has %d subsystems after the feature one was emptied", len(got))
	}
	if got := ssMembers(t, f, gtDefault, ssOwner("a"), 10); len(got) != 1 || got[0].MemberID != "a/x.go" {
		t.Fatalf("default members = %+v", got)
	}
}

func ssCluster(t *testing.T, f *SubsystemFixture, n int, docs ...int) store.TopicCluster {
	t.Helper()
	var uids []core.DocUID
	for _, d := range docs {
		uids = append(uids, dcDoc(t, d).UID)
	}
	c := scCluster(n, store.ClusterSameTopic, uids...)
	NoErr(t, f.Scores.Update(t.Context(), func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(gtDefault, []store.TopicCluster{c}) }), "ReplaceTopicClusters")
	return c
}

func ssTopicMembers(t *testing.T, f *SubsystemFixture) {
	cl := ssCluster(t, f, 1, 1, 2)
	owner := store.OwnerRef{Kind: store.OwnerTopicCluster, Key: cl.Key}
	m := func(id string) store.MemberRecord {
		r := ssMember("", store.MemberDoc, id)
		r.Owner = owner
		return r
	}
	put := func(mem ...store.MemberRecord) error {
		return f.Writer.Update(t.Context(), func(tx store.SubsystemTx) error { return tx.ReplaceTopicMembers(gtDefault, slices.Values(mem)) })
	}
	NoErr(t, put(m("d2"), m("d1")), "ReplaceTopicMembers")
	if got := ssMembers(t, f, gtDefault, owner, 10); !reflect.DeepEqual(got, []store.MemberRecord{m("d1"), m("d2")}) {
		t.Fatalf("topic members = %+v", got)
	}
	// The two owner kinds replace independently.
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a")}, ssMember("a", store.MemberFile, "a/x.go"))
	if got := ssMembers(t, f, gtDefault, owner, 10); len(got) != 2 {
		t.Fatalf("a subsystem replace changed the topic members: %+v", got)
	}
	NoErr(t, put(m("d3")), "ReplaceTopicMembers")
	if got := ssMembers(t, f, gtDefault, ssOwner("a"), 10); len(got) != 1 {
		t.Fatalf("a topic replace changed the subsystem members: %+v", got)
	}
	// An unknown cluster fails and writes nothing.
	ghost := m("d9")
	ghost.Owner.Key = scKeyOf(99)
	IsErr(t, put(m("d4"), ghost), store.ErrNotFound, "a member of an unknown cluster")
	if got := ssMembers(t, f, gtDefault, owner, 10); len(got) != 1 || got[0].MemberID != "d3" {
		t.Fatalf("a failed topic replace changed the members: %+v", got)
	}
	// A subsystem owner kind is refused by the topic call, and the other way round.
	if err := put(ssMember("a", store.MemberDoc, "d1")); err == nil {
		t.Fatal("a subsystem member was accepted as a topic member")
	}
	if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a")}, m("d1")); err == nil {
		t.Fatal("a topic member was accepted as a subsystem member")
	}
}

func ssOf(t *testing.T, f *SubsystemFixture) {
	removed := ssRecord("old", "engine/trim/legacy")
	removed.Status = store.SubsystemRemoved
	ssPut(t, f, gtDefault, []store.SubsystemRecord{
		ssRecord("engine"), ssRecord("engine/trim"), ssRecord("tools", "tools/a", "scripts"), removed, ssRecord("zeta", "engine/trim"),
	})
	for path, want := range map[string]string{
		"engine/main.go":               "engine",
		"engine":                       "engine",
		"engine/trim/x.go":             "engine/trim", // the longer root wins; a tie goes to the smaller key
		"engine/trim":                  "engine/trim",
		"engine/trim/legacy/x.go":      "engine/trim", // a removed subsystem is ignored
		"engine/trimmer/x.go":          "engine",      // a root matches on a path boundary only
		"tools/a/b/c.sh":               "tools",
		"scripts/run.sh":               "tools",
		"tools/b/x":                    "",
		"engineering/x.go":             "",
		"":                             "",
		"other.go":                     "",
		"engine/trim/legacy":           "engine/trim",
		"scripts":                      "tools",
		"tools":                        "",
		"engin":                        "",
		"engine/trim/legacy/deep/x.go": "engine/trim",
	} {
		got, ok, err := f.Reader.SubsystemOf(t.Context(), gtDefault, path)
		NoErr(t, err, "SubsystemOf")
		if (want == "") == ok || got.Key != want {
			t.Errorf("SubsystemOf(%q) = %q, %v; want %q", path, got.Key, ok, want)
		}
	}
	if _, ok, _ := f.Reader.SubsystemOf(t.Context(), gtFeature, "engine/main.go"); ok {
		t.Error("SubsystemOf found a subsystem in a snapshot that has none")
	}
}

func ssPaged(t *testing.T, f *SubsystemFixture) {
	const n = 1200
	subs := make([]store.SubsystemRecord, 0, n)
	var mem []store.MemberRecord
	for i := range n {
		subs = append(subs, ssRecord(fmt.Sprintf("sys-%04d", i)))
		// Members share a weight, so only the kind and id order them.
		mem = append(mem, ssMember("sys-0000", store.MemberFile, fmt.Sprintf("f/%04d.go", i)), ssMember("sys-0000", store.MemberTest, fmt.Sprintf("f/%04d.go", i)))
	}
	ssPut(t, f, gtDefault, subs, mem...)
	got := ssList(t, f, gtDefault, 97)
	if len(got) != n || got[0].Key != "sys-0000" || got[n-1].Key != fmt.Sprintf("sys-%04d", n-1) {
		t.Fatalf("Subsystems returned %d rows, first %q", len(got), got[0].Key)
	}
	ms := ssMembers(t, f, gtDefault, ssOwner("sys-0000"), 250)
	if len(ms) != 2*n || ms[0].MemberKind != store.MemberFile || ms[n].MemberKind != store.MemberTest {
		t.Fatalf("Members returned %d rows", len(ms))
	}
	page, _, err := f.Reader.Subsystems(t.Context(), gtDefault, store.Page{})
	NoErr(t, err, "Subsystems")
	if len(page) != store.DefaultLimit {
		t.Fatalf("default page has %d rows, want %d", len(page), store.DefaultLimit)
	}
	_, cur, err := f.Reader.Subsystems(t.Context(), gtDefault, store.Page{Limit: 5})
	NoErr(t, err, "Subsystems")
	_, _, err = f.Reader.Members(t.Context(), gtDefault, ssOwner("sys-0000"), store.Page{Cursor: cur})
	IsErr(t, err, store.ErrInvalidCursor, "a cursor of another list")
}

func ssFeed(t *testing.T, f *SubsystemFixture) {
	mark := idxFeed(t, f.Index)
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a")}, ssMember("a", store.MemberFile, "a/x.go"))
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a")}, ssMember("a", store.MemberFile, "a/y.go"))
	rows := mark()
	if len(rows) != 2 || rows[0].ContentHash == "" || rows[0].ContentHash == rows[1].ContentHash {
		t.Fatalf("two replaces wrote %+v, want two rows with different hashes", rows)
	}
	idxWantFeed(t, f.Index, rows, "subsystems", "branch:refs/heads/main", "primary", store.OpUpsert)
	ssPut(t, f, gtDefault, nil)
	if rows := mark(); len(rows) != 3 || rows[2].Op != store.OpDelete {
		t.Fatalf("an empty replace must write one delete row: %+v", rows)
	}
	cl := ssCluster(t, f, 1, 1)
	mark = idxFeed(t, f.Index)
	m := ssMember("", store.MemberDoc, "d1")
	m.Owner = store.OwnerRef{Kind: store.OwnerTopicCluster, Key: cl.Key}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.SubsystemTx) error {
		return tx.ReplaceTopicMembers(gtDefault, slices.Values([]store.MemberRecord{m}))
	}), "ReplaceTopicMembers")
	idxWantFeed(t, f.Index, mark(), "topic_members", "branch:refs/heads/main", "primary", store.OpUpsert)
}

func ssRollback(t *testing.T, f *SubsystemFixture) {
	mark := idxFeed(t, f.Index)
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a")}, ssMember("a", store.MemberFile, "a/x.go"))
	before := len(mark())
	bad := ssRecord("bad")
	bad.Coverage = "bogus"
	if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ssRecord("b"), bad}); err == nil {
		t.Fatal("a replace with an invalid subsystem succeeded")
	}
	// A failure inside the write (a member of an unknown subsystem) rolls back what was already deleted.
	if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ssRecord("b")}, ssMember("c", store.MemberFile, "c/x.go")); err == nil {
		t.Fatal("a member of an unknown subsystem was accepted")
	}
	if len(mark()) != before {
		t.Fatalf("a rolled-back replace left %d feed rows", len(mark())-before)
	}
	if got := ssList(t, f, gtDefault, 10); len(got) != 1 || got[0].Key != "a" {
		t.Fatalf("a rolled-back replace changed the rows: %+v", got)
	}
	if got := ssMembers(t, f, gtDefault, ssOwner("a"), 10); len(got) != 1 {
		t.Fatalf("a rolled-back replace changed the members: %+v", got)
	}
	boom := errors.New("boom")
	err := f.Writer.Update(t.Context(), func(tx store.SubsystemTx) error {
		NoErr(t, tx.ReplaceSubsystems(gtDefault, slices.Values([]store.SubsystemRecord{}), slices.Values([]store.MemberRecord{})), "ReplaceSubsystems")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if len(mark()) != before || len(ssList(t, f, gtDefault, 10)) != 1 {
		t.Fatal("a failed function wrote something")
	}
}

func ssInvalid(t *testing.T, f *SubsystemFixture) {
	ok := ssRecord("a")
	mut := func(fn func(*store.SubsystemRecord)) store.SubsystemRecord { r := ok; fn(&r); return r }
	for name, r := range map[string]store.SubsystemRecord{ //nolint:gocritic // rangeValCopy: a small test table.
		"no key":                mut(func(r *store.SubsystemRecord) { r.Key = "" }),
		"no title":              mut(func(r *store.SubsystemRecord) { r.Title = "" }),
		"unknown title basis":   mut(func(r *store.SubsystemRecord) { r.TitleBasis = "guess" }),
		"unknown kind":          mut(func(r *store.SubsystemRecord) { r.Kind = "blob" }),
		"unknown status":        mut(func(r *store.SubsystemRecord) { r.Status = "maybe" }),
		"unknown coverage":      mut(func(r *store.SubsystemRecord) { r.Coverage = "full" }),
		"no root":               mut(func(r *store.SubsystemRecord) { r.RootPaths = nil }),
		"empty root":            mut(func(r *store.SubsystemRecord) { r.RootPaths = []string{""} }),
		"leading slash":         mut(func(r *store.SubsystemRecord) { r.RootPaths = []string{"/a"} }),
		"trailing slash":        mut(func(r *store.SubsystemRecord) { r.RootPaths = []string{"a/"} }),
		"negative source lines": mut(func(r *store.SubsystemRecord) { r.SourceLines = -1 }),
		"negative source files": mut(func(r *store.SubsystemRecord) { r.SourceFiles = -1 }),
	} {
		if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{r}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ok, ok}); err == nil {
		t.Error("a duplicate subsystem key was accepted")
	}
	mem := ssMember("a", store.MemberFile, "a/x.go")
	mm := func(fn func(*store.MemberRecord)) store.MemberRecord { r := mem; fn(&r); return r }
	for name, m := range map[string]store.MemberRecord{ //nolint:gocritic // rangeValCopy: a small test table.
		"unknown member kind": mm(func(r *store.MemberRecord) { r.MemberKind = "blob" }),
		"no member id":        mm(func(r *store.MemberRecord) { r.MemberID = "" }),
		"weight over one":     mm(func(r *store.MemberRecord) { r.Weight = 1.5 }),
		"negative weight":     mm(func(r *store.MemberRecord) { r.Weight = -0.5 }),
		"no tier":             mm(func(r *store.MemberRecord) { r.Tier = "" }),
		"unknown owner":       mm(func(r *store.MemberRecord) { r.Owner.Key = "zzz" }),
	} {
		if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ok}, m); err == nil {
			t.Errorf("member with %s was accepted", name)
		}
	}
	if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ok}, mem, mem); err == nil {
		t.Error("a duplicate member was accepted")
	}
	if err := ssReplace(t, f, store.SnapshotKey{Kind: "bogus", Name: "x"}, nil); err == nil {
		t.Error("an unknown snapshot kind was accepted")
	}
	if n := len(ssList(t, f, gtDefault, 10)); n != 0 {
		t.Fatalf("invalid input left %d subsystems", n)
	}
}

func ssNotFound(t *testing.T, f *SubsystemFixture) {
	unknown := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	IsErr(t, ssReplace(t, f, unknown, nil), store.ErrNotFound, "a replace in an unknown snapshot")
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.SubsystemTx) error {
		return tx.ReplaceTopicMembers(unknown, slices.Values([]store.MemberRecord{}))
	}), store.ErrNotFound, "a topic replace in an unknown snapshot")
	_, _, err := f.Reader.Subsystems(t.Context(), unknown, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Subsystems of an unknown snapshot")
	_, _, err = f.Reader.Members(t.Context(), unknown, ssOwner("a"), store.Page{})
	IsErr(t, err, store.ErrNotFound, "Members of an unknown snapshot")
	_, _, err = f.Reader.Members(t.Context(), gtDefault, ssOwner("a"), store.Page{})
	IsErr(t, err, store.ErrNotFound, "Members of an unknown subsystem")
	_, _, err = f.Reader.Members(t.Context(), gtDefault, store.OwnerRef{Kind: store.OwnerTopicCluster, Key: scKeyOf(1)}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Members of an unknown cluster")
	_, _, err = f.Reader.SubsystemOf(t.Context(), unknown, "a")
	IsErr(t, err, store.ErrNotFound, "SubsystemOf in an unknown snapshot")
}

func ssNoRowIDs(t *testing.T, _ *SubsystemFixture) {
	for _, v := range []any{store.SubsystemRecord{}, store.MemberRecord{}, store.OwnerRef{}, store.Derivation{}} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "OwnerID", "SnapshotID", "SubsystemID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
		}
	}
}
