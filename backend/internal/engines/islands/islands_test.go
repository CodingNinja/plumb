package islands_test

import (
	"math"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/islands"
)

const day = int64(24 * 60 * 60 * 1000)

func dn(id string) engine.Node { return engine.Node{Kind: engine.NodeDoc, ID: id} }

func link(a, b string) islands.Link {
	return islands.Link{A: dn(a), B: dn(b), Tier: engine.Direct}
}

func doc(uid string, changed int64, headings ...string) islands.Doc {
	return islands.Doc{UID: uid, Path: "docs/" + uid + ".md", ContentOID: "c" + uid, ChangedMs: changed, Headings: headings}
}

func uids(isl *islands.Island) []string {
	var out []string
	for _, d := range isl.Docs {
		out = append(out, d.UID)
	}
	return out
}

func TestComponentsAndIslandRules(t *testing.T) {
	root := doc("r1", 100*day)
	root.Root = true
	in := islands.Input{
		AsOfMs: 200 * day,
		Docs: []islands.Doc{
			doc("a1", 100*day), doc("a2", 100*day), doc("a3", 100*day), // island a1-a2-a3
			root, doc("r2", 100*day), // r1-r2 reachable
			doc("s1", 100*day), doc("s2", 100*day), // s1-s2 documented subsystem
			doc("m1", 100*day), doc("m2", 100*day), // only a semantic edge: no component
			doc("f1", 100*day), doc("f2", 100*day), // f1 links to a file only
			doc("lone", 100*day),
		},
		Subsystems: []islands.Subsystem{{ID: "sub", Documented: true}, {ID: "other", Documented: false}},
		Links: []islands.Link{
			link("a1", "a2"), link("a3", "a2"),
			link("r1", "r2"),
			link("s1", "s2"),
			{A: dn("s2"), B: engine.Node{Kind: engine.NodeSubsystem, ID: "sub"}, Tier: engine.Structural},
			{A: dn("m1"), B: dn("m2"), Tier: engine.Semantic},
			{A: dn("f1"), B: engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}, Tier: engine.Direct},
			{A: dn("f1"), B: dn("f1"), Tier: engine.Direct},
			{A: dn("f2"), B: dn("missing"), Tier: engine.Direct},
		},
	}
	res := islands.Find(&in)
	if len(res.Components) != 3 {
		t.Fatalf("components = %+v", res.Components)
	}
	if got := res.Components[0]; got.ID != 1 || !slices.Equal(got.Nodes, []engine.Node{dn("a1"), dn("a2"), dn("a3")}) {
		t.Errorf("component 1 = %+v", got)
	}
	if res.Components[2].ID != 3 || res.Components[2].Nodes[len(res.Components[2].Nodes)-1].Kind != engine.NodeSubsystem {
		t.Errorf("component 3 = %+v", res.Components[2])
	}
	if len(res.Islands) != 1 || !slices.Equal(uids(&res.Islands[0]), []string{"a1", "a2", "a3"}) || res.Islands[0].Component != 1 || res.Islands[0].Rank != 1 {
		t.Fatalf("islands = %+v", res.Islands)
	}
}

func TestUndocumentedSubsystemKeepsTheIsland(t *testing.T) {
	in := islands.Input{
		AsOfMs: day, Docs: []islands.Doc{doc("a", day), doc("b", day)},
		Subsystems: []islands.Subsystem{{ID: "x"}},
		Links:      []islands.Link{link("a", "b"), {A: dn("b"), B: engine.Node{Kind: engine.NodeSubsystem, ID: "x"}, Tier: engine.Direct}},
	}
	if res := islands.Find(&in); len(res.Islands) != 1 {
		t.Fatalf("islands = %+v", res.Islands)
	}
}

func TestRankingAndTimes(t *testing.T) {
	in := islands.Input{
		AsOfMs: 1000 * day,
		Docs: []islands.Doc{
			doc("a1", 990*day), doc("a2", 100*day), // 2 docs, recent
			doc("b1", 990*day), doc("b2", 990*day), doc("b3", 0), // 3 docs, recent: wins
			doc("c1", 0), doc("c2", 0), // nothing known: score 0
		},
		Links: []islands.Link{link("a1", "a2"), link("b1", "b2"), link("b2", "b3"), link("c1", "c2")},
	}
	res := islands.Find(&in)
	if len(res.Islands) != 3 {
		t.Fatalf("islands = %+v", res.Islands)
	}
	got := []string{res.Islands[0].Docs[0].UID, res.Islands[1].Docs[0].UID, res.Islands[2].Docs[0].UID}
	if !slices.Equal(got, []string{"b1", "a1", "c1"}) {
		t.Errorf("ranking = %v", got)
	}
	a := res.Islands[1]
	if a.NewestMs != 990*day || a.OldestMs != 100*day || a.Rank != 2 {
		t.Errorf("times/rank = %+v", a)
	}
	if want := math.Pow(0.5, 10/islands.RecencyHalfLifeDays); math.Abs(a.Recency-want) > 1e-9 || math.Abs(a.Score-2*want) > 1e-9 {
		t.Errorf("recency %v score %v", a.Recency, a.Score)
	}
	if c := res.Islands[2]; c.Recency != 0 || c.Score != 0 || c.NewestMs != 0 {
		t.Errorf("unknown times = %+v", c)
	}
}

func TestLabel(t *testing.T) {
	in := islands.Input{
		AsOfMs: day,
		Docs: []islands.Doc{
			doc("a", day, "Legacy Telemetry", "The Pipeline", "2024"),
			doc("b", day, "legacy telemetry agent", "Overview"),
			doc("c", day, "Telemetry: legacy and the pipeline", "Zebra"),
		},
		Links: []islands.Link{link("a", "b"), link("b", "c")},
	}
	if got := islands.Find(&in).Islands[0].Label; got != "legacy telemetry" {
		t.Errorf("label = %q", got)
	}
	// Ties are alphabetical; stop words, numbers and short words never count.
	in.Docs = []islands.Doc{doc("a", day, "Zeta of it", "Alpha 2024"), doc("b", day, "Mid")}
	in.Links = []islands.Link{link("a", "b")}
	if got := islands.Find(&in).Islands[0].Label; got != "alpha mid" {
		t.Errorf("tie label = %q", got)
	}
	in.Docs = []islands.Doc{doc("a", day), doc("b", day, "To it")}
	if got := islands.Find(&in).Islands[0].Label; got != "" {
		t.Errorf("empty label = %q", got)
	}
}

func TestDeterministicUnderShuffle(t *testing.T) {
	base := islands.Input{
		AsOfMs: 300 * day,
		Docs: []islands.Doc{
			doc("a", 10*day, "Alpha"), doc("b", 20*day, "Beta"), doc("c", 30*day, "Gamma"), doc("d", 40*day, "Delta"),
			doc("e", 50*day), doc("f", 60*day),
		},
		Links: []islands.Link{link("a", "b"), link("c", "b"), link("d", "e"), link("e", "f"), link("f", "d")},
	}
	want := islands.Find(&base)
	state := uint64(88172645463325252)
	next := func(n int) int { // xorshift64: a fixed sequence keeps the shuffles reproducible
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		return int(state % 1000003 % uint64(n)) //nolint:gosec // G115: n is a small positive slice length
	}
	shuffle := func(n int, swap func(i, j int)) {
		for i := n - 1; i > 0; i-- {
			swap(i, next(i+1))
		}
	}
	for range 20 {
		in := base
		in.Docs = slices.Clone(base.Docs)
		in.Links = slices.Clone(base.Links)
		shuffle(len(in.Docs), func(i, j int) { in.Docs[i], in.Docs[j] = in.Docs[j], in.Docs[i] })
		shuffle(len(in.Links), func(i, j int) { in.Links[i], in.Links[j] = in.Links[j], in.Links[i] })
		for i := range in.Links {
			if i%2 == 0 {
				in.Links[i].A, in.Links[i].B = in.Links[i].B, in.Links[i].A
			}
		}
		if got := islands.Find(&in); !equal(got, want) {
			t.Fatalf("shuffled result differs:\n%+v\n%+v", got, want)
		}
	}
}

func equal(a, b islands.Result) bool {
	return slices.EqualFunc(a.Components, b.Components, func(x, y islands.Component) bool {
		return x.ID == y.ID && slices.Equal(x.Nodes, y.Nodes)
	}) && slices.EqualFunc(a.Islands, b.Islands, func(x, y islands.Island) bool {
		return x.Component == y.Component && x.Label == y.Label && x.Score == y.Score && x.Rank == y.Rank &&
			slices.EqualFunc(x.Docs, y.Docs, func(p, q islands.Doc) bool { return p.UID == q.UID })
	})
}

func TestCandidateIsAValidFinding(t *testing.T) {
	in := islands.Input{
		AsOfMs: 400 * day,
		Docs:   []islands.Doc{doc("u2", 10*day, "Legacy telemetry"), doc("u1", 20*day, "Legacy telemetry"), doc("u3", 15*day)},
		Links:  []islands.Link{link("u1", "u2"), link("u2", "u3")},
	}
	isl := islands.Find(&in).Islands[0]
	c, err := islands.Candidate(&isl)
	if err != nil {
		t.Fatal(err)
	}
	if c.Rule != islands.RuleIsland || c.Subject.ID != "u1" || c.Severity != engine.Info || c.Basis != engine.Observed || len(c.Evidence) != 3 {
		t.Fatalf("candidate = %+v", c)
	}
	rs, err := engine.NewRuleSet(islands.Rules())
	if err != nil {
		t.Fatal(err)
	}
	f, err := engine.NewFinding(&c, rs)
	if err != nil {
		t.Fatalf("NewFinding: %v", err)
	}
	if f.Category != engine.CategoryOrphan || f.Fingerprint != engine.Fingerprint(islands.RuleIsland, "u1", "island") {
		t.Errorf("finding = %+v", f)
	}
	// An unlabelled island is named by its first member.
	isl.Label = ""
	if c, err = islands.Candidate(&isl); err != nil || c.Title != "3 documents only link to each other: docs/u1.md" {
		t.Errorf("unlabelled title = %q, %v", c.Title, err)
	}
	if j, err := islands.ExplanationJSON(&isl); err != nil || j == "" || j[0] != '{' {
		t.Errorf("explanation = %q, %v", j, err)
	}
}
