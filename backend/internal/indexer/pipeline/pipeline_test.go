package pipeline_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
	"plumb.app/backend/internal/testsupport/m3env"
)

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

func TestJobRoundTripsThroughJSONv2(t *testing.T) {
	t.Parallel()
	in := pipeline.Job{
		Repo: m2env.NewID(), Kind: change.Fast, Worktree: "/work/r", Lane: change.P1,
		Paths:    []core.RepoPath{repoPath(t, "docs/a.md"), repoPath(t, "README.md")},
		Versions: pipeline.Versions{Engine: pipeline.EngineVersion, Adapters: map[contract.ID]int{contract.Markdown: 3}},
	}
	b, err := json.Marshal(in)
	storetest.NoErr(t, err, "Marshal")
	var out pipeline.Job
	storetest.NoErr(t, json.Unmarshal(b, &out), "Unmarshal")
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip:\n in  %+v\n out %+v\n json %s", in, out, b)
	}
	if c := out.Change(); c.Kind != change.Fast || c.Worktree != "/work/r" || len(c.Paths) != 2 || c.Repo != in.Repo {
		t.Fatalf("Change() = %+v", c)
	}
}

func TestNewRejectsMissingDeps(t *testing.T) {
	t.Parallel()
	if _, err := pipeline.New(pipeline.Deps{}); err == nil {
		t.Fatal("New with no deps succeeded")
	}
	if _, err := pipeline.New(pipeline.Deps{RepoID: m2env.NewID()}); err == nil {
		t.Fatal("New without Source, Files, Selector and Clock succeeded")
	}
}

// telltale opens a pipeline over a Sandbox copy of small/telltale and its linked worktree.
func telltale(t *testing.T, o m3env.Options) *m3env.Env { //nolint:gocritic // hugeParam: an Options literal, as m3env.Open takes it.
	t.Helper()
	sb := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	if o.Selector == nil {
		o.Selector = m3env.NewFakeSelector()
	}
	return m3env.Open(t, filepath.Join(sb, "telltale"), o)
}

// coldTwin is a cold run in a fresh data dir over e's folder, under e's repository id.
func coldTwin(t *testing.T, e *m3env.Env) *m3env.Env {
	t.Helper()
	other := m3env.Open(t, e.Root, m3env.Options{Selector: m3env.NewFakeSelector(), RepoID: e.ID})
	storetest.NoErr(t, other.Pipeline.Cold(t.Context()), "cold twin")
	return other
}

// sameAsCold fails the test, listing the differing dump lines, unless e dumps like a cold run of its folder.
func sameAsCold(t *testing.T, what string, e *m3env.Env) {
	t.Helper()
	var got, want bytes.Buffer
	g, w := e.DumpTo(t, &got), coldTwin(t, e).DumpTo(t, &want)
	if g == w {
		return
	}
	gl, wl := lines(got.String()), lines(want.String())
	var diff []string
	for l := range gl {
		if !wl[l] {
			diff = append(diff, "+ "+l)
		}
	}
	for l := range wl {
		if !gl[l] {
			diff = append(diff, "- "+l)
		}
	}
	slices.Sort(diff)
	t.Fatalf("%s: dump %s, cold dump of the same state %s; %d differing lines (+ only here, - only cold):\n%s",
		what, g, w, len(diff), strings.Join(diff[:min(len(diff), 20)], "\n"))
}

func lines(s string) map[string]bool {
	m := map[string]bool{}
	for l := range strings.SplitSeq(s, "\n") {
		m[l] = true
	}
	return m
}

func countDocs(t *testing.T, e *m3env.Env) int {
	t.Helper()
	ix := e.Index(t)
	snaps, _, err := ix.Snapshots(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Snapshots")
	for i := range snaps {
		if snaps[i].Default {
			rows, _, err := ix.SnapshotFiles(t.Context(), snaps[i].Key, store.Page{Limit: store.MaxLimit})
			storetest.NoErr(t, err, "SnapshotFiles")
			return len(rows)
		}
	}
	t.Fatal("no default snapshot")
	return 0
}

func TestColdTwiceDumpsIdentically(t *testing.T) {
	t.Parallel()
	e := telltale(t, m3env.Options{})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "first cold")
	first := e.Dump(t)
	c1 := e.Pipeline.Counters()
	if c1.Extracted == 0 || c1.DocsRuns != 1 || c1.LinkRuns < 2 || c1.HistoryWalks == 0 {
		t.Fatalf("first cold counters %+v: want contents extracted, one docs run, links of every snapshot, a walk", c1)
	}
	if c1.ReattachSkipped != 1 {
		t.Fatalf("reattach skipped %d times without a ledger registration, want 1", c1.ReattachSkipped)
	}
	if n := countDocs(t, e); n == 0 {
		t.Fatal("the default snapshot has no files")
	}
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "second cold")
	if second := e.Dump(t); second != first {
		t.Fatalf("second cold dump %s, first %s", second, first)
	}
	c2 := e.Pipeline.Counters()
	if c2.Extracted != c1.Extracted || c2.CommitsWritten != c1.CommitsWritten {
		t.Fatalf("second cold extracted %d (was %d) and wrote %d commits (was %d): want nothing new",
			c2.Extracted, c1.Extracted, c2.CommitsWritten, c1.CommitsWritten)
	}
	sameAsCold(t, "second cold", e)
}

func scratchGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	testsupport.ScratchGit(t, dir, append([]string{
		"-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "core.fsmonitor=false",
	}, args...)...)
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	storetest.NoErr(t, os.MkdirAll(filepath.Dir(p), 0o750), "MkdirAll")
	storetest.NoErr(t, os.WriteFile(p, []byte(text), 0o600), "WriteFile")
}

func TestGitMetadataJobEqualsCold(t *testing.T) {
	t.Parallel()
	e := telltale(t, m3env.Options{})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	before := e.Dump(t)
	write(t, e.Root, "docs/pipeline-note.md", "# Pipeline note\n\nSee [the setup](../SETUP.md) and [gone](gone.md).\n")
	write(t, e.Root, "SETUP.md", "# Setup\n\nRewritten by the test, linking [the note](docs/pipeline-note.md).\n")
	scratchGit(t, e.Root, "add", "-A")
	scratchGit(t, e.Root, "commit", "-q", "-m", "pipeline test commit")
	walks := e.Pipeline.Counters().HistoryWalks
	storetest.NoErr(t, e.Pipeline.Apply(t.Context(), change.Job{Kind: change.GitMetadata, Lane: change.P1}), "Apply")
	got := e.Dump(t)
	if got == before {
		t.Fatal("the commit changed nothing in the dump")
	}
	if c := e.Pipeline.Counters(); c.HistoryWalks <= walks {
		t.Fatalf("git_metadata job did not walk the new history (walks %d, before %d)", c.HistoryWalks, walks)
	}
	sameAsCold(t, "git_metadata job", e)
}

func TestFastJobEqualsColdAndWalksNoHistory(t *testing.T) {
	t.Parallel()
	e := telltale(t, m3env.Options{})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	before := e.Dump(t)
	c0 := e.Pipeline.Counters()
	write(t, e.Root, "README.md", "# Telltale\n\nEdited in the worktree; see [the scratch note](notes/scratch.md).\n")
	write(t, e.Root, "notes/scratch.md", "# Scratch\n\nUntracked, links [back](../README.md).\n")
	job := change.Job{
		Kind: change.Fast, Worktree: e.Root, Lane: change.P1,
		Paths: []core.RepoPath{repoPath(t, "README.md"), repoPath(t, "notes/scratch.md")},
	}
	storetest.NoErr(t, e.Pipeline.Apply(t.Context(), job), "Apply fast")
	got := e.Dump(t)
	if got == before {
		t.Fatal("the worktree edit changed nothing in the dump")
	}
	c1 := e.Pipeline.Counters()
	if c1.HistoryWalks != c0.HistoryWalks || c1.Ingests != c0.Ingests || c1.CommitsWritten != c0.CommitsWritten {
		t.Fatalf("fast job walked history: before %+v after %+v", c0, c1)
	}
	if c1.Extracted != c0.Extracted+2 {
		t.Fatalf("fast job extracted %d contents, want the 2 new ones", c1.Extracted-c0.Extracted)
	}
	// Reattach runs with every L2 pass, so L2 sees the ties a cold run sees (m4-13 review).
	if (c1.ReattachSkipped-c0.ReattachSkipped)+(c1.Reattached-c0.Reattached) != 1 {
		t.Fatalf("fast job did not run the reattach step once: before %+v after %+v", c0, c1)
	}
	sameAsCold(t, "fast job", e)

	// A job planned under other versions runs as a deep job (and still changes nothing).
	stale := e.Pipeline.NewJob(job)
	stale.Versions.Engine = pipeline.EngineVersion + 1
	storetest.NoErr(t, e.Pipeline.Run(t.Context(), &stale), "Run stale job")
	if c := e.Pipeline.Counters(); c.Ingests != c1.Ingests+1 {
		t.Fatalf("stale-version fast job did not run as deep (ingests %d, before %d)", c.Ingests, c1.Ingests)
	}
	if again := e.Dump(t); again != got {
		t.Fatalf("deep rerun changed the dump: %s, want %s", again, got)
	}

	// A fast job in the linked worktree (an overlay resolved incrementally) also lands on the cold state.
	wt, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(e.Root), "telltale-wt-can"))
	storetest.NoErr(t, err, "EvalSymlinks")
	write(t, wt, "README.md", "# Telltale on the CAN worktree\n\nSee [setup](SETUP.md) and [missing](nowhere.md).\n")
	write(t, wt, "docs/wt-only.md", "# Worktree only\n\nLinks [the readme](../README.md).\n")
	wtJob := change.Job{
		Kind: change.Fast, Worktree: wt, Lane: change.P1,
		Paths: []core.RepoPath{repoPath(t, "README.md"), repoPath(t, "docs/wt-only.md")},
	}
	c2 := e.Pipeline.Counters()
	storetest.NoErr(t, e.Pipeline.Apply(t.Context(), wtJob), "Apply fast in the linked worktree")
	if c := e.Pipeline.Counters(); c.HistoryWalks != c2.HistoryWalks || c.Ingests != c2.Ingests {
		t.Fatalf("linked-worktree fast job walked history: before %+v after %+v", c2, c)
	}
	sameAsCold(t, "fast job in the linked worktree", e)
}

func TestCancelledRunLeavesAConsistentIndex(t *testing.T) {
	t.Parallel()
	sel := m3env.NewFakeSelector()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var seen atomic.Int64
	sel.Adapter.OnExtract = func(context.Context, core.RepoPath) {
		if seen.Add(1) == 5 {
			cancel()
		}
	}
	e := telltale(t, m3env.Options{Selector: sel})
	err := e.Pipeline.Cold(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled cold: %v, want context.Canceled", err)
	}
	if c := e.Pipeline.Counters(); c.Failed != 1 || c.Runs != 0 {
		t.Fatalf("counters after the cancelled run %+v", c)
	}
	_ = e.Dump(t) // the index is readable and dumpable mid-way
	sel.Adapter.OnExtract = nil
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold after the cancelled run")
	sameAsCold(t, "cancelled then complete run", e)
}

func TestReattachRunsOnceTheLedgerHasAnchors(t *testing.T) {
	t.Parallel()
	e := telltale(t, m3env.Options{WithLedger: true})
	if e.Registered.ID != e.ID || e.ID.IsZero() {
		t.Fatalf("registered %v, env id %v", e.Registered.ID, e.ID)
	}
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	if c := e.Pipeline.Counters(); c.ReattachSkipped != 1 || c.Reattached != 0 {
		t.Fatalf("with no anchors: counters %+v, want one skip", c)
	}
	gone := core.CommittedDocUID("0123456789abcdef0123456789abcdef01234567", repoPath(t, "old/gone.md"))
	oid, err := core.ParseContentOID("89abcdef0123456789abcdef0123456789abcdef")
	storetest.NoErr(t, err, "ParseContentOID")
	sig := make([]uint32, store.AnchorMinHashValues)
	for i := range sig {
		sig[i] = uint32(i+1) * 2654435761
	}
	a := store.Anchor{
		Doc: gone, Path: repoPath(t, "old/gone.md"), ContentOID: oid, NormalizedSHA256: strings.Repeat("f", 64), MinHash: sig,
		CapturedAt: storetest.Epoch,
	}
	storetest.NoErr(t, e.Ledger.CaptureAnchor(t.Context(), e.ID, &a), "CaptureAnchor")
	res, err := e.Pipeline.Reattach(t.Context(), storetest.Epoch)
	storetest.NoErr(t, err, "Reattach")
	if c := e.Pipeline.Counters(); c.Reattached != 1 {
		t.Fatalf("Reattach with an anchor: counters %+v, want one run", c)
	}
	if len(res.Attached) != 0 || len(res.Orphans) != 1 {
		t.Fatalf("Reattach result: %d attached, %d orphans; want the unknown document orphaned", len(res.Attached), len(res.Orphans))
	}
}

func TestFastJobWithoutWorktreeEqualsCold(t *testing.T) {
	t.Parallel()
	e := telltale(t, m3env.Options{})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	write(t, e.Root, "README.md", "# Telltale\n\nEdited; see [the scratch note](notes/scratch.md).\n")
	write(t, e.Root, "notes/scratch.md", "# Scratch\n\nLinks [back](../README.md).\n")
	// Every reconcile trigger sends a status job naming no worktree: the full snapshots sync runs, so every
	// snapshot it touches must get its content and links passes.
	storetest.NoErr(t, e.Pipeline.Apply(t.Context(), change.Job{Kind: change.Fast, Lane: change.P2}), "Apply fast without a worktree")
	sameAsCold(t, "fast job without a worktree", e)
}
