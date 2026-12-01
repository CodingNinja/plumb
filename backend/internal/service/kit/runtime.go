package kit

import (
	"context"
	"log/slog"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// Runtime is what the daemon gives the service (implemented by internal/daemon, mp-03).
type Runtime interface {
	// Repos lists the registered repositories in the ledger's order (S9, S10).
	Repos(ctx context.Context, page store.Page) ([]Repo, store.Cursor, error)
	// Repo returns one registered repository. An id that is not registered (or does not parse) fails with an
	// error wrapping ErrRepoMissing. An offline repository is returned: its Status says offline.
	Repo(ctx context.Context, id string) (Repo, error)
	// Ledger is the ledger store. Stores that later milestones add to the ledger (a JudgmentStore) are reached
	// with As on it.
	Ledger() store.LedgerStore
	Clock() clock.Clock
	Logger() *slog.Logger
	// Events carries the runtime's own events (index progress, status changes) to topic sources.
	Events() Events
}

// Repo is one registered repository as the runtime serves it.
type Repo interface {
	ID() repo.RepoID
	// Record is the repository's ledger row.
	Record() store.Repository
	// Index is the repository's index handle. Engine stores that land later (FindingReader, ScoreReader,
	// GraphReader, ClaimStore) are reached with As on it, so this interface does not change when they land.
	Index() store.IndexReader
	// Readers are the index's reader interfaces.
	Readers() Readers
	// Source reads the repository (S27, the only repository reader). Reads of an offline repository fail with an
	// error wrapping ErrRepoMissing.
	Source() repo.Full
	Status() Status
	// ActiveWorktree is the root passed to pipeline.Deps.ActiveWorktree: the worktree the user has open, whose
	// snapshot is the working_tree scope. "" means the main checkout (Record's Facts.WorktreeRoot).
	ActiveWorktree() string
	// Reconcile queues a deep reconcile job (S28) and returns its id.
	Reconcile(ctx context.Context) (jobID string, err error)
	// SetWatching pauses or resumes watching; the state survives a restart.
	SetWatching(ctx context.Context, paused bool) error
}

// Readers are the store reader interfaces of one repository's index.
type Readers struct {
	Index       store.IndexReader
	Documents   store.DocumentReader
	Contents    store.ContentReader
	Overlays    store.OverlayReader
	Resolutions store.LinkResolutionReader
	Feed        store.ChangeFeed
}

// As returns v as a T when it implements T: how a handler reaches a store a later milestone adds to the same
// handle (for example As[store.FindingReader](r.Index())). ok is false until that store exists.
func As[T any](v any) (t T, ok bool) {
	t, ok = v.(T)
	return t, ok
}

// RepoState is a repository's runtime state (an open string: clients show unknown ones generically).
type RepoState string

// The runtime states.
const (
	StateIndexing RepoState = "indexing"
	StateIdle     RepoState = "idle"
	StatePaused   RepoState = "paused"
	StateOffline  RepoState = "offline"
	StateFailed   RepoState = "failed"
	// StateNeedsUpgrade: the repository's saved results were made by another version of Plumb and can't be used as
	// they are. They stay readable; the user chooses when to rebuild them (repos.upgradeIndex).
	StateNeedsUpgrade RepoState = "needs_upgrade"
	// StateNewerVersion: the saved results were made by a newer version of Plumb. Nothing is changed or offered.
	StateNewerVersion RepoState = "newer_version"
)

// Status is a repository's runtime status.
type Status struct {
	State RepoState
	// Phase names the pipeline pass running while indexing.
	Phase string
	// Done and Total count the running job's work units; Total is 0 when unknown.
	Done, Total int64
	// JobID is the running job's id, if any.
	JobID string
	// LastError is the last job's failure (State failed); never shown to a client verbatim.
	LastError string
	// IndexedAt is when the last job finished; zero if never.
	IndexedAt time.Time
	// ChecksIncomplete are the snapshots whose latest derive could not run every engine (one failed, or its input
	// did), by snapshot view id (store.SnapshotKey.ViewID), with the engines not computed. Their findings and Today
	// queue may be missing items; empty when every snapshot is complete.
	ChecksIncomplete map[string][]string
	// Settling are the snapshots whose checks are running now, by snapshot view id: what they show is the previous
	// result until the checks finish and publish together (decisions/b2-46-settled.md).
	Settling []string
}

// Event is one runtime event for a topic. Key scopes it (for example a repository id; "" for all repositories).
type Event struct {
	Topic gen.Topic
	Key   string
	Kind  gen.EventKind
	Data  gen.EventData
}

// Events fans runtime events out to listeners.
type Events interface {
	// Publish delivers ev to every listener of its topic and key; it never blocks on a slow listener.
	Publish(ctx context.Context, ev Event)
	// Listen starts listening to topic events with key. Listen before taking a snapshot, so no event is missed.
	Listen(topic gen.Topic, key string) Listener
}

// Listener receives the events of one topic and key.
type Listener interface {
	// C delivers the events in publish order. It is closed after Close, or when the listener fell behind and
	// events were dropped (then Lost reports true and the subscription should reset).
	C() <-chan Event
	Lost() bool
	Close()
}
