package derive_test

import (
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/instructions"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func runInstr(t *testing.T, blamer fakeBlamer) (store.DirectiveRecord, store.DirectiveRecord, int) {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"CLAUDE.md": instrOutput("**", 1, "Always use pnpm."),
		"AGENTS.md": instrOutput("**", 1, "Run make test."),
	}})
	for _, n := range []int{2, 3} {
		c := storetest.IdxCommit(t, n, 0)
		h.SeedCommit(&c)
	}
	docs := h.Seed(
		derivetest.DocSpec{Path: "CLAUDE.md", Body: "Always use pnpm.\n"},
		derivetest.DocSpec{Path: "AGENTS.md", Body: "Run make test.\n"},
	)
	eng := instructionsEngineUnderTest(t)
	env := h.EnvFor(ptr(eng.Spec()))
	if blamer != nil {
		env.Blamer = blamer
	}
	if err := eng.Run(t.Context(), env); err != nil {
		t.Fatalf("Run: %v", err)
	}
	dirs, err := recindex.NewDirectives(env.IndexDB, h.RepoID.String())
	storetest.NoErr(t, err, "NewDirectives")
	a, _, _ := dirs.DirectivesOfDoc(t.Context(), docs[0].Content, docs[0].UID, store.Page{})
	b, _, _ := dirs.DirectivesOfDoc(t.Context(), docs[1].Content, docs[1].UID, store.Page{})
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("directives: %d %d", len(a), len(b))
	}
	stacks, _, err := dirs.Stacks(t.Context(), h.Key, "", "", store.Page{})
	storetest.NoErr(t, err, "Stacks")
	// run again: recomputation of stacks must not duplicate rows
	if err := eng.Run(t.Context(), env); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	again, _, _ := dirs.Stacks(t.Context(), h.Key, "", "", store.Page{})
	if len(again) != len(stacks) {
		t.Fatalf("stacks after rerun %d, before %d", len(again), len(stacks))
	}
	return a[0], b[0], len(stacks)
}

func TestInstructionsNilBlamerIsUnknown(t *testing.T) {
	a, b, n := runInstr(t, nil)
	if a.Origin != instructions.OriginUnknown || b.Origin != instructions.OriginUnknown {
		t.Fatalf("no Blamer must give unknown: %q %q", a.Origin, b.Origin)
	}
	if !a.OriginCommit.IsZero() {
		t.Fatalf("unknown origin has no commit: %v", a.OriginCommit)
	}
	if n == 0 {
		t.Fatal("stacks are written without a Blamer")
	}
}

func TestInstructionsHumanAndAgentOriginWithCommitAndTime(t *testing.T) {
	a, b, _ := runInstr(t, fakeBlamer{
		"CLAUDE.md": {1: storetest.IdxOID(t, 2)}, // commit 2: no agent kind, no trailers
		"AGENTS.md": {1: storetest.IdxOID(t, 3)}, // commit 3: agent kind + Co-Authored-By
	})
	if a.Origin != instructions.OriginHuman || a.OriginCommit != storetest.IdxOID(t, 2) || !a.OriginTime.Equal(storetest.Epoch.Add(2e9)) {
		t.Fatalf("human origin: %+v", a)
	}
	if b.Origin != instructions.OriginAgent || b.OriginCommit != storetest.IdxOID(t, 3) {
		t.Fatalf("agent origin: %+v", b)
	}
}

func TestInstructionsBlamedCommitNotInStoreIsUnknown(t *testing.T) {
	a, _, _ := runInstr(t, fakeBlamer{"CLAUDE.md": {1: storetest.IdxOID(t, 99)}})
	if a.Origin != instructions.OriginUnknown {
		t.Fatalf("blamed commit not in the store (partial clone): %q", a.Origin)
	}
}
