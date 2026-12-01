package store

import (
	"context"
	"iter"
)

// MaxSubsystemRows is the most subsystems, and the most members, one replace accepts (S10).
const MaxSubsystemRows = 50_000

// SubsystemStore is the store of subsystems and their members (tables subsystems and entity_members, §9.2).
type SubsystemStore interface {
	SubsystemWriter
	SubsystemReader
}

// SubsystemWriter writes the subsystems of one repository's index, per snapshot. Writes follow the unit-of-work
// contract of this package: each replace is one step, atomic with its change-feed row (S4) and applied on the
// repository's writer lane (S31), and idempotent.
type SubsystemWriter interface {
	// Update runs fn, which records writes on the SubsystemTx, and then applies them. If fn returns an error, or a
	// call on the SubsystemTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(SubsystemTx) error) error
}

// SubsystemTx is the write handle of one SubsystemWriter.Update. It is valid only until fn returns, and nothing is
// read inside it. Feed entities (S4): "subsystems" and "topic_members" (entity id the snapshot's SnapshotKey, the
// snapshot's feed view), one row per replace.
type SubsystemTx interface {
	// ReplaceSubsystems makes the snapshot's subsystems exactly subsystems and the members of its subsystems exactly
	// members, atomically (members refer to subsystems by key, so they are never stale). The members of topic
	// clusters stay. A duplicate subsystem key, a duplicate member, a member whose owner kind is not OwnerSubsystem
	// or whose owner is not in subsystems, an invalid enum value, a missing root path or a weight outside [0, 1] is
	// rejected. An unknown snapshot fails with ErrNotFound when applied.
	ReplaceSubsystems(key SnapshotKey, subsystems iter.Seq[SubsystemRecord], members iter.Seq[MemberRecord]) error
	// ReplaceTopicMembers makes the members of the snapshot's topic clusters exactly members. Every owner must be
	// a stored topic cluster of the snapshot (by cluster key) with OwnerTopicCluster, else the write fails with
	// ErrNotFound when applied.
	ReplaceTopicMembers(key SnapshotKey, members iter.Seq[MemberRecord]) error
}

// SubsystemReader reads what SubsystemWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next
// page, empty after the last. No method returns a row id (S8).
type SubsystemReader interface {
	// Subsystems lists the snapshot's subsystems by key. An unknown snapshot fails with ErrNotFound.
	Subsystems(ctx context.Context, key SnapshotKey, page Page) ([]SubsystemRecord, Cursor, error)
	// Members lists the members of owner by member kind, then member id. An unknown snapshot or owner fails with
	// ErrNotFound.
	Members(ctx context.Context, key SnapshotKey, owner OwnerRef, page Page) ([]MemberRecord, Cursor, error)
	// SubsystemOf returns the subsystem whose root path is the longest prefix, on a path boundary, of path (a
	// repo-relative slash path); ok is false when none contains it. Removed subsystems are ignored, and ties go to
	// the smaller key. An unknown snapshot fails with ErrNotFound.
	SubsystemOf(ctx context.Context, key SnapshotKey, path string) (rec SubsystemRecord, ok bool, err error)
}

// OwnerKind is the kind of an entity member's owner.
type OwnerKind string

// The owner kinds (entity_members.owner_kind).
const (
	OwnerSubsystem    OwnerKind = "subsystem"
	OwnerTopicCluster OwnerKind = "topic_cluster"
)

// Valid reports whether k is a known owner kind.
func (k OwnerKind) Valid() bool { return k == OwnerSubsystem || k == OwnerTopicCluster }

// OwnerRef names an owner by its natural key: a subsystem key or a topic cluster key.
type OwnerRef struct {
	Kind OwnerKind
	Key  string
}

// The subsystem enumerations (§9.2 CHECK values).
const (
	TitleManifest     = "manifest"
	TitlePath         = "path"
	TitleHeading      = "heading"
	TitleAIHypothesis = "ai_hypothesis"
	TitleUser         = "user"

	SubsystemModule    = "module"
	SubsystemDirectory = "directory"
	SubsystemOther     = "other"

	SubsystemImplemented = "implemented"
	SubsystemPlanned     = "planned"
	SubsystemRemoved     = "removed"

	CoverageDocumented = "documented"
	CoverageThin       = "thin"
	CoverageMissing    = "missing"
)

// SubsystemRecord is a subsystems row. Its natural key is Key (the root path slug, §9.1.1) within a snapshot.
type SubsystemRecord struct {
	Key, Title string
	// TitleBasis is one of the Title constants, Kind one of the Subsystem kinds, Status one of the Subsystem
	// statuses and Coverage one of the Coverage constants.
	TitleBasis, Kind, Status, Coverage string
	// RootPaths are repo-relative slash paths without a leading or trailing slash; at least one.
	RootPaths    []string
	ManifestPath string
	ParentKey    string
	SourceFiles  int
	SourceLines  int
	// CanonicalDoc is the canonical document's uid as text, "" for none.
	CanonicalDoc string
	Derivation   Derivation
}

// Derivation answers "why is this a system?": the rule that found it and its reasons.
type Derivation struct {
	Rule    string
	Reasons []string
}

// The member kinds (entity_members.member_kind).
const (
	MemberDoc       = "doc"
	MemberFile      = "file"
	MemberSymbol    = "symbol"
	MemberDecision  = "decision"
	MemberIdea      = "idea"
	MemberTest      = "test"
	MemberAPIOp     = "api_op"
	MemberDirective = "directive"
)

// MemberRecord is an entity_members row. Its natural key is (Owner, MemberKind, MemberID) within a snapshot; the
// owner is named by its natural key, never by a row id (S8).
type MemberRecord struct {
	Owner      OwnerRef
	MemberKind string
	MemberID   string
	// Weight is in [0, 1].
	Weight float64
	Tier   string
	Reason string
}
