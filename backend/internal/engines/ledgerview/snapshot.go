package ledgerview

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// Rows are the ledger rows of one repository that a Snapshot copies, in any order.
type Rows struct {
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
	// DocAnchors holds the latest anchor per doc (the reader selects it).
	DocAnchors             []DocAnchor
	DocAliases             []DocAlias
	InboxMarks             []InboxMark
	DecisionTripwires      []DecisionTripwire
	DirectiveConfirmations []DirectiveConfirmation
}

// Snapshot is an immutable, sorted copy of one repository's ledger rows (§10.0 LedgerSnapshot). Every kind is
// sorted by its table's primary key (id, or the natural key without repo_id); the rows are values, so a Snapshot
// shares no memory with the Rows it was built from or with what Rows returns.
type Snapshot struct {
	repoID string
	rows   Rows
	// enc and hash are computed once by New (or by a view); the snapshot is immutable.
	enc  []byte
	hash string
}

// New validates *rows, copies them into a Snapshot of repository repoID and sorts every kind by its primary key.
// An input the ledger's CHECKs would refuse (see validate), a duplicate key, or a string that is not valid UTF-8
// is an error (ErrInvalid).
func New(repoID string, rows *Rows) (*Snapshot, error) {
	r := clone(rows)
	sortRows(&r)
	if err := validate(&r); err != nil {
		return nil, err
	}
	return finish(repoID, &r)
}

// finish encodes and hashes already sorted, valid rows.
func finish(repoID string, r *Rows) (*Snapshot, error) {
	s := &Snapshot{repoID: repoID, rows: *r}
	enc, err := encode(&s.rows)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	s.enc = enc
	sum := sha256.Sum256(enc)
	s.hash = hex.EncodeToString(sum[:])
	return s, nil
}

// sortRows sorts every kind of r by its table's primary key.
func sortRows(r *Rows) {
	sortBy(r.Verifications, func(v Verification) string { return v.ID })
	slices.SortStableFunc(r.VerificationDependencies, func(a, b VerificationDependency) int {
		return cmp.Or(strings.Compare(a.VerificationID, b.VerificationID), cmp.Compare(a.Ordinal, b.Ordinal))
	})
	slices.SortStableFunc(r.FindingStates, func(a, b FindingState) int {
		return cmp.Or(strings.Compare(a.Fingerprint, b.Fingerprint), strings.Compare(string(a.ActorKind), string(b.ActorKind)))
	})
	sortBy(r.DocOverrides, func(v DocOverride) string { return v.DocID })
	sortBy(r.SubsystemOverrides, func(v SubsystemOverride) string { return v.ID })
	sortBy(r.Suppressions, func(v Suppression) string { return v.ID })
	sortBy(r.Refutations, func(v Refutation) string { return v.ID })
	sortBy(r.AcceptedRegistrations, func(v AcceptedRegistration) string { return v.Key })
	sortBy(r.AgentSessions, func(v AgentSession) string { return v.ID })
	slices.SortStableFunc(r.AttentionMarks, func(a, b AttentionMark) int {
		return cmp.Or(strings.Compare(a.ActorID, b.ActorID), strings.Compare(a.ItemKey, b.ItemKey),
			strings.Compare(a.Mark, b.Mark))
	})
	sortBy(r.AlignmentMarks, func(v AlignmentMark) string { return v.ItemKey })
	slices.SortStableFunc(r.DocAnchors, func(a, b DocAnchor) int {
		return cmp.Or(strings.Compare(a.DocID, b.DocID), cmp.Compare(a.CapturedAt, b.CapturedAt))
	})
	sortBy(r.DocAliases, func(v DocAlias) string { return v.AliasDocID })
	slices.SortStableFunc(r.InboxMarks, func(a, b InboxMark) int {
		return cmp.Or(strings.Compare(a.ActorID, b.ActorID), strings.Compare(a.DocID, b.DocID))
	})
	sortBy(r.DecisionTripwires, func(v DecisionTripwire) string { return v.ID })
	sortBy(r.DirectiveConfirmations, func(v DirectiveConfirmation) string { return v.DirectiveKey })
}

// RepoID returns the repository the snapshot belongs to.
func (s *Snapshot) RepoID() string { return s.repoID }

// Rows returns a copy of the snapshot's sorted rows.
func (s *Snapshot) Rows() Rows { return clone(&s.rows) }

// sortBy sorts rows stably by a string key.
func sortBy[T any](rows []T, key func(T) string) {
	slices.SortStableFunc(rows, func(a, b T) int { return strings.Compare(key(a), key(b)) })
}

// clone copies every slice of r. The row types hold no slices or pointers, so this is a deep copy.
func clone(r *Rows) Rows {
	return Rows{
		Verifications:            slices.Clone(r.Verifications),
		VerificationDependencies: slices.Clone(r.VerificationDependencies),
		FindingStates:            slices.Clone(r.FindingStates),
		DocOverrides:             slices.Clone(r.DocOverrides),
		SubsystemOverrides:       slices.Clone(r.SubsystemOverrides),
		Suppressions:             slices.Clone(r.Suppressions),
		Refutations:              slices.Clone(r.Refutations),
		AcceptedRegistrations:    slices.Clone(r.AcceptedRegistrations),
		AgentSessions:            slices.Clone(r.AgentSessions),
		AttentionMarks:           slices.Clone(r.AttentionMarks),
		AlignmentMarks:           slices.Clone(r.AlignmentMarks),
		DocAnchors:               slices.Clone(r.DocAnchors),
		DocAliases:               slices.Clone(r.DocAliases),
		InboxMarks:               slices.Clone(r.InboxMarks),
		DecisionTripwires:        slices.Clone(r.DecisionTripwires),
		DirectiveConfirmations:   slices.Clone(r.DirectiveConfirmations),
	}
}
