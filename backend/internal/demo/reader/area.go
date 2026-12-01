package reader

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// AreaName is the name of the reader area.
const AreaName = "reader"

// Paging limits (S10): default and maximum page sizes of the paged reader ops.
const (
	renderDefault, renderMax         int64 = 400, 2000
	sourceDefault, sourceMax         int64 = 2000, 10000
	overlaysDefault, overlaysMax     int64 = 2000, 2000
	sectionsDefault, sectionsMax     int64 = 200, 1000
	connectionsDefault, connsMax     int64 = 100, 500
	historyDefault, historyMax       int64 = 50, 200
	implementationDefault, implesMax int64 = 50, 200
	pageBytes                              = 768 << 10
)

// Area is the demo's reader. It serves every reader op and the documents.detail topic from the world, keeps the
// state the reader's writes change (verification, refutations, changed files, the telltale document's edits), and
// moves on the demo timer.
type Area struct {
	h *host.Host
	w *world.World

	mu        sync.Mutex
	docs      map[string]*docState
	claims    map[string]*claimState
	changed   map[string]string // repo id + "\x00" + path -> the commit that changed the file
	changes   int64
	edits     int64
	trees     map[string]*docTree
	resolvers map[string]*Resolver
	anchors   map[string]map[string]bool
	telltale  *world.Doc // the document an agent edits on the timer
	outbox    []queued   // events waiting for eventLag
	flushing  bool
}

// docState is what a doc has that the world does not say.
type docState struct {
	lock      *lockState
	pinsReset bool
}

// lockState is the verification lockfile of a doc.
type lockState struct {
	commit  string
	at      time.Time
	by      gen.ActorInfo
	note    string
	entries []gen.LockEntry
	text    []byte // the document as verified: the baseline of "Changes since verified"
	byUser  bool   // verified in this session (the world's own verifications are history)
}

type claimState struct {
	refutation *refutation
}

type refutation struct {
	reason, correct string
	by              gen.ActorInfo
	at              time.Time
}

// New returns a fresh reader area.
func New() *Area {
	return &Area{
		docs: map[string]*docState{}, claims: map[string]*claimState{}, changed: map[string]string{},
		trees: map[string]*docTree{}, resolvers: map[string]*Resolver{}, anchors: map[string]map[string]bool{},
	}
}

// Name implements host.Area.
func (*Area) Name() string { return AreaName }

// Register implements host.Area.
func (a *Area) Register(r *host.Registry) error {
	a.h = r.Host()
	a.w = a.h.World()
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.ReaderSet && d.Path == "docs/telemetry-pipeline.md" {
			a.telltale = d
		}
	}
	r.HandleAll(gen.BindReader[*gen.Principal](a))
	r.Handle(gen.MethodDemoChangeFile, gen.BindDemo[*gen.Principal](demoOps{a: a})[gen.MethodDemoChangeFile])
	r.Topic(gen.TopicDocumentsDetail, a.h.Bus().Source(gen.TopicDocumentsDetail, host.BusTopic{
		Key: func(req *session.TopicRequest) (string, error) {
			p, ok := req.Params.(*gen.DocumentDetailTopicParams)
			if !ok {
				return "", fmt.Errorf("%w: documents.detail params", gen.ErrInvalidParams)
			}
			return p.DocUID, nil
		},
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p := req.Params.(*gen.DocumentDetailTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			d, err := a.docOf(&p.Scope, p.DocUID)
			if err != nil {
				return nil, err
			}
			return a.detail(d)
		},
	}))
	a.registerBrowse(r)
	a.registerKnowledgeLists(r)
	return nil
}

// demoOps adapts the area to the demo handler set: only demo.changeFile is bound here (demo.reset is the shell's).
type demoOps struct {
	gen.DemoHandlers[*gen.Principal]
	a *Area
}

func (o demoOps) DemoChangeFile(_ context.Context, _ *gen.Principal, p *gen.DemoChangeFileParams) (*gen.DemoChangeResult, error) {
	return o.a.changeFile(p)
}

// errors

func appErr(code gen.PlumbCode, key, msg string, details map[string]string) error {
	retry := code == gen.PlumbCodeBlobUnavailable || code == gen.PlumbCodeUnavailable
	return gen.NewApplicationError(code, key, msg, retry, details)
}

func notFound(kind, id string) error {
	return appErr(gen.PlumbCodeNotFound, "error.not_found."+kind, "no "+kind+" "+id, map[string]string{kind + "_id": id})
}

func repoMissing(r *world.Repo) error {
	return appErr(gen.PlumbCodeRepoMissing, "error.repo_missing", "the repository "+r.Name+" can no longer be read: access was lost",
		map[string]string{"repo_id": r.ID})
}

func invalid(msg string) error {
	return fmt.Errorf("%w: %s", gen.ErrInvalidParams, msg)
}

// docOf finds the document uid in scope's repository.
func (a *Area) docOf(scope *gen.Scope, uid string) (*world.Doc, error) {
	d, ok := a.w.Doc(uid)
	if !ok || (scope.RepoID != "" && d.RepoID != scope.RepoID) {
		return nil, notFound("doc", uid)
	}
	return d, nil
}

// live is the repository of d when it can be read, repo_missing when access was lost.
func (a *Area) live(d *world.Doc) (*world.Repo, error) {
	r, ok := a.w.Repo(d.RepoID)
	if !ok {
		return nil, notFound("repo", d.RepoID)
	}
	if r.Access == world.AccessLost {
		return nil, repoMissing(r)
	}
	return r, nil
}

// meta is the _meta of a read of d's repository.
func (a *Area) meta(repoID string) (gen.ResultMeta, error) {
	m, ok := a.h.Meta(repoID)
	if !ok {
		return gen.ResultMeta{}, notFound("repo", repoID)
	}
	return m, nil
}

// cursor parsing: a cursor is the decimal index of the next item, opaque to clients.
func pageParams(cursor string, limit int64, def, maxLimit int64) (start, n int, err error) {
	if limit < 0 || limit > maxLimit {
		return 0, 0, invalid("limit out of range")
	}
	n = int(limit)
	if n == 0 {
		n = int(def)
	}
	if cursor != "" {
		i, perr := strconv.Atoi(cursor)
		if perr != nil || i < 0 {
			return 0, 0, invalid("cursor is not one this server issued")
		}
		start = i
	}
	return start, n, nil
}

func nextCursor(start, n, total int) string {
	if start+n >= total {
		return ""
	}
	return strconv.Itoa(start + n)
}

func (a *Area) doc(uid string) *docState {
	s := a.docs[uid]
	if s == nil {
		s = &docState{}
		a.docs[uid] = s
	}
	return s
}

func scopeOf(d *world.Doc) gen.Scope { return gen.Scope{RepoID: d.RepoID, Kind: gen.ScopeKindDefault} }

func youActor() gen.ActorInfo {
	return gen.ActorInfo{Kind: gen.ActorKindHuman, Name: "You", IsYou: true}
}

func actorInfo(x *world.Actor) gen.ActorInfo {
	k := gen.ActorKind(x.Kind)
	if !k.Known() {
		k = gen.ActorKindSystem
	}
	return gen.ActorInfo{Kind: k, Name: x.Name}
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

// Step moves the demo on the timer: an agent edits one telltale document now and then, and a verified one drifts.
func (a *Area) Step(_ context.Context, n int64) {
	if a.telltale == nil {
		return
	}
	if n%2 == 0 {
		a.agentEdit()
	}
	if n%5 == 0 {
		a.driftNext()
	}
}
