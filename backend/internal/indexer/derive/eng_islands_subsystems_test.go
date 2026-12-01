package derive

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/islands"
	"plumb.app/backend/internal/engines/topics"
)

func testFeed() *subsystemFeed {
	return &subsystemFeed{
		Subsystems: []feedSubsystem{{Key: "a", Documented: true}, {Key: "b"}},
		Members: []feedMember{
			{"a", "d1", 0.9}, {"a", "d2", 0.5}, {"a", "d3", 0.5}, {"b", "d1", 0.4}, {"b", "d3", 0.5}, {"b", "d4", 0.3},
		},
	}
}

func TestFeedPrimaryIsHighestWeightThenSmallestKey(t *testing.T) {
	p := testFeed().primary()
	if p["d1"] != "a" || p["d3"] != "a" || p["d4"] != "b" {
		t.Fatalf("primary = %v", p)
	}
}

func TestFeedTopicGroupsSplitByIntentFamily(t *testing.T) {
	docs := []topics.Doc{
		{UID: "d1", Intent: "architecture"}, {UID: "d2", Intent: "specification"}, {UID: "d3", Intent: "readme"},
		{UID: "d4", Intent: "architecture"},
	}
	got := testFeed().topicGroups(docs)
	// a: d1+d2 are design, d3 alone in guide; b: d4 alone.
	if len(got) != 1 || got[0].Kind != topics.KindSubsystemTopic || !slices.Equal(got[0].Docs, []string{"d1", "d2"}) {
		t.Fatalf("groups = %+v", got)
	}
}

func TestFeedIslandInputLinksMembersStructurally(t *testing.T) {
	subs, links := testFeed().islandInput(nil)
	if len(subs) != 2 || !subs[0].Documented || subs[1].Documented || len(links) != 6 {
		t.Fatalf("subs=%+v links=%d", subs, len(links))
	}
	if links[0].A != (engine.Node{Kind: engine.NodeSubsystem, ID: "a"}) || links[0].Tier != engine.Structural {
		t.Fatalf("link = %+v", links[0])
	}
	// the documented subsystem keeps its component from being an island
	res := islands.Find(&islands.Input{
		Docs:       []islands.Doc{{UID: "d1"}, {UID: "d2"}, {UID: "d3"}, {UID: "d4"}},
		Subsystems: subs, Links: links,
	})
	if len(res.Islands) != 0 {
		t.Fatalf("islands = %+v", res.Islands)
	}
}
