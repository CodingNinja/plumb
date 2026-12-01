package parse

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// TestSluggerParityFixtures is V54 part 2: the anchors that Parse computes
// (markdown/slug) must agree with what the telltale fixture's links expect.
// Every intra-repo link with an anchor is looked up in its target document's
// anchors; the links left unresolved must be exactly the expected
// integrity.broken_anchor targets, and each expected suggestion must be a real
// anchor of the target.
func TestSluggerParityFixtures(t *testing.T) {
	tree := fixtree.Open(t, "small", "telltale")
	docs := map[string]*doc.ParsedDocument{}
	files := map[string]bool{}
	for _, p := range tree.Files(t) {
		files[p.String()] = true
		if !strings.HasSuffix(p.String(), ".md") {
			continue
		}
		r, err := Parse(t.Context(), tree.ReadFile(t, p), Options{Path: p.String()})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		docs[p.String()] = r.Doc
	}
	has := func(file, anchor string) bool {
		d := docs[file]
		return d != nil && slices.ContainsFunc(d.Anchors, func(a doc.Anchor) bool { return a.Slug == anchor })
	}

	var exp struct {
		Findings []struct {
			Repo    string `json:"repo"`
			Path    string `json:"path"`
			Rule    string `json:"rule"`
			Details struct {
				Target     string `json:"target"`
				Suggestion string `json:"suggestion"`
			} `json:"details"`
		} `json:"expected_findings"`
	}
	if err := json.Unmarshal(fixtree.Expectations(t, "small"), &exp); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{} // "doc|destination as written" -> suggestion
	for _, f := range exp.Findings {
		if f.Repo == "telltale" && f.Rule == "integrity.broken_anchor@1" {
			want[f.Path+"|"+f.Details.Target] = f.Details.Suggestion
		}
	}

	checked, resolved := 0, 0
	got := map[string]bool{}
	for p, d := range docs {
		for _, l := range d.Links {
			if l.Kind.IsMention() || l.IsExternal || l.TargetAnchor == "" || l.Kind == doc.LinkWikilink {
				continue
			}
			target := l.TargetPath
			if target == "" {
				target = p // "#fragment" is a link to the same document
			}
			if docs[target] == nil {
				continue // a missing file or a non-Markdown target is another rule's
			}
			checked++
			if has(target, l.TargetAnchor) {
				resolved++
				continue
			}
			got[p+"|"+l.Destination] = true
		}
	}
	t.Logf("%d Markdown documents, %d anchored intra-repo links, %d resolved, %d unresolved (expected %d)",
		len(docs), checked, resolved, len(got), len(want))
	if len(want) == 0 {
		t.Fatal("no integrity.broken_anchor expectation read from expectations.json")
	}
	if checked == 0 {
		t.Fatal("no anchored intra-repo link in the fixture")
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unresolved anchor not expected: %s", k)
		}
	}
	for k, sugg := range want {
		if !got[k] {
			t.Errorf("expected broken anchor not found unresolved: %s", k)
		}
		from, _, _ := strings.Cut(k, "|")
		tg := NormalizeTarget(from, sugg)
		if !has(tg.Path, tg.Anchor) {
			t.Errorf("suggestion %q of %s is not an anchor of %s", sugg, k, tg.Path)
		}
	}
}
