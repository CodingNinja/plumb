package freshness_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"math"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/freshness"
)

// asOf is 2026-11-13T00:00:00Z; day(n) is n days before it.
const asOf = int64(1_794_528_000_000)

func day(n float64) int64 { return asOf - int64(n*freshness.MsPerDay) }

func lastChange(daysAgo float64) freshness.Baseline {
	return freshness.Baseline{Kind: freshness.BaselineLastChange, Commit: strings.Repeat("ab", 20), AtMs: day(daysAgo), HasTime: true}
}

func file(id string, tier engine.Tier, added, deleted, lines int) freshness.Dependency {
	return freshness.Dependency{
		Kind: freshness.DepFile, ID: id, Label: id, Tier: tier,
		File: freshness.FileChange{Added: added, Deleted: deleted, BaselineLines: lines},
	}
}

func score(t *testing.T, in *freshness.Input) freshness.Result {
	t.Helper()
	res, err := freshness.Score(in)
	if err != nil {
		t.Fatalf("Score: %v", err)
	}
	if !jsontext.Value(res.Explanation).IsValid() {
		t.Fatalf("explanation is not JSON: %s", res.Explanation)
	}
	return res
}

// explained decodes the explanation into a generic value.
func explained(t *testing.T, res *freshness.Result) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(res.Explanation, &m); err != nil {
		t.Fatalf("explanation: %v", err)
	}
	return m
}

func signalPoints(t *testing.T, res *freshness.Result) map[string]float64 {
	t.Helper()
	out := map[string]float64{}
	sigs, _ := explained(t, res)["signals"].([]any)
	for _, s := range sigs {
		m := s.(map[string]any)
		out[m["id"].(string)] = m["points"].(float64)
	}
	return out
}

func TestFileDrift(t *testing.T) {
	cases := []struct {
		name           string
		added, deleted int
		lines          int
		unsized        bool
		want           float64
	}{
		{"unchanged", 0, 0, 100, false, 0},
		{"floor of 20 lines", 5, 5, 10, false, 0.5},
		{"30% of the lines at b", 15, 15, 200, false, 0.5},
		{"capped at 1", 500, 0, 100, false, 1},
		{"unknown baseline lines use the floor", 20, 0, 0, false, 1},
		{"partial clone: OID change only", 0, 0, 0, true, 0.5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := file("src/a.go", engine.Direct, c.added, c.deleted, c.lines)
			d.File.Unsized = c.unsized
			res := score(t, &freshness.Input{Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: []freshness.Dependency{d}})
			want := 40 * c.want
			if got := signalPoints(t, &res)["churn"]; math.Abs(got-want) > 0.05 {
				t.Errorf("churn points = %v, want %v", got, want)
			}
		})
	}
}

func TestSymbolAndFactDrift(t *testing.T) {
	cases := []struct {
		name string
		dep  freshness.Dependency
		want float64
	}{
		{"symbol unchanged", freshness.Dependency{Kind: freshness.DepSymbol, ID: "s", Tier: engine.Direct, Symbol: freshness.SymbolSame}, 0},
		{"symbol body changed", freshness.Dependency{Kind: freshness.DepSymbol, ID: "s", Tier: engine.Direct, Symbol: freshness.SymbolBody}, 0.5},
		{"symbol signature changed", freshness.Dependency{Kind: freshness.DepSymbol, ID: "s", Tier: engine.Direct, Symbol: freshness.SymbolSignature}, 1},
		{"symbol unextracted falls back to file drift", freshness.Dependency{
			Kind: freshness.DepSymbol, ID: "s", Tier: engine.Direct,
			Symbol: freshness.SymbolUnextracted, File: freshness.FileChange{Added: 10},
		}, 0.5},
		{"fact same", freshness.Dependency{Kind: freshness.DepFact, ID: "node", Tier: engine.Direct}, 0},
		{"fact changed", freshness.Dependency{Kind: freshness.DepFact, ID: "node", Tier: engine.Direct, ValueChanged: true}, 1},
		{"config key changed", freshness.Dependency{Kind: freshness.DepConfigKey, ID: "k", Lockfile: true, ValueChanged: true}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := score(t, &freshness.Input{Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: []freshness.Dependency{c.dep}})
			if got := signalPoints(t, &res)["churn"]; math.Abs(got-40*c.want) > 1e-9 {
				t.Errorf("churn points = %v, want %v", got, 40*c.want)
			}
		})
	}
}

func TestChurnWeightsByTier(t *testing.T) {
	// One direct file fully drifted, one structural unchanged: C = 1 / 1.5.
	deps := []freshness.Dependency{file("a", engine.Direct, 100, 0, 10), file("b", engine.Structural, 0, 0, 10)}
	res := score(t, &freshness.Input{Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: deps})
	if got, want := signalPoints(t, &res)["churn"], math.Round(400/1.5)/10; got != want {
		t.Errorf("churn = %v, want %v", got, want)
	}
	// A lockfile entry weighs 1.0 whatever its tier.
	deps[1].Lockfile = true
	res = score(t, &freshness.Input{Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: deps})
	if got := signalPoints(t, &res)["churn"]; got != 20 {
		t.Errorf("churn with a lockfile entry = %v, want 20", got)
	}
	// Semantic edges are never scored.
	deps = []freshness.Dependency{file("a", engine.Semantic, 0, 0, 0)}
	if _, err := freshness.Score(&freshness.Input{Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: deps}); !errors.Is(err, freshness.ErrInput) {
		t.Errorf("semantic dependency: err = %v, want ErrInput", err)
	}
}

func TestPenaltyCaps(t *testing.T) {
	var deps []freshness.Dependency
	for i := range 4 {
		deps = append(deps, freshness.Dependency{Kind: freshness.DepFile, ID: string(rune('a' + i)), Label: "x", Tier: engine.Direct, Missing: true})
	}
	deps = append(deps, freshness.Dependency{Kind: freshness.DepFile, ID: "s", Tier: engine.Structural, Missing: true})
	var linked []freshness.LinkedDoc
	for i := range 6 {
		linked = append(linked, freshness.LinkedDoc{Path: string(rune('a'+i)) + ".md", SectionsChanged: 1, SectionsTotal: 5})
	}
	linked = append(linked, freshness.LinkedDoc{Path: "x.md", SectionsChanged: 1, SectionsTotal: 6}) // 16.7%: not counted
	in := freshness.Input{
		Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: deps,
		Links: 9, BrokenLinks: 4, BrokenAnchors: 2, Linked: linked,
	}
	res := score(t, &in)
	got := signalPoints(t, &res)
	if got["missing"] != 40 || got["links"] != 15 || got["related"] != 10 {
		t.Errorf("points = %v, want missing 40, links 15, related 10", got)
	}
	if _, ok := got["churn"]; ok {
		t.Errorf("churn listed with no present dependency: %v", got)
	}
	if *res.Score != 35 || res.Band != freshness.BandStale {
		t.Errorf("score = %d %s, want 35 stale", *res.Score, res.Band)
	}
	// Below the caps: 15 per direct, 6 per structural; 3 per link, 2 per anchor; 2.5 per related doc.
	in.Dependencies = []freshness.Dependency{deps[0], deps[4]}
	in.BrokenLinks, in.BrokenAnchors = 1, 1
	in.Linked = []freshness.LinkedDoc{{Path: "a.md", Superseded: true}}
	res = score(t, &in)
	got = signalPoints(t, &res)
	if got["missing"] != 21 || got["links"] != 5 || got["related"] != 2.5 {
		t.Errorf("points = %v, want missing 21, links 5, related 2.5", got)
	}
}

func TestAgeIsDampedAndClamped(t *testing.T) {
	// Nothing moved: age costs at most 6 points ("old ≠ stale").
	in := freshness.Input{
		Doc: "d", Path: "a.md", Intent: "session_notes_like", AsOf: asOf, Baseline: lastChange(100_000),
		Dependencies: []freshness.Dependency{file("a", engine.Direct, 0, 0, 10)},
	}
	res := score(t, &in)
	if got := signalPoints(t, &res)["age"]; got != 6 {
		t.Errorf("age points = %v, want 6", got)
	}
	if *res.Score != 94 || res.Band != freshness.BandFresh {
		t.Errorf("score = %d %s", *res.Score, res.Band)
	}
	// Half-life by intent: one half-life of a plan costs half of 15 · 0.4.
	in.Intent, in.Baseline = "plan", lastChange(freshness.HalfLifePlan)
	res = score(t, &in)
	if got := signalPoints(t, &res)["age"]; got != 3 {
		t.Errorf("age after one plan half-life = %v, want 3", got)
	}
	// A baseline in the future within a day clamps t to 0.
	in.Baseline = lastChange(-0.5)
	res = score(t, &in)
	if res.AgeDays != 0 || res.FutureCommits != 0 {
		t.Errorf("near-future baseline: age %v, future %d", res.AgeDays, res.FutureCommits)
	}
}

func TestFutureCommitsAreIgnoredForAge(t *testing.T) {
	// The futureCommits fixture: a change 2 hours ahead (clamped), and three more than a day ahead (flagged).
	in := freshness.Input{
		Doc: "d", Path: "docs/roadmap.md", Intent: "plan", AsOf: asOf,
		Baseline:         lastChange(-400),
		EarlierChangesMs: []int64{day(-45), day(-3), asOf + 2*3_600_000, day(10)},
		Links:            1,
	}
	res := score(t, &in)
	if res.FutureCommits != 3 {
		t.Errorf("future commits = %d, want 3", res.FutureCommits)
	}
	if res.AgeDays != 0 {
		t.Errorf("age = %v, want 0 (the 2-hour-ahead change is clamped)", res.AgeDays)
	}
	b := explained(t, &res)["baseline"].(map[string]any)
	if b["ignored_future_commits"] != 3.0 {
		t.Errorf("baseline = %v", b)
	}
	in.EarlierChangesMs = []int64{day(-45), day(-3), day(10)}
	if res = score(t, &in); res.AgeDays != 10 || res.FutureCommits != 3 {
		t.Errorf("age = %v future %d, want 10 and 3", res.AgeDays, res.FutureCommits)
	}
	in.EarlierChangesMs = []int64{day(-45)}
	if res = score(t, &in); res.AgeDays != 0 || res.FutureCommits != 2 {
		t.Errorf("all changes in the future: age = %v future %d", res.AgeDays, res.FutureCommits)
	}
}

func TestBands(t *testing.T) {
	cases := []struct {
		drifted                 bool
		missing, links, anchors int
		score                   int
		want                    freshness.Band
	}{
		{false, 0, 0, 0, 100, freshness.BandFresh},
		{false, 2, 0, 0, 70, freshness.BandFresh},
		{false, 2, 0, 1, 68, freshness.BandDrifting},
		{true, 0, 0, 0, 60, freshness.BandDrifting},
		{true, 1, 1, 1, 40, freshness.BandDrifting},
		{true, 1, 2, 0, 39, freshness.BandStale},
	}
	for _, c := range cases {
		var deps []freshness.Dependency
		if c.drifted {
			deps = append(deps, file("src/a.go", engine.Direct, 100, 0, 0))
		}
		for i := range c.missing {
			deps = append(deps, freshness.Dependency{Kind: freshness.DepFile, ID: string(rune('m' + i)), Tier: engine.Direct, Missing: true})
		}
		in := freshness.Input{
			Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(0), Dependencies: deps, Links: 20,
			BrokenLinks: c.links, BrokenAnchors: c.anchors,
		}
		res := score(t, &in)
		if res.Band != c.want || *res.Score != c.score {
			t.Errorf("%+v: %d %s", c, *res.Score, res.Band)
		}
		if (res.Candidate != nil) != (c.want == freshness.BandStale) {
			t.Errorf("%+v: candidate %v for band %s", c, res.Candidate != nil, res.Band)
		}
	}
}

func TestUnknownAndExempt(t *testing.T) {
	base := freshness.Input{Doc: "d", Path: "a.md", AsOf: asOf, Baseline: lastChange(3)}
	if res := score(t, &base); res.Band != freshness.BandUnknown || res.Score != nil {
		t.Errorf("no dependencies, no links: %v %v", res.Band, res.Score)
	}
	withLinks := base
	withLinks.Links = 1
	if res := score(t, &withLinks); res.Band != freshness.BandFresh {
		t.Errorf("links but no dependencies: %v", res.Band)
	}
	stale := base
	stale.Dependencies = []freshness.Dependency{
		{Kind: freshness.DepFile, ID: "a", Tier: engine.Direct, Missing: true},
		{Kind: freshness.DepFile, ID: "b", Tier: engine.Direct, Missing: true},
		{Kind: freshness.DepFile, ID: "c", Tier: engine.Direct, Missing: true},
		file("d", engine.Direct, 100, 0, 0),
	}
	if res := score(t, &stale); res.Band != freshness.BandStale {
		t.Fatalf("control: %v", res.Band)
	}
	cases := map[string]func(in *freshness.Input){
		"intent changelog":           func(in *freshness.Input) { in.Intent = "changelog" },
		"intent meeting_notes":       func(in *freshness.Input) { in.Intent = "meeting_notes" },
		"intent session_notes":       func(in *freshness.Input) { in.Intent = "session_notes" },
		"intent generated_reference": func(in *freshness.Input) { in.Intent = "generated_reference" },
		"intent lfs_pointer":         func(in *freshness.Input) { in.Intent = "lfs_pointer" },
		"lifecycle superseded":       func(in *freshness.Input) { in.Lifecycle = "superseded" },
		"lifecycle archived":         func(in *freshness.Input) { in.Lifecycle = "archived" },
		"lifecycle historical":       func(in *freshness.Input) { in.Lifecycle = "historical" },
		"human historical":           func(in *freshness.Input) { in.HumanState = "historical" },
		"human intentional":          func(in *freshness.Input) { in.HumanState = "intentional_exception" },
		"past snapshot":              func(in *freshness.Input) { in.PastSnapshot = true },
	}
	for name, mut := range cases {
		in := stale
		mut(&in)
		res := score(t, &in)
		if res.Band != freshness.BandExempt || res.Score != nil || res.Candidate != nil {
			t.Errorf("%s: %v %v candidate %v", name, res.Band, res.Score, res.Candidate != nil)
		}
		if got := explained(t, &res)["reason"]; got == nil || !strings.Contains(got.(string), strings.Fields(name)[1][:4]) {
			t.Errorf("%s: reason %v", name, got)
		}
	}
	// Not exempt: a completed plan, a dismissed finding (only historical/intentional exempt).
	for name, mut := range map[string]func(in *freshness.Input){
		"lifecycle completed": func(in *freshness.Input) { in.Lifecycle = "completed" },
		"human dismissed":     func(in *freshness.Input) { in.HumanState = "dismissed" },
	} {
		in := stale
		mut(&in)
		if res := score(t, &in); res.Band != freshness.BandStale {
			t.Errorf("%s: %v, want stale", name, res.Band)
		}
	}
}

func TestStaleCandidateIsAValidFinding(t *testing.T) {
	rules, err := engine.NewRuleSet(freshness.Rules())
	if err != nil {
		t.Fatalf("NewRuleSet: %v", err)
	}
	ref := &engine.Evidence{Kind: engine.EvidencePathMention, Path: "CLAUDE.md", StartLine: 13, EndLine: 13, Excerpt: "/spec"}
	in := freshness.Input{
		Doc: "uid-1", Path: "CLAUDE.md", Intent: "agent_instructions", AsOf: asOf, Baseline: lastChange(40),
		Links: 3, BrokenLinks: 1,
		Dependencies: []freshness.Dependency{
			{Kind: freshness.DepFile, ID: "?spec", Label: "spec", Tier: engine.Direct, Missing: true, Ref: ref},
			{Kind: freshness.DepFile, ID: "?x", Label: "x", Tier: engine.Direct, Missing: true},
			file("package.json", engine.Direct, 40, 10, 30),
		},
	}
	res := score(t, &in)
	if res.Band != freshness.BandStale || res.Candidate == nil {
		t.Fatalf("band %v candidate %v", res.Band, res.Candidate)
	}
	c := res.Candidate
	if c.Rule != freshness.RuleStale || c.Severity != engine.Medium || c.Basis != engine.Inferred ||
		c.SubjectKey != "uid-1" || c.EvidenceKey != freshness.StaleEvidenceKey || c.Subject.Kind != engine.NodeDoc {
		t.Errorf("candidate = %+v", c)
	}
	if len(c.Evidence) != 1 || c.Evidence[0].Excerpt != "/spec" {
		t.Errorf("evidence = %+v", c.Evidence)
	}
	if _, err := engine.NewFinding(c, rules); err != nil {
		t.Errorf("NewFinding: %v", err)
	}
	if c.Title != "CLAUDE.md may be out of date" || strings.Contains(c.Explanation.Summary, "half-life") ||
		!strings.Contains(c.Explanation.Summary, "may act on text that is wrong.\n") || !strings.Contains(c.FixPrompt, "its last change abababa") {
		t.Errorf("title %q summary %q fix %q", c.Title, c.Explanation.Summary, c.FixPrompt)
	}
	// Without any reference evidence the finding points at the document.
	for i := range in.Dependencies {
		in.Dependencies[i].Ref = nil
	}
	res = score(t, &in)
	if ev := res.Candidate.Evidence; len(ev) != 1 || ev[0].Kind != engine.EvidenceLocation || ev[0].Path != "CLAUDE.md" {
		t.Errorf("fallback evidence = %+v", ev)
	}
	if _, err := engine.NewFinding(res.Candidate, rules); err != nil {
		t.Errorf("NewFinding: %v", err)
	}
}

func TestDeterministic(t *testing.T) {
	in := freshness.Input{
		Doc: "d", Path: "a.md", Intent: "architecture", AsOf: asOf, Baseline: lastChange(21), Links: 2,
		Dependencies: []freshness.Dependency{
			file("b", engine.Direct, 300, 0, 0), file("a", engine.Direct, 300, 0, 0),
			file("c", engine.Structural, 5, 5, 0),
		},
		Linked: []freshness.LinkedDoc{{Path: "z.md", Superseded: true}, {Path: "y.md", SectionsChanged: 3, SectionsTotal: 4}},
	}
	first := score(t, &in)
	for range 20 {
		in.Dependencies[0], in.Dependencies[1] = in.Dependencies[1], in.Dependencies[0]
		in.Linked[0], in.Linked[1] = in.Linked[1], in.Linked[0]
		if got := score(t, &in); !bytes.Equal(got.Explanation, first.Explanation) || *got.Score != *first.Score {
			t.Fatalf("explanation depends on input order:\n%s\n%s", got.Explanation, first.Explanation)
		}
	}
}

func TestHalfLives(t *testing.T) {
	want := map[string]float64{
		"policy": 1440, "specification": 720, "decision": 720, "architecture": 180, "guide_setup": 120, "readme": 180,
		"api_reference": 90, "investigation": 60, "plan": 45, "session_notes": 14, "other": 180, "agent_instructions": 180, "": 180,
	}
	for intent, h := range want {
		if got := freshness.HalfLife(intent); got != h {
			t.Errorf("HalfLife(%q) = %v, want %v", intent, got, h)
		}
	}
}

func TestRules(t *testing.T) {
	if err := engine.ValidateRules(freshness.Rules()); err != nil {
		t.Fatalf("ValidateRules: %v", err)
	}
	r := freshness.Rules()
	if len(r) != 1 || r[0].ID != freshness.RuleStale || r[0].Category != engine.CategoryStaleness || r[0].DefaultSeverity != engine.Medium {
		t.Errorf("rules = %+v", r)
	}
}
