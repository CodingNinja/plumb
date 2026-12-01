package shell

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// repos.update in the demo: the name is trimmed and listed, the folder keeps its path, and bad names are refused
// with invalid params.
func TestReposUpdateRenames(t *testing.T) {
	r := newRig(t, &host.Config{})
	var list gen.ReposListResult
	r.must(gen.MethodReposList, map[string]any{}, &list)
	first := list.Repos[0]

	var row gen.RepoRow
	r.write(gen.MethodReposUpdate, map[string]any{"repo_id": first.RepoID, "name": "  Team handbook "}, &row)
	if row.Name != "Team handbook" || row.LocalRoot != first.LocalRoot {
		t.Fatalf("row %q at %q; want the new name at the old folder %q", row.Name, row.LocalRoot, first.LocalRoot)
	}
	r.must(gen.MethodReposList, map[string]any{}, &list)
	if list.Repos[0].Name != "Team handbook" {
		t.Fatalf("listed as %q", list.Repos[0].Name)
	}
	for _, bad := range []string{"   ", strings.Repeat("x", 101)} {
		err := r.call(gen.MethodReposUpdate, map[string]any{"repo_id": first.RepoID, "name": bad, "_meta": r.writeMeta()}, &row)
		if code(err) != gen.PlumbCodeInvalidParams {
			t.Fatalf("name %q: %v, want invalid params", bad, err)
		}
	}
}
