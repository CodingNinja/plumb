package daemon

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	svcprivacy "plumb.app/backend/internal/service/privacy"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/infra"
)

var _ svcprivacy.Host = (*Daemon)(nil)

// resetBackupDir is where Reset Plumb moves what it removes, under the data directory, so a reset can be undone by
// moving the files back while Plumb is stopped.
const resetBackupDir = "reset-backups"

// Egress implements svcprivacy.Host. What left this Mac is the hosted-AI sends the router recorded (route
// "anthropic:<model>"); with every privacy switch off nothing is recorded and the list is empty.
func (d *Daemon) Egress(ctx context.Context, days int) (int64, []gen.EgressEntry, error) {
	now := d.clk.Now()
	since := now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	rows, err := d.files.Activity().Readers().QueryContext(ctx,
		"SELECT at, bytes_sent FROM router_activity WHERE route LIKE 'anthropic:%' AND bytes_sent > 0 AND at >= ? ORDER BY at DESC LIMIT 1000", since)
	if err != nil {
		return 0, nil, fmt.Errorf("daemon: egress: %w", err)
	}
	defer rows.Close()
	weekSince := now.Add(-7 * 24 * time.Hour).UnixMilli()
	var week int64
	entries := []gen.EgressEntry{}
	for rows.Next() {
		var at, n int64
		if err := rows.Scan(&at, &n); err != nil {
			return 0, nil, err
		}
		if at >= weekSince {
			week += n
		}
		entries = append(entries, gen.EgressEntry{At: time.UnixMilli(at).UTC(), Kind: gen.EgressKindOther, Destination: "api.anthropic.com", Bytes: n, Consented: true})
	}
	return week, entries, rows.Err()
}

// activityTables are emptied by DeleteActivity, children before parents. The retention setting is kept.
var activityTables = []string{
	"decisions_flagged", "context_reads", "transcript_events", "transcripts", "session_file_touches", "agent_events",
	"device_commands", "egress_payloads", "router_activity",
}

// DeleteActivity implements svcprivacy.Host.
func (d *Daemon) DeleteActivity(ctx context.Context) (int64, error) {
	var total int64
	err := d.files.Activity().Update(ctx, func(tx *infra.Tx) error {
		for _, t := range activityTables {
			r, err := tx.Exec("DELETE FROM " + t)
			if err != nil {
				return err
			}
			n, _ := r.RowsAffected()
			total += n
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("daemon: delete activity: %w", err)
	}
	return total, nil
}

// ServiceInfo implements svcprivacy.Host.
func (d *Daemon) ServiceInfo(context.Context) (gen.ServiceInfoResult, error) {
	l := files.Layout{Base: d.dataDir}
	v := "dev"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		v = bi.Main.Version
	}
	return gen.ServiceInfoResult{
		DataDir: d.dataDir, IndexLocation: filepath.Join(d.dataDir, "Repos"), LogPath: d.logPath(),
		IndexBytes:  dirBytes(filepath.Join(d.dataDir, "Repos")) + sizeOf(l.CachePath()),
		LedgerBytes: sizeOf(l.LedgerPath()), Version: v,
	}, nil
}

func (d *Daemon) logPath() string {
	if p := os.Getenv("PLUMB_LOG_FILE"); p != "" {
		return p
	}
	own := filepath.Join(d.dataDir, "logs", "plumbd.log")
	if _, err := os.Stat(own); err == nil {
		return own
	}
	if home, err := os.UserHomeDir(); err == nil {
		if p := filepath.Join(home, "Library", "Logs", "Plumb", "plumbd.log"); fileExists(p) {
			return p
		}
	}
	return own
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// sizeOf is the size of a database file with its write-ahead side files; a missing file is 0.
func sizeOf(path string) int64 {
	var n int64
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if fi, err := os.Stat(p); err == nil {
			n += fi.Size()
		}
	}
	return n
}

func dirBytes(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if fi, err := e.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// ServiceReset implements svcprivacy.Host: it stops this daemon (watching, indexing and every open database), then
// moves the index, caches, settings and activity (and the judgments only when asked) to a timestamped backup. Plumb
// restarts and indexes from scratch. Repositories and documents are never touched.
func (d *Daemon) ServiceReset(_ context.Context, alsoJudgments bool) ([]gen.ServiceResetKind, error) {
	if err := d.Close(); err != nil {
		d.log.Warn("daemon: reset: close", "err", err)
	}
	return resetDataDir(d.dataDir, alsoJudgments, d.clk.Now())
}

// resetDataDir is the destructive part, with the data directory injected. The caller has closed every open file.
// Nothing is deleted: each removed file moves to <dir>/reset-backups/<timestamp>/ so the reset can be undone.
func resetDataDir(dir string, alsoJudgments bool, now time.Time) ([]gen.ServiceResetKind, error) {
	if dir == "" || dir == "/" {
		return nil, fmt.Errorf("daemon: reset: no data directory")
	}
	l := files.Layout{Base: dir}
	backup := filepath.Join(dir, resetBackupDir, now.UTC().Format("20060102-150405"))
	type item struct {
		kind  gen.ServiceResetKind
		paths []string
	}
	db := func(p string) []string { return []string{p, p + "-wal", p + "-shm", p + "-journal"} }
	items := []item{
		{gen.ServiceResetKindIndex, []string{filepath.Join(dir, "Repos")}},
		{gen.ServiceResetKindCache, db(l.CachePath())},
		{gen.ServiceResetKindSettings, []string{filepath.Join(dir, "settings.json")}},
		{gen.ServiceResetKindActivity, db(l.ActivityPath())},
	}
	if alsoJudgments {
		items = append(items, item{gen.ServiceResetKindJudgments, db(l.LedgerPath())})
	}
	removed := []gen.ServiceResetKind{}
	for _, it := range items {
		moved := false
		for _, p := range it.paths {
			if !strings.HasPrefix(p, dir+string(filepath.Separator)) {
				continue
			}
			if _, err := os.Lstat(p); err != nil {
				continue
			}
			if err := os.MkdirAll(backup, 0o700); err != nil {
				return removed, fmt.Errorf("daemon: reset: %w", err)
			}
			if err := os.Rename(p, filepath.Join(backup, filepath.Base(p))); err != nil {
				return removed, fmt.Errorf("daemon: reset: move %s: %w", filepath.Base(p), err)
			}
			moved = true
		}
		if moved || it.kind == gen.ServiceResetKindIndex {
			removed = append(removed, it.kind)
		}
	}
	return removed, nil
}
