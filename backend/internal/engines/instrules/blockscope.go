package instrules

import (
	"regexp"
	"strings"
)

// The directive extractor judges one sentence at a time, so a "Never ..." sentence that follows its bullet's own
// "When fetching data:" opening has lost that opening. A person reads the whole bullet, so this does too: an
// always/never sentence is scoped when the block (bullet or paragraph) it is written in gives it a scope.
//
//	(a) the block opens with a condition clause ("When ...:", "If ...,", bold or not), which covers every sentence
//	    of the block, however late;
//	(b) the block names a place: a path, file or folder in backticks, or "under X/";
//	(c) the block is a nested bullet, or a bullet under a lead-in paragraph, and a parent gives such a condition.
//
// A section heading is not a scope: it names a topic ("Your report says"), not a place or a condition, so a bare
// rule under one still has no limits.
var (
	listMarker = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+`)
	codeSpan   = regexp.MustCompile("`([^`]*)`")
	// placeSpan is the inside of a backtick span that names a place: it has a slash ("web/src", "data/") or ends in
	// a file extension ("tokens.ts"), and is not a command (no spaces).
	placeSpan = regexp.MustCompile(`^\S*(/|[\w-]\.(go|ts|tsx|js|jsx|mjs|py|sh|swift|rs|md|json|yaml|yml|toml|txt|css|html|sql|lock|cue|csv|env|conf|cfg|ini|xml|proto))$`)
	// underPlace is the prose form: "under data/".
	underPlace = regexp.MustCompile(`(?i)\bunder\s+[\w.~-]+/`)
	// label is a short opening label sentence ("Screens too.", "Rule:") that precedes the real opening.
	label = regexp.MustCompile(`^[^.!?:]{1,40}[.!?:]\s+`)
	// leadSentenceEnd splits a lead-in paragraph into sentences.
	leadSentenceEnd = regexp.MustCompile(`[.!?]\s+`)
)

// blockNamesScope reports whether the block of file lines that holds the directive at line (1-based) gives it a
// scope by (a), (b) or (c) above. lines are the whole file; an unknown file (nil) gives no scope.
func blockNamesScope(lines []string, line int) bool {
	if line < 1 || line > len(lines) {
		return false
	}
	start := blockStart(lines, line-1)
	end := blockEnd(lines, line-1)
	if hasPlace(strings.Join(lines[start:end+1], " ")) {
		return true
	}
	if openingCondition(plainBlock(lines[start : end+1])) {
		return true
	}
	for hops := 0; hops < 4; hops++ {
		pstart, ok := parentStart(lines, start)
		if !ok {
			return false
		}
		pend := blockEnd(lines, pstart)
		if anySentenceCondition(plainBlock(lines[pstart : pend+1])) {
			return true
		}
		start = pstart
	}
	return false
}

// hasPlace reports whether text names a place: a path, file or folder in backticks, or "under X/".
func hasPlace(text string) bool {
	if underPlace.MatchString(text) {
		return true
	}
	for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
		if placeSpan.MatchString(strings.TrimSpace(m[1])) {
			return true
		}
	}
	return false
}

// openingCondition reports whether the block text opens with a condition clause, after an optional short label.
func openingCondition(text string) bool {
	if scopeLead.MatchString(text) {
		return true
	}
	if loc := label.FindStringIndex(text); loc != nil && len(strings.Fields(text[:loc[1]])) <= 5 {
		return scopeLead.MatchString(text[loc[1]:])
	}
	return false
}

// anySentenceCondition reports whether any sentence of a lead-in text starts with a condition clause.
func anySentenceCondition(text string) bool {
	if openingCondition(text) {
		return true
	}
	for _, loc := range leadSentenceEnd.FindAllStringIndex(text, -1) {
		if scopeLead.MatchString(text[loc[1]:]) {
			return true
		}
	}
	return false
}

// plainBlock joins the block's lines into one text without the list marker, bold marks and backticks. A dot inside
// a backtick span is hidden ("a.go" is not a sentence end).
func plainBlock(block []string) string {
	s := strings.Join(block, " ")
	s = listMarker.ReplaceAllString(s, "")
	s = codeSpan.ReplaceAllStringFunc(s, func(m string) string {
		return strings.ReplaceAll(strings.Trim(m, "`"), ".", "_")
	})
	for _, mark := range []string{"**", "__"} {
		s = strings.ReplaceAll(s, mark, "")
	}
	return strings.Join(strings.Fields(strings.TrimLeft(s, " \t>")), " ")
}

func isBlockBreak(line string) bool {
	t := strings.TrimSpace(line)
	return t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// blockStart is the first line of the bullet or paragraph that line i (0-based) belongs to.
func blockStart(lines []string, i int) int {
	for i > 0 && !listMarker.MatchString(lines[i]) && !isBlockBreak(lines[i-1]) {
		i--
	}
	return i
}

// blockEnd is the last line of the bullet or paragraph that holds line i (0-based).
func blockEnd(lines []string, i int) int {
	for i+1 < len(lines) && !isBlockBreak(lines[i+1]) && !listMarker.MatchString(lines[i+1]) {
		i++
	}
	return i
}

func indentOf(line string) int {
	n := 0
	for _, c := range line {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

// parentStart finds the first line of the block that leads in the block starting at line start (0-based): the
// nearest earlier bullet or paragraph that is indented less, or, for a bullet that is not indented, the paragraph
// just above its list. A heading or a code fence ends the search.
func parentStart(lines []string, start int) (int, bool) {
	cur := indentOf(lines[start])
	isItem := listMarker.MatchString(lines[start])
	for j := start - 1; j >= 0; j-- {
		l := lines[j]
		t := strings.TrimSpace(l)
		switch {
		case t == "":
			continue
		case strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			return 0, false
		case indentOf(l) < cur:
			return blockStart(lines, j), true
		case cur == 0 && isItem && !listMarker.MatchString(l):
			if p := blockStart(lines, j); !listMarker.MatchString(lines[p]) {
				return p, true
			}
		}
	}
	return 0, false
}
