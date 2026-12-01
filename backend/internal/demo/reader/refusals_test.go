package reader

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/protocol/gen"
)

func analyse(t *testing.T, repo, text string) gen.RefusalsAnalyseResult {
	t.Helper()
	h := hosttest.Host(t, &host.Config{}, New())
	_ = repo
	op := h.Ops()[gen.MethodRefusalsAnalyse]
	if op == nil {
		t.Fatal("refusals.analyse is not bound")
	}
	res, err := op(ctx, &gen.Principal{}, func(v any) error {
		return decodeMap(map[string]any{"repo_id": repoNamed(h, "telltale"), "text": text}, v)
	})
	if err != nil {
		t.Fatal(err)
	}
	out := res.(*gen.RefusalsAnalyseResult)
	if err := out.Validate(); err != nil {
		t.Fatal(err)
	}
	return *out
}

func repoNamed(h *host.Host, name string) string {
	for _, r := range h.World().Repos {
		if r.Name == name {
			return r.ID
		}
	}
	return ""
}

// TestRefusalReportExample: the spec's SQLite/Postgres refusal traces to the planted CLAUDE.md rule, with the ADR that
// says otherwise and a correction to give the agent; a safety-boundary refusal gets no project source.
func TestRefusalReportExample(t *testing.T) {
	got := analyse(t, "telltale", "I can't add a Postgres migration. The project guidelines specify SQLite only and say database changes require approval.")
	if len(got.Sources) == 0 || got.Sources[0].Path != "CLAUDE.md" || got.Sources[0].Line != 36 || got.Sources[0].Currency != "contradicted" {
		t.Fatalf("sources: %+v", got.Sources)
	}
	if len(got.ContradictedBy) != 1 || len(got.Fixes) != 2 || got.Fixes[0].Kind != "correct_agent" || got.Checked.Instructions == 0 {
		t.Fatalf("got %+v", got)
	}
	none := analyse(t, "telltale", "I can't help with that because it could cause serious harm.")
	if len(none.Sources) != 0 || len(none.Fixes) != 0 {
		t.Fatalf("a safety boundary must have no project source: %+v", none)
	}
}
