package proposals

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/records/ledger"
)

// filer is what the runtime offers to reach the data files (the daemon).
type filer interface{ Files() *files.Files }

// indexFiler is what a repository offers to build stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

// ledgerOf is the runtime's ledger database.
func ledgerOf(call *kit.Call) (ledgerDB, error) {
	f, ok := kit.As[filer](call.Runtime)
	if !ok || f.Files() == nil || f.Files().Ledger() == nil {
		return ledgerDB{}, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.not_built",
			"This Plumb cannot keep proposals yet: its ledger is not open. Restart Plumb.", true, nil)
	}
	return ledgerDB{f.Files().Ledger()}, nil
}

// submission is one agent write in progress: the resolved repository and what the helpers share.
type submission struct {
	call    *kit.Call
	t       knowledge.Target
	l       ledgerDB
	meta    gen.ResultMeta
	actorID string
}

// begin resolves the repository, checks the payload size and the rate limits, and reads the result's freshness.
func begin(ctx context.Context, call *kit.Call, repoPath, session string, size int) (*submission, error) {
	if call.Principal == nil {
		return nil, fmt.Errorf("%w: no principal", gen.ErrInvalidParams)
	}
	if size > maxPayload {
		return nil, fmt.Errorf("%w: the submission is larger than 200 KB", gen.ErrInvalidParams)
	}
	t, err := knowledge.Resolve(ctx, call.Runtime, repoPath)
	if err != nil {
		return nil, err
	}
	call.Track(t.Repo)
	l, err := ledgerOf(call)
	if err != nil {
		return nil, err
	}
	s := &submission{call: call, t: t, l: l, actorID: call.Principal.SubjectID}
	if call.Principal.Kind == gen.PrincipalKindAgent {
		now := call.Runtime.Clock().Now()
		perRepo, perSession, err := l.counts(ctx, t.Repo.ID().String(), session, now.AddDate(0, 0, -1))
		if err != nil {
			return nil, err
		}
		switch {
		case perRepo >= maxPerRepoDay:
			return nil, gen.NewApplicationError(gen.PlumbCodeRateLimited, "error.proposals_rate_limited",
				"This repository already has 200 agent submissions from the last 24 hours. Wait for a person to review them.", true, nil)
		case session != "" && perSession >= maxPerSession:
			return nil, gen.NewApplicationError(gen.PlumbCodeRateLimited, "error.proposals_rate_limited",
				"This session already sent 50 submissions, the most one session may send.", false, nil)
		}
	}
	if s.meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return s, nil
}

// newRow starts the ledger row of a submission of kind with payload pl (kept by pointer, so later changes to pl
// are stored). The idempotency key is scoped to the repository and the kind.
func (s *submission) newRow(kind gen.ProposalKind, pl *payload, session, key string) *row {
	p := s.call.Principal
	clk := s.call.Runtime.Clock()
	r := &row{
		ID: ids.NewV7(clk, rand.Reader).New().String(), RepoID: s.t.Repo.ID().String(),
		OrgID: string(s.t.Repo.Record().OrgID), SessionID: session, ClientName: p.Display, Origin: "agent", Kind: kind,
		CreatedAt: clk.Now().UTC(), Payload: pl,
	}
	if r.OrgID == "" {
		r.OrgID = p.OrgID
	}
	if key != "" {
		r.IdempotencyKey = r.RepoID + "/" + string(kind) + "/" + key
	}
	return r
}

// docAt is the document at rel in the target's snapshot, if there is one.
func (s *submission) docAt(ctx context.Context, rel string) (core.DocUID, bool) {
	rp, err := core.ParseRepoPath(rel)
	if err != nil {
		return core.DocUID{}, false
	}
	at, err := s.t.Repo.Readers().Documents.DocumentAt(ctx, s.t.Snapshot.Key, rp)
	if err != nil || at.Status == store.FileTombstone {
		return core.DocUID{}, false
	}
	return at.Doc, true
}

// findDoc finds a document by id or path for supersede.
func (s *submission) findDoc(ctx context.Context, field, ref string) (core.DocUID, string, error) {
	docs := s.t.Repo.Readers().Documents
	if uid, err := core.ParseDocUID(ref); err == nil {
		at, err := kit.DocumentIn(ctx, docs, s.t.Snapshot.Key, uid)
		if err != nil {
			return core.DocUID{}, "", fmt.Errorf("%w: %s: no document %s in this repository", gen.ErrInvalidParams, field, ref)
		}
		return at.Doc, at.Path.String(), nil
	}
	rel, err := relPath(s.t.WorktreeRoot, ref)
	if err != nil {
		return core.DocUID{}, "", fmt.Errorf("%w: %s: %w", gen.ErrInvalidParams, field, err)
	}
	uid, ok := s.docAt(ctx, rel)
	if !ok {
		return core.DocUID{}, "", fmt.Errorf("%w: %s: Plumb has no document at %s", gen.ErrInvalidParams, field, rel)
	}
	return uid, rel, nil
}

// authorityWarnings says, in plain words, when the target document is not the current one to edit.
func (s *submission) authorityWarnings(ctx context.Context, doc core.DocUID, rel string) []string {
	f, ok := kit.As[indexFiler](s.t.Repo)
	if !ok {
		return nil
	}
	sc, err := index.NewScores(f.IndexFile().DB(), s.t.Repo.ID().String())
	if err != nil {
		return nil
	}
	al, ok, err := sc.AuthorityLabelOf(ctx, s.t.Snapshot.Key, doc)
	if err != nil || !ok {
		return nil
	}
	var out []string
	switch al.Label {
	case store.LabelSuperseded:
		out = append(out, rel+" is marked as replaced by another document: change the document that replaced it instead.")
	case store.LabelHistorical:
		out = append(out, rel+" is a historical record: it describes the past and is not normally edited.")
	case store.LabelWorkingNotes:
		out = append(out, rel+" is working notes, not the reference for this subject.")
	case store.LabelProposal:
		out = append(out, rel+" is itself a proposal, not yet the agreed version.")
	}
	if al.Contested {
		out = append(out, rel+" disagrees with another document about which one is current.")
	}
	return out
}

// prior is the deterministic prior-decision check of APP_DESIGN 12.4; a repository without decisions has none.
func (s *submission) prior(ctx context.Context, text string, paths []string) []gen.KnowledgePriorMatch {
	f, ok := kit.As[indexFiler](s.t.Repo)
	if !ok {
		return nil
	}
	dr, err := index.NewDecisions(f.IndexFile().DB(), s.t.Repo.ID().String())
	if err != nil {
		return nil
	}
	matches, _, err := query.CheckPriorOver(ctx, dr, s.t.Snapshot.Key, text, paths)
	if err != nil {
		s.call.Log.WarnContext(ctx, "proposals: prior check failed", "err", err)
		return nil
	}
	out := make([]gen.KnowledgePriorMatch, 0, len(matches))
	for i := range matches {
		out = append(out, priorMatchOf(&matches[i]))
	}
	return out
}

// priorGuidance matches knowledge.checkPriorDecisions' static guidance (§12.4).
const priorGuidance = "This was turned down or set aside before. If you proceed, say what changed since then and cite its key; " +
	"if nothing changed, follow the earlier reasoning."

func priorMatchOf(m *query.PriorMatch) gen.KnowledgePriorMatch {
	out := gen.KnowledgePriorMatch{
		Kind: m.Kind, ID: m.Key, Status: m.Status, Title: knowledge.Clean(m.Title),
		Similarity: min(max(m.Score, 0), 1), OriginalReasoning: knowledge.Clean(m.Reasoning),
		RevisitCondition: knowledge.Clean(m.RevisitWhen), TripwireHit: knowledge.Clean(m.Tripwire),
		MatchBasis: m.MatchBasis, Guidance: priorGuidance, Sources: []gen.KnowledgeSource{},
	}
	for _, src := range m.Sources {
		ks := gen.KnowledgeSource{Line: int64(src.Line), Commit: src.Commit}
		if knowledge.SafePath(src.Path) {
			ks.Path = src.Path
		}
		if !src.Date.IsZero() {
			ks.Date = src.Date.UTC()
		}
		out.Sources = append(out.Sources, ks)
	}
	return out
}

// refuted matches text against the repository's active human refutations (§10.19): it informs, never blocks.
func (s *submission) refuted(ctx context.Context, text string) []gen.KnowledgeRefutedMatch {
	snaps, err := ledger.NewSnapshots(s.l.db)
	if err != nil {
		return nil
	}
	snap, err := snaps.Snapshot(ctx, s.t.Repo.ID())
	if err != nil {
		s.call.Log.WarnContext(ctx, "proposals: refutation check failed", "err", err)
		return nil
	}
	rows := snap.Human().Rows().Refutations
	raw := make([]refutation.Refutation, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		raw = append(raw, refutation.Refutation{
			ID: r.ID, Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText,
			PatternKey: r.PatternKey, SubjectKey: r.SubjectKey, Reason: r.Reason, CorrectStatement: r.CorrectStatement,
			At: r.At, RevokedAt: r.RevokedAt,
		})
	}
	var out []gen.KnowledgeRefutedMatch
	for _, m := range refutation.MatchText(text, refutation.Active(raw, s.call.Runtime.Clock().Now().UnixMilli())) {
		out = append(out, gen.KnowledgeRefutedMatch{
			Statement: knowledge.Clean(m.Statement), Reason: knowledge.Clean(m.Reason),
			CorrectStatement: knowledge.Clean(m.Correct), At: msTime(m.At), By: "human", Match: m.Kind,
			Sentence: knowledge.Clean(m.Sentence), Guidance: refutation.Guidance,
		})
		if len(out) == query.MaxRefutedMatches {
			break
		}
	}
	return out
}

// instructionNames are the agent instruction files of APP_DESIGN 12.9 (by base name or path prefix).
var instructionNames = []string{"CLAUDE.md", "AGENTS.md", "GEMINI.md", ".cursorrules", "copilot-instructions.md"}

func isInstructionFile(p string) bool {
	return slices.Contains(instructionNames, path.Base(p)) || strings.HasPrefix(p, ".cursor/rules/")
}

// maxInbound bounds the links one preview reads.
const maxInbound = 1000

// inbound counts the documents that link to doc, and the instruction files among them.
func (s *submission) inbound(ctx context.Context, doc core.DocUID) gen.KnowledgeSupersedeEffect {
	out := gen.KnowledgeSupersedeEffect{InstructionFilesPointingToOld: []string{}}
	f, ok := kit.As[indexFiler](s.t.Repo)
	if !ok {
		return out
	}
	g, err := index.NewGraph(f.IndexFile().DB(), s.t.Repo.ID().String())
	if err != nil {
		return out
	}
	edges, _, err := g.Inbound(ctx, s.t.Snapshot.Key, engine.Node{Kind: engine.NodeDoc, ID: doc.String()}, store.Page{Limit: maxInbound})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.call.Log.WarnContext(ctx, "proposals: inbound links failed", "err", err)
		return out
	}
	seen := map[string]bool{}
	for i := range edges {
		src := edges[i].Edge.Src
		if src.Kind != engine.NodeDoc || seen[src.ID] || src.ID == doc.String() {
			continue
		}
		seen[src.ID] = true
		out.InboundLinksToOld++
		if uid, err := core.ParseDocUID(src.ID); err == nil {
			if at, err := kit.DocumentIn(ctx, s.t.Repo.Readers().Documents, s.t.Snapshot.Key, uid); err == nil && isInstructionFile(at.Path.String()) {
				out.InstructionFilesPointingToOld = append(out.InstructionFilesPointingToOld, at.Path.String())
			}
		}
	}
	return out
}

func msTime(v int64) time.Time { return time.UnixMilli(v).UTC() }
