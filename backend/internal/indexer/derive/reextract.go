package derive

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/content"
)

// Defaults of the extractor's bounds (S10).
const (
	// DefaultMaxEntries is how many contents the per-run cache holds.
	DefaultMaxEntries = 64
	// DefaultMaxBytes is how many content bytes the per-run cache holds.
	DefaultMaxBytes = 64 << 20
	// DefaultConcurrency is how many reads and extractions run at the same time.
	DefaultConcurrency = 4
)

// ExtractorDeps is what NewExtractor needs. Source, Selector and Logger are required; the bounds default to the
// constants above when zero.
type ExtractorDeps struct {
	// Source is the only way the extractor reads a repository (S27).
	Source repo.Source
	// Selector is the pipeline's adapter selector, the one the content pass uses.
	Selector content.Selector
	// Worktree is the absolute root a zero content id is read from (an uncommitted file); empty when the run has none.
	Worktree string
	Logger   *slog.Logger
	// MaxEntries and MaxBytes bound the cache; Concurrency bounds the reads and extractions in flight.
	MaxEntries  int
	MaxBytes    int64
	Concurrency int
}

// ErrNoWorktree is returned for an uncommitted file (zero content id) when the extractor has no worktree.
var ErrNoWorktree = errors.New("derive: no worktree to read an uncommitted file from")

// outKey names one adapter output of a content: a new adapter version is a new output.
type outKey struct {
	id      adapter.ID
	version int
}

// entry caches one content: its bytes and the outputs of the adapters that read it. lock is a one-slot semaphore
// (so that waiting honours the context) that serialises the loading of the same content: the same content is read
// and extracted once however many engines ask at the same time.
type entry struct {
	lock   chan struct{}
	oid    core.ContentOID
	loaded bool
	data   []byte
	outs   map[outKey]adapter.Output
	elem   *list.Element
	size   int64 // bytes counted in the cache total; guarded by the extractor's mu
}

// reExtractor implements Extractor over a repo.Source. The cache lives as long as the value, which is one run.
type reExtractor struct {
	d   ExtractorDeps
	sem chan struct{}

	mu    sync.Mutex
	m     map[core.ContentOID]*entry
	lru   *list.List // front = most recently used
	bytes int64
	algo  core.HashAlgo // 0 until the first uncommitted read
}

// NewExtractor returns the Extractor of one run. It reads blobs with Source.ReadBlob and uncommitted files with
// Source.ReadFile, never opens a file the source reports as unavailable, selects and runs adapters exactly as the
// content pass does (the first contract.SniffLen bytes as the sniff, bytes and metadata only, S33) and keeps the
// last MaxEntries contents (at most MaxBytes of bytes) with their outputs.
//
// The bytes it returns are shared with the cache: callers must not modify them.
func NewExtractor(deps *ExtractorDeps) (Extractor, error) {
	d := *deps
	if d.Source == nil || d.Selector == nil {
		return nil, errors.New("derive: NewExtractor needs a Source and a Selector")
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.MaxEntries <= 0 {
		d.MaxEntries = DefaultMaxEntries
	}
	if d.MaxBytes <= 0 {
		d.MaxBytes = DefaultMaxBytes
	}
	if d.Concurrency <= 0 {
		d.Concurrency = DefaultConcurrency
	}
	return &reExtractor{
		d: d, sem: make(chan struct{}, d.Concurrency), m: map[core.ContentOID]*entry{}, lru: list.New(),
	}, nil
}

// Bytes returns the content of oid; a zero oid reads the uncommitted file at path in the worktree.
func (x *reExtractor) Bytes(ctx context.Context, oid core.ContentOID, path core.RepoPath) ([]byte, repo.Availability, error) {
	ent, avail, err := x.acquire(ctx, oid, path)
	if err != nil || avail != repo.Present {
		return nil, avail, err
	}
	defer x.release(ent)
	return ent.data, repo.Present, nil
}

// Output returns the output of the adapter the selector picks for path. A content no adapter handles, or one over
// content.HugeBytes (which the content pass stores as source only), has the zero Output and is Present.
func (x *reExtractor) Output(ctx context.Context, oid core.ContentOID, path core.RepoPath) (adapter.Output, repo.Availability, error) {
	ent, avail, err := x.acquire(ctx, oid, path)
	if err != nil || avail != repo.Present {
		return adapter.Output{}, avail, err
	}
	defer x.release(ent)
	if len(ent.data) > content.HugeBytes {
		return adapter.Output{}, repo.Present, nil
	}
	a, ok := x.d.Selector.Select(path, adapter.SniffOf(ent.data))
	if !ok {
		return adapter.Output{}, repo.Present, nil
	}
	key := outKey{id: a.ID(), version: a.Version()}
	if out, ok := ent.outs[key]; ok {
		return out, repo.Present, nil
	}
	if err := x.take(ctx); err != nil {
		return adapter.Output{}, repo.Present, err
	}
	out, err := safeExtract(ctx, a, adapter.Input{Path: path, ContentOID: ent.oid, Bytes: ent.data, Sniff: adapter.SniffOf(ent.data)})
	<-x.sem
	if err != nil {
		return adapter.Output{}, repo.Present, fmt.Errorf("derive: extract %s with %s: %w", path, key.id, err)
	}
	if ent.outs == nil {
		ent.outs = map[outKey]adapter.Output{}
	}
	ent.outs[key] = out
	return out, repo.Present, nil
}

// take waits for a concurrency slot.
func (x *reExtractor) take(ctx context.Context) error {
	select {
	case x.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// release lets the next caller of the same content in.
func (x *reExtractor) release(e *entry) { <-e.lock }

// acquire returns the entry of oid with its lock held and its bytes loaded; the caller releases it. When the
// content is not available it returns that availability, nothing held.
func (x *reExtractor) acquire(ctx context.Context, oid core.ContentOID, path core.RepoPath) (*entry, repo.Availability, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if oid.IsZero() {
		return x.acquireWorktree(ctx, path)
	}
	e := x.entry(oid)
	select {
	case e.lock <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	if e.loaded {
		x.touch(e)
		return e, repo.Present, nil
	}
	if err := x.take(ctx); err != nil {
		<-e.lock
		return nil, "", err
	}
	b, avail, err := x.d.Source.ReadBlob(ctx, oid)
	<-x.sem
	if err != nil || avail != repo.Present {
		<-e.lock
		if err != nil {
			err = fmt.Errorf("derive: read blob %s: %w", oid, err)
		}
		return nil, avail, err
	}
	e.data, e.loaded = b.Data, true
	x.account(e)
	return e, repo.Present, nil
}

// acquireWorktree reads an uncommitted file (it always reads: the file may have changed) and files its bytes under
// their content id, so that the same bytes are not extracted twice.
func (x *reExtractor) acquireWorktree(ctx context.Context, path core.RepoPath) (*entry, repo.Availability, error) {
	if x.d.Worktree == "" {
		return nil, "", ErrNoWorktree
	}
	algo, err := x.hashAlgo(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := x.take(ctx); err != nil {
		return nil, "", err
	}
	data, avail, err := x.d.Source.ReadFile(ctx, x.d.Worktree, path)
	<-x.sem
	if err != nil {
		return nil, "", fmt.Errorf("derive: read file %s: %w", path, err)
	}
	if avail != repo.Present {
		return nil, avail, nil
	}
	oid := core.HashBlob(algo, data)
	e := x.entry(oid)
	select {
	case e.lock <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	if !e.loaded {
		e.data, e.loaded = data, true
		x.account(e)
	} else {
		x.touch(e)
	}
	return e, repo.Present, nil
}

func (x *reExtractor) hashAlgo(ctx context.Context) (core.HashAlgo, error) {
	x.mu.Lock()
	a := x.algo
	x.mu.Unlock()
	if a != 0 {
		return a, nil
	}
	f, err := x.d.Source.Facts(ctx)
	if err != nil {
		return 0, fmt.Errorf("derive: repository facts: %w", err)
	}
	a = core.HashSHA256
	if f.ObjectFormat == repo.SHA1 {
		a = core.HashSHA1
	}
	x.mu.Lock()
	x.algo = a
	x.mu.Unlock()
	return a, nil
}

// entry returns the cache entry of oid, creating it (most recent) when there is none.
func (x *reExtractor) entry(oid core.ContentOID) *entry {
	x.mu.Lock()
	defer x.mu.Unlock()
	if e, ok := x.m[oid]; ok {
		x.lru.MoveToFront(e.elem)
		return e
	}
	e := &entry{lock: make(chan struct{}, 1), oid: oid}
	e.elem = x.lru.PushFront(e)
	x.m[oid] = e
	x.evict(e)
	return e
}

// touch marks e most recently used, if it is still cached.
func (x *reExtractor) touch(e *entry) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.m[e.oid] == e {
		x.lru.MoveToFront(e.elem)
	}
}

// account counts e's bytes (e is locked and just loaded) and evicts the least recently used entries over the
// limits. A content bigger than MaxBytes alone is served to this caller but not kept.
func (x *reExtractor) account(e *entry) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.m[e.oid] != e {
		return
	}
	if int64(len(e.data)) > x.d.MaxBytes {
		x.drop(e)
		return
	}
	e.size = int64(len(e.data))
	x.bytes += e.size
	x.evict(e)
}

// evict drops the least recently used entries while the cache is over a limit, never keep itself. The caller holds mu.
func (x *reExtractor) evict(keep *entry) {
	for x.lru.Len() > x.d.MaxEntries || x.bytes > x.d.MaxBytes {
		back := x.lru.Back()
		if back == nil || back.Value.(*entry) == keep {
			return
		}
		x.drop(back.Value.(*entry))
	}
}

// drop removes e from the cache; a caller that holds it keeps using its bytes. The caller holds mu.
func (x *reExtractor) drop(e *entry) {
	if x.m[e.oid] != e {
		return
	}
	delete(x.m, e.oid)
	x.lru.Remove(e.elem)
	x.bytes -= e.size
	e.size = 0
}

// safeExtract calls the adapter and turns a panic into an error, as the content pass does.
func safeExtract(ctx context.Context, a adapter.Adapter, in adapter.Input) (out adapter.Output, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("adapter panicked: %v", r)
		}
	}()
	return a.Extract(ctx, in)
}
