//go:build !(darwin && cgo)

package locator

import (
	"testing"

	"plumb.app/backend/internal/core/repo"
)

// TestCreateUsesFileID: without CoreFoundation (Linux, Windows, darwin without cgo) Create makes a file id locator.
func TestCreateUsesFileID(t *testing.T) {
	loc, err := Create(newDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Kind != repo.LocatorFileID {
		t.Fatalf("kind = %q, want file_id", loc.Kind)
	}
}
