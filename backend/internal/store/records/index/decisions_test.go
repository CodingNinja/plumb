package index_test

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

func TestContractDecisionStore(t *testing.T) {
	t.Parallel()
	storetest.RunDecisionStore(t, func(t *testing.T) storetest.DecisionFixture {
		clk := storetest.NewClock(storetest.Epoch)
		db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
			infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
		storetest.NoErr(t, err, "OpenDB")
		t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
		src := ids.NewV7(clk, rand.Reader)
		id := src.New()
		x, err := recindex.New(db, id)
		storetest.NoErr(t, err, "New")
		d, err := recindex.NewDecisions(db, id.String())
		storetest.NoErr(t, err, "NewDecisions")
		docs, err := recindex.NewDocuments(db, id.String())
		storetest.NoErr(t, err, "NewDocuments")
		contents, err := recindex.NewContents(db, id.String())
		storetest.NoErr(t, err, "NewContents")
		feed, err := infra.NewChangeFeed(t.Context(), db, src)
		storetest.NoErr(t, err, "NewChangeFeed")
		return storetest.DecisionFixture{
			Writer: d, Reader: d, Docs: docs, Contents: contents,
			Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id},
		}
	})
}
