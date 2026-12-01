// Package ledgerio serves ledger.export and ledger.import (Settings › Annotations, "Export ledger as JSON Lines" and
// "Import ledger…"): a person's judgments move to a new Mac and re-attach there (an-03). The daemon reads and writes
// the file itself (a frame is at most 1 MiB, a ledger can be larger); the format and the import rules are
// internal/ledgerio's.
package ledgerio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"plumb.app/backend/internal/core/actor"
	lio "plumb.app/backend/internal/ledgerio"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Host is what the runtime offers the two ops (the daemon implements it in daemon/ledgerio.go).
type Host interface {
	// ExportLedger writes every judgment of the ledger to the file at path (absolute), atomically; an existing
	// file is refused with lio.ErrFileExists unless overwrite.
	ExportLedger(ctx context.Context, path string, overwrite bool) (lio.ExportStats, error)
	// ImportLedger reads the export at path into the ledger as who, and brings the changed repositories' results
	// up to date. With dryRun nothing is written.
	ImportLedger(ctx context.Context, who actor.Actor, path string, dryRun bool) (lio.Result, error)
}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodLedgerExport, Handler: exportOp,
				Limits: kit.Limits{Default: 1, Max: 1},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodLedgerImport, Handler: importOp,
				Limits: kit.Limits{Default: 1, Max: 1},
			}
		},
	}
}

func host(call *kit.Call) (Host, error) {
	h, ok := kit.As[Host](call.Runtime)
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable",
			"This Plumb can't move judgments between Macs.", false, nil)
	}
	return h, nil
}

func exportOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.LedgerExportParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call)
	if err != nil {
		return nil, err
	}
	st, err := h.ExportLedger(ctx, p.Path, p.Overwrite)
	if err != nil {
		return nil, fileError(err, p.Path)
	}
	return &gen.LedgerExportResult{Path: p.Path, Bytes: st.Bytes, Rows: st.Rows, Repos: st.Repos}, nil
}

func importOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.LedgerImportParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	pr := call.Principal
	if pr == nil || pr.Kind != gen.PrincipalKindUser {
		return nil, fmt.Errorf("%w: only a person imports judgments", dispatch.ErrForbidden)
	}
	who := actor.Actor{Org: actor.OrgID(pr.OrgID), Subject: actor.SubjectID(pr.SubjectID), Kind: actor.Human}
	h, err := host(call)
	if err != nil {
		return nil, err
	}
	res, err := h.ImportLedger(ctx, who, p.Path, p.DryRun)
	if err != nil {
		return nil, fileError(err, p.Path)
	}
	out := &gen.LedgerImportResult{
		Imported: res.Imported, Unchanged: res.Unchanged, Waiting: res.Waiting,
		Conflicts: make([]gen.LedgerConflict, 0, len(res.Conflicts)), UnmatchedRepos: res.UnmatchedRepos,
	}
	if out.UnmatchedRepos == nil {
		out.UnmatchedRepos = []string{}
	}
	for _, c := range res.Conflicts {
		kept := gen.LedgerConflictKeptExisting
		if c.KeptImported {
			kept = gen.LedgerConflictKeptImported
		}
		out.Conflicts = append(out.Conflicts, gen.LedgerConflict{Kind: c.Kind, DocPath: c.DocPath, Kept: kept, Reason: c.Reason})
	}
	return out, nil
}

// fileError turns a file problem into a refusal the person can act on; anything else is an internal error.
func fileError(err error, path string) error {
	details := map[string]string{"path": path}
	switch {
	case errors.Is(err, lio.ErrFileExists):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.ledger.file_exists",
			"A file with that name already exists. Choose another name, or replace it.", false, details)
	case errors.Is(err, lio.ErrNotAnExport):
		return &gen.RPCError{
			Code:    int64(gen.ErrorCodeInvalidParams),
			Message: "That file isn't a Plumb ledger export, so nothing was imported.",
			Data: &gen.ErrorData{
				PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.ledger.not_an_export",
				Details: map[string]string{"path": path, "reason": strings.TrimPrefix(err.Error(), lio.ErrNotAnExport.Error()+": ")},
			},
		}
	case errors.Is(err, lio.ErrBadPath):
		return &gen.RPCError{
			Code:    int64(gen.ErrorCodeInvalidParams),
			Message: "Plumb can't use that location: choose a file in a folder that exists.",
			Data:    &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.ledger.bad_path", Details: details},
		}
	case errors.Is(err, os.ErrNotExist):
		return gen.NewApplicationError(gen.PlumbCodeNotFound, "error.ledger.file_missing",
			"That file doesn't exist any more. Choose the export again.", false, details)
	case errors.Is(err, os.ErrPermission):
		return gen.NewApplicationError(gen.PlumbCodeForbidden, "error.ledger.no_permission",
			"Plumb isn't allowed to use that file. Choose a location in your own folders.", false, details)
	}
	return err
}
