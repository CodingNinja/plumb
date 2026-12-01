package attribution

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
)

func uid(n int) core.DocUID {
	const alphabet = "abcdefghijklmnopqrstuvwxyz234567"
	u, err := core.ParseDocUID("d_" + strings.Repeat("a", 18) + string(alphabet[n/32]) + string(alphabet[n%32]))
	if err != nil {
		panic(err)
	}
	return u
}

func mk(n int, branch string, agent agentkind.Kind, at int64) Created {
	return Created{Doc: uid(n), Branch: branch, Agent: agent, Created: at}
}

func TestBurstsThreshold(t *testing.T) {
	two := []Created{mk(1, "main", agentkind.Codex, 0), mk(2, "main", agentkind.Codex, 60)}
	if got := Bursts(two); len(got) != 0 {
		t.Fatalf("2 docs: %v", got)
	}
	three := slices.Clone(two)
	three = append(three, mk(3, "main", agentkind.Codex, 120))
	got := Bursts(three)
	want := []Burst{{Started: 0, Ended: 120, Agent: agentkind.Codex, Branch: "main", Members: []core.DocUID{uid(1), uid(2), uid(3)}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("3 docs: %+v", got)
	}
}

func TestBurstsWindowBoundary(t *testing.T) {
	in := func(last int64) []Created {
		return []Created{mk(1, "main", agentkind.Cursor, 1000), mk(2, "main", agentkind.Cursor, 1500), mk(3, "main", agentkind.Cursor, 1000+last)}
	}
	if got := Bursts(in(BurstWindowSeconds)); len(got) != 1 {
		t.Errorf("exactly 30 minutes: %v", got)
	}
	if got := Bursts(in(BurstWindowSeconds + 1)); len(got) != 0 {
		t.Errorf("30 minutes and a second: %v", got)
	}
}

func TestBurstsGroupingIsGroupedByBranchAndAgent(t *testing.T) {
	var in []Created
	for i := range 3 {
		in = append(in, mk(i, "main", agentkind.Codex, int64(i)), mk(10+i, "feature", agentkind.Codex, int64(i)))
	}
	// Three docs in the window but split across two agents, and three human docs: none of them is a burst.
	in = append(in, mk(20, "x", agentkind.Codex, 0), mk(21, "x", agentkind.Cursor, 1), mk(22, "x", agentkind.Codex, 2),
		mk(30, "h", "", 0), mk(31, "h", "", 1), mk(32, "h", "", 2))
	got := Bursts(in)
	if len(got) != 2 || got[0].Branch != "feature" || got[1].Branch != "main" {
		t.Fatalf("two branches: %+v", got)
	}
}

func TestBurstsAgentBurstShape(t *testing.T) {
	var in []Created
	for i := range 5 {
		in = append(in, mk(i, "agent/burst", agentkind.ClaudeCode, 5000+int64(i)*150))
	}
	got := Bursts(in)
	if len(got) != 1 || len(got[0].Members) != 5 || got[0].Started != 5000 || got[0].Ended != 5600 {
		t.Fatalf("5 docs in 10 minutes: %+v", got)
	}
}

func TestBurstsAnchoringIsGreedyAndDeterministic(t *testing.T) {
	// Times in minutes 0,10,20,30,40,50: the window anchored at 0 holds 0..30 (4 docs); the scan resumes at 40,
	// which has only 2 documents left, so it is not a burst.
	var in []Created
	for i := range 6 {
		in = append(in, mk(i, "main", agentkind.Gemini, int64(i)*600))
	}
	got := Bursts(in)
	if len(got) != 1 || len(got[0].Members) != 4 {
		t.Fatalf("greedy: %+v", got)
	}
	// An early lone document does not hide a later burst; input order does not matter.
	in = []Created{mk(9, "main", agentkind.Gemini, 3000), mk(1, "main", agentkind.Gemini, 0), mk(8, "main", agentkind.Gemini, 3010), mk(7, "main", agentkind.Gemini, 3020)}
	a := Bursts(in)
	in[0], in[3] = in[3], in[0]
	b := Bursts(in)
	if len(a) != 1 || a[0].Started != 3000 || !reflect.DeepEqual(a, b) {
		t.Fatalf("anchor skip: %+v vs %+v", a, b)
	}
	if !reflect.DeepEqual(a[0].Members, []core.DocUID{uid(9), uid(8), uid(7)}) {
		t.Fatalf("time order: %v", a[0].Members)
	}
	// Same-second ties order by uid.
	tie := Bursts([]Created{mk(5, "m", agentkind.Gemini, 7), mk(3, "m", agentkind.Gemini, 7), mk(4, "m", agentkind.Gemini, 7)})
	if len(tie) != 1 || !reflect.DeepEqual(tie[0].Members, []core.DocUID{uid(3), uid(4), uid(5)}) {
		t.Fatalf("tie order: %+v", tie)
	}
}

func TestBurstsTwoSeparatedBurstsSortedByStart(t *testing.T) {
	var in []Created
	for i := range 3 {
		in = append(in, mk(i, "b", agentkind.Copilot, 10000+int64(i)), mk(10+i, "a", agentkind.Copilot, int64(i)))
	}
	got := Bursts(in)
	if len(got) != 2 || got[0].Branch != "a" || got[1].Branch != "b" {
		t.Fatalf("%+v", got)
	}
}
