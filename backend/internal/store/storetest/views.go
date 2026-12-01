package storetest

import (
	"errors"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
)

// ViewFixture is one backend's view store over one repository's index.
type ViewFixture struct {
	Writer store.ViewWriter
	Reader store.ViewReader
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
}

// RunViewStore runs the store.ViewWriter and store.ViewReader contract against fresh fixtures from open.
func RunViewStore(t *testing.T, open func(t *testing.T) ViewFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *ViewFixture)
	}{
		{"ChangeReportRoundTripAndVersion", vtChangeReports},
		{"CochangeReplaceAndPaging", vtCochange},
		{"CapsulesReplacePerSnapshot", vtCapsules},
		{"BriefingsAndHealthReports", vtBriefingsHealth},
		{"SystemGraphRoundTripAndReplace", vtSystemGraph},
		{"DecisionWatchesRoundTripAndPaging", vtDecisionWatches},
		{"DecisionWatchesRefuseBadRows", vtDecisionWatchesInvalid},
		{"OneFeedRowPerCall", vtFeed},
		{"InvalidInputWritesNothing", vtInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			def, branch, _, _ := idxSnapshotSetup(t, fx.Index)
			idxUpdate(t, fx.Index, "snapshots", func(tx store.IndexTx) error {
				return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch))
			})
			c.run(t, &fx)
		})
	}
}

var (
	vtDefault = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	vtFeature = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
	vtAsOf    = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
)

func vtUpdate(t *testing.T, f *ViewFixture, fn func(tx store.ViewTx) error) error {
	t.Helper()
	return f.Writer.Update(t.Context(), fn)
}

func vtMust(t *testing.T, f *ViewFixture, fn func(tx store.ViewTx) error) {
	t.Helper()
	NoErr(t, vtUpdate(t, f, fn), "Update")
}

func vtReport(old, nw string, version int) store.ChangeReportRecord {
	return store.ChangeReportRecord{OldContentOID: old, NewContentOID: nw, RuleVersion: version, Report: []byte(`{"sections":[]}`), RewriteRatio: 0.25}
}

func vtCapsule(sub string, budget int) store.CapsuleRecord {
	return store.CapsuleRecord{Subsystem: sub, BudgetTokens: budget, CapsuleHash: "h-" + sub, TokenEstimate: budget / 2,
		Markdown: "# " + sub, JSON: []byte(`{"s":"` + sub + `"}`), BuiltAt: vtAsOf}
}

func vtChangeReports(t *testing.T, f *ViewFixture) {
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{vtReport("a", "b", 1), vtReport("b", "c", 1)}))
	})
	got, err := f.Reader.ChangeReport(t.Context(), "a", "b", 1)
	NoErr(t, err, "ChangeReport")
	if string(got.Report) != `{"sections":[]}` || got.RewriteRatio != 0.25 || got.RuleVersion != 1 {
		t.Fatalf("round trip: %+v", got)
	}
	_, err = f.Reader.ChangeReport(t.Context(), "a", "b", 2)
	IsErr(t, err, store.ErrNotFound, "other rule version")
	_, err = f.Reader.ChangeReport(t.Context(), "x", "y", 1)
	IsErr(t, err, store.ErrNotFound, "unknown pair")
	// A newer rule version replaces the older report of the pair.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{vtReport("a", "b", 2)}))
	})
	_, err = f.Reader.ChangeReport(t.Context(), "a", "b", 1)
	IsErr(t, err, store.ErrNotFound, "replaced version")
	_, err = f.Reader.ChangeReport(t.Context(), "a", "b", 2)
	NoErr(t, err, "new version")
}

func vtCochange(t *testing.T, f *ViewFixture) {
	row := func(kind store.CochangeScope, id string) store.CochangeRecord {
		return store.CochangeRecord{DocID: "d1", ScopeKind: kind, ScopeID: id, ScopeChanges: 10, CoUpdates: 4,
			MissedSinceDocChange: 2, PUpdate: 0.4, Lift: 2.5, ThroughCommitOID: "c1"}
	}
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{
			row(store.CochangeSubsystem, "b"), row(store.CochangeFile, "z.go"), row(store.CochangeSubsystem, "a"), row(store.CochangeFile, "a.go")}))
	})
	var all []store.CochangeRecord
	var cur store.Cursor
	for {
		rows, next, err := f.Reader.Cochange(t.Context(), "d1", store.Page{Cursor: cur, Limit: 3})
		NoErr(t, err, "Cochange")
		all = append(all, rows...)
		if next == "" {
			break
		}
		cur = next
	}
	var order []string
	for _, r := range all {
		order = append(order, string(r.ScopeKind)+"/"+r.ScopeID)
	}
	if !slices.Equal(order, []string{"file/a.go", "file/z.go", "subsystem/a", "subsystem/b"}) {
		t.Fatalf("order %v", order)
	}
	if all[0].Lift != 2.5 || all[0].DocID != "d1" || all[0].ThroughCommitOID != "c1" {
		t.Fatalf("row %+v", all[0])
	}
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{row(store.CochangeFile, "only.go")}))
	})
	rows, _, err := f.Reader.Cochange(t.Context(), "d1", store.Page{})
	NoErr(t, err, "Cochange")
	if len(rows) != 1 || rows[0].ScopeID != "only.go" {
		t.Fatalf("replace left %+v", rows)
	}
	_, _, err = f.Reader.Cochange(t.Context(), "d1", store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "junk cursor")
}

func vtCapsules(t *testing.T, f *ViewFixture) {
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("b", 1500), vtCapsule("a", 4000), vtCapsule("a", 1500)})),
			tx.ReplaceCapsules(vtFeature, slices.Values([]store.CapsuleRecord{vtCapsule("a", 1500)})))
	})
	got, _, err := f.Reader.Capsules(t.Context(), vtDefault, store.Page{Limit: 2})
	NoErr(t, err, "Capsules")
	if len(got) != 2 || got[0].Subsystem != "a" || got[0].BudgetTokens != 1500 || got[1].BudgetTokens != 4000 {
		t.Fatalf("capsules %+v", got)
	}
	c, err := f.Reader.Capsule(t.Context(), vtDefault, "b", 1500)
	NoErr(t, err, "Capsule")
	if c.Markdown != "# b" || string(c.JSON) != `{"s":"b"}` || !c.BuiltAt.Equal(vtAsOf) || c.TokenEstimate != 750 {
		t.Fatalf("capsule %+v", c)
	}
	// Replacing one snapshot leaves the other.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("c", 1500)}))
	})
	_, err = f.Reader.Capsule(t.Context(), vtDefault, "b", 1500)
	IsErr(t, err, store.ErrNotFound, "replaced capsule")
	_, err = f.Reader.Capsule(t.Context(), vtFeature, "a", 1500)
	NoErr(t, err, "other snapshot's capsule")
	_, _, err = f.Reader.Capsules(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "unknown snapshot")
	_, _, err = f.Reader.Capsules(t.Context(), vtDefault, store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "junk cursor")
}

func vtBriefingsHealth(t *testing.T, f *ViewFixture) {
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{{Stage: store.BriefingDeterministic, JSON: []byte(`{"x":1}`), BuiltAt: vtAsOf}})),
			tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{
				{ComputedAt: vtAsOf, Metrics: []byte(`{}`), Counts: []byte(`{}`), Headline: "old"},
				{ComputedAt: vtAsOf.Add(time.Hour), Metrics: []byte(`{}`), Counts: []byte(`{"docs":1}`), Headline: "new"}})))
	})
	b, err := f.Reader.Briefing(t.Context(), vtDefault, store.BriefingDeterministic)
	NoErr(t, err, "Briefing")
	if string(b.JSON) != `{"x":1}` || !b.BuiltAt.Equal(vtAsOf) {
		t.Fatalf("briefing %+v", b)
	}
	_, err = f.Reader.Briefing(t.Context(), vtDefault, store.BriefingOnDevice)
	IsErr(t, err, store.ErrNotFound, "missing stage")
	h, next, err := f.Reader.HealthReports(t.Context(), vtDefault, store.Page{Limit: 1})
	NoErr(t, err, "HealthReports")
	if len(h) != 1 || h[0].Headline != "new" || next == "" || string(h[0].Counts) != `{"docs":1}` {
		t.Fatalf("health page 1: %+v %q", h, next)
	}
	h, next, err = f.Reader.HealthReports(t.Context(), vtDefault, store.Page{Cursor: next, Limit: 1})
	NoErr(t, err, "HealthReports")
	if len(h) != 1 || h[0].Headline != "old" || next != "" {
		t.Fatalf("health page 2: %+v %q", h, next)
	}
}

func vtFeed(t *testing.T, f *ViewFixture) {
	mark := idxFeed(t, f.Index)
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{vtReport("a", "b", 1), vtReport("b", "c", 1)})),
			tx.ReplaceCapsules(vtFeature, slices.Values([]store.CapsuleRecord{vtCapsule("a", 1500), vtCapsule("b", 1500)})))
	})
	rows := mark()
	if len(rows) != 2 {
		t.Fatalf("two calls wrote %d feed rows, want 2", len(rows))
	}
	idxWantFeed(t, f.Index, rows, "views", "change_reports", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "views", "capsules", vtFeature.ViewID(), store.OpUpsert)
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCapsules(vtFeature, slices.Values([]store.CapsuleRecord{}))
	})
	if got := mark(); len(got) != 3 || got[2].Op != store.OpDelete {
		t.Fatalf("an empty replace must write one delete row: %+v", got)
	}
}

func vtInvalid(t *testing.T, f *ViewFixture) {
	mark := idxFeed(t, f.Index)
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("a", 1500)}))
	})
	before := len(mark())
	bad := vtCapsule("z", 1500)
	bad.JSON = []byte(`{`)
	badReport := vtReport("a", "b", 1)
	badReport.RewriteRatio = 2
	for name, fn := range map[string]func(tx store.ViewTx) error{
		"bad capsule json after a good one": func(tx store.ViewTx) error {
			return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("n", 1500), bad}))
		},
		"duplicate capsule": func(tx store.ViewTx) error {
			return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("n", 1500), vtCapsule("n", 1500)}))
		},
		"unknown snapshot": func(tx store.ViewTx) error {
			return tx.ReplaceCapsules(store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, slices.Values([]store.CapsuleRecord{}))
		},
		"bad stage": func(tx store.ViewTx) error {
			return tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{{Stage: "x", JSON: []byte(`{}`)}}))
		},
		"bad rewrite ratio": func(tx store.ViewTx) error {
			return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{badReport}))
		},
		"bad scope": func(tx store.ViewTx) error {
			return tx.ReplaceCochange("d", slices.Values([]store.CochangeRecord{{ScopeKind: "x", ScopeID: "a"}}))
		},
		"no doc id": func(tx store.ViewTx) error { return tx.ReplaceCochange("", slices.Values([]store.CochangeRecord{})) },
	} {
		if err := vtUpdate(t, f, fn); err == nil {
			t.Errorf("%s: Update succeeded", name)
		}
	}
	if rows := mark(); len(rows) != before {
		t.Fatalf("failed updates left %d feed rows", len(rows)-before)
	}
	got, _, err := f.Reader.Capsules(t.Context(), vtDefault, store.Page{})
	NoErr(t, err, "Capsules")
	if len(got) != 1 || got[0].Subsystem != "a" {
		t.Fatalf("failed updates changed the rows: %+v", got)
	}
	_, err = f.Reader.ChangeReport(t.Context(), "a", "b", 1)
	IsErr(t, err, store.ErrNotFound, "rejected report")
}

func vtGraph(edges string, counts string) store.SystemGraphRecord {
	return store.SystemGraphRecord{Graph: []byte(edges), DecisionCounts: []byte(counts), BuiltAt: vtAsOf}
}

// vtSystemGraph: the systems map's connections and decision counts are one row per snapshot; not computed reads as
// ErrNotFound; an empty replace removes the row; a snapshot keeps its own.
func vtSystemGraph(t *testing.T, f *ViewFixture) {
	ctx := t.Context()
	_, err := f.Reader.SystemGraph(ctx, vtDefault)
	IsErr(t, err, store.ErrNotFound, "graph before it is computed")
	_, err = f.Reader.SystemDecisionCounts(ctx, vtDefault)
	IsErr(t, err, store.ErrNotFound, "counts before the graph is computed")

	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceSystemGraphs(vtDefault, slices.Values([]store.SystemGraphRecord{vtGraph(`{"edges":[{"from":"a","to":"b"}],"more":0}`, `{"a":2}`)})),
			tx.ReplaceSystemGraphs(vtFeature, slices.Values([]store.SystemGraphRecord{vtGraph(`{"edges":[],"more":0}`, `{}`)})))
	})
	g, err := f.Reader.SystemGraph(ctx, vtDefault)
	NoErr(t, err, "SystemGraph")
	if string(g.Graph) != `{"edges":[{"from":"a","to":"b"}],"more":0}` || string(g.DecisionCounts) != `{"a":2}` || !g.BuiltAt.Equal(vtAsOf) {
		t.Fatalf("round trip: %+v", g)
	}
	c, err := f.Reader.SystemDecisionCounts(ctx, vtDefault)
	NoErr(t, err, "SystemDecisionCounts")
	if string(c) != `{"a":2}` {
		t.Fatalf("counts %s", c)
	}

	// Replacing keeps one row; the other snapshot's graph is untouched.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceSystemGraphs(vtDefault, slices.Values([]store.SystemGraphRecord{vtGraph(`{"edges":[],"more":3}`, `{}`)}))
	})
	g, err = f.Reader.SystemGraph(ctx, vtDefault)
	NoErr(t, err, "SystemGraph after replace")
	if string(g.Graph) != `{"edges":[],"more":3}` {
		t.Fatalf("replace: %+v", g)
	}
	other, err := f.Reader.SystemGraph(ctx, vtFeature)
	NoErr(t, err, "SystemGraph of the feature snapshot")
	if string(other.Graph) != `{"edges":[],"more":0}` {
		t.Fatalf("the feature snapshot's graph changed: %+v", other)
	}

	// An empty replace removes it again.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceSystemGraphs(vtDefault, slices.Values([]store.SystemGraphRecord{}))
	})
	_, err = f.Reader.SystemGraph(ctx, vtDefault)
	IsErr(t, err, store.ErrNotFound, "graph after an empty replace")
	_, err = f.Reader.SystemGraph(ctx, store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"})
	IsErr(t, err, store.ErrNotFound, "unknown snapshot")

	// Invalid JSON and two graphs are refused and write nothing.
	bad := vtGraph(`{`, `{}`)
	if err := vtUpdate(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceSystemGraphs(vtDefault, slices.Values([]store.SystemGraphRecord{bad}))
	}); err == nil {
		t.Fatal("a graph that is not JSON was accepted")
	}
	err = vtUpdate(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceSystemGraphs(vtDefault, slices.Values([]store.SystemGraphRecord{vtGraph(`{}`, `{}`), vtGraph(`{}`, `{}`)}))
	})
	if err == nil {
		t.Fatal("two graphs for one snapshot were accepted")
	}
	if _, err := f.Reader.SystemGraph(ctx, vtDefault); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused replace stored a graph: %v", err)
	}
}

func vtWatch(decision, id, kind, pattern string, ordinal int) store.DecisionWatchRecord {
	return store.DecisionWatchRecord{DecisionKey: decision, ID: id, Kind: kind, Pattern: pattern,
		Text: "Plumb will tell you if " + pattern + " starts being used here", Ordinal: ordinal}
}

// vtDecisionWatches: suggested watches are read back per decision (by ordinal) and over the whole snapshot (paged by
// decision then id); a replace is exact; a decision with none is absent; snapshots are separate.
func vtDecisionWatches(t *testing.T, f *ViewFixture) {
	ctx := t.Context()
	got, err := f.Reader.DecisionWatches(ctx, vtDefault, []string{"d1"})
	NoErr(t, err, "DecisionWatches before any row")
	if len(got) != 0 {
		t.Fatalf("watches before any write: %+v", got)
	}
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceDecisionWatches(vtDefault, slices.Values([]store.DecisionWatchRecord{
				vtWatch("d2", "w_c", "keyword", "binnacle", 0),
				vtWatch("d1", "w_b", "keyword", "memcached", 1),
				vtWatch("d1", "w_a", "package", "ioredis", 0),
				vtWatch("d1", "w_d", "path_glob", "src/legacy/**", 2),
				vtWatch("d1", "w_e", "import", "github.com/x/y", 3),
			})),
			tx.ReplaceDecisionWatches(vtFeature, slices.Values([]store.DecisionWatchRecord{vtWatch("d1", "w_a", "package", "other", 0)})))
	})
	got, err = f.Reader.DecisionWatches(ctx, vtDefault, []string{"d1", "d2", "none"})
	NoErr(t, err, "DecisionWatches")
	var order []string
	for _, w := range got {
		order = append(order, w.DecisionKey+"/"+w.ID)
	}
	if want := []string{"d1/w_a", "d1/w_b", "d1/w_d", "d1/w_e", "d2/w_c"}; !slices.Equal(order, want) {
		t.Fatalf("order by decision then ordinal: %v, want %v", order, want)
	}
	if got[0].Kind != "package" || got[0].Pattern != "ioredis" || got[0].Text == "" || got[0].Ordinal != 0 {
		t.Fatalf("round trip: %+v", got[0])
	}
	if only, err := f.Reader.DecisionWatches(ctx, vtDefault, []string{"d2"}); err != nil || len(only) != 1 {
		t.Fatalf("one decision: %+v %v", only, err)
	}
	if none, err := f.Reader.DecisionWatches(ctx, vtDefault, nil); err != nil || len(none) != 0 {
		t.Fatalf("no keys: %+v %v", none, err)
	}
	tooMany := make([]string, store.MaxDecisionWatchKeys+1)
	for i := range tooMany {
		tooMany[i] = "k"
	}
	if _, err := f.Reader.DecisionWatches(ctx, vtDefault, tooMany); err == nil {
		t.Fatal("more than MaxDecisionWatchKeys decisions in one read was accepted")
	}
	_, err = f.Reader.DecisionWatches(ctx, store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, []string{"d1"})
	IsErr(t, err, store.ErrNotFound, "unknown snapshot")

	// All of them, two at a time, ordered by decision then watch id.
	var all []string
	page := store.Page{Limit: 2}
	for {
		rows, next, err := f.Reader.AllDecisionWatches(ctx, vtDefault, page)
		NoErr(t, err, "AllDecisionWatches")
		if len(rows) > 2 {
			t.Fatalf("a page of %d rows with Limit 2", len(rows))
		}
		for _, w := range rows {
			all = append(all, w.DecisionKey+"/"+w.ID)
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if want := []string{"d1/w_a", "d1/w_b", "d1/w_d", "d1/w_e", "d2/w_c"}; !slices.Equal(all, want) {
		t.Fatalf("paged listing %v, want %v", all, want)
	}
	_, _, err = f.Reader.AllDecisionWatches(ctx, vtDefault, store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "junk cursor")

	// The feature snapshot kept its own rows; an exact replace drops what is not listed; empty removes all.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceDecisionWatches(vtDefault, slices.Values([]store.DecisionWatchRecord{vtWatch("d1", "w_a", "package", "ioredis", 0)}))
	})
	if rows, _, _ := f.Reader.AllDecisionWatches(ctx, vtDefault, store.Page{}); len(rows) != 1 {
		t.Fatalf("after an exact replace: %+v", rows)
	}
	if rows, _, _ := f.Reader.AllDecisionWatches(ctx, vtFeature, store.Page{}); len(rows) != 1 || rows[0].Pattern != "other" {
		t.Fatalf("the feature snapshot's watches changed: %+v", rows)
	}
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceDecisionWatches(vtDefault, slices.Values([]store.DecisionWatchRecord{}))
	})
	if rows, _, _ := f.Reader.AllDecisionWatches(ctx, vtDefault, store.Page{}); len(rows) != 0 {
		t.Fatalf("after an empty replace: %+v", rows)
	}
}

// vtDecisionWatchesInvalid: a bad row refuses the whole replace and leaves the previous rows.
func vtDecisionWatchesInvalid(t *testing.T, f *ViewFixture) {
	ctx := t.Context()
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceDecisionWatches(vtDefault, slices.Values([]store.DecisionWatchRecord{vtWatch("d1", "w_a", "package", "ioredis", 0)}))
	})
	cases := map[string][]store.DecisionWatchRecord{
		"unknown kind":    {vtWatch("d1", "w_x", "regex", "x+", 0)},
		"no decision key": {vtWatch("", "w_x", "keyword", "x", 0)},
		"no id":           {vtWatch("d1", "", "keyword", "x", 0)},
		"no pattern":      {vtWatch("d1", "w_x", "keyword", "", 0)},
		"no words":        {func() store.DecisionWatchRecord { w := vtWatch("d1", "w_x", "keyword", "x", 0); w.Text = ""; return w }()},
		"duplicate watch": {vtWatch("d1", "w_x", "keyword", "x", 0), vtWatch("d1", "w_x", "keyword", "y", 1)},
	}
	for name, rows := range cases {
		if err := vtUpdate(t, f, func(tx store.ViewTx) error {
			return tx.ReplaceDecisionWatches(vtDefault, slices.Values(rows))
		}); err == nil {
			t.Errorf("%s: the replace was accepted", name)
		}
	}
	// The same watch id under two decisions is fine: the key is the pair.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceDecisionWatches(vtDefault, slices.Values([]store.DecisionWatchRecord{
			vtWatch("d1", "w_same", "keyword", "x", 0), vtWatch("d2", "w_same", "keyword", "x", 0)}))
	})
	got, _, err := f.Reader.AllDecisionWatches(ctx, vtDefault, store.Page{})
	NoErr(t, err, "AllDecisionWatches")
	if len(got) != 2 {
		t.Fatalf("watches %+v", got)
	}
}
