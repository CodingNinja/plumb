package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/discovery"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/registry"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// Errors of the runtime; test with errors.Is.
var (
	// ErrClosed means the daemon (or the repository's runtime) is shutting down or shut down.
	ErrClosed = errors.New("daemon: closed")
	// ErrDataDirInRepo means the data directory lies inside a registered repository (or one being registered), where
	// writing it would write under a repository root (never-break rule 5).
	ErrDataDirInRepo = errors.New("daemon: the data directory is inside a repository")
	// ErrQueueFull means a repository's job queue is full (S10); the caller may try again later.
	ErrQueueFull = errors.New("daemon: the repository's job queue is full")
	// ErrNoWatcher means live updates are not configured (Config.Watch is nil), so watching cannot be paused or
	// resumed.
	ErrNoWatcher = errors.New("daemon: live updates are not configured")
)

// QueueSize bounds each repository's job queue (S10).
const QueueSize = 16

// listPage is the page size Open and Register list the registry with.
const listPage = 100

// Config configures Open.
type Config struct {
	// DataDir is the data directory (required): ledger, cache, activity and Repos/<id>/index.sqlite.
	DataDir string
	// Clock is the clock of every store, the registry and the pipelines (S14). Nil means clock.System.
	Clock clock.Clock
	// Logger may be nil (logs are dropped).
	Logger *slog.Logger
	// AIOff turns the AI job queue off: no router, nothing queued, the ai.* ops answer as AI off (m89-01).
	AIOff bool
	// Selector chooses the content adapters; nil means pipeline.DefaultSelector.
	Selector content.Selector
	// Git is the git executable; the zero value means discovery.Discover with default settings.
	Git contract.Executable
	// GitEnviron is the environment git inherits before the runner applies its contract (which adds
	// GIT_NO_LAZY_FETCH=1 and GIT_OPTIONAL_LOCKS=0 and strips redirecting variables). Nil means os.Environ.
	GitEnviron func() []string
	// Watch, when set, starts a repository's change detection once its runtime has opened the source and finished
	// its first job (live updates, mp-04). Nil means no live updates: jobs come only from Reconcile and Enqueue.
	Watch func(ctx context.Context, rt *RepoRuntime) (Watcher, error)
	// SettingFlags are the -setting key=value flags (the flag layer of the service settings, settings.go).
	SettingFlags []string
	// Environ is the environment the settings' environment layer reads (PLUMB_SETTING_*); nil means os.Environ.
	Environ func() []string
	// LogLevel, when set, follows the service.log_level setting live.
	LogLevel *slog.LevelVar
	// Location is the person's time zone: local days for the notification caps and the daily summary's time. Nil
	// means time.Local.
	Location *time.Location
	// NotificationEvery is how often the notification checks run (the summary time, gate results); zero means every
	// minute.
	NotificationEvery time.Duration
}

// Watcher is one repository's change detection. It feeds jobs through RepoRuntime.Enqueue.
type Watcher interface {
	// SetPaused stops (true) or resumes (false) watching, and keeps that state across restarts.
	SetPaused(ctx context.Context, paused bool) error
	// Paused reports whether watching is paused.
	Paused() bool
	// Close stops watching for good.
	Close() error
}

// Daemon is the runtime of one plumbd process: the stores, the registry and the repositories' runtimes.
type Daemon struct {
	cfg     Config
	dataDir string // symlink-resolved
	log     *slog.Logger
	clk     clock.Clock
	files   *files.Files
	ledger  *recledger.Ledger
	judg    *recledger.Judgments // the ledger with its judgment store (mp-11); Ledger() returns it
	led     store.LedgerStore    // judg plus the ledger snapshot reader (l2findings.go); Ledger() returns it
	feed    store.ChangeFeed     // the ledger's change feed: judgment rows trigger an L2 refresh (l2feed.go)
	reg     *registry.Registry
	facts   *discovery.FactsReader
	pool    *runner.Pool
	ids     ids.Source
	events  *events
	sched   *scheduler // which repository's background derive goes first (scheduler.go)

	settings settingsState // settings.go
	spool    spoolState    // the hook spool ingester (agents_spool.go)
	ai       aiState       // the AI job queue (ai.go)
	notes    *notifier     // notifications (notifications.go); nil when its ledger state could not be read

	regMu sync.Mutex // serialises Register, so registering one path twice at once adds one row

	mu     sync.Mutex
	closed bool
	repos  map[repo.RepoID]*RepoRuntime
}

var _ kit.Runtime = (*Daemon)(nil)

// Open opens the data directory's stores, builds the registry over the ledger and starts one RepoRuntime per
// registered repository. It refuses a data directory inside a registered repository with ErrDataDirInRepo. Open
// does not wait for the repositories' first jobs: see RepoRuntime.Wait.
func Open(ctx context.Context, cfg Config) (*Daemon, error) { //nolint:gocritic // hugeParam: built once per process; a value keeps the caller's Config unaliased.
	if cfg.DataDir == "" {
		return nil, errors.New("daemon: Config.DataDir is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.System{}
	}
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	exe := cfg.Git
	if exe.Path == "" {
		var err error
		if exe, err = discovery.Discover(ctx, discovery.Settings{}); err != nil {
			return nil, fmt.Errorf("daemon: %w", err)
		}
	}
	pool, err := runner.NewPool(runner.Config{Git: exe, Clock: cfg.Clock, Environ: cfg.GitEnviron})
	if err != nil {
		return nil, fmt.Errorf("daemon: %w", err)
	}
	cfg.Git = exe
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("daemon: data directory: %w", err)
	}
	idSource := ids.NewV7(cfg.Clock, rand.Reader)
	fs, err := files.Open(ctx, files.Layout{Base: dataDir}, files.Deps{Clock: cfg.Clock, Logger: log, IDs: idSource})
	if err != nil {
		return nil, fmt.Errorf("daemon: %w", err)
	}
	if dataDir, err = filepath.EvalSymlinks(dataDir); err != nil {
		return nil, errors.Join(fmt.Errorf("daemon: data directory: %w", err), fs.Close())
	}
	led, err := recledger.New(fs.Ledger())
	if err != nil {
		return nil, errors.Join(fmt.Errorf("daemon: ledger: %w", err), fs.Close())
	}
	judg, err := recledger.NewJudgments(led, cfg.Clock, idSource)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("daemon: judgments: %w", err), fs.Close())
	}
	snaps, err := recledger.NewSnapshots(fs.Ledger())
	if err != nil {
		return nil, errors.Join(fmt.Errorf("daemon: ledger snapshots: %w", err), fs.Close())
	}
	feed, err := infra.NewChangeFeed(ctx, fs.Ledger(), idSource)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("daemon: ledger change feed: %w", err), fs.Close())
	}
	facts := discovery.NewFactsReader(pool.ForRepo())
	reg, err := registry.New(registry.Deps{Store: led, Facts: facts, IDs: idSource, Clock: cfg.Clock})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("daemon: %w", err), fs.Close())
	}
	d := &Daemon{
		cfg: cfg, dataDir: dataDir, log: log, clk: cfg.Clock, files: fs, ledger: led, judg: judg, led: ledgerHandle{Judgments: judg, snaps: snaps}, feed: feed, reg: reg, facts: facts,
		pool: pool, ids: idSource, events: newEvents(), sched: &scheduler{}, repos: map[repo.RepoID]*RepoRuntime{},
	}
	rows, err := d.allRepositories(ctx)
	if err != nil {
		return nil, errors.Join(err, fs.Close())
	}
	for i := range rows {
		if root, inside := d.dataDirInside(rows[i].RootPath); inside {
			return nil, errors.Join(fmt.Errorf("%w: %s is inside registered repository %s (%s); move the data directory "+
				"out of it", ErrDataDirInRepo, dataDir, rows[i].ID, root), fs.Close())
		}
	}
	if d.notes, err = newNotifier(ctx, d); err != nil {
		log.WarnContext(ctx, "daemon: notifications are off: their ledger state is unreadable", "err", err)
		d.notes = nil
	}
	d.startAI(ctx) // before the repositories: each one's index-time AI listener needs the router
	for i := range rows {
		if _, err := d.start(ctx, &rows[i]); err != nil {
			return nil, errors.Join(err, d.Close())
		}
	}
	d.startSettings(ctx)
	d.startSpool()
	d.notes.start()
	log.InfoContext(ctx, "daemon: open", "data_dir", dataDir, "repos", len(rows))
	return d, nil
}

// allRepositories lists every registered repository, page by page (S9).
func (d *Daemon) allRepositories(ctx context.Context) ([]store.Repository, error) {
	var all []store.Repository
	page := store.Page{Limit: listPage}
	for {
		rows, next, err := d.reg.List(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("daemon: list repositories: %w", err)
		}
		all = append(all, rows...)
		if next == "" || len(rows) == 0 {
			return all, nil
		}
		page.Cursor = next
	}
}

// dataDirInside reports whether the data directory is root or lies below it, with root symlink-resolved when it
// exists.
func (d *Daemon) dataDirInside(root string) (string, bool) {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	rel, err := filepath.Rel(root, d.dataDir)
	if err != nil {
		return root, false
	}
	return root, rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// Register adds the repository (or plain folder) at path through the registry and starts its runtime. It is
// idempotent for the same real path: registering a path whose repository root is already registered returns the
// running runtime. A repository that contains the data directory is refused with ErrDataDirInRepo.
func (d *Daemon) Register(ctx context.Context, path string) (*RepoRuntime, error) {
	d.regMu.Lock()
	defer d.regMu.Unlock()
	if d.isClosed() {
		return nil, ErrClosed
	}
	root, err := d.rootOf(ctx, path)
	if err != nil {
		return nil, err
	}
	if _, inside := d.dataDirInside(root); inside {
		return nil, fmt.Errorf("%w: %s is inside %s; choose a data directory outside the repository", ErrDataDirInRepo,
			d.dataDir, root)
	}
	rows, err := d.allRepositories(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if sameRoot(rows[i].RootPath, root) {
			return d.start(ctx, &rows[i])
		}
	}
	row, err := d.reg.Add(ctx, actor.LocalOwner(), root)
	if err != nil {
		return nil, fmt.Errorf("daemon: register %s: %w", path, err)
	}
	d.log.InfoContext(ctx, "daemon: registered", "repo", row.ID.String(), "root", row.RootPath)
	return d.start(ctx, &row)
}

// rootOf returns the symlink-resolved root the registry would register for path: the main worktree root of the
// repository path is in, or the folder itself when it is not a repository.
func (d *Daemon) rootOf(ctx context.Context, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("daemon: register %s: %w", path, err)
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", fmt.Errorf("daemon: register %s: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("daemon: register %s: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("daemon: register %s: not a folder", path)
	}
	facts, err := d.facts.Read(ctx, abs)
	switch {
	case err == nil:
		if r, err := filepath.EvalSymlinks(facts.WorktreeRoot); err == nil {
			return r, nil
		}
		return facts.WorktreeRoot, nil
	case errors.Is(err, contract.ErrNotARepository):
		return abs, nil
	default:
		return "", fmt.Errorf("daemon: register %s: reading git facts: %w", path, err)
	}
}

// sameRoot compares a stored root path with a resolved one, resolving the stored one when it still exists.
func sameRoot(stored, resolved string) bool {
	if r, err := filepath.EvalSymlinks(stored); err == nil {
		stored = r
	}
	return filepath.Clean(stored) == filepath.Clean(resolved)
}

// start returns the runtime of row, starting it when it is not running.
func (d *Daemon) start(ctx context.Context, row *store.Repository) (*RepoRuntime, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	if rt, ok := d.repos[row.ID]; ok {
		return rt, nil
	}
	rt, err := newRepoRuntime(ctx, d, row)
	if err != nil {
		return nil, err
	}
	d.repos[row.ID] = rt
	d.notes.watch(rt)
	return rt, nil
}

func (d *Daemon) isClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

// Runtime returns the running runtime of id, or nil.
func (d *Daemon) Runtime(id repo.RepoID) *RepoRuntime {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.repos[id]
}

// Repos lists the registered repositories in the ledger's order (S9, S10).
func (d *Daemon) Repos(ctx context.Context, page store.Page) ([]kit.Repo, store.Cursor, error) {
	rows, next, err := d.reg.List(ctx, page)
	if err != nil {
		return nil, "", err
	}
	out := make([]kit.Repo, 0, len(rows))
	for i := range rows {
		rt, err := d.start(ctx, &rows[i])
		if err != nil {
			return nil, "", err
		}
		out = append(out, rt)
	}
	return out, next, nil
}

// Repo returns one registered repository; an id that is not registered or does not parse wraps kit.ErrRepoMissing.
func (d *Daemon) Repo(ctx context.Context, id string) (kit.Repo, error) {
	rid, err := ids.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("%w: %q is not a repository id", kit.ErrRepoMissing, id)
	}
	d.sched.touch(rid.String()) // the background scheduler serves the repository most recently asked for first
	if rt := d.Runtime(rid); rt != nil {
		return rt, nil
	}
	row, err := d.reg.Get(ctx, rid)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("%w: %s is not registered", kit.ErrRepoMissing, id)
	}
	if err != nil {
		return nil, err
	}
	return d.start(ctx, &row)
}

// SetViewing tells the daemon which repository a client is showing ("" for none): its background work goes first,
// and the others yield to it (scheduler.go). Without it the most recently asked repository counts.
func (d *Daemon) SetViewing(id string) { d.sched.setViewing(id) }

// Ledger is the ledger store.
func (d *Daemon) Ledger() store.LedgerStore { return d.led }

// Clock is the daemon's clock.
func (d *Daemon) Clock() clock.Clock { return d.clk }

// Logger is the daemon's logger.
func (d *Daemon) Logger() *slog.Logger { return d.log }

// Events carries the runtime's events.
func (d *Daemon) Events() kit.Events { return d.events }

// Files is the data directory's stores, for composition (plumbd) and tests.
func (d *Daemon) Files() *files.Files { return d.files }

// DataDir is the symlink-resolved data directory.
func (d *Daemon) DataDir() string { return d.dataDir }

// Close shuts down in order: every repository stops accepting jobs, cancels its running job (jobs are idempotent,
// S28) and closes its source; then the stores close. It is safe to call more than once.
func (d *Daemon) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	d.mu.Unlock()
	d.notes.close()
	d.stopSettings()
	d.mu.Lock()
	rts := make([]*RepoRuntime, 0, len(d.repos))
	for _, id := range slices.SortedFunc(maps.Keys(d.repos), ids.ID.Compare) {
		rts = append(rts, d.repos[id])
	}
	d.mu.Unlock()
	d.stopSpool()
	d.stopAI()
	var errs []error
	for _, rt := range rts {
		errs = append(errs, rt.close())
	}
	d.events.close()
	errs = append(errs, d.files.Close())
	return errors.Join(errs...)
}
