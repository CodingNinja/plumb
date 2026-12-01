package snapshots

import (
	"fmt"
	"slices"
	"testing"
)

const day = int64(24 * 60 * 60)

func refs(s []Selection) []string {
	var r []string
	for _, x := range s {
		r = append(r, x.Ref+":"+string(x.Reason))
	}
	return r
}

func TestAutoWindowBoundary(t *testing.T) {
	asOf := 100 * day * 1000
	in := Branch{Ref: "in", LastKnowledgeCommit: 100*day - 14*day}
	out := Branch{Ref: "out", LastKnowledgeCommit: 100*day - 14*day - 1}
	got := refs(TrackedBranches([]Branch{in, out}, asOf))
	if !slices.Equal(got, []string{"in:auto"}) {
		t.Fatalf("got %v", got)
	}
}

func TestMergedWindowBoundary(t *testing.T) {
	asOf := 100 * day * 1000
	in := Branch{Ref: "in", Merged: true, MergedAt: 100*day - 7*day, LastKnowledgeCommit: 99 * day}
	out := Branch{Ref: "out", Merged: true, MergedAt: 100*day - 7*day - 1, LastKnowledgeCommit: 99 * day}
	pinned := Branch{Ref: "pin", Merged: true, MergedAt: 1, Pinned: true}
	got := refs(TrackedBranches([]Branch{out, in, pinned}, asOf))
	if !slices.Equal(got, []string{"pin:pinned", "in:recently_merged"}) {
		t.Fatalf("got %v", got)
	}
}

func TestCapAndOrder(t *testing.T) {
	asOf := 100 * day * 1000
	var bs []Branch
	for i := range 10 {
		bs = append(bs, Branch{Ref: fmt.Sprintf("b%d", i), LastKnowledgeCommit: 100*day - int64(i)*3600})
	}
	got := TrackedBranches(bs, asOf)
	if len(got) != 8 || got[0].Ref != "b0" || got[7].Ref != "b7" {
		t.Fatalf("got %v", refs(got))
	}
}

func TestPinsAndWorktreeBypassWindowAndCap(t *testing.T) {
	asOf := 100 * day * 1000
	var bs []Branch
	for i := range 9 {
		bs = append(bs, Branch{Ref: fmt.Sprintf("a%d", i), LastKnowledgeCommit: 99 * day})
	}
	bs = append(bs,
		Branch{Ref: "old-pin", LastKnowledgeCommit: 1, Pinned: true},
		Branch{Ref: "feature/can-decoder", LastKnowledgeCommit: 100*day - 45*day, LinkedWorktree: true},
		Branch{Ref: "both", Pinned: true, LinkedWorktree: true},
	)
	got := refs(TrackedBranches(bs, asOf))
	if len(got) != 3+8 {
		t.Fatalf("got %v", got)
	}
	want := []string{"old-pin:pinned", "both:pinned", "feature/can-decoder:worktree"}
	slices.Sort(want[:2])
	if got[0] != "old-pin:pinned" && got[0] != "both:pinned" || got[2] != want[2] {
		t.Fatalf("got %v", got)
	}
}

func TestNoKnowledgeCommitNotTracked(t *testing.T) {
	if got := TrackedBranches([]Branch{{Ref: "x"}}, 100*day*1000); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestOverlayOrFull(t *testing.T) {
	cases := []struct {
		c, t int
		full bool
	}{{30, 100, false}, {31, 100, true}, {0, 100, false}, {3, 10, false}, {4, 10, true}, {0, 0, true}}
	for _, c := range cases {
		if OverlayOrFull(c.c, c.t) != c.full {
			t.Errorf("%d/%d want full=%v", c.c, c.t, c.full)
		}
	}
}

func TestEvict(t *testing.T) {
	const h = int64(3600 * 1000)
	now := 10 * h
	snaps := []CommitSnapshot{
		{"idle", now - h - 1},
		{"edge", now - h},
		{"a", now - 50},
		{"b", now - 40},
		{"c", now - 30},
		{"d", now - 20},
		{"e", now - 10},
		{"f", now},
	}
	got := EvictCommitSnapshots(snaps, now)
	// idle (over 1 h); of the remaining 7, the two least recently used (edge, a) go.
	if !slices.Equal(got, []string{"idle", "edge", "a"}) {
		t.Fatalf("got %v", got)
	}
	if len(EvictCommitSnapshots(snaps[2:7], now)) != 0 {
		t.Fatal("five fresh snapshots must stay")
	}
	if snaps[0].Key != "idle" {
		t.Fatal("input mutated")
	}
}

func TestSort(t *testing.T) {
	rows := []NotYetInMain{
		{Ref: "merged", AgeSeconds: 1, RecentlyMerged: true},
		{Ref: "old", AgeSeconds: 500},
		{Ref: "b", AgeSeconds: 10},
		{Ref: "a", AgeSeconds: 10},
		{Ref: "new", AgeSeconds: 5, Kind: KindWorktree, WorktreePath: "/w"},
	}
	Sort(rows)
	var got []string
	for _, r := range rows {
		got = append(got, r.Ref)
	}
	if !slices.Equal(got, []string{"new", "a", "b", "old", "merged"}) {
		t.Fatalf("got %v", got)
	}
}

func TestWorktreeSkipped(t *testing.T) {
	linked := Worktree{Path: "/wt/a", Branch: "refs/heads/a", Merged: true, Clean: true}
	cases := []struct {
		name string
		mod  func(w *Worktree)
		skip bool
	}{
		{"merged and clean is skipped", func(*Worktree) {}, true},
		{"merged but dirty is kept", func(w *Worktree) { w.Clean = false }, false},
		{"unmerged and clean is kept", func(w *Worktree) { w.Merged = false }, false},
		{"unmerged and dirty is kept", func(w *Worktree) { w.Merged, w.Clean = false, false }, false},
		{"the main worktree is never skipped", func(w *Worktree) { w.Main = true }, false},
		{"the opened worktree is never skipped", func(w *Worktree) { w.Open = true }, false},
		{"a detached merged clean worktree is skipped", func(w *Worktree) { w.Branch = "" }, true},
	}
	for _, c := range cases {
		w := linked
		c.mod(&w)
		if got := w.Skipped(); got != c.skip {
			t.Errorf("%s: Skipped() = %v", c.name, got)
		}
	}
	// A skipped worktree that gets a new commit is no longer merged, so it is kept again.
	w := linked
	if !w.Skipped() {
		t.Fatal("setup: not skipped")
	}
	w.Merged = false
	if w.Skipped() {
		t.Fatal("a worktree with a commit not in the default is still skipped")
	}
}

func TestSkippedWorktreeBranchIsDropped(t *testing.T) {
	asOf := 100 * day * 1000
	recent := 100*day - 3600
	bs := []Branch{
		{Ref: "skipped", Merged: true, MergedAt: recent, WorktreeSkipped: true},
		{Ref: "skipped-pinned", Merged: true, MergedAt: recent, WorktreeSkipped: true, Pinned: true},
		{Ref: "live", LinkedWorktree: true},
		{Ref: "free-merged", Merged: true, MergedAt: recent},
	}
	got := refs(TrackedBranches(bs, asOf))
	want := []string{"skipped-pinned:pinned", "live:worktree", "free-merged:recently_merged"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
