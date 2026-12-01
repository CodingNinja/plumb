package timeline_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/testsupport"
)

// gitDocLog is `git log --name-status -- '*.md'` of the sandbox: per commit, "<status> <path>" lines (a rename as
// "R <old> <new>"), newest first. It only reads.
func gitDocLog(t *testing.T, root string) (oids []string, changes map[string][]string) {
	t.Helper()
	out := testsupport.ScratchGit(t, root, "log", "--format=commit %H", "--name-status", "--no-color", "--diff-merges=first-parent", "--", "*.md")
	changes = map[string][]string{}
	var cur string
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case line == "":
		case strings.HasPrefix(line, "commit "):
			cur = strings.TrimPrefix(line, "commit ")
			oids = append(oids, cur)
		default:
			f := strings.Split(line, "\t")
			if f[0][0] == 'R' { // the index detects renames by lineage too: compare a rename as delete plus add
				changes[cur] = append(changes[cur], "D "+f[1], "A "+f[2])
				continue
			}
			changes[cur] = append(changes[cur], string(f[0][0])+" "+f[1])
		}
	}
	return oids, changes
}

// entryChanges renders an entry's document changes like gitDocLog does (a rename as delete plus add).
func entryChanges(e *gen.TimelineEntry) []string {
	var out []string
	for _, d := range e.Docs {
		switch d.Change {
		case gen.CommitChangeAdded:
			out = append(out, "A "+d.Path)
		case gen.CommitChangeModified:
			out = append(out, "M "+d.Path)
		case gen.CommitChangeDeleted:
			out = append(out, "D "+d.Path)
		case gen.CommitChangeRenamed:
			out = append(out, "D "+d.RenamedFrom, "A "+d.Path)
		}
	}
	return out
}

func sortedEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, s := range a {
		m[s]++
	}
	for _, s := range b {
		m[s]--
	}
	for _, n := range m {
		if n != 0 {
			return false
		}
	}
	return true
}

func list(t *testing.T, h *harness, params map[string]any) gen.TimelineListResult {
	t.Helper()
	var res gen.TimelineListResult
	if err := h.call(gen.MethodTimelineList, params, &res); err != nil {
		t.Fatalf("timeline.list %v: %v", params, err)
	}
	if err := res.Validate(); err != nil {
		t.Fatalf("timeline.list %v does not validate: %v", params, err)
	}
	return res
}

func allEntries(t *testing.T, h *harness, limit int) []gen.TimelineEntry {
	t.Helper()
	var all []gen.TimelineEntry
	params := map[string]any{"limit": limit}
	for pages := 0; ; pages++ {
		if pages > 500 {
			t.Fatal("timeline.list never reaches the last page")
		}
		res := list(t, h, params)
		if len(res.Entries) > limit {
			t.Fatalf("a page holds %d entries, limit %d", len(res.Entries), limit)
		}
		all = append(all, res.Entries...)
		if res.NextCursor == "" {
			return all
		}
		params = map[string]any{"limit": limit, "cursor": res.NextCursor}
	}
}

func TestTimelineMatchesGitLogOfTheSandbox(t *testing.T) {
	h := newHarness(t)
	oids, want := gitDocLog(t, h.env.Root)
	if len(oids) < 3 {
		t.Fatalf("the fixture has %d commits that touch .md files; the test needs more", len(oids))
	}
	got := allEntries(t, h, 7) // several pages, so the cursor is exercised
	var commits []gen.TimelineEntry
	for i := range got {
		if got[i].Kind == "commit" {
			commits = append(commits, got[i])
		}
	}
	// Commits come newest first and are the commits git lists (a commit that only touches other knowledge files
	// than .md files may add entries git's pathspec does not show).
	gitSet := map[string]bool{}
	for _, o := range oids {
		gitSet[o] = true
	}
	var order []string
	for i := range commits {
		c := &commits[i]
		if c.Commit == nil || c.EntryID != "commit:"+c.Commit.Oid || len(c.Docs) == 0 {
			t.Fatalf("malformed commit entry %+v", c)
		}
		if i > 0 && c.At.After(commits[i-1].At) {
			t.Errorf("entry %s (%s) is newer than the entry before it (%s)", c.EntryID, c.At, commits[i-1].At)
		}
		if gitSet[c.Commit.Oid] {
			order = append(order, c.Commit.Oid)
			var mds []string
			for _, s := range entryChanges(c) {
				if strings.HasSuffix(s, ".md") {
					mds = append(mds, s)
				}
			}
			if !sortedEq(mds, want[c.Commit.Oid]) {
				t.Errorf("commit %s: timeline changes %v, git log --name-status %v", c.Commit.Oid, mds, want[c.Commit.Oid])
			}
			if c.Commit.Subject == "" || c.Commit.Author.Name == "" {
				t.Errorf("commit %s has no subject or author: %+v", c.Commit.Oid, c.Commit)
			}
		}
	}
	if strings.Join(order, " ") != strings.Join(oids, " ") {
		t.Errorf("commits %v, git log lists %v", order, oids)
	}
}

func TestTimelineOfOneDocument(t *testing.T) {
	h := newHarness(t)
	var target string
	for _, e := range allEntries(t, h, 50) {
		for _, d := range e.Docs {
			if d.Path == "README.md" {
				target = d.DocUID
			}
		}
	}
	if target == "" {
		t.Fatal("README.md is in no timeline entry")
	}
	res := list(t, h, map[string]any{"doc_uid": target, "limit": 2})
	if len(res.Entries) == 0 {
		t.Fatal("no entries for README.md")
	}
	var seen int
	for params := (map[string]any{"doc_uid": target, "limit": 2}); ; {
		res = list(t, h, params)
		for _, e := range res.Entries {
			seen++
			if len(e.Docs) != 1 || e.Docs[0].DocUID != target {
				t.Errorf("entry %s of the document's timeline holds %+v", e.EntryID, e.Docs)
			}
		}
		if res.NextCursor == "" {
			break
		}
		params = map[string]any{"doc_uid": target, "limit": 2, "cursor": res.NextCursor}
	}
	if seen < 2 {
		t.Errorf("README.md has %d entries, want its history", seen)
	}
	var out gen.TimelineListResult
	if err := h.call(gen.MethodTimelineList, map[string]any{"doc_uid": "not-a-uid"}, &out); err == nil {
		t.Error("a malformed doc_uid was accepted")
	}
}

func TestTimelineBadCursor(t *testing.T) {
	h := newHarness(t)
	var out gen.TimelineListResult
	if err := h.call(gen.MethodTimelineList, map[string]any{"cursor": "nope"}, &out); err == nil {
		t.Fatal("a malformed cursor was accepted")
	}
}

func TestWorkingTreeEntryIsFirst(t *testing.T) {
	h := newHarness(t)
	// The sandbox's worktree is clean, so a first edit makes the entry; the index sees it after a reconcile.
	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(h.env.Root, "README.md"), []byte("# Edited\n\nChanged on disk.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, h)
	res := list(t, h, map[string]any{"limit": 3})
	if len(res.Entries) == 0 || res.Entries[0].Kind != "working_tree" {
		t.Fatalf("first entry %+v, want the working tree", res.Entries)
	}
	var found bool
	for _, d := range res.Entries[0].Docs {
		found = found || d.Path == "README.md" && d.Change == gen.CommitChangeModified
	}
	if !found {
		t.Errorf("working tree entry %+v does not show README.md modified", res.Entries[0])
	}
	if len(res.Entries) > 3 {
		t.Errorf("page of %d entries, limit 3", len(res.Entries))
	}
	// limit 1: the working tree alone, then the commits.
	one := list(t, h, map[string]any{"limit": 1})
	if len(one.Entries) != 1 || one.NextCursor == "" {
		t.Fatalf("limit 1 gave %d entries, cursor %q", len(one.Entries), one.NextCursor)
	}
	next := list(t, h, map[string]any{"limit": 1, "cursor": one.NextCursor})
	if len(next.Entries) != 1 || next.Entries[0].Kind != "commit" {
		t.Errorf("the page after the working tree: %+v", next.Entries)
	}
}
