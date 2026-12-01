package query

import (
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
)

func TestVersionFromOutput(t *testing.T) {
	out := adapter.Output{
		Sections: []adapter.SectionRecord{{Ordinal: 1, Level: 2, Heading: "A", Anchor: "a", Path: "A", WordCount: 3, BodySHA256: "x"}},
		Claims:   []adapter.ClaimCandidate{{MaskedText: "rate is N Hz", ValueSignature: "10", Text: "rate is 10 Hz"}},
		Links:    []adapter.LinkRecord{{Kind: doc.LinkInline, TargetPath: "a.md", TargetAnchor: "s"}},
	}
	v := versionFromOutput(&out)
	if len(v.Sections) != 1 || v.Sections[0].HasSimHash || len(v.Claims) != 1 || v.Links[0] != "inline|a.md#s" {
		t.Fatalf("version = %+v", v)
	}
	if again := versionFromOutput(&out); again.Claims[0].Key != v.Claims[0].Key {
		t.Fatal("claim key not stable")
	}
}
