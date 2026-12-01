package claims

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// pins is the kit.OverlayProvider of claim pins: one pin for each claim of the document's content, anchored to the
// block that holds the claim's first byte and to the claim's own sentence.
type pins struct{ kit.Provider }

// Overlays implements kit.OverlayProvider. The cursor is the number of pins already sent.
func (p *pins) Overlays(ctx context.Context, r kit.Repo, snap store.Snapshot, d core.DocUID, content core.ContentOID, page store.Page) ([]gen.ReaderOverlay, store.Cursor, error) { //nolint:gocritic // hugeParam: kit.OverlayProvider passes the snapshot by value.
	offset, err := strconv.Atoi(string(page.Cursor))
	if page.Cursor != "" && (err != nil || offset < 0) {
		return nil, "", fmt.Errorf("%w: cursor", store.ErrInvalidCursor)
	}
	cr, err := claimReader(r)
	if err != nil {
		return nil, "", err
	}
	recs, err := claimsOf(ctx, cr, content, d)
	if err != nil || len(recs) == 0 {
		return nil, "", err
	}
	rec, err := docIn(ctx, r, &snap, d)
	if err != nil || rec.Content != content {
		return nil, "", nil //nolint:nilerr // the pins belong to another version of the document, or it left the snapshot
	}
	st, err := loadStates(ctx, cr, snap.Key, d)
	if err != nil {
		return nil, "", err
	}
	rd, err := render(ctx, r, &snap, &rec)
	if err != nil {
		return nil, "", err
	}
	out := []gen.ReaderOverlay{}
	for i := range recs {
		c := &recs[i]
		block := rd.blockAtOffset(c.StartByte)
		if block == "" || c.StartByte >= len(rd.data) {
			continue
		}
		status, basis := st.statusOf(c)
		out = append(out, gen.ReaderOverlay{
			OverlayKind: gen.OverlayKindClaim, BlockID: block, Range: rangeOf(rd.data, c.StartByte, c.EndByte), Basis: basis,
			ClaimID: makeID(r.ID().String(), d, content, c.ClaimKey, c.Ordinal), ClaimStatus: status, Resolved: true, Label: label(c.Text),
		})
	}
	offset = min(offset, len(out))
	out = out[offset:]
	var next store.Cursor
	if page.Limit > 0 && len(out) > page.Limit {
		out, next = out[:page.Limit], store.Cursor(strconv.Itoa(offset+page.Limit))
	}
	return out, next, nil
}

// label is the claim text cut to a short VoiceOver label.
func label(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return text
}

// getOp is claims.get: the evidence card of one claim.
func getOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ClaimsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	id, err := parseID(p.ClaimID)
	if err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, id.repo)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	cr, err := claimReader(r)
	if err != nil {
		return nil, err
	}
	recs, err := claimsOf(ctx, cr, id.content, id.doc)
	if err != nil {
		return nil, err
	}
	var c *store.ClaimRecord
	for i := range recs {
		if recs[i].Ordinal == id.ordinal && recs[i].ClaimKey == id.key {
			c = &recs[i]
			break
		}
	}
	if c == nil {
		return nil, fmt.Errorf("%w: claim %s", store.ErrNotFound, p.ClaimID)
	}
	snaps, err := snapshots(ctx, r)
	if err != nil {
		return nil, err
	}
	var snap store.Snapshot
	var rec store.SnapshotDocumentRecord
	found := false
	for i := range snaps {
		if at, err := docIn(ctx, r, &snaps[i], id.doc); err == nil && at.Content == id.content {
			snap, rec, found = snaps[i], at, true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: no snapshot shows the document of claim %s as it was", store.ErrNotFound, p.ClaimID)
	}
	rd, err := render(ctx, r, &snap, &rec)
	if err != nil {
		return nil, err
	}
	block := rd.blockAtOffset(c.StartByte)
	if block == "" {
		return nil, fmt.Errorf("%w: claim %s has no block", store.ErrNotFound, p.ClaimID)
	}
	st, err := loadStates(ctx, cr, snap.Key, id.doc)
	if err != nil {
		return nil, err
	}
	status, _ := st.statusOf(c)
	d := &gen.ClaimDetail{
		ClaimID: p.ClaimID, DocUID: id.doc.String(), BlockID: block, Range: rangeOf(rd.data, c.StartByte, c.EndByte), Text: c.Text,
		Status: status, Strength: strengthOf(c.Assertion),
		SupportedBy: []gen.EvidenceRef{}, WhatChanged: []gen.ChangeFact{}, ChangedHunks: []gen.DiffHunk{},
		Actions: []gen.ClaimActionMapping{
			{Action: gen.ClaimActionStillTrue, Sets: gen.FindingJudgmentVerifiedCorrect},
			{Action: gen.ClaimActionWrongNow, Sets: gen.FindingJudgmentConfirmed},
			{Action: gen.ClaimActionDescribesPast, Sets: gen.FindingJudgmentHistorical},
		},
		RefutationPrefill: gen.RefutationPrefill{Subject: c.Subject, Predicate: c.Predicate, Object: c.Object},
	}
	if d.Strength == gen.AssertionStrengthHedged && len(c.HedgeCues) > 0 {
		d.Hedge = c.HedgeCues[0]
	}
	if c.EpistemicLabel != "" {
		d.EpistemicLabel = &gen.EpistemicLabel{RepoLabel: c.EpistemicLabel, MapsTo: d.Strength}
	}
	if err := fillEvidence(ctx, cr, snap.Key, c, d); err != nil {
		return nil, err
	}
	led, err := ledgerSnapshot(ctx, call.Runtime, r.ID())
	if err != nil {
		return nil, err
	}
	rows := led.Rows()
	if rf, ok := st.refuted[ref{c.ClaimKey, c.Ordinal}]; ok {
		d.Refutation = refutationOf(rows.Refutations, rf.RefutationID)
	}
	// A claim not checked yet shows no seal borrowed from a document-wide verification: "verified at <commit>" next to
	// "not checked yet" would contradict itself. Only a verification of this very claim counts.
	d.LastVerified = verificationOf(rows.Verifications, id.doc.String(), c.ClaimKey, status == gen.ClaimStatusAiUnchecked)
	if d.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return d, nil
}

// fillEvidence adds the claim's evidence rows: supporting and mentioning ones as SUPPORTED BY chips, contradicting
// ones as WHAT CHANGED facts.
func fillEvidence(ctx context.Context, cr store.ClaimReader, key store.SnapshotKey, c *store.ClaimRecord, d *gen.ClaimDetail) error {
	cref := store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}
	rows, err := allPages(func(p store.Page) ([]store.ClaimEvidenceRecord, store.Cursor, error) {
		return cr.Evidence(ctx, key, cref, p)
	})
	if err != nil {
		return err
	}
	for i := range rows {
		e := &rows[i]
		ev := evidenceRef(e)
		if e.Stance == "contradicts" {
			d.WhatChanged = append(d.WhatChanged, gen.ChangeFact{Text: "Contradicted by " + ev.Label, Basis: ev.Basis})
			continue
		}
		d.SupportedBy = append(d.SupportedBy, ev)
	}
	return nil
}

// evidenceRef is the chip of one evidence row. The kind maps from the engine's evidence kinds; the basis follows
// the tier (direct observed, structural inferred, semantic hypothesis) and a verification is judged.
func evidenceRef(e *store.ClaimEvidenceRecord) gen.EvidenceRef {
	ev := &e.Evidence
	ref := gen.EvidenceRef{Kind: gen.EvidenceKindFile, Path: ev.Path, Commit: ev.CommitOID}
	switch ev.Kind {
	case engine.EvidenceSymbolMatch:
		ref.Kind, ref.Symbol = gen.EvidenceKindSymbol, ev.SymbolKey
	case engine.EvidenceLiteralMatch:
		ref.Kind = gen.EvidenceKindLiteral
	case engine.EvidenceCommitMessage:
		ref.Kind = gen.EvidenceKindCommit
	case engine.EvidenceVerification:
		ref.Kind = gen.EvidenceKindVerification
	case engine.EvidenceFact, engine.EvidenceFrontmatter, engine.EvidenceAICitation:
		ref.Kind = gen.EvidenceKindFact
	case engine.EvidenceAgentEvent:
		ref.Kind = gen.EvidenceKindSession
	}
	switch {
	case e.Layer == engine.L2 && ev.Kind == engine.EvidenceVerification:
		ref.Basis = gen.BasisJudged
	case e.Tier == engine.Structural:
		ref.Basis = gen.BasisInferred
	case e.Tier == engine.Semantic:
		ref.Basis = gen.BasisHypothesis
	default:
		ref.Basis = gen.BasisObserved
	}
	if ev.StartLine > 0 {
		ref.LineStart, ref.LineEnd = int64(ev.StartLine), int64(max(ev.EndLine, ev.StartLine))
	}
	ref.Label = evidenceLabel(ev)
	return ref
}

func evidenceLabel(ev *engine.Evidence) string {
	switch {
	case ev.Path != "" && ev.StartLine > 0:
		return ev.Path + ":" + strconv.Itoa(ev.StartLine)
	case ev.Path != "":
		return ev.Path
	case ev.SymbolKey != "":
		return ev.SymbolKey
	case ev.Excerpt != "":
		return label(ev.Excerpt)
	}
	return string(ev.Kind)
}

// refutationOf is the in-force ledger refutation with id, nil when it is gone or revoked.
func refutationOf(rows []ledgerview.Refutation, id string) *gen.RefutationInfo {
	for i := range rows {
		r := &rows[i]
		if r.ID != id || r.RevokedAt > 0 {
			continue
		}
		return &gen.RefutationInfo{
			Reason: r.Reason, CorrectStatement: r.CorrectStatement, By: actorOf(r.ActorKind), At: time.UnixMilli(r.At).UTC(),
		}
	}
	return nil
}

// verificationOf is the newest verification of the claim, else of the whole document (unless ownOnly); nil when there
// is none.
func verificationOf(rows []ledgerview.Verification, docUID, claimKey string, ownOnly bool) *gen.VerificationStamp {
	var best *ledgerview.Verification
	for i := range rows {
		v := &rows[i]
		if v.DocID != docUID || v.SectionAnchor != "" || (v.ClaimKey != "" && v.ClaimKey != claimKey) || (ownOnly && v.ClaimKey == "") {
			continue
		}
		// A claim's own verification beats a document-wide one; among equals the newest wins.
		if best == nil || (v.ClaimKey != "" && best.ClaimKey == "") || (v.ClaimKey == best.ClaimKey && v.At > best.At) {
			best = v
		}
	}
	if best == nil {
		return nil
	}
	return &gen.VerificationStamp{Commit: best.VerifiedCommitOID, VerifiedAt: time.UnixMilli(best.At).UTC(), By: actorOf(best.ActorKind)}
}

// actorOf is the displayed actor of a ledger row: the user's own rows say "you".
func actorOf(k ledgerview.ActorKind) gen.ActorInfo {
	switch k {
	case ledgerview.Agent:
		return gen.ActorInfo{Kind: gen.ActorKindAgent, Name: "an agent"}
	case ledgerview.Companion:
		return gen.ActorInfo{Kind: gen.ActorKindCompanion, Name: "you", IsYou: true}
	}
	return gen.ActorInfo{Kind: gen.ActorKindHuman, Name: "you", IsYou: true}
}
