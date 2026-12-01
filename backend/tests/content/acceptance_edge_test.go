package content_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/mermaid"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// TestAcceptanceEdgeContent checks the entropy-edge scenarios encodings,
// hugeDoc, lfsPointers, generatedDocs (the marker group; the linguist and
// template groups need the snapshot, M3b) and nonEnglish (APP_DESIGN §10.17).
func TestAcceptanceEdgeContent(t *testing.T) {
	r := builtinRegistry(t)
	exp := loadExpectations(t, "edge")

	t.Run("encodings", func(t *testing.T) {
		tree := fixtree.Open(t, "edge", "encodings")
		files := tree.Files(t)
		docs := where(exp.Docs, "encodings", "encodings")
		if len(docs) != 4 {
			t.Fatalf("expectations list %d encoding docs, want 4", len(docs))
		}
		// The expectations name iso-8859-1 and a separate bom flag; the parser
		// reports latin1 and utf-8-bom.
		encodings := map[string]doc.Encoding{"iso-8859-1": doc.EncodingLatin1, "utf-16le": doc.EncodingUTF16LE}
		for _, e := range docs {
			d := detail[struct {
				BOM       bool   `json:"bom"`
				Bytes     int    `json:"bytes"`
				LineEnds  string `json:"line_endings"`
				Offsets   string `json:"offsets_refer_to"`
				SourceEnc string `json:"source_encoding"`
			}](t, e)
			x, ok := extract(t, r, tree, files, repoPath(t, e.Path))
			if !ok {
				t.Fatalf("%s: no adapter", e.Path)
			}
			c := x.Output.Content
			want, named := encodings[d.SourceEnc]
			if !named {
				want = doc.EncodingUTF8
				if d.BOM {
					want = doc.EncodingUTF8BOM
				}
			}
			if c.Encoding != want {
				t.Errorf("%s: source_encoding %s, want %s", e.Path, c.Encoding, want)
			}
			if got := hasBOM(x.Bytes); got != d.BOM {
				t.Errorf("%s: fixture BOM %v, expectation %v", e.Path, got, d.BOM)
			}
			if string(c.LineEndings) != d.LineEnds {
				t.Errorf("%s: line endings %s, want %s", e.Path, c.LineEndings, d.LineEnds)
			}
			if c.ByteSize != d.Bytes || len(x.Bytes) != d.Bytes {
				t.Errorf("%s: byte size %d, file %d, want %d", e.Path, c.ByteSize, len(x.Bytes), d.Bytes)
			}
			if c.ParseStatus != doc.ParseComplete {
				t.Errorf("%s: parse status %s", e.Path, c.ParseStatus)
			}
			if d.Offsets != "original_bytes" {
				t.Fatalf("%s: unknown offsets_refer_to %q", e.Path, d.Offsets)
			}
			checkOriginalRanges(t, x)
		}
		// Every broken-link finding quotes the needle at its byte offset in the
		// original file: the link's range must cover exactly those bytes.
		for _, e := range where(exp.Findings, "encodings", "encodings") {
			x, _ := extract(t, r, tree, files, repoPath(t, e.Path))
			needle := []byte(e.Needle)
			if len(needle) == 0 {
				t.Fatalf("%s: finding has no needle", e.Path)
			}
			off := e.ByteOffset
			if off < 0 || off+len(needle) > len(x.Bytes) || !bytes.Equal(x.Bytes[off:off+len(needle)], needle) {
				t.Fatalf("%s: the file does not hold the needle at byte %d", e.Path, off)
			}
			covered := false
			for _, l := range x.Output.Links {
				if l.Range.StartByte <= off && off+len(needle) <= l.Range.EndByte {
					covered = true
				}
			}
			if !covered {
				t.Errorf("%s: no link range covers bytes [%d,%d) of the original", e.Path, off, off+len(needle))
			}
		}
	})

	t.Run("hugeDoc", func(t *testing.T) {
		tree := fixtree.Open(t, "edge", "hugeDoc")
		files := tree.Files(t)
		for _, e := range where(exp.Docs, "hugeDoc", "hugeDoc") {
			d := detail[struct {
				Bytes      int    `json:"bytes"`
				SourceOnly bool   `json:"source_only"`
				Status     string `json:"parse_status"`
			}](t, e)
			x, _ := extract(t, r, tree, files, repoPath(t, e.Path))
			c := x.Output.Content
			want := doc.ParseSourceOnly
			if !d.SourceOnly {
				want = doc.ParseStatus(d.Status)
			}
			if c.ParseStatus != want {
				t.Errorf("%s: parse status %s, want %s", e.Path, c.ParseStatus, want)
			}
			if c.ByteSize != d.Bytes {
				t.Errorf("%s: byte size %d, want %d", e.Path, c.ByteSize, d.Bytes)
			}
			if d.SourceOnly && (len(x.Output.Sections) != 0 || len(x.Output.Links) != 0) {
				t.Errorf("%s: a source-only document has %d sections and %d links", e.Path, len(x.Output.Sections), len(x.Output.Links))
			}
			checkOriginalRanges(t, x)
		}
	})

	t.Run("lfsPointers", func(t *testing.T) {
		tree := fixtree.Open(t, "edge", "lfsPointers")
		files := tree.Files(t)
		pointers := where(exp.Docs, "lfsPointers", "lfsPointers")
		if len(pointers) != 2 {
			t.Fatalf("expectations list %d pointers, want 2", len(pointers))
		}
		for _, e := range pointers {
			x, _ := extract(t, r, tree, files, repoPath(t, e.Path))
			c := x.Output.Content
			if !c.IsLFSPointer || c.ParseStatus != doc.ParseSourceOnly {
				t.Errorf("%s: is_lfs_pointer %v, parse status %s", e.Path, c.IsLFSPointer, c.ParseStatus)
			}
			if len(x.Output.Sections)+len(x.Output.Links)+len(x.Output.Claims)+len(x.Output.Symbols) != 0 {
				t.Errorf("%s: a pointer was parsed as Markdown", e.Path)
			}
			if !slices.ContainsFunc(x.Output.IntentHints, func(h contract.IntentHint) bool { return h.Intent == markdown.IntentLFSPointer }) {
				t.Errorf("%s: no %s intent hint", e.Path, markdown.IntentLFSPointer)
			}
		}
		// overview.md is parsed normally and links to both pointers.
		ov, _ := extract(t, r, tree, files, repoPath(t, "docs/overview.md"))
		if ov.Output.Content.IsLFSPointer || ov.Output.Content.ParseStatus != doc.ParseComplete {
			t.Errorf("docs/overview.md is wrongly treated as a pointer")
		}
	})

	t.Run("generatedDocs", func(t *testing.T) {
		tree := fixtree.Open(t, "edge", "generatedDocs")
		var marked, plain int
		for _, x := range extractTree(t, r, tree) {
			if !isMarkdownPath(x.Path) {
				continue
			}
			c := x.Output.Content
			generated := slices.ContainsFunc(x.Output.IntentHints, func(h contract.IntentHint) bool { return h.Intent == markdown.IntentGeneratedReference })
			if strings.HasPrefix(x.Path.String(), "docs/api/modules/") {
				marked++
				if c.Generated != doc.GeneratedMarker || !generated {
					t.Errorf("%s: generated_reason %q, generated_reference hint %v; want the marker", x.Path, c.Generated, generated)
				}
				continue
			}
			if c.Generated == doc.GeneratedMarker || generated {
				t.Errorf("%s: flagged as a marker page", x.Path)
			}
			if strings.HasPrefix(x.Path.String(), "docs/api/classes/") || strings.HasPrefix(x.Path.String(), "docs/api/interfaces/") {
				continue // linguist-generated and template-signature groups need the snapshot (M3b)
			}
			plain++
		}
		for _, e := range where(exp.Docs, "generatedDocs", "generatedDocs") {
			d := detail[struct {
				Detection string `json:"detection"`
				Pages     int    `json:"pages"`
			}](t, e)
			if d.Detection == "marker_in_first_4kb" && marked != d.Pages {
				t.Errorf("%s: %d marker pages, want %d", e.Path, marked, d.Pages)
			}
		}
		for _, e := range where(exp.Counts, "generatedDocs", "generatedDocs") {
			if e.Metric == "docs_not_generated" && int64(plain) != e.Value {
				t.Errorf("docs_not_generated = %d, want %d", plain, e.Value)
			}
		}
	})

	t.Run("nonEnglish", func(t *testing.T) {
		tree := fixtree.Open(t, "edge", "nonEnglish")
		files := tree.Files(t)
		counts := map[string]int{}
		for _, e := range where(exp.Docs, "nonEnglish", "nonEnglish") {
			d := detail[struct {
				Lang  string `json:"doc_language"`
				Rules string `json:"rules"`
			}](t, e)
			x, _ := extract(t, r, tree, files, repoPath(t, e.Path))
			c := x.Output.Content
			if c.Language != d.Lang {
				t.Errorf("%s: doc_language %q, want %q", e.Path, c.Language, d.Lang)
			}
			counts[c.Language]++
			if d.Rules == "structural_only" && (len(x.Output.Claims) != 0 || len(x.Output.Directives) != 0 || c.HedgeDensity != 0) {
				t.Errorf("%s: English-only rules ran on %s text (%d claims, %d directives, hedge %v)",
					e.Path, c.Language, len(x.Output.Claims), len(x.Output.Directives), c.HedgeDensity)
			}
		}
		want := map[string]int{}
		for _, e := range where(exp.Counts, "nonEnglish", "nonEnglish") {
			n := e.Value
			want[map[string]string{"docs_english": "en", "docs_german": "de", "docs_japanese": "ja"}[e.Metric]] = int(n)
		}
		if len(want) != 3 {
			t.Fatalf("expectations list counts for %v, want en, de and ja", sortedKeys(want))
		}
		for lang, n := range want {
			if counts[lang] != n {
				t.Errorf("%s docs: %d, want %d", lang, counts[lang], n)
			}
		}
	})
}

// hasBOM reports whether b starts with a UTF-8 or UTF-16 byte order mark.
func hasBOM(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) || bytes.HasPrefix(b, []byte{0xFF, 0xFE}) || bytes.HasPrefix(b, []byte{0xFE, 0xFF})
}

// checkOriginalRanges checks that every range of a document's records lies
// inside the original bytes and that a link's raw text is found there when
// the file is UTF-8.
func checkOriginalRanges(t testing.TB, x *extracted) {
	t.Helper()
	size := len(x.Bytes)
	for i := range x.Output.Sections {
		s := &x.Output.Sections[i]
		if err := s.Range.Validate(size); err != nil {
			t.Errorf("%s: section %q: %v", x.Path, s.Heading, err)
		}
		if err := s.HeadingRange.Validate(size); err != nil {
			t.Errorf("%s: heading %q: %v", x.Path, s.Heading, err)
		}
	}
	utf8 := x.Output.Content.Encoding == doc.EncodingUTF8 || x.Output.Content.Encoding == doc.EncodingUTF8BOM
	crlf := x.Output.Content.LineEndings == doc.LineEndingsCRLF
	for i := range x.Output.Links {
		l := &x.Output.Links[i]
		if err := l.Range.Validate(size); err != nil {
			t.Errorf("%s: link %q: %v", x.Path, l.Raw, err)
			continue
		}
		if l.Kind.IsMention() || strings.HasPrefix(l.Raw, mermaid.OriginPrefix) || !utf8 || crlf {
			continue
		}
		if got := string(x.Bytes[l.Range.StartByte:l.Range.EndByte]); got != l.Raw {
			t.Errorf("%s: link range holds %q, record says %q", x.Path, got, l.Raw)
		}
	}
}
