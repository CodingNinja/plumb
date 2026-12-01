package transcripts_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/transcripts"
)

func TestDiscoverProjectDirName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"/Users/davidmann/www/markdown-doc-app": "-Users-davidmann-www-markdown-doc-app",
		"/Users/a/my.app":                       "-Users-a-my-app",
		"/tmp/x y_z":                            "-tmp-x-y-z",
	} {
		if got := transcripts.ProjectDirName(in); got != want {
			t.Errorf("ProjectDirName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiscoverListsNewestFirst(t *testing.T) {
	t.Parallel()
	projects := t.TempDir()
	repo, wt := "/Users/me/helm", "/Users/me/helm-wt"
	write := func(folder, name string, age time.Duration) string {
		dir := filepath.Join(projects, transcripts.ProjectDirName(folder))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := write(repo, "a.jsonl", 3*time.Hour)
	newest := write(wt, "b.jsonl", time.Minute)
	mid := write(repo, "c.jsonl", time.Hour)
	write(repo, "notes.txt", 0)
	write("/Users/me/other", "d.jsonl", 0)

	got := transcripts.Discover(projects, []string{repo, wt, repo}, 0)
	if len(got) != 3 || got[0].Path != newest || got[1].Path != mid || got[2].Path != old || got[0].Size != 3 {
		t.Fatalf("Discover = %+v", got)
	}
	if got := transcripts.Discover(projects, []string{repo, wt}, 2); len(got) != 2 {
		t.Errorf("limit 2 = %d files", len(got))
	}
	if got := transcripts.Discover(filepath.Join(projects, "missing"), []string{repo}, 0); len(got) != 0 {
		t.Errorf("missing projects folder = %+v", got)
	}
	if got := transcripts.Discover("", []string{repo}, 0); got == nil || len(got) != 0 {
		t.Errorf("no projects folder = %#v", got)
	}
}
