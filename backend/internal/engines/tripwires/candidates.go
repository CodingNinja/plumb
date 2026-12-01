package tripwires

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/judged"
)

// PriorMatch is the déjà vu record a hit adds to a proposal's prior_matches: which decision, and why it matched.
type PriorMatch struct {
	DecisionKey string `json:"decision"`
	TripwireID  string `json:"tripwire"`
	Kind        string `json:"kind"`
	Pattern     string `json:"pattern"`
}

// PriorMatches returns one PriorMatch per distinct tripwire among hits, ordered by decision key then tripwire id.
// This is what check_prior_decisions and the write tools merge into prior_matches.
func PriorMatches(hits []Hit) []PriorMatch {
	seen := map[string]bool{}
	var out []PriorMatch
	for i := range hits {
		h := &hits[i]
		if seen[h.TripwireID] {
			continue
		}
		seen[h.TripwireID] = true
		out = append(out, PriorMatch{DecisionKey: h.DecisionKey, TripwireID: h.TripwireID, Kind: h.Kind, Pattern: h.Pattern})
	}
	slices.SortFunc(out, func(a, b PriorMatch) int {
		return cmp.Or(cmp.Compare(a.DecisionKey, b.DecisionKey), cmp.Compare(a.TripwireID, b.TripwireID))
	})
	return out
}

// Candidates turns the snapshot-derived hits (dependencies, imports, documents, paths) into decision.tripwire_hit@1
// candidates, one per tripwire and file. Proposal hits have no file and no snapshot, so they only feed PriorMatches.
// The decision node is the subject, with the hit's file as its path so the finding says where the hit is; the
// fingerprint is stable per (decision, tripwire, source, file) and does not read the path. The keyword hits the
// judge has not answered yet make one "waiting to be checked" candidate per decision (waitingCandidates).
func Candidates(hits []Hit) ([]engine.Candidate, error) {
	type group struct {
		first Hit
		n     int
	}
	groups := map[string]*group{}
	var keys []string
	waits := map[string][]Hit{}
	for i := range hits {
		h := hits[i]
		if h.Source == SourceProposal || h.Path == "" {
			continue
		}
		if needsJudge(&h) && h.Contradicts == nil {
			continue // a keyword alone is not a finding: only a judged contradiction is
		}
		if waiting(&h) {
			waits[h.DecisionKey] = append(waits[h.DecisionKey], h)
			continue
		}
		k := h.TripwireID + "|" + h.Source + "|" + h.Path
		if g, ok := groups[k]; ok {
			g.n++
			continue
		}
		groups[k] = &group{first: h, n: 1}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]engine.Candidate, 0, len(keys))
	for _, k := range keys {
		g := groups[k]
		h := &g.first
		detail, err := json.Marshal(struct {
			Decision string `json:"decision"`
			Tripwire string `json:"tripwire"`
			Kind     string `json:"kind"`
			Pattern  string `json:"pattern"`
			Source   string `json:"source"`
			Count    int    `json:"count"`
			Watch    string `json:"watch"`
			Since    string `json:"since,omitempty"`    // after.go: after, uncommitted, unchecked, undated
			AddedAt  string `json:"added_at,omitempty"` // RFC 3339, UTC: the commit that added the text
			Sentence string `json:"sentence,omitempty"` // the sentence of the decision the change contradicts
			Why      string `json:"why,omitempty"`
		}{h.DecisionKey, h.TripwireID, h.Kind, h.Pattern, h.Source, g.n, watchSource(h.Suggested), h.Since, addedAt(h),
			sentenceOf(h), whyOf(h)})
		if err != nil {
			return nil, err
		}
		vars := map[string]string{
			"decision": h.DecisionKey, "pattern": h.Pattern, "source": h.Source, "path": h.Path, "kind": h.Kind,
			"doc_name": engine.DocName(h.Path), "where": fmt.Sprintf(cmp.Or(where[h.Source], "matches %s"), h.Pattern),
		}
		t, err := engine.RenderTemplate(title, vars)
		if err != nil {
			return nil, err
		}
		f, err := engine.RenderTemplate(fix, vars)
		if err != nil {
			return nil, err
		}
		sum, err := engine.RenderTemplate(summary, vars)
		if err != nil {
			return nil, err
		}
		if h.Source == SourcePath && IsDocWatch(h.Kind, h.Pattern) {
			t = docChangedTitle(h) + ". Check the decision still holds."
			sum = fmt.Sprintf("`%s` changed after decision %s (%s) was made. That decision rests on this document, so "+
				"the change may mean it no longer holds.\nRead what changed. If the decision still holds, you need do "+
				"nothing. If it doesn't, record a new decision that replaces it. You can switch this watch off on the "+
				"decision.", h.Path, h.DecisionKey, quoteTitle(h))
			f = fmt.Sprintf("%s changed after decision %s was made, and the decision rests on it. Read what changed and "+
				"check the decision still holds; if it does not, record a new decision that supersedes %s.",
				h.Path, h.DecisionKey, h.DecisionKey)
		}
		if h.Contradicts != nil {
			sum = fmt.Sprintf("`%s` was changed in a way that goes against decision %s, which says \"%s\". %s\n"+
				"Read the decision. If circumstances have changed, record a new decision that replaces it; otherwise "+
				"change the text back. This closes by itself when the conflict is gone.",
				h.Path, h.DecisionKey, h.Contradicts.Sentence, h.Contradicts.Why)
		}
		ev := engine.Evidence{
			Kind: engine.EvidenceLocation, Path: h.Path, ContentOID: h.ContentOID, Excerpt: h.Excerpt, Detail: detail,
		}
		if h.Line > 0 {
			ev.StartLine, ev.EndLine = h.Line, h.Line
		}
		out = append(out, engine.Candidate{
			Rule:       RuleTripwireHit,
			Subject:    engine.Subject{Kind: engine.NodeDecision, ID: h.DecisionKey, Path: h.Path},
			SubjectKey: h.DecisionKey, EvidenceKey: k,
			Evidence: []engine.Evidence{ev}, Severity: engine.Info, Basis: engine.Observed, Title: t,
			Explanation: engine.Explanation{Summary: sum},
			FixPrompt:   f,
		})
	}
	w, err := waitingCandidates(waits)
	if err != nil {
		return nil, err
	}
	return append(out, w...), nil
}

// MaxWaitingEvidence bounds the evidence of one waiting candidate (the count in its words is the whole number).
const MaxWaitingEvidence = 10

// waitingCandidates is one candidate per decision whose keyword hits wait for the judge. It never says the changes
// go against the decision: it says that possible conflicts wait to be checked, why, and what the person can do. It
// is info, has its own fingerprint (decision, "waiting"), and closes by itself once every hit is answered.
func waitingCandidates(waits map[string][]Hit) ([]engine.Candidate, error) {
	out := make([]engine.Candidate, 0, len(waits))
	for _, key := range slices.Sorted(maps.Keys(waits)) {
		hs := waits[key]
		slices.SortFunc(hs, func(a, b Hit) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line)) })
		var words []string
		reason := ""
		for i := range hs {
			if !slices.Contains(words, hs[i].Pattern) {
				words = append(words, hs[i].Pattern)
			}
			reason = worseWait(reason, hs[i].Contradicts.Waiting)
		}
		evs := make([]engine.Evidence, 0, min(len(hs), MaxWaitingEvidence))
		for i := range hs[:min(len(hs), MaxWaitingEvidence)] {
			h := &hs[i]
			detail, err := json.Marshal(struct {
				Decision string `json:"decision"`
				Tripwire string `json:"tripwire"`
				Kind     string `json:"kind"`
				Pattern  string `json:"pattern"`
				Source   string `json:"source"`
				Watch    string `json:"watch"`
				Since    string `json:"since,omitempty"`
				AddedAt  string `json:"added_at,omitempty"`
				Waiting  string `json:"waiting"` // why the change is not checked yet (a judged.Wait* word or "queued")
			}{h.DecisionKey, h.TripwireID, h.Kind, h.Pattern, h.Source, watchSource(h.Suggested), h.Since, addedAt(h),
				h.Contradicts.Waiting})
			if err != nil {
				return nil, err
			}
			ev := engine.Evidence{Kind: engine.EvidenceLocation, Path: h.Path, ContentOID: h.ContentOID, Excerpt: h.Excerpt, Detail: detail}
			if h.Line > 0 {
				ev.StartLine, ev.EndLine = h.Line, h.Line
			}
			evs = append(evs, ev)
		}
		title := fmt.Sprintf("%d possible conflicts with decision %s are waiting to be checked", len(hs), key)
		what := fmt.Sprintf("%d changes made after decision %s use words it watches for (%s).", len(hs), key, quoteWords(words))
		if len(hs) == 1 {
			title = fmt.Sprintf("A possible conflict with decision %s is waiting to be checked", key)
			what = fmt.Sprintf("A change made after decision %s uses a word it watches for (%s).", key, quoteWords(words))
		}
		next := waitNext(reason)
		out = append(out, engine.Candidate{
			Rule:       RuleTripwireHit,
			Subject:    engine.Subject{Kind: engine.NodeDecision, ID: key, Path: hs[0].Path},
			SubjectKey: key, EvidenceKey: "waiting",
			Evidence: evs, Severity: engine.Info, Basis: engine.Observed, Title: title,
			Explanation: engine.Explanation{
				Summary: what + " A word alone doesn't mean the decision was broken, so Plumb asks the AI on this Mac " +
					"whether each change really goes against it. Until then this is not a problem, only a question. " + next,
				Suggestion: next,
			},
			FixPrompt: fmt.Sprintf("Changes made after decision %s use words it watches for (%s), for example in %s. "+
				"They have not been checked against the decision yet, so they are not known to conflict with it. Read "+
				"decision %s before you build on them; change nothing until a check finds a conflict.",
				key, quoteWords(words), hs[0].Path, key),
		})
	}
	return out, nil
}

// waitOrder ranks the reasons a hit waits, the one the person can do something about first.
var waitOrder = []string{judged.WaitAIOff, judged.WaitModelNotReady, judged.WaitNoModel, judged.WaitFailed, WaitQueued}

// worseWait is the reason of a and b that comes first in waitOrder (an unknown reason ranks as queued).
func worseWait(a, b string) string {
	rank := func(r string) int {
		if i := slices.Index(waitOrder, r); i >= 0 {
			return i
		}
		return len(waitOrder) - 1
	}
	if a == "" || rank(b) < rank(a) {
		return b
	}
	return a
}

// waitNext is the plain sentence saying why the checks wait and what to do.
func waitNext(reason string) string {
	switch reason {
	case judged.WaitAIOff:
		return "AI checking is turned off, so Plumb can't check them. Turn on AI checking in Plumb's settings to " +
			"find out which ones matter."
	case judged.WaitModelNotReady:
		return "Plumb checks them on this Mac once Apple Intelligence is ready. Turn it on in System Settings, " +
			"under Apple Intelligence & Siri, or wait for it to finish downloading."
	case judged.WaitNoModel:
		return "Plumb checks them on this Mac while the Plumb app is open. Keep Plumb open; the answer shows the " +
			"next time it looks at this project."
	case judged.WaitFailed:
		return "The last check didn't finish. Plumb will try again the next time it looks at this project."
	default:
		return "Plumb is checking them on this Mac now. The answer shows the next time Plumb looks at this project."
	}
}

// quoteWords lists words as “a”, “b” and “c”.
func quoteWords(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = "“" + w + "”"
	}
	if len(q) <= 1 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

// addedAt is the hit's AddedAt for the evidence detail, empty when unknown.
func addedAt(h *Hit) string {
	if h.AddedAt.IsZero() {
		return ""
	}
	return h.AddedAt.UTC().Format(time.RFC3339)
}

// watchSource names who made the watch of a hit: WatchSuggested or WatchPerson. It is in the evidence detail
// ("watch"), so the attention engine can keep hits of suggested watches out of Today.
func watchSource(suggested bool) string {
	if suggested {
		return WatchSuggested
	}
	return WatchPerson
}

// SuggestedHit reports whether the evidence detail of a decision.tripwire_hit finding says its watch was suggested
// by Plumb. Details written before the "watch" field existed read as not suggested.
func SuggestedHit(detail []byte) bool {
	var d struct {
		Watch string `json:"watch"`
	}
	return json.Unmarshal(detail, &d) == nil && d.Watch == WatchSuggested
}

func sentenceOf(h *Hit) string {
	if h.Contradicts == nil {
		return ""
	}
	return h.Contradicts.Sentence
}

func whyOf(h *Hit) string {
	if h.Contradicts == nil {
		return ""
	}
	return h.Contradicts.Why
}
