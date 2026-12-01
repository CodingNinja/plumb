package shell

import (
	"context"
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// JudgmentsUndo implements gen.ShellHandlers. Every area records its judgments with host.Judgments (findings and
// Today acks and document overrides here, verify and refute in the reader), so one undo serves them all. The undo
// function publishes the inverse events itself.
func (h *handlers) JudgmentsUndo(_ context.Context, _ *gen.Principal, p *gen.JudgmentsUndoParams) (*gen.JudgmentResult, error) {
	// Not under a.mu: the judgment's undo function takes it.
	j, err := h.a.h.Judgments().Undo(p.JudgmentID)
	if err != nil {
		return nil, err
	}
	kind := gen.JudgmentTargetFinding
	switch {
	case j.Kind == "today_ack":
		kind = gen.JudgmentTargetTodayItem
	case j.Kind == "doc_override":
		kind = gen.JudgmentTargetDocument
	case strings.Contains(j.Kind, "verif"):
		kind = gen.JudgmentTargetVerification
	case strings.Contains(j.Kind, "refut"):
		kind = gen.JudgmentTargetRefutation
	}
	res := &gen.JudgmentResult{JudgmentID: j.ID, Applied: make([]gen.AppliedJudgment, 0, len(j.Subjects))}
	for _, s := range j.Subjects {
		res.Applied = append(res.Applied, gen.AppliedJudgment{TargetKind: kind, TargetID: s, Effect: "undone"})
	}
	return res, nil
}

// annotation is what documents.annotate changed on a document.
type annotation struct {
	Kept         bool
	Authority    string
	SupersededBy string
	Archive      bool
	Lifecycle    string
}

// DocumentsAnnotate implements gen.ShellHandlers: ledger doc_overrides.
func (h *handlers) DocumentsAnnotate(_ context.Context, _ *gen.Principal, p *gen.DocumentsAnnotateParams) (*gen.JudgmentResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	d, ok := a.w.Doc(p.DocUID)
	if !ok {
		return nil, notFound("doc", p.DocUID)
	}
	next := annotation{}
	if cur := a.st.annot[d.ID]; cur != nil {
		next = *cur
	}
	switch p.Action {
	case gen.AnnotateActionKeepClassification:
		next.Kept = true
	case gen.AnnotateActionMarkAuthority:
		if !p.Authority.Known() || p.Authority == "" {
			return nil, invalidParams("mark_authority needs authority")
		}
		next.Authority = string(p.Authority)
	case gen.AnnotateActionMarkSupersededBy:
		if _, ok := a.w.Doc(p.SupersededBy); !ok {
			return nil, notFound("doc", p.SupersededBy)
		}
		next.SupersededBy, next.Authority = p.SupersededBy, world.AuthSuperseded
	case gen.AnnotateActionArchiveCandidate:
		next.Archive = true
	case gen.AnnotateActionMarkLifecycle:
		if !p.Lifecycle.Known() || p.Lifecycle == "" {
			return nil, invalidParams("mark_lifecycle needs lifecycle")
		}
		next.Lifecycle = string(p.Lifecycle)
	}
	var item *itemRec
	subjects := []string{d.ID}
	if p.ItemID != "" {
		i, ok := a.st.itemIdx[p.ItemID]
		if !ok || a.st.items[i].hide != "" || a.st.items[i].Section == world.SectionResolved {
			return nil, notFound("item", p.ItemID)
		}
		item = &a.st.items[i]
		subjects = append(subjects, item.ID)
	}
	prev := a.st.annot[d.ID]
	a.st.annot[d.ID] = &next
	res := &gen.JudgmentResult{Applied: []gen.AppliedJudgment{{TargetKind: gen.JudgmentTargetDocument, TargetID: d.ID, Effect: string(p.Action)}}}
	var gone []*itemRec
	if item != nil {
		item.hide = string(gen.TodayRemovalReasonJudged)
		gone = append(gone, item)
		res.Applied = append(res.Applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetTodayItem, TargetID: item.ID, Effect: "removed"})
	}
	j := a.h.Judgments().Record("doc_override", subjects, func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if prev == nil {
			delete(a.st.annot, d.ID)
		} else {
			c := *prev
			a.st.annot[d.ID] = &c
		}
		var back []*itemRec
		if item != nil && item.hide != "" {
			item.hide = ""
			back = append(back, item)
		}
		a.publishDoc(d)
		a.publishAdded(back)
		return nil
	})
	res.JudgmentID = j.ID
	a.st.judged = append(a.st.judged, j.ID)
	a.publishDoc(d)
	a.publishRemoved(gone, gen.TodayRemovalReasonJudged)
	return res, nil
}

// publishDoc publishes document.updated.v1 on documents.detail, keyed by the doc uid.
func (a *Area) publishDoc(d *world.Doc) {
	det := a.docDetail(d)
	a.emit(gen.TopicDocumentsDetail, d.ID, gen.EventKindDocumentUpdatedV1, det)
}

// docDetail is the document header with the area's annotations applied: what document.updated.v1 carries.
func (a *Area) docDetail(d *world.Doc) *gen.DocumentDetail {
	r, _ := a.w.Repo(d.RepoID)
	an := a.st.annot[d.ID]
	if an == nil {
		an = &annotation{}
	}
	authority, lifecycle := d.Authority.Label, d.Lifecycle.Final
	if an.Authority != "" {
		authority = an.Authority
	}
	if an.Lifecycle != "" {
		lifecycle = an.Lifecycle
	}
	basis := func(b string, annotated bool) gen.Basis {
		if annotated {
			return gen.BasisJudged
		}
		return gen.Basis(b)
	}
	det := &gen.DocumentDetail{
		DocUID: d.ID, Path: d.Path, Scope: gen.Scope{RepoID: d.RepoID, Kind: gen.ScopeKindDefault, Name: r.DefaultBranch},
		Header: gen.DocumentHeader{
			Title:  d.Title,
			Intent: gen.IntentInfo{Intent: gen.Intent(d.Intent.Value), Family: intentFamily(d.Intent.Value), Basis: basis(d.Intent.Basis, an.Kept), Source: gen.IntentBasisPath, Confidence: d.Intent.Confidence},
			Authority: gen.AuthorityInfo{
				Label: gen.AuthorityLabel(authority), Basis: basis(d.Authority.Basis, an.Authority != ""), Contested: d.Authority.Contested,
				Why: []gen.EvidenceLine{{Basis: gen.Basis(d.Authority.Basis), Text: d.Authority.Reason, Evidence: []gen.EvidenceRef{{Kind: gen.EvidenceKindDocument, Label: d.Path, Basis: gen.Basis(d.Authority.Basis), Path: d.Path}}}},
			},
			Lifecycle: gen.LifecycleInfo{Lifecycle: gen.Lifecycle(lifecycle), Basis: basis(d.Lifecycle.Basis, an.Lifecycle != "")},
			Words:     int64(d.Words), ReadingMinutes: int64(d.ReadingMinutes), Tags: append([]string{}, d.Tags...), FrontmatterCount: int64(len(d.Frontmatter)),
		},
		Clocks: gen.DocumentClocks{
			Age: gen.AgeClock{ChangedAt: d.LastChange.At.UTC(), ChangedCommit: d.LastChange.Commit, CreatedAt: d.CreatedBy.At.UTC()},
			Freshness: gen.FreshnessInfo{
				Band: gen.FreshnessBand(d.Freshness.Band), TopReason: d.Freshness.Reason, Contributions: []gen.FreshnessContribution{},
				Unscored: []gen.UnscoredSignal{}, NotConsidered: []string{},
			},
			Validity: gen.ValidityInfo{State: gen.ValidityStateUnknown, Basis: gen.BasisObserved, Reason: d.Validity.Reason},
		},
		Banners:    []gen.Banner{},
		Provenance: gen.DocumentProvenance{InformedBy: []gen.DocRef{}, RecordsDecisions: []gen.DecisionRef{}, Supersedes: []gen.DocRef{}},
		TabCounts:  gen.TabCounts{Findings: int64(len(a.docFind[d.ID]))},
		SizeBytes:  d.Bytes, ModeLimit: gen.ModeLimitFull, Empty: d.Empty, Meta: a.meta(d.RepoID),
	}
	if lc := d.Lifecycle.Tasks; lc != nil {
		det.Header.Lifecycle.Progress = &gen.TaskProgress{Done: int64(lc.Done), Total: int64(lc.Total)}
	}
	if d.CreatedBy.Actor.Name != "" {
		ai := actorInfo(d.CreatedBy.Actor)
		det.Provenance.CreatedBy = &ai
		det.Provenance.CreatedCommit, det.Provenance.CreatedAt = d.CreatedBy.Commit, d.CreatedBy.At.UTC()
	}
	if an.SupersededBy != "" {
		if ref, ok := a.docRef(an.SupersededBy); ok {
			det.Provenance.SupersededBy = &ref
			det.Banners = append(det.Banners, gen.Banner{Kind: gen.BannerKindSuperseded, Successor: &ref})
		}
	}
	if gen.AuthorityLabel(authority) == gen.AuthorityLabelHistorical {
		det.Banners = append(det.Banners, gen.Banner{Kind: gen.BannerKindHistorical})
	}
	return det
}

func intentFamily(intent string) gen.IntentFamily {
	switch intent {
	case "readme", "architecture", "specification", "api_reference", "generated_reference":
		return gen.IntentFamilyReference
	case "guide_setup", "test_docs":
		return gen.IntentFamilyGuide
	case "decision", "policy":
		return gen.IntentFamilyDecision
	case "design_proposal", "investigation", "research":
		return gen.IntentFamilyExploration
	case "plan", "todo":
		return gen.IntentFamilyPlan
	case "changelog", "meeting_notes", "session_notes":
		return gen.IntentFamilyRecord
	case "agent_instructions":
		return gen.IntentFamilyAgent
	}
	return gen.IntentFamilyOther
}
