package knowledge

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// Target is what a call is about: a registered repository, the snapshot of the worktree the call's path is in and
// how it was chosen.
type Target struct {
	Repo     kit.Repo
	Snapshot store.Snapshot
	// WorktreeRoot is the absolute path of the worktree (or plain folder) the snapshot shows.
	WorktreeRoot string
	// Branch is the short branch name checked out there; empty when detached or unknown.
	Branch string
	// Resolution says how the repository was chosen: "repo_path" for a given path, "only" for no path.
	Resolution gen.KnowledgeResolution
	// Name is the repository's display name.
	Name string
}

const notRegisteredMessage = "This repository isn't in Plumb. Open Plumb › Add Repository, or run `plumb add .`."

// Resolve picks the registered repository and worktree snapshot repoPath is inside (§12.2, step 1). An absent
// repoPath means the only registered repository (resolution "only"); with several registered it fails with
// ambiguous_repo listing them. An absolute path matches the registered repository root or linked worktree that is
// its longest prefix; the worktree's own snapshot answers. Nothing matching fails with repo_not_registered. The
// paths are cleaned and symlink-resolved for the comparison only: nothing is written and git is not run.
func Resolve(ctx context.Context, rt kit.Runtime, repoPath string) (Target, error) {
	repos, err := allRepos(ctx, rt)
	if err != nil {
		return Target{}, err
	}
	if repoPath == "" {
		switch len(repos) {
		case 0:
			return Target{}, notRegistered("")
		case 1:
			return target(ctx, repos[0], repos[0].Record().RootPath, gen.KnowledgeResolutionOnly)
		}
		return Target{}, ambiguous(repos)
	}
	if !filepath.IsAbs(repoPath) {
		return Target{}, fmt.Errorf("%w: repo_path %q is not an absolute path", gen.ErrInvalidParams, repoPath)
	}
	var (
		best     kit.Repo
		bestRoot string
		bestLen  = -1
	)
	for _, r := range repos {
		roots, err := rootsOf(ctx, r)
		if err != nil {
			return Target{}, err
		}
		for _, root := range roots {
			if n := prefixLen(repoPath, root); n > bestLen {
				best, bestRoot, bestLen = r, root, n
			}
		}
	}
	if best == nil {
		return Target{}, notRegistered(repoPath)
	}
	// A linked worktree the index has no copy of yet (just created, or left out) usually sits inside the
	// repository's own folder (.worktrees/x), so the repository root is its longest indexed prefix. git knows it is
	// a copy of its own: the call is about that copy, not about the main checkout around it.
	if wts, err := best.Source().Worktrees(ctx); err == nil {
		for i := range wts {
			if wts[i].Bare || wts[i].Prunable || wts[i].Path == "" {
				continue
			}
			if n := prefixLen(repoPath, wts[i].Path); n > bestLen {
				bestRoot, bestLen = wts[i].Path, n
			}
		}
	}
	return target(ctx, best, bestRoot, gen.KnowledgeResolutionRepoPath)
}

func allRepos(ctx context.Context, rt kit.Runtime) ([]kit.Repo, error) {
	var out []kit.Repo
	for page := (store.Page{}).Normalize(); ; {
		rs, next, err := rt.Repos(ctx, page)
		if err != nil {
			return nil, err
		}
		out = append(out, rs...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// rootsOf lists the paths a repository answers for: its root and each linked worktree that has a snapshot row. A
// worktree that is merged and clean has only an evicted row (the indexer skips it, lead-85): it still answers, from
// the default branch's snapshot, because nothing in it differs from there yet.
func rootsOf(ctx context.Context, r kit.Repo) ([]string, error) {
	roots := []string{r.Record().RootPath}
	for page := (store.Page{}).Normalize(); ; {
		snaps, next, err := r.Index().Snapshots(ctx, page)
		if err != nil {
			return nil, err
		}
		for i := range snaps {
			if snaps[i].Key.Kind == store.SnapshotWorktree {
				roots = append(roots, snaps[i].Key.Name)
			}
		}
		if next == "" {
			return roots, nil
		}
		page.Cursor = next
	}
}

// prefixLen is the length of root when p is root or inside it (compared as given and symlink-resolved), else -1.
func prefixLen(p, root string) int {
	best := -1
	for _, a := range forms(p) {
		for _, b := range forms(root) {
			if under(a, b) {
				best = max(best, len(b))
			}
		}
	}
	return best
}

// forms returns the cleaned path and, when symlinks change it, the path with them resolved. A path that does not
// exist is resolved as far as it does (its nearest existing parent), so a symlink to a root still matches below it.
func forms(p string) []string {
	c := filepath.Clean(p)
	if r := resolveExisting(c); r != c {
		return []string{c, r}
	}
	return []string{c}
}

func resolveExisting(p string) string {
	rest := ""
	for cur := p; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func under(p, root string) bool {
	if p == root {
		return true
	}
	if !strings.HasSuffix(root, string(filepath.Separator)) {
		root += string(filepath.Separator)
	}
	return strings.HasPrefix(p, root)
}

// target finds the snapshot that answers for the copy at root and fills the rest.
//
// The rule: a call from inside a checked-out copy is answered about that copy. Its own snapshot answers when it has
// one. A linked worktree without one is answered from the snapshot of the branch it has checked out, and only then
// from the default branch; never from the main checkout's working copy, which is a different copy with someone
// else's uncommitted work. Whenever the default branch answers for a worktree that is not merged into it, the
// envelope names the main checkout and the default branch, so the caller is not told the answer is about its copy.
func target(ctx context.Context, r kit.Repo, root string, how gen.KnowledgeResolution) (Target, error) {
	rec := r.Record()
	t := Target{Repo: r, WorktreeRoot: root, Resolution: how, Name: rec.DisplayName}
	if t.Name == "" {
		t.Name = filepath.Base(rec.RootPath)
	}
	id := r.ID().String()
	var mine, main *repo.Worktree
	if wts, err := r.Source().Worktrees(ctx); err == nil {
		for i := range wts {
			if sameRoot(forms(root), wts[i].Path) {
				mine = &wts[i]
			}
			if wts[i].Main {
				main = &wts[i]
			}
		}
	}
	if mine != nil {
		t.Branch = strings.TrimPrefix(mine.Branch, "refs/heads/")
	}
	isMain := sameRoot(forms(root), rec.RootPath)
	scope := gen.Scope{RepoID: id, Kind: gen.ScopeKindWorktree, Name: root}
	if isMain {
		scope = gen.Scope{RepoID: id, Kind: gen.ScopeKindWorkingTree}
	}
	snap, err := kit.ResolveScope(ctx, r, scope)
	if errors.Is(err, store.ErrNotFound) && !isMain && mine != nil && mine.Branch != "" {
		// No snapshot of its own: the branch it has checked out, when the index holds that branch.
		snap, err = kit.ResolveScope(ctx, r, gen.Scope{RepoID: id, Kind: gen.ScopeKindBranch, Name: mine.Branch})
	}
	if errors.Is(err, store.ErrNotFound) {
		// The main working tree without a snapshot of its own, or a linked worktree the index has neither a copy
		// nor a branch for: the default branch's snapshot answers.
		snap, err = kit.ResolveScope(ctx, r, gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault})
		if err == nil && !isMain && mine != nil && !mine.Head.IsZero() && mine.Head != snap.Tip {
			// The worktree is at another commit than the one that answers: say whose answer this is.
			t.WorktreeRoot = rec.RootPath
			t.Branch = strings.TrimPrefix(strings.TrimPrefix(snap.Key.Name, "refs/heads/"), "refs/remotes/")
			if main != nil && snap.Key.Kind != store.SnapshotBranch {
				t.Branch = strings.TrimPrefix(main.Branch, "refs/heads/")
			}
		}
	}
	if err != nil {
		return Target{}, err
	}
	t.Snapshot = snap
	return t, nil
}

func sameRoot(a []string, b string) bool {
	for _, x := range a {
		if slices.Contains(forms(b), x) {
			return true
		}
	}
	return false
}

// Envelope is the index info every knowledge result carries (§12.2): repository name, worktree, branch, head and
// when the snapshot was indexed. Resolution is what Resolve set; the MCP bridge overwrites it with how it chose
// the path.
func Envelope(t *Target) gen.KnowledgeIndexInfo {
	info := gen.KnowledgeIndexInfo{
		Repo: Clean(t.Name), Worktree: t.WorktreeRoot, Branch: Clean(t.Branch), Resolution: t.Resolution,
		IndexedAt: t.Snapshot.IndexedAt.UTC(),
	}
	if !t.Snapshot.Tip.IsZero() {
		h := t.Snapshot.Tip.String()
		info.Head = h[:min(len(h), 7)]
	}
	return info
}

func notRegistered(path string) error {
	var details map[string]string
	if path != "" {
		details = map[string]string{"repo_path": path}
	}
	return gen.NewApplicationError(gen.PlumbCodeRepoNotRegistered, "error.repo_not_registered", notRegisteredMessage, false, details)
}

func ambiguous(repos []kit.Repo) error {
	var list []string
	for _, r := range repos {
		list = append(list, r.Record().RootPath)
	}
	msg := "Several repositories are registered (" + strings.Join(list, ", ") + "); pass repo_path, an absolute path inside the one you mean."
	return gen.NewApplicationError(gen.PlumbCodeAmbiguousRepo, "error.ambiguous_repo", msg, false,
		map[string]string{"repos": strings.Join(list, "\n")})
}
