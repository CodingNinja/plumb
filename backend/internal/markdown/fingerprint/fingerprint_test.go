package fingerprint

import (
	"fmt"
	"strings"
	"testing"
)

// Golden vectors produced by the Swift reference (tools/entropy
// DocSignature, which generated the M1 fixture ledger seeds).
var goldenCases = []struct {
	name, in, norm, sha string
	anchor              [AnchorSize]uint32
	probe               [4]uint32 // MinHash[0], [1], [63], [127]
}{
	{
		"plain", "# Title\n\nSome   text here.\n", "# Title Some text here.",
		"3d0a4b322a0a695f3878fd8bfa435d8b79ddd78ed0c3590023db5e6258ba6217",
		[16]uint32{2243589378, 1176367492, 3264895107, 3316600899, 91099573, 804760101, 1193033724, 125185237, 4292623903, 533803238, 906940266, 4174288597, 442064802, 2728008476, 899389060, 3079402200},
		[4]uint32{2243589378, 1176367492, 779597110, 1063189626},
	},
	{
		"frontmatter", "---\ntitle: x\n---\n# Title\nSome text\there, with the quick brown fox jumping over the lazy dog again and again.",
		"# Title Some text here, with the quick brown fox jumping over the lazy dog again and again.",
		"b261ec92845486223a647e410fcd4023457b537384a03f8e9bfca5846f8fa8d9",
		[16]uint32{476937860, 609264410, 297750097, 12043449, 10442868, 425134898, 79279628, 1579590226, 5347709, 1943597, 994529357, 479923095, 30537370, 49989970, 209011820, 666238891},
		[4]uint32{476937860, 609264410, 101459919, 107031156},
	},
	{
		"short", "a b c", "a b c",
		"0e9f64031fcb2bc708b531c2a20441580425d151a38503f38592a7dd36019d3b",
		[16]uint32{2396684763, 3688467298, 4058540290, 1426657759, 2388797025, 215012162, 3269159020, 1779988455, 2812485286, 1381723398, 3895919780, 1668687240, 2318199857, 3442436638, 1170934112, 2468595268},
		[4]uint32{2396684763, 3688467298, 3974964956, 1487829882},
	},
	{
		"empty", "", "",
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		[16]uint32{4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295, 4294967295},
		[4]uint32{4294967295, 4294967295, 4294967295, 4294967295},
	},
	{
		"unicode", "Ünïcödé Straße İstanbul ΣΑΣ 日本語 テスト — 123 co-op don't", "Ünïcödé Straße İstanbul ΣΑΣ 日本語 テスト — 123 co-op don't",
		"1b3b407f7308f428bb54c6c5c7e8b5046feb56d38547819946d343b087038db1",
		[16]uint32{816238599, 447838253, 322250926, 960065165, 23251478, 94790914, 583518204, 17933741, 1391168949, 590248528, 305705363, 214872834, 35882763, 433006257, 244789334, 258096864},
		[4]uint32{816238599, 447838253, 886465539, 868700769},
	},
	{
		"two lines", "One, two three four five six!\nSeven eight nine ten eleven twelve thirteen.", "One, two three four five six! Seven eight nine ten eleven twelve thirteen.",
		"7803ba9a75dcfe3c60eadd0889c61252d68f477b301ae5eaa096948b69a01a96",
		[16]uint32{185793311, 1181857675, 1240218503, 294008733, 45901022, 505584925, 353690656, 245545169, 1896806394, 430350191, 453357238, 85732414, 506763413, 40431068, 58639529, 125423384},
		[4]uint32{185793311, 1181857675, 867568611, 1049682426},
	},
}

func TestGoldenAgainstSwiftReference(t *testing.T) {
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			d := ForDocument(tc.in)
			if got := NormalizedText(tc.in); got != tc.norm {
				t.Errorf("normalised %q, want %q", got, tc.norm)
			}
			if d.NormalizedSHA256 != tc.sha {
				t.Errorf("sha %s, want %s", d.NormalizedSHA256, tc.sha)
			}
			if d.Anchor != tc.anchor {
				t.Errorf("anchor %v, want %v", d.Anchor, tc.anchor)
			}
			got := [4]uint32{d.MinHash[0], d.MinHash[1], d.MinHash[63], d.MinHash[127]}
			if got != tc.probe {
				t.Errorf("probe %v, want %v", got, tc.probe)
			}
		})
	}
}

func TestFrontmatter(t *testing.T) {
	for in, want := range map[string]string{
		"---\na: 1\n---\nbody\n":  "body\n",
		"---\na: 1\n---":          "",
		"---\na: 1\nbody":         "---\na: 1\nbody", // unclosed: kept
		"---\na: 1\n \t--- \t\nx": "x",
		"text\n---\na\n---\nb":    "text\n---\na\n---\nb", // not leading
		"---\r\na\r\n---\r\nb":    "---\r\na\r\n---\r\nb", // CR is not trimmed, as in the reference
	} {
		if got := StripFrontmatter(in); got != want {
			t.Errorf("StripFrontmatter(%q) = %q, want %q", in, got, want)
		}
	}
	if NormalizedSHA256("# Title\nSome text here.") != NormalizedSHA256("---\ntitle: x\n---\n# Title\n\nSome   text\there.") {
		t.Error("frontmatter and whitespace must not change the hash")
	}
}

func TestBlobRoundTrip(t *testing.T) {
	m := ComputeMinHash("the quick brown fox jumps over the lazy dog and runs away")
	b := m.Blob()
	if len(b) != 512 {
		t.Fatalf("blob length %d", len(b))
	}
	back, ok := MinHashFromBlob(b)
	if !ok || back != m {
		t.Error("round trip failed")
	}
	if _, ok := MinHashFromBlob(b[:10]); ok {
		t.Error("short blob accepted")
	}
	a := m.Anchor()
	if len(AnchorBlob(a)) != 64 {
		t.Error("anchor blob length")
	}
}

func wordsText(prefix string, to int) string {
	var sb strings.Builder
	for i := range to {
		fmt.Fprintf(&sb, "%s%d ", prefix, i)
	}
	return sb.String()
}

// Two texts sharing 70% of their shingles estimate within 0.1 of the exact
// Jaccard.
func TestJaccardEstimate(t *testing.T) {
	// A: words 0..299; B: words 0..199 then different words. Shingles of the
	// shared prefix: 196 of A's 296; B has 296 too.
	a := wordsText("w", 300)
	b := wordsText("w", 200) + wordsText("x", 100)
	exact := exactJaccard(a, b)
	ma, mb := ComputeMinHash(a), ComputeMinHash(b)
	est := Jaccard(&ma, &mb)
	if d := est - exact; d > 0.1 || d < -0.1 {
		t.Errorf("estimate %.3f, exact %.3f", est, exact)
	}
	// 70% overlap case.
	c := wordsText("w", 300)
	d := wordsText("w", 252) + wordsText("y", 48)
	ex := exactJaccard(c, d)
	mc, md := ComputeMinHash(c), ComputeMinHash(d)
	if got := Jaccard(&mc, &md); got-ex > 0.1 || ex-got > 0.1 {
		t.Errorf("estimate %.3f, exact %.3f", got, ex)
	}
	if ex < 0.5 || ex > 0.8 {
		t.Errorf("test setup: exact overlap %.3f not near 0.7", ex)
	}
	if Jaccard(&mc, &mc) != 1 {
		t.Error("identical must be 1")
	}
}

func exactJaccard(a, b string) float64 {
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, x := range Shingles(s) {
			m[x] = true
		}
		return m
	}
	sa, sb := set(a), set(b)
	inter := 0
	for k := range sa {
		if sb[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(sa)+len(sb)-inter)
}

func TestSection(t *testing.T) {
	short := ForSection("Only a few words here.")
	if short.HasSimHash || short.WordCount != 5 {
		t.Errorf("short section: %+v", short)
	}
	body := wordsText("alpha", 60)
	s := ForSection(body)
	if !s.HasSimHash || s.WordCount != 60 {
		t.Fatalf("long section: %+v", s)
	}
	if s.BodySHA256 != sha256Hex(strings.TrimSpace(body)) {
		t.Error("body sha must be over the collapsed body")
	}
	if ForSection(strings.ReplaceAll(body, " ", "\n\n")).BodySHA256 != s.BodySHA256 {
		t.Error("whitespace must not change body sha")
	}
	// 39 words: no simhash; 40: simhash.
	if ForSection(wordsText("b", 39)).HasSimHash || !ForSection(wordsText("b", 40)).HasSimHash {
		t.Error("threshold must be 40 words")
	}
	// One changed word out of 300 stays within the "similar" band (<= 6);
	// unrelated text does not.
	long := wordsText("alpha", 300)
	near := ForSection(strings.Replace(long, "alpha150", "changed", 1))
	if h := Hamming(ForSection(long).SimHash, near.SimHash); h > 6 {
		t.Errorf("near-duplicate hamming %d", h)
	}
	far := ForSection(wordsText("zeta", 60))
	if h := Hamming(s.SimHash, far.SimHash); h < 10 {
		t.Errorf("unrelated hamming %d", h)
	}
	if again := ForSection(body); again != s {
		t.Error("not deterministic")
	}
}

// Frozen SimHash values: a change here changes every persisted section simhash.
func TestSimHashGolden(t *testing.T) {
	s := ForSection(wordsText("alpha", 60))
	if s.SimHash != simHashGolden {
		t.Errorf("simhash %#x, want %#x", s.SimHash, uint64(simHashGolden))
	}
}

func BenchmarkFiveThousandLineDoc(b *testing.B) {
	var sb strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&sb, "Line %d of the benchmark document, with several ordinary words to shingle.\n", i)
	}
	text := sb.String()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for range b.N {
		ForDocument(text)
	}
}
