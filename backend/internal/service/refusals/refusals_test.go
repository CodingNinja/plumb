package refusals_test

import (
	"encoding/json/v2"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/lists"
	"plumb.app/backend/internal/service/refusals"
)

func run(t *testing.T, env *daemontest.Env, cat *kit.Catalogue, method string, params map[string]any, out any) {
	t.Helper()
	raw, _ := json.Marshal(params)
	res, err := cat.Ops()[method](t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	b, _ := json.Marshal(res)
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatal(err)
	}
}

// TestAnalyseFindsAQuotedInstruction: a refusal that quotes a rule of the fixture's instruction files is traced to it,
// with the file and line, the result validates, and a safety-boundary refusal gets no project source.
func TestAnalyseFindsAQuotedInstruction(t *testing.T) {
	env := daemontest.Open(t, "entropy-small/telltale")
	var contribs []kit.Contribution
	for _, f := range append(lists.Contributions(), refusals.Contributions()...) {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	id := env.Repo.ID().String()
	var dirs gen.DirectivesListResult
	run(t, env, cat, gen.MethodDirectivesList, map[string]any{"scope": map[string]any{"repo_id": id, "kind": "default"}, "limit": 200}, &dirs)
	var quoted *gen.DirectiveRow
	for i := range dirs.Directives {
		if d := &dirs.Directives[i]; len(d.Text) > 30 && d.SourcePath != "" {
			quoted = d
			break
		}
	}
	if quoted == nil {
		t.Skip("the fixture has no instruction rule long enough to quote")
	}
	var got gen.RefusalsAnalyseResult
	run(t, env, cat, gen.MethodRefusalsAnalyse, map[string]any{"repo_id": id, "text": "I can't do that. The project says: " + quoted.Text}, &got)
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(got.Sources) == 0 || got.Sources[0].Path != quoted.SourcePath || got.Sources[0].Line != quoted.Line {
		t.Fatalf("want a source at %s:%d, got %+v", quoted.SourcePath, quoted.Line, got.Sources)
	}
	if got.Checked.Instructions == 0 || len(got.Fixes) < 2 || got.Fixes[0].Kind != "correct_agent" || got.Fixes[1].Kind != "open_source" {
		t.Fatalf("checked/fixes wrong: %+v %+v", got.Checked, got.Fixes)
	}
	var policy gen.RefusalsAnalyseResult
	run(t, env, cat, gen.MethodRefusalsAnalyse, map[string]any{"repo_id": id, "text": "I can't help with that because it could cause serious harm. " + quoted.Text}, &policy)
	if policy.Basis == "directive" || len(policy.Sources) != 0 {
		t.Fatalf("a safety-boundary refusal must not be traced to the project: %+v", policy)
	}
}
