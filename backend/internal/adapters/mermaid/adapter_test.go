package mermaid_test

import (
	"context"
	"os"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/mermaid"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

func TestMatch(t *testing.T) {
	for p, want := range map[string]bool{"a/b.mmd": true, "x.MERMAID": true, "x.md": false, "mmd": false} {
		if _, ok := (mermaid.Adapter{}).Match(repoPath(t, p), nil); ok != want {
			t.Errorf("Match(%q) = %v, want %v", p, ok, want)
		}
	}
}

func TestExtractFlowchart(t *testing.T) {
	src, err := os.ReadFile("../../markdown/mermaid/testdata/flowchart.mmd")
	if err != nil {
		t.Fatal(err)
	}
	in := contract.Input{Path: repoPath(t, "docs/flow.mmd"), Bytes: src}
	out, err := (mermaid.Adapter{}).Extract(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Content.Title != "flow" || !out.Content.HasMermaid || out.Content.ParseStatus != doc.ParseComplete {
		t.Errorf("content = %+v", out.Content)
	}
	if len(out.Links) == 0 {
		t.Fatal("no links")
	}
	for _, l := range out.Links {
		if l.Kind != doc.LinkSymbolMention || l.SectionOrdinal != doc.NoSection {
			t.Errorf("link %+v", l)
		}
		if got := string(src[l.Range.StartByte:l.Range.EndByte]); got != l.Destination {
			t.Errorf("range of %q covers %q", l.Destination, got)
		}
		if err := l.Kind.Validate(); err != nil {
			t.Error(err)
		}
	}
	again, _ := (mermaid.Adapter{}).Extract(context.Background(), in)
	if len(again.Links) != len(out.Links) {
		t.Error("not deterministic")
	}
}

func TestExtractUnsupportedKind(t *testing.T) {
	out, err := (mermaid.Adapter{}).Extract(context.Background(), contract.Input{Path: repoPath(t, "p.mmd"), Bytes: []byte("pie\n \"a\" : 1\n")})
	if err != nil || len(out.Links) != 0 {
		t.Errorf("err=%v links=%v", err, out.Links)
	}
}

func TestExtractHonoursCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (mermaid.Adapter{}).Extract(ctx, contract.Input{}); err == nil {
		t.Error("want ctx error")
	}
}

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
