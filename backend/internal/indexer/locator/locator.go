package locator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"plumb.app/backend/internal/core/repo"
)

// Status is the outcome of resolving a Locator.
type Status string

// The resolution outcomes.
const (
	// StatusOK means the repository is at the stored path.
	StatusOK Status = "ok"
	// StatusMoved means the repository is at a different path (Resolution.Path).
	StatusMoved Status = "moved"
	// StatusMissing means the repository cannot be found.
	StatusMissing Status = "missing"
)

// Resolution is the result of Resolve.
type Resolution struct {
	Status Status
	// Path is where the repository is: the stored path for ok, the new path for moved, empty for missing.
	Path string
	// Stale reports that the platform asked for the locator to be recreated (a stale bookmark). Create again
	// from Path and store the result.
	Stale bool
}

// Errors returned by Create and Resolve. A repository that is gone is not an error: it resolves to StatusMissing.
var (
	// ErrInvalidLocator means the stored locator data cannot be read.
	ErrInvalidLocator = errors.New("locator: invalid locator")
	// ErrUnsupported means the locator kind cannot be resolved by this build (a bookmark on a build without cgo).
	ErrUnsupported = errors.New("locator: locator kind not supported by this build")
)

// identity is what a file id locator stores. Dev is the device (Unix) or volume serial number (Windows); ID is the
// lower-case hex of the inode (Unix, 8 bytes) or of the 128-bit file id (Windows).
type identity struct {
	Version int    `json:"v"`
	Dev     uint64 `json:"dev"`
	ID      string `json:"id"`
}

const identityVersion = 1

// Create returns the Locator for the directory at path. The path must exist.
func Create(path string) (repo.Locator, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return repo.Locator{}, fmt.Errorf("locator: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return repo.Locator{}, fmt.Errorf("locator: %w", err)
	}
	if !info.IsDir() {
		return repo.Locator{}, fmt.Errorf("locator: %s is not a directory", abs)
	}
	if loc, ok := createPlatform(abs); ok {
		return loc, nil
	}
	return createFileID(abs), nil
}

// createFileID returns a file id locator, or a path_only locator when no identity can be read.
func createFileID(abs string) repo.Locator {
	id, err := readIdentity(abs)
	if err != nil {
		return repo.Locator{Kind: repo.LocatorPathOnly}
	}
	data, err := json.Marshal(id)
	if err != nil {
		return repo.Locator{Kind: repo.LocatorPathOnly}
	}
	return repo.Locator{Kind: repo.LocatorFileID, Data: data}
}

// Resolve checks where the repository that loc was created for is now. storedPath is the path stored with it.
func Resolve(ctx context.Context, loc repo.Locator, storedPath string) (Resolution, error) {
	if err := ctx.Err(); err != nil {
		return Resolution{}, err
	}
	switch loc.Kind {
	case repo.LocatorFileID:
		return resolveFileID(loc.Data, storedPath)
	case repo.LocatorPathOnly:
		return resolvePathOnly(storedPath), nil
	case repo.LocatorBookmark, repo.LocatorBookmarkScoped:
		return resolvePlatform(loc, storedPath)
	default:
		return Resolution{}, fmt.Errorf("%w: kind %q", ErrInvalidLocator, loc.Kind)
	}
}

func resolvePathOnly(storedPath string) Resolution {
	info, err := os.Stat(storedPath)
	if err != nil || !info.IsDir() {
		return Resolution{Status: StatusMissing}
	}
	return Resolution{Status: StatusOK, Path: storedPath}
}

func resolveFileID(data []byte, storedPath string) (Resolution, error) {
	var want identity
	if err := json.Unmarshal(data, &want); err != nil || want.Version != identityVersion || want.ID == "" {
		return Resolution{}, fmt.Errorf("%w: file id data", ErrInvalidLocator)
	}
	got, err := readIdentity(storedPath)
	if err != nil || got != want {
		return Resolution{Status: StatusMissing}, nil
	}
	return Resolution{Status: StatusOK, Path: storedPath}, nil
}

// samePath reports whether a and b name the same location, looking through symlinks in the part that exists
// (macOS reports /private/var where a caller may have stored /var).
func samePath(a, b string) bool {
	return canonical(a) == canonical(b)
}

func canonical(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for cur := p; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}
