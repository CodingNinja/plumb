package reader

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

var intentFamily = map[string]gen.IntentFamily{
	"readme": gen.IntentFamilyReference, "architecture": gen.IntentFamilyReference, "specification": gen.IntentFamilyReference,
	"api_reference": gen.IntentFamilyReference, "generated_reference": gen.IntentFamilyReference, "test_docs": gen.IntentFamilyReference,
	"policy": gen.IntentFamilyReference, "guide_setup": gen.IntentFamilyGuide, "decision": gen.IntentFamilyDecision,
	"design_proposal": gen.IntentFamilyExploration, "investigation": gen.IntentFamilyExploration, "research": gen.IntentFamilyExploration,
	"plan": gen.IntentFamilyPlan, "todo": gen.IntentFamilyPlan, "session_notes": gen.IntentFamilyRecord, "changelog": gen.IntentFamilyRecord,
	"meeting_notes": gen.IntentFamilyRecord, "agent_instructions": gen.IntentFamilyAgent,
}

var intentBasis = map[string]gen.Basis{
	"frontmatter": gen.BasisObserved, "path": gen.BasisInferred, "structure": gen.BasisInferred,
	"ai_hypothesis": gen.BasisHypothesis, "user": gen.BasisJudged,
}

func docRef(d *world.Doc) gen.DocRef {
	return gen.DocRef{DocUID: d.ID, Path: d.Path, Title: d.Title, Authority: gen.AuthorityLabel(d.Authority.Label)}
}

// header is the DocumentHeader of d.
func header(d *world.Doc) gen.DocumentHeader {
	conf := d.Intent.Confidence
	if conf == 0 {
		conf = 1
	}
	why := make([]gen.EvidenceLine, 0, len(d.Authority.Signals))
	total := 0.0
	for _, s := range d.Authority.Signals {
		total += math.Abs(s.Points)
	}
	for _, s := range d.Authority.Signals {
		// weight is the signal's share of the authority score, 0..1
		why = append(why, gen.EvidenceLine{Basis: overlayBasis(d.Authority.Basis), Text: s.Detail, Weight: math.Abs(s.Points) / total, Evidence: []gen.EvidenceRef{}})
	}
	h := gen.DocumentHeader{
		Title: d.Title,
		Intent: gen.IntentInfo{
			Intent: gen.Intent(d.Intent.Value), Family: gen.IntentFamilyOther, Basis: intentBasis[d.Intent.Basis],
			Source: gen.IntentBasis(d.Intent.Basis), Confidence: conf,
		},
		Authority:        gen.AuthorityInfo{Label: gen.AuthorityLabel(d.Authority.Label), Basis: overlayBasis(d.Authority.Basis), Contested: d.Authority.Contested, Why: why},
		Lifecycle:        gen.LifecycleInfo{Lifecycle: gen.Lifecycle(d.Lifecycle.Final), Basis: overlayBasis(d.Lifecycle.Basis)},
		Words:            int64(d.Words),
		ReadingMinutes:   int64(d.ReadingMinutes),
		Tags:             append([]string{}, d.Tags...),
		FrontmatterCount: int64(len(d.Frontmatter)),
	}
	if f, ok := intentFamily[d.Intent.Value]; ok {
		h.Intent.Family = f
	}
	if t := d.Lifecycle.Tasks; t != nil {
		h.Lifecycle.Progress = &gen.TaskProgress{Done: int64(t.Done), Total: int64(t.Total)}
	}
	return h
}

// validity is the seal of d: the world's, changed by this session's Verify and by files changed since.
func (a *Area) validity(d *world.Doc) gen.ValidityInfo {
	v := &d.Validity
	lock := a.lockOf(d)
	diverged := int64(0)
	if lock != nil {
		for i := range lock.entries {
			if lock.entries[i].Diverged {
				diverged++
			}
		}
	}
	info := gen.ValidityInfo{State: gen.ValidityStateUnknown, Basis: gen.BasisInferred, Diverged: diverged}
	if lock != nil {
		info.Verified = &gen.VerificationStamp{Commit: lock.commit, VerifiedAt: lock.at, By: lock.by}
	}
	switch {
	case lock != nil && lock.byUser && diverged == 0:
		info.State, info.Basis = gen.ValidityStateVerifiedCurrent, gen.BasisJudged
	case v.State == world.ValidityEvidenceBroken && (lock == nil || !lock.byUser):
		info.State, info.Basis, info.Reason = gen.ValidityStateEvidenceBroken, gen.BasisObserved, v.Reason
	case diverged > 0:
		info.State, info.Basis = gen.ValidityStateDrifted, gen.BasisObserved
		info.Reason = fmt.Sprintf("%d locked %s changed since it was verified", diverged, plural(diverged, "dependency", "dependencies"))
	case v.State == world.ValidityVerified:
		info.State, info.Basis = gen.ValidityStateVerifiedCurrent, gen.BasisJudged
	case v.State == world.ValidityChanged:
		info.State, info.Basis, info.Reason = gen.ValidityStateDrifted, gen.BasisObserved, v.Reason
	}
	return info
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// freshness is the freshness of d: the world's, with the churn of locked files changed since verification, or
// reset to fresh by a Verify (the baseline moves to the verified commit).
func (a *Area) freshness(d *world.Doc) gen.FreshnessInfo {
	f := &d.Freshness
	band := gen.FreshnessBand(f.Band)
	info := gen.FreshnessInfo{
		Band: band, TopReason: f.Reason, Contributions: []gen.FreshnessContribution{}, Unscored: []gen.UnscoredSignal{},
		NotConsidered: []string{"semantic relationships (AI-derived; never scored)"},
	}
	baseline := &gen.FreshnessBaseline{Kind: gen.BaselineKind(f.BaselineKind), AgeDays: int64(f.AgeDays)}
	if t, err := time.Parse("2006-01-02", f.BaselineAt); err == nil {
		baseline.At = t.UTC()
	}
	switch f.BaselineKind {
	case "verification":
		baseline.Commit = d.Validity.VerifiedCommit
	default:
		baseline.Commit = d.LastChange.Commit
	}
	info.Baseline = baseline
	points := 0.0
	for _, c := range f.Contributions {
		info.Contributions = append(info.Contributions, gen.FreshnessContribution{Signal: gen.FreshnessSignal(c.ID), Points: c.Points, Detail: c.Detail, Evidence: []gen.EvidenceRef{}})
		points += c.Points
	}
	lock := a.lockOf(d)
	if lock != nil && lock.byUser {
		diverged := 0
		for i := range lock.entries {
			if lock.entries[i].Diverged {
				diverged++
			}
		}
		info.Contributions = info.Contributions[:0]
		points = 0
		info.Baseline = &gen.FreshnessBaseline{Kind: gen.BaselineKindVerification, Commit: lock.commit, At: lock.at}
		info.TopReason = "verified against " + shortHash(lock.commit)
		info.Band = gen.FreshnessBandFresh
		if diverged > 0 {
			points = math.Min(40, 35*float64(diverged))
			info.Contributions = append(info.Contributions, churnContribution(diverged))
			info.TopReason = fmt.Sprintf("%d locked %s changed since verification", diverged, plural(int64(diverged), "dependency", "dependencies"))
		}
		return withScore(&info, points, f.Rule)
	}
	if lock != nil {
		if diverged := a.diverged(lock) - worldDiverged(d); diverged > 0 {
			points += math.Min(40, 35*float64(diverged))
			info.Contributions = append(info.Contributions, churnContribution(diverged))
			info.TopReason = fmt.Sprintf("%d locked %s changed since verification", diverged, plural(int64(diverged), "dependency", "dependencies"))
		}
	}
	if band == gen.FreshnessBandUnknown || band == gen.FreshnessBandExempt {
		return info
	}
	return withScore(&info, points, f.Rule)
}

func churnContribution(n int) gen.FreshnessContribution {
	return gen.FreshnessContribution{
		Signal: gen.FreshnessSignalChurn, Points: math.Min(40, 35*float64(n)),
		Detail: fmt.Sprintf("%d of its locked dependencies changed since verification", n), Evidence: []gen.EvidenceRef{},
	}
}

func withScore(info *gen.FreshnessInfo, points float64, rule string) gen.FreshnessInfo {
	raw := 100 - points
	v := int64(math.Round(math.Min(100, math.Max(0, raw))))
	info.Score = &gen.FreshnessScore{Value: v, Raw: raw, Rule: rule}
	switch {
	case v >= 70:
		info.Band = gen.FreshnessBandFresh
	case v >= 40:
		info.Band = gen.FreshnessBandDrifting
	default:
		info.Band = gen.FreshnessBandStale
	}
	return *info
}

func (a *Area) diverged(l *lockState) int {
	n := 0
	for i := range l.entries {
		if l.entries[i].Diverged {
			n++
		}
	}
	return n
}

// worldDiverged counts entries that were diverged from the start (the world's own broken evidence).
func worldDiverged(d *world.Doc) int {
	if d.Validity.State == world.ValidityEvidenceBroken || d.Validity.State == world.ValidityChanged {
		return 1
	}
	return 0
}

func (a *Area) banners(d *world.Doc) []gen.Banner {
	out := []gen.Banner{}
	for _, b := range d.Banners {
		gb := gen.Banner{Kind: gen.BannerKind(b.Kind), Commit: b.Commit, Branch: b.Branch}
		if b.Target != "" {
			if t, ok := a.w.DocByPath(d.RepoID, b.Target); ok {
				r := docRef(t)
				gb.Successor = &r
				if b.Kind == world.BannerSuperseded {
					gb.Since = t.CreatedBy.At.UTC()
				}
			}
		}
		out = append(out, gb)
	}
	return out
}

func (a *Area) provenance(d *world.Doc) gen.DocumentProvenance {
	actor := actorInfo(&d.CreatedBy.Actor)
	p := gen.DocumentProvenance{
		CreatedBy: &actor, CreatedCommit: d.CreatedBy.Commit, CreatedAt: d.CreatedBy.At.UTC(),
		InformedBy: []gen.DocRef{}, RecordsDecisions: []gen.DecisionRef{}, Supersedes: []gen.DocRef{},
	}
	for i := range a.w.Sessions {
		s := &a.w.Sessions[i]
		if slices.Contains(s.Commits, d.CreatedBy.Commit) {
			p.SessionID = s.ID
			break
		}
	}
	seen := map[string]bool{}
	for i := range a.w.Links {
		l := &a.w.Links[i]
		if l.FromDoc == d.ID && l.Kind == world.LinkKindLink && l.ToDoc != "" && l.ToDoc != d.ID && !seen[l.ToDoc] && len(p.InformedBy) < 3 {
			if t, ok := a.w.Doc(l.ToDoc); ok {
				seen[l.ToDoc] = true
				p.InformedBy = append(p.InformedBy, docRef(t))
			}
		}
	}
	if strings.Contains(d.Path, "decisions/") || d.Intent.Value == "decision" {
		stem := strings.TrimSuffix(d.Path[strings.LastIndexByte(d.Path, '/')+1:], ".md")
		p.RecordsDecisions = append(p.RecordsDecisions, gen.DecisionRef{DecisionID: stem, Title: d.Title})
	}
	if lock := a.lockOf(d); lock != nil {
		p.Verified = &gen.VerificationStamp{Commit: lock.commit, VerifiedAt: lock.at, By: lock.by}
	}
	for i := range a.w.Docs {
		o := &a.w.Docs[i]
		if o.RepoID == d.RepoID && o.Authority.SupersedBy == d.ID {
			p.Supersedes = append(p.Supersedes, docRef(o))
		}
	}
	if d.Authority.SupersedBy != "" {
		if t, ok := a.w.Doc(d.Authority.SupersedBy); ok {
			r := docRef(t)
			p.SupersededBy = &r
		}
	}
	return p
}

func (a *Area) readProblem(d *world.Doc) *gen.ReadProblem {
	switch {
	case d.Unreadable:
		return &gen.ReadProblem{Kind: gen.ReadProblemKindUnreadable, ShownFromCommit: d.LastChange.Commit, MessageKey: "reader.problem.unreadable"}
	case d.Deleted:
		return &gen.ReadProblem{Kind: gen.ReadProblemKindDeleted, ShownFromCommit: d.LastChange.Commit, MessageKey: "reader.problem.deleted"}
	case d.Source == "" && !d.Empty:
		return &gen.ReadProblem{Kind: gen.ReadProblemKindBlobUnavailable, MessageKey: "reader.problem.blob_unavailable"}
	}
	return nil
}

// detail assembles documents.get's result for d (the snapshot of documents.detail and the data of document.updated.v1).
func (a *Area) detail(d *world.Doc) (*gen.DocumentDetail, error) {
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	res := &gen.DocumentDetail{
		DocUID: d.ID, Path: d.Path, Scope: gen.Scope{RepoID: d.RepoID, Kind: gen.ScopeKindDefault},
		Header: header(d),
		Clocks: gen.DocumentClocks{
			Age:       gen.AgeClock{ChangedAt: d.LastChange.At.UTC(), ChangedCommit: d.LastChange.Commit, CreatedAt: d.CreatedBy.At.UTC()},
			Freshness: a.freshness(d), Validity: a.validity(d),
		},
		Banners: a.banners(d), Provenance: a.provenance(d), TabCounts: a.tabCounts(d),
		SizeBytes: d.Bytes, ModeLimit: gen.ModeLimitFull, ReadProblem: a.readProblem(d), Empty: d.Empty, Meta: m,
	}
	if d.SourceOnly {
		res.ModeLimit = gen.ModeLimitSourceOnly
	}
	if d.Source != "" {
		if text, err := a.textOf(d); err == nil {
			res.ContentOid = blobOID(text)
			if !d.SourceOnly {
				res.SizeBytes = int64(len(text))
			}
		}
	}
	return res, nil
}

func (a *Area) tabCounts(d *world.Doc) gen.TabCounts {
	tc := gen.TabCounts{}
	tc.Links = int64(len(a.edges(d, "both")))
	tc.History = int64(len(a.docChanges(d)))
	tc.Findings = int64(len(a.openFindings(d.ID)))
	if lock := a.lockOf(d); lock != nil {
		tc.Lock = int64(len(lock.entries))
	}
	claims := a.claimsOf(d.ID)
	tc.Claims = int64(len(claims))
	for _, c := range claims {
		if a.claimStatus(c) == gen.ClaimStatusSupported {
			tc.ClaimsSupported++
		}
	}
	tc.Implementation = int64(len(a.implementationItems(d, "")))
	return tc
}

// DocumentsGet implements gen.ReaderHandlers.
func (a *Area) DocumentsGet(_ context.Context, _ *gen.Principal, p *gen.DocumentsGetParams) (*gen.DocumentDetail, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if (p.DocUID == "") == (p.Path == "") {
		return nil, invalid("documents.get needs exactly one of doc_uid and path")
	}
	var d *world.Doc
	var err error
	if p.DocUID != "" {
		d, err = a.docOf(&p.Scope, p.DocUID)
	} else {
		var ok bool
		if d, ok = a.w.DocByPath(p.Scope.RepoID, p.Path); !ok {
			err = notFound("doc", p.Path)
		}
	}
	if err != nil {
		return nil, err
	}
	return a.detail(d)
}

// verification: the lockfile and the dependencies

var literalRe = regexp.MustCompile(`literal (\S+) .*? no longer in (\S+)`)

func hashOf(parts ...string) string {
	return blobOID([]byte(strings.Join(parts, "\x00")))[:12]
}

func depID(kind gen.DependencyKind, path, symbol, literal string) string {
	return "dep_" + hashOf(string(kind), path, symbol, literal)[:10]
}

// dependencies are what a Verify of d can lock, derived from the references in the document (its render tree, or
// the world's link rows for a document the demo has no text for) and from its supported claims.
func (a *Area) dependencies(d *world.Doc) ([]gen.VerifyDependency, []gen.VerifyWarning) {
	repo, _ := a.w.Repo(d.RepoID)
	head := repo.HeadCommit
	var deps []gen.VerifyDependency
	var missing []string
	seen := map[string]bool{}
	add := func(kind gen.DependencyKind, path, symbol, literal, label string, tier gen.RelationshipTier) {
		id := depID(kind, path, symbol, literal)
		if seen[id] {
			return
		}
		seen[id] = true
		dep := gen.VerifyDependency{
			DependencyID: id, Kind: kind, Label: label, Path: path, Symbol: symbol, Literal: literal, Tier: tier,
			DefaultChecked: tier == gen.RelationshipTierDirect, Optional: tier != gen.RelationshipTierDirect,
		}
		switch kind {
		case gen.DependencyKindSymbol:
			dep.SignatureHash, dep.BodyHash = hashOf("sig", symbol, head), hashOf("body", symbol, head)
		default:
			dep.Hash = hashOf(path, literal, head)
		}
		deps = append(deps, dep)
	}
	type ref struct {
		res     gen.LinkResolution
		mention gen.MentionKind
		label   string
	}
	var refs []*ref
	if d.Source != "" {
		if dt, err := a.treeOf(d); err == nil {
			for _, h := range references(dt.tree.Blocks) {
				refs = append(refs, &ref{h.res, h.mention, h.label})
			}
		}
	} else {
		for i := range a.w.Links {
			l := &a.w.Links[i]
			if l.FromDoc != d.ID {
				continue
			}
			res := gen.LinkResolution{Status: statusOf(l.Status), Path: l.Resolved, DocUID: l.ToDoc, Symbol: ""}
			m := gen.MentionKind("")
			if l.Kind == world.LinkKindMention {
				m = gen.MentionKindPath
				if !strings.ContainsAny(l.Target, "/.") {
					m = gen.MentionKindSymbol
					res.Symbol = l.Target
				}
			}
			refs = append(refs, &ref{res, m, l.Target})
		}
	}
	structural := 0
	for _, r := range refs {
		ok := r.res.Status == gen.LinkStatusOk
		switch {
		case r.mention == gen.MentionKindPath && ok && r.res.DocUID == "":
			add(gen.DependencyKindFile, r.res.Path, "", "", r.res.Path, gen.RelationshipTierDirect)
		case r.mention == gen.MentionKindSymbol && ok:
			add(gen.DependencyKindSymbol, symbolFile(r.res.Symbol), r.res.Symbol, "", r.res.Symbol, gen.RelationshipTierDirect)
		case r.mention == "" && ok && r.res.DocUID != "" && r.res.DocUID != d.ID && structural < 6:
			if !seen[depID(gen.DependencyKindFile, r.res.Path, "", "")] {
				structural++
			}
			add(gen.DependencyKindFile, r.res.Path, "", "", r.res.Path, gen.RelationshipTierStructural)
		case !ok && (r.res.Status == gen.LinkStatusMissingFile || r.res.Status == gen.LinkStatusMissingSymbol) && r.mention != "":
			missing = append(missing, r.label)
		}
	}
	for _, c := range a.claimsOf(d.ID) {
		if c.Status != world.ClaimSupported {
			continue
		}
		for i := range c.Evidence {
			e := &c.Evidence[i]
			if e.Kind == "file" && e.Path != "" && !strings.HasSuffix(e.Path, ".md") && c.Object != "" {
				add(gen.DependencyKindLiteral, e.Path, "", c.Object, fmt.Sprintf("%q in %s", c.Object, e.Path), gen.RelationshipTierDirect)
				break
			}
		}
	}
	slices.SortStableFunc(deps, func(x, y gen.VerifyDependency) int {
		if (x.Tier == gen.RelationshipTierDirect) != (y.Tier == gen.RelationshipTierDirect) {
			if x.Tier == gen.RelationshipTierDirect {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Label, y.Label)
	})
	if len(deps) > 20 {
		deps = deps[:20]
	}
	if deps == nil {
		deps = []gen.VerifyDependency{}
	}
	warnings := []gen.VerifyWarning{}
	if d.Status != "clean" {
		warnings = append(warnings, gen.VerifyWarning{
			Kind: gen.VerifyWarningKindUncommittedChanges, MessageKey: "verify.warning.uncommitted_changes",
			Text: "The working tree has uncommitted changes in this document: verifying against HEAD.", Paths: []string{d.Path},
		})
	}
	if repo.DefaultBranch != "" && d.Branch != repo.DefaultBranch {
		warnings = append(warnings, gen.VerifyWarning{
			Kind: gen.VerifyWarningKindNotDefaultBranch, MessageKey: "verify.warning.not_default_branch",
			Text: "This document is on " + d.Branch + ", not " + repo.DefaultBranch + ".", Paths: []string{d.Path},
		})
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		warnings = append(warnings, gen.VerifyWarning{
			Kind: gen.VerifyWarningKindMissingDependency, MessageKey: "verify.warning.missing_dependency",
			Text: fmt.Sprintf("%d referenced %s no longer exist and cannot be locked.", len(missing), plural(int64(len(missing)), "item", "items")), Paths: slices.Compact(missing),
		})
	}
	return deps, warnings
}

func entryOf(dep *gen.VerifyDependency) gen.LockEntry {
	return gen.LockEntry{
		DependencyID: dep.DependencyID, Kind: dep.Kind, Label: dep.Label, Path: dep.Path, Symbol: dep.Symbol, Literal: dep.Literal,
		Hash: dep.Hash, SignatureHash: dep.SignatureHash, BodyHash: dep.BodyHash, Tier: dep.Tier,
	}
}

// lockOf is the lockfile of d: this session's Verify, else the one the world's verification implies, else nil.
func (a *Area) lockOf(d *world.Doc) *lockState {
	if s := a.docs[d.ID]; s != nil && s.lock != nil {
		return s.lock
	}
	v := &d.Validity
	if v.VerifiedCommit == "" {
		return nil
	}
	by := gen.ActorInfo{Kind: gen.ActorKindHuman, Name: v.VerifiedBy}
	if by.Name == "" {
		by.Name = "a reviewer"
		for i := range a.w.Judgments {
			if j := &a.w.Judgments[i]; j.DocID == d.ID && j.Kind == "verification" {
				by = actorInfo(&j.Actor)
			}
		}
	}
	lock := &lockState{commit: v.VerifiedCommit, at: v.VerifiedAt.UTC(), by: by, note: v.Note, entries: []gen.LockEntry{}}
	deps, _ := a.dependencies(d)
	for i := range deps {
		if deps[i].DefaultChecked {
			lock.entries = append(lock.entries, entryOf(&deps[i]))
		}
	}
	if len(lock.entries) == 0 && v.State == world.ValidityVerified {
		// The world records that a human verified the document, not what the verification locked. The demo locks two
		// of the code files it keeps text for, chosen by the document's id, so Changes since verified and the
		// change hook have something to act on (decisions/m6a-04-demo-render.md).
		files := codeFiles()
		h := fnv.New32a()
		_, _ = h.Write([]byte(d.ID))
		for k := range 2 {
			f := files[(int(h.Sum32())+k*5)%len(files)]
			lock.entries = append(lock.entries, gen.LockEntry{
				DependencyID: depID(gen.DependencyKindFile, f, "", ""), Kind: gen.DependencyKindFile, Label: f, Path: f,
				Hash: hashOf(f, v.VerifiedCommit), Tier: gen.RelationshipTierDirect,
			})
		}
	}
	if m := literalRe.FindStringSubmatch(v.Reason); m != nil {
		lit := strings.Trim(m[1], `"`)
		e := gen.LockEntry{
			DependencyID: depID(gen.DependencyKindLiteral, m[2], "", lit), Kind: gen.DependencyKindLiteral, Label: fmt.Sprintf("%q in %s", lit, m[2]),
			Path: m[2], Literal: lit, Hash: hashOf(m[2], lit, v.VerifiedCommit), Tier: gen.RelationshipTierDirect, Diverged: true, CurrentHash: hashOf(m[2], "", "current"),
		}
		lock.entries = append(lock.entries, e)
	}
	a.doc(d.ID).lock = lock
	return lock
}

func (a *Area) lockfile(l *lockState) *gen.Lockfile {
	entries := slices.Clone(l.entries)
	if entries == nil {
		entries = []gen.LockEntry{}
	}
	return &gen.Lockfile{Commit: l.commit, VerifiedAt: l.at, By: l.by, Note: l.note, Entries: entries}
}

// DocumentsVerification implements gen.ReaderHandlers.
func (a *Area) DocumentsVerification(_ context.Context, _ *gen.Principal, p *gen.DocumentsVerificationParams) (*gen.VerificationInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	repo, err := a.live(d)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	deps, warnings := a.dependencies(d)
	res := &gen.VerificationInfo{
		DocUID: d.ID, Proposal: gen.VerifyProposal{HeadCommit: repo.HeadCommit, Branch: repo.DefaultBranch, Dependencies: deps, Warnings: warnings},
		Validity: a.validity(d), Meta: m,
	}
	if l := a.lockOf(d); l != nil {
		res.Lockfile = a.lockfile(l)
	}
	return res, nil
}

// symbolFile is the embedded code file that declares or uses symbol, or "".
func symbolFile(symbol string) string {
	for _, f := range codeFiles() {
		if t, _ := codeText(f); symbolLine(t, symbol) > 0 {
			return f
		}
	}
	return ""
}
