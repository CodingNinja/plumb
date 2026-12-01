package pipeline_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/indexer/reattach"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// progressive is a telltale sandbox whose own pipeline publishes in stages (symbol tiers of 25 files).
func newProgressive(t *testing.T, cat []derive.Engine) *derived {
	return newProgressiveLogged(t, cat, nil)
}

// lockedBuffer is a log sink the pipeline's goroutines can share.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newProgressiveLogged(t *testing.T, cat []derive.Engine, log *slog.Logger) *derived {
	t.Helper()
	clk := clock.Fixed(storetest.Epoch) // the cold twin's clock (m3env's default), so the dumps can agree
	e := telltale(t, m3env.Options{Clock: clk})
	d := &derived{Env: e, asOf: &atomic.Int64{}}
	d.asOf.Store(pipeline.DayBoundaryAsOf(clk, time.UTC)())
	var err error
	d.p, err = pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: d.asOf.Load, Catalogue: cat, Progressive: true, SymbolBatch: 70, FailFast: true, Logger: log,
	})
	storetest.NoErr(t, err, "pipeline.New")
	return d
}

// A progressive cold run publishes more than once, leaves source tiers pending, and after every tier the index
// dumps like a cold run that published once.
func TestProgressiveColdPublishesInStagesAndEndsLikeACold(t *testing.T) {
	t.Parallel()
	d := newProgressive(t, nil) // the registered catalogue, as the daemon runs it, and as the cold twin does
	storetest.NoErr(t, d.p.Cold(t.Context()), "progressive Cold")
	afterCold := d.p.Counters().Publishes
	if afterCold < 3 {
		t.Fatalf("a progressive cold run published %d times, want one per stage (at least 3)", afterCold)
	}
	if !d.p.SymbolsPending() {
		t.Fatal("no source tier is pending after the cold run: the fixture has source files, tiers 2 files wide")
	}
	last := d.generation(t)
	tiers := 0
	for {
		more, err := d.p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
		tiers++
		if g := d.generation(t); g <= last {
			t.Fatalf("tier %d left the generation at %d (was %d): a tier publishes", tiers, g, last)
		} else {
			last = g
		}
		if !more {
			break
		}
	}
	if d.p.SymbolsPending() {
		t.Fatal("tiers pending after the last one")
	}
	if more, err := d.p.IndexSymbols(t.Context()); more || err != nil {
		t.Fatalf("IndexSymbols with nothing pending = %v, %v", more, err)
	}
	var got, want bytes.Buffer
	twin := coldTwin(t, d.Env)
	if g, w := d.DumpTo(t, &got), twin.DumpTo(t, &want); g != w {
		gl, wl := lines(got.String()), lines(want.String())
		var only, missing []string
		for l := range gl {
			if !wl[l] {
				only = append(only, "+ "+l)
			}
		}
		for l := range wl {
			if !gl[l] {
				missing = append(missing, "- "+l)
			}
		}
		slices.Sort(only)
		slices.Sort(missing)
		cut := func(ls []string) string {
			ls = ls[:min(len(ls), 4)]
			for i := range ls {
				ls[i] = ls[i][:min(len(ls[i]), 500)]
			}
			return strings.Join(ls, "\n")
		}
		t.Fatalf("a progressive index dumps differently from a cold one: %d lines only here, %d only cold:\n%s\n%s", len(only), len(missing), cut(only), cut(missing))
	}
}

// Before the first L1 derive ran, the documents and the knowledge contents were already published.
func TestProgressiveDocumentsArePublishedBeforeDerive(t *testing.T) {
	t.Parallel()
	cat := m4env.NewFakes().Catalogue()
	links, _ := cat[0].(*m4env.FakeEngine)
	inner := links.RunFunc
	d := newProgressive(t, cat)
	var atL1 atomic.Int64 // generation + 1 when the first L1 run started
	ix := d.Index(t)
	links.RunFunc = func(ctx context.Context, env *derive.Env) error {
		if atL1.Load() == 0 {
			rec, err := ix.Repository(ctx)
			if err != nil {
				return err
			}
			atL1.Store(rec.Generation + 1)
		}
		if inner == nil {
			return nil
		}
		return inner(ctx, env)
	}
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	if g := atL1.Load() - 1; g < 2 {
		t.Fatalf("generation %d when derive began: want the documents and the contents published (2 or more)", g)
	}
}

// A stage that fails publishes nothing: the stages before it stay, and the next run is a full one.
func TestProgressiveFailureKeepsThePublishedStagesAndRetriesInFull(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	cat := fakes.Catalogue()
	links, _ := cat[0].(*m4env.FakeEngine)
	inner := links.RunFunc
	var fail atomic.Bool
	fail.Store(true)
	boom := errors.New("l1 failed")
	links.RunFunc = func(ctx context.Context, env *derive.Env) error {
		if fail.Load() {
			return boom
		}
		if inner == nil {
			return nil
		}
		return inner(ctx, env)
	}
	d := newProgressive(t, cat)
	if err := d.p.Cold(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("Cold with a failing L1 engine = %v, want %v", err, boom)
	}
	before := d.p.Counters().Publishes
	if before == 0 || d.generation(t) != before {
		t.Fatalf("documents stage: %d publishes, generation %d; want the first stages published", before, d.generation(t))
	}
	if d.p.SymbolsPending() {
		t.Fatal("source tiers pending after a failed cold run")
	}
	fail.Store(false)
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold again")
	if !d.p.SymbolsPending() {
		t.Fatal("the retry left no tiers: it did not run the staged cold run")
	}
}

// The first scan shows provisional documents first (stage first_useful), the real documents replace them in place
// (stage documents), and until the last source tier landed no link says a symbol is missing: a symbol mention that
// matches nothing yet is stored as not checked.
func TestProgressiveShowsProvisionalDocumentsFirstAndKeepsSymbolLinksUnchecked(t *testing.T) {
	t.Parallel()
	var sink lockedBuffer
	d := newProgressiveLogged(t, nil, slog.New(slog.NewTextHandler(&sink, nil)))
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	var stages []string
	for l := range strings.SplitSeq(sink.String(), "\n") {
		if _, rest, ok := strings.Cut(l, "pipeline: stage published"); ok {
			if _, st, ok := strings.Cut(rest, "stage="); ok {
				stages = append(stages, strings.Fields(st)[0])
			}
		}
	}
	if want := []string{"first_useful", "documents", "cold_documents"}; len(stages) < len(want) || !slices.Equal(stages[:len(want)], want) {
		t.Fatalf("stages published %v, want %v first", stages, want)
	}

	x, err := d.Files.Index(t.Context(), d.ID)
	storetest.NoErr(t, err, "Files.Index")
	docs, err := recindex.NewDocuments(x.DB(), d.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := docs.Documents(t.Context(), page)
		storetest.NoErr(t, err, "Documents")
		for i := range rows {
			// A p_ document that stays is a file git does not track (it has its first sighting stored); the first
			// scan's provisional documents have none.
			if _, seen, err := docs.FirstSeen(t.Context(), rows[i].OriginPath); rows[i].UID.Kind() == core.DocProvisional && (err != nil || !seen) {
				t.Fatalf("%s is still a first-scan provisional document after the documents pass (%v)", rows[i].OriginPath, err)
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}

	if !d.p.SymbolsPending() {
		t.Fatal("no source tier pending")
	}
	links, err := recindex.NewLinkResolutions(x.DB(), d.ID.String())
	storetest.NoErr(t, err, "NewLinkResolutions")
	snaps, _, err := d.Index(t).Snapshots(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Snapshots")
	for i := range snaps {
		if !snaps[i].Default {
			continue
		}
		for page := (store.Page{Limit: store.MaxLimit}); ; {
			rows, next, err := links.Resolutions(t.Context(), snaps[i].Key, page)
			storetest.NoErr(t, err, "Resolutions")
			for j := range rows {
				if rows[j].Status == store.LinkMissingSymbol {
					t.Fatalf("link %v is missing_symbol while source tiers are pending", rows[j].Link)
				}
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
	}
}

// longHistory is a scratch repository of n commits written by git fast-import: the first adds docs/a.md (linking
// docs/b.md and a missing docs/missing.md) and docs/b.md, every later one edits notes.txt only. It returns the folder
// and the first commit's id.
func longHistory(t *testing.T, n int) (root, first string) {
	t.Helper()
	root = t.TempDir()
	testsupport.ScratchGit(t, root, "init", "-q", "-b", "main")
	var s strings.Builder
	data := func(body string) { fmt.Fprintf(&s, "data %d\n%s\n", len(body), body) }
	for i := 1; i <= n; i++ {
		at := storetest.Epoch.Add(time.Duration(i-n) * time.Minute).Unix()
		fmt.Fprintf(&s, "commit refs/heads/main\nmark :%d\nauthor t <t@example.com> %d +0000\ncommitter t <t@example.com> %d +0000\n", i, at, at)
		data(fmt.Sprintf("commit %d", i))
		if i > 1 {
			fmt.Fprintf(&s, "from :%d\n", i-1)
		} else {
			s.WriteString("M 100644 inline docs/a.md\n")
			data("# A\n\nSee [B](b.md) and [the gone page](missing.md).\n")
			s.WriteString("M 100644 inline docs/b.md\n")
			data("# B\n\nNothing links out of here.\n")
		}
		s.WriteString("M 100644 inline notes.txt\n")
		data(fmt.Sprintf("note %d\n", i))
	}
	cmd := exec.Command("git", "fast-import", "--quiet") //nolint:gosec // G204: a test helper on a temp dir
	cmd.Dir, cmd.Env, cmd.Stdin = root, testsupport.ScratchEnv(t), strings.NewReader(s.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v: %s", err, out)
	}
	testsupport.ScratchGit(t, root, "reset", "-q", "--hard", "main")
	first = strings.TrimSpace(testsupport.ScratchGit(t, root, "rev-list", "--max-parents=0", "main"))
	return root, first
}

// On a repository with 2,000 commits a cold progressive run publishes documents, links and findings from the tip
// tree before the history stage starts: the index holds the tip commit only, and every document is a d_ document
// whose origin is the tip (provisional). The history backfill then gives docs/a.md its real id, the commit that added
// it, and what the ledger recorded against the tip-time id is re-attached to the real one, not lost.
func TestProgressiveTipTreePublishesBeforeHistory(t *testing.T) {
	t.Parallel()
	root, first := longHistory(t, 2000)
	clk := clock.Fixed(storetest.Epoch)
	e := m3env.Open(t, root, m3env.Options{Clock: clk, WithLedger: true, Selector: m3env.NewFakeSelector()})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC), Progressive: true, SymbolBatch: 70, FailFast: true,
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")
	if !p.SymbolsPending() {
		t.Fatal("nothing pending after the cold run: the history backfill must be left for later")
	}

	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	ix := e.Index(t)
	commits, _, err := ix.Commits(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Commits")
	if len(commits) != 1 {
		t.Fatalf("the index holds %d commits before the backfill, want the tip only", len(commits))
	}
	tip := commits[0].Commit.OID
	docs, err := recindex.NewDocuments(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	a := repoPath(t, "docs/a.md")
	var tipID core.DocUID
	rows, _, err := docs.Documents(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Documents")
	for i := range rows {
		if rows[i].UID.Kind() != core.DocCommitted || rows[i].Origin != tip {
			t.Fatalf("document %s is %s from %s before the backfill, want a d_ document from the tip %s", rows[i].OriginPath, rows[i].UID, rows[i].Origin, tip)
		}
		if rows[i].OriginPath == a {
			tipID = rows[i].UID
		}
	}
	if tipID.IsZero() {
		t.Fatalf("no document for docs/a.md among %d", len(rows))
	}
	count := func(table string) int {
		var n int
		storetest.NoErr(t, x.DB().Readers().QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n), "count "+table)
		return n
	}
	if count("link_resolutions") == 0 || count("findings") == 0 {
		t.Fatalf("before the backfill: %d link resolutions, %d findings; want both published from the tip tree", count("link_resolutions"), count("findings"))
	}

	// A judgment recorded on the tip-time id: its anchor is captured now, as a judgment writer does.
	contents, err := recindex.NewContents(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewContents")
	rp, err := reattach.New(&reattach.Deps{
		RepoID: e.ID, Org: e.Registered.OrgID, Index: ix, Docs: docs, Content: contents, Ledger: e.Ledger, Now: clk.Now,
	})
	storetest.NoErr(t, err, "reattach.New")
	storetest.NoErr(t, rp.CaptureAnchors(t.Context(), tipID), "CaptureAnchors")

	for more := true; more; {
		more, err = p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
	}
	commits, _, err = ix.Commits(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Commits after the backfill")
	if len(commits) < 2 {
		t.Fatalf("the backfill left %d commits in the index, want the history", len(commits))
	}
	added := core.CommittedDocUID(first, a)
	if added == tipID {
		t.Fatal("the tip-time id equals the real one: the fixture must add docs/a.md long before the tip")
	}
	row, err := docs.Document(t.Context(), added)
	storetest.NoErr(t, err, "the real document of docs/a.md")
	if row.Origin.String() != first {
		t.Fatalf("docs/a.md comes from %s after the backfill, want the commit that added it, %s", row.Origin, first)
	}
	got, err := e.Ledger.Resolve(t.Context(), e.ID, tipID)
	storetest.NoErr(t, err, "Resolve")
	if got != added {
		t.Fatalf("the tip-time id %s resolves to %s after the backfill, want it re-attached to %s", tipID, got, added)
	}
}
