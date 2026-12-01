package shell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo timer (host.Animator). Every step is counted from the last reset, not from the host's start, so
// demo.reset re-arms the whole script. With the timer off (-demo-events off) Step is never called and nothing
// here moves; writes still publish their events.
const (
	sessionGrowFrom = 3  // step at which the live session starts touching more documents
	sessionGrowTo   = 6  // last growth step
	sessionEndStep  = 8  // the session ends: its receipt is added, its live item resolves
	autoResolveStep = 12 // one finding item resolves by itself
	idleSteps       = 3  // steps an index run rests before the ambient run starts again
	notifyEvery     = 6  // steps between two notification attempts
)

// run is one index.progress run.
type run struct {
	job      string
	done     int
	total    int
	ambient  bool
	finished bool // the last progress event was sent; the next step ends the run with index.idle
}

var phases = []gen.IndexPhase{
	gen.IndexPhaseIdentify, gen.IndexPhaseLoad, gen.IndexPhaseParse, gen.IndexPhasePersist,
	gen.IndexPhaseDerive, gen.IndexPhasePublish, gen.IndexPhaseEnrich,
}

func (r *run) progress(repoID string) gen.IndexProgress {
	phase := phases[min(r.done*len(phases)/max(r.total, 1), len(phases)-1)]
	return gen.IndexProgress{RepoID: repoID, Phase: phase, Done: int64(r.done), Total: int64(r.total)}
}

// ambient is the index activity that loops by itself (the repo the world says is indexing).
type ambient struct {
	resting map[string]int // repo id -> steps rested
}

func (a *Area) initAmbient(s *state) {
	s.ambient.resting = map[string]int{}
	for i := range a.w.Repos {
		if r := &a.w.Repos[i]; r.Indexing != nil && r.Access == world.AccessOK {
			s.runs[r.ID] = &run{job: "idx_" + strings.TrimPrefix(r.ID, "r_"), done: r.Indexing.Done, total: r.Indexing.Total, ambient: true}
		}
	}
}

// startRun starts an index run on r (the caller holds a.mu) and tells the subscribers.
func (a *Area) startRun(r *world.Repo, job string, done int) {
	total := max(r.DocCount, 1)
	if r.Indexing != nil {
		total = r.Indexing.Total
	}
	run := &run{job: job, done: done, total: total}
	a.st.runs[r.ID] = run
	a.pub(gen.TopicIndexProgress, r.ID, gen.EventKindIndexProgressV1, new(run.progress(r.ID)))
	a.publishRepos(r.ID)
}

// scriptState is how far the live-session script got.
type scriptState struct {
	steps    int64
	ended    bool
	resolved bool
	changes  int // things that changed since the last digest
}

// Step implements host.Animator.
func (a *Area) Step(_ context.Context, _ int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.inStep = true
	defer func() { a.inStep = false; a.flushLocked() }()
	a.st.script.steps++
	a.stepIndex()
	a.stepSession()
	a.stepResolve()
	a.stepSnooze()
	a.stepNotify()
}

func (a *Area) stepIndex() {
	for _, id := range slices.Sorted(maps.Keys(a.st.runs)) {
		run := a.st.runs[id]
		if run.finished {
			delete(a.st.runs, id)
			a.pub(gen.TopicIndexProgress, id, gen.EventKindIndexIdleV1, &gen.IndexIdle{RepoID: id})
			a.h.Reindexed(id)
			a.st.script.changes++
			if run.ambient {
				a.st.ambient.resting[id] = 0
			}
			a.publishRepos(id)
			continue
		}
		run.done = min(run.total, run.done+max(1, run.total/10))
		run.finished = run.done >= run.total
		a.pub(gen.TopicIndexProgress, id, gen.EventKindIndexProgressV1, new(run.progress(id)))
	}
	for _, id := range slices.Sorted(maps.Keys(a.st.ambient.resting)) {
		if _, running := a.st.runs[id]; running {
			delete(a.st.ambient.resting, id)
			continue
		}
		if a.st.ambient.resting[id]++; a.st.ambient.resting[id] > idleSteps {
			delete(a.st.ambient.resting, id)
			if r, ok := a.w.Repo(id); ok && !a.isPaused(id) {
				a.st.jobs++
				a.startRun(r, fmt.Sprintf("idx_%s_%d", strings.TrimPrefix(id, "r_"), a.st.jobs), 0)
				a.st.runs[id].ambient = true
			}
		}
	}
}

// liveSessionID is the world's live session (the script's actor).
func (a *Area) liveWorldSession() *world.Session {
	for i := range a.w.Sessions {
		if a.w.Sessions[i].Live {
			return &a.w.Sessions[i]
		}
	}
	return nil
}

func (a *Area) agentSession(se *world.Session, docs int) *gen.AgentSession {
	s := &gen.AgentSession{
		SessionID: se.ID, RepoID: se.RepoID, Agent: se.Agent, Branch: se.Branch, StartedAt: se.Start.UTC(),
		Live: se.Live, DocsTouched: int64(docs), Commits: int64(len(se.Commits)),
	}
	for i := range a.w.Repos {
		if w := &a.w.Repos[i]; w.ID == se.RepoID {
			for _, wt := range w.Worktrees {
				if wt.Branch == se.Branch {
					s.Worktree = wt.Name
				}
			}
		}
	}
	if !se.End.IsZero() {
		s.EndedAt = se.End.UTC()
	}
	return s
}

func (a *Area) stepSession() {
	se := a.liveWorldSession()
	if se == nil {
		return
	}
	cur := a.st.live[se.ID]
	steps := a.st.script.steps
	switch {
	case cur == nil || !cur.Live:
		return
	case steps >= sessionGrowFrom && steps <= sessionGrowTo:
		cur.DocsTouched++
		cp := *cur
		a.pub(gen.TopicAgentsActivity, se.RepoID, gen.EventKindAgentSessionUpdatedV1, &cp)
		a.publishRepos(se.RepoID)
	case steps == sessionEndStep:
		cur.Live, cur.EndedAt = false, a.now()
		a.st.script.ended = true
		a.st.script.changes++
		cp := *cur
		recs := []*itemRec{}
		for i := range a.st.items {
			it := &a.st.items[i]
			if it.SessionID == se.ID && it.Kind == world.ItemSessionReceipt && it.hide == "" && it.Section == world.SectionNeedsYou {
				a.resolveAuto(it)
				recs = append(recs, it)
			}
		}
		receipt := a.addReceipt(se, cur)
		a.pub(gen.TopicAgentsActivity, se.RepoID, gen.EventKindAgentSessionEndedV1, &cp)
		a.publishRemoved(recs, gen.TodayRemovalReasonResolvedAuto)
		a.publishAdded([]*itemRec{receipt})
	}
}

// resolveAuto moves an item to RESOLVED THIS WEEK, resolved by Plumb (the condition went away).
func (a *Area) resolveAuto(it *itemRec) {
	it.Section, it.ResolvedAt, it.ResolvedBy = world.SectionResolved, a.now(), "auto"
	it.Actions = nil
}

func (a *Area) addReceipt(se *world.Session, live *gen.AgentSession) *itemRec {
	sum := sha256.Sum256([]byte("receipt\x00" + se.ID))
	docs := live.DocsTouched
	var it itemRec
	it.Item = world.Item{
		ID: "i_" + hex.EncodeToString(sum[:6]), RepoID: se.RepoID, Kind: world.ItemSessionReceipt, Section: world.SectionNeedsYou,
		Title:       fmt.Sprintf("%s session ended · %d docs touched, docs did not follow the code", se.Agent, docs),
		SubjectKind: "doc", SessionID: se.ID, CreatedAt: a.now(), Actions: []string{"Mark session reviewed"},
		Strongest: world.Evidence{Text: fmt.Sprintf("session ended: %d docs touched in %s (gate: warn)", docs, se.Branch), Basis: world.BasisObserved, Weight: 90, Kind: "session"},
	}
	if len(se.Docs) > 0 {
		it.SubjectID = se.Docs[0].DocID
		if d, ok := a.w.Doc(it.SubjectID); ok {
			it.SubjectPath = d.Path
		}
	}
	it.Evidence = []world.Evidence{it.Strongest}
	a.st.items = append(a.st.items, it)
	a.st.itemIdx[it.ID] = len(a.st.items) - 1
	return &a.st.items[len(a.st.items)-1]
}

func (a *Area) stepResolve() {
	if a.st.script.resolved || a.st.script.steps < autoResolveStep {
		return
	}
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide == "" && it.Section == world.SectionNeedsYou && it.Kind == world.ItemFinding && a.findingState(&a.w.Findings[a.findings[it.FindingID]]).State == world.StateConfirmed {
			a.st.script.resolved = true
			a.resolveAuto(it)
			a.st.script.changes++
			a.publishRemoved([]*itemRec{it}, gen.TodayRemovalReasonResolvedAuto)
			return
		}
	}
}

// stepSnooze brings snoozed items back when their time is up.
func (a *Area) stepSnooze() {
	now := a.now()
	var back []*itemRec
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide == string(gen.TodayRemovalReasonSnoozed) && !it.until.After(now) {
			it.hide, it.until = "", time.Time{}
			back = append(back, it)
		}
	}
	a.publishAdded(back)
}

// reset restores the initial state: judgments are undone (so their events go out), added items leave, and the
// area's own state is rebuilt.
func (a *Area) reset() {
	a.mu.Lock()
	judged := slices.Clone(a.st.judged)
	a.mu.Unlock()
	for _, id := range slices.Backward(judged) {
		_, _ = a.h.Judgments().Undo(id) // already undone: nothing to restore
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var gone []*itemRec
	for i := range a.st.items {
		it := &a.st.items[i]
		if _, base := a.w.Item(it.ID); !base && it.hide == "" {
			gone = append(gone, it)
		}
	}
	old := a.st
	a.st = a.newState()
	affected := map[string]bool{}
	for _, it := range gone {
		a.pub(gen.TopicToday, it.RepoID, gen.EventKindTodayItemRemovedV1, &gen.TodayItemRemoved{ItemID: it.ID, Reason: gen.TodayRemovalReasonHeld})
		affected[it.RepoID] = true
	}
	// Items the run resolved by itself come back in place.
	var back []*itemRec
	for i := range a.st.items {
		o, was := old.itemIdx[a.st.items[i].ID]
		if was && (old.items[o].hide != "" || old.items[o].Section != a.st.items[i].Section) {
			back = append(back, &a.st.items[i])
			affected[a.st.items[i].RepoID] = true
		}
	}
	a.emitAdded(back)
	for id := range old.paused {
		affected[id] = true
	}
	for id := range old.runs {
		affected[id] = true
	}
	if old.pausedAll {
		for i := range a.w.Repos {
			affected[a.w.Repos[i].ID] = true
		}
	}
	a.publishStats(slices.Sorted(maps.Keys(affected))...)
}
