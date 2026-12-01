package store

import (
	"context"
	"errors"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
)

// LedgerSnapshotReader reads the ledger rows the L2 engines need as one value (§10.0: L2 depends on the ledger
// snapshot and as_of only). The ledger belongs to the user, not to a repository's index, so this reads the ledger
// store and never the index.
type LedgerSnapshotReader interface {
	// Snapshot reads every row kind of ledgerview.Rows for repoID in ONE read transaction, so the engines of a pass
	// see one consistent state, and returns it as a ledgerview.Snapshot (sorted, deep-copied). A repository with
	// no ledger rows yields an empty snapshot, not an error. The snapshot is bounded by the ledger's size, which
	// is why it is one value and not a stream (S10: the ledger holds judgments, not documents).
	Snapshot(ctx context.Context, repoID repo.RepoID) (*ledgerview.Snapshot, error)
}

// MaxSnapshotRowsPerKind bounds every row kind of a snapshot (S10). The ledger holds judgments, not documents: the
// large profile has a few thousand rows of the biggest kind, so this is far above any real repository
// (decisions/m4-11-snapshot-bounds.md).
const MaxSnapshotRowsPerKind = 200_000

// ErrSnapshotTooLarge means a repository has more than MaxSnapshotRowsPerKind rows of one kind; the message names
// the kind. The reader returns it instead of a partial snapshot.
var ErrSnapshotTooLarge = errors.New("store: ledger snapshot too large")
