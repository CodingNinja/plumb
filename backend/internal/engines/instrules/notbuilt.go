package instrules

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// A new project's instruction file names the files it is about to create: "put the unit checks in `core/units.py`".
// None of them is in the repository and history never saw one, so "no longer exists" would be false (greenfield
// report D2). Such a reference is collected instead, and each instruction file that names any gets one quiet card
// listing them, which closes by itself as the files are created.

// ignoredCue: the sentence says the place is kept out of git, so it is never in the repository and is not a plan.
var ignoredCue = regexp.MustCompile(`(?i)(git-?ignored|\.gitignore|not committed|never committed|kept out of git)`)

// notBuilt reports whether r (a missing reference that history never saw) plainly names a file or folder of this
// repository that is meant to exist: a plain path with a folder or a document's extension, in a sentence that does
// not place it outside the repository, give it as an example, or keep it out of git.
func notBuilt(r *Ref, lines []string) bool {
	written := strings.Trim(strings.TrimSpace(r.Excerpt), "`")
	target := strings.TrimSpace(r.Target)
	if target == "" {
		return false
	}
	if strings.ContainsAny(written, "[]()") {
		written = target // a Markdown link: its destination is what resolved, not the link text
	}
	if !plainPath(written, target) {
		return false
	}
	low := strings.ToLower(strings.Trim(target, "/"))
	if dot := strings.LastIndexByte(low, '.'); !strings.Contains(low, "/") && (dot <= 0 || !documentExts[low[dot:]]) {
		return false
	}
	ctx := sentenceAround(lines, r.Line, target)
	ctx = strings.ReplaceAll(ctx, strings.TrimRight(target, "/"), " ")
	return !externalCue.MatchString(ctx) && !exampleCue.MatchString(ctx) && !ignoredCue.MatchString(ctx)
}

// notBuiltFile is the not-built references of one instruction file, in input order.
type notBuiltFile struct {
	refs []*Ref
}

// notBuiltCard is the one instructions.not_built_yet finding of a file: the distinct targets, sorted, and one
// evidence row per reference (capped at MaxNotBuiltEvidence).
func (b builder) notBuiltCard(f *notBuiltFile) (engine.Candidate, error) {
	first := f.refs[0]
	var targets []string
	ev := make([]engine.Evidence, 0, min(len(f.refs), MaxNotBuiltEvidence))
	for _, r := range f.refs {
		t := strings.Trim(r.Target, "/")
		if !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
		if len(ev) < MaxNotBuiltEvidence {
			ev = append(ev, lineOf(r.Path, r.ContentOID, r.Line, r.Excerpt, engine.EvidencePathMention))
		}
	}
	slices.Sort(targets)
	shown := make([]string, 0, min(len(targets), MaxNotBuiltTargets))
	for _, t := range targets[:min(len(targets), MaxNotBuiltTargets)] {
		shown = append(shown, "`"+t+"`")
	}
	values := map[string]string{
		"path": first.Path, "count": strconv.Itoa(len(targets)), "target": targets[0], "targets": strings.Join(shown, ", "),
		"one": "", "more": "",
	}
	if len(targets) == 1 {
		values["one"] = "yes"
	}
	if n := len(targets) - MaxNotBuiltTargets; n > 0 {
		values["more"] = strconv.Itoa(n)
	}
	// The file's content plus the targets: the card changes when the list does.
	key := first.ContentOID + ":" + strings.Join(targets, ",")
	return b.make(RuleNotBuiltYet, docSubject(first.Doc, first.Path, first.Line), first.Doc, key, ev, values,
		"Create the files as planned, or correct a path that is wrong.")
}
