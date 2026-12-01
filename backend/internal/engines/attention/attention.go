package attention

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
)

// SignificantLinePercent is the share of changed lines that makes a document change significant (§10.12: >= 15%).
const SignificantLinePercent = 15

// Finding is one live finding as the attention engine reads it.
type Finding struct {
	Fingerprint string
	// LedgerFingerprint is the fingerprint the ledger stored the state under (fingerprint_aliases), "" for the same.
	LedgerFingerprint string
	Rule              string
	Severity          engine.Severity
	Title             string
	// DefaultState is "confirmed" or "suspected": the state without a ledger row.
	DefaultState string
	EvidenceHash string
	SubjectPath  string
	SubjectLine  int
	// Explanation is the stored findings.explanation JSON (summary, suggestion, rendered fix prompt).
	Explanation string
	// DocID is the document the finding is about ("" when it is not about one); it selects authority and intent.
	DocID string
	// CommitMs is the committer time of the commit that first showed the finding, Unix ms; 0 when unknown.
	CommitMs int64
	// Suppressed is true when a suppression match covers the finding.
	Suppressed bool
	// Observed is true when the finding's basis is observed (the quiet start lets only observed high/critical through).
	Observed bool
	// Day is the local calendar day of CommitMs as a day number (days since 1970-01-01 in the configured zone); 0
	// when the commit time is unknown, which counts as today.
	Day int
}

// Change measures how a document moved since the content its reader last saw.
type Change struct {
	// Unknown is true when the seen content is not in the document's history, so nothing can be measured; the
	// change then counts as significant.
	Unknown                         bool
	LinesAdded, LinesDeleted        int
	TotalLines                      int
	SectionsAdded, SectionsGone     int
	ClaimsChanged                   int
	IntentChanged, LifecycleChanged bool
}

// Doc is one live document of the snapshot.
type Doc struct {
	UID        string
	Path       string
	ContentOID string
	Intent     string
	Authority  int
	// CommitMs is the committer time of the commit that last changed the document, Unix ms; 0 when unknown.
	CommitMs int64
	// Change is set (by the adapter) when an inbox mark names another content than ContentOID.
	Change *Change
	// Day is the local day number of CommitMs (see Finding.Day); 0 counts as today.
	Day int
	// Inbound is the number of distinct other documents linking here and RootLinked is true when a root document
	// links here (both from links@1; zero when the adapter had no link edges). They feed Reach.
	Inbound    int
	RootLinked bool
	// SystemDependents is how many other systems depend on the system the document belongs to (the largest such
	// count when it belongs to several; from the stored system graph, 0 when none was computed). InBriefing is true
	// when the agent briefing names the document. Both feed Reach (decisions/dg-01-reach-terms.md).
	SystemDependents int
	InBriefing       bool
}

// Contested is a topic cluster whose source of truth is contested (§10.7): a conflict item.
type Contested struct {
	// Key is the cluster key; Label its name; Docs the member doc uids.
	Key, Label string
	Docs       []string
	// High is true when the cluster is about architecture or agent instructions (the conflict is then high).
	High bool
}

// Tie is a ledger doc id that reattach@1 found two or more candidates for.
type Tie struct {
	Alias      string
	Method     string
	Candidates []string // live doc uids
}

// Input is everything Build reads.
type Input struct {
	// AsOf is meta.as_of, Unix ms UTC; it is every item's created_at.
	AsOf int64
	// Ledger is the full ledger snapshot (not Human()): triage state counts companion rows.
	Ledger   *ledgerview.Snapshot
	Findings []Finding
	Docs     []Doc
	Ties     []Tie
	// Decay is the decay factor by doc uid (DecayFactor of the document's decay sensitivity); a missing doc is
	// DecayNeutral.
	Decay map[string]float64
	// Contested are the contested topic clusters (conflict items).
	Contested []Contested
	// Today is the local day number of AsOf in the configured zone (the adapter computes it; engines never see a
	// zone or the time package).
	Today int
	// QuietDay is 1..QuietStartDays while the repository is in its quiet start (measured against AsOf by the
	// adapter), 0 when it is not.
	QuietDay int
	// AddedAt is when the repository was added to Plumb, Unix ms UTC; 0 when unknown. A document whose newest commit
	// is earlier was already there and is not new (a mark is the only other way a document stops being new).
	AddedAt int64
}

// Item is one attention_items row. CreatedAt is Unix ms UTC.
type Item struct {
	Key        string
	Kind       string
	Priority   float64
	Severity   engine.Severity
	IsCritical bool
	CreatedAt  int64
	Payload    string
	// Day is the local day number the item counts as new on (Today when unknown).
	Day int
	// always marks critical/high items, which the budget never trims.
	always bool
	// observedHigh is true for the items the quiet start lets through.
	quietOK bool
}

// Build returns the attention items of the input, ordered by priority (highest first), then key.
func Build(in *Input) ([]Item, error) {
	if in.Ledger == nil {
		return nil, errors.New("attention: no ledger snapshot")
	}
	docs := make(map[string]*Doc, len(in.Docs))
	for i := range in.Docs {
		docs[in.Docs[i].UID] = &in.Docs[i]
	}
	var out []Item
	for i := range in.Findings {
		it, ok, err := findingItem(in, &in.Findings[i], docs)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, it)
		}
	}
	seen := SeenMarks(in.Ledger)
	for i := range in.Docs {
		it, ok, err := docItem(in, &in.Docs[i], seen[in.Docs[i].UID])
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, it)
		}
	}
	for i := range in.Ties {
		it, err := tieItem(in, &in.Ties[i], docs)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	extra, err := extraItems(in, docs)
	if err != nil {
		return nil, err
	}
	out = append(out, extra...)
	slices.SortFunc(out, func(a, b Item) int {
		if c := cmp.Compare(b.Priority, a.Priority); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	return applyBudget(in, out)
}

// Open reports whether a finding is open for triage: its effective state (the newer of the human and the companion
// row, agent rows never) is confirmed or suspected, or it has none and its default state is, or a closed state asked
// to reopen on change and the evidence changed since. The state is also returned for the payload.
func Open(l *ledgerview.Snapshot, f *Finding) (open bool, state ledgerview.FindingState, has bool) {
	fp := f.LedgerFingerprint
	if fp == "" {
		fp = f.Fingerprint
	}
	state, has = l.EffectiveState(fp)
	if !has {
		return f.DefaultState == "confirmed" || f.DefaultState == "suspected", state, false
	}
	switch state.State {
	case "confirmed", "suspected":
		return true, state, true
	default:
		return state.ReopenOnChange && state.EvidenceHash != "" && state.EvidenceHash != f.EvidenceHash, state, true
	}
}

type findingPayload struct {
	Fingerprint string `json:"fingerprint"`
	Rule        string `json:"rule"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Suggestion  string `json:"suggestion"`
	FixPrompt   string `json:"fix_prompt"`
	DocID       string `json:"doc_id,omitzero"`
	Path        string `json:"path,omitzero"`
	Line        int    `json:"line,omitzero"`
	State       string `json:"state"`
	StateActor  string `json:"state_actor,omitzero"`
	// Reach is the reach of the finding's document (Reach), absent when the finding has no document.
	Reach int `json:"reach,omitzero"`
}

type explanation struct {
	Summary    string `json:"summary"`
	Suggestion string `json:"suggestion"`
	FixPrompt  string `json:"fix_prompt_template"`
}

func findingItem(in *Input, f *Finding, docs map[string]*Doc) (Item, bool, error) {
	if f.Suppressed {
		return Item{}, false, nil
	}
	open, st, has := Open(in.Ledger, f)
	if !open {
		return Item{}, false, nil
	}
	var ex explanation
	if f.Explanation != "" {
		if err := json.Unmarshal([]byte(f.Explanation), &ex); err != nil {
			return Item{}, false, fmt.Errorf("attention: explanation of %s: %w", f.Fingerprint, err)
		}
	}
	p := findingPayload{
		Fingerprint: f.Fingerprint, Rule: f.Rule, Title: f.Title, Summary: ex.Summary, Suggestion: ex.Suggestion,
		FixPrompt: ex.FixPrompt, DocID: f.DocID, Path: f.SubjectPath, Line: f.SubjectLine, State: f.DefaultState,
	}
	if has {
		p.State, p.StateActor = st.State, string(st.ActorKind)
	}
	authority, intentName := DefaultAuthority, ""
	if d := docs[f.DocID]; d != nil {
		authority, intentName = d.Authority, d.Intent
		p.Reach = Reach(d)
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return Item{}, false, fmt.Errorf("attention: payload of %s: %w", f.Fingerprint, err)
	}
	high := f.Severity == engine.Critical || f.Severity == engine.High
	return Item{
		Key: "finding:" + f.Fingerprint, Kind: findingKind(f.Rule),
		Priority:   Priority(SeverityWeight(f.Severity), authority, intentName, decayOf(in, f.DocID), Recency(f.CommitMs, in.AsOf)),
		Severity:   f.Severity,
		IsCritical: f.Severity == engine.Critical,
		CreatedAt:  in.AsOf,
		Payload:    string(payload),
		Day:        f.Day, always: high, quietOK: high && f.Observed,
	}, true, nil
}

func decayOf(in *Input, doc string) float64 {
	if v, ok := in.Decay[doc]; ok {
		return v
	}
	return DecayNeutral
}

// SeenMarks returns, per live doc uid, the content oid its readers last saw: the newest inbox mark over every
// actor (the newest wins; a tie goes to the greater actor id), marks of an alias counted for its canonical doc.
func SeenMarks(l *ledgerview.Snapshot) map[string]ledgerview.InboxMark {
	out := map[string]ledgerview.InboxMark{}
	for _, m := range l.Rows().InboxMarks {
		doc := l.Canonical(m.DocID)
		cur, ok := out[doc]
		if !ok || m.At > cur.At || (m.At == cur.At && m.ActorID > cur.ActorID) {
			out[doc] = m
		}
	}
	return out
}

type docPayload struct {
	Doc            string   `json:"doc"`
	Path           string   `json:"path"`
	ContentOID     string   `json:"content_oid"`
	SeenContentOID string   `json:"seen_content_oid,omitzero"`
	Reasons        []string `json:"reasons,omitzero"`
	LinesAdded     int      `json:"lines_added,omitzero"`
	LinesDeleted   int      `json:"lines_deleted,omitzero"`
	TotalLines     int      `json:"total_lines,omitzero"`
	Reach          int      `json:"reach,omitzero"`
}

func docItem(in *Input, d *Doc, mark ledgerview.InboxMark) (Item, bool, error) {
	marked := mark.DocID != ""
	p := docPayload{Doc: d.UID, Path: d.Path, ContentOID: d.ContentOID, Reach: Reach(d)}
	var key, kind string
	switch {
	case !marked:
		if in.AddedAt > 0 && d.CommitMs > 0 && d.CommitMs < in.AddedAt {
			return Item{}, false, nil // already in the repository when it was added: not new
		}
		key, kind = "newdoc:"+d.UID+"@"+d.ContentOID, KindNewDoc
		p.Reasons = []string{"new"}
	case mark.SeenContentOID == d.ContentOID:
		return Item{}, false, nil
	default:
		p.SeenContentOID = mark.SeenContentOID
		reasons := d.Change.significance()
		if len(reasons) == 0 {
			return Item{}, false, nil
		}
		p.Reasons = reasons
		if c := d.Change; c != nil {
			p.LinesAdded, p.LinesDeleted, p.TotalLines = c.LinesAdded, c.LinesDeleted, c.TotalLines
		}
		key, kind = "change:"+d.UID+"@"+d.ContentOID, KindChange
	}
	weight := WeightNewDoc
	if kind == KindChange {
		weight = WeightChange
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return Item{}, false, fmt.Errorf("attention: payload of %s: %w", key, err)
	}
	return Item{
		Key: key, Kind: kind, CreatedAt: in.AsOf, Payload: string(payload), Day: d.Day,
		Priority: Priority(weight, d.Authority, d.Intent, decayOf(in, d.UID), Recency(d.CommitMs, in.AsOf)),
	}, true, nil
}

// significance returns why a change counts as significant (§10.12): at least SignificantLinePercent of the lines
// changed, a section added or removed, a claim value changed, or the intent or lifecycle changed; nil when none
// holds. An unmeasurable change counts as significant.
func (c *Change) significance() []string {
	if c == nil || c.Unknown {
		return []string{"changed"}
	}
	var r []string
	if changed := max(c.LinesAdded, c.LinesDeleted); changed > 0 && changed*100 >= SignificantLinePercent*max(c.TotalLines, 1) {
		r = append(r, "lines")
	}
	if c.SectionsAdded+c.SectionsGone > 0 {
		r = append(r, "sections")
	}
	if c.ClaimsChanged > 0 {
		r = append(r, "claims")
	}
	if c.IntentChanged {
		r = append(r, "intent")
	}
	if c.LifecycleChanged {
		r = append(r, "lifecycle")
	}
	return r
}

type tieCandidate struct {
	Doc  string `json:"doc"`
	Path string `json:"path"`
}

type tiePayload struct {
	Alias      string         `json:"alias"`
	Method     string         `json:"method"`
	Judgments  int            `json:"judgments"`
	Candidates []tieCandidate `json:"candidates"`
	Title      string         `json:"title"`
}

func tieItem(in *Input, t *Tie, docs map[string]*Doc) (Item, error) {
	p := tiePayload{Alias: t.Alias, Method: t.Method, Judgments: judgmentsOf(in.Ledger, t.Alias)}
	paths := make([]string, 0, len(t.Candidates))
	for _, uid := range t.Candidates {
		path := uid
		if d := docs[uid]; d != nil {
			path = d.Path
		}
		p.Candidates = append(p.Candidates, tieCandidate{Doc: uid, Path: path})
		paths = append(paths, path)
	}
	noun := "judgments"
	if p.Judgments == 1 {
		noun = "judgment"
	}
	p.Title = fmt.Sprintf("Re-attach %d %s to %s?", p.Judgments, noun, strings.Join(paths, " or "))
	payload, err := json.Marshal(p)
	if err != nil {
		return Item{}, fmt.Errorf("attention: payload of tie %s: %w", t.Alias, err)
	}
	return Item{
		Key: ReattachKeyPrefix + t.Alias, Kind: KindReattach, CreatedAt: in.AsOf, Payload: string(payload),
		Priority: Priority(WeightTie, DefaultAuthority, "", DecayNeutral, 1),
	}, nil
}

// judgmentsOf counts the ledger rows that target a doc id: its verifications, doc overrides and suppressions.
func judgmentsOf(l *ledgerview.Snapshot, doc string) int {
	r := l.Rows()
	n := 0
	for i := range r.Verifications {
		if r.Verifications[i].DocID == doc {
			n++
		}
	}
	for i := range r.DocOverrides {
		if r.DocOverrides[i].DocID == doc {
			n++
		}
	}
	for i := range r.Suppressions {
		if r.Suppressions[i].DocID == doc {
			n++
		}
	}
	return n
}
