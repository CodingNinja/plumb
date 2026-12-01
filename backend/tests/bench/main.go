// Command bench is the standing indexing benchmark (task ix-05, design/plans/indexing-scale.md). It runs a standalone
// plumbd over a repository with a fresh scratch data dir and records how long each stage of the index took, what it
// cost (peak resident memory of plumbd, index size) and how big the result is. It never fails on timing: a number
// over the plan's Targets table prints a PERF-WARN line and is recorded; only a hang past -max is reported (as
// status "hung"). One JSON line per run is appended to -out.
//
// Runs (-runs, comma separated):
//
//	cold   a fresh data dir over -telltale (read only: nothing is written into the repository)
//	warm   plumbd restarted on the cold run's data dir (needs cold in the same invocation); with -touch also one
//	       file is created in the repository and the time to its document and finding is measured
//	large  a fresh data dir over -large (a big public repository you cloned yourself)
//
// Stage times come from plumbd's own log lines ("pipeline: stage published", counted from the start of the run, as
// b2-04 did); the default branch's first finding and "all snapshots derived" are seen through the protocol
// (findings.list on the default scope; repos.list state ready with no snapshot pending or indexing in index.sqlite).
// Peak RSS is plumbd's own, sampled every 2 s. A user-write probe (tests/writeprobe) runs for -probe-for from the
// documents stage, the start of the busiest phase, and its annotate/setState latencies are summarised.
//
//	go run ./tests/bench -plumbd .build/bench/bin/plumbd -writeprobe .build/bench/bin/writeprobe \
//	    -scratch .build/bench/run -out ../design/perf/index-bench.jsonl -runs cold,warm -telltale ~/www/telltale
package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/protocol/gen"
)

// The Targets table of design/plans/indexing-scale.md. Warn-only.
const (
	targetFirstUseful      = 3 * time.Second
	targetFirstUsefulLarge = 5 * time.Second
	targetFindings         = 2 * time.Minute
	targetFindingsLarge    = 10 * time.Minute
	targetWriteP95         = 200 * time.Millisecond // b2-04: a user write must stay under this while the index runs
	settle                 = 5 * time.Second        // ready, with nothing pending, for this long = all derived
)

type config struct {
	plumbd, probe, scratch, out, sha string
	runs                             []string
	telltale, large                  string
	max, probeFor                    time.Duration
	dry, touch, keep                 bool
	dirty                            bool
}

func main() {
	var c config
	var runs string
	flag.StringVar(&c.plumbd, "plumbd", "", "the plumbd binary, built from this checkout")
	flag.StringVar(&c.probe, "writeprobe", "", "the writeprobe binary (empty: no user-write sample)")
	flag.StringVar(&c.scratch, "scratch", "", "scratch directory for data dirs and logs (a fresh sub directory per run)")
	flag.StringVar(&c.out, "out", "", "the JSONL file one line per run is appended to")
	flag.StringVar(&runs, "runs", "cold,warm", "cold, warm, large (comma separated)")
	flag.StringVar(&c.telltale, "telltale", "", "the repository for cold and warm")
	flag.StringVar(&c.large, "large", "", "the repository for large")
	flag.DurationVar(&c.max, "max", 90*time.Minute, "hang deadline per run")
	flag.DurationVar(&c.probeFor, "probe-for", time.Minute, "how long the user-write probe runs")
	flag.BoolVar(&c.dry, "dry", false, "label the lines dry: the repository is a small fixture, which is copied so it can be touched")
	flag.BoolVar(&c.touch, "touch", false, "warm: create one file in the repository and time its document and finding")
	flag.BoolVar(&c.keep, "keep", false, "keep the scratch data dirs (the logs are always kept)")
	flag.StringVar(&c.sha, "sha", "", "git sha of the checkout (default: git rev-parse)")
	flag.Parse()
	c.runs = strings.Split(runs, ",")
	if c.plumbd == "" || c.scratch == "" || c.out == "" {
		fatal("usage: bench -plumbd <bin> -scratch <dir> -out <file.jsonl> [-runs cold,warm,large] [-telltale <repo>] [-large <repo>]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runAll(ctx, &c); err != nil {
		fatal(err.Error())
	}
}

func fatal(msg string) {
	_, _ = fmt.Fprintln(os.Stderr, "bench:", msg)
	os.Exit(1)
}

func runAll(ctx context.Context, c *config) error {
	if c.sha == "" {
		c.sha = strings.TrimSpace(sh(ctx, "", "git", "rev-parse", "--short", "HEAD"))
	}
	c.dirty = strings.TrimSpace(sh(ctx, "", "git", "status", "--porcelain", "--untracked-files=no")) != ""
	var coldData string
	for _, kind := range c.runs {
		var repo string
		switch kind {
		case "cold", "warm":
			repo = c.telltale
		case "large":
			repo = c.large
		default:
			return fmt.Errorf("unknown run %q", kind)
		}
		if repo == "" {
			return fmt.Errorf("run %s needs its repository (-telltale / -large)", kind)
		}
		if kind == "warm" && coldData == "" {
			return errors.New("warm needs a cold run before it in -runs")
		}
		stamp := time.Now().Format("20060102-150405")
		dir := filepath.Join(c.scratch, stamp+"-"+kind)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
		data := filepath.Join(dir, "data")
		if kind == "warm" {
			data = coldData
		}
		res := runOne(ctx, c, kind, repo, data, dir)
		if kind == "cold" {
			coldData = data
		}
		if err := appendLine(c.out, res); err != nil {
			return err
		}
		res.print()
		if !c.keep && (kind != "cold" || !slices.Contains(c.runs, "warm")) {
			_ = os.RemoveAll(data)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if !c.keep && coldData != "" {
		_ = os.RemoveAll(coldData)
	}
	return nil
}

// Result is one line of design/perf/index-bench.jsonl. A stage that was not reached is null (never 0).
type Result struct {
	Time   string   `json:"time"`
	Run    string   `json:"run"` // cold, warm, large
	Dry    bool     `json:"dry,omitzero"`
	Status string   `json:"status"` // ok, hung (deadline), error
	Error  string   `json:"error,omitzero"`
	Sha    string   `json:"git_sha"`
	Dirty  bool     `json:"git_dirty,omitzero"`
	Repo   repoInfo `json:"repo"`
	// Stage times in ms from the start of the run (plumbd's own count).
	FirstUsefulMS   *int64 `json:"first_useful_ms"`
	DocumentsMS     *int64 `json:"documents_ms"`
	FirstFindingMS  *int64 `json:"default_first_finding_ms"` // findings.list on the default scope, 1 s resolution
	ColdDocumentsMS *int64 `json:"cold_documents_ms"`
	AllDerivedMS    *int64 `json:"all_snapshots_derived_ms"`
	TotalMS         *int64 `json:"total_ms"` // the same instant, or the deadline when hung
	// Every stage plumbd published, as ms from the start of the run by its log timestamp (symbols_* and later stages too).
	Stages      map[string]int64 `json:"stages"`
	StageOrder  []string         `json:"stage_order"`
	DocsSeenMS  *int64           `json:"documents_listed_ms"` // the first documents.list row on the default scope
	StartupMS   int64            `json:"startup_ms"`          // process start to the start of the run
	PeakRSSMB   float64          `json:"peak_rss_mb"`
	IndexDB     int64            `json:"index_db_bytes"`
	DataDir     int64            `json:"data_dir_bytes"`
	Snapshots   *int64           `json:"snapshots"`
	Commits     *int64           `json:"commits"`
	Pending     *int64           `json:"snapshots_not_ready_at_end"`
	Findings    *int64           `json:"findings_rows"`
	LoadStart   float64          `json:"load_start"`
	LoadEnd     float64          `json:"load_end"`
	LoadPeak    float64          `json:"load_peak"`
	NCPU        int              `json:"ncpu"`
	Probe       *probeSummary    `json:"write_probe,omitzero"`
	Touch       *touchResult     `json:"touch,omitzero"`
	PlumbdWarns int              `json:"plumbd_perf_warns"`
	Warnings    []string         `json:"perf_warnings"`
	Log         string           `json:"log"`

	large bool
}

type repoInfo struct {
	Path      string `json:"path"`
	Head      string `json:"head,omitzero"`
	Commits   int64  `json:"git_commits_all_refs,omitzero"`
	Worktrees int64  `json:"git_worktrees,omitzero"`
}

type probeSummary struct {
	Ops   map[string]opStats `json:"ops"`
	Start int64              `json:"started_at_ms"` // from the start of the run
	For   int64              `json:"for_ms"`
}

type opStats struct {
	N      int     `json:"n"`
	Errors int     `json:"errors,omitzero"`
	P50    float64 `json:"p50_ms"`
	P95    float64 `json:"p95_ms"`
	Max    float64 `json:"max_ms"`
}

type touchResult struct {
	DocumentMS *int64 `json:"document_ms"`
	FindingMS  *int64 `json:"finding_ms"`
	Error      string `json:"error,omitzero"`
}

// runState is what the log tail and the poller learn, read by the run loop.
type runState struct {
	mu          sync.Mutex
	runStart    time.Time // the run's start as plumbd counts it (a log line), else the process start
	haveStart   bool
	stages      map[string]int64 // plumbd's own ms of each stage (a symbols tier counts from its own start)
	stageAt     map[string]time.Time
	stageOrder  []string
	perfWarns   []string
	state       string
	readySince  time.Time // zero while not ready
	pending     int64
	havePending bool
	findingAt   time.Time
	docsAt      time.Time // the first documents.list answer with a row on the default scope
	repoID      string
	rssKB       int64
	loadPeak    float64
}

func (s *runState) setStart(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.haveStart {
		s.runStart, s.haveStart = t, true
	}
}

var (
	stageRE = regexp.MustCompile(`pipeline: stage published.* stage=(\w+) ms=(\d+)`)
	timeRE  = regexp.MustCompile(`^time=(\S+) `)
	startRE = regexp.MustCompile(`daemon: (cold index|warm|index|reindex|refresh)`) // the first one seen starts the run
	perfRE  = regexp.MustCompile(`msg="?(PERF-WARN[^"]*)`)
)

func logTime(l string) time.Time {
	if m := timeRE.FindStringSubmatch(l); m != nil {
		if t, err := time.Parse(time.RFC3339Nano, m[1]); err == nil {
			return t
		}
	}
	return time.Now()
}

func (s *runState) line(l string) {
	if m := stageRE.FindStringSubmatch(l); m != nil {
		ms, _ := strconv.ParseInt(m[2], 10, 64)
		s.mu.Lock()
		if _, ok := s.stages[m[1]]; !ok {
			s.stages[m[1]] = ms
			s.stageOrder = append(s.stageOrder, m[1])
			s.stageAt[m[1]] = logTime(l)
		}
		s.mu.Unlock()
		return
	}
	if m := perfRE.FindStringSubmatch(l); m != nil {
		s.mu.Lock()
		s.perfWarns = append(s.perfWarns, m[1])
		s.mu.Unlock()
		return
	}
	if startRE.MatchString(l) {
		if m := timeRE.FindStringSubmatch(l); m != nil {
			if t, err := time.Parse(time.RFC3339Nano, m[1]); err == nil {
				s.setStart(t)
			}
		}
	}
}

func runOne(ctx context.Context, c *config, kind, repo, data, dir string) *Result {
	res := &Result{
		Time: time.Now().Format(time.RFC3339), Run: kind, Dry: c.dry, Status: "ok", Sha: c.sha, Dirty: c.dirty,
		Stages: map[string]int64{}, NCPU: nproc(ctx), Warnings: []string{}, large: kind == "large",
		Log: filepath.Join(dir, "plumbd-"+kind+".log"),
	}
	fail := func(err error) *Result {
		res.Status, res.Error = "error", err.Error()
		return res
	}
	if c.dry { // a small fixture is copied: the warm touch writes into it
		cp := filepath.Join(dir, "repo-"+kind)
		if kind == "warm" {
			cp = filepath.Join(filepath.Dir(data), "repo-cold")
		}
		if _, err := os.Stat(cp); err != nil {
			if out, err := exec.CommandContext(ctx, "cp", "-Rp", repo, cp).CombinedOutput(); err != nil { //nolint:gosec // the caller names the fixture
				return fail(fmt.Errorf("copy fixture: %w: %s", err, out))
			}
		}
		repo = cp
	}
	repo, _ = filepath.Abs(repo)
	res.Repo = describeRepo(ctx, repo)
	if err := os.MkdirAll(data, 0o750); err != nil {
		return fail(err)
	}
	logf, err := os.Create(res.Log)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = logf.Close() }()

	st := &runState{stages: map[string]int64{}, stageAt: map[string]time.Time{}}
	res.LoadStart = load(ctx)
	spawn := time.Now()
	cmd := exec.Command(c.plumbd, "-mode", "standalone", "-data", data, "-repo", repo) //nolint:gosec // the bench runs the binary it was given
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	exited := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(exited) }()
	defer stopPlumbd(cmd, exited)

	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); tailLog(rctx, res.Log, st) }()
	go func() { defer wg.Done(); sampleRSS(rctx, cmd.Process.Pid, st) }()
	sock := filepath.Join(data, "run", "plumb.sock")
	cl := &lazyClient{socket: sock}
	defer cl.close()
	go func() { defer wg.Done(); poll(rctx, cl, filepath.Join(data, "Repos"), st) }()

	deadline := time.NewTimer(c.max)
	defer deadline.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var probeDone chan *probeSummary
	var probeStart time.Time
	var okSince time.Time
	lastProgress := time.Now()
	var doneAt time.Time
loop:
	for {
		select {
		case <-ctx.Done():
			res.Status, res.Error = "error", "interrupted"
			break loop
		case <-exited:
			res.Status, res.Error = "error", fmt.Sprintf("plumbd exited early: %v", waitErr)
			break loop
		case <-deadline.C:
			res.Status = "hung"
			break loop
		case <-tick.C:
		}
		st.mu.Lock()
		_, haveDocs := st.stages["documents"]
		haveFirst := !st.docsAt.IsZero() && !st.findingAt.IsZero()
		_, haveCold := st.stages["cold_documents"]
		ready, pend, havePend := st.state == string(gen.RepoStateReady), st.pending, st.havePending
		nstage := len(st.stages)
		st.mu.Unlock()
		if probeDone == nil && haveDocs && kind != "warm" && c.probe != "" && c.probeFor > 0 {
			probeStart = time.Now()
			probeDone = startProbe(ctx, c, sock, filepath.Join(dir, "writeprobe-"+kind+".csv"), probeStart)
		}
		// "All snapshots derived": the repository is ready, nothing is pending or indexing, and (cold) the
		// stages through cold_documents were published; held for settle so a flicker does not count.
		good := ready && havePend && pend == 0 && (haveCold || (kind == "warm" && haveFirst)) // a warm restart publishes no stages
		if good {
			if okSince.IsZero() {
				okSince = time.Now()
			}
			if time.Since(okSince) >= settle {
				doneAt = okSince
				break loop
			}
		} else {
			okSince = time.Time{}
		}
		if time.Since(lastProgress) >= 30*time.Second { // output keeps `job wait` from calling a quiet run hung
			lastProgress = time.Now()
			l := load(ctx)
			st.mu.Lock()
			st.loadPeak = max(st.loadPeak, l)
			state, rss := st.state, st.rssKB
			st.mu.Unlock()
			fmt.Printf("bench[%s] %5.0fs state=%s stages=%d pending=%d rss=%dMB load=%.1f\n",
				kind, time.Since(spawn).Seconds(), state, nstage, pend, rss/1024, l)
		}
	}
	end := time.Now()
	if !doneAt.IsZero() {
		end = doneAt
	}

	var touch *touchResult
	if res.Status == "ok" && kind == "warm" && c.touch {
		touch = doTouch(ctx, cl, repo, st)
	}
	cancel()
	wg.Wait()
	if probeDone != nil {
		res.Probe = <-probeDone
		if res.Probe != nil {
			res.Probe.Start = probeStart.Sub(runStart(st, spawn)).Milliseconds()
		}
	}
	res.Touch = touch
	res.LoadEnd = load(ctx)
	res.fill(st, spawn, end, doneAt, c.max)
	stopPlumbd(cmd, exited)
	res.collect(ctx, data)
	res.judge()
	return res
}

func runStart(st *runState, spawn time.Time) time.Time {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.haveStart {
		return st.runStart
	}
	return spawn
}

func (r *Result) fill(st *runState, spawn, end, doneAt time.Time, deadline time.Duration) {
	st.mu.Lock()
	defer st.mu.Unlock()
	start := spawn
	if st.haveStart {
		start = st.runStart
	}
	r.StartupMS = start.Sub(spawn).Milliseconds()
	for _, k := range st.stageOrder { // offsets from the start of the run, by the log's own timestamps
		if st.stageAt[k].After(end) {
			continue // a stage a later change (the warm touch) started
		}
		r.Stages[k] = st.stageAt[k].Sub(start).Milliseconds()
		r.StageOrder = append(r.StageOrder, k)
	}
	if !st.docsAt.IsZero() {
		r.DocsSeenMS = new(st.docsAt.Sub(start).Milliseconds())
	}
	stage := func(name string) *int64 {
		if v, ok := st.stages[name]; ok && !st.stageAt[name].After(end) {
			return new(v)
		}
		return nil
	}
	r.FirstUsefulMS, r.DocumentsMS, r.ColdDocumentsMS = stage("first_useful"), stage("documents"), stage("cold_documents")
	if r.FirstUsefulMS == nil || r.Run == "warm" { // a warm restart publishes no stages: the first screen is the first documents answer
		r.FirstUsefulMS = r.DocsSeenMS
	}
	if !st.findingAt.IsZero() {
		r.FirstFindingMS = new(st.findingAt.Sub(start).Milliseconds())
	}
	if !doneAt.IsZero() {
		r.AllDerivedMS = new(doneAt.Sub(start).Milliseconds())
	}
	r.TotalMS = new(end.Sub(start).Milliseconds())
	if r.Status == "hung" {
		r.TotalMS = new(deadline.Milliseconds())
	}
	r.PeakRSSMB = float64(st.rssKB) / 1024
	r.LoadPeak = max(st.loadPeak, r.LoadStart, r.LoadEnd)
	r.PlumbdWarns = len(st.perfWarns)
}

// collect reads sizes and counts from the data dir after plumbd stopped (so the WAL is folded in).
func (r *Result) collect(ctx context.Context, data string) {
	_ = filepath.WalkDir(data, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // a vanished file is skipped
		}
		if fi, err := d.Info(); err == nil {
			r.DataDir += fi.Size()
			if strings.HasPrefix(d.Name(), "index.sqlite") {
				r.IndexDB += fi.Size()
			}
		}
		return nil
	})
	matches, _ := filepath.Glob(filepath.Join(data, "Repos", "*", "index.sqlite"))
	if len(matches) == 0 {
		return
	}
	count := func(q string) *int64 {
		if n := query(ctx, matches[0], q); n >= 0 {
			return &n
		}
		return nil
	}
	r.Snapshots = count(`SELECT count(*) FROM snapshots`)
	r.Commits = count(`SELECT count(*) FROM commits`)
	r.Pending = count(`SELECT count(*) FROM snapshots WHERE state IN ('pending','indexing')`)
	r.Findings = count(`SELECT count(*) FROM findings`)
}

// query runs one read-only query through the sqlite3 command line tool (the index is not opened from Go: only
// internal/store does that) and returns its first column of the first row, -1 when the index cannot be read yet.
func query(ctx context.Context, db, q string) int64 {
	out, err := exec.CommandContext(ctx, "sqlite3", "-readonly", "-cmd", ".timeout 3000", db, q).Output() //nolint:gosec // our own query on the scratch index
	if err != nil {
		return -1
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// judge compares the run with the Targets table; warnings are recorded and printed, never an error.
func (r *Result) judge() {
	first, findings := targetFirstUseful, targetFindings
	if r.large {
		first, findings = targetFirstUsefulLarge, targetFindingsLarge
	}
	over := func(what string, got *int64, budget time.Duration) {
		switch {
		case got == nil:
			r.Warnings = append(r.Warnings, fmt.Sprintf("PERF-WARN index-bench.%s: not reached (budget %s, run %s, load %.1f)",
				what, budget, r.Status, r.LoadPeak))
		case time.Duration(*got)*time.Millisecond > budget:
			r.Warnings = append(r.Warnings, fmt.Sprintf("PERF-WARN index-bench.%s: %s (budget %s, load %.1f on %d cores)",
				what, (time.Duration(*got)*time.Millisecond).Round(time.Millisecond), budget, r.LoadPeak, r.NCPU))
		}
	}
	over("first_useful", r.FirstUsefulMS, first)
	over("default_first_finding", r.FirstFindingMS, findings)
	if r.Probe != nil {
		for _, op := range []string{"annotate", "setstate"} {
			if s, ok := r.Probe.Ops[op]; ok && s.N > 0 && time.Duration(s.P95*float64(time.Millisecond)) > targetWriteP95 {
				r.Warnings = append(r.Warnings, fmt.Sprintf("PERF-WARN index-bench.write_%s_p95: %.0f ms (budget %s: the UI is never blocked)",
					op, s.P95, targetWriteP95))
			}
		}
	}
	if r.Status == "hung" {
		r.Warnings = append(r.Warnings, fmt.Sprintf("PERF-WARN index-bench.deadline: HUNG, the index was not done at the deadline (%s)", r.Log))
	}
}

func (r *Result) print() {
	f := func(v *int64) string {
		if v == nil {
			return "not reached"
		}
		d := time.Duration(*v) * time.Millisecond
		if d < time.Minute {
			return fmt.Sprintf("%.1f s", d.Seconds())
		}
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	n := func(v *int64) string {
		if v == nil {
			return "?"
		}
		return strconv.FormatInt(*v, 10)
	}
	tag := r.Run
	if r.Dry {
		tag += " (dry)"
	}
	fmt.Printf("\n== index bench: %s  %s  sha %s  status %s ==\n", tag, filepath.Base(r.Repo.Path), r.Sha, strings.ToUpper(r.Status))
	rows := [][2]string{
		{"first_useful (first screen)", f(r.FirstUsefulMS)},
		{"documents.list first row (protocol)", f(r.DocsSeenMS)},
		{"documents", f(r.DocumentsMS)},
		{"default branch first finding", f(r.FirstFindingMS)},
		{"cold_documents", f(r.ColdDocumentsMS)},
		{"all snapshots derived", f(r.AllDerivedMS)},
		{"total", f(r.TotalMS)},
		{"peak RSS (plumbd)", fmt.Sprintf("%.0f MB", r.PeakRSSMB)},
		{"index DB / data dir", fmt.Sprintf("%.1f MB / %.1f MB", float64(r.IndexDB)/1e6, float64(r.DataDir)/1e6)},
		{"snapshots / commits / findings", n(r.Snapshots) + " / " + n(r.Commits) + " / " + n(r.Findings)},
		{"load at start / end / peak", fmt.Sprintf("%.1f / %.1f / %.1f (%d cores)", r.LoadStart, r.LoadEnd, r.LoadPeak, r.NCPU)},
	}
	if p := r.Probe; p != nil {
		for _, op := range []string{"annotate", "setstate", "ping"} {
			if s, ok := p.Ops[op]; ok {
				rows = append(rows, [2]string{"user write " + op, fmt.Sprintf("n=%d p50 %.0f ms p95 %.0f ms max %.0f ms", s.N, s.P50, s.P95, s.Max)})
			}
		}
	}
	if t := r.Touch; t != nil {
		rows = append(rows, [2]string{"touched file: document / finding", f(t.DocumentMS) + " / " + f(t.FindingMS) + " " + t.Error})
	}
	for _, row := range rows {
		fmt.Printf("  %-34s %s\n", row[0], row[1])
	}
	var parts []string
	for _, k := range r.StageOrder {
		parts = append(parts, fmt.Sprintf("%s %.1fs", k, float64(r.Stages[k])/1000))
	}
	fmt.Printf("  %-34s %s\n", "stages (at, from run start)", strings.Join(parts, ", "))
	if r.Error != "" {
		fmt.Println("  error:", r.Error)
	}
	for _, w := range r.Warnings {
		fmt.Println(w)
	}
	fmt.Printf("  log: %s\n", r.Log)
}

// ---- plumbd and its log ----

func stopPlumbd(cmd *exec.Cmd, exited <-chan struct{}) {
	select {
	case <-exited:
		return
	default:
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-exited:
	case <-time.After(30 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-exited
	}
}

func tailLog(ctx context.Context, path string, st *runState) {
	var off int64
	var partial []byte
	read := func() {
		f, err := os.Open(path) //nolint:gosec // our own log
		if err != nil {
			return
		}
		defer func() { _ = f.Close() }()
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return
		}
		b, _ := io.ReadAll(f)
		off += int64(len(b))
		partial = append(partial, b...)
		for {
			i := bytes.IndexByte(partial, '\n')
			if i < 0 {
				return
			}
			st.line(string(partial[:i]))
			partial = partial[i+1:]
		}
	}
	for {
		select {
		case <-ctx.Done():
			read()
			return
		case <-time.After(500 * time.Millisecond):
			read()
		}
	}
}

func sampleRSS(ctx context.Context, pid int, st *runState) {
	for {
		out, err := exec.CommandContext(ctx, "ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // a pid we started
		if err == nil {
			if kb, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
				st.mu.Lock()
				st.rssKB = max(st.rssKB, kb)
				st.mu.Unlock()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// ---- the protocol poller ----

func poll(ctx context.Context, cl *lazyClient, reposDir string, st *runState) {
	for n := 0; ; n++ {
		if c, err := cl.get(ctx); err == nil {
			pollOnce(ctx, c, st)
		}
		if n%5 == 0 {
			pending := pendingSnapshots(ctx, reposDir)
			st.mu.Lock()
			if pending >= 0 {
				st.pending, st.havePending = pending, true
			}
			st.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func pollOnce(ctx context.Context, c *client, st *runState) {
	var r gen.ReposListResult
	raw, err := c.call(ctx, gen.MethodReposList, map[string]any{})
	if err != nil || json.Unmarshal(raw, &r) != nil || len(r.Repos) == 0 {
		return
	}
	row := r.Repos[0]
	st.mu.Lock()
	st.repoID, st.state = row.RepoID, string(row.State)
	if row.State == gen.RepoStateReady {
		if st.readySince.IsZero() {
			st.readySince = time.Now()
		}
	} else {
		st.readySince = time.Time{}
	}
	haveDocs, haveFinding := !st.docsAt.IsZero(), !st.findingAt.IsZero()
	st.mu.Unlock()
	scope := map[string]any{"repo_id": row.RepoID, "kind": "default"}
	if !haveDocs {
		var d gen.DocumentsListResult
		raw, err := c.call(ctx, gen.MethodDocumentsList, map[string]any{"scope": scope, "limit": 1})
		if err == nil && json.Unmarshal(raw, &d) == nil && len(d.Items) > 0 {
			st.mu.Lock()
			st.docsAt = time.Now()
			st.mu.Unlock()
		}
	}
	if haveFinding {
		return
	}
	var f gen.FindingsListResult
	raw, err = c.call(ctx, gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 1})
	if err == nil && json.Unmarshal(raw, &f) == nil && len(f.Findings) > 0 {
		st.mu.Lock()
		st.findingAt = time.Now()
		st.mu.Unlock()
	}
}

// pendingSnapshots counts the snapshots still pending or indexing; -1 when the index is not readable yet.
func pendingSnapshots(ctx context.Context, reposDir string) int64 {
	matches, _ := filepath.Glob(filepath.Join(reposDir, "*", "index.sqlite"))
	if len(matches) == 0 {
		return -1
	}
	return query(ctx, matches[0], `SELECT count(*) FROM snapshots WHERE state IN ('pending','indexing')`)
}

// ---- the touched file (warm) ----

// doTouch creates one markdown file with a link to nowhere in the repository's main checkout and times how long
// until the working-tree scope lists its document and a finding that names it. The file is always removed again.
func doTouch(ctx context.Context, cl *lazyClient, repo string, st *runState) *touchResult {
	t := &touchResult{}
	name := fmt.Sprintf("plumb-bench-touch-%d.md", time.Now().Unix())
	path := filepath.Join(repo, name)
	body := "# Bench touch\n\nThis file is created by the indexing benchmark and removed again.\n\nSee [the missing page](./plumb-bench-no-such-page.md).\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Error = err.Error()
		return t
	}
	defer func() { _ = os.Remove(path) }()
	start := time.Now()
	st.mu.Lock()
	repoID := st.repoID
	st.mu.Unlock()
	scope := map[string]any{"repo_id": repoID, "kind": "working_tree"}
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) && (t.DocumentMS == nil || t.FindingMS == nil) && ctx.Err() == nil {
		c, err := cl.get(ctx)
		if err != nil {
			t.Error = err.Error()
			return t
		}
		if t.DocumentMS == nil {
			raw, err := c.call(ctx, gen.MethodDocumentsList, map[string]any{"scope": scope, "path_prefix": "plumb-bench-touch-", "limit": 5})
			switch {
			case err != nil:
				t.Error = "documents.list: " + err.Error()
			case bytes.Contains(raw, []byte(name)):
				t.DocumentMS = new(time.Since(start).Milliseconds())
			}
		}
		if t.FindingMS == nil {
			raw, err := c.call(ctx, gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 200})
			if err != nil {
				t.Error = "findings.list: " + err.Error()
			} else if bytes.Contains(raw, []byte(name)) {
				t.FindingMS = new(time.Since(start).Milliseconds())
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	if t.DocumentMS == nil || t.FindingMS == nil {
		t.Error = strings.TrimSpace(t.Error + " (not seen within 2 min)")
	} else {
		t.Error = ""
	}
	return t
}

// ---- the user-write probe ----

func startProbe(ctx context.Context, c *config, sock, csv string, _ time.Time) chan *probeSummary {
	done := make(chan *probeSummary, 1)
	go func() {
		cmd := exec.CommandContext(ctx, c.probe, "-socket", sock, "-out", csv, "-duration", c.probeFor.String(), "-every", "2s", "-idle", "0") //nolint:gosec // the bench runs the binary it was given
		_ = cmd.Run()
		done <- summariseProbe(csv, c.probeFor)
	}()
	return done
}

func summariseProbe(csv string, dur time.Duration) *probeSummary {
	b, err := os.ReadFile(csv) //nolint:gosec // our own file
	if err != nil {
		return nil
	}
	vals := map[string][]float64{}
	errs := map[string]int{}
	for i, l := range strings.Split(string(b), "\n") {
		parts := strings.SplitN(l, ",", 4)
		if i == 0 || len(parts) < 3 || strings.HasPrefix(parts[1], "state_") || parts[1] == "pick_document" || parts[1] == "first_finding" {
			continue
		}
		ms, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			continue
		}
		if len(parts) == 4 && parts[3] != "" {
			errs[parts[1]]++
			continue
		}
		vals[parts[1]] = append(vals[parts[1]], ms)
	}
	s := &probeSummary{Ops: map[string]opStats{}, For: dur.Milliseconds()}
	for op, v := range vals {
		sort.Float64s(v)
		pct := func(p float64) float64 { return v[min(len(v)-1, int(p*float64(len(v))))] }
		s.Ops[op] = opStats{N: len(v), Errors: errs[op], P50: pct(0.5), P95: pct(0.95), Max: v[len(v)-1]}
	}
	return s
}

// ---- protocol client (the same wire code as tests/writeprobe) ----

type lazyClient struct {
	socket string
	mu     sync.Mutex
	c      *client
}

func (l *lazyClient) get(ctx context.Context) (*client, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.c != nil {
		return l.c, nil
	}
	dctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	c, err := dial(dctx, l.socket)
	if err != nil {
		return nil, err
	}
	l.c = c
	return c, nil
}

func (l *lazyClient) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.c != nil {
		_ = l.c.ws.CloseNow()
	}
}

type client struct {
	ws      *websocket.Conn
	mu      sync.Mutex
	next    int
	pending map[string]chan frame
}

type frame struct {
	ID     string         `json:"id"`
	Result jsontext.Value `json:"result"`
	Error  *gen.RPCError  `json:"error"`
}

func dial(ctx context.Context, socket string) (*client, error) {
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
	var ws *websocket.Conn
	for {
		var err error
		var resp *http.Response
		ws, resp, err = websocket.Dial(ctx, "ws://plumbd"+gen.Path, &websocket.DialOptions{
			HTTPClient: hc, Subprotocols: []string{gen.Subprotocol}, CompressionMode: websocket.CompressionDisabled,
		})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(100 * time.Millisecond):
		}
	}
	ws.SetReadLimit(gen.MaxTextFrameBytes + 1024)
	c := &client{ws: ws, pending: map[string]chan frame{}}
	go c.read(context.WithoutCancel(ctx))
	_, err := c.call(ctx, gen.MethodSessionHello, map[string]any{
		"client":       map[string]string{"name": "plumb-bench", "version": "0", "platform": "macos", "build": "0"},
		"auth":         map[string]string{"kind": "peer"},
		"want":         map[string]any{"ops_version": gen.ProtocolVersion, "features": []string{}},
		"capabilities": []string{},
	})
	if err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	return c, nil
}

func (c *client) read(ctx context.Context) {
	for {
		_, data, err := c.ws.Read(ctx)
		if err != nil {
			return
		}
		var f frame
		if json.Unmarshal(data, &f) != nil || f.ID == "" {
			continue // a notification
		}
		c.mu.Lock()
		ch := c.pending[f.ID]
		delete(c.pending, f.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
}

func (c *client) call(ctx context.Context, method string, params any) (jsontext.Value, error) {
	c.mu.Lock()
	c.next++
	id := strconv.Itoa(c.next)
	ch := make(chan frame, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if err := c.ws.Write(ctx, websocket.MessageText, req); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	select {
	case f := <-ch:
		if f.Error != nil {
			return nil, f.Error
		}
		return f.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ---- small helpers ----

func sh(ctx context.Context, dir, name string, args ...string) string {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // fixed commands: git and sysctl
	cmd.Dir = dir
	out, _ := cmd.Output()
	return string(out)
}

func describeRepo(ctx context.Context, repo string) repoInfo {
	ri := repoInfo{Path: repo}
	ri.Head = strings.TrimSpace(sh(ctx, repo, "git", "rev-parse", "--short", "HEAD"))
	ri.Commits, _ = strconv.ParseInt(strings.TrimSpace(sh(ctx, repo, "git", "rev-list", "--all", "--count")), 10, 64)
	ri.Worktrees = int64(strings.Count(sh(ctx, repo, "git", "worktree", "list", "--porcelain"), "worktree "))
	return ri
}

func nproc(ctx context.Context) int {
	n, _ := strconv.Atoi(strings.TrimSpace(sh(ctx, "", "sysctl", "-n", "hw.ncpu")))
	return n
}

// load is the one-minute load average ("{ 1.2 3.4 5.6 }" from sysctl on macOS), -1 when unknown.
func load(ctx context.Context) float64 {
	f := strings.Fields(strings.Trim(strings.TrimSpace(sh(ctx, "", "sysctl", "-n", "vm.loadavg")), "{}"))
	if len(f) == 0 {
		return -1
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return -1
	}
	return v
}

func appendLine(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // a results file the repo tracks
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}
