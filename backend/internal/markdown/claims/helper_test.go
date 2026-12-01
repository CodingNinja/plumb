package claims

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// part is a run of a hand-written block: plain text, a code span or strong text.
type part struct {
	text         string
	code, strong bool
}

func tx(s string) part { return part{text: s} }
func cd(s string) part { return part{text: s, code: true} }
func sg(s string) part { return part{text: s, strong: true} }

// blk builds a one-line TextBlock whose source starts at byte 100: code spans take two extra
// source bytes (backticks) and strong runs four (**).
func blk(kind doc.TextBlockKind, section int, parts ...part) doc.TextBlock {
	b := doc.TextBlock{Kind: kind, SectionOrdinal: section, Spans: []doc.TextSpan{}}
	src := 100
	for _, p := range parts {
		extra, k := 0, doc.SpanText
		switch {
		case p.code:
			extra, k = 2, doc.SpanCode
		case p.strong:
			extra = 4
		}
		ts := len(b.Text)
		b.Text += p.text
		b.Spans = append(b.Spans, doc.TextSpan{
			TextStart: ts, TextEnd: len(b.Text), Kind: k,
			Source: doc.SourceRange{
				StartByte: src, EndByte: src + len(p.text) + extra, StartLine: 1, EndLine: 1, Col: src + 1,
			},
		})
		src += len(p.text) + extra
	}
	b.Range = doc.SourceRange{StartByte: 100, EndByte: src, StartLine: 1, EndLine: 1, Col: 101}
	return b
}

func para(parts ...part) doc.TextBlock { return blk(doc.TextParagraph, 1, parts...) }

func testUID(tb testing.TB) core.DocUID {
	tb.Helper()
	p, err := core.ParseRepoPath("docs/a.md")
	if err != nil {
		tb.Fatal(err)
	}
	return core.CommittedDocUID("abc123", p)
}

func golden(t *testing.T, name string, got any) {
	t.Helper()
	data, err := json.Marshal(got, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // a fixed testdata name
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(data)+"\n" {
		t.Errorf("%s differs from the golden; run go test -update and review the diff\n got: %s", name, data)
	}
}

func mustUID(tb testing.TB, path string) core.DocUID {
	tb.Helper()
	p, err := core.ParseRepoPath(path)
	if err != nil {
		tb.Fatal(err)
	}
	return core.CommittedDocUID("abc123", p)
}
