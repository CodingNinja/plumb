package commitmsg

import (
	"regexp"
	"strconv"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
)

// state collects the records of one commit.
type state struct {
	c     *contract.CommitMeta
	out   *contract.Output
	lines []line
	keys  map[string]int
	rules map[string]bool
}

func (s *state) key(suffix string) string {
	oid := s.c.OID.String()
	k := "commit:" + oid[:min(12, len(oid))] + suffix
	s.keys[k]++
	if n := s.keys[k]; n > 1 {
		k += "-" + strconv.Itoa(n)
	}
	return k
}

func (s *state) rng(first, last, startByte, endByte int) doc.SourceRange {
	return doc.SourceRange{StartByte: startByte, EndByte: endByte, StartLine: first + 1, EndLine: last + 1}
}

func (s *state) trailer(t *trailer) {
	switch {
	case strings.EqualFold(t.key, "Decision") && t.value != "":
		s.rules[RuleTrailer] = true
		s.out.Decisions = append(s.out.Decisions, contract.DecisionRecord{
			Key: s.key(""), Title: t.value, Status: contract.DecisionAccepted,
			DecidedAt: s.c.CommittedAt.UTC(), DecidedCommit: s.c.OID, SourceKind: contract.DecisionFromCommitTrailer,
			SourceAnchor: "trailer:Decision", SourceRange: s.rng(t.first, t.last, t.startByte, t.endByte),
			Context: s.subject(), DecisionText: t.value, Options: []contract.DecisionOption{},
			Extractor: RuleTrailer, Basis: doc.BasisObserved,
		})
	case strings.EqualFold(t.key, "Docs-Not-Needed"):
		s.rules[RuleDocsNot] = true
		s.out.Facts = append(s.out.Facts, contract.Fact{Key: FactDocsNotNeeded, Value: t.value, Line: t.first + 1, RuleID: RuleDocsNot})
	}
}

func (s *state) subject() string {
	if len(s.lines) == 0 {
		return ""
	}
	return strings.TrimSpace(s.lines[0].text)
}

var (
	revertSubject = regexp.MustCompile(`^Revert "(.+)"$`)
	revertBody    = regexp.MustCompile(`(?m)^This reverts commit ([0-9a-f]{40}|[0-9a-f]{64})\b`)
)

// revert records the lineage of a Revert "..." commit: the reverted subject
// and, when the body names it, the reverted commit with a DERIVED_FROM edge.
func (s *state) revert(msg string) {
	m := revertSubject.FindStringSubmatch(s.subject())
	if m == nil {
		return
	}
	s.rules[RuleRevert] = true
	s.out.Facts = append(s.out.Facts, contract.Fact{Key: FactRevertSubject, Value: m[1], Line: 1, RuleID: RuleRevert})
	b := revertBody.FindStringSubmatchIndex(msg)
	if b == nil {
		return
	}
	sha := msg[b[2]:b[3]]
	ln := strings.Count(msg[:b[0]], "\n") + 1
	s.out.Facts = append(s.out.Facts, contract.Fact{Key: FactRevertCommit, Value: sha, Line: ln, RuleID: RuleRevert})
	s.out.Edges = append(s.out.Edges, contract.Edge{
		Src:  contract.NodeRef{Kind: contract.NodeCommit, ID: s.c.OID.String()},
		Type: contract.EdgeDerivedFrom,
		Dst:  contract.NodeRef{Kind: contract.NodeCommit, ID: sha},
		Tier: contract.TierDirect, Confidence: 1, RuleID: RuleRevert,
	})
}

// pattern is one decision pattern: a regexp whose groups name the options.
type pattern struct {
	re *regexp.Regexp
	// build returns the chosen and rejected option titles from the groups.
	build func(g []string) (chosen, rejected string)
}

const tail = `(.+?)\s*(?:[.,;:]\s|[.,;:]?$)`

var patterns = []pattern{
	{regexp.MustCompile(`(?i)\bswitch(?:ed|es|ing)? from ` + `(.+?)` + ` to ` + tail), func(g []string) (string, string) { return g[2], g[1] }},
	{regexp.MustCompile(`(?i)(?:(?:use|used|uses|using|prefer|adopt)\s+)?(.+?)\s+instead of\s+` + tail), func(g []string) (string, string) { return g[1], g[2] }},
	{regexp.MustCompile(`(?i)\breplace(?:d|s)? ` + `(.+?)` + ` with ` + tail), func(g []string) (string, string) { return g[2], g[1] }},
	{regexp.MustCompile(`(?i)\bdrop(?:ped|s)? support for ` + tail), func(g []string) (string, string) { return "Drop support for " + g[1], "Support for " + g[1] }},
}

// patterns finds decision patterns in the subject line only (line 1); long
// prose bodies produced junk decisions. A Decision: trailer stays the strong
// source.
func (s *state) patterns(trailers []trailer) {
	skip := map[int]bool{}
	for _, t := range trailers {
		for i := t.first; i <= t.last; i++ {
			skip[i] = true
		}
	}
	for i, l := range s.lines {
		if i > 0 {
			break
		}
		text := strings.TrimSpace(l.text)
		if text == "" || skip[i] || revertSubject.MatchString(text) {
			continue
		}
		for _, p := range patterns {
			g := p.re.FindStringSubmatch(text)
			if g == nil {
				continue
			}
			chosen, rejected := p.build(g)
			s.rules[RulePattern] = true
			s.out.Decisions = append(s.out.Decisions, contract.DecisionRecord{
				Key: s.key(":pattern"), Title: text, Status: contract.DecisionAccepted,
				DecidedAt: s.c.CommittedAt.UTC(), DecidedCommit: s.c.OID, SourceKind: contract.DecisionFromCommitPattern,
				SourceAnchor: "line:" + strconv.Itoa(i+1), SourceRange: s.rng(i, i, l.start, l.start+len(l.text)),
				Context: s.subject(), DecisionText: text,
				Options: []contract.DecisionOption{
					{Ordinal: 1, Title: chosen, Outcome: contract.OptionChosen, SubjectTokens: []doc.SubjectToken{}},
					{Ordinal: 2, Title: rejected, Outcome: contract.OptionRejected, SubjectTokens: []doc.SubjectToken{}},
				},
				Extractor: RulePattern, Basis: doc.BasisInferred,
			})
			break
		}
	}
}
