package daemon

import (
	"context"
	"errors"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/intelligence/evidence"
	"plumb.app/backend/internal/protocol/gen"
	svcai "plumb.app/backend/internal/service/ai"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// Index-time AI work (APP_DESIGN §11.5, m89-01). After checks settle, the repository's index change feed is read
// from where the last pass stopped, and only what changed in the default snapshot is queued: doc.summarize for each
// changed document, duplicate.adjudicate / contradiction.check for the candidate findings when the findings changed.
// The facts are committed before this runs (the feed only shows committed rows), history is never walked, and with
// AI off nothing is read or queued.
const (
	// aiDebounce is how long a pass waits after the last settle (agents write in bursts, §11.5: inbox jobs debounce
	// 20 s after a path's last change); aiMaxWait bounds the wait while settles keep coming.
	aiDebounce = 20 * time.Second
	aiMaxWait  = 2 * time.Minute
	// aiPassLimit bounds one pass: at most this many documents (the most recently changed) and candidate findings
	// are queued; the rest of a cold index is summarised on demand (decisions/m89-01-ai-queue.md).
	aiPassLimit = 200
	// aiChangeLimit bounds the change explanations one pass queues: the newest changed documents' latest commits
	// (§11.4: "newest 50 doc commits; older on demand").
	aiChangeLimit = 50
)

// aiDebounceFor and aiPassHook are aiDebounce and a pass observer; tests shorten the one and set the other
// (export_ai_test.go).
var (
	aiDebounceFor = aiDebounce
	aiPassHook    func(p AIPass)
)

// aiFeed is one repository's index-time AI listener.
type aiFeed struct {
	poke chan struct{} // a settle happened; capacity 1
	done chan struct{} // closed when the listener has stopped
}

// startAIFeed starts the listener when the AI queue is open (AI off: no listener at all).
func (rt *RepoRuntime) startAIFeed() {
	r := rt.d.ai.router
	if r == nil {
		return
	}
	rt.aif = aiFeed{poke: make(chan struct{}, 1), done: make(chan struct{})}
	go rt.aiFeedLoop(r)
}

// stopAIFeed waits for the listener to stop; the caller has cancelled the runtime's context.
func (rt *RepoRuntime) stopAIFeed() {
	if rt.aif.done != nil {
		<-rt.aif.done
	}
}

// pokeAI tells the listener checks settled; it never blocks.
func (rt *RepoRuntime) pokeAI() {
	if rt.aif.poke == nil {
		return
	}
	select {
	case rt.aif.poke <- struct{}{}:
	default:
	}
}

func (rt *RepoRuntime) aiFeedLoop(r *intelligence.Router) {
	defer close(rt.aif.done)
	ctx := rt.ctx
	feed := rt.Readers().Feed
	if feed == nil {
		return
	}
	cur, err := feed.Head(ctx)
	if err != nil {
		if ctx.Err() == nil {
			rt.log.WarnContext(ctx, "daemon: index feed head; AI work is not queued at index time", "err", err)
		}
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-rt.aif.poke:
		}
		if !rt.aiSettle(ctx) {
			return
		}
		if f := rt.Readers().Feed; f != feed { // the index was swapped (rebuilt): its feed starts again
			feed = f
			if cur, err = feed.Head(ctx); err != nil {
				return
			}
			continue
		}
		cur = rt.aiPass(ctx, r, feed, cur)
	}
}

// aiSettle waits until aiDebounce passes with no further settle, or aiMaxWait in all; false when the runtime closes.
func (rt *RepoRuntime) aiSettle(ctx context.Context) bool {
	deadline := time.Now().Add(aiMaxWait)
	for {
		t := time.NewTimer(min(aiDebounceFor, max(time.Until(deadline), 0)))
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-t.C:
			return true
		case <-rt.aif.poke:
			t.Stop()
			if !time.Now().Before(deadline) {
				return true
			}
		}
	}
}

// aiChanges is what one pass read from the feed: the default snapshot's changed documents (oldest change first)
// and whether its findings or its briefing changed.
type aiChanges struct {
	docs     []string
	findings bool
	briefing bool
}

// AIPass counts what one index-time pass queued (tests observe it).
type AIPass struct {
	Summaries, Changes, Findings int
	Briefing                     bool
}

// aiRead reads the feed after cur to its end. An expired cursor starts again from the head (what changed in
// between is queued the next time it changes, or on demand).
func (rt *RepoRuntime) aiRead(ctx context.Context, feed store.ChangeFeed, cur store.Cursor) (aiChanges, store.Cursor) {
	var ch aiChanges
	at := map[string]int{}
	id := rt.id.String()
	for {
		changes, next, err := feed.Since(ctx, store.Page{Cursor: cur, Limit: store.MaxLimit})
		if err != nil {
			if ctx.Err() == nil {
				rt.log.WarnContext(ctx, "daemon: index feed; starting AI work again from now", "err", err)
				if head, herr := feed.Head(ctx); herr == nil {
					return ch, head
				}
			}
			return ch, cur
		}
		if len(changes) == 0 {
			return ch, cur
		}
		for i := range changes {
			c := &changes[i]
			if c.RepoID != id || c.ViewID != recindex.ViewPrimary {
				continue
			}
			switch c.EntityKind {
			case recindex.EntitySnapshotDocument:
				if j, ok := at[c.EntityID]; ok { // keep the newest position only
					ch.docs[j] = ""
				}
				delete(at, c.EntityID)
				if c.Op == store.OpUpsert {
					at[c.EntityID] = len(ch.docs)
					ch.docs = append(ch.docs, c.EntityID)
				}
			case recindex.EntityFindings:
				ch.findings = true
			case recindex.EntityViews:
				ch.briefing = ch.briefing || c.EntityID == "briefings"
			}
		}
		cur = next
	}
}

// aiPass queues the AI work of what changed since cur and returns the cursor to continue from.
func (rt *RepoRuntime) aiPass(ctx context.Context, r *intelligence.Router, feed store.ChangeFeed, cur store.Cursor) store.Cursor {
	ch, next := rt.aiRead(ctx, feed, cur)
	ch.docs = slices.DeleteFunc(ch.docs, func(s string) bool { return s == "" })
	var pass AIPass
	if hook := aiPassHook; hook != nil {
		defer func() { hook(pass) }()
	}
	if (len(ch.docs) == 0 && !ch.findings && !ch.briefing) || !r.Policy(ctx, rt.id.String()).Enabled {
		return next
	}
	snap, err := kit.ResolveScope(ctx, rt, gen.Scope{RepoID: rt.id.String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) {
			rt.log.WarnContext(ctx, "daemon: AI pass: default snapshot", "err", err)
		}
		return next
	}
	skipped := max(len(ch.docs)-aiPassLimit, 0)
	for i, id := range ch.docs[skipped:] {
		if ctx.Err() != nil {
			return next
		}
		uid, err := core.ParseDocUID(id)
		if err != nil {
			continue
		}
		if in, ok := svcai.DocInput(ctx, rt, &snap, uid); ok && rt.aiEnqueue(ctx, r, in, intelligence.PriorityBackfill) {
			pass.Summaries++
		}
		// The newest aiChangeLimit documents also get their latest commit explained ("what changed and why").
		if len(ch.docs)-skipped-i <= aiChangeLimit {
			if in, ok := svcai.ChangeInput(ctx, rt, &snap, uid, ""); ok && rt.aiEnqueue(ctx, r, in, intelligence.PriorityInbox) {
				pass.Changes++
			}
		}
	}
	if ch.findings {
		pass.Findings = rt.aiFindings(ctx, r, &snap)
	}
	if ch.briefing {
		// Inbox, not interactive: a background pass never runs the model on battery; the app asks for it at
		// visible priority (ai.request) while Today is on screen.
		if in, ok := svcai.BriefingInput(ctx, rt, &snap); ok && rt.aiEnqueue(ctx, r, in, intelligence.PriorityInbox) {
			pass.Briefing = true
		}
	}
	if pass.Summaries+pass.Changes+pass.Findings > 0 || pass.Briefing || skipped > 0 {
		rt.log.InfoContext(ctx, "daemon: AI work queued at index time", "documents", pass.Summaries, "changes", pass.Changes,
			"findings", pass.Findings, "briefing", pass.Briefing, "documents_left_for_on_demand", skipped)
	}
	return next
}

// aiFindings queues the adjudication of the snapshot's candidate findings (at most aiPassLimit); unchanged ones are
// skipped by EnqueueChanged.
func (rt *RepoRuntime) aiFindings(ctx context.Context, r *intelligence.Router, snap *store.Snapshot) int {
	fr, ok := kit.As[store.FindingReader](rt.Index())
	if !ok {
		return 0
	}
	n, seen := 0, 0
	page := store.Page{Limit: 100}
	for seen < aiPassLimit && ctx.Err() == nil {
		recs, next, err := fr.Findings(ctx, snap.Key, store.FindingFilter{Rules: evidence.CandidateRules()}, page)
		if err != nil {
			if ctx.Err() == nil {
				rt.log.WarnContext(ctx, "daemon: AI pass: candidate findings", "err", err)
			}
			return n
		}
		for i := range recs {
			if seen++; seen > aiPassLimit {
				break
			}
			if in, ok := evidence.Finding(rt.id.String(), &recs[i]); ok && rt.aiEnqueue(ctx, r, in, -1) {
				n++
			}
		}
		if len(recs) == 0 || next == page.Cursor || next == "" {
			return n
		}
		page.Cursor = next
	}
	return n
}

// aiEnqueue queues one input unless its subject already has it; a failure is logged, never fatal.
func (rt *RepoRuntime) aiEnqueue(ctx context.Context, r *intelligence.Router, in *intelligence.Input, prio intelligence.Priority) bool {
	_, queued, err := r.EnqueueChanged(ctx, in, prio)
	if err != nil && ctx.Err() == nil {
		rt.log.WarnContext(ctx, "daemon: AI job not queued", "task", in.Task, "subject", in.Subject.ID, "err", err)
	}
	return queued
}
