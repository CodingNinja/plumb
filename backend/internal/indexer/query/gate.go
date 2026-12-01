package query

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/tests"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/engines/impact"
	srccontract "plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
)

// gateFileCap bounds the changed files one gate run reads (S10): a bigger change is reported, not analysed.
const gateFileCap = store.MaxLimit * 10

// gateCommitCap bounds the commits whose trailers are read for acknowledgements.
const gateCommitCap = 5000

// docExtensions are the extensions that count as doc files even when the index does not know the path yet.
var docExtensions = map[string]bool{".md": true, ".mdx": true, ".markdown": true, ".rst": true, ".adoc": true, ".txt": true}

// GateRequest names the change to judge: a commit range, a working tree, or both (a session's committed and
// uncommitted work).
type GateRequest struct {
	// Snapshot is the snapshot to read; the zero value means the service's default.
	Snapshot store.SnapshotKey
	// RangeBase and RangeTip with UseRange read the Source diff and the commits' trailers. A zero base means the empty
	// tree.
	RangeBase, RangeTip core.ObjectID
	UseRange            bool
	// WorkingTree is the absolute path of a worktree whose uncommitted changes count.
	WorkingTree string
	// Paths are changed files given directly (an agent session's written files), repository-relative.
	Paths []string
	// Root is the worktree whose root .gitattributes says which files are generated when WorkingTree is empty.
	Root string
	// SessionReason is the report_session no_doc_change_reason; UserNoDocsNeeded is the user's "No docs needed".
	SessionReason    string
	UserNoDocsNeeded bool
	// Generated optionally says a path is generated. Without it the root .gitattributes of WorkingTree is read.
	Generated func(path string) bool
}

// GateResult is the verdict and, for a warning, the candidate finding. The caller (plumb check, the Stop hook in M8)
// decides whether the candidate is stored; the gate never fails by itself.
type GateResult struct {
	gate.Result
	// Candidate is set only for a Warn.
	Candidate *engine.Candidate
}

// Gate judges a change against the documentation it impacts.
func (s *Service) Gate(ctx context.Context, req *GateRequest) (GateResult, error) {
	v, err := s.view(ctx)
	if err != nil {
		return GateResult{}, err
	}
	key := req.Snapshot
	if key == (store.SnapshotKey{}) {
		key = s.d.Default
	}
	var paths []string
	var ack, reason string
	if req.UseRange {
		for ch, err := range s.d.Source.Diff(ctx, req.RangeBase, req.RangeTip) {
			if err != nil {
				return GateResult{}, fmt.Errorf("query: diff: %w", err)
			}
			paths = append(paths, ch.Path.String())
			if len(paths) > gateFileCap {
				return GateResult{}, errors.New("query: range changes too many files to analyse; narrow the range")
			}
		}
		rng := repo.Range{Tips: []core.ObjectID{req.RangeTip}, MaxCount: gateCommitCap}
		if !req.RangeBase.IsZero() {
			rng.Exclude = []core.ObjectID{req.RangeBase}
		}
		for c, err := range s.d.Source.Commits(ctx, rng) {
			if err != nil {
				return GateResult{}, fmt.Errorf("query: commits: %w", err)
			}
			if vals, ok := c.Trailers["Docs-Not-Needed"]; ok {
				ack = "commit " + c.OID.String()
				reason = strings.Join(vals, "; ")
				break
			}
		}
	}
	for _, p := range req.Paths {
		if p = strings.TrimPrefix(p, "./"); p != "" {
			paths = append(paths, p)
		}
	}
	if len(paths) > gateFileCap {
		return GateResult{}, errors.New("query: the change touches too many files to analyse")
	}
	generated := req.Generated
	attrRoot := req.Root
	if req.WorkingTree != "" {
		attrRoot = req.WorkingTree
		for st, err := range s.d.Source.Status(ctx, req.WorkingTree) {
			if err != nil {
				return GateResult{}, fmt.Errorf("query: status: %w", err)
			}
			paths = append(paths, st.Path.String())
			if len(paths) > gateFileCap {
				return GateResult{}, errors.New("query: working tree changes too many files to analyse")
			}
		}
	}
	if generated == nil && attrRoot != "" {
		if root, perr := core.ParseRepoPath(".gitattributes"); perr == nil {
			if data, _, rerr := s.d.Source.ReadFile(ctx, attrRoot, root); rerr == nil {
				generated = generatedFromAttributes(data)
			}
		}
	}
	if ack == "" && req.SessionReason != "" {
		ack, reason = "session", req.SessionReason
	}
	if ack == "" && req.UserNoDocsNeeded {
		ack, reason = "user", "No docs needed"
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)

	var src, docs []string
	for _, p := range paths {
		isDoc, err := v.isDoc(ctx, key, p)
		if err != nil {
			return GateResult{}, err
		}
		switch {
		case isDoc:
			docs = append(docs, p)
		case isSourcePath(p) && (generated == nil || !generated(p)):
			src = append(src, p)
		}
	}
	var impacted []gate.ImpactedDoc
	if len(src) > 0 {
		impacted, err = v.gateImpacted(ctx, key, src)
		if err != nil {
			return GateResult{}, err
		}
	}
	res := gate.Evaluate(&gate.Input{Source: src, Docs: docs, Impacted: impacted, Acknowledged: ack != "", Reason: reason})
	out := GateResult{Result: res}
	if res.Outcome == gate.Warn {
		c, err := gateCandidate(&res, req)
		if err != nil {
			return GateResult{}, err
		}
		out.Candidate = &c
	}
	return out, nil
}

// isSourcePath reports whether p is a source file that is not a test, a doc or a lockfile (generated files are the
// caller's .gitattributes).
func isSourcePath(p string) bool {
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		return false
	}
	if _, ok := srccontract.LanguageOf(rp); !ok {
		return false
	}
	return !tests.IsTestPath(rp) && !gate.IsLockfile(p)
}

func (v *graphView) isDoc(ctx context.Context, key store.SnapshotKey, p string) (bool, error) {
	if docExtensions[strings.ToLower(path.Ext(p))] {
		return true, nil
	}
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		return false, nil
	}
	_, err = v.docs.DocumentAt(ctx, key, rp)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}

// gateImpacted runs impact over the source files and names, per document, the source files that implicate it.
func (v *graphView) gateImpacted(ctx context.Context, key store.SnapshotKey, src []string) ([]gate.ImpactedDoc, error) {
	res, err := v.impact(ctx, key, nil, src, 0, store.MaxLimit)
	if err != nil {
		return nil, err
	}
	items := res.Report.All()
	seeds := make(map[string]bool, len(src))
	for _, p := range src {
		seeds[p] = true
	}
	life, err := v.lifecycles(ctx, key, items)
	if err != nil {
		return nil, err
	}
	var out []gate.ImpactedDoc
	for i := range items {
		it := &items[i]
		d := gate.ImpactedDoc{ID: it.Node.ID, Path: it.Doc.Path, Intent: it.Doc.Intent, Lifecycle: life[it.Node.ID], Tier: it.Tier}
		// The last edge of the path ends at the seed: the file that implicates the document.
		if n := len(it.Path); n > 0 && it.Path[n-1].Dst.Kind == engine.NodeFile {
			d.Sources = []string{it.Path[n-1].Dst.ID}
		}
		// A gating document names every changed file it points at, not only the one its best path reached.
		if gate.GatingIntents[d.Intent] && it.Node.Kind == engine.NodeDoc {
			more, err := v.linkedSources(ctx, key, it.Node, seeds)
			if err != nil {
				return nil, err
			}
			d.Sources = append(d.Sources, more...)
			slices.Sort(d.Sources)
			d.Sources = slices.Compact(d.Sources)
		}
		out = append(out, d)
	}
	return out, nil
}

// linkedSources lists the changed files doc points at directly (one page of its outbound edges, S10).
func (v *graphView) linkedSources(ctx context.Context, key store.SnapshotKey, doc engine.Node, seeds map[string]bool) ([]string, error) {
	edges, _, err := v.graph.Outbound(ctx, key, doc, store.Page{Limit: store.MaxLimit})
	if err != nil {
		return nil, err
	}
	var out []string
	for i := range edges {
		if dst := edges[i].Edge.Dst; dst.Kind == engine.NodeFile && seeds[dst.ID] {
			out = append(out, dst.ID)
		}
	}
	return out, nil
}

// lifecycles reads the base lifecycle of the reached documents (paged scan, stopping when all are found). The
// judged lifecycle (lifecycle_final) has no reader yet, so needs_review documents read as their base lifecycle.
func (v *graphView) lifecycles(ctx context.Context, key store.SnapshotKey, items []impact.Item) (map[string]string, error) {
	want := map[string]bool{}
	for i := range items {
		want[items[i].Node.ID] = true
	}
	out := map[string]string{}
	if len(want) == 0 {
		return out, nil
	}
	page := store.Page{Limit: store.MaxLimit}
	for {
		recs, next, err := v.docs.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range recs {
			if id := recs[i].Doc.String(); want[id] {
				out[id] = recs[i].LifecycleBase
			}
		}
		if next == "" || len(out) == len(want) {
			return out, nil
		}
		page.Cursor = next
	}
}

// gateCandidate builds the finding for a warning: subject the undocumented doc most changed files implicate, evidence one location per
// implicating source file (bounded), medium severity, inferred.
func gateCandidate(res *gate.Result, req *GateRequest) (engine.Candidate, error) {
	id, err := engine.ParseRuleID(gate.RuleID)
	if err != nil {
		return engine.Candidate{}, err
	}
	first := res.Missing[0] // the document most source files implicate; ties keep the first by path
	for _, d := range res.Missing[1:] {
		if len(d.Sources) > len(first.Sources) {
			first = d
		}
	}
	var ev []engine.Evidence
	for _, d := range res.Missing {
		for _, f := range d.Sources {
			if len(ev) >= 20 {
				break
			}
			ev = append(ev, engine.Evidence{Kind: engine.EvidenceLocation, Path: f, Excerpt: "implicates " + d.Path})
		}
	}
	names := make([]string, 0, len(res.Missing))
	for _, d := range res.Missing {
		names = append(names, d.Path)
	}
	scope := "worktree"
	if req.UseRange {
		scope = req.RangeTip.String()
	}
	return engine.Candidate{
		Rule:        id,
		Subject:     engine.Subject{Kind: engine.NodeDoc, ID: first.ID, Path: first.Path},
		SubjectKey:  first.ID,
		EvidenceKey: scope,
		Evidence:    ev,
		Severity:    engine.Medium,
		Basis:       engine.Inferred,
		Title:       fmt.Sprintf("%d source files changed; %d documents that reference them did not", res.SourceCount, len(res.Missing)),
		Explanation: engine.Explanation{
			Summary:    fmt.Sprintf("%d source files changed; the impacted documents were not updated: %s.", res.SourceCount, strings.Join(names, ", ")),
			Suggestion: "Update the documents, or acknowledge with a Docs-Not-Needed: trailer, report_session or \"No docs needed\".",
		},
	}, nil
}

// generatedFromAttributes returns a matcher for the paths a .gitattributes marks linguist-generated (simple globs:
// a pattern without a slash matches the base name, one with a slash the whole path, a trailing /** the subtree).
func generatedFromAttributes(data []byte) func(string) bool {
	type rule struct {
		pat string
		on  bool
	}
	var rules []rule
	for line := range strings.SplitSeq(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		state, seen := false, false
		for _, a := range f[1:] {
			switch a {
			case "linguist-generated", "linguist-generated=true":
				state, seen = true, true
			case "-linguist-generated", "linguist-generated=false", "!linguist-generated":
				state, seen = false, true
			}
		}
		if seen {
			rules = append(rules, rule{strings.TrimPrefix(f[0], "/"), state})
		}
	}
	if len(rules) == 0 {
		return nil
	}
	return func(p string) bool {
		gen := false
		for _, r := range rules {
			if attrMatch(r.pat, p) {
				gen = r.on
			}
		}
		return gen
	}
}

func attrMatch(pat, p string) bool {
	if base, ok := strings.CutSuffix(pat, "/**"); ok {
		return strings.HasPrefix(p, base+"/")
	}
	if !strings.Contains(pat, "/") {
		ok, _ := path.Match(pat, path.Base(p))
		return ok
	}
	ok, _ := path.Match(pat, p)
	return ok
}
