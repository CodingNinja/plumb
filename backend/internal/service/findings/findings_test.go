package findings_test

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/findings"
	"plumb.app/backend/internal/service/judge"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type harness struct {
	t    *testing.T
	env  *daemontest.Env
	cat  *kit.Catalogue
	user gen.Principal
	n    int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, "entropy-small/telltale")
	var contribs []kit.Contribution
	for _, f := range append(findings.Contributions(), judge.Contributions()...) {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := server.LocalOwner("tester")
	return &harness{t: t, env: env, cat: cat, user: user}
}

func (h *harness) call(method string, params map[string]any, out any) error {
	h.t.Helper()
	if spec, _ := gen.LookupOp(method); spec.Idempotent && params["_meta"] == nil {
		h.n++
		params["_meta"] = map[string]any{"idempotency_key": fmt.Sprintf("key-%d", h.n)}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), &h.user, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	return json.Unmarshal(b, out)
}

func (h *harness) must(method string, params map[string]any, out any) {
	h.t.Helper()
	if err := h.call(method, params, out); err != nil {
		h.t.Fatalf("%s: %v", method, err)
	}
}

func (h *harness) scope() map[string]any {
	return map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "default"}
}

// stored lists the findings the FindingReader holds in the default snapshot.
func (h *harness) stored() []store.FindingRecord {
	h.t.Helper()
	fr, ok := kit.As[store.FindingReader](h.env.Repo.Index())
	if !ok {
		h.t.Fatal("the repository's index handle is not a FindingReader")
	}
	var key store.SnapshotKey
	for page := (store.Page{}).Normalize(); ; {
		snaps, next, err := h.env.Repo.Index().Snapshots(h.t.Context(), page)
		if err != nil {
			h.t.Fatal(err)
		}
		for i := range snaps {
			if snaps[i].Default {
				key = snaps[i].Key
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var out []store.FindingRecord
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		recs, next, err := fr.Findings(h.t.Context(), key, store.FindingFilter{}, page)
		if err != nil {
			h.t.Fatal(err)
		}
		out = append(out, recs...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

func (h *harness) list(states ...string) gen.FindingsListResult {
	h.t.Helper()
	var res gen.FindingsListResult
	h.must(gen.MethodFindingsList, map[string]any{"scope": h.scope(), "states": states, "limit": 200}, &res)
	return res
}

// until polls cond until it holds or daemontest.WaitDeadline passes (a refresh runs in the daemon's queue, behind the
// other agents' work on a loaded machine); it returns as soon as cond holds. A hang is the failure it catches.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(daemontest.WaitDeadline)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("not within %s: %s", daemontest.WaitDeadline, what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (h *harness) needsYou() []gen.TodayItem {
	h.t.Helper()
	var res gen.TodayListResult
	h.must(gen.MethodTodayList, map[string]any{"repo_id": h.env.Repo.ID().String(), "section": "needs_you", "limit": 200}, &res)
	return res.Items
}

func open(s string) bool { return s == "confirmed" || s == "suspected" }

func TestListMatchesTheFindingReader(t *testing.T) {
	h := newHarness(t)
	recs := h.stored()
	if len(recs) == 0 {
		t.Skip("the fixture's index holds no findings")
	}
	var want []string
	for i := range recs {
		if open(recs[i].DefaultState) {
			want = append(want, h.env.Repo.ID().String()+"."+recs[i].Fingerprint)
		}
	}
	res := h.list()
	var got []string
	for i := range res.Findings {
		got = append(got, res.Findings[i].FindingID)
		if res.Findings[i].Title == "" || res.Findings[i].RuleID == "" {
			t.Errorf("finding %s has no title or rule id: %+v", res.Findings[i].FindingID, res.Findings[i])
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("findings.list = %v, the FindingReader holds %v", got, want)
	}
	var d gen.FindingDetail
	h.must(gen.MethodFindingsGet, map[string]any{"finding_id": got[0]}, &d)
	if d.Finding.FindingID != got[0] || d.EvidenceHash == "" {
		t.Errorf("findings.get = %+v", d)
	}
	var sum gen.TodaySummary
	h.must(gen.MethodTodayGet, map[string]any{"repo_id": h.env.Repo.ID().String()}, &sum)
	if int(sum.NeedsYouCount) != len(h.needsYou()) {
		t.Errorf("today.get needs_you_count %d, today.list has %d", sum.NeedsYouCount, len(h.needsYou()))
	}
}

func TestSetStateRoundTrip(t *testing.T) {
	h := newHarness(t)
	res := h.list()
	if len(res.Findings) == 0 {
		t.Skip("the fixture's index holds no findings")
	}
	f := res.Findings[0]
	var d gen.FindingDetail
	h.must(gen.MethodFindingsGet, map[string]any{"finding_id": f.FindingID}, &d)

	var stale gen.JudgmentResult
	err := h.call(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{f.FindingID}, "state": "dismissed", "extent": "item", "expected_evidence_hash": map[string]string{f.FindingID: "other"},
	}, &stale)
	if err == nil {
		t.Fatal("setState with a stale evidence hash succeeded")
	}

	var judged gen.JudgmentResult
	h.must(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{f.FindingID}, "state": "dismissed", "extent": "item", "expected_evidence_hash": map[string]string{f.FindingID: d.EvidenceHash},
	}, &judged)
	d = gen.FindingDetail{}
	h.must(gen.MethodFindingsGet, map[string]any{"finding_id": f.FindingID}, &d)
	if d.Finding.State != gen.FindingStateDismissed || d.Finding.StateActor != gen.StateActorHuman {
		t.Fatalf("after setState the finding is %s by %q", d.Finding.State, d.Finding.StateActor)
	}
	until(t, "the dismissed finding leaves NEEDS YOU after the L2 refresh", func() bool {
		return !slices.ContainsFunc(h.needsYou(), func(it gen.TodayItem) bool { return it.FindingID == f.FindingID })
	})

	var undone gen.JudgmentResult
	h.must(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": judged.JudgmentID}, &undone)
	d = gen.FindingDetail{}
	h.must(gen.MethodFindingsGet, map[string]any{"finding_id": f.FindingID}, &d)
	if d.Finding.State != f.State || d.Finding.StateActor != f.StateActor || d.Finding.StateReason != f.StateReason {
		t.Fatalf("after undo the finding is %s by %q (%q), want %s by %q (%q) as before", d.Finding.State, d.Finding.StateActor,
			d.Finding.StateReason, f.State, f.StateActor, f.StateReason)
	}
	until(t, "the restored finding is back in NEEDS YOU after the L2 refresh", func() bool {
		return slices.ContainsFunc(h.needsYou(), func(it gen.TodayItem) bool { return it.FindingID == f.FindingID })
	})
}

func TestAckLeavesNeedsYouAndSnoozeComesBack(t *testing.T) {
	h := newHarness(t)
	items := h.needsYou()
	if len(items) < 2 {
		t.Skip("the fixture's index has fewer than two Today items")
	}
	var res gen.JudgmentResult
	h.must(gen.MethodTodayAck, map[string]any{"item_ids": []string{items[0].ItemID}, "mode": "done"}, &res)
	h.must(gen.MethodTodayAck, map[string]any{
		"item_ids": []string{items[1].ItemID}, "mode": "snooze", "until": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	}, &res)
	for _, it := range h.needsYou() {
		if it.ItemID == items[0].ItemID || it.ItemID == items[1].ItemID {
			t.Errorf("item %s is still in NEEDS YOU", it.ItemID)
		}
	}
	var later gen.TodayListResult
	h.must(gen.MethodTodayList, map[string]any{"repo_id": h.env.Repo.ID().String(), "section": "later"}, &later)
	if len(later.Items) != 1 || later.Items[0].ItemID != items[1].ItemID {
		t.Errorf("LATER = %v, want the snoozed item", later.Items)
	}
	var sum gen.TodaySummary
	h.must(gen.MethodTodayGet, map[string]any{"repo_id": h.env.Repo.ID().String()}, &sum)
	if int(sum.NeedsYouCount) != len(items)-2 || sum.LaterCount != 1 || sum.ResolvedWeek.Total != 1 {
		t.Errorf("summary needs %d later %d resolved %d, want %d 1 1", sum.NeedsYouCount, sum.LaterCount, sum.ResolvedWeek.Total, len(items)-2)
	}
}

func TestPinsPointAtTheFindingsLines(t *testing.T) {
	h := newHarness(t)
	var provider kit.OverlayProvider
	for _, p := range kit.All[kit.OverlayProvider](h.cat) {
		provider = p
	}
	if provider == nil {
		t.Fatal("no OverlayProvider registered")
	}
	snap, err := kit.ResolveScope(t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, rec := range h.stored() {
		if !open(rec.DefaultState) || rec.Subject.Kind != "doc" || rec.Subject.Line <= 0 {
			continue
		}
		file, err := h.env.Repo.Readers().Overlays.EffectiveFile(t.Context(), snap.Key, mustPath(t, rec.Subject.Path))
		if err != nil {
			t.Fatal(err)
		}
		var uid core.DocUID
		if uid, err = core.ParseDocUID(rec.Subject.ID); err != nil {
			t.Fatal(err)
		}
		pins, _, err := provider.Overlays(t.Context(), h.env.Repo, snap, uid, file.Content, store.Page{Limit: 200})
		if err != nil {
			t.Fatal(err)
		}
		want := h.env.Repo.ID().String() + "." + rec.Fingerprint
		i := slices.IndexFunc(pins, func(p gen.ReaderOverlay) bool { return p.FindingID == want })
		if i < 0 {
			t.Fatalf("no pin for finding %s on %s (pins %+v)", want, rec.Subject.Path, pins)
		}
		p := pins[i]
		if p.OverlayKind != gen.OverlayKindFinding || p.BlockID == "" || int(p.Range.StartLine) != rec.Subject.Line {
			t.Errorf("pin %+v does not point at line %d of %s", p, rec.Subject.Line, rec.Subject.Path)
		}
		checked++
	}
	if checked == 0 {
		t.Skip("the fixture has no open finding with a document line")
	}
}

func TestCountsFillTheSidebarAndTheRow(t *testing.T) {
	h := newHarness(t)
	snap, err := kit.ResolveScope(t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	s := gen.ReposSummary{Counts: gen.SidebarCounts{NotComputed: []string{"today", "findings", "systems"}}}
	row := gen.RepoRow{Health: gen.RepoHealthUnknown, NotComputed: []string{"needs_you_count"}}
	for _, c := range kit.All[kit.SummaryCounter](h.cat) {
		if err := c.CountSummary(t.Context(), h.env.Repo, snap, &s); err != nil {
			t.Fatal(err)
		}
		if err := c.CountRow(t.Context(), h.env.Repo, &row); err != nil {
			t.Fatal(err)
		}
	}
	if int(s.Counts.Findings) != len(h.list().Findings) || int(s.Counts.Today) != len(h.needsYou()) || int(row.NeedsYouCount) != len(h.needsYou()) {
		t.Errorf("counts findings %d today %d row %d", s.Counts.Findings, s.Counts.Today, row.NeedsYouCount)
	}
	if !slices.Equal(s.Counts.NotComputed, []string{"systems"}) || len(row.NotComputed) != 0 || row.Health == gen.RepoHealthUnknown {
		t.Errorf("not_computed %v row %+v", s.Counts.NotComputed, row)
	}
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The sidebar's open total, its "possible" part and the Findings page's confirmed and suspected counts are the same
// numbers, also after checks are turned off in Settings (the sidebar says "N need a look · M possible").
func TestSidebarFindingsSplitAgreesWithThePage(t *testing.T) {
	h := newHarness(t)
	snap, err := kit.ResolveScope(t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	sidebar := func() gen.SidebarCounts {
		t.Helper()
		var s gen.ReposSummary
		for _, c := range kit.All[kit.SummaryCounter](h.cat) {
			if err := c.CountSummary(t.Context(), h.env.Repo, snap, &s); err != nil {
				t.Fatal(err)
			}
		}
		return s.Counts
	}
	agree := func(when string) gen.SidebarCounts {
		t.Helper()
		page, side := h.list().Counts, sidebar()
		if side.Findings != page.Confirmed+page.Suspected || side.FindingsPossible != page.Suspected {
			t.Errorf("%s: sidebar open %d possible %d; page confirmed %d suspected %d", when, side.Findings, side.FindingsPossible, page.Confirmed, page.Suspected)
		}
		return side
	}
	before := agree("all checks on")
	if before.Findings == 0 {
		t.Skip("the fixture has no open finding")
	}
	var names []string
	recs := h.stored()
	for i := range recs {
		if open(recs[i].DefaultState) {
			names = append(names, recs[i].Rule.Name())
		}
	}
	if _, err := h.env.Daemon.UpdateSettings(t.Context(), cs.ScopeService, "", []cs.Change{{Key: cs.ChecksOff, Value: names}}, ""); err != nil {
		t.Fatal(err)
	}
	after := agree("checks off")
	if len(names) > 0 && after.Findings >= before.Findings {
		t.Errorf("turning %d checks off left the sidebar total at %d (was %d)", len(names), after.Findings, before.Findings)
	}
}
