package tripwires

import (
	"context"
	"testing"
)

type fakeJudge struct{ yes bool }

func (f fakeJudge) Contradicts(_ context.Context, d Decision, _ Hit, _ string) (Contradiction, bool, error) {
	return Contradiction{Sentence: d.Sentences[0], Why: "the change adds the rejected option"}, f.yes, nil
}

func TestKeywordNeedsAChangeAndAContradiction(t *testing.T) {
	dec := map[string]Decision{"d1": {Key: "d1", Sentences: []string{"We build a web app now, native iOS later."}}}
	kw := func(since string) Hit {
		return Hit{TripwireID: "t", DecisionKey: "d1", Kind: KindKeyword, Pattern: "ios", Source: SourceDoc, Path: "a.md", Since: since, Excerpt: "ios"}
	}
	// A keyword alone (no judge, or text that was already there) never creates a finding.
	for _, c := range []struct {
		hit Hit
		j   Judge
	}{{kw(SinceAfter), nil}, {kw(SinceUnchecked), fakeJudge{true}}, {kw(SinceAfter), fakeJudge{false}}} {
		hs, err := Judged(context.Background(), []Hit{c.hit}, dec, c.j)
		if err != nil {
			t.Fatal(err)
		}
		if cands, _ := Candidates(hs); len(cands) != 0 {
			t.Fatalf("%v: %d findings", c.hit.Since, len(cands))
		}
	}
	// An unjudged keyword hit handed straight to Candidates is dropped too.
	if cands, _ := Candidates([]Hit{kw(SinceAfter)}); len(cands) != 0 {
		t.Fatal("unjudged keyword hit became a finding")
	}
	// A change the judge says contradicts the decision names the sentence.
	hs, _ := Judged(context.Background(), []Hit{kw(SinceAfter)}, dec, fakeJudge{true})
	cands, err := Candidates(hs)
	if err != nil || len(cands) != 1 {
		t.Fatalf("%v %d", err, len(cands))
	}
	if s := cands[0].Explanation.Summary; !contains(s, "We build a web app now, native iOS later.") {
		t.Errorf("summary does not name the sentence: %s", s)
	}
}

func contains(s, sub string) bool { return len(sub) > 0 && indexOf(s, sub) >= 0 }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// asJudged marks keyword hits as judged, for tests of what a finding looks like once the judge agreed.
func asJudged(hits []Hit) []Hit {
	out := append([]Hit(nil), hits...)
	for i := range out {
		out[i].Contradicts = &Contradiction{Sentence: "s", Why: "w"}
	}
	return out
}
