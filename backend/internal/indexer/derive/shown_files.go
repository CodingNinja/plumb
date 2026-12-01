package derive

import (
	"bytes"
	"context"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refs"

	"plumb.app/backend/internal/store"
)

// shownFiles returns every file the snapshot shows, ordered by path, without tombstones.
//
// A checked-out copy and a branch are stored as an overlay: only the paths that differ from the default branch
// (store.OverlayReader). env.Index.SnapshotFiles returns those rows alone, so an engine that asks "which files does
// this copy have?" through it sees an almost empty tree whenever the copy is close to the default branch: every
// folder looked empty ("Not built yet" for folders full of code), and every file a decision relies on looked gone.
// Any engine that means the copy's whole tree reads it here. An environment without the overlay reader (a unit-test
// fake) has full snapshots only, where the snapshot's own rows are the whole tree.
func shownFiles(ctx context.Context, env *Env) ([]store.SnapshotFile, error) {
	var out []store.SnapshotFile
	if env.Overlays == nil {
		own, err := pageAll(func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
			return env.Index.SnapshotFiles(ctx, env.Key, p)
		})
		if err != nil {
			return nil, err
		}
		for i := range own {
			if own[i].Status != store.FileTombstone {
				out = append(out, own[i])
			}
		}
		return out, nil
	}
	for f, err := range env.Overlays.EffectiveFiles(ctx, env.Key) {
		if err != nil {
			return nil, err
		}
		if f.Status != store.FileTombstone {
			out = append(out, f)
		}
	}
	return out, nil
}

// folderShown reports whether the snapshot shows at least one file under the folder path (no trailing slash). A
// document that names a folder ("see `process/hotspots/`") names something that exists as long as the folder holds a
// file: a folder is never a row of the file list, so looking it up as a file always fails. An environment without
// the overlay reader answers false.
func folderShown(ctx context.Context, env *Env, path string) (bool, error) {
	path = strings.TrimSuffix(path, "/")
	if env.Overlays == nil || path == "" {
		return false, nil
	}
	// Every path under the folder sorts between "<path>/" and "<path>0" ('0' is the byte after '/').
	fs, err := env.Overlays.EffectiveFilesBetween(ctx, env.Key, path+"/", path+"0", 1)
	if err != nil {
		return false, err
	}
	return len(fs) > 0, nil
}

// directoryRef reports whether edge e is a document's reference to a folder: the link resolver found a folder of
// that name (by its full path, or by the end of its path for a name written relative to the folder a table or
// paragraph describes, such as `examples/valid/`) and the refs engine recorded the match as "directory". Such an
// edge points at something that exists and is not a file, so no engine may look it up as a file and call it gone.
func directoryRef(e *engine.Edge) bool {
	return e.Evidence != nil && bytes.Contains(e.Evidence.Detail, []byte(`"match":"`+refs.MatchDirectory+`"`))
}
