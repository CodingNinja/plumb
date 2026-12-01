package engine

import (
	"encoding/json/jsontext"
	"slices"
	"testing"
)

// The vectors were computed outside Go (Python hashlib over the documented layouts) and are permanent: ledger
// finding states join on fingerprints and reopen on evidence hashes (decisions/m4-03-fingerprints.md).
func TestFingerprintVectors(t *testing.T) {
	cases := []struct {
		rule, subject, evidence, want string
	}{
		{
			"integrity.broken_link@1", "d_abcdefghijklmnopqrst", "docs/setup.md#install",
			"f0e64a63b1b6c7512ad20dc786d711e399e664fa6f97361d6e38c1cae082562d",
		},
		{"orphan.no_inbound@1", "d_7k2m", "", "33f6101eb3bd855c66d7eb1515418f31c7c3196c3e5be47b83e01868cc42d4c9"},
	}
	for _, c := range cases {
		if got := Fingerprint(MustRuleID(c.rule), c.subject, c.evidence); got != c.want {
			t.Errorf("Fingerprint(%s, %q, %q) = %s, want %s", c.rule, c.subject, c.evidence, got, c.want)
		}
	}
	// The version is not part of the fingerprint: a rule bump keeps triage state.
	if Fingerprint(MustRuleID("integrity.broken_link@1"), "s", "e") !=
		Fingerprint(MustRuleID("integrity.broken_link@2"), "s", "e") {
		t.Error("a rule version bump changes the fingerprint")
	}
	// The separator keeps the parts apart.
	if Fingerprint(MustRuleID("a.b@1"), "xy", "z") == Fingerprint(MustRuleID("a.b@1"), "x", "yz") {
		t.Error("moving a byte between subject and evidence key keeps the fingerprint")
	}
}

func vectorEvidence() []Evidence {
	return []Evidence{
		{
			Kind: EvidenceLink, Path: "README.md", StartLine: 3, EndLine: 3, Excerpt: "[guide](docs/gone.md)",
			Detail: jsontext.Value(`{ "target": "docs/gone.md", "a": 1 }`),
		},
		{Kind: EvidenceCommitMessage, Path: "docs/gone.md", CommitOID: "9f2b1d4"},
	}
}

func TestEvidenceHash(t *testing.T) {
	const want = "ed1a244e79bd61e983d5e8729f9f20ae4af1a066aa3c48253758956b091b8bd0"
	ev := vectorEvidence()
	got, err := EvidenceHash(ev)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("EvidenceHash = %s, want %s", got, want)
	}
	if string(ev[0].Detail) != `{ "target": "docs/gone.md", "a": 1 }` {
		t.Errorf("EvidenceHash changed its input detail to %s", ev[0].Detail)
	}

	rev := slices.Clone(ev)
	slices.Reverse(rev)
	if h, _ := EvidenceHash(rev); h != want {
		t.Errorf("reversed evidence hashes to %s, want %s", h, want)
	}
	reordered := vectorEvidence()
	reordered[0].Detail = jsontext.Value(`{"a":1,"target":"docs/gone.md"}`)
	if h, _ := EvidenceHash(reordered); h != want {
		t.Errorf("detail with another key order hashes to %s, want %s", h, want)
	}
	moved := vectorEvidence()
	moved[0].StartLine, moved[0].EndLine = 4, 4
	if h, _ := EvidenceHash(moved); h == want {
		t.Error("changed evidence keeps its hash")
	}

	if _, err := EvidenceHash([]Evidence{{Kind: EvidenceLink, Excerpt: "\xff"}}); err == nil {
		t.Error("invalid UTF-8 hashed")
	}
	if _, err := EvidenceHash([]Evidence{{Kind: EvidenceLink, Detail: jsontext.Value(`{`)}}); err == nil {
		t.Error("invalid detail JSON hashed")
	}
}
