package judge

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// annotateOp is documents.annotate: the action becomes the document's override (ledger doc_overrides). An override
// replaces the previous one as a whole, so the action is applied on top of the stored override.
func annotateOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsAnnotateParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	uid, err := parseDoc("doc_uid", p.DocUID)
	if err != nil {
		return nil, err
	}
	r, err := repoOfDoc(ctx, call, p.Meta.RepoID, uid)
	if err != nil {
		return nil, err
	}
	if err := inDefaultSnapshot(ctx, call, r, uid); err != nil {
		return nil, err
	}
	js, err := judgments(call)
	if err != nil {
		return nil, err
	}
	// The store replaces the override row as a whole and JudgmentTx cannot read it, so the read-modify-write is
	// serialised per document here (see decisions/mp-12-judgment-writes.md, decision 9).
	unlock := lockDoc(r.ID().String() + "/" + uid.String())
	defer unlock()
	cur, err := js.DocOverride(ctx, r.ID(), uid)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	next := cur // the zero override when there is none
	if err := applyAnnotation(ctx, call, r, uid, &p, &next); err != nil {
		return nil, err
	}
	var id store.JudgmentID
	err = js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		var err error
		id, err = tx.OverrideDoc(r.ID(), uid, &next)
		return err
	})
	if err != nil {
		return nil, storeError(err)
	}
	refresh(ctx, call, r)
	return result(id, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetDocument, TargetID: uid.String(), Effect: string(p.Action)}), nil
}

// applyAnnotation changes next as p.Action says; an action missing the value it needs is invalid_params.
func applyAnnotation(ctx context.Context, call *kit.Call, r kit.Repo, uid core.DocUID, p *gen.DocumentsAnnotateParams, next *store.DocOverride) error {
	need := func(field string) error {
		return fmt.Errorf("%w: %s: %s needs %s", gen.ErrInvalidParams, field, p.Action, field)
	}
	switch p.Action {
	case gen.AnnotateActionKeepClassification:
		if p.Intent == "" {
			return need("intent")
		}
		next.Intent = string(p.Intent)
	case gen.AnnotateActionMarkAuthority:
		if p.Authority == "" {
			return need("authority")
		}
		next.AuthorityPin = pinOf(p.Authority)
	case gen.AnnotateActionMarkSupersededBy:
		if p.SupersededBy == "" {
			return need("superseded_by")
		}
		succ, err := parseDoc("superseded_by", p.SupersededBy)
		if err != nil {
			return err
		}
		if succ == uid {
			return fmt.Errorf("%w: superseded_by: a document cannot supersede itself", gen.ErrInvalidParams)
		}
		if err := inDefaultSnapshot(ctx, call, r, succ); err != nil {
			return err
		}
		next.SupersededBy, next.AuthorityPin = succ, store.PinNotAuthoritative
	case gen.AnnotateActionArchiveCandidate:
		next.Lifecycle = string(gen.LifecycleArchived)
	case gen.AnnotateActionMarkLifecycle:
		if p.Lifecycle == "" {
			return need("lifecycle")
		}
		next.Lifecycle = string(p.Lifecycle)
	}
	if p.Reason != "" {
		next.Note = p.Reason
	}
	return nil
}

// pinOf maps the protocol's authority label to the ledger's pin (doc_overrides.authority_pin has four values).
// A label with no pin of its own is not a claim a person pins: current and unknown clear the pin (the computed
// authority applies again), proposal and superseded are not authoritative.
func pinOf(l gen.AuthorityLabel) store.AuthorityPin {
	switch l {
	case gen.AuthorityLabelSourceOfTruth:
		return store.PinSourceOfTruth
	case gen.AuthorityLabelWorkingNotes:
		return store.PinWorkingNotes
	case gen.AuthorityLabelHistorical:
		return store.PinHistorical
	case gen.AuthorityLabelProposal, gen.AuthorityLabelSuperseded:
		return store.PinNotAuthoritative
	default:
		return store.PinNone
	}
}

// docLocks serialises documents.annotate per document within this process; entries are reference counted so the
// map does not grow.
var docLocks = struct {
	mu sync.Mutex
	m  map[string]*docLock
}{m: map[string]*docLock{}}

type docLock struct {
	mu   sync.Mutex
	refs int
}

func lockDoc(key string) func() {
	docLocks.mu.Lock()
	l := docLocks.m[key]
	if l == nil {
		l = &docLock{}
		docLocks.m[key] = l
	}
	l.refs++
	docLocks.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		docLocks.mu.Lock()
		if l.refs--; l.refs == 0 {
			delete(docLocks.m, key)
		}
		docLocks.mu.Unlock()
	}
}
