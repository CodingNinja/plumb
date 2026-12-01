package ledger_test

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

func openPortable(t *testing.T) (*infra.DB, *recledger.Ledger, string) {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	l, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	id := ids.NewV7(clk, rand.Reader).New()
	storetest.NoErr(t, l.Update(t.Context(), actor.LocalOwner(), func(tx store.LedgerTx) error {
		return tx.InsertRepository(&store.Repository{
			ID: id, DisplayName: "r", RootPath: "/r", AddedAt: storetest.Epoch,
			QuietStartUntil: storetest.Epoch,
		})
	}), "InsertRepository")
	return db, l, id.String()
}

func verification(repoID, id string, supersededBy any) recledger.PortableRow {
	return recledger.PortableRow{
		"id": id, "repo_id": repoID, "doc_id": "d1", "verified_commit_oid": "c", "doc_content_oid": "o",
		"worktree_dirty": int64(0), "method": "human_review", "basis": "judged", "actor_kind": "human", "actor_id": "user:local",
		"at": int64(5), "superseded_by": supersededBy, "org_id": "local",
	}
}

func TestLedgerImportPortableForeignKeysAtEnd(t *testing.T) {
	t.Parallel()
	db, l, repoID := openPortable(t)
	vt := recledger.PortableTableNamed("verifications")
	// v1 points at v2, written after it: fine once the unit ends.
	storetest.NoErr(t, l.ImportPortable(t.Context(), actor.LocalOwner(), false, func(tx recledger.PortableTx) error {
		return errors.Join(tx.Put(vt, "local", verification(repoID, "v1", "v2")), tx.Put(vt, "local", verification(repoID, "v2", nil)))
	}), "import in file order")
	// v3 points at a verification that never comes: the unit is refused and nothing of it stays.
	err := l.ImportPortable(t.Context(), actor.LocalOwner(), false, func(tx recledger.PortableTx) error {
		return tx.Put(vt, "local", verification(repoID, "v3", "v_missing"))
	})
	if !errors.Is(err, recledger.ErrPortableRow) {
		t.Fatalf("dangling reference: err = %v, want ErrPortableRow", err)
	}
	var n int
	storetest.NoErr(t, db.Readers().QueryRowContext(t.Context(), `SELECT count(*) FROM verifications`).Scan(&n), "count")
	if n != 2 {
		t.Errorf("verifications = %d, want 2 (v3 rolled back)", n)
	}
}

func TestLedgerExportPortableSkipsMachineRows(t *testing.T) {
	t.Parallel()
	db, l, repoID := openPortable(t)
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO doc_aliases VALUES (?, 'a1', 'd1', 'user_reattach', 'user', 1, 'local', 'user:local'),
			(?, 'a2', 'd1', 'squash_merge', 'exact', 1, 'local', NULL)`, repoID, repoID)
		return err
	}), "aliases")
	var got []string
	storetest.NoErr(t, l.ExportPortable(t.Context(), func(tb *recledger.PortableTable, r *recledger.PortableRepo, row recledger.PortableRow) error {
		if r.RootPath != "/r" {
			t.Errorf("repo = %+v", r)
		}
		got = append(got, tb.Name+":"+row["alias_doc_id"].(string))
		return nil
	}), "ExportPortable")
	if len(got) != 1 || got[0] != "doc_aliases:a1" {
		t.Errorf("exported %v, want only the alias a person made", got)
	}
}
