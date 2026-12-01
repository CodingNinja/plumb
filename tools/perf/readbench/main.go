// Command readbench is the read bench (ticket pf-02, design/perf/README.md): it starts a plumbd on a copy of a real
// data directory, replays the calls the Mac app makes to open its pages, N rounds idle and N while a forced reindex
// runs, and writes per page op p50/p95/max, the machine load and a hash of the canonical answer. With -compare it
// fails when any op's answer differs from an earlier run's, so a speed fix that changes an answer is caught.
//
// Normally run through tools/perf/readbench/readbench.sh, which makes the copy and builds plumbd.
//
//	readbench -plumbd <bin> -data <copy> -out run.json [-responses dir] [-compare old.json] [-record bench.jsonl]
//	readbench compare old.json new.json
package main

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type options struct {
	plumbd, data, socket, label, gitSHA, opsVersion   string
	out, responses, compare, record                   string
	gitDirty, loaded                                  bool
	n, loadedN                                        int
	loadedMax, loadedEvery, callTimeout, startTimeout time.Duration
	repo, doc, system, query                          string
	settle                                            bool
	settleQuiet, settleMax                            time.Duration
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "compare" {
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: readbench compare <old.json> <new.json>")
			os.Exit(2)
		}
		os.Exit(compareFiles(os.Args[2], os.Args[3]))
	}
	var o options
	flag.StringVar(&o.plumbd, "plumbd", "", "plumbd binary to start")
	flag.StringVar(&o.data, "data", "", "data directory: a COPY (the loaded phase reindexes into it)")
	flag.StringVar(&o.socket, "socket", "", "socket path (default <data>/run/plumb.sock)")
	flag.StringVar(&o.label, "label", "run", "name of this run (before, after, pf-04-after, ...)")
	flag.StringVar(&o.gitSHA, "git-sha", "", "commit plumbd was built from (recorded)")
	flag.BoolVar(&o.gitDirty, "git-dirty", false, "plumbd was built from uncommitted changes (recorded)")
	flag.StringVar(&o.opsVersion, "ops-version", "plumb.v1.6", "protocol version said in session.hello")
	flag.StringVar(&o.out, "out", "readbench.json", "result file")
	flag.StringVar(&o.responses, "responses", "", "directory for the canonical answers, one file per op (for diffs)")
	flag.StringVar(&o.compare, "compare", "", "an earlier result: exit 1 if any op's answer differs from it")
	flag.StringVar(&o.record, "record", "", "append this run as one line to this JSONL file (design/perf/read-bench.jsonl)")
	flag.IntVar(&o.n, "n", 20, "idle rounds (every op once per round)")
	flag.BoolVar(&o.loaded, "loaded", true, "also time rounds while a forced reindex (repos.reconcile deep) runs")
	flag.IntVar(&o.loadedN, "loaded-n", 0, "most rounds while loaded (default -n)")
	flag.DurationVar(&o.loadedMax, "loaded-max", 15*time.Minute, "stop the loaded phase after this long")
	flag.DurationVar(&o.loadedEvery, "loaded-every", 30*time.Second, "start a loaded round at most this often, so the rounds cover the reindex's stages, not only its start")
	flag.DurationVar(&o.callTimeout, "call-timeout", 2*time.Minute, "a call with no answer by then fails the run (a hang)")
	flag.DurationVar(&o.startTimeout, "start-timeout", 5*time.Minute, "longest wait for plumbd to open the copy")
	flag.StringVar(&o.repo, "repo", "fish-mfd", "repository to bench: the first whose name or path contains this")
	flag.StringVar(&o.doc, "doc", "", "document to open, by path (default: the shortest README.md, else the first)")
	flag.StringVar(&o.system, "system", "weather", "system page to open: the first whose name or key contains this")
	flag.StringVar(&o.query, "query", "weather", "search words")
	flag.BoolVar(&o.settle, "settle", false, "only start plumbd on -data and wait until no repository is indexing, then stop (snapshot)")
	flag.DurationVar(&o.settleQuiet, "settle-quiet", 60*time.Second, "-settle: how long every repository must stay not indexing")
	flag.DurationVar(&o.settleMax, "settle-max", 90*time.Minute, "-settle: give up after this long")
	flag.Parse()
	if o.loadedN == 0 {
		o.loadedN = o.n
	}
	if o.plumbd == "" || o.data == "" {
		fmt.Fprintln(os.Stderr, "readbench: -plumbd and -data are required (use tools/perf/readbench/readbench.sh run)")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if o.settle {
		if err := settle(ctx, &o); err != nil {
			fmt.Fprintln(os.Stderr, "readbench:", err)
			os.Exit(1)
		}
		return
	}
	res, err := run(ctx, &o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "readbench:", err)
		os.Exit(1)
	}
	printSummary(res)
	if o.compare != "" {
		old, err := load(o.compare)
		if err != nil {
			fmt.Fprintln(os.Stderr, "readbench:", err)
			os.Exit(1)
		}
		os.Exit(compareResults(old, res))
	}
}

// Result is one run, as written to -out and (one line) to -record.
type Result struct {
	Kind         string         `json:"kind"`
	Version      int            `json:"version"`
	Label        string         `json:"label"`
	At           string         `json:"at"`
	GitSHA       string         `json:"git_sha"`
	GitDirty     bool           `json:"git_dirty"`
	Snapshot     jsontext.Value `json:"snapshot,omitzero"`
	Repo         Target         `json:"repo"`
	Doc          string         `json:"doc"`
	System       string         `json:"system"`
	Query        string         `json:"query"`
	Machine      Machine        `json:"machine"`
	Rounds       Rounds         `json:"rounds"`
	Ops          []*OpResult    `json:"ops"`
	ResponsesDir string         `json:"responses_dir,omitzero"`
}

// Target is the repository benched.
type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// Machine is how busy the machine was: the 1-minute load average at the start and end and its peak in each phase.
type Machine struct {
	NCPU       int     `json:"ncpu"`
	OS         string  `json:"os"`
	LoadStart  float64 `json:"load_start"`
	LoadEnd    float64 `json:"load_end"`
	IdlePeak   float64 `json:"load_peak_idle"`
	LoadedPeak float64 `json:"load_peak_loaded"`
}

// Rounds says how many rounds each phase ran and why the loaded phase stopped.
type Rounds struct {
	Idle       int    `json:"idle"`
	Loaded     int    `json:"loaded"`
	LoadedNote string `json:"loaded_note,omitzero"`
}

// OpResult is one page op: its calls, its times and its answer.
type OpResult struct {
	Name    string   `json:"name"`
	What    string   `json:"what"`
	Calls   []string `json:"calls"`
	FirstMS float64  `json:"first_ms"`
	Idle    *Stats   `json:"idle"`
	Loaded  *Stats   `json:"loaded,omitzero"`
	// Hash of the canonical answer (every call's result, volatile members dropped) in the idle rounds. --compare
	// compares it. Stable is false when the idle rounds did not all answer the same: then nothing can be proved.
	Hash   string   `json:"hash"`
	Stable bool     `json:"stable"`
	Hashes []string `json:"hashes,omitzero"`
	// UnstableAt is the first place two idle answers differed, when Stable is false.
	UnstableAt string            `json:"unstable_at,omitzero"`
	LoadedHash []string          `json:"loaded_hashes,omitzero"`
	CallsIdle  map[string]*Stats `json:"calls_idle"`
	answer     []byte
	idle       []float64
	loaded     []float64
	callIdle   map[string][]float64
	def        opDef
	variants   map[string][]byte
	errIdle    int
	errLoaded  int
}

// Stats are the times of one op in one phase, in milliseconds.
type Stats struct {
	N      int     `json:"n"`
	P50    float64 `json:"p50_ms"`
	P95    float64 `json:"p95_ms"`
	Max    float64 `json:"max_ms"`
	Errors int     `json:"errors,omitzero"`
}

func run(ctx context.Context, o *options) (*Result, error) {
	res := &Result{Kind: "read-bench", Version: 1, Label: o.label, At: time.Now().UTC().Format(time.RFC3339),
		GitSHA: o.gitSHA, GitDirty: o.gitDirty, Query: o.query,
		Machine: Machine{NCPU: runtime.NumCPU(), OS: runtime.GOOS + "/" + runtime.GOARCH, LoadStart: loadAvg()}}
	if b, err := os.ReadFile(filepath.Join(o.data, "snapshot.json")); err == nil && jsontext.Value(b).IsValid() {
		res.Snapshot = jsontext.Value(b)
	}
	d, err := startPlumbd(ctx, o)
	if err != nil {
		return nil, err
	}
	defer d.stop()
	sctx, cancel := context.WithTimeout(ctx, o.startTimeout)
	c, err := dial(sctx, d.socket, o.opsVersion, o.callTimeout)
	cancel()
	if err != nil {
		return nil, d.explain(err)
	}
	defer c.close()
	sctx, cancel = context.WithTimeout(ctx, o.startTimeout)
	ops, err := discover(sctx, c, o, res)
	cancel()
	if err != nil {
		return nil, d.explain(err)
	}
	res.Ops = ops
	fmt.Printf("readbench: %s, document %s, system %s, search %q; %d idle rounds\n", res.Repo.Name, res.Doc, res.System, res.Query, o.n)
	// The first round is the cold open (caches empty): recorded as first_ms, not in the percentiles.
	if err := round(ctx, c, ops, phaseFirst); err != nil {
		return nil, d.explain(err)
	}
	for range o.n {
		if err := round(ctx, c, ops, phaseIdle); err != nil {
			return nil, d.explain(err)
		}
		res.Machine.IdlePeak = max(res.Machine.IdlePeak, loadAvg())
		res.Rounds.Idle++
	}
	if o.loaded {
		if err := loadedPhase(ctx, c, o, res); err != nil {
			return nil, d.explain(err)
		}
	}
	res.Machine.LoadEnd = loadAvg()
	finish(res)
	if o.responses != "" {
		if err := saveResponses(o.responses, res); err != nil {
			return nil, err
		}
		if abs, err := filepath.Abs(o.responses); err == nil {
			res.ResponsesDir = abs
		}
	}
	if err := write(o.out, res, true); err != nil {
		return nil, err
	}
	if o.record != "" {
		if err := appendLine(o.record, res); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// settle lets plumbd finish what the copied index left half done, so every later run on the snapshot starts from a
// finished index and answers the same: it waits until no repository has been indexing for -settle-quiet, then
// makes one round of the page calls and waits again. That round matters: the first open of a document the person
// has not read marks it seen (an inbox_marks write), which refreshes Today, and on a plumbd that has not finished a
// run since it started that refresh is a full cold run. On the snapshot the document is already seen, so a bench run
// writes nothing and reindexes nothing until its loaded phase asks for it.
func settle(ctx context.Context, o *options) error {
	d, err := startPlumbd(ctx, o)
	if err != nil {
		return err
	}
	defer d.stop()
	sctx, cancel := context.WithTimeout(ctx, o.startTimeout)
	c, err := dial(sctx, d.socket, o.opsVersion, o.callTimeout)
	cancel()
	if err != nil {
		return d.explain(err)
	}
	defer c.close()
	start := time.Now()
	if err := waitQuiet(ctx, c, o, start); err != nil {
		return d.explain(err)
	}
	var res Result
	sctx, cancel = context.WithTimeout(ctx, o.startTimeout)
	ops, err := discover(sctx, c, o, &res)
	cancel()
	if err != nil {
		return d.explain(err)
	}
	if err := round(ctx, c, ops, phaseFirst); err != nil {
		return d.explain(err)
	}
	if err := waitQuiet(ctx, c, o, start); err != nil {
		return d.explain(err)
	}
	fmt.Printf("readbench: snapshot settled after %s (document %s opened once)\n", time.Since(start).Round(time.Second), res.Doc)
	return nil
}

// waitQuiet returns once no repository has been indexing for -settle-quiet.
func waitQuiet(ctx context.Context, c *client, o *options, start time.Time) error {
	var quietSince, lastSay time.Time
	for {
		raw, err := c.call(ctx, "repos.list", map[string]any{})
		if err != nil {
			return err
		}
		var rl struct {
			Repos []repoRow `json:"repos"`
		}
		if err := json.Unmarshal(raw, &rl); err != nil {
			return err
		}
		var busy []string
		for _, r := range rl.Repos {
			if r.State == "indexing" {
				busy = append(busy, r.Name)
			}
		}
		switch {
		case len(busy) > 0:
			quietSince = time.Time{}
		case quietSince.IsZero():
			quietSince = time.Now()
		case time.Since(quietSince) >= o.settleQuiet:
			return nil
		}
		if time.Since(lastSay) >= time.Minute {
			fmt.Printf("readbench: settling (%s): indexing %v\n", time.Since(start).Round(time.Second), busy)
			lastSay = time.Now()
		}
		if time.Since(start) > o.settleMax {
			return fmt.Errorf("still indexing %v after %s (-settle-max)", busy, o.settleMax)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// --- plumbd

type daemon struct {
	cmd    *exec.Cmd
	socket string
	log    string
	exited chan error
}

func startPlumbd(ctx context.Context, o *options) (*daemon, error) {
	socket := cmp.Or(o.socket, filepath.Join(o.data, "run", "plumb.sock"))
	if err := os.MkdirAll(filepath.Join(o.data, "logs"), 0o700); err != nil {
		return nil, err
	}
	_ = os.Remove(socket)
	out, err := os.Create(filepath.Join(o.data, "logs", "plumbd.stdout"))
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, o.plumbd, "-mode", "standalone", "-data", o.data, "-socket", socket) //nolint:gosec // the caller names the binary
	var env []string
	for _, kv := range os.Environ() { // nothing of the person's own plumbd setup leaks in: repositories, data dir, log
		if !strings.HasPrefix(kv, "PLUMB_") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 20 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start plumbd: %w", err)
	}
	d := &daemon{cmd: cmd, socket: socket, log: filepath.Join(o.data, "logs", "plumbd.log"), exited: make(chan error, 1)}
	go func() { d.exited <- cmd.Wait(); _ = out.Close() }()
	return d, nil
}

// stop ends plumbd: SIGTERM, then SIGKILL after 20 s.
func (d *daemon) stop() {
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-d.exited:
	case <-time.After(20 * time.Second):
		_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
		<-d.exited
	}
}

// explain adds whether plumbd is still running and where its log is.
func (d *daemon) explain(err error) error {
	select {
	case werr := <-d.exited:
		d.exited <- werr
		return fmt.Errorf("%w (plumbd exited: %v; its log: %s)", err, werr, d.log)
	default:
		return fmt.Errorf("%w (plumbd's log: %s)", err, d.log)
	}
}

// --- the page ops

type call struct {
	label  string // how the call is named in calls / calls_idle (the method, plus what tells two apart)
	method string
	params map[string]any
	pages  bool // follow next_cursor to the end, as the app does
}

func (c call) name() string { return cmp.Or(c.label, c.method) }

type opDef struct {
	name, what string
	calls      []call
}

type repoRow struct {
	RepoID    string `json:"repo_id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	LocalRoot string `json:"local_root"`
}

// discover finds the repository, document and system page, and returns the ops with their calls: the ones the
// Mac app makes for each page (clients/apple: TodayModel, DocumentsModel, FindingsFeed, KnowledgeListModel,
// ReaderSession, PaletteSource), with the app's page sizes.
func discover(ctx context.Context, c *client, o *options, res *Result) ([]*OpResult, error) {
	var repo repoRow
	for {
		var rl struct {
			Repos []repoRow `json:"repos"`
		}
		raw, err := c.call(ctx, "repos.list", map[string]any{})
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &rl); err != nil {
			return nil, err
		}
		for _, r := range rl.Repos {
			if strings.Contains(r.Name, o.repo) || strings.Contains(r.LocalRoot, o.repo) {
				repo = r
				break
			}
		}
		if repo.RepoID == "" && len(rl.Repos) > 0 && o.repo == "" {
			repo = rl.Repos[0]
		}
		if repo.RepoID != "" && repo.State != "" && repo.State != "missing" {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("no repository matching %q opened (repos: %d): %w", o.repo, len(rl.Repos), ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
	res.Repo = Target{ID: repo.RepoID, Name: repo.Name, Path: repo.LocalRoot}
	scope := map[string]any{"repo_id": repo.RepoID, "kind": "default"}

	docs, err := collect(ctx, c, "documents.list", map[string]any{"scope": scope, "limit": 200}, "items")
	if err != nil {
		return nil, fmt.Errorf("documents.list: %w", err)
	}
	var doc struct {
		DocUID string `json:"doc_uid"`
		Path   string `json:"path"`
	}
	for _, raw := range docs {
		var d struct {
			DocUID string `json:"doc_uid"`
			Path   string `json:"path"`
		}
		if json.Unmarshal(raw, &d) != nil {
			continue
		}
		better := doc.DocUID == "" // the asked path; else the shortest README.md; else the first
		if o.doc != "" {
			better = d.Path == o.doc
		} else if strings.HasSuffix(strings.ToLower(d.Path), "readme.md") {
			better = better || !strings.HasSuffix(strings.ToLower(doc.Path), "readme.md") || len(d.Path) < len(doc.Path)
		}
		if better {
			doc.DocUID, doc.Path = d.DocUID, d.Path
		}
	}
	if doc.DocUID == "" || (o.doc != "" && doc.Path != o.doc) {
		return nil, fmt.Errorf("no document %q in %s's default branch (%d documents)", o.doc, repo.Name, len(docs))
	}
	res.Doc = doc.Path

	systems, err := collect(ctx, c, "systems.list", map[string]any{"scope": scope}, "items", "systems")
	if err != nil {
		return nil, fmt.Errorf("systems.list: %w", err)
	}
	for _, raw := range systems {
		var s struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &s) == nil && s.Key != "" &&
			(strings.Contains(strings.ToLower(s.Name), strings.ToLower(o.system)) || strings.Contains(strings.ToLower(s.Key), strings.ToLower(o.system))) {
			res.System = s.Key
			break
		}
	}
	if res.System == "" {
		return nil, fmt.Errorf("no system matching %q in %s (%d systems)", o.system, repo.Name, len(systems))
	}

	today := []call{
		{method: "repos.list", params: map[string]any{}},
		{method: "repos.summary", params: map[string]any{"scope": scope}},
		{method: "today.get", params: map[string]any{"repo_id": repo.RepoID}},
	}
	for _, s := range []string{"needs_you", "later", "resolved"} {
		today = append(today, call{label: "today.list " + s, method: "today.list", params: map[string]any{"repo_id": repo.RepoID, "section": s, "limit": 50}, pages: true})
	}
	defs := []opDef{
		{"today", "open Today: repositories, sidebar counts, the summary and every section", today},
		{"documents", "open Documents: every document of the default branch", []call{
			{method: "documents.list", params: map[string]any{"scope": scope, "limit": 200}, pages: true}}},
		{"findings", "open Findings: the first page of the feed", []call{
			{method: "findings.list", params: map[string]any{"scope": scope, "limit": 200}}}},
		{"system", "open a System page: the systems list and one system", []call{
			{method: "systems.list", params: map[string]any{"scope": scope}, pages: true},
			{method: "systems.get", params: map[string]any{"scope": scope, "key": res.System}}}},
		{"document", "open a document: its details, every rendered page and every overlay", []call{
			{method: "documents.get", params: map[string]any{"scope": scope, "doc_uid": doc.DocUID}},
			{method: "documents.render", params: map[string]any{"scope": scope, "doc_uid": doc.DocUID}, pages: true},
			{method: "documents.overlays", params: map[string]any{"scope": scope, "doc_uid": doc.DocUID}, pages: true}}},
		{"search", "search from the palette (exact words)", []call{
			{method: "knowledge.search", params: map[string]any{"query": o.query, "mode": "exact", "limit": 20, "repo_path": repo.LocalRoot}}}},
	}
	var ops []*OpResult
	for _, d := range defs {
		op := &OpResult{Name: d.name, What: d.what, callIdle: map[string][]float64{}}
		op.def = d
		for _, cl := range d.calls {
			op.Calls = append(op.Calls, cl.name())
		}
		ops = append(ops, op)
	}
	return ops, nil
}

// collect calls a paged list op to the end and returns its rows (the first of the named members that is present).
func collect(ctx context.Context, c *client, method string, params map[string]any, members ...string) ([]jsontext.Value, error) {
	var rows []jsontext.Value
	_, err := pages(ctx, c, call{method: method, params: params, pages: true}, func(raw jsontext.Value) {
		var m map[string]jsontext.Value
		if json.Unmarshal(raw, &m) != nil {
			return
		}
		for _, k := range members {
			var r []jsontext.Value
			if v, ok := m[k]; ok && json.Unmarshal(v, &r) == nil {
				rows = append(rows, r...)
				return
			}
		}
	})
	return rows, err
}

// pages makes one call, following next_cursor when cl.pages; each page's raw result goes to each.
func pages(ctx context.Context, c *client, cl call, each func(jsontext.Value)) (int, error) {
	params := maps(cl.params)
	seen := map[string]bool{}
	for n := 1; ; n++ {
		raw, err := c.call(ctx, cl.method, params)
		if err != nil {
			return n, err
		}
		each(raw)
		if !cl.pages {
			return n, nil
		}
		var p struct {
			Next string `json:"next_cursor"`
		}
		if json.Unmarshal(raw, &p) != nil || p.Next == "" {
			return n, nil
		}
		if seen[p.Next] || n > 1000 {
			return n, fmt.Errorf("%s: next_cursor repeats (%d pages)", cl.method, n)
		}
		seen[p.Next] = true
		params = maps(cl.params)
		params["cursor"] = p.Next
	}
}

func maps(m map[string]any) map[string]any {
	out := make(map[string]any, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

// --- rounds

type phase int

const (
	phaseFirst phase = iota
	phaseIdle
	phaseLoaded
)

// round runs every op once, in order, and records its time and answer. A protocol error is part of the answer
// (an op that starts failing is a changed answer); a lost connection or a hang ends the run.
func round(ctx context.Context, c *client, ops []*OpResult, ph phase) error {
	for _, op := range ops {
		start := time.Now()
		var results [][]byte
		failed := false
		for _, cl := range op.def.calls {
			cs := time.Now()
			_, err := pages(ctx, c, cl, func(raw jsontext.Value) {
				b, cerr := canonical(raw)
				if cerr != nil {
					b = []byte(strconv.Quote("not JSON: " + cerr.Error()))
				}
				results = append(results, b)
			})
			if err != nil {
				var re *rpcError
				if !errors.As(err, &re) {
					return fmt.Errorf("%s: %w", op.Name, err)
				}
				failed = true
				eb, _ := json.Marshal(map[string]any{"error": map[string]any{"method": cl.method, "code": re.Code, "message": re.Message}})
				if cb, cerr := canonical(eb); cerr == nil { // members sorted: the same error hashes the same
					eb = cb
				}
				results = append(results, eb)
			}
			if ph == phaseIdle {
				op.callIdle[cl.name()] = append(op.callIdle[cl.name()], ms(time.Since(cs)))
			}
		}
		took := ms(time.Since(start))
		answer := opAnswer(results)
		h := hashOf(answer)
		switch ph {
		case phaseFirst:
			op.FirstMS = took
		case phaseIdle:
			op.idle = append(op.idle, took)
			if op.answer == nil {
				op.answer, op.Hash = answer, h
			}
			if !slices.Contains(op.Hashes, h) {
				op.Hashes = append(op.Hashes, h)
				if op.variants == nil {
					op.variants = map[string][]byte{}
				}
				op.variants[h] = answer
			}
			if failed {
				op.errIdle++
			}
		case phaseLoaded:
			op.loaded = append(op.loaded, took)
			if !slices.Contains(op.LoadedHash, h) {
				op.LoadedHash = append(op.LoadedHash, h)
			}
			if failed {
				op.errLoaded++
			}
		}
	}
	return nil
}

// loadedPhase forces a full reindex of the repository (repos.reconcile deep, what Rebuild Index does) and runs
// rounds while it is running, up to -loaded-n rounds or -loaded-max.
func loadedPhase(ctx context.Context, c *client, o *options, res *Result) error {
	_, err := c.call(ctx, "repos.reconcile", map[string]any{"repo_id": res.Repo.ID, "kind": "deep",
		"_meta": map[string]any{"repo_id": res.Repo.ID, "idempotency_key": fmt.Sprintf("readbench-%d", time.Now().UnixNano())}})
	if err != nil {
		return fmt.Errorf("repos.reconcile (the forced reindex): %w", err)
	}
	deadline := time.Now().Add(o.loadedMax)
	started := time.Now()
	var last time.Time
	for res.Rounds.Loaded < o.loadedN {
		if wait := o.loadedEvery - time.Since(last); !last.IsZero() && wait > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		last = time.Now()
		if time.Now().After(deadline) {
			res.Rounds.LoadedNote = fmt.Sprintf("stopped after %s (-loaded-max) with the reindex still running", o.loadedMax)
			return nil
		}
		busy, err := indexing(ctx, c, res.Repo.ID)
		if err != nil {
			return err
		}
		if !busy && time.Since(started) > 10*time.Second {
			res.Rounds.LoadedNote = fmt.Sprintf("the reindex finished after %d rounds (%s)", res.Rounds.Loaded, time.Since(started).Round(time.Second))
			return nil
		}
		if err := round(ctx, c, res.Ops, phaseLoaded); err != nil {
			return err
		}
		res.Machine.LoadedPeak = max(res.Machine.LoadedPeak, loadAvg())
		res.Rounds.Loaded++
	}
	res.Rounds.LoadedNote = fmt.Sprintf("%d rounds while the reindex ran (%s)", res.Rounds.Loaded, time.Since(started).Round(time.Second))
	return nil
}

// indexing says whether the repository's index is being built: index.activity's latest run is still going.
func indexing(ctx context.Context, c *client, repoID string) (bool, error) {
	raw, err := c.call(ctx, "repos.list", map[string]any{})
	if err != nil {
		return false, err
	}
	var rl struct {
		Repos []repoRow `json:"repos"`
	}
	if err := json.Unmarshal(raw, &rl); err != nil {
		return false, err
	}
	for _, r := range rl.Repos {
		if r.RepoID == repoID {
			return r.State == "indexing", nil
		}
	}
	return false, nil
}

func finish(res *Result) {
	for _, op := range res.Ops {
		op.Idle = stats(op.idle, op.errIdle)
		if len(op.loaded) > 0 {
			op.Loaded = stats(op.loaded, op.errLoaded)
		}
		op.Stable = len(op.Hashes) == 1
		if op.Stable {
			op.Hashes = nil
		} else if len(op.Hashes) > 1 {
			op.UnstableAt = firstDifference(op.variants[op.Hashes[0]], op.variants[op.Hashes[1]])
		}
		op.CallsIdle = map[string]*Stats{}
		for m, v := range op.callIdle {
			op.CallsIdle[m] = stats(v, 0)
		}
	}
}

func stats(v []float64, errs int) *Stats {
	s := slices.Clone(v)
	slices.Sort(s)
	if len(s) == 0 {
		return &Stats{Errors: errs}
	}
	rank := func(p float64) float64 { // nearest rank
		i := int(p*float64(len(s))+0.999999) - 1
		return s[min(max(i, 0), len(s)-1)]
	}
	return &Stats{N: len(s), P50: rank(0.50), P95: rank(0.95), Max: s[len(s)-1], Errors: errs}
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// loadAvg is the 1-minute load average (sysctl vm.loadavg on macOS, /proc/loadavg elsewhere); 0 when unknown.
func loadAvg() float64 {
	var s string
	if out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output(); err == nil {
		s = strings.Trim(strings.TrimSpace(string(out)), "{} ")
	} else if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		s = string(b)
	}
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return v
}

// --- output

func saveResponses(dir string, res *Result) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	save := func(name string, answer []byte) error {
		v := jsontext.Value(slices.Clone(answer))
		if err := v.Indent(jsontext.WithIndent("  ")); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, name), append(v, '\n'), 0o600)
	}
	for _, op := range res.Ops {
		if err := save(op.Name+".json", op.answer); err != nil {
			return err
		}
		if !op.Stable { // every answer the idle rounds gave, to diff
			for _, h := range op.Hashes {
				if err := save(op.Name+"."+h+".json", op.variants[h]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func write(path string, res *Result, indent bool) error {
	var opts []json.Options
	if indent {
		opts = append(opts, jsontext.WithIndent("  "))
	}
	b, err := json.Marshal(res, append(opts, json.Deterministic(true))...)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func appendLine(path string, res *Result) error {
	line := *res
	line.ResponsesDir = "" // a local path: not in the shared record
	b, err := json.Marshal(&line, json.Deterministic(true))
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644) //nolint:gosec // the caller names it
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

func load(path string) (*Result, error) {
	b, err := os.ReadFile(path) //nolint:gosec // the caller names it
	if err != nil {
		return nil, err
	}
	var r Result
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

func printSummary(res *Result) {
	fmt.Printf("readbench %s (%s): load %.1f -> %.1f on %d cores; %d idle rounds, loaded: %s\n", res.Label, res.GitSHA,
		res.Machine.LoadStart, res.Machine.LoadEnd, res.Machine.NCPU, res.Rounds.Idle, cmp.Or(res.Rounds.LoadedNote, "not run"))
	fmt.Printf("  %-10s %9s %9s %9s %9s   %9s %9s %9s  %s\n", "op", "first", "p50", "p95", "max", "ld p50", "ld p95", "ld max", "answer")
	for _, op := range res.Ops {
		l := &Stats{}
		if op.Loaded != nil {
			l = op.Loaded
		}
		ans := op.Hash
		if !op.Stable {
			ans += " UNSTABLE at " + op.UnstableAt
		}
		fmt.Printf("  %-10s %9.1f %9.1f %9.1f %9.1f   %9.1f %9.1f %9.1f  %s\n", op.Name, op.FirstMS, op.Idle.P50, op.Idle.P95,
			op.Idle.Max, l.P50, l.P95, l.Max, ans)
	}
}

// --- compare

func compareFiles(oldPath, newPath string) int {
	old, err := load(oldPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "readbench:", err)
		return 2
	}
	cur, err := load(newPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "readbench:", err)
		return 2
	}
	return compareResults(old, cur)
}

// compareResults prints the times side by side and returns 1 when any op's answer differs (or is unstable, so
// cannot be compared), 0 when every answer is the same.
func compareResults(old, cur *Result) int {
	fmt.Printf("readbench compare: %s (%s) -> %s (%s)\n", old.Label, old.GitSHA, cur.Label, cur.GitSHA)
	if snapID(old) != snapID(cur) {
		fmt.Printf("  NOTE: different snapshots (%s, %s): answers differ when the data differs; compare runs on one snapshot\n", snapID(old), snapID(cur))
	}
	if old.Doc != cur.Doc || old.System != cur.System || old.Query != cur.Query || old.Repo.ID != cur.Repo.ID {
		fmt.Printf("  NOTE: different targets (repo %s/%s, doc %s/%s, system %s/%s, query %q/%q)\n", old.Repo.Name, cur.Repo.Name,
			old.Doc, cur.Doc, old.System, cur.System, old.Query, cur.Query)
	}
	byName := map[string]*OpResult{}
	for _, op := range cur.Ops {
		byName[op.Name] = op
	}
	bad := 0
	for _, o := range old.Ops {
		n := byName[o.Name]
		if n == nil {
			fmt.Printf("  DIFFERENT %-10s missing from the new run\n", o.Name)
			bad++
			continue
		}
		verdict := "same"
		switch {
		case !o.Stable || !n.Stable:
			verdict = "UNSTABLE (the idle rounds of one run answered differently: nothing can be proved)"
			bad++
		case o.Hash != n.Hash:
			verdict = "DIFFERENT"
			if d := responseDiff(old, cur, o.Name); d != "" {
				verdict += ": " + d
			}
			bad++
		}
		fmt.Printf("  %-10s p50 %8.1f -> %8.1f  p95 %8.1f -> %8.1f  loaded p95 %8.1f -> %8.1f  answer %s\n", o.Name,
			o.Idle.P50, n.Idle.P50, o.Idle.P95, n.Idle.P95, p95(o.Loaded), p95(n.Loaded), verdict)
	}
	if bad > 0 {
		fmt.Printf("readbench compare: FAILED: %d op(s) answered differently\n", bad)
		return 1
	}
	fmt.Println("readbench compare: every answer is identical")
	return 0
}

func p95(s *Stats) float64 {
	if s == nil {
		return 0
	}
	return s.P95
}

func snapID(r *Result) string {
	var s struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(r.Snapshot, &s)
	return cmp.Or(s.ID, "unknown")
}

// responseDiff names the first difference between the saved canonical answers of one op, when both runs saved them.
func responseDiff(old, cur *Result, op string) string {
	if old.ResponsesDir == "" || cur.ResponsesDir == "" {
		return ""
	}
	a, errA := os.ReadFile(filepath.Join(old.ResponsesDir, op+".json"))
	b, errB := os.ReadFile(filepath.Join(cur.ResponsesDir, op+".json"))
	if errA != nil || errB != nil {
		return ""
	}
	return "first difference at " + firstDifference(a, b) + " (" + filepath.Join(cur.ResponsesDir, op+".json") + ")"
}
