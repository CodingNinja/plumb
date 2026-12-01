package instrules

import (
	"cmp"
	"slices"
	"strconv"

	"plumb.app/backend/internal/engines/engine"
)

type staleHit struct {
	D        *Directive
	Decision *Decision
	Chosen   Token
}

// stale finds the directives whose subject tokens contradict an accepted decision newer than the directive: the
// directive asks for another member of the category the decision settled, or rules out the member it chose. A
// directive with no known time, or older than nothing, is skipped (the decision must be newer).
func stale(ds []Directive, decisions []Decision) []staleHit {
	var out []staleHit
	byCat := map[string][]*Directive{}
	for j := range ds {
		seen := map[string]bool{}
		for _, t := range ds[j].Tokens {
			if t.Category != "" && !seen[t.Category] {
				seen[t.Category] = true
				byCat[t.Category] = append(byCat[t.Category], &ds[j])
			}
		}
	}
	for i := range decisions {
		dec := &decisions[i]
		if dec.DecidedAt.IsZero() {
			continue
		}
		for _, ch := range dec.Chosen {
			if ch.Category == "" {
				continue
			}
			for _, d := range byCat[ch.Category] {
				if d.Time.IsZero() || !dec.DecidedAt.After(d.Time) {
					continue
				}
				toks := tokensOf(d, ch.Category)
				if len(toks) == 0 {
					continue
				}
				bad := false
				switch {
				case d.positive():
					bad = !hasValue(toks, ch.Value)
				case d.negative():
					bad = !slices.ContainsFunc(toks, func(t Token) bool { return t.Value != ch.Value })
				}
				if bad {
					out = append(out, staleHit{D: d, Decision: dec, Chosen: ch})
				}
			}
		}
	}
	slices.SortFunc(out, func(x, y staleHit) int {
		return cmp.Or(cmp.Compare(x.D.Path, y.D.Path), cmp.Compare(x.D.Line, y.D.Line), cmp.Compare(x.Decision.Key, y.Decision.Key))
	})
	return slices.CompactFunc(out, func(x, y staleHit) bool { return x.D.Key == y.D.Key && x.Decision.Key == y.Decision.Key })
}

func (b builder) stale(h staleHit) (engine.Candidate, error) {
	d, dec := h.D, h.Decision
	ev := []engine.Evidence{
		lineOf(d.Path, d.ContentOID, d.Line, d.Text, engine.EvidenceLocation),
		lineOf(dec.Path, "", dec.Line, dec.Title+" (accepted "+dec.DecidedAt.UTC().Format("2006-01-02")+")", engine.EvidenceLocation),
	}
	return b.make(RuleStaleVsDecision, docSubject(d.Doc, d.Path, d.Line), d.Doc, d.Key+"|"+dec.Key, ev,
		map[string]string{
			"path": d.Path, "line": strconv.Itoa(d.Line), "decision": dec.Key, "decision_path": dec.Path,
			"directive": `"` + truncate(d.Text, 80) + `"`, "chosen": h.Chosen.Value,
		},
		"Update the instruction to match the decision.")
}
