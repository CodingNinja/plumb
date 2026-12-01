package ledgerview

import (
	"reflect"
	"testing"
)

func TestNewSortsAndCopies(t *testing.T) {
	in := Rows{
		Verifications: []Verification{{ID: "v2", Basis: "judged", ActorKind: Human}, {ID: "v1", Basis: "judged", ActorKind: Human}},
		VerificationDependencies: []VerificationDependency{
			{VerificationID: "v2", Ordinal: 0}, {VerificationID: "v1", Ordinal: 1}, {VerificationID: "v1", Ordinal: 0},
		},
		FindingStates: []FindingState{
			{Fingerprint: "f2", ActorKind: Human},
			{Fingerprint: "f1", ActorKind: Human},
			{Fingerprint: "f1", ActorKind: Agent, Attested: true},
			{Fingerprint: "f1", ActorKind: Companion},
		},
		AttentionMarks: []AttentionMark{
			{ActorID: "b", ItemKey: "i1", Mark: "kept", ActorKind: Human},
			{ActorID: "a", ItemKey: "i2", Mark: "done", ActorKind: Human},
			{ActorID: "a", ItemKey: "i1", Mark: "snoozed", ActorKind: Human},
			{ActorID: "a", ItemKey: "i1", Mark: "acknowledged", ActorKind: Human},
		},
		DocAnchors:  []DocAnchor{{DocID: "d2", CapturedAt: 1}, {DocID: "d1", CapturedAt: 5}, {DocID: "d1", CapturedAt: 3}},
		DocAliases:  []DocAlias{{AliasDocID: "p_b"}, {AliasDocID: "b_a"}},
		InboxMarks:  []InboxMark{{ActorID: "b", DocID: "d1"}, {ActorID: "a", DocID: "d2"}, {ActorID: "a", DocID: "d1"}},
		Refutations: []Refutation{{ID: "r2", RevokedAt: 9, ActorKind: Human}, {ID: "r1", ActorKind: Human}},
	}
	s, err := New("repo-1", &in)
	if err != nil {
		t.Fatal(err)
	}
	if s.RepoID() != "repo-1" {
		t.Errorf("RepoID = %q", s.RepoID())
	}
	got := s.Rows()
	want := Rows{
		Verifications: []Verification{{ID: "v1", Basis: "judged", ActorKind: Human}, {ID: "v2", Basis: "judged", ActorKind: Human}},
		VerificationDependencies: []VerificationDependency{
			{VerificationID: "v1", Ordinal: 0}, {VerificationID: "v1", Ordinal: 1}, {VerificationID: "v2", Ordinal: 0},
		},
		FindingStates: []FindingState{
			{Fingerprint: "f1", ActorKind: Agent, Attested: true},
			{Fingerprint: "f1", ActorKind: Companion},
			{Fingerprint: "f1", ActorKind: Human},
			{Fingerprint: "f2", ActorKind: Human},
		},
		AttentionMarks: []AttentionMark{
			{ActorID: "a", ItemKey: "i1", Mark: "acknowledged", ActorKind: Human},
			{ActorID: "a", ItemKey: "i1", Mark: "snoozed", ActorKind: Human},
			{ActorID: "a", ItemKey: "i2", Mark: "done", ActorKind: Human},
			{ActorID: "b", ItemKey: "i1", Mark: "kept", ActorKind: Human},
		},
		DocAnchors:  []DocAnchor{{DocID: "d1", CapturedAt: 3}, {DocID: "d1", CapturedAt: 5}, {DocID: "d2", CapturedAt: 1}},
		DocAliases:  []DocAlias{{AliasDocID: "b_a"}, {AliasDocID: "p_b"}},
		InboxMarks:  []InboxMark{{ActorID: "a", DocID: "d1"}, {ActorID: "a", DocID: "d2"}, {ActorID: "b", DocID: "d1"}},
		Refutations: []Refutation{{ID: "r1", ActorKind: Human}, {ID: "r2", RevokedAt: 9, ActorKind: Human}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Rows() =\n%+v\nwant\n%+v", got, want)
	}

	// Neither the input nor a returned copy reaches the snapshot.
	in.Verifications[0].ID = "changed"
	got.Verifications[0].ID = "changed"
	if s.Rows().Verifications[0].ID != "v1" {
		t.Error("the snapshot shares memory with its input or its output")
	}
}
