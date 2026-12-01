package cache_test

import (
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/records/cache"
	schema "plumb.app/backend/internal/store/schema/cache"
)

func TestPicksCountEveryPrefix(t *testing.T) {
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "cache.sqlite"), infra.KindCache, infra.OpenOptions{Clock: clock.System{}, Migrations: schema.Migrations()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	p, err := cache.NewPicks(db)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	for i, pick := range []store.SearchPick{
		{RepoID: "r1", Query: "Palette", ItemID: "d1#palette", Kind: "section", LastAt: at},
		{RepoID: "r1", Query: "  pal  ", ItemID: "d1#palette", Kind: "section", LastAt: at.Add(time.Minute)},
		{RepoID: "r1", Query: "pa", ItemID: "d2", Kind: "doc", LastAt: at.Add(2 * time.Minute)},
		{RepoID: "r2", Query: "palette", ItemID: "x", Kind: "doc", LastAt: at},
	} {
		if err := p.RecordPick(t.Context(), pick); err != nil {
			t.Fatalf("pick %d: %v", i, err)
		}
	}
	got, err := p.Picks(t.Context(), "r1", "PA")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ItemID != "d2" || got[1].ItemID != "d1#palette" || got[1].Count != 2 {
		t.Fatalf("pa: %+v", got)
	}
	if got, _ := p.Picks(t.Context(), "r1", "palet"); len(got) != 1 || got[0].Count != 1 || !got[0].LastAt.Equal(at) {
		t.Fatalf("palet: %+v", got)
	}
	if got, _ := p.Picks(t.Context(), "r1", "palettes"); len(got) != 0 {
		t.Fatalf("longer than any pick: %+v", got)
	}
}
