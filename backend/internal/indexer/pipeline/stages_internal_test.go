package pipeline

import (
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// An ordinary job while source tiers are pending may extract everything but the source files no tier indexed yet, so
// a user's change never runs the remaining symbol extraction in one go.
func TestIndexedMatchLeavesPendingSourceToTheTiers(t *testing.T) {
	t.Parallel()
	file := func(path string, k store.FileKind) *store.SnapshotFile {
		p, err := core.ParseRepoPath(path)
		if err != nil {
			t.Fatalf("path %q: %v", path, err)
		}
		return &store.SnapshotFile{Path: p, Kind: k}
	}
	var none *symbolPlan
	if none.indexedMatch() != nil {
		t.Fatal("no plan must mean no scope")
	}
	done := &symbolPlan{batches: []tier{{name: "referenced", paths: setOf([]string{"a.go"})}, {name: "source", paths: setOf([]string{"b.go"})}}, next: 1}
	m := done.indexedMatch()
	if m == nil {
		t.Fatal("tiers pending must scope the ordinary job")
	}
	for _, c := range []struct {
		f    *store.SnapshotFile
		want bool
	}{
		{file("README.md", store.FileKnowledge), true},
		{file("go.mod", store.FileManifest), true},
		{file("a.go", store.FileSource), true},  // its tier ran
		{file("b.go", store.FileSource), false}, // pending
		{file("c.go", store.FileSource), false}, // pending (the rest tier)
		{file("c_test.go", store.FileTest), false},
	} {
		if got := m(c.f); got != c.want {
			t.Errorf("match(%s) = %v, want %v", c.f.Path.String(), got, c.want)
		}
	}
	done.next = 2
	if done.indexedMatch() != nil {
		t.Fatal("no tier pending must mean no scope")
	}
}
