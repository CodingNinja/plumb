package derivetest

import (
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store/storetest"
)

// NewLedger builds the ledgerview.Snapshot of rows for repoID; nil rows give the empty snapshot (a repository
// with no ledger rows has one, not an error). It fails the test on a row ledgerview.New rejects.
func NewLedger(t testing.TB, repoID repo.RepoID, rows *ledgerview.Rows) *ledgerview.Snapshot {
	t.Helper()
	if rows == nil {
		rows = &ledgerview.Rows{}
	}
	s, err := ledgerview.New(repoID.String(), rows)
	storetest.NoErr(t, err, "ledgerview.New")
	return s
}
