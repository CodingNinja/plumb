package mcp

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

func TestRenderSearchSaysWhyAHitMatched(t *testing.T) {
	raw, err := json.Marshal(gen.KnowledgeSearchResult{Results: []gen.KnowledgeSearchHit{{
		Kind: gen.KnowledgeResultKindSection, ID: "s:1", Doc: &gen.KnowledgeDocRef{DocID: "d1", Path: "docs/guide.md", Title: "Guide"},
		Heading: "Install", Snippet: "run make", Why: gen.KnowledgeWhy{Match: "text: all words"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := renderSearch(raw); !strings.Contains(got, "(matched: text: all words)") {
		t.Fatalf("rendered %q", got)
	}
}

func TestRenderSearchFlagsRefutedHits(t *testing.T) {
	raw, err := json.Marshal(gen.KnowledgeSearchResult{Results: []gen.KnowledgeSearchHit{{
		Kind: gen.KnowledgeResultKindSection, ID: "s:1", Doc: &gen.KnowledgeDocRef{DocID: "d1", Path: "docs/guide.md", Title: "Guide"},
		Heading: "Binnacle", Snippet: "our binnacle is S12X", Why: gen.KnowledgeWhy{Match: "text: all words"},
		Refuted: true, KnownNonFact: "our binnacle is S12X",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	got := renderSearch(raw)
	if !strings.Contains(got, `a person recorded this as not true: "our binnacle is S12X"; do not rely on it`) {
		t.Fatalf("rendered %q", got)
	}
}
