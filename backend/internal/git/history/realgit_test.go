package history

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/attribution"
	"plumb.app/backend/internal/testsupport"
)

func telltale(t *testing.T) (string, []Entry) {
	t.Helper()
	dir := testsupport.Fixture(t, "small", "telltale")
	w := NewWalker(newRunner(t), factsFor(dir, "refs/heads/main", false))
	return dir, collect(t, w.ColdWalk(t.Context()))
}

func TestColdWalkCoversEveryCommitFirstParentFirst(t *testing.T) {
	dir, commits := telltale(t)
	all := lines(t, dir, "rev-list", "--all")
	if len(commits) != len(all) {
		t.Fatalf("%d commits, rev-list --all has %d", len(commits), len(all))
	}
	got := oids(commits)
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(all))) {
		t.Fatal("not the same commit set as rev-list --all, each exactly once")
	}
	firstParent := lines(t, dir, "log", "--first-parent", "--format=%H", "refs/heads/main")
	if len(firstParent) < 20 || len(firstParent) >= len(all) {
		t.Fatalf("the fixture should have side branches: %d first-parent of %d", len(firstParent), len(all))
	}
	if !slices.Equal(got[:len(firstParent)], firstParent) {
		t.Fatal("the default branch first-parent chain does not come first, in order")
	}

	byOID := map[string]Entry{}
	for _, e := range commits {
		byOID[e.Commit.OID.String()] = e
	}
	for _, row := range lines(t, dir, "log", "--all", "--format=%H|%T|%P|%an|%ae|%at|%ct|%s") {
		f := strings.Split(row, "|")
		c := byOID[f[0]].Commit
		var parents []string
		for _, p := range c.Parents {
			parents = append(parents, p.String())
		}
		if c.Tree.String() != f[1] || strings.Join(parents, " ") != f[2] || c.AuthorName != f[3] || c.AuthorEmail != f[4] ||
			strconv.FormatInt(c.AuthoredAt.Unix(), 10) != f[5] || strconv.FormatInt(c.CommittedAt.Unix(), 10) != f[6] || c.Subject != f[7] {
			t.Fatalf("commit %s differs from git's formatting: %+v vs %v", f[0], c, f)
		}
	}
	merges := 0
	for _, e := range commits {
		if len(e.Commit.Parents) > 1 {
			merges++
		}
		if len(e.Files) == 0 && len(e.Commit.Parents) == 1 && e.Commit.Subject != "" {
			t.Errorf("commit %s has no files", e.Commit.OID)
		}
	}
	if merges == 0 {
		t.Error("no merge commit in the fixture walk")
	}
}

// numstatOf is `git show --numstat` for one commit, path to "added/deleted" (renames keyed by the new path).
func numstatOf(t *testing.T, dir, oid string) map[string]string {
	t.Helper()
	out := testsupport.ScratchGit(t, dir, "show", "--numstat", "-z", "--format=", "-M50%", "--diff-merges=first-parent", oid)
	recs := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	m := map[string]string{}
	for i := 0; i < len(recs); i++ {
		f := strings.SplitN(strings.TrimPrefix(recs[i], "\n"), "\t", 3)
		if len(f) != 3 {
			continue
		}
		path := f[2]
		if path == "" { // rename: old and new follow
			path = recs[i+2]
			i += 2
		}
		m[path] = f[0] + "/" + f[1]
	}
	return m
}

// wantAll asks for the counts of every change of the sample commits (the walk itself carries none).
func wantAll(sample []Entry) []CommitChanges {
	var wanted []CommitChanges
	for i := range sample {
		wanted = append(wanted, CommitChanges{Commit: sample[i].Commit.OID})
	}
	return wanted
}

func TestFileChangesMatchGitShow(t *testing.T) {
	dir, commits := telltale(t)
	sample := append(slices.Clone(commits[:60]), commits[len(commits)-10:]...)
	counted, err := NewLineCounter(newRunner(t), dir, false).Count(t.Context(), wantAll(sample))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range sample {
		want := numstatOf(t, dir, e.Commit.OID.String())
		got := map[string]string{}
		for _, f := range e.Files {
			if f.LinesAdded != nil || f.LinesDeleted != nil {
				t.Fatalf("%s: the walk must not carry counts: %+v", e.Commit.OID, f)
			}
			got[f.Path.String()] = "-/-"
		}
		for _, f := range counted[e.Commit.OID] {
			c := func(p *int) string {
				if p == nil {
					return "-"
				}
				return strconv.Itoa(*p)
			}
			got[f.Path.String()] = c(f.LinesAdded) + "/" + c(f.LinesDeleted)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %v vs %v", e.Commit.OID, got, want)
		}
		for p, v := range want {
			if got[p] != v {
				t.Fatalf("%s: %s is %s, git says %s", e.Commit.OID, p, got[p], v)
			}
		}
	}
	checked := 0
	for _, e := range commits {
		for _, f := range e.Files {
			if f.Status != repo.Modified {
				continue
			}
			now := strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", e.Commit.OID.String()+":"+f.Path.String()))
			before := strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", e.Commit.OID.String()+"^:"+f.Path.String()))
			if f.Blob.String() != now || f.OldBlob.String() != before {
				t.Fatalf("%s %s: blobs %s/%s want %s/%s", e.Commit.OID, f.Path, f.Blob, f.OldBlob, now, before)
			}
			checked++
		}
		if checked >= 25 {
			break
		}
	}
	if checked == 0 {
		t.Fatal("no modified file to check blob ids on")
	}
}

func TestRenameWithRewriteIsRInNormalModeOnly(t *testing.T) {
	dir, commits := telltale(t)
	var target Entry
	for _, e := range commits {
		if strings.HasPrefix(e.Commit.OID.String(), "77bf284") {
			target = e
		}
	}
	if target.Commit.OID.IsZero() {
		t.Fatal("commit 77bf284 not found")
	}
	var change *repo.FileChange
	for i := range target.Files {
		if target.Files[i].Path.String() == "docs/hardware-support.md" {
			change = &target.Files[i]
		}
	}
	if change == nil || change.Status != repo.Renamed || change.OldPath.String() != "docs/hardware-matrix.md" {
		t.Fatalf("rename + 80%% rewrite should be R: %+v", change)
	}
	counted, err := NewLineCounter(newRunner(t), dir, false).Count(t.Context(), []CommitChanges{{Commit: target.Commit.OID}})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := countOf(counted[target.Commit.OID], change.Path.String()); !ok || got.LinesAdded == nil {
		t.Fatalf("the renamed file should be counted against its old path: %+v", got)
	}

	partial := NewWalker(newRunner(t), factsFor(dir, "refs/heads/main", true))
	again := collect(t, partial.ColdWalk(t.Context()))
	if len(again) != len(commits) {
		t.Fatalf("tree-only walk has %d commits, normal %d", len(again), len(commits))
	}
	for _, e := range again {
		for _, f := range e.Files {
			if f.LinesAdded != nil || f.LinesDeleted != nil || f.Status == repo.Renamed {
				t.Fatalf("tree-only mode produced %+v", f)
			}
			if e.Commit.OID == target.Commit.OID && f.Status != repo.Added && f.Status != repo.Deleted {
				t.Errorf("target commit in tree-only mode: %+v", f)
			}
		}
	}
}

func TestAgentBurstCommitsGetClaude(t *testing.T) {
	dir, commits := telltale(t)
	want := map[string]bool{}
	for _, oid := range lines(t, dir, "log", "--all", "-F", "--grep=noreply@anthropic.com", "--format=%H") {
		want[oid] = true
	}
	if len(want) < 3 {
		t.Fatalf("the agentBurst scenario should have 3+ commits, found %d", len(want))
	}
	for _, e := range commits {
		c := e.Commit
		isClaude := c.AgentKind == agentkind.ClaudeCode.String()
		if isClaude != want[c.OID.String()] {
			t.Fatalf("%s: agent kind %q, expected claude=%v", c.OID, c.AgentKind, want[c.OID.String()])
		}
		if isClaude && (c.AgentRule != attribution.RuleTrailers || !strings.Contains(TrailersJSON(c.Trailers), "noreply@anthropic.com")) {
			t.Errorf("%s: rule %q trailers %v", c.OID, c.AgentRule, c.Trailers)
		}
		if !isClaude && c.AgentRule != "" {
			t.Errorf("%s: rule without kind", c.OID)
		}
	}
}

func TestRewrittenHistoryHasTheSameTreesAndDifferentOids(t *testing.T) {
	_, a := telltale(t)
	rewritten := testsupport.Fixture(t, "small", "telltale-rewritten")
	b := collect(t, NewWalker(newRunner(t), factsFor(rewritten, "refs/heads/main", false)).ColdWalk(t.Context()))
	trees := func(es []Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Commit.Tree.String())
		}
		slices.Sort(out)
		return out
	}
	if len(a) != len(b) || !slices.Equal(trees(a), trees(b)) {
		t.Fatalf("%d vs %d commits, or trees differ", len(a), len(b))
	}
	same := map[string]bool{}
	for _, o := range oids(a) {
		same[o] = true
	}
	for _, o := range oids(b) {
		if same[o] {
			t.Fatalf("oid %s survived the rewrite", o)
		}
	}
}

func TestTreeDifferMatchesTheWalkersFiles(t *testing.T) {
	dir, commits := telltale(t)
	run := newRunner(t)
	var target Entry
	for _, e := range commits {
		if strings.HasPrefix(e.Commit.OID.String(), "77bf284") {
			target = e
		}
	}
	differ := NewTreeDiffer(run, dir, false)
	changes, err := differ.Diff(t.Context(), target.Commit.Parents[0].String(), target.Commit.OID.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != len(target.Files) {
		t.Fatalf("%d changes, walker has %d files", len(changes), len(target.Files))
	}
	for i, c := range changes {
		f := target.Files[i]
		if c.Status != f.Status || c.Path != f.Path || c.OldPath != f.OldPath || c.Blob != f.Blob || c.LinesAdded != nil || c.LinesDeleted != nil {
			t.Errorf("change %d: %+v vs %+v", i, c, f)
		}
	}

	base, tip := commits[30].Commit.OID.String(), commits[0].Commit.OID.String()
	names := lines(t, dir, "diff-tree", "-r", "--name-only", "--no-renames", base, tip)
	plain, err := NewTreeDiffer(run, dir, true).Diff(t.Context(), base, tip)
	if err != nil {
		t.Fatal(err)
	}
	var plainNames []string
	for _, c := range plain {
		plainNames = append(plainNames, c.Path.String())
		if c.Status == repo.Renamed {
			t.Error("rename in --no-renames mode")
		}
	}
	if !slices.Equal(plainNames, names) {
		t.Errorf("no-renames paths %v want %v", plainNames, names)
	}
	span, err := differ.Diff(t.Context(), base, tip)
	if err != nil || len(span) == 0 || len(span) > len(names) {
		t.Errorf("span %d err %v (names %d)", len(span), err, len(names))
	}
	if _, err := differ.Diff(t.Context(), "refs/heads/nope", tip); err == nil {
		t.Error("a bad base must fail")
	}
}

func TestIncrementalAndUnreachable(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	w := NewWalker(newRunner(t), factsFor(dir, "refs/heads/main", false))
	head := func() core.ObjectID {
		return mustOID(t, strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	}
	commit := func(msg string, extra ...string) {
		args := append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", msg}, extra...)
		testsupport.ScratchGit(t, dir, args...)
	}
	ctx := t.Context()
	subjects := func(es []Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Commit.Subject)
		}
		return out
	}

	before := head()
	if got := collect(t, w.Incremental(ctx, []core.ObjectID{before}, []core.ObjectID{before})); len(got) != 0 {
		t.Fatalf("nothing new, got %d", len(got))
	}
	commit("one")
	commit("two")
	after := head()
	added := collect(t, w.Incremental(ctx, []core.ObjectID{after}, []core.ObjectID{before}))
	if !slices.Equal(subjects(added), []string{"two", "one"}) {
		t.Fatalf("added %v", subjects(added))
	}
	if gone, err := w.Unreachable(ctx, []core.ObjectID{after}, []core.ObjectID{before}); err != nil || len(gone) != 0 {
		t.Fatalf("unreachable %v %v", gone, err)
	}

	commit("two again", "--amend")
	amended := head()
	delta := collect(t, w.Incremental(ctx, []core.ObjectID{amended}, []core.ObjectID{after}))
	if !slices.Equal(subjects(delta), []string{"two again"}) {
		t.Fatalf("delta %v", subjects(delta))
	}
	gone, err := w.Unreachable(ctx, []core.ObjectID{amended}, []core.ObjectID{after})
	if err != nil || len(gone) != 1 || gone[0] != after {
		t.Fatalf("unreachable %v %v", gone, err)
	}

	ghost := mustOID(t, strings.Repeat("a", 40))
	all := collect(t, w.Incremental(ctx, []core.ObjectID{amended}, []core.ObjectID{ghost}))
	if want := lines(t, dir, "rev-list", amended.String()); len(all) != len(want) || len(all) < 400 {
		t.Fatalf("vanished old tip: %d commits, want %d", len(all), len(want))
	}
	if gone, err := w.Unreachable(ctx, []core.ObjectID{amended}, []core.ObjectID{ghost}); err != nil || len(gone) != 0 {
		t.Fatalf("unreachable with ghost: %v %v", gone, err)
	}
	if got := collect(t, w.Incremental(ctx, nil, []core.ObjectID{before})); len(got) != 0 {
		t.Fatal("no new tips means nothing")
	}
}

func TestSHA256Repo(t *testing.T) {
	dir := testsupport.Fixture(t, "edge", "sha256Repo")
	branch := strings.TrimSpace(testsupport.ScratchGit(t, dir, "symbolic-ref", "HEAD"))
	commits := collect(t, NewWalker(newRunner(t), factsFor(dir, branch, false)).ColdWalk(t.Context()))
	want := lines(t, dir, "rev-list", "--all")
	if len(commits) != 4 || len(want) != 4 {
		t.Fatalf("%d commits, rev-list %d", len(commits), len(want))
	}
	for _, e := range commits {
		if len(e.Commit.OID.String()) != 64 || len(e.Commit.Tree.String()) != 64 {
			t.Fatalf("not sha256: %+v", e.Commit)
		}
		for _, f := range e.Files {
			if len(f.Blob.String()) != 64 && !f.Blob.IsZero() {
				t.Fatalf("blob %s", f.Blob)
			}
		}
	}
	counts, err := NewLineCounter(newRunner(t), dir, false).Count(t.Context(), wantAll(commits))
	if err != nil {
		t.Fatal(err)
	}
	counted := false
	for _, files := range counts {
		for _, f := range files {
			counted = counted || f.LinesAdded != nil
		}
	}
	if !counted {
		t.Error("no line counts in a sha256 repository")
	}
}

func TestPartialCloneWalkNeverContactsThePromisor(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	accessLog := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	run := newRunner(t)
	w := NewWalker(run, factsFor(clone, "refs/heads/main", true))
	ctx := t.Context()

	commits := collect(t, w.ColdWalk(ctx))
	all := lines(t, clone, "rev-list", "--all")
	if len(commits) != 5 || len(all) != 5 {
		t.Fatalf("%d commits, rev-list %d", len(commits), len(all))
	}
	files := 0
	for _, e := range commits {
		for _, f := range e.Files {
			files++
			if f.LinesAdded != nil || f.LinesDeleted != nil {
				t.Fatalf("counts in tree-only mode: %+v", f)
			}
		}
	}
	if files < 6 {
		t.Errorf("only %d files", files)
	}
	var old Entry
	for _, e := range commits {
		if e.Commit.Subject == "Log to a file" {
			old = e
		}
	}
	if len(old.Files) != 1 || old.Files[0].Status != repo.Modified || old.Files[0].Path.String() != "docs/guide.md" ||
		old.Files[0].Blob.IsZero() || old.Files[0].OldBlob.IsZero() {
		t.Fatalf("Log to a file: %+v", old.Files)
	}

	changes, err := NewTreeDiffer(run, clone, true).Diff(ctx, commits[len(commits)-1].Commit.OID.String(), commits[0].Commit.OID.String())
	if err != nil || !slices.ContainsFunc(changes, func(c repo.FileChange) bool { return c.Path.String() == "docs/guide.md" }) {
		t.Fatalf("tree diff %v %v", changes, err)
	}
	tail := collect(t, w.Incremental(ctx, []core.ObjectID{commits[0].Commit.OID}, []core.ObjectID{commits[2].Commit.OID}))
	if len(tail) != 2 {
		t.Fatalf("incremental %d", len(tail))
	}
	if gone, err := w.Unreachable(ctx, []core.ObjectID{commits[2].Commit.OID}, []core.ObjectID{commits[0].Commit.OID}); err != nil || len(gone) != 2 {
		t.Fatalf("unreachable %v %v", gone, err)
	}
	// A vanished old tip is dropped before git sees it, so nothing is fetched for it.
	ghost := mustOID(t, strings.Repeat("ab", 20))
	if got := collect(t, w.Incremental(ctx, []core.ObjectID{commits[0].Commit.OID}, []core.ObjectID{ghost})); len(got) != len(commits) {
		t.Fatalf("ghost incremental %d", len(got))
	}
	if gone, err := w.Unreachable(ctx, []core.ObjectID{commits[0].Commit.OID}, []core.ObjectID{ghost}); err != nil || len(gone) != 0 {
		t.Fatalf("ghost unreachable %v %v", gone, err)
	}

	if fileExists(accessLog) {
		t.Fatalf("a full walk in tree-only mode must not touch the promisor (%s exists)", accessLog)
	}
}
