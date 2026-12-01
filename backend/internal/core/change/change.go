// Package change is the change detection seam (AM1 §12 S28). Native watch backends (FSEvents, inotify,
// ReadDirectoryChangesW), polling and the reconcile triggers all sit behind Source and produce Jobs; nothing here is
// FSEvents-specific, so push webhooks from a forge can later feed the same pipeline.
package change

import (
	"context"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// The detection rules (§10.1). The equal watch constants are checked by a test.
const (
	// Latency is how long a backend coalesces events before delivering a batch (= watch.DefaultLatency).
	Latency = 100 * time.Millisecond
	// StormPaths changed paths within StormWindow start storm mode: record the dirty top-level directories, wait
	// StormQuiet of quiet, then reconcile those directories as one P1 job.
	StormPaths  = 5000
	StormWindow = 2 * time.Second
	StormQuiet  = 1500 * time.Millisecond
	// PollInterval is the fast reconcile period on a volume watched by polling (network volumes).
	PollInterval = 120 * time.Second
	// FastReconcileEvery is the periodic fast reconcile while running.
	FastReconcileEvery = 10 * time.Minute
	// DeepReconcileEvery is the daily deep reconcile.
	DeepReconcileEvery = 24 * time.Hour
	// MaxExclusions is the most excluded roots a target may name (= watch.MaxExclusions, the FSEvents limit).
	MaxExclusions = 8
)

// GitMetadataSignals returns the paths in the git common dir whose changes are git metadata signals (§10.1), as
// globs relative to the common dir. logs/HEAD is the best single trigger. objects/** is always ignored.
func GitMetadataSignals() []string {
	return []string{"HEAD", "logs/HEAD", "refs/**", "packed-refs", "worktrees/*/HEAD", "index"}
}

// JobKind is what a job asks the indexer to do.
type JobKind string

// The job kinds.
const (
	Fast             JobKind = "fast"              // re-index the named paths
	Deep             JobKind = "deep"              // daily deep reconcile of the whole repository
	Subtree          JobKind = "subtree"           // reconcile the named directories (events were dropped)
	Storm            JobKind = "storm"             // reconcile the dirty top-level directories a storm touched
	SnapshotSwitch   JobKind = "snapshot_switch"   // HEAD moved during a storm: switch snapshots, don't reprocess
	GitMetadata      JobKind = "git_metadata"      // refs, HEAD, packed-refs or the index changed
	Relocate         JobKind = "relocate"          // a root moved or vanished: resolve its locator
	ReplayImpossible JobKind = "replay_impossible" // the checkpoint cannot be replayed: fast reconcile everything
)

// Valid reports whether k is a known kind.
func (k JobKind) Valid() bool {
	switch k {
	case Fast, Deep, Subtree, Storm, SnapshotSwitch, GitMetadata, Relocate, ReplayImpossible:
		return true
	default:
		return false
	}
}

// Lane is the scheduling lane a job runs in (§8.5). Change detection produces only the live and bulk lanes.
type Lane string

// The lanes change detection uses.
const (
	P1 Lane = "P1" // live: file changes, new commits
	P2 Lane = "P2" // bulk: reconcile
)

// Job is one unit of work for the indexer.
type Job struct {
	Repo repo.RepoID
	Kind JobKind
	// Worktree is the absolute root Paths are relative to; "" for a job about the whole repository.
	Worktree string
	// Paths are the files (Fast) or directories (Subtree, Storm) concerned; empty means everything.
	Paths []core.RepoPath
	Lane  Lane
	// Periodic marks the 10-minute safety check, so the indexer may end it quietly when nothing changed.
	Periodic bool
}

// Checkpoint is what a subscription can resume from, persisted with the repository (repositories.fsevents_last_id
// and the volume identity). It mirrors watch.Resume. A backend without replay leaves it zero.
type Checkpoint struct {
	EventID uint64
	Volumes []string // one volume identity per root, in Target.Roots order; a change means no replay
}

// Target is what to watch for one repository.
type Target struct {
	Repo       repo.RepoID
	Roots      []string    // absolute: the main worktree and each linked worktree
	CommonDir  string      // absolute git common dir, watched for metadata signals; "" for a plain folder
	Exclusions []string    // absolute, at most MaxExclusions: the heaviest roots chosen at add time
	Since      *Checkpoint // nil: start fresh (a launch then does a fast reconcile)
	Volume     repo.VolumeKind
}

// Trigger is an outside event that asks for a reconcile (§10.1 reconciliation table).
type Trigger string

// The triggers.
const (
	Launch   Trigger = "launch"   // after the first frame: replay since the checkpoint, else fast reconcile
	Wake     Trigger = "wake"     // the machine woke: fast reconcile
	Mount    Trigger = "mount"    // a volume mounted: fast reconcile
	Periodic Trigger = "periodic" // every FastReconcileEvery: fast reconcile
	Daily    Trigger = "daily"    // every DeepReconcileEvery: deep reconcile
)

// Valid reports whether t is a known trigger.
func (t Trigger) Valid() bool {
	switch t {
	case Launch, Wake, Mount, Periodic, Daily:
		return true
	default:
		return false
	}
}

// Source turns a repository's changes into jobs (S28). Implementations must be safe for concurrent use.
type Source interface {
	// Watch starts watching t. Bad targets (relative roots, too many exclusions) fail here.
	Watch(ctx context.Context, t Target) (Subscription, error)
}

// Subscription is one watched repository.
type Subscription interface {
	// Jobs delivers the planned jobs. It closes after Close or when the Watch context ends.
	Jobs() <-chan Job
	// Trigger reports an outside event; the subscription answers with the jobs the rules call for.
	Trigger(t Trigger)
	// Checkpoint is the point to resume from after the jobs delivered so far.
	Checkpoint() Checkpoint
	// Close stops watching. It is idempotent.
	Close() error
}
