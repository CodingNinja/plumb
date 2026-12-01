package conformance

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestPlainFolderHistoryIsEmptyNotAnError is the plain-folder acceptance: documents list and render, Today and findings
// work, and everything that needs git history answers an empty result instead of an error (the reason is
// timeline.ReasonNeedsGit; the result schemas have no field for it yet).
func TestPlainFolderHistoryIsEmptyNotAnError(t *testing.T) {
	r := openRealPlain(t)
	guardTree(t, r.env.Root)
	p := r.fixtureParams()
	if len(p.docs) != 4 {
		t.Fatalf("documents.list = %d documents, want the 4 markdown files not ignored by .gitignore", len(p.docs))
	}

	render := r.ok(gen.MethodDocumentsRender, map[string]any{"scope": r.scope, "doc_uid": p.doc, "limit": 400})
	if b, ok := render["blocks"].([]any); !ok || len(b) == 0 {
		t.Errorf("documents.render of %s has no blocks: %v", p.path, render)
	}
	src := r.ok(gen.MethodDocumentsSource, map[string]any{"scope": r.scope, "doc_uid": p.doc, "limit": 2000})
	if !strings.Contains(strings.ToLower(asJSON(t, src)), "#") {
		t.Errorf("documents.source of %s returned no text: %v", p.path, src)
	}
	if fs := asList(r.ok(gen.MethodFindingsList, map[string]any{"scope": r.scope, "limit": 50})["findings"]); len(fs) == 0 {
		t.Error("findings.list is empty; the fixture has a broken link and an orphan")
	}
	if items := asList(r.ok(gen.MethodTodayList, map[string]any{"repo_id": p.repo, "section": "needs_you", "limit": 50})["items"]); len(items) == 0 {
		t.Error("today.list needs_you is empty; the fixture has findings")
	}

	tl := r.ok(gen.MethodTimelineList, map[string]any{"scope": r.scope})
	if e := asList(tl["entries"]); len(e) != 0 {
		t.Errorf("timeline.list = %d entries, want none (no git history)", len(e))
	}
	for _, d := range p.docs {
		uid := asStr(d, "doc_uid")
		if e := asList(r.ok(gen.MethodTimelineList, map[string]any{"scope": r.scope, "doc_uid": uid})["entries"]); len(e) != 0 {
			t.Errorf("timeline.list of %s = %d entries, want none", uid, len(e))
		}
		if c := asList(r.ok(gen.MethodDocumentsHistory, map[string]any{"scope": r.scope, "doc_uid": uid})["commits"]); len(c) != 0 {
			t.Errorf("documents.history of %s = %d commits, want none", uid, len(c))
		}
		sd := r.ok(gen.MethodDocumentsSectionDiff, map[string]any{"scope": r.scope, "doc_uid": uid, "base": "previous_commit"})
		if s := asList(sd["sections"]); len(s) != 0 {
			t.Errorf("documents.sectionDiff of %s = %d sections, want none", uid, len(s))
		}
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
