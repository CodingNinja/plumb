package index

import (
	"encoding/base64"
	"fmt"
	"strings"

	"plumb.app/backend/internal/store"
)

// A cursor is "ix1." and the unpadded URL-safe base64 of the list's name and the last sort key's parts, separated
// by NUL. It holds a sort key, never a row id (S8), and names its list, so a cursor from one list is rejected by
// another (S9).
const cursorPrefix = "ix1."

// The lists that issue cursors.
const (
	listWorktrees     = "worktrees"
	listRefs          = "refs"
	listCommits       = "commits"
	listCommitFiles   = "commit_files"
	listSnapshots     = "snapshots"
	listSnapshotFiles = "snapshot_files"
)

func encodeCursor(list string, parts ...string) store.Cursor {
	raw := strings.Join(append([]string{list}, parts...), "\x00")
	return store.Cursor(cursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(raw)))
}

// decodeCursor returns the key parts of c for list; the empty cursor has none. It fails with ErrInvalidCursor for
// anything this package did not issue for list, with the given number of parts.
func decodeCursor(c store.Cursor, list string, parts int) ([]string, error) {
	if c == "" {
		return nil, nil
	}
	bad := func() ([]string, error) { return nil, fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(c)) }
	enc, ok := strings.CutPrefix(string(c), cursorPrefix)
	if !ok {
		return bad()
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return bad()
	}
	got := strings.Split(string(raw), "\x00")
	if len(got) != parts+1 || got[0] != list {
		return bad()
	}
	return got[1:], nil
}
