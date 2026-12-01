package mermaid_test

import (
	"context"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/mermaid"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/markdown/text"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// TestGatewayFlowFixture reads the fenced block of the telltale fixture the
// way the markdown adapter does: parse the document, take the mermaid block's
// content range, parse that text and map the offsets back.
func TestGatewayFlowFixture(t *testing.T) {
	repoPath, err := core.ParseRepoPath("design/gateway-flow.md")
	if err != nil {
		t.Fatal(err)
	}
	tree := fixtree.Open(t, "small", "telltale")
	src := tree.ReadFile(t, repoPath)
	res, err := parse.Parse(context.Background(), src, parse.Options{Path: "design/gateway-flow.md"})
	if err != nil {
		t.Fatal(err)
	}
	var blocks int
	var ids []string
	for _, cb := range res.Doc.CodeBlocks {
		if !cb.IsMermaid {
			continue
		}
		blocks++
		body := src[cb.ContentRange.StartByte:cb.ContentRange.EndByte]
		n := text.Normalise(body)
		for _, m := range mermaid.Parse(n.Text) {
			ids = append(ids, m.ID)
		}
		links := mermaid.ToLinks(mermaid.Parse(n.Text), cb.SectionOrdinal, func(s, e int) doc.SourceRange {
			r := n.Map.Range(s, e)
			r.StartByte += cb.ContentRange.StartByte
			r.EndByte += cb.ContentRange.StartByte
			r.StartLine += cb.ContentRange.StartLine - 1
			r.EndLine += cb.ContentRange.StartLine - 1
			return r
		})
		for _, l := range links {
			if got := string(src[l.Range.StartByte:l.Range.EndByte]); got != l.Destination {
				t.Errorf("link %q: source at its range is %q", l.Destination, got)
			}
		}
	}
	if blocks != 1 {
		t.Fatalf("mermaid blocks = %d, want 1", blocks)
	}
	want := []string{"Sensors", "Gateway", "TrimGovernor", "LinkSession", "HelmDisplay"}
	if !slices.Equal(ids, want) {
		t.Errorf("mentions = %v, want %v", ids, want)
	}
}
