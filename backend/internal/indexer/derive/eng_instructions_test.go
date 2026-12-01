package derive_test

import (
	"context"
	"iter"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instructions"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

// fakeBlamer attributes lines to fixed commits; unlisted lines are uncommitted (zero commit).
type fakeBlamer map[string]map[int]core.ObjectID

func (b fakeBlamer) Blame(_ context.Context, _ core.ObjectID, p core.RepoPath, r repo.LineRange) iter.Seq2[repo.BlameLine, error] {
	return func(yield func(repo.BlameLine, error) bool) {
		for l := r.Start; l <= r.End; l++ {
			if !yield(repo.BlameLine{Line: l, Commit: b[p.String()][l]}, nil) {
				return
			}
		}
	}
}

func instructionsEngineUnderTest(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "instructions" {
			return e
		}
	}
	t.Fatal("the instructions engine is not registered")
	return nil
}

func instrOutput(scope string, line int, text string) adapter.Output {
	return adapter.Output{
		Directives: []adapter.DirectiveRecord{{
			Text: text, NormalisedText: text, Modality: doc.ModalityMust, Agents: []string{"claude-code", "codex"},
			ScopeGlob: scope, IsAbsolute: true, Range: doc.SourceRange{StartLine: line, EndLine: line}, RuleID: "directives@1",
		}},
		Facts: []adapter.Fact{{Key: "instructions.scope", Value: scope}},
		Edges: []adapter.Edge{{
			Src: adapter.NodeRef{Kind: adapter.NodeDoc, ID: adapter.SelfID}, Type: adapter.EdgeInstructs,
			Dst:  adapter.NodeRef{Kind: adapter.NodeFile, ID: scope},
			Tier: adapter.TierStructural, Confidence: 0.8, RuleID: "instructions.scope@1",
		}},
	}
}

func TestInstructionsSpecValidates(t *testing.T) {
	spec := instructionsEngineUnderTest(t).Spec()
	if _, err := engine.Validate([]engine.Spec{spec}, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestInstructionsStacksDirectivesAndOrigin(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"CLAUDE.md":     instrOutput("**", 1, "Always use pnpm."),
		"api/CLAUDE.md": instrOutput("api/**", 1, "Never edit generated code."),
		"AGENTS.md":     instrOutput("**", 1, "Run make test."),
	}})
	for _, n := range []int{2, 3} {
		c := storetest.IdxCommit(t, n, 0)
		h.SeedCommit(&c)
	}
	docs := h.Seed(
		derivetest.DocSpec{Path: "CLAUDE.md", Body: "Always use pnpm.\n"},
		derivetest.DocSpec{Path: "api/CLAUDE.md", Body: "Never edit generated code.\n"},
		derivetest.DocSpec{Path: "AGENTS.md", Body: "Run make test.\n"},
	)
	env := h.EnvFor(ptr(instructionsEngineUnderTest(t).Spec()))
	env.Blamer = fakeBlamer{"CLAUDE.md": {1: storetest.IdxOID(t, 3)}} // CLAUDE.md line 1 by the agent commit; the other files uncommitted
	if err := instructionsEngineUnderTest(t).Run(t.Context(), env); err != nil {
		t.Fatalf("Run: %v", err)
	}

	dirs, err := recindex.NewDirectives(env.IndexDB, h.RepoID.String())
	storetest.NoErr(t, err, "NewDirectives")
	got, _, err := dirs.DirectivesOfDoc(t.Context(), docs[0].Content, docs[0].UID, store.Page{})
	storetest.NoErr(t, err, "DirectivesOfDoc")
	if len(got) != 1 || got[0].Origin != instructions.OriginAgent || got[0].Key != instructions.DirectiveKey(docs[0].UID.String(), "Always use pnpm.") {
		t.Fatalf("CLAUDE.md directives = %+v", got)
	}
	api, _, _ := dirs.DirectivesOfDoc(t.Context(), docs[1].Content, docs[1].UID, store.Page{})
	if len(api) != 1 || api[0].Origin != instructions.OriginUnknown {
		t.Fatalf("an uncommitted line has unknown origin: %+v", api)
	}

	stacks, _, err := dirs.Stacks(t.Context(), h.Key, "", "", store.Page{})
	storetest.NoErr(t, err, "Stacks")
	byKey := map[string]store.StackRecord{}
	for _, s := range stacks {
		byKey[s.Agent+"|"+s.Directory] = s
	}
	if s := byKey["claude-code|"]; len(s.Entries) != 1 || s.Entries[0].Path != "CLAUDE.md" {
		t.Fatalf("claude root stack = %+v", s)
	}
	if s := byKey["claude-code|api"]; len(s.Entries) != 2 || s.Entries[1].Path != "api/CLAUDE.md" || s.TokensEst == 0 {
		t.Fatalf("claude api stack = %+v", s)
	}
	if s := byKey["codex|"]; len(s.Entries) != 1 || s.Entries[0].Path != "AGENTS.md" {
		t.Fatalf("codex stack = %+v", s)
	}

	edges, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{}, store.Page{})
	storetest.NoErr(t, err, "Edges")
	n := 0
	for _, e := range edges {
		if e.Rule == instructions.RuleStack.String() && e.Edge.Type == engine.EdgeInstructs {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("want 3 INSTRUCTS edges, got %d", n)
	}
}

func ptr[T any](v T) *T { return &v }
