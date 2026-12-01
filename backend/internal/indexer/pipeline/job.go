package pipeline

import (
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/repo"
)

// EngineVersion is the version of the pipeline's derived output: bump it whenever a pass (gitingest, snapshots,
// docs, links, reattach) can write different rows for the same repository state. A job planned under another
// version runs as a deep job, because every snapshot's rows may need rewriting.
const EngineVersion = 2

// Versions are what a job was planned under (S26).
type Versions struct {
	// Engine is EngineVersion at planning time.
	Engine int `json:"engine"`
	// Adapters maps every adapter id to its version at planning time (content.Selector.Versions).
	Adapters map[contract.ID]int `json:"adapters"`
	// Engines maps every derive engine's name to its Spec.Version at planning time, so a version bump re-derives.
	Engines map[string]int `json:"engines,omitempty"`
}

// Equal reports whether v and o name the same versions.
func (v Versions) Equal(o Versions) bool {
	return v.Engine == o.Engine && maps.Equal(v.Adapters, o.Adapters) && maps.Equal(v.Engines, o.Engines)
}

// Job is one unit of indexing work as a plain value: it serialises with encoding/json/v2 and running it twice gives
// the result of running it once (S26).
type Job struct {
	Repo repo.RepoID    `json:"repo"`
	Kind change.JobKind `json:"kind"`
	// Worktree is the absolute root Paths are relative to; "" for the whole repository.
	Worktree string `json:"worktree,omitempty"`
	// Paths are the files (fast) or directories (subtree, storm) concerned; empty means everything.
	Paths    []core.RepoPath `json:"paths,omitempty"`
	Lane     change.Lane     `json:"lane,omitempty"`
	Periodic bool            `json:"periodic,omitempty"`
	Versions Versions        `json:"versions"`
}

// Change returns the change detection job j was made from.
func (j *Job) Change() change.Job {
	return change.Job{Repo: j.Repo, Kind: j.Kind, Worktree: j.Worktree, Paths: slices.Clone(j.Paths), Lane: j.Lane, Periodic: j.Periodic}
}

// plan is which steps a run takes.
type plan struct {
	ingest bool // gitingest (cold walk the first time, incremental afterwards)
	scoped bool // only the worktree snapshots the job names; no default snapshot work
	full   bool // derive every snapshot in full (a deep job; no dirty set)
}

// planFor returns the steps of kind k (§10.1 reconciliation table, S28).
func planFor(k change.JobKind) (plan, error) {
	switch k {
	case change.Fast, change.Subtree, change.Storm:
		return plan{scoped: true}, nil
	case change.GitMetadata, change.SnapshotSwitch:
		return plan{ingest: true}, nil
	case change.Deep, change.Relocate, change.ReplayImpossible:
		return plan{ingest: true, full: true}, nil
	default:
		return plan{}, fmt.Errorf("pipeline: unknown job kind %q", string(k))
	}
}
