package transcripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/transcripts"
)

// The fixture's expectation context_ledger:t6: the read of FIRMWARE_INVENTORY.md at 10:55:04 resolves to the commit
// of 17 Oct (8a6bcf3) and its blob, not to HEAD's (4ed0009, blob 1f0aca0).
func TestTranscriptRevisionAtReadTimeFixture(t *testing.T) {
	t.Parallel()
	repo := testsupport.Fixture(t, "small", "telltale")
	g := transcripts.Git{Dir: repo}
	at := time.Date(2026, 10, 19, 10, 55, 4, 0, time.UTC)
	revs, err := g.ResolveReads(t.Context(), "main", []transcripts.RelRead{
		{Rel: "reports/FIRMWARE_INVENTORY.md", At: at},
		{Rel: "reports/does-not-exist.md", At: at},
		{Rel: "", At: at},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := revs[0]; r.Commit != "8a6bcf3fca6fa5811e94cb7f66da227973ed2307" || r.Blob != "b6150c9742ce904aa7e6f638da0306f0dcc6fab0" ||
		r.Resolution != transcripts.ResolutionRevList {
		t.Errorf("FIRMWARE_INVENTORY.md = %+v", r)
	}
	for _, r := range revs[1:] {
		if r.Resolution != transcripts.ResolutionUnknown || r.Commit != "" || r.Blob != "" {
			t.Errorf("unresolvable read = %+v", r)
		}
	}
	head, blobs, err := g.Current(t.Context(), []string{"reports/FIRMWARE_INVENTORY.md"})
	if err != nil {
		t.Fatal(err)
	}
	if head != "4ed00099eb5a96ac8320a2f027f91428bdd1d494" || blobs["reports/FIRMWARE_INVENTORY.md"] != "1f0aca0fa7cb82cadcc8f7b055bca0e0298bd03b" {
		t.Errorf("current = %s %v", head, blobs)
	}
}

// scratchRepo commits doc.md three times (1, 3 and 5 Nov) on main, then deletes it (7 Nov).
func scratchRepo(t *testing.T) (dir string, commits []string) {
	t.Helper()
	dir = t.TempDir()
	git := func(date string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(testsupport.ScratchEnv(t), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t",
			"GIT_COMMITTER_EMAIL=t@e", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-q", "-b", "main")
	for i, date := range []string{"2026-11-01T10:00:00Z", "2026-11-03T10:00:00Z", "2026-11-05T10:00:00Z"} {
		if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(strings.Repeat("v\n", i+1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "other.md"), []byte(date), 0o600); err != nil {
			t.Fatal(err)
		}
		git(date, "add", "-A")
		git(date, "commit", "-q", "-m", "c")
		commits = append(commits, git(date, "rev-parse", "HEAD"))
	}
	git("2026-11-06T10:00:00Z", "commit", "-q", "--allow-empty", "-m", "unrelated")
	git("2026-11-07T10:00:00Z", "rm", "-q", "doc.md")
	git("2026-11-07T10:00:00Z", "commit", "-q", "-m", "delete")
	return dir, commits
}

func TestTranscriptRevisionAtReadTime(t *testing.T) {
	t.Parallel()
	dir, commits := scratchRepo(t)
	g := transcripts.Git{Dir: dir}
	day := func(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, time.UTC) }
	revs, err := g.ResolveReads(t.Context(), "gone-branch", []transcripts.RelRead{
		{Rel: "doc.md", At: day(1, 9)},  // before the first commit: not committed yet
		{Rel: "doc.md", At: day(2, 9)},  // 1st commit
		{Rel: "doc.md", At: day(4, 9)},  // 2nd
		{Rel: "doc.md", At: day(6, 12)}, // 3rd (the 6 Nov commit did not touch it)
		{Rel: "doc.md", At: day(8, 9)},  // deleted by then
		{Rel: "doc.md"},                 // no time
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCommit := []string{"", commits[0], commits[1], commits[2], "", ""}
	for i, r := range revs {
		if r.Commit != wantCommit[i] {
			t.Errorf("read %d: commit %q, want %q", i, r.Commit, wantCommit[i])
		}
		if (r.Commit != "") != (r.Resolution == transcripts.ResolutionRevList) || (r.Commit != "") != (r.Blob != "") {
			t.Errorf("read %d = %+v", i, r)
		}
	}
	if revs[1].Blob == revs[2].Blob || revs[2].Blob == revs[3].Blob {
		t.Errorf("each version has its own blob: %+v", revs)
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", commits[1]+":doc.md").Output()
	if err != nil || strings.TrimSpace(string(out)) != revs[2].Blob {
		t.Errorf("blob of read 2 = %s, git says %s", revs[2].Blob, out)
	}
}

func TestTranscriptRelPath(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ p, root, cwd, want string }{
		{"/work/telltale/reports/a.md", "/Users/me/telltale", "/work/telltale", "reports/a.md"},
		{"/Users/me/telltale/b.md", "/Users/me/telltale", "/work/telltale", "b.md"},
		{"notes/c.md", "/Users/me/telltale", "/work/telltale", "notes/c.md"},
		{"/etc/hosts", "/Users/me/telltale", "/work/telltale", ""},
		{"/work/telltale/../secret", "/Users/me/telltale", "/work/telltale", ""},
		{"/work/telltale", "/Users/me/telltale", "/work/telltale", ""},
	} {
		if got := transcripts.RelPath(c.p, c.root, c.cwd); got != c.want {
			t.Errorf("RelPath(%q) = %q, want %q", c.p, got, c.want)
		}
	}
}
