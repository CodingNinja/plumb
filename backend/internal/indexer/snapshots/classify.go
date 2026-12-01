package snapshots

import (
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/gitingest"
	"plumb.app/backend/internal/store"
)

// classification classifies a path exactly as gitingest does for the default snapshot (path only, the built-in adapter
// registry), so a file has one kind, language and adapter whichever snapshot shows it and reconciliation sees no
// difference between them.
func classification(p core.RepoPath) gitingest.Class { return gitingest.Classify(p, nil) }

// classify returns the file kind of a path.
func classify(p core.RepoPath) store.FileKind { return classification(p).Kind }

// file returns a snapshot row for p with its classification filled in.
func file(p core.RepoPath, f store.SnapshotFile) store.SnapshotFile { //nolint:gocritic // hugeParam: a row template, built once per file.
	c := classification(p)
	f.Path, f.Kind, f.Language, f.Adapter = p, c.Kind, c.Language, c.Adapter
	return f
}
