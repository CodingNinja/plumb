package derive_test

import (
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func judgedEngineByName(t *testing.T, name string) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == name {
			return e
		}
	}
	t.Fatalf("the %s engine is not registered", name)
	return nil
}

func TestJudgedSpecsValidate(t *testing.T) {
	j, f := judgedEngineByName(t, "judged").Spec(), judgedEngineByName(t, "lifecycle_final").Spec()
	specs := []engine.Spec{
		j, f, refsEngine(t).Spec(),
		writerOf("lifecycle", engine.L1, "snapshot_documents.lifecycle_base", "snapshot_documents.intent"),
		writerOf("freshness", engine.L2, "doc_scores.freshness_band"),
		writerOf("validity", engine.L2, "doc_scores.validity"),
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i := range order {
		pos[order[i].Name] = i
	}
	if pos["judged"] > pos["lifecycle_final"] || pos["freshness"] > pos["lifecycle_final"] || pos["validity"] > pos["lifecycle_final"] {
		t.Errorf("lifecycle_final must run after judged, freshness and validity: %v", pos)
	}
	if j.Layer != engine.L2 || f.Layer != engine.L2 {
		t.Errorf("layers %v %v", j.Layer, f.Layer)
	}
}

// judgedWorld seeds the documents of the lifecycle tests and returns the uid of each path.
type judgedWorld struct {
	h   *derivetest.Harness
	uid map[string]core.DocUID
}

func (w *judgedWorld) lifecycle(t *testing.T, path string) store.LifecycleL2 {
	t.Helper()
	l, ok, err := w.h.Scores.LifecycleL2(t.Context(), w.h.Key, w.uid[path])
	storetest.NoErr(t, err, "LifecycleL2")
	if !ok {
		t.Fatalf("%s: no lifecycle written", path)
	}
	return l
}

func (w *judgedWorld) runBoth(t *testing.T) {
	t.Helper()
	for _, name := range []string{"judged", "lifecycle_final"} {
		e := judgedEngineByName(t, name)
		spec := e.Spec()
		storetest.NoErr(t, e.Run(t.Context(), w.h.EnvFor(&spec)), name)
	}
}

func (w *judgedWorld) editDocs(t *testing.T, edit func(*store.DocumentRecord)) {
	t.Helper()
	recs, _, err := w.h.Documents.Documents(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Documents")
	for i := range recs {
		edit(&recs[i])
	}
	storetest.NoErr(t, w.h.Documents.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceDocuments(slices.Values(recs))
	}), "ReplaceDocuments")
}

// newJudgedWorld seeds commits (storetest.IdxCommit numbers other than 0 and 1) and then specs.
func newJudgedWorld(t *testing.T, rows *ledgerview.Rows, commits []int, specs ...derivetest.DocSpec) *judgedWorld {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{Ledger: rows})
	for _, n := range commits {
		c := storetest.IdxCommit(t, n, 0)
		h.SeedCommit(&c)
	}
	seeded := h.Seed(specs...)
	w := &judgedWorld{h: h, uid: map[string]core.DocUID{}}
	for _, d := range seeded {
		w.uid[d.Path.String()] = d.UID
	}
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.BeginL2(h.Key, h.AsOf, h.Ledger.Hash())
	}), "BeginL2")
	return w
}

func (w *judgedWorld) setScores(t *testing.T, band map[string]store.FreshnessBand, validity map[string]store.Validity) {
	t.Helper()
	storetest.NoErr(t, w.h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		var fs []store.FreshnessScore
		for p, b := range band {
			fs = append(fs, store.FreshnessScore{Doc: w.uid[p], BaselineKind: store.BaselineLastChange, Band: b, Explanation: "{}"})
		}
		var vs []store.ValidityScore
		for p, v := range validity {
			vs = append(vs, store.ValidityScore{Doc: w.uid[p], Validity: v, Explanation: "{}"})
		}
		if err := tx.SetFreshness(w.h.Key, slices.Values(fs)); err != nil {
			return err
		}
		return tx.SetValidity(w.h.Key, slices.Values(vs))
	}), "scores")
}

func (w *judgedWorld) linkFrom(t *testing.T, from, to string) {
	t.Helper()
	e := store.EdgeRecord{Rule: "links@1", Layer: engine.L1, Edge: engine.Edge{
		Src: engine.Node{Kind: engine.NodeDoc, ID: w.uid[from].String()}, Type: engine.EdgeReferences,
		Dst:  engine.Node{Kind: engine.NodeDoc, ID: w.uid[to].String()},
		Tier: engine.Direct, Confidence: 1,
	}}
	storetest.NoErr(t, w.h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(w.h.Key, refs.RuleLinks.String(), engine.L1, slices.Values([]store.EdgeRecord{e}))
	}), "edges")
}

// TestLifecycleFinalOrder runs both engines over documents that each reach one step of §10.7.
func TestLifecycleFinalOrder(t *testing.T) {
	// Document ids are not known before seeding, so the human overrides are set with a second world below; here
	// the override paths use the deterministic uid of commit 1.
	h0 := storetest.IdxOID(t, 1).String()
	uidOf := func(p string) string {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(t, err, "path")
		return core.CommittedDocUID(h0, rp).String()
	}
	rows := &ledgerview.Rows{DocOverrides: []ledgerview.DocOverride{
		{DocID: uidOf("docs/override.md"), Lifecycle: "archived", ActorKind: ledgerview.Human, ActorID: "me", At: 10},
		{DocID: uidOf("docs/superseded.md"), SupersededByDocID: uidOf("docs/plain.md"), ActorKind: ledgerview.Human, ActorID: "me", At: 10},
	}}
	w := newJudgedWorld(t, rows, nil,
		derivetest.DocSpec{Path: "docs/plain.md"},
		derivetest.DocSpec{Path: "docs/done.md", LifecycleBase: "completed"},
		derivetest.DocSpec{Path: "docs/stale.md"},
		derivetest.DocSpec{Path: "docs/drifted.md"},
		derivetest.DocSpec{Path: "docs/broken.md"},
		derivetest.DocSpec{Path: "docs/override.md"},
		derivetest.DocSpec{Path: "docs/superseded.md"},
		derivetest.DocSpec{Path: "docs/old-agent.md"},
		derivetest.DocSpec{Path: "docs/new-agent.md"},
		derivetest.DocSpec{Path: "docs/linked-agent.md"},
	)
	w.setScores(t,
		map[string]store.FreshnessBand{"docs/stale.md": store.BandStale, "docs/override.md": store.BandStale, "docs/plain.md": store.BandFresh},
		map[string]store.Validity{"docs/drifted.md": store.ValidityDrifted, "docs/broken.md": store.ValidityEvidenceBroken})
	w.editDocs(t, func(d *store.DocumentRecord) {
		switch d.OriginPath.String() {
		case "docs/old-agent.md":
			d.CreatedByAgent, d.Created = agentkind.ClaudeCode, w.h.AsOf.Add(-10*24*time.Hour)
		case "docs/new-agent.md", "docs/linked-agent.md":
			d.CreatedByAgent, d.Created = agentkind.ClaudeCode, w.h.AsOf.Add(-2*24*time.Hour)
		}
	})
	w.linkFrom(t, "docs/plain.md", "docs/linked-agent.md")
	w.runBoth(t)

	for _, c := range []struct {
		path, judged, final, basis string
	}{
		{"docs/plain.md", "active", "active", "active"},
		{"docs/done.md", "completed", "completed", "lifecycle_base"},
		{"docs/stale.md", "active", "needs_review", "stale"},
		{"docs/drifted.md", "active", "needs_review", "drifted"},
		{"docs/broken.md", "active", "needs_review", "evidence_broken"},
		{"docs/override.md", "archived", "archived", "override"},
		{"docs/superseded.md", "superseded", "superseded", "override"},
		{"docs/old-agent.md", "active", "active", "active"},
		{"docs/new-agent.md", "active", "draft", "agent_draft"},
		{"docs/linked-agent.md", "active", "active", "active"},
	} {
		l := w.lifecycle(t, c.path)
		if l.Judged != c.judged || string(l.Final) != c.final || l.FinalBasis != c.basis {
			t.Errorf("%s: judged %q final %q basis %q, want %q %q %q", c.path, l.Judged, l.Final, l.FinalBasis, c.judged, c.final, c.basis)
		}
		if l.IsSessionArtifact {
			t.Errorf("%s: a session artifact without a session", c.path)
		}
	}
}

// TestLifecycleFinalHumanCommitEndsDraft: a person's commit after an agent created the document ends the draft; an
// agent's commit does not.
func TestLifecycleFinalHumanCommitEndsDraft(t *testing.T) {
	w := newJudgedWorld(t, nil, []int{3, 4, 6},
		derivetest.DocSpec{Path: "docs/touched.md", Commit: 3}, // commit 3 carries agent trailers (storetest.IdxCommit)
		derivetest.DocSpec{Path: "docs/agent-only.md", Commit: 3},
	)
	w.editDocs(t, func(d *store.DocumentRecord) { d.CreatedByAgent = agentkind.ClaudeCode })
	rev := func(path string, commit int) store.RevisionRecord {
		p, err := core.ParseRepoPath(path)
		storetest.NoErr(t, err, "path")
		return store.RevisionRecord{Doc: w.uid[path], Commit: storetest.IdxOID(t, commit), Path: p, Change: store.RevisionModified}
	}
	storetest.NoErr(t, w.h.Documents.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.PutRevisions(slices.Values([]store.RevisionRecord{rev("docs/touched.md", 4), rev("docs/agent-only.md", 6)}))
	}), "PutRevisions")
	w.runBoth(t)
	if l := w.lifecycle(t, "docs/touched.md"); l.Final != store.FinalActive {
		t.Errorf("touched by a person: final %q, want active", l.Final)
	}
	if l := w.lifecycle(t, "docs/agent-only.md"); l.Final != store.FinalDraft || l.FinalBasis != "agent_draft" {
		t.Errorf("touched by an agent: final %q basis %q, want draft", l.Final, l.FinalBasis)
	}
}

// TestSessionArtifactsAgentBurst: the five documents of the agentBurst scenario (a burst of root-level summaries
// and analyses) are session artifacts; a linked one and a README created in the same burst are not.
func TestSessionArtifactsAgentBurst(t *testing.T) {
	names := []string{"SESSION_SUMMARY_1.md", "SESSION_SUMMARY_2.md", "SESSION_SUMMARY_3.md", "AUTH_ANALYSIS.md", "API_NOTES.md"}
	specs := make([]derivetest.DocSpec, 0, len(names)+3)
	for _, n := range names {
		specs = append(specs, derivetest.DocSpec{Path: n, Commit: 3})
	}
	specs = append(specs,
		derivetest.DocSpec{Path: "LINKED_SUMMARY.md", Commit: 3},
		derivetest.DocSpec{Path: "README.md", Commit: 3, Intent: "readme"},
		derivetest.DocSpec{Path: "docs/deep/OTHER_NOTES.md", Commit: 3},
	)
	w := newJudgedWorld(t, nil, []int{3}, specs...)
	var members []store.BurstMember
	for _, d := range w.h.DocUIDs() {
		members = append(members, store.BurstMember{Doc: d, Commit: storetest.IdxOID(t, 3)})
	}
	storetest.NoErr(t, w.h.Documents.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceBursts([]store.BurstRecord{{
			Started: storetest.Epoch, Ended: storetest.Epoch.Add(10 * time.Minute), AgentKind: agentkind.ClaudeCode,
			Branch: "main", Members: members,
		}})
	}), "ReplaceBursts")
	w.linkFrom(t, "README.md", "LINKED_SUMMARY.md")
	w.runBoth(t)
	for _, n := range names {
		if !w.lifecycle(t, n).IsSessionArtifact {
			t.Errorf("%s is not a session artifact", n)
		}
	}
	for _, n := range []string{"LINKED_SUMMARY.md", "README.md", "docs/deep/OTHER_NOTES.md"} {
		if w.lifecycle(t, n).IsSessionArtifact {
			t.Errorf("%s is a session artifact", n)
		}
	}
}

// TestSessionArtifactsFromLedgerWindows: a document created inside an agent_sessions window is attributed to the
// session even when no burst holds it, and one created outside every window is not.
func TestSessionArtifactsFromLedgerWindows(t *testing.T) {
	start := storetest.Epoch.UnixMilli()
	rows := &ledgerview.Rows{AgentSessions: []ledgerview.AgentSession{
		{ID: "s1", Agent: "claude-code", Detection: "hooked", Confidence: 1, StartedAt: start + 2000, EndedAt: start + 20_000},
		{ID: "s2", Agent: "codex", Detection: "inferred", Confidence: 0.5, StartedAt: start + 100_000}, // still running
	}}
	w := newJudgedWorld(t, rows, []int{5, 6, 7, 50, 200},
		derivetest.DocSpec{Path: "IN_WINDOW_NOTES.md", Commit: 5},
		derivetest.DocSpec{Path: "BETWEEN_NOTES.md", Commit: 50},
		derivetest.DocSpec{Path: "OPEN_SESSION_NOTES.md", Commit: 200},
		derivetest.DocSpec{Path: "BEFORE_NOTES.md", Commit: 0},
		derivetest.DocSpec{Path: "scratch/idea.md", Commit: 6, Intent: "investigation"},
		derivetest.DocSpec{Path: "docs/in-window.md", Commit: 7, Intent: "guide_setup"},
	)
	w.runBoth(t)
	want := map[string]bool{
		"IN_WINDOW_NOTES.md": true, "BETWEEN_NOTES.md": false, "OPEN_SESSION_NOTES.md": true, "BEFORE_NOTES.md": false,
		"scratch/idea.md": true, "docs/in-window.md": false,
	}
	for p, v := range want {
		if got := w.lifecycle(t, p).IsSessionArtifact; got != v {
			t.Errorf("%s: is_session_artifact %v, want %v", p, got, v)
		}
	}
	// An agent window also makes its documents agent-created: a recent one with no inbound link is a draft.
	if l := w.lifecycle(t, "IN_WINDOW_NOTES.md"); l.Final != store.FinalDraft {
		t.Errorf("IN_WINDOW_NOTES.md final %q, want draft", l.Final)
	}
}
