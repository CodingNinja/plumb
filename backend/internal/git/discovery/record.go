package discovery

import (
	"context"
	"time"

	"plumb.app/backend/internal/git/contract"
)

// Record is the one-time discovery result, cached in the ledger settings by an implementation of Cache.
type Record struct {
	Git contract.Executable
	// GitModTime and GitSize are the stat of Git.Path when it was validated; Revalidate compares them.
	GitModTime time.Time
	GitSize    int64
	// Editors maps an editor CLI name (cursor, code, zed, xed, subl) to its absolute path. Missing names are absent.
	Editors map[string]string
	// Probe is the V31 result for Git.
	Probe ProbeResult
	// DiscoveredAt is the injected clock's time when discovery finished.
	DiscoveredAt time.Time
}

// Cache persists a Record. The ledger settings implement it (a later task); discovery only needs these two calls.
type Cache interface {
	// Load returns the stored record, or ok = false when none was stored.
	Load(ctx context.Context) (rec Record, ok bool, err error)
	// Store replaces the stored record.
	Store(ctx context.Context, rec *Record) error
}
