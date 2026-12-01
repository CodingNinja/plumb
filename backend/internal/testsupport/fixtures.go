package testsupport

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// markers are the profile folders whose presence identifies a fixtures root.
var markers = []string{"entropy-small", "entropy-edge"}

// FixturesRoot returns $PLUMB_FIXTURES if set, otherwise the first fixtures/
// directory found walking up from the module root that holds entropy-small or
// entropy-edge. Task worktrees sit in .worktrees/<id> inside the main checkout,
// so the walk finds the main checkout's fixtures/.
func FixturesRoot() (string, bool) {
	if explicit := os.Getenv("PLUMB_FIXTURES"); explicit != "" {
		return explicit, true
	}
	start := moduleRoot()
	for dir := start; ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, "fixtures")
		for _, marker := range markers {
			if info, err := os.Stat(filepath.Join(candidate, marker)); err == nil && info.IsDir() {
				return candidate, true
			}
		}
		if parent := filepath.Dir(dir); parent == dir {
			return "", false
		}
	}
}

// moduleRoot is the directory holding the nearest go.mod above the working
// directory (go test runs in the package directory), or the working directory
// itself, falling back to this source file's directory.
func moduleRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		_, file, _, _ := runtime.Caller(0)
		wd = filepath.Dir(file)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		if parent := filepath.Dir(dir); parent == dir {
			return wd
		}
	}
}

// ProfileFolder maps "small" and "entropy-small" to "entropy-small".
func ProfileFolder(profile string) string {
	if strings.HasPrefix(profile, "entropy-") {
		return profile
	}
	return "entropy-" + profile
}

func missingMessage(profile, name string) string {
	return "fixtures/" + ProfileFolder(profile) + "/" + name + " missing: run make fixtures"
}

// Fixture returns the path of fixtures/entropy-<profile>/<name>. When it is
// missing the test is skipped, or failed when PLUMB_REQUIRE_FIXTURES=1.
func Fixture(t testing.TB, profile, name string) string {
	t.Helper()
	if root, ok := FixturesRoot(); ok {
		path := filepath.Join(root, ProfileFolder(profile), name)
		if _, err := os.Lstat(path); err == nil {
			return path
		}
	}
	msg := missingMessage(profile, name)
	if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
		t.Fatal(msg)
	} else {
		t.Skip(msg)
	}
	return ""
}

// DataDir returns a fresh data directory under t.TempDir(), never the user's
// real application-support folder (APP_DESIGN §8.9: PLUMB_DATA_DIR in tests).
func DataDir(t testing.TB) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "plumb-data")
	//plumblint:ignore repowrite test helper writes only under t.TempDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}
