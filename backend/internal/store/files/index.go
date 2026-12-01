package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/index"
)

// Index returns the index file of repository id, opening it on the first call and returning the same IndexFile
// afterwards. It creates Repos/<id>/ (excluded from backup) and a fresh index if there is none, deletes the leftovers
// of an interrupted rebuild, and asks Assess about an existing file. A current file gets its pending additive
// migrations quietly; an invalid one (another epoch, unreadable, a migration that fails) or one made by a newer Plumb
// is opened read-only and reported by Verdict and Stale: the old data keeps serving until the user approves Upgrade
// (a newer Plumb's file is never replaced).
func (f *Files) Index(ctx context.Context, id repo.RepoID) (*IndexFile, error) {
	if id.IsZero() {
		return nil, errors.New("files: need a repository id")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, infra.ErrClosed
	}
	if x, ok := f.indexes[id]; ok {
		return x, nil
	}
	x := &IndexFile{
		f: f, id: id, path: f.layout.IndexPath(id), building: f.layout.BuildingPath(id), rename: os.Rename,
	}
	if err := os.MkdirAll(f.layout.RepoDir(id), 0o700); err != nil {
		return nil, fmt.Errorf("files: create repository directory: %w", err)
	}
	x.excludeDir()
	if err := removeAll(append([]string{x.building}, siblings(x.building)...)); err != nil {
		return nil, err // an interrupted rebuild's leftovers
	}
	x.release = registerAttach(x.path, f.layout.LedgerPath())
	db, verdict, err := x.openCurrent(ctx)
	if err != nil {
		x.release()
		return nil, err
	}
	x.db, x.verdict = db, verdict
	f.indexes[id] = x
	return x, nil
}

// IndexFile is one repository's index.sqlite: the current database, which a rebuild replaces. Index reader
// connections have the ledger attached read-only as "ledger" and the findings_effective TEMP view installed (§9.4).
type IndexFile struct {
	f        *Files
	id       repo.RepoID
	path     string
	building string
	release  func()

	rename func(oldpath, newpath string) error // os.Rename; a field so tests can fail the swap

	rebuildMu sync.Mutex // one rebuild at a time

	mu      sync.RWMutex // guards the fields below; held for writing only during the swap
	db      *infra.DB
	verdict Verdict
	failed  error // set when a failed swap left no open database
	hooks   []func(*infra.DB)
}

// DB returns the current index database. Callers that cache it must re-read it after OnSwap fires: the swap closes
// the old one (decisions/m2-09-index-swap-order.md). A stale index (see Stale) has no writer lane.
func (x *IndexFile) DB() *infra.DB {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.db
}

// Stale reports that the file on disk is not one this build can write (its Verdict is not current), so it is served
// read-only until Upgrade replaces it.
func (x *IndexFile) Stale() bool {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return !x.verdict.Current()
}

// Path returns the index file's path.
func (x *IndexFile) Path() string { return x.path }

// OnSwap registers fn to run after every successful swap, with the new database, outside any lock. A caller that
// holds the DB (a store built on it) uses it to switch over.
func (x *IndexFile) OnSwap(fn func(*infra.DB)) {
	x.mu.Lock()
	x.hooks = append(x.hooks, fn)
	x.mu.Unlock()
}

// Close closes the index database.
func (x *IndexFile) Close() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.release()
	if x.failed != nil {
		return nil
	}
	return x.db.Close()
}

// openCurrent opens the file at x.path as its verdict says: writable and migrated if it is new or current, read-only
// if invalid or made by a newer Plumb. A file that cannot be read at all is replaced, for serving only, by an empty
// in-memory index; the file on disk is left as it is.
func (x *IndexFile) openCurrent(ctx context.Context) (db *infra.DB, v Verdict, err error) {
	v = Assess(ctx, x.path)
	if v.Current() {
		db, err = infra.OpenDB(ctx, x.path, infra.KindIndex, infra.OpenOptions{Clock: x.f.deps.Clock, Migrations: index.Migrations()})
		if err == nil {
			return db, v, nil
		}
		if ctx.Err() != nil {
			return nil, v, fmt.Errorf("files: open index: %w", err)
		}
		x.f.deps.Logger.WarnContext(ctx, "an index migration did not run; serving the old data read-only", "path", x.path, "error", err)
		v = Verdict{IndexInvalid, ReasonMigrationFails}
	}
	db, err = infra.OpenDB(ctx, x.path, infra.KindIndex, infra.OpenOptions{ReadOnly: true})
	if err != nil {
		x.f.deps.Logger.WarnContext(ctx, "the index cannot be read; serving an empty one until it is rebuilt", "path", x.path, "error", err)
		if db, err = x.placeholder(ctx); err != nil {
			return nil, v, err
		}
		if v.Kind == IndexCurrent {
			v = Verdict{IndexInvalid, ReasonUnreadable}
		}
	}
	return db, v, nil
}

// Rebuild is the index's S3 rebuild path, and the way an epoch change is applied. It builds a fresh index into
// index.sqlite.building (migrated, with a new change-feed epoch), lets populate fill it, checkpoints it and swaps it
// over index.sqlite with rename(2). Until the swap the old database keeps serving its readers. The swap closes the old
// database, deletes its -wal and -shm, renames, opens the new file and runs the OnSwap hooks
// (decisions/m2-09-index-swap-order.md). If populate fails, the .building files are removed and the old index stays.
func (x *IndexFile) Rebuild(ctx context.Context, populate func(context.Context, *infra.DB) error) error {
	if populate == nil {
		return errors.New("files: rebuild needs a populate function")
	}
	x.rebuildMu.Lock()
	defer x.rebuildMu.Unlock()
	if err := x.build(ctx, populate); err != nil {
		return errors.Join(err, removeAll(append([]string{x.building}, siblings(x.building)...)))
	}
	if err := x.swap(context.WithoutCancel(ctx)); err != nil {
		return errors.Join(err, removeAll(append([]string{x.building}, siblings(x.building)...)))
	}
	return nil
}

func (x *IndexFile) build(ctx context.Context, populate func(context.Context, *infra.DB) error) error {
	all := append([]string{x.building}, siblings(x.building)...)
	if err := removeAll(all); err != nil {
		return err
	}
	db, err := infra.OpenDB(ctx, x.building, infra.KindIndex, infra.OpenOptions{Clock: x.f.deps.Clock, Migrations: index.Migrations()})
	if err != nil {
		return fmt.Errorf("files: open %s: %w", x.building, err)
	}
	// A fresh file is a new change-feed epoch: clients of the old one get ErrCursorExpired and start over.
	if _, err := infra.NewChangeFeed(ctx, db, x.f.deps.IDs); err != nil {
		return errors.Join(err, db.Close())
	}
	if err := populate(ctx, db); err != nil {
		return errors.Join(fmt.Errorf("files: populate rebuilt index: %w", err), db.Close())
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("files: close %s: %w", x.building, err)
	}
	return checkpointAndClean(ctx, x.building)
}

// checkpointAndClean folds the WAL of path into the file and deletes the side files, so the rename moves one
// self-contained file. A WAL that still holds frames is an error: the swap must never lose them.
func checkpointAndClean(ctx context.Context, path string) error {
	raw, err := infra.Open(ctx, path, infra.KindIndex)
	if err != nil {
		return err
	}
	var busy, logFrames, done int
	err = raw.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &done)
	if err = errors.Join(err, raw.Close()); err != nil {
		return fmt.Errorf("files: checkpoint %s: %w", path, err)
	}
	if busy != 0 || logFrames != done {
		return fmt.Errorf("files: checkpoint %s incomplete (busy %d, log %d, done %d)", path, busy, logFrames, done)
	}
	if fi, err := os.Stat(path + "-wal"); err == nil && fi.Size() > 0 {
		return fmt.Errorf("files: %s-wal still holds frames after checkpoint", path)
	}
	return removeAll(siblings(path))
}

func (x *IndexFile) swap(ctx context.Context) error {
	return x.replaceWith(ctx, func(ctx context.Context) error {
		if err := checkpointAndClean(ctx, x.path); err != nil {
			return err
		}
		if err := x.rename(x.building, x.path); err != nil {
			return fmt.Errorf("files: swap index: %w", err)
		}
		return nil
	})
}

// replaceWith closes the served database, lets place put another file at x.path, opens it as its verdict says and
// runs the OnSwap hooks. If place fails the file at x.path is reopened, so the index keeps serving, or marked failed.
func (x *IndexFile) replaceWith(ctx context.Context, place func(context.Context) error) error {
	x.mu.Lock()
	if x.failed == nil {
		if err := x.db.Close(); err != nil {
			x.f.deps.Logger.WarnContext(ctx, "closing the replaced index", "path", x.path, "error", err)
		}
	}
	// The old -wal/-shm belong to the file being discarded; a new file renamed beside them would replay them, so a
	// placer folds them into the old file first so that, if the rename fails, the old file is still whole.
	err := place(ctx)
	var db *infra.DB
	var verdict Verdict
	if err == nil {
		if db, verdict, err = x.openCurrent(ctx); err != nil {
			err = fmt.Errorf("files: open swapped index: %w", err)
		}
	}
	if err != nil {
		// The old pool is closed: reopen whatever file is at x.path so the index keeps serving, or mark it failed.
		db, verdict, rerr := x.openCurrent(ctx)
		if rerr != nil {
			x.failed = errors.Join(err, rerr)
			x.mu.Unlock()
			return x.failed
		}
		x.db, x.verdict, x.failed = db, verdict, nil
		hooks := append([]func(*infra.DB){}, x.hooks...)
		x.mu.Unlock()
		for _, h := range hooks {
			h(db)
		}
		return err
	}
	x.db, x.verdict, x.failed = db, verdict, nil
	x.excludeDir()
	hooks := append([]func(*infra.DB){}, x.hooks...)
	x.mu.Unlock()
	for _, h := range hooks {
		h(db)
	}
	return nil
}

// Err reports that a failed swap left the index without a usable database (the old file could not be reopened
// either); DB must not be used until a Rebuild succeeds. It is nil otherwise.
func (x *IndexFile) Err() error {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.failed
}

func (x *IndexFile) excludeDir() {
	if err := excludeFromBackup(x.f.layout.RepoDir(x.id)); err != nil {
		x.f.deps.Logger.Warn("backup exclusion failed", "path", x.f.layout.RepoDir(x.id), "error", err)
	}
}

// removeAll deletes the files, ignoring ones that do not exist.
func removeAll(paths []string) error {
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("files: remove %s: %w", p, err)
		}
	}
	return nil
}

// RemoveIndex closes repository id's index file (when open) and deletes its directory, Repos/<id>/, with
// everything in it (the index and its write-ahead files, a half-built rebuild). It returns about how many bytes it
// deleted. The repository's folder is never touched: only the data directory's own copy of what was derived from
// it. Callers stop every reader of the index first.
func (f *Files) RemoveIndex(id repo.RepoID) (int64, error) {
	if id.IsZero() {
		return 0, errors.New("files: need a repository id")
	}
	f.mu.Lock()
	x, ok := f.indexes[id]
	delete(f.indexes, id)
	f.mu.Unlock()
	var errs []error
	if ok {
		errs = append(errs, x.Close())
	}
	dir := f.layout.RepoDir(id)
	var size int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	if err := os.RemoveAll(dir); err != nil {
		errs = append(errs, fmt.Errorf("files: remove %s: %w", dir, err))
	}
	return size, errors.Join(errs...)
}
