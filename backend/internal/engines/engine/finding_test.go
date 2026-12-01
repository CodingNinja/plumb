package engine

import (
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"
)

func brokenLinkRule() Rule {
	return Rule{
		ID: MustRuleID("integrity.broken_link@1"), Pack: PackCore, Category: CategoryIntegrity,
		DefaultSeverity: High, Basis: Observed, TitleTemplate: "Broken link to {target}",
		FixPromptTemplate: "In {doc_path}:{line}, fix the link to `{target}`.",
	}
}

func testRules(t *testing.T) *RuleSet {
	t.Helper()
	near := Rule{
		ID: MustRuleID("duplication.near@2"), Pack: PackCore, Category: CategoryDuplication, DefaultSeverity: Low,
		Basis: Inferred, Languages: []string{"en"}, TitleTemplate: "Near duplicate of {other}",
		FixPromptTemplate: "Merge {doc_path} into {other}.",
	}
	rs, err := NewRuleSet([]Rule{near, brokenLinkRule()})
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func goodCandidate() Candidate {
	return Candidate{
		Rule:        MustRuleID("integrity.broken_link@1"),
		Subject:     Subject{Kind: NodeDoc, ID: "d_abc", Path: "README.md", Line: 3},
		SubjectKey:  "d_abc",
		EvidenceKey: "docs/gone.md",
		Evidence:    vectorEvidence(),
		Severity:    High,
		Basis:       Observed,
		Title:       "Broken link to docs/gone.md",
		Explanation: Explanation{
			Summary: "The link target does not exist.",
			Signals: []Signal{{ID: "target", Detail: "missing", Data: jsontext.Value(`{"z":1,"a":2}`)}},
		},
		FixPrompt: "In README.md:3, fix the link to `docs/gone.md`.",
	}
}

func TestNewFinding(t *testing.T) {
	rs := testRules(t)
	c := goodCandidate()
	f, err := NewFinding(&c, rs)
	if err != nil {
		t.Fatal(err)
	}
	if f.Category != CategoryIntegrity || f.DefaultState != Confirmed {
		t.Errorf("category %q, state %q", f.Category, f.DefaultState)
	}
	if f.Fingerprint != Fingerprint(c.Rule, "d_abc", "docs/gone.md") {
		t.Errorf("fingerprint %s", f.Fingerprint)
	}
	if f.EvidenceHash != "ed1a244e79bd61e983d5e8729f9f20ae4af1a066aa3c48253758956b091b8bd0" {
		t.Errorf("evidence hash %s", f.EvidenceHash)
	}
	wantExpl := `{"summary":"The link target does not exist.","signals":[{"id":"target","detail":"missing",` +
		`"data":{"a":2,"z":1}}],"suggestion":"","fix_prompt_template":"In README.md:3, fix the link to ` +
		"`docs/gone.md`." + `"}`
	if string(f.ExplanationJSON) != wantExpl {
		t.Errorf("explanation\n got %s\nwant %s", f.ExplanationJSON, wantExpl)
	}
	// The finding owns its slices.
	c.Evidence[0].Path = "changed"
	c.Explanation.Signals[0].ID = "changed"
	if f.Evidence[0].Path != "README.md" || f.Explanation.Signals[0].ID != "target" {
		t.Error("the finding shares slices with its candidate")
	}

	inferred := goodCandidate()
	inferred.Basis = Inferred
	if f, err := NewFinding(&inferred, rs); err != nil || f.DefaultState != Suspected {
		t.Errorf("inferred: state %q, err %v", f.DefaultState, err)
	}
	empty, err := ExplanationJSON(Explanation{Summary: "s"}, "p")
	if err != nil || string(empty) != `{"summary":"s","signals":[],"suggestion":"","fix_prompt_template":"p"}` {
		t.Errorf("ExplanationJSON with no signals = %s, %v", empty, err)
	}
}

func TestCandidateValidate(t *testing.T) {
	rs := testRules(t)
	cases := []struct {
		name   string
		mutate func(*Candidate)
		want   string
	}{
		{"no evidence", func(c *Candidate) { c.Evidence = nil }, "no evidence"},
		{"hypothesis", func(c *Candidate) { c.Basis = Hypothesis }, "observed or inferred only"},
		{"attested", func(c *Candidate) { c.Basis = Attested }, "observed or inferred only"},
		{"judged", func(c *Candidate) { c.Basis = Judged }, "observed or inferred only"},
		{"unknown basis", func(c *Candidate) { c.Basis = "guessed" }, "observed or inferred only"},
		{"basis stronger than the rule's", func(c *Candidate) {
			c.Rule = MustRuleID("duplication.near@2")
			c.Basis = Observed
		}, "stronger than the basis"},
		{"unregistered rule", func(c *Candidate) { c.Rule = MustRuleID("integrity.broken_anchor@1") }, "not in the catalogue"},
		{"wrong rule version", func(c *Candidate) { c.Rule = MustRuleID("integrity.broken_link@2") }, "not in the catalogue"},
		{"bad severity", func(c *Candidate) { c.Severity = "urgent" }, "severity"},
		{"bad evidence kind", func(c *Candidate) { c.Evidence[0].Kind = "hunch" }, "evidence 0: kind"},
		{"bad lines", func(c *Candidate) { c.Evidence[0].StartLine, c.Evidence[0].EndLine = 5, 2 }, "evidence 0: lines"},
		{"long excerpt", func(c *Candidate) { c.Evidence[1].Excerpt = strings.Repeat("é", MaxExcerpt+1) }, "evidence 1: excerpt"},
		{"bad detail", func(c *Candidate) { c.Evidence[0].Detail = jsontext.Value("{") }, "detail is not valid JSON"},
		{"invalid utf8 evidence", func(c *Candidate) { c.Evidence[0].Path = "\xff" }, "not valid UTF-8"},
		{"invalid utf8 title", func(c *Candidate) { c.Title = "\xff" }, "not valid UTF-8"},
		{"no subject", func(c *Candidate) { c.Subject = Subject{} }, "subject"},
		{"no subject key", func(c *Candidate) { c.SubjectKey = "" }, "empty subject key"},
		{"separator in key", func(c *Candidate) { c.EvidenceKey = "a\x1fb" }, "0x1F"},
		{"no title", func(c *Candidate) { c.Title = "" }, "required"},
		{"no fix prompt", func(c *Candidate) { c.FixPrompt = "" }, "required"},
		{"no summary", func(c *Candidate) { c.Explanation.Summary = "" }, "required"},
		{"signal without id", func(c *Candidate) { c.Explanation.Signals[0].ID = "" }, "no id"},
		{"signal data not object", func(c *Candidate) { c.Explanation.Signals[0].Data = jsontext.Value("[1]") }, "not a JSON object"},
	}
	good := goodCandidate()
	if err := good.Validate(rs); err != nil {
		t.Fatalf("good candidate: %v", err)
	}
	for _, c := range cases {
		cand := goodCandidate()
		c.mutate(&cand)
		err := cand.Validate(rs)
		if !errors.Is(err, ErrCandidate) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want ErrCandidate containing %q", c.name, err, c.want)
		}
		if _, err := NewFinding(&cand, rs); !errors.Is(err, ErrCandidate) {
			t.Errorf("%s: NewFinding accepted it", c.name)
		}
	}
	if err := good.Validate(nil); err == nil {
		t.Error("a nil rule set accepted a candidate")
	}
}

func TestBumpForInstructionFile(t *testing.T) {
	want := map[Severity]Severity{Info: Low, Low: Medium, Medium: High, High: Critical, Critical: Critical, "x": "x"}
	for in, out := range want {
		if got := BumpForInstructionFile(in); got != out {
			t.Errorf("BumpForInstructionFile(%q) = %q, want %q", in, got, out)
		}
	}
	order := []Severity{Info, Low, Medium, High, Critical}
	for i := 1; i < len(order); i++ {
		if order[i-1].Compare(order[i]) >= 0 || order[i].Compare(order[i-1]) <= 0 {
			t.Errorf("%s does not sort below %s", order[i-1], order[i])
		}
	}
}

func TestValidateRules(t *testing.T) {
	if err := ValidateRules([]Rule{brokenLinkRule()}); err != nil {
		t.Fatalf("good rule: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*Rule)
		want   string
	}{
		{"zero id", func(r *Rule) { r.ID = RuleID{} }, "zero rule id"},
		{"no pack", func(r *Rule) { r.Pack = "" }, "pack"},
		{"upper-case pack", func(r *Rule) { r.Pack = "Core" }, "pack"},
		{"wrong category", func(r *Rule) { r.Category = CategoryOrphan }, "category"},
		{"unknown category", func(r *Rule) { r.ID = MustRuleID("families.version@1"); r.Category = "families" }, "category"},
		{"no category part", func(r *Rule) { r.ID = MustRuleID("links@1") }, "category"},
		{"bad severity", func(r *Rule) { r.DefaultSeverity = "urgent" }, "default severity"},
		{"bad basis", func(r *Rule) { r.Basis = "guessed" }, "basis"},
		{"empty languages", func(r *Rule) { r.Languages = []string{} }, "empty language list"},
		{"repeated language", func(r *Rule) { r.Languages = []string{"en", "en"} }, "repeated"},
		{"no title", func(r *Rule) { r.TitleTemplate = "" }, "empty title template"},
		{"bad title", func(r *Rule) { r.TitleTemplate = "{oops" }, "title template"},
		{"no fix prompt", func(r *Rule) { r.FixPromptTemplate = "" }, "empty fix prompt template"},
		{"bad fix prompt", func(r *Rule) { r.FixPromptTemplate = "a}" }, "fix prompt template"},
	}
	for _, c := range cases {
		r := brokenLinkRule()
		c.mutate(&r)
		err := ValidateRules([]Rule{r})
		if !errors.Is(err, ErrRule) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want ErrRule containing %q", c.name, err, c.want)
		}
	}
	// Rule names are unique across versions and packs.
	other := brokenLinkRule()
	other.ID, other.Pack = MustRuleID("integrity.broken_link@2"), "extra"
	if err := ValidateRules([]Rule{brokenLinkRule(), other}); !errors.Is(err, ErrRule) ||
		!strings.Contains(err.Error(), "registered twice") {
		t.Errorf("duplicate rule across packs: %v", err)
	}
	if _, err := NewRuleSet([]Rule{brokenLinkRule(), brokenLinkRule()}); err == nil {
		t.Error("NewRuleSet accepted a duplicate")
	}
	rs := testRules(t)
	got := rs.Rules()
	if len(got) != 2 || got[0].ID.String() != "duplication.near@2" || got[1].ID.String() != "integrity.broken_link@1" {
		t.Errorf("Rules() not sorted by id: %v", got)
	}
	got[0].Languages[0] = "changed"
	if r, _ := rs.Lookup(MustRuleID("duplication.near@2")); r.Languages[0] != "en" {
		t.Error("Rules() shares its language lists")
	}
}
