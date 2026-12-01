package change_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/watch"
)

func TestConstantsMatchWatch(t *testing.T) {
	if change.Latency != watch.DefaultLatency {
		t.Errorf("Latency = %v, watch.DefaultLatency = %v", change.Latency, watch.DefaultLatency)
	}
	if change.MaxExclusions != watch.MaxExclusions {
		t.Errorf("MaxExclusions = %d, watch.MaxExclusions = %d", change.MaxExclusions, watch.MaxExclusions)
	}
}

func TestCheckpointMirrorsResume(t *testing.T) {
	r := watch.Resume{EventID: 42, Volumes: []string{"v"}}
	c := change.Checkpoint(r) // a conversion compiles only while the fields match
	if c.EventID != 42 || !slices.Equal(c.Volumes, r.Volumes) {
		t.Errorf("Checkpoint(%+v) = %+v", r, c)
	}
}

func TestEnums(t *testing.T) {
	for _, k := range []change.JobKind{"fast", "deep", "subtree", "storm", "snapshot_switch", "git_metadata", "relocate", "replay_impossible"} {
		if !k.Valid() {
			t.Errorf("JobKind(%q).Valid() = false", k)
		}
	}
	for _, tr := range []change.Trigger{"launch", "wake", "mount", "periodic", "daily"} {
		if !tr.Valid() {
			t.Errorf("Trigger(%q).Valid() = false", tr)
		}
	}
	if change.JobKind("").Valid() || change.Trigger("hourly").Valid() {
		t.Error("unknown values reported valid")
	}
}

func TestGitMetadataSignalsIsACopy(t *testing.T) {
	s := change.GitMetadataSignals()
	s[0] = "changed"
	if change.GitMetadataSignals()[0] != "HEAD" {
		t.Error("GitMetadataSignals shares its backing array")
	}
}
