package scores

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// verifyMu serialises the check-then-record of documents.verify, so a repeated request with the same idempotency
// outcome records one verification.
var verifyMu sync.Mutex

// L2Refresher is implemented by a repository whose L2 output can be refreshed after a judgment (the daemon's
// RepoRuntime.RefreshL2). A repository without it is skipped.
type L2Refresher interface {
	RefreshL2(ctx context.Context) (jobID string, err error)
}

func ledgerJudgments(rt kit.Runtime) (store.JudgmentStore, error) {
	js, ok := kit.As[store.JudgmentStore](rt.Ledger())
	if !ok {
		return nil, errors.New("scores: the runtime's ledger is not a JudgmentStore")
	}
	return js, nil
}

// lastVerification is the document's newest whole-document verification by a human (an agent's attestation is
// not a verification of the seal).
func lastVerification(ctx context.Context, js store.JudgmentStore, id repo.RepoID, uid core.DocUID) (store.Verification, bool, error) {
	for page := (store.Page{}).Normalize(); ; {
		vs, next, err := js.Verifications(ctx, id, uid, page)
		if err != nil {
			return store.Verification{}, false, err
		}
		for i := range vs {
			if vs[i].Basis == store.BasisJudged && vs[i].ClaimKey == "" && vs[i].SectionAnchor == "" {
				return vs[i], true, nil
			}
		}
		if next == "" {
			return store.Verification{}, false, nil
		}
		page.Cursor = next
	}
}

// snapshotFiles maps the repository paths of snap to their content ids (zero ids are left out).
func snapshotFiles(ctx context.Context, r kit.Repo, snap *store.Snapshot) (map[string]core.ContentOID, error) {
	out := map[string]core.ContentOID{}
	if ov := r.Readers().Overlays; ov != nil {
		// The files the copy shows: a checked-out copy stores only what differs from the default branch.
		for f, err := range ov.EffectiveFiles(ctx, snap.Key) {
			if err != nil {
				return nil, err
			}
			if !f.Content.IsZero() {
				out[f.Path.String()] = f.Content
			}
		}
		return out, nil
	}
	for page := (store.Page{}).Normalize(); ; {
		fs, next, err := r.Readers().Index.SnapshotFiles(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		for i := range fs {
			if !fs[i].Content.IsZero() {
				out[fs[i].Path.String()] = fs[i].Content
			}
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// headCommit is the commit the scope shows: the snapshot's tip, else the working tree.
func headCommit(snap *store.Snapshot) string {
	if !snap.Tip.IsZero() {
		return snap.Tip.String()
	}
	return "worktree"
}

func depID(kind gen.DependencyKind, key string) string { return string(kind) + ":" + key }

// target is the document a verification request is about.
type target struct {
	r       kit.Repo
	snap    store.Snapshot
	uid     core.DocUID
	path    core.RepoPath
	content core.ContentOID
}

func locate(ctx context.Context, r kit.Repo, snap store.Snapshot, uid core.DocUID) (*target, error) { //nolint:gocritic // hugeParam: kept with the scope
	ref, err := docRef(ctx, r, uid, &snap)
	if err != nil {
		return nil, err
	}
	path, err := core.ParseRepoPath(ref.Path)
	if err != nil {
		return nil, err
	}
	rec, err := r.Readers().Documents.DocumentAt(ctx, snap.Key, path)
	if err != nil {
		return nil, err
	}
	return &target{r: r, snap: snap, uid: uid, path: path, content: rec.Content}, nil
}

// proposalOf is the Verify sheet: the document's L1 relationship targets at the head commit that a verification
// can lock (files and symbols; the protocol has no document dependency), strongest tier first by path.
func (t *target) proposalOf(ctx context.Context, files map[string]core.ContentOID) (gen.VerifyProposal, error) {
	p := gen.VerifyProposal{HeadCommit: headCommit(&t.snap), Dependencies: []gen.VerifyDependency{}, Warnings: []gen.VerifyWarning{}}
	if g, ok := graphStoreOf(t.r); ok {
		deps := map[string]*gen.VerifyDependency{}
		self := engine.Node{Kind: engine.NodeDoc, ID: t.uid.String()}
		for page := (store.Page{}).Normalize(); ; {
			recs, next, err := g.Outbound(ctx, t.snap.Key, self, page)
			if err != nil {
				return p, err
			}
			for i := range recs {
				addDependency(deps, &recs[i], files)
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
		for _, d := range deps {
			p.Dependencies = append(p.Dependencies, *d)
		}
		slices.SortFunc(p.Dependencies, func(a, b gen.VerifyDependency) int { return strings.Compare(a.DependencyID, b.DependencyID) })
	}
	if t.snap.IncludesUncommitted {
		p.Warnings = append(p.Warnings, gen.VerifyWarning{
			Kind: gen.VerifyWarningKindUncommittedChanges, MessageKey: "verify.warning.uncommitted_changes",
			Text: "The working tree has uncommitted changes: verifying against HEAD.", Paths: []string{t.path.String()},
		})
	}
	if !t.snap.Default {
		p.Warnings = append(p.Warnings, gen.VerifyWarning{
			Kind: gen.VerifyWarningKindNotDefaultBranch, MessageKey: "verify.warning.not_default_branch",
			Text: "This is not the default branch.", Paths: []string{},
		})
	}
	for i := range p.Dependencies {
		if d := &p.Dependencies[i]; d.Kind == gen.DependencyKindFile && d.Hash == "" {
			p.Warnings = append(p.Warnings, gen.VerifyWarning{
				Kind: gen.VerifyWarningKindMissingDependency, MessageKey: "verify.warning.missing_dependency",
				Text: d.Path + " is not in this snapshot.", Paths: []string{d.Path},
			})
		}
	}
	return p, nil
}

// addDependency adds the target of an L1 edge to deps, keeping the strongest tier when two edges name one target.
func addDependency(deps map[string]*gen.VerifyDependency, e *store.EdgeRecord, files map[string]core.ContentOID) {
	if e.Layer != engine.L1 {
		return
	}
	var d gen.VerifyDependency
	switch e.Edge.Dst.Kind {
	case engine.NodeFile:
		d = gen.VerifyDependency{Kind: gen.DependencyKindFile, Label: e.Edge.Dst.ID, Path: e.Edge.Dst.ID}
		if oid, ok := files[e.Edge.Dst.ID]; ok {
			d.Hash = oid.String()
		}
	case engine.NodeSymbol:
		d = gen.VerifyDependency{Kind: gen.DependencyKindSymbol, Label: e.Edge.Dst.ID, Symbol: e.Edge.Dst.ID}
	default:
		return
	}
	d.DependencyID = depID(d.Kind, e.Edge.Dst.ID)
	d.Tier = gen.RelationshipTier(e.Edge.Tier.String())
	d.DefaultChecked = e.Edge.Tier == engine.Direct && (d.Kind == gen.DependencyKindSymbol || d.Hash != "")
	d.Optional = e.Edge.Tier != engine.Direct
	if old, ok := deps[d.DependencyID]; ok && old.DefaultChecked {
		return
	}
	deps[d.DependencyID] = &d
}

// lockfileOf is the lockfile of v read against the files of the snapshot now, with the number of entries that
// diverged: a locked file whose content changed or is gone.
func lockfileOf(v *store.Verification, files map[string]core.ContentOID) (gen.Lockfile, int64) {
	lf := gen.Lockfile{Commit: v.CommitOID, VerifiedAt: v.At.UTC(), By: actorInfo(&v.Actor, v.Basis), Note: v.Note, Entries: []gen.LockEntry{}}
	var diverged int64
	for i := range v.Deps {
		d := &v.Deps[i]
		e := gen.LockEntry{
			Kind: gen.DependencyKind(d.Kind), Path: d.Path, Symbol: d.SymbolKey, Literal: d.Literal, Hash: d.ContentOID,
			SignatureHash: d.SymbolSignatureHash, BodyHash: d.SymbolBodyHash, Tier: gen.RelationshipTier(d.Tier),
		}
		key := d.Path
		if e.Kind == gen.DependencyKindSymbol {
			key = d.SymbolKey
		}
		e.DependencyID, e.Label = depID(e.Kind, key), key
		if e.Kind == gen.DependencyKindFile {
			cur := files[d.Path]
			e.CurrentHash = ""
			if !cur.IsZero() {
				e.CurrentHash = cur.String()
			}
			e.Diverged = e.CurrentHash != d.ContentOID
		}
		if e.Diverged {
			diverged++
		}
		lf.Entries = append(lf.Entries, e)
	}
	return lf, diverged
}

func actorInfo(a *actor.Actor, basis store.Basis) gen.ActorInfo {
	kind := gen.ActorKindHuman
	if basis != store.BasisJudged {
		kind = gen.ActorKindAgent
	}
	return gen.ActorInfo{Kind: kind, Name: string(a.Subject)}
}

// validityFrom is the seal a verification gives: verified and current while no locked dependency diverged.
func validityFrom(v *store.Verification, diverged int64) gen.ValidityInfo {
	info := gen.ValidityInfo{
		State: gen.ValidityStateVerifiedCurrent, Basis: gen.BasisJudged, Diverged: diverged,
		Verified: &gen.VerificationStamp{Commit: v.CommitOID, VerifiedAt: v.At.UTC(), By: actorInfo(&v.Actor, v.Basis)},
	}
	if diverged > 0 {
		info.State = gen.ValidityStateDrifted
		info.Reason = fmt.Sprintf("%d locked %s changed since it was verified", diverged, plural(diverged))
	}
	return info
}

func plural(n int64) string {
	if n == 1 {
		return "dependency"
	}
	return "dependencies"
}

// verificationOf reads what documents.verification and documents.verify return.
func (t *target) verificationOf(ctx context.Context, js store.JudgmentStore) (*gen.VerificationInfo, error) {
	files, err := snapshotFiles(ctx, t.r, &t.snap)
	if err != nil {
		return nil, err
	}
	prop, err := t.proposalOf(ctx, files)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, t.r, &t.snap)
	if err != nil {
		return nil, err
	}
	res := &gen.VerificationInfo{DocUID: t.uid.String(), Proposal: prop, Validity: gen.ValidityInfo{State: gen.ValidityStateUnknown, Basis: gen.BasisUnknown}, Meta: meta}
	v, ok, err := lastVerification(ctx, js, t.r.ID(), t.uid)
	if err != nil || !ok {
		return res, err
	}
	lf, diverged := lockfileOf(&v, files)
	res.Lockfile, res.Validity = &lf, validityFrom(&v, diverged)
	return res, nil
}

// targetOf resolves the scope and the document of a read.
func targetOf(ctx context.Context, call *kit.Call, scope gen.Scope, docUID string) (*target, error) {
	uid, err := core.ParseDocUID(docUID)
	if err != nil {
		return nil, fmt.Errorf("%w: doc_uid: %w", gen.ErrInvalidParams, err)
	}
	r, snap, err := call.Scope(ctx, scope)
	if err != nil {
		return nil, err
	}
	return locate(ctx, r, snap, uid)
}

// verificationOp is documents.verification: the last human verification as a lockfile with the entries that
// diverged, and the proposal for the next one.
func verificationOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsVerificationParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	t, err := targetOf(ctx, call, p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	js, err := ledgerJudgments(call.Runtime)
	if err != nil {
		return nil, err
	}
	return t.verificationOf(ctx, js)
}

// verifyOp is documents.verify: a human locks the chosen dependencies of the Verify sheet and stamps the seal.
// Verifying again with the same document content, commit, dependencies and note changes nothing.
func verifyOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsVerifyParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if call.Principal == nil || call.Principal.Kind != gen.PrincipalKindUser {
		return nil, fmt.Errorf("%w: only a user verifies a document", dispatch.ErrForbidden)
	}
	who := actor.Actor{Org: actor.OrgID(call.Principal.OrgID), Subject: actor.SubjectID(call.Principal.SubjectID), Kind: actor.Human}
	uid, err := core.ParseDocUID(p.DocUID)
	if err != nil {
		return nil, fmt.Errorf("%w: doc_uid: %w", gen.ErrInvalidParams, err)
	}
	r, err := repoOfDoc(ctx, call, p.Meta.RepoID, uid)
	if err != nil {
		return nil, err
	}
	_, snap, err := call.Scope(ctx, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	t, err := locate(ctx, r, snap, uid)
	if err != nil {
		return nil, err
	}
	js, err := ledgerJudgments(call.Runtime)
	if err != nil {
		return nil, err
	}
	files, err := snapshotFiles(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	prop, err := t.proposalOf(ctx, files)
	if err != nil {
		return nil, err
	}
	if p.Commit != prop.HeadCommit {
		return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.verify.head_moved",
			"the repository moved on: open the Verify sheet again", false, map[string]string{"head": prop.HeadCommit})
	}
	deps, err := chosen(prop.Dependencies, p.DependencyIds)
	if err != nil {
		return nil, err
	}
	w := &store.VerificationWrite{
		Doc: uid, CommitOID: p.Commit, DocContentOID: t.content.String(), WorktreeDirty: snap.IncludesUncommitted,
		Deps: deps, Note: p.Note,
	}
	verifyMu.Lock()
	defer verifyMu.Unlock()
	last, have, err := lastVerification(ctx, js, r.ID(), uid)
	if err != nil {
		return nil, err
	}
	id := last.ID
	if !have || !sameVerification(&last, w) {
		if err := js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
			var err error
			id, err = tx.RecordVerification(r.ID(), w)
			return err
		}); err != nil {
			return nil, err
		}
		refresh(ctx, call, r)
	}
	info, err := t.verificationOf(ctx, js)
	if err != nil {
		return nil, err
	}
	return &gen.VerifyResult{
		JudgmentID: id.String(),
		Applied:    []gen.AppliedJudgment{{TargetKind: gen.JudgmentTargetVerification, TargetID: id.String(), Effect: string(gen.ValidityStateVerifiedCurrent)}},
		Lockfile:   *info.Lockfile, Validity: info.Validity,
	}, nil
}

// chosen turns the ids the sheet sent into lockfile dependencies; an id the proposal does not offer is invalid.
func chosen(offered []gen.VerifyDependency, ids []string) ([]store.VerificationDependency, error) {
	deps := []store.VerificationDependency{}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		i := slices.IndexFunc(offered, func(d gen.VerifyDependency) bool { return d.DependencyID == id })
		if i < 0 {
			return nil, fmt.Errorf("%w: dependency_ids: %q is not a dependency the Verify sheet offers", gen.ErrInvalidParams, id)
		}
		d := &offered[i]
		deps = append(deps, store.VerificationDependency{
			Kind: string(d.Kind), Path: d.Path, SymbolKey: d.Symbol, ContentOID: d.Hash, Tier: string(d.Tier),
		})
	}
	return deps, nil
}

// sameVerification reports whether v already records what w would: the same commit, document content, note and
// set of dependencies.
func sameVerification(v *store.Verification, w *store.VerificationWrite) bool {
	if v.CommitOID != w.CommitOID || v.DocContentOID != w.DocContentOID || v.Note != w.Note || len(v.Deps) != len(w.Deps) {
		return false
	}
	key := func(d *store.VerificationDependency) string {
		return d.Kind + "\x00" + d.Path + "\x00" + d.SymbolKey + "\x00" + d.ContentOID
	}
	have := map[string]bool{}
	for i := range v.Deps {
		have[key(&v.Deps[i])] = true
	}
	for i := range w.Deps {
		if !have[key(&w.Deps[i])] {
			return false
		}
	}
	return true
}

// refresh pokes the repository's L2 hook. The verification is already written: a hook that cannot run is logged.
func refresh(ctx context.Context, call *kit.Call, r kit.Repo) {
	h, ok := kit.As[L2Refresher](r)
	if !ok {
		return
	}
	if _, err := h.RefreshL2(ctx); err != nil {
		call.Log.WarnContext(ctx, "scores: L2 refresh not queued", "repo", r.ID().String(), "err", err)
	}
}

// repoOfDoc finds the repository a document write targets: _meta.repo_id when given, else the one registered
// repository whose index holds uid.
func repoOfDoc(ctx context.Context, call *kit.Call, metaRepo string, uid core.DocUID) (kit.Repo, error) {
	if metaRepo != "" {
		return call.Runtime.Repo(ctx, metaRepo)
	}
	for page := (store.Page{}).Normalize(); ; {
		repos, next, err := call.Runtime.Repos(ctx, page)
		if err != nil {
			return nil, err
		}
		for _, r := range repos {
			switch _, err := r.Readers().Documents.Document(ctx, uid); {
			case err == nil:
				return r, nil
			case !errors.Is(err, store.ErrNotFound):
				return nil, err
			}
		}
		if next == "" {
			return nil, fmt.Errorf("%w: document %s", store.ErrNotFound, uid)
		}
		page.Cursor = next
	}
}

// verifiedBase is the "verified" kit.DiffBaseProvider: the content the document had when a human last verified it.
type verifiedBase struct {
	kit.Provider
	cat *kit.Catalogue
}

func newVerifiedBase() *verifiedBase {
	b := &verifiedBase{}
	b.Provider = kit.Provider{Pack: kit.CorePack, Version: version, Kind: kit.KindDiffBaseProvider, ID: "core/verified"}
	return b
}

// Bind keeps the catalogue, whose runtime gives the ledger.
func (b *verifiedBase) Bind(c *kit.Catalogue) { b.cat = c }

// Base is the diff base this provider serves.
func (*verifiedBase) Base() gen.DiffBase { return gen.DiffBaseVerified }

// BaseContent is the content of the document at its last human verification; ok is false when it was never verified.
func (b *verifiedBase) BaseContent(ctx context.Context, r kit.Repo, _ store.Snapshot, doc core.DocUID) (core.ContentOID, bool, error) { //nolint:gocritic // hugeParam: the kit.DiffBaseProvider signature
	if b.cat == nil {
		return core.ContentOID{}, false, nil
	}
	js, err := ledgerJudgments(b.cat.Runtime())
	if err != nil {
		return core.ContentOID{}, false, err
	}
	v, ok, err := lastVerification(ctx, js, r.ID(), doc)
	if err != nil || !ok {
		return core.ContentOID{}, false, err
	}
	oid, err := core.ParseContentOID(v.DocContentOID)
	if err != nil {
		return core.ContentOID{}, false, fmt.Errorf("verification %s: %w", v.ID, err)
	}
	return oid, true, nil
}
