package derive_test

import (
	"errors"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/factcheck"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func factcheckEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "factcheck" {
			return e
		}
	}
	t.Fatal("the factcheck engine is not registered")
	return nil
}

func TestFactcheckFindings(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "CLAUDE.md", Intent: "agent_instructions", Body: "# C\n\nRun npm test.\n",
			Links: []derivetest.LinkSpec{{Kind: "command_mention", Target: ""}}},
		derivetest.DocSpec{Path: "SETUP.md", Intent: "guide_setup", Body: "# S\n\nInstall Node 18 first.\n"},
		derivetest.DocSpec{Path: "docs/arch.md", Intent: "architecture", Body: "# A\n\nNode 16.\n"},
	)
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.ReplaceFacts(h.Key, []store.FactRecord{
			{Key: "node.version", Value: "22", SourcePath: ".nvmrc", SourceLine: 1, RuleID: "nvmrc@1"},
			{Key: "package_manager", Value: "pnpm", SourcePath: "pnpm-lock.yaml", RuleID: "pm@1"},
		})
	}), "ReplaceFacts")
	h.SeedResolutions(docs[0].Content, store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkMissingCommand})
	e := factcheckEngineOf(t)
	spec := e.Spec()
	storetest.NoErr(t, e.Run(t.Context(), h.EnvFor(&spec)), "Run")
	var got []string
	for _, c := range h.Candidates() {
		got = append(got, string(c.Rule.Name())+" "+c.Subject.Path+" "+string(c.Severity))
		if len(c.Evidence) == 0 {
			t.Errorf("no evidence: %+v", c)
		}
	}
	slices.Sort(got)
	want := []string{
		"command_mismatch CLAUDE.md " + string(engine.High),
		"toolchain_mismatch SETUP.md " + string(engine.Medium),
	}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	_ = factcheck.RuleCommandMismatch
}

func seedFacts(t *testing.T, h *derivetest.Harness, facts ...store.FactRecord) {
	t.Helper()
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.ReplaceFacts(h.Key, facts)
	}), "ReplaceFacts")
}

func runFactcheck(t *testing.T, h *derivetest.Harness) []engine.Candidate {
	t.Helper()
	e := factcheckEngineOf(t)
	spec := e.Spec()
	storetest.NoErr(t, e.Run(t.Context(), h.EnvFor(&spec)), "Run")
	return h.Candidates()
}

var nvmrcFact = store.FactRecord{Key: "node.version", Value: "22", SourcePath: ".nvmrc", SourceLine: 1, RuleID: "nvmrc@1"}

func TestFactcheckEvidenceAndSeverity(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "CLAUDE.md", Intent: "agent_instructions", Body: "# C\n\nRun it.\n",
			Links: []derivetest.LinkSpec{{Kind: "command_mention", Target: "make lint"}}},
		derivetest.DocSpec{Path: "SETUP.md", Intent: "guide_setup", Body: "# S\n\nInstall Node 18 first.\n"},
	)
	seedFacts(t, h, nvmrcFact)
	h.SeedResolutions(docs[0].Content, store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkMissingCommand})
	cs := runFactcheck(t, h)
	if len(cs) != 2 {
		t.Fatalf("got %d candidates", len(cs))
	}
	by := map[string]engine.Candidate{}
	for _, c := range cs {
		by[c.Rule.String()] = c
	}
	cm, tm := by[factcheck.RuleCommandMismatch.String()], by[factcheck.RuleToolchainMismatch.String()]
	if cm.Severity != engine.High || cm.Subject.Path != "CLAUDE.md" || cm.Evidence[0].StartLine != 1 || cm.Evidence[0].ContentOID == "" {
		t.Errorf("command: %+v", cm)
	}
	if tm.Severity != engine.Medium || tm.Evidence[0].StartLine != 3 || tm.Evidence[1].Path != ".nvmrc" || tm.EvidenceKey != "Node:18" {
		t.Errorf("toolchain: %+v", tm)
	}
}

func TestFactcheckOnlyMissingCommandResolutionsCount(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "CLAUDE.md", Intent: "agent_instructions", Body: "# C\n\nRun it.\n",
		Links: []derivetest.LinkSpec{{Kind: "command_mention", Target: "make ok"}, {Kind: "command_mention", Target: "make bad"}}})
	h.SeedResolutions(docs[0].Content,
		store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkOK},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 1}, Status: store.LinkMissingCommand})
	cs := runFactcheck(t, h)
	if len(cs) != 1 || cs[0].Evidence[0].StartLine != 2 {
		t.Fatalf("got %+v", cs)
	}
}

func TestFactcheckNoFactsNoBytesRead(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "SETUP.md", Intent: "guide_setup", Body: "# S\n\nNode 18.\n"})
	if cs := runFactcheck(t, h); len(cs) != 0 {
		t.Fatalf("got %+v", cs)
	}
	if _, b := h.Extractor.Calls(); b != 0 {
		t.Errorf("read bytes of %d documents without any facts", b)
	}
}

func TestFactcheckOtherIntentsIgnored(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "docs/a.md", Intent: "architecture", Body: "# A\n\nNode 18.\n",
		Links: []derivetest.LinkSpec{{Kind: "command_mention", Target: "make x"}}})
	seedFacts(t, h, nvmrcFact)
	h.SeedResolutions(docs[0].Content, store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkMissingCommand})
	if cs := runFactcheck(t, h); len(cs) != 0 {
		t.Fatalf("got %+v", cs)
	}
}

func TestFactcheckDeterministic(t *testing.T) {
	var runs [2][]string
	for i := range runs {
		h := derivetest.New(t, derivetest.Options{})
		docs := h.Seed(
			derivetest.DocSpec{Path: "README.md", Intent: "readme", Body: "# R\n\nNode 16.\n"},
			derivetest.DocSpec{Path: "AGENTS.md", Intent: "agent_instructions", Body: "# A\n\nGo.\n",
				Links: []derivetest.LinkSpec{{Kind: "command_mention", Target: "make lint"}}},
		)
		seedFacts(t, h, nvmrcFact)
		h.SeedResolutions(docs[1].Content, store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkMissingCommand})
		for _, c := range runFactcheck(t, h) {
			runs[i] = append(runs[i], c.Rule.String()+"|"+c.Subject.Path+"|"+c.EvidenceKey)
		}
	}
	if len(runs[0]) != 2 || !slices.Equal(runs[0], runs[1]) {
		t.Errorf("runs differ or wrong: %v vs %v", runs[0], runs[1])
	}
}

func TestFactcheckNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	e := factcheckEngineOf(t)
	spec := e.Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := e.Run(t.Context(), env); !errors.Is(err, derive.ErrInput) {
		t.Errorf("Run without L2 = %v, want ErrInput", err)
	}
}
