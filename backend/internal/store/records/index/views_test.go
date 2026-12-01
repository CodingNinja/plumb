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

func openViewFixture(t *testing.T) storetest.ViewFixture {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	src := ids.NewV7(clk, rand.Reader)
	id := src.New()
	x, err := recindex.New(db, id)
	storetest.NoErr(t, err, "New")
	v, err := recindex.NewViews(db, id.String())
	storetest.NoErr(t, err, "NewViews")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.ViewFixture{Writer: v, Reader: v, Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id}}
}

func TestContractViewStore(t *testing.T) {
	t.Parallel()
	storetest.RunViewStore(t, openViewFixture)
}

func TestContractViewStoreEdges(t *testing.T) {
	t.Parallel()
	storetest.RunViewStoreEdges(t, openViewFixture)
}
