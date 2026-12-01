package store

import "time"

// The unit-of-work contract (AM1 §4.5, §12 S4 and S31). Every write to a store goes through an Update call of the
// form Update(ctx, func(tx) error) error, never through a transaction the caller opens:
//
//   - A unit is atomic. If the function returns an error (or panics), everything the unit wrote, change-feed rows
//     included, is undone and Update returns that error. Units that share a backend transaction with it are not
//     affected.
//   - Units of one database file are applied one at a time, in the order the store accepted them, on that file's
//     single writer lane. A caller that waits for each Update before starting the next sees its units applied in
//     its own order. There is no lock across files and no unit writes two files.
//   - Update returns only once the unit is durable at the file's durability level (or has failed). A backend may
//     batch several callers' units into one commit; it must not let a slow batch hold an unbounded queue: when the
//     lane is full, Update blocks until the unit is accepted or ctx ends (back-pressure).
//   - A caller whose ctx ends before its unit starts gets ctx's error and the unit never runs. Once a unit has
//     started it runs to the end; the function sees a context without cancellation.
//   - The function must not keep the transaction handle after it returns, start another Update on the same lane
//     (that would wait for itself), or block on anything but its own store calls.
//   - Every authoritative write emits its change-feed rows inside the unit (S4, Emitter). Nothing runs "after
//     commit": the lane only wakes ChangeFeed.Wait callers, who read the feed.

// Emitter is the part of a unit of work that appends to the change feed (S4).
type Emitter interface {
	// Emit appends c to the change feed in the unit's transaction. A zero At is stamped from the store's injected
	// clock (S14). It fails, and the unit should return the error, if c lacks a field the feed requires or sets one
	// the feed does not keep.
	Emit(c Change) error
}

// ChangeOp is what happened to an entity.
type ChangeOp string

// The change operations; they match the change_feed op CHECK of both feeds.
const (
	OpUpsert ChangeOp = "upsert"
	OpDelete ChangeOp = "delete"
)

// Valid reports whether op is one of the constants above.
func (op ChangeOp) Valid() bool { return op == OpUpsert || op == OpDelete }

// Change is one change-feed row. One type serves both feeds:
//
//   - the index feed (index.sqlite, one per repository) keeps RepoID, ViewID, EntityKind, EntityID, Op, ContentHash
//     and At; RepoID and ViewID are required, OrgID and ActorID must be empty;
//   - the ledger feed (ledger.sqlite) keeps OrgID, RepoID, EntityKind, EntityID, Op, ActorID and At; OrgID is
//     required, RepoID is empty for rows outside any repository and ActorID for system writes, ViewID and
//     ContentHash must be empty.
//
// EntityKind, EntityID and a valid Op are required in both.
type Change struct {
	// Seq is the row's position in its feed. The feed sets it when reading; it is ignored by Emit.
	Seq int64
	// OrgID is the organisation the change belongs to (ledger only).
	OrgID string
	// RepoID is the repository the change belongs to.
	RepoID string
	// ViewID is the repository view: "primary", "branch:<name>" or "worktree:<id>" (index only).
	ViewID string
	// EntityKind names the kind of entity (for example the ledger table) and EntityID its key.
	EntityKind string
	EntityID   string
	// Op is what happened to the entity.
	Op ChangeOp
	// ContentHash is the entity's content hash after an upsert, empty for a delete (index only).
	ContentHash string
	// ActorID is the principal who made the change, empty for system writes (ledger only).
	ActorID string
	// At is when the change happened, in UTC; feeds store Unix milliseconds.
	At time.Time
}
