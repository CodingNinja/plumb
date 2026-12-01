package topology

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"iter"
	"path"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/git/contract"
)

// IgnoreOracle answers "is this path ignored?" with git itself (§10.1): one long-lived `git check-ignore --stdin
// -z -v -n` session, queried in batches, with answers cached per directory. Invalidate drops cached answers and
// restarts the session on the next query (decisions/m2-08-ignore-restart-on-invalidate.md). A path that matches
// no rule, or only a negated one, is not ignored. Safe for concurrent use; queries run one at a time.
type IgnoreOracle struct {
	runner   contract.Runner
	worktree string

	mu     sync.Mutex
	cache  map[string]map[string]bool // directory ("." for the root) -> base name -> ignored
	sess   contract.Session
	next   func() ([]byte, error, bool) //nolint:revive // iter.Pull2 shape: value, error, ok.
	stop   func()
	buf    []byte // bytes read from the session and not yet consumed
	closed bool
}

// NewIgnoreOracle returns an oracle for the worktree at the absolute path worktree. It starts no process until the
// first query that is not answered from the cache.
func NewIgnoreOracle(runner contract.Runner, worktree string) *IgnoreOracle {
	return &IgnoreOracle{runner: runner, worktree: worktree, cache: map[string]map[string]bool{}}
}

// Ignored answers for each path, in order. Directories are asked without a trailing slash; git looks at the
// worktree to see that they are directories.
func (o *IgnoreOracle) Ignored(ctx context.Context, paths []core.RepoPath) ([]bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return nil, errors.New("topology: ignore oracle is closed")
	}
	answers := make([]bool, len(paths))
	var missing []string
	seen := map[string]bool{}
	for _, p := range paths {
		s := p.String()
		if _, hit := o.lookup(s); !hit && !seen[s] {
			seen[s] = true
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		results, err := o.ask(ctx, missing)
		if err != nil {
			return nil, err
		}
		for i, s := range missing {
			o.store(s, results[i])
		}
	}
	for i, p := range paths {
		answers[i], _ = o.lookup(p.String())
	}
	return answers, nil
}

func split(p string) (dir, base string) {
	return path.Dir(p), path.Base(p)
}

func (o *IgnoreOracle) lookup(p string) (ignored, hit bool) {
	dir, base := split(p)
	ignored, hit = o.cache[dir][base]
	return ignored, hit
}

func (o *IgnoreOracle) store(p string, ignored bool) {
	dir, base := split(p)
	if o.cache[dir] == nil {
		o.cache[dir] = map[string]bool{}
	}
	o.cache[dir][base] = ignored
}

// Invalidate forgets answers for dir and everything below it ("" or "." means the whole repository) and makes
// the next query start a fresh git process, so edits to a .gitignore (or .git/info/exclude) are seen.
func (o *IgnoreOracle) Invalidate(dir string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	dir = strings.Trim(path.Clean(dir), "/")
	for d := range o.cache {
		if dir == "" || dir == "." || d == dir || strings.HasPrefix(d, dir+"/") {
			delete(o.cache, d)
		}
	}
	o.drop()
}

// Close stops the git process. Later queries fail.
func (o *IgnoreOracle) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closed = true
	o.drop()
	return nil
}

// drop closes the session, if any. The next ask opens a new one.
func (o *IgnoreOracle) drop() {
	if o.stop != nil {
		o.stop()
	}
	if o.sess != nil {
		_ = o.sess.Close()
	}
	o.sess, o.next, o.stop, o.buf = nil, nil, nil, nil
}

func (o *IgnoreOracle) open(sessionCtx context.Context) error {
	if o.sess != nil {
		return nil
	}
	// The session outlives the query that opened it, so sessionCtx must not be cancelled with that query.
	sess, err := o.runner.OpenSession(sessionCtx, contract.Invocation{
		Worktree: o.worktree,
		Args:     []string{"check-ignore", "--stdin", "-z", "-v", "-n"},
	})
	if err != nil {
		return err
	}
	o.sess = sess
	o.next, o.stop = iter.Pull2(sess.Records())
	return nil
}

// fieldsPerPath is what -v -z prints per path: source, line number, pattern, path.
const fieldsPerPath = 4

// ask sends one batch and reads one answer per path. Any failure drops the session: its state is unknown.
func (o *IgnoreOracle) ask(ctx context.Context, paths []string) (results []bool, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := o.open(context.WithoutCancel(ctx)); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			o.drop()
		}
	}()
	// A cancelled query cannot interrupt a blocked read, so closing the session does it.
	sess := o.sess
	unhook := context.AfterFunc(ctx, func() { _ = sess.Close() })
	defer unhook()

	var req bytes.Buffer
	for _, p := range paths {
		req.WriteString(p)
		req.WriteByte(0)
	}
	if err := sess.Send(req.Bytes()); err != nil {
		return nil, ctxOr(ctx, err)
	}
	want := fieldsPerPath * len(paths)
	var fields [][]byte
	for {
		fields, o.buf = takeFields(o.buf, fields, want)
		if len(fields) >= want {
			break
		}
		chunk, rerr, ok := o.next()
		if rerr != nil {
			return nil, ctxOr(ctx, rerr)
		}
		if !ok {
			return nil, ctxOr(ctx, errors.New("topology: check-ignore ended unexpectedly"))
		}
		o.buf = append(o.buf, chunk...)
	}
	results = make([]bool, len(paths))
	for i, p := range paths {
		rec := fields[i*fieldsPerPath : (i+1)*fieldsPerPath]
		if got := string(rec[3]); got != p {
			return nil, fmt.Errorf("topology: check-ignore answered %q for %q", got, p)
		}
		results[i] = len(rec[0]) > 0 && !bytes.HasPrefix(rec[2], []byte("!"))
	}
	return results, nil
}

// ctxOr prefers the context's own error when the query was cancelled.
func ctxOr(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	return err
}

// takeFields moves complete NUL-terminated fields from buf onto fields until there are want of them.
func takeFields(buf []byte, fields [][]byte, want int) (out [][]byte, rest []byte) {
	for len(fields) < want {
		i := bytes.IndexByte(buf, 0)
		if i < 0 {
			break
		}
		fields = append(fields, bytes.Clone(buf[:i]))
		buf = buf[i+1:]
	}
	return fields, buf
}
