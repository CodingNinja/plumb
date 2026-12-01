package derive

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/intent"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// attentionZone is the configured time zone of the attention days (APP_DESIGN §10.12: days are local calendar days
// of as_of). It is an explicit, deterministic L2 input: UTC unless the app sets the user's zone at start with
// SetAttentionZone (decisions/m5-32-attention-budget.md). Engines never see it; only day numbers cross over.
var attentionZone atomic.Pointer[time.Location]

// SetAttentionZone sets the zone the attention budget's local days use; nil restores UTC.
func SetAttentionZone(loc *time.Location) { attentionZone.Store(loc) }

func zone() *time.Location {
	if l := attentionZone.Load(); l != nil {
		return l
	}
	return time.UTC
}

// dayNumber returns the local day number (days since 1970-01-01 in zone) of a Unix-ms instant; 0 for ms <= 0.
func dayNumber(ms int64, loc *time.Location) int {
	if ms <= 0 {
		return 0
	}
	t := time.UnixMilli(ms).In(loc)
	return attention.DayNumber(t.Year(), int(t.Month()), t.Day())
}

func init() { Register(attentionEngine{}) }

// attentionEngine is the L2 attention engine (APP_DESIGN §10.12, engines/attention): the Today queue's candidates
// from the open, unsuppressed findings (effective triage state), the new or significantly changed documents and the
// re-attachment ties, written with ReplaceAttentionItems. It always derives the whole snapshot.
type attentionEngine struct{}

// Spec implements Engine.
func (attentionEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "attention", Pack: engine.PackCore, Version: 4, Layer: engine.L2,
		Reads: []engine.Column{
			"findings.fingerprint", "findings.rule_id", "findings.severity", "findings.default_state", "findings.title",
			"findings.explanation", "findings.evidence_hash", "findings.subject_kind", "findings.subject_id",
			"findings.subject_path", "findings.subject_line", "findings.first_seen_commit_oid",
			"fingerprint_aliases.fingerprint", "fingerprint_aliases.ledger_fingerprint",
			"suppression_matches.fingerprint", "doc_scores.authority", "doc_scores.decay_sensitivity",
			"topic_clusters.cluster_key", "topic_clusters.label", "topic_clusters.is_contested",
			"topic_cluster_members.doc_id", "findings.basis",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.last_changed_commit_id",
			"commits.oid", "commits.committer_time",
			"revisions.doc_id", "revisions.content_oid", "revisions.lines_added", "revisions.lines_deleted",
			"revisions.sections_added", "revisions.sections_removed",
			"contents.line_count", "contents.adapter_id", "contents.title", "contents.frontmatter",
			"contents.structure_features", "contents.doc_language", "contents.is_generated", "contents.is_lfs_pointer",
			"ledger.finding_states", "ledger.inbox_marks", "ledger.doc_aliases", "ledger.verifications",
			"ledger.doc_overrides", "ledger.suppressions", "ledger.repositories",
			// reach (pp-11): inbound document links, to rank Today by consequence.
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id",
			// reach (dg-01): the systems that depend on a document's system, and the agent briefing's documents.
			"system_graphs.graph", "subsystems.key", "subsystems.status", "entity_members.member_id",
			"briefings.stage", "briefings.json",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"attention_items.item_key", "attention_items.kind", "attention_items.priority", "attention_items.severity",
			"attention_items.is_critical", "attention_items.session_id", "attention_items.created_at",
			"attention_items.payload",
		},
	}
}

// Run implements Engine.
func (attentionEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: attention is an L2 engine and needs the L2 context and the ledger snapshot", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Contents == nil || env.Scores == nil || env.Findings == nil {
		return fmt.Errorf("%w: attention needs the Index, Documents, Contents, Scores and Findings", ErrInput)
	}
	a := &attentionBuild{ctx: ctx, env: env, times: map[core.ObjectID]int64{}}
	in, err := a.input()
	if err != nil {
		return err
	}
	items, err := attention.Build(in)
	if err != nil {
		return err
	}
	recs := make([]store.AttentionItem, 0, len(items))
	for i := range items {
		it := &items[i]
		recs = append(recs, store.AttentionItem{
			ItemKey: it.Key, Kind: it.Kind, Priority: it.Priority, Severity: it.Severity, IsCritical: it.IsCritical,
			CreatedAt: time.UnixMilli(it.CreatedAt).UTC(), Payload: it.Payload,
		})
	}
	if err := env.Findings.Update(ctx, func(tx store.FindingTx) error {
		return tx.ReplaceAttentionItems(env.Key, slices.Values(recs))
	}); err != nil {
		return fmt.Errorf("attention: write: %w", err)
	}
	return nil
}

// attentionBuild gathers the pure engine's input from the stores.
type attentionBuild struct {
	ctx   context.Context
	env   *Env
	times map[core.ObjectID]int64 // commit oid -> committer time, ms
}

func (a *attentionBuild) input() (*attention.Input, error) {
	env := a.env
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(a.ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: documents: %w", err)
	}
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return env.Scores.DocScores(a.ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: scores: %w", err)
	}
	authority := make(map[core.DocUID]int, len(scores))
	in := &attention.Input{AsOf: env.L2.Context.AsOf, Ledger: env.L2.Ledger, Decay: map[string]float64{}}
	for i := range scores {
		authority[scores[i].Doc] = scores[i].Authority
		if p := scores[i].DecaySensitivity; p != nil {
			in.Decay[scores[i].Doc.String()] = attention.DecayFactor(*p)
		}
	}
	loc := zone()
	in.Today = dayNumber(in.AsOf, loc)
	if in.QuietDay, in.AddedAt, err = a.quietDay(in.AsOf, loc); err != nil {
		return nil, err
	}
	ledger := env.L2.Ledger
	seen := attention.SeenMarks(ledger)

	// Reach (pp-11): the same links@1 counts authority uses, read once for the whole snapshot. Without a graph
	// store no document has links and its reach is just the base.
	var inbound map[string]int
	var rootLinked map[string]bool
	if env.Graph != nil {
		links, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
			return env.Graph.Edges(a.ctx, env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}}, p)
		})
		if err != nil {
			return nil, fmt.Errorf("attention: links: %w", err)
		}
		inbound, rootLinked = inboundLinks(snap, links, islandRoots(snap, links))
	}

	// Reach (dg-01): the stored system graph and briefing, one read each (ordered before this engine by the columns
	// above). Without either, the two terms are zero.
	sysDeps, err := a.systemDependents()
	if err != nil {
		return nil, err
	}
	briefed, err := a.briefingPaths()
	if err != nil {
		return nil, err
	}

	docByPath := make(map[string]string, len(snap))
	for i := range snap {
		d := &snap[i]
		doc := attention.Doc{
			UID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent,
			Authority: attention.DefaultAuthority, Inbound: inbound[d.Doc.String()], RootLinked: rootLinked[d.Doc.String()],
			SystemDependents: sysDeps[d.Doc.String()], InBriefing: briefed[d.Path.String()],
		}
		if v, ok := authority[d.Doc]; ok {
			doc.Authority = v
		}
		if doc.CommitMs, err = a.commitMs(d.LastChanged); err != nil {
			return nil, err
		}
		doc.Day = dayNumber(doc.CommitMs, loc)
		if m, ok := seen[doc.UID]; ok && m.SeenContentOID != doc.ContentOID {
			if doc.Change, err = a.change(d, m.SeenContentOID); err != nil {
				return nil, err
			}
		}
		docByPath[doc.Path] = doc.UID
		in.Docs = append(in.Docs, doc)
	}
	if in.Findings, err = a.findings(docByPath, loc); err != nil {
		return nil, err
	}
	if in.Contested, err = a.contested(snap); err != nil {
		return nil, err
	}
	for _, t := range env.L2.ReattachTies {
		in.Ties = append(in.Ties, attention.Tie{Alias: t.Alias, Method: string(t.Method), Candidates: slices.Clone(t.Candidates)})
	}
	return in, nil
}

// findings reads the snapshot's findings with their suppression flag and the ledger fingerprint of their state.
func (a *attentionBuild) findings(docByPath map[string]string, loc *time.Location) ([]attention.Finding, error) {
	env := a.env
	recs, err := pageAll(func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return env.Findings.Findings(a.ctx, env.Key, store.FindingFilter{}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: findings: %w", err)
	}
	matches, err := pageAll(func(p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
		return env.Findings.SuppressionMatches(a.ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: suppression matches: %w", err)
	}
	suppressed := make(map[string]bool, len(matches))
	for i := range matches {
		suppressed[matches[i].Fingerprint] = true
	}
	aliases, err := pageAll(func(p store.Page) ([]store.FingerprintAlias, store.Cursor, error) {
		return env.Findings.Aliases(a.ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: fingerprint aliases: %w", err)
	}
	ledgerFP := make(map[string]string, len(aliases))
	for i := range aliases {
		ledgerFP[aliases[i].Fingerprint] = aliases[i].LedgerFingerprint
	}
	out := make([]attention.Finding, 0, len(recs))
	for i := range recs {
		r := &recs[i]
		if suggestedWatchHit(r) {
			continue // Today stays calm: hits of watches Plumb suggested show on the decision and in Findings only
		}
		f := attention.Finding{
			Fingerprint: r.Fingerprint, LedgerFingerprint: ledgerFP[r.Fingerprint], Rule: r.Rule.String(),
			Severity: r.Severity, Title: r.Title, DefaultState: r.DefaultState, EvidenceHash: r.EvidenceHash,
			SubjectPath: r.Subject.Path, SubjectLine: r.Subject.Line, Explanation: r.Explanation,
			Suppressed: suppressed[r.Fingerprint], Observed: r.Basis == engine.Observed,
		}
		switch r.Subject.Kind {
		case engine.NodeDoc:
			f.DocID = r.Subject.ID
		default:
			f.DocID = docByPath[r.Subject.Path]
		}
		if f.CommitMs, err = a.commitMs(r.FirstSeenCommit); err != nil {
			return nil, err
		}
		f.Day = dayNumber(f.CommitMs, loc)
		out = append(out, f)
	}
	return out, nil
}

// commitMs returns the committer time of oid in Unix ms, 0 for the zero id.
func (a *attentionBuild) commitMs(oid core.ObjectID) (int64, error) {
	if oid.IsZero() {
		return 0, nil
	}
	if ms, ok := a.times[oid]; ok {
		return ms, nil
	}
	c, err := a.env.Index.Commit(a.ctx, oid)
	if err != nil {
		return 0, fmt.Errorf("attention: commit %s: %w", oid, err)
	}
	ms := c.Commit.CommittedAt.UnixMilli()
	a.times[oid] = ms
	return ms, nil
}

// change measures how d moved since the content seenOID: the revisions newer than the one that produced seenOID
// are summed; a seen content that is not in the document's history is Unknown. The intent is re-classified from
// both contents (the lifecycle cannot be re-derived from a stored content: it needs the graph of its time, so
// LifecycleChanged stays false).
func (a *attentionBuild) change(d *store.SnapshotDocumentRecord, seenOID string) (*attention.Change, error) {
	env := a.env
	cur, err := env.Contents.Content(a.ctx, d.Content)
	if err != nil {
		return nil, fmt.Errorf("attention: content of %s: %w", d.Path, err)
	}
	c := &attention.Change{TotalLines: cur.LineCount}
	seen, perr := core.ParseContentOID(seenOID)
	revs, err := pageAll(func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
		return env.Documents.Revisions(a.ctx, d.Doc, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: revisions of %s: %w", d.Path, err)
	}
	found := false
	if perr == nil {
		for i := range revs {
			r := &revs[i]
			if r.Content == seen {
				found = true
				break
			}
			c.LinesAdded += deref(r.LinesAdded)
			c.LinesDeleted += deref(r.LinesDeleted)
			c.SectionsAdded += deref(r.SectionsAdded)
			c.SectionsGone += deref(r.SectionsRemoved)
			// revisions.claims_changed is filled by a later M3b pass and is not a declared input column, so it is
			// read here without a Spec entry; NULL counts as 0.
			c.ClaimsChanged += deref(r.ClaimsChanged)
		}
	}
	if !found {
		return &attention.Change{Unknown: true, TotalLines: cur.LineCount}, nil
	}
	if perr == nil {
		old, err := env.Contents.Content(a.ctx, seen)
		switch {
		case err == nil:
			c.IntentChanged, err = intentDiffers(d, &cur, &old)
			if err != nil {
				return nil, err
			}
		case errors.Is(err, store.ErrNotFound):
			// The seen content is no longer indexed: no intent comparison.
		default:
			return nil, fmt.Errorf("attention: seen content of %s: %w", d.Path, err)
		}
	}
	return c, nil
}

// intentDiffers reports whether the classifier gives the two contents of one document different intents.
func intentDiffers(d *store.SnapshotDocumentRecord, cur, old *store.ContentRecord) (bool, error) {
	a, err := intentInput(d, cur)
	if err != nil {
		return false, fmt.Errorf("attention: %s: %w", d.Path, err)
	}
	b, err := intentInput(d, old)
	if err != nil {
		return false, fmt.Errorf("attention: %s (seen): %w", d.Path, err)
	}
	return intent.Classify(&a).Intent != intent.Classify(&b).Intent, nil
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// quietDay returns 1..attention.QuietStartDays while the repository is within 7 days of being added, measured
// against as_of (never the wall clock), and 0 otherwise or when the repository has no ledger row.
//
// It also returns when the repository was added (Unix ms), 0 when there is no ledger row: documents committed before
// that were already in the repository and are not new (gf-06).
func (a *attentionBuild) quietDay(asOf int64, loc *time.Location) (day int, addedAt int64, err error) {
	env := a.env
	if env.Files == nil {
		return 0, 0, nil
	}
	led, err := recledger.New(env.Files.Ledger())
	if err != nil {
		return 0, 0, fmt.Errorf("attention: ledger: %w", err)
	}
	r, err := led.Repository(a.ctx, env.RepoID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("attention: repository: %w", err)
	}
	added := r.AddedAt.UnixMilli()
	if asOf >= r.QuietStartUntil.UnixMilli() {
		return 0, added, nil
	}
	n := dayNumber(asOf, loc) - dayNumber(r.AddedAt.UnixMilli(), loc) + 1
	return min(max(n, 1), attention.QuietStartDays), added, nil
}

// contested reads the contested topic clusters of the snapshot; a cluster about architecture or agent instructions
// (by its members' intents) is high.
func (a *attentionBuild) contested(snap []store.SnapshotDocumentRecord) ([]attention.Contested, error) {
	env := a.env
	clusters, err := pageAll(func(p store.Page) ([]store.TopicCluster, store.Cursor, error) {
		return env.Scores.TopicClusters(a.ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("attention: topic clusters: %w", err)
	}
	intents := make(map[core.DocUID]string, len(snap))
	for i := range snap {
		intents[snap[i].Doc] = snap[i].Intent
	}
	var out []attention.Contested
	for i := range clusters {
		c := &clusters[i]
		if !c.IsContested {
			continue
		}
		ct := attention.Contested{Key: c.Key, Label: c.Label}
		for _, m := range c.Members {
			ct.Docs = append(ct.Docs, m.Doc.String())
			switch intent.Intent(intents[m.Doc]) {
			case intent.Architecture, intent.AgentInstructions:
				ct.High = true
			}
		}
		out = append(out, ct)
	}
	return out, nil
}

// suggestedWatchHit reports whether r is a decision.tripwire_hit finding from a watch Plumb suggested (evidence
// detail "watch": "suggested"). Those never become Today items (decisions/dw-02-watches-ui.md, rule B); hits from a
// watch a person added do.
func suggestedWatchHit(r *store.FindingRecord) bool {
	if r.Rule.Name() != tripwires.RuleTripwireHit.Name() {
		return false
	}
	return slices.ContainsFunc(r.Evidence, func(e engine.Evidence) bool { return tripwires.SuggestedHit(e.Detail) })
}
