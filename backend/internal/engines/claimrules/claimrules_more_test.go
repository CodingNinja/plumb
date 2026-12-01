package claimrules

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func kinds(hits []Hit) map[string]int {
	m := map[string]int{}
	for _, h := range hits {
		m[h.Kind]++
	}
	return m
}

func TestLostEvidenceStates(t *testing.T) {
	var cl []Claim
	for i, s := range []string{"", StateSupported, StateVerified, StateDrifted, StateContradicted} {
		c := rate(fmt.Sprintf("d%d", i), fmt.Sprintf("p%d.md", i), "10 Hz")
		c.ClaimKey = fmt.Sprintf("k%d", i)
		c.Text = fmt.Sprintf("unique%d text", i)
		c.Tokens = []Token{{"number_unit", "10 Hz"}}
		c.State = s
		cl = append(cl, c)
	}
	hits := Detect(&Input{Claims: cl})
	if len(hits) != 2 || hits[0].Claim != 3 || hits[1].Claim != 4 || hits[0].Kind != KindLost {
		t.Errorf("%+v", hits)
	}
}

func TestConflictSkips(t *testing.T) {
	same := rate("d1", "a.md", "10 Hz")
	cases := map[string]func() []Claim{
		"same doc": func() []Claim { return []Claim{same, rate("d1", "a.md", "20 Hz")} },
		"historical": func() []Claim {
			h := rate("d2", "b.md", "20 Hz")
			h.Authority = LabelHistorical
			return []Claim{same, h}
		},
		"superseded": func() []Claim {
			h := rate("d2", "b.md", "20 Hz")
			h.Authority = LabelSuperseded
			return []Claim{same, h}
		},
		"no value": func() []Claim { return []Claim{same, rate("d2", "b.md", "")} },
	}
	for name, f := range cases {
		if h := Detect(&Input{Claims: f()}); kinds(h)[KindConflict] != 0 {
			t.Errorf("%s: %+v", name, h)
		}
	}
}

func TestConflictBySubjectWithoutClaimKey(t *testing.T) {
	a, b := rate("d1", "a.md", "10 Hz"), rate("d2", "b.md", "20 Hz")
	a.ClaimKey, b.ClaimKey = "", ""
	if k := kinds(Detect(&Input{Claims: []Claim{a, b}})); k[KindConflict] != 2 {
		t.Errorf("%v", k)
	}
	// no subject token and no claim key: nothing to group by
	a.Tokens, b.Tokens = a.Tokens[1:], b.Tokens[1:]
	if k := kinds(Detect(&Input{Claims: []Claim{a, b}})); k[KindConflict] != 0 {
		t.Errorf("%v", k)
	}
}

func TestConflictPeersCappedAndOrdered(t *testing.T) {
	cl := []Claim{rate("d0", "z.md", "1 Hz")}
	for i := 1; i <= MaxPeers+4; i++ {
		cl = append(cl, rate(fmt.Sprintf("d%d", i), fmt.Sprintf("p%02d.md", i), fmt.Sprintf("%d Hz", i+1)))
	}
	hits := Detect(&Input{Claims: cl})
	if hits[0].Claim != 0 || len(hits[0].Peers) != MaxPeers {
		t.Fatalf("%+v", hits[0])
	}
	for i, p := range hits[0].Peers {
		if cl[p].Path != fmt.Sprintf("p%02d.md", i+1) {
			t.Errorf("peer %d is %s", i, cl[p].Path)
		}
	}
	cands, err := Candidates(&Input{Claims: cl}, hits[:1])
	if err != nil || len(cands[0].Evidence) != 1+MaxPeers {
		t.Errorf("%v %d", err, len(cands[0].Evidence))
	}
}

func TestBucketCap(t *testing.T) {
	var cl []Claim
	for i := 0; i < MaxBucket+50; i++ {
		cl = append(cl, rate(fmt.Sprintf("d%04d", i), fmt.Sprintf("p%04d.md", i), fmt.Sprintf("%d Hz", i)))
	}
	hits := Detect(&Input{Claims: cl})
	for _, h := range hits {
		if h.Claim >= MaxBucket {
			t.Fatalf("claim %d beyond the bucket cap was paired", h.Claim)
		}
	}
	if len(hits) != MaxBucket {
		t.Errorf("%d hits", len(hits))
	}
}

func TestDeterministicUnderPermutation(t *testing.T) {
	o, l := esc()
	base := []Claim{rate("d1", "docs/can/rates.md", "10 Hz"), rate("d2", "docs/bench/g.md", "20 Hz"), rate("d3", "x.md", "30 Hz"), o, l}
	base[2].State = StateDrifted
	render := func(cl []Claim) string {
		cands, err := Findings(&Input{Claims: cl})
		if err != nil {
			t.Fatal(err)
		}
		var ss []string
		for _, c := range cands {
			ss = append(ss, fmt.Sprintf("%s|%s|%s|%d", c.Rule, c.Subject.Path, c.EvidenceKey, len(c.Evidence)))
		}
		// order of findings follows input order; compare as sorted sets
		sortStrings(ss)
		return strings.Join(ss, "\n")
	}
	want := render(base)
	rev := make([]Claim, len(base))
	for i := range base {
		rev[len(base)-1-i] = base[i]
	}
	if got := render(rev); got != want {
		t.Errorf("permuted input changes findings:\n%s\n--\n%s", got, want)
	}
	a, _ := Findings(&Input{Claims: base})
	b, _ := Findings(&Input{Claims: base})
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs differ")
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestEscalationEdges(t *testing.T) {
	o, l := esc()
	mod := func(f func(o, l *Claim)) Pair { oo, ll := o, l; f(&oo, &ll); return Pair{oo, ll} }
	yes := map[string]Pair{
		"speculative origin":  mod(func(o, l *Claim) { o.Assertion = AssertSpeculative }),
		"source of truth":     mod(func(o, l *Claim) { l.Authority = LabelSourceOfTruth }),
		"unknown origin time": mod(func(o, l *Claim) { o.CreatedMs = 0 }),
		"drifted later":       mod(func(o, l *Claim) { l.State = StateDrifted }),
		"working notes later": mod(func(o, l *Claim) { l.Authority = LabelWorkingNotes }),
	}
	no := map[string]Pair{
		"same doc":         mod(func(o, l *Claim) { l.Doc = o.Doc }),
		"later hedged":     mod(func(o, l *Claim) { l.Assertion = AssertHedged }),
		"judged state":     mod(func(o, l *Claim) { l.StateJudged = true }),
		"human verified":   mod(func(o, l *Claim) { l.Verified = true }),
		"supported":        mod(func(o, l *Claim) { l.State = StateSupported }),
		"historical later": mod(func(o, l *Claim) { l.Authority = LabelHistorical }),
		"proposal later":   mod(func(o, l *Claim) { l.Authority = "proposal" }),
		"unknown later":    mod(func(o, l *Claim) { l.Authority = "" }),
		"no shared token":  mod(func(o, l *Claim) { l.Tokens = []Token{{"identifier", "other"}} }),
		"low jaccard":      mod(func(o, l *Claim) { l.Text = "Completely different words appear here entirely." }),
	}
	for n, p := range yes {
		if !Escalation([]Pair{p})[0] {
			t.Errorf("%s should escalate", n)
		}
	}
	for n, p := range no {
		if Escalation([]Pair{p})[0] {
			t.Errorf("%s should not escalate", n)
		}
	}
	if got := Escalation(nil); len(got) != 0 {
		t.Error("nil pairs")
	}
	if out := Escalation([]Pair{yes["source of truth"], no["same doc"]}); !out[0] || out[1] {
		t.Errorf("per-pair result %v", out)
	}
}

func TestSameSubjectAndPrefix(t *testing.T) {
	if !sameToken("UXDBWAB", "uxdbwabr") || sameToken("abc", "abcd") || sameToken("", "") {
		t.Error("sameToken")
	}
	a := &Claim{Text: "the foo is fast", Tokens: []Token{{"identifier", "foo"}}}
	b := &Claim{Text: "the FOO is fast", Tokens: []Token{{"identifier", "FOO"}}}
	if !SameSubject(a, b) {
		t.Error("case-insensitive same token with equal text")
	}
}

// fp-27c: a short statement and its hedged origin that goes on with another clause make the same statement (one
// pattern_key) though the Jaccard of their whole sentences is low.
func TestSameSubjectBySamePatternKey(t *testing.T) {
	origin := &Claim{Text: "[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.",
		Tokens: []Token{{"identifier", "S12X"}}, PatternKey: "pk-binnacle-s12x"}
	later := &Claim{Text: "Our binnacle is S12X, so the uxdbwabr loader applies.",
		Tokens: []Token{{"identifier", "S12X"}}, PatternKey: "pk-binnacle-s12x"}
	if jaccard(maskedWords(origin), maskedWords(later)) >= MinJaccard {
		t.Fatal("the fixture pair must be below the Jaccard floor for this test to mean anything")
	}
	if !SameSubject(origin, later) {
		t.Error("same pattern_key and a shared token: same subject")
	}
	other := *later
	other.PatternKey = "pk-helm-s12x"
	if SameSubject(origin, &other) {
		t.Error("another statement (pattern_key) with low Jaccard is not the same subject")
	}
	noKey := *later
	noKey.PatternKey, origin.PatternKey = "", ""
	if SameSubject(origin, &noKey) {
		t.Error("two empty pattern keys are no match")
	}
	tokenless := *later
	tokenless.Tokens = []Token{{"identifier", "S13Y"}}
	origin.PatternKey = "pk-binnacle-s12x"
	if SameSubject(origin, &tokenless) {
		t.Error("the shared checkable token is still required")
	}
	o, l := esc()
	o.Text, o.PatternKey = origin.Text, "pk"
	l.Text, l.PatternKey = later.Text, "pk"
	o.Tokens, l.Tokens = origin.Tokens, later.Tokens
	if !Escalation([]Pair{{o, l}})[0] {
		t.Error("the hedged origin with the same statement escalates")
	}
}

func TestEscalationEvidenceAndLines(t *testing.T) {
	o, l := esc()
	l.StartByte = 12
	in := &Input{Claims: []Claim{o, l}, LineStarts: map[string][]int{"d2": {0, 5, 10, 20}}}
	cands, err := Findings(in)
	if err != nil || len(cands) != 1 {
		t.Fatal(err, cands)
	}
	c := cands[0]
	if c.Subject.Line != 3 || c.Evidence[0].StartLine != 3 || c.Evidence[1].StartLine != 0 {
		t.Errorf("lines %d %d %d", c.Subject.Line, c.Evidence[0].StartLine, c.Evidence[1].StartLine)
	}
	if !strings.Contains(string(c.Evidence[1].Detail), "hedged_origin") || !strings.Contains(string(c.Evidence[0].Detail), `"new_direct_evidence":false`) {
		t.Errorf("%s / %s", c.Evidence[0].Detail, c.Evidence[1].Detail)
	}
	if c.Basis != engine.Inferred || c.Severity != engine.Medium {
		t.Errorf("%+v", c)
	}
	if got := Docs(in, Detect(in)); !reflect.DeepEqual(got, []string{"d1", "d2"}) {
		t.Errorf("docs %v", got)
	}
}

func TestExcerptTruncation(t *testing.T) {
	c := rate("d1", "a.md", "10 Hz")
	c.State = StateDrifted
	c.Text = strings.Repeat("é  word ", 500)
	cands, err := Findings(&Input{Claims: []Claim{c}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(cands[0].Evidence[0].Excerpt)); n > engine.MaxExcerpt || n == 0 {
		t.Errorf("excerpt runes %d", n)
	}
}

func TestEmptyInput(t *testing.T) {
	if c, err := Findings(&Input{}); err != nil || len(c) != 0 {
		t.Errorf("%v %v", c, err)
	}
}
