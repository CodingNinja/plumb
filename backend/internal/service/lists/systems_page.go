package lists

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// fillPage adds what the System page shows beyond its members (APP_DESIGN 4.5.5; decisions/b2-24-system-page.md):
// the list's facts, the documents' scores, the source of truth and its competitors, the quoted paragraph, validity,
// claims at risk, code, instructions, recent changes, known non-facts and the capsule. Every part is bounded.
func (t *snapTable) fillPage(ctx context.Context, sr store.SubsystemReader, snap *store.Snapshot, rec *store.SubsystemRecord, out *gen.SystemsGetResult, off []string) error {
	f, err := t.factsOf(ctx, sr, rec)
	if err != nil {
		return err
	}
	addFacts(&out.System, f, off)
	for i := range out.Documents {
		d := &out.Documents[i]
		if doc := t.docs[d.DocUID]; doc != nil {
			d.Intent, d.Lifecycle = doc.Intent, doc.LifecycleBase
			d.Title = t.docTitle(ctx, doc.Content)
		}
		if s := t.scores[d.DocUID]; s != nil && t.scored {
			d.Freshness, d.Validity = string(s.Band), string(s.Validity)
		}
	}
	for i := range out.Decisions {
		if e, ok := t.effective[out.Decisions[i].Key]; ok && e.Status != "" {
			out.Decisions[i].Status = string(e.Status)
		}
	}
	if t.scored {
		for _, d := range f.members {
			switch t.scores[d.Doc.String()].Validity {
			case store.ValidityVerifiedCurrent:
				out.ValidDocuments++
				out.CheckedDocuments++
			case store.ValidityUnknown, "":
			default:
				out.CheckedDocuments++
			}
		}
	}
	if f.sot != nil {
		t.fillSource(ctx, f.sot, sureSystemOf(rec), out)
	} else if f.sotNote != "" {
		out.SourceOfTruthNote, out.SummaryNote = f.sotNote, f.sotNote
	}
	if err := t.fillClaims(ctx, f, out); err != nil {
		return err
	}
	if err := t.fillActivity(ctx, f, out); err != nil {
		return err
	}
	for _, x := range t.instructionFiles(rec) {
		out.Instructions = append(out.Instructions, gen.SystemInstruction{DocUID: docUID(x.doc), Path: x.doc.Path.String(), Rules: int64(x.rules), Conflicts: x.conflicts})
	}
	return t.fillCapsule(ctx, snap, rec, out)
}

// fillSource sets the source-of-truth card and the quoted paragraph (only when the shared rule allows it; else
// SummaryNote says why not).
func (t *snapTable) fillSource(ctx context.Context, s *sourceFacts, sys sureSystem, out *gen.SystemsGetResult) {
	src := t.source(s.doc)
	for _, d := range s.supersedes {
		src.Supersedes = append(src.Supersedes, d.Path.String())
	}
	out.SourceOfTruth = &src
	for _, d := range s.competing {
		out.Competing = append(out.Competing, t.source(d))
	}
	if c, err := t.readers.Contents.Content(ctx, s.doc.Content); err == nil && c.FirstParagraph != "" {
		sd := sureDocOf(s.doc)
		sd.chosen = s.chosen
		if ok, note := decideSummary(sys, sd, c.FirstParagraph); ok {
			out.Summary = &gen.SystemSummary{Text: c.FirstParagraph, DocUID: docUID(s.doc), Path: s.doc.Path.String()}
		} else {
			out.SummaryNote = note
		}
	}
}

// source is one document of the source-of-truth card: observed when a person verified it, else inferred.
func (t *snapTable) source(d *store.SnapshotDocumentRecord) gen.SystemSource {
	src := gen.SystemSource{DocUID: docUID(d), Path: d.Path.String(), Basis: "inferred"}
	if s := t.scores[d.Doc.String()]; s != nil {
		src.Freshness = string(s.Band)
	}
	if v, ok := t.verified[d.Doc.String()]; ok {
		src.Basis = "observed"
		src.VerifiedAt = time.UnixMilli(v.At).UTC()
		src.VerifiedCommit = shortOID(v.VerifiedCommitOID)
	}
	return src
}

func shortOID(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

// fillClaims lists the drifted and contradicted claims of the first claimDocs member documents, with the heading
// anchor and first line of each claim's section and the code it was checked against.
func (t *snapTable) fillClaims(ctx context.Context, f *systemFacts, out *gen.SystemsGetResult) error {
	if !t.scored {
		return nil
	}
	cr := t.readers.Claims
	for i, d := range f.members {
		if i >= claimDocs || len(out.ClaimsAtRisk) >= claimsCap {
			break
		}
		states, _, err := cr.States(ctx, t.key, store.ClaimStateFilter{States: []store.ClaimState{store.StateDrifted, store.StateContradicted}, Doc: d.Doc}, store.Page{Limit: claimsCap})
		if err != nil {
			return err
		}
		if len(states) == 0 {
			continue
		}
		type ref struct {
			key string
			ord int
		}
		at := map[ref]store.ClaimState{}
		for _, s := range states {
			at[ref{s.Claim.ClaimKey, s.Claim.Ordinal}] = s.State
		}
		claims, err := capped(claimsCap*8, func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return cr.ClaimsOfDoc(ctx, d.Content, d.Doc, p)
		})
		if err != nil {
			return err
		}
		secs, err := capped(store.MaxLimit*5, func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
			return t.readers.Contents.Sections(ctx, d.Content, p)
		})
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		for j := range claims {
			c := &claims[j]
			state, ok := at[ref{c.ClaimKey, c.Ordinal}]
			if !ok {
				continue
			}
			row := gen.SystemClaim{DocUID: docUID(d), Path: d.Path.String(), Text: c.Text, State: string(state)}
			if k := slices.IndexFunc(secs, func(s store.SectionRecord) bool { return s.Ordinal == c.SectionOrdinal }); k >= 0 {
				row.Anchor, row.Line = secs[k].Anchor, int64(secs[k].StartLine)
			}
			ev, _, err := cr.Evidence(ctx, t.key, store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}, store.Page{Limit: 4})
			if err == nil && len(ev) > 0 && ev[0].Evidence.Path != "" {
				row.EvidencePath, row.EvidenceLine = ev[0].Evidence.Path, int64(max(ev[0].Evidence.StartLine, 0))
			}
			out.ClaimsAtRisk = append(out.ClaimsAtRisk, row)
			if len(out.ClaimsAtRisk) >= claimsCap {
				break
			}
		}
	}
	return nil
}

// fillActivity reads the newest revisions of the most recently changed member documents (activityDocs of them,
// activityRevs each): document changes per day for the activitydays up to the run's as_of, the newest changes, and
// when a document last changed. It never walks the history.
func (t *snapTable) fillActivity(ctx context.Context, f *systemFacts, out *gen.SystemsGetResult) error {
	docs := slices.Clone(f.members)
	slices.SortStableFunc(docs, func(a, b *store.SnapshotDocumentRecord) int {
		return cmp.Compare(t.age(a), t.age(b))
	})
	if len(docs) > activityDocs {
		docs = docs[:activityDocs]
	}
	end := t.asOf.UTC()
	start := end.Add(-activityDays * dayLen)
	days := make([]int64, activityDays)
	var all []store.RevisionRecord
	for _, d := range docs {
		revs, _, err := t.readers.Documents.Revisions(ctx, d.Doc, store.Page{Limit: activityRevs})
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		for i := range revs {
			at := revs[i].CommitTime
			if at.After(end) {
				continue
			}
			all = append(all, revs[i])
			if at.After(start) {
				days[min(int(at.Sub(start)/dayLen), activityDays-1)]++
			}
		}
	}
	slices.SortStableFunc(all, func(a, b store.RevisionRecord) int { return b.CommitTime.Compare(a.CommitTime) })
	if len(all) > 0 {
		out.LastDocChangeAt = all[0].CommitTime.UTC()
	}
	for i := 0; i < len(all) && len(out.Recent) < recentCap; i++ {
		rv := &all[i]
		out.Recent = append(out.Recent, gen.SystemChange{At: rv.CommitTime.UTC(), DocUID: rv.Doc.String(), Path: rv.Path.String(), Commit: shortOID(rv.Commit.String())})
	}
	if len(all) > 0 {
		out.Activity, out.ActivityThrough = days, end
	}
	return nil
}

// age is how many days ago a document's baseline was; documents without a score sort last.
func (t *snapTable) age(d *store.SnapshotDocumentRecord) float64 {
	if s := t.scores[d.Doc.String()]; s != nil && t.scored {
		return s.AgeDays
	}
	return 1e9
}

// fillCapsule sets the code, the known non-facts and the capsule: the one the last index run stored, else one built
// now from the same inputs (get_context does the same).
func (t *snapTable) fillCapsule(ctx context.Context, snap *store.Snapshot, rec *store.SubsystemRecord, out *gen.SystemsGetResult) error {
	in, err := t.inputsOf(ctx, rec, snap.Key.Name)
	if err != nil {
		return err
	}
	eps := slices.Clone(in.EntryPoints)
	slices.SortStableFunc(eps, func(a, b capsule.EntryPoint) int {
		return cmp.Or(-cmp.Compare(a.Inbound, b.Inbound), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	for i := 0; i < len(eps) && i < codeCap; i++ {
		out.Code = append(out.Code, gen.SystemCode{Path: eps[i].Path, Symbol: eps[i].Name, Line: int64(max(eps[i].Line, 0)), Inbound: int64(eps[i].Inbound)})
	}
	for i := 0; i < len(in.Refutations) && i < nonFactsCap; i++ {
		x := &in.Refutations[i]
		nf := gen.SystemNonFact{Statement: joinWords(x.Subject, x.Predicate, x.Object), Correct: x.Correct, Reason: x.Reason}
		if at, err := time.Parse("2006-01-02", x.Date); err == nil {
			nf.At = at
		}
		if nf.Statement != "" {
			out.NonFacts = append(out.NonFacts, nf)
		}
	}
	stored, err := t.views.Capsule(ctx, t.key, rec.Key, capsule.DefaultBudget)
	switch {
	case err == nil && stored.Markdown != "":
		out.Capsule = &gen.SystemCapsule{Markdown: stored.Markdown, TokenEstimate: int64(stored.TokenEstimate), BuiltAt: stored.BuiltAt.UTC()}
	case err == nil || errors.Is(err, store.ErrNotFound):
		c := capsule.Build(in, capsule.DefaultBudget)
		if c.Markdown != "" {
			out.Capsule = &gen.SystemCapsule{Markdown: c.Markdown, TokenEstimate: int64(c.TokenEstimate)}
		}
	default:
		return err
	}
	return nil
}

func joinWords(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += " "
		}
		out += p
	}
	return out
}

// docTitle is the first top-level heading among the document's first sections; "" when there is none or it cannot
// be read (the page then shows the file name).
func (t *snapTable) docTitle(ctx context.Context, content core.ContentOID) string {
	secs, _, err := t.readers.Contents.Sections(ctx, content, store.Page{Limit: 5})
	if err != nil {
		return ""
	}
	for i := range secs {
		if secs[i].Level == 1 && secs[i].Heading != "" {
			return secs[i].Heading
		}
	}
	return ""
}
