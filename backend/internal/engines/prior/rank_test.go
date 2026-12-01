package prior

import (
	"slices"
	"testing"
)

func TestTokens(t *testing.T) {
	got := Tokens("Use RedisClient for rate_limiting, HTTPServer")
	want := []string{"redi", "client", "rate", "limit", "http", "server"}
	// "redis" loses its plural-looking s: stemming is deliberately naive and applied to both sides.
	if !slices.Equal(got, want) {
		t.Fatalf("Tokens = %v, want %v", got, want)
	}
}

var corpus = []Doc{
	{Key: "adr:0007", Title: "Use Redis for rate limiting", Text: "Rejected: Redis for rate limiting. single-box deploy, no ops budget. In-process token bucket chosen."},
	{Key: "adr:0003", Title: "Adopt GraphQL", Text: "GraphQL rejected for the public API: REST is simpler for our clients and tooling."},
	{Key: "idea:cache", Title: "Edge caching", Text: "Cache pages at the edge. Abandoned: no CDN contract."},
}

func TestRankFindsPriorRejection(t *testing.T) {
	got := Rank(Query{Text: "use Redis for rate limiting"}, corpus, nil)
	if len(got) != 1 || got[0].Key != "adr:0007" || got[0].Score < Threshold || got[0].Score > 1 {
		t.Fatalf("Rank = %+v, want adr:0007 first and alone", got)
	}
}

func TestRankNovelProposalFindsNothing(t *testing.T) {
	if got := Rank(Query{Text: "migrate the build to Bazel with remote execution"}, corpus, nil); len(got) != 0 {
		t.Fatalf("Rank = %+v, want none", got)
	}
	// One shared word is not enough.
	if got := Rank(Query{Text: "add Redis session store for the admin console"}, corpus, nil); len(got) != 0 {
		t.Fatalf("one shared term passed: %+v", got)
	}
}

func TestRankTripwireLiftsBelowThreshold(t *testing.T) {
	got := Rank(Query{Text: "something unrelated"}, corpus, map[string]string{"adr:0003": "import graphql"})
	if len(got) != 1 || got[0].Key != "adr:0003" || got[0].Tripwire != "import graphql" {
		t.Fatalf("Rank = %+v", got)
	}
}

func TestRankBoundedAndDeterministic(t *testing.T) {
	var docs []Doc
	for _, k := range []string{"d", "c", "b", "a", "e"} {
		docs = append(docs, Doc{Key: k, Title: "queue broker kafka", Text: "queue broker kafka"})
	}
	got := Rank(Query{Text: "queue broker kafka"}, docs, nil)
	if len(got) != MaxMatches || got[0].Key != "a" || got[1].Key != "b" || got[2].Key != "c" {
		t.Fatalf("Rank = %+v, want a, b, c", got)
	}
}
