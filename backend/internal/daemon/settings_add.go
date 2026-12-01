package daemon

import (
	"context"
	"os"
	"path/filepath"
)

// NotAFolderError means the path to register does not name an existing folder. repos.add turns it into a plain
// refusal (it matches the NotAFolder method, so the service layer needs no daemon import).
type NotAFolderError struct{ Path string }

func (e *NotAFolderError) Error() string    { return "daemon: " + e.Path + " is not an existing folder" }
func (e *NotAFolderError) NotAFolder() bool { return true }

// AddRepo implements the repos.add host: it registers the repository or folder at path (the registry keeps the
// row, so Open starts it again after a restart) and reports whether it was registered before. The repository's own
// folder is never written.
func (d *Daemon) AddRepo(ctx context.Context, path string) (repoID, root string, alreadyAdded bool, err error) {
	if !filepath.IsAbs(path) {
		return "", "", false, &NotAFolderError{Path: path}
	}
	if info, serr := os.Stat(path); serr != nil || !info.IsDir() {
		return "", "", false, &NotAFolderError{Path: path}
	}
	resolved, err := d.rootOf(ctx, path)
	if err != nil {
		return "", "", false, err
	}
	rows, err := d.allRepositories(ctx)
	if err != nil {
		return "", "", false, err
	}
	for i := range rows {
		if sameRoot(rows[i].RootPath, resolved) {
			alreadyAdded = true
			break
		}
	}
	rt, err := d.Register(ctx, path)
	if err != nil {
		return "", "", false, err
	}
	return rt.ID().String(), resolved, alreadyAdded, nil
}
