// Package commitmsg is the virtual "commit-messages" knowledge adapter
// (APP_DESIGN §10.4): it reads one commit message, given as
// Input.Context.Commit, and extracts Decision: trailers (observed), the
// Docs-Not-Needed: trailer, Revert "..." lineage, and decision patterns such
// as "switch from X to Y" (inferred). It makes no git calls: the caller parses
// the commit object and passes it in (decisions/m3a-22-commit-messages.md).
package commitmsg

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// Version is bumped whenever the Output for some Input can change.
const Version = 2

// MatchScore is the score of a virtual commit path.
const MatchScore = 50

// PathPrefix is the directory of the virtual paths of commits. It starts with
// a dot so it cannot clash with a tracked directory.
const PathPrefix = ".plumb/commits/"

// Rule ids.
const (
	RuleTrailer = "rule:commit-decision-trailer@1"
	RulePattern = "rule:commit-decision-pattern@1"
	RuleDocsNot = "rule:commit-docs-not-needed@1"
	RuleRevert  = "rule:commit-revert@1"
)

// Fact keys.
const (
	FactDocsNotNeeded = "docs_not_needed"
	FactRevertSubject = "revert.subject"
	FactRevertCommit  = "revert.commit"
)

// VirtualPath is the path a commit's message is extracted under.
func VirtualPath(oid core.ObjectID) (core.RepoPath, error) {
	return core.ParseRepoPath(PathPrefix + oid.String())
}

// Adapter is the commit-messages adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.CommitMessages.
func (Adapter) ID() contract.ID { return contract.CommitMessages }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Embedded lists the rules folded into this adapter's version.
func (Adapter) Embedded() []contract.Ref {
	var refs []contract.Ref
	for _, id := range []string{RuleDocsNot, RulePattern, RuleRevert, RuleTrailer} {
		r, _ := contract.ParseRef(id)
		refs = append(refs, r)
	}
	return refs
}

// Match claims the virtual commit paths only.
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	if strings.HasPrefix(path.String(), PathPrefix) {
		return MatchScore, true
	}
	return 0, false
}

// Extract reads the commit in in.Context.Commit; without one it is an error
// wrapping doc.ErrInvalid.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	if in.Context == nil || in.Context.Commit == nil {
		return contract.Output{}, fmt.Errorf("commit-messages: no commit metadata: %w", doc.ErrInvalid)
	}
	c := in.Context.Commit
	msg := normalise(c.Message)
	lines := splitLines(msg)
	out := emptyOutput(msg, lines)
	trailers := parseTrailers(lines)
	if len(trailers) == 0 && msg == "" {
		for _, t := range c.Trailers {
			trailers = append(trailers, trailer{key: t.Key, value: t.Value})
		}
	}

	st := &state{c: c, out: &out, lines: lines, keys: map[string]int{}, rules: map[string]bool{}}
	for i := range trailers {
		st.trailer(&trailers[i])
	}
	st.revert(msg)
	st.patterns(trailers)
	for _, id := range slices.Sorted(maps.Keys(st.rules)) {
		ref, _ := contract.ParseRef(id)
		out.Extractors = append(out.Extractors, ref)
	}
	sortRefs(out.Extractors)
	return out, nil
}

func emptyOutput(msg string, lines []line) contract.Output {
	title := ""
	if len(lines) > 0 {
		title = strings.TrimSpace(lines[0].text)
	}
	return contract.Output{
		Content: contract.Content{
			ByteSize: len(msg), LineCount: len(lines), WordCount: len(strings.Fields(msg)),
			Title: title, TitleSource: doc.TitleFromAdapter, ParseStatus: doc.ParseComplete,
			Encoding: doc.EncodingUTF8, LineEndings: doc.LineEndingsLF,
		},
		Sections:    []contract.SectionRecord{},
		Links:       []contract.LinkRecord{},
		Symbols:     []contract.SymbolRecord{},
		Entities:    []contract.EntityRecord{},
		Claims:      []contract.ClaimCandidate{},
		Directives:  []contract.DirectiveRecord{},
		Decisions:   []contract.DecisionRecord{},
		Ideas:       []contract.IdeaRecord{},
		Facts:       []contract.Fact{},
		Edges:       []contract.Edge{},
		IntentHints: []contract.IntentHint{},
		Extractors:  []contract.Ref{},
	}
}
