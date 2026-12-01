package ledgerio

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	lio "plumb.app/backend/internal/ledgerio"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

// macRuntime is a runtime whose host reads and writes a real ledger through internal/ledgerio, as the daemon's does.
type macRuntime struct {
	kit.Runtime
	db  *infra.DB
	led *recledger.Ledger
}

func (m *macRuntime) ExportLedger(ctx context.Context, path string, overwrite bool) (lio.ExportStats, error) {
	return lio.ExportFile(ctx, path, overwrite, m.led, "test", storetest.Epoch)
}

func (m *macRuntime) ImportLedger(ctx context.Context, who actor.Actor, path string, dryRun bool) (lio.Result, error) {
	return lio.ImportFile(ctx, path, m.led, who, lio.Options{DryRun: dryRun})
}

func newMac(t *testing.T, root string, seed bool) *macRuntime {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	led, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	id := ids.NewV7(clk, rand.Reader).New()
	storetest.NoErr(t, led.Update(t.Context(), actor.LocalOwner(), func(tx store.LedgerTx) error {
		return tx.InsertRepository(&store.Repository{
			ID: id, DisplayName: "boat", RootPath: root, AddedAt: storetest.Epoch,
			QuietStartUntil: storetest.Epoch.Add(time.Hour),
		})
	}), "InsertRepository")
	if seed {
		r := "'" + id.String() + "'"
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
			for _, q := range []string{
				`INSERT INTO doc_anchors VALUES (` + r + `, 'd1', 'docs/PLAN.md', 'o', 's', x'00', 1)`,
				`INSERT INTO doc_overrides VALUES (` + r + `, 'd1', NULL, NULL, 'historical', NULL, NULL, NULL, 'human', 'user:local', 10, 'local')`,
				`INSERT INTO suppressions VALUES ('s1', ` + r + `, 'r', NULL, NULL, 'notes/**', NULL, 'drafts', 'human', 10, NULL, 'local', 'user:local')`,
			} {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		}), "seed")
	}
	return &macRuntime{db: db, led: led}
}

var person = &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, OrgID: "local"}

func call(rt kit.Runtime, op kit.Handler, params map[string]any, who *gen.Principal) (any, error) {
	params["_meta"] = map[string]any{"idempotency_key": "k1"}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return op(context.Background(), &kit.Call{Runtime: rt, Principal: who}, func(v any) error { return json.Unmarshal(raw, v) })
}

func messageKey(err error) string {
	var re *gen.RPCError
	if errors.As(err, &re) && re.Data != nil {
		return re.Data.MessageKey
	}
	return ""
}

func TestLedgerExportImportOps(t *testing.T) {
	t.Parallel()
	old := newMac(t, "/r/boat", true)
	path := filepath.Join(t.TempDir(), "judgments.jsonl")
	got, err := call(old, exportOp, map[string]any{"path": path}, person)
	storetest.NoErr(t, err, "ledger.export")
	ex := got.(*gen.LedgerExportResult)
	if err := ex.Validate(); err != nil || ex.Rows != 3 || ex.Repos != 1 || ex.Path != path || ex.Bytes == 0 {
		t.Fatalf("export = %+v (%v)", ex, err)
	}
	if _, err := call(old, exportOp, map[string]any{"path": path}, person); messageKey(err) != "error.ledger.file_exists" {
		t.Errorf("export over an existing file: %v, want error.ledger.file_exists", err)
	}
	if _, err := call(old, exportOp, map[string]any{"path": path, "overwrite": true}, person); err != nil {
		t.Errorf("export with overwrite: %v", err)
	}
	if _, err := call(old, exportOp, map[string]any{"path": "/no/such/folder/x.jsonl"}, person); messageKey(err) != "error.ledger.bad_path" {
		t.Errorf("export into a missing folder: %v, want error.ledger.bad_path", err)
	}

	fresh := newMac(t, "/r/boat", false)
	// This Mac changed the rule after the export: the import keeps it and lists the conflict.
	storetest.NoErr(t, fresh.db.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO suppressions SELECT 's1', id, 'r', NULL, NULL, 'notes/**', NULL, 'mine', 'human', 99, NULL, 'local', 'user:local' FROM repositories`)
		return err
	}), "local rule")
	got, err = call(fresh, importOp, map[string]any{"path": path, "dry_run": true}, person)
	storetest.NoErr(t, err, "ledger.import dry run")
	if dry := got.(*gen.LedgerImportResult); dry.Imported != 2 {
		t.Errorf("dry run = %+v", dry)
	}
	got, err = call(fresh, importOp, map[string]any{"path": path}, person)
	storetest.NoErr(t, err, "ledger.import")
	im := got.(*gen.LedgerImportResult)
	if err := im.Validate(); err != nil {
		t.Fatal(err)
	}
	if im.Imported != 2 || im.Unchanged != 0 || im.UnmatchedRepos == nil || len(im.Conflicts) != 1 {
		t.Fatalf("import = %+v", im)
	}
	if c := im.Conflicts[0]; c.Kind != "suppressions" || c.Kept != gen.LedgerConflictKeptExisting || c.Reason == "" {
		t.Errorf("conflict = %+v", c)
	}
	// A second import changes nothing.
	got, err = call(fresh, importOp, map[string]any{"path": path}, person)
	storetest.NoErr(t, err, "ledger.import again")
	if again := got.(*gen.LedgerImportResult); again.Imported != 0 || again.Unchanged != 2 {
		t.Errorf("second import = %+v", again)
	}

	other := filepath.Join(t.TempDir(), "notes.txt")
	storetest.NoErr(t, os.WriteFile(other, []byte("shopping list\n"), 0o600), "write")
	if _, err := call(fresh, importOp, map[string]any{"path": other}, person); messageKey(err) != "error.ledger.not_an_export" {
		t.Errorf("import of a text file: %v, want error.ledger.not_an_export", err)
	}
	if _, err := call(fresh, importOp, map[string]any{"path": other + ".gone"}, person); messageKey(err) != "error.ledger.file_missing" {
		t.Errorf("import of a missing file: %v, want error.ledger.file_missing", err)
	}
	agent := &gen.Principal{SubjectID: "agent:x", Kind: gen.PrincipalKindAgent, OrgID: "local"}
	if _, err := call(fresh, importOp, map[string]any{"path": path}, agent); !errors.Is(err, dispatch.ErrForbidden) {
		t.Errorf("import by an agent: %v, want forbidden", err)
	}
}

func TestLedgerOpsWithoutHost(t *testing.T) {
	t.Parallel()
	type bare struct{ kit.Runtime }
	if _, err := call(bare{}, exportOp, map[string]any{"path": "/tmp/x.jsonl"}, person); messageKey(err) != "error.unavailable" {
		t.Errorf("export without a host: %v", err)
	}
	if _, err := call(bare{}, importOp, map[string]any{"path": "/tmp/x.jsonl"}, person); messageKey(err) != "error.unavailable" {
		t.Errorf("import without a host: %v", err)
	}
}
