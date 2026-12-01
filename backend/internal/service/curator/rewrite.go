package curator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// Document rewrites (design/ideas.ai-curator.md section 5, ac-10). When the fix is the document, not Plumb's
// reading of it, an agent drafts a rewrite and Plumb checks it before anyone sees it:
//
//  1. The Drafter (the on-device model, the person's agent over MCP or a hosted model: this package does not care
//     which) writes the new document.
//  2. The Checker derives the repository with that one file replaced, in an isolated copy (Plumb's incremental
//     overlay derive over the default snapshot), and lists the findings. The working tree is never touched.
//  3. Only a draft that clears the finding and adds none is offered, and it is offered the one way agents change
//     files: the propose_change route (knowledge.proposeChange), which queues a proposal a person reviews as a
//     diff and accepts or rejects (decision D12). A draft that misses goes back to the Drafter with what Plumb
//     found, up to MaxAttempts times; after that nothing is offered.
//
// Guardrails: the Rewriter's only output is a queued proposal. It holds no way to write a file, change settings,
// turn a check off or write the ledger. A draft that clears the problem by taking out much of the document is
// still offered, because only a person can say whether that is right, but it is flagged FlagRemoves and the
// proposal says so in plain words.

// Finding is one open finding, as the Checker reports it.
type Finding struct {
	ID string `json:"id"`
	// Rule and Subject say which problem this is (the rule id and the document or anchor it is about). A finding's
	// id may be rebuilt when the text around it changes, so two findings with the same rule and subject are the
	// same problem.
	Rule    string `json:"rule,omitempty"`
	Subject string `json:"subject,omitempty"`
	// Title is the finding in plain words ("The Weather summary says it updates hourly; the code says every 15
	// minutes.").
	Title string `json:"title"`
}

// key is what makes two findings the same problem: rule and subject when both are known, else the id.
func (f Finding) key() string {
	if f.Rule != "" && f.Subject != "" {
		return f.Rule + "\x00" + f.Subject
	}
	return f.ID
}

// Checker is Plumb checking a draft.
type Checker interface {
	// Findings lists the repository's open findings with path holding content, derived in an isolated copy (the
	// incremental overlay derive); content nil means the file as it is now. It never writes the working tree.
	Findings(ctx context.Context, repoID, path string, content []byte) ([]Finding, error)
}

// DraftRequest is what the Drafter is asked to fix.
type DraftRequest struct {
	Path    string
	Content []byte  // the document as it is now
	Finding Finding // the problem the rewrite must clear
	// Attempt counts from 1. From the second attempt on, Previous is the last draft and Feedback is what Plumb found
	// in it: the finding still there, and any new findings it caused.
	Attempt  int
	Previous []byte
	Feedback []Finding
}

// Draft is one rewrite of the whole document. Empty Content means the Drafter cannot fix it by rewriting.
type Draft struct {
	Content []byte
	// Rationale is one or two plain sentences for the person reviewing the proposal.
	Rationale string
	Provider  string
	Model     string
}

// Drafter writes a rewrite.
type Drafter interface {
	Draft(ctx context.Context, req DraftRequest) (Draft, error)
}

// Proposer is the propose_change route: knowledge.proposeChange as the service handler (gen.Handler) serves it,
// the same op the MCP tool propose_change calls. It queues a proposal; it writes nothing.
type Proposer interface {
	KnowledgeProposeChange(ctx context.Context, principal *gen.Principal, params *gen.KnowledgeProposeChangeParams) (*gen.KnowledgeProposeChangeResult, error)
}

// The generated knowledge handlers (the service's propose_change op) are a Proposer.
var _ Proposer = gen.KnowledgeHandlers[*gen.Principal](nil)

// RewriteRequest asks for one document rewrite.
type RewriteRequest struct {
	RepoID string
	// RepoPath is an absolute path inside the repository or worktree, so the proposal lands in the right one.
	RepoPath string
	// Path is the document, repository-relative.
	Path string
	// Content is the document as it is now, and BaseBlob its git blob id when known (the proposal is fitted
	// against it).
	Content  []byte
	BaseBlob string
	// Finding is the problem the document is wrong about.
	Finding   Finding
	SessionID string
}

// RewriteOutcome is what a rewrite came to.
type RewriteOutcome string

// The outcomes. Only Proposed offers anything to the person.
const (
	// Proposed: the draft clears the finding and adds none; it waits in the review queue.
	Proposed RewriteOutcome = "proposed"
	// NotFixed: no draft cleared the finding without adding another; nothing is offered.
	NotFixed RewriteOutcome = "not_fixed"
	// NoDraft: the Drafter could not rewrite the document to fix this.
	NoDraft RewriteOutcome = "no_draft"
	// AlreadyGone: Plumb no longer finds the problem; there is nothing to rewrite.
	AlreadyGone RewriteOutcome = "already_gone"
)

// RewriteResult is one rewrite.
type RewriteResult struct {
	Outcome    RewriteOutcome `json:"outcome"`
	ProposalID string         `json:"proposal_id,omitempty"`
	ReviewURL  string         `json:"review_url,omitempty"`
	Attempts   int            `json:"attempts"`
	// Remaining is set when the last draft left the finding in place; Added lists the findings it caused.
	Remaining []Finding `json:"remaining,omitempty"`
	Added     []Finding `json:"added,omitempty"`
	Flags     []string  `json:"flags,omitempty"`
	// Note says, in plain words, what happened and what the person can do.
	Note     string `json:"note"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

// DefaultMaxAttempts bounds the draft-and-check rounds of one rewrite.
const DefaultMaxAttempts = 3

// Rewriter drafts a rewrite, checks it with Plumb and proposes it.
type Rewriter struct {
	drafter  Drafter
	checker  Checker
	proposer Proposer
	// Principal is who the proposal comes from (the curator's agent principal).
	Principal   *gen.Principal
	MaxAttempts int
}

// NewRewriter returns a Rewriter that proposes as principal.
func NewRewriter(d Drafter, c Checker, p Proposer, principal *gen.Principal) *Rewriter {
	return &Rewriter{drafter: d, checker: c, proposer: p, Principal: principal, MaxAttempts: DefaultMaxAttempts}
}

// ErrNoRewriter is returned when a Rewriter lacks a part.
var ErrNoRewriter = errors.New("curator: the rewriter needs a drafter, a checker and the proposals route")

// Rewrite drafts and checks until a draft clears req.Finding without adding any, then proposes it. Nothing is
// written to the working tree: the proposal is the only output, and a person accepts it.
func (r *Rewriter) Rewrite(ctx context.Context, req RewriteRequest) (RewriteResult, error) {
	var res RewriteResult
	if r == nil || r.drafter == nil || r.checker == nil || r.proposer == nil {
		return res, ErrNoRewriter
	}
	before, err := r.checker.Findings(ctx, req.RepoID, req.Path, nil)
	if err != nil {
		return res, fmt.Errorf("curator: check %s as it is: %w", req.Path, err)
	}
	if !hasFinding(before, req.Finding) {
		res.Outcome = AlreadyGone
		res.Note = "Plumb no longer finds this problem, so there is nothing to rewrite."
		return res, nil
	}
	known := make(map[string]bool, len(before))
	for _, f := range before {
		known[f.key()] = true
	}
	tries := max(r.MaxAttempts, 1)
	dr := DraftRequest{Path: req.Path, Content: req.Content, Finding: req.Finding}
	for attempt := 1; attempt <= tries; attempt++ {
		dr.Attempt = attempt
		d, err := r.drafter.Draft(ctx, dr)
		if err != nil {
			return res, fmt.Errorf("curator: draft a rewrite of %s: %w", req.Path, err)
		}
		res.Attempts, res.Provider, res.Model = attempt, d.Provider, d.Model
		if len(d.Content) == 0 || bytes.Equal(d.Content, req.Content) {
			res.Outcome = NoDraft
			res.Note = "The AI could not find a way to fix this by rewriting the document. The problem stays as it is; you can fix the document yourself."
			return res, nil
		}
		after, err := r.checker.Findings(ctx, req.RepoID, req.Path, d.Content)
		if err != nil {
			return res, fmt.Errorf("curator: check the rewrite of %s: %w", req.Path, err)
		}
		var added []Finding
		for _, f := range after {
			if !known[f.key()] {
				added = append(added, f)
			}
		}
		stays := hasFinding(after, req.Finding)
		res.Remaining, res.Added = nil, added
		if stays {
			res.Remaining = []Finding{req.Finding}
		}
		if !stays && len(added) == 0 {
			return r.propose(ctx, req, d, res)
		}
		dr.Previous, dr.Feedback = d.Content, slices.Concat(res.Remaining, added)
	}
	res.Outcome = NotFixed
	switch {
	case len(res.Remaining) > 0 && len(res.Added) > 0:
		res.Note = "The AI's rewrites did not fix this problem and caused new ones, so none was offered. The document is unchanged."
	case len(res.Remaining) > 0:
		res.Note = "The AI's rewrites did not fix this problem, so none was offered. The document is unchanged."
	default:
		res.Note = "The AI's rewrites fixed this problem but caused new ones, so none was offered. The document is unchanged."
	}
	return res, nil
}

// propose queues the checked draft through the propose_change route.
func (r *Rewriter) propose(ctx context.Context, req RewriteRequest, d Draft, res RewriteResult) (RewriteResult, error) {
	why := strings.TrimSpace(d.Rationale)
	if why == "" {
		why = "The AI rewrote this document to fix a problem Plumb found."
	}
	checked := fmt.Sprintf("Plumb checked the rewrite: %q is gone and no new problems appear.", plainTitle(req.Finding))
	note := "Plumb checked this rewrite: the problem is gone and nothing new appears. Look at the changes and accept them if they are right."
	if removesMuch(req.Content, d.Content) {
		res.Flags = append(res.Flags, FlagRemoves)
		checked += " It takes out much of the document: check that nothing needed is lost."
		note = "This rewrite fixes the problem by taking out much of the document. Look at what it removes before you accept it."
	}
	key := rewriteKey(req, d.Content)
	p := &gen.KnowledgeProposeChangeParams{
		Path: req.Path, BaseBlob: req.BaseBlob, NewContent: string(d.Content), Rationale: why + " " + checked,
		SessionID: req.SessionID, IdempotencyKey: key, RepoPath: req.RepoPath,
		Meta: gen.WriteMeta{RepoID: req.RepoID, IdempotencyKey: key},
	}
	out, err := r.proposer.KnowledgeProposeChange(ctx, r.Principal, p)
	if err != nil {
		return res, fmt.Errorf("curator: propose the rewrite of %s: %w", req.Path, err)
	}
	res.Outcome, res.ProposalID, res.ReviewURL, res.Note = Proposed, out.ProposalID, out.ReviewURL, note
	return res, nil
}

func hasFinding(list []Finding, f Finding) bool {
	k := f.key()
	return slices.ContainsFunc(list, func(g Finding) bool { return g.key() == k || (f.ID != "" && g.ID == f.ID) })
}

func plainTitle(f Finding) string {
	if f.Title != "" {
		return f.Title
	}
	return "the problem Plumb found"
}

// removesMuch says whether the rewrite keeps less than half of the document's non-blank lines.
func removesMuch(old, rewrite []byte) bool {
	count := func(b []byte) int {
		n := 0
		for l := range strings.SplitSeq(string(b), "\n") {
			if strings.TrimSpace(l) != "" {
				n++
			}
		}
		return n
	}
	o := count(old)
	return o > 0 && count(rewrite)*2 < o
}

// rewriteKey makes a repeat of the same rewrite return the first proposal instead of queuing another.
func rewriteKey(req RewriteRequest, content []byte) string {
	h := sha256.New()
	for _, s := range []string{req.RepoID, req.Path, req.Finding.key(), string(content)} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return "curator-rewrite-" + hex.EncodeToString(h.Sum(nil))[:32]
}
