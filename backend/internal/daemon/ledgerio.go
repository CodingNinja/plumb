package daemon

import (
	"context"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	lio "plumb.app/backend/internal/ledgerio"
	svcledgerio "plumb.app/backend/internal/service/ledgerio"
)

// generatedBy names this daemon in a ledger export's header.
const generatedBy = "plumbd"

var _ svcledgerio.Host = (*Daemon)(nil)

// ExportLedger implements the ledger.export host: every judgment of the ledger, written atomically to path.
func (d *Daemon) ExportLedger(ctx context.Context, path string, overwrite bool) (lio.ExportStats, error) {
	return lio.ExportFile(ctx, path, overwrite, d.ledger, generatedBy, d.clk.Now())
}

// ImportLedger implements the ledger.import host. A judgment about a document this Mac's index does not hold (yet)
// is still imported and counted waiting: the reattach engine attaches it through its anchors on the next L2 pass,
// which the import queues for every repository it changed.
func (d *Daemon) ImportLedger(ctx context.Context, who actor.Actor, path string, dryRun bool) (lio.Result, error) {
	res, err := lio.ImportFile(ctx, path, d.ledger, who, lio.Options{DryRun: dryRun, Known: func(repoID, docID string) bool {
		return d.docKnown(ctx, repoID, docID)
	}})
	if err != nil || dryRun {
		return res, err
	}
	for _, id := range res.Changed {
		rid, perr := ids.Parse(id)
		if perr != nil {
			continue
		}
		if rt := d.Runtime(rid); rt != nil {
			if _, rerr := rt.RefreshL2(ctx); rerr != nil {
				d.log.WarnContext(ctx, "daemon: L2 refresh after a ledger import not queued", "repo", id, "err", rerr)
			}
		}
	}
	return res, nil
}

// docKnown reports whether the repository's index holds the document, directly or through an alias.
func (d *Daemon) docKnown(ctx context.Context, repoID, docID string) bool {
	rid, err := ids.Parse(repoID)
	if err != nil {
		return false
	}
	uid, err := core.ParseDocUID(docID)
	if err != nil {
		return false
	}
	rt := d.Runtime(rid)
	if rt == nil {
		return false
	}
	docs := rt.Readers().Documents
	if docs == nil {
		return false
	}
	if canon, err := d.ledger.Resolve(ctx, rid, uid); err == nil {
		uid = canon
	}
	_, err = docs.Document(ctx, uid)
	return err == nil
}
