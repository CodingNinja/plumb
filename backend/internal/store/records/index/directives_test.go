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

// openM5DB opens an index database with the stores every M5 suite needs over it.
func openM5DB(t *testing.T) (*infra.DB, storetest.IndexFixture, *recindex.Documents, *recindex.Contents, string) {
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
	docs, err := recindex.NewDocuments(db, id.String())
	storetest.NoErr(t, err, "NewDocuments")
	contents, err := recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return db, storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id}, docs, contents, id.String()
}

func TestContractDirectiveStore(t *testing.T) {
	t.Parallel()
	storetest.RunDirectiveStore(t, func(t *testing.T) storetest.DirectiveFixture {
		db, idx, docs, contents, id := openM5DB(t)
		d, err := recindex.NewDirectives(db, id)
		storetest.NoErr(t, err, "NewDirectives")
		return storetest.DirectiveFixture{Writer: d, Reader: d, Documents: docs, Contents: contents, Index: idx}
	})
}
