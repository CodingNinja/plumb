package reader

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// knowledge.whatIf in the demo (fp-c5; the real handler runs the impact engine's simulate). The demo has no
// engine: it reads the world's links, so deleting or renaming a file lists the documents that link to it, as the real
// one does, and an edit lists the same documents as "may describe the old file".

const whatIfDefaultLimit, whatIfMaxLimit = 50, 200

// KnowledgeWhatIf implements gen.KnowledgeHandlers.
func (k knowledgeLists) KnowledgeWhatIf(_ context.Context, _ *gen.Principal, p *gen.KnowledgeWhatIfParams) (*gen.KnowledgeWhatIfResult, error) {
	a := k.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.Limit < 0 || p.Limit > whatIfMaxLimit {
		return nil, invalid("limit out of range")
	}
	limit := int(p.Limit)
	if limit == 0 {
		limit = whatIfDefaultLimit
	}
	ch := p.Change
	if ch.Action == gen.WhatIfActionRename && ch.NewPath == "" {
		return nil, invalid("a rename needs new_path")
	}
	repo := a.whatIfRepo(p.RepoPath)
	if repo == nil {
		return nil, notFound("repo", p.RepoPath)
	}
	if repo.Access == world.AccessLost {
		return nil, repoMissing(repo)
	}
	m, err := a.meta(repo.ID)
	if err != nil {
		return nil, err
	}
	var all []gen.WhatIfAffected
	seen := map[string]bool{}
	for i := range a.w.Links {
		l := &a.w.Links[i]
		if l.RepoID != repo.ID || seen[l.FromDoc] || !linksTo(l, ch.Path) {
			continue
		}
		d, ok := a.w.Doc(l.FromDoc)
		if !ok {
			continue
		}
		seen[l.FromDoc] = true
		tier := gen.RelationshipTierDirect
		if l.Kind == world.LinkKindMention {
			tier = gen.RelationshipTierStructural
		}
		all = append(all, gen.WhatIfAffected{
			Doc: gen.KnowledgeDocRef{DocID: d.ID, Path: d.Path, Title: d.Title}, Why: whyAffected(ch, l.Kind), Tier: tier,
		})
	}
	slices.SortStableFunc(all, func(x, y gen.WhatIfAffected) int {
		if x.Tier != y.Tier {
			return strings.Compare(string(x.Tier), string(y.Tier))
		}
		return strings.Compare(x.Doc.Path, y.Doc.Path)
	})
	total := len(all)
	if len(all) > limit {
		all = all[:limit]
	}
	return &gen.KnowledgeWhatIfResult{Affected: append([]gen.WhatIfAffected{}, all...), Summary: whatIfSummary(ch, total), Total: int64(total), Meta: m}, nil
}

// whatIfRepo is the repository repoPath points into: the one named like its last folder, else the first.
func (a *Area) whatIfRepo(repoPath string) *world.Repo {
	if repoPath != "" {
		if r, ok := a.w.RepoByName(path.Base(strings.TrimRight(repoPath, "/"))); ok {
			return r
		}
	}
	if len(a.w.Repos) == 0 {
		return nil
	}
	return &a.w.Repos[0]
}

// linksTo is true when the link points at the repository-relative file p.
func linksTo(l *world.Link, p string) bool {
	if l.Resolved != "" {
		return l.Resolved == p
	}
	return path.Clean(strings.TrimPrefix(l.Target, "/")) == p
}

func whyAffected(c gen.WhatIfChange, kind string) string {
	what := "links to"
	if kind == world.LinkKindMention {
		what = "mentions"
	}
	switch c.Action {
	case gen.WhatIfActionDelete:
		return fmt.Sprintf("It %s %s, which would be gone.", what, c.Path)
	case gen.WhatIfActionRename:
		return fmt.Sprintf("It %s %s, which would move to %s.", what, c.Path, c.NewPath)
	}
	return fmt.Sprintf("It %s %s, so what it says may stop being true.", what, c.Path)
}

func whatIfSummary(c gen.WhatIfChange, n int) string {
	verb := map[gen.WhatIfAction]string{
		gen.WhatIfActionDelete: "deleted", gen.WhatIfActionRename: "renamed", gen.WhatIfActionEdit: "edited",
	}[c.Action]
	if n == 0 {
		return fmt.Sprintf("No document is affected if %s is %s.", c.Path, verb)
	}
	noun := "documents are"
	if n == 1 {
		noun = "document is"
	}
	return fmt.Sprintf("%d %s affected if %s is %s.", n, noun, c.Path, verb)
}
