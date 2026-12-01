package daemon

import (
	"context"
	"errors"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// indexWithFindings is a repository's index handle with the findings reader of the same index file: the service
// reaches the L2 findings with kit.As[store.FindingReader](repo.Index()) without kit.Repo changing (kit.Repo.Index).
// The index store is embedded as its concrete type, so every other interface it implements (the IndexWriter the
// watcher stores its checkpoint through) stays reachable with kit.As.
//
// It also carries the readers of the M5 stores that share the index file (claims, subsystems, decisions, ideas and directives),
// reached the same way with kit.As[store.ClaimReader] and the like (mp-15).
type indexWithFindings struct {
	*recindex.Index
	store.FindingReader
	store.ClaimReader
	store.SubsystemReader
	store.DecisionReader
	store.DirectiveReader
}

var (
	_ store.ClaimReader        = indexWithFindings{}
	_ store.SubsystemReader    = indexWithFindings{}
	_ store.DecisionReader     = indexWithFindings{}
	_ store.DirectiveReader    = indexWithFindings{}
	_ store.FindingReader      = indexWithFindings{}
	_ store.FindingBatchReader = indexWithFindings{}
	_ store.IndexReader        = indexWithFindings{}
)

// FindingsByFingerprint implements store.FindingBatchReader when the findings reader can read in a batch; else it
// reads one by one, so the answer is the same either way.
func (i indexWithFindings) FindingsByFingerprint(ctx context.Context, key store.SnapshotKey, fps []string) (map[string]store.FindingRecord, error) {
	if b, ok := i.FindingReader.(store.FindingBatchReader); ok {
		return b.FindingsByFingerprint(ctx, key, fps)
	}
	out := make(map[string]store.FindingRecord, len(fps))
	for _, fp := range fps {
		rec, err := i.FindingReader.Finding(ctx, key, fp)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[fp] = rec
	}
	return out, nil
}

// ledgerHandle is the runtime's ledger: the judgment store (which is a store.LedgerStore) that also reads the
// ledger as one snapshot value (store.LedgerSnapshotReader), so the service reaches both with kit.As on Ledger().
type ledgerHandle struct {
	*recledger.Judgments
	snaps *recledger.Snapshots
}

var (
	_ store.JudgmentStore        = ledgerHandle{}
	_ store.LedgerSnapshotReader = ledgerHandle{}
)

// Snapshot implements store.LedgerSnapshotReader.
func (l ledgerHandle) Snapshot(ctx context.Context, id repo.RepoID) (*ledgerview.Snapshot, error) {
	return l.snaps.Snapshot(ctx, id)
}
