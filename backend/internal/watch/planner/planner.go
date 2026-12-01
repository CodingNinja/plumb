package planner

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/watch"
)

// Debounce defaults: ordinary events are held until Debounce passes without a new one, but never longer than
// MaxDebounce from the first, so continuous activity still flushes.
const (
	DefaultDebounce    = 3 * change.Latency
	DefaultMaxDebounce = 2 * time.Second
)

// Config describes one watched repository.
type Config struct {
	Repo repo.RepoID
	// Roots are the absolute worktree roots (main and linked). At least one.
	Roots []string
	// CommonDir is the absolute git common dir; "" for a plain folder.
	CommonDir string
	// Ignore is the prefilter for worktree paths; nil ignores only .git.
	Ignore *IgnoreTrie
	// Clock supplies the time; required.
	Clock clock.Clock
	// Debounce and MaxDebounce override the defaults when positive.
	Debounce    time.Duration
	MaxDebounce time.Duration
}

// Rename is a rename hint for lineage: two ItemRenamed events paired inside one batch.
type Rename struct {
	// Worktree is the absolute root both paths are relative to.
	Worktree string
	From, To core.RepoPath
}

// Output is what Push and Poll produce. Jobs are in a deterministic order.
type Output struct {
	Jobs    []change.Job
	Renames []Rename
}

type pathSet map[string]struct{}

type windowRec struct {
	at time.Time
	n  int
}

// Planner is the state machine. It is not safe for concurrent use: the owner serialises Push and Poll.
type Planner struct {
	cfg     Config
	roots   []string // sorted ascending; job order
	byDepth []int    // indexes into roots, longest path first
	common  string
	signals []string

	pending     map[int]pathSet // root index -> relative paths, debounced
	gitPending  pathSet         // common-dir-relative signal paths
	gitAll      bool            // a dropped event in the common dir: everything
	hasPending  bool
	firstAt     time.Time
	lastAt      time.Time
	window      []windowRec
	windowTotal int

	stormActive bool
	stormDirs   map[int]pathSet
	stormLast   time.Time
	stormSwitch bool
}

// New validates cfg and returns a planner.
func New(config *Config) (*Planner, error) {
	cfg := *config
	if cfg.Clock == nil {
		return nil, errors.New("planner: Config.Clock is required")
	}
	if len(cfg.Roots) == 0 {
		return nil, errors.New("planner: at least one root is required")
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = DefaultDebounce
	}
	if cfg.MaxDebounce <= 0 {
		cfg.MaxDebounce = DefaultMaxDebounce
	}
	p := &Planner{cfg: cfg, signals: change.GitMetadataSignals(), pending: map[int]pathSet{}, gitPending: pathSet{}}
	for _, r := range cfg.Roots {
		if !filepath.IsAbs(r) {
			return nil, fmt.Errorf("planner: root %q is not absolute", r)
		}
		p.roots = append(p.roots, filepath.Clean(r))
	}
	slices.Sort(p.roots)
	p.roots = slices.Compact(p.roots)
	p.byDepth = make([]int, len(p.roots))
	for i := range p.byDepth {
		p.byDepth[i] = i
	}
	sort.SliceStable(p.byDepth, func(a, b int) bool { return len(p.roots[p.byDepth[a]]) > len(p.roots[p.byDepth[b]]) })
	if cfg.CommonDir != "" {
		if !filepath.IsAbs(cfg.CommonDir) {
			return nil, fmt.Errorf("planner: common dir %q is not absolute", cfg.CommonDir)
		}
		p.common = filepath.Clean(cfg.CommonDir)
	}
	return p, nil
}

type locKind int

const (
	locNone locKind = iota
	locWorktree
	locCommon
)

// under returns p relative to root, slash-separated, and whether p is root or below it.
func under(root, p string) (string, bool) {
	if p == root {
		return "", true
	}
	if len(p) > len(root) && strings.HasPrefix(p, root) && p[len(root)] == os.PathSeparator {
		return filepath.ToSlash(p[len(root)+1:]), true
	}
	return "", false
}

func (p *Planner) locate(path string) (locKind, int, string) {
	if p.common != "" {
		if rel, ok := under(p.common, path); ok {
			return locCommon, 0, rel
		}
	}
	for _, i := range p.byDepth {
		if rel, ok := under(p.roots[i], path); ok {
			if rel == ".git" || strings.HasPrefix(rel, ".git/") {
				return locNone, 0, ""
			}
			return locWorktree, i, rel
		}
	}
	return locNone, 0, ""
}

const itemChange = watch.ItemCreated | watch.ItemRemoved | watch.ItemInodeMetaMod | watch.ItemRenamed |
	watch.ItemModified | watch.ItemFinderInfoMod | watch.ItemChangeOwner | watch.ItemXattrMod

func isSwitchSignal(rel string) bool { return rel == "HEAD" || rel == "logs/HEAD" }

// signal reports whether rel (relative to the common dir) is a git metadata signal. objects/** never is.
func (p *Planner) signal(rel string) bool {
	if rel == "objects" || strings.HasPrefix(rel, "objects/") {
		return false
	}
	for _, g := range p.signals {
		if globMatch(g, rel) {
			return true
		}
	}
	return false
}

// globMatch matches slash-separated globs with "*" for one whole segment and a trailing "**" for the subtree
// (including the directory itself).
func globMatch(pattern, rel string) bool {
	for pattern != "" {
		pseg, prest, _ := strings.Cut(pattern, "/")
		if pseg == "**" {
			return true
		}
		if rel == "" {
			return false
		}
		seg, rrest, _ := strings.Cut(rel, "/")
		if pseg != "*" && pseg != seg {
			return false
		}
		pattern, rel = prest, rrest
	}
	return rel == ""
}

// topOf is the first path element: the "top-level dirty directory". A file at the root is its own entry.
func topOf(rel string) string {
	top, _, _ := strings.Cut(rel, "/")
	return top
}

type renameKey struct {
	byFileID bool
	id       uint64
}

type renameCand struct {
	root int
	rel  string
}

func addTo(m map[int]pathSet, root int, rel string) {
	s := m[root]
	if s == nil {
		s = pathSet{}
		m[root] = s
	}
	s[rel] = struct{}{}
}

// Push feeds one batch. It returns the jobs and rename hints that need no waiting: dropped events, root changes,
// replay failures and rename pairs. Everything else waits in the debouncer or storm mode until Poll.
func (p *Planner) Push(batch []watch.Event) Output {
	now := p.cfg.Clock.Now()
	var (
		relocate         = pathSet{}
		replayImpossible bool
		subtree          = map[int]pathSet{}
		subtreeAll       = map[int]bool{}
		renames          = map[renameKey][]renameCand{}
		renameOrder      []renameKey
		counted          int
		sawSwitch        bool
		touchedPending   bool
	)
	for _, ev := range batch {
		kind, root, rel := p.locate(ev.Path)
		f := ev.Flags
		switch {
		case f&watch.ReplayUnavailable != 0:
			replayImpossible = true
			continue
		case f&watch.EventIDsWrapped != 0:
			replayImpossible = true
			continue
		case f&watch.RootChanged != 0:
			switch kind {
			case locWorktree:
				relocate[p.roots[root]] = struct{}{}
			case locNone:
				// outside every watched root
			case locCommon:
				relocate[p.common] = struct{}{}
			}
			continue
		case f&(watch.MustScanSubDirs|watch.UserDropped|watch.KernelDropped) != 0:
			switch kind {
			case locWorktree:
				if rel == "" {
					subtreeAll[root] = true
				} else if !p.cfg.Ignore.Ignored(rel) {
					addTo(subtree, root, rel)
				}
			case locNone:
				// outside every watched root
			case locCommon:
				p.gitAll, p.hasPending, touchedPending = true, true, true
			}
			continue
		case f&itemChange == 0:
			continue
		}
		switch kind {
		case locWorktree:
			if rel == "" || p.cfg.Ignore.Ignored(rel) {
				continue
			}
			counted++
			if p.stormActive {
				addTo(p.stormDirs, root, topOf(rel))
			} else {
				addTo(p.pending, root, rel)
				touchedPending = true
			}
			if f&watch.ItemRenamed != 0 {
				key := renameKey{id: ev.RenameKey}
				if ev.RenameKey == 0 {
					key = renameKey{byFileID: true, id: ev.FileID}
				}
				if key.id != 0 {
					if _, seen := renames[key]; !seen {
						renameOrder = append(renameOrder, key)
					}
					renames[key] = append(renames[key], renameCand{root, rel})
				}
			}
		case locNone:
			// outside every watched root
		case locCommon:
			if !p.signal(rel) {
				continue
			}
			if isSwitchSignal(rel) {
				sawSwitch = true
			}
			p.gitPending[rel] = struct{}{}
			touchedPending = true
		}
	}

	if counted > 0 {
		p.window = append(p.window, windowRec{now, counted})
		p.windowTotal += counted
	}
	p.pruneWindow(now)
	if !p.stormActive && p.windowTotal > change.StormPaths {
		p.startStorm()
	}
	if p.stormActive {
		if counted > 0 {
			p.stormLast = now
		}
		if sawSwitch {
			p.stormSwitch = true
			delete(p.gitPending, "HEAD")
			delete(p.gitPending, "logs/HEAD")
		}
	}
	if touchedPending && (len(p.gitPending) > 0 || p.gitAll || len(p.pending) > 0) {
		if !p.hasPending {
			p.firstAt = now
		}
		p.hasPending = true
		p.lastAt = now
	}

	var out Output
	for _, r := range slices.Sorted(maps.Keys(relocate)) {
		out.Jobs = append(out.Jobs, p.job(change.Relocate, r, nil))
	}
	if replayImpossible {
		out.Jobs = append(out.Jobs, p.job(change.ReplayImpossible, "", nil))
	}
	for i := range p.roots {
		switch {
		case subtreeAll[i]:
			out.Jobs = append(out.Jobs, p.job(change.Subtree, p.roots[i], nil))
		case len(subtree[i]) > 0:
			out.Jobs = append(out.Jobs, p.job(change.Subtree, p.roots[i], paths(subtree[i])))
		}
	}
	for _, key := range renameOrder {
		c := renames[key]
		if len(c) != 2 || c[0].root != c[1].root || c[0].rel == c[1].rel {
			continue
		}
		from, err1 := core.ParseRepoPath(c[0].rel)
		to, err2 := core.ParseRepoPath(c[1].rel)
		if err1 == nil && err2 == nil {
			out.Renames = append(out.Renames, Rename{Worktree: p.roots[c[0].root], From: from, To: to})
		}
	}
	return out
}

func (p *Planner) pruneWindow(now time.Time) {
	cut := now.Add(-change.StormWindow)
	i := 0
	for i < len(p.window) && !p.window[i].at.After(cut) {
		p.windowTotal -= p.window[i].n
		i++
	}
	p.window = p.window[i:]
}

// startStorm folds everything debounced so far into the dirty-directory record.
func (p *Planner) startStorm() {
	p.stormActive = true
	p.stormSwitch = false
	p.stormDirs = map[int]pathSet{}
	for root, set := range p.pending {
		for rel := range set {
			addTo(p.stormDirs, root, topOf(rel))
		}
	}
	p.pending = map[int]pathSet{}
	p.hasPending = len(p.gitPending) > 0 || p.gitAll
}

func paths(s pathSet) []core.RepoPath {
	out := make([]core.RepoPath, 0, len(s))
	for _, k := range slices.Sorted(maps.Keys(s)) {
		if rp, err := core.ParseRepoPath(k); err == nil {
			out = append(out, rp)
		}
	}
	return out
}

func (p *Planner) job(kind change.JobKind, worktree string, ps []core.RepoPath) change.Job {
	return change.Job{Repo: p.cfg.Repo, Kind: kind, Worktree: worktree, Paths: ps, Lane: change.P1}
}

// NextDeadline reports when Poll next has something to emit, or false when nothing is waiting.
func (p *Planner) NextDeadline() (time.Time, bool) {
	if p.stormActive {
		return p.stormLast.Add(change.StormQuiet), true
	}
	if p.hasPending {
		return p.flushAt(), true
	}
	return time.Time{}, false
}

func (p *Planner) flushAt() time.Time {
	quiet := p.lastAt.Add(p.cfg.Debounce)
	if limit := p.firstAt.Add(p.cfg.MaxDebounce); limit.Before(quiet) {
		return limit
	}
	return quiet
}

// Poll emits what is due at the clock's current time: the storm job (or snapshot switch) after StormQuiet of
// silence, or the debounced job per worktree plus one git metadata job.
func (p *Planner) Poll() Output {
	now := p.cfg.Clock.Now()
	p.pruneWindow(now)
	var out Output
	if p.stormActive {
		if now.Before(p.stormLast.Add(change.StormQuiet)) {
			return out
		}
		if p.stormSwitch {
			out.Jobs = append(out.Jobs, p.job(change.SnapshotSwitch, "", nil))
		} else {
			for i := range p.roots {
				if set := p.stormDirs[i]; len(set) > 0 {
					out.Jobs = append(out.Jobs, p.job(change.Storm, p.roots[i], paths(set)))
				}
			}
		}
		p.stormActive, p.stormDirs, p.stormSwitch = false, nil, false
		p.window, p.windowTotal = nil, 0
	}
	if !p.hasPending || now.Before(p.flushAt()) {
		return out
	}
	for i := range p.roots {
		if set := p.pending[i]; len(set) > 0 {
			out.Jobs = append(out.Jobs, p.job(change.Fast, p.roots[i], paths(set)))
		}
	}
	if p.gitAll || len(p.gitPending) > 0 {
		var ps []core.RepoPath
		if !p.gitAll {
			ps = paths(p.gitPending)
		}
		out.Jobs = append(out.Jobs, p.job(change.GitMetadata, "", ps))
	}
	p.pending, p.gitPending, p.gitAll, p.hasPending = map[int]pathSet{}, pathSet{}, false, false
	return out
}

// JobsForTrigger is the reconcile table (§10.1): launch with a replayable checkpoint needs nothing, launch without
// one and the periodic, wake and mount triggers ask for a fast reconcile, the daily trigger for a deep one. All
// run in the bulk lane over the whole repository. An unknown trigger yields no jobs.
func JobsForTrigger(id repo.RepoID, t change.Trigger, replayPossible bool) []change.Job {
	var kind change.JobKind
	switch t {
	case change.Launch:
		if replayPossible {
			return nil
		}
		kind = change.Fast
	case change.Wake, change.Mount, change.Periodic:
		kind = change.Fast
	case change.Daily:
		kind = change.Deep
	default:
		return nil
	}
	return []change.Job{{Repo: id, Kind: kind, Lane: change.P2, Periodic: t == change.Periodic}}
}
