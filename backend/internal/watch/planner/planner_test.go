package planner_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/watch"
	"plumb.app/backend/internal/watch/planner"
)

const (
	root   = "/work/r"
	common = "/work/r/.git"
)

func newPlanner(t *testing.T, ignore ...string) *planner.Planner {
	t.Helper()
	trie, err := planner.NewIgnoreTrie(ignore)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planner.New(&planner.Config{Roots: []string{root}, CommonDir: common, Ignore: trie, Clock: clock.System{}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ev(rel string, f watch.Flags) watch.Event { return watch.Event{Path: root + "/" + rel, Flags: f} }

func gitEv(rel string) watch.Event {
	return watch.Event{Path: common + "/" + rel, Flags: watch.ItemModified | watch.ItemIsFile}
}

func pathStrings(j *change.Job) []string {
	var s []string
	for _, p := range j.Paths {
		s = append(s, p.String())
	}
	return s
}

// settle polls at each deadline until nothing waits and returns every job emitted.
func settle(p *planner.Planner) []change.Job {
	var jobs []change.Job
	for {
		d, ok := p.NextDeadline()
		if !ok {
			return jobs
		}
		time.Sleep(time.Until(d))
		jobs = append(jobs, p.Poll().Jobs...)
	}
}

// touches pushes n modify events spread evenly over dirs, in batches every 100 ms for the given duration.
func touches(p *planner.Planner, n, dirs int, over time.Duration) []change.Job {
	steps := int(over / change.Latency)
	per := n / steps
	var jobs []change.Job
	k := 0
	for range steps {
		batch := make([]watch.Event, 0, per)
		for range per {
			batch = append(batch, ev(fmt.Sprintf("d%02d/f%d.md", k%dirs, k), watch.ItemModified|watch.ItemIsFile))
			k++
		}
		jobs = append(jobs, p.Push(batch).Jobs...)
		time.Sleep(change.Latency)
		jobs = append(jobs, p.Poll().Jobs...)
	}
	return append(jobs, settle(p)...)
}

func TestStormOneJobListingTopDirs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		jobs := touches(p, 10000, 50, 1800*time.Millisecond)
		if len(jobs) != 1 || jobs[0].Kind != change.Storm || jobs[0].Lane != change.P1 || jobs[0].Worktree != root {
			t.Fatalf("jobs = %+v", jobs)
		}
		var want []string
		for i := range 50 {
			want = append(want, fmt.Sprintf("d%02d", i))
		}
		if got := pathStrings(&jobs[0]); !slices.Equal(got, want) {
			t.Fatalf("dirs = %v", got)
		}
	})
}

func TestStormWaitsForQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		touches2 := func() {
			batch := make([]watch.Event, 6000)
			for i := range batch {
				batch[i] = ev(fmt.Sprintf("a/f%d", i), watch.ItemCreated|watch.ItemIsFile)
			}
			p.Push(batch)
		}
		touches2()
		time.Sleep(change.StormQuiet - time.Millisecond)
		if out := p.Poll(); len(out.Jobs) != 0 {
			t.Fatalf("emitted before quiet: %+v", out.Jobs)
		}
		p.Push([]watch.Event{ev("b/x", watch.ItemModified)})
		time.Sleep(change.StormQuiet - time.Millisecond)
		if out := p.Poll(); len(out.Jobs) != 0 {
			t.Fatalf("quiet not restarted: %+v", out.Jobs)
		}
		time.Sleep(time.Millisecond)
		out := p.Poll()
		if len(out.Jobs) != 1 || !slices.Equal(pathStrings(&out.Jobs[0]), []string{"a", "b"}) {
			t.Fatalf("jobs = %+v", out.Jobs)
		}
	})
}

func TestNoStormBelowThreshold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		jobs := touches(p, 4999, 10, 2*time.Second)
		for _, j := range jobs {
			if j.Kind == change.Storm {
				t.Fatalf("storm job %+v", j)
			}
		}
		if len(jobs) == 0 {
			t.Fatal("no jobs at all")
		}
	})
}

func TestStormWithHeadChangeIsSnapshotSwitch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, sig := range []string{"HEAD", "logs/HEAD"} {
			p := newPlanner(t)
			p.Push([]watch.Event{gitEv(sig)}) // before the storm: plain git metadata
			time.Sleep(time.Second)
			jobs := p.Poll().Jobs
			batch := make([]watch.Event, 6000)
			for i := range batch {
				batch[i] = ev(fmt.Sprintf("d%d/f%d", i%20, i), watch.ItemModified)
			}
			p.Push(batch)
			time.Sleep(change.Latency)
			jobs = append(jobs, p.Push([]watch.Event{gitEv(sig)}).Jobs...)
			jobs = append(jobs, settle(p)...)
			var kinds []change.JobKind
			for _, j := range jobs {
				kinds = append(kinds, j.Kind)
			}
			if slices.Contains(kinds, change.Storm) || !slices.Contains(kinds, change.SnapshotSwitch) {
				t.Fatalf("%s: kinds = %v", sig, kinds)
			}
		}
	})
}

func TestSnapshotSwitchInSameBatchAsStormStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		batch := []watch.Event{gitEv("HEAD")}
		for i := range 5001 {
			batch = append(batch, ev(fmt.Sprintf("x/f%d", i), watch.ItemCreated))
		}
		p.Push(batch)
		jobs := settle(p)
		if len(jobs) != 1 || jobs[0].Kind != change.SnapshotSwitch {
			t.Fatalf("jobs = %+v", jobs)
		}
	})
}

func TestDroppedFlagsGiveSubtree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, f := range []watch.Flags{watch.MustScanSubDirs, watch.UserDropped, watch.KernelDropped} {
			p := newPlanner(t)
			out := p.Push([]watch.Event{ev("docs/a", f), ev("docs/b", f), ev("src", f)})
			if len(out.Jobs) != 1 || out.Jobs[0].Kind != change.Subtree || out.Jobs[0].Lane != change.P1 {
				t.Fatalf("%v: jobs = %+v", f, out.Jobs)
			}
			if got := pathStrings(&out.Jobs[0]); !slices.Equal(got, []string{"docs/a", "docs/b", "src"}) {
				t.Fatalf("paths = %v", got)
			}
		}
		p := newPlanner(t)
		out := p.Push([]watch.Event{{Path: root, Flags: watch.MustScanSubDirs}})
		if len(out.Jobs) != 1 || len(out.Jobs[0].Paths) != 0 || out.Jobs[0].Kind != change.Subtree {
			t.Fatalf("root subtree = %+v", out.Jobs)
		}
	})
}

func TestStreamFlags(t *testing.T) {
	p := newPlanner(t)
	out := p.Push([]watch.Event{
		{Path: root, Flags: watch.ReplayUnavailable | watch.MustScanSubDirs},
		{Path: root, Flags: watch.RootChanged},
		{Path: root, Flags: watch.EventIDsWrapped},
	})
	var kinds []change.JobKind
	for _, j := range out.Jobs {
		kinds = append(kinds, j.Kind)
	}
	want := []change.JobKind{change.Relocate, change.ReplayImpossible}
	if !slices.Equal(kinds, want) || out.Jobs[0].Worktree != root {
		t.Fatalf("jobs = %+v", out.Jobs)
	}
}

func TestIgnoredEventsAreFiltered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t, "node_modules", "/build", "docs/tmp/")
		p.Push([]watch.Event{
			ev(".git/objects/ab/cdef", watch.ItemCreated),
			ev(".git/index.lock", watch.ItemCreated),
			{Path: common + "/objects/ab/cdef", Flags: watch.ItemCreated},
			{Path: common + "/hooks/pre-commit", Flags: watch.ItemModified},
			ev("node_modules/x/y.js", watch.ItemModified),
			ev("pkg/node_modules/z.js", watch.ItemModified),
			ev("build/out.o", watch.ItemModified),
			ev("docs/tmp/a.md", watch.ItemModified),
			ev("src/build/keep.go", watch.ItemModified),
		})
		jobs := settle(p)
		if len(jobs) != 1 || !slices.Equal(pathStrings(&jobs[0]), []string{"src/build/keep.go"}) {
			t.Fatalf("jobs = %+v", jobs)
		}
	})
}

func TestRenamePairing(t *testing.T) {
	cases := map[string][2]watch.Event{
		"RenameKey": {
			{Path: root + "/a.md", Flags: watch.ItemRenamed, RenameKey: 7},
			{Path: root + "/b.md", Flags: watch.ItemRenamed, RenameKey: 7},
		},
		"FileID": {
			{Path: root + "/a.md", Flags: watch.ItemRenamed, FileID: 99},
			{Path: root + "/b.md", Flags: watch.ItemRenamed, FileID: 99},
		},
	}
	for name, evs := range cases {
		p := newPlanner(t)
		out := p.Push(evs[:])
		if len(out.Renames) != 1 || out.Renames[0].From.String() != "a.md" || out.Renames[0].To.String() != "b.md" ||
			out.Renames[0].Worktree != root {
			t.Errorf("%s: renames = %+v", name, out.Renames)
		}
	}
	p := newPlanner(t)
	out := p.Push([]watch.Event{
		{Path: root + "/a.md", Flags: watch.ItemRenamed, FileID: 1},
		{Path: root + "/b.md", Flags: watch.ItemRenamed, FileID: 2},
		{Path: root + "/c.md", Flags: watch.ItemRenamed},
	})
	if len(out.Renames) != 0 {
		t.Errorf("unpaired renames = %+v", out.Renames)
	}
}

func TestDebounceBurstGivesOneJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		start := time.Now()
		var jobs []change.Job
		for i := range 5 {
			p.Push([]watch.Event{ev("b.md", watch.ItemModified), ev(fmt.Sprintf("a%d.md", i), watch.ItemCreated)})
			time.Sleep(100 * time.Millisecond)
			jobs = append(jobs, p.Poll().Jobs...)
		}
		if len(jobs) != 0 {
			t.Fatalf("flushed during burst: %+v", jobs)
		}
		jobs = settle(p)
		if len(jobs) != 1 || jobs[0].Kind != change.Fast || jobs[0].Lane != change.P1 {
			t.Fatalf("jobs = %+v", jobs)
		}
		if got := pathStrings(&jobs[0]); !slices.Equal(got, []string{"a0.md", "a1.md", "a2.md", "a3.md", "a4.md", "b.md"}) {
			t.Fatalf("paths = %v", got)
		}
		if got := time.Since(start); got != 400*time.Millisecond+planner.DefaultDebounce {
			t.Fatalf("flushed after %v", got)
		}
	})
}

func TestDebounceIsCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		start := time.Now()
		var jobs []change.Job
		for len(jobs) == 0 {
			p.Push([]watch.Event{ev("a.md", watch.ItemModified)})
			time.Sleep(100 * time.Millisecond)
			jobs = p.Poll().Jobs
		}
		if got := time.Since(start); got != planner.DefaultMaxDebounce {
			t.Fatalf("flushed after %v", got)
		}
	})
}

func TestGitMetadataSignals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPlanner(t)
		p.Push([]watch.Event{
			gitEv("HEAD"), gitEv("logs/HEAD"), gitEv("refs/heads/main"), gitEv("packed-refs"),
			gitEv("worktrees/w1/HEAD"), gitEv("index"), gitEv("config"), gitEv("worktrees/w1/index"),
		})
		jobs := settle(p)
		if len(jobs) != 1 || jobs[0].Kind != change.GitMetadata || jobs[0].Worktree != "" {
			t.Fatalf("jobs = %+v", jobs)
		}
		want := []string{"HEAD", "index", "logs/HEAD", "packed-refs", "refs/heads/main", "worktrees/w1/HEAD"}
		if got := pathStrings(&jobs[0]); !slices.Equal(got, want) {
			t.Fatalf("paths = %v", got)
		}
	})
}

func TestOutputIsDeterministic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := func(order []int) []string {
			p, err := planner.New(&planner.Config{Roots: []string{"/w/z", "/w/a"}, Clock: clock.System{}})
			if err != nil {
				t.Fatal(err)
			}
			var batch []watch.Event
			for _, i := range order {
				batch = append(batch, watch.Event{Path: fmt.Sprintf("/w/%s/d%d/f", []string{"a", "z"}[i%2], i), Flags: watch.ItemModified})
			}
			var got []string
			for _, j := range settle2(p, batch) {
				got = append(got, j.Worktree+":"+strings.Join(pathStrings(&j), ","))
			}
			return got
		}
		a := run([]int{0, 1, 2, 3, 4, 5})
		b := run([]int{5, 3, 1, 4, 2, 0})
		if !slices.Equal(a, b) || len(a) != 2 || a[0] != "/w/a:d0/f,d2/f,d4/f" {
			t.Fatalf("a = %v, b = %v", a, b)
		}
	})
}

func settle2(p *planner.Planner, batch []watch.Event) []change.Job {
	p.Push(batch)
	return settle(p)
}

func TestNestedWorktreeOwnsItsEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, err := planner.New(&planner.Config{Roots: []string{root, root + "/.worktrees/w"}, Clock: clock.System{}})
		if err != nil {
			t.Fatal(err)
		}
		p.Push([]watch.Event{ev(".worktrees/w/a.md", watch.ItemModified), ev("b.md", watch.ItemModified)})
		jobs := settle(p)
		if len(jobs) != 2 || jobs[0].Worktree != root || jobs[1].Worktree != root+"/.worktrees/w" ||
			pathStrings(&jobs[0])[0] != "b.md" || pathStrings(&jobs[1])[0] != "a.md" {
			t.Fatalf("jobs = %+v", jobs)
		}
	})
}

func TestJobsForTrigger(t *testing.T) {
	cases := []struct {
		trig   change.Trigger
		replay bool
		want   []change.JobKind
	}{
		{change.Launch, true, nil},
		{change.Launch, false, []change.JobKind{change.Fast}},
		{change.Periodic, true, []change.JobKind{change.Fast}},
		{change.Wake, false, []change.JobKind{change.Fast}},
		{change.Mount, true, []change.JobKind{change.Fast}},
		{change.Daily, true, []change.JobKind{change.Deep}},
		{change.Trigger("bogus"), true, nil},
	}
	for _, c := range cases {
		jobs := planner.JobsForTrigger(core0(), c.trig, c.replay)
		var got []change.JobKind
		for _, j := range jobs {
			got = append(got, j.Kind)
			if j.Lane != change.P2 || len(j.Paths) != 0 {
				t.Errorf("%v: job %+v", c.trig, j)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%v replay=%v: %v, want %v", c.trig, c.replay, got, c.want)
		}
	}
}

func TestNewValidates(t *testing.T) {
	bad := []*planner.Config{
		{Roots: []string{root}},
		{Clock: clock.System{}},
		{Roots: []string{"rel"}, Clock: clock.System{}},
		{Roots: []string{root}, CommonDir: "rel", Clock: clock.System{}},
	}
	for i, c := range bad {
		if _, err := planner.New(c); err == nil {
			t.Errorf("config %d accepted", i)
		}
	}
}

var _ = core.RepoPath{}
