package ledger

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

// TestSnapshotTooLarge: a kind over the limit is an error that names the kind, never a partial snapshot.
func TestSnapshotTooLarge(t *testing.T) {
	t.Parallel()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	s, err := NewSnapshots(db)
	storetest.NoErr(t, err, "NewSnapshots")
	s.max = 2
	id := ids.NewV7(clk, rand.Reader).New()
	add := func(doc string) {
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
			_, err := tx.Exec(`INSERT INTO inbox_marks(repo_id, doc_id, seen_content_oid, at, actor_id) VALUES (?,?,?,?,?)`,
				id.String(), doc, "o", 1, "h")
			return err
		}), "insert")
	}
	add("d1")
	add("d2")
	if _, err := s.Snapshot(t.Context(), id); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	add("d3")
	_, err = s.Snapshot(t.Context(), id)
	if !errors.Is(err, store.ErrSnapshotTooLarge) || !strings.Contains(err.Error(), "inbox_marks") {
		t.Fatalf("over the limit: %v, want ErrSnapshotTooLarge naming inbox_marks", err)
	}
}
