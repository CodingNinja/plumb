package knowledge_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// createFixture is a few invented documents: a spec with a frontmatter title, a working note that shares two common
// words with it, a per-folder README whose title is only the folder name, and filler so word rarity means something.
var createFixture = map[string]string{
	"docs/specs/cache-invalidation.md": "---\ntitle: Cache invalidation\n---\n\n# Cache invalidation\n\n## When entries expire\n\nEntries expire after a day.\n",
	"docs/notes/trial-cache-warmup.md": "# Trial of the cache warmup check on the staging cluster\n\n## What we saw\n\nIt was slow at first.\n",
	"contracts/widgets/README.md":      "# widgets\n\n## Widgets and labels\n\nEvery widget has a label.\n\n## Resizing\n\nA widget grows with its text.\n",
	"docs/guides/onboarding.md":        "# Onboarding\n\n## First day\n\nSay hello.\n",
	"docs/guides/release-process.md":   "# Release process\n\n## Cutting a release\n\nTag it.\n",
	"docs/specs/billing.md":            "# Billing\n\n## Invoices\n\nOne per month.\n",
}

func beforeCreate(t *testing.T, h *harness, dir string, params map[string]any) gen.KnowledgeBeforeCreateResult {
	t.Helper()
	params["repo_path"] = dir
	var res gen.KnowledgeBeforeCreateResult
	if err := h.call(gen.MethodKnowledgeBeforeCreateDoc, params, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// A title that equals an existing document's title decides by itself: a long summary does not dilute it, and a
// working note that shares common words ranks below.
func TestBeforeCreateSameTitleDecides(t *testing.T) {
	h := newHarness(t)
	dir := h.readToolsRepoWith(createFixture)
	res := beforeCreate(t, h, dir, map[string]any{"title": "Cache Invalidation!", "summary": "What the check on every cache entry verifies when a warmup has run on the cluster"})
	if res.Verdict != gen.KnowledgeCreateVerdictUpdateExisting || res.SuggestedPath != "docs/specs/cache-invalidation.md" {
		t.Fatalf("same title = %+v", res)
	}
	if len(res.Existing) == 0 || res.Existing[0].Doc.Path != "docs/specs/cache-invalidation.md" || res.Existing[0].Overlap != 1 || !strings.Contains(res.Existing[0].Why, "Same title") {
		t.Fatalf("same title existing = %+v", res.Existing)
	}
	if !strings.Contains(res.Message, "docs/specs/cache-invalidation.md") {
		t.Errorf("message does not name the document: %q", res.Message)
	}
	for _, e := range res.Existing[1:] {
		if e.Overlap >= 0.6 {
			t.Errorf("a note sharing common words ranks as a cover: %+v", e)
		}
	}
}

// A per-folder README is found by its section headings and its path, with singular and plural folded.
func TestBeforeCreateFindsReadmeBySectionsAndPath(t *testing.T) {
	h := newHarness(t)
	dir := h.readToolsRepoWith(createFixture)
	res := beforeCreate(t, h, dir, map[string]any{"title": "Widget resizing", "summary": "How widgets are resized and labelled", "intended_path": "docs/specs/widgets.md"})
	if res.Verdict != gen.KnowledgeCreateVerdictUpdateExisting || res.SuggestedPath != "contracts/widgets/README.md" {
		t.Fatalf("readme = %+v", res)
	}
	why := res.Existing[0].Why
	if !strings.Contains(why, "Resizing") || !strings.Contains(why, "Widgets and labels") {
		t.Errorf("why does not name the sections: %q", why)
	}
}

// A subject nothing covers stays new, and so does one that only shares a common word with an existing title.
func TestBeforeCreateStaysNewWhenNothingCovers(t *testing.T) {
	h := newHarness(t)
	dir := h.readToolsRepoWith(createFixture)
	for _, c := range []struct{ title, summary string }{
		{"Tidal gauge calibration", "Which offset each harbour gauge uses"},
		{"Cache sizing", "How large the cache may grow on the staging cluster"},
		{"Release invoices", "How a release is billed"},
	} {
		res := beforeCreate(t, h, dir, map[string]any{"title": c.title, "summary": c.summary})
		if res.Verdict != gen.KnowledgeCreateVerdictOkNew || res.SuggestedPath != "" {
			t.Errorf("%q = %+v", c.title, res)
		}
	}
}
