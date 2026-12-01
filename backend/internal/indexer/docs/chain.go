package docs

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/store"
)

// maxAppended is the most commits an incremental run walks back looking for the last processed tip; past it a
// cold run (one paged read of all commits) is cheaper than one lookup per commit.
const maxAppended = 5000

// history is the default branch's first-parent chain as the engines take it.
type history struct {
	chain []docid.Commit // oldest to newest
	fresh int            // chain[fresh:] were read from the index in this run
	cold  bool
	// ancestors holds every commit reachable from the tip over all parents.
	ancestors map[string]bool
}

// history reads the chain ending at tip: only the commits after prev.tip when prev.tip is a first-parent ancestor
// of tip, else the whole chain.
func (p *Pass) history(ctx context.Context, tip core.ObjectID, shallow bool, prev *state) (*history, error) {
	if prev != nil {
		h, ok, err := p.appended(ctx, tip, prev)
		if err != nil || ok {
			return h, err
		}
	}
	return p.coldHistory(ctx, tip, shallow)
}

func (p *Pass) appended(ctx context.Context, tip core.ObjectID, prev *state) (*history, bool, error) {
	var walked []store.StoredCommit // newest first
	for cur := tip; cur != prev.tip; {
		if len(walked) == maxAppended {
			return nil, false, nil
		}
		c, err := p.d.Index.Commit(ctx, cur)
		if errors.Is(err, store.ErrNotFound) {
			return nil, false, nil // a parent the clone does not have: the old tip is not an ancestor, a rewrite
		}
		if err != nil {
			return nil, false, fmt.Errorf("docs: commit %s: %w", cur, err)
		}
		walked = append(walked, c)
		if len(c.Commit.Parents) == 0 {
			return nil, false, nil // reached a root without meeting the old tip: a rewrite
		}
		cur = c.Commit.Parents[0]
	}
	slices.Reverse(walked)
	h := &history{
		chain: slices.Clip(slices.Clone(prev.chain)), fresh: len(prev.chain),
		ancestors: maps.Clone(prev.ancestors),
	}
	for i := range walked {
		dc, err := p.chainCommit(ctx, &walked[i])
		if err != nil {
			return nil, false, err
		}
		h.chain = append(h.chain, dc)
	}
	// Merges can bring in side branches: everything they reach is on the default branch now.
	queue := make([]core.ObjectID, 0, len(walked))
	for i := range walked {
		queue = append(queue, walked[i].Commit.OID)
	}
	for len(queue) > 0 {
		oid := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if h.ancestors[oid.String()] {
			continue
		}
		h.ancestors[oid.String()] = true
		c, err := p.d.Index.Commit(ctx, oid)
		switch {
		case errors.Is(err, store.ErrNotFound):
			continue // behind a shallow boundary
		case err != nil:
			return nil, false, fmt.Errorf("docs: commit %s: %w", oid, err)
		}
		for _, par := range c.Commit.Parents {
			if !h.ancestors[par.String()] {
				queue = append(queue, par)
			}
		}
	}
	return h, true, nil
}

func (p *Pass) coldHistory(ctx context.Context, tip core.ObjectID, shallow bool) (*history, error) {
	graph := map[core.ObjectID]store.StoredCommit{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		cs, next, err := p.d.Index.Commits(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("docs: commits: %w", err)
		}
		for i := range cs {
			graph[cs[i].Commit.OID] = cs[i]
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var walked []store.StoredCommit
	seen := map[core.ObjectID]bool{}
	for cur := tip; ; {
		if seen[cur] {
			return nil, fmt.Errorf("docs: the first-parent chain loops at %s", cur)
		}
		seen[cur] = true
		c, ok := graph[cur]
		if !ok {
			return nil, fmt.Errorf("docs: commit %s of the default chain is not in the index: %w", cur, store.ErrNotFound)
		}
		walked = append(walked, c)
		if len(c.Commit.Parents) == 0 {
			break
		}
		par := c.Commit.Parents[0]
		if _, ok := graph[par]; !ok {
			if !shallow {
				return nil, fmt.Errorf("docs: parent %s of %s is not in the index: %w", par, cur, store.ErrNotFound)
			}
			break // the shallow boundary, recorded with a parent the clone does not have
		}
		cur = par
	}
	slices.Reverse(walked)
	h := &history{cold: true, chain: make([]docid.Commit, 0, len(walked)), ancestors: map[string]bool{}}
	for i := range walked {
		dc, err := p.chainCommit(ctx, &walked[i])
		if err != nil {
			return nil, err
		}
		h.chain = append(h.chain, dc)
	}
	queue := []core.ObjectID{tip}
	for len(queue) > 0 {
		oid := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if h.ancestors[oid.String()] {
			continue
		}
		c, ok := graph[oid]
		if !ok {
			continue
		}
		h.ancestors[oid.String()] = true
		queue = append(queue, c.Commit.Parents...)
	}
	return h, nil
}

// chainCommit turns a stored commit into the engines' form with its knowledge-file changes (against the first
// parent: the walker diffs merges that way, decisions/m3b-04-merges.md).
func (p *Pass) chainCommit(ctx context.Context, c *store.StoredCommit) (docid.Commit, error) {
	dc := docid.Commit{
		OID: c.Commit.OID.String(), CommitterTime: c.Commit.CommittedAt.Unix(), AuthorTime: c.Commit.AuthoredAt.Unix(),
		AuthorEmail: c.Commit.AuthorEmail, Agent: agentOf(c.Commit.AgentKind),
	}
	for _, par := range c.Commit.Parents {
		dc.Parents = append(dc.Parents, par.String())
	}
	if !c.TouchesKnowledge {
		return dc, nil
	}
	files, err := p.knowledgeFiles(ctx, c.Commit.OID)
	if err != nil {
		return docid.Commit{}, err
	}
	for i := range files {
		f := &files[i]
		ch := docid.Change{Change: lineageChange(f)}
		if f.LinesAdded != nil && f.LinesDeleted != nil {
			ch.LinesAdded, ch.LinesDeleted, ch.LinesKnown = *f.LinesAdded, *f.LinesDeleted, true
		}
		dc.Changes = append(dc.Changes, ch)
	}
	return dc, nil
}

// knowledgeFiles lists a commit's changes of knowledge files. The classifier of gitingest decides
// what is knowledge; this pass takes the stored file_kind as given.
func (p *Pass) knowledgeFiles(ctx context.Context, oid core.ObjectID) ([]store.CommitFile, error) {
	var out []store.CommitFile
	page := store.Page{Limit: store.MaxLimit}
	for {
		fs, next, err := p.d.Index.CommitFiles(ctx, oid, page)
		if err != nil {
			return nil, fmt.Errorf("docs: files of %s: %w", oid, err)
		}
		for i := range fs {
			if fs[i].Kind == store.FileKnowledge {
				out = append(out, fs[i])
			}
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func lineageChange(f *store.CommitFile) lineage.Change {
	return lineage.Change{
		Status: lineage.Status(f.Status), Path: f.Path.String(), OldPath: f.OldPath.String(),
		Blob: f.Blob.String(), OldBlob: f.OldBlob.String(),
	}
}

// agentOf maps commits.agent_kind to a kind: "" stays human, an unknown spelling is Unknown.
func agentOf(s string) agentkind.Kind {
	if s == "" {
		return ""
	}
	if k, ok := agentkind.Parse(s); ok {
		return k
	}
	return agentkind.Unknown
}

// boundaries returns the shallow boundary: the oldest chain commit, where the walk stopped.
func boundaries(chain []docid.Commit) []string {
	if len(chain) == 0 {
		return nil
	}
	return []string{chain[0].OID}
}

func lineageCommits(chain []docid.Commit) []lineage.Commit {
	out := make([]lineage.Commit, len(chain))
	for i := range chain {
		c := &chain[i]
		out[i] = lineage.Commit{OID: c.OID, AuthorEmail: c.AuthorEmail, Agent: c.Agent, Time: c.CommitterTime}
		for j := range c.Changes {
			out[i].Changes = append(out[i].Changes, c.Changes[j].Change)
		}
	}
	return out
}

// pairSpan is how many commits apart a delete and an add may be and still pair: lineage's window is 3 consecutive
// commits (decisions/m3b-02-lineage-rules.md).
const pairSpan = 2

// restrict limits sig to the blobs that can be half of a delete+add pair: an add with a delete within pairSpan
// commits, or the other way round. lineage asks for the signals of every unpaired add and delete; only these can
// matter, and each answer may cost an extraction of a historical blob.
func restrict(sig lineage.Signals, commits []lineage.Commit) lineage.Signals {
	if sig == nil {
		return nil
	}
	hasAdd, hasDel := make([]bool, len(commits)), make([]bool, len(commits))
	for i := range commits {
		for _, ch := range commits[i].Changes {
			switch ch.Status {
			case lineage.Added:
				hasAdd[i] = true
			case lineage.Deleted:
				hasDel[i] = true
			case lineage.Modified, lineage.Renamed, lineage.Copied, lineage.TypeChg:
			}
		}
	}
	near := func(i int, has []bool) bool {
		for j := max(0, i-pairSpan); j <= min(len(has)-1, i+pairSpan); j++ {
			if has[j] {
				return true
			}
		}
		return false
	}
	allow := map[string]bool{}
	for i := range commits {
		for _, ch := range commits[i].Changes {
			switch {
			case ch.Status == lineage.Added && near(i, hasDel):
				allow[ch.Blob] = true
			case ch.Status == lineage.Deleted && near(i, hasAdd):
				allow[ch.OldBlob] = true
				allow[ch.Blob] = true
			}
		}
	}
	return func(blob string) (lineage.Signal, bool) {
		if !allow[blob] {
			return lineage.Signal{}, false
		}
		return sig(blob)
	}
}

// boundaryMoved reports whether a shallow chain's boundary is no longer the edge of the index: the first parent of
// the oldest chain commit is stored now (a deepen or shallow-since fetch was ingested), so a from-scratch walk would
// reach further back than the reused chain.
func (p *Pass) boundaryMoved(ctx context.Context, chain []docid.Commit) (bool, error) {
	if len(chain) == 0 || len(chain[0].Parents) == 0 {
		return false, nil
	}
	par, err := core.ParseObjectID(chain[0].Parents[0])
	if err != nil {
		return false, fmt.Errorf("docs: boundary parent %q: %w", chain[0].Parents[0], err)
	}
	_, err = p.d.Index.Commit(ctx, par)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("docs: commit %s: %w", par, err)
	}
	return true, nil
}
