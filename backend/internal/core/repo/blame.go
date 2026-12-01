package repo

import (
	"context"
	"iter"

	"plumb.app/backend/internal/core"
)

// Blamer attributes the lines of a file at a commit to the commits that last changed them (git blame). It is a
// separate interface from Source so that existing Sources keep compiling; a Source that can blame also implements
// Blamer, and callers that need it hold a Blamer that may be nil (no blame available). M5 implements it.
//
// Rules every implementation keeps, as on Source (S27):
//   - It is read-only: it never writes to the worktree, the git dir or the object store.
//   - It never fetches: in a partial clone it blames only through blobs present locally, and a missing blob ends the
//     iteration with an error wrapping the reason rather than downloading it.
//   - It is bounded (S10): lines limits the work to that range, and the iterator streams, so the caller may stop
//     early.
type Blamer interface {
	// Blame yields one BlameLine per line of path at commit within lines, in line order. An iterator yields at most
	// one non-nil error, as its last element.
	Blame(ctx context.Context, commit core.ObjectID, path core.RepoPath, lines LineRange) iter.Seq2[BlameLine, error]
}

// LineRange is an inclusive range of 1-based line numbers. The zero LineRange means the whole file.
type LineRange struct {
	Start, End int
}

// Whole reports whether r selects the whole file.
func (r LineRange) Whole() bool { return r.Start == 0 && r.End == 0 }

// Valid reports whether r is the whole file or 1 <= Start <= End.
func (r LineRange) Valid() bool { return r.Whole() || (r.Start >= 1 && r.Start <= r.End) }

// BlameLine is the origin of one line: Line in the blamed file came from OrigLine of OrigPath in Commit.
type BlameLine struct {
	Line     int
	Commit   core.ObjectID
	OrigPath core.RepoPath
	OrigLine int
}
