package query

import (
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

type fakeDecisions struct {
	store.DecisionReader
	c store.PriorCorpus
}

func (f fakeDecisions) PriorCorpus(context.Context, store.SnapshotKey) (store.PriorCorpus, error) {
	return f.c, nil
}

func TestCheckPrior(t *testing.T) {
	r := fakeDecisions{c: store.PriorCorpus{
		Decisions: []store.DecisionRecord{{
			Key: "adr:0007", Title: "Use Redis for rate limiting", Status: store.DecisionRejected, SourcePath: "docs/adr/0007.md", SourceLine: 1,
			Options: []store.DecisionOption{
				{Title: "Redis", Outcome: store.OptionRejected, Reason: "single-box deploy, no ops budget"},
				{Title: "In-process token bucket", Outcome: store.OptionChosen},
			},
		}},
		Ideas: []store.IdeaRecord{{Key: "idea:cdn", Title: "Edge caching", Summary: "cache at the edge", Status: store.IdeaAbandoned, WhyNot: "no CDN contract"}},
	}}
	start := time.Now()
	got, err := checkPrior(context.Background(), r, store.SnapshotKey{}, "use Redis for rate limiting", []string{"internal/ratelimit/limiter.go"})
	perfwarn.Check(t, "check_prior_decisions", time.Since(start), 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Key != "adr:0007" || got[0].Reasoning != "single-box deploy, no ops budget" || len(got[0].Alternatives) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].MatchBasis != "lexical + semantic similarity (not an AI verdict)" {
		t.Errorf("match basis %q", got[0].MatchBasis)
	}
	none, err := checkPrior(context.Background(), r, store.SnapshotKey{}, "migrate the build to Bazel", nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("novel proposal: %+v, %v", none, err)
	}
}
