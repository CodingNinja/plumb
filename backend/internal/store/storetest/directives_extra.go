package storetest

import (
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/store"
)

// dvBounds: a replace over the S10 bound is rejected whole and leaves the earlier rows.
func dvBounds(t *testing.T, f *DirectiveFixture) {
	dvPut(t, f, 1, 1, dvRecord("keep", 1))
	over := make([]store.DirectiveRecord, 0, store.MaxDocDirectives+1)
	for i := range store.MaxDocDirectives + 1 {
		over = append(over, dvRecord(fmt.Sprintf("k%06d", i), i+1))
	}
	if err := dvPutErr(t, f, 1, 1, over...); err == nil {
		t.Fatal("more than MaxDocDirectives directives were accepted")
	}
	if got := dvOfDoc(t, f, 1, 1, 10); len(got) != 1 || got[0].Key != "keep" {
		t.Fatalf("a rejected oversize replace changed the rows: %+v", got)
	}
	exact := over[:store.MaxDocDirectives]
	NoErr(t, dvPutErr(t, f, 2, 2, exact...), "a replace of exactly MaxDocDirectives")
	if got := dvOfDoc(t, f, 2, 2, 1000); len(got) != store.MaxDocDirectives {
		t.Fatalf("stored %d directives, want %d", len(got), store.MaxDocDirectives)
	}
	stacks := make([]store.StackRecord, 0, store.MaxSnapshotStacks+1)
	for i := range store.MaxSnapshotStacks + 1 {
		stacks = append(stacks, store.StackRecord{Agent: fmt.Sprintf("a%06d", i), Directory: ""})
	}
	NoErr(t, dvReplaceStacks(t, f, gtDefault, dvStack("keep", "", 1)(t)), "ReplaceStacks")
	if err := dvReplaceStacks(t, f, gtDefault, stacks...); err == nil {
		t.Fatal("more than MaxSnapshotStacks stacks were accepted")
	}
	if got := dvAllStacks(t, f, gtDefault, "", "", 10); len(got) != 1 || got[0].Agent != "keep" {
		t.Fatalf("a rejected oversize stack replace changed the rows: %+v", got)
	}
}

// dvDeterministic: the input order does not change what is stored or the feed content hash, and a repeat is a no-op
// for readers.
func dvDeterministic(t *testing.T, f *DirectiveFixture) {
	mark := idxFeed(t, f.Index)
	a, b, c := dvRecord("a", 3), dvRecord("b", 1), dvRecord("c", 2, "cursor", "claude-code")
	dvPut(t, f, 1, 1, a, b, c)
	first := dvOfDoc(t, f, 1, 1, 10)
	dvPut(t, f, 1, 1, c, a, b)
	dvPut(t, f, 1, 1, b, c, a)
	second := dvOfDoc(t, f, 1, 1, 10)
	if fmt.Sprintf("%+v", first) != fmt.Sprintf("%+v", second) {
		t.Fatalf("a permuted replace changed the rows:\n%+v\n%+v", first, second)
	}
	if len(first) != 3 || first[0].Key != "b" || first[1].Key != "c" || first[2].Key != "a" {
		t.Fatalf("directives are not ordered by line: %+v", first)
	}
	if !slices.Equal(first[1].Agents, second[1].Agents) || len(first[1].Agents) != 2 {
		t.Fatalf("agents differ: %v %v", first[1].Agents, second[1].Agents)
	}
	rows := mark()
	if len(rows) != 3 || rows[0].ContentHash != rows[1].ContentHash || rows[1].ContentHash != rows[2].ContentHash {
		t.Fatalf("the same directives in any order must give one content hash: %+v", rows)
	}
	s1, s2 := dvStack("a", "x", 1, 2)(t), dvStack("b", "x", 2)(t)
	mark = idxFeed(t, f.Index)
	NoErr(t, dvReplaceStacks(t, f, gtDefault, s1, s2), "ReplaceStacks")
	NoErr(t, dvReplaceStacks(t, f, gtDefault, s2, s1), "ReplaceStacks")
	if rows := mark(); len(rows) != 2 || rows[0].ContentHash != rows[1].ContentHash {
		t.Fatalf("stacks in any order must give one content hash: %+v", rows)
	}
}

// dvReplaceSemantics: stacks and directives are replaced, not merged; bad cursors fail.
func dvReplaceSemantics(t *testing.T, f *DirectiveFixture) {
	NoErr(t, dvReplaceStacks(t, f, gtDefault, dvStack("a", "", 1)(t), dvStack("b", "", 1)(t)), "ReplaceStacks")
	NoErr(t, dvReplaceStacks(t, f, gtDefault, dvStack("c", "", 1)(t)), "ReplaceStacks")
	if got := dvAllStacks(t, f, gtDefault, "", "", 10); len(got) != 1 || got[0].Agent != "c" {
		t.Fatalf("stacks were merged, not replaced: %+v", got)
	}
	if got := dvAllStacks(t, f, gtFeature, "", "", 10); len(got) != 0 {
		t.Fatalf("stacks leaked into another snapshot: %+v", got)
	}
	NoErr(t, dvReplaceStacks(t, f, gtDefault), "an empty ReplaceStacks")
	if got := dvAllStacks(t, f, gtDefault, "", "", 10); len(got) != 0 {
		t.Fatalf("an empty replace left %+v", got)
	}
	dvPut(t, f, 1, 1, dvRecord("a", 1), dvRecord("a", 2)) // the same key on two lines is two directives
	if got := dvOfDoc(t, f, 1, 1, 10); len(got) != 2 {
		t.Fatalf("same key on two lines stored %d rows, want 2", len(got))
	}
	dvPut(t, f, 1, 1, dvRecord("z", 1))
	if got := dvOfDoc(t, f, 1, 1, 10); len(got) != 1 || got[0].Key != "z" {
		t.Fatalf("directives were merged, not replaced: %+v", got)
	}
	bad := store.Page{Cursor: "not-a-cursor", Limit: 5}
	if _, _, err := f.Reader.DirectivesOfDoc(t.Context(), ctOID(t, 1), dvDoc(t, 1), bad); err == nil {
		t.Error("DirectivesOfDoc accepted a garbage cursor")
	}
	if _, _, err := f.Reader.Directives(t.Context(), gtDefault, store.DirectiveFilter{}, bad); err == nil {
		t.Error("Directives accepted a garbage cursor")
	}
	if _, _, err := f.Reader.Stacks(t.Context(), gtDefault, "", "", bad); err == nil {
		t.Error("Stacks accepted a garbage cursor")
	}
}
