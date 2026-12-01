package files

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

func deps() Deps { return Deps{Clock: storetest.NewClock(storetest.Epoch)} }

func openFiles(t *testing.T, l Layout) *Files {
	t.Helper()
	f, err := Open(t.Context(), l, deps())
	storetest.NoErr(t, err, "Open")
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func newRepoID(t *testing.T) repo.RepoID {
	t.Helper()
	return ids.NewV7(storetest.NewClock(storetest.Epoch), rand.Reader).New()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestOpenCreatesTheFilesUnderTheBase(t *testing.T) {
	t.Parallel()
	l := Layout{Base: filepath.Join(t.TempDir(), "Application Support", "Plumb")}
	f := openFiles(t, l)
	for _, p := range []string{l.LedgerPath(), l.CachePath(), l.ActivityPath()} {
		if !exists(p) {
			t.Errorf("%s was not created", p)
		}
	}
	id := newRepoID(t)
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	if x.Path() != l.IndexPath(id) || !exists(x.Path()) || x.Stale() {
		t.Fatalf("index at %s (exists %v, stale %v), want a fresh one at %s", x.Path(), exists(x.Path()), x.Stale(), l.IndexPath(id))
	}
	again, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index again")
	if again != x {
		t.Fatal("a second Index call returned another IndexFile")
	}
	for name, db := range map[string]*infra.DB{"ledger": f.Ledger(), "cache": f.Cache(), "activity": f.Activity(), "index": x.DB()} {
		if db == nil || db.Lane() == nil {
			t.Errorf("%s has no writer lane", name)
		}
	}
}

func TestOpenNeedsABaseAndAClock(t *testing.T) {
	t.Parallel()
	if _, err := Open(t.Context(), Layout{}, deps()); err == nil {
		t.Error("an empty base was accepted")
	}
	_, err := Open(t.Context(), Layout{Base: t.TempDir()}, Deps{})
	storetest.IsErr(t, err, infra.ErrNoClock, "Open without a clock")
}

func TestOpenIsRepeatable(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	for range 3 {
		f, err := Open(t.Context(), l, deps())
		storetest.NoErr(t, err, "Open")
		storetest.NoErr(t, f.Close(), "Close")
	}
	if matches, _ := filepath.Glob(filepath.Join(l.Base, "ledger.backup-*")); len(matches) != 0 {
		t.Fatalf("reopening an up-to-date ledger made backups: %v", matches)
	}
}

// testMigrator returns a ledger migrator that applies the real migrations plus n test-only ones, with the ledger's
// backup hook passed through.
func testMigrator(n int) func(context.Context, *sql.DB, migrate.Options) ([]string, error) {
	return func(ctx context.Context, db *sql.DB, opts migrate.Options) ([]string, error) {
		opts.NeverDestructive = true
		ms := ledger.Migrations()
		for i := 1; i <= n; i++ {
			ms = append(ms, migrate.Migration{Name: fmt.Sprintf("9%03d_test", i), SQL: fmt.Sprintf("CREATE TABLE test_%d (x INTEGER) STRICT", i)})
		}
		return migrate.Apply(ctx, db, ms, opts)
	}
}

func backupNames(t *testing.T, l Layout) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(l.Base, "ledger.backup-*.sqlite"))
	storetest.NoErr(t, err, "Glob")
	for i := range matches {
		matches[i] = filepath.Base(matches[i])
	}
	return matches
}

func TestLedgerBackupsRotateToThree(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	cycle := func(n int) {
		t.Helper()
		f, err := open(t.Context(), l, deps(), testMigrator(n))
		storetest.NoErr(t, err, fmt.Sprintf("open with %d test migrations", n))
		storetest.NoErr(t, f.Close(), "Close")
	}
	cycle(0) // a brand-new ledger holds no judgments: no backup
	cycle(0) // nothing pending: no backup
	if got := backupNames(t, l); len(got) != 0 {
		t.Fatalf("backups before any pending migration: %v", got)
	}
	for n := 1; n <= 4; n++ {
		cycle(n)
	}
	got := backupNames(t, l)
	want := []string{"ledger.backup-2.sqlite", "ledger.backup-3.sqlite", "ledger.backup-4.sqlite"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("backups = %v, want %v", got, want)
	}
	// backup-4 was taken before the fourth test migration: it has test_3 but not test_4.
	raw, err := infra.OpenReadOnly(t.Context(), filepath.Join(l.Base, "ledger.backup-4.sqlite"), infra.KindLedger)
	storetest.NoErr(t, err, "open backup")
	defer func() { _ = raw.Close() }()
	var has3, has4 int
	storetest.NoErr(t, raw.QueryRowContext(t.Context(),
		"SELECT count(*) FILTER (WHERE name = 'test_3'), count(*) FILTER (WHERE name = 'test_4') FROM sqlite_master").Scan(&has3, &has4), "inspect backup")
	if has3 != 1 || has4 != 0 {
		t.Fatalf("backup-4 has test_3=%d test_4=%d, want 1 and 0", has3, has4)
	}
}

func TestStaleBuildingFileIsRemovedAtOpen(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	storetest.NoErr(t, os.MkdirAll(l.RepoDir(id), 0o700), "mkdir")
	for _, p := range []string{l.BuildingPath(id), l.BuildingPath(id) + "-wal"} {
		storetest.NoErr(t, os.WriteFile(p, []byte("half a rebuild"), 0o600), "write")
	}
	f := openFiles(t, l)
	_, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	if exists(l.BuildingPath(id)) || exists(l.BuildingPath(id)+"-wal") {
		t.Fatal("the interrupted rebuild's files survived the open")
	}
}

func scalar(ctx context.Context, t *testing.T, db *sql.DB, q string) string {
	t.Helper()
	var v string
	storetest.NoErr(t, db.QueryRowContext(ctx, q).Scan(&v), q)
	return v
}

func putMarker(t *testing.T, db *infra.DB, v string) {
	t.Helper()
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec("INSERT INTO meta(key, value) VALUES ('marker', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", v)
		return err
	}), "put marker")
}

// makeStale writes a current-epoch index with marker "old", then sets its epoch to one this build does not know.
func makeStale(t *testing.T, l Layout, id repo.RepoID) {
	t.Helper()
	f, err := Open(t.Context(), l, deps())
	storetest.NoErr(t, err, "Open")
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	putMarker(t, x.DB(), "old")
	storetest.NoErr(t, x.DB().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec("UPDATE meta SET value = '0' WHERE key = 'schema_epoch'")
		return err
	}), "age the epoch")
	storetest.NoErr(t, f.Close(), "Close")
}

func TestEpochMismatchRebuildsIntoBuildingAndSwaps(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	makeStale(t, l, id)

	f := openFiles(t, l)
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	if !x.Stale() || x.DB().Lane() != nil {
		t.Fatalf("an old-epoch index must open stale and read-only (stale %v, lane %v)", x.Stale(), x.DB().Lane())
	}
	old := x.DB()
	if got := scalar(t.Context(), t, old.Readers(), "SELECT value FROM meta WHERE key = 'marker'"); got != "old" {
		t.Fatalf("stale index marker = %q, want old", got)
	}
	var swapped *infra.DB
	x.OnSwap(func(db *infra.DB) { swapped = db })

	storetest.NoErr(t, x.Rebuild(t.Context(), func(ctx context.Context, db *infra.DB) error {
		if !exists(l.BuildingPath(id)) {
			t.Error("populate ran without an index.sqlite.building")
		}
		// The old pool still serves the old data while the new file is built.
		if got := scalar(ctx, t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'marker'"); got != "old" {
			t.Errorf("during the build the index reads %q, want old", got)
		}
		if x.DB() != old {
			t.Error("the swap happened before populate returned")
		}
		return db.Update(ctx, func(tx *infra.Tx) error {
			_, err := tx.Exec("INSERT INTO meta(key, value) VALUES ('marker', 'new')")
			return err
		})
	}), "Rebuild")

	if x.Stale() || x.DB() == old || x.DB() != swapped {
		t.Fatalf("after the swap: stale %v, new pool %v, hook got it %v", x.Stale(), x.DB() != old, x.DB() == swapped)
	}
	if got := scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'marker'"); got != "new" {
		t.Fatalf("after the swap the marker = %q, want new", got)
	}
	if got := scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'schema_epoch'"); got != strconv.Itoa(index.Epoch) {
		t.Fatalf("schema_epoch = %q, want %d", got, index.Epoch)
	}
	if scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'index_epoch'") == "" {
		t.Fatal("the rebuilt index has no change-feed epoch")
	}
	for _, p := range append([]string{l.BuildingPath(id)}, siblings(l.BuildingPath(id))...) {
		if exists(p) {
			t.Errorf("%s survived the swap", p)
		}
	}
	if x.DB().Lane() == nil {
		t.Fatal("the rebuilt index is not writable")
	}
	if _, err := old.Readers().ExecContext(t.Context(), "SELECT 1"); err == nil {
		t.Fatal("the old pool was left open after the swap")
	}
}

func TestRebuildFailureKeepsTheOldIndex(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	makeStale(t, l, id)
	f := openFiles(t, l)
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	old := x.DB()
	boom := errors.New("boom")
	storetest.IsErr(t, x.Rebuild(t.Context(), func(context.Context, *infra.DB) error { return boom }), boom, "Rebuild")
	if x.DB() != old || !x.Stale() || exists(l.BuildingPath(id)) {
		t.Fatalf("a failed rebuild changed the index (same pool %v, stale %v, building left %v)", x.DB() == old, x.Stale(), exists(l.BuildingPath(id)))
	}
	if got := scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'marker'"); got != "old" {
		t.Fatalf("marker = %q after a failed rebuild, want old", got)
	}
	if err := x.Rebuild(t.Context(), nil); err == nil {
		t.Fatal("Rebuild accepted a nil populate")
	}
}

func TestRebuildOfACurrentIndexReplacesIt(t *testing.T) {
	t.Parallel()
	f := openFiles(t, Layout{Base: t.TempDir()})
	x, err := f.Index(t.Context(), newRepoID(t))
	storetest.NoErr(t, err, "Index")
	putMarker(t, x.DB(), "before")
	before := scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'schema_epoch'")
	storetest.NoErr(t, x.Rebuild(t.Context(), func(context.Context, *infra.DB) error { return nil }), "Rebuild")
	var n int
	storetest.NoErr(t, x.DB().Readers().QueryRowContext(t.Context(), "SELECT count(*) FROM meta WHERE key = 'marker'").Scan(&n), "count")
	if n != 0 || scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'schema_epoch'") != before {
		t.Fatalf("a rebuild must start from an empty index of the current epoch (markers %d)", n)
	}
}

func TestIndexReadersAttachTheLedgerReadOnly(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	f := openFiles(t, l)
	id := newRepoID(t)
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")

	storetest.NoErr(t, x.DB().Update(t.Context(), func(tx *infra.Tx) error {
		for _, q := range []string{
			`INSERT INTO repositories(id, root_path) VALUES ('` + id.String() + `', '/r')`,
			`INSERT INTO snapshots(id, repo_id, kind, is_default, state) VALUES (1, '` + id.String() + `', 'branch', 1, 'ready')`,
			`INSERT INTO findings(snapshot_id, fingerprint, rule_id, rule_version, category, severity, default_state,
				subject_kind, subject_id, title, explanation, evidence_hash, basis, detected_at)
			 VALUES (1, 'fp1', 'r', 1, 'integrity', 'low', 'suspected', 'doc', 'd', 't', '{}', 'e1', 'observed', 0)`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
		}
		return nil
	}), "seed index")
	storetest.NoErr(t, f.Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO finding_states(repo_id, fingerprint, actor_kind, actor_id, state, evidence_hash, reopen_on_change, at, org_id)
			VALUES (?, 'fp1', 'human', 'u', 'dismissed', 'e1', 1, 100, 'org')`, id.String())
		return err
	}), "seed ledger")

	// Every connection of the pool carries the attachment and the view: hold all four at once.
	var conns []*sql.Conn
	for range 4 {
		c, err := x.DB().Readers().Conn(t.Context())
		storetest.NoErr(t, err, "Conn")
		conns = append(conns, c)
	}
	for i, c := range conns {
		var state string
		storetest.NoErr(t, c.QueryRowContext(t.Context(), "SELECT state FROM findings_effective WHERE fingerprint = 'fp1'").Scan(&state), "findings_effective")
		if state != "dismissed" {
			t.Errorf("connection %d: effective state = %q, want dismissed (the ledger judgment)", i, state)
		}
		_, err := c.ExecContext(t.Context(), `INSERT INTO ledger.finding_states(repo_id, fingerprint, actor_kind, actor_id, state, evidence_hash, at, org_id)
			VALUES ('r', 'x', 'human', 'u', 'confirmed', 'e', 1, 'org')`)
		if err == nil || !strings.Contains(err.Error(), "readonly") {
			t.Errorf("connection %d: a write through ledger.* gave %v, want a read-only error", i, err)
		}
		_, err = c.ExecContext(t.Context(), "DELETE FROM ledger.finding_states")
		if err == nil {
			t.Errorf("connection %d: DELETE through ledger.* succeeded", i)
		}
		storetest.NoErr(t, c.Close(), "release conn")
	}
	if n := scalar(t.Context(), t, f.Ledger().Readers(), "SELECT count(*) FROM finding_states"); n != "1" {
		t.Fatalf("the ledger holds %s finding_states rows, want 1", n)
	}
}

func TestIndexWriterConnectionHasNoLedger(t *testing.T) {
	t.Parallel()
	f := openFiles(t, Layout{Base: t.TempDir()})
	x, err := f.Index(t.Context(), newRepoID(t))
	storetest.NoErr(t, err, "Index")
	err = x.DB().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec("SELECT 1 FROM ledger.finding_states")
		return err
	})
	if err == nil {
		t.Fatal("the index writer can see the ledger: no transaction may touch two files")
	}
}

func TestSwapFailureRestoresTheOldIndex(t *testing.T) {
	t.Parallel()
	l := Layout{Base: t.TempDir()}
	id := newRepoID(t)
	makeStale(t, l, id)
	f := openFiles(t, l)
	x, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	boom := errors.New("rename failed")
	x.rename = func(string, string) error { return boom }
	storetest.IsErr(t, x.Rebuild(t.Context(), func(context.Context, *infra.DB) error { return nil }), boom, "Rebuild")
	if x.Err() != nil || !x.Stale() || exists(l.BuildingPath(id)) {
		t.Fatalf("after a failed swap: err %v, stale %v, building left %v", x.Err(), x.Stale(), exists(l.BuildingPath(id)))
	}
	if got := scalar(t.Context(), t, x.DB().Readers(), "SELECT value FROM meta WHERE key = 'marker'"); got != "old" {
		t.Fatalf("marker = %q after a failed swap, want old (index not restored)", got)
	}
	x.rename = os.Rename
	storetest.NoErr(t, x.Rebuild(t.Context(), func(context.Context, *infra.DB) error { return nil }), "Rebuild retry")
	if x.Stale() {
		t.Fatal("a retried rebuild left the index stale")
	}
}
