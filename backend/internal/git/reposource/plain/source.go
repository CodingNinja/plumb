package plain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/ignore"
	"plumb.app/backend/internal/git/reposource"
)

// MaxFileSize bounds what ReadFile reads (S10): a larger file is an error, not an allocation.
const MaxFileSize = reposource.MaxFileSize

// Errors. The ones the git source has too are the same values, so a caller's errors.Is works on either.
var (
	// ErrUnknownWorktree means the path is not the folder.
	ErrUnknownWorktree = reposource.ErrUnknownWorktree
	// ErrNotRegular means the path is not a regular file (a directory, a device, a socket).
	ErrNotRegular = reposource.ErrNotRegular
	// ErrFileTooLarge means the file is bigger than MaxFileSize.
	ErrFileTooLarge = reposource.ErrFileTooLarge
	// ErrClosed is returned after Close.
	ErrClosed = reposource.ErrClosed
	// ErrSecret means ReadFile was asked for a file whose name looks like a secret (.env, *.pem, id_rsa*…): such a
	// file is never read (§10.2).
	ErrSecret = errors.New("plain: secret-looking file is never read")
	// ErrOffline means the folder's volume is not mounted, so nothing can be listed.
	ErrOffline = errors.New("plain: volume is offline")
)

// Options configures Open. The zero value is right for tests and for macOS and Linux alike.
type Options struct {
	// Volumes defaults to reposource.SystemVolumes.
	Volumes reposource.Volumes
	// FoldCase makes ignore patterns case-insensitive (git's core.ignorecase). Set it for a folder on a
	// case-insensitive volume, where git itself would.
	FoldCase bool
}

// IsPlain reports whether facts describe a plain folder: it has no git common dir.
func IsPlain(f repo.Facts) bool { //nolint:gocritic // hugeParam: called once per repository.
	return f.CommonDir == ""
}

// BlobOID returns the git blob object id (SHA-1 format) of data: what `git hash-object` prints for the bytes. Plain
// folders use it for the content oid of every file, so the same bytes have the same oid committed or not.
func BlobOID(data []byte) core.ContentOID { return core.HashBlob(core.HashSHA1, data) }

type source struct {
	dir   string // absolute, symlinks resolved
	root  *os.Root
	vols  reposource.Volumes
	match *ignore.Matcher

	mu     sync.Mutex
	closed bool
}

var _ repo.Full = (*source)(nil)

// Open returns the repo.Full of the folder at dir. The folder must exist and be a directory; it may hold anything,
// including a ".git" (Open does not look: the caller decided it is plain). Close releases the folder handle.
func Open(ctx context.Context, dir string, opts Options) (repo.Full, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, errors.New("plain: no folder")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("plain: %s: %w", dir, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("plain: %s: %w", dir, err)
	}
	root, err := os.OpenRoot(resolved)
	if err != nil {
		return nil, fmt.Errorf("plain: %s: %w", dir, err)
	}
	if st, err := root.Stat("."); err != nil || !st.IsDir() {
		_ = root.Close()
		return nil, fmt.Errorf("plain: %s: not a directory", dir)
	}
	if opts.Volumes == nil {
		opts.Volumes = reposource.SystemVolumes{}
	}
	return &source{
		dir:   resolved,
		root:  root,
		vols:  opts.Volumes,
		match: ignore.New(root.FS(), ignore.Options{FoldCase: opts.FoldCase}),
	}, nil
}

// Close releases the folder handle. Safe to call more than once; later calls fail with ErrClosed.
func (s *source) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.root.Close()
}

func (s *source) check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	return nil
}

// begin checks the source is open and the context live.
func (s *source) begin(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.check()
}

// requireFolder checks worktree names the folder.
func (s *source) requireFolder(worktree string) error {
	clean := filepath.Clean(worktree)
	if clean == s.dir {
		return nil
	}
	if real, err := filepath.EvalSymlinks(clean); err == nil && real == s.dir {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrUnknownWorktree, worktree)
}

func failed[T any](err error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		yield(zero, err)
	}
}

// none is the empty list: the iterator finishes at once.
func none[T any]() iter.Seq2[T, error] {
	return func(func(T, error) bool) {}
}

// Facts describes the folder: no git common dir, sha1 object format, no root commit.
func (s *source) Facts(ctx context.Context) (repo.Facts, error) {
	if err := s.begin(ctx); err != nil {
		return repo.Facts{}, err
	}
	return repo.Facts{WorktreeRoot: s.dir, ObjectFormat: repo.SHA1}, nil
}

// Worktrees returns the folder as the one, main worktree.
func (s *source) Worktrees(ctx context.Context) ([]repo.Worktree, error) {
	if err := s.begin(ctx); err != nil {
		return nil, err
	}
	return []repo.Worktree{{Path: s.dir, Main: true}}, nil
}

// Refs is empty: a folder has no refs.
func (s *source) Refs(ctx context.Context) iter.Seq2[repo.Ref, error] {
	if err := s.begin(ctx); err != nil {
		return failed[repo.Ref](err)
	}
	return none[repo.Ref]()
}

// Commits is empty: a folder has no history.
func (s *source) Commits(ctx context.Context, _ repo.Range) iter.Seq2[repo.Commit, error] {
	if err := s.begin(ctx); err != nil {
		return failed[repo.Commit](err)
	}
	return none[repo.Commit]()
}

// Diff is empty: there are no trees to compare.
func (s *source) Diff(ctx context.Context, _, _ core.ObjectID) iter.Seq2[repo.FileChange, error] {
	if err := s.begin(ctx); err != nil {
		return failed[repo.FileChange](err)
	}
	return none[repo.FileChange]()
}

// Tree is empty: there are no commits.
func (s *source) Tree(ctx context.Context, _ core.ObjectID) iter.Seq2[repo.TreeEntry, error] {
	if err := s.begin(ctx); err != nil {
		return failed[repo.TreeEntry](err)
	}
	return none[repo.TreeEntry]()
}

// ReadBlob reports BlobUnavailable: a folder has no object store. Read the bytes with ReadFile and hash them with
// BlobOID.
func (s *source) ReadBlob(ctx context.Context, _ core.ContentOID) (repo.Blob, repo.Availability, error) {
	if err := s.begin(ctx); err != nil {
		return repo.Blob{}, "", err
	}
	return repo.Blob{}, repo.BlobUnavailable, nil
}

// MergeBase reports that there is no shared history, which is not an error.
func (s *source) MergeBase(ctx context.Context, _, _ core.ObjectID) (core.ObjectID, bool, error) {
	if err := s.begin(ctx); err != nil {
		return core.ObjectID{}, false, err
	}
	return core.ObjectID{}, false, nil
}

// IsAncestor is false: there are no commits.
func (s *source) IsAncestor(ctx context.Context, _, _ core.ObjectID) (bool, error) {
	if err := s.begin(ctx); err != nil {
		return false, err
	}
	return false, nil
}

// AheadBehind is 0, 0: there are no commits to count.
func (s *source) AheadBehind(ctx context.Context, _, _ core.ObjectID) (ahead, behind int, err error) {
	if err := s.begin(ctx); err != nil {
		return 0, 0, err
	}
	return 0, 0, nil
}

// Ignored answers for each path whether the folder's ignore rules (or the always-ignored list) ignore it. It
// re-checks the ignore files first, so an edit is seen. A path that is a directory on disk is matched as one (for
// directory-only patterns); the files themselves are never opened.
func (s *source) Ignored(ctx context.Context, worktree string, paths []core.RepoPath) ([]bool, error) {
	if err := s.begin(ctx); err != nil {
		return nil, err
	}
	if err := s.requireFolder(worktree); err != nil {
		return nil, err
	}
	s.match.Refresh()
	out := make([]bool, len(paths))
	for i, p := range paths {
		if i%256 == 255 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		isDir := false
		if st, err := s.root.Lstat(filepath.FromSlash(p.String())); err == nil {
			isDir = st.IsDir()
		}
		out[i] = s.match.Ignored(p.String(), isDir)
	}
	return out, nil
}

// ReadFile reads path under the folder through an os.Root, which cannot be left by ".." or a symlink. It reports
// OfflineVolume and Dataless without opening the file, and refuses a secret-looking name with ErrSecret. A missing
// file is an error wrapping fs.ErrNotExist.
func (s *source) ReadFile(ctx context.Context, worktree string, p core.RepoPath) ([]byte, repo.Availability, error) {
	if err := s.begin(ctx); err != nil {
		return nil, "", err
	}
	if err := s.requireFolder(worktree); err != nil {
		return nil, "", err
	}
	if ignore.Secret(p.String()) {
		return nil, "", fmt.Errorf("%w: %s", ErrSecret, p)
	}
	if a := s.vols.Availability(s.dir); a == repo.OfflineVolume {
		return nil, repo.OfflineVolume, nil
	}
	name := filepath.FromSlash(p.String())
	info, err := s.root.Lstat(name)
	if err != nil {
		return nil, "", fmt.Errorf("plain: %s: %w", p, err)
	}
	placeholder, err := s.vols.IsPlaceholder(filepath.Join(s.dir, name))
	if err != nil {
		return nil, "", fmt.Errorf("plain: %s: %w", p, err)
	}
	if placeholder {
		return nil, repo.Dataless, nil
	}
	if info.IsDir() {
		return nil, "", fmt.Errorf("%w: %s", ErrNotRegular, p)
	}
	f, err := s.root.Open(name)
	if err != nil {
		return nil, "", fmt.Errorf("plain: %s: %w", p, err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("plain: %s: %w", p, err)
	}
	if !st.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%w: %s", ErrNotRegular, p)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("plain: %s: %w", p, err)
	}
	if len(data) > MaxFileSize {
		return nil, "", fmt.Errorf("%w: %s", ErrFileTooLarge, p)
	}
	return data, repo.Present, nil
}

// Status lists every file of the folder that is not ignored as StatusUntracked, in git's path order (bytewise on the
// whole path), one entry at a time. See the package comment for what is left out. An unreadable directory or file
// is skipped, as a file git cannot read is; a cancelled context or a closed source ends the iteration with that
// error.
func (s *source) Status(ctx context.Context, worktree string) iter.Seq2[repo.StatusEntry, error] {
	if err := s.begin(ctx); err != nil {
		return failed[repo.StatusEntry](err)
	}
	if err := s.requireFolder(worktree); err != nil {
		return failed[repo.StatusEntry](err)
	}
	if s.vols.Availability(s.dir) == repo.OfflineVolume {
		return failed[repo.StatusEntry](fmt.Errorf("%w: %s", ErrOffline, s.dir))
	}
	return func(yield func(repo.StatusEntry, error) bool) {
		s.match.Refresh()
		w := walker{s: s, ctx: ctx, fsys: s.root.FS(), yield: yield}
		w.dir("")
	}
}

type walker struct {
	s     *source
	ctx   context.Context //nolint:containedctx // a walk's lifetime is its iterator's.
	fsys  fs.FS
	yield func(repo.StatusEntry, error) bool
	head  [ignore.BinaryWindow]byte
}

// fail ends the walk with err; it returns false so callers stop.
func (w *walker) fail(err error) bool {
	w.yield(repo.StatusEntry{}, err)
	return false
}

// dir walks one directory (rel is "" for the folder), yielding in bytewise order of full path: a directory sorts as
// its name followed by "/". It returns false when the walk must stop.
func (w *walker) dir(rel string) bool {
	if err := w.ctx.Err(); err != nil {
		return w.fail(err)
	}
	if err := w.s.check(); err != nil {
		return w.fail(err)
	}
	open := rel
	if open == "" {
		open = "."
	}
	entries, err := fs.ReadDir(w.fsys, open)
	if err != nil {
		return true
	}
	key := func(e fs.DirEntry) string {
		if e.IsDir() {
			return e.Name() + "/"
		}
		return e.Name()
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(key(a), key(b)) })
	for _, e := range entries {
		if err := w.ctx.Err(); err != nil {
			return w.fail(err)
		}
		p := path.Join(rel, e.Name())
		switch typ := e.Type(); {
		case typ&fs.ModeSymlink != 0:
			continue
		case typ.IsDir():
			if w.s.match.IgnoredEntry(p, true) || w.nestedRepo(p) {
				continue
			}
			if !w.dir(p) {
				return false
			}
		case typ.IsRegular():
			if w.s.match.IgnoredEntry(p, false) {
				continue
			}
			if !w.file(p, e) {
				return false
			}
		}
	}
	return true
}

// nestedRepo reports whether the directory p holds a .git of its own.
func (w *walker) nestedRepo(p string) bool {
	_, err := fs.Lstat(w.fsys, p+"/.git")
	return err == nil
}

// file yields one file unless the content rules of §10.2 leave it out. It returns false when the walk must stop.
func (w *walker) file(p string, e fs.DirEntry) bool {
	info, err := e.Info()
	if err != nil || info.Size() > ignore.MaxKnowledgeSize {
		return true
	}
	placeholder, err := w.s.vols.IsPlaceholder(filepath.Join(w.s.dir, filepath.FromSlash(p)))
	if err != nil {
		return true
	}
	if !placeholder {
		// A dataless file is listed without being opened: opening it would download it.
		n, ok := w.readHead(p)
		if !ok || ignore.SkipContent(info.Size(), w.head[:n]) != ignore.SkipNone {
			return true
		}
	}
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		return true
	}
	mode := repo.ModeFile
	if info.Mode().Perm()&0o111 != 0 {
		mode = repo.ModeExecutable
	}
	return w.yield(repo.StatusEntry{Kind: repo.StatusUntracked, Path: rp, FileMode: mode}, nil)
}

// readHead reads the first BinaryWindow bytes of p into w.head.
func (w *walker) readHead(p string) (int, bool) {
	f, err := w.fsys.Open(p)
	if err != nil {
		return 0, false
	}
	defer func() { _ = f.Close() }()
	n, err := io.ReadFull(f, w.head[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, false
	}
	return n, true
}
