package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/index"
)

// VerdictKind is what Assess says about an index file: the one place that decides (decisions/ix-01-index-version.md).
type VerdictKind string

const (
	// IndexCurrent: no file yet, or a file of this build's epoch whose pending migrations (if any) run quietly.
	IndexCurrent VerdictKind = "current"
	// IndexInvalid: a file this build cannot use as it is (another epoch, unreadable, corrupt, a migration that does
	// not run). It is served read-only where it can be read and replaced only when the user asks (Upgrade).
	IndexInvalid VerdictKind = "invalid"
	// IndexNewer: a file a newer Plumb wrote. It is never replaced, migrated or written.
	IndexNewer VerdictKind = "newer"
)

// Reason says why a Verdict is not current. It is for logs and tests; clients never see it.
type Reason string

// The reasons.
const (
	ReasonNone           Reason = ""
	ReasonOlderEpoch     Reason = "older_epoch"
	ReasonUnreadable     Reason = "unreadable"
	ReasonSchemaMismatch Reason = "schema_mismatch"
	ReasonMigrationFails Reason = "migration_failed"
	ReasonNewerEpoch     Reason = "newer_epoch"
	ReasonNewerSchema    Reason = "newer_schema"
	// ReasonNewerEngines is set by the daemon: the file's recorded derive versions are ahead of this build's.
	ReasonNewerEngines Reason = "newer_engines"
	// ReasonUpgradeFailed is set by the daemon after a rebuild that did not finish and was rolled back.
	ReasonUpgradeFailed Reason = "upgrade_failed"
)

// Verdict is the outcome of the index-version check.
type Verdict struct {
	Kind   VerdictKind
	Reason Reason
}

// Current reports whether the index can be opened and written as it is.
func (v Verdict) Current() bool { return v.Kind == "" || v.Kind == IndexCurrent }

// Assess decides, without writing anything, whether the index file at path is current (or only needs the quiet
// migrations), invalid, or made by a newer Plumb. A path with no file is current: a fresh index will be created.
func Assess(ctx context.Context, path string) Verdict {
	if _, err := os.Stat(path); err != nil {
		return Verdict{Kind: IndexCurrent}
	}
	db, err := infra.OpenReadOnly(ctx, path, infra.KindIndex)
	if err != nil {
		return Verdict{IndexInvalid, ReasonUnreadable}
	}
	defer func() { _ = db.Close() }()
	var epochText string
	if err := db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'schema_epoch'").Scan(&epochText); err != nil {
		return Verdict{IndexInvalid, ReasonUnreadable}
	}
	epoch, err := strconv.Atoi(epochText)
	switch {
	case err != nil:
		return Verdict{IndexInvalid, ReasonUnreadable}
	case epoch > index.Epoch:
		return Verdict{IndexNewer, ReasonNewerEpoch}
	case epoch != index.Epoch:
		return Verdict{IndexInvalid, ReasonOlderEpoch}
	}
	// Same epoch: older steps are migrated quietly, steps this build does not know mean a newer Plumb wrote it.
	_, err = migrate.Pending(ctx, db, index.Migrations())
	switch {
	case err == nil:
		return Verdict{Kind: IndexCurrent}
	case errors.Is(err, migrate.ErrNewerDatabase):
		return Verdict{IndexNewer, ReasonNewerSchema}
	case errors.Is(err, migrate.ErrChecksum):
		return Verdict{IndexInvalid, ReasonSchemaMismatch}
	}
	return Verdict{IndexInvalid, ReasonUnreadable}
}

// Verdict is the index's verdict as of its last open or swap.
func (x *IndexFile) Verdict() Verdict {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.verdict
}

// ErrNewerIndex means the index was made by a newer Plumb: Upgrade never touches such a file.
var ErrNewerIndex = errors.New("files: the index was made by a newer version of Plumb")

// ErrNoUpgradeNeeded means the index is current: there is nothing to upgrade.
var ErrNoUpgradeNeeded = errors.New("files: the index is current")

const backupPrefix = "index-backup-"

var placeholders atomic.Int64

// ServeEmpty replaces the database being served with an empty in-memory one. It is for an index that cannot be read
// at all (or whose readers cannot be built over it): the file on disk is not touched, Upgrade still replaces it.
func (x *IndexFile) ServeEmpty(ctx context.Context) error {
	db, err := x.placeholder(ctx)
	if err != nil {
		return err
	}
	x.mu.Lock()
	old := x.db
	x.db = db
	x.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}

func (x *IndexFile) placeholder(ctx context.Context) (*infra.DB, error) {
	name := fmt.Sprintf("plumb-empty-index-%s-%d", x.id, placeholders.Add(1))
	db, err := infra.OpenDB(ctx, name, infra.KindIndex, infra.OpenOptions{
		Clock: x.f.deps.Clock, Migrations: index.Migrations(), Memory: true,
	})
	if err != nil {
		return nil, fmt.Errorf("files: empty stand-in index: %w", err)
	}
	return db, nil
}

// Upgrade is the user-approved replacement of an invalid index: it builds a fresh, empty, migrated index beside the
// old one, moves the old file (and its -wal and -shm) to a dated backup in the same folder, swaps the fresh one in
// and keeps only that newest backup. It returns the backup's path. The caller then fills the fresh index (a cold
// index) and calls Restore if that fails. A failure at any step leaves the old index in place and serving. An index
// of a newer Plumb is refused (ErrNewerIndex) and never touched.
func (x *IndexFile) Upgrade(ctx context.Context) (backup string, err error) {
	x.rebuildMu.Lock()
	defer x.rebuildMu.Unlock()
	switch x.Verdict().Kind {
	case IndexNewer:
		return "", ErrNewerIndex
	case IndexCurrent:
		return "", ErrNoUpgradeNeeded
	}
	clean := func() error { return removeAll(append([]string{x.building}, siblings(x.building)...)) }
	if err := x.build(ctx, func(context.Context, *infra.DB) error { return nil }); err != nil {
		return "", errors.Join(err, clean())
	}
	stamp := x.f.deps.Clock.Now().UTC().Format("20060102-150405")
	backup = filepath.Join(x.f.layout.RepoDir(x.id), backupPrefix+stamp+".sqlite")
	err = x.replaceWith(context.WithoutCancel(ctx), func(ctx context.Context) error {
		_ = checkpointAndClean(ctx, x.path) // folds the WAL in when the file is readable; otherwise the side files move too
		if err := moveFileSet(x.path, backup, x.rename); err != nil {
			return fmt.Errorf("files: back up the old index: %w", err)
		}
		if err := x.rename(x.building, x.path); err != nil {
			return errors.Join(fmt.Errorf("files: swap index: %w", err), moveFileSet(backup, x.path, os.Rename))
		}
		return nil
	})
	if err != nil {
		return "", errors.Join(err, clean())
	}
	x.pruneBackups(backup)
	return backup, nil
}

// Restore puts the backup Upgrade made back as the index, replacing whatever is there (a fresh index whose cold
// index did not finish). The restored file is the old, invalid one again, served read-only.
func (x *IndexFile) Restore(ctx context.Context, backup string) error {
	x.rebuildMu.Lock()
	defer x.rebuildMu.Unlock()
	if _, err := os.Stat(backup); err != nil {
		return fmt.Errorf("files: the backup is gone: %w", err)
	}
	return x.replaceWith(context.WithoutCancel(ctx), func(context.Context) error {
		if err := removeAll(append([]string{x.path}, siblings(x.path)...)); err != nil {
			return err
		}
		if err := moveFileSet(backup, x.path, x.rename); err != nil {
			return fmt.Errorf("files: restore the old index: %w", err)
		}
		return nil
	})
}

// moveFileSet renames the database file at from and its -wal and -shm (the ones that exist) to to.
func moveFileSet(from, to string, rename func(string, string) error) error {
	if err := rename(from, to); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(from + suffix); err != nil {
			continue
		}
		if err := rename(from+suffix, to+suffix); err != nil {
			return err
		}
	}
	return nil
}

// pruneBackups deletes every backup of this repository except keep: disk does not grow with each upgrade.
func (x *IndexFile) pruneBackups(keep string) {
	entries, err := os.ReadDir(x.f.layout.RepoDir(x.id))
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, backupPrefix) && strings.HasSuffix(n, ".sqlite") && filepath.Join(x.f.layout.RepoDir(x.id), n) != keep {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		p := filepath.Join(x.f.layout.RepoDir(x.id), n)
		if err := removeAll(append([]string{p}, siblings(p)...)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			x.f.deps.Logger.Warn("removing an older index backup", "path", p, "error", err)
		}
	}
}
