package storetest

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
)

// RunViewStoreEdges runs the edge cases, error paths and determinism checks of the view store contract that
// RunViewStore does not cover.
func RunViewStoreEdges(t *testing.T, open func(t *testing.T) ViewFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *ViewFixture)
	}{
		{"CochangeRejectsBadRows", vtCochangeInvalid},
		{"CochangeReplaceIsPerDocument", vtCochangePerDoc},
		{"CochangeUnknownDocIsEmpty", vtCochangeEmpty},
		{"CallbackErrorWritesNothing", vtCallbackError},
		{"FailedReplaceKeepsOldRows", vtFailedReplaceKeeps},
		{"ChangeReportsIdempotentAndBothVersionsKeyed", vtReportsIdempotent},
		{"ChangeReportRejectsBadInput", vtReportInvalid},
		{"InputOrderDoesNotChangeReads", vtOrderIndependent},
		{"BriefingStagesAndDuplicates", vtBriefingStages},
		{"HealthReportsRejectBadInput", vtHealthInvalid},
		{"CapsulesRejectBadInput", vtCapsuleInvalid},
		{"CapsulePagingCoversAllOnce", vtCapsulePaging},
		{"SnapshotsAreIndependentForBriefingsAndHealth", vtSnapshotIndependence},
		{"BuiltAtIsTheRecordsOwn", vtBuiltAt},
		{"ReadsOfUnknownSnapshotsAndMissing", vtMissing},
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

func vtCoRow(kind store.CochangeScope, id string) store.CochangeRecord {
	return store.CochangeRecord{DocID: "d1", ScopeKind: kind, ScopeID: id, ScopeChanges: 3, CoUpdates: 1, PUpdate: 0.5, Lift: 1, ThroughCommitOID: "c1"}
}

func vtExpectReject(t *testing.T, f *ViewFixture, what string, fn func(tx store.ViewTx) error) {
	t.Helper()
	if err := vtUpdate(t, f, fn); err == nil {
		t.Errorf("%s: Update succeeded", what)
	}
}

func vtCochangeInvalid(t *testing.T, f *ViewFixture) {
	mut := func(m func(*store.CochangeRecord)) func(tx store.ViewTx) error {
		return func(tx store.ViewTx) error {
			r := vtCoRow(store.CochangeFile, "a.go")
			m(&r)
			return tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{r}))
		}
	}
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{vtCoRow(store.CochangeFile, "keep.go")}))
	})
	vtExpectReject(t, f, "empty scope id", mut(func(r *store.CochangeRecord) { r.ScopeID = "" }))
	vtExpectReject(t, f, "negative scope changes", mut(func(r *store.CochangeRecord) { r.ScopeChanges = -1 }))
	vtExpectReject(t, f, "negative co-updates", mut(func(r *store.CochangeRecord) { r.CoUpdates = -1 }))
	vtExpectReject(t, f, "negative missed", mut(func(r *store.CochangeRecord) { r.MissedSinceDocChange = -1 }))
	vtExpectReject(t, f, "p_update above 1", mut(func(r *store.CochangeRecord) { r.PUpdate = 1.01 }))
	vtExpectReject(t, f, "p_update below 0", mut(func(r *store.CochangeRecord) { r.PUpdate = -0.01 }))
	vtExpectReject(t, f, "p_update NaN", mut(func(r *store.CochangeRecord) { r.PUpdate = math.NaN() }))
	vtExpectReject(t, f, "lift NaN", mut(func(r *store.CochangeRecord) { r.Lift = math.NaN() }))
	vtExpectReject(t, f, "negative lift", mut(func(r *store.CochangeRecord) { r.Lift = -1 }))
	vtExpectReject(t, f, "no through commit", mut(func(r *store.CochangeRecord) { r.ThroughCommitOID = "" }))
	vtExpectReject(t, f, "duplicate scope", func(tx store.ViewTx) error {
		return tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{vtCoRow(store.CochangeFile, "x"), vtCoRow(store.CochangeFile, "x")}))
	})
	// The same id under two kinds is not a duplicate.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCochange("d2", slices.Values([]store.CochangeRecord{vtCoRow(store.CochangeFile, "x"), vtCoRow(store.CochangeSubsystem, "x")}))
	})
	rows, _, err := f.Reader.Cochange(t.Context(), "d1", store.Page{})
	NoErr(t, err, "Cochange")
	if len(rows) != 1 || rows[0].ScopeID != "keep.go" {
		t.Fatalf("rejected replaces changed d1: %+v", rows)
	}
}

func vtCochangePerDoc(t *testing.T, f *ViewFixture) {
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{vtCoRow(store.CochangeFile, "a")})),
			tx.ReplaceCochange("d2", slices.Values([]store.CochangeRecord{vtCoRow(store.CochangeFile, "b")})))
	})
	vtMust(t, f, func(tx store.ViewTx) error { return tx.ReplaceCochange("d1", slices.Values([]store.CochangeRecord{})) })
	r1, _, err := f.Reader.Cochange(t.Context(), "d1", store.Page{})
	NoErr(t, err, "Cochange d1")
	r2, _, err := f.Reader.Cochange(t.Context(), "d2", store.Page{})
	NoErr(t, err, "Cochange d2")
	if len(r1) != 0 || len(r2) != 1 {
		t.Fatalf("replace of d1 touched d2: %d %d", len(r1), len(r2))
	}
}

func vtCochangeEmpty(t *testing.T, f *ViewFixture) {
	rows, next, err := f.Reader.Cochange(t.Context(), "nobody", store.Page{})
	NoErr(t, err, "Cochange")
	if len(rows) != 0 || next != "" {
		t.Fatalf("unknown doc: %+v %q", rows, next)
	}
}

func vtCallbackError(t *testing.T, f *ViewFixture) {
	mark := idxFeed(t, f.Index)
	boom := errors.New("boom")
	err := vtUpdate(t, f, func(tx store.ViewTx) error {
		NoErr(t, tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("a", 1500)})), "record")
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Update returned %v, want the callback error", err)
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("callback error wrote %d feed rows", len(rows))
	}
	got, _, err := f.Reader.Capsules(t.Context(), vtDefault, store.Page{})
	NoErr(t, err, "Capsules")
	if len(got) != 0 {
		t.Fatalf("callback error left capsules: %+v", got)
	}
}

func vtFailedReplaceKeeps(t *testing.T, f *ViewFixture) {
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{{Stage: store.BriefingDeterministic, JSON: []byte(`{"v":1}`), BuiltAt: vtAsOf}})),
			tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{{ComputedAt: vtAsOf, Metrics: []byte(`{}`), Counts: []byte(`{}`), Headline: "h"}})))
	})
	vtExpectReject(t, f, "briefing with bad json", func(tx store.ViewTx) error {
		return tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{{Stage: store.BriefingDeterministic, JSON: []byte(`{"v":2}`), BuiltAt: vtAsOf}, {Stage: store.BriefingOnDevice, JSON: []byte(`nope`)}}))
	})
	vtExpectReject(t, f, "health with bad json", func(tx store.ViewTx) error {
		return tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{{ComputedAt: vtAsOf, Metrics: []byte(`{`), Counts: []byte(`{}`)}}))
	})
	b, err := f.Reader.Briefing(t.Context(), vtDefault, store.BriefingDeterministic)
	NoErr(t, err, "Briefing")
	if string(b.JSON) != `{"v":1}` {
		t.Fatalf("failed replace changed the briefing: %s", b.JSON)
	}
	h, _, err := f.Reader.HealthReports(t.Context(), vtDefault, store.Page{})
	NoErr(t, err, "HealthReports")
	if len(h) != 1 || h[0].Headline != "h" {
		t.Fatalf("failed replace changed health reports: %+v", h)
	}
}

func vtReportsIdempotent(t *testing.T, f *ViewFixture) {
	put := func() {
		vtMust(t, f, func(tx store.ViewTx) error {
			return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{vtReport("a", "b", 3)}))
		})
	}
	put()
	put()
	got, err := f.Reader.ChangeReport(t.Context(), "a", "b", 3)
	NoErr(t, err, "ChangeReport")
	if got.OldContentOID != "a" || got.NewContentOID != "b" {
		t.Fatalf("report %+v", got)
	}
	// The pair is directional.
	_, err = f.Reader.ChangeReport(t.Context(), "b", "a", 3)
	IsErr(t, err, store.ErrNotFound, "reversed pair")
	// Ratio bounds 0 and 1 are valid.
	for _, ratio := range []float64{0, 1} {
		r := vtReport("lo", "hi", 1)
		r.RewriteRatio = ratio
		vtMust(t, f, func(tx store.ViewTx) error { return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{r})) })
		g, err := f.Reader.ChangeReport(t.Context(), "lo", "hi", 1)
		NoErr(t, err, "ChangeReport bound")
		if g.RewriteRatio != ratio {
			t.Fatalf("ratio %v read back %v", ratio, g.RewriteRatio)
		}
	}
	// An empty batch is valid.
	vtMust(t, f, func(tx store.ViewTx) error { return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{})) })
}

func vtReportInvalid(t *testing.T, f *ViewFixture) {
	mut := func(m func(*store.ChangeReportRecord)) func(tx store.ViewTx) error {
		return func(tx store.ViewTx) error {
			r := vtReport("a", "b", 1)
			m(&r)
			return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{r}))
		}
	}
	vtExpectReject(t, f, "no old oid", mut(func(r *store.ChangeReportRecord) { r.OldContentOID = "" }))
	vtExpectReject(t, f, "no new oid", mut(func(r *store.ChangeReportRecord) { r.NewContentOID = "" }))
	vtExpectReject(t, f, "zero rule version", mut(func(r *store.ChangeReportRecord) { r.RuleVersion = 0 }))
	vtExpectReject(t, f, "negative rule version", mut(func(r *store.ChangeReportRecord) { r.RuleVersion = -1 }))
	vtExpectReject(t, f, "invalid json", mut(func(r *store.ChangeReportRecord) { r.Report = []byte(`{`) }))
	vtExpectReject(t, f, "nil report", mut(func(r *store.ChangeReportRecord) { r.Report = nil }))
	vtExpectReject(t, f, "negative ratio", mut(func(r *store.ChangeReportRecord) { r.RewriteRatio = -0.1 }))
	vtExpectReject(t, f, "NaN ratio", mut(func(r *store.ChangeReportRecord) { r.RewriteRatio = math.NaN() }))
	// A bad report after a good one in the same call stores neither.
	vtExpectReject(t, f, "good then bad", func(tx store.ViewTx) error {
		bad := vtReport("c", "d", 1)
		bad.RewriteRatio = 5
		return tx.PutChangeReports(slices.Values([]store.ChangeReportRecord{vtReport("a", "b", 1), bad}))
	})
	_, err := f.Reader.ChangeReport(t.Context(), "a", "b", 1)
	IsErr(t, err, store.ErrNotFound, "good report of a rejected batch")
}

// vtDump reads every row the store holds for the snapshot and doc used by the order check, as one comparable string.
func vtDump(t *testing.T, f *ViewFixture, doc string) []string {
	t.Helper()
	var out []string
	co, _, err := f.Reader.Cochange(t.Context(), doc, store.Page{})
	NoErr(t, err, "Cochange")
	for _, r := range co {
		out = append(out, "co "+string(r.ScopeKind)+" "+r.ScopeID)
	}
	caps, _, err := f.Reader.Capsules(t.Context(), vtDefault, store.Page{})
	NoErr(t, err, "Capsules")
	for _, c := range caps {
		out = append(out, "cap "+c.Subsystem+" "+string(rune('0'+c.BudgetTokens/1000)))
	}
	hs, _, err := f.Reader.HealthReports(t.Context(), vtDefault, store.Page{})
	NoErr(t, err, "HealthReports")
	for _, h := range hs {
		out = append(out, "h "+h.ComputedAt.UTC().Format(time.RFC3339))
	}
	return out
}

func vtOrderIndependent(t *testing.T, f *ViewFixture) {
	co := []store.CochangeRecord{vtCoRow(store.CochangeSubsystem, "b"), vtCoRow(store.CochangeFile, "z"), vtCoRow(store.CochangeFile, "a")}
	caps := []store.CapsuleRecord{vtCapsule("b", 2000), vtCapsule("a", 4000), vtCapsule("a", 1000)}
	hs := []store.HealthReportRecord{
		{ComputedAt: vtAsOf, Metrics: []byte(`{}`), Counts: []byte(`{}`)},
		{ComputedAt: vtAsOf.Add(time.Hour), Metrics: []byte(`{}`), Counts: []byte(`{}`)},
		{ComputedAt: vtAsOf.Add(-time.Hour), Metrics: []byte(`{}`), Counts: []byte(`{}`)}}
	write := func(co []store.CochangeRecord, caps []store.CapsuleRecord, hs []store.HealthReportRecord) {
		vtMust(t, f, func(tx store.ViewTx) error {
			return errors.Join(tx.ReplaceCochange("d1", slices.Values(co)), tx.ReplaceCapsules(vtDefault, slices.Values(caps)),
				tx.ReplaceHealthReports(vtDefault, slices.Values(hs)))
		})
	}
	write(co, caps, hs)
	first := vtDump(t, f, "d1")
	slices.Reverse(co)
	slices.Reverse(caps)
	slices.Reverse(hs)
	write(co, caps, hs)
	second := vtDump(t, f, "d1")
	if !slices.Equal(first, second) || len(first) != 9 {
		t.Fatalf("read order depends on input order:\n%v\n%v", first, second)
	}
	want := []string{"cap a 1", "cap a 4", "cap b 2"}
	if !slices.Equal(first[3:6], want) {
		t.Fatalf("capsule order %v", first[3:6])
	}
	if first[6] != "h 2026-11-01T01:00:00Z" || first[8] != "h 2026-10-31T23:00:00Z" {
		t.Fatalf("health not newest first: %v", first[6:])
	}
}

func vtBriefingStages(t *testing.T, f *ViewFixture) {
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{
			{Stage: store.BriefingOnDevice, JSON: []byte(`{"d":1}`), BuiltAt: vtAsOf.Add(time.Minute)},
			{Stage: store.BriefingDeterministic, JSON: []byte(`{"d":0}`), BuiltAt: vtAsOf}}))
	})
	for stage, want := range map[store.BriefingStage]string{store.BriefingDeterministic: `{"d":0}`, store.BriefingOnDevice: `{"d":1}`} {
		b, err := f.Reader.Briefing(t.Context(), vtDefault, stage)
		NoErr(t, err, "Briefing")
		if string(b.JSON) != want || b.Stage != stage {
			t.Fatalf("stage %s: %+v", stage, b)
		}
	}
	vtExpectReject(t, f, "duplicate stage", func(tx store.ViewTx) error {
		return tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{
			{Stage: store.BriefingOnDevice, JSON: []byte(`{}`)}, {Stage: store.BriefingOnDevice, JSON: []byte(`{}`)}}))
	})
	vtExpectReject(t, f, "briefing invalid json", func(tx store.ViewTx) error {
		return tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{{Stage: store.BriefingOnDevice, JSON: []byte(`x`)}}))
	})
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{{Stage: store.BriefingDeterministic, JSON: []byte(`{}`), BuiltAt: vtAsOf}}))
	})
	_, err := f.Reader.Briefing(t.Context(), vtDefault, store.BriefingOnDevice)
	IsErr(t, err, store.ErrNotFound, "stage dropped by replace")
}

func vtHealthInvalid(t *testing.T, f *ViewFixture) {
	ok := func() store.HealthReportRecord {
		return store.HealthReportRecord{ComputedAt: vtAsOf, Metrics: []byte(`{}`), Counts: []byte(`{}`)}
	}
	vtExpectReject(t, f, "duplicate computed-at", func(tx store.ViewTx) error {
		return tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{ok(), ok()}))
	})
	vtExpectReject(t, f, "bad counts", func(tx store.ViewTx) error {
		r := ok()
		r.Counts = []byte(`[`)
		return tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{r}))
	})
	vtExpectReject(t, f, "unknown snapshot kind", func(tx store.ViewTx) error {
		return tx.ReplaceHealthReports(store.SnapshotKey{Kind: "bogus", Name: "x"}, slices.Values([]store.HealthReportRecord{}))
	})
	vtExpectReject(t, f, "unknown snapshot", func(tx store.ViewTx) error {
		return tx.ReplaceHealthReports(store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, slices.Values([]store.HealthReportRecord{}))
	})
}

func vtCapsuleInvalid(t *testing.T, f *ViewFixture) {
	mut := func(m func(*store.CapsuleRecord)) func(tx store.ViewTx) error {
		return func(tx store.ViewTx) error {
			c := vtCapsule("a", 1500)
			m(&c)
			return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{c}))
		}
	}
	vtExpectReject(t, f, "no subsystem", mut(func(c *store.CapsuleRecord) { c.Subsystem = "" }))
	vtExpectReject(t, f, "no hash", mut(func(c *store.CapsuleRecord) { c.CapsuleHash = "" }))
	vtExpectReject(t, f, "zero budget", mut(func(c *store.CapsuleRecord) { c.BudgetTokens = 0 }))
	vtExpectReject(t, f, "negative budget", mut(func(c *store.CapsuleRecord) { c.BudgetTokens = -5 }))
	vtExpectReject(t, f, "negative estimate", mut(func(c *store.CapsuleRecord) { c.TokenEstimate = -1 }))
	vtExpectReject(t, f, "unknown kind", func(tx store.ViewTx) error {
		return tx.ReplaceCapsules(store.SnapshotKey{Kind: "bogus", Name: "x"}, slices.Values([]store.CapsuleRecord{}))
	})
	// Same subsystem at two budgets and two subsystems at one budget are distinct keys.
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{vtCapsule("a", 1), vtCapsule("a", 2), vtCapsule("b", 1)}))
	})
}

func vtCapsulePaging(t *testing.T, f *ViewFixture) {
	var in []store.CapsuleRecord
	for _, s := range []string{"e", "c", "a", "d", "b"} {
		in = append(in, vtCapsule(s, 1500), vtCapsule(s, 500))
	}
	vtMust(t, f, func(tx store.ViewTx) error { return tx.ReplaceCapsules(vtDefault, slices.Values(in)) })
	for _, limit := range []int{1, 3, 10, 100} {
		var keys []string
		var cur store.Cursor
		for pages := 0; ; pages++ {
			if pages > 20 {
				t.Fatalf("limit %d: paging does not end", limit)
			}
			got, next, err := f.Reader.Capsules(t.Context(), vtDefault, store.Page{Cursor: cur, Limit: limit})
			NoErr(t, err, "Capsules")
			if len(got) > limit {
				t.Fatalf("limit %d: page of %d", limit, len(got))
			}
			for _, c := range got {
				keys = append(keys, c.Subsystem+string(rune('0'+c.BudgetTokens/500)))
			}
			if next == "" {
				break
			}
			cur = next
		}
		want := []string{"a1", "a3", "b1", "b3", "c1", "c3", "d1", "d3", "e1", "e3"}
		if !slices.Equal(keys, want) {
			t.Fatalf("limit %d: %v", limit, keys)
		}
	}
}

func vtSnapshotIndependence(t *testing.T, f *ViewFixture) {
	hr := func(h string) store.HealthReportRecord {
		return store.HealthReportRecord{ComputedAt: vtAsOf, Metrics: []byte(`{}`), Counts: []byte(`{}`), Headline: h}
	}
	br := func(j string) store.BriefingRecord {
		return store.BriefingRecord{Stage: store.BriefingDeterministic, JSON: []byte(j), BuiltAt: vtAsOf}
	}
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(
			tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{hr("main")})),
			tx.ReplaceHealthReports(vtFeature, slices.Values([]store.HealthReportRecord{hr("feature")})),
			tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{br(`{"m":1}`)})),
			tx.ReplaceBriefings(vtFeature, slices.Values([]store.BriefingRecord{br(`{"f":1}`)})))
	})
	vtMust(t, f, func(tx store.ViewTx) error {
		return errors.Join(tx.ReplaceHealthReports(vtDefault, slices.Values([]store.HealthReportRecord{})),
			tx.ReplaceBriefings(vtDefault, slices.Values([]store.BriefingRecord{})))
	})
	h, _, err := f.Reader.HealthReports(t.Context(), vtFeature, store.Page{})
	NoErr(t, err, "HealthReports")
	if len(h) != 1 || h[0].Headline != "feature" {
		t.Fatalf("feature health %+v", h)
	}
	b, err := f.Reader.Briefing(t.Context(), vtFeature, store.BriefingDeterministic)
	NoErr(t, err, "Briefing")
	if string(b.JSON) != `{"f":1}` {
		t.Fatalf("feature briefing %s", b.JSON)
	}
	_, err = f.Reader.Briefing(t.Context(), vtDefault, store.BriefingDeterministic)
	IsErr(t, err, store.ErrNotFound, "emptied snapshot")
}

func vtBuiltAt(t *testing.T, f *ViewFixture) {
	at := time.Date(2020, 2, 3, 4, 5, 6, 0, time.UTC)
	c := vtCapsule("a", 1500)
	c.BuiltAt = at
	vtMust(t, f, func(tx store.ViewTx) error {
		return tx.ReplaceCapsules(vtDefault, slices.Values([]store.CapsuleRecord{c}))
	})
	got, err := f.Reader.Capsule(t.Context(), vtDefault, "a", 1500)
	NoErr(t, err, "Capsule")
	if !got.BuiltAt.Equal(at) || got.CapsuleHash != "h-a" {
		t.Fatalf("capsule %+v", got)
	}
}

func vtMissing(t *testing.T, f *ViewFixture) {
	none := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	_, err := f.Reader.Capsule(t.Context(), none, "a", 1)
	IsErr(t, err, store.ErrNotFound, "capsule of unknown snapshot")
	_, err = f.Reader.Capsule(t.Context(), vtDefault, "a", 1)
	IsErr(t, err, store.ErrNotFound, "capsule never stored")
	_, err = f.Reader.Briefing(t.Context(), none, store.BriefingDeterministic)
	IsErr(t, err, store.ErrNotFound, "briefing of unknown snapshot")
	h, next, err := f.Reader.HealthReports(t.Context(), vtDefault, store.Page{})
	NoErr(t, err, "HealthReports")
	if len(h) != 0 || next != "" {
		t.Fatalf("no reports: %+v %q", h, next)
	}
}
