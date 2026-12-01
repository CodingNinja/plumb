package ledgerseed_test

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/store/storetest/ledgerseed"
)

// seedDir locates fixtures/entropy-small/ledger-seed: PLUMB_FIXTURES, the repository root, or the main checkout
// when running in a linked worktree. A missing fixture skips the test, or fails it when PLUMB_REQUIRE_FIXTURES=1.
func seedDir(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..")
	var candidates []string
	if p := os.Getenv("PLUMB_FIXTURES"); p != "" {
		candidates = append(candidates, p)
	}
	candidates = append(candidates, filepath.Join(root, "fixtures", "entropy-small"))
	if gitFile, err := os.ReadFile(filepath.Join(root, ".git")); err == nil { //nolint:gosec // G304: a fixed repository path
		// A linked worktree: ".git" is a file "gitdir: <main>/.git/worktrees/<name>".
		if dir, ok := strings.CutPrefix(strings.TrimSpace(string(gitFile)), "gitdir: "); ok {
			if i := strings.Index(dir, "/.git/worktrees/"); i > 0 {
				candidates = append(candidates, filepath.Join(dir[:i], "fixtures", "entropy-small"))
			}
		}
	}
	for _, c := range candidates {
		d := filepath.Join(c, "ledger-seed")
		if _, err := os.Stat(d); err == nil { //nolint:gosec // G703: developer-set env path and fixed repository paths
			return d
		}
	}
	msg := "fixtures/entropy-small/ledger-seed is missing: run `make fixtures` (or set PLUMB_FIXTURES)"
	if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
		t.Fatal(msg)
	}
	t.Skip(msg)
	return ""
}

type env struct {
	db     *infra.DB
	target ledgerseed.Target
}

func newEnv(t *testing.T) env {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	f, err := files.Open(t.Context(), files.Layout{Base: t.TempDir()}, files.Deps{Clock: clk})
	storetest.NoErr(t, err, "files.Open")
	t.Cleanup(func() { _ = f.Close() })
	l, err := recledger.New(f.Ledger())
	storetest.NoErr(t, err, "ledger.New")
	id := ids.NewV7(clk, rand.Reader).New()
	owner := actor.LocalOwner()
	storetest.NoErr(t, l.Update(t.Context(), owner, func(tx store.LedgerTx) error {
		return tx.InsertRepository(&store.Repository{
			ID: id, DisplayName: "telltale", RootPath: "/work/telltale", OrgID: owner.Org,
			Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)},
			AddedAt: storetest.Epoch, QuietStartUntil: storetest.Epoch.AddDate(0, 0, 7),
		})
	}), "register repository")
	return env{db: f.Ledger(), target: ledgerseed.Target{RepoID: id, Org: owner.Org}}
}

func (e env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	storetest.NoErr(t, e.db.Readers().QueryRowContext(t.Context(), query, args...).Scan(&n), query)
	return n
}

func TestLoadEverySeed(t *testing.T) {
	t.Parallel()
	dir := seedDir(t)
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	storetest.NoErr(t, err, "glob")
	if len(paths) != 6 {
		t.Fatalf("found %d seeds, want 6", len(paths))
	}
	for _, p := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(p), ".json"), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			sum, err := ledgerseed.Load(t.Context(), e.db, p, e.target)
			storetest.NoErr(t, err, "Load")
			if sum.Judgments == 0 || len(sum.DocIDs) == 0 {
				t.Fatalf("summary %+v is empty", sum)
			}
			if n := e.count(t, `SELECT count(*) FROM doc_anchors WHERE repo_id <> ?`, e.target.RepoID.String()); n != 0 {
				t.Errorf("%d anchors kept the seed's repository id", n)
			}
		})
	}
}

func TestSquashMergeSeed(t *testing.T) {
	t.Parallel()
	const doc = "b_msdidvrmnneq2kzgnitv"
	e := newEnv(t)
	repoID := e.target.RepoID.String()
	sum, err := ledgerseed.Load(t.Context(), e.db, filepath.Join(seedDir(t), "squashMergeAgentBranch.json"), e.target)
	storetest.NoErr(t, err, "Load")
	if sum.Judgments != 20 || len(sum.DocIDs) != 1 || sum.DocIDs[0] != doc {
		t.Fatalf("summary %+v, want 20 judgments on %s", sum, doc)
	}
	for table, want := range map[string]int{"finding_states": 18, "verifications": 1, "doc_overrides": 1, "doc_anchors": 20} {
		if n := e.count(t, `SELECT count(*) FROM `+table+` WHERE repo_id = ?`, repoID); n != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM doc_anchors WHERE repo_id = ? AND doc_id = ?`, repoID, doc); n != 20 {
		t.Errorf("%d anchors on %s, want 20", n, doc)
	}
	// Seed seconds became ledger milliseconds; org comes from the target; the actor stays.
	if n := e.count(t, `SELECT count(*) FROM finding_states WHERE at = 1780351947000 AND org_id = 'local' AND actor_id = 'mara'`); n != 1 {
		t.Errorf("first finding state: %d rows at 1780351947000, want 1", n)
	}
	var blob int
	storetest.NoErr(t, e.db.Readers().QueryRowContext(t.Context(),
		`SELECT length(minhash_sig) FROM doc_anchors LIMIT 1`).Scan(&blob), "minhash")
	if blob != 4*store.AnchorMinHashValues {
		t.Errorf("anchor signature has %d bytes, want %d", blob, 4*store.AnchorMinHashValues)
	}
	// Every row has its feed row: 20 anchors + 18 + 1 + 1 judgments.
	for kind, want := range map[string]int{
		store.EntityDocAnchor: 20, ledgerseed.EntityFindingState: 18, ledgerseed.EntityVerification: 1,
		ledgerseed.EntityDocOverride: 1,
	} {
		if n := e.count(t, `SELECT count(*) FROM change_feed WHERE entity_kind = ? AND repo_id = ? AND org_id = 'local'`, kind, repoID); n != want {
			t.Errorf("feed rows of %s: %d, want %d", kind, n, want)
		}
	}
}

func TestLoadIsIdempotent(t *testing.T) {
	t.Parallel()
	dir := seedDir(t)
	for _, name := range []string{"squashMergeAgentBranch", "claimValues", "premiseRefusal"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			p := filepath.Join(dir, name+".json")
			first, err := ledgerseed.Load(t.Context(), e.db, p, e.target)
			storetest.NoErr(t, err, "first Load")
			feed := e.count(t, `SELECT count(*) FROM change_feed`)
			rows := e.count(t, `SELECT (SELECT count(*) FROM doc_anchors) + (SELECT count(*) FROM finding_states)
				+ (SELECT count(*) FROM verifications) + (SELECT count(*) FROM verification_dependencies)
				+ (SELECT count(*) FROM doc_overrides) + (SELECT count(*) FROM refutations)`)
			second, err := ledgerseed.Load(t.Context(), e.db, p, e.target)
			storetest.NoErr(t, err, "second Load")
			if first.Judgments != second.Judgments {
				t.Errorf("summaries differ: %+v and %+v", first, second)
			}
			if n := e.count(t, `SELECT count(*) FROM change_feed`); n != feed {
				t.Errorf("feed grew from %d to %d rows", feed, n)
			}
			if n := e.count(t, `SELECT (SELECT count(*) FROM doc_anchors) + (SELECT count(*) FROM finding_states)
				+ (SELECT count(*) FROM verifications) + (SELECT count(*) FROM verification_dependencies)
				+ (SELECT count(*) FROM doc_overrides) + (SELECT count(*) FROM refutations)`); n != rows {
				t.Errorf("rows changed from %d to %d", rows, n)
			}
		})
	}
}

func TestLoadRefusesAnUnregisteredRepository(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.target.RepoID = ids.NewV7(storetest.NewClock(storetest.Epoch), rand.Reader).New()
	_, err := ledgerseed.Load(t.Context(), e.db, filepath.Join(seedDir(t), "claimValues.json"), e.target)
	if err == nil {
		t.Fatal("Load into an unregistered repository succeeded")
	}
}
