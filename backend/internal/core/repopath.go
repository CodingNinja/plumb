package core

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unique"
)

// ErrInvalidRepoPath reports a string that is not a valid repository-relative path.
var ErrInvalidRepoPath = errors.New("invalid repo path")

// RepoPath is a repository-relative path: `/`-separated on every OS, never absolute, with no empty, `.` or `..`
// elements and no NUL byte (the same rule as the Swift PlumbCore.RepoPath, made strict about empty and `.`
// elements, which git never produces). Values are interned, so comparing two paths with == is a pointer
// comparison. The zero value is the empty path and is only valid as "no path".
type RepoPath struct {
	h unique.Handle[string]
}

// ParseRepoPath validates s and returns it as a RepoPath.
func ParseRepoPath(s string) (RepoPath, error) {
	if s == "." || !fs.ValidPath(s) || strings.IndexByte(s, 0) >= 0 {
		return RepoPath{}, fmt.Errorf("%w: %q", ErrInvalidRepoPath, s)
	}
	return RepoPath{h: unique.Make(s)}, nil
}

// String returns the path as git prints it (`docs/a.md`), or "" for the zero value.
func (p RepoPath) String() string {
	if p.IsZero() {
		return ""
	}
	return p.h.Value()
}

// IsZero reports whether p is the zero value.
func (p RepoPath) IsZero() bool {
	return p.h == unique.Handle[string]{}
}

// Base returns the last element of the path (`a.md` for `docs/a.md`).
func (p RepoPath) Base() string {
	return path.Base(p.String())
}

// Ext returns the file name extension including the dot (`.md`), or "" when there is none.
func (p RepoPath) Ext() string {
	return path.Ext(p.String())
}

// Compare orders paths bytewise, the order git uses for tree entries' full paths; the zero value sorts first.
func (p RepoPath) Compare(q RepoPath) int {
	return strings.Compare(p.String(), q.String())
}

// MarshalText encodes the path as its string form.
func (p RepoPath) MarshalText() ([]byte, error) {
	return []byte(p.String()), nil
}

// UnmarshalText decodes and validates a path. An empty input decodes to the zero value.
func (p *RepoPath) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*p = RepoPath{}
		return nil
	}
	parsed, err := ParseRepoPath(string(text))
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}
