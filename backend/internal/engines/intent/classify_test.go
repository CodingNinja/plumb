package intent

import (
	"math"
	"testing"
)

func TestClassifyEvidenceSources(t *testing.T) {
	tests := []struct {
		name      string
		in        Input
		want      Intent
		score     float64 // s1
		basis     Basis
		secondary float64 // s2
	}{
		{"frontmatter type", Input{Path: "x.md", Frontmatter: map[string]any{"type": "ADR"}}, Decision, WeightFrontmatter, BasisFrontmatter, 0},
		{"frontmatter kind with spaces", Input{Path: "x.md", Frontmatter: map[string]any{"kind": "Design Proposal"}}, DesignProposal, WeightFrontmatter, BasisFrontmatter, 0},
		{"frontmatter category list", Input{Path: "x.md", Frontmatter: map[string]any{"category": []any{"misc", "rfc"}}}, Specification, WeightFrontmatter, BasisFrontmatter, 0},
		{"frontmatter unknown value", Input{Path: "x.md", Frontmatter: map[string]any{"type": "banana"}}, Other, 0, BasisStructure, 0},
		{"exact filename readme", Input{Path: "pkg/README.md"}, Readme, WeightFilename, BasisPath, 0},
		{"exact filename changelog", Input{Path: "CHANGELOG.md"}, Changelog, WeightFilename, BasisPath, 0},
		{"exact filename history", Input{Path: "HISTORY.md"}, Changelog, WeightFilename, BasisPath, 0},
		{"exact filename todo", Input{Path: "TODO.md"}, Todo, WeightFilename, BasisPath, 0},
		{"exact filename copilot", Input{Path: ".github/copilot-instructions.md"}, AgentInstructions, WeightFilename, BasisPath, 0},
		{"agent-instructions adapter", Input{Path: ".cursor/rules/style.mdc", AdapterID: AdapterAgentInstructions}, AgentInstructions, WeightFilename, BasisPath, 0},
		{"directory adr", Input{Path: "docs/adr/0001-use-go.md"}, Decision, WeightDirectory, BasisPath, 0},
		{"directory specs", Input{Path: "specs/wire.md"}, Specification, WeightDirectory, BasisPath, 0},
		{"directory meetings", Input{Path: "meetings/2026-01-01.md"}, MeetingNotes, WeightDirectory, BasisPath, 0},
		{"directory scratch", Input{Path: "scratch/a.md"}, SessionNotes, WeightDirectory, BasisPath, 0},
		{"directory proposals", Input{Path: "docs/proposals/search.md"}, DesignProposal, WeightDirectory, BasisPath, 0},
		{"filename token", Input{Path: "docs/ROADMAP.md"}, Plan, WeightToken, BasisPath, 0},
		{"filename token two words", Input{Path: "docs/getting_started.md"}, GuideSetup, WeightToken, BasisPath, 0},
		{"two tokens add up", Input{Path: "docs/API_REFERENCE.md"}, APIReference, 2 * WeightToken, BasisPath, 0},
		{"structure adr headings", Input{Path: "x.md", StructureFeatures: map[string]float64{"adr_headings": 3.0}}, Decision, WeightADRHeadings, BasisStructure, 0},
		{"structure task density", Input{Path: "x.md", StructureFeatures: map[string]float64{"task_density": 0.5}}, Plan, WeightTaskDensity, BasisStructure, 0},
		{"structure task density at threshold", Input{Path: "x.md", StructureFeatures: map[string]float64{"task_density": TaskDensityMin}}, Other, 0, BasisStructure, 0},
		{"structure investigation", Input{Path: "x.md", StructureFeatures: map[string]float64{"investigation_headings": 2.0}}, Investigation, WeightInvestigationHeads, BasisStructure, 0},
		{"structure offset table", Input{Path: "x.md", StructureFeatures: map[string]float64{"offset_table_rows": 4.0}}, Specification, WeightByteTables, BasisStructure, 0},
		{"structure hex literals", Input{Path: "x.md", StructureFeatures: map[string]float64{"hex_literals": 9.0}}, Specification, WeightByteTables, BasisStructure, 0},
		{"structure few hex literals", Input{Path: "x.md", StructureFeatures: map[string]float64{"hex_literals": 2.0}}, Other, 0, BasisStructure, 0},
		{"structure install and shell", Input{Path: "x.md", StructureFeatures: map[string]float64{"install_headings": 1.0, "shell_blocks": 2.0}}, GuideSetup, WeightInstallAndShell, BasisStructure, 0},
		{"structure install without shell", Input{Path: "x.md", StructureFeatures: map[string]float64{"install_headings": 1.0}}, Other, 0, BasisStructure, 0},
		{"structure http endpoints", Input{Path: "x.md", StructureFeatures: map[string]float64{"http_endpoints": 5.0}}, APIReference, WeightHTTPEndpoints, BasisStructure, 0},
		{"structure version headings", Input{Path: "x.md", StructureFeatures: map[string]float64{"version_headings": 4.0}}, Changelog, WeightVersionHeadings, BasisStructure, 0},
		{"modality", Input{Path: "x.md", StructureFeatures: map[string]float64{"future_modal_ratio": 0.3}}, DesignProposal, WeightModality, BasisStructure, 0},
		{"modality at threshold", Input{Path: "x.md", StructureFeatures: map[string]float64{"future_modal_ratio": FutureModalMin}}, Other, 0, BasisStructure, 0},
		{"nothing matches", Input{Path: "docs/random.md"}, Other, 0, BasisStructure, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := Classify(&tc.in)
			if r.Intent != tc.want || r.Basis != tc.basis {
				t.Fatalf("got %s/%s, want %s/%s (scores %+v)", r.Intent, r.Basis, tc.want, tc.basis, r.Scores)
			}
			want := tc.score / (tc.score + tc.secondary + 1)
			if math.Abs(r.Confidence-want) > 1e-12 {
				t.Errorf("confidence = %v, want %v", r.Confidence, want)
			}
		})
	}
}

func TestClassifyTelltales(t *testing.T) {
	tests := []struct {
		path string
		want Intent
	}{
		{"IMPLEMENTATION_PLAN.md", Plan},
		{"CLAUDE.md", AgentInstructions},
		{"AGENTS.md", AgentInstructions},
		{"docs/decisions/0007-wal.md", Decision},
		{"docs/investigations/slow-startup.md", Investigation},
		{"README.md", Readme},
	}
	for _, tc := range tests {
		if got := Classify(&Input{Path: tc.path}).Intent; got != tc.want {
			t.Errorf("%s = %s, want %s", tc.path, got, tc.want)
		}
	}
}

func TestClassifyConfidenceUsesRunnerUp(t *testing.T) {
	// plans/ (+3) and PLAN (+2) both plan; ARCHITECTURE token +2 architecture, +0.5 as the last word of the name.
	r := Classify(&Input{Path: "plans/PLAN_ARCHITECTURE.md"})
	if r.Intent != Plan {
		t.Fatalf("intent = %s", r.Intent)
	}
	if want := 5.0 / (5.0 + 2.5 + 1); math.Abs(r.Confidence-want) > 1e-12 {
		t.Errorf("confidence = %v, want %v", r.Confidence, want)
	}
	if len(r.Scores) != 2 || r.Scores[0].Intent != Plan || r.Scores[1].Intent != Architecture || len(r.Scores[0].Evidence) != 2 {
		t.Errorf("scores = %+v", r.Scores)
	}
}

func TestClassifyFrontmatterBeatsWeakerPathEvidence(t *testing.T) {
	r := Classify(&Input{Path: "docs/plans/x.md", Frontmatter: map[string]any{"type": "adr"}})
	if r.Intent != Decision || r.Basis != BasisFrontmatter {
		t.Errorf("got %s/%s", r.Intent, r.Basis)
	}
	// Frontmatter that loses to stronger path evidence leaves the basis to the winner.
	r = Classify(&Input{Path: "README.md", Frontmatter: map[string]any{"type": "plan"}})
	if r.Intent != Plan || r.Basis != BasisFrontmatter {
		t.Errorf("6 vs 5: got %s/%s", r.Intent, r.Basis)
	}
	r = Classify(&Input{Path: "plans/ROADMAP_PLAN.md", Frontmatter: map[string]any{"type": "readme"}})
	if r.Intent != Plan || r.Basis != BasisPath {
		t.Errorf("7 vs 6 for plan: got %s/%s (scores %+v)", r.Intent, r.Basis, r.Scores)
	}
}

func TestClassifyTiesBreakInTaxonomyOrder(t *testing.T) {
	// dated headings give session_notes and meeting_notes +2 each: session_notes is earlier in Order.
	in := Input{Path: "x.md", StructureFeatures: map[string]float64{"dated_headings": 4.0}}
	for range 20 {
		if r := Classify(&in); r.Intent != SessionNotes || r.Scores[1].Intent != MeetingNotes {
			t.Fatalf("got %+v", r)
		}
	}
	// A meetings/ directory breaks the tie the other way by evidence, not by order.
	in.Path = "meetings/x.md"
	if r := Classify(&in); r.Intent != MeetingNotes || r.Basis != BasisPath {
		t.Errorf("got %+v", r)
	}
}

// The document-groups fixes (decisions/ui-03-document-groups.md).
func TestClassifyDocumentGroupFixes(t *testing.T) {
	tests := []struct {
		path string
		want Intent
	}{
		// Two equal tokens: the last word of the name is the head of the phrase.
		{"DESIGN_PLAN.md", Plan},
		{"PLAN_DESIGN.md", DesignProposal},
		{"notes/device-api-plan.md", Plan},
		// notes/ is a generic folder: a specific file name outranks it, and it still classifies a bare name.
		{"notes/base-class-plan.md", Plan},
		{"notes/device-api-design.md", DesignProposal},
		{"notes/handover-2026-11-27.md", SessionNotes},
		{"sessions/x-plan.md", SessionNotes},
		// A page called "analysis" in the published docs describes the analysis tool.
		{"site/docs/workbench/analysis.md", GuideSetup},
		{"notes/analysis.md", Investigation},
		{"analysis.md", Investigation},
	}
	for _, tc := range tests {
		if r := Classify(&Input{Path: tc.path}); r.Intent != tc.want {
			t.Errorf("%s = %s, want %s (scores %+v)", tc.path, r.Intent, tc.want, r.Scores)
		}
	}
}

func TestClassifyOverrides(t *testing.T) {
	loud := Input{Path: "README.md", Frontmatter: map[string]any{"type": "adr"}, StructureFeatures: map[string]float64{"adr_headings": 3.0}}
	g := loud
	g.IsGenerated = true
	if r := Classify(&g); r.Intent != GeneratedReference || r.Confidence != 1 || r.Basis != BasisStructure || len(r.Scores) != 0 {
		t.Errorf("generated = %+v", r)
	}
	l := loud
	l.IsLFSPointer = true
	if r := Classify(&l); r.Intent != LFSPointer || r.Confidence != 1 || r.Basis != BasisStructure {
		t.Errorf("lfs = %+v", r)
	}
	both := g
	both.IsLFSPointer = true
	if r := Classify(&both); r.Intent != LFSPointer {
		t.Errorf("both = %s, want lfs_pointer (a pointer is never parsed)", r.Intent)
	}
}

func TestClassifyNonEnglishKeepsLanguageAgnosticEvidence(t *testing.T) {
	text := map[string]float64{"adr_headings": 3.0, "investigation_headings": 2.0, "install_headings": 1.0, "shell_blocks": 2.0, "future_modal_ratio": 0.5}
	for _, lang := range []string{"de", "de-DE", "fr", "ja"} {
		r := Classify(&Input{Path: "x.md", Language: lang, StructureFeatures: text})
		if r.Intent != Other || r.Confidence != 0 {
			t.Errorf("%s: text cues applied: %+v", lang, r)
		}
		r = Classify(&Input{Path: "docs/adr/0001.md", Language: lang, StructureFeatures: text})
		if r.Intent != Decision || r.Scores[0].Score != WeightDirectory {
			t.Errorf("%s: directory evidence lost or text cue counted: %+v", lang, r)
		}
		r = Classify(&Input{Path: "x.md", Language: lang, StructureFeatures: map[string]float64{"task_density": 0.6, "version_headings": 2.0}})
		if r.Intent != Changelog { // 3 beats 2: structural cues still count
			t.Errorf("%s: structural cues lost: %+v", lang, r)
		}
	}
	for _, lang := range []string{"", "en", "en-GB", "EN_us"} {
		if r := Classify(&Input{Path: "x.md", Language: lang, StructureFeatures: text}); r.Intent == Other {
			t.Errorf("%q: English text cues skipped", lang)
		}
	}
}

func TestClassifyIsDeterministicAndDoesNotMutate(t *testing.T) {
	in := Input{Path: "docs/ARCHITECTURE_OVERVIEW.md", Frontmatter: map[string]any{"type": "architecture"}, StructureFeatures: map[string]float64{"future_modal_ratio": 0.4}}
	first := Classify(&in)
	for range 10 {
		got := Classify(&in)
		if got.Intent != first.Intent || got.Confidence != first.Confidence || len(got.Scores) != len(first.Scores) {
			t.Fatalf("not deterministic: %+v vs %+v", got, first)
		}
	}
	if len(in.StructureFeatures) != 1 || len(in.Frontmatter) != 1 {
		t.Error("input mutated")
	}
}

func TestOrderCoversTaxonomy(t *testing.T) {
	seen := map[Intent]bool{}
	for _, i := range Order {
		if seen[i] {
			t.Errorf("duplicate %s in Order", i)
		}
		seen[i] = true
	}
	if len(Order) != 18 {
		t.Errorf("Order has %d intents, want the 18 of §10.7", len(Order))
	}
	for _, m := range []map[string]Intent{exactFilenames, directories, filenameTokens, frontmatterValues} {
		for k, i := range m {
			if !seen[i] {
				t.Errorf("%s maps to %s, not in Order", k, i)
			}
		}
	}
}
