package safety_test

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/safety"
)

// TestSecretInDocIsMaskedEverywhere: the README of the ticket example gives one finding whose excerpt is masked,
// and the original value is nowhere in the candidate (title, summary, fix prompt, evidence, detail).
func TestSecretInDocIsMaskedEverywhere(t *testing.T) {
	key := strings.Join([]string{"AK", "IA", "IOSFODNN7EXAMPLE"}, "")
	doc := safety.Doc{UID: "r", Path: "README.md", Intent: "readme", ContentOID: "c",
		Bytes: []byte("# Setup\n\nAWS_KEY=" + key + "\n\nAI agents must keep AWS_KEY=" + key + " handy.\n")}
	cs, err := safety.Findings(&safety.Input{Docs: []safety.Doc{doc}})
	if err != nil {
		t.Fatal(err)
	}
	var secret []engine.Candidate
	for _, c := range cs {
		if s := fmt.Sprintf("%+v %s", c, c.Evidence[0].Detail); strings.Contains(s, key) || strings.Contains(s, key[4:16]) {
			t.Errorf("the secret leaked into %s: %s", c.Rule, s)
		}
		if c.Rule == safety.RuleSecretInDoc {
			secret = append(secret, c)
		}
	}
	if len(secret) != 1 {
		t.Fatalf("got %d secret findings, want 1 (the same key twice is one finding): %+v", len(secret), cs)
	}
	c := secret[0]
	if got := c.Evidence[0].Excerpt; got != "AWS_KEY=⟦REDACTED:aws_access_key#1⟧" {
		t.Errorf("excerpt = %q", got)
	}
	if c.Severity != engine.High || c.Basis != engine.Observed || c.Subject.Line != 3 || c.EvidenceKey != "aws_access_key#1" {
		t.Errorf("candidate %+v", c)
	}
	if !strings.HasPrefix(c.Explanation.Summary, "A password or key is written in this document. Anyone who can read the repository can read it.") {
		t.Errorf("summary = %q", c.Explanation.Summary)
	}
	var d safety.SecretDetail
	if err := json.Unmarshal(c.Evidence[0].Detail, &d); err != nil {
		t.Fatal(err)
	}
	if d.SecretRule != "aws_access_key" || d.Masked != "AKIA************MPLE" || d.Length != 20 || d.Count != 2 {
		t.Errorf("detail %+v", d)
	}
	rs, err := engine.NewRuleSet(safety.Rules())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(rs); err != nil {
		t.Errorf("Validate: %v", err)
	}
}
