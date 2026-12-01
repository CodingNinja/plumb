package integration

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
)

var updateM4Goldens = flag.Bool("update", false, "rewrite tests/integration/m4_golden/*.golden.json from this run (review the diff)")

// checkM4Golden compares got (indented, newline-terminated) with m4_golden/<name>.golden.json, or rewrites it
// with -update.
func checkM4Golden(t *testing.T, name string, got any) {
	t.Helper()
	raw, err := json.Marshal(got, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	v := jsontext.Value(raw)
	if err := v.Indent(jsontext.WithIndent("  ")); err != nil {
		t.Fatal(err)
	}
	b := append(bytes.Clone(v), '\n')
	file := filepath.Join("m4_golden", name+".golden.json")
	if *updateM4Goldens {
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file) //nolint:gosec // G304: file is a fixed name under m4_golden
	if err != nil {
		t.Fatalf("%v (run with -update to write it, then review it)", err)
	}
	if !bytes.Equal(want, b) {
		t.Errorf("%s differs from this run (go test ./tests/integration -run %s -update, then review the diff)\n--- golden\n%s--- got\n%s",
			file, t.Name(), want, b)
	}
}

// freshnessDocs are ten documents of the telltale fixture, chosen across intents and bands (agent instructions with a
// missing reference, a fresh README, architecture families, a plan, session notes, a guide with a broken anchor).
var freshnessDocs = []string{
	"README.md", "CLAUDE.md", "TRIM_ARCHITECTURE.md", "docs/architecture-final-v2.md", "docs/architecture.md",
	"docs/setup.md", "IMPLEMENTATION_PLAN.md", "docs/can-gateway.md", "docs/telemetry-pipeline.md", "GATEWAY_ANALYSIS.md",
}

// TestM4FreshnessGolden pins the freshness explanation (spec 10.6) of the worked example and of ten fixture
// documents, so a formula change surfaces as a reviewable diff. The worked example is the engine's golden
// (engines/freshness/testdata/worked_example.golden.json, built from the spec's inputs): its numbers are checked
// against the spec here. The ten documents are scored through the whole pipeline.
func TestM4FreshnessGolden(t *testing.T) {
	t.Run("worked example", func(t *testing.T) {
		b, err := os.ReadFile(filepath.Join("..", "..", "internal", "engines", "freshness", "testdata", "worked_example.golden.json"))
		if err != nil {
			t.Fatal(err)
		}
		var g struct {
			Score   int    `json:"score"`
			Band    string `json:"band"`
			Rule    string `json:"rule"`
			Signals []struct {
				ID     string  `json:"id"`
				Points float64 `json:"points"`
			} `json:"signals"`
			Validity struct {
				State string `json:"state"`
			} `json:"validity"`
		}
		if err := json.Unmarshal(b, &g); err != nil {
			t.Fatal(err)
		}
		if g.Score != 36 || g.Band != "stale" || g.Rule != "freshness@4" || g.Validity.State != "evidence_broken" {
			t.Errorf("worked example = %d %s %s %s, want 36 stale freshness@4 evidence_broken (spec 10.6)", g.Score, g.Band, g.Rule, g.Validity.State)
		}
		want := map[string]float64{"churn": 27.4, "missing": 30, "links": 3, "related": 2.5, "age": 0.94}
		got := map[string]float64{}
		for _, s := range g.Signals {
			got[s.ID] = s.Points
		}
		for id, pts := range want {
			if d := got[id] - pts; d > 0.01 || d < -0.01 {
				t.Errorf("signal %s = %v points, want %v", id, got[id], pts)
			}
		}
		if len(got) != len(want) {
			t.Errorf("signals = %v, want exactly %v", got, want)
		}
	})
	t.Run("ten documents", func(t *testing.T) {
		env := m4Small(t)
		for _, p := range freshnessDocs {
			t.Run(p, func(t *testing.T) {
				var expl struct {
					Freshness jsontext.Value `json:"freshness"`
					Validity  jsontext.Value `json:"validity"`
				}
				if err := json.Unmarshal([]byte(env.Doc(t, p).Scores.Explanation), &expl); err != nil {
					t.Fatal(err)
				}
				checkM4Golden(t, filepath.Join("freshness", strings.NewReplacer("/", "_", ".md", "").Replace(p)), map[string]any{
					"path": p, "freshness": expl.Freshness, "validity": expl.Validity,
				})
			})
		}
	})
}

// TestM4AuthorityGolden pins the explanation of five topic clusters of the telltale fixture (spec 10.7), with the
// document ids replaced by paths (an id is an implementation detail; the explanation names every member's path).
func TestM4AuthorityGolden(t *testing.T) {
	env := m4Small(t)
	byLabel := map[string]store.TopicCluster{}
	for _, c := range env.Clusters(t) {
		byLabel[c.Label] = c
	}
	for _, label := range []string{
		"Version family around docs/architecture-final-v2.md", "Version family around docs/setup.md",
		"Near duplicates around TRIM_ARCHITECTURE.md", "Same topic around docs/dashboard.md",
		"Same topic around docs/notes/layout-calm-throttle.md",
	} {
		t.Run(label, func(t *testing.T) {
			c, ok := byLabel[label]
			if !ok {
				t.Fatalf("no cluster %q among %d", label, len(byLabel))
			}
			var expl struct {
				Members []struct {
					Doc  string `json:"doc"`
					Path string `json:"path"`
				} `json:"members"`
			}
			if err := json.Unmarshal([]byte(c.Explanation), &expl); err != nil {
				t.Fatal(err)
			}
			text := c.Explanation
			for _, m := range expl.Members {
				text = strings.ReplaceAll(text, m.Doc, m.Path)
			}
			name := strings.ToLower(strings.NewReplacer(" ", "_", "/", "_", ".md", "", "-", "_").Replace(label))
			checkM4Golden(t, filepath.Join("authority", name), map[string]any{
				"label": c.Label, "kind": c.Kind, "explanation": jsontext.Value(text),
			})
		})
	}
}
