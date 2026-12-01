package adr

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
)

var (
	bullet = regexp.MustCompile(`^(\s*)(?:[-*+]|\d+[.)])\s+(.*)$`)
	// outcomeWord splits "Title. Rejected: reason", "Title (chosen)" and "Title - rejected, reason".
	outcomeWord = regexp.MustCompile(`(?i)(?:[.:;(]|\s[-–—])\s*\(?(chosen option|chosen|selected|rejected|deferred|accepted|considered)\b[):.]*\s*[:.,\-–—]?\s*(.*)$`)
	chosenOpt   = regexp.MustCompile("(?is)chosen option:?\\s*(?:\"([^\"]+)\"|“([^”]+)”|'([^']+)'|`([^`]+)`|\\*\\*([^*]+)\\*\\*|([^,\\n]+))(?:\\s*,\\s*because\\s+([^\\n]+(?:\\n[^\\n]+)*?))?(?:\\n\\s*\\n|$)")
	nonAlnum    = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// option is one parsed list item or Pros-and-Cons subsection.
type option struct {
	title, reason, pros, cons string
	outcome                   contract.OptionOutcome
}

// optionsOf returns the decision's options with their outcomes and the
// rationale quote (the "because" of a MADR "Chosen option").
func optionsOf(src string, secs []doc.Section, decisionText string, status contract.DecisionStatus) ([]contract.DecisionOption, string) {
	var opts []option
	if i := findSection(secs, optionNames); i >= 0 {
		for _, it := range listItems(sectionText(src, secs, i)) {
			opts = append(opts, parseOption(it))
		}
	}
	if i := findSection(secs, prosConsNames); i >= 0 {
		opts = addProsCons(src, secs, i, opts)
	}

	chosen, because := chosenOption(decisionText)
	if chosen != "" {
		k := indexOf(opts, chosen)
		if k < 0 {
			opts = append(opts, option{title: chosen})
			k = len(opts) - 1
		}
		if opts[k].outcome == "" {
			opts[k].outcome = contract.OptionChosen
		}
		if opts[k].reason == "" {
			opts[k].reason = because
		}
	}
	anyChosen := false
	for i := range opts {
		anyChosen = anyChosen || opts[i].outcome == contract.OptionChosen
	}
	res := make([]contract.DecisionOption, len(opts))
	for i, o := range opts {
		if o.outcome == "" {
			o.outcome = contract.OptionConsidered
			if anyChosen && status != contract.DecisionProposed {
				o.outcome = contract.OptionRejected
			}
		}
		res[i] = contract.DecisionOption{
			Ordinal: i + 1, Title: o.title, Outcome: o.outcome, Pros: o.pros, Cons: o.cons,
			Reason: o.reason, SubjectTokens: []doc.SubjectToken{},
		}
	}
	return res, because
}

// listItems returns the top-level list items of body, continuation lines joined.
func listItems(body string) []string {
	var items []string
	cur := -1
	for line := range strings.SplitSeq(body, "\n") {
		if m := bullet.FindStringSubmatch(line); len(m) > 0 && m[1] == "" {
			items = append(items, m[2])
			cur = len(items) - 1
			continue
		}
		if t := strings.TrimSpace(line); t != "" && cur >= 0 && (line[0] == ' ' || line[0] == '\t') {
			items[cur] += " " + t
		} else if t == "" {
			continue
		} else {
			cur = -1
		}
	}
	for i := range items {
		items[i] = plain(items[i])
	}
	return items
}

// parseOption reads "Title. Rejected: reason" style items; a plain title has no outcome yet.
func parseOption(item string) option {
	loc := outcomeWord.FindStringSubmatchIndex(item)
	if loc == nil {
		return option{title: strings.TrimRight(item, ". ")}
	}
	word := strings.ToLower(item[loc[2]:loc[3]])
	o := option{title: strings.TrimRight(strings.TrimSpace(item[:loc[0]]), ". "), reason: strings.TrimSpace(item[loc[4]:loc[5]])}
	switch word {
	case "chosen", "chosen option", "selected", "accepted":
		o.outcome = contract.OptionChosen
	case "rejected":
		o.outcome = contract.OptionRejected
	case "deferred":
		o.outcome = contract.OptionDeferred
	default:
		o.outcome = contract.OptionConsidered
	}
	return o
}

// addProsCons fills pros and cons from the sub-headings below section i, one
// per option, matched by title; an unknown title adds an option.
func addProsCons(src string, secs []doc.Section, i int, opts []option) []option {
	for j := i + 1; j < len(secs) && secs[j].Level > secs[i].Level; j++ {
		title := plain(secs[j].Heading)
		k := indexOf(opts, title)
		if k < 0 {
			opts = append(opts, option{title: title})
			k = len(opts) - 1
		}
		var pros, cons []string
		for _, it := range listItems(sectionText(src, secs, j)) {
			head, rest, ok := strings.Cut(it, ",")
			switch w := strings.ToLower(strings.TrimSpace(head)); {
			case ok && w == "good":
				pros = append(pros, afterBecause(rest))
			case ok && w == "bad":
				cons = append(cons, afterBecause(rest))
			}
		}
		opts[k].pros, opts[k].cons = strings.Join(pros, "\n"), strings.Join(cons, "\n")
	}
	return opts
}

func afterBecause(s string) string {
	s = strings.TrimSpace(s)
	if r, ok := strings.CutPrefix(strings.ToLower(s), "because "); ok {
		return strings.TrimSpace(s[len(s)-len(r):])
	}
	return s
}

// chosenOption reads MADR's `Chosen option: "X", because Y`.
func chosenOption(text string) (title, because string) {
	m := chosenOpt.FindStringSubmatch(text)
	if m == nil {
		return "", ""
	}
	for _, g := range m[1:7] {
		if g != "" {
			title = collapse(g)
			break
		}
	}
	return strings.TrimRight(title, ". "), collapse(m[7])
}

func normTitle(s string) string {
	return strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(s), " "), " ")
}

func indexOf(opts []option, title string) int {
	t := normTitle(title)
	for i := range opts {
		if normTitle(opts[i].title) == t {
			return i
		}
	}
	return -1
}
