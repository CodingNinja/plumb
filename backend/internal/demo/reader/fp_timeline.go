package reader

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// The demo's Change Report, line diff and "view at this commit" are fakes: the numbers are worked out from the
// two commit ids and the document's current text, so the same request always answers the same. No git is read.

const versionDefault, versionMax int64 = 400, 2000

func seed(parts ...string) int64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.Join(parts, "\x00")))
	return int64(h.Sum32())
}

// fakeLines is the document's current text as lines: the demo shows it for every commit.
func (a *Area) fakeLines(scope *gen.Scope, uid string) ([]string, string, error) {
	d, err := a.docOf(scope, uid)
	if err != nil {
		return nil, "", err
	}
	text, err := a.textOf(d)
	if err != nil {
		return nil, "", err
	}
	return strings.Split(strings.TrimRight(string(text), "\n"), "\n"), d.Path, nil
}

// DocumentsChangeReport implements gen.ReaderHandlers.
func (a *Area) DocumentsChangeReport(_ context.Context, _ *gen.Principal, p *gen.DocumentsChangeReportParams) (*gen.ChangeReport, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	x := seed(p.FromCommit, p.ToCommit, d.ID)
	f := gen.ChangeReportFacts{
		SectionsAdded: x % 2, SectionsRemoved: (x / 3) % 2, SectionsModified: 1 + (x/5)%3,
		RewriteRatio: float64(10+x%70) / 100, LinesAdded: 5 + x%300, LinesRemoved: 2 + (x/7)%200, TasksCompleted: (x / 11) % 5,
		ClaimChanges: []gen.ChangeReportClaim{{Key: "broadcast rate", Old: "10 Hz", New: "20 Hz", Section: "Communication model"}},
		LinksAdded:   []string{"file|src/telemetry.cpp"}, LinksRemoved: []string{"file|src/legacy_gateway.cpp"},
	}
	r := &gen.ChangeReport{
		DocUID: d.ID, Path: d.Path, FromCommit: p.FromCommit, ToCommit: p.ToCommit,
		Headline: fmt.Sprintf("%d sections changed, 1 fact changed, %d%% rewritten", f.SectionsAdded+f.SectionsRemoved+f.SectionsModified, int(f.RewriteRatio*100)),
		Facts:    f, Meta: m,
		Concepts: []gen.ChangeReportConcept{
			{Kind: gen.ChangeConceptKindChanged, Text: "Communication model: polling became event-driven.", Section: "3 paragraph 2"},
			{Kind: gen.ChangeConceptKindRemoved, Text: "The legacy telemetry gateway was removed from the architecture.", Section: "4.3"},
		},
		ConceptsPromptVersion: "v3",
		KnockOn:               []gen.ChangeReportKnockOn{{Text: "Another document still describes polling.", Certainty: gen.ChangeCertaintyInferred}},
	}
	return r, nil
}

// DocumentsDiff implements gen.ReaderHandlers: every tenth line is shown as reworded, with a line of context each side.
func (a *Area) DocumentsDiff(_ context.Context, _ *gen.Principal, p *gen.DocumentsDiffParams) (*gen.DocumentDiff, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	lines, _, err := a.fakeLines(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	d, _ := a.docOf(&p.Scope, p.DocUID)
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	var all []gen.LineChange
	var added, removed int64
	oldN, newN := int64(0), int64(0)
	for i, t := range lines {
		oldN++
		newN++
		if i%10 == 5 && strings.TrimSpace(t) != "" {
			all = append(all,
				gen.LineChange{Kind: gen.LineChangeKindRemoved, OldLine: oldN, Text: t + " (earlier wording)"},
				gen.LineChange{Kind: gen.LineChangeKindAdded, NewLine: newN, Text: t})
			added++
			removed++
		} else if i%10 == 4 || i%10 == 6 {
			all = append(all, gen.LineChange{Kind: gen.LineChangeKindContext, OldLine: oldN, NewLine: newN, Text: t})
		}
	}
	start, n, err := pageParams(p.Cursor, p.Limit, versionDefault, versionMax)
	if err != nil {
		return nil, err
	}
	if start > len(all) {
		return nil, invalid("cursor is beyond the end of the diff")
	}
	end := min(start+n, len(all))
	return &gen.DocumentDiff{
		FromCommit: p.FromCommit, ToCommit: p.ToCommit, Lines: nonNil(all[start:end]),
		LinesAdded: added, LinesRemoved: removed, NextCursor: nextCursor(start, end-start, len(all)), Meta: m,
	}, nil
}

// DocumentsVersionAt implements gen.ReaderHandlers.
func (a *Area) DocumentsVersionAt(_ context.Context, _ *gen.Principal, p *gen.DocumentsVersionAtParams) (*gen.DocumentVersion, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	lines, path, err := a.fakeLines(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	d, _ := a.docOf(&p.Scope, p.DocUID)
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	cm, ok := a.commit(p.Commit)
	if !ok {
		return nil, notFound("commit", p.Commit)
	}
	start, n, err := pageParams(p.Cursor, p.Limit, versionDefault, versionMax)
	if err != nil {
		return nil, err
	}
	if start > len(lines) {
		return nil, invalid("cursor is beyond the end of the document")
	}
	end := min(start+n, len(lines))
	return &gen.DocumentVersion{
		DocUID: d.ID, Commit: cm.Hash, Short: shortHash(cm.Hash), At: cm.At.UTC(), Path: path, FirstLine: int64(start + 1),
		Lines: lines[start:end], TotalLines: int64(len(lines)), NextCursor: nextCursor(start, end-start, len(lines)), Meta: m,
	}, nil
}
