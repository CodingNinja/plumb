package gate

import (
	"cmp"
	"slices"

	"plumb.app/backend/internal/engines/engine"
)

// Outcome is the result of the gate.
type Outcome string

// The outcomes.
const (
	Pass Outcome = "pass"
	Info Outcome = "info"
	Warn Outcome = "warn"
)

// ImpactedDoc is one document the change reaches, as the caller read it.
type ImpactedDoc struct {
	// ID is the document's node id (its uid).
	ID        string
	Path      string
	Intent    string
	Lifecycle string
	Tier      engine.Tier
	// Sources are the changed source files that implicate the document.
	Sources []string
}

// Input is one gate run. Source must already exclude tests and generated files (the caller knows .gitattributes and
// test conventions); lockfiles are dropped here as well.
type Input struct {
	// Source is S, Docs is D.
	Source, Docs []string
	// Impacted lists the documents reached from Source, any tier, intent and lifecycle; Evaluate filters them.
	Impacted []ImpactedDoc
	// Acknowledged is true when a Docs-Not-Needed trailer, a report_session reason or a user "No docs needed" exists;
	// Reason is its text.
	Acknowledged bool
	Reason       string
}

// Result is the verdict.
type Result struct {
	Outcome Outcome
	// SourceCount and DocCount are |S| and |D| after filtering.
	SourceCount, DocCount int
	// Impacted is I: the gating documents reached by S, sorted by path. Missing is the part of I that D does not
	// contain; these are the docs a warning names.
	Impacted, Missing []ImpactedDoc
	Acknowledged      bool
	Reason            string
}

// Evaluate applies the gate. It is pure and deterministic.
func Evaluate(in *Input) Result {
	src := dedupe(in.Source, func(p string) bool { return !IsLockfile(p) })
	docs := dedupe(in.Docs, nil)
	changed := make(map[string]bool, len(docs))
	for _, d := range docs {
		changed[d] = true
	}
	var impacted, missing []ImpactedDoc
	seen := map[string]int{}
	for i := range in.Impacted {
		d := in.Impacted[i]
		if d.Tier != engine.Direct && d.Tier != engine.Structural {
			continue
		}
		if !GatingIntents[d.Intent] || !GatingLifecycles[d.Lifecycle] {
			continue
		}
		d.Sources = dedupe(d.Sources, nil)
		if j, ok := seen[d.Path]; ok {
			impacted[j].Sources = dedupe(append(impacted[j].Sources, d.Sources...), nil)
			continue
		}
		seen[d.Path] = len(impacted)
		impacted = append(impacted, d)
	}
	slices.SortFunc(impacted, func(a, b ImpactedDoc) int { return cmp.Compare(a.Path, b.Path) })
	for _, d := range impacted {
		if !changed[d.Path] {
			missing = append(missing, d)
		}
	}
	r := Result{
		Outcome: Pass, SourceCount: len(src), DocCount: len(docs), Impacted: impacted, Missing: missing,
		Acknowledged: in.Acknowledged, Reason: in.Reason,
	}
	switch {
	case len(src) >= WarnMinSource && len(impacted) > 0 && len(missing) == len(impacted) && !in.Acknowledged:
		r.Outcome = Warn
	case len(src) >= InfoMinSource && len(docs) == 0:
		r.Outcome = Info
	}
	return r
}

// Waived reports whether the change met the warning's conditions but was acknowledged (a Docs-Not-Needed trailer, a
// report_session reason or the user's "No docs needed"): the verdict is pass, recorded as acknowledged.
func (r *Result) Waived() bool {
	return r.Acknowledged && r.SourceCount >= WarnMinSource && len(r.Impacted) > 0 && len(r.Missing) == len(r.Impacted)
}

func dedupe(in []string, keep func(string) bool) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if keep == nil || keep(s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
