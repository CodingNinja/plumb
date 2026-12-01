package pipeline_test

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// A human verified a document with a lockfile that names a symbol of a source file in a later tier (the PO's
// telltale ledger: workbench/.../runner.py::Runner). After a cold index, while that tier is still pending, the
// file's content row is not stored; claimstates used to fail on "store: not found: content <oid>", and with it the
// 15 engines after it, so the snapshot published with no findings (b2-36). Now the dependency counts as not
// checkable yet, every engine runs, and no snapshot is left incomplete.
func TestVerifiedSymbolInAPendingSourceTierDoesNotStopTheChecks(t *testing.T) {
	t.Parallel()
	clk := clock.Fixed(storetest.Epoch)
	root := tinyRepo(t)
	// A claim with checkable tokens, so the document has claims a verification covers.
	storetest.NoErr(t, os.WriteFile(filepath.Join(root, "docs/design.md"),
		[]byte("# Design\n\n- The sniffer polls `caps_tx` at `50` Hz. Back to the [readme](../README.md).\n"), 0o600), "write")
	testsupport.ScratchGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-am", "claim")
	e := m3env.Open(t, root, m3env.Options{Clock: clk, WithLedger: true})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Clock: clk, AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC),
		Progressive: true, SymbolBatch: 3, FailFast: true, // fail fast: an engine error fails the test
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "progressive Cold")
	if !p.SymbolsPending() {
		t.Fatal("no source tier is pending after the cold run")
	}

	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	db := x.DB().Readers()
	var docID string
	var stored int
	// The claim of docs/design.md (the only document with one), under the doc id claimstates reads.
	storetest.NoErr(t, db.QueryRowContext(t.Context(), `SELECT doc_id FROM claims LIMIT 1`).Scan(&docID),
		"docs/design.md has no claims: the verification would cover nothing")
	storetest.NoErr(t, db.QueryRowContext(t.Context(), `SELECT count(*) FROM contents c JOIN snapshot_files f ON f.content_oid = c.content_oid
		WHERE f.path = ?`, lateSource).Scan(&stored), "late content")
	if stored != 0 {
		t.Fatalf("%s's content is stored before its tier: the test no longer reproduces the pending tier", lateSource)
	}

	uid, err := core.ParseDocUID(docID)
	storetest.NoErr(t, err, "ParseDocUID")
	head := strings.TrimSpace(testsupport.ScratchGit(t, e.Root, "rev-parse", "HEAD"))
	js, err := recledger.NewJudgments(e.Ledger, clk, ids.NewV7(clk, rand.Reader))
	storetest.NoErr(t, err, "NewJudgments")
	storetest.NoErr(t, js.UpdateJudgments(t.Context(), actor.LocalOwner(), func(tx store.JudgmentTx) error {
		_, err := tx.RecordVerification(e.ID, &store.VerificationWrite{
			Doc: uid, CommitOID: head, DocContentOID: strings.Repeat("a", 40), Note: "checked",
			Deps: []store.VerificationDependency{{Kind: "symbol", SymbolKey: lateSource + "::caps_tx", Tier: "structural"}},
		})
		return err
	}), "RecordVerification")

	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 with a verified symbol in a pending tier")
	if inc := p.ChecksIncomplete(); len(inc) != 0 {
		t.Fatalf("checks incomplete after the L2 run: %v", inc)
	}
	var states int
	storetest.NoErr(t, db.QueryRowContext(t.Context(), `SELECT count(*) FROM claim_states`).Scan(&states), "claim states")
	if states == 0 {
		t.Fatal("claimstates wrote no states")
	}
	for more := true; more; {
		more, err = p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
	}
	if c := p.Counters(); c.EngineFailures != 0 || c.Failed != 0 {
		t.Fatalf("counters %+v: an engine failed", c)
	}
}

// An engine that fails for one snapshot (the default branch) leaves only that snapshot incomplete: the next snapshot
// (a worktree with a modified source file) runs every engine, including the one reading the failed engine's
// column. The not-computed columns used to carry over to every later snapshot of the run (b2-36: the active
// worktree skipped 16 engines with failed=[]).
func TestAFailureOnOneSnapshotDoesNotSkipEnginesOnTheNext(t *testing.T) {
	t.Parallel()
	root := tinyRepo(t)
	wt := filepath.Join(filepath.Dir(root), "wt")
	testsupport.ScratchGit(t, root, "worktree", "add", "-q", "-b", "feature", wt)
	storetest.NoErr(t, os.WriteFile(filepath.Join(wt, "src/f1.c"), []byte("int f1(void) { return 10; }\n"), 0o600), "modify")
	var readerOnWorktree atomic.Bool
	flaky := &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "flaky", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"doc_scores.freshness"}, Writes: []engine.Column{"doc_scores.validity"},
		},
		RunFunc: func(_ context.Context, env *derive.Env) error {
			if env.Key.Kind == store.SnapshotBranch && env.Key.Name == "refs/heads/main" {
				return errors.New("engine failed on main")
			}
			return nil
		},
	}
	reader := &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "reader", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"doc_scores.validity"}, Writes: []engine.Column{"doc_scores.authority"},
		},
		RunFunc: func(_ context.Context, env *derive.Env) error {
			if env.Key.Kind == store.SnapshotWorktree {
				readerOnWorktree.Store(true)
			}
			return nil
		},
	}
	fakes := m4env.NewFakes()
	cat := append(fakes.Catalogue(), flaky, reader)
	clk := clock.Fixed(storetest.Epoch)
	e := m3env.Open(t, root, m3env.Options{Clock: clk, Selector: m3env.NewFakeSelector()})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC), Catalogue: cat, ActiveWorktree: wt,
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold with an engine failing on the branch")
	if !readerOnWorktree.Load() {
		t.Fatal("the worktree skipped an engine for the branch's failure")
	}
	inc := p.ChecksIncomplete()
	if len(inc) != 1 || !slices.Equal(inc["branch:refs/heads/main"], []string{"flaky", "reader"}) {
		t.Fatalf("checks incomplete %v, want only the branch with flaky and reader", inc)
	}
}
