package query

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/store"
)

// This file is the store-based door into the queries, for callers that hold a repository's store readers rather
// than its files.Files bundle: the plumb.v1 knowledge ops (m89-05) reach them through kit.Repo. Each entry point
// runs the same code as the Service method of the same name.

// ImpactStores are what ImpactOver reads.
type ImpactStores struct {
	Graph  store.GraphReader
	Docs   store.DocumentReader
	Scores store.ScoreReader
	// Source reads the diff of a range and the status of a worktree; it may be nil when the request uses neither.
	Source repo.Source
}

// ImpactOver is Service.Impact over the given stores; req.Snapshot must be set.
func ImpactOver(ctx context.Context, st *ImpactStores, req *ImpactRequest) (ImpactResult, error) {
	if st.Graph == nil || st.Docs == nil || st.Scores == nil {
		return ImpactResult{}, errors.Join(ErrDeps, errors.New("impact stores are incomplete"))
	}
	if (req.UseRange || req.WorkingTree != "") && st.Source == nil {
		return ImpactResult{}, errors.Join(ErrDeps, errors.New("impact source is nil"))
	}
	paths, err := ChangedPaths(ctx, st.Source, req)
	if err != nil {
		return ImpactResult{}, err
	}
	v := &graphView{graph: st.Graph, docs: st.Docs, score: st.Scores}
	return v.impact(ctx, req.Snapshot, req.Nodes, paths, req.MaxDocHops, req.Limit)
}

// ChangedPaths is the seed paths of an impact request: req.Paths, then the files of the range's diff (old paths of
// renames too), then the worktree's uncommitted changes, bounded at 10 pages of the store maximum. src may be nil
// when the request uses neither a range nor a worktree.
func ChangedPaths(ctx context.Context, src repo.Source, req *ImpactRequest) ([]string, error) {
	paths := slices.Clone(req.Paths)
	if req.UseRange {
		for ch, err := range src.Diff(ctx, req.RangeBase, req.RangeTip) {
			if err != nil {
				return nil, fmt.Errorf("query: diff: %w", err)
			}
			paths = append(paths, ch.Path.String())
			if !ch.OldPath.IsZero() {
				paths = append(paths, ch.OldPath.String())
			}
			if len(paths) > maxChangedPaths {
				return nil, ErrTooManyChanges
			}
		}
	}
	if req.WorkingTree != "" {
		for s, err := range src.Status(ctx, req.WorkingTree) {
			if err != nil {
				return nil, fmt.Errorf("query: status: %w", err)
			}
			paths = append(paths, s.Path.String())
			if len(paths) > maxChangedPaths {
				return nil, ErrTooManyChanges
			}
		}
	}
	return paths, nil
}

// maxChangedPaths bounds one impact request's seeds (S10), as Service.Impact does.
const maxChangedPaths = store.MaxLimit * 10

// ErrTooManyChanges is returned when a change touches more files than one impact run analyses.
var ErrTooManyChanges = errors.New("query: the change touches too many files to analyse; narrow it to a range or paths")

// CheckPriorOver is Service.CheckPriorDecisions over a decision reader and a snapshot. truncated is the corpus's
// Truncated: more rejected knowledge exists than one check compares.
func CheckPriorOver(ctx context.Context, r store.DecisionReader, key store.SnapshotKey, text string, paths []string) (matches []PriorMatch, truncated bool, err error) {
	spy := &corpusSpy{DecisionReader: r}
	matches, err = checkPrior(ctx, spy, key, text, paths)
	return matches, spy.truncated, err
}

// corpusSpy remembers whether the prior corpus it read was truncated.
type corpusSpy struct {
	store.DecisionReader
	truncated bool
}

func (c *corpusSpy) PriorCorpus(ctx context.Context, key store.SnapshotKey) (store.PriorCorpus, error) {
	pc, err := c.DecisionReader.PriorCorpus(ctx, key)
	c.truncated = pc.Truncated
	return pc, err
}

// CapsuleOver is Service.Capsule over readers the caller opened (OpenCapsuleReaders); req.Snapshot must be set and
// asOf is the header time (the caller's clock, truncated to the minute).
func CapsuleOver(ctx context.Context, r *CapsuleReaders, asOf time.Time, req *CapsuleRequest) (CapsuleResult, error) {
	if r == nil || r.Subsystems == nil {
		return CapsuleResult{}, errors.Join(ErrDeps, errors.New("capsule readers are incomplete"))
	}
	sub, err := resolveSubsystem(ctx, r, req.Snapshot, req)
	if err != nil {
		return CapsuleResult{}, err
	}
	label := req.Label
	if label == "" {
		label = req.Snapshot.Name
	}
	corpus, err := LoadCapsuleCorpus(ctx, r, req.Snapshot, CapsuleMeta{Snapshot: label, AsOf: asOf.Truncate(time.Minute), Ledger: req.Ledger})
	if err != nil {
		return CapsuleResult{}, err
	}
	in, err := corpus.InputsFor(ctx, &sub, req.Paths)
	if err != nil {
		return CapsuleResult{}, err
	}
	MaskCapsuleInputs(&in)
	return CapsuleResult{Subsystem: sub.Key, Capsule: capsule.Build(&in, req.BudgetTokens)}, nil
}
