package storetest

import (
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/store"
)

// ssBounds: a replace over the S10 bound is rejected whole and leaves the earlier rows.
func ssBounds(t *testing.T, f *SubsystemFixture) {
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("keep")})
	subs := make([]store.SubsystemRecord, 0, store.MaxSubsystemRows+1)
	for i := range store.MaxSubsystemRows + 1 {
		subs = append(subs, ssRecord(fmt.Sprintf("s%06d", i)))
	}
	if err := ssReplace(t, f, gtDefault, subs); err == nil {
		t.Fatal("more than MaxSubsystemRows subsystems were accepted")
	}
	mem := make([]store.MemberRecord, 0, store.MaxSubsystemRows+1)
	for i := range store.MaxSubsystemRows + 1 {
		mem = append(mem, ssMember("keep", store.MemberFile, fmt.Sprintf("keep/f%06d.go", i)))
	}
	if err := ssReplace(t, f, gtDefault, []store.SubsystemRecord{ssRecord("keep")}, mem...); err == nil {
		t.Fatal("more than MaxSubsystemRows members were accepted")
	}
	if got := ssList(t, f, gtDefault, 10); len(got) != 1 || got[0].Key != "keep" {
		t.Fatalf("a rejected oversize replace changed the rows: %+v", got)
	}
	if got := ssMembers(t, f, gtDefault, ssOwner("keep"), 100); len(got) != 0 {
		t.Fatalf("a rejected oversize replace left %d members", len(got))
	}
}

// ssDeterministic: input order changes neither what is read nor the feed content hash; replaces replace.
func ssDeterministic(t *testing.T, f *SubsystemFixture) {
	mark := idxFeed(t, f.Index)
	subs := []store.SubsystemRecord{ssRecord("b"), ssRecord("a"), ssRecord("c", "c", "d")}
	mem := []store.MemberRecord{ssMember("a", store.MemberFile, "a/2.go"), ssMember("a", store.MemberDoc, "d1"), ssMember("b", store.MemberSymbol, "S")}
	ssPut(t, f, gtDefault, subs, mem...)
	first := ssList(t, f, gtDefault, 10)
	firstMem := ssMembers(t, f, gtDefault, ssOwner("a"), 10)
	ssPut(t, f, gtDefault, []store.SubsystemRecord{subs[2], subs[1], subs[0]}, mem[2], mem[1], mem[0])
	second := ssList(t, f, gtDefault, 10)
	secondMem := ssMembers(t, f, gtDefault, ssOwner("a"), 10)
	if fmt.Sprintf("%+v", first) != fmt.Sprintf("%+v", second) || fmt.Sprintf("%+v", firstMem) != fmt.Sprintf("%+v", secondMem) {
		t.Fatalf("a permuted replace changed the rows:\n%+v\n%+v", first, second)
	}
	if len(first) != 3 || first[0].Key != "a" || first[1].Key != "b" || first[2].Key != "c" {
		t.Fatalf("subsystems are not ordered by key: %+v", first)
	}
	if !slices.Equal(first[2].RootPaths, []string{"c", "d"}) || first[2].Derivation.Rule != "subsystems@1" {
		t.Fatalf("root paths or derivation lost: %+v", first[2])
	}
	if rows := mark(); len(rows) != 2 || rows[0].ContentHash != rows[1].ContentHash {
		t.Fatalf("the same rows in any order must give one content hash: %+v", rows)
	}
	// A replace replaces: members of dropped subsystems and old members are gone.
	ssPut(t, f, gtDefault, []store.SubsystemRecord{ssRecord("a")}, ssMember("a", store.MemberFile, "a/new.go"))
	if got := ssList(t, f, gtDefault, 10); len(got) != 1 {
		t.Fatalf("subsystems were merged: %+v", got)
	}
	if got := ssMembers(t, f, gtDefault, ssOwner("a"), 10); len(got) != 1 || got[0].MemberID != "a/new.go" {
		t.Fatalf("members were merged: %+v", got)
	}
	_, _, err := f.Reader.Members(t.Context(), gtDefault, ssOwner("b"), store.Page{})
	IsErr(t, err, store.ErrNotFound, "Members of a dropped subsystem")
	bad := store.Page{Cursor: "not-a-cursor", Limit: 5}
	if _, _, err := f.Reader.Subsystems(t.Context(), gtDefault, bad); err == nil {
		t.Error("Subsystems accepted a garbage cursor")
	}
	if _, _, err := f.Reader.Members(t.Context(), gtDefault, ssOwner("a"), bad); err == nil {
		t.Error("Members accepted a garbage cursor")
	}
}
