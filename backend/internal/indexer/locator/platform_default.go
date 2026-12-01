//go:build !(darwin && cgo)

package locator

import (
	"fmt"

	"plumb.app/backend/internal/core/repo"
)

// createPlatform has no platform locator on this build: Create falls back to a file id.
func createPlatform(string) (repo.Locator, bool) { return repo.Locator{}, false }

// resolvePlatform cannot read a bookmark without CoreFoundation.
func resolvePlatform(loc repo.Locator, _ string) (Resolution, error) {
	return Resolution{}, fmt.Errorf("%w: %q needs macOS built with cgo", ErrUnsupported, loc.Kind)
}
