package derive_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/topics"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func TestTopicsSpecValidates(t *testing.T) {
	spec := namedEngine(t, "topics").Spec()
	if spec.Layer != engine.L2 || !slices.Equal(spec.Rules, []engine.RuleID{topics.RuleCompeting}) {
		t.Fatalf("spec = %+v", spec)
	}
	specs := []engine.Spec{
		spec, namedEngine(t, "dups").Spec(), namedEngine(t, "families").Spec(), namedEngine(t, "authority").Spec(),
		refsEngine(t).Spec(), namedEngine(t, "subsystems").Spec(), namedEngine(t, "subsystem_coverage").Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent", "snapshot_documents.stance", "snapshot_documents.lifecycle_base"),
		writerOf("validity", engine.L2, "doc_scores.validity"),
		writerOf("freshness_scores", engine.L2, "doc_scores.freshness", "doc_scores.freshness_band"),
		// lifecycle_final is written by the judged engine (m4-26).
		writerOf("judged", engine.L2, "snapshot_documents.lifecycle_final"),
	}
	ordered, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i, s := range ordered {
		pos[s.Name] = i
	}
	if pos["authority"] > pos["topics"] || pos["judged"] > pos["topics"] || pos["families"] > pos["topics"] || pos["dups"] > pos["topics"] {
		t.Errorf("run order = %v", pos)
	}
}

func dupEdge(rule engine.RuleID, src, dst derivetest.SeededDoc, detail any) store.EdgeRecord {
	raw, err := json.Marshal(detail, json.Deterministic(true))
	if err != nil {
		panic(err)
	}
	return store.EdgeRecord{Rule: rule.String(), Layer: engine.L1, Edge: engine.Edge{
		Src: engine.Node{Kind: engine.NodeDoc, ID: src.UID.String()}, Type: engine.EdgeDuplicates,
		Dst:  engine.Node{Kind: engine.NodeDoc, ID: dst.UID.String()},
		Tier: engine.Structural, Confidence: 0.8,
		Evidence: &engine.Evidence{Kind: engine.EvidenceLiteralMatch, Path: src.Path.String(), ContentOID: src.Content.String(), Excerpt: "x", Detail: jsontext.Value(raw)},
	}}
}

func putEdges(t *testing.T, h *derivetest.Harness, rule engine.RuleID, edges ...store.EdgeRecord) {
	t.Helper()
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, rule.String(), engine.L1, slices.Values(edges))
	}), "edges "+rule.String())
}

type topicsWorld struct {
	h  *derivetest.Harness
	by map[string]derivetest.SeededDoc
}

// topicsFixture seeds the architectureFamily (four documents, v2 the newest and best), a contested pair of guides, an
// exact-duplicate pair, a "substantial" overlap that must not cluster, and a superseded document, then runs topics.
func topicsFixture(t *testing.T) topicsWorld {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{AsOf: storetest.Epoch.AddDate(0, 1, 0), Ledger: &ledgerview.Rows{}})
	later := storetest.IdxCommit(t, 3, 0)
	h.SeedCommit(&later)
	doc := func(path, intent string, commit int) derivetest.DocSpec {
		return derivetest.DocSpec{Path: path, Intent: intent, Stance: "current", LifecycleBase: "active", Commit: commit}
	}
	seeded := h.Seed(
		doc("docs/architecture.md", "architecture", 1), doc("docs/architecture-new.md", "architecture", 1),
		doc("docs/architecture-final.md", "architecture", 1), doc("docs/architecture-final-v2.md", "architecture", 3),
		doc("docs/setup.md", "guide_setup", 1), doc("README.md", "readme", 1),
		doc("docs/copy-a.md", "guide_setup", 1), doc("docs/copy-b.md", "guide_setup", 1),
		doc("docs/overlap-a.md", "guide_setup", 1), doc("docs/overlap-b.md", "guide_setup", 1),
		doc("docs/oldplan.md", "design_proposal", 1),
	)
	w := topicsWorld{h: h, by: map[string]derivetest.SeededDoc{}}
	for _, d := range seeded {
		w.by[d.Path.String()] = d
	}
	b := w.by
	fam := func(src string) store.EdgeRecord {
		return dupEdge(families.RuleVersion, b[src], b["docs/architecture-final-v2.md"], families.Detail{
			ClusterKind: families.KindVersionFamily, Winner: b["docs/architecture-final-v2.md"].UID.String(), Role: families.RoleSuperseded,
		})
	}
	putEdges(t, h, families.RuleVersion, fam("docs/architecture.md"), fam("docs/architecture-new.md"), fam("docs/architecture-final.md"))
	putEdges(t, h, families.RuleSameTopic, dupEdge(families.RuleSameTopic, b["docs/setup.md"], b["README.md"],
		families.Detail{ClusterKind: families.KindSameTopic, RefJaccard: 0.7, HeadingCosine: 0.6}))
	putEdges(t, h, dups.EdgeExact, dupEdge(dups.EdgeExact, b["docs/copy-b.md"], b["docs/copy-a.md"], dups.Detail{Class: dups.ClassNear, Jaccard: 1, Containment: 1}))
	putEdges(t, h, dups.EdgeNear, dupEdge(dups.EdgeNear, b["docs/overlap-b.md"], b["docs/overlap-a.md"], dups.Detail{Class: dups.ClassSubstantial, Jaccard: 0.6, Containment: 0.6}))

	auth := map[string]int{
		"docs/architecture-final-v2.md": 90, "docs/architecture-final.md": 60, "docs/architecture-new.md": 40, "docs/architecture.md": 30,
		"docs/setup.md": 70, "README.md": 62, "docs/copy-a.md": 80, "docs/copy-b.md": 55,
		"docs/overlap-a.md": 50, "docs/overlap-b.md": 50, "docs/oldplan.md": 50,
	}
	var as []store.AuthorityScore
	for p, a := range auth {
		as = append(as, store.AuthorityScore{Doc: b[p].UID, Authority: a, Explanation: `{}`})
	}
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		if err := tx.BeginL2(h.Key, h.AsOf, h.Ledger.Hash()); err != nil {
			return err
		}
		if err := tx.SetAuthority(h.Key, slices.Values(as)); err != nil {
			return err
		}
		return tx.SetLifecycleL2(h.Key, slices.Values([]store.LifecycleL2{
			{Doc: b["docs/oldplan.md"].UID, Judged: "superseded", Final: store.FinalSuperseded, FinalBasis: "judged"},
			{Doc: b["docs/copy-a.md"].UID, Judged: "active", Final: store.FinalActive, FinalBasis: "base"},
		}))
	}), "scores")
	runNamed(t, h, "topics")
	return w
}

func (w topicsWorld) clusters(t *testing.T) map[string]store.TopicCluster {
	t.Helper()
	cs, _, err := w.h.Scores.TopicClusters(t.Context(), w.h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "TopicClusters")
	out := map[string]store.TopicCluster{}
	for i := range cs {
		for p, d := range w.by {
			if d.UID == cs[i].Members[0].Doc || slices.ContainsFunc(cs[i].Members, func(m store.ClusterMember) bool { return m.Doc == d.UID }) {
				out[p] = cs[i]
			}
		}
	}
	return out
}

func TestTopicsArchitectureFamily(t *testing.T) {
	w := topicsFixture(t)
	c, ok := w.clusters(t)["docs/architecture.md"]
	if !ok {
		t.Fatal("no architecture cluster")
	}
	if c.Kind != store.ClusterVersionFamily || len(c.Members) != 4 || c.Canonical != w.by["docs/architecture-final-v2.md"].UID || c.IsContested {
		t.Fatalf("cluster = %+v", c)
	}
	if c.AuthorityGap == nil || *c.AuthorityGap != 30 {
		t.Fatalf("gap = %v", c.AuthorityGap)
	}
	role := map[core.DocUID]store.ClusterRole{}
	for _, m := range c.Members {
		role[m.Doc] = m.Role
	}
	if role[w.by["docs/architecture-final-v2.md"].UID] != store.RoleCanonical {
		t.Errorf("v2 role = %s", role[w.by["docs/architecture-final-v2.md"].UID])
	}
	for _, p := range []string{"docs/architecture.md", "docs/architecture-new.md", "docs/architecture-final.md"} {
		if role[w.by[p].UID] != store.RoleSupersededCandidate {
			t.Errorf("%s role = %s, want superseded_candidate", p, role[w.by[p].UID])
		}
	}
	l, ok, err := w.h.Scores.AuthorityLabelOf(t.Context(), w.h.Key, w.by["docs/architecture-final-v2.md"].UID)
	storetest.NoErr(t, err, "label")
	if !ok || l.Label != store.LabelSourceOfTruth || l.Contested {
		t.Errorf("v2 label = %+v", l)
	}
	// A structural candidate is a suggestion: its label stays Current (Superseded reads lifecycle_final only).
	l, _, _ = w.h.Scores.AuthorityLabelOf(t.Context(), w.h.Key, w.by["docs/architecture.md"].UID)
	if l.Label != store.LabelCurrent {
		t.Errorf("architecture.md label = %s", l.Label)
	}
	recs, _, err := w.h.Scores.DocScores(t.Context(), w.h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "DocScores")
	for i := range recs {
		if recs[i].Doc == w.by["docs/architecture-final-v2.md"].UID && (recs[i].AuthorityRank == nil || *recs[i].AuthorityRank != 1 || recs[i].TopicCluster != c.Key) {
			t.Errorf("v2 rank = %v cluster = %q, want 1 %q", recs[i].AuthorityRank, recs[i].TopicCluster, c.Key)
		}
		if recs[i].Doc == w.by["docs/overlap-a.md"].UID && (recs[i].AuthorityRank != nil || recs[i].TopicCluster != "") {
			t.Errorf("a substantial overlap must not cluster: %+v", recs[i])
		}
	}
}

func TestTopicsContestedAndFinding(t *testing.T) {
	w := topicsFixture(t)
	c := w.clusters(t)["README.md"]
	if c.Kind != store.ClusterSameTopic || !c.IsContested || !c.Canonical.IsZero() || c.AuthorityGap == nil || *c.AuthorityGap != 8 {
		t.Fatalf("cluster = %+v", c)
	}
	for _, p := range []string{"README.md", "docs/setup.md"} {
		l, _, err := w.h.Scores.AuthorityLabelOf(t.Context(), w.h.Key, w.by[p].UID)
		storetest.NoErr(t, err, "label")
		if !l.Contested || l.Label != store.LabelCurrent {
			t.Errorf("%s label = %+v", p, l)
		}
	}
	cands := w.h.Candidates()
	if len(cands) != 1 || cands[0].Rule != topics.RuleCompeting || cands[0].Basis != engine.Inferred || cands[0].Severity != engine.Medium {
		t.Fatalf("candidates = %+v", cands)
	}
	if cands[0].Subject.ID != w.by["docs/setup.md"].UID.String() || len(cands[0].Evidence) != 2 {
		t.Errorf("candidate subject/evidence = %+v", cands[0])
	}
}

func TestTopicsDuplicatesAndLabels(t *testing.T) {
	w := topicsFixture(t)
	c := w.clusters(t)["docs/copy-a.md"]
	if c.Kind != store.ClusterExactDuplicate || c.Canonical != w.by["docs/copy-a.md"].UID {
		t.Fatalf("cluster = %+v", c)
	}
	for _, m := range c.Members {
		want := store.RoleDuplicate
		if m.Doc == w.by["docs/copy-a.md"].UID {
			want = store.RoleCanonical
		}
		if m.Role != want || m.Similarity == nil || *m.Similarity != 1 {
			t.Errorf("member %v = %+v", m.Doc, m)
		}
	}
	l, _, err := w.h.Scores.AuthorityLabelOf(t.Context(), w.h.Key, w.by["docs/oldplan.md"].UID)
	storetest.NoErr(t, err, "label")
	if l.Label != store.LabelSuperseded { // from lifecycle_final
		t.Errorf("oldplan label = %+v", l)
	}
}

func TestTopicsNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	e := namedEngine(t, "topics")
	spec := e.Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := e.Run(t.Context(), env); err == nil {
		t.Fatal("topics without the L2 context must fail")
	}
}
