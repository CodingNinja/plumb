package doc_test

import (
	"errors"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
)

func TestLinkKindsMatchTheLinksCheck(t *testing.T) {
	t.Parallel()
	// APP_DESIGN §9.1, links.kind CHECK, in its order.
	want := []string{
		"inline", "reference", "autolink", "image", "wikilink", "html",
		"path_mention", "symbol_mention", "url_mention", "command_mention", "import",
	}
	got := doc.LinkKinds()
	if len(got) != len(want) {
		t.Fatalf("LinkKinds() has %d kinds, want %d", len(got), len(want))
	}
	mentions := 0
	for i, k := range got {
		if string(k) != want[i] {
			t.Errorf("LinkKinds()[%d] = %q, want %q", i, k, want[i])
		}
		if err := k.Validate(); err != nil {
			t.Errorf("%q.Validate() = %v", k, err)
		}
		if k.IsMention() {
			mentions++
		}
	}
	if mentions != 4 {
		t.Errorf("%d mention kinds, want 4", mentions)
	}
}

func TestEnumValidateRejectsUnknown(t *testing.T) {
	t.Parallel()
	checks := map[string]error{
		"encoding":     doc.Encoding("utf-32").Validate(),
		"line endings": doc.LineEndings("CRLF").Validate(),
		"parse status": doc.ParseStatus("partial").Validate(),
		"title source": doc.TitleSource("h2").Validate(),
		"link kind":    doc.LinkKind("mention").Validate(),
		"basis":        doc.Basis("judged").Validate(),
		"modality":     doc.Modality("may").Validate(),
		"assertion":    doc.Assertion("certain").Validate(),
		"generated":    doc.GeneratedReason("vendored").Validate(),
	}
	for name, err := range checks {
		if !errors.Is(err, doc.ErrInvalid) {
			t.Errorf("%s: Validate of an unknown value = %v, want ErrInvalid", name, err)
		}
	}
	if err := doc.NotGenerated.Validate(); err != nil {
		t.Errorf("NotGenerated.Validate() = %v", err)
	}
	if err := doc.ParsePartialTimeout.Validate(); err != nil {
		t.Errorf("ParsePartialTimeout.Validate() = %v", err)
	}
}

func TestSourceRange(t *testing.T) {
	t.Parallel()
	r := doc.SourceRange{StartByte: 3, EndByte: 10, StartLine: 1, EndLine: 2, Col: 4}
	if err := r.Validate(10); err != nil {
		t.Errorf("Validate(10) = %v", err)
	}
	if err := r.Validate(9); !errors.Is(err, doc.ErrInvalid) {
		t.Errorf("Validate(9) = %v, want ErrInvalid", err)
	}
	bad := []doc.SourceRange{
		{StartByte: 5, EndByte: 4, StartLine: 1, EndLine: 1, Col: 1},
		{StartByte: 0, EndByte: 1, StartLine: 0, EndLine: 1, Col: 1},
		{StartByte: 0, EndByte: 1, StartLine: 2, EndLine: 1, Col: 1},
		{StartByte: 0, EndByte: 1, StartLine: 1, EndLine: 1, Col: 0},
	}
	for _, b := range bad {
		if err := b.Validate(100); !errors.Is(err, doc.ErrInvalid) {
			t.Errorf("%v.Validate = %v, want ErrInvalid", b, err)
		}
	}
	if r.Len() != 7 || !r.Contains(doc.SourceRange{StartByte: 4, EndByte: 10}) || r.Contains(doc.SourceRange{StartByte: 2, EndByte: 5}) {
		t.Errorf("Len/Contains wrong for %v", r)
	}
	shorter := doc.SourceRange{StartByte: 3, EndByte: 5}
	same := r
	if shorter.Compare(r) >= 0 || r.Compare(shorter) <= 0 || r.Compare(same) != 0 {
		t.Errorf("Compare does not order by (start, end)")
	}
	if !(doc.SourceRange{}).IsZero() || r.IsZero() {
		t.Errorf("IsZero wrong")
	}
	if got, want := r.String(), "L1:4-L2 [3,10)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestFrontmatterLookup(t *testing.T) {
	t.Parallel()
	fm := &doc.Frontmatter{Format: doc.FrontmatterYAML, Fields: []doc.Field{
		{Key: "title", Value: doc.Value{Kind: doc.ValueString, Text: "Hello"}, Line: 2},
		{Key: "meta", Value: doc.Value{Kind: doc.ValueMap, Fields: []doc.Field{
			{Key: "owner", Value: doc.Value{Kind: doc.ValueString, Text: "ops"}, Line: 4},
		}}, Line: 3},
	}}
	if v, ok := fm.Lookup("title"); !ok || v.Text != "Hello" {
		t.Errorf("Lookup(title) = %v, %v", v, ok)
	}
	meta, _ := fm.Lookup("meta")
	if v, ok := meta.Lookup("owner"); !ok || v.Text != "ops" {
		t.Errorf("meta.Lookup(owner) = %v, %v", v, ok)
	}
	if _, ok := fm.Lookup("missing"); ok {
		t.Errorf("Lookup(missing) found a value")
	}
	var none *doc.Frontmatter
	if _, ok := none.Lookup("title"); ok {
		t.Errorf("nil Frontmatter Lookup found a value")
	}
}
