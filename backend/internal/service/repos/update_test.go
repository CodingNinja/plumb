package repos_test

import (
	"errors"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// repos.update renames through the daemon: the answer and repos.list carry the trimmed name, and an empty or
// overlong name is refused as invalid params naming the field.
func TestUpdateRenamesAndRefusesBadNames(t *testing.T) {
	h := newHarness(t)
	var row gen.RepoRow
	err := h.call(gen.MethodReposUpdate, map[string]any{
		"repo_id": h.id(), "name": "  Team handbook ", "_meta": map[string]any{"idempotency_key": "u1"},
	}, &row)
	if err != nil || row.Name != "Team handbook" {
		t.Fatalf("update = %+v, %v", row, err)
	}
	if got := h.list().Repos[0].Name; got != "Team handbook" {
		t.Fatalf("listed as %q", got)
	}
	for i, bad := range []string{"   ", strings.Repeat("x", 101)} {
		err := h.call(gen.MethodReposUpdate, map[string]any{
			"repo_id": h.id(), "name": bad, "_meta": map[string]any{"idempotency_key": "bad" + string(rune('a'+i))},
		}, &row)
		var rpc *gen.RPCError
		if !errors.As(err, &rpc) || rpc.Data == nil || rpc.Data.PlumbCode != gen.PlumbCodeInvalidParams || rpc.Data.Details["path"] != "name" {
			t.Fatalf("name %q: %v, want invalid params on name", bad, err)
		}
	}
}
