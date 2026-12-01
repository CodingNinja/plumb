package datadir

import "os"

// Save may write: this package is allowed to.
func Save(name string) error { return os.WriteFile(name, nil, 0o600) }
