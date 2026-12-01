package integration

import (
	"encoding/json/v2"
	"path"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m4env"
)

// m4Small indexes the small profile's telltale repository cold with every registered engine at the fixture as_of.
// Each test function calls it once with its own t: the subtests share that one index.
func m4Small(t *testing.T) *m4env.Env {
	t.Helper()
	return m4env.Open(t, "small", "telltale", m4env.Options{})
}

// expected returns the planted findings of the small profile's telltale repository for one scenario and rule set.
func expected(t *testing.T, scenario string, rules ...string) []expect.Finding {
	t.Helper()
	var out []expect.Finding
	planted := expect.Load(t, "small").ExpectedFindings
	for i := range planted {
		f := &planted[i]
		if f.Repo == "telltale" && f.Scenario == scenario && (len(rules) == 0 || slices.Contains(rules, f.Rule)) {
			out = append(out, *f)
		}
	}
	return out
}

func findingPaths(fs []m4env.Finding) []string {
	out := make([]string, len(fs))
	for i := range fs {
		out[i] = fs[i].Path
	}
	slices.Sort(out)
	return out
}

// TestM4BrokenLinks is spec 15.4 brokenLinks: exactly four observed findings, one per rule, each with the
// suggestion the expectations give (spelled from the document's directory).
func TestM4BrokenLinks(t *testing.T) {
	env := m4Small(t)
	rules := []string{
		"integrity.broken_link@1", "integrity.broken_anchor@1", "integrity.case_mismatch@1", "integrity.link_to_renamed@1",
	}
	var got []m4env.Finding
	for _, r := range rules {
		got = append(got, env.Findings(t, r)...)
	}
	want := expected(t, "brokenLinks")
	if len(got) != 4 || len(want) != 4 {
		t.Fatalf("link findings = %d (want 4), planted %d: %v", len(got), len(want), findingPaths(got))
	}
	for i := range want {
		w := &want[i]
		t.Run(w.Rule, func(t *testing.T) {
			j := slices.IndexFunc(got, func(f m4env.Finding) bool { return f.Rule == w.Rule && f.Path == w.Path && f.Line == w.Line })
			if j < 0 {
				t.Fatalf("no %s at %s:%d among %v", w.Rule, w.Path, w.Line, got)
			}
			g := got[j]
			if g.Basis != "observed" || g.State != "confirmed" {
				t.Errorf("basis/state = %s/%s, want observed/confirmed", g.Basis, g.State)
			}
			var details struct {
				Suggestion string `json:"suggestion"`
			}
			if err := json.Unmarshal(w.Details, &details); err != nil {
				t.Fatal(err)
			}
			if details.Suggestion == "" {
				t.Fatalf("the expectation has no suggestion: %s", w.Details)
			}
			if wantSugg := path.Join(path.Dir(w.Path), details.Suggestion); g.Suggestion != wantSugg {
				t.Errorf("suggestion = %q, want %q", g.Suggestion, wantSugg)
			}
			if g.Evidence == 0 {
				t.Error("no evidence")
			}
		})
	}
}

// TestM4ArchitectureFamily is spec 15.4 architectureFamily: one version-family cluster of the four architecture
// documents, v2 its canonical document and the Source of truth (inferred: the ledger is empty, so no pin made it
// so), the other three superseded, and the old draft's reference to deleted code a high finding.
func TestM4ArchitectureFamily(t *testing.T) {
	env := m4Small(t)
	members := []string{
		"docs/architecture.md", "docs/architecture-new.md", "docs/architecture-final.md", "docs/architecture-final-v2.md",
	}
	const v2 = "docs/architecture-final-v2.md"
	t.Run("cluster", func(t *testing.T) {
		var found *store.TopicCluster
		for _, c := range env.Clusters(t) {
			if c.Kind == store.ClusterVersionFamily && strings.Contains(c.Label, "architecture") {
				found = &c
			}
		}
		if found == nil {
			t.Fatal("no architecture version_family cluster")
		}
		if len(found.Members) != len(members) {
			t.Errorf("members = %d, want %d", len(found.Members), len(members))
		}
		if found.Canonical != env.Doc(t, v2).Doc {
			t.Errorf("canonical = %s, want the id of %s", found.Canonical, v2)
		}
		if found.IsContested {
			t.Error("the family is contested; v2 leads by a clear gap")
		}
		for _, m := range found.Members {
			want := store.RoleSupersededCandidate
			if m.Doc == found.Canonical {
				want = store.RoleCanonical
			}
			if m.Role != want {
				t.Errorf("member %s role = %s, want %s", m.Doc, m.Role, want)
			}
		}
	})
	t.Run("labels", func(t *testing.T) {
		for _, p := range members {
			want := "superseded"
			if p == v2 {
				want = "source_of_truth"
			}
			if got := env.Label(t, p); got.Authority != want || got.Contested {
				t.Errorf("%s label = %+v, want %s and not contested", p, got, want)
			}
		}
		if a := env.Doc(t, v2).Scores.Authority; a < 60 {
			t.Errorf("v2 authority = %d, want at least Rules.sourceOfTruthMinA 60", a)
		}
	})
	t.Run("deleted code", func(t *testing.T) {
		var high []string
		for _, f := range env.Findings(t, "integrity.missing_reference@1") {
			if f.Severity == "high" {
				high = append(high, f.Path)
			}
		}
		// Planted (expectations.json, deletedReferences): engine_gateway.cpp in docs/architecture.md:7 and the deleted
		// function parse_packet_v1() in docs/architecture-new.md:8 (symbol history, b2-05) are high.
		slices.Sort(high)
		if want := []string{"docs/architecture-new.md", "docs/architecture.md"}; !slices.Equal(high, want) {
			t.Errorf("high missing references in %v, want %v", high, want)
		}
		if v := env.Doc(t, "docs/architecture.md").Scores.Validity; v != store.ValidityEvidenceBroken {
			t.Errorf("docs/architecture.md validity = %s, want evidence_broken", v)
		}
	})
}

// TestM4Duplicates is spec 15.4 exactAndNearDupes: the exact copy, the near duplicate and the duplicated section.
func TestM4Duplicates(t *testing.T) {
	env := m4Small(t)
	t.Run("exact", func(t *testing.T) {
		fs := env.Findings(t, "duplication.exact@1")
		if len(fs) != 1 || fs[0].Path != "docs/setup-copy.md" || fs[0].Basis != "observed" || fs[0].Severity != "medium" {
			t.Fatalf("exact findings = %+v, want one observed medium finding on docs/setup-copy.md", fs)
		}
		if !strings.Contains(fs[0].Title, "docs/setup.md") {
			t.Errorf("title %q does not name the original docs/setup.md", fs[0].Title)
		}
	})
	t.Run("near", func(t *testing.T) {
		fs := env.Findings(t, "duplication.near@2")
		if len(fs) != 1 || fs[0].Path != "TRIM_PLAN_V2.md" || fs[0].Basis != "inferred" || fs[0].State != "suspected" {
			t.Fatalf("near findings = %+v, want one inferred suspected finding on TRIM_PLAN_V2.md", fs)
		}
		var expl struct {
			Signals []struct {
				Data struct {
					Jaccard     float64 `json:"jaccard"`
					Containment float64 `json:"containment"`
				} `json:"data"`
			} `json:"signals"`
		}
		if err := json.Unmarshal([]byte(fs[0].Explanation), &expl); err != nil || len(expl.Signals) == 0 {
			t.Fatalf("explanation %s: %v", fs[0].Explanation, err)
		}
		d := expl.Signals[0].Data
		if d.Jaccard < 0.65 || d.Jaccard > 0.75 || d.Containment < 0.70 {
			t.Errorf("jaccard %.2f containment %.2f, want about 0.70 and at least 0.70", d.Jaccard, d.Containment)
		}
	})
	t.Run("section", func(t *testing.T) {
		var seen []string
		for line := range strings.SplitSeq(env.Dump(t), "\n") {
			if strings.Contains(line, `"dups.section@1"`) && strings.Contains(line, "Calibrating the sensor offsets") {
				seen = append(seen, line)
			}
		}
		if len(seen) == 0 {
			t.Fatal("no dups.section@1 evidence for the section duplicated across the guides")
		}
		both := strings.Join(seen, "\n")
		for _, p := range []string{"docs/dashboard.md", "docs/operator-guide.md"} {
			if !strings.Contains(both, p) {
				t.Errorf("the section duplicate does not involve %s", p)
			}
		}
	})
}

// TestM4CompletedPlan is spec 15.4 completedPlan: 19 of 20 tasks checked and 41 days idle is probably completed.
func TestM4CompletedPlan(t *testing.T) {
	env := m4Small(t)
	fs := env.Findings(t, "lifecycle.plan_probably_completed@1")
	if len(fs) != 1 || fs[0].Path != "IMPLEMENTATION_PLAN.md" || fs[0].Severity != "info" {
		t.Fatalf("findings = %+v, want one info finding on IMPLEMENTATION_PLAN.md", fs)
	}
	if !strings.Contains(fs[0].Title, "19 of 20") {
		t.Errorf("title %q does not give the 19 of 20 count", fs[0].Title)
	}
	d := env.Doc(t, "IMPLEMENTATION_PLAN.md")
	if d.Classification.LifecycleBase != "completed" {
		t.Errorf("lifecycle_base = %s, want completed", d.Classification.LifecycleBase)
	}
	if c := d.Scores.Completion; c == nil || *c < 0.94 || *c > 0.96 {
		t.Errorf("completion = %v, want 0.95", c)
	}
}

// TestM4OrphansAndIsland is spec 15.4 orphansAndIsland: three orphans and the four-document legacy island.
func TestM4OrphansAndIsland(t *testing.T) {
	env := m4Small(t)
	orphans := []string{"docs/glossary.md", "docs/release-checklist.md", "docs/vendor-evaluation.md"}
	island := []string{
		"docs/legacy-telemetry/collector.md", "docs/legacy-telemetry/overview.md", "docs/legacy-telemetry/retention.md",
		"docs/legacy-telemetry/wire-format.md",
	}
	t.Run("no inbound", func(t *testing.T) {
		if got := findingPaths(env.Findings(t, "orphan.no_inbound@1")); !slices.Equal(got, orphans) {
			t.Errorf("no_inbound on %v, want %v", got, orphans)
		}
	})
	t.Run("unreachable", func(t *testing.T) {
		want := slices.Sorted(slices.Values(append(slices.Clone(orphans), island...)))
		if got := findingPaths(env.Findings(t, "orphan.unreachable@1")); !slices.Equal(got, want) {
			t.Errorf("unreachable %v, want %v", got, want)
		}
	})
	t.Run("island", func(t *testing.T) {
		fs := env.Findings(t, "orphan.island@1")
		// The card says it in plain words: "4 documents only link to each other: legacy telemetry".
		if len(fs) != 1 || !strings.Contains(fs[0].Title, "4 documents only link to each other") || !strings.Contains(fs[0].Title, "legacy telemetry") {
			t.Fatalf("island findings = %+v, want one for legacy telemetry (4 documents)", fs)
		}
		for _, p := range island {
			if !strings.Contains(fs[0].Explanation, p) {
				t.Errorf("the island's fix prompt does not list %s", p)
			}
		}
	})
}
