// Package objects reads git objects, trees, the index and the worktree status through a contract.Runner
// (APP_DESIGN §10.2): ObjectReader (cat-file sessions, presence-gated in partial clones), TreeLister, IndexLister
// and StatusReader.
//
// Everything is parsed as bytes: NUL or newline separated records, split into fields by position, never by regular
// expression over human output. Object ids are 40 or 64 lowercase hex characters (SHA-1 or SHA-256 repositories).
// Results use the types of internal/core/repo.
package objects

import (
	"bytes"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/git/contract"
)

// Target is the repository a lister or reader works on.
type Target struct {
	Runner   contract.Runner
	Worktree string        // absolute path of the worktree (or the repository for a bare repo)
	Lane     contract.Lane // zero means P2
}

func (t Target) invocation(args ...string) contract.Invocation {
	return contract.Invocation{Worktree: t.Worktree, Args: args, Lane: t.Lane}
}

// errMalformed marks output that does not have the shape git documents.
var errMalformed = errors.New("unexpected git output")

func malformed(what string, record []byte) error {
	const shown = 80
	if len(record) > shown {
		record = record[:shown]
	}
	return fmt.Errorf("%w: %s: %q", errMalformed, what, record)
}

// cut splits b at the first sep.
func cut(b []byte, sep byte) (before, after []byte, found bool) {
	i := bytes.IndexByte(b, sep)
	if i < 0 {
		return b, nil, false
	}
	return b[:i], b[i+1:], true
}

func isHex(b []byte) bool {
	for _, c := range b {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return len(b) > 0
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != '0' {
			return false
		}
	}
	return true
}

// parseBlobID reads a blob id; git's all-zero id means "none" and returns the zero value.
func parseBlobID(b []byte) (core.ContentOID, error) {
	if allZero(b) && (len(b) == 40 || len(b) == 64) {
		return core.ContentOID{}, nil
	}
	oid, err := core.ParseContentOID(string(b))
	if err != nil {
		return core.ContentOID{}, malformed("object id", b)
	}
	return oid, nil
}

func parseObjectID(b []byte) (core.ObjectID, error) {
	if allZero(b) && (len(b) == 40 || len(b) == 64) {
		return core.ObjectID{}, nil
	}
	oid, err := core.ParseObjectID(string(b))
	if err != nil {
		return core.ObjectID{}, malformed("object id", b)
	}
	return oid, nil
}

func parseOctal(b []byte) (uint32, bool) {
	if len(b) == 0 || len(b) > 7 {
		return 0, false
	}
	var n uint32
	for _, c := range b {
		if c < '0' || c > '7' {
			return 0, false
		}
		n = n<<3 | uint32(c-'0')
	}
	return n, true
}

func parseDecimal(b []byte) (int64, bool) {
	if len(b) == 0 || len(b) > 18 {
		return 0, false
	}
	var n int64
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}

func parseRepoPath(b []byte) (core.RepoPath, error) {
	p, err := core.ParseRepoPath(string(bytes.TrimSuffix(b, []byte("/"))))
	if err != nil {
		return core.RepoPath{}, malformed("path", b)
	}
	return p, nil
}
