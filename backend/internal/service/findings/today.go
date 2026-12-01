package findings

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/ai"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// findingKeyPrefix starts the attention item key of a finding ("finding:<fingerprint>", 10.12).
const findingKeyPrefix = attention.KindFinding + ":"

// week is the window of the "resolved this week" count.
const week = 7 * 24 * time.Hour

// entry is one Today item of a repository with what orders and files it.
type entry struct {
	item     gen.TodayItem
	priority float64
	section  gen.TodaySection
	chip     gen.TodayChip
	markedAt time.Time // when the human closed it, for the resolved section
	held     bool      // the engine held it back during the repository's quiet start
}

// openSnapshot is the snapshot Today reads for r: the working copy when it is on a branch other than the default
// one, else the default branch (kit.OpenScope, the one place that decides, so the Mac app, the iPhone reader and
// MCP agree).
func openSnapshot(ctx context.Context, r kit.Repo) (store.Snapshot, error) {
	_, snap, err := kit.OpenScope(ctx, r)
	return snap, err
}

// queueOf is a repository's Today queue: the attention items of the snapshot it opens on (openSnapshot), filed by the human's marks
// (acknowledged, done and reviewed ones are resolved, a snooze that has not run out is later) and ordered by
// priority. A repository without an indexed snapshot has an empty queue.
func queueOf(ctx context.Context, rt kit.Runtime, r kit.Repo) ([]entry, error) {
	snap, err := openSnapshot(ctx, r)
	if errors.Is(err, store.ErrNotFound) {
		return extraEntries(ctx, rt, r.ID())
	}
	if err != nil {
		return nil, err
	}
	fr, err := findingReader(r)
	if err != nil {
		return nil, err
	}
	v, err := loadView(ctx, rt, r, fr, snap.Key)
	if err != nil {
		return nil, err
	}
	marks := newestMarks(v.led.Human())
	var out []entry
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		items, next, err := fr.AttentionItems(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		recs := findingsOfPage(ctx, fr, snap.Key, items)
		for i := range items {
			e := entry{item: todayItem(ctx, r, fr, v, snap.Key, &items[i], recs), priority: items[i].Priority}
			e.chip = chipOf(e.item.Kind)
			mark := marks[items[i].ItemKey]
			var p payload
			_ = json.Unmarshal([]byte(items[i].Payload), &p) // an unreadable payload has no list: the item stays under needs you
			e.section, e.markedAt = sectionOf(&mark, v.now, p.List)
			e.held = p.Held
			out = append(out, e)
		}
		if next == "" {
			extra, err := extraEntries(ctx, rt, r.ID())
			if err != nil {
				return nil, err
			}
			return append(out, extra...), nil
		}
		page.Cursor = next
	}
}

// newestMarks is the newest human mark of each item.
func newestMarks(l *ledgerview.Snapshot) map[string]ledgerview.AttentionMark {
	out := map[string]ledgerview.AttentionMark{}
	for _, m := range l.Rows().AttentionMarks {
		if cur, ok := out[m.ItemKey]; !ok || m.At >= cur.At {
			out[m.ItemKey] = m
		}
	}
	return out
}

// sectionOf files an item by its newest mark; with no mark that applies, by the list the attention engine chose
// ("later" is the engine's quiet start and daily budget; anything else, or none, is needs you). A person's kept or
// flagged mark always wins over the engine's "later".
func sectionOf(m *ledgerview.AttentionMark, now time.Time, list string) (gen.TodaySection, time.Time) {
	at := time.UnixMilli(m.At).UTC()
	switch store.AttentionMark(m.Mark) {
	case store.MarkAcknowledged, store.MarkDone, store.MarkSessionReviewed:
		return gen.TodaySectionResolved, at
	case store.MarkSnoozed:
		// No until: snoozed until the item changes (the change detection is M5's, so it stays in LATER until then).
		if m.Until == 0 || m.Until > now.UnixMilli() {
			return gen.TodaySectionLater, time.Time{}
		}
	case store.MarkFlaggedForMac, store.MarkKept:
		return gen.TodaySectionNeedsYou, time.Time{}
	}
	if list == attention.ListLater {
		return gen.TodaySectionLater, time.Time{}
	}
	return gen.TodaySectionNeedsYou, time.Time{}
}

// kindOf maps an attention item kind (an open string, 10.12) to the client's card kind. A kind with no card of its own
// is shown as a significant change with its key as the title (S54).
func kindOf(kind string) gen.TodayItemKind {
	switch kind {
	case attention.KindFinding:
		return gen.TodayItemKindFinding
	case attention.KindNewDoc:
		return gen.TodayItemKindNewDocument
	case attention.KindChange:
		return gen.TodayItemKindSignificantChange
	case attention.KindReattach, "conflict":
		return gen.TodayItemKindConflict
	case "session":
		return gen.TodayItemKindSessionReceipt
	case "proposal":
		return gen.TodayItemKindProposal
	case "dejavu":
		return gen.TodayItemKindDejaVu
	}
	return gen.TodayItemKindSignificantChange
}

func chipOf(k gen.TodayItemKind) gen.TodayChip {
	switch k {
	case gen.TodayItemKindFinding:
		return gen.TodayChipFindings
	case gen.TodayItemKindNewDocument, gen.TodayItemKindSignificantChange:
		return gen.TodayChipNewDocs
	case gen.TodayItemKindSessionReceipt:
		return gen.TodayChipSessions
	case gen.TodayItemKindProposal, gen.TodayItemKindDejaVu:
		return gen.TodayChipProposals
	case gen.TodayItemKindConflict, gen.TodayItemKindInstructionConflict:
		return gen.TodayChipConflicts
	case gen.TodayItemKindFlaggedFromPhone, gen.TodayItemKindConfirmFromPhone, gen.TodayItemKindRefutationRederived:
	}
	return gen.TodayChipFindings
}

// payload is the part of an attention item's JSON the card needs; every kind's payload has some of it.
type payload struct {
	Title string `json:"title"`
	Doc   string `json:"doc"`
	DocID string `json:"doc_id"`
	Path  string `json:"path"`
	State string `json:"state"`
	// Reach is the reach the attention engine computed for the document (1 to 100), absent for kinds with no document.
	Reach int `json:"reach"`
	// List is the attention engine's filing ("needs_you" or "later"); Held is true when the quiet start held it back.
	List string `json:"list"`
	Held bool   `json:"held_by_quiet_start"`
}

// findingsOfPage reads every finding the page's items name in one batch (store.FindingBatchReader) instead of one query
// per item. Without a batch reader, or when it fails, the map is empty and todayItem reads each finding itself.
func findingsOfPage(ctx context.Context, fr store.FindingReader, key store.SnapshotKey, items []store.AttentionItem) map[string]store.FindingRecord {
	br, ok := fr.(store.FindingBatchReader)
	if !ok {
		return nil
	}
	var fps []string
	for i := range items {
		if kindOf(items[i].Kind) == gen.TodayItemKindFinding {
			fps = append(fps, strings.TrimPrefix(items[i].ItemKey, findingKeyPrefix))
		}
	}
	recs, err := br.FindingsByFingerprint(ctx, key, fps)
	if err != nil {
		return nil
	}
	return recs
}

// todayItem is the card of one attention item. A finding's card reads the finding itself (evidence, peeks, severity,
// its effective state as the label); any other item's card is its payload.
func todayItem(ctx context.Context, r kit.Repo, fr store.FindingReader, v *view, key store.SnapshotKey, it *store.AttentionItem, recs map[string]store.FindingRecord) gen.TodayItem {
	var p payload
	_ = json.Unmarshal([]byte(it.Payload), &p) // an item is engine-written; one with an unreadable payload is shown by its key
	kind := kindOf(it.Kind)
	name := r.Record().DisplayName
	if name == "" {
		name = r.ID().String()
	}
	out := gen.TodayItem{
		ItemID: makeID(r.ID().String(), it.ItemKey), Kind: kind, RepoID: r.ID().String(), RepoName: name,
		Title: cmp.Or(p.Title, it.ItemKey), Severity: severity(it.Severity), CreatedAt: it.CreatedAt.UTC(), Unread: true,
		Evidence: []gen.EvidenceLine{}, Peeks: []gen.PeekExcerpt{}, QuickActions: []gen.TodayAction{gen.TodayActionDone, gen.TodayActionSnooze},
		Reach: int64(min(max(p.Reach, 0), 100)), // 0 is absent: items stored before reach existed have none
	}
	if doc := cmp.Or(p.DocID, p.Doc); doc != "" {
		out.Subject = &gen.DocRef{DocUID: doc, Path: p.Path}
	}
	if kind != gen.TodayItemKindFinding {
		switch it.Kind {
		case attention.KindNewDoc:
			out.Title = "New document: " + p.Path
		case attention.KindChange:
			out.Title = "Changed: " + p.Path
		}
		return out
	}
	fp := strings.TrimPrefix(it.ItemKey, findingKeyPrefix)
	out.FindingID = makeID(r.ID().String(), fp)
	out.QuickActions = []gen.TodayAction{
		gen.TodayActionConfirm, gen.TodayActionVerifiedCorrect, gen.TodayActionHistorical, gen.TodayActionIntentional,
		gen.TodayActionDismiss, gen.TodayActionFixPrompt,
	}
	out.Label = stateWord(p.State)
	rec, ok := recs[fp]
	if !ok {
		var err error
		if rec, err = fr.Finding(ctx, key, fp); err != nil {
			return out
		}
	}
	e := v.effectiveOf(&rec)
	row := v.row(r.ID().String(), &rec, &e)
	out.Title, out.Severity, out.Label = row.Title, row.Severity, stateWord(string(e.State))
	out.Subject = row.Subject
	out.StrongestEvidence = &row.StrongestEvidence
	out.Evidence = evidenceLines(&rec, new(parseExplanation(rec.Explanation)))
	if len(out.Evidence) == 0 {
		out.Evidence = []gen.EvidenceLine{row.StrongestEvidence}
	}
	out.Peeks = peeks(&rec)
	if s := parseExplanation(rec.Explanation).Suggestion; s != "" {
		out.Suggestion = &gen.Suggestion{Text: s, Basis: gen.BasisInferred}
	}
	return out
}

// stateWord is the card's state label, in the words of design/copy/finding-cards.md ("Checked", "Possible", "Intentional").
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

// queues are the Today queues of the repositories a request names: one, or every registered one.
func queues(ctx context.Context, rt kit.Runtime, repoID string) (all []entry, repos []kit.Repo, err error) {
	if repoID != "" {
		r, err := rt.Repo(ctx, repoID)
		if err != nil {
			return nil, nil, err
		}
		repos = []kit.Repo{r}
	} else {
		for page := (store.Page{Limit: store.MaxLimit}); ; {
			rs, next, err := rt.Repos(ctx, page)
			if err != nil {
				return nil, nil, err
			}
			repos = append(repos, rs...)
			if next == "" {
				break
			}
			page.Cursor = next
		}
	}
	for _, r := range repos {
		q, err := queueOf(ctx, rt, r)
		if err != nil {
			return nil, nil, err
		}
		all = append(all, q...)
	}
	slices.SortStableFunc(all, func(a, b entry) int { return cmp.Compare(b.priority, a.priority) })
	return all, repos, nil
}

// summaryOf is today.get's result over the queues.
func summaryOf(ctx context.Context, rt kit.Runtime, repoID string) (*gen.TodaySummary, error) {
	all, repos, err := queues(ctx, rt, repoID)
	if err != nil {
		return nil, err
	}
	s := &gen.TodaySummary{
		RepoID: repoID, QuietStart: []gen.QuietStart{}, Ai: ai.Availability(ctx, rt, repoID),
		NotComputed: []string{"since_away", "overview"},
	}
	now := rt.Clock().Now()
	for i := range all {
		e := &all[i]
		switch e.section {
		case gen.TodaySectionNeedsYou:
			s.NeedsYouCount++
			addChip(&s.Chips, e.chip)
		case gen.TodaySectionLater:
			s.LaterCount++
		case gen.TodaySectionResolved:
			if now.Sub(e.markedAt) <= week {
				s.ResolvedWeek.Total++
			}
		}
	}
	s.QuietStart = quietStarts(repos, all, now)
	s.Headline = headline(s.NeedsYouCount)
	if s.ChecksIncomplete, err = checksIncomplete(ctx, repos); err != nil {
		return nil, err
	}
	if s.Settling, err = settling(ctx, repos); err != nil {
		return nil, err
	}
	if s.NeedsYouCount == 0 && len(s.ChecksIncomplete) > 0 {
		s.Headline = incompleteHeadline(s.ChecksIncomplete)
	}
	if len(repos) > 0 {
		if s.Meta, err = metaOf(ctx, repos); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// quietStarts is one entry per repository that is in its quiet start (days 1 to 7 after it was added), or whose quiet
// start ended less than a day ago (Ended: the one-day transition line). HeldCount is how many of its items the engine
// held back from needs you. Days are counted from when the repository was added, against the runtime clock.
func quietStarts(repos []kit.Repo, all []entry, now time.Time) []gen.QuietStart {
	out := []gen.QuietStart{}
	for _, r := range repos {
		rec := r.Record()
		if rec.AddedAt.IsZero() || rec.QuietStartUntil.IsZero() {
			continue
		}
		over := !now.Before(rec.QuietStartUntil)
		if over && now.Sub(rec.QuietStartUntil) >= 24*time.Hour {
			continue
		}
		name := rec.DisplayName
		if name == "" {
			name = r.ID().String()
		}
		q := gen.QuietStart{
			RepoID: r.ID().String(), RepoName: name, Days: attention.QuietStartDays, Ended: over,
			Day:        int64(min(max(int(now.Sub(rec.AddedAt)/(24*time.Hour))+1, 1), attention.QuietStartDays)),
			DailyLimit: attention.BudgetNonCritical,
		}
		for i := range all {
			if all[i].held && all[i].item.RepoID == q.RepoID {
				q.HeldCount++
			}
		}
		out = append(out, q)
	}
	return out
}

func addChip(c *gen.TodayChips, k gen.TodayChip) {
	switch k {
	case gen.TodayChipSessions:
		c.Sessions++
	case gen.TodayChipFindings:
		c.Findings++
	case gen.TodayChipNewDocs:
		c.NewDocs++
	case gen.TodayChipProposals:
		c.Proposals++
	case gen.TodayChipConflicts:
		c.Conflicts++
	}
}

// headline is the deterministic sentence of 4.5.3 (the drifting form needs the drift engine, not computed yet). The
// wording is design/copy/finding-cards.md's; the template ids (all_quiet, mostly_in_plumb) are protocol names only.
func headline(needs int64) gen.TodayHeadline {
	counts := map[string]int64{"needs_you": needs}
	if needs == 0 {
		return gen.TodayHeadline{Template: gen.HeadlineTemplateAllQuiet, Counts: counts, Text: "Nothing needs you today."}
	}
	what := "things need"
	if needs == 1 {
		what = "thing needs"
	}
	return gen.TodayHeadline{Template: gen.HeadlineTemplateMostlyInPlumb, Counts: counts, Text: fmt.Sprintf("%d %s your judgment.", needs, what)}
}

// metaOf is the _meta of a result over several repositories: the first one's, with the generations summed.
func metaOf(ctx context.Context, repos []kit.Repo) (gen.ResultMeta, error) {
	var out gen.ResultMeta
	for i, r := range repos {
		snap, err := openSnapshot(ctx, r)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		m, err := kit.MetaOf(ctx, r, &snap)
		if err != nil {
			return out, err
		}
		if i == 0 || out.SnapshotID == "" {
			out = m
			continue
		}
		out.Generation += m.Generation
		out.Stale = out.Stale || m.Stale
		if m.IndexedAt.After(out.IndexedAt) {
			out.IndexedAt = m.IndexedAt
		}
	}
	return out, nil
}

func todayGetOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.TodayGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	return summaryOf(ctx, call.Runtime, p.RepoID)
}

// todayListOp is today.list: one section's items in queue order, optionally of some chips only.
func todayListOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.TodayListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	offset, err := strconv.Atoi(string(page.Cursor))
	if page.Cursor != "" && (err != nil || offset < 0) {
		return nil, fmt.Errorf("%w: cursor", store.ErrInvalidCursor)
	}
	all, repos, err := queues(ctx, call.Runtime, p.RepoID)
	if err != nil {
		return nil, err
	}
	if p.Section == gen.TodaySectionResolved {
		slices.SortStableFunc(all, func(a, b entry) int { return b.markedAt.Compare(a.markedAt) })
	}
	res := &gen.TodayListResult{Section: p.Section, Items: []gen.TodayItem{}}
	seen := 0
	for i := range all {
		e := &all[i]
		if e.section != p.Section || (len(p.Chips) > 0 && !slices.Contains(p.Chips, e.chip)) {
			continue
		}
		seen++
		switch {
		case seen <= offset:
		case len(res.Items) < page.Limit:
			res.Items = append(res.Items, e.item)
		case res.NextCursor == "":
			res.NextCursor = call.Next(store.Cursor(strconv.Itoa(offset + len(res.Items))))
		}
	}
	if len(repos) > 0 {
		if res.Meta, err = metaOf(ctx, repos); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// ackOp is today.ack: the items leave NEEDS YOU as done, snoozed until a time, or (a session) reviewed. Human only;
// the marks are the caller's, in the ledger. The items must all belong to one repository (one judgment id comes back).
func ackOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.TodayAckParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	mark := map[gen.AckMode]store.AttentionMark{
		gen.AckModeDone: store.MarkDone, gen.AckModeSnooze: store.MarkSnoozed, gen.AckModeSessionReviewed: store.MarkSessionReviewed,
	}[p.Mode]
	// No until is "until it changes" (APP_DESIGN A3); an until that has already passed is a mistake.
	if p.Mode == gen.AckModeSnooze && !p.Until.IsZero() && !p.Until.After(call.Runtime.Clock().Now()) {
		return nil, fmt.Errorf("%w: until must be in the future to snooze", gen.ErrInvalidParams)
	}
	var (
		repoID string
		keys   []string
	)
	for _, id := range p.ItemIds {
		rid, key, err := splitID("item_ids", id)
		if err != nil {
			return nil, err
		}
		if repoID != "" && rid != repoID {
			return nil, fmt.Errorf("%w: item_ids span repositories %s and %s", gen.ErrInvalidParams, repoID, rid)
		}
		repoID = rid
		keys = append(keys, key)
	}
	r, err := call.Runtime.Repo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	js, err := judgments(call.Runtime)
	if err != nil {
		return nil, err
	}
	var id store.JudgmentID
	if err := js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		var err error
		id, err = tx.MarkAttention(r.ID(), keys, mark, p.Until)
		return err
	}); err != nil {
		return nil, storeError(err)
	}
	applied := make([]gen.AppliedJudgment, 0, len(p.ItemIds))
	for _, item := range p.ItemIds {
		applied = append(applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetTodayItem, TargetID: item, Effect: string(mark)})
	}
	return &gen.JudgmentResult{JudgmentID: id.String(), Applied: applied}, nil
}
