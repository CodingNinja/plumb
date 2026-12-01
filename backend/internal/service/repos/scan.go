package repos

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/watch/volumes"
)

// repos.scan looks inside a folder before anything is added. It only reads: no index is opened, nothing is written,
// no folder is registered. Repositories are found by their ".git" entry (no git process per repository, so a folder
// of hundreds of clones stays cheap); git itself runs once per scan, to learn whether it works on this Mac.

const (
	scanMaxDepth     = 3               // folders below the scanned one that are looked at for repositories
	scanDefaultRepos = 200             // the most repositories returned when the caller does not say
	scanGitTimeout   = 3 * time.Second // the whole git probe
	scanRepoBudget   = 3 * time.Second // counting the documents of one repository stops here: counts are estimates
	scanTotalBudget  = 30 * time.Second
	scanWorkers      = 8
	scanEntryCap     = 1 << 21 // never look at more files than this in one repository
	scanTooOldFix    = "brew install git"
)

// scanSkipped are the folders of generated or downloaded files: not looked into, counted in skipped_count.
var scanSkipped = map[string]bool{
	"node_modules": true, ".build": true, "DerivedData": true, "Pods": true, "vendor": true,
	".venv": true, "target": true, "dist": true, "build": true,
}

var scanDocExt = map[string]bool{".md": true, ".markdown": true, ".mdx": true}

var scanSourceExt = map[string]bool{
	".go": true, ".swift": true, ".m": true, ".mm": true, ".h": true, ".c": true, ".cc": true, ".cpp": true,
	".rs": true, ".py": true, ".rb": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".java": true,
	".kt": true, ".cs": true, ".php": true, ".sh": true, ".scala": true, ".lua": true, ".dart": true, ".zig": true,
}

// scanner holds what one scan needs from outside: where git is, and which folders Plumb already watches.
type scanner struct {
	// git is the git executable; empty looks it up on PATH.
	git string
	// registered are the root folders of the repositories Plumb already watches.
	registered []string
}

// found is one repository, or one plain folder, the walk came across.
type found struct {
	row    gen.RepoScanRepo
	gitDir string // the repository's own git folder; "" for a plain folder
}

// walk is one scan's traversal.
type walk struct {
	ctx        context.Context
	repos      map[string]*found // by repository root
	plain      []*found          // the scanned folder's own subfolders: rows only when they hold documents
	skipped    int64
	rootIsRepo bool
}

// scan answers repos.scan for the absolute folder root.
func (s *scanner) scan(ctx context.Context, root string, maxRepos int64) (*gen.RepoScanResult, error) {
	if maxRepos <= 0 {
		maxRepos = scanDefaultRepos
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(resolved); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, &notAFolderError{root}
	}
	w := &walk{ctx: ctx, repos: map[string]*found{}}
	w.dir(resolved, 0, true)

	res := &gen.RepoScanResult{
		Path: root, Outcome: gen.RepoScanOutcomeNotARepository, Repos: []gen.RepoScanRepo{},
		SkippedCount: w.skipped, Meta: gen.ResultMeta{SnapshotID: "scan"},
	}
	rows := make([]*found, 0, len(w.repos))
	for _, f := range w.repos {
		rows = append(rows, f)
	}
	if len(rows) > 0 {
		rows = append(rows, w.plain...)
	}
	count(ctx, rows)
	rows = slices.DeleteFunc(rows, func(f *found) bool { return f.gitDir == "" && f.row.DocCount == 0 })
	registered := make([]string, 0, len(s.registered))
	for _, r := range s.registered {
		registered = append(registered, resolveQuiet(r))
	}
	for _, f := range rows {
		f.finish(ctx, registered)
	}
	slices.SortFunc(rows, func(a, b *found) int {
		if a.row.DocCount != b.row.DocCount {
			return int(b.row.DocCount - a.row.DocCount)
		}
		return strings.Compare(a.row.Path, b.row.Path)
	})
	if int64(len(rows)) > maxRepos {
		rows, res.Truncated = rows[:maxRepos], true
	}

	var target string
	if len(w.repos) > 0 {
		target = probeTarget(rows)
	}
	res.Git = s.probeGit(ctx, target)
	switch {
	case res.Git.State == gen.RepoScanGitStateMissing:
		res.Outcome = gen.RepoScanOutcomeGitMissing
	case len(w.repos) == 0:
	case w.rootIsRepo:
		res.Outcome = gen.RepoScanOutcomeRepository
	default:
		res.Outcome = gen.RepoScanOutcomeFolderOfRepositories
	}
	if res.Outcome == gen.RepoScanOutcomeRepository || res.Outcome == gen.RepoScanOutcomeFolderOfRepositories {
		for _, f := range rows {
			res.Repos = append(res.Repos, f.row)
		}
	}
	return res, nil
}

type notAFolderError struct{ path string }

func (e *notAFolderError) Error() string    { return "repos: " + e.path + " is not an existing folder" }
func (e *notAFolderError) NotAFolder() bool { return true }

// dir looks at one folder, depth folders below the scanned one, for repositories.
func (w *walk) dir(path string, depth int, top bool) {
	if w.ctx.Err() != nil {
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}
	isRepo := false
	if i := slices.IndexFunc(entries, func(e os.DirEntry) bool { return e.Name() == ".git" }); i >= 0 {
		switch kind, gitDir, mainRoot := classifyGit(path, entries[i]); kind {
		case gitLinked:
			// A linked working copy belongs to its main repository: list that one, once, and do not look inside.
			if mainRoot != "" {
				w.add(mainRoot, filepath.Join(mainRoot, ".git"))
				w.rootIsRepo = w.rootIsRepo || top
			}
			return
		case gitRepo:
			w.add(path, gitDir)
			isRepo = true
			w.rootIsRepo = w.rootIsRepo || top
		}
	}
	if depth >= scanMaxDepth {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || name == ".git" { // symbolic links are not followed
			continue
		}
		if scanSkipped[name] {
			w.skipped++
			continue
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		child := filepath.Join(path, name)
		if top && !isRepo {
			w.plain = append(w.plain, &found{row: gen.RepoScanRepo{Path: child, Name: name}})
		}
		w.dir(child, depth+1, false)
	}
}

func (w *walk) add(root, gitDir string) {
	if _, ok := w.repos[root]; !ok {
		w.repos[root] = &found{row: gen.RepoScanRepo{Path: root, Name: filepath.Base(root)}, gitDir: gitDir}
	}
}

type gitKind int

const (
	gitNone   gitKind = iota
	gitRepo           // a repository (a clone, a submodule, a repository with its git folder elsewhere)
	gitLinked         // a linked working copy of another repository
)

// classifyGit reads the ".git" entry of dir: a folder is a repository; a file points at the real git folder, which
// belongs to a linked working copy when it names a common folder (mainRoot is then that repository's top folder).
func classifyGit(dir string, e os.DirEntry) (kind gitKind, gitDir, mainRoot string) {
	p := filepath.Join(dir, ".git")
	if e.IsDir() {
		if _, err := os.Stat(filepath.Join(p, "HEAD")); err != nil {
			return gitNone, "", ""
		}
		return gitRepo, p, ""
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) > 4096 {
		return gitNone, "", ""
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return gitNone, "", ""
	}
	gitDir = strings.TrimSpace(target)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	gitDir = resolveQuiet(gitDir)
	if _, err := os.Stat(filepath.Join(gitDir, "HEAD")); err != nil {
		return gitNone, "", ""
	}
	cb, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return gitRepo, gitDir, ""
	}
	common := strings.TrimSpace(string(cb))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}
	common = resolveQuiet(common)
	if filepath.Base(common) != ".git" { // the main repository is bare: there is no folder to offer
		return gitLinked, "", ""
	}
	return gitLinked, "", filepath.Dir(common)
}

func resolveQuiet(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// count fills in the document and source counts of rows, a few at a time. Each folder gets a few seconds; what it
// finds by then is the estimate. Folders that hold their own repository are not counted into the one around them.
func count(ctx context.Context, rows []*found) {
	overall := time.Now().Add(scanTotalBudget)
	var wg sync.WaitGroup
	sem := make(chan struct{}, scanWorkers)
	for _, f := range rows {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			deadline := time.Now().Add(scanRepoBudget)
			if overall.Before(deadline) {
				deadline = overall
			}
			c := counter{ctx: ctx, deadline: deadline}
			c.dir(f.row.Path, f.gitDir != "")
			f.row.DocCount, f.row.SourceFileCount = c.docs, c.source
		}()
	}
	wg.Wait()
}

type counter struct {
	ctx          context.Context
	deadline     time.Time
	docs, source int64
	seen         int
}

func (c *counter) over() bool {
	return c.ctx.Err() != nil || c.seen >= scanEntryCap || time.Now().After(c.deadline)
}

func (c *counter) dir(path string, top bool) {
	if c.over() {
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}
	if !top && slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == ".git" }) {
		return // another repository, or a linked working copy: its own row
	}
	for _, e := range entries {
		name := e.Name()
		c.seen++
		switch {
		case e.IsDir():
			if name != ".git" && !scanSkipped[name] {
				c.dir(filepath.Join(path, name), false)
			}
		case e.Type().IsRegular():
			switch ext := strings.ToLower(filepath.Ext(name)); {
			case scanDocExt[ext]:
				c.docs++
			case scanSourceExt[ext]:
				c.source++
			}
		}
	}
}

// finish fills in what is not counted: the branch, the extra working copies, whether it is watched already, and
// whether the folder lives somewhere slow or online-only.
func (f *found) finish(ctx context.Context, registered []string) {
	if f.gitDir != "" {
		f.row.HasGit = true
		f.row.Branch = branchOf(f.gitDir)
		f.row.Worktrees = linkedCopies(f.gitDir)
	}
	f.row.AlreadyAdded = slices.Contains(registered, f.row.Path)
	if kind, _, err := volumes.Classify(ctx, f.row.Path); err == nil {
		f.row.NetworkVolume = kind == repo.VolumeNetwork
		f.row.IcloudWarning = kind == repo.VolumeICloudDrive
	}
}

// branchOf is the branch gitDir has checked out; empty when HEAD points at a commit.
func branchOf(gitDir string) string {
	b, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	ref, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/")
	if !ok {
		return ""
	}
	return ref
}

// linkedCopies is the number of extra working copies git lists for the repository whose git folder is gitDir.
func linkedCopies(gitDir string) int64 {
	es, err := os.ReadDir(filepath.Join(gitDir, "worktrees"))
	if err != nil {
		return 0
	}
	var n int64
	for _, e := range es {
		if _, err := os.Stat(filepath.Join(gitDir, "worktrees", e.Name(), "gitdir")); err == nil {
			n++
		}
	}
	return n
}

// probeTarget is the repository the git probe tries: one owned by somebody else when there is one (git refuses
// those), else the first.
func probeTarget(rows []*found) string {
	uid := os.Getuid()
	first := ""
	for _, f := range rows {
		if f.gitDir == "" {
			continue
		}
		if first == "" {
			first = f.row.Path
		}
		if fi, err := os.Stat(f.row.Path); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uid {
				return f.row.Path
			}
		}
	}
	return first
}

var gitVersionRE = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// probeGit runs git once: its version, then (when there is a repository to try) a read of that repository, which
// is where git refuses a folder somebody else owns. The whole probe has three seconds.
func (s *scanner) probeGit(ctx context.Context, target string) gen.RepoScanGit {
	ctx, cancel := context.WithTimeout(ctx, scanGitTimeout)
	defer cancel()
	git := s.git
	if git == "" {
		p, err := exec.LookPath("git")
		if err != nil {
			return gen.RepoScanGit{State: gen.RepoScanGitStateMissing}
		}
		git = p
	}
	out, _, err := runGit(ctx, git, "", "--version")
	if err != nil {
		return gen.RepoScanGit{State: gen.RepoScanGitStateMissing}
	}
	m := gitVersionRE.FindStringSubmatch(string(out))
	if m == nil {
		return gen.RepoScanGit{State: gen.RepoScanGitStateMissing}
	}
	version := m[1] + "." + m[2]
	if m[3] != "" {
		version += "." + m[3]
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < 2 || (major == 2 && minor < 36) {
		return gen.RepoScanGit{State: gen.RepoScanGitStateTooOld, Version: version, FixCommand: scanTooOldFix}
	}
	if target != "" {
		_, stderr, err := runGit(ctx, git, target, "rev-parse", "--git-dir")
		if err != nil {
			if p, ok := dubiousPath(stderr); ok {
				return gen.RepoScanGit{
					State: gen.RepoScanGitStateDubiousOwnership, Version: version, ProblemPath: p,
					FixCommand: runner.SafeDirectoryFixLine(p),
				}
			}
		}
	}
	return gen.RepoScanGit{State: gen.RepoScanGitStateOk, Version: version}
}

func runGit(ctx context.Context, git, dir string, args ...string) (stdout, stderr []byte, err error) {
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	cmd := exec.CommandContext(ctx, git, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = 500 * time.Millisecond
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.Bytes(), e.Bytes(), err
}

// dubiousPath is the folder git named in "fatal: detected dubious ownership in repository at '<path>'".
func dubiousPath(stderr []byte) (string, bool) {
	const prefix = "fatal: detected dubious ownership in repository at '"
	for line := range strings.Lines(string(stderr)) {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), prefix)
		if !ok {
			continue
		}
		if end := strings.LastIndexByte(rest, '\''); end > 0 {
			return rest[:end], true
		}
	}
	return "", false
}
