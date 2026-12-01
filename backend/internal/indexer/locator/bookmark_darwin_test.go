//go:build darwin && cgo

package locator

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/repo"
)

func TestBookmarkCreateKind(t *testing.T) {
	loc, err := Create(newDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Kind != repo.LocatorBookmarkScoped && loc.Kind != repo.LocatorBookmark {
		t.Fatalf("kind = %q, want a bookmark kind", loc.Kind)
	}
	if len(loc.Data) == 0 {
		t.Fatal("empty bookmark data")
	}
	t.Logf("kind on this machine: %s", loc.Kind)
}

func TestBookmarkSamePathOK(t *testing.T) {
	dir := newDir(t)
	loc, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusOK || res.Path != dir {
		t.Fatalf("Resolve = %+v, %v; want ok", res, err)
	}
}

func TestBookmarkRenameIsMoved(t *testing.T) {
	dir := newDir(t)
	loc, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(filepath.Dir(dir), "renamed")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusMoved || !samePath(res.Path, moved) {
		t.Fatalf("Resolve = %+v; want moved to %s", res, moved)
	}
	// The registry stores the new path; the same bookmark then reads ok.
	res, err = Resolve(context.Background(), loc, res.Path)
	if err != nil || res.Status != StatusOK {
		t.Fatalf("Resolve at new path = %+v, %v; want ok", res, err)
	}
}

func TestBookmarkDeletedIsMissing(t *testing.T) {
	dir := newDir(t)
	loc, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusMissing {
		t.Fatalf("Resolve = %+v, %v; want missing", res, err)
	}
}

func TestBookmarkKindsBothResolve(t *testing.T) {
	dir := newDir(t)
	cpath := dir
	for _, scoped := range []bool{true, false} {
		loc, ok := createBookmarkKind(cpath, scoped)
		if !ok {
			t.Logf("scoped=%v: not creatable here", scoped)
			continue
		}
		res, err := Resolve(context.Background(), loc, dir)
		if err != nil || res.Status != StatusOK {
			t.Errorf("%s: Resolve = %+v, %v; want ok", loc.Kind, res, err)
		}
	}
}

func TestBookmarkBadData(t *testing.T) {
	dir := newDir(t)
	for _, kind := range []repo.LocatorKind{repo.LocatorBookmark, repo.LocatorBookmarkScoped} {
		if _, err := Resolve(context.Background(), repo.Locator{Kind: kind}, dir); err == nil {
			t.Errorf("%s: empty data resolved", kind)
		}
		if _, err := Resolve(context.Background(), repo.Locator{Kind: kind, Data: []byte("not a bookmark")}, dir); err == nil {
			t.Errorf("%s: junk data resolved", kind)
		}
	}
}

func TestBookmarkLocatorRoundTrips(t *testing.T) {
	dir := newDir(t)
	loc, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(loc)
	if err != nil {
		t.Fatal(err)
	}
	var back repo.Locator
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(context.Background(), back, dir)
	if err != nil || res.Status != StatusOK {
		t.Fatalf("Resolve after round trip = %+v, %v", res, err)
	}
}
