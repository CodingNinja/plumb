package orphans

import (
	"encoding/json/v2"
	"path"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Doc is one document as the engine sees it.
type Doc struct {
	UID        string
	Path       string
	ContentOID string
	// Intent is snapshot_documents.intent ("" when unclassified).
	Intent string
	// Lifecycle is snapshot_documents.lifecycle_base ("" when unknown).
	Lifecycle string
	// DocType is what a model said the document is, once per content (DocType* constants; "" when not typed yet).
	// The rules use the type, not the folder name.
	DocType string
	// LastChangedMs is the committer time of the commit that last changed the document, Unix ms; 0 when unknown.
	LastChangedMs int64
}

// Edge is one link to a document. Src is the uid of a document when SrcIsDoc, else the id of another node kind (a
// source file whose comment links the document: those edges arrive with M5 and count as inbound when present).
type Edge struct {
	Src, Dst string
	SrcIsDoc bool
}

// Input is everything the engine reads.
type Input struct {
	Docs  []Doc
	Edges []Edge
	// Roots are the uids of the root set R (refs.Roots).
	Roots []string
	// AsOf is the injected as_of, Unix ms.
	AsOf int64
}

// Findings returns the candidates, ordered by document path then rule. A root is exempt from the two orphan rules
// (it is an entry point), as are the documents of the exempt intents (§10.5, §10.17); ADRs of an ADR directory
// listed by a README are roots.
func Findings(in *Input) ([]engine.Candidate, error) {
	known := make(map[string]struct{}, len(in.Docs))
	for i := range in.Docs {
		known[in.Docs[i].UID] = struct{}{}
	}
	roots := make(map[string]struct{}, len(in.Roots))
	for _, r := range in.Roots {
		roots[r] = struct{}{}
	}
	inbound := map[string]map[string]struct{}{} // dst -> distinct sources other than the document itself
	out := map[string][]string{}                // doc -> doc successors
	for _, e := range in.Edges {
		if e.Src == e.Dst {
			continue
		}
		if _, ok := known[e.Dst]; !ok {
			continue
		}
		if inbound[e.Dst] == nil {
			inbound[e.Dst] = map[string]struct{}{}
		}
		inbound[e.Dst][e.Src] = struct{}{}
		if e.SrcIsDoc {
			out[e.Src] = append(out[e.Src], e.Dst)
		}
	}
	dist := distances(roots, out)
	copies := map[string]int{} // content oid -> documents holding it
	for i := range in.Docs {
		copies[in.Docs[i].ContentOID]++
	}

	docs := slices.Clone(in.Docs)
	slices.SortFunc(docs, func(a, b Doc) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.UID, b.UID)
	})
	var cands []engine.Candidate
	for i := range docs {
		d := &docs[i]
		degree := len(inbound[d.UID])
		_, isRoot := roots[d.UID]
		if !isRoot && !exempt(d.Intent) && !exemptType(d.DocType) && !covered(d, copies[d.ContentOID]) {
			if degree == 0 {
				c, err := noInbound(d)
				if err != nil {
					return nil, err
				}
				cands = append(cands, c)
			}
			if n, ok := dist[d.UID]; !ok || n > MaxHops {
				c, err := unreachable(d, n, ok)
				if err != nil {
					return nil, err
				}
				cands = append(cands, c)
			}
		}
		if degree == 0 && temporaryNeverFinalised(d, in.AsOf) {
			c, err := temporary(d, in.AsOf)
			if err != nil {
				return nil, err
			}
			cands = append(cands, c)
		}
	}
	return cands, nil
}

// exempt reports whether documents of the intent are exempt from the orphan rules. Session notes and investigations
// are exempt too (m4-32): they are working notes nobody is meant to link, and lifecycle.temporary_never_finalised@1
// is their own rule.
func exempt(intent string) bool {
	switch intent {
	case IntentChangelog, IntentAgentInstructions, IntentReadme, IntentGeneratedReference, IntentLFSPointer,
		IntentSessionNotes, IntentInvestigation:
		return true
	}
	return false
}

// exemptType reports whether documents of the type are exempt from the orphan rules: a log or a handoff is written
// for whoever continues the work, and nobody is meant to link it from the README.
func exemptType(t string) bool { return t == DocTypeLog || t == DocTypeHandoff }

// covered reports whether another finding already says what an orphan finding would (m4-32): a document that is
// superseded, archived or historical is known not to be current, and an exact copy of another document (copies is
// the number of documents with its content) is reported as a duplicate.
func covered(d *Doc, copies int) bool {
	switch d.Lifecycle {
	case "superseded", "archived", "historical":
		return true
	}
	return copies > 1
}

// temporaryNeverFinalised reports whether d is a session note or investigation unchanged for more than
// TemporaryMaxAgeDays before asOf.
func temporaryNeverFinalised(d *Doc, asOf int64) bool {
	if d.Intent != IntentSessionNotes && d.Intent != IntentInvestigation {
		return false
	}
	return d.LastChangedMs > 0 && asOf-d.LastChangedMs > TemporaryMaxAgeDays*MsPerDay
}

// distances is the breadth-first distance from the root set along the successors, for every document it reaches.
func distances(roots map[string]struct{}, out map[string][]string) map[string]int {
	dist := make(map[string]int, len(roots))
	queue := make([]string, 0, len(roots))
	for r := range roots {
		dist[r] = 0
		queue = append(queue, r)
	}
	slices.Sort(queue) // sorted: the map order must not leak (the distances do not depend on it, but keep it stable)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range out[cur] {
			if _, seen := dist[next]; !seen {
				dist[next] = dist[cur] + 1
				queue = append(queue, next)
			}
		}
	}
	return dist
}

func base(rule engine.RuleID, d *Doc, sev engine.Severity, evidenceKey, title, fix, summary string, detail any) (engine.Candidate, error) {
	raw, err := json.Marshal(detail)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule:       rule,
		Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Path},
		SubjectKey: d.UID, EvidenceKey: evidenceKey,
		Evidence: []engine.Evidence{{
			Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID, Detail: raw,
		}},
		Severity: sev, Basis: engine.Observed, Title: title,
		Explanation: engine.Explanation{Summary: summary}, FixPrompt: fix,
	}, nil
}

func noInbound(d *Doc) (engine.Candidate, error) {
	values := map[string]string{"doc_path": d.Path, "doc_name": path.Base(d.Path)}
	title, summary, fix, err := render(noInboundTitle, noInboundSummary, noInboundFix, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return base(RuleNoInbound, d, engine.Low, "in_degree=0", title, fix, summary,
		struct {
			InDegree int `json:"in_degree"`
		}{0})
}

func unreachable(d *Doc, distance int, found bool) (engine.Candidate, error) {
	values := map[string]string{"doc_path": d.Path, "doc_name": path.Base(d.Path), "hops": strconv.Itoa(MaxHops), "distance": ""}
	if found {
		values["distance"] = strconv.Itoa(distance)
	}
	title, summary, fix, err := render(unreachableTitle, unreachableSummary, unreachableFix, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	var dist *int // null: no path from the roots exists
	if found {
		dist = &distance
	}
	return base(RuleUnreachable, d, engine.Info, "hops>"+strconv.Itoa(MaxHops), title, fix, summary,
		struct {
			Distance *int `json:"distance"`
			MaxHops  int  `json:"max_hops"`
		}{dist, MaxHops})
}

func temporary(d *Doc, asOf int64) (engine.Candidate, error) {
	days := (asOf - d.LastChangedMs) / MsPerDay
	values := map[string]string{"doc_path": d.Path, "doc_name": path.Base(d.Path), "intent": d.Intent, "days": strconv.FormatInt(days, 10)}
	title, summary, fix, err := render(temporaryTitle, temporarySummary, temporaryFix, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return base(RuleTemporaryNeverFinalise, d, engine.Info, "unchanged>"+strconv.Itoa(TemporaryMaxAgeDays)+"d", title, fix, summary,
		struct {
			Intent        string `json:"intent"`
			DaysUnchanged int64  `json:"days_unchanged"`
			LastChangedMs int64  `json:"last_changed_ms"`
			AsOf          int64  `json:"as_of"`
		}{d.Intent, days, d.LastChangedMs, asOf})
}

func render(titleTpl, summaryTpl, fixTpl string, values map[string]string) (title, summary, fix string, err error) {
	if title, err = engine.RenderTemplate(titleTpl, values); err != nil {
		return "", "", "", err
	}
	if summary, err = engine.RenderTemplate(summaryTpl, values); err != nil {
		return "", "", "", err
	}
	fix, err = engine.RenderTemplate(fixTpl, values)
	return title, summary, fix, err
}
