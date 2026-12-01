// Package files owns the database files of the data directory (APP_DESIGN §9.1): where they live, that every one is
// opened through the one opener (S41), the backup exclusion of the derived ones, the ledger's backup before a
// migration, and the per-repository index with its epoch rebuild and atomic swap (S3). It never reads environment
// variables or the home directory: the caller injects the base directory in a Layout.
package files

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/schema/cache"
	"plumb.app/backend/internal/store/schema/ledger"
)

// LedgerBackupsKept is how many ledger.backup-<n>.sqlite copies survive (APP_DESIGN §9.1).
const LedgerBackupsKept = 3

// Deps are what Open needs besides the layout.
type Deps struct {
	// Clock stamps migrations, change-feed rows and pruning (S14). Required.
	Clock clock.Clock
	// Logger receives warnings (a failed backup exclusion). Nil discards them.
	Logger *slog.Logger
	// IDs makes the change-feed epoch of a rebuilt index. Nil means UUIDv7 from Clock and crypto/rand.
	IDs ids.Source
}

// Files is the open set of database files of one data directory: the ledger, the cache and the activity log, plus
// the per-repository indexes opened on demand.
type Files struct {
	layout   Layout
	deps     Deps
	ledger   *infra.DB
	cache    *infra.DB
	activity *infra.DB

	mu      sync.Mutex
	indexes map[repo.RepoID]*IndexFile
	closed  bool
}

// Open creates the data directory if needed and opens ledger.sqlite, cache.sqlite and activity.sqlite through
// infra.OpenDB with their migrations. Before a pending ledger migration it writes ledger.backup-<n>.sqlite and keeps
// the newest LedgerBackupsKept; a ledger with nothing pending is not backed up. The cache and the activity log (with
// their -wal and -shm) are excluded from backup on every open; the ledger never is.
func Open(ctx context.Context, l Layout, d Deps) (*Files, error) {
	return open(ctx, l, d, ledger.Migrate)
}

// open is Open with the ledger's migrator replaced (tests append migrations to prove the backup rotation).
func open(ctx context.Context, l Layout, d Deps, ledgerMigrate func(context.Context, *sql.DB, migrate.Options) ([]string, error)) (*Files, error) {
	if l.Base == "" {
		return nil, errors.New("files: the layout has no base directory")
	}
	if d.Clock == nil {
		return nil, infra.ErrNoClock
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.IDs == nil {
		d.IDs = ids.NewV7(d.Clock, rand.Reader)
	}
	f := &Files{layout: l, deps: d, indexes: map[repo.RepoID]*IndexFile{}}
	var err error
	f.ledger, err = infra.OpenDB(ctx, l.LedgerPath(), infra.KindLedger, infra.OpenOptions{
		Clock: d.Clock, Migrator: ledgerMigrate,
		Migrate: migrate.Options{BeforePending: migrate.BackupBeforePending(l.LedgerPath(), LedgerBackupsKept)},
	})
	if err != nil {
		return nil, fmt.Errorf("files: open ledger: %w", err)
	}
	f.cache, err = infra.OpenDB(ctx, l.CachePath(), infra.KindCache, infra.OpenOptions{Clock: d.Clock, Migrations: cache.Migrations()})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("files: open cache: %w", err), f.Close())
	}
	f.activity, err = infra.OpenDB(ctx, l.ActivityPath(), infra.KindActivity, infra.OpenOptions{Clock: d.Clock, Migrations: activity.Migrations()})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("files: open activity: %w", err), f.Close())
	}
	// After the migrators ran, so the -wal and -shm exist; SQLite recreates them, so this repeats on every open.
	f.excludeDerived(l.CachePath())
	f.excludeDerived(l.ActivityPath())
	return f, nil
}

// excludeDerived marks a derived database and its side files as excluded from backup. A failure is logged, not
// fatal: backup hygiene must not stop the app from opening its data.
func (f *Files) excludeDerived(path string) {
	for _, p := range append([]string{path}, siblings(path)...) {
		if err := excludeFromBackup(p); err != nil {
			f.deps.Logger.Warn("backup exclusion failed", "path", p, "error", err)
		}
	}
}

// Layout returns the layout the files were opened with.
func (f *Files) Layout() Layout { return f.layout }

// Ledger returns the ledger database.
func (f *Files) Ledger() *infra.DB { return f.ledger }

// Cache returns the cache database.
func (f *Files) Cache() *infra.DB { return f.cache }

// Activity returns the activity database.
func (f *Files) Activity() *infra.DB { return f.activity }

// Close closes every open index and then the three databases.
func (f *Files) Close() error {
	f.mu.Lock()
	f.closed = true
	idx := f.indexes
	f.indexes = map[repo.RepoID]*IndexFile{}
	f.mu.Unlock()
	var errs []error
	for _, id := range slices.SortedFunc(maps.Keys(idx), ids.ID.Compare) {
		errs = append(errs, idx[id].Close())
	}
	for _, db := range []*infra.DB{f.activity, f.cache, f.ledger} {
		if db != nil {
			errs = append(errs, db.Close())
		}
	}
	return errors.Join(errs...)
}
