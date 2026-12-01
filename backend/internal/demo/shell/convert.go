package shell

import (
	"fmt"
	"strings"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/rules"
)

func basisRank(b string) int {
	switch b {
	case world.BasisObserved:
		return 3
	case world.BasisInferred:
		return 2
	}
	return 1
}

func evKind(k string) gen.EvidenceKind {
	switch k {
	case "file":
		return gen.EvidenceKindFile
	case "doc":
		return gen.EvidenceKindDocument
	case "commit":
		return gen.EvidenceKindCommit
	case "session":
		return gen.EvidenceKindSession
	case "ledger":
		return gen.EvidenceKindVerification
	}
	return gen.EvidenceKindFact
}

func evRef(e *world.Evidence) gen.EvidenceRef {
	label := e.Text
	if e.Path != "" {
		label = e.Path
		if e.Line > 0 {
			label = fmt.Sprintf("%s:%d", e.Path, e.Line)
		}
	}
	if r := []rune(label); len(r) > 80 {
		label = string(r[:79]) + "…"
	}
	ref := gen.EvidenceRef{Kind: evKind(e.Kind), Label: label, Basis: gen.Basis(e.Basis), Path: e.Path, Commit: e.Commit}
	if e.Line > 0 {
		ref.LineStart = int64(e.Line)
	}
	return ref
}

func evLine(e *world.Evidence) gen.EvidenceLine {
	text := e.Text
	if text == "" {
		text = evRef(e).Label
	}
	return gen.EvidenceLine{Basis: gen.Basis(e.Basis), Text: text, Weight: float64(e.Weight) / 100, Evidence: []gen.EvidenceRef{evRef(e)}}
}

func evLines(es []world.Evidence) []gen.EvidenceLine {
	out := make([]gen.EvidenceLine, len(es))
	for i := range es {
		out[i] = evLine(&es[i])
	}
	return out
}

// strongest is the single strongest evidence line: observed beats inferred beats hypothesis, then the weight.
func strongest(es []world.Evidence) world.Evidence {
	var best world.Evidence
	for i := range es {
		e := es[i]
		if i == 0 || basisRank(e.Basis) > basisRank(best.Basis) || (basisRank(e.Basis) == basisRank(best.Basis) && e.Weight > best.Weight) {
			best = e
		}
	}
	return best
}

func hypothesis(ai *world.AIHypothesis, ev []gen.EvidenceRef) *gen.HypothesisLine {
	if ai == nil {
		return nil
	}
	return &gen.HypothesisLine{
		Text: ai.Text, Model: ai.Model, PromptVersion: ai.PromptVersion, InputHash: ai.InputHash,
		GeneratedAt: ai.At.UTC(), OnDevice: strings.Contains(ai.Model, "on-device"), Evidence: ev,
	}
}

func ruleParts(rule string) (id string, version int64) {
	id, v, ok := strings.Cut(rule, "@")
	if !ok {
		return rule, 1
	}
	n := int64(0)
	for _, c := range v {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int64(c-'0')
	}
	return id, max(n, 1)
}

func category(c string) gen.FindingCategory {
	switch c {
	case "classification":
		return gen.FindingCategoryQuality
	case "refusal":
		return gen.FindingCategoryAgent
	}
	return gen.FindingCategory(c)
}

func stateActor(by string) gen.StateActor {
	switch by {
	case world.ByPhone:
		return gen.StateActorCompanion
	case world.ByAgent:
		return gen.StateActorAgent
	case world.ByMac:
		return gen.StateActorHuman
	}
	return ""
}

func actorInfo(a world.Actor) gen.ActorInfo {
	k := gen.ActorKind(a.Kind)
	if !k.Known() {
		k = gen.ActorKindSystem
	}
	return gen.ActorInfo{Kind: k, Name: a.Name, IsYou: a.Kind == "human"}
}

// docRef is the DocRef of a world doc id; ok is false for an unknown id.
func (a *Area) docRef(id string) (gen.DocRef, bool) {
	d, ok := a.w.Doc(id)
	if !ok {
		return gen.DocRef{}, false
	}
	return gen.DocRef{DocUID: d.ID, Path: d.Path, Title: d.Title, Authority: gen.AuthorityLabel(d.Authority.Label)}, true
}

// findingRow is the list row of f in its effective state.
func (a *Area) findingRow(f *world.Finding) gen.FindingRow {
	id, ver := ruleParts(f.Rule)
	st := a.findingState(f)
	row := gen.FindingRow{
		FindingID: f.ID, RuleID: id, RuleVersion: ver, Category: category(f.Category), Severity: gen.Severity(f.Severity),
		State: gen.FindingState(st.State), StateActor: stateActor(st.By), StateReason: st.Reason, Basis: gen.Basis(f.Basis),
		Title: f.Title, Line: int64(max(f.SubjectLine, 0)), DetectedAt: f.DetectedAt.UTC(), EvidenceChanged: f.Reopened,
	}
	if ref, ok := a.docRef(f.SubjectID); ok {
		row.Subject = &ref
	}
	if len(f.Evidence) > 0 {
		row.StrongestEvidence = evLine(new(strongest(f.Evidence)))
	} else {
		row.StrongestEvidence = gen.EvidenceLine{Basis: gen.Basis(f.Basis), Text: f.Summary, Evidence: []gen.EvidenceRef{}}
	}
	if f.Attested {
		row.Attested = &gen.AttestedState{State: gen.FindingJudgmentIntentionalException, Agent: "Claude Code", At: f.DetectedAt.UTC()}
	}
	return row
}

// findingState is the effective state of f: the area's judgment over the world's.
func (a *Area) findingState(f *world.Finding) fstate {
	if a.turnedOff(f) {
		return fstate{State: world.StateSuppressed}
	}
	if s, ok := a.st.fs[f.ID]; ok {
		return *s
	}
	return fstate{State: f.State, By: f.StateBy, At: f.StateAt, Reason: f.StateReason}
}

func fixPrompt(f *world.Finding) string {
	if f.FixPrompt != "" {
		return f.FixPrompt
	}
	return fmt.Sprintf("In %s at line %d: %s Change only what the finding names and keep the rest of the document as written.",
		f.SubjectPath, max(f.SubjectLine, 1), f.Summary)
}

// peeks shows the lines around the finding: from the committed source when the doc has it, else the evidence.
func (a *Area) peeks(f *world.Finding) []gen.PeekExcerpt {
	line := max(f.SubjectLine, 1)
	if src, err := a.w.Source(f.SubjectID); err == nil {
		lines := strings.Split(string(src), "\n")
		from := max(line-2, 1)
		to := min(line+2, len(lines))
		if from <= to {
			return []gen.PeekExcerpt{{
				Label: f.SubjectPath, Path: f.SubjectPath, DocUID: f.SubjectID, StartLine: int64(from),
				Lines: lines[from-1 : to], Highlight: &gen.LineRange{Start: int64(line), End: int64(line)},
			}}
		}
	}
	e := strongest(f.Evidence)
	text := e.Text
	if text == "" {
		text = f.Summary
	}
	return []gen.PeekExcerpt{{Label: f.SubjectPath, Path: f.SubjectPath, DocUID: f.SubjectID, StartLine: int64(line), Lines: []string{text}}}
}

func nextStates(cur string) []gen.FindingJudgment {
	all := []gen.FindingJudgment{
		gen.FindingJudgmentConfirmed, gen.FindingJudgmentVerifiedCorrect, gen.FindingJudgmentHistorical,
		gen.FindingJudgmentIntentionalException, gen.FindingJudgmentDismissed, gen.FindingJudgmentSuspected,
	}
	switch cur {
	case world.StateResolved, world.StateSuppressed:
		return []gen.FindingJudgment{}
	}
	out := make([]gen.FindingJudgment, 0, len(all))
	for _, s := range all {
		if string(s) != cur {
			out = append(out, s)
		}
	}
	return out
}

func itemKind(k string) gen.TodayItemKind {
	switch k {
	case world.ItemFlaggedFromPhone:
		return gen.TodayItemKindFlaggedFromPhone
	case world.ItemConfirmFromPhone:
		return gen.TodayItemKindConfirmFromPhone
	}
	return gen.TodayItemKind(k)
}

// turnedOff reports whether f's check is turned off in the demo's service settings (checks.off) and f may be hidden:
// the same rule as the real findings service (service/rules.IsOff).
func (a *Area) turnedOff(f *world.Finding) bool {
	if a.st.settings == nil {
		return false
	}
	id, _ := ruleParts(f.Rule)
	return rules.IsOff(cs.Strings(a.st.settings.service, cs.ChecksOff), id)
}
