package text

import (
	"bytes"
	"encoding/json/v2"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// encode renders tokens (characters and line breaks) in enc and returns the
// original bytes, the expected normalised text, and the original start of every token.
func encode(tokens []string, enc doc.Encoding, ending string) (orig []byte, norm string, starts []int) {
	var out []byte
	var sb strings.Builder
	switch enc {
	case doc.EncodingUTF8, doc.EncodingLatin1:
	case doc.EncodingUTF8BOM:
		out = append(out, 0xEF, 0xBB, 0xBF)
	case doc.EncodingUTF16LE:
		out = append(out, 0xFF, 0xFE)
	case doc.EncodingUTF16BE:
		out = append(out, 0xFE, 0xFF)
	}
	for _, t := range tokens {
		starts = append(starts, len(out))
		src := t
		if t == "\n" {
			src = ending
		}
		var b []byte
		switch enc {
		case doc.EncodingLatin1:
			for _, r := range src {
				b = append(b, byte(r&0xFF))
			}
		case doc.EncodingUTF16LE, doc.EncodingUTF16BE:
			for _, u := range utf16.Encode([]rune(src)) {
				if enc == doc.EncodingUTF16LE {
					b = append(b, byte(u&0xFF), byte(u>>8))
				} else {
					b = append(b, byte(u>>8), byte(u&0xFF))
				}
			}
		case doc.EncodingUTF8, doc.EncodingUTF8BOM:
			b = []byte(src)
		}
		out = append(out, b...)
		sb.WriteString(t)
	}
	starts = append(starts, len(out))
	return out, sb.String(), starts
}

func randomTokens(rng *rand.Rand, enc doc.Encoding, n int) []string {
	pool := []string{"a", "b", " ", "#", "[", "]", "(", ")", "\n", "\n", "e", "é", "ü", "ã", "\t"}
	if enc != doc.EncodingLatin1 {
		pool = append(pool, "日", "本", "€", "😀", "ß")
	}
	toks := make([]string, 0, n+2)
	for range n {
		toks = append(toks, pool[rng.IntN(len(pool))])
	}
	if enc == doc.EncodingLatin1 {
		toks = append(toks, "é", " ") // a lone high byte: not valid UTF-8, so detected as latin1
	}
	return toks
}

func TestRoundTripProperty(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // G404: a seeded generator keeps the test deterministic
	encs := []doc.Encoding{doc.EncodingUTF8, doc.EncodingUTF8BOM, doc.EncodingUTF16LE, doc.EncodingUTF16BE, doc.EncodingLatin1}
	endings := map[string]doc.LineEndings{"\n": doc.LineEndingsLF, "\r\n": doc.LineEndingsCRLF, "\r": doc.LineEndingsCR}
	for _, enc := range encs {
		for ending, want := range endings {
			for iter := range 60 {
				toks := randomTokens(rng, enc, 1+rng.IntN(80))
				orig, norm, starts := encode(toks, enc, ending)
				got := Normalise(orig)
				name := string(enc) + "/" + string(want)
				if string(got.Text) != norm {
					t.Fatalf("%s #%d: text %q, want %q", name, iter, got.Text, norm)
				}
				if got.Encoding != enc {
					t.Fatalf("%s #%d: encoding %s", name, iter, got.Encoding)
				}
				if hasNewline(norm) && got.LineEndings != want {
					t.Fatalf("%s #%d: line endings %s, want %s", name, iter, got.LineEndings, want)
				}
				checkMap(t, name, got, toks, starts, orig)
			}
		}
	}
}

func hasNewline(s string) bool { return strings.Contains(s, "\n") }

// checkMap verifies Original, Position and Range at every token boundary.
func checkMap(t *testing.T, name string, n *Normalised, toks []string, starts []int, orig []byte) {
	t.Helper()
	normPos, line, lineStart := 0, 1, 0
	for i, tk := range toks {
		if got := n.Map.Original(normPos); got != starts[i] {
			t.Fatalf("%s: Original(%d)=%d, want %d (token %d %q)", name, normPos, got, starts[i], i, tk)
		}
		b, l, c := n.Map.Position(normPos)
		if b != starts[i] || l != line || c != starts[i]-lineStart+1 {
			t.Fatalf("%s: Position(%d)=(%d,%d,%d), want (%d,%d,%d)", name, normPos, b, l, c, starts[i], line, starts[i]-lineStart+1)
		}
		r := n.Map.Range(normPos, normPos+len(tk))
		if r.StartByte != starts[i] || r.EndByte != starts[i+1] || r.StartLine != line || r.EndLine != line {
			t.Fatalf("%s: Range token %d %q = %+v, starts %d-%d line %d", name, i, tk, r, starts[i], starts[i+1], line)
		}
		if err := r.Validate(len(orig)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		normPos += len(tk)
		if tk == "\n" {
			line++
			lineStart = starts[i+1]
		}
	}
	if got := n.Map.Original(normPos); got != len(orig) {
		t.Fatalf("%s: Original(end)=%d, want %d", name, got, len(orig))
	}
	if whole := n.Map.Range(0, len(n.Text)); whole.StartByte != 0 && whole.StartByte != n.BOMLength {
		t.Fatalf("%s: whole range starts at %d", name, whole.StartByte)
	}
}

func TestBOMLessUTF16(t *testing.T) {
	for _, enc := range []doc.Encoding{doc.EncodingUTF16LE, doc.EncodingUTF16BE} {
		toks := strings.Split("# Title\nHello café\n- one\n", "")
		orig, norm, starts := encode(toks, enc, "\n")
		orig = orig[2:] // drop the BOM
		for i := range starts {
			starts[i] -= 2
		}
		got := Normalise(orig)
		if got.Encoding != enc || got.BOMLength != 0 || string(got.Text) != norm {
			t.Fatalf("%s: got %s bom %d text %q", enc, got.Encoding, got.BOMLength, got.Text)
		}
		pos := 0
		for i, tk := range toks {
			if got.Map.Original(pos) != starts[i] {
				t.Fatalf("%s: Original(%d)=%d, want %d", enc, pos, got.Map.Original(pos), starts[i])
			}
			pos += len(tk)
		}
	}
}

func TestIdentityCase(t *testing.T) {
	src := []byte("# Title\n\nSome text with ü and 日本.\n")
	got := Normalise(src)
	if !got.Map.Identity() || &got.Text[0] != &src[0] || got.Encoding != doc.EncodingUTF8 || got.LineEndings != doc.LineEndingsLF {
		t.Fatalf("not the identity case: %+v", got)
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = got.Map.Original(17) }); allocs != 0 {
		t.Fatalf("Original allocates %v", allocs)
	}
	if b, l, c := got.Map.Position(9); b != 9 || l != 3 || c != 1 {
		t.Fatalf("Position(9) = %d,%d,%d", b, l, c)
	}
	if got.Map.LineCount() != 4 {
		t.Fatalf("LineCount = %d", got.Map.LineCount())
	}
}

func TestLineEndingClassification(t *testing.T) {
	cases := map[string]doc.LineEndings{
		"":             doc.LineEndingsLF,
		"no break":     doc.LineEndingsLF,
		"a\nb\n":       doc.LineEndingsLF,
		"a\r\nb\r\n":   doc.LineEndingsCRLF,
		"a\rb\r":       doc.LineEndingsCR,
		"a\r\nb\n":     doc.LineEndingsMixed,
		"a\rb\n":       doc.LineEndingsMixed,
		"a\r\nb\rc":    doc.LineEndingsMixed,
		"a\n\r\nb":     doc.LineEndingsMixed,
		"trailing\r":   doc.LineEndingsCR,
		"\r\n\r\n\r\n": doc.LineEndingsCRLF,
	}
	for in, want := range cases {
		if got := Normalise([]byte(in)).LineEndings; got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
		if got := ClassifyLineEndings([]byte(in)); got != want {
			t.Errorf("ClassifyLineEndings(%q): %s, want %s", in, got, want)
		}
	}
}

func TestMixedEndingsPositions(t *testing.T) {
	orig := []byte("ab\r\ncd\nef\rgh")
	n := Normalise(orig)
	if string(n.Text) != "ab\ncd\nef\ngh" {
		t.Fatalf("text %q", n.Text)
	}
	// norm offset of "gh" is 9; original 10, line 4 col 1.
	if b, l, c := n.Map.Position(9); b != 10 || l != 4 || c != 1 {
		t.Fatalf("Position(9) = %d,%d,%d", b, l, c)
	}
	// "cd" is norm 3..5, original 4..6 on line 2.
	if r := n.Map.Range(3, 5); r.StartByte != 4 || r.EndByte != 6 || r.StartLine != 2 || r.EndLine != 2 || r.Col != 1 {
		t.Fatalf("range %+v", r)
	}
	// A range that includes the CRLF break: "b\nc" = norm 1..4 -> original 1..5, lines 1-2.
	if r := n.Map.Range(1, 4); r.StartByte != 1 || r.EndByte != 5 || r.StartLine != 1 || r.EndLine != 2 || r.Col != 2 {
		t.Fatalf("range %+v", r)
	}
}

func TestMalformedInput(t *testing.T) {
	// Odd-length UTF-16 and a lone surrogate become U+FFFD and never panic.
	got := Normalise([]byte{0xFF, 0xFE, 'a', 0, 0x00, 0xD8, 'b'})
	if got.Encoding != doc.EncodingUTF16LE || !utf8.Valid(got.Text) || !strings.Contains(string(got.Text), "�") {
		t.Fatalf("got %s %q", got.Encoding, got.Text)
	}
	// Invalid UTF-8 after a UTF-8 BOM: the BOM wins, bad bytes become U+FFFD.
	got = Normalise([]byte{0xEF, 0xBB, 0xBF, 'a', 0xE9, 'b'})
	if got.Encoding != doc.EncodingUTF8BOM || string(got.Text) != "a�b" || got.Map.Original(1) != 4 || got.Map.Original(4) != 5 {
		t.Fatalf("got %s %q", got.Encoding, got.Text)
	}
	if e := Normalise(nil); len(e.Text) != 0 || e.Map.Original(0) != 0 || e.Encoding != doc.EncodingUTF8 {
		t.Fatalf("empty: %+v", e)
	}
}

func TestSniff(t *testing.T) {
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:abc\nsize 12\n"
	cases := []struct {
		name string
		in   string
		want Sniff
	}{
		{"plain", "# Title\n", Sniff{}},
		{"lfs", pointer, Sniff{LFSPointer: true}},
		{"lfs crlf", strings.Replace(pointer, "\n", "\r\n", 1), Sniff{LFSPointer: true}},
		{"lfs alone", "version https://git-lfs.github.com/spec/v1", Sniff{LFSPointer: true}},
		{"lfs not first line", "# x\n" + pointer, Sniff{}},
		{"lfs other version", "version https://git-lfs.github.com/spec/v10\n", Sniff{}},
		{"generated", "<!-- generated -->\n# T\n", Sniff{Generated: doc.GeneratedMarker}},
		{"generated caps", "<!--  GENERATED by tool  -->\n", Sniff{Generated: doc.GeneratedMarker}},
		{"do not edit", "<!-- This file is generated by TypeDoc. Do not edit. -->\n# T\n", Sniff{Generated: doc.GeneratedMarker}},
		{"do not edit prose", "# T\n\nPlease do not edit this by hand.\n", Sniff{}},
		{"generated word in prose", "# Generated files\n\ngenerated by hand\n", Sniff{}},
		{"generated beyond 4k", strings.Repeat("x", GeneratedWindow) + "<!-- generated -->", Sniff{}},
		{"generated inside 4k", strings.Repeat("x", GeneratedWindow-30) + "<!-- generated -->", Sniff{Generated: doc.GeneratedMarker}},
	}
	for _, c := range cases {
		if got := Normalise([]byte(c.in)).Sniff; got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	// UTF-16 files are searched after decoding.
	orig, _, _ := encode(strings.Split("<!-- generated -->\n", ""), doc.EncodingUTF16LE, "\n")
	if got := Normalise(orig).Sniff.Generated; got != doc.GeneratedMarker {
		t.Errorf("utf-16 marker: %q", got)
	}
}

func TestSourceOnlyThreshold(t *testing.T) {
	at := Normalise([]byte(strings.Repeat("a", SourceOnlyThreshold)))
	over := Normalise([]byte(strings.Repeat("a", SourceOnlyThreshold+1)))
	if at.Sniff.SourceOnly || !over.Sniff.SourceOnly {
		t.Fatalf("at=%v over=%v", at.Sniff.SourceOnly, over.Sniff.SourceOnly)
	}
}

func TestEncodingFromLabel(t *testing.T) {
	cases := []struct {
		label string
		bom   bool
		want  doc.Encoding
	}{
		{"utf-8", false, doc.EncodingUTF8},
		{"utf-8", true, doc.EncodingUTF8BOM},
		{"iso-8859-1", false, doc.EncodingLatin1},
		{"utf-16le", true, doc.EncodingUTF16LE},
		{"utf-16be", true, doc.EncodingUTF16BE},
	}
	for _, c := range cases {
		if got, ok := EncodingFromLabel(c.label, c.bom); !ok || got != c.want {
			t.Errorf("%s/%v: %s %v", c.label, c.bom, got, ok)
		}
	}
	if _, ok := EncodingFromLabel("ebcdic", false); ok {
		t.Error("unknown label accepted")
	}
}

// TestFixtureEncodings checks the four documents of scenario encodings in
// fixtures/entropy-edge against expectations.json.
func TestFixtureEncodings(t *testing.T) {
	tree := fixtree.Open(t, "edge", "encodings")
	var exp struct {
		Docs []struct {
			Path     string `json:"path"`
			Scenario string `json:"scenario"`
			Details  struct {
				BOM          bool   `json:"bom"`
				Bytes        int    `json:"bytes"`
				LineEndings  string `json:"line_endings"`
				OffsetsRefer string `json:"offsets_refer_to"`
				Encoding     string `json:"source_encoding"`
			} `json:"details"`
		} `json:"expected_docs"`
	}
	if err := json.Unmarshal(fixtree.Expectations(t, "edge"), &exp); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, d := range exp.Docs {
		if d.Scenario != "encodings" {
			continue
		}
		seen++
		p, err := core.ParseRepoPath(d.Path)
		if err != nil {
			t.Fatal(err)
		}
		orig := tree.ReadFile(t, p)
		if len(orig) != d.Details.Bytes {
			t.Fatalf("%s: %d bytes, expectations say %d", d.Path, len(orig), d.Details.Bytes)
		}
		want, ok := EncodingFromLabel(d.Details.Encoding, d.Details.BOM)
		if !ok {
			t.Fatalf("%s: unknown label %q", d.Path, d.Details.Encoding)
		}
		got := Normalise(orig)
		if got.Encoding != want || string(got.LineEndings) != d.Details.LineEndings || (got.BOMLength > 0) != d.Details.BOM {
			t.Errorf("%s: %s/%s/bom %d, want %s/%s/bom %v", d.Path, got.Encoding, got.LineEndings, got.BOMLength, want, d.Details.LineEndings, d.Details.BOM)
		}
		if !utf8.Valid(got.Text) || strings.ContainsRune(string(got.Text), '\r') || strings.HasPrefix(string(got.Text), "\uFEFF") {
			t.Errorf("%s: text is not clean UTF-8 + LF", d.Path)
		}
		if !strings.HasPrefix(string(got.Text), "# Café notes (") {
			t.Errorf("%s: text starts %q", d.Path, got.Text[:min(20, len(got.Text))])
		}
		// "offsets_refer_to": "original_bytes": the heading text and the link in
		// the normalised text map to the bytes that spell them in the file.
		i := bytes.Index(got.Text, []byte("[floor plan]"))
		if i < 0 {
			t.Fatalf("%s: no link in text", d.Path)
		}
		r := got.Map.Range(i, i+len("[floor plan]"))
		if err := r.Validate(len(orig)); err != nil {
			t.Fatalf("%s: %v", d.Path, err)
		}
		wantCol := 5 // "The " precedes the link; 2 bytes per character in UTF-16
		if want == doc.EncodingUTF16LE {
			wantCol = 9
		}
		if r.StartLine != 5 || r.EndLine != 5 || r.Col != wantCol {
			t.Errorf("%s: link range %+v, want line 5 col %d", d.Path, r, wantCol)
		}
		if !originalSpells(orig, want, r.StartByte, r.EndByte, "[floor plan]") {
			t.Errorf("%s: original bytes %d-%d do not spell the link", d.Path, r.StartByte, r.EndByte)
		}
	}
	if seen != 4 {
		t.Fatalf("expectations list %d encodings docs, want 4", seen)
	}
}

// originalSpells decodes orig[start:end] by enc and compares it with want.
func originalSpells(orig []byte, enc doc.Encoding, start, end int, want string) bool {
	seg := orig[start:end]
	switch enc {
	case doc.EncodingUTF8, doc.EncodingUTF8BOM, doc.EncodingLatin1:
		return string(seg) == want
	case doc.EncodingUTF16LE, doc.EncodingUTF16BE:
		units := make([]uint16, 0, len(seg)/2)
		for i := 0; i+1 < len(seg); i += 2 {
			if enc == doc.EncodingUTF16LE {
				units = append(units, uint16(seg[i+1])<<8|uint16(seg[i]))
			} else {
				units = append(units, uint16(seg[i])<<8|uint16(seg[i+1]))
			}
		}
		return string(utf16.Decode(units)) == want
	}
	return false
}

func FuzzOffsetMap(f *testing.F) {
	for _, s := range []string{"", "a", "# T\r\nx\r\n", "a\rb\n\r\nc", "\xef\xbb\xbfhi\n", "\xff\xfeh\x00i\x00\n\x00", "\xfe\xff\x00h\x00i", "caf\xe9\n", "\xff\xfe\x00\xd8", "a\x00b\x00\r\x00\n\x00"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, orig []byte) {
		n := Normalise(orig)
		if !utf8.Valid(n.Text) || strings.ContainsRune(string(n.Text), '\r') {
			t.Fatalf("text not clean: %q", n.Text)
		}
		prevByte, prevLine := -1, 0
		for i := 0; i <= len(n.Text); i++ {
			o := n.Map.Original(i)
			if o < n.BOMLength || o > len(orig) || o < prevByte {
				t.Fatalf("Original(%d)=%d (prev %d, len %d, bom %d)", i, o, prevByte, len(orig), n.BOMLength)
			}
			b, l, c := n.Map.Position(i)
			if b != o || l < prevLine || l < 1 || c < 1 {
				t.Fatalf("Position(%d)=(%d,%d,%d) after line %d", i, b, l, c, prevLine)
			}
			prevByte, prevLine = o, l
		}
		if n.Map.Original(len(n.Text)) != len(orig) {
			t.Fatalf("Original(end) != len")
		}
		if err := n.Map.Range(0, len(n.Text)).Validate(len(orig)); err != nil {
			t.Fatal(err)
		}
		if n.Map.LineCount() != 1+strings.Count(string(n.Text), "\n") {
			t.Fatalf("line count")
		}
	})
}

func BenchmarkOriginalCRLF(b *testing.B) {
	n := Normalise([]byte(strings.Repeat("some line of text\r\n", 50000)))
	b.ReportAllocs()
	for i := range b.N {
		_ = n.Map.Original(i % len(n.Text))
	}
}
