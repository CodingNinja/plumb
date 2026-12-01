package history

import (
	"bytes"
	"context"
	"errors"
	"iter"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// Walker walks commit history with one `git log` per pass (§10.2), in lane P3. It never fetches and never writes.
type Walker struct {
	runner contract.Runner
	facts  repo.Facts
}

// NewWalker returns a walker over the repository described by facts (WorktreeRoot, DefaultRef and PartialClone are
// the fields it reads).
func NewWalker(runner contract.Runner, facts repo.Facts) *Walker { //nolint:gocritic // hugeParam: Facts is a small value type held once.
	return &Walker{runner: runner, facts: facts}
}

func (w *Walker) logArgs() []string {
	// No --numstat: it makes git diff the contents of every changed file in every commit, and the indexer wants line
	// counts only for the files whose kind it uses; it asks for those through LineCounter.
	args := []string{"log", "-z", "--raw"}
	if w.facts.PartialClone {
		args = append(args, "--no-renames")
	} else {
		args = append(args, "-M50%")
	}
	return append(args, "--no-abbrev", "--no-ext-diff", "--no-textconv", "--diff-merges=first-parent", logFormat)
}

func (w *Walker) invocation(args []string) contract.Invocation {
	return contract.Invocation{Worktree: w.facts.WorktreeRoot, Args: args, Lane: contract.P3}
}

// ColdWalk yields the default branch along its first parents, newest first, so the timeline is usable at once; then
// every other commit reachable from a branch, remote branch or tag, streamed newest first. Refs outside
// those (refs/stash, refs/notes) are not walked. Each commit is yielded once.
func (w *Walker) ColdWalk(ctx context.Context) iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		seen := map[core.ObjectID]struct{}{}
		if ref := w.facts.DefaultRef; ref != "" {
			for e, err := range w.commits(ctx, append(w.logArgs(), "--first-parent", ref, "--")) {
				if err != nil {
					yield(Entry{}, err)
					return
				}
				seen[e.Commit.OID] = struct{}{}
				if !yield(e, nil) {
					return
				}
			}
		}
		// Every other commit, streamed newest first by one `git log` (no up-front rev-list of every commit id: a caller
		// that has reached its stop condition just stops reading and git is told to stop). Commits the first-parent
		// pass yielded are skipped.
		args := append(w.logArgs(), "--branches", "--remotes", "--tags", "--")
		for e, err := range w.commits(ctx, args) {
			if err != nil {
				yield(Entry{}, err)
				return
			}
			if _, done := seen[e.Commit.OID]; done {
				continue
			}
			if !yield(e, nil) {
				return
			}
		}
	}
}

// CountCommits counts the commits reachable from any branch, remote branch or tag with one `git rev-list --count`
// (one process, no ids read), so the history window can be decided once at the first index.
func (w *Walker) CountCommits(ctx context.Context) (int, error) {
	out, err := w.runner.Run(ctx, w.invocation([]string{"rev-list", "--count", "--branches", "--remotes", "--tags"}))
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out.Stdout)))
	if err != nil {
		return 0, malformed("rev-list --count", "%v", err)
	}
	return n, nil
}

// Incremental yields `git log <newTips> ^<oldTips>`: the commits that became reachable, newest first. That also
// handles rebases and force-pushes. An old tip git no longer has (collected after a force-push) is dropped by
// retrying without the exclusions, so the caller may see commits it already stores; upserting by oid makes that
// harmless.
func (w *Walker) Incremental(ctx context.Context, newTips, oldTips []core.ObjectID) iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		if len(newTips) == 0 {
			return
		}
		old, err := w.presentTips(ctx, oldTips)
		if err != nil {
			yield(Entry{}, err)
			return
		}
		args := append(w.logArgs(), revs(newTips, "")...)
		args = append(args, revs(old, "^")...)
		failed := false
		for e, err := range w.commits(ctx, append(args, "--")) {
			if err != nil {
				if len(old) > 0 && isMissingObject(err) {
					failed = true
					break
				}
				yield(Entry{}, err)
				return
			}
			if !yield(e, nil) {
				return
			}
		}
		if !failed {
			return
		}
		for e, err := range w.commits(ctx, append(append(w.logArgs(), revs(newTips, "")...), "--")) {
			if !yield(e, err) || err != nil {
				return
			}
		}
	}
}

// Unreachable lists the commits reachable from oldTips but no longer from newTips (rebased away or force-pushed
// over): the store sets is_reachable = 0 for them. It is empty when no old tip is left in the object store.
func (w *Walker) Unreachable(ctx context.Context, newTips, oldTips []core.ObjectID) ([]core.ObjectID, error) {
	old, err := w.presentTips(ctx, oldTips)
	if err != nil || len(old) == 0 {
		return nil, err
	}
	args := append([]string{"rev-list"}, revs(old, "")...)
	args = append(append(args, revs(newTips, "^")...), "--")
	out, err := w.runner.Run(ctx, w.invocation(args))
	if err != nil {
		if isMissingObject(err) {
			return nil, nil
		}
		return nil, err
	}
	var result []core.ObjectID
	for line := range bytes.SplitSeq(out.Stdout, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		oid, err := core.ParseObjectID(string(line))
		if err != nil {
			return nil, malformed("rev-list", "%v", err)
		}
		result = append(result, oid)
	}
	return result, nil
}

// presentTips filters the tips against the local object listing in a partial clone: naming an absent commit would
// let git lazily fetch it, so an absent old tip is treated like a collected one. Other repositories pass through.
func (w *Walker) presentTips(ctx context.Context, tips []core.ObjectID) ([]core.ObjectID, error) {
	if !w.facts.PartialClone || len(tips) == 0 {
		return tips, nil
	}
	// cat-file --batch-all-objects reads the pack and loose-object indexes only, so it cannot reach a promisor.
	inv := w.invocation([]string{"cat-file", "--batch-check=%(objectname)", "--batch-all-objects", "--unordered"})
	present := map[string]struct{}{}
	for record, err := range w.runner.Records(ctx, inv, '\n') {
		if err != nil {
			return nil, err
		}
		present[strings.ToLower(string(record))] = struct{}{}
	}
	var kept []core.ObjectID
	for _, tip := range tips {
		if _, ok := present[tip.String()]; ok {
			kept = append(kept, tip)
		}
	}
	return kept, nil
}

func revs(ids []core.ObjectID, prefix string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = prefix + id.String()
	}
	return out
}

func isMissingObject(err error) bool {
	exit, ok := errors.AsType[*contract.ExitError](err)
	if !ok {
		return false
	}
	s := exit.Stderr
	return strings.Contains(s, "bad object") || strings.Contains(s, "bad revision") ||
		strings.Contains(s, "unknown revision") || strings.Contains(s, "not a valid object")
}

// commits runs one log command and parses its records.
func (w *Walker) commits(ctx context.Context, args []string) iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		var parser logParser
		for record, err := range w.runner.Records(ctx, w.invocation(args), 0) {
			if err != nil {
				yield(Entry{}, err)
				return
			}
			e, err := parser.push(record)
			if err != nil {
				yield(Entry{}, err)
				return
			}
			if e != nil && !yield(*e, nil) {
				return
			}
		}
		last, err := parser.finish()
		if err != nil {
			yield(Entry{}, err)
			return
		}
		if last != nil {
			yield(*last, nil)
		}
	}
}
