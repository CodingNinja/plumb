package derive

import (
	"context"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/islands"
	"plumb.app/backend/internal/engines/topics"
)

func TestReadSubsystemFeedWithoutIndexDBIsEmpty(t *testing.T) {
	feed, err := readSubsystemFeed(context.Background(), &Env{})
	if err != nil || len(feed.Subsystems) != 0 || len(feed.Members) != 0 {
		t.Fatalf("feed = %+v err = %v", feed, err)
	}
	// empty feed adapters produce nothing and do not panic
	subs, links := feed.islandInput(nil)
	if len(subs) != 0 || len(links) != 0 {
		t.Fatalf("subs=%v links=%v", subs, links)
	}
	if g := feed.topicGroups([]topics.Doc{{UID: "a", Intent: "architecture"}}); len(g) != 0 {
		t.Fatalf("groups = %v", g)
	}
	if p := feed.primary(); len(p) != 0 {
		t.Fatalf("primary = %v", p)
	}
}

func TestFeedPrimaryTieGoesToSmallerKeyRegardlessOfOrder(t *testing.T) {
	a := subsystemFeed{Members: []feedMember{{"b", "d", 0.5}, {"a", "d", 0.5}}}
	b := subsystemFeed{Members: []feedMember{{"a", "d", 0.5}, {"b", "d", 0.5}}}
	if a.primary()["d"] != "a" || b.primary()["d"] != "a" {
		t.Fatalf("a=%v b=%v", a.primary(), b.primary())
	}
}

func TestFeedTopicGroupsEdgeCases(t *testing.T) {
	f := &subsystemFeed{Members: []feedMember{
		{"s", "d1", 1}, {"s", "d2", 1}, {"s", "d3", 1}, {"s", "d4", 1}, {"t", "d5", 1}, {"t", "d6", 1},
	}}
	docs := []topics.Doc{
		{UID: "d1", Intent: "architecture"}, {UID: "d2", Intent: "architecture"},
		{UID: "d3", Intent: "architecture"}, // d3 in s
		{UID: "d4", Intent: ""},             // no intent family: left out
		{UID: "d5", Intent: "architecture"}, {UID: "d6", Intent: "architecture"},
		{UID: "nomember", Intent: "architecture"}, // in no subsystem: left out
	}
	got := f.topicGroups(docs)
	if len(got) != 2 || !slices.Equal(got[0].Docs, []string{"d1", "d2", "d3"}) || !slices.Equal(got[1].Docs, []string{"d5", "d6"}) {
		t.Fatalf("groups = %+v", got)
	}
	// determinism: reversed doc order gives the same groups in the same order up to doc order inside a group
	rev := slices.Clone(docs)
	slices.Reverse(rev)
	got2 := f.topicGroups(rev)
	if len(got2) != 2 || got2[0].Docs[0] == "" {
		t.Fatalf("rev = %+v", got2)
	}
	for i := range got2 {
		a, b := slices.Clone(got[i].Docs), slices.Clone(got2[i].Docs)
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Fatalf("group %d differs: %v vs %v", i, a, b)
		}
	}
}

func TestSubsystemGroupBecomesOneSubsystemTopicCluster(t *testing.T) {
	f := &subsystemFeed{Members: []feedMember{{"s", "d1", 1}, {"s", "d2", 1}}}
	docs := []topics.Doc{{UID: "d1", Path: "a.md", Intent: "architecture"}, {UID: "d2", Path: "b.md", Intent: "specification"}}
	res, err := topics.Build(&topics.Input{Docs: docs, Groups: f.topicGroups(docs)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Clusters) != 1 || res.Clusters[0].Kind != topics.KindSubsystemTopic || len(res.Clusters[0].Members) != 2 {
		t.Fatalf("clusters = %+v", res.Clusters)
	}
}

func TestFeedIslandUndocumentedSubsystemStillAnIsland(t *testing.T) {
	f := &subsystemFeed{
		Subsystems: []feedSubsystem{{Key: "u"}},
		Members:    []feedMember{{"u", "d1", 1}, {"u", "d2", 1}},
	}
	subs, links := f.islandInput(nil)
	res := islands.Find(&islands.Input{Docs: []islands.Doc{{UID: "d1"}, {UID: "d2"}, {UID: "d3"}}, Subsystems: subs, Links: links})
	if len(res.Islands) != 1 || len(res.Islands[0].Docs) != 2 {
		t.Fatalf("islands = %+v", res.Islands)
	}
}

func TestFeedIslandMultiMembershipConnectsSubsystems(t *testing.T) {
	f := &subsystemFeed{
		Subsystems: []feedSubsystem{{Key: "a", Documented: true}, {Key: "b"}},
		Members:    []feedMember{{"a", "d1", 1}, {"b", "d1", 1}, {"b", "d2", 1}},
	}
	subs, links := f.islandInput(nil)
	res := islands.Find(&islands.Input{Docs: []islands.Doc{{UID: "d1"}, {UID: "d2"}}, Subsystems: subs, Links: links})
	if len(res.Islands) != 0 {
		t.Fatalf("a documented subsystem reached through d1 must cover d2: %+v", res.Islands)
	}
}

func TestFeedIslandInputKeepsExistingLinks(t *testing.T) {
	f := &subsystemFeed{Subsystems: []feedSubsystem{{Key: "a"}}, Members: []feedMember{{"a", "d1", 1}}}
	in := []islands.Link{{A: engine.Node{Kind: engine.NodeDoc, ID: "x"}, B: engine.Node{Kind: engine.NodeDoc, ID: "y"}, Tier: engine.Direct}}
	_, links := f.islandInput(in)
	if len(links) != 2 || links[0].Tier != engine.Direct {
		t.Fatalf("links = %+v", links)
	}
}

func TestFamilyScopeFromPrimaryIsDeterministic(t *testing.T) {
	f := &subsystemFeed{Members: []feedMember{{"b", "d1", 1}, {"a", "d1", 1}, {"a", "d2", 1}}}
	p := f.primary()
	docs := []families.Doc{{ID: "d1", Path: "x/guide.md"}, {ID: "d2", Path: "y/guide-v2.md"}, {ID: "d3", Path: "z/guide-old.md"}}
	scope := func(d *families.Doc) string { return p[d.ID] }
	got := families.Families(docs, scope)
	if len(got) != 1 || got[0].Scope != "a" || len(got[0].Members) != 2 {
		t.Fatalf("families = %+v", got)
	}
}
