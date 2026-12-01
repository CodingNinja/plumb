package locator

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/repo"
)

func newDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFileIDSamePathOK(t *testing.T) {
	dir := newDir(t)
	loc := createFileID(dir)
	if loc.Kind != repo.LocatorFileID {
		t.Fatalf("kind = %q, want file_id", loc.Kind)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusOK || res.Path != dir || res.Stale {
		t.Fatalf("Resolve = %+v, %v; want ok at %s", res, err, dir)
	}
}

func TestFileIDRenameIsMissing(t *testing.T) {
	dir := newDir(t)
	loc := createFileID(dir)
	moved := filepath.Join(filepath.Dir(dir), "renamed")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusMissing || res.Path != "" {
		t.Fatalf("Resolve = %+v, %v; want missing", res, err)
	}
}

func TestFileIDReplacedDirectoryIsMissing(t *testing.T) {
	dir := newDir(t)
	loc := createFileID(dir)
	hold := dir + ".old"
	if err := os.Rename(dir, hold); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	// A new directory at the old path is a different directory, unless the file system recycled the inode.
	got, err := readIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	var want identity
	if err := json.Unmarshal(loc.Data, &want); err != nil {
		t.Fatal(err)
	}
	if got == want {
		t.Skip("file system recycled the inode")
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusMissing {
		t.Fatalf("Resolve = %+v, %v; want missing", res, err)
	}
}

func TestFileIDDeletedIsMissing(t *testing.T) {
	dir := newDir(t)
	loc := createFileID(dir)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusMissing {
		t.Fatalf("Resolve = %+v, %v; want missing", res, err)
	}
}

func TestFileIDDataRoundTrips(t *testing.T) {
	dir := newDir(t)
	loc := createFileID(dir)
	raw, err := json.Marshal(loc)
	if err != nil {
		t.Fatal(err)
	}
	var back repo.Locator
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Kind != loc.Kind || !bytes.Equal(back.Data, loc.Data) {
		t.Fatalf("round trip: got %+v, want %+v", back, loc)
	}
	res, err := Resolve(context.Background(), back, dir)
	if err != nil || res.Status != StatusOK {
		t.Fatalf("Resolve after round trip = %+v, %v", res, err)
	}
	var id identity
	if err := json.Unmarshal(back.Data, &id); err != nil || id.Version != identityVersion || id.ID == "" {
		t.Fatalf("decoded identity = %+v, %v", id, err)
	}
}

func TestPathOnly(t *testing.T) {
	dir := newDir(t)
	loc := repo.Locator{Kind: repo.LocatorPathOnly}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusOK || res.Path != dir {
		t.Fatalf("Resolve = %+v, %v; want ok", res, err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	res, err = Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusMissing {
		t.Fatalf("Resolve after delete = %+v, %v; want missing", res, err)
	}
}

func TestResolveRejectsBadLocators(t *testing.T) {
	dir := newDir(t)
	for name, loc := range map[string]repo.Locator{
		"unknown kind":   {Kind: "wat"},
		"empty kind":     {},
		"file id junk":   {Kind: repo.LocatorFileID, Data: []byte("nope")},
		"file id empty":  {Kind: repo.LocatorFileID},
		"file id no id":  {Kind: repo.LocatorFileID, Data: []byte(`{"v":1,"dev":3}`)},
		"file id future": {Kind: repo.LocatorFileID, Data: []byte(`{"v":9,"dev":3,"id":"a"}`)},
	} {
		if _, err := Resolve(context.Background(), loc, dir); !errors.Is(err, ErrInvalidLocator) {
			t.Errorf("%s: err = %v, want ErrInvalidLocator", name, err)
		}
	}
}

func TestResolveHonoursCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Resolve(ctx, repo.Locator{Kind: repo.LocatorPathOnly}, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestCreateErrors(t *testing.T) {
	dir := newDir(t)
	if _, err := Create(filepath.Join(dir, "absent")); err == nil {
		t.Error("Create of a missing path succeeded")
	}
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(file); err == nil {
		t.Error("Create of a file succeeded")
	}
}

func TestCreateThenResolveSamePath(t *testing.T) {
	dir := newDir(t)
	loc, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !loc.Kind.Valid() {
		t.Fatalf("kind %q is not valid", loc.Kind)
	}
	res, err := Resolve(context.Background(), loc, dir)
	if err != nil || res.Status != StatusOK || res.Path != dir {
		t.Fatalf("Resolve = %+v, %v; want ok", res, err)
	}
}

func TestSamePathLooksThroughSymlinks(t *testing.T) {
	dir := newDir(t)
	link := filepath.Join(filepath.Dir(dir), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("symlinks unavailable: ", err)
	}
	if !samePath(link, dir) || !samePath(filepath.Join(link, "gone"), filepath.Join(dir, "gone")) {
		t.Error("samePath should see through the symlink")
	}
	if samePath(dir, filepath.Join(dir, "x")) {
		t.Error("samePath matched different paths")
	}
}
