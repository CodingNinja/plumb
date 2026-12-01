package files

import (
	"path/filepath"

	"plumb.app/backend/internal/core/repo"
)

// File and directory names under the data directory (APP_DESIGN §9.1).
const (
	reposDir     = "Repos"
	indexName    = "index.sqlite"
	cacheName    = "cache.sqlite"
	ledgerName   = "ledger.sqlite"
	activityName = "activity.sqlite"
	buildingExt  = ".building"
)

// Layout maps the database files onto a data directory. Base is injected by the caller (plumbd resolves it from the
// platform's data directory or PLUMB_DATA_DIR); this package reads neither environment variables nor the home
// directory, so a test passes a t.TempDir().
type Layout struct {
	// Base is the data directory: <Base>/ledger.sqlite, <Base>/Repos/<repo-uuid>/index.sqlite and so on.
	Base string
}

// LedgerPath is ledger.sqlite.
func (l Layout) LedgerPath() string { return filepath.Join(l.Base, ledgerName) }

// CachePath is cache.sqlite.
func (l Layout) CachePath() string { return filepath.Join(l.Base, cacheName) }

// ActivityPath is activity.sqlite.
func (l Layout) ActivityPath() string { return filepath.Join(l.Base, activityName) }

// RepoDir is the directory that holds one repository's derived files.
func (l Layout) RepoDir(id repo.RepoID) string { return filepath.Join(l.Base, reposDir, id.String()) }

// IndexPath is the repository's index.sqlite.
func (l Layout) IndexPath(id repo.RepoID) string { return filepath.Join(l.RepoDir(id), indexName) }

// BuildingPath is where a rebuilt index is written before it replaces IndexPath.
func (l Layout) BuildingPath(id repo.RepoID) string { return l.IndexPath(id) + buildingExt }

// siblings returns the SQLite side files of path.
func siblings(path string) []string { return []string{path + "-wal", path + "-shm", path + "-journal"} }
