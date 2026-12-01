package derive_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/lifecycle"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func namedEngine(t *testing.T, name string) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == name {
			return e
		}
	}
	t.Fatalf("the %s engine is not registered", name)
	return nil
}

func runNamed(t *testing.T, h *derivetest.Harness, name string) {
	t.Helper()
	e := namedEngine(t, name)
	spec := e.Spec()
	storetest.NoErr(t, e.Run(t.Context(), h.EnvFor(&spec)), "Run "+name)
}

func TestLifecycleSpecsValidateWithIntent(t *testing.T) {
	specs := []engine.Spec{namedEngine(t, "intent").Spec(), namedEngine(t, "lifecycle").Spec(), namedEngine(t, "lifecycle_findings").Spec()}
	ordered, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i, s := range ordered {
		pos[s.Name] = i
	}
	if pos["intent"] > pos["lifecycle"] {
		t.Errorf("lifecycle runs before intent: %v", pos)
	}
	if _, err := engine.NewRuleSet(lifecycle.Rules()); err != nil {
		t.Fatal(err)
	}
	if s := namedEngine(t, "lifecycle_findings").Spec(); s.Layer != engine.L2 || len(s.Rules) != 1 || s.Rules[0] != lifecycle.RulePlanCompleted {
		t.Errorf("findings spec = %+v", s)
	}
}

// planFixture seeds IMPLEMENTATION_PLAN.md (intent plan) with checked of total tasks, last changed unchangedDays
// before the snapshot tip's commit.
func planFixture(t *testing.T, total, checked, unchangedDays int) (*derivetest.Harness, derivetest.SeededDoc) {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	last := storetest.IdxCommit(t, 2, 0)
	last.Commit.CommittedAt = storetest.Epoch.Add(24 * time.Hour)
	h.SeedCommit(&last)
	tip := storetest.IdxCommit(t, 1, 0)
	tip.Commit.CommittedAt = last.Commit.CommittedAt.Add(time.Duration(unchangedDays) * 24 * time.Hour)
	h.SeedCommit(&tip)
	docs := h.Seed(derivetest.DocSpec{Path: "IMPLEMENTATION_PLAN.md", Intent: "plan", Commit: 2})
	amend(t, h, docs[0], func(c *store.ContentRecord) { c.TasksTotal, c.TasksChecked = total, checked })
	return h, docs[0]
}

func TestLifecycleCompletedPlan(t *testing.T) {
	h, plan := planFixture(t, 20, 19, 40)
	runNamed(t, h, "lifecycle")
	got := classes(t, h)[plan.UID]
	if got.LifecycleBase != "completed" || got.LifecycleBaseBasis != lifecycle.BasisPlanCompletion || got.Stance != "past" || got.Intent != "plan" {
		t.Fatalf("classification = %+v", got)
	}
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.BeginL2(h.Key, h.AsOf, "ledger")
	}), "BeginL2")
	scores, _, err := h.Scores.DocScores(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "DocScores")
	if len(scores) != 1 || scores[0].Completion == nil || *scores[0].Completion != 0.95 {
		t.Fatalf("scores = %+v", scores)
	}

	runNamed(t, h, "lifecycle_findings")
	cands := h.Candidates()
	if len(cands) != 1 {
		t.Fatalf("candidates = %d", len(cands))
	}
	rules, err := engine.NewRuleSet(lifecycle.Rules())
	storetest.NoErr(t, err, "RuleSet")
	last := storetest.Epoch.Add(24 * time.Hour).Unix()
	wantWhen := fmt.Sprintf(`{"committed_at":%d,"days_unchanged":40,"tip_committed_at":%d}`, last, last+40*86400)
	f, err := engine.NewFinding(&cands[0], rules)
	storetest.NoErr(t, err, "NewFinding")
	if f.Rule != lifecycle.RulePlanCompleted || f.Severity != engine.Info || f.Basis != engine.Observed || f.SubjectKey != plan.UID.String() {
		t.Errorf("finding = %+v", f)
	}
	if len(f.Evidence) != 2 || f.Evidence[0].Excerpt != "19 of 20 tasks checked" || f.Evidence[1].CommitOID == "" ||
		string(f.Evidence[1].Detail) != wantWhen {
		t.Errorf("evidence = %+v (%s)", f.Evidence, f.Evidence[1].Detail)
	}
}

func TestLifecyclePlanNotCompleted(t *testing.T) {
	for name, fx := range map[string][3]int{"29 days": {20, 19, 29}, "0.85": {20, 17, 90}, "no tasks": {0, 0, 90}} {
		t.Run(name, func(t *testing.T) {
			h, plan := planFixture(t, fx[0], fx[1], fx[2])
			runNamed(t, h, "lifecycle")
			got := classes(t, h)[plan.UID]
			if got.LifecycleBase != "active" || got.Stance != "future" {
				t.Errorf("classification = %+v", got)
			}
			runNamed(t, h, "lifecycle_findings")
			if n := len(h.Candidates()); n != 0 {
				t.Errorf("%d candidates", n)
			}
		})
	}
}

func TestLifecycleSupersessionArchiveAndStatus(t *testing.T) {
	adr := func(key, supersededBy string) adapter.Output {
		out := adapter.Output{Decisions: []adapter.DecisionRecord{{Key: key, SourceRange: doc.SourceRange{StartLine: 3}}}}
		if supersededBy != "" {
			out.Edges = []adapter.Edge{{
				Src: adapter.NodeRef{Kind: adapter.NodeDecision, ID: supersededBy}, Type: adapter.EdgeSupersedes,
				Dst: adapter.NodeRef{Kind: adapter.NodeDecision, ID: key}, Tier: adapter.TierStructural, Confidence: 1, RuleID: "adr.supersedes@1",
			}}
		}
		return out
	}
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0001-a.md": adr("adr:0001", "adr:0002"),
		"docs/adr/0002-b.md": adr("adr:0002", ""),
		"docs/adr/0003-c.md": adr("adr:0003", "adr:0009"),
	}})
	link := []derivetest.LinkSpec{{Target: "guide.md"}}
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/new.md"},
		derivetest.DocSpec{Path: "docs/old.md"},
		derivetest.DocSpec{Path: "docs/newer.md"},
		derivetest.DocSpec{Path: "docs/other.md"},
		derivetest.DocSpec{Path: "docs/adr/0001-a.md"},
		derivetest.DocSpec{Path: "docs/adr/0002-b.md"},
		derivetest.DocSpec{Path: "docs/adr/0003-c.md"},
		derivetest.DocSpec{Path: "docs/guide-old.md", Body: "> Superseded by [guide](guide.md).\n", Links: link},
		derivetest.DocSpec{Path: "docs/guide.md"},
		derivetest.DocSpec{Path: "docs/v2.md", Body: "This replaces [v1](v1.md).\n", Links: []derivetest.LinkSpec{{Target: "v1.md"}}},
		derivetest.DocSpec{Path: "docs/v1.md"},
		derivetest.DocSpec{Path: "docs/cache.md", Body: "We replaced the cache, see [guide](guide.md).\n", Links: link},
		derivetest.DocSpec{Path: "docs/archive/legacy.md"},
		derivetest.DocSpec{Path: "docs/status.md", Intent: "plan"},
		derivetest.DocSpec{Path: "docs/forced.md", Intent: "plan"},
	)
	byPath := map[string]derivetest.SeededDoc{}
	for _, d := range docs {
		byPath[d.Path.String()] = d
	}
	setFM := func(p, fm string) {
		amend(t, h, byPath[p], func(c *store.ContentRecord) { c.Frontmatter = fm })
	}
	setFM("docs/new.md", `{"supersedes":["old.md"]}`)
	setFM("docs/other.md", `{"superseded_by":"newer"}`)
	setFM("docs/status.md", `{"status":"Done"}`)
	setFM("docs/forced.md", `{"status":"active","superseded_by":"new.md"}`)
	for _, p := range []string{"docs/adr/0001-a.md", "docs/adr/0002-b.md", "docs/adr/0003-c.md"} {
		amend(t, h, byPath[p], func(c *store.ContentRecord) { c.AdapterID = "adr" })
	}
	for _, p := range []string{"docs/guide-old.md", "docs/v2.md", "docs/cache.md"} {
		d := byPath[p]
		links, _, err := h.Contents.Links(t.Context(), d.Content, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "Links")
		amend(t, h, d, func(c *store.ContentRecord) {
			c.Links = links
			c.Links[0].ContextSupersedes = true
		})
	}

	resolve := func(from, to string) {
		h.SeedResolutions(byPath[from].Content, store.LinkResolution{
			Link: store.LinkKey{Ordinal: 0}, Status: store.LinkOK, TargetDoc: byPath[to].UID, TargetFile: byPath[to].Path,
		})
	}
	resolve("docs/guide-old.md", "docs/guide.md")
	resolve("docs/v2.md", "docs/v1.md")
	resolve("docs/cache.md", "docs/guide.md")
	runNamed(t, h, "lifecycle")

	es, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{Rules: []string{"lifecycle.supersedes@1"}}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Edges")
	var got []string
	for _, e := range es {
		if e.Layer != engine.L1 || e.Edge.Type != engine.EdgeSupersedes || e.Edge.Tier != engine.Direct || e.Edge.Evidence == nil {
			t.Errorf("edge = %+v", e)
		}
		got = append(got, name(docs, e.Edge.Src.ID)+">"+name(docs, e.Edge.Dst.ID)+":"+string(e.Edge.Evidence.Kind))
	}
	slices.Sort(got)
	want := []string{
		"docs/adr/0002-b.md>docs/adr/0001-a.md:location", "docs/guide.md>docs/guide-old.md:link",
		"docs/new.md>docs/old.md:frontmatter", "docs/newer.md>docs/other.md:frontmatter",
		"docs/v2.md>docs/v1.md:link",
		"docs/new.md>docs/forced.md:frontmatter",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("edges\n got %v\nwant %v", got, want)
	}

	cl := classes(t, h)
	base := func(p string) (string, string) {
		c := cl[byPath[p].UID]
		return c.LifecycleBase, c.LifecycleBaseBasis
	}
	for p, w := range map[string][2]string{
		"docs/old.md":            {"superseded", "supersession: frontmatter, by docs/new.md"},
		"docs/other.md":          {"superseded", "supersession: frontmatter, by docs/newer.md"},
		"docs/adr/0001-a.md":     {"superseded", "supersession: ADR status, by docs/adr/0002-b.md"},
		"docs/adr/0002-b.md":     {"active", "default"},
		"docs/adr/0003-c.md":     {"superseded", "supersession: ADR status"},
		"docs/guide-old.md":      {"superseded", "supersession: link sentence, by docs/guide.md"},
		"docs/v1.md":             {"superseded", "supersession: link sentence, by docs/v2.md"},
		"docs/guide.md":          {"active", "default"},
		"docs/cache.md":          {"active", "default"},
		"docs/archive/legacy.md": {"archived", "archive path: docs/archive/"},
		"docs/status.md":         {"completed", "frontmatter status: done"},
		"docs/forced.md":         {"active", "frontmatter status: active"},
	} {
		if b, basis := base(p); b != w[0] || basis != w[1] {
			t.Errorf("%s: lifecycle_base = %s (%s), want %s (%s)", p, b, basis, w[0], w[1])
		}
	}
	if c := cl[byPath["docs/archive/legacy.md"].UID]; c.Stance != "past" {
		t.Errorf("archived stance = %s", c.Stance)
	}
	// Re-running replaces the rows rather than adding to them.
	runNamed(t, h, "lifecycle")
	again, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{Rules: []string{"lifecycle.supersedes@1"}}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Edges")
	if len(again) != len(es) {
		t.Errorf("edges after a second run = %d, want %d", len(again), len(es))
	}
}

func name(docs []derivetest.SeededDoc, uid string) string {
	for _, d := range docs {
		if d.UID.String() == uid {
			return d.Path.String()
		}
	}
	return uid
}
