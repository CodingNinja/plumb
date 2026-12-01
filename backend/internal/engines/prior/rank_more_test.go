package prior

import (
	"reflect"
	"slices"
	"testing"
)

func TestTokensEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ,;;  ", nil},
		{"the and for with", nil},
		{"a b c", nil}, // below MinTokenLen
		{"parseHTTPResponse", []string{"parse", "http", "response"}},
		{"snake_case_name", []string{"snake", "case", "name"}},
		{"Kafka2Topic", []string{"kafka2", "topic"}},
		{"Zürich Café", []string{"zürich", "café"}},
		{"queue queue", []string{"queue", "queue"}}, // order preserving, no dedupe
	}
	for _, c := range cases {
		if got := Tokens(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Tokens(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestTokensDeterministic(t *testing.T) {
	a := Tokens("Use RedisClient for rate_limiting, HTTPServer")
	for i := 0; i < 20; i++ {
		if b := Tokens("Use RedisClient for rate_limiting, HTTPServer"); !reflect.DeepEqual(a, b) {
			t.Fatalf("run %d differs: %v vs %v", i, a, b)
		}
	}
}

func TestRankEmptyInputs(t *testing.T) {
	if got := Rank(Query{Text: "redis rate limiting"}, nil, nil); got != nil {
		t.Errorf("no docs: %+v", got)
	}
	if got := Rank(Query{Text: ""}, corpus, nil); len(got) != 0 {
		t.Errorf("empty text: %+v", got)
	}
	if got := Rank(Query{Text: "the and for"}, corpus, nil); len(got) != 0 {
		t.Errorf("stop words only: %+v", got)
	}
	// A tripwire still fires with no usable text.
	got := Rank(Query{Text: ""}, corpus, map[string]string{"adr:0003": "graphql"})
	if len(got) != 1 || got[0].Key != "adr:0003" || got[0].Score != 0 {
		t.Errorf("tripwire with empty text: %+v", got)
	}
}

func TestRankTripwireForUnknownKeyIgnored(t *testing.T) {
	if got := Rank(Query{Text: "something unrelated"}, corpus, map[string]string{"adr:9999": "x"}); len(got) != 0 {
		t.Errorf("unknown tripwire key returned %+v", got)
	}
}

func TestRankScoreRangeAndSemanticZero(t *testing.T) {
	got := Rank(Query{Text: "use Redis for rate limiting"}, corpus, map[string]string{"adr:0003": "p"})
	if len(got) < 2 {
		t.Fatalf("want 2 results, got %+v", got)
	}
	for _, r := range got {
		if r.Score < 0 || r.Score > 1 {
			t.Errorf("%s score %v out of range", r.Key, r.Score)
		}
		if r.Semantic != 0 {
			t.Errorf("%s semantic = %v, want 0 in M5", r.Key, r.Semantic)
		}
	}
	if got[0].Key != "adr:0007" || got[1].Key != "adr:0003" {
		t.Errorf("order = %+v, scored match must precede tripwire-only", got)
	}
}

func TestRankIsDeterministicAndOrderIndependent(t *testing.T) {
	q := Query{Text: "use Redis for rate limiting", Paths: []string{"internal/ratelimit/limiter.go"}}
	want := Rank(q, corpus, nil)
	rev := slices.Clone(corpus)
	slices.Reverse(rev)
	for i := 0; i < 10; i++ {
		if got := Rank(q, rev, nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: %+v vs %+v", i, got, want)
		}
	}
}

func TestRankPathsAddButNeverDilute(t *testing.T) {
	base := Rank(Query{Text: "use Redis for rate limiting"}, corpus, nil)
	withPaths := Rank(Query{Text: "use Redis for rate limiting", Paths: []string{"a/b/c/unrelated_thing.go", "x/y/zzz.go"}}, corpus, nil)
	if len(base) != 1 || len(withPaths) != 1 || withPaths[0].Score < base[0].Score {
		t.Fatalf("unrelated paths changed result: %+v vs %+v", base, withPaths)
	}
	// Paths alone, with a matching file name, lift a borderline text match.
	weak := Query{Text: "rate limiting service for gateway"}
	a := Rank(weak, corpus, nil)
	b := Rank(Query{Text: weak.Text, Paths: []string{"internal/redis/limiter.go"}}, corpus, nil)
	sa, sb := 0.0, 0.0
	if len(a) > 0 {
		sa = a[0].Score
	}
	if len(b) > 0 {
		sb = b[0].Score
	}
	if sb < sa {
		t.Errorf("matching path lowered the score: %v -> %v", sa, sb)
	}
}

func TestRankLongUnrelatedQueryDoesNotPass(t *testing.T) {
	q := "we should rewrite the scheduler in Rust to improve startup latency and reduce memory, also Redis"
	if got := Rank(Query{Text: q}, corpus, nil); len(got) != 0 {
		t.Fatalf("diluted query passed: %+v", got)
	}
}

func TestRankHandlesInflectionAndCase(t *testing.T) {
	got := Rank(Query{Text: "REDIS RATE LIMITS"}, corpus, nil)
	if len(got) != 1 || got[0].Key != "adr:0007" {
		t.Fatalf("Rank = %+v", got)
	}
}

func TestRankTiesBrokenByKeyAcrossThreshold(t *testing.T) {
	docs := []Doc{{Key: "z", Title: "kafka queue", Text: "kafka queue"}, {Key: "m", Title: "kafka queue", Text: "kafka queue"}}
	got := Rank(Query{Text: "kafka queue"}, docs, nil)
	if len(got) != 2 || got[0].Key != "m" || got[1].Key != "z" {
		t.Fatalf("Rank = %+v", got)
	}
}
