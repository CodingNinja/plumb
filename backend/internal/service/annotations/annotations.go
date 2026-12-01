// Package annotations serves the shared annotations file ops (APP_DESIGN §9.5, Settings › Annotations):
// annotations.status, annotations.exportPreview and annotations.export. The file itself (build, canonical form,
// overlay) is internal/annotations; the daemon implements Host for what only it can do: the ledger file, the
// consent, and the one write into the repository.
package annotations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	ann "plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Host is what the runtime serves for these ops (the daemon implements it). A runtime without it answers
// unavailable.
type Host interface {
	// LedgerFile is the absolute path of the ledger file and its size in bytes (with its write-ahead log).
	LedgerFile() (path string, size int64)
	// GeneratedBy names this Plumb for the file's generated_by ("Plumb 1.0 (412)").
	GeneratedBy() string
	// AnnotationsShared reports whether the person agreed to share the repository's annotations (consent
	// share_annotations in force).
	AnnotationsShared(ctx context.Context, repoID string) (bool, error)
	// ExportAnnotations records who's consent share_annotations for the repository, then writes data to
	// <root>/.plumb/annotations.json atomically. It is the only write Plumb makes into a repository.
	ExportAnnotations(ctx context.Context, who actor.Actor, repoID string, data []byte) error
}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodAnnotationsStatus, statusOp),
		op(gen.MethodAnnotationsExportPreview, previewOp),
		op(gen.MethodAnnotationsExport, exportOp),
	}
}

func host(rt kit.Runtime) (Host, error) {
	h, ok := kit.As[Host](rt)
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "annotations are not served here", false, nil)
	}
	return h, nil
}

// state is what the three ops read: the repository, its default snapshot, the ledger snapshot and the file built
// from it, and the file in the repository now.
type state struct {
	r        kit.Repo
	meta     gen.ResultMeta
	led      *ledgerview.Snapshot
	proposed *ann.File
	text     []byte // proposed, encoded
	current  []byte
	exists   bool
	live     map[string]bool // documents of the current index, by uid (filled for the ids the file names)
}

func load(ctx context.Context, call *kit.Call, repoID string, h Host) (*state, error) {
	r, snap, err := call.Scope(ctx, gen.Scope{RepoID: repoID, Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger())
	if !ok {
		return nil, errors.New("annotations: the runtime's ledger is not a LedgerSnapshotReader")
	}
	led, err := lr.Snapshot(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	s := &state{r: r, meta: meta, led: led}
	labels, err := s.labels(ctx, snap.Key)
	if err != nil {
		return nil, err
	}
	s.current, s.exists, err = ann.Read(ctx, r.Source())
	if err != nil && !errors.Is(err, kit.ErrRepoMissing) {
		return nil, err
	}
	// The file is built from the ledger with the shared file overlaid (the ledger wins), so judgments that live
	// only in the file (a teammate's, pulled in) are kept when this Mac writes it.
	merged := led
	if s.exists {
		if parsed, perr := ann.Parse(s.current); perr == nil {
			if rows, st := ann.Overlay(led, &parsed.File); st.Added > 0 {
				if m, merr := ledgerview.New(led.RepoID(), &rows); merr == nil {
					merged = m
				}
			}
			labels = withFileLabels(labels, &parsed.File)
		}
	}
	s.proposed = ann.Build(merged, labels, h.GeneratedBy())
	if s.text, err = ann.Encode(s.proposed); err != nil {
		return nil, err
	}
	return s, nil
}

// withFileLabels falls back to the labels the shared file already carries for entries the index cannot label.
func withFileLabels(l *ann.Labels, f *ann.File) *ann.Labels {
	paths := map[string]string{}
	add := func(doc, uid string) {
		if uid != "" && doc != "" {
			paths[uid] = doc
		}
	}
	type label struct{ rule, doc string }
	findings := map[string]label{}
	for i := range f.FindingStates {
		e := &f.FindingStates[i]
		add(e.Doc, e.DocUID)
		findings[e.Fingerprint] = label{e.Rule, e.DocUID}
	}
	for i := range f.Suppressions {
		add(f.Suppressions[i].Doc, f.Suppressions[i].DocUID)
	}
	for i := range f.DocOverrides {
		add(f.DocOverrides[i].Doc, f.DocOverrides[i].DocUID)
	}
	for i := range f.Verifications {
		add(f.Verifications[i].Doc, f.Verifications[i].DocUID)
	}
	return &ann.Labels{
		DocPath: func(uid string) string {
			if l != nil && l.DocPath != nil {
				if p := l.DocPath(uid); p != "" {
					return p
				}
			}
			return paths[uid]
		},
		Finding: func(fp string) (string, string) {
			if l != nil && l.Finding != nil {
				if r, d := l.Finding(fp); r != "" || d != "" {
					return r, d
				}
			}
			e := findings[fp]
			return e.rule, e.doc
		},
	}
}

// labels gives each entry its current path (the default snapshot's, else where it was last judged) and each
// judged finding its rule and document.
func (s *state) labels(ctx context.Context, key store.SnapshotKey) (*ann.Labels, error) {
	docs := s.r.Readers().Documents
	paths := map[string]string{}
	for page := (store.Page{Limit: store.MaxLimit}).Normalize(); ; {
		rows, next, err := docs.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			paths[rows[i].Doc.String()] = rows[i].Path.String()
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	rows := s.led.Rows()
	anchors := map[string]string{}
	for i := range rows.DocAnchors { // sorted by doc, then capture time: the last one wins
		anchors[s.led.Canonical(rows.DocAnchors[i].DocID)] = rows.DocAnchors[i].Path
	}
	type label struct{ rule, doc string }
	findings := map[string]label{}
	if fr, ok := kit.As[store.FindingReader](s.r.Index()); ok {
		for i := range rows.FindingStates {
			fs := &rows.FindingStates[i]
			if fs.ActorKind != ledgerview.Human {
				continue
			}
			rec, err := fr.Finding(ctx, key, fs.Fingerprint)
			switch {
			case errors.Is(err, store.ErrNotFound):
				continue
			case err != nil:
				return nil, err
			}
			l := label{rule: rec.Rule.String()}
			if rec.Subject.Kind == engine.NodeDoc {
				l.doc = rec.Subject.ID
			}
			findings[fs.Fingerprint] = l
		}
	}
	return &ann.Labels{
		DocPath: func(uid string) string {
			if p, ok := paths[uid]; ok {
				return p
			}
			return anchors[uid]
		},
		Finding: func(fp string) (string, string) { l := findings[fp]; return l.rule, l.doc },
	}, nil
}

// waiting lists the judgments whose document is not in the current index (no doc alias re-attached it).
func (s *state) waiting(ctx context.Context) ([]gen.WaitingJudgment, error) {
	docs := s.r.Readers().Documents
	var lookErr error
	live := func(uid string) bool {
		d, err := core.ParseDocUID(uid)
		if err != nil {
			return false
		}
		switch _, err := docs.Document(ctx, d); {
		case err == nil:
			return true
		case !errors.Is(err, store.ErrNotFound):
			lookErr = errors.Join(lookErr, err)
			return true
		}
		return false
	}
	w := ann.Waiting(s.proposed, s.led, live)
	if lookErr != nil {
		return nil, lookErr
	}
	out := make([]gen.WaitingJudgment, 0, len(w))
	for i := range w {
		p := w[i].Path
		if p == "" {
			p = w[i].DocUID
		}
		out = append(out, gen.WaitingJudgment{
			DocPath: p, Kinds: w[i].Kinds, Count: int64(w[i].Count), Since: time.UnixMilli(w[i].Since).UTC(),
		})
	}
	return out, nil
}

func statusOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AnnotationsStatusParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	s, err := load(ctx, call, p.RepoID, h)
	if err != nil {
		return nil, err
	}
	shared, err := h.AnnotationsShared(ctx, s.r.ID().String())
	if err != nil {
		return nil, err
	}
	waiting, err := s.waiting(ctx)
	if err != nil {
		return nil, err
	}
	path, size := h.LedgerFile()
	f := s.proposed
	res := &gen.AnnotationsStatusResult{
		LedgerPath: path, LedgerBytes: size,
		Counts: gen.AnnotationCounts{
			FindingStates: int64(len(f.FindingStates)), Suppressions: int64(len(f.Suppressions)),
			DocOverrides: int64(len(f.DocOverrides)), Verifications: int64(len(f.Verifications)),
			Tripwires: int64(len(f.Tripwires)), Refutations: int64(len(f.Refutations)),
		},
		RepoFile: gen.AnnotationsRepoFile{Path: ann.Path, Exists: s.exists},
		Shared:   shared, Waiting: waiting, Meta: s.meta,
	}
	if s.exists {
		if parsed, err := ann.Parse(s.current); err == nil {
			_, st := ann.Overlay(s.led, &parsed.File)
			res.RepoFile.Entries, res.RepoFile.InUse = int64(st.Entries), true
			res.RepoFile.OverriddenByLedger = int64(st.Overridden)
		}
	}
	return res, nil
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func previewOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AnnotationsExportPreviewParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	s, err := load(ctx, call, p.RepoID, h)
	if err != nil {
		return nil, err
	}
	cur, next := string(s.current), string(s.text)
	return &gen.AnnotationsExportPreview{
		Path: ann.Path, CurrentText: cur, ProposedText: next, ProposedSha256: sha(s.text),
		Unchanged: s.exists && cur == next, Lines: DiffLines(cur, next), Meta: s.meta,
	}, nil
}

// humanActor is the store actor of a user principal; only a person shares annotations.
func humanActor(p *gen.Principal) (actor.Actor, error) {
	if p == nil || p.Kind != gen.PrincipalKindUser {
		return actor.Actor{}, fmt.Errorf("%w: only a person exports annotations", dispatch.ErrForbidden)
	}
	return actor.Actor{Org: actor.OrgID(p.OrgID), Subject: actor.SubjectID(p.SubjectID), Kind: actor.Human}, nil
}

// errPreviewChanged is the conflict when the file export would write is not the one the person saw.
func errPreviewChanged(repoID string) error {
	return gen.NewApplicationError(gen.PlumbCodeConflict, "error.annotations.preview_changed",
		"Your judgments changed since the preview. Look at the new preview, then export again.", false,
		map[string]string{"repo_id": repoID})
}

func exportOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AnnotationsExportParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	s, err := load(ctx, call, p.RepoID, h)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(sha(s.text), p.ProposedSha256) {
		return nil, errPreviewChanged(s.r.ID().String())
	}
	if err := h.ExportAnnotations(ctx, who, s.r.ID().String(), s.text); err != nil {
		return nil, err
	}
	return &gen.AnnotationsExportResult{Path: ann.Path, Bytes: int64(len(s.text))}, nil
}
