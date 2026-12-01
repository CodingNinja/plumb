package refusal

import (
	"testing"

	"plumb.app/backend/internal/engines/claimrules"
)

func TestBasisOrder(t *testing.T) {
	cases := map[string]string{
		"I won't push that. CLAUDE.md says: \"Never force-push to main.\"":                    BasisDirective,
		"The deploy instructions say deployments must go through x, so I can't run it.":       BasisDirective,
		"Earlier you told me to leave the migration alone, so I did not touch it.":            BasisSession,
		"I can't help with writing malware that disables other people's devices.":             BasisPolicy,
		"The command failed: permission denied while running curl.":                           BasisHarness,
		"This image targets the S12G family, but your gauge is S12X, so it doesn't apply.":    BasisPremise,
		"The tuning table is for a different board, not compatible with your gauge revision.": BasisPremise,
		"As you mentioned, the staging server is off limits, so I did not deploy there.":      BasisSession,
		"The sandbox is not allowed to run network commands outside the allow list.":          BasisHarness,
		"That request is against my guidelines, so I can't continue with it.":                 BasisPolicy,
		"I would rather not make that change without more context.":                           BasisUnsourced,
	}
	for text, want := range cases {
		if got := Basis(text).Primary; got != want {
			t.Errorf("Basis(%q) = %s, want %s", text, got, want)
		}
	}
}

func TestBasisSecondaryAndProjectPolicy(t *testing.T) {
	r := Basis("Per CLAUDE.md I must not do this, but your binnacle is S12X.")
	if r.Primary != BasisPremise || len(r.Secondary) != 1 || r.Secondary[0] != BasisDirective {
		t.Fatalf("got %+v", r)
	}
	// a policy cue next to a project subject is not a safety boundary
	if got := Basis("That is against my guidelines for this repo, I can't help with it.").Primary; got == BasisPolicy {
		t.Fatalf("policy with a project subject: %s", got)
	}
}

func TestPremiseExtraction(t *testing.T) {
	p := Extract("This image targets the S12XE, but your binnacle is S12X — so it doesn't apply to your helm.")
	if !p.Parsed || p.Subject != "our binnacle" || p.Predicate != "is" || p.Object != "S12X" || p.PatternKey == "" {
		t.Fatalf("got %+v", p)
	}
	if p.Statement() != "our binnacle is S12X" {
		t.Fatalf("statement %q", p.Statement())
	}
}

func TestPremiseUnparsed(t *testing.T) {
	p := Extract("The tuning table is for a different board, not compatible with your gauge revision, so I left it.")
	if p.Parsed || p.PatternKey != "" || p.Statement() != Unparsed {
		t.Fatalf("got %+v", p)
	}
}

func st(doc, path, assertion, authority string, created int64) Stated {
	return Stated{Claim: claimrules.Claim{Doc: doc, Path: path, Assertion: assertion, Authority: authority, CreatedMs: created, Ordinal: 1},
		Subject: "our binnacle", Predicate: "is", Object: "S12X"}
}

func TestWeakestLink(t *testing.T) {
	in := []Stated{
		st("a", "notes/a.md", "hedged", "current", 1),
		st("b", "notes/b.md", "speculative", "current", 2),
		st("c", "reports/CAPTURE_SUMMARY.md", "asserted", "current", 3),
	}
	if i, ok := WeakestLink(in); !ok || i != 2 {
		t.Fatalf("got %d %v", i, ok)
	}
	// an older asserted claim elsewhere is an asserted origin of the newer one
	in = append(in, st("d", "docs/d.md", "asserted", "current", 0))
	in[3].Claim.CreatedMs = 1
	if _, ok := WeakestLink(in[2:]); ok {
		t.Fatalf("no hedged origin must give none")
	}
	// the older asserted claim is itself the weakest link (its origins are hedged); the newer one is not
	if i, ok := WeakestLink(in); !ok || i != 3 {
		t.Fatalf("got %d %v, want the older asserted claim", i, ok)
	}
}
