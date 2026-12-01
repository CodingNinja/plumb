package tripwires

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func TestSuggestIoredis(t *testing.T) {
	got := Suggest(Option{
		DecisionKey: "adr:0007", Outcome: "rejected",
		SubjectTokens: `["ioredis","single-box","the","Redis cluster","src/cache/**"]`,
	})
	if len(got) < 2 || got[0] != (Suggestion{"adr:0007", KindPackage, "ioredis"}) {
		t.Fatalf("got %+v", got)
	}
	if len(got) > MaxSuggestions {
		t.Fatalf("too many: %+v", got)
	}
	if got[1].Kind != KindPathGlob {
		t.Fatalf("want glob second: %+v", got)
	}
}

func TestSuggestOnlyRejectedOrDeferred(t *testing.T) {
	if got := Suggest(Option{Outcome: "chosen", SubjectTokens: `["ioredis"]`}); got != nil {
		t.Fatalf("chosen got %+v", got)
	}
	got := Suggest(Option{DecisionKey: "d", Outcome: "deferred", SubjectTokens: `{"kw":["Binnacle","tiny"]}`})
	if len(got) != 1 || got[0].Kind != KindKeyword || got[0].Pattern != "binnacle" {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckSources(t *testing.T) {
	tws := []Tripwire{
		{ID: "t1", DecisionKey: "adr:0007", Kind: KindPackage, Pattern: "ioredis", Enabled: true},
		{ID: "t2", DecisionKey: "adr:0007", Kind: KindKeyword, Pattern: "memcached", Enabled: false},
		{ID: "t3", DecisionKey: "adr:0009", Kind: KindPathGlob, Pattern: "src/legacy/**", Enabled: true},
	}
	src := &Sources{
		Dependencies: []Dependency{{"npm", "ioredis", "package.json", 12}, {"npm", "redis-mock", "package.json", 13}},
		Imports:      []ImportLine{{"a.ts", 3, `import Redis from "ioredis/built"`}, {"b.ts", 1, `import x from "ioredisx"`}},
		Texts: []Text{
			{Source: SourceDoc, Path: "docs/a.md", Body: "intro\nwe could use IORedis here\n"},
			{Source: SourceProposal, Body: "memcached is nice"},
		},
		Paths: []string{"src/legacy/x/y.go", "src/new/z.go"},
	}
	hits := Check(tws, src)
	var n1, n3 int
	for _, h := range hits {
		switch h.TripwireID {
		case "t1":
			n1++
		case "t3":
			n3++
		default:
			t.Fatalf("unexpected %+v", h)
		}
	}
	if n1 != 3 || n3 != 1 {
		t.Fatalf("n1=%d n3=%d hits=%+v", n1, n3, hits)
	}
	cands, err := Candidates(hits)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := engine.NewRuleSet(Rules())
	if err != nil {
		t.Fatal(err)
	}
	for i := range cands {
		if _, err := engine.NewFinding(&cands[i], rs); err != nil {
			t.Fatal(err)
		}
	}
	if len(cands) != 4 {
		t.Fatalf("candidates %d", len(cands))
	}
	if pm := PriorMatches(hits); len(pm) != 2 || pm[0].DecisionKey != "adr:0007" {
		t.Fatalf("prior %+v", pm)
	}
}
