package derivetest

import (
	"context"
	"log/slog"
	"maps"
	"testing"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m2env"
)

// Options configure New. Every field is optional.
type Options struct {
	// AsOf is the frozen clock of the L2 context; the zero value means storetest.Epoch.
	AsOf time.Time
	// Ledger holds the ledger rows of the repository that the L2 engines read; nil means none.
	Ledger *ledgerview.Rows
	// Extracted is what the canned Extractor returns for a path.
	Extracted map[string]adapter.Output
	// Bytes is what the canned Extractor returns for a path; seeded documents add their own bytes.
	Bytes map[string][]byte
}

// Harness is one temporary data directory with a registered repository and its default snapshot, the real M3b
// stores of its index and the fakes of the M4 stores.
type Harness struct {
	T *testing.T
	// Files is the open data directory (ledger, cache, activity, and the repository's index).
	Files  *files.Files
	RepoID repo.RepoID
	// Key is the default snapshot, a ready branch snapshot at commit 1.
	Key  store.SnapshotKey
	AsOf time.Time

	// The M3b stores over the repository's real index database.
	Index     *recindex.Index
	Contents  *recindex.Contents
	Documents *recindex.Documents
	Overlays  *recindex.Overlays
	Links     *recindex.LinkResolutions

	// The fakes of the M4 stores; they share one state.
	Graph    *Graph
	Scores   *Scores
	Findings *Findings

	Extractor *Extractor
	Sink      *Sink
	// Ledger is the snapshot built from Options.Ledger.
	Ledger *ledgerview.Snapshot

	seeded []DocSpec
	docs   []SeededDoc
}

// New builds a Harness. The data directory is removed and the stores closed with the test.
func New(t *testing.T, o Options) *Harness {
	t.Helper()
	if o.AsOf.IsZero() {
		o.AsOf = storetest.Epoch
	}
	fs, err := files.Open(t.Context(), files.Layout{Base: t.TempDir()}, files.Deps{Clock: storetest.NewClock(storetest.Epoch)})
	storetest.NoErr(t, err, "files.Open")
	t.Cleanup(func() { storetest.NoErr(t, fs.Close(), "files.Close") })
	h := &Harness{
		T: t, Files: fs, RepoID: m2env.NewID(), AsOf: o.AsOf, Sink: &Sink{},
		Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"},
	}
	idx, err := fs.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	db, id := idx.DB(), h.RepoID
	h.Index, err = recindex.New(db, id)
	storetest.NoErr(t, err, "recindex.New")
	h.Contents, err = recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	h.Documents, err = recindex.NewDocuments(db, id.String())
	storetest.NoErr(t, err, "NewDocuments")
	h.Overlays, err = recindex.NewOverlays(db, id.String())
	storetest.NoErr(t, err, "NewOverlays")
	h.Links, err = recindex.NewLinkResolutions(db, id.String())
	storetest.NoErr(t, err, "NewLinkResolutions")

	w := newWorld(func(ctx context.Context, key store.SnapshotKey) ([]store.SnapshotDocumentRecord, error) {
		return allSnapshotDocuments(ctx, h.Documents, key)
	})
	h.Graph, h.Scores, h.Findings = &Graph{w}, &Scores{w}, &Findings{w}
	h.Extractor = &Extractor{outputs: o.Extracted, bytes: map[string][]byte{}}
	maps.Copy(h.Extractor.bytes, o.Bytes)
	if h.Extractor.outputs == nil {
		h.Extractor.outputs = map[string]adapter.Output{}
	}
	h.Ledger = NewLedger(t, h.RepoID, o.Ledger)
	h.registerRepository()
	return h
}

// allSnapshotDocuments pages through every snapshot document of key.
func allSnapshotDocuments(ctx context.Context, r store.DocumentReader, key store.SnapshotKey) ([]store.SnapshotDocumentRecord, error) {
	var out []store.SnapshotDocumentRecord
	var cur store.Cursor
	for {
		page, next, err := r.SnapshotDocuments(ctx, key, store.Page{Cursor: cur, Limit: store.MaxLimit})
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if next == "" {
			return out, nil
		}
		cur = next
	}
}

// registerRepository writes the repository row, commits 0 and 1 and the default snapshot at commit 1.
func (h *Harness) registerRepository() {
	t := h.T
	t.Helper()
	root := t.TempDir()
	facts := repo.Facts{
		WorktreeRoot: root, CommonDir: root + "/.git", ObjectFormat: repo.SHA1, DefaultRef: "refs/heads/main",
		RootCommit: storetest.IdxOID(t, 0),
	}
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.UpsertRepository(facts, repo.VolumeLocal, repo.WatchPolling); err != nil {
			return err
		}
		if err := tx.ReplaceWorktrees([]repo.Worktree{{Path: root, Main: true}}); err != nil {
			return err
		}
		if err := tx.PutCommits(commitSeq(storetest.IdxCommit(t, 0, 0), storetest.IdxCommit(t, 1, 0))); err != nil {
			return err
		}
		return tx.UpsertSnapshot(store.Snapshot{
			Key: h.Key, Tip: storetest.IdxOID(t, 1), Default: true, State: store.SnapshotReady, Generation: 1,
			IndexedAt: storetest.Epoch,
		})
	}), "register repository")
}

// Env returns a derive.Env for the pass of layer over the default snapshot: the real M3b readers, the fakes, the
// canned Extractor, the capturing sink, and for L2 the fixed L2 context and the ledger snapshot. The Dirty set is
// nil (a full run); a test sets env.Dirty to run incrementally.
func (h *Harness) Env(layer engine.Layer) *derive.Env {
	h.T.Helper()
	x, err := h.Files.Index(h.T.Context(), h.RepoID)
	storetest.NoErr(h.T, err, "Files.Index")
	env := &derive.Env{
		RepoID: h.RepoID, Key: h.Key, Default: h.Key, L1: engine.L1Context{SnapshotView: "primary", RuleVersions: map[string]int{}},
		Index: h.Index, Contents: h.Contents, Documents: h.Documents, Overlays: h.Overlays, Links: h.Links,
		Graph: h.Graph, Scores: h.Scores, Findings: h.Findings,
		Extractor: h.Extractor, Candidates: h.Sink, Logger: slog.New(slog.DiscardHandler),
		Files: h.Files, IndexDB: x.DB(),
	}
	if layer == engine.L2 {
		env.L2 = &derive.L2Env{
			Context: engine.L2Context{L1: env.L1, AsOf: h.AsOf.UnixMilli(), LedgerHash: h.Ledger.Hash()},
			Ledger:  h.Ledger,
		}
	}
	return env
}

// EnvFor is Env(spec.Layer) with a candidate sink that, like the runner's, refuses a rule spec does not own.
func (h *Harness) EnvFor(spec *engine.Spec) *derive.Env {
	env := h.Env(spec.Layer)
	rules := map[engine.RuleID]bool{}
	for _, r := range spec.Rules {
		rules[r] = true
	}
	env.Candidates = &owned{Sink: h.Sink, spec: *spec, rules: rules}
	return env
}

// Candidates returns what the engines emitted so far, in emission order.
func (h *Harness) Candidates() []engine.Candidate { return h.Sink.All() }

// DocUIDs returns the seeded documents' uids in seeding order.
func (h *Harness) DocUIDs() []core.DocUID {
	out := make([]core.DocUID, len(h.docs))
	for i := range h.docs {
		out[i] = h.docs[i].UID
	}
	return out
}
