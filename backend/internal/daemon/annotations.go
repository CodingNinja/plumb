package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	ann "plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/service/kit"
	svcann "plumb.app/backend/internal/service/annotations"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// The shared annotations file (APP_DESIGN §9.5): the daemon serves the ledger file's place, the consent, and the one
// write Plumb makes into a repository, .plumb/annotations.json, on the person's explicit export.

var _ svcann.Host = (*Daemon)(nil)

// LedgerFile implements svcann.Host: ledger.sqlite and its write-ahead log.
func (d *Daemon) LedgerFile() (path string, size int64) {
	path = files.Layout{Base: d.dataDir}.LedgerPath()
	for _, p := range []string{path, path + "-wal"} {
		if fi, err := os.Stat(p); err == nil {
			size += fi.Size()
		}
	}
	return path, size
}

// GeneratedBy implements svcann.Host: "Plumb" and the version this binary was built as, when it has one.
func (d *Daemon) GeneratedBy() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return "Plumb " + info.Main.Version
	}
	return "Plumb"
}

// AnnotationsShared implements svcann.Host.
func (d *Daemon) AnnotationsShared(ctx context.Context, repoID string) (bool, error) {
	rid, err := ids.Parse(repoID)
	if err != nil {
		return false, fmt.Errorf("%w: %s", kit.ErrRepoMissing, repoID)
	}
	ok, _, err := d.ledger.ConsentInForce(ctx, rid, recledger.ConsentShareAnnotations)
	return ok, err
}

// ExportAnnotations implements svcann.Host: the consent first (the person asked for this write), then the file,
// written atomically under the repository's folder. A file that already holds exactly data is left untouched.
func (d *Daemon) ExportAnnotations(ctx context.Context, who actor.Actor, repoID string, data []byte) error {
	rid, err := ids.Parse(repoID)
	if err != nil {
		return fmt.Errorf("%w: %s", kit.ErrRepoMissing, repoID)
	}
	row, err := d.reg.Get(ctx, rid)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%w: %s", kit.ErrRepoMissing, repoID)
	}
	if err != nil {
		return err
	}
	if fi, err := os.Stat(row.RootPath); err != nil || !fi.IsDir() {
		return fmt.Errorf("%w: the folder of %s is not available", kit.ErrRepoMissing, repoID)
	}
	if _, err := d.ledger.GrantConsent(ctx, who, rid, recledger.ConsentShareAnnotations, "repository", d.ids.New().String(),
		d.clk.Now()); err != nil {
		return err
	}
	if old, err := os.ReadFile(filepath.Join(row.RootPath, filepath.FromSlash(ann.Path))); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := ann.WriteFile(row.RootPath, data); err != nil {
		return err
	}
	d.log.InfoContext(ctx, "annotations: shared file written", "repo", repoID, "path", ann.Path, "bytes", len(data))
	return nil
}
