package reader

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/protocol/gen"
)

// knowledge.whatIf lists the documents that link to a file a delete would remove, and none for a file nothing links to.
func TestWhatIfListsLinkingDocuments(t *testing.T) {
	h := hosttest.Host(t, &host.Config{}, New())
	var target string
	for _, l := range h.World().Links {
		if l.RepoID == h.World().Repos[0].ID && l.Resolved != "" && l.Kind == "link" {
			target = l.Resolved
			break
		}
	}
	if target == "" {
		t.Skip("the demo world has no resolved link in the first repository")
	}
	call := func(path string) gen.KnowledgeWhatIfResult {
		res, err := h.Ops()[gen.MethodKnowledgeWhatIf](ctx, &gen.Principal{}, func(v any) error {
			return decodeMap(map[string]any{"change": map[string]any{"path": path, "action": "delete"}}, v)
		})
		if err != nil {
			t.Fatal(err)
		}
		return *res.(*gen.KnowledgeWhatIfResult)
	}
	hit, none := call(target), call("no/such/file.c")
	if len(hit.Affected) == 0 || hit.Summary == "" || hit.Affected[0].Why == "" || hit.Total == 0 {
		t.Fatalf("delete %s: %+v", target, hit)
	}
	if len(none.Affected) != 0 || none.Total != 0 {
		t.Fatalf("an unlinked file hit %+v", none)
	}
}
