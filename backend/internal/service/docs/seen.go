package docs

import (
	"context"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// seenMarker is the ledger's seen mark (ledger.Judgments.MarkSeen): the content of a document a person last read.
type seenMarker interface {
	MarkSeen(ctx context.Context, who actor.Actor, id repo.RepoID, doc core.DocUID, content core.ContentOID) (written bool, err error)
}

// l2Refresher is implemented by a repository whose Today list can be caught up after a write (the daemon's
// RepoRuntime.RefreshL2).
type l2Refresher interface {
	RefreshL2(ctx context.Context) (jobID string, err error)
}

// markSeen records that the person calling has now read rec, so Today stops listing it as new until its content
// changes again. Only a person's own read counts: an agent, a device or a service reading the same document through
// MCP or a script writes nothing, and neither does a read of an older commit or another branch (that is not the
// document as it stands). Opening the same content again writes nothing. Failing to mark never fails the read: the
// document is shown and the failure is logged.
func markSeen(ctx context.Context, call *kit.Call, r kit.Repo, scope *gen.Scope, rec *store.SnapshotDocumentRecord) {
	p := call.Principal
	if p == nil || p.Kind != gen.PrincipalKindUser || p.SubjectID == "" || p.OrgID == "" {
		return
	}
	if scope.Kind == gen.ScopeKindCommit || scope.Kind == gen.ScopeKindBranch || rec.Content.IsZero() || rec.Status == store.FileTombstone {
		return
	}
	m, ok := kit.As[seenMarker](call.Runtime.Ledger())
	if !ok {
		return
	}
	who := actor.Actor{Org: actor.OrgID(p.OrgID), Subject: actor.SubjectID(p.SubjectID), Kind: actor.Human}
	written, err := m.MarkSeen(ctx, who, r.ID(), rec.Doc, rec.Content)
	if err != nil {
		call.Log.WarnContext(ctx, "docs: could not mark the document as read", "repo", r.ID().String(), "doc", rec.Doc.String(), "err", err)
		return
	}
	if !written {
		return
	}
	if h, ok := kit.As[l2Refresher](r); ok {
		if _, err := h.RefreshL2(ctx); err != nil {
			call.Log.WarnContext(ctx, "docs: Today not refreshed after a read", "repo", r.ID().String(), "err", err)
		}
	}
}
