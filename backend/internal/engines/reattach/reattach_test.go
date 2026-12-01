package reattach

import (
	"cmp"
	"errors"
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
)

const (
	repoID = "616ed7f5-d513-81e1-b848-f69e6cfe8c31"
	asOf   = int64(1_800_000_000_000)
)

func sig(base uint32) Signature {
	var s Signature
	for i := range s {
		s[i] = base + uint32(i)
	}
	return s
}

// withDiffs returns s with the first n positions changed.
func withDiffs(s Signature, n int) Signature {
	for i := range n {
		s[i] ^= 0xFFFF0000
	}
	return s
}

func uid(t *testing.T, commit, path string) string {
	t.Helper()
	p, err := core.ParseRepoPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return core.CommittedDocUID(commit, p).String()
}

func branchUID(t *testing.T, path string) string {
	t.Helper()
	p, err := core.ParseRepoPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return core.BranchOnlyDocUID(repoID, p, "c0ffee").String()
}

func provUID(t *testing.T, path string) string {
	t.Helper()
	return "p_" + uid(t, "p", path)[2:]
}

func run(t *testing.T, in *Input) Result {
	t.Helper()
	if in.RepoID == "" {
		in.RepoID = repoID
	}
	if in.AsOf == 0 {
		in.AsOf = asOf
	}
	res, err := Run(in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func one(t *testing.T, res Result) Alias {
	t.Helper()
	if len(res.Aliases) != 1 || len(res.Ties) != 0 || len(res.Orphans) != 0 {
		t.Fatalf("want exactly one alias, got %+v", res)
	}
	return res.Aliases[0]
}

func anchor(path, oid, norm string, s Signature, at int64) Anchor {
	return Anchor{Path: path, ContentOID: oid, NormalizedSHA256: norm, MinHash: s, CapturedAt: at}
}

func TestSteps(t *testing.T) {
	alias := uid(t, "old", "docs/a.md")
	target := uid(t, "new", "docs/a.md")
	other := uid(t, "new", "docs/other.md")
	a := anchor("docs/a.md", "oid-a", "norm-a", sig(100), 10)
	unrelated := LiveDoc{
		UID: other, Path: "docs/other.md", ContentOID: "oid-x", NormalizedSHA256: "norm-x",
		MinHash: sig(900), Revisions: []Revision{{
			Commit: "c9", ContentOID: "oid-x", Path: "docs/other.md",
			FirstParent: true, Reachable: true,
		}},
	}

	cases := []struct {
		name   string
		live   LiveDoc
		rename []Rename
		method Method
	}{
		{
			"exact",
			LiveDoc{UID: target, Path: "elsewhere.md", NormalizedSHA256: "norm-a", MinHash: sig(1)},
			nil,
			MethodExact,
		},
		{"path at the anchored path", LiveDoc{
			UID: target, Path: "docs/a.md", NormalizedSHA256: "edited",
			MinHash: withDiffs(sig(100), 3),
		}, nil, MethodPath},
		{"path at a rename successor chain", LiveDoc{
			UID: target, Path: "docs/c.md", NormalizedSHA256: "edited",
			MinHash: sig(100),
		}, []Rename{
			{From: "docs/b.md", To: "docs/c.md"},
			{From: "docs/a.md", To: "docs/b.md"},
			{From: "docs/c.md", To: "docs/a.md"},
		}, MethodPath},
		{"lineage", LiveDoc{
			UID: target, Path: "moved.md", NormalizedSHA256: "edited", MinHash: sig(1),
			Revisions: []Revision{{
				Commit: "c1", ContentOID: "oid-a", Path: "docs/a.md", FirstParent: true,
				Reachable: true,
			}},
		}, nil, MethodLineage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := run(t, &Input{
				Unmatched: []Unmatched{{DocID: alias, Anchors: []Anchor{a}}},
				Live:      []LiveDoc{unrelated, c.live}, Renames: c.rename,
			})
			got := one(t, res)
			want := Alias{
				RepoID: repoID, Alias: alias, Canonical: target, Reason: ReasonHistoryRewrite,
				Method: c.method, At: asOf,
			}
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestPathThreshold(t *testing.T) {
	alias := uid(t, "old", "a.md")
	a := anchor("a.md", "oid-a", "norm-a", sig(5), 1)
	for _, c := range []struct {
		diffs  int
		attach bool
	}{{0, true}, {3, true}, {4, false}, {16, false}} {
		diffs, attach := c.diffs, c.attach
		live := LiveDoc{UID: uid(t, "new", "a.md"), Path: "a.md", NormalizedSHA256: "n", MinHash: withDiffs(sig(5), diffs)}
		res := run(t, &Input{Unmatched: []Unmatched{{DocID: alias, Anchors: []Anchor{a}}}, Live: []LiveDoc{live}})
		if got := len(res.Aliases) == 1; got != attach {
			t.Errorf("%d of 16 positions differ: attached=%v, want %v (%+v)", diffs, got, attach, res)
		}
		if !attach && len(res.Orphans) != 1 {
			t.Errorf("%d differ: want an orphan, got %+v", diffs, res)
		}
	}
}

func TestLatestAnchorDrivesTheMatch(t *testing.T) {
	alias := uid(t, "old", "a.md")
	oldTarget := uid(t, "n1", "first.md")
	newTarget := uid(t, "n2", "second.md")
	res := run(t, &Input{
		Unmatched: []Unmatched{{DocID: alias, Anchors: []Anchor{
			anchor("a.md", "o2", "norm-2", sig(1), 20), anchor("a.md", "o1", "norm-1", sig(1), 10),
		}}},
		Live: []LiveDoc{
			{UID: oldTarget, Path: "first.md", NormalizedSHA256: "norm-1", MinHash: sig(50)},
			{UID: newTarget, Path: "second.md", NormalizedSHA256: "norm-2", MinHash: sig(60)},
		},
	})
	if got := one(t, res); got.Canonical != newTarget || got.Method != MethodExact {
		t.Fatalf("got %+v, want exact to %s", got, newTarget)
	}
}

func TestTies(t *testing.T) {
	alias := uid(t, "old", "a.md")
	x, y := uid(t, "nx", "x.md"), uid(t, "ny", "y.md")
	a := anchor("a.md", "oid-a", "norm-a", sig(7), 1)
	rev := []Revision{{Commit: "c", ContentOID: "oid-a", Path: "a.md", FirstParent: true, Reachable: true}}
	cases := []struct {
		name   string
		live   []LiveDoc
		rename []Rename
		method Method
	}{
		{"exact", []LiveDoc{
			{UID: y, Path: "y.md", NormalizedSHA256: "norm-a"}, {UID: x, Path: "x.md", NormalizedSHA256: "norm-a"},
		}, nil, MethodExact},
		{"path: the anchored path and a successor", []LiveDoc{
			{UID: y, Path: "y.md", NormalizedSHA256: "e", MinHash: sig(7)},
			{UID: x, Path: "a.md", NormalizedSHA256: "e", MinHash: withDiffs(sig(7), 2)},
		}, []Rename{{From: "a.md", To: "y.md"}}, MethodPath},
		{"lineage", []LiveDoc{
			{UID: y, Path: "y.md", NormalizedSHA256: "e1", Revisions: rev},
			{UID: x, Path: "x.md", NormalizedSHA256: "e2", Revisions: rev},
		}, nil, MethodLineage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := run(t, &Input{
				Unmatched: []Unmatched{{DocID: alias, Anchors: []Anchor{a}}}, Live: c.live,
				Renames: c.rename,
			})
			want := Result{
				Aliases: []Alias{}, Orphans: []Orphan{},
				Ties: []Tie{{Alias: alias, Method: c.method, Candidates: sorted(x, y)}},
			}
			if !reflect.DeepEqual(res, want) {
				t.Fatalf("got %+v, want %+v", res, want)
			}
		})
	}
}

// A tie at an earlier step is final: a unique candidate at a later step does not break it.
func TestTieStopsLaterSteps(t *testing.T) {
	alias := uid(t, "old", "a.md")
	x, y, z := uid(t, "nx", "x.md"), uid(t, "ny", "y.md"), uid(t, "nz", "a.md")
	res := run(t, &Input{
		Unmatched: []Unmatched{{DocID: alias, Anchors: []Anchor{anchor("a.md", "o", "norm-a", sig(3), 1)}}},
		Live: []LiveDoc{
			{UID: x, Path: "x.md", NormalizedSHA256: "norm-a"},
			{UID: y, Path: "y.md", NormalizedSHA256: "norm-a"},
			{UID: z, Path: "a.md", NormalizedSHA256: "e", MinHash: sig(3)},
		},
	})
	if len(res.Ties) != 1 || res.Ties[0].Method != MethodExact || len(res.Aliases) != 0 {
		t.Fatalf("got %+v, want an exact tie", res)
	}
}

func TestOrphans(t *testing.T) {
	b, a := uid(t, "o2", "b.md"), uid(t, "o1", "a.md")
	res := run(t, &Input{
		Unmatched: []Unmatched{
			{DocID: b, Anchors: []Anchor{anchor("old-b.md", "ob", "nb", sig(1), 1), anchor("b.md", "ob2", "nb2", sig(1), 2)}},
			{DocID: a, Anchors: []Anchor{anchor("a.md", "oa", "na", sig(1), 1)}},
		},
		Live: []LiveDoc{{UID: uid(t, "n", "a.md"), Path: "a.md", NormalizedSHA256: "z", MinHash: sig(99)}},
	})
	want := Result{Aliases: []Alias{}, Ties: []Tie{}, Orphans: sortedOrphans(
		Orphan{DocID: a, Path: "a.md"}, Orphan{DocID: b, Path: "b.md"})}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func TestReasons(t *testing.T) {
	path := "docs/n.md"
	target := uid(t, "new", path)
	fp := func(c, oid string) Revision {
		return Revision{Commit: c, ContentOID: oid, Path: path, FirstParent: true, Reachable: true}
	}
	side := func(c, oid string) Revision {
		return Revision{Commit: c, ContentOID: oid, Path: path, Reachable: true}
	}
	two := []Anchor{anchor(path, "v1", "n1", sig(1), 1), anchor(path, "v2", "n2", sig(1), 2)}
	cases := []struct {
		name    string
		alias   string
		anchors []Anchor
		revs    []Revision
		shallow bool
		want    Reason
	}{
		{
			"p_ is provisional_committed", provUID(t, path), two[1:],
			[]Revision{fp("c1", "v2")},
			false,
			ReasonProvisionalCommitted,
		},
		{"p_ ignores was_shallow", provUID(t, path), two[1:], nil, true, ReasonProvisionalCommitted},
		{
			"b_ merged with its own commits", branchUID(t, path), two,
			[]Revision{side("s1", "v1"), side("s2", "v2"), fp("m", "v2")},
			false, ReasonProvisionalCommitted,
		},
		{
			"b_ rebased: two anchored blobs on the first-parent line in order", branchUID(t, path), two,
			[]Revision{fp("r1", "v1"), fp("r2", "v2")},
			false, ReasonRebase,
		},
		{
			"b_ blobs on the first-parent line out of order", branchUID(t, path), two,
			[]Revision{fp("r1", "v2"), fp("r2", "v1")},
			false, ReasonSquashMerge,
		},
		{
			"b_ squashed: one revision holds the latest", branchUID(t, path), two,
			[]Revision{fp("sq", "v2")},
			false,
			ReasonSquashMerge,
		},
		{"b_ with one version", branchUID(t, path), two[1:], []Revision{fp("sq", "v2")}, false, ReasonSquashMerge},
		{
			"b_ unreachable side revisions do not count", branchUID(t, path), two,
			[]Revision{{Commit: "gone", ContentOID: "v1", Path: path}, fp("sq", "v2")},
			false, ReasonSquashMerge,
		},
		{
			"b_ with no anchored blob in history", branchUID(t, path), two,
			[]Revision{fp("x", "v3")},
			false,
			ReasonSquashMerge,
		},
		{"d_ after unshallow", uid(t, "boundary", path), two[1:], nil, true, ReasonUnshallow},
		{"d_ otherwise", uid(t, "pre-rewrite", path), two[1:], nil, false, ReasonHistoryRewrite},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := run(t, &Input{
				Facts:     Facts{WasShallow: c.shallow},
				Unmatched: []Unmatched{{DocID: c.alias, Anchors: c.anchors}},
				Live: []LiveDoc{{
					UID: target, Path: path, NormalizedSHA256: "n2", MinHash: sig(1),
					Revisions: c.revs,
				}},
			})
			if got := one(t, res); got.Reason != c.want || got.Method != MethodExact {
				t.Fatalf("got %s/%s, want %s/exact", got.Reason, got.Method, c.want)
			}
		})
	}
}

// The four entropy-small history scenarios (§15.4), as vectors from Fixtures/entropy-small/ledger-seed/*.json and
// the fixture repositories' git history. Each seed holds 20 anchors on one doc id; the distinct versions are kept
// with their first capture time (the order is what matters).
func TestFixtureShapes(t *testing.T) {
	const (
		ledger  = "LEDGER_DESIGN.md"
		trim    = "docs/trim-tuning-notes.md"
		field   = "docs/field-test-log.md"
		policy  = "docs/data-retention-policy.md"
		squash  = "b_msdidvrmnneq2kzgnitv"
		rebased = "b_cwymo7fw3z7hrc7jnk5r"
		shallow = "d_7cpjo7djecnv7inruynz"
		rewrite = "d_azgnhs2rxsmjtrmlzxev"
	)
	ledgerSig := Signature{
		44148851, 3573039, 34045318, 17021800, 14652798, 8303116, 57366792, 2342882, 32961167,
		22909383, 68046821, 189346811, 88527679, 6025389, 9267545, 8069203,
	}
	trimSig := Signature{
		31945679, 55121113, 30593404, 68833214, 87800814, 1989011, 19185313, 96146012, 26472469,
		49002056, 6784814, 406270897, 7770528, 17720934, 133549987, 29276083,
	}
	fieldSig := Signature{
		130155527, 27999436, 50475162, 26847129, 15038802, 16934552, 125407900, 120787467, 9200379,
		21947005, 7693528, 38406987, 154080791, 53022524, 5969405, 114618889,
	}
	policySig := Signature{
		169473930, 43282392, 260341280, 139555649, 114138495, 185123462, 2466611, 255124309,
		157863848, 10828470, 136776105, 134610402, 185974714, 113883418, 128240587, 62044620,
	}

	cases := []struct {
		scenario string
		alias    string
		anchors  []Anchor
		target   LiveDoc
		shallow  bool
		want     Reason
	}{
		{"squashMergeAgentBranch", squash, []Anchor{
			anchor(ledger, "bccbb631dcf807abef0cb3d56b4d2a25f5cb6867",
				"3676d99ebf88b36904a80a7c98ef62fd5a949783a0488b32cd84b0dde272a91d", Signature{}, 1780351947),
			anchor(ledger, "2819bcd123a95b851c705c778e9a8222f106feaf",
				"df2fb4e8c03be8f9909d63cbd3c967a7fc397db769ea34bcabeb8c9df696adc3", Signature{}, 1780352367),
			anchor(ledger, "8fe1e09057f22a446c4fdfee635fb160a3133270",
				"3bf1c34cb54b19f571dbc6cf669a54072e365f4e69b694237ba07be2f2f98938", ledgerSig, 1780352787),
		}, LiveDoc{
			UID: uid(t, "3824986a64944bd5ccde63eade9471aede7daebb", ledger), Path: ledger,
			ContentOID:       "8fe1e09057f22a446c4fdfee635fb160a3133270",
			NormalizedSHA256: "3bf1c34cb54b19f571dbc6cf669a54072e365f4e69b694237ba07be2f2f98938", MinHash: ledgerSig,
			OriginCommit: "3824986a64944bd5ccde63eade9471aede7daebb",
			Revisions: []Revision{{
				Commit:     "3824986a64944bd5ccde63eade9471aede7daebb",
				ContentOID: "8fe1e09057f22a446c4fdfee635fb160a3133270", Path: ledger, FirstParent: true,
				Reachable: true,
			}},
		}, false, ReasonSquashMerge},
		{"rebaseAgentBranch", rebased, []Anchor{
			anchor(trim, "cf6913e6bc5a8b0051688d5cb226f557961904ed",
				"a548d7de8312c103eb72f5857e8ce0ee7dc64779a447c22e3bc5f650e4e534d1", Signature{}, 1783196635),
			anchor(trim, "1a0494b2661f8dba8cf943f010e1c62ada1bb868",
				"b6f9c0f3d8ec4b947710a745dd90474e55dd9bac72fe27e92423f4772ce4797b", trimSig, 1783197235),
		}, LiveDoc{
			UID: uid(t, "ae095b6993fea46f682dd492dfb1ad3c0d1d266b", trim), Path: trim,
			ContentOID:       "1a0494b2661f8dba8cf943f010e1c62ada1bb868",
			NormalizedSHA256: "b6f9c0f3d8ec4b947710a745dd90474e55dd9bac72fe27e92423f4772ce4797b", MinHash: trimSig,
			OriginCommit: "ae095b6993fea46f682dd492dfb1ad3c0d1d266b",
			Revisions: []Revision{
				{
					Commit: "ae095b6993fea46f682dd492dfb1ad3c0d1d266b", ContentOID: "cf6913e6bc5a8b0051688d5cb226f557961904ed",
					Path: trim, FirstParent: true, Reachable: true,
				},
				{
					Commit: "188127eef4025ee63ce5bcce75569dd5ea7595b1", ContentOID: "1a0494b2661f8dba8cf943f010e1c62ada1bb868",
					Path: trim, FirstParent: true, Reachable: true,
				},
			},
		}, false, ReasonRebase},
		{"shallowThenUnshallow", shallow, []Anchor{
			anchor(field, "e835a7ffb062c727b89501c7ed6e0747e4d77baf",
				"f9c0f9634b1ea6dcb8ca50f5e3f2420e2544c477e257110e39237bf69814e08a", fieldSig, 1792692504),
		}, LiveDoc{
			UID: "d_3qpcuqqurk6flfdmc5j3", Path: field, ContentOID: "e835a7ffb062c727b89501c7ed6e0747e4d77baf",
			NormalizedSHA256: "f9c0f9634b1ea6dcb8ca50f5e3f2420e2544c477e257110e39237bf69814e08a", MinHash: fieldSig,
			OriginCommit: "a3cf11fae2ed6af18fd94acc316b83c2e55a0a09",
			Revisions: []Revision{{
				Commit:     "a3cf11fae2ed6af18fd94acc316b83c2e55a0a09",
				ContentOID: "e835a7ffb062c727b89501c7ed6e0747e4d77baf", Path: field, FirstParent: true,
				Reachable: true,
			}},
		}, true, ReasonUnshallow},
		{"filterRepoRewrite", rewrite, []Anchor{
			anchor(policy, "d8ec19570b5d9b55d845d3336cff241484a850b7",
				"3c771aa10d3dd1916ecf1acea280e04be9a1d6f067a4a9e47fefd086fe8ecde6", policySig, 1792692504),
		}, LiveDoc{
			UID: uid(t, "385982ee44e7b3589f4b327c4f6ee90a53658942", policy), Path: policy,
			ContentOID:       "d8ec19570b5d9b55d845d3336cff241484a850b7",
			NormalizedSHA256: "3c771aa10d3dd1916ecf1acea280e04be9a1d6f067a4a9e47fefd086fe8ecde6", MinHash: policySig,
			OriginCommit: "385982ee44e7b3589f4b327c4f6ee90a53658942",
			Revisions: []Revision{{
				Commit:     "385982ee44e7b3589f4b327c4f6ee90a53658942",
				ContentOID: "d8ec19570b5d9b55d845d3336cff241484a850b7", Path: policy, FirstParent: true,
				Reachable: true,
			}},
		}, false, ReasonHistoryRewrite},
	}
	for _, c := range cases {
		t.Run(c.scenario, func(t *testing.T) {
			res := run(t, &Input{
				Facts:     Facts{WasShallow: c.shallow},
				Unmatched: []Unmatched{{DocID: c.alias, Anchors: c.anchors}}, Live: []LiveDoc{c.target},
			})
			want := Alias{
				RepoID: repoID, Alias: c.alias, Canonical: c.target.UID, Reason: c.want,
				Method: MethodExact, At: asOf,
			}
			if got := one(t, res); got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestDeterministic(t *testing.T) {
	ids := []string{uid(t, "1", "a.md"), uid(t, "2", "b.md"), uid(t, "3", "c.md"), uid(t, "4", "d.md")}
	in := Input{
		Unmatched: []Unmatched{
			{DocID: ids[0], Anchors: []Anchor{anchor("a.md", "oa", "na", sig(1), 3), anchor("a.md", "oa0", "na0", sig(1), 1)}},
			{DocID: ids[1], Anchors: []Anchor{anchor("b.md", "ob", "nb", sig(2), 1)}},
			{DocID: ids[2], Anchors: []Anchor{anchor("c.md", "oc", "nc", sig(3), 1)}},
			{DocID: ids[3], Anchors: []Anchor{anchor("gone.md", "od", "nd", sig(4), 1)}},
		},
		Live: []LiveDoc{
			{UID: uid(t, "n1", "a.md"), Path: "a.md", NormalizedSHA256: "na"},
			{UID: uid(t, "n2", "b.md"), Path: "b2.md", NormalizedSHA256: "e", MinHash: sig(2)},
			{UID: uid(t, "n3", "x.md"), Path: "x.md", NormalizedSHA256: "e3", Revisions: []Revision{{ContentOID: "oc"}}},
			{UID: uid(t, "n4", "y.md"), Path: "y.md", NormalizedSHA256: "e4", Revisions: []Revision{{ContentOID: "oc"}}},
		},
		Renames: []Rename{{From: "b.md", To: "b2.md"}},
	}
	first := run(t, &in)
	if len(first.Aliases) != 2 || len(first.Ties) != 1 || len(first.Orphans) != 1 {
		t.Fatalf("unexpected result %+v", first)
	}
	for i := range 20 {
		shuffled := in
		shuffled.Unmatched = rotate(in.Unmatched, i)
		shuffled.Live = rotate(in.Live, i+1)
		if i%2 == 1 {
			slices.Reverse(shuffled.Unmatched)
			slices.Reverse(shuffled.Live)
		}
		for j := range shuffled.Unmatched {
			shuffled.Unmatched[j].Anchors = rotate(shuffled.Unmatched[j].Anchors, i)
		}
		if got := run(t, &shuffled); !reflect.DeepEqual(got, first) {
			t.Fatalf("order %d: got %+v, want %+v", i, got, first)
		}
	}
	if !slices.IsSortedFunc(first.Aliases, func(a, b Alias) int { return cmp.Compare(a.Alias, b.Alias) }) {
		t.Fatalf("aliases not sorted: %+v", first.Aliases)
	}
}

func TestInvalidInput(t *testing.T) {
	ok := uid(t, "1", "a.md")
	a := []Anchor{anchor("a.md", "o", "n", sig(1), 1)}
	cases := map[string]Input{
		"malformed id":     {Unmatched: []Unmatched{{DocID: "x_nothing", Anchors: a}}},
		"no anchors":       {Unmatched: []Unmatched{{DocID: ok}}},
		"listed twice":     {Unmatched: []Unmatched{{DocID: ok, Anchors: a}, {DocID: ok, Anchors: a}}},
		"same capture":     {Unmatched: []Unmatched{{DocID: ok, Anchors: append(slices.Clone(a), a...)}}},
		"live malformed":   {Live: []LiveDoc{{UID: "nope"}}},
		"live twice":       {Live: []LiveDoc{{UID: ok}, {UID: ok}}},
		"empty path":       {Unmatched: []Unmatched{{DocID: ok, Anchors: []Anchor{anchor("", "o", "n", sig(1), 1)}}}},
		"empty oid":        {Unmatched: []Unmatched{{DocID: ok, Anchors: []Anchor{anchor("a.md", "", "n", sig(1), 1)}}}},
		"empty sha":        {Unmatched: []Unmatched{{DocID: ok, Anchors: []Anchor{anchor("a.md", "o", "", sig(1), 1)}}}},
		"unmatched + live": {Unmatched: []Unmatched{{DocID: ok, Anchors: a}}, Live: []LiveDoc{{UID: ok}}},
	}
	for name, in := range cases {
		if _, err := Run(&in); !errors.Is(err, ErrInput) {
			t.Errorf("%s: err = %v, want ErrInput", name, err)
		}
	}
}

// Missing evidence on the live side ("" hashes, an all-zero signature) never produces an alias.
func TestMissingEvidenceNeverAttaches(t *testing.T) {
	alias := uid(t, "old", "a.md")
	a := anchor("a.md", "oa", "na", sig(1), 1)
	cases := map[string]LiveDoc{
		"empty sha":      {UID: uid(t, "n1", "z.md"), Path: "z.md", Revisions: nil},
		"zero signature": {UID: uid(t, "n2", "a.md"), Path: "a.md", NormalizedSHA256: "other"},
		"empty rev oid":  {UID: uid(t, "n3", "y.md"), Path: "y.md", NormalizedSHA256: "other", Revisions: []Revision{{Commit: "c"}}},
	}
	for name, live := range cases {
		res := run(t, &Input{Unmatched: []Unmatched{{DocID: alias, Anchors: []Anchor{a}}}, Live: []LiveDoc{live}})
		if len(res.Aliases) != 0 || len(res.Orphans) != 1 {
			t.Errorf("%s: want an orphan, got %+v", name, res)
		}
	}
	// two all-zero signatures are not J = 1.0
	var zero Signature
	if similar(&zero, &zero) {
		t.Error("two all-zero signatures must not be similar")
	}
}

func TestEmptyInput(t *testing.T) {
	res := run(t, &Input{})
	if !reflect.DeepEqual(res, Result{Aliases: []Alias{}, Ties: []Tie{}, Orphans: []Orphan{}}) {
		t.Fatalf("got %+v", res)
	}
}

func rotate[T any](s []T, n int) []T {
	if len(s) == 0 {
		return nil
	}
	n %= len(s)
	return append(slices.Clone(s[n:]), s[:n]...)
}

func sorted(s ...string) []string {
	slices.Sort(s)
	return s
}

func sortedOrphans(o ...Orphan) []Orphan {
	slices.SortFunc(o, func(a, b Orphan) int { return cmp.Compare(a.DocID, b.DocID) })
	return o
}
