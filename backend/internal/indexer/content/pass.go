package content

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
)

// DefaultParseTimeout is the base of the hang guard: the time one adapter gets for an empty content.
const DefaultParseTimeout = 500 * time.Millisecond

// ParseTimeoutPerKB is added to the base for every KB of content, so big files (generated ones included) are
// parsed fully. The guard catches hangs, not slow parses.
const ParseTimeoutPerKB = time.Millisecond

// MaxParseTimeout caps the size-scaled hang guard.
const MaxParseTimeout = 10 * time.Second

// ParseGuard is the hang guard for one content of size bytes: base + 1 ms per KB, capped at MaxParseTimeout.
func ParseGuard(base time.Duration, size int) time.Duration {
	g := base + time.Duration(size/1024)*ParseTimeoutPerKB
	return min(g, max(MaxParseTimeout, base))
}

// batchBytes is the most file bytes one batch keeps in memory (by the sizes the index recorded).
const batchBytes = 64 << 20

// HugeBytes is the size above which a file is never handed to an adapter (§10.17: a document over 2 MB is source
// only). Such a file is not read at all when the index recorded its size.
const HugeBytes = 2 << 20

// HistoricalPath is the path a blob read on demand is selected with: it has none (it is a blob of a past commit),
// and the blobs asked for are lineage candidates, which are knowledge documents. See
// decisions/m3b-17-content-ingest.md.
const HistoricalPath = "historical.md"

// Store is the content store the pass reads and writes.
type Store interface {
	store.ContentReader
	store.ContentWriter
}

// Deps is what a Pass needs. Logger, Workers and ParseTimeout are optional; everything else is required.
type Deps struct {
	Source   repo.Source
	Index    store.IndexReader
	Overlays store.OverlayReader
	Content  Store
	Selector Selector
	// Clock times extractions (parse_ms) and stamps parsed_at (S14).
	Clock  clock.Clock
	Logger *slog.Logger
	// Workers is the size of the parse pool; 0 means min(GOMAXPROCS-1, 8).
	Workers int
	// ParseTimeout is the base of the size-scaled hang guard for one extraction; 0 means DefaultParseTimeout.
	ParseTimeout time.Duration
}

// Result says what one Ingest did.
type Result struct {
	// Files is the number of effective files of the snapshot.
	Files int
	// Unavailable counts files never read because their content is not readable without side effects.
	Unavailable int
	// Current counts files whose content was already extracted by the current adapter version.
	Current int
	// NoAdapter counts files no adapter handles.
	NoAdapter int
	// Unreadable counts files that could not be read (for example removed since the index saw them).
	Unreadable int
	// Extracted counts the contents written, including those of source_only rows.
	Extracted int
	// SourceOnly counts the contents whose adapter failed (a subset of Extracted).
	SourceOnly int
	// Huge counts files over HugeBytes: committed ones get a source_only row without being read (a subset of
	// Extracted and SourceOnly); uncommitted ones, whose oid needs the bytes, are skipped.
	Huge int
	// Timeouts counts contents whose adapter ran out of its parse time; they get a partial_timeout row (a subset of
	// Extracted, not of SourceOnly).
	Timeouts int
	// FactsOnly counts the files extracted again only to rebuild their snapshot's facts.
	FactsOnly int
	// Facts is the number of facts the snapshot has afterwards.
	Facts int
}

// Pass is the content pass of one repository. Its methods are safe for concurrent use.
type Pass struct {
	d       Deps
	log     *slog.Logger
	workers int
	timeout time.Duration

	// adapterErrors counts adapter failures over the pass's life.
	adapterErrors atomic.Int64
}

// New checks deps and returns a Pass.
func New(d *Deps) (*Pass, error) {
	switch {
	case d.Source == nil || d.Index == nil || d.Overlays == nil || d.Content == nil:
		return nil, errors.New("content: a pass needs a source, the index, overlay and content stores")
	case d.Selector == nil:
		return nil, errors.New("content: a pass needs a selector")
	case d.Clock == nil:
		return nil, errors.New("content: a pass needs a clock")
	}
	p := &Pass{d: *d, log: d.Logger, workers: d.Workers, timeout: d.ParseTimeout}
	if p.log == nil {
		p.log = slog.New(slog.DiscardHandler)
	}
	if p.workers <= 0 {
		p.workers = defaultWorkers()
	}
	if p.timeout <= 0 {
		p.timeout = DefaultParseTimeout
	}
	return p, nil
}

// AdapterErrors is the number of adapter failures counted so far.
func (p *Pass) AdapterErrors() int64 { return p.adapterErrors.Load() }

// repoInfo is what a run needs to read bytes.
type repoInfo struct {
	algo core.HashAlgo
	root string
}

func (p *Pass) info(ctx context.Context, key *store.SnapshotKey) (repoInfo, error) {
	rec, err := p.d.Index.Repository(ctx)
	if err != nil {
		return repoInfo{}, fmt.Errorf("content: repository: %w", err)
	}
	ri := repoInfo{algo: core.HashSHA256, root: rec.Facts.WorktreeRoot}
	if rec.Facts.ObjectFormat == repo.SHA1 {
		ri.algo = core.HashSHA1
	}
	if key != nil && key.Kind == store.SnapshotWorktree {
		ri.root = key.Name
	}
	return ri, nil
}

// Scope narrows one Ingest to a tier of the snapshot's files, for a progressive first scan (§16: the index
// publishes in stages). The zero Scope is the whole snapshot.
type Scope struct {
	// Match selects the files of the tier; nil selects every file. A file Match rejects is left as it is: its
	// content is not read and its stored facts stay.
	Match func(f *store.SnapshotFile) bool
	// OnBatch, when set, is called after each batch of contents is written (at most store.ContentUnitRows
	// contents), with the number of contents the pass has written so far. A non-nil error stops the pass.
	OnBatch func(ctx context.Context, extracted int) error
}

// Ingest extracts every effective file of the snapshot whose content is not yet extracted by the current version of
// its adapter, writes the contents, and rebuilds the snapshot's facts. Re-running it after a complete run reads
// only the files of adapters that produce facts (see FactSelector). An adapter's failure never fails the pass.
func (p *Pass) Ingest(ctx context.Context, key store.SnapshotKey) (Result, error) {
	return p.IngestScope(ctx, key, Scope{})
}

// IngestScope is Ingest over the files sc selects. The facts of the files it does not select are kept, so running
// every tier of a snapshot in turn leaves the facts one Ingest of all of it leaves.
func (p *Pass) IngestScope(ctx context.Context, key store.SnapshotKey, sc Scope) (Result, error) {
	ri, err := p.info(ctx, &key)
	if err != nil {
		return Result{}, err
	}
	var (
		res         Result
		batch       []store.SnapshotFile
		size        int64
		factRows    []store.FactRecord
		unavailable = map[string]bool{}
		seen        = map[core.ContentOID]bool{}
	)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		fs, err := p.batch(ctx, ri, batch, seen, &res)
		batch, size = batch[:0], 0
		factRows = append(factRows, fs...)
		if err == nil && sc.OnBatch != nil {
			err = sc.OnBatch(ctx, res.Extracted)
		}
		return err
	}
	for f, err := range p.d.Overlays.EffectiveFiles(ctx, key) {
		if err != nil {
			return res, fmt.Errorf("content: files of %s: %w", key.ViewID(), err)
		}
		res.Files++
		switch {
		case f.Status == store.FileTombstone:
			continue
		case sc.Match != nil && !sc.Match(&f):
			unavailable[f.Path.String()] = true // not this tier's: its stored facts stay
			continue
		case f.Availability != "" && f.Availability != repo.Present:
			res.Unavailable++
			unavailable[f.Path.String()] = true
			continue
		case f.Status == store.FileClean && f.Content.IsZero():
			res.Unreadable++
			continue
		}
		batch = append(batch, f)
		if f.Size != nil {
			size += *f.Size
		}
		if len(batch) >= store.ContentUnitRows || size >= batchBytes {
			if err := flush(); err != nil {
				return res, err
			}
		}
	}
	if err := flush(); err != nil {
		return res, err
	}
	n, err := p.replaceFacts(ctx, key, factRows, unavailable)
	res.Facts = n
	return res, err
}

// fileRef is one file the pass reads.
type fileRef struct {
	path core.RepoPath
	// oid is the blob to read; zero for a worktree file, whose oid is the hash of its bytes.
	oid      core.ContentOID
	worktree bool
	language string
	// size is the size the index recorded; -1 when unknown.
	size int64
}

// batch handles up to ContentUnitRows files and returns their facts.
func (p *Pass) batch(ctx context.Context, ri repoInfo, files []store.SnapshotFile, seen map[core.ContentOID]bool, res *Result) ([]store.FactRecord, error) {
	refs, err := p.prefilter(ctx, files, res)
	if err != nil {
		return nil, err
	}
	return p.process(ctx, ri, refs, seen, true, res)
}

// prefilter drops the files whose stored content is already extracted by the current version of an adapter (S2),
// unless that adapter produces facts: such a file is not read. A file the index classified with an adapter is judged
// by that adapter alone; any other clean file is current when any adapter has it current.
func (p *Pass) prefilter(ctx context.Context, files []store.SnapshotFile, res *Result) ([]fileRef, error) {
	versions := p.d.Selector.Versions()
	var oids []core.ContentOID
	for i := range files {
		if files[i].Status == store.FileClean {
			oids = append(oids, files[i].Content)
		}
	}
	oids = uniq(oids)
	// current[oid] lists the adapters that have the oid extracted at their current version.
	current := map[core.ContentOID][]contract.ID{}
	if len(oids) > 0 {
		for _, id := range slices.Sorted(maps.Keys(versions)) {
			stale, err := p.d.Content.NeedsExtraction(ctx, oids, store.AdapterVersion{ID: string(id), Version: versions[id]})
			if err != nil {
				return nil, fmt.Errorf("content: needs extraction: %w", err)
			}
			isStale := make(map[core.ContentOID]bool, len(stale))
			for _, o := range stale {
				isStale[o] = true
			}
			for _, o := range oids {
				if !isStale[o] {
					current[o] = append(current[o], id)
				}
			}
		}
	}
	homes, err := p.d.Index.HomeFiles(ctx, oids)
	if err != nil {
		return nil, fmt.Errorf("content: home files: %w", err)
	}
	refs := make([]fileRef, 0, len(files))
	for i := range files {
		f := &files[i]
		ref := fileRef{path: f.Path, language: f.Language, worktree: f.Status != store.FileClean, size: -1}
		if f.Size != nil {
			ref.size = *f.Size
		}
		if !ref.worktree {
			ref.oid = f.Content
			by := current[f.Content]
			// The content row is the home file's (one adapter per content); this file's own adapter only adds facts.
			hint := contract.ID(f.Adapter)
			if h, ok := homes[f.Content]; ok {
				hint = contract.ID(h.Adapter)
			}
			if slices.Contains(by, hint) {
				by = []contract.ID{hint}
			} else if _, classified := versions[hint]; classified {
				by = nil
			}
			facts := func(id contract.ID) bool { return producesFacts(p.d.Selector, id) }
			if len(by) > 0 && !slices.ContainsFunc(by, facts) && !facts(contract.ID(f.Adapter)) {
				res.Current++
				continue
			}
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

func uniq(oids []core.ContentOID) []core.ContentOID {
	seen := make(map[core.ContentOID]bool, len(oids))
	out := oids[:0:0]
	for _, o := range oids {
		if !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	return out
}

// loaded is one file read and given its adapter.
type loaded struct {
	ref     fileRef
	oid     core.ContentOID
	data    []byte
	adapter contract.Adapter
	// content and contentPath extract the content row: the adapter the home file selects and its path, so that
	// a blob gets the same row whatever path it is met at (store.IndexReader.HomeFiles). They are adapter and
	// ref.path when the file is its blob's home or the blob has no home (a historical blob).
	content     contract.Adapter
	contentPath core.RepoPath
	// skip says why the file goes no further: "", "unavailable", "unreadable" or "no adapter".
	skip string
	err  error
	// oversize says the file is over HugeBytes: its adapter is never run and its row is source_only. size and sha
	// describe it (sha is the hash of the blob id when the bytes were not read).
	oversize bool
	size     int
	sha      string
}

func (p *Pass) load(ctx context.Context, ri repoInfo, ref fileRef) *loaded {
	l := &loaded{ref: ref, oid: ref.oid}
	var (
		data  []byte
		avail repo.Availability
		err   error
	)
	if ref.size > HugeBytes {
		// S3 guard: never read a huge file when its size is known.
		if ref.worktree {
			l.skip = "huge"
			return l
		}
		a, ok := p.d.Selector.Select(ref.path, nil)
		if !ok {
			l.skip = "no adapter"
			return l
		}
		// The store requires a sha256: with no bytes, the hash of the blob id stands in for it.
		l.adapter, l.oversize, l.size, l.sha = a, true, int(ref.size), sum([]byte(ref.oid.String()))
		return l
	}
	if ref.worktree {
		data, avail, err = p.d.Source.ReadFile(ctx, ri.root, ref.path)
		if err == nil && avail == repo.Present {
			l.oid = core.HashBlob(ri.algo, data)
		}
	} else {
		var b repo.Blob
		b, avail, err = p.d.Source.ReadBlob(ctx, ref.oid)
		data = b.Data
	}
	switch {
	case err != nil:
		l.skip, l.err = "unreadable", err
	case avail != repo.Present:
		l.skip = "unavailable"
	default:
		l.data = data
		if len(data) > HugeBytes {
			// The recorded size was missing or stale: cap what goes on to the adapter.
			l.oversize, l.size, l.sha, l.data = true, len(data), sum(data), nil
		}
		a, ok := p.d.Selector.Select(ref.path, contract.SniffOf(data))
		if !ok {
			l.skip = "no adapter"
			l.data = nil
		}
		l.adapter = a
	}
	return l
}

// job is one extraction with adapter, the file at path; write says whether its content row is written, facts
// whether its facts are the file's (only when adapter and path are the file's own).
type job struct {
	l       *loaded
	write   bool
	facts   bool
	adapter contract.Adapter
	path    core.RepoPath
}

// extraction is the result of one job.
type extraction struct {
	rec    *store.ContentRecord
	facts  []store.FactRecord
	failed bool
	// huge and timedOut say why the row is not a full extraction.
	huge, timedOut bool
}

// process reads the files, decides which contents need extraction, extracts them on the pool, writes them in file
// order and returns the facts of the extracted files (when wantFacts).
func (p *Pass) process(ctx context.Context, ri repoInfo, refs []fileRef, seen map[core.ContentOID]bool, wantFacts bool, res *Result) ([]store.FactRecord, error) {
	files, err := runPool(ctx, p.workers, refs, func(ctx context.Context, _ int, r fileRef) *loaded { return p.load(ctx, ri, r) })
	if err != nil {
		return nil, err
	}
	var ready []*loaded
	for _, l := range files {
		switch l.skip {
		case "":
			ready = append(ready, l)
		case "unavailable":
			res.Unavailable++
		case "no adapter":
			res.NoAdapter++
		case "huge":
			res.Huge++
		default:
			res.Unreadable++
			p.log.WarnContext(ctx, "content: file not read", "path", l.ref.path.String(), "err", l.err)
		}
	}
	if err := p.homes(ctx, ready); err != nil {
		return nil, err
	}
	need, err := p.needed(ctx, ready, seen)
	if err != nil {
		return nil, err
	}
	var jobs []job
	for _, l := range ready {
		home := l.content == l.adapter && l.contentPath == l.ref.path
		wrote := false
		if need[l.oid] && !seen[l.oid] {
			seen[l.oid] = true
			jobs = append(jobs, job{l: l, write: true, adapter: l.content, path: l.contentPath, facts: home})
			wrote = true
		}
		switch {
		case wantFacts && producesFacts(p.d.Selector, l.adapter.ID()) && (!wrote || !home):
			jobs = append(jobs, job{l: l, adapter: l.adapter, path: l.ref.path, facts: true})
		case !wrote:
			res.Current++
		}
	}
	outs, err := runPool(ctx, p.workers, jobs, func(ctx context.Context, _ int, j job) extraction { return p.extract(ctx, j) })
	if err != nil {
		return nil, err
	}
	var recs []*store.ContentRecord
	var rows []store.FactRecord
	for i, o := range outs {
		if !jobs[i].facts {
			o.facts = nil
		}
		if jobs[i].write {
			recs = append(recs, o.rec)
			res.Extracted++
			switch {
			case o.huge:
				res.Huge++
				res.SourceOnly++
			case o.timedOut:
				res.Timeouts++
			case o.failed:
				res.SourceOnly++
			}
		} else {
			res.FactsOnly++
		}
		if wantFacts {
			rows = append(rows, o.facts...)
		}
	}
	if len(recs) > 0 {
		err = p.d.Content.Update(ctx, func(tx store.ContentTx) error {
			for _, r := range recs {
				if err := tx.PutContent(r); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("content: write: %w", err)
		}
	}
	return rows, nil
}

// needed asks the store, per adapter, which of the files' contents have no current extraction.
func (p *Pass) needed(ctx context.Context, files []*loaded, seen map[core.ContentOID]bool) (map[core.ContentOID]bool, error) {
	type group struct {
		version int
		oids    []core.ContentOID
	}
	groups := map[contract.ID]*group{}
	first := map[core.ContentOID]bool{}
	for _, l := range files {
		if first[l.oid] || seen[l.oid] {
			continue
		}
		first[l.oid] = true
		id := l.content.ID()
		g := groups[id]
		if g == nil {
			g = &group{version: l.content.Version()}
			groups[id] = g
		}
		g.oids = append(g.oids, l.oid)
	}
	need := map[core.ContentOID]bool{}
	for _, id := range slices.Sorted(maps.Keys(groups)) {
		g := groups[id]
		oids, err := p.d.Content.NeedsExtraction(ctx, g.oids, store.AdapterVersion{ID: string(id), Version: g.version})
		if err != nil {
			return nil, fmt.Errorf("content: needs extraction: %w", err)
		}
		for _, o := range oids {
			need[o] = true
		}
	}
	return need, nil
}

// extract runs the adapter on one file. It gives the adapter bytes and metadata only (S33).
func (p *Pass) extract(ctx context.Context, j job) extraction {
	l := j.l
	a := j.adapter
	if l.oversize {
		st := stamp{adapter: a.ID(), version: a.Version(), parsedAt: p.d.Clock.Now().UTC(), language: l.ref.language}
		return extraction{rec: sourceOnly(l.oid, l.size, l.sha, &st, doc.ParseSourceOnly), huge: true}
	}
	in := contract.Input{Path: j.path, ContentOID: l.oid, Bytes: l.data, Sniff: contract.SniffOf(l.data)}
	ectx, cancel := context.WithTimeout(ctx, ParseGuard(p.timeout, len(l.data)))
	start := p.d.Clock.Now()
	out, err := safeExtract(ectx, a, in)
	cancel()
	end := p.d.Clock.Now()
	st := stamp{
		adapter: a.ID(), version: a.Version(), parseMS: float64(end.Sub(start)) / float64(time.Millisecond),
		parsedAt: end.UTC(), language: l.ref.language,
	}
	var rec *store.ContentRecord
	if err == nil {
		rec, err = record(l.oid, l.data, &out, st)
	}
	data := l.data
	if err != nil {
		if ctx.Err() != nil {
			return extraction{failed: true}
		}
		if errors.Is(err, context.DeadlineExceeded) {
			// The parse time ran out: a partial_timeout row at this adapter version (no sections: the adapter
			// returns an error, not partial output), so the content is not retried until the version changes.
			// A timing problem only warns (PERF-WARN, one line, not a WARN); the guard still frees a hung parse.
			p.log.InfoContext(ctx, "PERF-WARN content.parse: adapter over its hang guard", "adapter", string(a.ID()),
				"version", a.Version(), "path", l.ref.path.String(), "content", l.oid.String(),
				"bytes", len(l.data), "guard", ParseGuard(p.timeout, len(l.data)))
			return extraction{rec: sourceOnly(l.oid, len(data), sum(data), &st, doc.ParsePartialTimeout), timedOut: true}
		}
		p.adapterErrors.Add(1)
		p.log.WarnContext(ctx, "content: adapter failed", "adapter", string(a.ID()), "version", a.Version(),
			"path", l.ref.path.String(), "content", l.oid.String(), "err", err)
		return extraction{rec: sourceOnly(l.oid, len(data), sum(data), &st, doc.ParseSourceOnly), failed: true}
	}
	return extraction{rec: rec, facts: facts(l.ref.path, a.ID(), out.Facts)}
}

// homes sets every loaded file's content adapter: the one its blob's home file selects (HomeFiles), so that one
// blob gets one content row however many paths hold it (decisions/m3b-27-path-independent-content.md).
func (p *Pass) homes(ctx context.Context, files []*loaded) error {
	oids := make([]core.ContentOID, 0, len(files))
	for _, l := range files {
		oids = append(oids, l.oid)
	}
	homes, err := p.d.Index.HomeFiles(ctx, oids)
	if err != nil {
		return fmt.Errorf("content: home files: %w", err)
	}
	for _, l := range files {
		l.content, l.contentPath = l.adapter, l.ref.path
		h, ok := homes[l.oid]
		if !ok || h.Path == l.ref.path {
			continue
		}
		var sniff contract.Sniff
		if l.data != nil {
			sniff = contract.SniffOf(l.data)
		}
		if a, ok := p.d.Selector.Select(h.Path, sniff); ok {
			l.content, l.contentPath = a, h.Path
		}
	}
	return nil
}

// safeExtract calls the adapter and turns a panic into an error: one bad file must not stop the pass.
func safeExtract(ctx context.Context, a contract.Adapter, in contract.Input) (out contract.Output, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("adapter panicked: %v", r)
		}
	}()
	return a.Extract(ctx, in)
}
