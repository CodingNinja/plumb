package harness

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// RegisteredRules returns the rule ids the derive catalogue registers (every Spec.Rules), sorted.
func RegisteredRules() []string {
	var ids []string
	for _, e := range derive.Catalogue() {
		for _, r := range e.Spec().Rules {
			ids = append(ids, r.String())
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// CheckOffsets verifies the fix-prompt byte offsets of the expected findings that carry byte_offset and needle: the
// original file bytes of fixtures/entropy-<profile>/<repo>/<path> hold the needle at that offset, and the matching
// finding's fix prompt names the same start byte. It returns one line per failure.
func CheckOffsets(t testing.TB, profile string, exp *expect.Expectations, got []Finding, rules map[string]bool) []string {
	t.Helper()
	var bad []string
	for i := range exp.ExpectedFindings {
		e := &exp.ExpectedFindings[i]
		if e.ByteOffset == nil || e.Needle == "" || !rules[e.Rule] {
			continue
		}
		at := where(e.Repo, e.Path, e.Line)
		p, err := core.ParseRepoPath(e.Path)
		if err != nil {
			bad = append(bad, at+": "+err.Error())
			continue
		}
		data := fixtree.Open(t, profile, e.Repo).ReadFile(t, p)
		off := *e.ByteOffset
		if off < 0 || off+len(e.Needle) > len(data) || !bytes.Equal(data[off:off+len(e.Needle)], []byte(e.Needle)) {
			bad = append(bad, at+": the original bytes do not hold the needle at the expected offset (expectation or fixture)")
			continue
		}
		j := slices.IndexFunc(got, func(g Finding) bool {
			return g.Rule == e.Rule && g.Repo == e.Repo && g.Path == e.Path && g.Line == e.Line
		})
		if j < 0 {
			bad = append(bad, at+": no finding to check the fix prompt of")
			continue
		}
		// The prompt names the span of the sentence or link the finding sits in: it is right when that range, in the
		// original bytes, holds the needle at the expected offset.
		start, end, ok := PromptRange(got[j].FixPrompt)
		if !ok || start > off || off+len(e.Needle) > end {
			bad = append(bad, fmt.Sprintf("%s: fix prompt names bytes %d-%d (found %v), original file has the needle at %d..%d",
				at, start, end, ok, off, off+len(e.Needle)))
		}
	}
	return bad
}
