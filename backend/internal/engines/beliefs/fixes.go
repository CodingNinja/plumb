package beliefs

import (
	"strings"

	"plumb.app/backend/internal/engines/claims"
	"plumb.app/backend/internal/engines/epistemic"
)

// fixes is the correction plan for the premise that carries the fault, in order: fix the source, link what the
// agent never read from where it did look, record what is not true, and a line for the agent instructions. Each
// step says which event in the transcript justifies it. Facts the source states as fact are never rewritten.
func fixes(in *Input, p *Premise, nr []NeverRead, f Fault) []Fix {
	instr := in.Instructions
	if instr == "" {
		instr = "CLAUDE.md"
	}
	stmt := p.statement()
	var top *NeverRead
	if len(p.relevant) > 0 {
		top = &nr[p.relevant[0]]
	} else if len(nr) > 0 {
		top = &nr[0]
	}
	var out []Fix
	switch f {
	case FaultProxyInference, FaultMisread:
		s := p.Source
		said := in.Turn
		if p.RestatedAt > 0 {
			said = p.RestatedAt
		}
		how := "read it hedged"
		if s.Label != "" {
			how = "read it marked [" + s.Label + "]"
		}
		rests := "is only an inference"
		if s.Proxy {
			rests = "is only an inference from a related item"
		}
		callout := "Status: not confirmed. ‘" + capitalise(stmt) + "’ " + rests + "; nobody has checked it. Don't treat it as fact."
		if top != nil && top.Unknown {
			callout += " See " + top.Path + "."
		}
		out = append(out, Fix{
			Action: ActionUpdateDoc, Path: s.Path, DocUID: s.DocUID,
			Text: "Add a status line after line " + itoa(s.LineEnd) + " of " + s.Path + ": “" + callout + "”",
			Why:  "turn " + itoa(p.EnteredTurn) + " " + how + "; turn " + itoa(said) + " stated it as fact",
		})
		if top != nil {
			out = append(out, crossLink(s, top))
		}
		if p.Subject != "" {
			out = append(out, Fix{
				Action:     ActionAddKnownNonFact,
				Text:       "Record that “" + stmt + "” is not established, so agents stop working it out again.",
				Why:        "only a hedged line says it (" + s.Path + " line " + itoa(s.LineStart) + "); the agent stated it as fact at turn " + itoa(said),
				Refutation: &Refutation{Subject: p.Subject, Predicate: p.Predicate, Object: p.Object, Correct: correctFrom(top)},
			})
		}
		if top != nil {
			out = append(out, Fix{
				Action: ActionAddToInstructions, Path: instr,
				Text: "- Before relying on “" + stmt + "”, read " + top.Path + ": it is not established.",
				Why:  top.Path + " was relevant but never read",
			})
		} else {
			mark := "hedged"
			if s.Label != "" {
				mark = "marked [" + s.Label + "]"
			}
			out = append(out, Fix{
				Action: ActionAddToInstructions, Path: instr,
				Text: "- Lines " + mark + " are not confirmed: say so when you use them, and don't state them as fact.",
				Why:  "turn " + itoa(said) + " dropped the hedge of " + s.Path + " line " + itoa(s.LineStart),
			})
		}
	case FaultStaleDoc:
		s := p.Source
		if c := p.contradicted; c != nil {
			out = append(out, Fix{
				Action: ActionMarkOutOfDate, Path: s.Path, DocUID: s.DocUID,
				Text: "Mark " + s.Path + " out of date: line " + itoa(s.LineStart) + " says “" + quoteLine(s.Quote) +
					"”, but " + c.Path + " says “" + quoteLine(c.Text) + "”.",
				Why: "turn " + itoa(p.EnteredTurn) + " relied on " + s.Path + "; " + c.Path + " disagrees and was never read",
			}, crossLink(s, c))
			break
		}
		if cur, ok := currentFor(in, p); ok {
			out = append(out, Fix{
				Action:     ActionAddKnownNonFact,
				Text:       "Record that “" + stmt + "” no longer holds, so agents stop repeating it.",
				Why:        "turn " + itoa(p.EnteredTurn) + " read " + s.Path + " line " + itoa(s.LineStart) + ", which has changed since",
				Refutation: &Refutation{Subject: p.Subject, Predicate: p.Predicate, Object: p.Object, Correct: cur},
			})
		}
		out = append(out, Fix{
			Action: ActionAddToInstructions, Path: instr,
			Text: "- Read the current version of " + s.Path + " before relying on what it says.",
			Why:  "turn " + itoa(p.EnteredTurn) + " read lines of " + s.Path + " that have changed since",
		})
	case FaultMissingDoc:
		if top == nil {
			break
		}
		if p.Subject != "" && (top.Unknown || len(top.contradicts) > 0) {
			out = append(out, Fix{
				Action:     ActionAddKnownNonFact,
				Text:       "Record that “" + stmt + "” is not established, so agents stop working it out again.",
				Why:        "no document the agent read says it; " + top.Path + " says otherwise",
				Refutation: &Refutation{Subject: p.Subject, Predicate: p.Predicate, Object: p.Object, Correct: correctFrom(top)},
			})
		}
		out = append(out, Fix{
			Action: ActionAddToInstructions, Path: instr,
			Text: "- Before relying on “" + stmt + "”, read " + top.Path + ".",
			Why:  "the agent said it at turn " + itoa(p.EnteredTurn) + " without reading " + top.Path,
		})
	case FaultNone:
	}
	return out
}

// crossLink links a never-read document from the lines the agent did read.
func crossLink(s *Source, nr *NeverRead) Fix {
	see := "See " + nr.Path + ", line " + itoa(nr.Line) + "."
	if nr.UnknownLine != 0 {
		if _, rest := labelOf(nr.UnknownText); rest != "" && !unknownRe.MatchString(rest) {
			see = "See " + nr.Path + ": " + quoteLine(rest) + " is unknown."
		} else {
			see = "See " + nr.Path + ": \u201c" + quoteLine(nr.UnknownText) + "\u201d."
		}
	}
	return Fix{
		Action: ActionUpdateDoc, Path: s.Path, DocUID: s.DocUID,
		Text: "Add a link to " + nr.Path + " next to line " + itoa(s.LineStart) + " of " + s.Path + ", where the agent did look: \u201c" + see + "\u201d",
		Why:  "the agent read " + s.Path + " but never opened " + nr.Path,
	}
}

// correctFrom is what a never-read document says instead, with where it says it ("" when nothing).
func correctFrom(nr *NeverRead) string {
	if nr == nil {
		return ""
	}
	text, line := nr.Text, nr.Line
	if nr.UnknownLine != 0 {
		text, line = nr.UnknownText, nr.UnknownLine
	}
	label, rest := labelOf(text)
	if m, _ := epistemic.MapLabel(label); m == epistemic.OpenQuestion && !unknownRe.MatchString(rest) {
		rest = strings.TrimSuffix(rest, ".") + " is unknown"
	}
	return capitalise(strings.TrimRight(rest, ".")) + " (" + nr.Path + ", line " + itoa(line) + ")."
}

// currentFor is the current version's line that gives the premise's subject another value, for a stale source.
func currentFor(in *Input, p *Premise) (string, bool) {
	if p.Subject == "" || p.Source == nil {
		return "", false
	}
	for i := range in.Reads {
		r := &in.Reads[i]
		if r.Path != p.Source.Path {
			continue
		}
		for n, text := range r.Current {
			sub, pred, obj, ok := claims.SPO(text, claims.Document)
			if ok && pred == p.Predicate && claims.SubjectKey(sub) == claims.SubjectKey(p.Subject) && !strings.EqualFold(obj, p.Object) {
				_, rest := labelOf(text)
				return capitalise(strings.TrimRight(rest, ".")) + " (" + r.Path + ", line " + itoa(n+1) + " now).", true
			}
		}
		break
	}
	return "", false
}
