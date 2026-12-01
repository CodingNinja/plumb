package shell

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

func (a *Area) worldSummary(repoID string) *world.TodaySummary {
	for i := range a.w.Summaries {
		if a.w.Summaries[i].RepoID == repoID {
			return &a.w.Summaries[i]
		}
	}
	return nil
}

func (a *Area) aiOn(repoID string) bool {
	s := a.worldSummary(repoID)
	return s == nil || s.AIOffNote == ""
}

func isDeadRef(it *itemRec, f *world.Finding) bool {
	return it.Kind == world.ItemFinding && f != nil && f.Rule == "instructions.dead_reference@2"
}

// drifting counts the visible needs-you items that say a source of truth references deleted code, in repos whose
// menu state is Drifting.
func (a *Area) drifting(repoID string) int {
	n := 0
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide != "" || it.Section != world.SectionNeedsYou || (repoID != "" && it.RepoID != repoID) {
			continue
		}
		if r, err := a.repo(it.RepoID); err != nil || r.Menu.State != world.MenuDrifting {
			continue
		}
		if fi, ok := a.findings[it.FindingID]; ok && isDeadRef(it, &a.w.Findings[fi]) {
			n++
		}
	}
	return n
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// headline is the deterministic sentence of APP_DESIGN 4.5.3.
func headline(needs, drifting int) gen.TodayHeadline {
	counts := map[string]int64{"needs_you": int64(needs), "drifting": int64(drifting)}
	switch {
	case drifting > 0:
		return gen.TodayHeadline{
			Template: gen.HeadlineTemplateDrifting, Counts: counts,
			Text: fmt.Sprintf("%d key %s code that was deleted.", drifting, plural(drifting, "document mentions", "documents mention")),
		}
	case needs > 0:
		return gen.TodayHeadline{
			Template: gen.HeadlineTemplateMostlyInPlumb, Counts: counts,
			Text: fmt.Sprintf("%d %s your judgment.", needs, plural(needs, "thing needs", "things need")),
		}
	}
	return gen.TodayHeadline{Template: gen.HeadlineTemplateAllQuiet, Counts: counts, Text: "Nothing needs you today."}
}

// awayDays is how many whole days the demo clock was ahead of the world's as_of when the area started; more than
// three means the user was away (the header becomes "Since you were away").
func (a *Area) awayDays() int {
	return int(a.start.Sub(a.w.Manifest.AsOf) / dayLen)
}

func (a *Area) counts(repoID string) (needs, later int, chips gen.TodayChips, res gen.ResolvedCount) {
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide != "" || (repoID != "" && it.RepoID != repoID) {
			continue
		}
		switch it.Section {
		case world.SectionNeedsYou:
			needs++
			switch it.Kind {
			case world.ItemSessionReceipt:
				chips.Sessions++
			case world.ItemFinding:
				chips.Findings++
			case world.ItemNewDocument:
				chips.NewDocs++
			case world.ItemProposal:
				chips.Proposals++
			case world.ItemConflict, world.ItemInstructionConflict:
				chips.Conflicts++
			}
		case world.SectionLater:
			later++
		case world.SectionResolved:
			res.Total++
			if it.ResolvedBy == "auto" {
				res.Automatic++
			}
		}
	}
	return needs, later, chips, res
}

func (a *Area) todaySummary(repoID string) *gen.TodaySummary {
	needs, later, chips, res := a.counts(repoID)
	s := &gen.TodaySummary{
		RepoID: repoID, Headline: headline(needs, a.drifting(repoID)), Chips: chips, NeedsYouCount: int64(needs), LaterCount: int64(later),
		ResolvedWeek: res, QuietStart: []gen.QuietStart{}, Ai: gen.AIAvailability{Available: a.aiOn(repoID)}, Meta: a.meta(repoID),
	}
	if !s.Ai.Available {
		s.Ai.Reason = gen.AIUnavailableReasonUnsupportedDevice
	}
	for i := range a.w.Repos {
		r := &a.w.Repos[i]
		if repoID != "" && r.ID != repoID {
			continue
		}
		if q := a.quietStart(r); q != nil {
			s.QuietStart = append(s.QuietStart, *q)
		}
	}
	if days := a.awayDays(); days > 3 {
		s.Headline = gen.TodayHeadline{
			Template: gen.HeadlineTemplateSinceAway, Counts: s.Headline.Counts,
			Text: fmt.Sprintf("Since you were away (%d days)", days),
		}
		s.SinceAway = &gen.SinceAway{Days: int64(days), Text: a.awayText(repoID, needs, res)}
	}
	if needs == 0 {
		s.Overview = a.overview(repoID)
	}
	return s
}

func (a *Area) awayText(repoID string, needs int, res gen.ResolvedCount) string {
	docs, sessions := 0, 0
	cut := a.w.Manifest.AsOf.Add(-7 * dayLen)
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if (repoID == "" || d.RepoID == repoID) && d.LastChange.At.After(cut) {
			docs++
		}
	}
	for i := range a.w.Sessions {
		if s := &a.w.Sessions[i]; (repoID == "" || s.RepoID == repoID) && s.Start.After(cut) {
			sessions++
		}
	}
	return fmt.Sprintf("%d %s changed, %d agent %s, %d resolved (%d automatically). %d %s you.", docs, plural(docs, "doc", "docs"),
		sessions, plural(sessions, "session", "sessions"), res.Total, res.Automatic, needs, plural(needs, "needs", "need"))
}

func (a *Area) overview(repoID string) *gen.TodayOverview {
	o := &gen.TodayOverview{SourcesOfTruth: []gen.OverviewSource{}, KnowledgeChanges: []gen.KnowledgeChange{}, Systems: []gen.SystemCoverage{}}
	cut := a.w.Manifest.AsOf.Add(-7 * dayLen)
	byIntent := map[string][2]int{} // intent -> [docs, fresh]
	var order []string
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.Deleted || (repoID != "" && d.RepoID != repoID) || (repoID == "" && d.RepoID != a.w.Repos[0].ID) {
			continue
		}
		ref, _ := a.docRef(d.ID)
		if d.Authority.Label == world.AuthSourceOfTruth && len(o.SourcesOfTruth) < 4 {
			health := gen.SourceHealthOk
			if d.Freshness.Band == world.BandDrifting {
				health = gen.SourceHealthDrifting
			}
			o.SourcesOfTruth = append(o.SourcesOfTruth, gen.OverviewSource{Area: d.Title, Doc: &ref, Health: health, Detail: d.Authority.Reason})
		}
		if d.LastChange.At.After(cut) && len(o.KnowledgeChanges) < 5 {
			o.KnowledgeChanges = append(o.KnowledgeChanges, gen.KnowledgeChange{At: d.LastChange.At.UTC(), Doc: ref, Text: d.LastChange.Subject, Basis: gen.BasisObserved})
		}
		c, ok := byIntent[d.Intent.Value]
		if !ok {
			order = append(order, d.Intent.Value)
		}
		c[0]++
		if d.Freshness.Band == world.BandFresh || d.Freshness.Band == world.BandExempt {
			c[1]++
		}
		byIntent[d.Intent.Value] = c
	}
	for _, k := range order {
		c := byIntent[k]
		band := gen.FreshnessBandFresh
		if c[1]*2 < c[0] {
			band = gen.FreshnessBandDrifting
		}
		o.Systems = append(o.Systems, gen.SystemCoverage{System: strings.ReplaceAll(k, "_", " "), Coverage: float64(c[1]) / float64(c[0]), Freshness: band})
		if len(o.Systems) == 6 {
			break
		}
	}
	return o
}

// TodayGet implements gen.ShellHandlers.
func (h *handlers) TodayGet(_ context.Context, _ *gen.Principal, p *gen.TodayGetParams) (*gen.TodaySummary, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.RepoID != "" {
		if _, err := a.repo(p.RepoID); err != nil {
			return nil, err
		}
	}
	return a.todaySummary(p.RepoID), nil
}

func chipKinds(c gen.TodayChip) []string {
	switch c {
	case gen.TodayChipSessions:
		return []string{world.ItemSessionReceipt}
	case gen.TodayChipFindings:
		return []string{world.ItemFinding}
	case gen.TodayChipNewDocs:
		return []string{world.ItemNewDocument}
	case gen.TodayChipProposals:
		return []string{world.ItemProposal}
	case gen.TodayChipConflicts:
		return []string{world.ItemConflict, world.ItemInstructionConflict}
	}
	return nil
}

// TodayList implements gen.ShellHandlers. The cursor is the position after the last item of the previous page in
// the area's stable item order, so triage between two pages never skips or repeats an item.
func (h *handlers) TodayList(_ context.Context, _ *gen.Principal, p *gen.TodayListParams) (*gen.TodayListResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.RepoID != "" {
		if _, err := a.repo(p.RepoID); err != nil {
			return nil, err
		}
	}
	var kinds []string
	for _, c := range p.Chips {
		kinds = append(kinds, chipKinds(c)...)
	}
	start, limit, err := pageOf(p.Cursor, p.Limit, len(a.st.items))
	if err != nil {
		return nil, err
	}
	res := &gen.TodayListResult{Section: p.Section, Items: []gen.TodayItem{}, Meta: a.meta(p.RepoID)}
	ai := a.aiOn(p.RepoID)
	for i := start; i < len(a.st.items); i++ {
		it := &a.st.items[i]
		if it.hide != "" || it.Section != string(p.Section) || (p.RepoID != "" && it.RepoID != p.RepoID) {
			continue
		}
		if len(kinds) > 0 && !slices.Contains(kinds, it.Kind) {
			continue
		}
		if len(res.Items) == limit {
			res.NextCursor = strconv.Itoa(i)
			break
		}
		res.Items = append(res.Items, a.todayItem(it, ai))
	}
	return res, nil
}

func actions(it *itemRec) []gen.TodayAction {
	m := map[string]gen.TodayAction{
		"C": gen.TodayActionConfirm, "V": gen.TodayActionVerifiedCorrect, "E": gen.TodayActionIntentional, "X": gen.TodayActionDismiss,
		"Mark session reviewed": gen.TodayActionMarkSessionReviewed, "Keep": gen.TodayActionKeep,
		"Mark Working notes": gen.TodayActionMarkWorkingNotes, "Mark superseded by…": gen.TodayActionMarkSupersededBy,
		"Archive candidate": gen.TodayActionArchiveCandidate, "Mark Historical": gen.TodayActionMarkDocHistorical,
		"Finding only": gen.TodayActionFindingOnly,
	}
	out := []gen.TodayAction{}
	for _, l := range it.Actions {
		if act, ok := m[l]; ok {
			out = append(out, act)
		}
	}
	if len(out) == 0 && it.Section != world.SectionResolved {
		out = append(out, gen.TodayActionDone, gen.TodayActionSnooze)
	}
	if it.FindingID != "" && it.Section != world.SectionResolved {
		out = append(out, gen.TodayActionHistorical, gen.TodayActionFixPrompt)
	}
	return out
}

func (a *Area) todayItem(it *itemRec, ai bool) gen.TodayItem {
	repoName := ""
	if r, err := a.repo(it.RepoID); err == nil {
		repoName = r.Name
	}
	out := gen.TodayItem{
		ItemID: it.ID, Kind: itemKind(it.Kind), RepoID: it.RepoID, RepoName: repoName, Title: it.Title,
		Evidence: evLines(it.Evidence), CreatedAt: it.CreatedAt.UTC(), QuickActions: actions(it), Peeks: []gen.PeekExcerpt{},
		Unread: it.CreatedAt.After(a.w.Manifest.AsOf.Add(-dayLen)), FindingID: it.FindingID,
	}
	if ref, ok := a.docRef(it.SubjectID); ok {
		out.Subject = &ref
	}
	if len(it.Evidence) > 0 {
		out.StrongestEvidence = new(evLine(new(strongest(it.Evidence))))
	}
	if it.Suggestion != "" {
		out.Suggestion = &gen.Suggestion{Text: it.Suggestion, Basis: gen.BasisInferred}
	}
	if ai {
		out.AiPending = it.AIPending
		if len(out.Evidence) > 0 {
			out.Hypothesis = hypothesis(it.AI, out.Evidence[0].Evidence)
		}
	}
	if fi, ok := a.findings[it.FindingID]; ok {
		f := &a.w.Findings[fi]
		out.Severity = gen.Severity(f.Severity)
		out.Label = stateWord(a.findingState(f).State)
		out.SubjectText = f.Summary
	}
	if it.FromDevice != "" {
		out.Phone = &gen.PhoneRequest{Device: it.FromDevice, Text: it.Title, FindingID: it.FindingID}
	}
	if se, ok := a.w.Session(it.SessionID); ok && it.Kind == world.ItemSessionReceipt {
		out.Receipt = a.receipt(se)
		out.Actor = &gen.ActorInfo{Kind: gen.ActorKindAgent, Name: se.Agent}
	}
	return out
}

func stateWord(s string) string {
	switch s {
	case "":
		return ""
	case "confirmed":
		return "Checked"
	case "suspected":
		return "Possible"
	case "historical":
		return "History"
	case "intentional_exception":
		return "Intentional"
	case "dismissed":
		return "Dismissed"
	case "verified_correct":
		return "Verified"
	case "resolved":
		return "Fixed"
	}
	w := strings.ReplaceAll(s, "_", " ")
	return strings.ToUpper(w[:1]) + w[1:]
}

func (a *Area) receipt(se *world.Session) *gen.SessionReceipt {
	rc := &gen.SessionReceipt{
		SessionID: se.ID, Agent: se.Agent, Branch: se.Branch, StartedAt: se.Start.UTC(), EndedAt: se.End.UTC(),
		Commits: int64(len(se.Commits)), DocsRead: int64(len(se.Reads)), Entries: []gen.ReceiptEntry{}, StaleReads: []gen.StaleRead{},
		CouldNotVerify: append([]string{}, se.CouldntVerify...),
	}
	if se.Live || se.End.IsZero() {
		rc.EndedAt = time.Time{}
	}
	for i := range a.w.Repos {
		w := &a.w.Repos[i]
		if w.ID != se.RepoID {
			continue
		}
		for _, wt := range w.Worktrees {
			if wt.Branch == se.Branch {
				rc.Worktree = wt.Name
			}
		}
	}
	for i := range se.Docs {
		d := &se.Docs[i]
		ref, ok := a.docRef(d.DocID)
		if !ok {
			continue
		}
		e := gen.ReceiptEntry{Doc: ref, SessionArtifact: d.Artifact, Facts: []gen.ChangeFact{}, Intent: gen.Intent(d.Intent), Lifecycle: gen.Lifecycle(d.Lifecycle)}
		switch d.Change {
		case "NEW":
			e.Change = gen.ReceiptChangeNew
			rc.DocsAdded++
		case "DEL":
			e.Change = gen.ReceiptChangeDeleted
		default:
			e.Change = gen.ReceiptChangeChanged
			rc.DocsChanged++
		}
		if d.ChangeFact != "" {
			e.Facts = append(e.Facts, gen.ChangeFact{Text: d.ChangeFact, Basis: gen.BasisObserved})
		}
		rc.Entries = append(rc.Entries, e)
	}
	for i := range se.Reads {
		r := &se.Reads[i]
		if r.Findings == 0 {
			continue
		}
		if ref, ok := a.docRef(r.DocID); ok {
			rc.StaleReads = append(rc.StaleReads, gen.StaleRead{Doc: ref, Reason: r.Note})
		}
	}
	rc.StaleReadCount = int64(len(rc.StaleReads))
	if s := a.st.live[se.ID]; s != nil && !s.Live {
		rc.EndedAt = s.EndedAt // the demo timer ended this session
		if se.Gate == "pending" || se.Gate == "" {
			rc.Gate = &gen.SessionGate{Result: gen.GateResultWarn, Summary: "Gate warned: docs that reference the changed code did not change."}
		}
	}
	switch se.Gate {
	case "pass":
		rc.Gate = &gen.SessionGate{Result: gen.GateResultPass, Summary: "Gate passed."}
	case "warn":
		rc.Gate = &gen.SessionGate{Result: gen.GateResultWarn, Summary: "Gate warned: docs did not follow the code."}
	case "fail":
		rc.Gate = &gen.SessionGate{Result: gen.GateResultFail, Summary: "Gate failed."}
	}
	return rc
}

// TodayAck implements gen.ShellHandlers.
func (h *handlers) TodayAck(_ context.Context, _ *gen.Principal, p *gen.TodayAckParams) (*gen.JudgmentResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	var reason gen.TodayRemovalReason
	var until time.Time
	switch p.Mode {
	case gen.AckModeDone, gen.AckModeSessionReviewed:
		reason = gen.TodayRemovalReasonAcknowledged
	case gen.AckModeSnooze:
		reason = gen.TodayRemovalReasonSnoozed
		until = p.Until.UTC()
		if until.IsZero() {
			until = now.Add(dayLen)
		}
		if !until.After(now) {
			return nil, invalidParams("until must be in the future")
		}
	}
	var recs []*itemRec
	for _, id := range p.ItemIds {
		i, ok := a.st.itemIdx[id]
		if !ok || a.st.items[i].hide != "" || a.st.items[i].Section == world.SectionResolved {
			return nil, notFound("item", id)
		}
		it := &a.st.items[i]
		if p.Mode == gen.AckModeSessionReviewed && it.Kind != world.ItemSessionReceipt {
			return nil, invalidParams("session_reviewed applies to session receipts: " + id)
		}
		recs = append(recs, it)
	}
	res := &gen.JudgmentResult{Applied: []gen.AppliedJudgment{}}
	var ids []string
	for _, it := range recs {
		it.hide, it.until = string(reason), until
		if p.Mode == gen.AckModeSessionReviewed && it.SessionID != "" {
			a.st.reviewed[it.SessionID] = true
		}
		ids = append(ids, it.ID)
		res.Applied = append(res.Applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetTodayItem, TargetID: it.ID, Effect: string(reason)})
	}
	undo := func() error { return a.undoHide(ids) }
	j := a.h.Judgments().Record("today_ack", ids, undo)
	res.JudgmentID = j.ID
	a.st.judged = append(a.st.judged, j.ID)
	a.publishRemoved(recs, reason)
	return res, nil
}

// undoHide shows the items again and says so.
func (a *Area) undoHide(ids []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var recs []*itemRec
	for _, id := range ids {
		if i, ok := a.st.itemIdx[id]; ok && a.st.items[i].hide != "" {
			a.st.items[i].hide, a.st.items[i].until = "", time.Time{}
			recs = append(recs, &a.st.items[i])
		}
	}
	a.publishAdded(recs)
	return nil
}
