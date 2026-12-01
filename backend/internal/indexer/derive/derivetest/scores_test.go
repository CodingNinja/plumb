package derivetest_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func scored(t *testing.T) (*derivetest.Harness, []derivetest.SeededDoc) {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "docs/a.md"}, derivetest.DocSpec{Path: "docs/b.md"}, derivetest.DocSpec{Path: "docs/c.md"})
	return h, docs
}

func updateScores(t *testing.T, h *derivetest.Harness, fn func(store.ScoreTx) error) error {
	t.Helper()
	return h.Scores.Update(t.Context(), fn)
}

func beginL2(t *testing.T, h *derivetest.Harness, asOf time.Time) {
	t.Helper()
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error { return tx.BeginL2(h.Key, asOf, "hash1") }), "BeginL2")
}

func docScores(t *testing.T, h *derivetest.Harness) []store.DocScoreRecord {
	t.Helper()
	r, _, err := h.Scores.DocScores(t.Context(), h.Key, store.Page{})
	storetest.NoErr(t, err, "DocScores")
	return r
}

func TestScoresBeginL2WritesHonestDefaults(t *testing.T) {
	h, docs := scored(t)
	if _, err := h.Scores.RunMeta(t.Context(), h.Key); !isNotFound(err) {
		t.Errorf("RunMeta before BeginL2 = %v, want ErrNotFound", err)
	}
	if got := docScores(t, h); len(got) != 0 {
		t.Errorf("doc_scores before BeginL2 = %d rows", len(got))
	}
	asOf := time.Date(2026, 11, 26, 3, 4, 5, 6_000_000+789, time.UTC)
	beginL2(t, h, asOf)
	rows := docScores(t, h)
	if len(rows) != len(docs) {
		t.Fatalf("doc_scores = %d rows, want one per document", len(rows))
	}
	want := store.DocScoreDefaults
	want.Doc, want.AsOf = rows[0].Doc, asOf.Truncate(time.Millisecond)
	if rows[0] != want || rows[0].Band != store.BandUnknown || rows[0].Validity != store.ValidityUnknown || rows[0].Authority != store.DefaultAuthority || rows[0].Freshness != nil {
		t.Errorf("default row = %+v, want %+v", rows[0], want)
	}
	if !slices.IsSortedFunc(rows, func(a, b store.DocScoreRecord) int { return a.Doc.Compare(b.Doc) }) {
		t.Error("doc_scores are not ordered by document uid")
	}
	m, err := h.Scores.RunMeta(t.Context(), h.Key)
	storetest.NoErr(t, err, "RunMeta")
	if m.AsOf != want.AsOf || m.LedgerHash != "hash1" {
		t.Errorf("RunMeta = %+v, want as_of in milliseconds and the hash", m)
	}
}

func TestScoresBeginL2ResetsScoresAndKeepsL1AndPublishedL2(t *testing.T) {
	h, docs := scored(t)
	a := docs[0].UID
	key := strings.Repeat("ab", 16)
	cluster := store.TopicCluster{Key: key, Kind: store.ClusterSameTopic, Members: []store.ClusterMember{{Doc: a, Role: store.RoleCanonical}}}
	beginL2(t, h, h.AsOf)
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return firstErr(
			tx.SetL1Classification(h.Key, slices.Values([]store.DocClassification{{Doc: a, Intent: "plan", IntentConfidence: 0.5, IntentBasis: "path", Stance: "future", LifecycleBase: "active", LifecycleBaseBasis: "path"}})),
			tx.SetCompletion(h.Key, slices.Values([]store.CompletionScore{{Doc: a, Completion: new(0.5)}})),
			tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: a, Authority: 90}})),
			tx.SetLifecycleL2(h.Key, slices.Values([]store.LifecycleL2{{Doc: a, Judged: "active", Final: store.FinalActive, FinalBasis: "x"}})),
			tx.SetAuthorityLabels(h.Key, slices.Values([]store.AuthorityLabel{{Doc: a, Label: store.LabelCurrent}})),
			tx.ReplaceTopicClusters(h.Key, []store.TopicCluster{cluster}),
			tx.ReplaceComponents(h.Key, []store.Component{{ID: 0, Nodes: []engine.Node{doc("a")}}}, []store.Island{{Component: 0, DocCount: 1}}),
		)
	}), "write L2 state")
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return firstErr(tx.ReplaceFindings(h.Key, slices.Values([]store.FindingRecord{finding("fp1", engine.High, "links@1")})),
			tx.ReplaceAttentionItems(h.Key, slices.Values([]store.AttentionItem{{ItemKey: "finding:fp1", Kind: "finding"}})),
			tx.ReplaceSuppressionMatches(h.Key, slices.Values([]store.SuppressionMatch{{Fingerprint: "fp1", SuppressionID: "s1"}})),
			tx.ReplaceFingerprintAliases(h.Key, slices.Values([]store.FingerprintAlias{{Fingerprint: "fp1", LedgerFingerprint: "old"}})))
	}), "write findings")
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L2, edge("links@1", doc("a"), doc("b"), engine.EdgeReferences)), "L2 edge")

	beginL2(t, h, h.AsOf.Add(time.Hour))

	rows := docScores(t, h)
	idx := slices.IndexFunc(rows, func(r store.DocScoreRecord) bool { return r.Doc == a })
	if rows[idx].Authority != store.DefaultAuthority || rows[idx].Completion == nil || *rows[idx].Completion != 0.5 {
		t.Errorf("row after BeginL2 = %+v, want default authority and the kept L1 completion", rows[idx])
	}
	cl, _, _ := h.Scores.Classifications(t.Context(), h.Key, store.Page{})
	if i := slices.IndexFunc(cl, func(c store.DocClassification) bool { return c.Doc == a }); cl[i].Intent != "plan" {
		t.Errorf("L1 classification lost by BeginL2: %+v", cl[i])
	}
	if _, ok, _ := h.Scores.LifecycleL2(t.Context(), h.Key, a); ok {
		t.Error("lifecycle columns survived BeginL2")
	}
	if _, ok, _ := h.Scores.AuthorityLabelOf(t.Context(), h.Key, a); ok {
		t.Error("authority label survived BeginL2")
	}
	if c, _, _ := h.Scores.TopicClusters(t.Context(), h.Key, store.Page{}); len(c) != 1 {
		t.Error("topic clusters were cleared by BeginL2: they stay until their engine replaces them")
	}
	if n, _, _ := h.Scores.Components(t.Context(), h.Key, 0, store.Page{}); len(n) != 1 {
		t.Error("components were cleared by BeginL2")
	}
	if i, _, _ := h.Scores.Islands(t.Context(), h.Key, store.Page{}); len(i) != 1 {
		t.Error("islands were cleared by BeginL2")
	}
	if f, _, _ := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{}); len(f) != 1 {
		t.Error("findings were cleared by BeginL2: readers must see them until the staged swap")
	}
	if a, _, _ := h.Findings.AttentionItems(t.Context(), h.Key, store.Page{}); len(a) != 1 {
		t.Error("attention items were cleared by BeginL2")
	}
	if m, _, _ := h.Findings.SuppressionMatches(t.Context(), h.Key, store.Page{}); len(m) != 1 {
		t.Error("suppression matches were cleared by BeginL2")
	}
	if al, _, _ := h.Findings.Aliases(t.Context(), h.Key, store.Page{}); len(al) != 1 {
		t.Error("fingerprint aliases were cleared by BeginL2")
	}
	if len(allEdges(t, h, &store.EdgeFilter{})) != 1 {
		t.Error("BeginL2 removed relationship rows, which engines own per rule")
	}
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func TestScoresColumnGroupsAreIndependent(t *testing.T) {
	h, docs := scored(t)
	a := docs[0].UID
	beginL2(t, h, h.AsOf)
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return firstErr(
			tx.SetFreshness(h.Key, slices.Values([]store.FreshnessScore{{Doc: a, AgeDays: 12.5, BaselineKind: store.BaselineLastChange, Freshness: new(70), Band: store.BandDrifting, Explanation: `{"days":12}`}})),
			tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: a, Validity: store.ValidityDrifted, Explanation: `{"why":"x"}`}})),
			tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: a, Authority: 80}})),
			tx.SetDecay(h.Key, slices.Values([]store.DecayScore{{Doc: a, DecayRisk: new(0.25)}})))
	}), "set groups")
	var r store.DocScoreRecord
	for _, x := range docScores(t, h) {
		if x.Doc == a {
			r = x
		}
	}
	if r.AgeDays != 12.5 || r.Band != store.BandDrifting || r.Validity != store.ValidityDrifted || r.Authority != 80 || *r.DecayRisk != 0.25 || *r.Freshness != 70 {
		t.Errorf("row = %+v", r)
	}
	if r.Explanation != `{"freshness":{"days":12},"validity":{"why":"x"}}` {
		t.Errorf("explanation = %s, want the groups merged under their keys, sorted", r.Explanation)
	}
	// Writing one group again leaves the others and replaces only its key.
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: a, Validity: store.ValidityVerifiedCurrent, Explanation: `{"why":"y"}`}}))
	}), "set validity")
	for _, x := range docScores(t, h) {
		if x.Doc == a && (x.Authority != 80 || x.Explanation != `{"freshness":{"days":12},"validity":{"why":"y"}}`) {
			t.Errorf("after rewrite: %+v", x)
		}
	}
}

func TestScoresDocScoreSettersNeedBeginL2(t *testing.T) {
	h, docs := scored(t)
	err := updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: docs[0].UID, Authority: 10}}))
	})
	if !isNotFound(err) {
		t.Errorf("SetAuthority before BeginL2 = %v, want ErrNotFound", err)
	}
	// Completion is L1, so it works before BeginL2 and survives it.
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetCompletion(h.Key, slices.Values([]store.CompletionScore{{Doc: docs[0].UID, Completion: new(1.0)}}))
	}), "SetCompletion before BeginL2")
}

func TestScoresUnknownDocsAndInvalidInput(t *testing.T) {
	h, docs := scored(t)
	beginL2(t, h, h.AsOf)
	ghost := core.CommittedDocUID(storetest.IdxOID(t, 1).String(), mustPath(t, "docs/ghost.md"))
	err := updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: docs[0].UID, Authority: 10}, {Doc: ghost, Authority: 20}}))
	})
	if !isNotFound(err) {
		t.Errorf("unknown document = %v, want ErrNotFound", err)
	}
	for _, r := range docScores(t, h) {
		if r.Authority != store.DefaultAuthority {
			t.Errorf("the failed Update wrote %+v", r)
		}
	}
	a := docs[0].UID
	bad := map[string]func(tx store.ScoreTx) error{
		"authority 101": func(tx store.ScoreTx) error {
			return tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: a, Authority: 101}}))
		},
		"band": func(tx store.ScoreTx) error {
			return tx.SetFreshness(h.Key, slices.Values([]store.FreshnessScore{{Doc: a, BaselineKind: store.BaselineCreation, Band: "moldy"}}))
		},
		"validity": func(tx store.ScoreTx) error {
			return tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: a, Validity: "ok"}}))
		},
		"label": func(tx store.ScoreTx) error {
			return tx.SetAuthorityLabels(h.Key, slices.Values([]store.AuthorityLabel{{Doc: a, Label: "king"}}))
		},
		"lifecycle": func(tx store.ScoreTx) error {
			return tx.SetLifecycleL2(h.Key, slices.Values([]store.LifecycleL2{{Doc: a, Judged: "active", Final: "gone"}}))
		},
		"explanation not json": func(tx store.ScoreTx) error {
			return tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: a, Validity: store.ValidityDrifted, Explanation: "{"}}))
		},
		"as_of zero": func(tx store.ScoreTx) error { return tx.BeginL2(h.Key, time.Time{}, "h") },
	}
	for name, fn := range bad {
		if err := updateScores(t, h, fn); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "RepoPath")
	return p
}

func TestScoresClustersValidationAndRanks(t *testing.T) {
	h, docs := scored(t)
	a, b := docs[0].UID, docs[1].UID
	beginL2(t, h, h.AsOf)
	k1, k2 := strings.Repeat("11", 16), strings.Repeat("22", 16)
	good := []store.TopicCluster{
		{Key: k2, Kind: store.ClusterNearDuplicate, Members: []store.ClusterMember{{Doc: b, Role: store.RoleDuplicate}, {Doc: a, Role: store.RoleCanonical}}},
		{Key: k1, Kind: store.ClusterSameTopic, Members: []store.ClusterMember{{Doc: b, Role: store.RoleMember}}},
	}
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(h.Key, good) }), "ReplaceTopicClusters")
	got, _, _ := h.Scores.TopicClusters(t.Context(), h.Key, store.Page{})
	if len(got) != 2 || got[0].Key != k1 || got[1].Key != k2 || got[1].Members[0].Doc != minUID(a, b) {
		t.Errorf("clusters = %+v, want sorted by key with members sorted by document", got)
	}
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetRanks(h.Key, slices.Values([]store.DocRank{{Doc: a, AuthorityRank: new(1), TopicCluster: k2}}))
	}), "SetRanks")
	for _, r := range docScores(t, h) {
		if r.Doc == a && (r.TopicCluster != k2 || *r.AuthorityRank != 1) {
			t.Errorf("ranks = %+v", r)
		}
	}
	if err := updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetRanks(h.Key, slices.Values([]store.DocRank{{Doc: a, TopicCluster: strings.Repeat("33", 16)}}))
	}); !isNotFound(err) {
		t.Errorf("rank in an unknown cluster = %v, want ErrNotFound", err)
	}
	// Replacing the clusters drops a document's reference to a vanished one.
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(h.Key, good[1:]) }), "replace")
	for _, r := range docScores(t, h) {
		if r.Doc == a && r.TopicCluster != "" {
			t.Errorf("topic cluster %q still referenced", r.TopicCluster)
		}
	}
	bad := map[string][]store.TopicCluster{
		"short key":   {{Key: "ab", Kind: store.ClusterSameTopic, Members: good[1].Members}},
		"no members":  {{Key: k1, Kind: store.ClusterSameTopic}},
		"duplicate":   {good[1], good[1]},
		"same doc 2x": {{Key: k1, Kind: store.ClusterSameTopic, Members: []store.ClusterMember{{Doc: a, Role: store.RoleMember}, {Doc: a, Role: store.RoleMember}}}},
		"kind":        {{Key: k1, Kind: "odd", Members: good[1].Members}},
		"role":        {{Key: k1, Kind: store.ClusterSameTopic, Members: []store.ClusterMember{{Doc: a, Role: "boss"}}}},
	}
	for name, c := range bad {
		if err := updateScores(t, h, func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(h.Key, c) }); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	ghost := core.CommittedDocUID(storetest.IdxOID(t, 1).String(), mustPath(t, "docs/ghost.md"))
	if err := updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.ReplaceTopicClusters(h.Key, []store.TopicCluster{{Key: k1, Kind: store.ClusterSameTopic, Members: []store.ClusterMember{{Doc: ghost, Role: store.RoleMember}}}})
	}); !isNotFound(err) {
		t.Errorf("unknown member = %v, want ErrNotFound", err)
	}
}

func minUID(a, b core.DocUID) core.DocUID {
	if a.Compare(b) < 0 {
		return a
	}
	return b
}

func TestScoresComponentsAndIslands(t *testing.T) {
	h, _ := scored(t)
	comps := []store.Component{
		{ID: 1, Nodes: []engine.Node{file("z"), doc("y")}}, {ID: 0, Nodes: []engine.Node{doc("b"), doc("a")}},
	}
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.ReplaceComponents(h.Key, comps, []store.Island{{Component: 1, DocCount: 1, Label: "z"}, {Component: 0, DocCount: 2}})
	}), "ReplaceComponents")
	n, _, _ := h.Scores.Components(t.Context(), h.Key, 1, store.Page{})
	if len(n) != 2 || n[0] != doc("y") || n[1] != file("z") {
		t.Errorf("component 1 = %v, want doc y then file z", n)
	}
	isl, _, _ := h.Scores.Islands(t.Context(), h.Key, store.Page{})
	if len(isl) != 2 || isl[0].Component != 0 || isl[1].Component != 1 {
		t.Errorf("islands = %+v, want by component", isl)
	}
	bad := map[string]func() ([]store.Component, []store.Island){
		"island without component": func() ([]store.Component, []store.Island) {
			return comps[:1], []store.Island{{Component: 0}, {Component: 7}}
		},
		"node in two components": func() ([]store.Component, []store.Island) {
			return []store.Component{{ID: 0, Nodes: []engine.Node{doc("a")}}, {ID: 1, Nodes: []engine.Node{doc("a")}}}, nil
		},
		"duplicate component": func() ([]store.Component, []store.Island) {
			return []store.Component{{ID: 0}, {ID: 0}}, nil
		},
	}
	for name, mk := range bad {
		c, i := mk()
		if err := updateScores(t, h, func(tx store.ScoreTx) error { return tx.ReplaceComponents(h.Key, c, i) }); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if n, _, _ := h.Scores.Components(t.Context(), h.Key, 1, store.Page{}); len(n) != 2 {
		t.Error("a rejected call changed the components")
	}
}

func TestScoresLifecycleAndLabelsNeedNoBeginL2(t *testing.T) {
	h, docs := scored(t)
	a := docs[0].UID
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return firstErr(
			tx.SetLifecycleL2(h.Key, slices.Values([]store.LifecycleL2{{Doc: a, Judged: "completed", Final: store.FinalCompleted, FinalBasis: "tasks", IsSessionArtifact: true}})),
			tx.SetAuthorityLabels(h.Key, slices.Values([]store.AuthorityLabel{{Doc: a, Label: store.LabelSourceOfTruth, Contested: true}})))
	}), "set")
	l, ok, _ := h.Scores.LifecycleL2(t.Context(), h.Key, a)
	lb, ok2, _ := h.Scores.AuthorityLabelOf(t.Context(), h.Key, a)
	if !ok || !ok2 || l.Final != store.FinalCompleted || !l.IsSessionArtifact || lb.Label != store.LabelSourceOfTruth || !lb.Contested {
		t.Errorf("lifecycle %+v, label %+v", l, lb)
	}
}

func TestScoresClassificationsDefaultToDocumentColumns(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "docs/a.md", Intent: "plan", Stance: "future"}, derivetest.DocSpec{Path: "docs/b.md"})
	cl, _, err := h.Scores.Classifications(t.Context(), h.Key, store.Page{})
	storetest.NoErr(t, err, "Classifications")
	if len(cl) != 2 {
		t.Fatalf("classifications = %d, want one per document", len(cl))
	}
	storetest.NoErr(t, updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetL1Classification(h.Key, slices.Values([]store.DocClassification{{Doc: docs[1].UID, Intent: "spec", IntentConfidence: 0.9, IntentBasis: "structure", Stance: "current", LifecycleBase: "active", LifecycleBaseBasis: "structure"}}))
	}), "SetL1Classification")
	cl, _, _ = h.Scores.Classifications(t.Context(), h.Key, store.Page{})
	for _, c := range cl {
		if c.Doc == docs[1].UID && c.Intent != "spec" {
			t.Errorf("written classification = %+v", c)
		}
		if c.Doc == docs[0].UID && c.Intent != "plan" {
			t.Errorf("untouched classification = %+v, want the document's own columns", c)
		}
	}
	if err := updateScores(t, h, func(tx store.ScoreTx) error {
		return tx.SetL1Classification(h.Key, slices.Values([]store.DocClassification{{Doc: docs[0].UID, IntentConfidence: 2}}))
	}); err == nil {
		t.Error("confidence 2 accepted")
	}
}
