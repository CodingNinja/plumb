package daemon

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/files"
)

// The index-version check (ix-01, decisions/ix-01-index-version.md). Three outcomes, decided in one place
// (indexVerdict): the repository's saved results are current (or only need the quiet migrations, which opening runs),
// invalid (another epoch, unreadable, a migration that fails: read-only until the user chooses to rebuild), or made
// by a newer Plumb (never touched). Derive-engine and adapter version changes are not here: pipeline.Versions
// differing from the stored ones re-derives in the background with no prompt (coldIfNeeded).

// ErrNeedsUpgrade and ErrNewerVersion are what a job refused while the saved results cannot be written wraps.
var (
	ErrNeedsUpgrade = kit.ErrNeedsUpgrade
	ErrNewerVersion = kit.ErrNewerVersion
)

// indexVerdict is the single decision about x: the file's own verdict, then (for a current file) whether the derive
// versions it recorded are ahead of this build's, which only a newer Plumb writes.
func (d *Daemon) indexVerdict(ctx context.Context, x *files.IndexFile) files.Verdict {
	v := x.Verdict()
	if !v.Current() {
		return v
	}
	stored, ok, err := storedVersions(ctx, x.DB())
	if err != nil || !ok {
		return v
	}
	current, err := pipeline.BuiltinVersions(d.cfg.Selector)
	if err != nil {
		return v
	}
	if stored.NewerThan(current) {
		return files.Verdict{Kind: files.IndexNewer, Reason: files.ReasonNewerEngines}
	}
	return v
}

// stateOf is the runtime state a non-current verdict shows.
func stateOf(v files.Verdict) kit.RepoState {
	if v.Kind == files.IndexNewer {
		return kit.StateNewerVersion
	}
	return kit.StateNeedsUpgrade
}

// blockedErr is the error a job gets while the saved results cannot be written; nil when they can.
func (rt *RepoRuntime) blockedErr() error {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return blockedErrOf(rt.verdict)
}

func blockedErrOf(v files.Verdict) error {
	switch {
	case v.Current():
		return nil
	case v.Kind == files.IndexNewer:
		return ErrNewerVersion
	}
	return ErrNeedsUpgrade
}

// upgradeError marks a failed rebuild whose old results are back (or never left): the repository goes back to
// "needs rebuilding", not to "failed".
type upgradeError struct{ err error }

func (e *upgradeError) Error() string { return "daemon: rebuild: " + e.err.Error() }
func (e *upgradeError) Unwrap() error { return e.err }

// UpgradeIndex queues the rebuild of the repository's saved results the user agreed to (repos.upgradeIndex) and
// returns its job id. It refuses results made by a newer Plumb, and results that need no rebuild.
func (rt *RepoRuntime) UpgradeIndex(context.Context) (string, error) {
	rt.mu.Lock()
	v, busy := rt.verdict, rt.upgrading
	rt.mu.Unlock()
	switch {
	case v.Kind == files.IndexNewer:
		return "", ErrNewerVersion
	case v.Current():
		return "", kit.ErrNoUpgradeNeeded
	case busy:
		return "", ErrQueueFull
	}
	rt.mu.Lock()
	rt.upgrading = true
	rt.mu.Unlock()
	id, err := rt.enqueue(&queued{open: true, upgrade: true})
	if err != nil {
		rt.mu.Lock()
		rt.upgrading = false
		rt.mu.Unlock()
		return id, err
	}
	// Say so at once: the repository is rebuilding, not waiting, from the moment the user's request is accepted.
	rt.mu.Lock()
	rt.status.State, rt.status.Phase, rt.status.LastError = kit.StateIndexing, PhaseCold, ""
	rt.notifyLocked()
	rt.mu.Unlock()
	return id, nil
}

// upgradeAndIndex is the upgrade job: back the old results up and swap in fresh ones, then cold-index them like a
// first index. If that fails (not when the daemon is shutting down) the old results are put back. The repository's
// Human judgments live in the ledger, so they are untouched.
func (rt *RepoRuntime) upgradeAndIndex(jobID string) error {
	backup, err := rt.x.Upgrade(rt.ctx)
	if err != nil {
		return &upgradeError{err}
	}
	rt.log.InfoContext(rt.ctx, "daemon: the old saved results were backed up and a fresh set is being built", "backup", backup)
	rt.mu.Lock()
	rt.verdict = files.Verdict{Kind: files.IndexCurrent}
	rt.mu.Unlock()
	rt.act.note(textBackedUp)
	err = rt.ensureOpen()
	if err == nil {
		err = rt.coldIfNeeded(jobID)
	}
	if err == nil || rt.ctx.Err() != nil || errors.Is(err, errOffline) {
		// Done, or interrupted: a restart indexes the fresh file again and the backup stays. An offline folder
		// leaves the fresh, empty results waiting for it, as a first index would.
		return err
	}
	if rerr := rt.x.Restore(rt.ctx, backup); rerr != nil {
		return fmt.Errorf("%w (and the old results could not be put back: %w)", err, rerr)
	}
	rt.mu.Lock()
	rt.verdict = files.Verdict{Kind: files.IndexInvalid, Reason: files.ReasonUpgradeFailed}
	rt.mu.Unlock()
	rt.act.note(textRestored)
	return &upgradeError{err}
}
