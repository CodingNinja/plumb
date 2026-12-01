package shell

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// Name is the area name.
const Name = "shell"

// Page sizes (catalogue: repos.list, scopes.list, today.list, findings.list default 50, max 200).
const (
	defaultPage = 50
	maxPage     = 200
)

// itemRec is one Today item with the area's changes on top of the world's.
type itemRec struct {
	world.Item
	hide  string    // "" visible; else the removal reason that hid it (judged, acknowledged, snoozed)
	until time.Time // snooze: when it returns
}

// fstate is a finding's judged state.
type fstate struct {
	State  string
	By     string
	At     time.Time
	Reason string
}

// Area is the demo shell area. One instance serves one host.
type Area struct {
	h *host.Host
	w *world.World

	mu sync.Mutex
	st *state

	order    []string       // finding ids in the stable list order
	findings map[string]int // finding id -> index in w.Findings
	byRepo   map[string]int // repo id -> index in w.Repos
	docFind  map[string][]string
	sorted   map[string][]string // repo id -> finding ids in list order
	start    time.Time

	outbox       []outEvent // events waiting for flushLocked (guarded by mu)
	inStep       bool
	flushPending bool
}

// state is everything that changes. reset() makes a fresh one.
type state struct {
	items       []itemRec
	itemIdx     map[string]int
	fs          map[string]*fstate
	paused      map[string]bool
	pausedAll   bool
	runs        map[string]*run
	ambient     ambient
	live        map[string]*gen.AgentSession // live and ended sessions known to the area, by id
	script      scriptState
	annot       map[string]*annotation
	reviewed    map[string]bool
	jobs        int
	deepened    map[string]bool // repositories whose older history the demo has "read"
	ledger      ledger
	judged      []string
	applied     map[string][]gen.AppliedJudgment
	settings    *settingsState    // settings.go; nil until first used
	annotations *annotationsState // annotations.go; nil until first used
	transcripts *transcriptsState // sessionreview.go; nil until first used
}

// New returns a shell area.
func New() host.Area { return &Area{} }

// Name implements host.Area.
func (*Area) Name() string { return Name }

// Register implements host.Area.
func (a *Area) Register(r *host.Registry) error {
	a.h = r.Host()
	a.w = a.h.World()
	a.start = a.h.Clock().Now()
	a.index()
	a.st = a.newState()
	a.h.SetFindingsSource(a)
	r.HandleAll(gen.BindShell[*gen.Principal](&handlers{a}))
	r.Handle(gen.MethodDemoReset, a.demoReset)
	a.registerTopics(r)
	a.registerSettingsTopic(r)
	a.registerAITopic(r)
	return nil
}

func (a *Area) index() {
	a.findings = map[string]int{}
	a.byRepo = map[string]int{}
	a.docFind = map[string][]string{}
	a.sorted = map[string][]string{}
	for i := range a.w.Repos {
		a.byRepo[a.w.Repos[i].ID] = i
	}
	for i := range a.w.Findings {
		f := &a.w.Findings[i]
		a.findings[f.ID] = i
		a.docFind[f.SubjectID] = append(a.docFind[f.SubjectID], f.ID)
		a.sorted[f.RepoID] = append(a.sorted[f.RepoID], f.ID)
	}
	for repo, ids := range a.sorted {
		sort.SliceStable(ids, func(i, j int) bool {
			fi, fj := &a.w.Findings[a.findings[ids[i]]], &a.w.Findings[a.findings[ids[j]]]
			if ri, rj := sevRank(fi.Severity), sevRank(fj.Severity); ri != rj {
				return ri < rj
			}
			if !fi.DetectedAt.Equal(fj.DetectedAt) {
				return fi.DetectedAt.After(fj.DetectedAt)
			}
			return strings.Compare(fi.ID, fj.ID) < 0
		})
		a.sorted[repo] = ids
	}
	a.order = nil
	for i := range a.w.Repos {
		a.order = append(a.order, a.sorted[a.w.Repos[i].ID]...)
	}
}

func sevRank(s string) int {
	switch s {
	case world.SevCritical:
		return 0
	case world.SevHigh:
		return 1
	case world.SevMedium:
		return 2
	case world.SevLow:
		return 3
	}
	return 4
}

func (a *Area) newState() *state {
	s := &state{
		items:    make([]itemRec, len(a.w.Items)),
		itemIdx:  map[string]int{},
		fs:       map[string]*fstate{},
		paused:   map[string]bool{},
		runs:     map[string]*run{},
		live:     map[string]*gen.AgentSession{},
		annot:    map[string]*annotation{},
		reviewed: map[string]bool{},
		applied:  map[string][]gen.AppliedJudgment{},
	}
	for i := range a.w.Items {
		s.items[i] = itemRec{Item: a.w.Items[i]}
		s.itemIdx[a.w.Items[i].ID] = i
	}
	for i := range a.w.Sessions {
		if se := &a.w.Sessions[i]; se.Live {
			s.live[se.ID] = a.agentSession(se, len(se.Docs))
		}
	}
	a.initAmbient(s)
	s.ledger = a.newLedger()
	return s
}

// now is the demo clock (S14).
func (a *Area) now() time.Time { return a.h.Clock().Now().UTC() }

func (a *Area) repo(id string) (*world.Repo, error) {
	i, ok := a.byRepo[id]
	if !ok {
		return nil, notFound("repo", id)
	}
	return &a.w.Repos[i], nil
}

// readable is repo(id) that also refuses a repository the demo has lost access to.
func (a *Area) readable(id string) (*world.Repo, error) {
	r, err := a.repo(id)
	if err != nil {
		return nil, err
	}
	if r.Access == world.AccessLost {
		return nil, repoMissing(r)
	}
	return r, nil
}

func notFound(kind, id string) error {
	return gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found."+kind, "no "+kind+" "+id, false,
		map[string]string{kind + "_id": id})
}

func repoMissing(r *world.Repo) error {
	return gen.NewApplicationError(gen.PlumbCodeRepoMissing, "error.repo_missing",
		r.Name+" moved or Plumb lost access.", false, map[string]string{"repo_id": r.ID})
}

func invalidParams(msg string) error {
	return gen.NewApplicationError(gen.PlumbCodeInvalidParams, "error.invalid_params", msg, false, nil)
}

// handlers adapts the area to gen.ShellHandlers.
type handlers struct{ a *Area }

// demoReset serves demo.reset.
func (a *Area) demoReset(_ context.Context, _ *gen.Principal, decode func(any) error) (any, error) {
	p := new(gen.DemoResetParams)
	if err := decode(p); err != nil {
		return nil, fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	a.reset()
	return &gen.DemoResetResult{AsOf: a.w.Manifest.AsOf.UTC()}, nil
}
