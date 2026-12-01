package derive_test

import (
	"reflect"
	"testing"

	"plumb.app/backend/internal/store"
)

// Two documents with identical bytes get their own rows (claim_key includes the doc uid), and the same claim text
// in each carries a different claim_key.
func TestClaimsSharedContentOwnRows(t *testing.T) {
	body := "# CAN\n\nThe `0x1F0` frame broadcasts at 10 Hz.\n"
	f := newClaimsFixture(t,
		claimsDoc{path: "docs/a.md", intent: "specification", body: body},
		claimsDoc{path: "docs/b.md", intent: "specification", body: body},
	)
	f.run(t, nil)
	a, b := f.rows(t, "docs/a.md"), f.rows(t, "docs/b.md")
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("rows a=%d b=%d, want 1 each", len(a), len(b))
	}
	if a[0].ClaimKey == b[0].ClaimKey {
		t.Errorf("shared content shares a claim_key %q", a[0].ClaimKey)
	}
	if a[0].ValueSignature != b[0].ValueSignature || a[0].ValueSignature == "" {
		t.Errorf("value signatures %q %q", a[0].ValueSignature, b[0].ValueSignature)
	}
}

// A 10 Hz and a 20 Hz statement of the same thing share claim_key text but differ in value_signature.
func TestClaimsValueConflictRows(t *testing.T) {
	f := newClaimsFixture(t,
		claimsDoc{path: "docs/a.md", intent: "specification", body: "# A\n\nThe `0x1F0` frame broadcasts at 10 Hz.\n"},
		claimsDoc{path: "docs/b.md", intent: "specification", body: "# B\n\nThe `0x1F0` frame broadcasts at 20 Hz.\n"},
	)
	f.run(t, nil)
	a, b := f.rows(t, "docs/a.md"), f.rows(t, "docs/b.md")
	if len(a) != 1 || len(b) != 1 || a[0].ValueSignature == b[0].ValueSignature {
		t.Fatalf("a=%+v b=%+v", a, b)
	}
}

// An investigation's Hypothesis section makes its claims speculative from the section; a specification's does not.
func TestClaimsSpeculationSection(t *testing.T) {
	body := "# Notes\n\n## Hypothesis\n\nThe `0x1F0` frame broadcasts at 10 Hz.\n"
	f := newClaimsFixture(t,
		claimsDoc{path: "inv/a.md", intent: "investigation", body: body},
		claimsDoc{path: "docs/b.md", intent: "specification", body: body},
	)
	f.run(t, nil)
	a, b := f.rows(t, "inv/a.md"), f.rows(t, "docs/b.md")
	if len(a) != 1 || a[0].Assertion != store.AssertionSpeculative || a[0].Source != store.SourceSection {
		t.Errorf("investigation: %+v", a)
	}
	if len(b) != 1 || b[0].Assertion != store.AssertionAsserted {
		t.Errorf("specification: %+v", b)
	}
}

// Unknown and regional English languages get claims.
func TestClaimsLanguageVariants(t *testing.T) {
	body := "# A\n\nThe `0x1F0` frame broadcasts at 10 Hz.\n"
	f := newClaimsFixture(t,
		claimsDoc{path: "docs/gb.md", intent: "specification", body: body, lang: "en-GB"},
		claimsDoc{path: "docs/fr.md", intent: "specification", body: body, lang: "fr"},
	)
	f.run(t, nil)
	if len(f.rows(t, "docs/gb.md")) != 1 {
		t.Error("en-GB gets no claims")
	}
	if len(f.rows(t, "docs/fr.md")) != 0 {
		t.Error("fr gets claims")
	}
}

// Running twice, full then incremental with an empty dirty set, leaves the rows unchanged.
func TestClaimsRerunStable(t *testing.T) {
	f := newClaimsFixture(t, claimsDoc{path: "docs/a.md", intent: "architecture", body: "# A\n\nThe loader uses `boot2`.\n"})
	f.run(t, nil)
	first := f.rows(t, "docs/a.md")
	f.run(t, nil)
	f.run(t, nil)
	if again := f.rows(t, "docs/a.md"); !reflect.DeepEqual(first, again) || len(first) != 1 {
		t.Errorf("rows changed: %+v vs %+v", first, again)
	}
}
