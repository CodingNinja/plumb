package docid

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/engines/lineage"
)

// ---- builders ----

func add(p, b string) Change { return Change{Status: lineage.Added, Path: p, Blob: b} }
func mod(p, b string) Change { return Change{Status: lineage.Modified, Path: p, Blob: b} }
func del(p, b string) Change {
	return Change{Status: lineage.Deleted, Path: p, OldBlob: b}
}

func ren(from, fromBlob, to, toBlob string, sim int) Change {
	return Change{
		Status: lineage.Renamed, Path: to, Blob: toBlob, OldPath: from, OldBlob: fromBlob, Similarity: sim,
	}
}

func cpy(from, fromBlob, to, toBlob string) Change {
	return Change{Status: lineage.Copied, Path: to, Blob: toBlob, OldPath: from, OldBlob: fromBlob}
}

func oid(i int) string { return fmt.Sprintf("%040x", i+1) }

// chainOf builds a first-parent chain: commit i has oid oids[i] and the changes changes[i].
func chainOf(oids []string, changes ...[]Change) []Commit {
	out := make([]Commit, 0, len(changes))
	prev := ""
	for i, ch := range changes {
		c := Commit{OID: oids[i], AuthorTime: int64(1_700_000_000 + i*60), CommitterTime: int64(1_700_000_000 + i*60), Changes: ch}
		if prev != "" {
			c.Parents = []string{prev}
		}
		prev = c.OID
		out = append(out, c)
	}
	return out
}

func oids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = oid(i)
	}
	return out
}

func seq(changes ...[]Change) []Commit { return chainOf(oids(len(changes)), changes...) }

func cs(c ...Change) []Change { return c }

func dUID(t *testing.T, commit, p string) core.DocUID {
	t.Helper()
	return core.CommittedDocUID(commit, mustPath(t, p))
}

func mustPath(t *testing.T, p string) core.RepoPath {
	t.Helper()
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		t.Fatal(err)
	}
	return rp
}

func build(t *testing.T, in *Input) Result {
	t.Helper()
	r, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return r
}

func member(t *testing.T, ms []Member, p string) Member {
	t.Helper()
	for _, m := range ms {
		if m.Path == p && m.Present {
			return m
		}
	}
	t.Fatalf("no present member at %s in %+v", p, ms)
	return Member{}
}

func snap(t *testing.T, r *Result, key string) []Member {
	t.Helper()
	for _, s := range r.Snapshots {
		if s.Key == key {
			return s.Members
		}
	}
	t.Fatalf("no snapshot %q", key)
	return nil
}

func revKinds(r *Result) []string {
	out := make([]string, 0, len(r.Revisions))
	for i := range r.Revisions {
		out = append(out, string(r.Revisions[i].Change)+" "+r.Revisions[i].Path)
	}
	return out
}

func eq[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", what, got, want)
	}
}

// ---- default chain ----

func TestLinearAddModifyDelete(t *testing.T) {
	c := seq(cs(add("a.md", "b1")), cs(mod("a.md", "b2")), cs(del("a.md", "b2")))
	r := build(t, &Input{RepoID: "r", Chain: c})
	uid := dUID(t, oid(0), "a.md")
	eq(t, "documents", r.Documents, []Document{{
		UID: uid, OriginCommit: oid(0), OriginPath: "a.md", Basis: BasisGit, CreatedTime: c[0].AuthorTime,
	}})
	eq(t, "revisions", r.Revisions, []Revision{
		{UID: uid, Commit: oid(0), Path: "a.md", Change: Added, Blob: "b1"},
		{UID: uid, Commit: oid(1), Path: "a.md", Change: Modified, Blob: "b2", PrevBlob: "b1"},
		{UID: uid, Commit: oid(2), Path: "a.md", Change: Deleted, PrevBlob: "b2"},
	})
	eq(t, "paths", r.Paths, []DocPath{{UID: uid, Path: "a.md", FromCommit: oid(0), ToCommit: oid(2), Via: ViaAdd}})
	eq(t, "default", len(r.Default), 0)
}

func TestCreatedAgentAndLines(t *testing.T) {
	c := seq(cs(Change{Status: lineage.Added, Path: "a.md", Blob: "b1", LinesAdded: 7, LinesKnown: true}))
	c[0].Agent = agentkind.ClaudeCode
	r := build(t, &Input{Chain: c})
	eq(t, "agent", r.Documents[0].CreatedAgent, agentkind.ClaudeCode)
	eq(t, "lines", [3]any{r.Revisions[0].LinesAdded, r.Revisions[0].LinesDeleted, r.Revisions[0].LinesKnown}, [3]any{7, 0, true})
}

func TestRenameKeepsTheID(t *testing.T) {
	r := build(t, &Input{Chain: seq(cs(add("a.md", "b1")), cs(ren("a.md", "b1", "docs/b.md", "b2", 90)))})
	uid := dUID(t, oid(0), "a.md")
	eq(t, "default", r.Default, []Member{{
		UID: uid, Path: "docs/b.md", Blob: "b2", Present: true, Status: StatusClean, Diverges: Same, LastChanged: oid(1),
	}})
	eq(t, "paths", r.Paths, []DocPath{
		{UID: uid, Path: "a.md", FromCommit: oid(0), ToCommit: oid(1), Via: ViaAdd},
		{UID: uid, Path: "docs/b.md", FromCommit: oid(1), Via: ViaGitRename, Similarity: 0.9},
	})
	eq(t, "renamed", r.Revisions[1], Revision{
		UID: uid, Commit: oid(1), Path: "docs/b.md", OldPath: "a.md", Change: Renamed, Blob: "b2", PrevBlob: "b1",
	})
}

func TestHeuristicLineage(t *testing.T) {
	heur := func(commit string) lineage.Result {
		return lineage.Result{Links: []lineage.Link{{
			From:   lineage.Side{Path: "docs/sensor-calibration.md", Blob: "b1"},
			To:     lineage.Side{Path: "docs/calibration-guide.md", Blob: "b2"},
			Commit: commit, Via: lineage.LineageHeuristic, Similarity: 0.42, Reason: lineage.ReasonMinHash,
		}}}
	}
	t.Run("delete then add", func(t *testing.T) {
		r := build(t, &Input{
			Chain: seq(cs(add("docs/sensor-calibration.md", "b1")), cs(del("docs/sensor-calibration.md", "b1")),
				cs(add("docs/calibration-guide.md", "b2"))),
			Lineage: heur(oid(2)),
		})
		uid := dUID(t, oid(0), "docs/sensor-calibration.md")
		eq(t, "default uid", member(t, r.Default, "docs/calibration-guide.md").UID, uid)
		eq(t, "basis", r.Documents[0].Basis, BasisHeuristic)
		eq(t, "one doc", len(r.Documents), 1)
		eq(t, "revisions", revKinds(&r), []string{"added docs/sensor-calibration.md", "deleted docs/sensor-calibration.md", "renamed docs/calibration-guide.md"})
		eq(t, "heuristic path", r.Paths[1], DocPath{
			UID: uid, Path: "docs/calibration-guide.md", FromCommit: oid(2), Via: ViaLineageHeuristic, Similarity: 0.42,
		})
	})
	t.Run("add then delete", func(t *testing.T) {
		r := build(t, &Input{
			Chain: seq(cs(add("docs/sensor-calibration.md", "b1")), cs(add("docs/calibration-guide.md", "b2")),
				cs(del("docs/sensor-calibration.md", "b1"))),
			Lineage: heur(oid(2)),
		})
		uid := dUID(t, oid(0), "docs/sensor-calibration.md")
		eq(t, "default", len(r.Default), 1)
		eq(t, "default uid", member(t, r.Default, "docs/calibration-guide.md").UID, uid)
		eq(t, "revisions", revKinds(&r), []string{"added docs/sensor-calibration.md", "renamed docs/calibration-guide.md"})
		eq(t, "old path closed at the delete", r.Paths[0].ToCommit, oid(2))
	})
}

func TestCopyIsANewDocDerivedFromTheSource(t *testing.T) {
	src := dUID(t, oid(0), "a.md")
	t.Run("C change", func(t *testing.T) {
		r := build(t, &Input{Chain: seq(cs(add("a.md", "b1")), cs(cpy("a.md", "b1", "b.md", "b1")))})
		eq(t, "derived", r.Derived, []Derived{{Doc: dUID(t, oid(1), "b.md"), From: src, Commit: oid(1)}})
		eq(t, "two docs", len(r.Documents), 2)
	})
	t.Run("lineage copy", func(t *testing.T) {
		r := build(t, &Input{
			Chain: seq(cs(add("a.md", "b1")), cs(add("b.md", "b1"))),
			Lineage: lineage.Result{Copies: []lineage.Copy{{
				From: lineage.Side{Path: "a.md", Blob: "b1"}, To: lineage.Side{Path: "b.md", Blob: "b1"}, Commit: oid(1),
			}}},
		})
		eq(t, "derived", r.Derived, []Derived{{Doc: dUID(t, oid(1), "b.md"), From: src, Commit: oid(1)}})
	})
}

func TestRestore(t *testing.T) {
	uid := dUID(t, oid(0), "a.md")
	t.Run("an earlier blob restores", func(t *testing.T) {
		r := build(t, &Input{Chain: seq(cs(add("a.md", "b1")), cs(mod("a.md", "b2")), cs(del("a.md", "b2")),
			cs(add("a.md", "b1")))})
		eq(t, "uid", member(t, r.Default, "a.md").UID, uid)
		eq(t, "revisions", revKinds(&r), []string{"added a.md", "modified a.md", "deleted a.md", "restored a.md"})
		eq(t, "prev blob", r.Revisions[3].PrevBlob, "b2")
		eq(t, "path rows", len(r.Paths), 2)
	})
	t.Run("a new blob is a new doc", func(t *testing.T) {
		r := build(t, &Input{Chain: seq(cs(add("a.md", "b1")), cs(del("a.md", "b1")), cs(add("a.md", "b9")))})
		eq(t, "uid", member(t, r.Default, "a.md").UID, dUID(t, oid(2), "a.md"))
		eq(t, "revisions", revKinds(&r), []string{"added a.md", "deleted a.md", "added a.md"})
	})
	t.Run("a same-path lineage link (defensive: m3b-02 never pairs same-path candidates)", func(t *testing.T) {
		r := build(t, &Input{
			Chain: seq(cs(add("a.md", "b1")), cs(del("a.md", "b1")), cs(add("a.md", "b9"))),
			Lineage: lineage.Result{Links: []lineage.Link{{
				From: lineage.Side{Path: "a.md", Blob: "b1"}, To: lineage.Side{Path: "a.md", Blob: "b9"},
				Commit: oid(2), Via: lineage.LineageHeuristic, Similarity: 0.5, Reason: lineage.ReasonMinHash,
			}}},
		})
		eq(t, "uid", member(t, r.Default, "a.md").UID, uid)
		eq(t, "revisions", revKinds(&r), []string{"added a.md", "deleted a.md", "restored a.md"})
	})
}

func TestMergeCommitChangesAreFirstParentDiffs(t *testing.T) {
	c := seq(cs(add("a.md", "b1")), cs(add("b.md", "b2"), mod("a.md", "b3")))
	c[1].Parents = []string{oid(0), "side0000000000000000000000000000000000000"}
	r := build(t, &Input{Chain: c})
	eq(t, "b born at the merge", member(t, r.Default, "b.md").UID, dUID(t, oid(1), "b.md"))
	eq(t, "a keeps its id", member(t, r.Default, "a.md").UID, dUID(t, oid(0), "a.md"))
}

// The fixture's ids (design/plans/M3b-plan.md notes), from inputs shaped like the generated repositories.
func TestFixtureVectorRetentionPolicy(t *testing.T) {
	ids := []string{oid(0), oid(1), "83314331da1a9bea43b83354fc0bec78fe8c6121", oid(3)}
	r := build(t, &Input{Chain: chainOf(ids, cs(add("README.md", "r1")), cs(mod("README.md", "r2")),
		cs(add("docs/data-retention-policy.md", "p1")), cs(mod("docs/data-retention-policy.md", "p2")))})
	eq(t, "uid", member(t, r.Default, "docs/data-retention-policy.md").UID.String(), "d_azgnhs2rxsmjtrmlzxev")
}

func TestShallowBoundary(t *testing.T) {
	const boundary = "272f7f947637aed0b89e65add2de7b0ba0a2d1af"
	const created = "a3cf11fae2ed6af18fd94acc316b83c2e55a0a09"
	const doc = "docs/field-test-log.md"
	t.Run("shallow", func(t *testing.T) {
		r := build(t, &Input{
			Shallow: true, Boundaries: []string{boundary},
			Chain: chainOf([]string{boundary, oid(1)}, cs(add(doc, "f1"), add("README.md", "r1")), cs(mod("README.md", "r2"))),
		})
		m := member(t, r.Default, doc)
		eq(t, "uid", m.UID.String(), "d_7cpjo7djecnv7inruynz")
		for _, d := range r.Documents {
			eq(t, "shallow origin "+d.OriginPath, d.ShallowOrigin, true)
		}
	})
	t.Run("boundary listed with its real parents", func(t *testing.T) {
		c := chainOf([]string{boundary}, cs(add(doc, "f1")))
		c[0].Parents = []string{created}
		r := build(t, &Input{Shallow: true, Boundaries: []string{boundary}, Chain: c})
		eq(t, "uid", member(t, r.Default, doc).UID.String(), "d_7cpjo7djecnv7inruynz")
	})
	t.Run("unshallowed", func(t *testing.T) {
		r := build(t, &Input{Chain: chainOf([]string{oid(0), created, boundary},
			cs(add("README.md", "r1")), cs(add(doc, "f1")), cs(mod("README.md", "r2")))})
		eq(t, "uid", member(t, r.Default, doc).UID.String(), "d_3qpcuqqurk6flfdmc5j3")
		for _, d := range r.Documents {
			eq(t, "shallow origin", d.ShallowOrigin, false)
		}
	})
	t.Run("the boundary only adds", func(t *testing.T) {
		_, err := Build(&Input{Shallow: true, Chain: chainOf([]string{boundary}, cs(mod(doc, "f1")))})
		if !errors.Is(err, ErrInput) {
			t.Fatalf("err = %v, want ErrInput", err)
		}
	})
}

// ---- snapshots ----

const fixtureRepo = "616ed7f5-d513-81e1-b848-f69e6cfe8c31"

func TestBranchOnlyDoc(t *testing.T) {
	r := build(t, &Input{
		RepoID: fixtureRepo,
		Chain:  seq(cs(add("README.md", "r1"))),
		Snapshots: []Snapshot{{
			Key: "branch:agent/ledger", Kind: KindBranch, FirstOwnCommit: "05113bcdf63bd0aaea50db099227fb1d0a8f2a13",
			Committed: []SnapChange{{Status: lineage.Added, Path: "LEDGER_DESIGN.md", Blob: "l3", LastChanged: "tip"}},
		}},
	})
	ms := snap(t, &r, "branch:agent/ledger")
	eq(t, "ledger", member(t, ms, "LEDGER_DESIGN.md"), Member{
		UID: mustUID(t, "b_msdidvrmnneq2kzgnitv"), Path: "LEDGER_DESIGN.md", Blob: "l3", Present: true,
		Status: StatusClean, Diverges: DivAdded, LastChanged: "tip",
	})
	eq(t, "readme", member(t, ms, "README.md").Diverges, Same)
	eq(t, "documents", len(r.Documents), 2)
	eq(t, "b_ has no origin commit", r.Documents[0].OriginCommit+"|"+r.Documents[0].UID.String(), "|b_msdidvrmnneq2kzgnitv")
}

func mustUID(t *testing.T, s string) core.DocUID {
	t.Helper()
	u, err := core.ParseDocUID(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestWorktreeOnTheBranchSharesTheBranchID(t *testing.T) {
	const first = "c264a80cb5f19c2454ec6e59089b4e70e49f74d8"
	const trim = "docs/trim-tuning-notes.md"
	committed := []SnapChange{{Status: lineage.Added, Path: trim, Blob: "t2", LastChanged: "tip"}}
	r := build(t, &Input{
		RepoID: fixtureRepo,
		Chain:  seq(cs(add("README.md", "r1"))),
		Snapshots: []Snapshot{
			{
				Key: "worktree:telltale-wt-trim", Kind: KindWorktree, FirstOwnCommit: first, Committed: committed,
				Uncommitted: []SnapChange{
					{Status: lineage.Modified, Path: trim, Blob: "t3"},
					{Status: lineage.Added, Path: "docs/new.md", Blob: "n1", FirstSeen: 1_763_024_400_000},
				},
			},
			{Key: "branch:agent/trim-tuning", Kind: KindBranch, FirstOwnCommit: first, Committed: committed},
		},
	})
	want := "b_cwymo7fw3z7hrc7jnk5r"
	br := member(t, snap(t, &r, "branch:agent/trim-tuning"), trim)
	wt := member(t, snap(t, &r, "worktree:telltale-wt-trim"), trim)
	eq(t, "branch uid", br.UID.String(), want)
	eq(t, "worktree uid", wt.UID.String(), want)
	eq(t, "worktree status", [3]any{wt.Status, wt.Diverges, wt.LastChanged}, [3]any{StatusModified, DivAdded, "tip"})
	nw := member(t, snap(t, &r, "worktree:telltale-wt-trim"), "docs/new.md")
	eq(t, "new doc", [4]any{nw.UID.Kind(), nw.Status, nw.Diverges, nw.LastChanged}, [4]any{core.DocProvisional, StatusUntracked, DivAdded, ""})
	eq(t, "documents (b_ once, p_, readme)", len(r.Documents), 3)
}

func TestProvisionalVector(t *testing.T) {
	r := build(t, &Input{
		RepoID: "repo1",
		Snapshots: []Snapshot{{Key: "worktree:main", Kind: KindWorktree, Uncommitted: []SnapChange{
			{Status: lineage.Added, Path: "docs/a.md", Blob: "a1", FirstSeen: 1_763_024_400_000},
		}}},
	})
	m := member(t, snap(t, &r, "worktree:main"), "docs/a.md")
	eq(t, "uid", m.UID.String(), "p_qwdmztfmygz3u7b7kh6r")
	eq(t, "created", r.Documents[0].CreatedTime, int64(1_763_024_400))
}

func TestSnapshotOverlayKeepsDefaultIDs(t *testing.T) {
	// default: a, b, c live; old.md was deleted with blob o1.
	c := seq(cs(add("a.md", "a1"), add("b.md", "b1"), add("c.md", "c1"), add("old.md", "o1")), cs(del("old.md", "o1")))
	sc := func(st lineage.Status, p, b string) SnapChange {
		return SnapChange{Status: st, Path: p, Blob: b, LastChanged: "x1"}
	}
	r := build(t, &Input{
		RepoID: "r", Chain: c,
		Snapshots: []Snapshot{{
			Key: "branch:f", Kind: KindBranch, FirstOwnCommit: "f1",
			Committed: []SnapChange{
				sc(lineage.Modified, "a.md", "a2"),
				sc(lineage.Deleted, "b.md", ""),
				{Status: lineage.Renamed, OldPath: "c.md", OldBlob: "c1", Path: "docs/c.md", Blob: "c1", LastChanged: "x1"},
				sc(lineage.Added, "old.md", "o1"),
				{Status: lineage.Copied, OldPath: "a.md", Path: "a-copy.md", Blob: "a2", LastChanged: "x1"},
			},
		}},
	})
	ms := snap(t, &r, "branch:f")
	eq(t, "modified", member(t, ms, "a.md"), Member{
		UID: dUID(t, oid(0), "a.md"), Path: "a.md", Blob: "a2", Present: true, Status: StatusClean, Diverges: DivModified, LastChanged: "x1",
	})
	eq(t, "renamed", [2]any{member(t, ms, "docs/c.md").UID, member(t, ms, "docs/c.md").Diverges}, [2]any{dUID(t, oid(0), "c.md"), DivModified})
	eq(t, "restored", [2]any{member(t, ms, "old.md").UID, member(t, ms, "old.md").Diverges}, [2]any{dUID(t, oid(0), "old.md"), DivAdded})
	cp := member(t, ms, "a-copy.md")
	eq(t, "copy kind", cp.UID.Kind(), core.DocBranchOnly)
	eq(t, "copy derived", r.Derived, []Derived{{Doc: cp.UID, From: dUID(t, oid(0), "a.md"), Commit: "x1", Snapshot: "branch:f"}})
	var missing []Member
	for _, m := range ms {
		if !m.Present {
			missing = append(missing, m)
		}
	}
	eq(t, "missing", missing, []Member{{
		UID: dUID(t, oid(0), "b.md"), Path: "b.md", Blob: "b1", Status: StatusClean, Diverges: DivMissing, LastChanged: "x1",
	}})
}

func TestWorktreeOnDefaultBranch(t *testing.T) {
	r := build(t, &Input{
		RepoID: "r", Chain: seq(cs(add("a.md", "a1"))),
		Snapshots: []Snapshot{{Key: "worktree:main", Kind: KindWorktree, Uncommitted: []SnapChange{
			{Status: lineage.Deleted, Path: "a.md"},
		}}},
	})
	ms := snap(t, &r, "worktree:main")
	eq(t, "missing", [3]any{ms[0].Present, ms[0].Status, ms[0].Diverges}, [3]any{false, StatusModified, DivMissing})
}

func TestInputErrors(t *testing.T) {
	cases := map[string]Input{
		"modify without doc": {Chain: seq(cs(add("a.md", "1")), cs(mod("b.md", "2")))},
		"delete without doc": {Chain: seq(cs(add("a.md", "1")), cs(del("b.md", "2")))},
		"add over live path": {Chain: seq(cs(add("a.md", "1")), cs(add("a.md", "2")))},
		"broken chain": {Chain: []Commit{
			{OID: oid(0), Changes: cs(add("a.md", "1"))}, {OID: oid(1), Parents: []string{oid(7)}},
		}},
		"chain not at a root": {Chain: []Commit{{OID: oid(1), Parents: []string{oid(0)}}}},
		"link to nowhere": {Chain: seq(cs(add("a.md", "1"))), Lineage: lineage.Result{Links: []lineage.Link{{
			From: lineage.Side{Path: "x.md"}, To: lineage.Side{Path: "a.md", Blob: "1"}, Commit: oid(0),
		}}}},
		"branch with uncommitted": {Snapshots: []Snapshot{{
			Key: "b", Kind: KindBranch, FirstOwnCommit: "f",
			Uncommitted: []SnapChange{{Status: lineage.Added, Path: "a.md", FirstSeen: 1}},
		}}},
		"committed add without first own commit": {Snapshots: []Snapshot{{
			Key: "w", Kind: KindWorktree,
			Committed: []SnapChange{{Status: lineage.Added, Path: "a.md"}},
		}}},
		"uncommitted add without first_seen": {Snapshots: []Snapshot{{
			Key: "w", Kind: KindWorktree,
			Uncommitted: []SnapChange{{Status: lineage.Added, Path: "a.md"}},
		}}},
		"duplicate snapshot": {Snapshots: []Snapshot{{Key: "w", Kind: KindWorktree}, {Key: "w", Kind: KindWorktree}}},
		"bad path":           {Chain: seq(cs(add("/abs.md", "1")))},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			r, err := Build(&in)
			if len(in.Snapshots) > 0 {
				// A bad snapshot is isolated: Build succeeds and one snapshot carries the error.
				if err != nil {
					t.Fatalf("Build: %v", err)
				}
				for _, s := range r.Snapshots {
					if errors.Is(s.Err, ErrInput) {
						return
					}
				}
				t.Fatalf("no snapshot carries ErrInput: %+v", r.Snapshots)
			}
			if !errors.Is(err, ErrInput) {
				t.Fatalf("err = %v, want ErrInput", err)
			}
		})
	}
}

func TestBadSnapshotKeepsDefaultIdentities(t *testing.T) {
	c := seq(cs(add("a.md", "a1")))
	r := build(t, &Input{RepoID: "r", Chain: c, Snapshots: []Snapshot{
		{Key: "bad", Kind: KindWorktree, Committed: []SnapChange{{Status: lineage.Added, Path: "n.md", Blob: "n1"}}},
		{Key: "good", Kind: KindBranch, FirstOwnCommit: "f1", Committed: []SnapChange{{Status: lineage.Added, Path: "n.md", Blob: "n1"}}},
	}})
	eq(t, "default uid", member(t, r.Default, "a.md").UID, dUID(t, oid(0), "a.md"))
	eq(t, "documents", len(r.Documents), 2) // a.md and the good snapshot's b_ only
	for _, s := range r.Snapshots {
		if (s.Key == "bad") != (s.Err != nil) {
			t.Errorf("snapshot %s err = %v", s.Key, s.Err)
		}
	}
	eq(t, "good members", len(snap(t, &r, "good")), 2)
}

func TestSnapshotForkedBeforeARename(t *testing.T) {
	sc := func(st lineage.Status, p, b string) SnapChange {
		return SnapChange{Status: st, Path: p, Blob: b, LastChanged: "x1"}
	}
	branch := Snapshot{Key: "branch:f", Kind: KindBranch, FirstOwnCommit: "f1", Committed: []SnapChange{
		sc(lineage.Added, "a.md", "b1"), {Status: lineage.Deleted, Path: "b.md", OldBlob: "b1", LastChanged: "x1"},
	}}
	check := func(t *testing.T, r *Result) {
		t.Helper()
		ms := snap(t, r, "branch:f")
		m := member(t, ms, "a.md")
		eq(t, "uid", m.UID, dUID(t, oid(0), "a.md"))
		eq(t, "diverges", m.Diverges, DivModified) // the default doc now lives at b.md
		for _, x := range ms {
			if !x.Present {
				t.Errorf("default doc listed missing: %+v", x)
			}
		}
		eq(t, "no b_ doc", len(r.Documents), 1)
	}
	t.Run("git rename", func(t *testing.T) {
		r := build(t, &Input{
			RepoID: "r", Chain: seq(cs(add("a.md", "b1")), cs(ren("a.md", "b1", "b.md", "b1", 100))),
			Snapshots: []Snapshot{branch},
		})
		check(t, &r)
	})
	t.Run("heuristic link", func(t *testing.T) {
		r := build(t, &Input{
			RepoID: "r", Chain: seq(cs(add("a.md", "b1")), cs(del("a.md", "b1"), add("b.md", "b1"))),
			Lineage: lineage.Result{Links: []lineage.Link{{
				From: lineage.Side{Path: "a.md", Blob: "b1"}, To: lineage.Side{Path: "b.md", Blob: "b1"},
				Commit: oid(1), Via: lineage.LineageHeuristic, Similarity: 0.9, Reason: lineage.ReasonMinHash,
			}}}, Snapshots: []Snapshot{branch},
		})
		check(t, &r)
	})
}

func TestMissingMemberYieldsToPresentMemberAtSamePath(t *testing.T) {
	r := build(t, &Input{RepoID: "r", Chain: seq(cs(add("a.md", "a1"))), Snapshots: []Snapshot{{
		Key: "w", Kind: KindWorktree, FirstOwnCommit: "f1",
		Committed:   []SnapChange{{Status: lineage.Deleted, Path: "a.md", OldBlob: "a1", LastChanged: "x1"}},
		Uncommitted: []SnapChange{{Status: lineage.Added, Path: "a.md", Blob: "a9", FirstSeen: 5000}},
	}}})
	ms := snap(t, &r, "w")
	eq(t, "one member per path", len(ms), 1)
	eq(t, "status", ms[0].Status, StatusUntracked)
}

func TestLinkedDeleteInAnEarlierCommitHasARevision(t *testing.T) {
	r := build(t, &Input{
		Chain: seq(cs(add("docs/a.md", "b1")), cs(del("docs/a.md", "b1")), cs(add("docs/b.md", "b1"))),
		Lineage: lineage.Result{Links: []lineage.Link{{
			From: lineage.Side{Path: "docs/a.md", Blob: "b1"}, To: lineage.Side{Path: "docs/b.md", Blob: "b1"},
			Commit: oid(2), Via: lineage.LineageHeuristic, Similarity: 0.9, Reason: lineage.ReasonMinHash,
		}}},
	})
	eq(t, "revisions", revKinds(&r), []string{"added docs/a.md", "deleted docs/a.md", "renamed docs/b.md"})
}

// ---- determinism ----

type lcg uint64

func (g *lcg) Intn(n int) int {
	*g = *g*6364136223846793005 + 1442695040888963407
	return int((uint64(*g) >> 33) % uint64(n)) //nolint:gosec // n > 0 and small
}

func shuffle[T any](g *lcg, s []T) []T {
	out := append([]T(nil), s...)
	for i := len(out) - 1; i > 0; i-- {
		j := g.Intn(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func richInput() *Input {
	c := seq(
		cs(add("a.md", "a1"), add("b.md", "b1"), add("c.md", "c1"), add("d.md", "d1")),
		cs(ren("a.md", "a1", "x/a.md", "a2", 80), mod("b.md", "b2"), cpy("c.md", "c1", "c2.md", "c1"), del("d.md", "d1")),
		cs(add("d.md", "d1"), add("e.md", "e1"), del("c.md", "c1")),
		cs(add("f.md", "f1"), mod("e.md", "e2")),
	)
	return &Input{
		RepoID: "r", Chain: c,
		Lineage: lineage.Result{Links: []lineage.Link{{
			From: lineage.Side{Path: "c.md", Blob: "c1"}, To: lineage.Side{Path: "f.md", Blob: "f1"},
			Commit: oid(3), Via: lineage.LineageHeuristic, Similarity: 0.4, Reason: lineage.ReasonStem,
		}}},
		Snapshots: []Snapshot{
			{Key: "branch:z", Kind: KindBranch, FirstOwnCommit: "z1", Committed: []SnapChange{
				{Status: lineage.Added, Path: "z1.md", Blob: "z", LastChanged: "zt"},
				{Status: lineage.Added, Path: "z2.md", Blob: "z", LastChanged: "zt"},
				{Status: lineage.Deleted, Path: "b.md", LastChanged: "zt"},
				{Status: lineage.Modified, Path: "e.md", Blob: "e3", LastChanged: "zt"},
			}},
			{Key: "worktree:z", Kind: KindWorktree, FirstOwnCommit: "z1", Uncommitted: []SnapChange{
				{Status: lineage.Added, Path: "p1.md", Blob: "p", FirstSeen: 5},
				{Status: lineage.Added, Path: "p2.md", Blob: "p", FirstSeen: 6},
				{Status: lineage.Renamed, OldPath: "f.md", Path: "g.md", Blob: "f1"},
			}},
			{Key: "branch:a", Kind: KindBranch, FirstOwnCommit: "a1"},
		},
	}
}

func TestDeterministicUnderShuffledInput(t *testing.T) {
	base := build(t, richInput())
	eq(t, "f continues c", member(t, base.Default, "f.md").UID, dUID(t, oid(0), "c.md"))
	eq(t, "d restored", member(t, base.Default, "d.md").UID, dUID(t, oid(0), "d.md"))
	g := lcg(42)
	for round := range 20 {
		in := richInput()
		for i := range in.Chain {
			in.Chain[i].Changes = shuffle(&g, in.Chain[i].Changes)
		}
		in.Snapshots = shuffle(&g, in.Snapshots)
		for i := range in.Snapshots {
			in.Snapshots[i].Committed = shuffle(&g, in.Snapshots[i].Committed)
			in.Snapshots[i].Uncommitted = shuffle(&g, in.Snapshots[i].Uncommitted)
		}
		got := build(t, in)
		if !reflect.DeepEqual(got, base) {
			t.Fatalf("round %d: output differs\n got %+v\nwant %+v", round, got, base)
		}
	}
}
