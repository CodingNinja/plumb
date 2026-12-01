package findings

import (
	"context"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// PathFindings is what the open findings about one file add up to.
type PathFindings struct {
	Open  int
	Worst gen.Severity
}

// OpenByPath counts the open findings (the ones the Findings list shows by default: confirmed or suspected, after
// the ledger's judgments, suppressions and checks.off) of the repository's default snapshot by their subject's path.
// Session receipts use it for "documents the agent read while they had open findings" (as-02). It reads the
// snapshot's findings once; callers keep the result for the length of one request.
func OpenByPath(ctx context.Context, rt kit.Runtime, r kit.Repo) (map[string]PathFindings, error) {
	fr, err := findingReader(r)
	if err != nil {
		return nil, err
	}
	snap, err := defaultSnapshot(ctx, r)
	if err != nil {
		return nil, err
	}
	v, err := loadView(ctx, rt, r, fr, snap.Key)
	if err != nil {
		return nil, err
	}
	out := map[string]PathFindings{}
	err = eachFinding(ctx, fr, snap.Key, store.FindingFilter{}, func(rec *store.FindingRecord) error {
		p := rec.Subject.Path
		if p == "" || !open(v.effectiveOf(rec).State) {
			return nil
		}
		pf := out[p]
		pf.Open++
		if s := severity(rec.Severity); pf.Worst == "" || engine.Severity(s).Compare(engine.Severity(pf.Worst)) > 0 {
			pf.Worst = s
		}
		out[p] = pf
		return nil
	})
	return out, err
}
