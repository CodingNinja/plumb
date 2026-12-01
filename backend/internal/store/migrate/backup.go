package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// BackupBeforePending returns a BeforePending hook that writes `<stem>.backup-<n>.sqlite` next to the database with
// VACUUM INTO and keeps the newest keep copies (APP_DESIGN section 9.1: ledger backups, keep 3). The number n grows
// by one per backup and is never reused.
func BackupBeforePending(dbPath string, keep int) func(context.Context, *sql.DB, []Migration) error {
	return func(ctx context.Context, db *sql.DB, _ []Migration) error {
		dir := filepath.Dir(dbPath)
		stem := strings.TrimSuffix(filepath.Base(dbPath), filepath.Ext(dbPath))
		existing, err := backups(dir, stem)
		if err != nil {
			return err
		}
		next := 1
		if len(existing) > 0 {
			next = existing[len(existing)-1].n + 1
		}
		target := filepath.Join(dir, fmt.Sprintf("%s.backup-%d.sqlite", stem, next))
		removePartials(dir, stem)
		partial := target + ".partial"
		if _, err := db.ExecContext(ctx, "VACUUM INTO ?", partial); err != nil {
			_ = os.Remove(partial)
			return fmt.Errorf("backup %s: %w", filepath.Base(target), err)
		}
		if err := syncPath(partial); err != nil {
			_ = os.Remove(partial)
			return fmt.Errorf("backup %s: %w", filepath.Base(target), err)
		}
		if err := os.Rename(partial, target); err != nil {
			_ = os.Remove(partial)
			return fmt.Errorf("backup %s: %w", filepath.Base(target), err)
		}
		_ = syncPath(dir)
		existing = append(existing, backupFile{n: next, path: target})
		for len(existing) > keep {
			if err := os.Remove(existing[0].path); err != nil {
				return fmt.Errorf("prune backup: %w", err)
			}
			existing = existing[1:]
		}
		return nil
	}
}

type backupFile struct {
	n    int
	path string
}

// backups lists existing backup files of stem in ascending order of n.
func backups(dir, stem string) ([]backupFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list backups: %w", err)
	}
	prefix, suffix := stem+".backup-", ".sqlite"
	var out []backupFile
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix))
		if err != nil {
			continue
		}
		out = append(out, backupFile{n: n, path: filepath.Join(dir, name)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].n < out[j].n })
	return out, nil
}

// removePartials deletes backup files a crash left half written (`<stem>.backup-<n>.sqlite.partial`).
func removePartials(dir, stem string) {
	matches, _ := filepath.Glob(filepath.Join(dir, stem+".backup-*.sqlite.partial"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
}

// syncPath flushes a file or directory to disk.
func syncPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
