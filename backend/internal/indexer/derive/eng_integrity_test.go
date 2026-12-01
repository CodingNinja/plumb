package derive_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func integrityEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "integrity" {
			return e
		}
	}
	t.Fatal("the integrity engine is not registered")
	return nil
}

func TestIntegritySpecValidates(t *testing.T) {
	spec := integrityEngineOf(t).Spec()
	specs := []engine.Spec{
		spec,
		// The writer of the label the severity rule reads, which lands in m4-25.
		writerOf("authority", engine.L2, "snapshot_documents.authority_label"),
		// The writer of the intent, which lands in m4-17.
		writerOf("intent", engine.L1, "snapshot_documents.intent"),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if spec.Layer != engine.L2 || len(spec.Rules) != 5 {
		t.Errorf("spec = %+v", spec)
	}
	if _, err := engine.NewRuleSet(integrity.Rules()); err != nil {
		t.Errorf("rules: %v", err)
	}
	for _, r := range spec.Rules {
		if !slices.Contains(spec.Writes, engine.CandidatesColumn(r)) {
			t.Errorf("%s: no candidates column in Writes", r)
		}
	}
}

// integrityFixture seeds:
//
//	docs/flashing.md (guide_setup): can-gatewy.md (missing_file), can-gateway.md#sampling-rte (missing_anchor),
//	                          Dashboard.md (case_mismatch), old.md (renamed to new.md), can-gateway.md (ok)
//	docs/can-gateway.md, docs/dashboard.md, docs/new.md, docs/arch.md (architecture), docs/notes.md (guide_setup),
//	docs/truth.md (guide_setup, source_of_truth), CLAUDE.md (agent_instructions)
func integrityFixture(t *testing.T) (*derivetest.Harness, map[string]derivetest.SeededDoc) {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	mention := func(target string) []derivetest.LinkSpec {
		return []derivetest.LinkSpec{{Target: target, Kind: "path_mention"}}
	}
	list := h.Seed(
		derivetest.DocSpec{Path: "docs/flashing.md", Intent: "guide_setup", Links: []derivetest.LinkSpec{
			{Target: "can-gatewy.md"},
			{Target: "can-gateway.md", Anchor: "sampling-rte"},
			{Target: "Dashboard.md"},
			{Target: "old.md"},
			{Target: "can-gateway.md"},
		}},
		derivetest.DocSpec{Path: "docs/can-gateway.md", Sections: []derivetest.SectionSpec{{Heading: "Sampling rate", Level: 2}}},
		derivetest.DocSpec{Path: "docs/dashboard.md"},
		derivetest.DocSpec{Path: "docs/new.md"},
		derivetest.DocSpec{Path: "docs/arch.md", Intent: "architecture", Links: mention("docs/gone-a.md")},
		derivetest.DocSpec{Path: "docs/notes.md", Intent: "guide_setup", Links: append(mention("docs/gone-b.md"), mention("docs/never.md")...)},
		derivetest.DocSpec{Path: "docs/truth.md", Intent: "guide_setup", Links: mention("docs/gone-c.md")},
		derivetest.DocSpec{Path: "CLAUDE.md", Intent: "agent_instructions", Links: []derivetest.LinkSpec{{Target: "nope.md"}}},
	)
	docs := map[string]derivetest.SeededDoc{}
	var files []store.SnapshotFile
	for _, d := range list {
		docs[d.Path.String()] = d
		files = append(files, store.SnapshotFile{Path: d.Path, Content: d.Content, Status: store.FileClean, Kind: store.FileKnowledge, Availability: repo.Present})
	}
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(h.Key, slices.Values(files))
	}), "PutSnapshotFiles")
	path := func(p string) core.RepoPath {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(t, err, "RepoPath")
		return rp
	}
	res := func(i int, status store.LinkStatus, file string) store.LinkResolution {
		return store.LinkResolution{Link: store.LinkKey{Ordinal: i}, Status: status, TargetFile: path(file)}
	}
	gw := docs["docs/can-gateway.md"]
	anchor := res(1, store.LinkMissingAnchor, "docs/can-gateway.md")
	anchor.TargetDoc = gw.UID
	renamed := res(3, store.LinkMissingFile, "docs/old.md")
	renamed.RenamedTo = path("docs/new.md")
	ok := res(4, store.LinkOK, "docs/can-gateway.md")
	ok.TargetDoc = gw.UID
	h.SeedResolutions(docs["docs/flashing.md"].Content,
		res(0, store.LinkMissingFile, "docs/can-gatewy.md"), anchor, res(2, store.LinkCaseMismatch, "docs/dashboard.md"), renamed, ok)
	// History: the tip commit deleted the three gone-*.md files; docs/never.md (mentioned in notes.md) never existed.
	tip := storetest.IdxCommit(t, 1, 0)
	for _, p := range []string{"docs/gone-a.md", "docs/gone-b.md", "docs/gone-c.md"} {
		tip.Files = append(tip.Files, store.CommitFile{
			Kind:   store.FileKnowledge,
			Status: repo.Deleted,
			Path:   path(p),
		})
	}
	h.SeedCommit(&tip)
	for _, n := range []string{"arch", "notes", "truth"} {
		gone := map[string]string{"arch": "a", "notes": "b", "truth": "c"}[n]
		rs := []store.LinkResolution{res(0, store.LinkMissingFile, "docs/gone-"+gone+".md")}
		if n == "notes" {
			rs = append(rs, res(1, store.LinkMissingFile, "docs/never.md"))
		}
		h.SeedResolutions(docs["docs/"+n+".md"].Content, rs...)
	}
	h.SeedResolutions(docs["CLAUDE.md"].Content, res(0, store.LinkMissingFile, "nope.md"))
	return h, docs
}

func runIntegrity(t *testing.T, h *derivetest.Harness, labels map[core.DocUID]store.AuthorityLabelKind) []engine.Candidate {
	t.Helper()
	spec := integrityEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	if len(labels) > 0 {
		storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
			if err := tx.BeginL2(h.Key, h.AsOf, h.Ledger.Hash()); err != nil {
				return err
			}
			var ls []store.AuthorityLabel
			for d, l := range labels {
				ls = append(ls, store.AuthorityLabel{Doc: d, Label: l})
			}
			return tx.SetAuthorityLabels(h.Key, slices.Values(ls))
		}), "labels")
	}
	storetest.NoErr(t, integrityEngineOf(t).Run(t.Context(), env), "Run")
	return h.Candidates()
}

func TestIntegrityFindings(t *testing.T) {
	h, docs := integrityFixture(t)
	got := runIntegrity(t, h, map[core.DocUID]store.AuthorityLabelKind{docs["docs/truth.md"].UID: store.LabelSourceOfTruth})
	type row struct {
		rule, path string
		line       int
		sev        engine.Severity
		suggestion string
	}
	var rows []row
	for i := range got {
		c := &got[i]
		rows = append(rows, row{c.Rule.String(), c.Subject.Path, c.Subject.Line, c.Severity, c.Explanation.Suggestion})
		if c.Subject.ID != docs[c.Subject.Path].UID.String() || c.SubjectKey != c.Subject.ID || c.Basis != engine.Observed {
			t.Errorf("candidate %+v", c)
		}
	}
	want := []row{
		{"integrity.broken_link@1", "docs/flashing.md", 1, engine.Medium, "docs/can-gateway.md"},
		{"integrity.broken_anchor@1", "docs/flashing.md", 2, engine.Low, "docs/can-gateway.md#sampling-rate"},
		{"integrity.case_mismatch@1", "docs/flashing.md", 3, engine.Medium, "docs/dashboard.md"},
		{"integrity.link_to_renamed@1", "docs/flashing.md", 4, engine.Medium, "docs/new.md"},
		{"integrity.missing_reference@1", "docs/arch.md", 1, engine.High, ""},
		{"integrity.missing_reference@1", "docs/notes.md", 1, engine.Medium, ""},
		{"integrity.missing_reference@1", "docs/truth.md", 1, engine.High, ""},
	}
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.path+a.rule, b.path+b.rule) })
	slices.SortFunc(want, func(a, b row) int { return strings.Compare(a.path+a.rule, b.path+b.rule) })
	if !slices.Equal(rows, want) {
		t.Errorf("rows\n got  %+v\n want %+v", rows, want)
	}
	tipOID := storetest.IdxOID(t, 1).String()[:7]
	for i := range got {
		if c := &got[i]; c.Rule == integrity.RuleMissingReference && !strings.Contains(c.FixPrompt, "which was deleted in "+tipOID) {
			t.Errorf("%s: fix prompt %q does not name the deleting commit %s", c.Subject.Path, c.FixPrompt, tipOID)
		}
		if got[i].Subject.Path == "CLAUDE.md" {
			t.Errorf("agent instructions must be skipped: %+v", got[i])
		}
	}
}

func TestIntegrityWithoutLabelsFollowsIntent(t *testing.T) {
	h, _ := integrityFixture(t)
	for _, c := range runIntegrity(t, h, nil) {
		if c.Subject.Path == "docs/truth.md" && c.Severity != engine.Medium {
			t.Errorf("no label: %s", c.Severity)
		}
	}
}

func TestIntegrityRefusesTheL1Pass(t *testing.T) {
	h, _ := integrityFixture(t)
	spec := integrityEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := integrityEngineOf(t).Run(t.Context(), env); err == nil {
		t.Error("an L1 env was accepted")
	}
}
