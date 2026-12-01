package sessionreview_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/service/sessionreview"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/transcripts"
)

// Off, discovery looks at nothing; on, it lists the repository's session files and marks the one imported.
func TestDiscoverOnlyWhenEnabled(t *testing.T) {
	t.Parallel()
	repo := testsupport.Fixture(t, "small", "telltale")
	session := testsupport.Fixture(t, "small", "transcripts/transcriptBeliefTrace.jsonl")
	env, _ := newEnv(t, repo)
	ctx := t.Context()

	projects := t.TempDir()
	dir := filepath.Join(projects, transcripts.ProjectDirName(repo))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(session)
	if err != nil {
		t.Fatal(err)
	}
	imported := filepath.Join(dir, "58d9743d.jsonl")
	fresh := filepath.Join(dir, "later.jsonl")
	for _, p := range []string{imported, fresh} {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The clock of the env is the store's epoch; the imported file was last changed before the import.
	old := env.Clock.Now().Add(-time.Hour)
	if err := os.Chtimes(imported, old, old); err != nil {
		t.Fatal(err)
	}

	off, err := sessionreview.Discover(ctx, env, false, projects)
	if err != nil || off.Enabled || len(off.Files) != 0 {
		t.Fatalf("off = %+v %v", off, err)
	}
	if _, err := sessionreview.Import(ctx, env, importParams(imported, false)); err != nil {
		t.Fatal(err)
	}
	on, err := sessionreview.Discover(ctx, env, true, projects)
	if err != nil || !on.Enabled || len(on.Files) != 2 {
		t.Fatalf("on = %+v %v", on, err)
	}
	if on.Files[0].Path != fresh || on.Files[0].Imported || on.Files[1].Path != imported || !on.Files[1].Imported || on.Files[1].Size != int64(len(b)) {
		t.Errorf("files = %+v", on.Files)
	}
}
