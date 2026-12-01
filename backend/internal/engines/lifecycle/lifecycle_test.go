package lifecycle_test

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/lifecycle"
)

const day = 86400

func planAt(total, checked, unchangedDays int) lifecycle.Plan {
	return lifecycle.Plan{TasksTotal: total, TasksChecked: checked, LastChangedAt: 1000, TipAt: 1000 + int64(unchangedDays)*day, HasTimes: true}
}

func TestBaseFollowsTheSpecOrder(t *testing.T) {
	sup := &lifecycle.Supersession{By: "docs/new.md", Source: lifecycle.SourceFrontmatter}
	completed := planAt(20, 19, 40)
	tests := []struct {
		name      string
		in        lifecycle.Input
		wantBase  string
		wantBasis string
	}{
		{
			"frontmatter status beats supersession, archive and completion",
			lifecycle.Input{Path: "archive/p.md", Intent: "plan", Plan: completed, Superseded: sup, Frontmatter: map[string]any{"status": "Active"}},
			lifecycle.Active, "frontmatter status: active",
		},
		{"status words are normalised", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"Status": " In-Progress "}}, lifecycle.Active, "default"},
		{"status done is completed", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"status": "done"}}, lifecycle.Completed, "frontmatter status: done"},
		{"status deprecated is archived", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"status": "deprecated"}}, lifecycle.Archived, "frontmatter status: deprecated"},
		{"status legacy is historical", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"status": "legacy"}}, lifecycle.Historical, "frontmatter status: legacy"},
		{"status that is not a string is ignored", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"status": 3}}, lifecycle.Active, "default"},
		{
			"supersession beats archive and completion",
			lifecycle.Input{Path: "archive/p.md", Intent: "plan", Plan: completed, Superseded: sup},
			lifecycle.Superseded, "supersession: frontmatter, by docs/new.md",
		},
		{
			"supersession of a document the snapshot lacks",
			lifecycle.Input{Path: "docs/adr/0001.md", Superseded: &lifecycle.Supersession{Source: lifecycle.SourceADR}},
			lifecycle.Superseded, "supersession: ADR status",
		},
		{"archive beats completion", lifecycle.Input{Path: "docs/Archive/p.md", Intent: "plan", Plan: completed}, lifecycle.Archived, "archive path: docs/Archive/"},
		{"completed plan", lifecycle.Input{Path: "IMPLEMENTATION_PLAN.md", Intent: "plan", Plan: planAt(20, 19, 40)}, lifecycle.Completed, "plan completion"},
		{"stance past is historical", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"stance": "past"}}, lifecycle.Historical, "stance past"},
		{"default is active", lifecycle.Input{Path: "README.md", Intent: "readme"}, lifecycle.Active, "default"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := lifecycle.Base(&tc.in, lifecycle.Stance(&tc.in).Value)
			if got.Value != tc.wantBase || got.Basis != tc.wantBasis {
				t.Errorf("Base = %+v, want %s (%s)", got, tc.wantBase, tc.wantBasis)
			}
		})
	}
}

func TestArchivePaths(t *testing.T) {
	for path, want := range map[string]string{
		"archive/a.md": "archive/", "docs/old/a.md": "docs/old/", "x/deprecated/y/a.md": "x/deprecated/",
		"attic/a.md": "attic/", "docs/_archive/a.md": "docs/_archive/", "docs/OLD/a.md": "docs/OLD/",
		"docs/archived-notes.md": "", "docs/golden/a.md": "", "old.md": "", "archive": "", "docs/a.md": "",
	} {
		if got := lifecycle.ArchivePath(path); got != want {
			t.Errorf("ArchivePath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestPlanCompletionBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		intent string
		plan   lifecycle.Plan
		want   bool
	}{
		{"fixture: 0.95 unchanged 40 days", "plan", planAt(20, 19, 40), true},
		{"exactly 0.9 and exactly 30 days", "plan", planAt(10, 9, 30), true},
		{"29 days and 23 hours", "plan", lifecycle.Plan{TasksTotal: 10, TasksChecked: 10, LastChangedAt: 0, TipAt: 30*day - 1, HasTimes: true}, false},
		{"completion just below 0.9", "plan", planAt(100, 89, 90), false},
		{"no tasks", "plan", planAt(0, 0, 90), false},
		{"not a plan", "todo", planAt(10, 10, 90), false},
		{"no commit times", "plan", lifecycle.Plan{TasksTotal: 10, TasksChecked: 10}, false},
		{"last change after the tip", "plan", lifecycle.Plan{TasksTotal: 10, TasksChecked: 10, LastChangedAt: 100 * day, TipAt: 0, HasTimes: true}, false},
	}
	for _, tc := range tests {
		if got := lifecycle.PlanCompleted(tc.intent, tc.plan); got != tc.want {
			t.Errorf("%s: PlanCompleted = %v, want %v", tc.name, got, tc.want)
		}
	}
	if c, ok := lifecycle.Completion(20, 19); !ok || c != 0.95 {
		t.Errorf("Completion(20, 19) = %v, %v", c, ok)
	}
	if _, ok := lifecycle.Completion(0, 0); ok {
		t.Error("Completion of no tasks is defined")
	}
	if d := planAt(20, 19, 40).DaysUnchanged(); d != 40 {
		t.Errorf("DaysUnchanged = %d", d)
	}
}

func TestStanceCases(t *testing.T) {
	tests := []struct {
		name      string
		in        lifecycle.Input
		want      string
		wantBasis string
	}{
		{"explicit frontmatter stance", lifecycle.Input{Path: "a.md", Intent: "plan", Frontmatter: map[string]any{"stance": "Current"}}, lifecycle.StanceCurrent, "frontmatter stance: current"},
		{"mixed only from frontmatter", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"stance": "mixed"}}, lifecycle.StanceMixed, "frontmatter stance: mixed"},
		{"unknown stance value is ignored", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"stance": "someday"}}, lifecycle.StanceCurrent, "default"},
		{"status draft is future", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"status": "Draft"}}, lifecycle.StanceFuture, "frontmatter status: draft"},
		{"status active is current even for a plan", lifecycle.Input{Path: "a.md", Intent: "plan", Frontmatter: map[string]any{"status": "active"}}, lifecycle.StanceCurrent, "frontmatter status: active"},
		{"status superseded is past", lifecycle.Input{Path: "a.md", Frontmatter: map[string]any{"status": "superseded"}}, lifecycle.StancePast, "frontmatter status: superseded"},
		{"archive path is past", lifecycle.Input{Path: "docs/archive/a.md", Intent: "plan"}, lifecycle.StancePast, "archive path: docs/archive/"},
		{"completed plan is past, not future", lifecycle.Input{Path: "PLAN.md", Intent: "plan", Plan: planAt(20, 19, 40)}, lifecycle.StancePast, "plan completion"},
		{"open plan is future", lifecycle.Input{Path: "PLAN.md", Intent: "plan", Plan: planAt(20, 5, 40)}, lifecycle.StanceFuture, "intent: plan"},
		{"design proposal is future", lifecycle.Input{Path: "a.md", Intent: "design_proposal"}, lifecycle.StanceFuture, "intent: design_proposal"},
		{"modality above the threshold", lifecycle.Input{Path: "a.md", Intent: "architecture", Features: map[string]float64{"future_modal_ratio": 0.2}}, lifecycle.StanceFuture, "modality ratio: future modals 0.20"},
		{"modality at the threshold is current", lifecycle.Input{Path: "a.md", Features: map[string]float64{"future_modal_ratio": 0.15}}, lifecycle.StanceCurrent, "default"},
		{"modality skipped for German", lifecycle.Input{Path: "a.md", Language: "de", Features: map[string]float64{"future_modal_ratio": 0.9}}, lifecycle.StanceCurrent, "default"},
		{"modality counts for en-GB", lifecycle.Input{Path: "a.md", Language: "en-GB", Features: map[string]float64{"future_modal_ratio": 0.9}}, lifecycle.StanceFuture, "modality ratio: future modals 0.90"},
		{"default", lifecycle.Input{Path: "docs/guide.md", Intent: "guide_setup"}, lifecycle.StanceCurrent, "default"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := lifecycle.Stance(&tc.in); got.Value != tc.want || got.Basis != tc.wantBasis {
				t.Errorf("Stance = %+v, want %s (%s)", got, tc.want, tc.wantBasis)
			}
		})
	}
}

func TestFrontmatterTargets(t *testing.T) {
	fm := map[string]any{
		"supersedes":    []any{"old-a.md", "[[old-b]]", "[c](docs/old-c.md#top)", 7},
		"Superseded_By": "docs/new.md",
		"other":         "x",
	}
	sup, by := lifecycle.FrontmatterTargets(fm)
	var got []string
	for _, r := range sup {
		got = append(got, r.Value)
	}
	if len(got) != 3 || got[0] != "old-a.md" || got[1] != "old-b" || got[2] != "docs/old-c.md" {
		t.Errorf("supersedes = %v", got)
	}
	if len(by) != 1 || by[0].Value != "docs/new.md" || by[0].Key != "Superseded_By" {
		t.Errorf("superseded_by = %+v", by)
	}
	if a, b := lifecycle.FrontmatterTargets(nil); a != nil || b != nil {
		t.Error("nil frontmatter has targets")
	}
}

func TestEdges(t *testing.T) {
	rels := []lifecycle.Relation{
		{Newer: "b", Older: "a", Source: lifecycle.SourceLink, Path: "b.md", Line: 3, Excerpt: "replaces a", Key: "a.md"},
		{Newer: "b", Older: "a", Source: lifecycle.SourceFrontmatter, Path: "b.md", Excerpt: "supersedes: a.md", Key: "supersedes"},
		{Newer: "c", Older: "c", Source: lifecycle.SourceFrontmatter},
		{Newer: "", Older: "x"},
		{Newer: "d", Older: "a", Source: lifecycle.SourceADR, Path: "d.md", Line: 4, Excerpt: "Superseded by ADR-0005", Key: "adr:0005"},
		{Newer: "d", Older: "a", Source: lifecycle.SourceADR, Path: "d.md", Line: 2, Excerpt: "earlier", Key: "adr:0005"},
	}
	edges := lifecycle.Edges(rels)
	if len(edges) != 2 {
		t.Fatalf("edges = %+v", edges)
	}
	e := edges[0]
	if e.Src.ID != "b" || e.Dst.ID != "a" || e.Type != engine.EdgeSupersedes || e.Tier != engine.Direct || e.Confidence != 1 {
		t.Errorf("edge 0 = %+v", e)
	}
	if e.Evidence.Kind != engine.EvidenceFrontmatter || e.Evidence.Excerpt != "supersedes: a.md" || string(e.Evidence.Detail) != `{"key":"supersedes","source":"frontmatter"}` {
		t.Errorf("evidence 0 = %+v (%s)", e.Evidence, e.Evidence.Detail)
	}
	if edges[1].Src.ID != "d" || edges[1].Evidence.Kind != engine.EvidenceLocation || edges[1].Evidence.StartLine != 2 {
		t.Errorf("edge 1 = %+v %+v", edges[1], edges[1].Evidence)
	}
	again := lifecycle.Edges([]lifecycle.Relation{rels[5], rels[4], rels[1], rels[0]})
	if len(again) != 2 || again[0].Evidence.Excerpt != edges[0].Evidence.Excerpt {
		t.Error("Edges depends on the input order")
	}
}

func TestRules(t *testing.T) {
	if err := engine.ValidateRules(lifecycle.Rules()); err != nil {
		t.Fatal(err)
	}
	rs, err := engine.NewRuleSet(lifecycle.Rules())
	if err != nil {
		t.Fatal(err)
	}
	r, ok := rs.Lookup(lifecycle.RulePlanCompleted)
	if !ok || r.DefaultSeverity != engine.Info || r.Basis != engine.Observed {
		t.Errorf("rule = %+v", r)
	}
	if lifecycle.RuleSupersedes.String() != "lifecycle.supersedes@1" {
		t.Error(lifecycle.RuleSupersedes)
	}
}
