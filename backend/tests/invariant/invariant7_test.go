package invariant

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
)

// invariant7Seed seeds the step generator. It is a constant so a failure replays; change it to explore.
const invariant7Seed = 0x7a11_7a1e

// invariant7Steps is the number of seeded random steps (APP_DESIGN §15.3 #7).
const invariant7Steps = 200

// invariant7ParseTimeout is the adapters' parse time in this test (the default is 500 ms per content).
const invariant7ParseTimeout = 2 * time.Minute

// invariant7Branches caps the branches besides main: a new branch past it deletes an older one first (a branch
// that is gone is a snapshot dropped). Every snapshot costs a content and links pass per run, so the cap keeps the run
// time flat.
const invariant7Branches = 5

// invariant7Batch is how many steps run between Apply calls by default, so that the test stays near 3 minutes under
// -race (a git_metadata job takes about 20 s there). PLUMB_INVARIANT7_BATCH overrides it; 1 applies after every step.
const invariant7Batch = 25

// TestM3bInvariant7IncrementalEqualsCold is APP_DESIGN §15.3 #7: 200 seeded random edits, commits and branch
// switches, applied incrementally through the jobs the changes produce (§10.1 reconcile table), leave an index whose
// L1 dump is byte-identical to a cold index of the final state in a fresh data dir with the same clock value.
//
// Steps run in batches (invariant7Batch). A batch is either worktree edits only, applied as one fast job per
// worktree, or mixed, applied as one git_metadata job followed by a fast job per worktree for the edits made after
// the batch's last git step. History rewrites are m3b-25's.
func TestM3bInvariant7IncrementalEqualsCold(t *testing.T) {
	t.Parallel() // minutes under -race: overlap the package's other tests so it stays inside go test's 10 min
	batch := invariant7Batch
	if v := os.Getenv("PLUMB_INVARIANT7_BATCH"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("PLUMB_INVARIANT7_BATCH=%q: want a positive number of steps", v)
		}
		batch = n
	}
	sb := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	clk := storetest.NewClock(storetest.Epoch)
	// A parse that runs out of time writes a partial_timeout row: that depends on machine load, not on the state, so
	// both indexes get a parse time no loaded -race gate reaches (decisions/m3b-27-path-independent-content.md).
	e := m3env.Open(t, filepath.Join(sb, "telltale"), m3env.Options{Clock: clk, ParseTimeout: invariant7ParseTimeout})
	linked, err := filepath.EvalSymlinks(filepath.Join(sb, "telltale-wt-can"))
	storetest.NoErr(t, err, "EvalSymlinks")
	began := time.Now()
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	t.Logf("first cold: %s", time.Since(began).Round(time.Millisecond))

	t.Logf("invariant 7 seed %#x, %d steps, %d per Apply batch", invariant7Seed, invariant7Steps, batch)
	g := &gen{
		t: t, rng: rand.New(rand.NewPCG(invariant7Seed, invariant7Seed>>7)), //nolint:gosec // G404: a seeded, replayable test generator.
		main: e.Root, linked: linked,
		branches: []string{"feature/can-decoder", "feature/ci-notes", "fix/trim-rate-restore"}, onLinked: "feature/can-decoder",
	}
	counts := map[string]int{}
	applied := map[change.JobKind]int{}
	for start := 0; start < invariant7Steps; start += batch {
		editsOnly := g.rng.IntN(8) < 3
		var jobs []change.Job
		for i := start; i < min(start+batch, invariant7Steps); i++ {
			clk.Advance(time.Minute)
			name, job := g.step(i, editsOnly)
			counts[name]++
			jobs = append(jobs, job)
		}
		began = time.Now()
		for _, job := range coalesce(jobs) {
			if err := e.Pipeline.Apply(t.Context(), job); err != nil {
				t.Fatalf("steps %d-%d: Apply %s %v: %v", start, start+len(jobs)-1, job.Kind, job.Paths, err)
			}
			applied[job.Kind]++
		}
		t.Logf("steps %d-%d (edits only %v): applied in %s", start, start+len(jobs)-1, editsOnly, time.Since(began).Round(time.Millisecond))
	}
	t.Logf("steps by kind: %v; jobs applied: %v", counts, applied)

	twin := m3env.Open(t, e.Root, m3env.Options{Clock: storetest.NewClock(clk.Now()), RepoID: e.ID, ParseTimeout: invariant7ParseTimeout})
	began = time.Now()
	storetest.NoErr(t, twin.Pipeline.Cold(t.Context()), "cold of the final state")
	t.Logf("cold of the final state: %s", time.Since(began).Round(time.Millisecond))
	var got, want bytes.Buffer
	g7, w7 := e.DumpTo(t, &got), twin.DumpTo(t, &want)
	if dir := os.Getenv("PLUMB_INVARIANT7_DUMPS"); dir != "" { // keep both dumps to diff by hand
		storetest.NoErr(t, os.WriteFile(filepath.Join(dir, "incremental.jsonl"), got.Bytes(), 0o600), "write dump")
		storetest.NoErr(t, os.WriteFile(filepath.Join(dir, "cold.jsonl"), want.Bytes(), 0o600), "write dump")
	}
	if g, w := g7, w7; g != w {
		t.Fatalf("incremental dump %s, cold dump %s; first differing lines (+ incremental only, - cold only):\n%s",
			g, w, firstDiff(got.String(), want.String(), 20))
	}
}

// TestFP27aDroppedViewsEqualCold is the small, deterministic form of invariant 7's failure (fp-27a): a manifest
// commit on the default branch, a document with claims edited in the linked worktree and committed on a new branch,
// that branch deleted and the linked worktree removed. Each is applied incrementally; the dump must then equal a cold
// index of the final state, and no imports@1 or claims.evidence@1 row may keep the removed worktree's view.
func TestFP27aDroppedViewsEqualCold(t *testing.T) {
	t.Parallel()
	sb := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	clk := storetest.NewClock(storetest.Epoch)
	e := m3env.Open(t, filepath.Join(sb, "telltale"), m3env.Options{Clock: clk, ParseTimeout: invariant7ParseTimeout})
	linked, err := filepath.EvalSymlinks(filepath.Join(sb, "telltale-wt-can"))
	storetest.NoErr(t, err, "EvalSymlinks")
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	g := &gen{t: t, main: e.Root, linked: linked}
	apply := func(step string) {
		t.Helper()
		clk.Advance(time.Minute)
		storetest.NoErr(t, e.Pipeline.Apply(t.Context(), change.Job{Kind: change.GitMetadata, Lane: change.P1}), step)
		if n := e.Pipeline.Counters().EngineFailures; n != 0 {
			t.Fatalf("%s: %d engines failed: %v", step, n, e.Pipeline.ChecksIncomplete())
		}
	}
	appendTo := func(root, p, text string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p))) //nolint:gosec // G304: a file of the test's own sandbox.
		storetest.NoErr(t, err, "ReadFile")
		g.write(root, p, string(b)+text)
	}
	// The default branch's files are written by the git ingest: its Package.swift import edge must follow the commit.
	appendTo(e.Root, "Package.swift", "\n// manifest revision 1\n")
	g.commitAll(e.Root, "manifest")
	apply("Package.swift committed on main")
	// docs/reference/api.md has claims with evidence in every snapshot: the same content reaching another snapshot
	// must not drop the evidence the others hold.
	g.git(linked, "switch", "-q", "-c", "fp27a/one")
	appendTo(linked, "docs/reference/api.md", "\nAppended paragraph 1.\n")
	apply("api.md edited in the linked worktree")
	g.commitAll(linked, "api")
	apply("api.md committed on fp27a/one")
	g.git(linked, "switch", "-q", "feature/can-decoder")
	g.git(e.Root, "branch", "-q", "-D", "fp27a/one")
	apply("fp27a/one deleted")
	g.git(e.Root, "worktree", "remove", "--force", linked)
	apply("telltale-wt-can removed")

	twin := m3env.Open(t, e.Root, m3env.Options{Clock: storetest.NewClock(clk.Now()), RepoID: e.ID, ParseTimeout: invariant7ParseTimeout})
	storetest.NoErr(t, twin.Pipeline.Cold(t.Context()), "cold of the final state")
	var got, want bytes.Buffer
	e.DumpTo(t, &got)
	twin.DumpTo(t, &want)
	if got.String() != want.String() {
		t.Fatalf("incremental and cold dumps differ; first differing lines (+ incremental only, - cold only):\n%s",
			firstDiff(got.String(), want.String(), 20))
	}
	for l := range strings.SplitSeq(got.String(), "\n") {
		if strings.Contains(l, "telltale-wt-can") && (strings.Contains(l, `"rule_id":"imports@1"`) || strings.Contains(l, `"rule_id":"claims.evidence@1"`)) {
			t.Fatalf("a row of the removed worktree's view remains: %s", l)
		}
	}
}

// coalesce turns a batch's step jobs into the jobs to apply: one git_metadata job if any step touched git, then one
// fast job per worktree (in worktree order) naming every path edited after the last git step, without repeats.
func coalesce(jobs []change.Job) []change.Job {
	var out []change.Job
	from := 0
	for i, j := range jobs {
		if j.Kind == change.GitMetadata {
			from = i + 1
		}
	}
	if from > 0 {
		out = append(out, change.Job{Kind: change.GitMetadata, Lane: change.P1})
	}
	paths := map[string]map[core.RepoPath]bool{}
	for _, j := range jobs[from:] {
		if paths[j.Worktree] == nil {
			paths[j.Worktree] = map[core.RepoPath]bool{}
		}
		for _, p := range j.Paths {
			paths[j.Worktree][p] = true
		}
	}
	for _, wt := range slices.Sorted(maps.Keys(paths)) {
		ps := slices.SortedFunc(maps.Keys(paths[wt]), core.RepoPath.Compare)
		out = append(out, change.Job{Kind: change.Fast, Worktree: wt, Lane: change.P1, Paths: ps})
	}
	return out
}

// firstDiff lists up to n lines that one dump holds more often than the other, in dump order, with the counts.
func firstDiff(got, want string, n int) string {
	count := func(s string) map[string]int {
		m := map[string]int{}
		for l := range strings.SplitSeq(s, "\n") {
			m[l]++
		}
		return m
	}
	gc, wc := count(got), count(want)
	var out []string
	for _, side := range []struct {
		sign       string
		text       string
		mine, them map[string]int
	}{{"+", got, gc, wc}, {"-", want, wc, gc}} {
		for l := range strings.SplitSeq(side.text, "\n") {
			if c := side.mine[l]; c > side.them[l] && len(out) < n {
				out = append(out, fmt.Sprintf("%s (%d vs %d) %s", side.sign, c, side.them[l], l))
				side.them[l] = c // report each line once
			}
		}
	}
	return strings.Join(out, "\n")
}

// gen produces the random steps over the main and the linked worktree.
type gen struct {
	t            *testing.T
	rng          *rand.Rand
	main, linked string
	branches     []string // every branch but main
	onLinked     string   // the branch checked out in the linked worktree
	serial       int
}

// step changes the repository once and returns the step's name and the job the change produces (only worktree
// edits when editsOnly).
func (g *gen) step(i int, editsOnly bool) (string, change.Job) {
	g.t.Helper()
	switch r := g.rng.IntN(100); {
	case r < 45 || editsOnly:
		return g.worktreeEdit()
	case r < 75:
		root := g.pickRoot()
		g.commit(root, i)
		return "commit", change.Job{Kind: change.GitMetadata, Lane: change.P1}
	case r < 85:
		g.newBranch(i)
		return "branch", change.Job{Kind: change.GitMetadata, Lane: change.P1}
	case r < 93:
		g.switchLinked(i)
		return "switch", change.Job{Kind: change.GitMetadata, Lane: change.P1}
	default:
		return g.merge(i), change.Job{Kind: change.GitMetadata, Lane: change.P1}
	}
}

func (g *gen) pickRoot() string {
	if g.rng.IntN(2) == 0 {
		return g.main
	}
	return g.linked
}

// worktreeEdit edits, creates, deletes or renames one knowledge doc without committing: a fast job for that worktree.
func (g *gen) worktreeEdit() (string, change.Job) {
	root := g.pickRoot()
	docs := g.files(root, isDoc)
	var name string
	var paths []string
	switch r := g.rng.IntN(10); {
	case r < 4 && len(docs) > 0:
		p := pick(g.rng, docs)
		g.write(root, p, g.doc(root, p, "edited"))
		name, paths = "edit", []string{p}
	case r < 7 || len(docs) < 3:
		p := g.newDocPath()
		g.write(root, p, g.doc(root, p, "created"))
		name, paths = "create", []string{p}
	case r < 8:
		p := pick(g.rng, docs)
		storetest.NoErr(g.t, os.Remove(filepath.Join(root, filepath.FromSlash(p))), "remove")
		name, paths = "delete", []string{p}
	default:
		from := pick(g.rng, docs)
		to := g.newDocPath()
		g.move(root, from, to)
		name, paths = "rename", []string{from, to}
	}
	job := change.Job{Kind: change.Fast, Worktree: root, Lane: change.P1}
	for _, p := range paths {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(g.t, err, "ParseRepoPath")
		job.Paths = append(job.Paths, rp)
	}
	return "worktree " + name, job
}

// commit makes one to four changes in root (adds, modifications, deletes, renames, a rename with an 80% rewrite,
// source and manifest edits) and commits everything pending there.
func (g *gen) commit(root string, i int) {
	for range 1 + g.rng.IntN(4) {
		g.change(root)
	}
	g.commitAll(root, fmt.Sprintf("step %d", i))
}

func (g *gen) change(root string) {
	docs := g.files(root, isDoc)
	switch r := g.rng.IntN(8); {
	case r == 0 || len(docs) < 3:
		p := g.newDocPath()
		g.write(root, p, g.doc(root, p, "added"))
	case r == 1:
		p := pick(g.rng, docs)
		g.write(root, p, g.doc(root, p, "modified"))
	case r == 2:
		storetest.NoErr(g.t, os.Remove(filepath.Join(root, filepath.FromSlash(pick(g.rng, docs)))), "remove")
	case r == 3:
		from := pick(g.rng, docs)
		to := g.newDocPath()
		g.move(root, from, to)
	case r == 4:
		g.renameRewrite(root, pick(g.rng, docs))
	case r == 5:
		src := g.files(root, func(p string) bool { return strings.HasSuffix(p, ".c") || strings.HasSuffix(p, ".swift") })
		if len(src) == 0 {
			g.write(root, "Sources/Generated/added.c", "int added(void) { return 0; }\n")
			return
		}
		p := pick(g.rng, src)
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p))) //nolint:gosec // G304: a file of the test's own sandbox.
		storetest.NoErr(g.t, err, "ReadFile")
		g.write(root, p, string(b)+fmt.Sprintf("\n// touched %d\n", g.next()))
	case r == 6:
		g.manifest(root)
	default:
		p := pick(g.rng, docs)
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p))) //nolint:gosec // G304: a file of the test's own sandbox.
		storetest.NoErr(g.t, err, "ReadFile")
		g.write(root, p, string(b)+fmt.Sprintf("\nAppended paragraph %d.\n", g.next()))
	}
}

// renameRewrite moves p and replaces about 80% of its lines.
func (g *gen) renameRewrite(root, p string) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p))) //nolint:gosec // G304: a file of the test's own sandbox.
	storetest.NoErr(g.t, err, "ReadFile")
	ls := strings.Split(string(b), "\n")
	for len(ls) < 10 {
		ls = append(ls, fmt.Sprintf("Filler line %d.", len(ls)))
	}
	n := g.next()
	for j := range ls {
		if j%5 != 0 {
			ls[j] = fmt.Sprintf("Rewritten line %d of revision %d.", j, n)
		}
	}
	to := g.newDocPath()
	g.move(root, p, to)
	g.write(root, to, strings.Join(ls, "\n"))
}

// manifest edits a manifest the fact selector reads (Package.swift or the dashboard's package.json).
func (g *gen) manifest(root string) {
	n := g.next()
	if g.rng.IntN(2) == 0 {
		p := filepath.Join(root, "Package.swift")
		b, err := os.ReadFile(p) //nolint:gosec // G304: a file of the test's own sandbox.
		storetest.NoErr(g.t, err, "ReadFile")
		g.write(root, "Package.swift", string(b)+fmt.Sprintf("\n// manifest revision %d\n", n))
		return
	}
	g.write(root, "tools/dashboard/package.json",
		fmt.Sprintf("{\n  \"name\": \"dashboard\",\n  \"version\": \"1.%d.0\",\n  \"private\": true,\n  \"dependencies\": {\"left-pad\": \"^1.%d.0\"}\n}\n", n, n%7))
}

// newBranch starts a branch in the linked worktree from its current commit and adds one to three commits.
func (g *gen) newBranch(i int) {
	g.commitAll(g.linked, fmt.Sprintf("step %d: before branching", i))
	if len(g.branches) >= invariant7Branches {
		others := slices.DeleteFunc(slices.Clone(g.branches), func(b string) bool { return b == g.onLinked })
		gone := pick(g.rng, others)
		g.git(g.main, "branch", "-q", "-D", gone)
		g.branches = slices.DeleteFunc(g.branches, func(b string) bool { return b == gone })
	}
	b := fmt.Sprintf("inv7/branch-%d", i)
	g.git(g.linked, "switch", "-q", "-c", b)
	g.branches = append(g.branches, b)
	g.onLinked = b
	for k := range 1 + g.rng.IntN(3) {
		g.change(g.linked)
		g.commitAll(g.linked, fmt.Sprintf("step %d: branch commit %d", i, k))
	}
}

// switchLinked checks out another branch in the linked worktree (pending changes are committed first).
func (g *gen) switchLinked(i int) {
	g.commitAll(g.linked, fmt.Sprintf("step %d: before switching", i))
	others := slices.DeleteFunc(slices.Clone(g.branches), func(b string) bool { return b == g.onLinked })
	b := pick(g.rng, others)
	g.git(g.linked, "switch", "-q", b)
	g.onLinked = b
}

// merge merges a branch into main (pending changes in main are committed first). A conflicting merge is aborted
// and the step is a plain commit instead.
func (g *gen) merge(i int) string {
	g.commitAll(g.main, fmt.Sprintf("step %d: before merging", i))
	b := pick(g.rng, g.branches)
	r := testsupport.ScratchGitRun(g.t, g.main, append(gitIdentity(), "merge", "-q", "--no-ff", "-X", "theirs", "-m", "step merge "+b, b)...)
	if r.ExitCode == 0 {
		return "merge"
	}
	// Only a conflict leaves a merge to abort. A merge that never started means the branch or the worktree is not
	// what the generator tracks (a sandbox link leading out of the copy did this once): that is a bug, not a step.
	if testsupport.ScratchGitRun(g.t, g.main, "rev-parse", "-q", "--verify", "MERGE_HEAD").ExitCode != 0 {
		g.t.Fatalf("step %d: merge of %s did not start (exit %d): %s", i, b, r.ExitCode, strings.TrimSpace(r.Stderr+r.Stdout))
	}
	g.git(g.main, "merge", "--abort")
	g.commit(g.main, i)
	return "merge aborted, commit"
}

func (g *gen) commitAll(root, msg string) {
	g.git(root, "add", "-A")
	if testsupport.ScratchGitRun(g.t, root, "diff", "--cached", "--quiet").ExitCode == 0 {
		return
	}
	g.git(root, "commit", "-q", "-m", msg)
}

func gitIdentity() []string {
	return []string{"-c", "user.name=Invariant Seven", "-c", "user.email=inv7@example.com", "-c", "core.fsmonitor=false"}
}

func (g *gen) git(dir string, args ...string) {
	g.t.Helper()
	testsupport.ScratchGit(g.t, dir, append(gitIdentity(), args...)...)
}

func (g *gen) next() int {
	g.serial++
	return g.serial
}

// doc returns Markdown for the doc at p: a title, a section and links to other docs of root (one may be broken).
func (g *gen) doc(root, p, verb string) string {
	n := g.next()
	var b strings.Builder
	fmt.Fprintf(&b, "# Doc %d (%s)\n\nThis document was %s by step generator revision %d.\n\n## Links\n\n", n, verb, verb, n)
	docs := g.files(root, isDoc)
	for k := range g.rng.IntN(4) {
		target := "missing-" + strconv.Itoa(n) + ".md"
		if len(docs) > 0 && g.rng.IntN(5) != 0 {
			target = pick(g.rng, docs)
		}
		rel, err := filepath.Rel(path.Dir(p), target)
		storetest.NoErr(g.t, err, "Rel")
		fmt.Fprintf(&b, "- [link %d](%s)\n", k, filepath.ToSlash(rel))
	}
	return b.String()
}

func (g *gen) newDocPath() string {
	dirs := []string{"docs", "docs/inv7", "notes", ""}
	d := dirs[g.rng.IntN(len(dirs))]
	return path.Join(d, fmt.Sprintf("inv7-%d.md", g.next()))
}

func (g *gen) mkdir(root, rel string) {
	storetest.NoErr(g.t, os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(rel))), 0o750), "MkdirAll")
}

// move renames a file in the worktree; git sees the rename when the change is staged.
func (g *gen) move(root, from, to string) {
	g.mkdir(root, to)
	storetest.NoErr(g.t, os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to))), "rename")
}

func (g *gen) write(root, rel, text string) {
	g.mkdir(root, rel)
	p := filepath.Join(root, filepath.FromSlash(rel))
	storetest.NoErr(g.t, os.WriteFile(p, []byte(text), 0o600), "WriteFile") //nolint:gosec // G703: a path in the test's own sandbox.
}

// files lists root's files (tracked or not, outside .git) that keep returns, sorted, as slash paths.
func (g *gen) files(root string, keep func(string) bool) []string {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); keep(rel) && !strings.HasPrefix(rel, ".") {
			out = append(out, rel)
		}
		return nil
	})
	storetest.NoErr(g.t, err, "WalkDir")
	slices.Sort(out)
	return out
}

func isDoc(p string) bool { return strings.HasSuffix(p, ".md") }

func pick[T any](r *rand.Rand, xs []T) T { return xs[r.IntN(len(xs))] }
