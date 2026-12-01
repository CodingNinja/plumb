package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
	"plumb.app/backend/internal/testsupport/perfwarn"
	"plumb.app/backend/internal/watch/changesource"
)

// realDir resolves symlinks (/var is /private/var on macOS), because FSEvents and git report real paths.
func realDir(t testing.TB, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	storetest.NoErr(t, err, "EvalSymlinks")
	return r
}

func gitLines(t testing.TB, dir string, args ...string) []string {
	t.Helper()
	out := strings.TrimSpace(testsupport.ScratchGit(t, dir, args...))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// pages reads a whole paged list with a small page size, failing if a page is longer than the limit.
func pages[T any](t testing.TB, limit int, list func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var all []T
	var cur store.Cursor
	for range 100000 {
		page, next, err := list(store.Page{Cursor: cur, Limit: limit})
		storetest.NoErr(t, err, "list page")
		if len(page) > limit {
			t.Fatalf("page of %d rows for limit %d", len(page), limit)
		}
		all = append(all, page...)
		if next == "" {
			return all
		}
		cur = next
	}
	t.Fatal("paging did not end")
	return nil
}

// watchAndArm starts watching and returns once the stream is armed. The FSEvents stream needs about 200 ms to arm
// (m0b-04), and far longer on a loaded machine, so instead of a fixed sleep it rewrites a probe doc until a job names
// it, within a generous deadline (lessons rule 9). A replaying watch (Since set) is not probed: its first jobs are
// the replay under test, and history needs no arming.
func watchAndArm(t testing.TB, tg *change.Target) change.Subscription {
	t.Helper()
	src := &changesource.Source{Clock: clock.System{}}
	sub, err := src.Watch(t.Context(), *tg)
	storetest.NoErr(t, err, "Watch")
	t.Cleanup(func() { _ = sub.Close() })
	if tg.Since != nil {
		time.Sleep(300 * time.Millisecond)
		return sub
	}
	const probe = "arm-probe.md"
	deadline := time.After(armDeadline)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for n := 0; ; n++ {
		storetest.NoErr(t, os.WriteFile(filepath.Join(tg.Roots[0], probe), []byte(strconv.Itoa(n)), 0o600), "write the arm probe")
		select {
		case j, ok := <-sub.Jobs():
			if !ok {
				t.Fatal("jobs closed while arming the watch")
			}
			if hasPath([]change.Job{j}, probe) {
				return sub
			}
		case <-tick.C:
		case <-deadline:
			t.Fatalf("the watch did not report %s within %v", probe, armDeadline)
		}
	}
}

// armDeadline and jobDeadline bound correctness waits on the change source; they return as soon as the job comes
// (lessons rule 9: land gates run at load 100+).
const (
	armDeadline = 30 * time.Second
	jobDeadline = 30 * time.Second
)

// collect gathers jobs until done reports true, failing after limit.
func collect(t testing.TB, sub change.Subscription, limit time.Duration, what string, done func([]change.Job) bool) []change.Job {
	t.Helper()
	var jobs []change.Job
	deadline := time.After(limit)
	for !done(jobs) {
		select {
		case j, ok := <-sub.Jobs():
			if !ok {
				t.Fatalf("jobs closed before %s; got %d jobs", what, len(jobs))
			}
			jobs = append(jobs, j)
		case <-deadline:
			t.Fatalf("timed out waiting for %s; got %d jobs", what, len(jobs))
		}
	}
	return jobs
}

func countKind(jobs []change.Job, k change.JobKind) int {
	n := 0
	for i := range jobs {
		if jobs[i].Kind == k {
			n++
		}
	}
	return n
}

// TestM2FixtureTopologyIndexed: everything the fixture's git has (commits, refs, worktrees) is in index.sqlite.
func TestM2FixtureTopologyIndexed(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	g := m2env.NewGit(t)
	r := g.OpenFresh(t, dir)
	started := time.Now()
	storetest.NoErr(t, r.Ingester.Ingest(t.Context()), "Ingest")
	t.Logf("cold ingest of telltale: %v", time.Since(started).Round(time.Millisecond))

	wantCommits := gitLines(t, dir, "rev-list", "--all")
	var got []string
	for _, c := range pages(t, 50, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return r.Reader.Commits(t.Context(), p)
	}) {
		got = append(got, c.Commit.OID.String())
	}
	slices.Sort(got)
	slices.Sort(wantCommits)
	if !slices.Equal(got, wantCommits) {
		t.Fatalf("index has %d commits, rev-list --all has %d", len(got), len(wantCommits))
	}

	wantRefs := gitLines(t, dir, "for-each-ref", "--format=%(refname) %(objectname)")
	var gotRefs []string
	for _, ref := range pages(t, 7, func(p store.Page) ([]repo.Ref, store.Cursor, error) { return r.Reader.Refs(t.Context(), p) }) {
		gotRefs = append(gotRefs, ref.Name+" "+ref.OID.String())
	}
	slices.Sort(gotRefs)
	slices.Sort(wantRefs)
	if !slices.Equal(gotRefs, wantRefs) {
		t.Fatalf("refs differ:\nindex %v\ngit   %v", gotRefs, wantRefs)
	}

	var wantWT []string
	for _, line := range gitLines(t, dir, "worktree", "list", "--porcelain") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			wantWT = append(wantWT, realDir(t, p))
		}
	}
	var gotWT []string
	for _, wt := range pages(t, 1, func(p store.Page) ([]repo.Worktree, store.Cursor, error) { return r.Reader.Worktrees(t.Context(), p) }) {
		gotWT = append(gotWT, realDir(t, wt.Path))
	}
	slices.Sort(gotWT)
	slices.Sort(wantWT)
	if len(wantWT) != 2 || !slices.Equal(gotWT, wantWT) {
		t.Fatalf("worktrees: index %v, git %v (want 2)", gotWT, wantWT)
	}
	counts, err := r.Reader.Counts(t.Context())
	storetest.NoErr(t, err, "Counts")
	if counts.Commits != int64(len(wantCommits)) || counts.Refs != int64(len(wantRefs)) || counts.Worktrees != 2 {
		t.Fatalf("counts %+v", counts)
	}
}

// TestM2StormCollapses: 10,000 files created within about 2 s while the change source runs come out as exactly one
// storm job (APP_DESIGN §10.1), not 10,000 events.
func TestM2StormCollapses(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := realDir(t, filepath.Join(root, "telltale"))
	sub := watchAndArm(t, &change.Target{Repo: m2env.NewID(), Roots: []string{dir}, CommonDir: filepath.Join(dir, ".git"), Volume: repo.VolumeLocal})

	const files, perDir = 10000, 500
	started := time.Now()
	for i := range files {
		d := filepath.Join(dir, "storm", fmt.Sprintf("d%02d", i/perDir))
		if i%perDir == 0 {
			storetest.NoErr(t, os.MkdirAll(d, 0o750), "MkdirAll")
		}
		storetest.NoErr(t, os.WriteFile(filepath.Join(d, fmt.Sprintf("f%05d.md", i)), nil, 0o600), "touch")
	}
	touched := time.Since(started)
	t.Logf("touched %d files in %v", files, touched.Round(time.Millisecond))
	perfwarn.Check(t, "m2.storm-touch-10000-files", touched, 10*time.Second)

	jobs := collect(t, sub, 20*time.Second, "the storm job", func(js []change.Job) bool { return countKind(js, change.Storm) > 0 })
	t.Logf("storm job came %v after the first touch", time.Since(started).Round(time.Millisecond))
	// Nothing more may follow: a quiet second after the storm job adds no second storm job and no per-file job.
	for {
		select {
		case j := <-sub.Jobs():
			jobs = append(jobs, j)
			continue
		case <-time.After(2 * change.StormQuiet):
		}
		break
	}
	if n := countKind(jobs, change.Storm); n != 1 {
		t.Fatalf("%d storm jobs, want exactly 1 (%d jobs in all)", n, len(jobs))
	}
	for i := range jobs {
		if jobs[i].Kind == change.Storm {
			if jobs[i].Lane != change.P1 || !slices.ContainsFunc(jobs[i].Paths, func(p core.RepoPath) bool { return strings.HasPrefix(p.String(), "storm") }) {
				t.Errorf("storm job %+v: want the P1 lane and the dirty top-level folders", jobs[i])
			}
			t.Logf("storm job paths: %v", jobs[i].Paths)
		}
	}
	if len(jobs) > 50 {
		t.Errorf("%d jobs for 10,000 touches; the storm did not collapse them", len(jobs))
	}
}

// TestM2RelaunchReplay: the checkpoint stored in the index survives closing and reopening every store, and
// starting from it replays the paths touched while Plumb was not running.
func TestM2RelaunchReplay(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := realDir(t, filepath.Join(root, "telltale"))
	g := m2env.NewGit(t)
	layout := newLayout(t)
	id := m2env.NewID()

	f := openFiles(t, layout)
	idx, err := f.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index")
	r := g.Open(t, dir, idx.DB(), id)
	storetest.NoErr(t, r.Ingester.Ingest(t.Context()), "Ingest")

	sub := watchAndArm(t, &change.Target{Repo: id, Roots: []string{dir}, CommonDir: filepath.Join(dir, ".git"), Volume: repo.VolumeLocal})
	initial := sub.Checkpoint().EventID
	storetest.NoErr(t, os.WriteFile(filepath.Join(dir, "seen.md"), []byte("x"), 0o600), "write seen.md")
	collect(t, sub, jobDeadline, "seen.md", func(js []change.Job) bool { return hasPath(js, "seen.md") })
	var cp change.Checkpoint
	for deadline := time.Now().Add(jobDeadline); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cp = sub.Checkpoint(); cp.EventID > initial {
			break
		}
	}
	if cp.EventID == 0 || len(cp.Volumes) == 0 {
		t.Fatalf("checkpoint %+v", cp)
	}
	storetest.NoErr(t, r.Ingester.RecordCheckpoint(t.Context(), cp), "RecordCheckpoint")
	storetest.NoErr(t, sub.Close(), "Close subscription")
	storetest.NoErr(t, f.Close(), "Close files")

	missed := []string{"missed-1.md", "missed-2.md", "missed-3.md"}
	for _, m := range missed {
		storetest.NoErr(t, os.WriteFile(filepath.Join(dir, m), []byte("x"), 0o600), "write "+m)
	}
	time.Sleep(400 * time.Millisecond)

	f2 := openFiles(t, layout)
	idx2, err := f2.Index(t.Context(), id)
	storetest.NoErr(t, err, "Index after reopen")
	r2 := g.Open(t, dir, idx2.DB(), id)
	stored, ok, err := r2.Reader.Checkpoint(t.Context())
	storetest.NoErr(t, err, "Checkpoint")
	if !ok || stored.EventID != cp.EventID || !slices.Equal(stored.Volumes, cp.Volumes) {
		t.Fatalf("stored checkpoint %+v (ok %v), recorded %+v", stored, ok, cp)
	}
	sub2 := watchAndArm(t, &change.Target{Repo: id, Roots: []string{dir}, CommonDir: filepath.Join(dir, ".git"), Since: &stored, Volume: repo.VolumeLocal})
	jobs := collect(t, sub2, jobDeadline, "replay", func(js []change.Job) bool { return len(fastPaths(js)) >= len(missed) })
	if got := fastPaths(jobs); !slices.Equal(got, missed) {
		t.Errorf("replayed paths %v, want %v", got, missed)
	}
	if countKind(jobs, change.ReplayImpossible) != 0 {
		t.Error("replay was refused")
	}
}

func hasPath(jobs []change.Job, p string) bool { return slices.Contains(fastPaths(jobs), p) }

func fastPaths(jobs []change.Job) []string {
	var out []string
	for i := range jobs {
		if jobs[i].Kind != change.Fast || jobs[i].Lane != change.P1 {
			continue
		}
		for _, p := range jobs[i].Paths {
			out = append(out, p.String())
		}
	}
	slices.Sort(out)
	return out
}
