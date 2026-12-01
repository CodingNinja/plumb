package ledgerview

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalid wraps every refusal of New: a row the ledger's CHECK constraints would refuse, a duplicate key, or a
// string that is not valid UTF-8.
var ErrInvalid = errors.New("ledgerview: invalid ledger rows")

// EncodingVersion is the version of the canonical encoding. Changing the encoding (field order, names, the set of
// kinds) changes every ledger_hash, so it must bump this number.
const EncodingVersion = 1

// EmptyHash is the ledger_hash of an empty ledger: the sha256 of the canonical encoding of version 1 with every
// kind empty. A repository with no ledger rows has exactly this hash, so deleting the ledger returns to it (§15.3
// #1).
const EmptyHash = "f508ac813f54e3fd62997ae6d2d306ee2ce035669065071e08522d20e6be39a1"

// envelope is the canonical document: a version and one array per kind, in the fixed order of Rows. The row types
// have no tags, so their Go field names, in declaration order, are the member names. Arrays are never null.
type envelope struct {
	Version                  int
	Verifications            []Verification
	VerificationDependencies []VerificationDependency
	FindingStates            []FindingState
	DocOverrides             []DocOverride
	SubsystemOverrides       []SubsystemOverride
	Suppressions             []Suppression
	Refutations              []Refutation
	AcceptedRegistrations    []AcceptedRegistration
	AgentSessions            []AgentSession
	AttentionMarks           []AttentionMark
	AlignmentMarks           []AlignmentMark
	DocAnchors               []DocAnchor
	DocAliases               []DocAlias
	InboxMarks               []InboxMark
	DecisionTripwires        []DecisionTripwire
	DirectiveConfirmations   []DirectiveConfirmation
}

func nn[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// encode is the canonical encoding of sorted rows: json/v2 with deterministic output (members of any map sorted,
// none here), compact, no HTML escaping, strings checked for valid UTF-8. The repository id is not part of it: the
// hash identifies the ledger content.
func encode(r *Rows) ([]byte, error) {
	e := envelope{
		Version:                  EncodingVersion,
		Verifications:            nn(r.Verifications),
		VerificationDependencies: nn(r.VerificationDependencies),
		FindingStates:            nn(r.FindingStates),
		DocOverrides:             nn(r.DocOverrides),
		SubsystemOverrides:       nn(r.SubsystemOverrides),
		Suppressions:             nn(r.Suppressions),
		Refutations:              nn(r.Refutations),
		AcceptedRegistrations:    nn(r.AcceptedRegistrations),
		AgentSessions:            nn(r.AgentSessions),
		AttentionMarks:           nn(r.AttentionMarks),
		AlignmentMarks:           nn(r.AlignmentMarks),
		DocAnchors:               nn(r.DocAnchors),
		DocAliases:               nn(r.DocAliases),
		InboxMarks:               nn(r.InboxMarks),
		DecisionTripwires:        nn(r.DecisionTripwires),
		DirectiveConfirmations:   nn(r.DirectiveConfirmations),
	}
	return json.Marshal(&e, json.Deterministic(true), jsontext.EscapeForHTML(false))
}

// Encode returns the canonical encoding of the snapshot: json/v2 Deterministic, kinds in a fixed order, each sorted
// by primary key. Equal ledgers encode to equal bytes whatever order their rows were read in.
func (s *Snapshot) Encode() []byte { return append([]byte(nil), s.enc...) }

// Hash returns the lowercase hex sha256 of Encode: meta.ledger_hash (§10.0 line 4260). L2 output is a function of
// (L1, Hash, as_of).
func (s *Snapshot) Hash() string { return s.hash }

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// validate checks sorted rows against what the ledger CHECKs allow and refuses duplicate keys.
func validate(r *Rows) error {
	for i := range r.Verifications {
		v := &r.Verifications[i]
		if v.ActorKind != Human && v.ActorKind != Agent {
			return bad("verification %q: actor_kind %q", v.ID, v.ActorKind)
		}
		if v.Basis != "judged" && v.Basis != "attested" {
			return bad("verification %q: basis %q", v.ID, v.Basis)
		}
		if (v.Basis == "judged") != (v.ActorKind == Human) {
			return bad("verification %q: basis %q with actor_kind %q (only humans judge)", v.ID, v.Basis, v.ActorKind)
		}
	}
	for i := range r.FindingStates {
		f := &r.FindingStates[i]
		switch f.ActorKind {
		case Human, Companion, Agent:
		default:
			return bad("finding state %q: actor_kind %q", f.Fingerprint, f.ActorKind)
		}
		if f.Attested != (f.ActorKind == Agent) {
			return bad("finding state %q (%s): attested = %t", f.Fingerprint, f.ActorKind, f.Attested)
		}
	}
	for i := range r.DocOverrides {
		v := &r.DocOverrides[i]
		if v.ActorKind != Human {
			return bad("doc override %q: actor_kind %q (humans only)", v.DocID, v.ActorKind)
		}
	}
	for i := range r.SubsystemOverrides {
		v := &r.SubsystemOverrides[i]
		if v.ActorKind != Human {
			return bad("subsystem override %q: actor_kind %q (humans only)", v.ID, v.ActorKind)
		}
	}
	for i := range r.Suppressions {
		v := &r.Suppressions[i]
		if v.ActorKind != Human {
			return bad("suppression %q: actor_kind %q (humans only)", v.ID, v.ActorKind)
		}
	}
	for i := range r.Refutations {
		v := &r.Refutations[i]
		if v.ActorKind != Human {
			return bad("refutation %q: actor_kind %q (humans only)", v.ID, v.ActorKind)
		}
	}
	for i := range r.AlignmentMarks {
		v := &r.AlignmentMarks[i]
		if v.ActorKind != Human {
			return bad("alignment mark %q: actor_kind %q (humans only)", v.ItemKey, v.ActorKind)
		}
	}
	for i := range r.AttentionMarks {
		v := &r.AttentionMarks[i]
		switch v.ActorKind {
		case Human, Companion:
		default:
			return bad("attention mark %q: actor_kind %q", v.ItemKey, v.ActorKind)
		}
	}
	return errors.Join(
		dups("verifications", r.Verifications, func(v Verification) string { return v.ID }),
		dups("verification dependencies", r.VerificationDependencies, func(v VerificationDependency) string {
			return fmt.Sprintf("%s\x00%d", v.VerificationID, v.Ordinal)
		}),
		dups("finding states", r.FindingStates, func(v FindingState) string { return v.Fingerprint + "\x00" + string(v.ActorKind) }),
		dups("doc overrides", r.DocOverrides, func(v DocOverride) string { return v.DocID }),
		dups("subsystem overrides", r.SubsystemOverrides, func(v SubsystemOverride) string { return v.ID }),
		dups("suppressions", r.Suppressions, func(v Suppression) string { return v.ID }),
		dups("refutations", r.Refutations, func(v Refutation) string { return v.ID }),
		dups("accepted registrations", r.AcceptedRegistrations, func(v AcceptedRegistration) string { return v.Key }),
		dups("agent sessions", r.AgentSessions, func(v AgentSession) string { return v.ID }),
		dups("attention marks", r.AttentionMarks, func(v AttentionMark) string { return v.ActorID + "\x00" + v.ItemKey + "\x00" + v.Mark }),
		dups("alignment marks", r.AlignmentMarks, func(v AlignmentMark) string { return v.ItemKey }),
		dups("doc anchors", r.DocAnchors, func(v DocAnchor) string { return fmt.Sprintf("%s\x00%d", v.DocID, v.CapturedAt) }),
		dups("doc aliases", r.DocAliases, func(v DocAlias) string { return v.AliasDocID }),
		dups("inbox marks", r.InboxMarks, func(v InboxMark) string { return v.ActorID + "\x00" + v.DocID }),
		dups("decision tripwires", r.DecisionTripwires, func(v DecisionTripwire) string { return v.ID }),
		dups("directive confirmations", r.DirectiveConfirmations, func(v DirectiveConfirmation) string { return v.DirectiveKey }),
	)
}

// dups reports a repeated key in a sorted slice.
func dups[T any](kind string, rows []T, key func(T) string) error {
	for i := 1; i < len(rows); i++ {
		if key(rows[i]) == key(rows[i-1]) {
			return bad("%s: duplicate key %q", kind, strings.ReplaceAll(key(rows[i]), "\x00", "/"))
		}
	}
	return nil
}
