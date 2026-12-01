package instrules

import (
	"regexp"
	"strings"
)

// A dead-reference finding says "this file no longer exists", and a wrong one costs more trust than a missed one.
// claimMissing therefore says so only when the mention plainly names a file of this repository that is gone. When it
// cannot tell (a glob, a placeholder, a system path, a folder that is built or created while working, a file of another
// project, an example, something the sentence says is deleted) the reference is left out: say less rather than more.
//
// A reference whose file moved (RenamedTo is set: history shows it) is always claimed, because that is the one case
// where Plumb knows the path existed.

// systemRoots are the first folders of absolute paths that belong to the machine, never to the repository.
var systemRoots = setOfWords(`dev tmp usr opt etc var bin sbin lib lib64 proc sys run srv mnt root home private
	library system applications volumes users cores nix`)

// generatedSegments are folders that exist only after a build, an install or a run, so a mention of one is not a
// pointer to a file of the repository.
var generatedSegments = setOfWords(`.venv venv .env node_modules build .build dist out target deriveddata __pycache__
	.cache .pytest_cache .mypy_cache .ruff_cache .tox .gradle .next .nuxt .turbo coverage site-packages pods
	carthage .git tmp temp scratch .tmp logs`)

// placeholderSegments are the stand-in names a guide uses for "your file".
var placeholderSegments = setOfWords(`foo bar baz xxx yyy your-file path/to`)

// documentExts are the extensions of a bare file name that plainly names a guide of the repository; any other bare
// name ("export.sh", "Makefile") may be a tool's own file and is not claimed on its own.
var documentExts = setOfWords(`.md .mdx .rst .txt .adoc`)

var (
	// externalCue: the sentence says the place is not in this repository.
	externalCue = regexp.MustCompile(`(?i)(github\.com/|gitlab\.com/|https?://|www\.|owner's|your own|` +
		`outside (of )?(the |this )?(repo|repository|project|tree)|on this machine|on your machine|` +
		`another (repo|repository|project)|other (repo|repository|project)|separate (repo|repository)|` +
		`upstream|analysis directory|home directory|sibling|sdk|vendor's|vendor provided|stock )`)
	// createCue: the sentence says the path is made or written to, so it need not exist yet.
	createCue = regexp.MustCompile(`(?i)\b(creat(e|es|ed|ing)|generat(e|es|ed|ing)|writ(e|es|ing) (it |them |this |that )?(to|into|in)|` +
		`written (to|into|in)|saves? (it |them )?(to|as|in|into)|saved (to|as|in|into)|outputs? (to|into)|emits?|produc(e|es|ed)|` +
		`dumps? (to|into)|logs? to|logged to|builds? (to|into)|will appear|appears? after|ends up in|lands? in)\b`)
	// goneCue: the sentence itself says the file is gone, so it is history and not a pointer.
	goneCue = regexp.MustCompile(`(?i)\b(deleted|removed|retired|gone|dropped|no longer|used to|was moved|were moved|` +
		`deprecated|obsolete)\b`)
	// exampleCue: the sentence gives a sample, not a real file.
	exampleCue = regexp.MustCompile(`(?i)(e\.g\.|i\.e\.|for example|for instance|such as|something like|\bsay\b|\bnamed\b|\bcalled\b)`)
)

func setOfWords(words string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(words) {
		m[w] = true
	}
	return m
}

// claimMissing reports whether r (a reference that did not resolve) may be reported as "no longer exists"; lines are
// the lines of the file that holds it (nil when unknown).
func claimMissing(r *Ref, lines []string) bool {
	if r.RenamedTo != "" {
		return true
	}
	written := strings.Trim(strings.TrimSpace(r.Excerpt), "`")
	target := strings.TrimSpace(r.Target)
	if target == "" {
		return false
	}
	if strings.HasPrefix(written, "[[") {
		return true // a wikilink names a page on purpose; it is not a loose path in prose
	}
	if strings.ContainsAny(written, "[]()") {
		written = target // a Markdown link: its destination is what resolved, not the link text
	}
	if !plainPath(written, target) {
		return false
	}
	ctx := sentenceAround(lines, r.Line, target)
	if ctx == "" {
		return true
	}
	// The path's own words ("legacy/", "old-notes.md") say nothing about the sentence around it.
	ctx = strings.ReplaceAll(ctx, strings.TrimRight(target, "/"), " ")
	return !externalCue.MatchString(ctx) && !createCue.MatchString(ctx) && !goneCue.MatchString(ctx) && !exampleCue.MatchString(ctx)
}

// plainPath reports whether written (the mention as it stands in the file) and target (the repository path it was
// resolved to) look like a file of the repository.
func plainPath(written, target string) bool {
	if strings.ContainsAny(written, "*?[]{}<>$~%|;\\\"' =()") || strings.Contains(written, "...") || strings.Contains(written, "://") ||
		strings.HasPrefix(written, "www.") || strings.HasPrefix(written, "-") || strings.HasPrefix(written, "@") {
		return false
	}
	if strings.HasPrefix(written, "/") {
		first, _, _ := strings.Cut(strings.TrimPrefix(written, "/"), "/")
		if systemRoots[strings.ToLower(first)] {
			return false
		}
	}
	if strings.HasPrefix(written, "./") || strings.HasPrefix(written, "../") {
		return false // relative to a folder the repository-wide search cannot know
	}
	low := strings.ToLower(target)
	for _, part := range strings.Split(low, "/") {
		if generatedSegments[part] {
			return false
		}
	}
	for p := range placeholderSegments {
		if strings.Contains("/"+low+"/", "/"+p+"/") || strings.HasPrefix(low, p+"/") || low == p {
			return false
		}
	}
	if !strings.Contains(strings.Trim(target, "/"), "/") {
		// A bare name: only a guide is plainly a file of the repository.
		dot := strings.LastIndexByte(low, '.')
		return dot > 0 && documentExts[low[dot:]]
	}
	return true
}

// sentenceAround returns the sentence that holds target on line (1-based), read across the lines of its paragraph,
// or "" when the lines are unknown.
func sentenceAround(lines []string, line int, target string) string {
	if line < 1 || line > len(lines) {
		return ""
	}
	first, last := line-1, line-1
	for first > 0 && strings.TrimSpace(lines[first-1]) != "" {
		first--
	}
	for last+1 < len(lines) && strings.TrimSpace(lines[last+1]) != "" {
		last++
	}
	var sb strings.Builder
	at := -1
	for i := first; i <= last; i++ {
		if i == line-1 {
			at = sb.Len()
		}
		sb.WriteString(strings.TrimSpace(lines[i]))
		sb.WriteByte(' ')
	}
	text := sb.String()
	pos := strings.Index(text[max(at, 0):], strings.TrimRight(target, "/"))
	if pos < 0 {
		pos = 0
	} else {
		pos += max(at, 0)
	}
	start := 0
	for i := pos; i > 0; i-- {
		if sentenceEnd(text, i-1) {
			start = i
			break
		}
	}
	end := len(text)
	for i := pos; i < len(text); i++ {
		if sentenceEnd(text, i) {
			end = i + 1
			break
		}
	}
	return strings.TrimSpace(text[start:end])
}

// sentenceEnd reports whether text[i] ends a sentence: a '.', '!' or '?' followed by a space and not part of
// "e.g." or "i.e.".
func sentenceEnd(text string, i int) bool {
	c := text[i]
	if (c != '.' && c != '!' && c != '?') || i+1 >= len(text) || text[i+1] != ' ' {
		return false
	}
	if i >= 3 && (strings.HasSuffix(text[:i+1], "e.g.") || strings.HasSuffix(text[:i+1], "i.e.")) {
		return false
	}
	return true
}
