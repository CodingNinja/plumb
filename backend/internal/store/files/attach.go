package files

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"path/filepath"
	"sync"

	"modernc.org/sqlite"

	"plumb.app/backend/internal/store/schema/ledger"
)

// Index reader connections get the ledger ATTACHed read-only as "ledger" and the findings_effective TEMP view
// (APP_DESIGN §9.1, §9.4). A pool opens its own connections, so the work happens in a connection hook of the driver
// (decisions/m2-go-12-reader-attach.md): the hook is global to the driver, installed once, and acts only on
// read-only connections to an index path that an IndexFile registered.
var (
	hookMu    sync.RWMutex
	hookPaths = map[string]string{} // cleaned index path -> ledger path
)

// The driver keeps its hooks in a plain slice that every new connection reads, so the hook is installed at package
// init, before any goroutine can open a connection: installing it on the first Index call raced with connections
// other goroutines were opening (seen under -race by m3b-27).
func init() { sqlite.RegisterConnectionHook(attachLedger) }

// registerAttach makes every read-only connection to indexPath attach the ledger at ledgerPath until release is called.
func registerAttach(indexPath, ledgerPath string) (release func()) {
	key := filepath.Clean(indexPath)
	hookMu.Lock()
	hookPaths[key] = ledgerPath
	hookMu.Unlock()
	return func() {
		hookMu.Lock()
		delete(hookPaths, key)
		hookMu.Unlock()
	}
}

// attachLedger is the driver's connection hook. dsn is the DSN infra built: file:<path>?...&mode=ro for a reader.
func attachLedger(conn sqlite.ExecQuerierContext, dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil || u.Query().Get("mode") != "ro" {
		return nil //nolint:nilerr // not a DSN of ours: nothing to attach
	}
	hookMu.RLock()
	ledgerPath, ok := hookPaths[filepath.Clean(u.Path)]
	hookMu.RUnlock()
	if !ok {
		return nil
	}
	ctx := context.Background()
	uri := (&url.URL{Scheme: "file", Path: ledgerPath, RawQuery: "mode=ro"}).String()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS ledger", []driver.NamedValue{{Ordinal: 1, Value: uri}}); err != nil {
		return fmt.Errorf("files: attach ledger read-only: %w", err)
	}
	return ledger.InstallView(ctx, connExec{conn})
}

// connExec adapts the driver's connection to ledger.Execer.
type connExec struct{ c sqlite.ExecQuerierContext }

func (e connExec) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	named := make([]driver.NamedValue, len(args))
	for i, a := range args {
		named[i] = driver.NamedValue{Ordinal: i + 1, Value: a}
	}
	return e.c.ExecContext(ctx, query, named)
}
