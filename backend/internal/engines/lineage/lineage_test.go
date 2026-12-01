package lineage

import (
	"fmt"
	"reflect"
	"testing"

	"plumb.app/backend/internal/core/agentkind"
)

// mh builds a 128-value signature equal to base in the first n positions.
func mh(seed uint32, equalToBase int) []uint32 {
	out := make([]uint32, minHashLen)
	for i := range out {
		v := uint32(i)
		if i < equalToBase {
			out[i] = v + 1
		} else {
			out[i] = seed*1000003 + v + 1000
		}
	}
	return out
}

// lcg is a tiny deterministic generator for test data.
type lcg uint64

func (g *lcg) Intn(n int) int {
	*g = *g*6364136223846793005 + 1442695040888963407
	return int((uint64(*g) >> 33) % uint64(n)) //nolint:gosec // n > 0 and small
}

// Seed returns a small non-negative signature seed.
func (g *lcg) Seed() uint32 {
	*g = *g*6364136223846793005 + 1442695040888963407
	return uint32((uint64(*g) >> 40) & 0xffffff)
}

func (g *lcg) Shuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		swap(i, g.Intn(i+1))
	}
}

type sigs map[string]Signal

func (s sigs) lookup(b string) (Signal, bool) { v, ok := s[b]; return v, ok }

func add(path, blob string) Change { return Change{Status: Added, Path: path, Blob: blob} }
func del(path, blob string) Change { return Change{Status: Deleted, Path: path, OldBlob: blob} }

func commit(oid, email string, ch ...Change) Commit {
	return Commit{OID: oid, AuthorEmail: email, Time: 1, Changes: ch}
}

func TestDetect(t *testing.T) {
	// 80% rewritten: 26 of 128 positions equal => J 0.203, below 0.30, but the H1 is the same.
	rewriteSigs := sigs{
		"old": {MinHash: mh(1, 26), H1: "CAN decoder"},
		"new": {MinHash: mh(2, 26), H1: "CAN decoder"},
	}
	// 50 of 128 equal: J 0.39.
	jSigs := sigs{
		"old": {MinHash: mh(1, 50), H1: "Old title"},
		"new": {MinHash: mh(2, 50), H1: "Other title"},
	}
	unrelated := sigs{
		"old": {MinHash: mh(1, 10), H1: "A"},
		"new": {MinHash: mh(2, 10), H1: "B"},
	}
	cases := []struct {
		name    string
		commits []Commit
		mode    Mode
		sigs    sigs
		want    []Link
		copies  []Copy
	}{
		{
			name:    "renameRewrite same commit same H1",
			commits: []Commit{commit("c1", "a@x", del("docs/can.md", "old"), add("docs/can-decoder.md", "new"))},
			sigs:    rewriteSigs,
			want: []Link{{
				From: Side{"docs/can.md", "old"}, To: Side{"docs/can-decoder.md", "new"}, Commit: "c1",
				Via: LineageHeuristic, Similarity: 26.0 / 128, Reason: ReasonSameH1,
			}},
		},
		{
			name:    "minhash J above threshold",
			commits: []Commit{commit("c1", "a@x", del("a.md", "old"), add("b.md", "new"))},
			sigs:    jSigs,
			want: []Link{{
				From: Side{"a.md", "old"}, To: Side{"b.md", "new"}, Commit: "c1",
				Via: LineageHeuristic, Similarity: 50.0 / 128, Reason: ReasonMinHash,
			}},
		},
		{
			name:    "minhash exactly 39 of 128 pairs, 38 does not",
			commits: []Commit{commit("c1", "a@x", del("a.md", "o1"), add("b.md", "n1"), del("c.md", "o2"), add("d.md", "n2"))},
			sigs: sigs{
				"o1": {MinHash: mh(1, 39)}, "n1": {MinHash: mh(2, 39)},
				"o2": {MinHash: mh(3, 38)}, "n2": {MinHash: mh(4, 38)},
			},
			want: []Link{{
				From: Side{"a.md", "o1"}, To: Side{"b.md", "n1"}, Commit: "c1",
				Via: LineageHeuristic, Similarity: 39.0 / 128, Reason: ReasonMinHash,
			}},
		},
		{
			name:    "unrelated content not paired",
			commits: []Commit{commit("c1", "a@x", del("a.md", "old"), add("b.md", "new"))},
			sigs:    unrelated,
		},
		{
			name: "three commit window pairs",
			commits: []Commit{
				commit("c1", "a@x", del("a.md", "old")),
				commit("c2", "a@x"),
				commit("c3", "a@x", add("b.md", "new")),
			},
			sigs: jSigs,
			want: []Link{{
				From: Side{"a.md", "old"}, To: Side{"b.md", "new"}, Commit: "c3",
				Via: LineageHeuristic, Similarity: 50.0 / 128, Reason: ReasonMinHash,
			}},
		},
		{
			name: "fourth commit is outside the window",
			commits: []Commit{
				commit("c1", "a@x", del("a.md", "old")),
				commit("c2", "a@x"),
				commit("c3", "a@x"),
				commit("c4", "a@x", add("b.md", "new")),
			},
			sigs: jSigs,
		},
		{
			name: "different authors in window not paired",
			commits: []Commit{
				commit("c1", "a@x", del("a.md", "old")),
				commit("c2", "b@x", add("b.md", "new")),
			},
			sigs: jSigs,
		},
		{
			name: "a stranger in the middle breaks the window",
			commits: []Commit{
				commit("c1", "a@x", del("a.md", "old")),
				commit("c2", "b@x"),
				commit("c3", "a@x", add("b.md", "new")),
			},
			sigs: jSigs,
		},
		{
			name: "same agent kind with different emails pairs",
			commits: []Commit{
				{OID: "c1", AuthorEmail: "a@x", Agent: agentkind.Codex, Changes: []Change{del("a.md", "old")}},
				{OID: "c2", AuthorEmail: "b@x", Agent: agentkind.Codex, Changes: []Change{add("b.md", "new")}},
			},
			sigs: jSigs,
			want: []Link{{
				From: Side{"a.md", "old"}, To: Side{"b.md", "new"}, Commit: "c2",
				Via: LineageHeuristic, Similarity: 50.0 / 128, Reason: ReasonMinHash,
			}},
		},
		{
			name: "unknown agent kind is not evidence",
			commits: []Commit{
				{OID: "c1", AuthorEmail: "a@x", Agent: agentkind.Unknown, Changes: []Change{del("a.md", "old")}},
				{OID: "c2", AuthorEmail: "b@x", Agent: agentkind.Unknown, Changes: []Change{add("b.md", "new")}},
			},
			sigs: jSigs,
		},
		{
			name:    "stem with -v2",
			commits: []Commit{commit("c1", "a@x", del("docs/arch.md", "old"), add("docs/arch-v2.md", "new"))},
			sigs:    unrelated,
			want: []Link{{
				From: Side{"docs/arch.md", "old"}, To: Side{"docs/arch-v2.md", "new"}, Commit: "c1",
				Via: LineageHeuristic, Similarity: 10.0 / 128, Reason: ReasonStem,
			}},
		},
		{
			name:    "stem with -final-v2 against bare name",
			commits: []Commit{commit("c1", "a@x", del("docs/arch.md", "x"), add("docs/arch-final-v2.md", "y"))},
			want: []Link{{
				From: Side{"docs/arch.md", "x"}, To: Side{"docs/arch-final-v2.md", "y"}, Commit: "c1",
				Via: LineageHeuristic, Reason: ReasonStem,
			}},
		},
		{
			name:    "version siblings are not paired",
			commits: []Commit{commit("c1", "a@x", del("docs/arch-v2.md", "x"), add("docs/arch-v3.md", "y"))},
		},
		{
			name:    "final and draft siblings are not paired",
			commits: []Commit{commit("c1", "a@x", del("docs/arch-final.md", "x"), add("docs/arch-draft.md", "y"))},
		},
		{
			name:    "stem in different directories not paired",
			commits: []Commit{commit("c1", "a@x", del("docs/arch.md", "x"), add("other/arch-final.md", "y"))},
		},
		{
			name:    "different stems not paired",
			commits: []Commit{commit("c1", "a@x", del("docs/arch.md", "x"), add("docs/design-final.md", "y"))},
		},
		{
			name: "git rename is git_rename",
			commits: []Commit{commit("c1", "a@x",
				Change{Status: Renamed, Path: "b.md", OldPath: "a.md", Blob: "n", OldBlob: "o", Similarity: 85})},
			want: []Link{{
				From: Side{"a.md", "o"}, To: Side{"b.md", "n"}, Commit: "c1",
				Via: GitRename, Similarity: 0.85, Reason: ReasonRenamed,
			}},
		},
		{
			name: "copy is derived, not lineage",
			commits: []Commit{commit("c1", "a@x",
				Change{Status: Copied, Path: "b.md", OldPath: "a.md", Blob: "n", OldBlob: "o", Similarity: 90})},
			copies: []Copy{{From: Side{"a.md", "o"}, To: Side{"b.md", "n"}, Commit: "c1"}},
		},
		{
			name: "copied target is never a heuristic candidate",
			commits: []Commit{commit("c1", "a@x", del("a.md", "old"),
				Change{Status: Copied, Path: "b.md", OldPath: "z.md", Blob: "new", OldBlob: "z"})},
			sigs:   jSigs,
			copies: []Copy{{From: Side{"z.md", "z"}, To: Side{"b.md", "new"}, Commit: "c1"}},
		},
		{
			name:    "partial clone pairs equal oid only",
			mode:    PartialClone,
			commits: []Commit{commit("c1", "a@x", del("a.md", "same"), add("b.md", "same"), del("c.md", "p"), add("d.md", "q"))},
			sigs:    jSigs, // ignored in partial mode
			want: []Link{{
				From: Side{"a.md", "same"}, To: Side{"b.md", "same"}, Commit: "c1",
				Via: GitRename, Similarity: 1, Reason: ReasonRenamed,
			}},
		},
		{
			name:    "partial clone does not use stems",
			mode:    PartialClone,
			commits: []Commit{commit("c1", "a@x", del("a.md", "x"), add("a-v2.md", "y"))},
		},
		{
			name:    "case-only rename pairs by oid",
			commits: []Commit{commit("c1", "a@x", del("docs/readme.md", "same"), add("docs/README.md", "same"))},
			want: []Link{{
				From: Side{"docs/readme.md", "same"}, To: Side{"docs/README.md", "same"}, Commit: "c1",
				Via: GitRename, Similarity: 1, Reason: ReasonRenamed,
			}},
		},
		{
			name: "case-only rename across two commits by different authors still pairs by window rule only",
			commits: []Commit{
				commit("c1", "a@x", del("readme.md", "same")),
				commit("c2", "b@x", add("README.md", "same")),
			},
		},
		{
			name:    "one to one, best J first",
			commits: []Commit{commit("c1", "a@x", del("a.md", "o1"), del("b.md", "o2"), add("x.md", "n1"))},
			sigs: sigs{
				"o1": {MinHash: mh(1, 45)}, "o2": {MinHash: mh(1, 90)}, "n1": {MinHash: mh(2, 90)},
			},
			want: []Link{{
				From: Side{"b.md", "o2"}, To: Side{"x.md", "n1"}, Commit: "c1",
				Via: LineageHeuristic, Similarity: 90.0 / 128, Reason: ReasonMinHash,
			}},
		},
		{
			name:    "ties break by path order",
			commits: []Commit{commit("c1", "a@x", del("b.md", "o2"), del("a.md", "o1"), add("x.md", "n1"))},
			sigs: sigs{
				"o1": {MinHash: mh(1, 60)}, "o2": {MinHash: mh(1, 60)}, "n1": {MinHash: mh(2, 60)},
			},
			want: []Link{{
				From: Side{"a.md", "o1"}, To: Side{"x.md", "n1"}, Commit: "c1",
				Via: LineageHeuristic, Similarity: 60.0 / 128, Reason: ReasonMinHash,
			}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var sg Signals
			if c.sigs != nil {
				sg = c.sigs.lookup
			}
			got := Detect(c.commits, c.mode, sg)
			if !reflect.DeepEqual(got.Links, c.want) {
				t.Errorf("links:\n got  %+v\n want %+v", got.Links, c.want)
			}
			if !reflect.DeepEqual(got.Copies, c.copies) {
				t.Errorf("copies:\n got  %+v\n want %+v", got.Copies, c.copies)
			}
		})
	}
}

func TestStemOf(t *testing.T) {
	cases := []struct{ in, dir, stem string }{
		{"docs/Architecture-FINAL-v2.md", "docs", "architecture"},
		{"a/notes (2).md", "a", "notes"},
		{"notes-2024-05-01.md", ".", "notes"},
		{"report_20240501.md", ".", "report"},
		{"x/design-doc.md", "x", "design-doc"},
		{"v2.md", ".", ""},
	}
	for _, c := range cases {
		dir, stem := stemOf(c.in)
		if dir != c.dir || stem != c.stem {
			t.Errorf("stemOf(%q) = (%q, %q), want (%q, %q)", c.in, dir, stem, c.dir, c.stem)
		}
	}
}

func newLCG(seed uint64) *lcg { g := lcg(seed); return &g }

func buildMixed(n int, rng *lcg) ([]Commit, sigs) {
	sg := sigs{}
	var commits []Commit
	for i := range n {
		var ch []Change
		for k := range 10 {
			ob, nb := fmt.Sprintf("o%d_%d", i, k), fmt.Sprintf("n%d_%d", i, k)
			eq := rng.Intn(100)
			sg[ob] = Signal{MinHash: mh(rng.Seed(), eq), H1: fmt.Sprintf("t%d", rng.Intn(50))}
			sg[nb] = Signal{MinHash: mh(rng.Seed()+7, eq), H1: fmt.Sprintf("t%d", rng.Intn(50))}
			ch = append(ch, del(fmt.Sprintf("d%d/old%d.md", i%7, k), ob), add(fmt.Sprintf("d%d/new%d.md", i%7, k), nb))
		}
		ch = append(ch, Change{Status: Renamed, Path: fmt.Sprintf("r%d.md", i), OldPath: fmt.Sprintf("q%d.md", i), Similarity: 90})
		commits = append(commits, Commit{OID: fmt.Sprintf("c%04d", i), AuthorEmail: fmt.Sprintf("u%d@x", i/5), Changes: ch})
	}
	return commits, sg
}

func TestShuffledInputIsByteIdentical(t *testing.T) {
	rng := newLCG(7)
	commits, sg := buildMixed(40, rng)
	want := fmt.Sprintf("%+v", Detect(commits, Normal, sg.lookup))
	for round := range 5 {
		shuffled := make([]Commit, len(commits))
		for i, c := range commits {
			c.Changes = append([]Change(nil), c.Changes...)
			rng.Shuffle(len(c.Changes), func(a, b int) { c.Changes[a], c.Changes[b] = c.Changes[b], c.Changes[a] })
			shuffled[i] = c
		}
		if got := fmt.Sprintf("%+v", Detect(shuffled, Normal, sg.lookup)); got != want {
			t.Fatalf("round %d: output differs after shuffling changes within commits", round)
		}
	}
	if len(Detect(commits, Normal, sg.lookup).Links) == 0 {
		t.Fatal("test input produced no links")
	}
}

func TestPartialModeIgnoresSignals(t *testing.T) {
	rng := newLCG(3)
	commits, sg := buildMixed(5, rng)
	a := Detect(commits, PartialClone, sg.lookup)
	b := Detect(commits, PartialClone, nil)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("partial-clone result depends on signals")
	}
}

func BenchmarkDetect10kChanges(b *testing.B) {
	commits, sg := buildMixed(450, newLCG(1)) // 450 x 21 ~ 9.5k changes
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		Detect(commits, Normal, sg.lookup)
	}
}
