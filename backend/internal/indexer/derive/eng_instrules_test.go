package derive_test

import (
	"slices"
	"testing"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instrules"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func instrulesEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "instrules" {
			return e
		}
	}
	t.Fatal("the instrules engine is not registered")
	return nil
}

func TestInstrulesSpecValidates(t *testing.T) {
	spec := instrulesEngineOf(t).Spec()
	specs := []engine.Spec{
		spec, refsEngine(t).Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent", "snapshot_documents.lifecycle_base"),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if spec.Layer != engine.L2 || len(spec.Rules) != 8 || spec.Version != 4 {
		t.Errorf("spec = %+v", spec)
	}
	for _, r := range spec.Rules {
		if !slices.Contains(spec.Writes, engine.CandidatesColumn(r)) {
			t.Errorf("%s: no candidates column in Writes", r)
		}
	}
}

func instrDirective(line int, text string, m doc.Modality, abs bool, toks ...doc.SubjectToken) doc.Directive {
	return doc.Directive{Text: text, NormalisedText: text, Modality: m, SubjectTokens: toks, IsAbsolute: abs,
		Range: doc.SourceRange{StartLine: line, EndLine: line}}
}

// TestInstrulesFindings seeds a CLAUDE.md with a dead reference (a file commit 2 deleted), a planned file history
// never saw, an unscoped absolute rule and a Combine ban, a cursor rule asking for Combine, and an ADR that accepted
// Postgres after CLAUDE.md said SQLite.
func TestInstrulesFindings(t *testing.T) {
	cl, cur, adr := "CLAUDE.md", ".cursor/rules/architecture.mdc", "docs/adr/0012-postgres.md"
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		cl: {Directives: []doc.Directive{
			instrDirective(36, "Never add database migrations without asking first", doc.ModalityMustNot, true),
			instrDirective(20, "Use Observation; Combine is banned", doc.ModalityMustNot, false,
				doc.SubjectToken{Kind: doc.SubjectFramework, Value: "Observation"}, doc.SubjectToken{Kind: doc.SubjectFramework, Value: "Combine"}),
			instrDirective(32, "SQLite only", doc.ModalityMust, false, doc.SubjectToken{Kind: doc.SubjectFramework, Value: "SQLite"}),
		}},
		cur: {Directives: []doc.Directive{
			instrDirective(9, "Use Combine for state", doc.ModalityMust, false, doc.SubjectToken{Kind: doc.SubjectFramework, Value: "Combine"}),
		}},
		adr: {Decisions: []adapter.DecisionRecord{{
			Key: "adr:0012", Title: "Use Postgres", Status: adapter.DecisionAccepted, SourceKind: adapter.DecisionFromADR,
			DecidedAt: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
			Options: []adapter.DecisionOption{{Title: "Postgres", Outcome: adapter.OptionChosen,
				SubjectTokens: []doc.SubjectToken{{Kind: doc.SubjectFramework, Value: "Postgres"}}}},
		}}},
	}})
	docs := h.Seed(
		derivetest.DocSpec{
			Path: cl, Intent: "agent_instructions", Body: "# Rules\n\nSee `src/legacy/auth.ts`.\nPut the unit checks in `core/units.py`.\n",
			Links: []derivetest.LinkSpec{{Target: "/src/legacy/auth.ts"}, {Target: "core/units.py", Kind: "path_mention"}},
		},
		derivetest.DocSpec{Path: cur, Intent: "agent_instructions"},
		derivetest.DocSpec{Path: adr, Intent: "decision"},
	)
	h.SeedResolutions(docs[0].Content, store.LinkResolution{
		Link: store.LinkKey{ContentOID: docs[0].Content, Ordinal: 0}, Status: store.LinkMissingFile, TargetFile: repoPath(t, "src/legacy/auth.ts"),
	}, store.LinkResolution{
		Link: store.LinkKey{ContentOID: docs[0].Content, Ordinal: 1}, Status: store.LinkMissingFile, TargetFile: repoPath(t, "core/units.py"),
	})
	// History: commit 2 (the tip) deleted src/legacy/auth.ts; core/units.py was never in the repository.
	c2 := storetest.IdxCommit(t, 2, 0)
	c2.Files = []store.CommitFile{{FileChange: repo.FileChange{Status: repo.Deleted, Path: repoPath(t, "src/legacy/auth.ts"), OldBlob: contentOID(t, 9)}, Kind: store.FileSource}}
	h.SeedCommit(&c2)
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertSnapshot(store.Snapshot{Key: h.Key, Tip: storetest.IdxOID(t, 2), Default: true, State: store.SnapshotReady, Generation: 2, IndexedAt: storetest.Epoch})
	}), "snapshot")
	spec := instrulesEngineOf(t).Spec()
	storetest.NoErr(t, instrulesEngineOf(t).Run(t.Context(), h.EnvFor(&spec)), "Run")
	var got []string
	for _, c := range h.Candidates() {
		got = append(got, c.Rule.String()+" "+c.Subject.Path)
	}
	slices.Sort(got)
	for _, want := range []string{
		"instructions.absolute_unscoped@1 CLAUDE.md",
		"instructions.conflict@1 .cursor/rules/architecture.mdc",
		"instructions.dead_reference@2 CLAUDE.md",
		"instructions.not_built_yet@1 CLAUDE.md",
		"instructions.stale_vs_decision@1 CLAUDE.md",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	for _, c := range h.Candidates() {
		switch c.Rule {
		case instrules.RuleDeadReference:
			if c.EvidenceKey != "src/legacy/auth.ts" {
				t.Errorf("dead reference to %s; only the deleted file is gone", c.EvidenceKey)
			}
		case instrules.RuleNotBuiltYet:
			if c.Title != "CLAUDE.md names a file that is not in the repository yet: core/units.py" {
				t.Errorf("not built title %q", c.Title)
			}
		}
	}
}

func TestInstrulesNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	spec := instrulesEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := instrulesEngineOf(t).Run(t.Context(), env); err == nil {
		t.Error("an L1 env must be refused")
	}
}
