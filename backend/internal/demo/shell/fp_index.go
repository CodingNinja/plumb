package shell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// The command-line index commands (fp-c5; the real handlers are fp-52b, fp-52d and fp-51c). The demo has no index
// file, so these answer believable numbers worked out from the world: the same repository always gives the same answer.

const (
	dumpDefaultPage = 200
	dumpMaxPage     = 1000
	// demoBytesPerDoc stands in for the size on disk of what Plumb saved for one document.
	demoBytesPerDoc = 24 << 10
)

// IndexStats implements gen.ShellHandlers.
func (h *handlers) IndexStats(_ context.Context, _ *gen.Principal, p *gen.IndexStatsParams) (*gen.IndexStatsResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	var claims, findings int64
	for i := range a.w.Claims {
		if a.w.Claims[i].RepoID == r.ID {
			claims++
		}
	}
	for i := range a.w.Findings {
		if a.w.Findings[i].RepoID == r.ID {
			findings++
		}
	}
	sum := sha256.Sum256([]byte("ledger\x00" + r.ID))
	return &gen.IndexStatsResult{
		Snapshots: 1, Documents: int64(r.DocCount), Claims: claims, Findings: findings,
		SizeBytes: int64(r.DocCount+1) * demoBytesPerDoc, SchemaVersion: 1,
		LastReconciledAt: r.LastSnapshot.UTC(), AsOf: a.w.Manifest.AsOf.UTC().Truncate(24 * time.Hour),
		LedgerHash: hex.EncodeToString(sum[:8]), Meta: a.meta(r.ID),
	}, nil
}

// IndexDump implements gen.ShellHandlers: one row per document, claim and finding, by table then key, paged by the
// decimal position of the next row.
func (h *handlers) IndexDump(_ context.Context, _ *gen.Principal, p *gen.IndexDumpParams) (*gen.IndexDumpResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	if p.Limit < 0 || p.Limit > dumpMaxPage {
		return nil, invalidParams("limit out of range")
	}
	start, n := 0, int(p.Limit)
	if n == 0 {
		n = dumpDefaultPage
	}
	if p.Cursor != "" {
		i, perr := strconv.Atoi(p.Cursor)
		if perr != nil || i < 0 {
			return nil, invalidParams("cursor is not one this server issued")
		}
		start = i
	}
	var all []gen.IndexDumpRow
	add := func(table, key string, v any) {
		if p.Table != "" && p.Table != table {
			return
		}
		b, _ := json.Marshal(v)
		all = append(all, gen.IndexDumpRow{Table: table, Key: key, Json: string(b)})
	}
	for i := range a.w.Docs {
		if d := &a.w.Docs[i]; d.RepoID == r.ID {
			add("documents", d.Path, map[string]any{"path": d.Path, "title": d.Title, "words": d.Words})
		}
	}
	for i := range a.w.Claims {
		if c := &a.w.Claims[i]; c.RepoID == r.ID {
			add("claims", fmt.Sprintf("%s:%d", c.DocID, c.Line), map[string]any{"subject": c.Subject, "predicate": c.Predicate, "object": c.Object})
		}
	}
	for i := range a.w.Findings {
		if f := &a.w.Findings[i]; f.RepoID == r.ID {
			add("findings", f.Fingerprint, map[string]any{"rule": f.Rule, "severity": f.Severity})
		}
	}
	slices.SortStableFunc(all, func(x, y gen.IndexDumpRow) int {
		if x.Table != y.Table {
			return cmpString(x.Table, y.Table)
		}
		return cmpString(x.Key, y.Key)
	})
	out := &gen.IndexDumpResult{Rows: []gen.IndexDumpRow{}, Meta: a.meta(r.ID)}
	if start < len(all) {
		end := min(start+n, len(all))
		out.Rows = all[start:end]
		if end < len(all) {
			out.NextCursor = strconv.Itoa(end)
		}
	}
	return out, nil
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// IndexPrioritise implements gen.ShellHandlers: the demo's queue is always empty, so the file goes first.
func (h *handlers) IndexPrioritise(_ context.Context, _ *gen.Principal, p *gen.IndexPrioritiseParams) (*gen.IndexPrioritiseResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.readable(p.RepoID); err != nil {
		return nil, err
	}
	return &gen.IndexPrioritiseResult{Position: 1}, nil
}
