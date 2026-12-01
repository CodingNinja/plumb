package markdown

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// RuleSectionDecision is the extractor id of a '## Decision' heading read as a decision (spec 10.10).
const RuleSectionDecision = "markdown.decision_section@1"

var outcomeWord = regexp.MustCompile(`(?i)^(.*?)\s*[.:;(\-–—]\s*\(?(chosen|selected|rejected|deferred|accepted|considered)\b[):.]*\s*[:.,\-–—]?\s*(.*)$`)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// sectionIntent says which kind of document a path is, from its folder or its front matter type:
// "plan", "investigation" or "design"; "" when it is none of them.
func sectionIntent(p core.RepoPath, fm *doc.Frontmatter) string {
	if fm != nil {
		if v, ok := fm.Lookup("type"); ok {
			if k := intentWord(v.Text); k != "" {
				return k
			}
		}
	}
	segs := strings.Split(strings.ToLower(p.String()), "/")
	for _, s := range segs[:max(len(segs)-1, 0)] {
		if k := intentWord(s); k != "" {
			return k
		}
	}
	return ""
}

func intentWord(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, k := range []string{"investigation", "plan", "design"} {
		if s == k || s == k+"s" {
			return k
		}
	}
	return ""
}

func isDecisionHeading(h string) bool {
	h = strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(h), ":")))
	return h == "decision" || h == "decisions"
}

// sectionDecisions reads each Decision/Decisions heading of a plan, investigation or design document as an
// inferred decision (never an ADR: the ADR adapter's observed decisions win the merge).
func sectionDecisions(in contract.Input, d *doc.ParsedDocument) []contract.DecisionRecord {
	kind := sectionIntent(in.Path, d.Frontmatter)
	if kind == "" {
		return nil
	}
	stem := nonSlug.ReplaceAllString(strings.ToLower(fileTitle(in.Path)), "-")
	stem = strings.Trim(stem, "-")
	if stem == "" {
		return nil
	}
	var out []contract.DecisionRecord
	for i := range d.Sections {
		s := &d.Sections[i]
		if s.Level == 0 || !isDecisionHeading(s.Heading) {
			continue
		}
		var parts []string
		for j := range d.TextBlocks {
			if b := &d.TextBlocks[j]; b.SectionOrdinal == s.Ordinal && b.Kind != doc.TextHeading {
				parts = append(parts, b.Text)
			}
		}
		text := strings.TrimSpace(strings.Join(parts, "\n\n"))
		if text == "" {
			continue
		}
		key := kind + ":" + stem
		if len(out) > 0 {
			key += "-" + s.Anchor
		}
		out = append(out, contract.DecisionRecord{
			Key: key, Title: d.Title, Status: contract.DecisionAccepted,
			SourceKind: contract.DecisionFromDocSection, SourceAnchor: s.Anchor, SourceRange: s.Range,
			DecisionText: text, Options: sectionOptions(d),
			Extractor: RuleSectionDecision, Basis: doc.BasisInferred,
		})
	}
	return out
}

// sectionOptions reads the list items of an "Alternatives considered" / "Options" section written as
// "Title: chosen|rejected|deferred. reason".
func sectionOptions(d *doc.ParsedDocument) []contract.DecisionOption {
	opts := []contract.DecisionOption{}
	for i := range d.Sections {
		h := strings.ToLower(strings.TrimSpace(d.Sections[i].Heading))
		if h != "alternatives considered" && h != "alternatives" && h != "options" && h != "options considered" {
			continue
		}
		for j := range d.TextBlocks {
			b := &d.TextBlocks[j]
			if b.SectionOrdinal != d.Sections[i].Ordinal || b.Kind != doc.TextListItem {
				continue
			}
			m := outcomeWord.FindStringSubmatch(strings.TrimSpace(b.Text))
			if m == nil {
				continue
			}
			o := contract.OptionConsidered
			switch strings.ToLower(m[2]) {
			case "chosen", "selected", "accepted":
				o = contract.OptionChosen
			case "rejected":
				o = contract.OptionRejected
			case "deferred":
				o = contract.OptionDeferred
			}
			opts = append(opts, contract.DecisionOption{
				Ordinal: len(opts) + 1, Title: strings.TrimSpace(m[1]), Outcome: o, Reason: strings.TrimSpace(m[3]),
				SubjectTokens: []doc.SubjectToken{},
			})
		}
	}
	return opts
}
