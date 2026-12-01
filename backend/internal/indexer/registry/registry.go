// Package registry is the repository registry (APP_DESIGN §8.5, §10.1 RootChanged, §10.17 movedRepo; AM1 §6.2): the
// list of repositories Plumb watches, each with a path and a platform locator that finds the folder again after it
// moves. It stores them in the ledger through store.LedgerStore, so the registry itself keeps no state and is safe
// for concurrent use; its only serialisation is the ledger's writer lane (S31).
//
// A relocation is not announced by a channel or a callback: the ledger change-feed row that Resolve writes when it
// rewrites a repository's path is the event, and subscribers read the feed (S4).
//
// The registry never touches a repository's index.sqlite (the acceptance wires the index's root path to the
// ledger's), never runs `git worktree repair` and never writes to a repository.
package registry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/indexer/locator"
	"plumb.app/backend/internal/store"
)

// QuietStartPeriod is how long after registration a repository stays in the quiet start period (§9.4:
// quiet_start_until = added_at + 7 days).
const QuietStartPeriod = 7 * 24 * time.Hour

// Facts reads the git facts of a folder. *discovery.FactsReader is the implementation; a folder that is not a git
// repository must fail with an error matching contract.ErrNotARepository.
type Facts interface {
	Read(ctx context.Context, dir string) (repo.Facts, error)
}

// Deps are the registry's dependencies; all are required.
type Deps struct {
	Store store.LedgerStore
	Facts Facts
	IDs   ids.Source
	Clock clock.Clock
}

// Registry is the repository registry.
type Registry struct {
	d Deps
}

// New returns a registry over d.
func New(d Deps) (*Registry, error) {
	if d.Store == nil || d.Facts == nil || d.IDs == nil || d.Clock == nil {
		return nil, errors.New("registry: Store, Facts, IDs and Clock are all required")
	}
	return &Registry{d: d}, nil
}

// RemovedLister is the optional part of Deps.Store that lists the tombstones of removed repositories, most recently
// removed first (*records/ledger.Ledger implements it). When the store has it, Add gives a re-added folder back its
// old id; without it every Add mints a new one.
type RemovedLister interface {
	RemovedRepositories(ctx context.Context, org actor.OrgID) ([]store.Repository, error)
}

// Add registers the repository (or plain folder) at path for who. The path is validated through the git facts: a
// path inside a repository registers the repository's main worktree root; a plain folder is allowed (it has no
// common dir). The new row gets the actor's org, the folder name as display name, the locator of the folder, and
// quiet_start_until a week after added_at. Its id is the id of a removed repository of the same org when this is
// the same folder again (see previousID), so the judgments the ledger kept under that id re-attach; otherwise a new
// UUIDv7. It returns the stored repository.
func (r *Registry) Add(ctx context.Context, who actor.Actor, path string) (store.Repository, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	if !info.IsDir() {
		return store.Repository{}, fmt.Errorf("registry: %s is not a folder", abs)
	}
	root := abs
	facts, err := r.d.Facts.Read(ctx, abs)
	switch {
	case err == nil:
		root = facts.WorktreeRoot
	case errors.Is(err, contract.ErrNotARepository):
		// A plain folder: allowed, with no common dir (degraded mode).
	default:
		return store.Repository{}, fmt.Errorf("registry: reading git facts of %s: %w", abs, err)
	}
	loc, err := locator.Create(root)
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	id, ok, err := r.previousID(ctx, who, root)
	if err != nil {
		return store.Repository{}, err
	}
	if !ok {
		id = r.d.IDs.New()
	}
	now := r.d.Clock.Now().UTC().Truncate(time.Millisecond)
	row := store.Repository{
		ID: id, DisplayName: filepath.Base(root), RootPath: root, OrgID: who.Org, Locator: loc,
		AddedAt: now, QuietStartUntil: now.Add(QuietStartPeriod),
	}
	if err := r.d.Store.Update(ctx, who, func(tx store.LedgerTx) error { return tx.InsertRepository(&row) }); err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	return row, nil
}

// previousID finds the removed repository that root is: first one whose stored root path is root (through
// symlinks), then one whose locator now resolves to root (the folder was moved while it was removed). The most
// recently removed wins. A tombstone whose locator cannot be resolved is skipped, never an error.
func (r *Registry) previousID(ctx context.Context, who actor.Actor, root string) (repo.RepoID, bool, error) {
	lister, ok := r.d.Store.(RemovedLister)
	if !ok {
		return repo.RepoID{}, false, nil
	}
	gone, err := lister.RemovedRepositories(ctx, who.Org)
	if err != nil {
		return repo.RepoID{}, false, fmt.Errorf("registry: removed repositories: %w", err)
	}
	for i := range gone {
		if samePath(gone[i].RootPath, root) {
			return gone[i].ID, true, nil
		}
	}
	for i := range gone {
		g := &gone[i]
		if g.Locator.Kind == "" || g.Locator.Kind == repo.LocatorPathOnly {
			continue
		}
		res, err := locator.Resolve(ctx, g.Locator, g.RootPath)
		if err != nil || res.Status == locator.StatusMissing {
			continue
		}
		if samePath(res.Path, root) {
			return g.ID, true, nil
		}
	}
	return repo.RepoID{}, false, nil
}

// samePath reports whether a and b name the same folder, looking through symlinks where they exist.
func samePath(a, b string) bool {
	if r, err := filepath.EvalSymlinks(a); err == nil {
		a = r
	}
	if r, err := filepath.EvalSymlinks(b); err == nil {
		b = r
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// Remove deletes the repository's ledger row and nothing else: not its folder, not its index, not the judgments
// kept under its id. The ledger keeps a tombstone of the row, so adding the same folder again gives back the id
// (see Add). It fails with store.ErrNotFound for an unknown id.
func (r *Registry) Remove(ctx context.Context, who actor.Actor, id repo.RepoID) error {
	err := r.d.Store.Update(ctx, who, func(tx store.LedgerTx) error { return tx.DeleteRepository(id) })
	if err != nil {
		return fmt.Errorf("registry: %w", err)
	}
	return nil
}

// Get returns one registered repository, or store.ErrNotFound.
func (r *Registry) Get(ctx context.Context, id repo.RepoID) (store.Repository, error) {
	return r.d.Store.Repository(ctx, id)
}

// List returns one page of the registered repositories in the order they were added (S9, S10).
func (r *Registry) List(ctx context.Context, page store.Page) ([]store.Repository, store.Cursor, error) {
	return r.d.Store.Repositories(ctx, page)
}

// Resolved is the outcome of Resolve.
type Resolved struct {
	// Repository is the row after the resolve: for StatusMoved it carries the new path and locator.
	Repository store.Repository
	// Status is locator.StatusOK (the folder is where it was), StatusMoved (it was found elsewhere and the ledger
	// row was rewritten) or StatusMissing (it cannot be found; the row is untouched).
	Status locator.Status
	// PreviousPath is the root path before a StatusMoved resolve.
	PreviousPath string
}

// Resolve finds the repository's folder again with its locator. When the folder moved, the registry relocates the
// row (see Relocate) and reports StatusMoved; when it is gone the row is kept and the status is StatusMissing. A
// stale locator of a folder that did not move is recreated. The ledger change-feed row written by a relocation is
// the relocation event.
func (r *Registry) Resolve(ctx context.Context, who actor.Actor, id repo.RepoID) (Resolved, error) {
	row, err := r.d.Store.Repository(ctx, id)
	if err != nil {
		return Resolved{}, fmt.Errorf("registry: %w", err)
	}
	loc := row.Locator
	if loc.Kind == "" {
		loc = repo.Locator{Kind: repo.LocatorPathOnly} // a row stored without a locator is checked by its path
	}
	res, err := locator.Resolve(ctx, loc, row.RootPath)
	if err != nil {
		return Resolved{}, fmt.Errorf("registry: resolving %s: %w", id, err)
	}
	switch res.Status {
	case locator.StatusOK:
		if res.Stale {
			if row, err = r.relocate(ctx, who, &row, row.RootPath); err != nil {
				return Resolved{}, err
			}
		}
		return Resolved{Repository: row, Status: locator.StatusOK}, nil
	case locator.StatusMoved:
		previous := row.RootPath
		if row, err = r.relocate(ctx, who, &row, res.Path); err != nil {
			return Resolved{}, err
		}
		return Resolved{Repository: row, Status: locator.StatusMoved, PreviousPath: previous}, nil
	case locator.StatusMissing:
		return Resolved{Repository: row, Status: locator.StatusMissing}, nil
	default:
		return Resolved{}, fmt.Errorf("registry: locator status %q", res.Status)
	}
}

// Relocate points the repository at the folder newPath: it rewrites root_path and recreates the locator from the
// folder, in one unit with its change-feed row. It is what Resolve does for a moved folder, and what a user's
// "locate repository" choice does for a missing one.
func (r *Registry) Relocate(ctx context.Context, who actor.Actor, id repo.RepoID, newPath string) (store.Repository, error) {
	row, err := r.d.Store.Repository(ctx, id)
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	return r.relocate(ctx, who, &row, newPath)
}

func (r *Registry) relocate(ctx context.Context, who actor.Actor, row *store.Repository, newPath string) (store.Repository, error) {
	abs, err := filepath.Abs(newPath)
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	loc, err := locator.Create(abs)
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	err = r.d.Store.Update(ctx, who, func(tx store.LedgerTx) error {
		return tx.UpdateRepositoryLocation(row.ID, abs, loc)
	})
	if err != nil {
		return store.Repository{}, fmt.Errorf("registry: %w", err)
	}
	out := *row
	out.RootPath, out.Locator = abs, loc
	return out, nil
}
