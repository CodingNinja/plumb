package index_test

import (
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

func openMeta(t *testing.T) *recindex.Meta {
	t.Helper()
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{
			Clock: storetest.NewClock(storetest.Epoch), Migrations: schema.Migrations(),
			Lane: infra.LaneOptions{Window: time.Millisecond},
		})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	m, err := recindex.NewMeta(db)
	storetest.NoErr(t, err, "NewMeta")
	return m
}

func TestMetaGetSet(t *testing.T) {
	t.Parallel()
	m := openMeta(t)
	ctx := t.Context()
	if _, ok, err := m.Get(ctx, recindex.MetaPipelineVersions); err != nil || ok {
		t.Fatalf("Get on a fresh index = ok %v, err %v; want absent", ok, err)
	}
	for _, want := range []string{`{"a":1}`, `{"a":2}`} {
		storetest.NoErr(t, m.Set(ctx, recindex.MetaPipelineVersions, want), "Set")
		got, ok, err := m.Get(ctx, recindex.MetaPipelineVersions)
		storetest.NoErr(t, err, "Get")
		if !ok || got != want {
			t.Fatalf("Get = %q, %v; want %q", got, ok, want)
		}
	}
}

func TestMetaRefusesOtherKeys(t *testing.T) {
	t.Parallel()
	m := openMeta(t)
	if err := m.Set(t.Context(), "epoch", "x"); err == nil {
		t.Fatal("Set(epoch) succeeded; want refused")
	}
	if _, _, err := m.Get(t.Context(), "epoch"); err == nil {
		t.Fatal("Get(epoch) succeeded; want refused")
	}
}

func TestNewMetaNeedsIndexDB(t *testing.T) {
	t.Parallel()
	if _, err := recindex.NewMeta(nil); err == nil {
		t.Fatal("NewMeta(nil) succeeded")
	}
}
