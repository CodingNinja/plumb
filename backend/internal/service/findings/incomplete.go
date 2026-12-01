package findings

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// incompleteOf is the engines the repository's latest derive of snap could not run (kit.Status.ChecksIncomplete);
// nil when every engine ran.
func incompleteOf(r kit.Repo, snap *store.Snapshot) []string {
	return r.Status().ChecksIncomplete[snap.Key.ViewID()]
}

// checksIncomplete are the repositories whose Today snapshot (the default) was not fully checked: their queue and
// findings may be missing items, so Today must not say nothing needs the user (decisions/b2-36-missing-content.md).
func checksIncomplete(ctx context.Context, repos []kit.Repo) ([]gen.ChecksIncomplete, error) {
	var out []gen.ChecksIncomplete
	for _, r := range repos {
		if len(r.Status().ChecksIncomplete) == 0 {
			continue
		}
		snap, err := defaultSnapshot(ctx, r)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		engines := incompleteOf(r, &snap)
		if len(engines) == 0 {
			continue
		}
		name := r.Record().DisplayName
		if name == "" {
			name = r.ID().String()
		}
		label := snapshotLabel(snap.Key)
		if label == "" {
			label = name
		}
		out = append(out, gen.ChecksIncomplete{
			RepoID: r.ID().String(), RepoName: name, Snapshot: label, Engines: slices.Clone(engines),
			Reason: incompleteReason(label, len(engines)),
		})
	}
	return out, nil
}

// incompleteReason is the Activity sentence of an incomplete check.
func incompleteReason(label string, n int) string {
	what := "checks"
	if n == 1 {
		what = "check"
	}
	return fmt.Sprintf("A check of %s stopped with an error, so %d %s did not run. Plumb tries again on the next change, or use Try Again.", label, n, what)
}

// incompleteHeadline replaces "Nothing needs you today." when the queue is empty only because checks did not run.
func incompleteHeadline(inc []gen.ChecksIncomplete) gen.TodayHeadline {
	return gen.TodayHeadline{
		Template: gen.HeadlineTemplateChecksIncomplete, Counts: map[string]int64{"needs_you": 0},
		Text: fmt.Sprintf("Plumb couldn't finish checking %s.", inc[0].Snapshot),
	}
}

// snapshotLabel names a snapshot the way the user knows it: the branch (main), the worktree's folder, a short
// commit; "" for a plain folder (the repository's own name is the label then).
func snapshotLabel(k store.SnapshotKey) string {
	switch k.Kind {
	case store.SnapshotFolder:
		return ""
	case store.SnapshotWorktree:
		return filepath.Base(k.Name)
	case store.SnapshotCommit:
		return k.Name[:min(len(k.Name), 8)]
	default:
		return strings.TrimPrefix(strings.TrimPrefix(k.Name, "refs/heads/"), "origin/")
	}
}
