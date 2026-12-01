package lists

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"plumb.app/backend/internal/core/attribution"
	"plumb.app/backend/internal/engines/subsystems"
	"plumb.app/backend/internal/store"
)

// The System page and list say "not sure" instead of a wrong guess for a system's source of truth and its one
// paragraph summary (design/ideas.ai-curator.md section 1; the rule is attribution.Decide, the bars are in
// attribution/bars.go). This file only gathers the evidence and the confidence; Decide makes the call.

// sureSystem is what the rule needs to know about the system.
type sureSystem struct {
	key, title string
	roots      []string
}

// sureDoc is the document a source of truth or a summary is taken from.
type sureDoc struct {
	uid, path, intent string
	// chosen: a person chose it as the system's main document (.plumb/curation.json), so it is about the system.
	chosen bool
}

// aboutSystem says whether a document is about the system: it sits under one of the system's own folders (a
// repository-wide root says nothing), or its path is named for the system.
func aboutSystem(s sureSystem, path string) (inside, named bool) {
	for _, r := range s.roots {
		if r != "" && r != "." && under(r, path) {
			inside = true
		}
	}
	lower := strings.ToLower(path)
	for _, w := range nameWords(s.title, s.key) {
		if strings.Contains(lower, w) {
			named = true
		}
	}
	return inside, named
}

// nameWords are the words of the system's name worth matching in a path (three letters or more, lower case).
func nameWords(names ...string) []string {
	var out []string
	for _, n := range names {
		for _, w := range strings.FieldsFunc(strings.ToLower(n), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if len(w) >= 3 {
				out = append(out, w)
			}
		}
	}
	return out
}

// authorityScale turns a gap in authority points (0 to 100) into the margin the rule compares with its bar.
const authorityScale = 60.0

func marginOf(gap int) float64 {
	return min(1, max(0, float64(gap)/authorityScale))
}

// decideSource asks the rule whether doc may be shown as the source of truth of the system. gap is its lead over
// the next-best candidate in authority points, -1 when it has no rival (or was chosen outright).
func decideSource(s sureSystem, d sureDoc, gap int) attribution.Decision {
	inside, named := aboutSystem(s, d.path)
	conf := 0.4
	var ev []attribution.Evidence
	switch {
	case inside && named:
		conf = 0.97
	case inside || named:
		conf = 0.9
	}
	if inside {
		ev = append(ev, attribution.Evidence{Ref: "doc:" + d.uid, Text: d.path})
	}
	if named {
		ev = append(ev, attribution.Evidence{Ref: "doc:" + d.uid, Text: d.path})
	}
	margin := conf
	if gap >= 0 {
		margin = marginOf(gap)
	}
	dec := attribution.Decide(attribution.Attribution{
		Kind:    attribution.SystemSourceOfTruth,
		Subject: attribution.Ref{ID: "system:" + s.key, Name: s.title},
		Target:  attribution.Ref{ID: "doc:" + d.uid, Name: d.path},
		Source:  attribution.Heuristic, Confidence: conf, Margin: margin, Evidence: ev,
	})
	return dec
}

// notSureSource is the sentence the page shows in place of a source of truth Plumb isn't sure of.
func notSureSource(s sureSystem, d sureDoc, dec attribution.Decision) string {
	inside, named := aboutSystem(s, d.path)
	why := dec.Why
	switch {
	case !inside && !named:
		why = fmt.Sprintf("The best match, %s, is outside %s's folders and isn't named for it.", d.path, name(s))
	case dec.Why == "More than one fits about equally well.":
		why = "Two documents look about equally like the main one."
	}
	return strings.TrimSpace(dec.Reason + " " + why)
}

func name(s sureSystem) string {
	if t := strings.TrimSpace(s.title); t != "" {
		return t
	}
	return s.key
}

// metaParagraph matches an opening paragraph that talks about the document itself, not the thing it documents.
var metaParagraph = regexp.MustCompile(`(?i)^\s*(?:the\s+)?(?:this|these)\s+(?:(?:\w+[ -]){0,2})?(?:document|doc|documents|file|page|readme|guide|spec|specification|note|notes|section|folder|directory|repo|repository)\b|^\s*(?:the\s+)?(?:purpose|goal|aim|scope)\s+of\s+this\s+\w+|^\s*(?:see|refer to|read)\s|^\s*(?:status|last updated|updated|owner|author|date|version)\s*:|^\s*(?:table of contents|contents|index)\b`)

// overviewIntent is the kinds of document whose opening paragraph says what the thing is.
func overviewIntent(intent string) bool {
	switch intent {
	case "readme", "architecture", "overview":
		return true
	}
	return false
}

// decideSummary asks the rule whether paragraph, the first of doc, may be quoted as the system's one-paragraph
// summary: the document must be about the system and an overview, and the paragraph must describe the thing, not
// the document. note is the plain-words reason when it may not.
func decideSummary(s sureSystem, d sureDoc, paragraph string) (ok bool, note string) {
	inside, named := aboutSystem(s, d.path)
	inside = inside || d.chosen
	conf := 0.4
	if inside || named {
		conf = 0.9
	}
	if overviewIntent(d.intent) {
		conf += 0.07
	} else {
		conf -= 0.1
	}
	text := strings.Join(strings.Fields(paragraph), " ")
	meta := metaParagraph.MatchString(text)
	if meta || text == "" {
		conf = 0.2
	}
	dec := attribution.Decide(attribution.Attribution{
		Kind:    attribution.SystemSummary,
		Subject: attribution.Ref{ID: "system:" + s.key, Name: s.title},
		Target:  attribution.Ref{ID: "doc:" + d.uid, Name: d.path},
		Source:  attribution.Heuristic, Confidence: conf, Margin: conf,
		Evidence: []attribution.Evidence{{Ref: "doc:" + d.uid, Quote: firstSentence(text), Text: text}},
	})
	if dec.Verdict == attribution.Show {
		return true, ""
	}
	var why string
	switch {
	case meta:
		why = fmt.Sprintf("The first paragraph of %s describes the document, not %s.", d.path, name(s))
	case !inside && !named:
		why = fmt.Sprintf("%s is outside %s's folders and isn't named for it.", d.path, name(s))
	default:
		why = fmt.Sprintf("%s isn't an overview, so its first paragraph may not say what %s is.", d.path, name(s))
	}
	return false, strings.TrimSpace(dec.Reason + " " + why)
}

// chosenSource is the system's main document when a person chose it in .plumb/curation.json (ac-06): a Person
// attribution, which the shared rule shows outright, with no bar and no rival. A person may also have chosen that
// the system has none; note says so then. ok is false when no one chose, and Plumb's own match decides.
func (t *snapTable) chosenSource(rec *store.SubsystemRecord) (s *sourceFacts, note string, ok bool) {
	if !subsystems.ChosenSource(rec.Derivation.Reasons) {
		return nil, "", false
	}
	sys := sureSystemOf(rec)
	a := attribution.Attribution{Kind: attribution.SystemSourceOfTruth, Subject: attribution.Ref{ID: "system:" + sys.key, Name: sys.title}, Source: attribution.Person}
	d := t.docs[rec.CanonicalDoc]
	if rec.CanonicalDoc != "" {
		if d == nil {
			return nil, "", false // the chosen document is not in this snapshot: fall back to the guess
		}
		a.Target = attribution.Ref{ID: "doc:" + rec.CanonicalDoc, Name: d.Path.String()}
	}
	if attribution.Decide(a).Verdict != attribution.Show {
		return nil, fmt.Sprintf("You chose no main document for %s.", name(sys)), true
	}
	s = &sourceFacts{doc: d, chosen: true}
	_, s.verified = t.verified[rec.CanonicalDoc]
	return s, "", true
}
