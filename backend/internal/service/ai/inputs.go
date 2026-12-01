package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/intelligence/evidence"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// Bounds of an area answer's document scan: a request reads at most areaScan snapshot rows and the first areaDocs
// documents under the folder (the scale rule: no whole-snapshot walk on the user's path).
const (
	areaScan = 5000
	areaDocs = 10
)

// errNoInput means the subject has no text Plumb can read here (answered route skipped, skip_reason no_input).
var errNoInput = errors.New("ai: no input")

// SkipNoInput is the skip reason of a request whose subject has no readable text.
const SkipNoInput = "no_input"

// docText reads a snapshot document's text without downloading: the Git object, else (an uncommitted edit) the
// worktree file, which must still hash to the indexed oid.
func docText(ctx context.Context, r kit.Repo, snap *store.Snapshot, rec *store.SnapshotDocumentRecord) ([]byte, bool) {
	src := r.Source()
	blob, av, err := src.ReadBlob(ctx, rec.Content)
	data := blob.Data
	if err == nil && av != repo.Present && snap.Key.Kind == store.SnapshotWorktree {
		data, av, err = src.ReadFile(ctx, snap.Key.Name, rec.Path)
		if err == nil && av == repo.Present && core.HashBlob(rec.Content.Algo(), data) != rec.Content {
			return nil, false // changed on disk since it was indexed
		}
	}
	return data, err == nil && av == repo.Present
}

// DocInput is doc.summarize's input for a document of the snapshot; ok is false when its text cannot be read here
// (dataless, never fetched, changed since indexing) or it has no prose.
func DocInput(ctx context.Context, r kit.Repo, snap *store.Snapshot, uid core.DocUID) (*intelligence.Input, bool) {
	rec, err := kit.DocumentIn(ctx, r.Readers().Documents, snap.Key, uid)
	if err != nil {
		return nil, false
	}
	data, ok := docText(ctx, r, snap, &rec)
	if !ok {
		return nil, false
	}
	return evidence.Doc(r.ID().String(), uid.String(), rec.Content.String(), data)
}

// changeScan bounds how many of a document's revisions ai.request reads to find an older change (newest first).
const changeScan = 500

// ChangeInput is change.explain's input for a revision of a snapshot document: the newest one when commit is
// empty, which must be the content the snapshot has (an uncommitted edit is not a commit to explain), else the
// revision of that commit among the newest changeScan. ok is false for an addition, a deletion, a revision whose
// two versions cannot both be read here (dataless, never fetched), or one that changed no sentence.
func ChangeInput(ctx context.Context, r kit.Repo, snap *store.Snapshot, uid core.DocUID, commit string) (*intelligence.Input, bool) {
	docs := r.Readers().Documents
	rec, err := kit.DocumentIn(ctx, docs, snap.Key, uid)
	if err != nil {
		return nil, false
	}
	uid = rec.Doc
	var rev *store.RevisionRecord
	page := store.Page{Limit: 1}
	if commit != "" {
		page.Limit = store.MaxLimit
	}
	for scanned := 0; rev == nil && scanned < changeScan; {
		revs, next, err := docs.Revisions(ctx, uid, page)
		if err != nil || len(revs) == 0 {
			return nil, false
		}
		for i := range revs {
			scanned++
			if commit == "" || revs[i].Commit.String() == commit {
				rev = &revs[i]
				break
			}
		}
		if commit == "" && rev.Content != rec.Content {
			return nil, false
		}
		if next == "" || next == page.Cursor {
			break
		}
		page.Cursor = next
	}
	if rev == nil || rev.Content.IsZero() || rev.PrevContent.IsZero() {
		return nil, false
	}
	src := r.Source()
	read := func(oid core.ContentOID) ([]byte, bool) {
		blob, av, err := src.ReadBlob(ctx, oid)
		return blob.Data, err == nil && av == repo.Present
	}
	oldMD, ok1 := read(rev.PrevContent)
	newMD, ok2 := read(rev.Content)
	if !ok1 || !ok2 {
		return nil, false
	}
	return evidence.Change(r.ID().String(), uid.String(), rev.Commit.String(),
		evidence.ChangeVersion{ContentOID: rev.PrevContent.String(), Markdown: oldMD},
		evidence.ChangeVersion{ContentOID: rev.Content.String(), Markdown: newMD})
}

// BriefingSubjectID is the subject id of the default snapshot's briefing narrative: ai.results.get {kind
// "briefing", id "default"}. The daemon only narrates the default snapshot's briefing.
const BriefingSubjectID = "default"

// indexFiler is what a repository offers to open stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

// BriefingInput is answer.cite's input for the snapshot's Today briefing narrative, built from its deterministic
// briefing; ok is false when none was computed (or the repository serves no index file, like the demo).
func BriefingInput(ctx context.Context, r kit.Repo, snap *store.Snapshot) (*intelligence.Input, bool) {
	f, ok := kit.As[indexFiler](r)
	if !ok || f.IndexFile() == nil {
		return nil, false
	}
	v, err := recindex.NewViews(f.IndexFile().DB(), r.ID().String())
	if err != nil {
		return nil, false
	}
	b, err := v.Briefing(ctx, snap.Key, store.BriefingDeterministic)
	if err != nil {
		return nil, false
	}
	return evidence.Briefing(r.ID().String(), BriefingSubjectID, b.JSON)
}

// findingInput is the task's input for a finding of the snapshot.
func findingInput(ctx context.Context, r kit.Repo, snap *store.Snapshot, task intelligence.TaskID, fp string) (*intelligence.Input, error) {
	fr, ok := kit.As[store.FindingReader](r.Index())
	if !ok {
		return nil, errNoInput
	}
	f, err := fr.Finding(ctx, snap.Key, fp)
	if err != nil {
		return nil, err
	}
	var in *intelligence.Input
	if task == intelligence.TaskFixPromptDraft {
		in, ok = evidence.FixPrompt(r.ID().String(), &f)
	} else if t, can := evidence.TaskFor(f.Rule.String()); can && t == task {
		in, ok = evidence.Finding(r.ID().String(), &f)
	} else {
		return nil, fmt.Errorf("%w: %s does not adjudicate a finding of rule %s", gen.ErrInvalidParams, task, f.Rule)
	}
	if !ok {
		return nil, errNoInput
	}
	return in, nil
}

// areaInput is answer.cite's input for a folder: the opening sentences of the first documents under it.
func areaInput(ctx context.Context, r kit.Repo, snap *store.Snapshot, folder, question string) (*intelligence.Input, error) {
	folder = strings.Trim(folder, "/")
	prefix := folder + "/"
	if folder == "." || folder == "" {
		prefix = ""
	}
	var docs []evidence.DocText
	page := store.Page{Limit: store.MaxLimit}
	for scanned := 0; scanned < areaScan && len(docs) < areaDocs; {
		recs, next, err := r.Readers().Documents.SnapshotDocuments(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		for i := range recs {
			scanned++
			if len(docs) >= areaDocs || !strings.HasPrefix(recs[i].Path.String(), prefix) {
				continue
			}
			if data, ok := docText(ctx, r, snap, &recs[i]); ok {
				docs = append(docs, evidence.DocText{UID: recs[i].Doc.String(), ContentOID: recs[i].Content.String(), Markdown: data})
			}
		}
		if len(recs) == 0 || next == "" || next == page.Cursor {
			break
		}
		page.Cursor = next
	}
	name := folder
	if name == "" || name == "." {
		name = "this repository"
	}
	in, ok := evidence.Area(r.ID().String(), name, question, docs)
	if !ok {
		return nil, errNoInput
	}
	in.Subject.ID = folder
	return in, nil
}

// requestInput builds the input of an ai.request from the index.
func requestInput(ctx context.Context, r kit.Repo, snap *store.Snapshot, p *gen.AiRequestParams) (*intelligence.Input, error) {
	task := intelligence.TaskID(p.Task)
	var in *intelligence.Input
	var err error
	switch {
	case task == intelligence.TaskDocSummarize && p.Subject.Kind == "doc":
		uid, perr := core.ParseDocUID(p.Subject.ID)
		if perr != nil {
			return nil, fmt.Errorf("%w: subject.id: %w", gen.ErrInvalidParams, perr)
		}
		var ok bool
		if in, ok = DocInput(ctx, r, snap, uid); !ok {
			return nil, errNoInput
		}
	case (task == intelligence.TaskDuplicateAdjudicate || task == intelligence.TaskContradictionCheck || task == intelligence.TaskFixPromptDraft) &&
		p.Subject.Kind == "finding":
		in, err = findingInput(ctx, r, snap, task, p.Subject.ID)
	case task == intelligence.TaskAnswerCite && p.Subject.Kind == "area":
		in, err = areaInput(ctx, r, snap, p.Subject.ID, p.Question)
	case task == intelligence.TaskAnswerCite && p.Subject.Kind == "briefing":
		var ok bool
		if in, ok = BriefingInput(ctx, r, snap); !ok {
			return nil, errNoInput
		}
	case task == intelligence.TaskChangeExplain && p.Subject.Kind == "change":
		id, commit, _ := strings.Cut(p.Subject.ID, "@")
		uid, perr := core.ParseDocUID(id)
		if perr == nil && commit == "" {
			perr = errors.New("no commit")
		}
		if perr != nil {
			return nil, fmt.Errorf("%w: subject.id: want <document uid>@<commit>: %w", gen.ErrInvalidParams, perr)
		}
		var ok bool
		if in, ok = ChangeInput(ctx, r, snap, uid, commit); !ok {
			return nil, errNoInput
		}
	default:
		return nil, fmt.Errorf("%w: ai.request does not serve %s about a %s", gen.ErrInvalidParams, p.Task, p.Subject.Kind)
	}
	if err != nil {
		return nil, err
	}
	in.Audience = intelligence.Audience(p.Audience)
	return in, nil
}

// requestOp is ai.request: build the input, then answer from the cache or queue it (interactive unless visible).
func requestOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiRequestParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	rp, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Track(rp)
	snap, err := kit.ResolveScope(ctx, rp, gen.Scope{RepoID: rp.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, rp, &snap)
	if err != nil {
		return nil, err
	}
	r := router(call.Runtime)
	res := &gen.AIRequestResult{Ai: availability(ctx, r, p.RepoID), Route: gen.AIRoute(intelligence.RouteSkipped), Meta: meta}
	if r == nil || !r.Policy(ctx, p.RepoID).Enabled {
		res.SkipReason = intelligence.SkipAIOff // AI off: nothing is read or queued
		return res, nil
	}
	prio := intelligence.PriorityInteractive
	if p.Priority == gen.AIPriorityVisible {
		prio = intelligence.PriorityVisible
	} else if p.Priority != "" && p.Priority != gen.AIPriorityInteractive {
		return nil, fmt.Errorf("%w: priority: ai.request runs interactive or visible work only", gen.ErrInvalidParams)
	}
	in, err := requestInput(ctx, rp, &snap, &p)
	if errors.Is(err, errNoInput) || errors.Is(err, store.ErrNotFound) {
		res.SkipReason = SkipNoInput
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	e, err := r.Enqueue(ctx, in, prio)
	if err != nil {
		return nil, err
	}
	res.Route, res.SkipReason, res.JobID = gen.AIRoute(e.Route), e.SkipReason, e.JobID
	if e.Result != nil {
		v := SubjectResult(&intelligence.SubjectView{SubjectResult: intelligence.SubjectResult{
			RepoID: in.RepoID, Task: in.Task, Subject: in.Subject, Audience: intelligence.DefaultAudience, InputHash: e.Result.InputHash,
			CacheKey: e.Result.CacheKey, Route: intelligence.RouteCache, UpdatedAt: e.Result.CreatedAt,
		}, Result: e.Result})
		if in.Audience != "" {
			v.Audience = string(in.Audience)
		}
		res.Result = &v
	}
	return res, nil
}
