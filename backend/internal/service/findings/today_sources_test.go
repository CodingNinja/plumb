package findings

import (
	"context"
	"errors"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// resetTodaySources empties the registry for one test and restores it afterwards.
func resetTodaySources(t *testing.T) {
	t.Helper()
	todaySourcesMu.Lock()
	saved := todaySources
	todaySources = map[string]TodaySource{}
	todaySourcesMu.Unlock()
	t.Cleanup(func() {
		todaySourcesMu.Lock()
		todaySources = saved
		todaySourcesMu.Unlock()
	})
}

func TestTodaySourceNoSourceAddsNothing(t *testing.T) {
	resetTodaySources(t)
	out, err := extraEntries(context.Background(), nil, repo.RepoID{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("no source registered: got %d extra entries, want 0", len(out))
	}
}

func TestTodaySourceItemsAppendInNameOrder(t *testing.T) {
	resetTodaySources(t)
	mk := func(id string) []entry { return []entry{{item: gen.TodayItem{ItemID: id}}} }
	RegisterTodaySource("fp-45a", func(context.Context, kit.Runtime, repo.RepoID) ([]entry, error) { return mk("receipt"), nil })
	RegisterTodaySource("fp-43c", func(context.Context, kit.Runtime, repo.RepoID) ([]entry, error) { return mk("proposal"), nil })

	out, err := extraEntries(context.Background(), nil, repo.RepoID{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].item.ItemID != "proposal" || out[1].item.ItemID != "receipt" {
		t.Fatalf("got %+v, want proposal then receipt (sorted by source name)", out)
	}
}

func TestTodaySourceErrorIsReturned(t *testing.T) {
	resetTodaySources(t)
	want := errors.New("boom")
	RegisterTodaySource("bad", func(context.Context, kit.Runtime, repo.RepoID) ([]entry, error) { return nil, want })
	if _, err := extraEntries(context.Background(), nil, repo.RepoID{}); !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestTodaySourceDuplicateNamePanics(t *testing.T) {
	resetTodaySources(t)
	src := func(context.Context, kit.Runtime, repo.RepoID) ([]entry, error) { return nil, nil }
	RegisterTodaySource("dup", src)
	defer func() {
		if recover() == nil {
			t.Fatal("registering the same source name twice must panic")
		}
	}()
	RegisterTodaySource("dup", src)
}
