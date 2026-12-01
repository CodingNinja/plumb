package daemon

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/notify"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// The triggers of the three real-time categories and the summary's activity counts (notifications.go).

// watchedSeverities and watchedCategories select the findings category 1 is about, by severity and rule family, never
// by rule id: the reference-checking families (integrity: links and mentions of files and symbols; instructions:
// dead references, commands that do not work) at High or Critical. A new rule version or a new rule of the same
// family is covered without a change here.
var (
	watchedSeverities = []engine.Severity{engine.Critical, engine.High}
	watchedCategories = []engine.Category{engine.CategoryIntegrity, engine.CategoryInstructions}
)

// labelReader reads a document's authority label (the index handle implements it).
type labelReader interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}

// watch follows a repository's findings.settled events until it closes or the notifier stops.
func (n *notifier) watch(rt *RepoRuntime) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stopped {
		return
	}
	l := n.d.events.Listen(gen.TopicFindingsSettled, rt.id.String())
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		for {
			again := n.drainRepo(rt, l)
			if !again {
				return
			}
			l = n.d.events.Listen(gen.TopicFindingsSettled, rt.id.String())
		}
	}()
}

// drainRepo hands l's settled events to settled until the runtime or the notifier stops (false) or l falls behind
// (true: listen again; the next settle compares with the last one seen, so nothing is lost).
func (n *notifier) drainRepo(rt *RepoRuntime, l kit.Listener) bool {
	defer l.Close()
	for {
		select {
		case <-n.stop:
			return false
		case <-rt.ctx.Done():
			return false
		case ev, ok := <-l.C():
			if !ok {
				return l.Lost() && rt.ctx.Err() == nil
			}
			if s, ok := ev.Data.(*gen.FindingsSettled); ok {
				if err := n.settled(rt.ctx, rt, s); err != nil && rt.ctx.Err() == nil {
					rt.log.WarnContext(rt.ctx, "daemon: notifications: settled findings", "err", err)
				}
			}
		}
	}
}

// settled handles one settle of a snapshot: for the default snapshot it records the counts for the summary and
// offers each watched finding that was not there at the previous settle (category 1).
func (n *notifier) settled(ctx context.Context, rt *RepoRuntime, s *gen.FindingsSettled) error {
	id := rt.id.String()
	snap, err := kit.ResolveScope(ctx, rt, gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault})
	if err != nil {
		return err
	}
	if snap.Key.ViewID() != s.Snapshot {
		return nil // a branch or another copy: notifications are about the default snapshot
	}
	fr, ok := kit.As[store.FindingReader](rt.Index())
	if !ok {
		return nil
	}
	now := n.d.clk.Now()
	current := map[string]*store.FindingRecord{}
	f := store.FindingFilter{Severities: watchedSeverities, Categories: watchedCategories}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		recs, next, err := fr.Findings(ctx, snap.Key, f, page)
		if err != nil {
			return err
		}
		for i := range recs {
			current[recs[i].Fingerprint] = &recs[i]
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	n.mu.Lock()
	prev, seen := n.known[id]
	next := make(map[string]bool, len(current))
	for fp := range current {
		next[fp] = true
	}
	n.known[id] = next
	if seen {
		kept := slices.DeleteFunc(n.changes[id], func(c findingChange) bool { return now.Sub(c.at) > changeKeep })
		n.changes[id] = append(kept, findingChange{at: now, added: int(s.Added), removed: int(s.Removed)})
	}
	n.mu.Unlock()
	if !seen {
		return nil // the baseline
	}
	var fresh []*store.FindingRecord
	for fp, rec := range current {
		if !prev[fp] {
			fresh = append(fresh, rec)
		}
	}
	slices.SortFunc(fresh, func(a, b *store.FindingRecord) int { return strings.Compare(a.Fingerprint, b.Fingerprint) })
	for _, rec := range fresh {
		c, ok, err := n.brokenCandidate(ctx, rt, snap.Key, rec)
		if err != nil {
			return err
		}
		if ok {
			n.offer(ctx, c)
		}
	}
	return nil
}

// brokenCandidate makes the category 1 candidate of rec, or ok false when its document is neither a Source of truth
// nor an agent instruction file.
func (n *notifier) brokenCandidate(ctx context.Context, rt *RepoRuntime, key store.SnapshotKey, rec *store.FindingRecord) (*notify.Candidate, bool, error) {
	if rec.Subject.Path == "" {
		return nil, false, nil
	}
	rp, err := core.ParseRepoPath(rec.Subject.Path)
	if err != nil {
		return nil, false, nil //nolint:nilerr // not a repository path: no document to judge
	}
	sd, err := rt.Readers().Documents.DocumentAt(ctx, key, rp)
	if err != nil {
		return nil, false, nil //nolint:nilerr // the document left the snapshot since the settle: nothing to alert about
	}
	instructions := sd.Intent == attention.IntentAgentInstructions || rec.Category == engine.CategoryInstructions
	truth := false
	if lr, ok := kit.As[labelReader](rt.Index()); ok {
		l, found, err := lr.AuthorityLabelOf(ctx, key, sd.Doc)
		if err != nil {
			return nil, false, err
		}
		truth = found && l.Label == store.LabelSourceOfTruth
	}
	if !instructions && !truth {
		return nil, false, nil
	}
	list, held, err := filing(ctx, rt, key, "finding:"+rec.Fingerprint)
	if err != nil {
		return nil, false, err
	}
	rec2 := rt.Record()
	what := "A source of truth is wrong"
	if instructions {
		what = "Your agent instructions are wrong"
	}
	item := "finding:" + rec.Fingerprint
	return &notify.Candidate{
		Category: gen.NotificationCategorySourceOfTruthBroken, RepoID: rt.id.String(), Rule: rec.Rule.String(),
		Observed: rec.Basis == engine.Observed,
		Title:    name(&rec2) + " · " + what,
		Body:     rec.Title + " (" + rec.Subject.Path + "). Agents and people who follow it will go wrong until it is fixed.",
		Target: gen.DeepLink{
			URL: "plumb://repo/" + rt.id.String() + "/today/" + item, RepoID: rt.id.String(), ItemID: item,
			FindingID: rec.Fingerprint, DocUID: sd.Doc.String(),
		},
		List: list, Held: held, QuietUntil: rec2.QuietStartUntil,
	}, true, nil
}

// filing is the attention engine's filing of the Today item with key: its list and whether the quiet start holds it.
// An item that is not in Today gives "".
func filing(ctx context.Context, rt *RepoRuntime, key store.SnapshotKey, itemKey string) (list string, held bool, err error) {
	fr, ok := kit.As[store.FindingReader](rt.Index())
	if !ok {
		return "", false, nil
	}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		items, next, err := fr.AttentionItems(ctx, key, page)
		if err != nil {
			return "", false, err
		}
		for i := range items {
			if items[i].ItemKey == itemKey {
				var p struct {
					List string `json:"list"`
				}
				_ = json.Unmarshal([]byte(items[i].Payload), &p) // an unreadable payload is not filed
				return p.List, attention.IsHeld(items[i].Payload), nil
			}
		}
		if next == "" {
			return "", false, nil
		}
		page.Cursor = next
	}
}

func name(r *store.Repository) string {
	if r.DisplayName != "" {
		return r.DisplayName
	}
	return r.ID.String()
}

// impactedDoc is one entry of gate_results.impacted_docs.
type impactedDoc struct {
	DocID    string   `json:"doc_id"`
	ViaPaths []string `json:"via_paths"`
}

// scanGates offers category 2 for every gate result written since the last scan with status warn: an agent session
// changed code that authoritative documents describe and left them as they were.
func (n *notifier) scanGates(ctx context.Context) error {
	rows, err := n.d.files.Ledger().Readers().QueryContext(ctx,
		`SELECT id, repo_id, COALESCE(session_id, ''), status, impacted_docs FROM gate_results WHERE id > ? ORDER BY id LIMIT ?`,
		n.gateMark, store.MaxLimit)
	if err != nil {
		return err
	}
	type gateRow struct {
		id                int64
		repo, session, st string
		impacted          string
	}
	var got []gateRow
	for rows.Next() {
		var g gateRow
		if err := rows.Scan(&g.id, &g.repo, &g.session, &g.st, &g.impacted); err != nil {
			rows.Close()
			return err
		}
		got = append(got, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range got {
		g := &got[i]
		n.gateMark = g.id
		if g.st != "warn" || g.session == "" {
			continue
		}
		rt := n.d.runtimeOf(g.repo)
		if rt == nil {
			continue
		}
		var docs []impactedDoc
		_ = json.Unmarshal([]byte(g.impacted), &docs) // an unreadable list names no documents
		rec := rt.Record()
		n.offer(ctx, &notify.Candidate{
			Category: gen.NotificationCategorySessionDocDebt, RepoID: g.repo, Rule: gate.RuleID, Observed: true,
			Title: name(&rec) + " · An agent session left docs out of date",
			Body:  debtBody(ctx, rt, docs), QuietUntil: rec.QuietStartUntil,
		})
	}
	return nil
}

// debtBody names the documents the session left behind, in plain words.
func debtBody(ctx context.Context, rt *RepoRuntime, docs []impactedDoc) string {
	var paths []string
	for _, d := range docs {
		if p := docPath(ctx, rt, d.DocID); p != "" {
			paths = append(paths, p)
		}
	}
	switch len(paths) {
	case 0:
		return "It changed code that your documentation describes, without updating it."
	case 1:
		return "It changed code that " + paths[0] + " describes, without updating it."
	case 2:
		return "It changed code that " + paths[0] + " and " + paths[1] + " describe, without updating them."
	default:
		return fmt.Sprintf("It changed code that %s, %s and %d more documents describe, without updating them.", paths[0], paths[1], len(paths)-2)
	}
}

// docPath is a document's current path, or "" when it is unknown.
func docPath(ctx context.Context, rt *RepoRuntime, id string) string {
	uid, err := core.ParseDocUID(id)
	if err != nil {
		return ""
	}
	ps, err := rt.Readers().Documents.Paths(ctx, uid)
	if err != nil || len(ps) == 0 {
		return ""
	}
	return ps[len(ps)-1].Path.String()
}

// dejaVuRule is the hourly-limit key of a déjà vu found by similarity alone (no tripwire hit): one per repository
// per hour, like a rule.
const dejaVuRule = "decision.prior_rejected@1"

// scanProposals offers category 3 for every agent proposal stored since the last scan whose prior matches include an
// option that was rejected before.
func (n *notifier) scanProposals(ctx context.Context) error {
	rows, err := n.d.files.Ledger().Readers().QueryContext(ctx,
		`SELECT id, repo_id, created_at, origin, payload, COALESCE(prior_matches, '') FROM proposals
		 WHERE created_at > ? OR (created_at = ? AND id > ?) ORDER BY created_at, id LIMIT ?`,
		n.propAt, n.propAt, n.propID, store.MaxLimit)
	if err != nil {
		return err
	}
	type propRow struct {
		id, repo, origin, payload, prior string
		at                               int64
	}
	var got []propRow
	for rows.Next() {
		var p propRow
		if err := rows.Scan(&p.id, &p.repo, &p.at, &p.origin, &p.payload, &p.prior); err != nil {
			rows.Close()
			return err
		}
		got = append(got, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range got {
		p := &got[i]
		n.propAt, n.propID = p.at, p.id
		if p.origin != "agent" || p.prior == "" {
			continue
		}
		var matches []gen.KnowledgePriorMatch
		if json.Unmarshal([]byte(p.prior), &matches) != nil {
			continue
		}
		i := slices.IndexFunc(matches, func(m gen.KnowledgePriorMatch) bool { return m.Status == "rejected" })
		rt := n.d.runtimeOf(p.repo)
		if i < 0 || rt == nil {
			continue
		}
		m := &matches[i]
		var pl struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal([]byte(p.payload), &pl) // an unreadable payload has no title
		rule := dejaVuRule
		if m.TripwireHit != "" {
			rule = tripwires.RuleTripwireHit.String()
		}
		body := fmt.Sprintf("It looks like %q, which was rejected before. Review it before anything changes.", m.Title)
		if pl.Title != "" {
			body = fmt.Sprintf("%q looks like %q, which was rejected before. Review it before anything changes.", pl.Title, m.Title)
		}
		rec := rt.Record()
		n.offer(ctx, &notify.Candidate{
			Category: gen.NotificationCategoryDejaVu, RepoID: p.repo, Rule: rule, Observed: true,
			Title: name(&rec) + " · An agent proposed something you turned down", Body: body,
			Target: gen.DeepLink{URL: "plumb://proposal/" + p.id, RepoID: p.repo}, QuietUntil: rec.QuietStartUntil,
		})
	}
	return nil
}

// activity is the daily summary's count of what changed in each running repository in [since, until): documents
// changed by commits, agent sessions started, findings that appeared and were resolved in the default snapshot
// (settles after this run's baseline), and the NEEDS YOU count now. A repository that cannot be read is counted with
// what could be read.
func (n *notifier) activity(ctx context.Context, since, until time.Time) ([]notify.RepoActivity, error) {
	n.mu.Lock()
	needs := n.needsYou
	n.mu.Unlock()
	var out []notify.RepoActivity
	for _, rt := range n.d.runtimes() {
		rec := rt.Record()
		a := notify.RepoActivity{RepoID: rt.id.String(), Name: name(&rec)}
		if db := rt.IndexFile().DB(); db != nil {
			err := db.Readers().QueryRowContext(ctx, `SELECT COUNT(DISTINCT r.doc_id) FROM revisions r JOIN commits c ON c.id = r.commit_id
				WHERE c.committer_time >= ? AND c.committer_time < ?`, since.Unix(), until.Unix()).Scan(&a.DocsChanged)
			if err != nil {
				rt.log.WarnContext(ctx, "daemon: notifications: docs changed", "err", err)
			}
		}
		err := n.d.files.Ledger().Readers().QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_sessions WHERE repo_id = ?
			AND started_at >= ? AND started_at < ?`, a.RepoID, since.UnixMilli(), until.UnixMilli()).Scan(&a.AgentSessions)
		if err != nil {
			rt.log.WarnContext(ctx, "daemon: notifications: agent sessions", "err", err)
		}
		n.mu.Lock()
		for _, c := range n.changes[a.RepoID] {
			if !c.at.Before(since) && !c.at.After(until) {
				a.NewConflicts += c.added
				a.Resolved += c.removed
			}
		}
		n.mu.Unlock()
		if needs != nil {
			if a.NeedYou, err = needs(ctx, a.RepoID); err != nil {
				rt.log.WarnContext(ctx, "daemon: notifications: needs you", "err", err)
			}
		}
		out = append(out, a)
	}
	return out, nil
}
