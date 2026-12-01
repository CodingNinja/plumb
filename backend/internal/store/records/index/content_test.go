package index_test

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

func openContent(t *testing.T) storetest.ContentFixture {
	f, _ := openContentDB(t)
	return f
}

func openContentDB(t *testing.T) (storetest.ContentFixture, *infra.DB) {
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
	c, err := recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.ContentFixture{
		Writer: c, Reader: c,
		Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id},
	}, db
}

func TestContractContentStore(t *testing.T) {
	t.Parallel()
	storetest.RunContentStore(t, openContent)
}

func minhashOf(seed uint32) []uint32 {
	v := make([]uint32, store.MinHashValues)
	for i := range v {
		v[i] = seed*7919 + uint32(i)*104729
	}
	return v
}

func bandRows(t *testing.T, db *infra.DB, q string, args ...any) map[[2]int64]bool {
	t.Helper()
	rows, err := db.Readers().QueryContext(t.Context(), q, args...)
	storetest.NoErr(t, err, "query bands")
	defer func() { _ = rows.Close() }()
	out := map[[2]int64]bool{}
	for rows.Next() {
		var band, v int64
		storetest.NoErr(t, rows.Scan(&band, &v), "scan")
		out[[2]int64{band, v}] = true
	}
	storetest.NoErr(t, rows.Err(), "rows")
	return out
}

func TestContentBandRows(t *testing.T) {
	t.Parallel()
	f, db := openContentDB(t)
	oid, err := core.ParseContentOID(fmt.Sprintf("%040x", 1+1<<40))
	storetest.NoErr(t, err, "oid")
	rec := func(mh []uint32, sims ...uint64) store.ContentRecord {
		r := store.ContentRecord{
			OID: oid, AdapterID: "markdown", AdapterVersion: 1, NormalizedSHA256: "ab", MinHash: mh,
			ParsedAt: storetest.Epoch,
		}
		for i, s := range sims {
			r.Sections = append(r.Sections, store.SectionRecord{
				Ordinal: i, ParentOrdinal: store.NoParent, BodySHA256: "x", SimHash: s,
			})
		}
		return r
	}
	put := func(r store.ContentRecord) {
		t.Helper()
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.PutContent(&r) }), "put")
	}
	mhQ := `SELECT band, bucket FROM minhash_bands`
	shQ := `SELECT band, value FROM simhash_bands`
	count := func(m map[[2]int64]bool) int { return len(m) }

	mh := minhashOf(1)
	sims := []uint64{0xF0F0_1234_ABCD_9876, 1<<63 | 5}
	put(rec(mh, sims...))
	gotMH := bandRows(t, db, mhQ)
	if count(gotMH) != 32 {
		t.Fatalf("minhash band rows = %d, want 32", count(gotMH))
	}
	for b := range int64(32) {
		if !gotMH[[2]int64{b, recindex.MinHashBucket(mh, int(b))}] {
			t.Fatalf("minhash band %d has no row with bucket %d", b, recindex.MinHashBucket(mh, int(b)))
		}
	}
	gotSH := bandRows(t, db, shQ)
	if count(gotSH) > 8 || count(gotSH) < 4 {
		t.Fatalf("simhash band rows = %d, want 4 per section", count(gotSH))
	}
	for _, s := range sims {
		for b := range int64(4) {
			if !gotSH[[2]int64{b, recindex.SimHashBand(s, int(b))}] {
				t.Fatalf("simhash %x band %d value %d missing", s, b, recindex.SimHashBand(s, int(b)))
			}
		}
	}
	var perSection int
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(),
		`SELECT count(*) FROM simhash_bands`).Scan(&perSection), "count")
	if perSection != 8 {
		t.Fatalf("simhash_bands rows = %d, want 8 (2 sections x 4)", perSection)
	}

	// Re-put with different values: the old rows are gone, the new ones are there.
	mh2 := minhashOf(2)
	put(rec(mh2, 0x1111_2222_3333_4444))
	gotMH = bandRows(t, db, mhQ)
	for b := range int64(32) {
		if !gotMH[[2]int64{b, recindex.MinHashBucket(mh2, int(b))}] {
			t.Fatalf("after re-put, minhash band %d lacks the new bucket", b)
		}
	}
	if count(gotMH) != 32 {
		t.Fatalf("after re-put minhash rows = %d, want 32 (no stale bands)", count(gotMH))
	}
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT count(*) FROM simhash_bands`).Scan(&perSection), "count")
	if perSection != 4 {
		t.Fatalf("after re-put simhash_bands rows = %d, want 4", perSection)
	}
	var sh int
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(),
		`SELECT count(*) FROM simhash_bands WHERE band = 0 AND value = ?`, recindex.SimHashBand(0x1111_2222_3333_4444, 0)).Scan(&sh), "q")
	if sh != 1 {
		t.Fatalf("new simhash band 0 row missing")
	}

	// Re-put with no MinHash and no simhash: every band row is gone.
	put(rec(nil, 0))
	var n int
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(),
		`SELECT (SELECT count(*) FROM minhash_bands) + (SELECT count(*) FROM simhash_bands)`).Scan(&n), "count")
	if n != 0 {
		t.Fatalf("band rows left after a re-put without hashes = %d", n)
	}
}

var _ = sql.ErrNoRows
