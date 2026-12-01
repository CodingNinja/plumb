package topics_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/topics"
)

func doc(uid string, a int, intent string) topics.Doc {
	return topics.Doc{UID: uid, Path: "docs/" + uid + ".md", ContentOID: "oid-" + uid, Authority: a, Intent: intent, Stance: "current", LifecycleFinal: "active"}
}

func build(t *testing.T, in topics.Input) topics.Result {
	t.Helper()
	r, err := topics.Build(&in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return r
}

func link(a, b, kind string) topics.Link { return topics.Link{A: a, B: b, Kind: kind} }

func roles(c *topics.Cluster) map[string]string {
	m := map[string]string{}
	for _, x := range c.Members {
		m[x.Doc] = x.Role
	}
	return m
}

func labelOf(r *topics.Result, uid string) topics.Label {
	for _, l := range r.Labels {
		if l.Doc == uid {
			return l
		}
	}
	return topics.Label{}
}

func TestSourceOfTruthThresholds(t *testing.T) {
	cases := []struct {
		name         string
		a, b         int
		canonical    string
		contested    bool
		gap          int
		labelOfFirst string
	}{
		{"exactly 60 and gap 15", 60, 45, "a", false, 15, topics.LabelSourceOfTruth},
		{"59 is not enough", 59, 20, "", false, 39, topics.LabelCurrent},
		{"gap 14 and both 50: contested", 70, 56, "", true, 14, topics.LabelCurrent},
		{"gap 14 but second below 50", 60, 46, "", false, 14, topics.LabelCurrent},
		{"second exactly 50, gap 14", 64, 50, "", true, 14, topics.LabelCurrent},
		{"gap 15 is a source of truth, not contested", 65, 50, "a", false, 15, topics.LabelSourceOfTruth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := build(t, topics.Input{
				Docs:  []topics.Doc{doc("a", c.a, "specification"), doc("b", c.b, "specification")},
				Links: []topics.Link{link("a", "b", topics.KindSameTopic)},
			})
			if len(r.Clusters) != 1 {
				t.Fatalf("clusters = %d", len(r.Clusters))
			}
			cl := r.Clusters[0]
			if cl.Canonical != c.canonical || cl.IsContested != c.contested || cl.Gap != c.gap {
				t.Fatalf("canonical %q contested %v gap %d, want %q %v %d", cl.Canonical, cl.IsContested, cl.Gap, c.canonical, c.contested, c.gap)
			}
			if got := labelOf(&r, "a"); got.Label != c.labelOfFirst || got.Contested != c.contested {
				t.Fatalf("label of a = %+v", got)
			}
			if got := labelOf(&r, "b"); got.Contested != c.contested {
				t.Fatalf("b contested = %v", got.Contested)
			}
		})
	}
}

func TestRanksTieBreakAndRoles(t *testing.T) {
	r := build(t, topics.Input{
		Docs:  []topics.Doc{doc("c", 40, "guide_setup"), doc("a", 80, "guide_setup"), doc("b", 40, "guide_setup")},
		Links: []topics.Link{link("a", "b", topics.KindExactDuplicate), link("b", "c", topics.KindExactDuplicate)},
	})
	cl := &r.Clusters[0]
	got := []string{}
	for _, m := range cl.Members {
		got = append(got, m.Doc)
	}
	if !slices.Equal(got, []string{"a", "b", "c"}) { // a 80, then the tie 40/40 by path
		t.Fatalf("order = %v", got)
	}
	if cl.Kind != topics.KindExactDuplicate || cl.Canonical != "a" {
		t.Fatalf("cluster = %+v", cl)
	}
	if rl := roles(cl); rl["a"] != topics.RoleCanonical || rl["b"] != topics.RoleDuplicate || rl["c"] != topics.RoleDuplicate {
		t.Fatalf("roles = %v", rl)
	}
	if len(r.Ranks) != 3 || r.Ranks[0].Doc != "a" || r.Ranks[0].Rank != 1 || r.Ranks[2].Rank != 3 {
		t.Fatalf("ranks = %+v", r.Ranks)
	}
}

func TestKindPrecedenceAndUnion(t *testing.T) {
	r := build(t, topics.Input{
		Docs: []topics.Doc{doc("a", 50, "other"), doc("b", 50, "other"), doc("c", 50, "other"), doc("d", 50, "other"), doc("e", 50, "other")},
		Links: []topics.Link{
			link("a", "b", topics.KindSameTopic), link("b", "c", topics.KindVersionFamily), link("d", "e", topics.KindNearDuplicate),
			link("a", "ghost", topics.KindSameTopic), link("c", "c", topics.KindSameTopic),
		},
	})
	if len(r.Clusters) != 2 {
		t.Fatalf("clusters = %+v", r.Clusters)
	}
	kinds := map[string]int{}
	for _, c := range r.Clusters {
		kinds[c.Kind] += len(c.Members)
	}
	if kinds[topics.KindVersionFamily] != 3 || kinds[topics.KindNearDuplicate] != 2 {
		t.Fatalf("kinds = %v", kinds)
	}
}

func TestSubsystemGroupIsADocumentedInput(t *testing.T) {
	r := build(t, topics.Input{
		Docs:   []topics.Doc{doc("a", 70, "readme"), doc("b", 40, "readme"), doc("c", 40, "readme")},
		Groups: []topics.Group{{Kind: topics.KindSubsystemTopic, Docs: []string{"a", "b", "zzz"}}},
	})
	if len(r.Clusters) != 1 || r.Clusters[0].Kind != topics.KindSubsystemTopic || len(r.Clusters[0].Members) != 2 {
		t.Fatalf("clusters = %+v", r.Clusters)
	}
}

func TestStructuralSupersession(t *testing.T) {
	old := doc("old", 40, "architecture")
	old.CreatedMs, old.LastChangedMs = 100, 200
	mid := doc("mid", 45, "architecture")
	mid.CreatedMs, mid.LastChangedMs = 300, 900
	newest := doc("new", 90, "architecture")
	newest.CreatedMs, newest.LastChangedMs = 500, 500
	r := build(t, topics.Input{
		Docs:  []topics.Doc{old, mid, newest},
		Links: []topics.Link{link("old", "new", topics.KindVersionFamily), link("mid", "new", topics.KindVersionFamily)},
	})
	rl := roles(&r.Clusters[0])
	// old last changed (200) before new was created (500): a candidate. mid changed (900) after: no.
	if rl["new"] != topics.RoleCanonical || rl["old"] != topics.RoleSuperseded || rl["mid"] != topics.RoleMember {
		t.Fatalf("roles = %v", rl)
	}
	// Never applied: the label does not become Superseded (that reads lifecycle_final only).
	if got := labelOf(&r, "old").Label; got != topics.LabelCurrent {
		t.Fatalf("old label = %s", got)
	}
	// A same-topic cluster never infers supersession, and a lower ranked newer doc does not supersede.
	same := build(t, topics.Input{Docs: []topics.Doc{old, newest}, Links: []topics.Link{link("old", "new", topics.KindSameTopic)}})
	if roles(&same.Clusters[0])["old"] == topics.RoleSuperseded {
		t.Fatal("same_topic must not infer supersession")
	}
	lowNew := newest
	lowNew.Authority = 10
	rev := build(t, topics.Input{Docs: []topics.Doc{old, lowNew}, Links: []topics.Link{link("old", "new", topics.KindVersionFamily)}})
	if roles(&rev.Clusters[0])["old"] == topics.RoleSuperseded {
		t.Fatal("a lower ranked newer document must not supersede")
	}
}

func TestLabelMapping(t *testing.T) {
	d := func(f func(*topics.Doc)) *topics.Doc {
		x := doc("x", 50, "guide_setup")
		f(&x)
		return &x
	}
	cases := []struct {
		name string
		d    *topics.Doc
		sot  bool
		want string
	}{
		{"cluster source of truth", d(func(*topics.Doc) {}), true, topics.LabelSourceOfTruth},
		{"pin source of truth", d(func(x *topics.Doc) { x.Pin = "source_of_truth" }), false, topics.LabelSourceOfTruth},
		{"pin working notes beats superseded", d(func(x *topics.Doc) { x.Pin = "working_notes"; x.LifecycleFinal = "superseded" }), false, topics.LabelWorkingNotes},
		{"pin historical", d(func(x *topics.Doc) { x.Pin = "historical" }), false, topics.LabelHistorical},
		{"not_authoritative pin is no label", d(func(x *topics.Doc) { x.Pin = "not_authoritative" }), false, topics.LabelCurrent},
		{"superseded", d(func(x *topics.Doc) { x.LifecycleFinal = "superseded" }), false, topics.LabelSuperseded},
		{"archived", d(func(x *topics.Doc) { x.LifecycleFinal = "archived" }), false, topics.LabelHistorical},
		{"historical", d(func(x *topics.Doc) { x.LifecycleFinal = "historical" }), false, topics.LabelHistorical},
		{"completed plan", d(func(x *topics.Doc) { x.Intent = "plan"; x.LifecycleFinal = "completed" }), false, topics.LabelHistorical},
		{"investigation", d(func(x *topics.Doc) { x.Intent = "investigation" }), false, topics.LabelWorkingNotes},
		{"meeting notes", d(func(x *topics.Doc) { x.Intent = "meeting_notes" }), false, topics.LabelWorkingNotes},
		{"future stance", d(func(x *topics.Doc) { x.Stance = "future" }), false, topics.LabelProposal},
		{"design proposal", d(func(x *topics.Doc) { x.Intent = "design_proposal" }), false, topics.LabelProposal},
		{"open plan", d(func(x *topics.Doc) { x.Intent = "plan" }), false, topics.LabelProposal},
		{"needs review stays current", d(func(x *topics.Doc) { x.LifecycleFinal = "needs_review" }), false, topics.LabelCurrent},
		{"unknown final stays current", d(func(x *topics.Doc) { x.LifecycleFinal = "" }), false, topics.LabelCurrent},
	}
	for _, c := range cases {
		if got := topics.LabelOf(c.d, c.sot); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestClusterKey(t *testing.T) {
	k := topics.ClusterKey([]string{"b", "a"})
	if len(k) != topics.KeyHexLen || k != topics.ClusterKey([]string{"a", "b"}) || k == topics.ClusterKey([]string{"a", "c"}) {
		t.Fatalf("key = %q", k)
	}
}

func TestLargeClusterKeepsBestRanked(t *testing.T) {
	var docs []topics.Doc
	var links []topics.Link
	for i := range topics.MaxMembers + 5 {
		uid := fmt.Sprintf("d%05d", i)
		docs = append(docs, doc(uid, i%90, "other"))
		if i > 0 {
			links = append(links, link("d00000", uid, topics.KindSameTopic))
		}
	}
	r := build(t, topics.Input{Docs: docs, Links: links})
	if got := len(r.Clusters[0].Members); got != topics.MaxMembers {
		t.Fatalf("members = %d", got)
	}
	if !strings.Contains(r.Clusters[0].Explanation, `"members_not_listed":5`) {
		t.Fatalf("explanation = %s", r.Clusters[0].Explanation)
	}
}

func TestOrderIndependent(t *testing.T) {
	docs := []topics.Doc{doc("a", 60, "other"), doc("b", 60, "other"), doc("c", 30, "other")}
	links := []topics.Link{link("a", "b", topics.KindSameTopic), link("b", "c", topics.KindNearDuplicate)}
	r1 := build(t, topics.Input{Docs: docs, Links: links})
	r2 := build(t, topics.Input{Docs: []topics.Doc{docs[2], docs[0], docs[1]}, Links: []topics.Link{links[1], links[0]}})
	if len(r1.Clusters) != 1 || r1.Clusters[0].Key != r2.Clusters[0].Key || r1.Clusters[0].Explanation != r2.Clusters[0].Explanation {
		t.Fatalf("results differ:\n%+v\n%+v", r1.Clusters, r2.Clusters)
	}
}

func TestCandidates(t *testing.T) {
	docs := []topics.Doc{doc("a", 70, "architecture"), doc("b", 60, "guide_setup"), doc("c", 70, "guide_setup"), doc("d", 65, "guide_setup")}
	r := build(t, topics.Input{Docs: docs, Links: []topics.Link{link("a", "b", topics.KindSameTopic), link("c", "d", topics.KindSameTopic)}})
	cands, err := topics.Candidates(&r, docs)
	if err != nil {
		t.Fatalf("Candidates: %v", err)
	}
	if len(cands) != 2 {
		t.Fatalf("candidates = %d", len(cands))
	}
	rules, err := engine.NewRuleSet(topics.Rules())
	if err != nil {
		t.Fatalf("NewRuleSet: %v", err)
	}
	sev := map[string]engine.Severity{}
	for i := range cands {
		c := &cands[i]
		if c.Rule != topics.RuleCompeting || c.Basis != engine.Inferred || len(c.Evidence) != 2 {
			t.Fatalf("candidate = %+v", c)
		}
		if _, err := engine.NewFinding(c, rules); err != nil {
			t.Fatalf("NewFinding: %v", err)
		}
		sev[c.Subject.ID] = c.Severity
	}
	if sev["a"] != engine.High || sev["c"] != engine.Medium {
		t.Fatalf("severities = %v", sev)
	}
}

func TestNoCandidateWhenSourceOfTruthExists(t *testing.T) {
	docs := []topics.Doc{doc("a", 90, "architecture"), doc("b", 60, "architecture")}
	r := build(t, topics.Input{Docs: docs, Links: []topics.Link{link("a", "b", topics.KindSameTopic)}})
	if cands, err := topics.Candidates(&r, docs); err != nil || len(cands) != 0 {
		t.Fatalf("candidates = %v, %v", cands, err)
	}
}

func TestSubsystemTopicLabelIsPlainWords(t *testing.T) {
	r := build(t, topics.Input{
		Docs:   []topics.Doc{doc("a", 70, "readme"), doc("b", 40, "readme")},
		Groups: []topics.Group{{Kind: topics.KindSubsystemTopic, Docs: []string{"a", "b"}}},
	})
	if len(r.Clusters) != 1 || !strings.HasPrefix(r.Clusters[0].Label, "Same subject, several sources around ") {
		t.Fatalf("clusters = %+v", r.Clusters)
	}
}
