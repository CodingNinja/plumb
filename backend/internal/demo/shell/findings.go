package shell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

func (a *Area) scopeFindings(scope gen.Scope, docUID string) ([]string, error) {
	if scope.RepoID != "" {
		if _, err := a.repo(scope.RepoID); err != nil {
			return nil, err
		}
	}
	src := a.order
	if scope.RepoID != "" {
		src = a.sorted[scope.RepoID]
	}
	if docUID == "" {
		return src, nil
	}
	if _, ok := a.w.Doc(docUID); !ok {
		return nil, notFound("doc", docUID)
	}
	var ids []string
	for _, id := range src {
		if a.w.Findings[a.findings[id]].SubjectID == docUID {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// FindingsList implements gen.ShellHandlers.
func (h *handlers) FindingsList(_ context.Context, _ *gen.Principal, p *gen.FindingsListParams) (*gen.FindingsListResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	ids, err := a.scopeFindings(p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	start, limit, err := pageOf(p.Cursor, p.Limit, len(ids))
	if err != nil {
		return nil, err
	}
	res := &gen.FindingsListResult{Findings: []gen.FindingRow{}, Meta: a.meta(p.Scope.RepoID)}
	for _, id := range ids {
		if f := &a.w.Findings[a.findings[id]]; !a.turnedOff(f) {
			a.count(&res.Counts, a.findingState(f).State)
		}
	}
	states := p.States
	if len(states) == 0 { // like the real list: no states asked means the open ones
		states = []gen.FindingState{gen.FindingStateConfirmed, gen.FindingStateSuspected}
	}
	for i := start; i < len(ids); i++ {
		f := &a.w.Findings[a.findings[ids[i]]]
		if a.turnedOff(f) {
			continue
		}
		if !slices.Contains(states, gen.FindingState(a.findingState(f).State)) {
			continue
		}
		if len(p.Severities) > 0 && !slices.Contains(p.Severities, gen.Severity(f.Severity)) {
			continue
		}
		if p.Path != "" && f.SubjectPath != p.Path && !(strings.HasSuffix(p.Path, "/") && strings.HasPrefix(f.SubjectPath, p.Path)) {
			continue
		}
		if len(res.Findings) == limit {
			res.NextCursor = strconv.Itoa(i)
			break
		}
		res.Findings = append(res.Findings, a.findingRow(f))
	}
	return res, nil
}

func (a *Area) count(c *gen.FindingCounts, state string) {
	switch state {
	case world.StateConfirmed:
		c.Confirmed++
	case world.StateSuspected:
		c.Suspected++
	case world.StateHistorical:
		c.Historical++
	case world.StateIntentional:
		c.IntentionalException++
	case world.StateDismissed:
		c.Dismissed++
	case world.StateVerified:
		c.VerifiedCorrect++
	case world.StateResolved:
		c.Resolved++
	case world.StateSuppressed:
		c.Suppressed++
	}
}

// FindingsGet implements gen.ShellHandlers.
func (h *handlers) FindingsGet(_ context.Context, _ *gen.Principal, p *gen.FindingsGetParams) (*gen.FindingDetail, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	f, ok := a.w.Finding(p.FindingID)
	if !ok {
		return nil, notFound("finding", p.FindingID)
	}
	d := &gen.FindingDetail{
		Finding: a.findingRow(f), Description: f.Summary, Evidence: evLines(f.Evidence), FixPrompt: fixPrompt(f), Peeks: a.peeks(f),
		NextStates: nextStates(a.findingState(f).State), EvidenceHash: f.EvidenceHash, Meta: a.meta(f.RepoID),
	}
	var refs []gen.EvidenceRef
	if len(d.Evidence) > 0 {
		refs = d.Evidence[0].Evidence
	}
	d.Hypothesis = hypothesis(f.AI, refs)
	d.Provenance = gen.FindingProvenance{CreatedBy: &gen.ActorInfo{Kind: gen.ActorKindSystem, Name: "Plumb"}, Commit: f.FirstSeen}
	id, ver := ruleParts(f.Rule)
	d.Derivation = gen.Derivation{Basis: gen.Basis(f.Basis), RuleID: id, RuleVersion: ver, Inputs: []string{}}
	for i := range f.Evidence {
		if e := &f.Evidence[i]; e.Path != "" {
			d.Derivation.Inputs = append(d.Derivation.Inputs, evRef(e).Label)
		}
	}
	if f.AI != nil {
		d.Derivation.Model, d.Derivation.PromptVersion = f.AI.Model, f.AI.PromptVersion
		d.Derivation.InputHash, d.Derivation.GeneratedAt = f.AI.InputHash, f.AI.At.UTC()
	}
	if f.Suggestion != "" {
		d.Suggestion = &gen.Suggestion{Text: f.Suggestion, Basis: gen.BasisInferred}
	}
	return d, nil
}

// change is one finding's before and after of a judgment.
type change struct {
	id     string
	before *fstate // nil: no override before
	after  fstate
}

// FindingsSetState implements gen.ShellHandlers.
func (h *handlers) FindingsSetState(_ context.Context, _ *gen.Principal, p *gen.FindingsSetStateParams) (*gen.JudgmentResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	targets := map[string]bool{}
	for _, id := range p.FindingIds {
		f, ok := a.w.Finding(id)
		if !ok {
			return nil, notFound("finding", id)
		}
		if want, ok := p.ExpectedEvidenceHash[id]; ok && want != f.EvidenceHash {
			return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.finding_changed",
				"Finding changed. Review again.", false, map[string]string{"finding_id": id})
		}
		targets[id] = true
	}
	now := a.now()
	var changes []change
	apply := func(id string, st fstate) {
		prev := a.st.fs[id]
		var before *fstate
		if prev != nil {
			c := *prev
			before = &c
		}
		changes = append(changes, change{id: id, before: before, after: st})
		a.st.fs[id] = &st
	}
	res := &gen.JudgmentResult{Applied: []gen.AppliedJudgment{}}
	for _, id := range p.FindingIds {
		apply(id, fstate{State: string(p.State), By: world.ByMac, At: now, Reason: p.Reason})
		res.Applied = append(res.Applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetFinding, TargetID: id, State: gen.FindingState(p.State), Effect: "judged"})
	}
	if p.Extent != gen.JudgmentExtentItem {
		for _, id := range a.related(p.FindingIds, p.Extent) {
			if targets[id] {
				continue
			}
			f := &a.w.Findings[a.findings[id]]
			if st := a.findingState(f).State; st != world.StateSuspected && st != world.StateConfirmed {
				continue
			}
			reason := "scope rule: this document"
			if p.Extent == gen.JudgmentExtentDocsLikeThis {
				reason = "scope rule: " + f.Rule + " for docs like this"
			}
			apply(id, fstate{State: world.StateSuppressed, By: world.ByMac, At: now, Reason: reason})
			res.Applied = append(res.Applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetFinding, TargetID: id, State: gen.FindingStateSuppressed, Effect: "suppressed"})
		}
	}
	var hide, keep []*itemRec
	var hidden []string
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide != "" || it.Section == world.SectionResolved || it.FindingID == "" {
			continue
		}
		for _, c := range changes {
			if c.id != it.FindingID {
				continue
			}
			if c.after.State == world.StateSuspected {
				keep = append(keep, it)
			} else {
				it.hide = string(gen.TodayRemovalReasonJudged)
				hide = append(hide, it)
				hidden = append(hidden, it.ID)
				res.Applied = append(res.Applied, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetTodayItem, TargetID: it.ID, Effect: "removed"})
			}
			break
		}
	}
	subjects := make([]string, 0, len(changes))
	docs := map[string]bool{}
	for _, c := range changes {
		subjects = append(subjects, c.id)
		docs[a.w.Findings[a.findings[c.id]].SubjectID] = true
	}
	j := a.h.Judgments().Record("finding_state", subjects, func() error { return a.undoFindings(changes, hidden) })
	res.JudgmentID = j.ID
	a.st.judged = append(a.st.judged, j.ID)
	a.emitRemoved(hide, gen.TodayRemovalReasonJudged)
	a.publishUpdated(keep)
	a.publishCounts(changes)
	a.publishOverlays(slices.Sorted(maps.Keys(docs)))
	return res, nil
}

// related are the findings an extent beyond the item itself covers: the other findings on the same documents, or
// of the same rules in the same repositories.
func (a *Area) related(ids []string, extent gen.JudgmentExtent) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range ids {
		f := &a.w.Findings[a.findings[id]]
		switch extent {
		case gen.JudgmentExtentItem:
			// Only called for the wider extents; the item itself is covered by ids.
		case gen.JudgmentExtentDocument:
			for _, o := range a.docFind[f.SubjectID] {
				add(o)
			}
		case gen.JudgmentExtentDocsLikeThis:
			for _, o := range a.sorted[f.RepoID] {
				if a.w.Findings[a.findings[o]].Rule == f.Rule {
					add(o)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// undoFindings restores what a judgment changed and shows the items it hid.
func (a *Area) undoFindings(changes []change, hidden []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range slices.Backward(changes) {
		if c.before == nil {
			delete(a.st.fs, c.id)
		} else {
			b := *c.before
			a.st.fs[c.id] = &b
		}
	}
	var back, keep []*itemRec
	for _, id := range hidden {
		if i, ok := a.st.itemIdx[id]; ok && a.st.items[i].hide != "" {
			a.st.items[i].hide = ""
			back = append(back, &a.st.items[i])
		}
	}
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide != "" || it.FindingID == "" || it.Section == world.SectionResolved {
			continue
		}
		for _, c := range changes {
			if c.id == it.FindingID && c.after.State == world.StateSuspected {
				keep = append(keep, it)
			}
		}
	}
	a.emitAdded(back)
	a.publishUpdated(keep)
	a.publishCounts(changes)
	docs := map[string]bool{}
	for _, c := range changes {
		docs[a.w.Findings[a.findings[c.id]].SubjectID] = true
	}
	a.publishOverlays(slices.Sorted(maps.Keys(docs)))
	return nil
}

// contentOid is the demo's stand-in for a document's content object id: a hash of its repo, path and last commit.
func contentOid(d *world.Doc) string {
	sum := sha256.Sum256([]byte(d.RepoID + "\x00" + d.Path + "\x00" + d.LastChange.Commit))
	return hex.EncodeToString(sum[:20])
}

// FilesPage implements gen.ShellHandlers: the demo world has no code files indexed, so a file is unknown and nothing
// mentions it (the file page's honest empty state).
func (h *handlers) FilesPage(_ context.Context, _ *gen.Principal, p *gen.FilesPageParams) (*gen.FilesPageResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	return &gen.FilesPageResult{Path: p.Path, Documents: []gen.FilePageDocument{}, Meta: a.meta(p.Scope.RepoID)}, nil
}

// FoldersList implements gen.ShellHandlers: the demo world indexes documents only, so a folder lists the documents
// and subfolders on the way to them.
func (h *handlers) FoldersList(_ context.Context, _ *gen.Principal, p *gen.FoldersListParams) (*gen.FoldersListResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	dir := strings.Trim(p.Path, "/")
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	res := &gen.FoldersListResult{Path: dir, Entries: []gen.FolderEntry{}, Meta: a.meta(p.Scope.RepoID)}
	var repo *world.Repo
	for i := range a.w.Repos {
		if a.w.Repos[i].ID == p.Scope.RepoID {
			repo = &a.w.Repos[i]
		}
	}
	if repo == nil {
		return res, nil
	}
	seen := map[string]bool{}
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID != repo.ID || d.Deleted || !docInScope(d, repo, &p.Scope) || !strings.HasPrefix(d.Path, prefix) {
			continue
		}
		res.Known = true
		rest := d.Path[len(prefix):]
		name, _, nested := strings.Cut(rest, "/")
		if nested {
			if !seen[name] {
				seen[name] = true
				res.Entries = append(res.Entries, gen.FolderEntry{Name: name, Path: prefix + name, IsFolder: true, Kind: "folder"})
			}
			continue
		}
		res.Entries = append(res.Entries, gen.FolderEntry{
			Name: name, Path: d.Path, Kind: "knowledge", IsDocument: true, DocUID: d.ID, Title: d.Title, SizeBytes: d.Bytes,
		})
	}
	res.Known = res.Known || dir == ""
	slices.SortFunc(res.Entries, func(x, y gen.FolderEntry) int { return strings.Compare(x.Path, y.Path) })
	return res, nil
}

// OpenFindings implements host.FindingsSource: the repository's findings that are open now (confirmed or suspected,
// of every severity), without those of a check turned off in Settings. It is the Findings list's own definition, so
// the Systems counts agree with it.
func (a *Area) OpenFindings(repoID string) []host.OpenFinding {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []host.OpenFinding
	for _, id := range a.sorted[repoID] {
		f := &a.w.Findings[a.findings[id]]
		if st := a.findingState(f).State; st == world.StateConfirmed || st == world.StateSuspected {
			out = append(out, host.OpenFinding{Path: f.SubjectPath, Severity: f.Severity})
		}
	}
	return out
}
