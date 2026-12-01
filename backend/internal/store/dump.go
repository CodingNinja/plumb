package store

import (
	"context"
	"errors"
	"io"
)

// ErrDumpLayer reports a dump layer the store cannot write yet.
var ErrDumpLayer = errors.New("store: dump layer not available")

// DumpLayer names one layer of derived data in a dump (APP_DESIGN §8.6).
type DumpLayer string

// The dump layers. L1 is every L1 table row by row; L2 is the findings summary (one row per finding plus meta.as_of
// and ledger_hash), not a dump of the L2 tables.
const (
	DumpL1 DumpLayer = "l1"
	DumpL2 DumpLayer = "l2"
)

// DumpOptions selects what DumpDerived writes.
type DumpOptions struct {
	// Layers lists the layers to dump; empty means L1 only. An unknown layer makes DumpDerived fail with
	// ErrDumpLayer rather than leave its rows out of the hash.
	Layers []DumpLayer
}

// IndexDumper writes the deterministic dump of an index's derived data, the input of the "incremental equals
// cold" and "rebuildable" invariants (APP_DESIGN §15.3 #7 and #1): the same logical index gives the same bytes
// however it was built.
type IndexDumper interface {
	// DumpDerived writes one JSON line per row to w, tables in a fixed order, rows sorted, rowids replaced by
	// natural keys, diagnostic and operational columns left out, and returns the lowercase hex SHA-256 of
	// exactly the bytes written.
	DumpDerived(ctx context.Context, w io.Writer, opts DumpOptions) (sha256 string, err error)
}
