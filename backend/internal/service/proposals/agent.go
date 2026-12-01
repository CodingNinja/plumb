package proposals

import (
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
)

// queued is the status every agent write answers with: nothing changed, a person reviews it (APP_DESIGN 12.2.2).
const queued = "queued_for_review"

// Rate limits of APP_DESIGN 12.2 (Settings › Agents & API).
const (
	maxPerSession = 50
	maxPerRepoDay = 200
	maxPayload    = 200 << 10
)

func proposeChangeOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeProposeChangeParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if (p.Patch == "") == (p.NewContent == "") {
		return nil, fmt.Errorf("%w: give exactly one of patch or new_content", gen.ErrInvalidParams)
	}
	var hs []hunk
	if p.Patch != "" {
		var err error
		if hs, err = parsePatch(p.Patch); err != nil {
			return nil, fmt.Errorf("%w: patch: %w", gen.ErrInvalidParams, err)
		}
	}
	s, err := begin(ctx, call, p.RepoPath, p.SessionID, len(p.Patch)+len(p.NewContent)+len(p.Rationale))
	if err != nil {
		return nil, err
	}
	rel, err := relPath(s.t.WorktreeRoot, p.Path)
	if err != nil {
		return nil, err
	}
	abs, err := fileAt(s.t.WorktreeRoot, rel)
	if err != nil {
		return nil, err
	}
	cur, exists, err := readCurrent(abs)
	if err != nil {
		return nil, err
	}
	base := p.BaseBlob
	if base == "" && exists {
		base = blobID(cur, "")
	}
	pl := payload{
		Title: "Change to " + rel, Rationale: p.Rationale, Worktree: s.t.WorktreeRoot,
		Patch: p.Patch, RelatedPaths: p.RelatedPaths, RelatedCommits: p.RelatedCommits,
	}
	if p.NewContent != "" {
		pl.NewContent = &p.NewContent
	}
	r := s.newRow(gen.ProposalKindChange, &pl, p.SessionID, p.IdempotencyKey)
	r.TargetPath, r.BaseBlob = rel, base
	if doc, ok := s.docAt(ctx, rel); ok {
		r.TargetDoc = doc.String()
		r.AuthorityWarnings = s.authorityWarnings(ctx, doc, rel)
	}
	r.PriorMatches = s.priorWithRejected(ctx, r.RepoID, "", p.Rationale, append([]string{rel}, p.RelatedPaths...))
	pl.RefutedMatches = s.refuted(ctx, p.Rationale)
	f := evaluate(r, hs, cur, exists)
	stored, dup, err := s.l.insert(ctx, r, s.actorID)
	if err != nil {
		return nil, err
	}
	if dup {
		f = fitOf(stored)
	}
	return &gen.KnowledgeProposeChangeResult{
		Index: knowledge.Envelope(&s.t), Trust: gen.TrustNotice, ProposalID: stored.ID, Status: queued,
		ReviewURL: reviewURL(stored.ID), AppliesCleanly: f.applies, AuthorityWarnings: nonNil(stored.AuthorityWarnings),
		PriorMatches: nonNil(stored.PriorMatches), RefutedMatches: nonNil(stored.Payload.RefutedMatches),
		Duplicate: dup, Meta: s.meta,
	}, nil
}

func registerDecisionOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeRegisterDecisionParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	size := len(p.Title) + len(p.Statement) + len(p.Rationale) + len(p.Question)
	for _, o := range p.Options {
		size += len(o.Option) + len(o.Reason)
	}
	s, err := begin(ctx, call, p.RepoPath, p.SessionID, size)
	if err != nil {
		return nil, err
	}
	var body strings.Builder
	body.WriteString(p.Statement)
	if p.Question != "" {
		fmt.Fprintf(&body, "\n\nQuestion: %s", p.Question)
	}
	for _, o := range p.Options {
		fmt.Fprintf(&body, "\n• %s: %s", o.Option, o.Outcome)
		if o.Reason != "" {
			fmt.Fprintf(&body, ", %s", o.Reason)
		}
	}
	for _, a := range p.Assumptions {
		fmt.Fprintf(&body, "\nAssumes: %s", a)
	}
	body.WriteString(evidenceText(p.Evidence))
	pl := payload{
		Title: p.Title, Rationale: p.Rationale, Body: body.String(), Worktree: s.t.WorktreeRoot,
		RelatedPaths: p.RelatedPaths, DecisionStatus: string(p.Status), Supersedes: p.Supersedes,
		Options: storedOptions(p.Options),
	}
	r := s.newRow(gen.ProposalKindDecision, &pl, p.SessionID, p.IdempotencyKey)
	pl.DecisionKey = "agent-" + shortID(r.ID)
	text := strings.Join([]string{p.Title, p.Statement, p.Rationale}, ". ")
	r.PriorMatches = s.priorWithRejected(ctx, r.RepoID, p.Title, text, p.RelatedPaths)
	pl.RefutedMatches = s.refuted(ctx, text)
	dups, err := s.l.pendingTitles(ctx, r.RepoID, gen.ProposalKindDecision, p.Title)
	if err != nil {
		return nil, err
	}
	stored, dup, err := s.l.insert(ctx, r, s.actorID)
	if err != nil {
		return nil, err
	}
	return &gen.KnowledgeRegisterDecisionResult{
		Index: knowledge.Envelope(&s.t), Trust: gen.TrustNotice, ProposalID: stored.ID,
		DecisionKey: stored.Payload.DecisionKey, Status: queued, Basis: "attested",
		PriorMatches: nonNil(stored.PriorMatches), RefutedMatches: nonNil(stored.Payload.RefutedMatches),
		Duplicates: dups, Duplicate: dup, Meta: s.meta,
	}, nil
}

// evidenceText writes the evidence an agent gave as plain lines under the decision, so the person reviewing it
// sees the file, line, commit and quote next to it. Evidence is capped so one call cannot flood the review.
func evidenceText(ev []gen.KnowledgeEvidenceInput) string {
	var b strings.Builder
	for i, e := range ev {
		if i == 20 {
			fmt.Fprintf(&b, "\nEvidence: %d more not shown", len(ev)-i)
			break
		}
		b.WriteString("\nEvidence: " + e.Path)
		if e.Line > 0 {
			fmt.Fprintf(&b, ", line %d", e.Line)
		}
		if e.Commit != "" {
			b.WriteString(", commit " + e.Commit[:min(len(e.Commit), 12)])
		}
		if e.Quote != "" {
			q := e.Quote
			if len(q) > 300 {
				q = q[:300] + "…"
			}
			fmt.Fprintf(&b, ": “%s”", q)
		}
	}
	return b.String()
}

func supersedeOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeSupersedeParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	s, err := begin(ctx, call, p.RepoPath, p.SessionID, len(p.Reason))
	if err != nil {
		return nil, err
	}
	oldDoc, oldPath, err := s.findDoc(ctx, "old", p.Old)
	if err != nil {
		return nil, err
	}
	newDoc, newPath, err := s.findDoc(ctx, "new", p.New)
	if err != nil {
		return nil, err
	}
	if oldDoc == newDoc {
		return nil, fmt.Errorf("%w: new: a document cannot replace itself", gen.ErrInvalidParams)
	}
	pl := payload{
		Title: fmt.Sprintf("%s replaces %s", newPath, oldPath), Rationale: p.Reason,
		Body:     fmt.Sprintf("%s would be marked as replaced by %s. Nothing in the repository changes.", oldPath, newPath),
		Worktree: s.t.WorktreeRoot, OldDoc: oldDoc.String(), NewDoc: newDoc.String(), OldPath: oldPath, NewPath: newPath,
	}
	r := s.newRow(gen.ProposalKindSupersede, &pl, p.SessionID, "")
	r.TargetDoc, r.TargetPath = oldDoc.String(), oldPath
	pl.RefutedMatches = s.refuted(ctx, p.Reason)
	effect := s.inbound(ctx, oldDoc)
	stored, _, err := s.l.insert(ctx, r, s.actorID)
	if err != nil {
		return nil, err
	}
	return &gen.KnowledgeSupersedeResult{
		Index: knowledge.Envelope(&s.t), Trust: gen.TrustNotice,
		SubmissionID: stored.ID, Status: queued, EffectPreview: effect, Meta: s.meta,
	}, nil
}

func reportSessionOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeReportSessionParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	size := len(p.Summary) + len(p.NoDocChangeReason)
	for _, u := range p.Unverified {
		size += len(u.Text) + len(u.Reason)
	}
	s, err := begin(ctx, call, p.RepoPath, p.SessionID, size)
	if err != nil {
		return nil, err
	}
	var body strings.Builder
	body.WriteString(p.Summary)
	if len(p.DocsTouched) > 0 {
		fmt.Fprintf(&body, "\n\nDocuments changed: %s", strings.Join(p.DocsTouched, ", "))
	}
	if p.NoDocChangeReason != "" {
		fmt.Fprintf(&body, "\n\nNo document changed because: %s", p.NoDocChangeReason)
	}
	for _, u := range p.Unverified {
		fmt.Fprintf(&body, "\nNot checked: %s", u.Text)
		if u.Doc != "" {
			fmt.Fprintf(&body, " (%s)", u.Doc)
		}
		if u.Reason != "" {
			fmt.Fprintf(&body, ", %s", u.Reason)
		}
	}
	pl := payload{
		Title: firstLine(p.Summary, "Session report"), Body: body.String(), Worktree: s.t.WorktreeRoot,
		RelatedPaths: p.DocsTouched, Unverified: p.Unverified,
	}
	r := s.newRow(gen.ProposalKindSessionReport, &pl, p.SessionID, "")
	pl.RefutedMatches = s.refuted(ctx, p.Summary)
	stored, _, err := s.l.insert(ctx, r, s.actorID)
	if err != nil {
		return nil, err
	}
	return &gen.KnowledgeReportSessionResult{
		Index: knowledge.Envelope(&s.t), Trust: gen.TrustNotice, Ack: true,
		ProposalID: stored.ID, RefutedMatches: nonNil(stored.Payload.RefutedMatches),
		Gate: reportGate(ctx, s, p.SessionID, p.NoDocChangeReason),
		Meta: s.meta,
	}, nil
}

func reviewURL(id string) string { return "plumb://proposal/" + id }

// shortID is the last 12 hex digits of a UUIDv7 (its random part), enough to tell keys apart in one repository.
func shortID(id string) string {
	h := strings.ReplaceAll(id, "-", "")
	if len(h) < 12 {
		return h
	}
	return h[len(h)-12:]
}

// firstLine is the first line of text clipped to 80 characters, or fallback when text is blank.
func firstLine(text, fallback string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if line == "" {
		return fallback
	}
	return clip(line, 80)
}
