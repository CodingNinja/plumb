// Package outline is the knowledge outline of history (indexing-limits.md 7): which commits added, renamed or
// deleted a knowledge file, and when, over all history, whatever window the full walk reads. It gives each document
// its real origin (first seen), so ages and "Created" dates are right on a repository whose walk stops at an edge.
package outline

import (
	"context"
	"encoding/json/v2"
	"iter"
	"sort"
	"time"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/history"
)

// Doc is one knowledge file's origin and last change, following renames.
type Doc struct {
	// Path is the file's newest known path.
	Path string `json:"path"`
	// FirstCommit and FirstAt are when the file (or the file it was renamed from) first appeared.
	FirstCommit string    `json:"first_commit"`
	FirstAt     time.Time `json:"first_at"`
	// LastCommit and LastAt are the newest commit that changed it.
	LastCommit string    `json:"last_commit"`
	LastAt     time.Time `json:"last_at"`
	// Deleted is true when its newest change removed it.
	Deleted bool `json:"deleted,omitempty"`
	// RenamedFrom lists its earlier paths, newest first.
	RenamedFrom []string `json:"renamed_from,omitempty"`
}

// Result is a finished outline.
type Result struct {
	Docs []Doc `json:"docs"`
	// Commits is how many commits touched a knowledge file.
	Commits int `json:"commits"`
	// Newest is the newest of those commits ("" when none): the outline is unchanged while it is.
	Newest string `json:"newest"`
}

// Source streams the outline's commits, newest first.
type Source interface {
	Outline(ctx context.Context) iter.Seq2[history.Entry, error]
}

// Collect reads the whole stream (cancelled with ctx) and builds the result. Memory is bounded by the commits that
// touch knowledge files, few even on the kernel.
func Collect(ctx context.Context, src iter.Seq2[history.Entry, error]) (Result, error) {
	var entries []history.Entry
	for e, err := range src {
		if err != nil {
			return Result{}, err
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		entries = append(entries, e)
	}
	return Build(entries), nil
}

// Build replays the commits oldest first (entries are newest first, as git prints them).
func Build(newestFirst []history.Entry) Result {
	byPath := map[string]*Doc{}
	for i := len(newestFirst) - 1; i >= 0; i-- {
		e := newestFirst[i]
		at, oid := e.Commit.CommittedAt, e.Commit.OID.String()
		for _, f := range e.Files {
			p := f.Path.String()
			switch f.Status {
			case repo.Renamed, repo.Copied:
				old := byPath[f.OldPath.String()]
				d := &Doc{Path: p, FirstCommit: oid, FirstAt: at}
				if old != nil && f.Status == repo.Renamed {
					*d = *old
					d.Path, d.Deleted = p, false
					d.RenamedFrom = append([]string{f.OldPath.String()}, old.RenamedFrom...)
					delete(byPath, f.OldPath.String())
				}
				d.LastCommit, d.LastAt = oid, at
				byPath[p] = d
			case repo.Deleted:
				if d := byPath[p]; d != nil {
					d.LastCommit, d.LastAt, d.Deleted = oid, at, true
				}
			default: // added, modified, type change
				d := byPath[p]
				if d == nil || d.Deleted {
					// first seen, or back after a delete: a new file at the same path
					d = &Doc{Path: p, FirstCommit: oid, FirstAt: at}
					byPath[p] = d
				}
				d.LastCommit, d.LastAt = oid, at
			}
		}
	}
	res := Result{Commits: len(newestFirst), Docs: make([]Doc, 0, len(byPath))}
	if len(newestFirst) > 0 {
		res.Newest = newestFirst[0].Commit.OID.String()
	}
	for _, d := range byPath {
		res.Docs = append(res.Docs, *d)
	}
	sort.Slice(res.Docs, func(i, j int) bool { return res.Docs[i].Path < res.Docs[j].Path })
	return res
}

// Encode renders the result as the JSON the index keeps.
func (r Result) Encode() (string, error) {
	b, err := json.Marshal(r, json.Deterministic(true))
	return string(b), err
}

// Decode reads what Encode wrote; ok is false for an unreadable value.
func Decode(raw string) (r Result, ok bool) {
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return Result{}, false
	}
	return r, true
}
