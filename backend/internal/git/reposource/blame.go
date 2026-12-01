package reposource

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"strconv"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// ErrBlameUnavailable means blame cannot be answered without contacting a promisor remote: the blob of the file at
// that commit is not stored locally, a blob in its history is missing, or the git binary cannot be told never to
// lazy-fetch (it predates contract.Recommended). It is an expected state in a partial clone, not a failure: callers
// treat it as "no attribution" and the pass goes on (S27).
var ErrBlameUnavailable = errors.New("reposource: blame unavailable (blob not stored locally)")

var _ repo.Blamer = (*local)(nil)

// Blame implements repo.Blamer with `git blame --porcelain` through the runner (the invocation contract applies: read
// only, GIT_NO_LAZY_FETCH, lane P3). It reads the commit's own tree, never the worktree file, so uncommitted edits do
// not show. lines bounds the work with -L; the zero range blames the whole file.
func (s *local) Blame(ctx context.Context, commit core.ObjectID, path core.RepoPath, lines repo.LineRange) iter.Seq2[repo.BlameLine, error] {
	if err := s.check(); err != nil {
		return failed[repo.BlameLine](err)
	}
	if commit.IsZero() || path.IsZero() || !lines.Valid() {
		return failed[repo.BlameLine](fmt.Errorf("reposource: blame %s:%s lines %d-%d: invalid arguments", commit, path, lines.Start, lines.End))
	}
	return func(yield func(repo.BlameLine, error) bool) {
		partial := s.facts.PartialClone || len(s.facts.PromisorRemotes) > 0
		blob, err := s.blameBlob(ctx, commit, path)
		if err != nil {
			yield(repo.BlameLine{}, err)
			return
		}
		if partial {
			// The file's own blob must be local, and git must be able to refuse a lazy fetch for the older blobs
			// blame walks through (GIT_NO_LAZY_FETCH, honoured from contract.Recommended).
			if _, avail, err := s.reader.ReadBlob(ctx, blob); err != nil {
				yield(repo.BlameLine{}, err)
				return
			} else if avail != repo.Present {
				yield(repo.BlameLine{}, fmt.Errorf("%w: %s:%s is %s", ErrBlameUnavailable, commit, path, avail))
				return
			}
			if ok, err := s.noLazyFetch(ctx); err != nil {
				yield(repo.BlameLine{}, err)
				return
			} else if !ok {
				yield(repo.BlameLine{}, fmt.Errorf("%w: git is older than %v and could lazy-fetch history blobs", ErrBlameUnavailable, contract.Recommended))
				return
			}
		}
		args := []string{"blame", "--porcelain"}
		if !lines.Whole() {
			args = append(args, "-L", strconv.Itoa(lines.Start)+","+strconv.Itoa(lines.End))
		}
		args = append(args, commit.String(), "--", path.String())
		inv := contract.Invocation{Worktree: s.facts.WorktreeRoot, Args: args, Lane: contract.P3}
		p := &porcelain{files: map[core.ObjectID]core.RepoPath{}}
		for record, err := range s.runner.Records(ctx, inv, '\n') {
			if err != nil {
				if partial {
					err = fmt.Errorf("%w: %w", ErrBlameUnavailable, err)
				}
				yield(repo.BlameLine{}, err)
				return
			}
			line, done, err := p.feed(record)
			if err != nil {
				yield(repo.BlameLine{}, err)
				return
			}
			if done && !yield(line, nil) {
				return
			}
		}
		if err := p.finish(); err != nil {
			yield(repo.BlameLine{}, err)
		}
	}
}

// blameBlob resolves the blob of path at commit from the tree (no blob is read).
func (s *local) blameBlob(ctx context.Context, commit core.ObjectID, path core.RepoPath) (core.ContentOID, error) {
	inv := contract.Invocation{
		Worktree: s.facts.WorktreeRoot,
		Args:     []string{"ls-tree", "-z", "--full-tree", commit.String(), "--", ":(literal)" + path.String()},
		Lane:     contract.P3,
	}
	for record, err := range s.runner.Records(ctx, inv, 0) {
		if err != nil {
			return core.ContentOID{}, err
		}
		meta, name, ok := bytes.Cut(record, []byte{'\t'})
		fields := bytes.Fields(meta)
		if !ok || len(fields) != 3 || string(name) != path.String() {
			continue
		}
		if string(fields[1]) != "blob" {
			return core.ContentOID{}, fmt.Errorf("reposource: blame %s:%s: not a file", commit, path)
		}
		oid, err := core.ParseContentOID(string(fields[2]))
		if err != nil {
			return core.ContentOID{}, fmt.Errorf("reposource: blame ls-tree: %w", err)
		}
		return oid, nil
	}
	return core.ContentOID{}, fmt.Errorf("reposource: blame %s:%s: %w", commit, path, fs.ErrNotExist)
}

// noLazyFetch reports whether the git binary honours GIT_NO_LAZY_FETCH across subprocesses.
func (s *local) noLazyFetch(ctx context.Context) (bool, error) {
	out, err := s.runner.Run(ctx, contract.Invocation{Worktree: s.facts.WorktreeRoot, Args: []string{"version"}, Lane: contract.P3})
	if err != nil {
		return false, err
	}
	v, err := contract.ParseVersion(string(out.Stdout))
	if err != nil {
		return false, err
	}
	return v.Compare(contract.Recommended) >= 0, nil
}

// porcelain is the state machine over `git blame --porcelain` records (newline-separated):
//
//	<commit> SP <origLine> SP <finalLine> [SP <groupSize>]   header, one per line of the file
//	<key> [SP <value>] ...                                   properties, only the first time a commit appears
//	TAB <content>                                            the line itself, always last
//
// "filename" is the commit's path for the line; later headers of the same commit reuse it. A record that starts with
// a TAB is content whatever it holds, so file text is never mistaken for a header.
type porcelain struct {
	files map[core.ObjectID]core.RepoPath // commit -> its filename property

	inLine bool
	cur    repo.BlameLine
}

// feed consumes one record; done reports that line is a complete BlameLine.
func (p *porcelain) feed(record []byte) (line repo.BlameLine, done bool, err error) {
	if !p.inLine {
		return repo.BlameLine{}, false, p.header(record)
	}
	if len(record) > 0 && record[0] == '\t' {
		p.inLine = false
		if p.cur.OrigPath.IsZero() {
			p.cur.OrigPath = p.files[p.cur.Commit]
		}
		if p.cur.OrigPath.IsZero() {
			return repo.BlameLine{}, false, fmt.Errorf("reposource: blame: no filename for %s", p.cur.Commit)
		}
		return p.cur, true, nil
	}
	key, value, _ := bytes.Cut(record, []byte{' '})
	if string(key) == "filename" {
		path, err := core.ParseRepoPath(string(value))
		if err != nil {
			return repo.BlameLine{}, false, fmt.Errorf("reposource: blame filename: %w", err)
		}
		p.files[p.cur.Commit] = path
	}
	return repo.BlameLine{}, false, nil
}

func (p *porcelain) header(record []byte) error {
	fields := bytes.Fields(record)
	if len(fields) < 3 || len(fields) > 4 {
		return fmt.Errorf("reposource: blame: unexpected header %q", clip(record))
	}
	commit, err := core.ParseObjectID(string(fields[0]))
	if err != nil {
		return fmt.Errorf("reposource: blame header: %w", err)
	}
	orig, err1 := strconv.Atoi(string(fields[1]))
	final, err2 := strconv.Atoi(string(fields[2]))
	if err := errors.Join(err1, err2); err != nil || orig < 1 || final < 1 {
		return fmt.Errorf("reposource: blame: bad line numbers in %q", clip(record))
	}
	p.cur = repo.BlameLine{Line: final, Commit: commit, OrigLine: orig, OrigPath: p.files[commit]}
	p.inLine = true
	return nil
}

func (p *porcelain) finish() error {
	if p.inLine {
		return errors.New("reposource: blame: output ended inside a line")
	}
	return nil
}

func clip(b []byte) []byte {
	const shown = 80
	if len(b) > shown {
		return b[:shown]
	}
	return b
}
