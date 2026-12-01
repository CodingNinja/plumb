package derive

import (
	"context"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/divergence"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(divergenceEngine{})
	RegisterRules(divergence.Rules)
}

// maxBaseRevisions bounds how many revisions of one document are read to find its content at the merge-base.
const maxBaseRevisions = 200

// divergenceEngine is the L2 producer of consistency.doc_divergence@1 (APP_DESIGN §10.2, engines/divergence). It
// runs for a non-default snapshot only, compares it with the default snapshot and re-extracts claims through
// Env.Extractor for the documents that differ, and nothing else.
type divergenceEngine struct{}

// Spec implements Engine.
func (divergenceEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "divergence", Pack: engine.PackCore, Version: 3, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
		},
		Writes: []engine.Column{engine.CandidatesColumn(divergence.RuleDocDivergence)},
		Rules:  []engine.RuleID{divergence.RuleDocDivergence},
	}
}

// Run implements Engine.
func (divergenceEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: divergence is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Index == nil || env.Extractor == nil || env.Candidates == nil {
		return fmt.Errorf("%w: divergence needs the Documents and Index readers, the Extractor and the Candidates", ErrInput)
	}
	if env.Key == env.Default {
		return nil // nothing to compare with
	}
	snapDocs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("divergence: snapshot documents: %w", err)
	}
	var modified []store.SnapshotDocumentRecord
	for i := range snapDocs {
		if snapDocs[i].Diverges == store.DivergeModified {
			modified = append(modified, snapDocs[i])
		}
	}
	if len(modified) == 0 {
		return nil
	}
	defDocs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Default, p)
	})
	if err != nil {
		return fmt.Errorf("divergence: default documents: %w", err)
	}
	def := make(map[core.DocUID]*store.SnapshotDocumentRecord, len(defDocs))
	for i := range defDocs {
		def[defDocs[i].Doc] = &defDocs[i]
	}
	mbTime, err := mergeBaseTime(ctx, env)
	if err != nil {
		return err
	}

	in := &divergence.Input{Snapshot: env.Key.Name}
	for i := range modified {
		s := &modified[i]
		h, ok := def[s.Doc]
		if !ok || h.Content == s.Content {
			continue
		}
		hs, err := sideOf(ctx, env, s.Doc, h)
		if err != nil {
			return err
		}
		ss, err := sideOf(ctx, env, s.Doc, s)
		if err != nil {
			return err
		}
		base, err := baseContent(ctx, env, s.Doc, mbTime)
		if err != nil {
			return err
		}
		in.Docs = append(in.Docs, divergence.Doc{UID: s.Doc.String(), BaseContentOID: base, Default: hs, Snapshot: ss})
	}
	cands, err := divergence.Findings(in)
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("divergence: emit: %w", err)
		}
	}
	return nil
}

// mergeBaseTime returns the committer time of the snapshot's merge-base; the zero Time when it is unknown.
func mergeBaseTime(ctx context.Context, env *Env) (t time.Time, err error) {
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return t, fmt.Errorf("divergence: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key != env.Key {
			continue
		}
		if snaps[i].MergeBase.IsZero() {
			return t, nil
		}
		c, err := env.Index.Commit(ctx, snaps[i].MergeBase)
		if errors.Is(err, store.ErrNotFound) {
			return t, nil
		}
		if err != nil {
			return t, fmt.Errorf("divergence: merge-base commit: %w", err)
		}
		return c.Commit.CommittedAt, nil
	}
	return t, nil
}

// baseContent returns the content of doc at the merge-base: the newest revision committed at or before the
// merge-base commit's time (an approximation of ancestry, see decisions/m5-25-divergence.md); "" if unknown.
func baseContent(ctx context.Context, env *Env, doc core.DocUID, mb time.Time) (string, error) {
	if mb.IsZero() {
		return "", nil
	}
	var cursor store.Cursor
	for read := 0; read < maxBaseRevisions; {
		revs, next, err := env.Documents.Revisions(ctx, doc, store.Page{Cursor: cursor, Limit: store.MaxLimit})
		if errors.Is(err, store.ErrNotFound) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("divergence: revisions of %s: %w", doc, err)
		}
		for i := range revs {
			if !revs[i].CommitTime.After(mb) {
				if revs[i].Content.IsZero() {
					return "", nil // deleted at the merge-base
				}
				return revs[i].Content.String(), nil
			}
		}
		read += len(revs)
		if len(revs) == 0 || next == "" {
			break
		}
		cursor = next
	}
	return "", nil
}

func sideOf(ctx context.Context, env *Env, doc core.DocUID, r *store.SnapshotDocumentRecord) (divergence.Side, error) {
	side := divergence.Side{Path: r.Path.String(), ContentOID: r.Content.String()}
	out, avail, err := docOutput(ctx, env, r)
	if err != nil {
		return side, fmt.Errorf("divergence: %s: extract: %w", r.Path, err)
	}
	if avail != repo.Present {
		return side, nil
	}
	for i := range out.Claims {
		c := &out.Claims[i]
		side.Claims = append(side.Claims, divergence.Claim{
			Key: claims.Key(doc, c.MaskedText), Signature: c.ValueSignature, Text: c.Text, Line: c.Range.StartLine,
		})
	}
	return side, nil
}
