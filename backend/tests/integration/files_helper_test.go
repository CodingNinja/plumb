package integration

import (
	"testing"

	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/storetest"
)

func newLayout(t testing.TB) files.Layout { return files.Layout{Base: t.TempDir()} }

// openFiles opens the data folder the way the daemon does and closes it with the test (a second Close is harmless
// to the caller: the tests that close it themselves ignore the cleanup error).
func openFiles(t testing.TB, l files.Layout) *files.Files {
	t.Helper()
	f, err := files.Open(t.Context(), l, files.Deps{Clock: storetest.NewClock(storetest.Epoch)})
	storetest.NoErr(t, err, "files.Open")
	t.Cleanup(func() { _ = f.Close() })
	return f
}
