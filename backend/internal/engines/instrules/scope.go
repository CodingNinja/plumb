package instrules

import (
	"regexp"
	"strings"
)

// A rule "names its scope" when the instruction says where or when it applies: a lead-in clause ("When fetching
// real data: ...", "Before you commit, ..."), a condition before the always/never word ("In Python code, never
// ..."), or a heading or lead-in line just above it ("**In Python code:**"). Such a rule is not "no limits"; it is
// limited by its own words. This reads the sentence's structure of condition and consequence, not a list of
// forbidden words: a bare "Never print a credential." still has no scope and stays a candidate.
var (
	scopeLead = regexp.MustCompile(`(?i)^\W*(when|whenever|before|after|while|during|once|until|if|unless|for|in|on|at|inside|outside|within|under|per|with|from|as soon as|every time|each time)\b[^.;]{2,}[,:]`)
	// scopeBeforeModal finds a condition clause that comes before the always/never word: "..., when X, never Y".
	scopeBeforeModal = regexp.MustCompile(`(?i)\b(when|whenever|before|after|while|during|once|if|unless|in|on|for)\b[^.;]{2,}[,:]\s*[^.;]*\b(always|never|must|must not|do not|don't)\b`)
	// scopeHeading is a line above that opens a scope: "In Python code:", "**When fetching real data**:".
	scopeHeading = regexp.MustCompile(`(?i)^\W*(when|whenever|before|after|while|during|once|if|for|in|on|at)\b[^.;]{2,}:\W*$`)
)

// namesScope reports whether the directive's own words, or the lead-in line above it in its file, say where or when
// it applies. above are the lines before the directive's line, nearest last.
func namesScope(text string, above []string) bool {
	t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(text), "-*+>0123456789. \t"))
	t = strings.ReplaceAll(t, "**", "")
	if scopeLead.MatchString(t) || scopeBeforeModal.MatchString(t) {
		return true
	}
	for i := len(above) - 1; i >= 0 && i >= len(above)-6; i-- {
		l := strings.TrimSpace(above[i])
		if l == "" {
			continue
		}
		l = strings.TrimSpace(strings.ReplaceAll(l, "**", ""))
		if strings.HasPrefix(l, "#") {
			return false // a section heading names a topic, not a condition
		}
		if scopeHeading.MatchString(l) {
			return true
		}
		if !strings.HasPrefix(strings.TrimSpace(above[i]), "-") && !strings.HasPrefix(strings.TrimSpace(above[i]), "*") {
			return false // an ordinary paragraph line above: not a lead-in
		}
	}
	return false
}
