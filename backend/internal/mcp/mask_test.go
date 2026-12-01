package mcp

import (
	"encoding/json/v2"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"plumb.app/backend/internal/protocol/gen"
)

// A GitHub token in a document never reaches the agent: get_document's content, a search snippet and a
// get_context capsule carry the placeholder, in the text and in structuredContent alike.
func TestMaskResultHidesKeysFromTheAgent(t *testing.T) {
	const token = "ghp_aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"
	const want = "⟦REDACTED:github_token#1⟧"
	cases := map[string]any{
		gen.MethodKnowledgeGetDocument: gen.KnowledgeDocumentResult{Doc: gen.KnowledgeDocRef{DocID: "d1", Path: "docs/setup.md"},
			Content: "# Setup\n\nexport GITHUB_TOKEN=" + token + "\n"},
		gen.MethodKnowledgeSearch: gen.KnowledgeSearchResult{Results: []gen.KnowledgeSearchHit{{
			Kind: gen.KnowledgeResultKindSection, ID: "s:1", Doc: &gen.KnowledgeDocRef{DocID: "d1", Path: "docs/setup.md"},
			Heading: "Setup", Snippet: "use " + token + " to push"}}},
		gen.MethodKnowledgeGetContext: gen.KnowledgeContextResult{CapsuleID: "deploy@main", Subsystem: "deploy",
			Content: "## Constraints\n- The CI token is " + token},
	}
	b := &Bridge{}
	for method, v := range cases {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		res := b.result(&tool{Method: method, render: renderers[method]}, raw, "", "")
		out, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), token) || !strings.Contains(string(out), want) {
			t.Errorf("%s: result %s", method, out)
		}
		if text := res.Content[0].(*sdk.TextContent).Text; strings.Contains(text, token) || !strings.Contains(text, want) {
			t.Errorf("%s: text %q", method, text)
		}
	}
}

// Text with no secret passes through byte for byte.
func TestMaskResultLeavesCleanResultsAlone(t *testing.T) {
	raw := []byte(`{"content":"plain words","n":12345678901234567}`)
	if got := maskResult(raw); string(got) != string(raw) {
		t.Fatalf("got %s", got)
	}
}
