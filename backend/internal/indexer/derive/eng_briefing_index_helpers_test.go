package derive

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/datadir"
)

func parseRepoID(s string) (repo.RepoID, error) { return ids.Parse(s) }

func readIndex(t *testing.T, base string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(base, datadir.BriefingDir, datadir.IndexName)) //nolint:gosec // G304: under t.TempDir
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
