package snapshots

import (
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

func evalSymlinks(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	storetest.NoErr(t, err, "EvalSymlinks")
	return real
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(testsupport.ScratchGit(t, dir, args...))
}
