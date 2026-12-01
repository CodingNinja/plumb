package expect_test

import (
	"encoding/json/v2"
	"os"
	"testing"

	"plumb.app/backend/internal/testsupport/expect"
)

func TestLoadSmallFindsFourAliases(t *testing.T) {
	e := expect.Load(t, "small")
	if e.AsOf == "" {
		t.Fatal("as_of empty")
	}
	if got := len(e.ExpectedAliases); got != 4 {
		t.Fatalf("expected_aliases: got %d rows, want 4", got)
	}
	for _, a := range e.ExpectedAliases {
		if a.FromID == "" || a.Scenario == "" || a.Method == "" {
			t.Fatalf("alias row incomplete: %+v", a)
		}
	}
	if len(e.ExpectedDocs) == 0 || len(e.ExpectedClusters) == 0 || len(e.ExpectedCounts) == 0 || len(e.ExpectedFindings) == 0 || len(e.Negative) == 0 {
		t.Fatal("a small expectations list is empty")
	}
}

func TestLoadEdgeAndFilters(t *testing.T) {
	e := expect.Load(t, "edge")
	if len(e.ExpectedDocs) == 0 || len(e.Negative) == 0 || len(e.ExpectedAliases) != 0 {
		t.Fatalf("edge shape unexpected: docs %d negative %d aliases %d", len(e.ExpectedDocs), len(e.Negative), len(e.ExpectedAliases))
	}
	c := e.ExpectedCounts[0]
	got := e.Counts(expect.Match{Scenario: c.Scenario, Repo: c.Repo})
	if len(got) == 0 {
		t.Fatal("filter by scenario and repo lost its own row")
	}
	for _, r := range got {
		if r.Scenario != c.Scenario || r.Repo != c.Repo {
			t.Fatalf("filter let through %+v", r)
		}
	}
	if n := len(e.Counts(expect.Match{Scenario: "no-such-scenario"})); n != 0 {
		t.Fatalf("unknown scenario matched %d rows", n)
	}
}

func TestClusterKindFilter(t *testing.T) {
	e := expect.Load(t, "small")
	kind := e.ExpectedClusters[0].Kind
	got := e.Clusters(expect.Match{Kind: kind})
	if len(got) == 0 {
		t.Fatalf("no cluster of kind %q", kind)
	}
	for _, c := range got {
		if c.Kind != kind {
			t.Fatalf("kind filter let through %q", c.Kind)
		}
	}
	if len(e.Clusters(expect.Match{Kind: "no-such-kind"})) != 0 {
		t.Fatal("unknown kind matched")
	}
}

func TestSeedPath(t *testing.T) {
	p := expect.SeedPath(t, "claimValues")
	b, err := os.ReadFile(p) // #nosec G304 -- a fixture path from the locator, read-only
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("seed %s is not JSON: %v", p, err)
	}
}
