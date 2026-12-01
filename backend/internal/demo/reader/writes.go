package reader

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// eventLag is how long after a write's result its events go out. The events of a write follow its result on the
// wire, in the same order every time: a client applies the answer, then the events that carry the new state. The
// events wait in one queue, so those of two writes in the same instant keep the order of the writes, and each
// carries the state as the write left it.
const eventLag = 20 * time.Millisecond

type queued struct {
	topic gen.Topic
	uid   string
	kind  gen.EventKind
	data  gen.EventData
}

// queue sends an event to documents.detail subscribers of uid after eventLag. The area's lock is held.
func (a *Area) queue(uid string, kind gen.EventKind, data gen.EventData) {
	a.queueTo(gen.TopicDocumentsDetail, uid, kind, data)
}

// queueTo is queue for any topic and subscription key.
func (a *Area) queueTo(topic gen.Topic, key string, kind gen.EventKind, data gen.EventData) {
	a.outbox = append(a.outbox, queued{topic, key, kind, data})
	if !a.flushing {
		a.flushing = true
		time.AfterFunc(eventLag, a.flush)
	}
}

func (a *Area) flush() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, q := range a.outbox {
		a.h.Bus().Publish(q.topic, q.uid, q.kind, q.data)
	}
	a.outbox, a.flushing = nil, false
}

// queueDetail queues document.updated.v1 with the document's detail as it is now.
func (a *Area) queueDetail(d *world.Doc) {
	if det, err := a.detail(d); err == nil {
		a.queue(d.ID, gen.EventKindDocumentUpdatedV1, det)
		a.queueListed(d)
	}
}

// queueListed queues document.listed.v1 (upsert) with the document's row as it is now, so documents.list
// subscribers of the repository follow the edit.
func (a *Area) queueListed(d *world.Doc) {
	row := a.documentRow(d)
	a.queueTo(gen.TopicDocumentsList, d.RepoID, gen.EventKindDocumentListedV1, &row)
}

// queueOverlays queues document.overlays_changed.v1.
func (a *Area) queueOverlays(d *world.Doc) {
	a.queue(d.ID, gen.EventKindDocumentOverlaysChangedV1, &gen.DocumentOverlaysChanged{DocUID: d.ID, ContentOid: a.oidOrEmpty(d)})
}

func (a *Area) queueAll(uids []string) {
	for _, uid := range uids {
		if d, ok := a.w.Doc(uid); ok {
			a.queueDetail(d)
		}
	}
}

// DocumentsVerify implements gen.ReaderHandlers: lock the chosen dependencies, stamp the seal, reset the pins.
func (a *Area) DocumentsVerify(_ context.Context, _ *gen.Principal, p *gen.DocumentsVerifyParams) (*gen.VerifyResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, ok := a.w.Doc(p.DocUID)
	if !ok {
		return nil, notFound("doc", p.DocUID)
	}
	repo, err := a.live(d)
	if err != nil {
		return nil, err
	}
	if p.Commit != repo.HeadCommit {
		return nil, appErr(gen.PlumbCodeConflict, "error.verify.head_moved", "the repository moved on: open the Verify sheet again",
			map[string]string{"head_commit": repo.HeadCommit})
	}
	deps, _ := a.dependencies(d)
	var entries []gen.LockEntry
	for _, id := range p.DependencyIds {
		i := slices.IndexFunc(deps, func(x gen.VerifyDependency) bool { return x.DependencyID == id })
		if i < 0 {
			return nil, invalid("dependency " + id + " is not one the Verify sheet offers")
		}
		entries = append(entries, entryOf(&deps[i]))
	}
	text, _ := a.textOf(d)
	before := map[string]gen.ClaimStatus{}
	for _, c := range a.claimsOf(d.ID) {
		before[c.ID] = a.claimStatus(c)
	}
	st := a.doc(d.ID)
	prev := *st
	st.lock = &lockState{commit: p.Commit, at: a.h.Clock().Now(), by: youActor(), note: p.Note, entries: nonNil(entries), text: text, byUser: true}
	st.pinsReset = true
	applied := []gen.AppliedJudgment{{TargetKind: gen.JudgmentTargetVerification, TargetID: d.ID, Effect: "verified_current"}}
	for _, c := range a.claimsOf(d.ID) {
		if after := a.claimStatus(c); after != before[c.ID] {
			applied = append(applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetClaim, TargetID: c.ID, Effect: "pin_reset"})
		}
	}
	j := a.h.Judgments().Record("verification", []string{d.ID}, func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		*a.doc(d.ID) = prev
		a.queueDetail(d)
		a.queueOverlays(d)
		return nil
	})
	a.queueDetail(d)
	a.queueOverlays(d)
	return &gen.VerifyResult{JudgmentID: j.ID, Applied: applied, Lockfile: *a.lockfile(st.lock), Validity: a.validity(d)}, nil
}

// RefutationsRecord implements gen.ReaderHandlers: the claim's marker becomes refuted.
func (a *Area) RefutationsRecord(_ context.Context, _ *gen.Principal, p *gen.RefutationsRecordParams) (*gen.JudgmentResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	repo, ok := a.w.Repo(p.RepoID)
	if !ok {
		return nil, notFound("repo", p.RepoID)
	}
	if repo.Access == world.AccessLost {
		return nil, repoMissing(repo)
	}
	var claim *world.Claim
	if p.ClaimID != "" {
		if claim, ok = a.w.Claim(p.ClaimID); !ok {
			return nil, notFound("claim", p.ClaimID)
		}
		if claim.RepoID != p.RepoID {
			return nil, invalid("claim " + p.ClaimID + " is not in repository " + p.RepoID)
		}
	} else {
		for i := range a.w.Claims {
			c := &a.w.Claims[i]
			if c.RepoID == p.RepoID && c.Subject == p.Subject && c.Object == p.Object {
				claim = c
				break
			}
		}
	}
	target := "ref_" + hashOf(p.RepoID, p.Subject, p.Predicate, p.Object)[:10]
	subjects := []string{target}
	var doc *world.Doc
	if claim != nil {
		if a.claimStatus(claim) == gen.ClaimStatusRefuted {
			return nil, appErr(gen.PlumbCodeConflict, "error.refutation.exists", "this claim is already refuted", map[string]string{"claim_id": claim.ID})
		}
		target, subjects = claim.ID, []string{claim.ID}
		doc, _ = a.w.Doc(claim.DocID)
		a.claims[claim.ID] = &claimState{refutation: &refutation{reason: p.Reason, correct: p.CorrectStatement, by: youActor(), at: a.h.Clock().Now()}}
	}
	j := a.h.Judgments().Record("refutation", subjects, func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if claim != nil {
			delete(a.claims, claim.ID)
			a.queueOverlays(doc)
		}
		return nil
	})
	if doc != nil {
		a.queueOverlays(doc)
	}
	return &gen.JudgmentResult{JudgmentID: j.ID, Applied: []gen.AppliedJudgment{{TargetKind: gen.JudgmentTargetRefutation, TargetID: target, Effect: "refuted"}}}, nil
}

// markChanged records that path changed in repoID in a new demo commit and diverges every lockfile entry on it. It
// returns the commit and the uids of the docs that locked the file; the caller publishes their document.updated.v1.
func (a *Area) markChanged(repoID, path string) (string, []string) {
	a.changes++
	commit := blobOID([]byte(fmt.Sprintf("demo-change %s %s %d", repoID, path, a.changes)))
	a.changed[repoID+"\x00"+path] = commit
	affected := []string{}
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID != repoID {
			continue
		}
		l := a.lockOf(d)
		if l == nil {
			continue
		}
		hit := false
		for j := range l.entries {
			if l.entries[j].Path == path {
				l.entries[j].Diverged, l.entries[j].CurrentHash, hit = true, hashOf(path, "changed", commit), true
			}
		}
		if hit {
			affected = append(affected, d.ID)
		}
	}
	slices.Sort(affected)
	return commit, affected
}

func (a *Area) changeFile(p *gen.DemoChangeFileParams) (*gen.DemoChangeResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	repo, ok := a.w.Repo(p.RepoID)
	if !ok {
		return nil, notFound("repo", p.RepoID)
	}
	if repo.Access == world.AccessLost {
		return nil, repoMissing(repo)
	}
	path := strings.TrimPrefix(strings.TrimSpace(p.Path), "./")
	if path == "" || !a.resolverOf(repo.ID).Has(path) {
		return nil, notFound("file", p.Path)
	}
	commit, affected := a.markChanged(repo.ID, path)
	a.queueAll(affected)
	return &gen.DemoChangeResult{Commit: commit, Affected: affected}, nil
}

// agentEdit is the timer's first act: an agent rewrites the note at the end of the telltale document.
func (a *Area) agentEdit() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.edits++
	a.h.Bus().Publish(gen.TopicDocumentsDetail, a.telltale.ID, gen.EventKindDocumentContentChangedV1,
		&gen.DocumentContentChanged{DocUID: a.telltale.ID, ContentOid: a.oidOrEmpty(a.telltale)})
	row := a.documentRow(a.telltale)
	a.h.Bus().Publish(gen.TopicDocumentsList, a.telltale.RepoID, gen.EventKindDocumentListedV1, &row)
}

// driftNext is the timer's second act: a file a verified document locked changes, and the document drifts.
func (a *Area) driftNext() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		l := a.lockOf(d)
		if l == nil || a.validity(d).State != gen.ValidityStateVerifiedCurrent {
			continue
		}
		for j := range l.entries {
			if e := &l.entries[j]; e.Path != "" && !e.Diverged {
				_, affected := a.markChanged(d.RepoID, e.Path)
				a.queueAll(affected)
				return
			}
		}
	}
}
