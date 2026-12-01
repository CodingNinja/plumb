package daemon

import "context"

// WriteReposFile runs one write of run/repos.json, as the spool loop does on each pass.
func (d *Daemon) WriteReposFile(ctx context.Context) (bool, error) { return d.writeReposFile(ctx) }
