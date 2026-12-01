package store

import (
	"context"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
)

// MaxDocDirectives is the most directives one ReplaceDocDirectives accepts (S10). The directives of one (content, doc)
// pair are one step and a step is never split.
const MaxDocDirectives = 10_000

// MaxSnapshotStacks is the most stacks one ReplaceStacks accepts (S10).
const MaxSnapshotStacks = 50_000

// DirectiveStore is the store of instruction directives and effective instruction stacks (tables directives and
// instruction_stacks, §9.2).
type DirectiveStore interface {
	DirectiveWriter
	DirectiveReader
}

// DirectiveWriter writes the directive rows of one repository's index. Directives are content-addressed per (content,
// doc), like claims: a re-extraction replaces the rows of its pair and no other. Stacks belong to a snapshot. Writes
// follow the unit-of-work contract of this package: applied in order, each step atomic with its change-feed row (S4)
// and applied on the repository's writer lane (S31). Every write is idempotent, so a re-run completes an interrupted one.
type DirectiveWriter interface {
	// Update runs fn, which records writes on the DirectiveTx, and then applies them. If fn returns an error, or a
	// call on the DirectiveTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(DirectiveTx) error) error
}

// DirectiveTx is the write handle of one DirectiveWriter.Update. It is valid only until fn returns, and nothing is
// read inside it. Feed entities (S4): "directives" (entity id "<content oid>/<doc uid>", view primary) and
// "instruction_stacks" (entity id the snapshot's SnapshotKey, the snapshot's feed view), one row per replace.
type DirectiveTx interface {
	// ReplaceDocDirectives makes the stored directives of (content oid, doc uid) exactly directives. A duplicate
	// (Key, Line), an invalid enum value, a missing key or text, a line below 1 or an unknown content fails; an
	// unknown content fails with ErrNotFound when applied.
	ReplaceDocDirectives(oid core.ContentOID, doc core.DocUID, directives iter.Seq[DirectiveRecord]) error
	// ReplaceStacks makes the instruction stacks of the snapshot exactly stacks. A duplicate (Agent, Directory), an
	// empty agent, a negative token estimate or an entry without a doc id or path is rejected. An unknown snapshot
	// fails with ErrNotFound when applied.
	ReplaceStacks(key SnapshotKey, stacks iter.Seq[StackRecord]) error
}

// DirectiveReader reads what DirectiveWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next
// page, empty after the last. No method returns a row id (S8).
type DirectiveReader interface {
	// DirectivesOfDoc lists the directives stored for (content oid, doc uid) by line, then key.
	DirectivesOfDoc(ctx context.Context, oid core.ContentOID, doc core.DocUID, page Page) ([]DirectiveRecord, Cursor, error)
	// Directives lists the directives of the snapshot's documents (each document's current content) that match f,
	// ordered by doc uid, line, then key. An unknown snapshot fails with ErrNotFound.
	Directives(ctx context.Context, key SnapshotKey, f DirectiveFilter, page Page) ([]DirectiveRecord, Cursor, error)
	// Stacks lists the snapshot's stacks of agent and directory ("" for any), ordered by agent, then directory.
	// An unknown snapshot fails with ErrNotFound.
	Stacks(ctx context.Context, key SnapshotKey, agent, dir string, page Page) ([]StackRecord, Cursor, error)
}

// The modalities of a directive (directives.modality).
const (
	ModalityMust    = "must"
	ModalityMustNot = "must_not"
	ModalityShould  = "should"
	ModalityPrefer  = "prefer"
	ModalityAvoid   = "avoid"
	ModalityInfo    = "info"
)

// AnyAgent is the agent entry of a directive that applies to every agent.
const AnyAgent = "*"

// DirectiveFilter selects directives. The fields are combined with AND.
type DirectiveFilter struct {
	// Agent keeps the directives that apply to it: those listing it or AnyAgent. Empty means every directive.
	Agent string
	// Scope, when set, keeps the directives whose ScopeGlob is exactly *Scope; a pointer to "" selects the
	// directives without a scope. Nil means every scope.
	Scope *string
}

// DirectiveRecord is a directives row. Its natural key is (doc uid, Key, Line); there is no row id (S8). On write the
// content and doc come from the call; on read ContentOID and Doc are set.
type DirectiveRecord struct {
	ContentOID core.ContentOID
	Doc        core.DocUID
	// Key is directive_key, sha256(doc uid + normalised text) (§9.1.1).
	Key  string
	Text string
	Line int
	// Modality is one of the Modality constants.
	Modality string
	// Subject is the normalised noun phrase, "" when none.
	Subject string
	// SubjectTokens are the lexicon hits: package managers, frameworks, commands, paths.
	SubjectTokens []string
	// ScopeGlob is the file directory or .mdc glob the directive is scoped to, "" for none.
	ScopeGlob string
	// Agents lists the agents the directive applies to; AnyAgent for all. Never empty on read.
	Agents []string
	// IsAbsolute is true for never/always without scope, condition or expiry.
	IsAbsolute bool
	// Origin is "human", "agent" or "unknown" ("" is stored as no origin).
	Origin       string
	OriginCommit core.ObjectID
	OriginTime   time.Time
	RuleID       string
}

// StackRecord is an instruction_stacks row: the effective stack of one agent in one directory. Its natural key is
// (Agent, Directory) within a snapshot.
type StackRecord struct {
	Agent, Directory string
	// Entries are the documents of the stack, in the order the agent reads them.
	Entries   []StackEntry
	TokensEst int
}

// StackEntry is one document of a stack.
type StackEntry struct {
	Doc           core.DocUID
	Path          string
	TokensEst     int
	Imports       []string
	BrokenImports []string
}
