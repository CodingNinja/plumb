package lifecycle

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// This file reads a sentence that links a document and uses a supersession word ("superseded by", "replaces",
// "see … instead"), and says which two things the sentence is about.
//
// The first version read every such line as "the document this line is in, against the linked one". That is wrong
// whenever the sentence has a subject of its own, which is the usual case outside a notice at the top of an old
// document:
//
//   - an index annotates each entry: "- [ADR-0010: Build the MVP first](0010.md): superseded by ADR-0025." The index
//     is not replaced, and ADR-0010 does not replace it;
//   - a log or changelog narrates: "ADR-0010 superseded by ADR-0025", "t-32 is cancelled and replaced by t-52", "the
//     2023 grid was superseded by a 2026 grid";
//   - a table has a status column: "| [0003](0003.md) | Superseded by [0019](0019.md) |".
//
// The rule (Read): a supersession statement is about the two things its sentence names. It is about the containing
// document only when the sentence names no subject of its own (the subject is the document by ellipsis: "Superseded
// by [X].", "Status: superseded by [X]", "Supersedes: [X]") or names the document itself ("This document is
// superseded by [X]", "ADR-0010 was superseded by [X]" inside the file 0010-….md). When the subject is another
// linked document, the statement is about that document and the linked object. Anything else says nothing Plumb may
// act on: a wrong "this was replaced" costs more trust than a missed one.

// Span is the byte range of one link inside a block of text.
type Span struct{ Start, End int }

// Self is how a document can name itself in its own sentences.
type Self struct {
	// Number is the number the file name starts with ("0010" for 0010-mvp-first.md), "" when it has none.
	Number string
}

// Reading is what a block says about the link it was read for.
type Reading struct {
	Direction Direction
	// Other is the index (into the links passed to Read) of the other linked thing of a LinkSupersedesOther or
	// OtherSupersedesLink reading; -1 otherwise.
	Other int
}

// The directions between two links of one sentence, beside the two that involve the containing document.
const (
	// LinkSupersedesOther: "[old] (superseded by [new])", read for [new]: the link replaces links[Other].
	LinkSupersedesOther Direction = iota + 10
	// OtherSupersedesLink: "[new] supersedes [old]", read for [old]: links[Other] replaces the link.
	OtherSupersedesLink
)

const ph = "\x00" // wraps a link's index in the masked text: never a letter, digit or word character

var (
	// A passive participle with its agent: what follows the preposition is the replacement.
	strongPassiveRe = regexp.MustCompile(`\b(?:superseded|superceded|replaced|obsoleted|deprecated|made obsolete)\b[^\x00]{0,40}?\b(?:by|with|in favou?r of)\b`)
	// An active verb: what follows is the thing replaced.
	activeRe = regexp.MustCompile(`\b(?:supersedes|supercedes|superseding|replaces|replacing|obsoletes|deprecates)\b`)
	// A pointer away from the document: "see [X] instead", "use [X] instead".
	pointerRe = regexp.MustCompile(`\b(?:see|use|read)\b([^\x00]{0,20})\x00(\d+)\x00[^\x00]{0,40}?\binstead\b`)
	// A bare notice word followed by a link: "Deprecated: see [X]", "Obsolete, use [X]".
	bareRe = regexp.MustCompile(`\b(?:obsolete|deprecated|superseded|superceded)\b[^\x00]{0,40}?\x00(\d+)\x00`)

	// gapRe is what may stand between the phrase and its object: punctuation and an article, no other word.
	gapRe = regexp.MustCompile(`^[\s:*_"'(\[–—-]*(?:(?:the|a|an|our|its)\s+)?(?:(?:new|newer|current|later)\s+)?[\s*_"'(\[]*$`)
	// partialRe marks a statement that replaces only part of something: Plumb has no partly-superseded state, and
	// calling the whole document replaced is false.
	partialRe = regexp.MustCompile(`\b(?:only|partly|partially|in part|except|unless)\b`)
	dateRe    = regexp.MustCompile(`\b\d{4}-\d{1,2}-\d{1,2}\b|\b\d{1,2}[/.]\d{1,2}[/.]\d{2,4}\b|` +
		`\b\d{1,2}(?:st|nd|rd|th)?\s+(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?,?\s+\d{4}\b|` +
		`\b(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?\s+\d{1,2}(?:st|nd|rd|th)?,?\s+\d{4}\b`)
	sentenceEndRe = regexp.MustCompile(`[.!?][)"'*_]*(?:\s+|$)|;\s|\s·\s|\s•\s`)
)

// selfWords are the words a sentence may put before the supersession phrase and still be about the document it is
// in: labels ("Status:", "Note:"), ways a document names itself ("this document", "this ADR"), and auxiliaries.
var selfWords = toWordSet(
	"status", "state", "note", "notice", "warning", "caution", "important", "update", "updated", "edit", "heads", "up",
	"deprecated", "obsolete", "superseded", "superceded", "archived", "retired",
	"this", "the", "document", "doc", "page", "file", "notes", "adr", "rfc", "decision", "record", "spec",
	"specification", "plan", "proposal", "guide", "readme", "design", "article", "version", "it",
	"is", "was", "has", "have", "been", "now", "since", "already", "being", "be", "will", "are", "on", "as", "of", "and",
	"entirely", "fully", "completely",
)

// connectives are the words that may stand between a subject link and the phrase: "[A] was superseded by [B]".
var connectives = toWordSet("is", "was", "were", "has", "have", "been", "now", "since", "already", "being", "status")

// labelWords may fill the earlier cells of a table row whose later cell holds the statement: a key and value table
// about the document ("| Status | Superseded by [X] |").
var labelWords = toWordSet("status", "state", "superseded", "superceded", "replaced", "by", "supersedes", "replaces",
	"lifecycle", "current", "note", "notes")

func toWordSet(ws ...string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}

// Read says what block (one paragraph, list item or table row) states about links[i]. head is true when the block
// lies in the head of its document (before its second heading): the weak forms ("see [X] instead", "Deprecated: use
// [X]") count only there, because further down they are advice about one item, not a notice about the document.
func Read(block string, links []Span, i int, self Self, head bool) Reading {
	none := Reading{Direction: Unclear, Other: -1}
	masked, ok := mask(block, links, i)
	if !ok {
		return none
	}
	// Emphasis marks are not words ("_Superseded by …_", "**Status:**"): an underscore would glue itself to the word.
	masked = strings.ToLower(strings.Map(func(r rune) rune {
		if r == '_' || r == '*' || r == '~' {
			return ' '
		}
		return r
	}, masked))
	me := ph + strconv.Itoa(i) + ph
	seg, earlier := segment(masked, me)
	at := strings.Index(seg, me)
	if at < 0 {
		return none
	}
	after := seg[at+len(me):]
	if partialRe.MatchString(after) || partialRe.MatchString(seg[:at]) {
		return none
	}
	try := func(prefix string, passive bool) (Reading, bool) {
		switch kind, j := subject(prefix, self); kind {
		case subjectSelf:
			if earlier != nil { // a table row: the subject left out is the row's, not the document's
				switch k, j := rowSubject(earlier); k {
				case subjectSelf:
				case subjectLink:
					return pair(passive, j), true
				default:
					return none, true
				}
			}
			if passive {
				return Reading{Direction: TargetSupersedesThis, Other: -1}, true
			}
			return Reading{Direction: ThisSupersedesTarget, Other: -1}, true
		case subjectLink:
			return pair(passive, j), true
		}
		return none, false
	}
	// The passive reading first: a notice at the top of an old document is the common case.
	for _, m := range strongPassiveRe.FindAllStringIndex(seg, -1) {
		if m[1] <= at && gapRe.MatchString(seg[m[1]:at]) {
			if r, ok := try(seg[:m[0]], true); ok {
				return r
			}
			return none
		}
	}
	for _, m := range activeRe.FindAllStringIndex(seg, -1) {
		if m[1] <= at && gapRe.MatchString(seg[m[1]:at]) {
			if r, ok := try(seg[:m[0]], false); ok {
				return r
			}
			return none
		}
	}
	if !head || earlier != nil {
		return none
	}
	for _, m := range pointerRe.FindAllStringSubmatchIndex(seg, -1) {
		if seg[m[4]:m[5]] == strconv.Itoa(i) && gapRe.MatchString(seg[m[2]:m[3]]) {
			if k, _ := subject(seg[:m[0]], self); k == subjectSelf {
				return Reading{Direction: TargetSupersedesThis, Other: -1}
			}
			return none
		}
	}
	for _, m := range bareRe.FindAllStringSubmatchIndex(seg, -1) {
		if seg[m[2]:m[3]] == strconv.Itoa(i) {
			if k, _ := subject(seg[:m[0]], self); k == subjectSelf {
				return Reading{Direction: TargetSupersedesThis, Other: -1}
			}
			return none
		}
	}
	return none
}

func pair(passive bool, other int) Reading {
	if passive {
		return Reading{Direction: LinkSupersedesOther, Other: other}
	}
	return Reading{Direction: OtherSupersedesLink, Other: other}
}

// mask replaces every link of block by a placeholder holding its index, so a link's text and destination (an ADR
// title with a colon, a path with dots) cannot be read as words or sentence ends. Overlapping spans keep the first.
// ok is false when links[i] has no valid span.
func mask(block string, links []Span, i int) (string, bool) {
	order := make([]int, 0, len(links))
	for k := range links {
		if s := links[k]; s.Start >= 0 && s.End > s.Start && s.End <= len(block) {
			order = append(order, k)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return links[a].Start - links[b].Start })
	var b strings.Builder
	pos, found := 0, false
	for _, k := range order {
		s := links[k]
		if s.Start < pos {
			continue
		}
		b.WriteString(block[pos:s.Start])
		b.WriteString(ph + strconv.Itoa(k) + ph)
		pos = s.End
		found = found || k == i
	}
	b.WriteString(block[pos:])
	return b.String(), found
}

// segment returns the sentence of masked that holds the placeholder me. For a table row it returns the sentence
// inside me's cell and the cells before it (earlier is nil for anything that is not a table row).
func segment(masked, me string) (seg string, earlier []string) {
	text := masked
	if t := strings.TrimSpace(masked); strings.HasPrefix(t, "|") {
		cells := strings.Split(strings.Trim(t, "|"), "|")
		earlier = []string{}
		for _, c := range cells {
			if strings.Contains(c, me) {
				text = c
				break
			}
			earlier = append(earlier, c)
		}
	}
	text = strings.Join(strings.Fields(text), " ")
	at := strings.Index(text, me)
	if at < 0 {
		return "", earlier
	}
	lo, hi := 0, len(text)
	for _, m := range sentenceEndRe.FindAllStringIndex(text, -1) {
		if m[1] <= at {
			lo = m[1]
		} else if m[0] >= at+len(me) {
			hi = m[0]
			break
		}
	}
	return text[lo:hi], earlier
}

const (
	subjectOther = iota
	subjectSelf
	subjectLink
)

// subject classifies the words before a supersession phrase: nothing but labels and self-references (the document
// is the subject), exactly one link and connectives (that link is the subject), or anything else.
func subject(prefix string, self Self) (kind, link int) {
	prefix = dateRe.ReplaceAllString(prefix, " ")
	toks := strings.FieldsFunc(prefix, func(r rune) bool { return r != 0 && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	link = -1
	afterLink := false
	for _, t := range toks {
		if strings.HasPrefix(t, ph) {
			n, err := strconv.Atoi(strings.Trim(t, ph))
			if err != nil || link >= 0 {
				return subjectOther, -1
			}
			link, afterLink = n, true
			continue
		}
		if afterLink {
			if !connectives[t] {
				return subjectOther, -1
			}
			continue
		}
		if !selfWords[t] && !isSelfNumber(t, self) {
			return subjectOther, -1
		}
	}
	if link >= 0 {
		// Words before the subject link make it one item of a longer sentence ("x deleted, [A] superseded by …"):
		// only a sentence that starts with the link is read.
		for _, t := range toks {
			if strings.HasPrefix(t, ph) {
				break
			}
			return subjectOther, -1
		}
		return subjectLink, link
	}
	return subjectSelf, -1
}

// rowSubject classifies the cells before a table cell that holds a statement with no subject of its own: only
// labels (a key and value table about the document), exactly one link (the row is about that link), or anything
// else (a row about something Plumb cannot name).
func rowSubject(earlier []string) (kind, link int) {
	link = -1
	for _, c := range earlier {
		for _, t := range strings.FieldsFunc(c, func(r rune) bool { return r != 0 && !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if strings.HasPrefix(t, ph) {
				n, err := strconv.Atoi(strings.Trim(t, ph))
				if err != nil || link >= 0 {
					return subjectOther, -1
				}
				link = n
				continue
			}
			if link < 0 && !labelWords[t] {
				return subjectOther, -1
			}
		}
	}
	if link >= 0 {
		return subjectLink, link
	}
	return subjectSelf, -1
}

// isSelfNumber reports whether t is the document's own number ("0010", "10" for 0010-….md).
func isSelfNumber(t string, self Self) bool {
	if self.Number == "" || strings.TrimLeft(t, "0123456789") != "" {
		return false
	}
	return strings.TrimLeft(t, "0") == strings.TrimLeft(self.Number, "0")
}
