// Package reposource is the v1 implementation of core/repo.Source (AM1 S27): the one reader of repositories for the
// indexer and every later engine. It composes the discovery facts reader, the object reader, the history walker and
// the topology readers, and it reads worktree files itself through an os.Root opened read-only on the worktree.
//
// Rules it keeps (repo.Source documents them; this package enforces them):
//   - no network and no lazy fetch: ReadBlob is presence-gated in a partial clone and answers blob_unavailable;
//   - no writes anywhere;
//   - a placeholder (dataless) file is never opened: ReadFile reports Dataless from metadata alone, and an unmounted
//     volume is reported as OfflineVolume before anything is touched;
//   - a path that is in the tree of a sparse checkout but absent on disk is NotCheckedOut, never "deleted";
//   - lists are iterators that stream; a consumer that stops early ends the underlying git process (the runner reaps
//     it before the iterator returns), and nothing buffers a whole history or tree (S10).
//
// The Source Open returns also implements io.Closer: Close releases the cat-file sessions.
package reposource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/discovery"
	"plumb.app/backend/internal/git/history"
	"plumb.app/backend/internal/git/objects"
	"plumb.app/backend/internal/git/topology"
	"plumb.app/backend/internal/watch/volumes"
)

// MaxFileSize bounds what ReadFile reads (S10): a larger file is an error, not an allocation.
const MaxFileSize = 64 << 20

// Errors ReadFile can return.
var (
	// ErrUnknownWorktree means the path is not one of the repository's worktrees.
	ErrUnknownWorktree = errors.New("reposource: not a worktree of this repository")
	// ErrNotRegular means the path is not a regular file (a directory, a device, a socket).
	ErrNotRegular = errors.New("reposource: not a regular file")
	// ErrFileTooLarge means the file is bigger than MaxFileSize.
	ErrFileTooLarge = errors.New("reposource: file too large")
	// ErrClosed is returned after Close.
	ErrClosed = errors.New("reposource: closed")
	// ErrFirstParentNeedsTips is returned by Commits for FirstParent with no Tips: a first-parent chain starts at a tip.
	ErrFirstParentNeedsTips = errors.New("reposource: FirstParent needs at least one tip")
)

// Volumes answers the two questions about the file system that git cannot.
type Volumes interface {
	// IsPlaceholder reports, from metadata only, whether the file at the absolute path is a dataless or
	// recall-on-data-access placeholder.
	IsPlaceholder(path string) (bool, error)
	// Availability reports OfflineVolume when the volume holding root is unmounted, else Present.
	Availability(root string) repo.Availability
}

// SystemVolumes is Volumes over the real file system (watch/volumes).
type SystemVolumes struct{}

// IsPlaceholder implements Volumes.
func (SystemVolumes) IsPlaceholder(path string) (bool, error) { return volumes.IsPlaceholder(path) }

// Availability implements Volumes.
func (SystemVolumes) Availability(root string) repo.Availability { return volumes.Availability(root) }

// Deps is everything Open needs.
type Deps struct {
	// Runner runs git for this repository (required).
	Runner contract.Runner
	// Executable is the discovered git; it decides, for a repository with a promisor remote, whether the lazy-fetch
	// guard is honoured (V31) or reads must be presence-gated.
	Executable contract.Executable
	// Root is any path inside the repository: its worktree, or a bare repository directory.
	Root string
	// Volumes defaults to SystemVolumes.
	Volumes Volumes
	// Clock times the guard probe for the log; nil means clock.System.
	Clock clock.Clock
	// Logger may be nil.
	Logger *slog.Logger
}

type local struct {
	runner  contract.Runner
	root    string
	vols    Volumes
	log     *slog.Logger
	facts   repo.Facts // as read by Open: what the walker, lister and differ were built over
	reader  *objects.Reader
	lister  *objects.TreeLister
	walker  *history.Walker
	differ  *history.TreeDiffer
	counter *history.LineCounter
	refs    topology.RefReader
	trees   topology.WorktreeReader
	emptyID core.ObjectID

	mu     sync.Mutex
	fresh  *repo.Facts         // the facts of the last Facts call; Shallow can flip under a long-lived Source (git fetch --unshallow)
	known  map[string]struct{} // worktree paths seen so far
	closed bool
}

var (
	_ repo.Source = (*local)(nil)
	_ io.Closer   = (*local)(nil)
)

// Open reads the repository's facts and returns its Source.
func Open(ctx context.Context, deps Deps) (repo.Source, error) { //nolint:gocritic // hugeParam: built once per repository.
	if deps.Runner == nil {
		return nil, errors.New("reposource: no runner")
	}
	if deps.Root == "" {
		return nil, errors.New("reposource: no root")
	}
	if deps.Volumes == nil {
		deps.Volumes = SystemVolumes{}
	}
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	facts, err := discovery.NewFactsReader(deps.Runner).Read(ctx, deps.Root)
	if err != nil {
		return nil, fmt.Errorf("reposource: facts of %s: %w", deps.Root, err)
	}
	gate := facts.PartialClone
	if !gate && len(facts.PromisorRemotes) > 0 {
		started := deps.Clock.Now()
		probe := discovery.RunLazyFetchProbe(ctx, deps.Executable)
		gate = objects.GateRequired(&facts, probe.Guard == discovery.GuardPresenceOnly)
		deps.Logger.DebugContext(ctx, "lazy-fetch guard probed", "guard", string(probe.Guard), "gated", gate,
			"took", deps.Clock.Now().Sub(started))
	}
	target := objects.Target{Runner: deps.Runner, Worktree: facts.WorktreeRoot, Lane: contract.P3}
	s := &local{
		runner: deps.Runner,
		root:   deps.Root,
		vols:   deps.Volumes,
		log:    deps.Logger,
		facts:  facts,
		// The reader outlives Open's context: Close ends its sessions.
		reader:  objects.NewReader(context.WithoutCancel(ctx), target, objects.ReaderOptions{Gate: gate}),
		lister:  objects.NewTreeLister(target, facts.PartialClone),
		walker:  history.NewWalker(deps.Runner, facts),
		differ:  history.NewTreeDiffer(deps.Runner, facts.WorktreeRoot, facts.PartialClone),
		counter: history.NewLineCounter(deps.Runner, facts.WorktreeRoot, facts.PartialClone),
		refs:    topology.RefReader{Runner: deps.Runner, Worktree: facts.WorktreeRoot},
		trees:   topology.WorktreeReader{Runner: deps.Runner, Worktree: facts.WorktreeRoot},
		known:   map[string]struct{}{facts.WorktreeRoot: {}},
	}
	s.emptyID = emptyTree(facts.ObjectFormat)
	return s, nil
}

// emptyTree is the id of the empty tree, which a zero base of Diff stands for.
func emptyTree(f repo.ObjectFormat) core.ObjectID {
	s := "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	if f == repo.SHA256 {
		s = "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"
	}
	id, err := core.ParseObjectID(s)
	if err != nil {
		return core.ObjectID{}
	}
	return id
}

// Close ends the cat-file sessions. Later calls that need git fail with ErrClosed.
func (s *local) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.reader.Close()
	return nil
}

func (s *local) check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	return nil
}

func failed[T any](err error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		yield(zero, err)
	}
}

// Facts reads the repository's facts again on every call: a repository can be unshallowed or deepened while the
// Source lives, and the ingest has to see that to re-walk history (decisions/m3b-25-fresh-facts.md). If the read
// fails after Open succeeded, the last facts seen are returned.
func (s *local) Facts(ctx context.Context) (repo.Facts, error) {
	if err := s.check(); err != nil {
		return repo.Facts{}, err
	}
	f, err := discovery.NewFactsReader(s.runner).Read(ctx, s.root)
	s.mu.Lock()
	switch {
	case err == nil:
		s.fresh = &f
	case s.fresh != nil:
		f = *s.fresh
	default:
		f = s.facts
	}
	s.mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			return repo.Facts{}, fmt.Errorf("reposource: facts of %s: %w", s.root, err)
		}
		s.log.WarnContext(ctx, "reposource: facts not re-read, using the last ones", "root", s.root, "err", err)
	}
	f.PromisorRemotes = slices.Clone(f.PromisorRemotes)
	return f, nil
}

func (s *local) Worktrees(ctx context.Context) ([]repo.Worktree, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	list, err := s.trees.List(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	for _, w := range list {
		s.known[w.Path] = struct{}{}
	}
	s.mu.Unlock()
	return list, nil
}

func (s *local) Refs(ctx context.Context) iter.Seq2[repo.Ref, error] {
	if err := s.check(); err != nil {
		return failed[repo.Ref](err)
	}
	return func(yield func(repo.Ref, error) bool) {
		refs, err := s.refs.Refs(ctx)
		if err != nil {
			yield(repo.Ref{}, err)
			return
		}
		for _, r := range refs {
			if !yield(r, nil) {
				return
			}
		}
	}
}

// Commits walks r. Empty Tips means every branch, remote branch and tag (the cold walk, default branch first);
// otherwise the commits reachable from Tips and not from Exclude. FirstParent keeps only commits on the first-parent
// chains of Tips (git decides, via rev-list --first-parent; empty Tips is ErrFirstParentNeedsTips); MaxCount stops early.
func (s *local) Commits(ctx context.Context, r repo.Range) iter.Seq2[repo.Commit, error] {
	if err := s.check(); err != nil {
		return failed[repo.Commit](err)
	}
	return func(yield func(repo.Commit, error) bool) {
		if r.FirstParent && len(r.Tips) == 0 {
			yield(repo.Commit{}, ErrFirstParentNeedsTips)
			return
		}
		var entries iter.Seq2[history.Entry, error]
		if len(r.Tips) == 0 {
			entries = s.walker.ColdWalk(ctx)
		} else {
			entries = s.walker.Incremental(ctx, r.Tips, r.Exclude)
		}
		var chain map[core.ObjectID]struct{}
		if r.FirstParent {
			var err error
			if chain, err = s.firstParentIDs(ctx, r); err != nil {
				yield(repo.Commit{}, err)
				return
			}
		}
		n := 0
		for e, err := range entries {
			if err != nil {
				yield(repo.Commit{}, err)
				return
			}
			if chain != nil {
				if _, on := chain[e.Commit.OID]; !on {
					continue
				}
				delete(chain, e.Commit.OID)
			}
			c := e.Commit
			c.Files, c.FilesKnown = e.Files, true
			if !yield(c, nil) {
				return
			}
			n++
			if r.MaxCount > 0 && n >= r.MaxCount {
				return
			}
			if chain != nil && len(chain) == 0 {
				return
			}
		}
	}
}

// firstParentIDs asks git itself (rev-list --first-parent) which commits lie on the first-parent chains of r.Tips, so
// the answer does not depend on the order the log walk emits commits in (skewed commit dates). It holds one id per
// such commit, at most MaxCount of them when that is set; commit bodies and diffs are never buffered.
func (s *local) firstParentIDs(ctx context.Context, r repo.Range) (map[core.ObjectID]struct{}, error) {
	args := []string{"rev-list", "--first-parent"}
	if r.MaxCount > 0 {
		args = append(args, "--max-count="+strconv.Itoa(r.MaxCount))
	}
	for _, t := range r.Tips {
		args = append(args, t.String())
	}
	for _, x := range r.Exclude {
		args = append(args, "^"+x.String())
	}
	args = append(args, "--")
	inv := contract.Invocation{Worktree: s.facts.WorktreeRoot, Args: args, Lane: contract.P3}
	ids := map[core.ObjectID]struct{}{}
	for record, err := range s.runner.Records(ctx, inv, '\n') {
		if err != nil {
			return nil, err
		}
		if len(record) == 0 {
			continue
		}
		oid, err := core.ParseObjectID(string(record))
		if err != nil {
			return nil, fmt.Errorf("reposource: rev-list --first-parent: %w", err)
		}
		ids[oid] = struct{}{}
	}
	return ids, nil
}

func (s *local) Diff(ctx context.Context, base, tip core.ObjectID) iter.Seq2[repo.FileChange, error] {
	if err := s.check(); err != nil {
		return failed[repo.FileChange](err)
	}
	if base.IsZero() {
		base = s.emptyID
	}
	return s.differ.Changes(ctx, base.String(), tip.String())
}

// LineCounts returns the changed lines of the listed commits (in history order) against their first parent: one
// batched `git diff-tree --stdin --numstat` per few hundred commits that reads every changed file except the paths
// each commit lists in Skip (history.LineCounter). Nothing is counted in a partial clone. The indexer skips the files
// of the kinds it keeps no counts for, so their content is never read. It is an extension of repo.Source that the
// indexer finds by type assertion.
func (s *local) LineCounts(ctx context.Context, wanted []history.CommitChanges) (map[core.ObjectID][]repo.FileChange, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	return s.counter.Count(ctx, wanted)
}

func (s *local) Tree(ctx context.Context, commit core.ObjectID) iter.Seq2[repo.TreeEntry, error] {
	if err := s.check(); err != nil {
		return failed[repo.TreeEntry](err)
	}
	return s.lister.List(ctx, commit)
}

func (s *local) Status(ctx context.Context, worktree string) iter.Seq2[repo.StatusEntry, error] {
	if err := s.check(); err != nil {
		return failed[repo.StatusEntry](err)
	}
	if err := s.requireWorktree(ctx, worktree); err != nil {
		return failed[repo.StatusEntry](err)
	}
	target := objects.Target{Runner: s.runner, Worktree: worktree, Lane: contract.P3}
	return objects.NewStatusReader(target).Entries(ctx)
}

func (s *local) ReadBlob(ctx context.Context, oid core.ContentOID) (repo.Blob, repo.Availability, error) {
	if err := s.check(); err != nil {
		return repo.Blob{}, "", err
	}
	return s.reader.ReadBlob(ctx, oid)
}

// requireWorktree accepts only worktrees of this repository, so no caller can point the reader at another folder.
// A path not seen yet triggers one `worktree list`.
func (s *local) requireWorktree(ctx context.Context, worktree string) error {
	s.mu.Lock()
	_, ok := s.known[worktree]
	s.mu.Unlock()
	if ok {
		return nil
	}
	if _, err := s.Worktrees(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	_, ok = s.known[worktree]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownWorktree, worktree)
	}
	return nil
}

// ReadFile reads path under worktree through an os.Root, which cannot be left by ".." or a symlink. It reports
// OfflineVolume, Dataless and NotCheckedOut without opening the file. A missing file that is not a sparse omission is
// an error wrapping fs.ErrNotExist.
func (s *local) ReadFile(ctx context.Context, worktree string, path core.RepoPath) ([]byte, repo.Availability, error) {
	if err := s.check(); err != nil {
		return nil, "", err
	}
	if err := s.requireWorktree(ctx, worktree); err != nil {
		return nil, "", err
	}
	if a := s.vols.Availability(s.facts.WorktreeRoot); a == repo.OfflineVolume {
		return nil, repo.OfflineVolume, nil
	}
	root, err := os.OpenRoot(worktree)
	if err != nil {
		if a := s.vols.Availability(worktree); a == repo.OfflineVolume {
			return nil, repo.OfflineVolume, nil
		}
		return nil, "", err
	}
	defer func() { _ = root.Close() }()
	name := filepath.FromSlash(path.String())
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		omitted, serr := s.sparseOmitted(ctx, worktree, path)
		if serr != nil {
			return nil, "", serr
		}
		if omitted {
			return nil, repo.NotCheckedOut, nil
		}
		return nil, "", fmt.Errorf("reposource: %s: %w", path, err)
	}
	if err != nil {
		return nil, "", fmt.Errorf("reposource: %s: %w", path, err)
	}
	placeholder, err := s.vols.IsPlaceholder(filepath.Join(worktree, name))
	if err != nil {
		return nil, "", fmt.Errorf("reposource: %s: %w", path, err)
	}
	if placeholder {
		return nil, repo.Dataless, nil
	}
	if info.IsDir() {
		return nil, "", fmt.Errorf("%w: %s", ErrNotRegular, path)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, "", fmt.Errorf("reposource: %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("reposource: %s: %w", path, err)
	}
	if !st.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%w: %s", ErrNotRegular, path)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("reposource: %s: %w", path, err)
	}
	if len(data) > MaxFileSize {
		return nil, "", fmt.Errorf("%w: %s", ErrFileTooLarge, path)
	}
	return data, repo.Present, nil
}

// sparseOmitted reports whether path is tracked with the skip-worktree bit set (what sparse checkout leaves out). A
// file the user deleted from a sparse repository is tracked without that bit, so it is not "omitted". The check only
// runs for a path that is absent on disk in a sparse repository.
func (s *local) sparseOmitted(ctx context.Context, worktree string, path core.RepoPath) (bool, error) {
	if !s.facts.Sparse {
		return false, nil
	}
	inv := contract.Invocation{
		Worktree: worktree,
		Args:     []string{"ls-files", "-t", "-z", "--", ":(literal)" + path.String()},
		Lane:     contract.P3,
	}
	out, err := s.runner.Run(ctx, inv)
	if err != nil {
		return false, err
	}
	return strings.TrimRight(string(out.Stdout), "\x00") == "S "+path.String(), nil
}
