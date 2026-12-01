package freshness

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// notConsideredSemantic is always listed: semantic edges are AI-derived and never scored (§10.6).
const notConsideredSemantic = "semantic relationships (AI-derived; never scored)"

// The signal ids, in the order the explanation lists them.
const (
	SignalChurn   = "churn"
	SignalMissing = "missing"
	SignalLinks   = "links"
	SignalRelated = "related"
	SignalAge     = "age"
)

// explanation is the §10.6 explanation JSON. Field order is the encoding order. The monitoring sentence comes from
// M5's decay statistics and is absent until then.
type explanation struct {
	Score    *int         `json:"score"`
	Band     string       `json:"band"`
	Rule     string       `json:"rule"`
	Baseline baselineOut  `json:"baseline"`
	Reason   string       `json:"reason,omitzero"`
	Signals  []signalJSON `json:"signals,omitzero"`
	// NotConsidered always lists semantic relationships.
	NotConsidered []string      `json:"not_considered"`
	Validity      *validityJSON `json:"validity,omitzero"`
}

type baselineOut struct {
	Kind                 string  `json:"kind"`
	Commit               string  `json:"commit,omitzero"`
	Date                 string  `json:"date,omitzero"`
	AgeDays              float64 `json:"age_days"`
	IgnoredFutureCommits int     `json:"ignored_future_commits,omitzero"`
}

type signalJSON struct {
	ID       string    `json:"id"`
	Points   float64   `json:"points"`
	Detail   string    `json:"detail"`
	Top      []topJSON `json:"top,omitzero"`
	Items    []string  `json:"items,omitzero"`
	Evidence []int64   `json:"evidence,omitzero"`
}

type topJSON struct {
	Path     string  `json:"path,omitzero"`
	Symbol   string  `json:"symbol,omitzero"`
	Key      string  `json:"key,omitzero"`
	Tier     string  `json:"tier"`
	Lockfile bool    `json:"lockfile,omitzero"`
	Drift    float64 `json:"drift"`
	Lines    string  `json:"lines,omitzero"`
	Note     string  `json:"note,omitzero"`
}

type validityJSON struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitzero"`
}

func encode(e *explanation) ([]byte, error) {
	b, err := json.Marshal(e, json.Deterministic(true), jsontext.EscapeForHTML(false))
	if err != nil {
		return nil, fmt.Errorf("freshness: encode explanation: %w", err)
	}
	return b, nil
}

func baselineJSON(b *Baseline, ageDays float64, future int) baselineOut {
	out := baselineOut{Kind: string(b.Kind), Commit: shortOID(b.Commit), AgeDays: round(ageDays, 1), IgnoredFutureCommits: future}
	if b.HasTime {
		out.Date = civilDate(b.AtMs)
	}
	return out
}

func shortOID(oid string) string { return oid[:min(ShortCommitLen, len(oid))] }

// signals builds the explanation's signals of a scored document. Churn appears when the document has a present
// dependency, missing, links and related when they cost points, and age always.
func signals(in *Input, res *Result, p *penalties, churn float64, present []scored, missing []*Dependency, related []LinkedDoc) []signalJSON {
	var out []signalJSON
	if len(present) > 0 {
		top := topDrifted(present)
		s := signalJSON{
			ID: SignalChurn, Points: roundPoints(p.churn),
			Detail: fmt.Sprintf("%d of %s changed (weighted drift %s)", len(top), plural(len(present), "dependency", "dependencies"),
				strconv.FormatFloat(round(churn, 2), 'f', 2, 64)),
		}
		for _, t := range top[:min(TopDependencies, len(top))] {
			s.Top = append(s.Top, topOf(&t))
			s.Evidence = append(s.Evidence, t.dep.EvidenceIDs...)
		}
		s.Evidence = sortedIDs(s.Evidence)
		out = append(out, s)
	}
	if len(missing) > 0 {
		s := signalJSON{ID: SignalMissing, Points: roundPoints(p.missing)}
		if len(missing) == 1 {
			s.Detail = "1 referenced item no longer exists"
		} else {
			s.Detail = strconv.Itoa(len(missing)) + " referenced items no longer exist"
		}
		for _, d := range sortedMissing(missing) {
			s.Items = append(s.Items, d.Label)
			s.Evidence = append(s.Evidence, d.EvidenceIDs...)
		}
		s.Evidence = sortedIDs(s.Evidence)
		out = append(out, s)
	}
	if in.BrokenLinks+in.BrokenAnchors > 0 {
		var parts []string
		if in.BrokenLinks > 0 {
			parts = append(parts, plural(in.BrokenLinks, "broken internal link", "broken internal links"))
		}
		if in.BrokenAnchors > 0 {
			parts = append(parts, plural(in.BrokenAnchors, "broken anchor", "broken anchors"))
		}
		out = append(out, signalJSON{ID: SignalLinks, Points: roundPoints(p.links), Detail: strings.Join(parts, ", ")})
	}
	if len(related) > 0 {
		parts := make([]string, 0, len(related))
		for _, l := range related {
			if l.Superseded {
				parts = append(parts, l.Path+" became superseded")
				continue
			}
			pct := int(math.Round(100 * float64(l.SectionsChanged) / float64(l.SectionsTotal)))
			parts = append(parts, l.Path+" changed "+strconv.Itoa(pct)+"% of its sections")
		}
		out = append(out, signalJSON{ID: SignalRelated, Points: roundPoints(p.related), Detail: strings.Join(parts, "; ")})
	}
	out = append(out, signalJSON{ID: SignalAge, Points: roundPoints(p.age), Detail: ageDetail(in, res, churn)})
	return out
}

func topOf(s *scored) topJSON {
	d := s.dep
	t := topJSON{Tier: d.Tier.String(), Lockfile: d.Lockfile, Drift: round(s.drift, 2)}
	if d.Lockfile && !d.Tier.Valid() {
		t.Tier = engine.Direct.String()
	}
	switch d.Kind {
	case DepFile:
		t.Path = d.Label
	case DepSymbol:
		t.Symbol = d.Label
	case DepFact, DepConfigKey:
		t.Key = d.Label
	}
	fileLike := d.Kind == DepFile || (d.Kind == DepSymbol && d.Symbol == SymbolUnextracted)
	switch {
	case fileLike && d.File.Unsized && d.File.PartialClone:
		t.Note = "size of change unknown (partial clone)"
	case fileLike && d.File.Unsized:
		t.Note = "size of change unknown (binary)"
	case fileLike:
		t.Lines = "+" + strconv.Itoa(d.File.Added) + " −" + strconv.Itoa(d.File.Deleted)
	}
	switch {
	case d.Kind == DepSymbol && d.Symbol == SymbolUnextracted:
		t.Note = strings.TrimPrefix(t.Note+"; symbols at the baseline were never extracted, so file drift is used", "; ")
	case d.Kind == DepSymbol && d.Symbol == SymbolBody:
		t.Note = "body changed"
	case d.Kind == DepSymbol && d.Symbol == SymbolSignature:
		t.Note = "signature changed"
	case d.Kind == DepFact || d.Kind == DepConfigKey:
		t.Note = "value changed"
	}
	return t
}

func ageDetail(in *Input, res *Result, churn float64) string {
	intent := in.Intent
	if intent == "" {
		intent = "other"
	}
	days := int(math.Round(res.AgeDays))
	var damp string
	switch {
	case churn <= 0:
		damp = "nothing moved, so at most " + strconv.FormatFloat(AgePoints*AgeFloor, 'f', -1, 64) + " points"
	case churn >= 1:
		damp = "not damped: every dependency moved"
	default:
		damp = "damped by churn"
	}
	s := plural(days, "day", "days") + "; " + intent + " half-life " + strconv.FormatFloat(HalfLife(in.Intent), 'f', -1, 64) + " d; " + damp
	if res.FutureCommits > 0 {
		s += "; " + plural(res.FutureCommits, "future-dated commit", "future-dated commits") + " ignored"
	}
	return s
}

// candidate builds the staleness finding of a stale document.
func candidate(in *Input, res *Result, sigs []signalJSON, present []scored, missing []*Dependency) (engine.Candidate, error) {
	var ev []engine.Evidence
	add := func(e *engine.Evidence) {
		if e != nil && len(ev) < MaxFindingEvidence {
			ev = append(ev, *e)
		}
	}
	for _, d := range sortedMissing(missing) {
		add(d.Ref)
	}
	for i := range in.BrokenRefs {
		add(&in.BrokenRefs[i])
	}
	for _, t := range topDrifted(present) {
		add(t.dep.Ref)
	}
	if len(ev) == 0 {
		ev = append(ev, engine.Evidence{Kind: engine.EvidenceLocation, Path: in.Path, StartLine: 1, EndLine: 1})
	}
	byPoints := slices.Clone(sigs)
	slices.SortStableFunc(byPoints, func(a, b signalJSON) int {
		switch {
		case a.Points > b.Points:
			return -1
		case a.Points < b.Points:
			return 1
		default:
			return 0
		}
	})
	var reasons, plainReasons []string
	var esigs []engine.Signal
	for _, s := range byPoints {
		if s.Points > 0 {
			reasons = append(reasons, s.Detail)
			if plain := plainReason(s.ID, in, res, present, missing); plain != "" {
				plainReasons = append(plainReasons, plain)
			}
		}
	}
	for _, s := range sigs {
		esigs = append(esigs, engine.Signal{
			ID: s.ID, Detail: s.Detail,
			Data: jsontext.Value(`{"points":` + strconv.FormatFloat(s.Points, 'f', -1, 64) + `}`),
		})
	}
	values := map[string]string{
		"path": in.Path, "score": strconv.Itoa(*res.Score), "reasons": strings.Join(reasons, "; "),
		"baseline": baselinePhrase(&res.Baseline), "top_reasons": strings.Join(plainReasons[:min(2, len(plainReasons))], "; and "),
	}
	title, err := engine.RenderTemplate(titleTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(fixPromptTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(summaryTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule:    RuleStale,
		Subject: engine.Subject{Kind: engine.NodeDoc, ID: in.Doc, Path: in.Path},
		// The document uid, so the finding follows the document across renames.
		SubjectKey: in.Doc, EvidenceKey: StaleEvidenceKey,
		Evidence: ev, Severity: engine.Medium, Basis: engine.Inferred,
		Title: title, Explanation: engine.Explanation{Summary: summary, Signals: esigs}, FixPrompt: fix,
	}, nil
}

// plainReason says what a signal found in everyday words for the card's body (design/copy/finding-cards.md); the
// signal's own detail, with its half-lives and weights, stays in the explanation and the fix prompt.
func plainReason(id string, in *Input, res *Result, present []scored, missing []*Dependency) string {
	switch id {
	case SignalChurn:
		return strconv.Itoa(len(topDrifted(present))) + " of the " + strconv.Itoa(len(present)) +
			" files and code items it relies on have changed since it was last checked"
	case SignalMissing:
		return plural(len(missing), "thing it mentions no longer exists", "things it mentions no longer exist")
	case SignalLinks:
		return plural(in.BrokenLinks+in.BrokenAnchors, "link in it is broken", "links in it are broken")
	case SignalRelated:
		return "documents it is related to have changed"
	case SignalAge:
		return "it has not been updated for " + plural(int(math.Round(res.AgeDays)), "day", "days")
	}
	return ""
}

func baselinePhrase(b *Baseline) string {
	when := ""
	if b.HasTime {
		when = " (" + civilDate(b.AtMs) + ")"
	}
	switch b.Kind {
	case BaselineVerification:
		return "the last human verification at " + shortOID(b.Commit) + when
	case BaselineLastChange:
		return "its last change " + shortOID(b.Commit) + when
	default:
		return "its creation" + when
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// round rounds x to the given number of decimals.
func round(x float64, decimals int) float64 {
	f := math.Pow(10, float64(decimals))
	return math.Round(x*f) / f
}

// roundPoints rounds a penalty for display: one decimal, or two below one point (§10.6 shows 27.4 and 0.94).
func roundPoints(p float64) float64 {
	if p < 1 {
		return round(p, 2)
	}
	return round(p, 1)
}

func sortedIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// civilDate formats Unix ms as the UTC calendar date YYYY-MM-DD (Howard Hinnant's civil_from_days), without the
// time package, which engines may not import.
func civilDate(ms int64) string {
	days := ms / MsPerDay
	if ms%MsPerDay < 0 {
		days--
	}
	z := days + 719468
	era := z / 146097
	if z < 0 && z%146097 != 0 {
		era = (z - 146096) / 146097
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}
