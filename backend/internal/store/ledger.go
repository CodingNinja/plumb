package store

import (
	"context"
	"errors"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
)

// ErrRepositoryExists reports an InsertRepository whose id is already registered.
var ErrRepositoryExists = errors.New("store: repository already registered")

// Repository is one registered repository: a row of ledger.repositories (APP_DESIGN §9.4, AM1 §6.2 and §9). Times
// are UTC; the ledger keeps Unix milliseconds. The settings column is not part of this type yet: it keeps its
// default and later milestones add the methods that edit it.
type Repository struct {
	// ID is the repository's UUIDv7 (S8).
	ID repo.RepoID
	// DisplayName is the name the app shows; the registry starts it as the folder name.
	DisplayName string
	// RootPath is the absolute path of the repository's main worktree (or plain folder).
	RootPath string
	// OrgID is the organisation the repository belongs to.
	OrgID actor.OrgID
	// Locator finds the folder again after it moves; its zero value means none was stored.
	Locator repo.Locator
	// IsConfidential marks a repository whose content must not leave the machine.
	IsConfidential bool
	// AddedAt is when the repository was registered.
	AddedAt time.Time
	// LastOpenedAt is when the user last opened it; zero if never.
	LastOpenedAt time.Time
	// QuietStartUntil ends the quiet start period (AddedAt plus 7 days), during which Plumb stays out of the way.
	QuietStartUntil time.Time
}

// LedgerStore reads and writes ledger.sqlite (AM1 §4.5). This file holds the repository methods; later
// milestones add the judgment methods to the same interface. It follows the unit-of-work contract of this package:
// every mutation appends a ledger change-feed row, carrying the actor's org and subject, in the same transaction
// (S4), and the units are applied one at a time on the ledger's writer lane (S31).
type LedgerStore interface {
	// Update runs fn as one unit of work for who. If fn returns an error, nothing is written.
	Update(ctx context.Context, who actor.Actor, fn func(LedgerTx) error) error
	// Repository returns the registered repository with the given id, or ErrNotFound.
	Repository(ctx context.Context, id repo.RepoID) (Repository, error)
	// Repositories lists the registered repositories ordered by AddedAt and then id (S9, S10). The cursor of the
	// returned page is empty after the last one.
	Repositories(ctx context.Context, page Page) ([]Repository, Cursor, error)
}

// LedgerTx is the write handle of one LedgerStore.Update; it is valid only until fn returns. Feed entity
// "repository" (entity id the repository id).
type LedgerTx interface {
	// InsertRepository registers r. A zero OrgID takes the actor's org; any other must equal it. It fails with
	// ErrRepositoryExists if the id is taken.
	InsertRepository(r *Repository) error
	// UpdateRepositoryLocation sets the root path and locator of a repository (a relocation). It writes, and
	// emits a feed row, only when one of them changes. It fails with ErrNotFound for an unknown id.
	UpdateRepositoryLocation(id repo.RepoID, path string, loc repo.Locator) error
	// SetRepositoryConfidential marks or unmarks the repository as confidential. It writes, and emits a feed row,
	// only when the flag changes. ErrNotFound for an unknown id.
	SetRepositoryConfidential(id repo.RepoID, confidential bool) error
	// TouchOpened records that the repository was opened at the given time. ErrNotFound for an unknown id.
	TouchOpened(id repo.RepoID, at time.Time) error
	// DeleteRepository removes the repository's row and nothing else. ErrNotFound for an unknown id.
	DeleteRepository(id repo.RepoID) error
}
