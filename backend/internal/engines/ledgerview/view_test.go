package ledgerview

import (
	"errors"
	"slices"
	"testing"
)

func mustNew(t *testing.T, rows *Rows) *Snapshot {
	t.Helper()
	s, err := New("r", rows)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func sample() Rows {
	return Rows{
		Verifications: []Verification{
			{ID: "v1", DocID: "d1", Basis: "judged", ActorKind: Human, At: 10, SupersededBy: "v3"},
			{ID: "v2", DocID: "d1", Basis: "attested", ActorKind: Agent, At: 20},
			{ID: "v3", DocID: "d1", Basis: "judged", ActorKind: Human, At: 30},
		},
		VerificationDependencies: []VerificationDependency{
			{VerificationID: "v1", Ordinal: 0, DepKind: "file", Path: "a.go"},
			{VerificationID: "v2", Ordinal: 0, DepKind: "file", Path: "b.go"},
		},
		FindingStates: []FindingState{
			{Fingerprint: "f1", ActorKind: Human, State: "dismissed", At: 5},
			{Fingerprint: "f1", ActorKind: Companion, State: "confirmed", At: 6},
			{Fingerprint: "f1", ActorKind: Agent, State: "historical", Attested: true, At: 9},
		},
		DocOverrides:   []DocOverride{{DocID: "d1", AuthorityPin: "source_of_truth", ActorKind: Human, ActorID: "p", At: 40}},
		Suppressions:   []Suppression{{ID: "s1", Reason: "x", ActorKind: Human, ActorID: "p", At: 8}},
		Refutations:    []Refutation{{ID: "r1", ActorKind: Human, ActorID: "p", At: 7, RevokedAt: 50}},
		AttentionMarks: []AttentionMark{{ActorID: "p", ItemKey: "i", Mark: "done", ActorKind: Human, At: 1}, {ActorID: "ph", ItemKey: "i", Mark: "kept", ActorKind: Companion, At: 2}},
		AgentSessions:  []AgentSession{{ID: "a1", StartedAt: 3, EndedAt: 60}},
		DocAliases:     []DocAlias{{AliasDocID: "old", CanonicalDocID: "d1", Method: "exact", At: 4}},
		DocAnchors:     []DocAnchor{{DocID: "d1", CapturedAt: 11, MinHash: Signature{1, 2, 3}}},
	}
}

func TestHashStableUnderShuffle(t *testing.T) {
	want := mustNew(t, new(sample())).Hash()
	// Every rotation, each also reversed: deterministic permutations, no randomness in an engine package.
	for k := range 6 {
		r := sample()
		for _, rows := range []any{&r.Verifications, &r.FindingStates, &r.AttentionMarks} {
			switch p := rows.(type) {
			case *[]Verification:
				permute(*p, k)
			case *[]FindingState:
				permute(*p, k)
			case *[]AttentionMark:
				permute(*p, k)
			}
		}
		s := mustNew(t, &r)
		if s.Hash() != want {
			t.Fatalf("hash changed under shuffle: %s != %s", s.Hash(), want)
		}
		if !slices.Equal(s.Encode(), mustNew(t, new(sample())).Encode()) {
			t.Fatal("encoding changed under shuffle")
		}
	}
}

func TestOneChangedRowChangesHash(t *testing.T) {
	base := mustNew(t, new(sample())).Hash()
	mutations := map[string]func(*Rows){
		"state":    func(r *Rows) { r.FindingStates[0].State = "confirmed" },
		"at":       func(r *Rows) { r.Verifications[0].At++ },
		"dep":      func(r *Rows) { r.VerificationDependencies[0].Path = "z.go" },
		"anchor":   func(r *Rows) { r.DocAnchors[0].MinHash[15] = 9 },
		"revoke":   func(r *Rows) { r.Refutations[0].RevokedAt = 0 },
		"extra":    func(r *Rows) { r.Suppressions = append(r.Suppressions, Suppression{ID: "s2", ActorKind: Human}) },
		"dropped":  func(r *Rows) { r.DocAliases = nil },
		"session":  func(r *Rows) { r.AgentSessions[0].Confidence = 0.5 },
		"override": func(r *Rows) { r.DocOverrides[0].AuthorityPin = "historical" },
	}
	for name, m := range mutations {
		r := sample()
		m(&r)
		if mustNew(t, &r).Hash() == base {
			t.Errorf("%s: hash did not change", name)
		}
	}
}

func TestEmptyHash(t *testing.T) {
	s := mustNew(t, new(Rows{}))
	if s.Hash() != EmptyHash {
		t.Errorf("empty ledger hash = %s, documented %s", s.Hash(), EmptyHash)
	}
	if mustNew(t, new(sample())).Hash() == EmptyHash {
		t.Error("a ledger with rows hashes like the empty ledger")
	}
	if len(s.Hash()) != 64 {
		t.Errorf("hash length %d", len(s.Hash()))
	}
}

func TestHumanDropsCompanionAndAgentRows(t *testing.T) {
	s := mustNew(t, new(sample()))
	h := s.Human().Rows()
	if len(h.FindingStates) != 1 || h.FindingStates[0].ActorKind != Human {
		t.Errorf("finding states = %+v", h.FindingStates)
	}
	if len(h.Verifications) != 2 || h.Verifications[0].ID != "v1" || h.Verifications[1].ID != "v3" {
		t.Errorf("verifications = %+v", h.Verifications)
	}
	if len(h.VerificationDependencies) != 1 || h.VerificationDependencies[0].VerificationID != "v1" {
		t.Errorf("dependencies = %+v", h.VerificationDependencies)
	}
	if len(h.AttentionMarks) != 1 || h.AttentionMarks[0].ActorKind != Human {
		t.Errorf("attention marks = %+v", h.AttentionMarks)
	}
	if len(h.DocOverrides) != 1 || len(h.DocAliases) != 1 || len(h.AgentSessions) != 0 {
		t.Errorf("human rows were dropped: %+v", h)
	}
	if got := s.AgentSessions(); len(got) != 1 || got[0].ID != "a1" {
		t.Errorf("AgentSessions accessor = %+v", got)
	}
	if s.Human().Hash() == s.Hash() {
		t.Error("the human view hashes like the full ledger")
	}
	// A ledger with only human rows is its own human view; adding companion/agent rows leaves the view's hash alone.
	r := sample()
	r.FindingStates = r.FindingStates[:1]
	r.Verifications = []Verification{r.Verifications[0], r.Verifications[2]}
	r.VerificationDependencies = r.VerificationDependencies[:1]
	r.AttentionMarks = r.AttentionMarks[:1]
	r.AgentSessions = nil
	if mustNew(t, &r).Hash() != s.Human().Hash() {
		t.Error("human view differs from a ledger that never had companion or agent rows")
	}
	// An inferred agent session never changes the derivation view's hash.
	r2 := sample()
	r2.AgentSessions = append(r2.AgentSessions, AgentSession{ID: "inf_x", StartedAt: 9})
	if mustNew(t, &r2).Human().Hash() != s.Human().Hash() {
		t.Error("an agent session changed the human view's hash")
	}
}

func TestEffectiveStatePrecedence(t *testing.T) {
	row := func(k ActorKind, state string, at int64) FindingState {
		return FindingState{Fingerprint: "f", ActorKind: k, State: state, At: at, Attested: k == Agent}
	}
	tests := []struct {
		name   string
		rows   []FindingState
		want   string
		wantOK bool
	}{
		{"human newer", []FindingState{row(Human, "dismissed", 9), row(Companion, "confirmed", 5)}, "dismissed", true},
		{"companion newer", []FindingState{row(Human, "dismissed", 5), row(Companion, "confirmed", 9)}, "confirmed", true},
		{"tie goes to human", []FindingState{row(Human, "dismissed", 7), row(Companion, "confirmed", 7)}, "dismissed", true},
		{"companion only", []FindingState{row(Companion, "confirmed", 1)}, "confirmed", true},
		{"agent only is never effective", []FindingState{row(Agent, "dismissed", 99)}, "", false},
		{"agent newest is ignored", []FindingState{row(Human, "suspected", 1), row(Agent, "dismissed", 99)}, "suspected", true},
		{"none", nil, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := mustNew(t, new(Rows{FindingStates: tc.rows}))
			got, ok := s.EffectiveState("f")
			if ok != tc.wantOK || got.State != tc.want {
				t.Errorf("EffectiveState = %q, %t; want %q, %t", got.State, ok, tc.want, tc.wantOK)
			}
		})
	}
	s := mustNew(t, new(Rows{FindingStates: []FindingState{row(Agent, "dismissed", 99)}}))
	if a, ok := s.AgentSays("f"); !ok || a.State != "dismissed" {
		t.Errorf("AgentSays = %+v, %t", a, ok)
	}
	if _, ok := s.AgentSays("other"); ok {
		t.Error("AgentSays found a row for another fingerprint")
	}
}

func TestCanonical(t *testing.T) {
	s := mustNew(t, new(Rows{DocAliases: []DocAlias{
		{AliasDocID: "b", CanonicalDocID: "a"}, {AliasDocID: "c", CanonicalDocID: "b"}, {AliasDocID: "p", CanonicalDocID: "q"},
	}}))
	for in, want := range map[string]string{"b": "a", "p": "q", "a": "a", "unknown": "unknown", "c": "b"} {
		if got := s.Canonical(in); got != want {
			t.Errorf("Canonical(%q) = %q, want %q (one hop)", in, got, want)
		}
	}
}

func TestAsOf(t *testing.T) {
	s := mustNew(t, new(sample()))
	r := s.AsOf(25).Rows()
	if len(r.Verifications) != 2 || r.Verifications[0].SupersededBy != "" {
		t.Errorf("verifications as of 25 = %+v (v3 was written later, so v1 is not yet superseded)", r.Verifications)
	}
	if len(r.DocOverrides) != 0 {
		t.Errorf("doc override written at 40 is visible as of 25")
	}
	if len(r.Refutations) != 1 || r.Refutations[0].RevokedAt != 0 {
		t.Errorf("refutation revoked at 50 should be in force as of 25: %+v", r.Refutations)
	}
	if len(r.AgentSessions) != 1 || r.AgentSessions[0].EndedAt != 0 {
		t.Errorf("session ending at 60 is still running as of 25: %+v", r.AgentSessions)
	}
	late := s.AsOf(100).Rows()
	if got, want := late.Refutations[0].RevokedAt, int64(50); got != want {
		t.Errorf("revocation as of 100 = %d, want %d", got, want)
	}
	if s.AsOf(100).Hash() != s.Hash() {
		t.Error("as of a later instant than every row must equal the snapshot")
	}
	if s.AsOf(0).Hash() != mustNew(t, new(Rows{})).Hash() {
		t.Error("as of before every row must be the empty ledger")
	}
}

func TestInvalidInputsRefused(t *testing.T) {
	tests := map[string]func(*Rows){
		"doc override by companion":   func(r *Rows) { r.DocOverrides[0].ActorKind = Companion },
		"doc override by agent":       func(r *Rows) { r.DocOverrides[0].ActorKind = Agent },
		"suppression by agent":        func(r *Rows) { r.Suppressions[0].ActorKind = Agent },
		"refutation by companion":     func(r *Rows) { r.Refutations[0].ActorKind = Companion },
		"subsystem by agent":          func(r *Rows) { r.SubsystemOverrides = []SubsystemOverride{{ID: "x", ActorKind: Agent}} },
		"judged by agent":             func(r *Rows) { r.Verifications[0].ActorKind = Agent },
		"attested by human":           func(r *Rows) { r.Verifications[1].ActorKind = Human },
		"companion verification":      func(r *Rows) { r.Verifications[0].ActorKind = Companion },
		"agent row not attested":      func(r *Rows) { r.FindingStates[2].Attested = false },
		"human row attested":          func(r *Rows) { r.FindingStates[0].Attested = true },
		"unknown actor kind":          func(r *Rows) { r.FindingStates[0].ActorKind = "robot" },
		"duplicate verification id":   func(r *Rows) { r.Verifications[1].ID = "v1" },
		"duplicate finding state":     func(r *Rows) { r.FindingStates[1].ActorKind = Human },
		"duplicate alias":             func(r *Rows) { r.DocAliases = append(r.DocAliases, r.DocAliases[0]) },
		"invalid utf-8":               func(r *Rows) { r.Suppressions[0].Reason = "\xff" },
		"alignment mark by companion": func(r *Rows) { r.AlignmentMarks = []AlignmentMark{{ItemKey: "k", ActorKind: Companion}} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			r := sample()
			mutate(&r)
			s, err := New("r", &r)
			if !errors.Is(err, ErrInvalid) || s != nil {
				t.Errorf("New = %v, %v; want ErrInvalid", s, err)
			}
		})
	}
}

// permute rotates rows by k and reverses them when k is odd.
func permute[T any](rows []T, k int) {
	if len(rows) == 0 {
		return
	}
	rotated := append(slices.Clone(rows[k%len(rows):]), rows[:k%len(rows)]...)
	if k%2 == 1 {
		slices.Reverse(rotated)
	}
	copy(rows, rotated)
}
