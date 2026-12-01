package curator

import (
	"context"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// wordChecker finds problems by words in the document: "hourly" is the wrong claim, "TODO" a new problem.
type wordChecker struct{ doc string }

func (c wordChecker) Findings(_ context.Context, _, path string, content []byte) ([]Finding, error) {
	text := c.doc
	if content != nil {
		text = string(content)
	}
	var out []Finding
	if strings.Contains(text, "hourly") {
		out = append(out, Finding{ID: "f-" + text[:4], Rule: "values.mismatch", Subject: path + "#refresh", Title: "Weather refresh rate"})
	}
	if strings.Contains(text, "TODO") {
		out = append(out, Finding{ID: "f-todo", Rule: "doc.unfinished", Subject: path, Title: "Unfinished section"})
	}
	return out, nil
}

// scriptedModel is the fake model: it returns its drafts in order and records the feedback it was given.
type scriptedModel struct {
	drafts   []string
	feedback [][]Finding
}

func (m *scriptedModel) Draft(_ context.Context, req DraftRequest) (Draft, error) {
	m.feedback = append(m.feedback, req.Feedback)
	return Draft{Content: []byte(m.drafts[req.Attempt-1]), Rationale: "The code refreshes every 15 minutes.", Provider: "fake"}, nil
}

type recordingProposer struct {
	calls []*gen.KnowledgeProposeChangeParams
}

func (p *recordingProposer) KnowledgeProposeChange(_ context.Context, _ *gen.Principal, params *gen.KnowledgeProposeChangeParams) (*gen.KnowledgeProposeChangeResult, error) {
	p.calls = append(p.calls, params)
	return &gen.KnowledgeProposeChangeResult{ProposalID: "prop-1", ReviewURL: "plumb://proposal/prop-1", Status: "queued_for_review"}, nil
}

const weatherDoc = "# Weather\n\nThe forecast refreshes hourly.\nIt shows rain and wind.\nIt keeps a week of history.\n"

func TestRewriteProposesOnlyACheckedDraft(t *testing.T) {
	target := Finding{ID: "f-# We", Rule: "values.mismatch", Subject: "docs/weather.md#refresh", Title: "Weather refresh rate"}
	req := RewriteRequest{RepoID: "repo-1", Path: "docs/weather.md", Content: []byte(weatherDoc), Finding: target}
	fixed := strings.Replace(weatherDoc, "hourly", "every 15 minutes", 1)

	t.Run("a miss goes back to the model, then the clean draft is proposed", func(t *testing.T) {
		model := &scriptedModel{drafts: []string{strings.Replace(weatherDoc, "rain", "rain (hourly)", 1), fixed}}
		prop := &recordingProposer{}
		res, err := NewRewriter(model, wordChecker{weatherDoc}, prop, nil).Rewrite(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Outcome != Proposed || res.Attempts != 2 || res.ProposalID != "prop-1" || len(res.Flags) != 0 {
			t.Fatalf("result = %+v", res)
		}
		if len(model.feedback[1]) != 1 || model.feedback[1][0].Rule != "values.mismatch" {
			t.Fatalf("second attempt was not told the finding stayed: %+v", model.feedback)
		}
		if len(prop.calls) != 1 || prop.calls[0].NewContent != fixed || prop.calls[0].Path != "docs/weather.md" ||
			prop.calls[0].Meta.IdempotencyKey == "" || !strings.Contains(prop.calls[0].Rationale, "Plumb checked") {
			t.Fatalf("proposal = %+v", prop.calls)
		}
	})

	t.Run("a draft that adds a finding is never offered", func(t *testing.T) {
		model := &scriptedModel{drafts: []string{fixed + "TODO\n", fixed + "TODO again\n", fixed + "TODO later\n"}}
		prop := &recordingProposer{}
		res, err := NewRewriter(model, wordChecker{weatherDoc}, prop, nil).Rewrite(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Outcome != NotFixed || len(prop.calls) != 0 || len(res.Added) != 1 || res.Added[0].Rule != "doc.unfinished" {
			t.Fatalf("result = %+v, proposals = %d", res, len(prop.calls))
		}
	})

	t.Run("a draft that clears it by deleting most of the document is flagged", func(t *testing.T) {
		model := &scriptedModel{drafts: []string{"# Weather\n"}}
		prop := &recordingProposer{}
		res, err := NewRewriter(model, wordChecker{weatherDoc}, prop, nil).Rewrite(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Outcome != Proposed || len(res.Flags) != 1 || res.Flags[0] != FlagRemoves ||
			!strings.Contains(prop.calls[0].Rationale, "takes out much of the document") {
			t.Fatalf("result = %+v", res)
		}
	})
}
