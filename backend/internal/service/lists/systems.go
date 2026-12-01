package lists

import (
	"context"
	"errors"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/rules"
	"plumb.app/backend/internal/store"
)

func systemsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SystemsListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	sr, err := subsystemReader(r)
	if err != nil {
		return nil, err
	}
	recs, next, err := sr.Subsystems(ctx, snap.Key, page)
	if err != nil {
		return nil, err
	}
	rows := make([]gen.SystemRow, len(recs))
	t := snapshotTable(ctx, call, r, &snap)
	counts := decisionCounts(ctx, call, r, snap.Key)
	off := rules.ChecksOff(ctx, call.Runtime)
	for i := range recs {
		rows[i] = systemRow(&recs[i])
		rows[i].DecisionCount = int64(counts[recs[i].Key])
		if t == nil {
			continue
		}
		f, err := t.factsOf(ctx, sr, &recs[i])
		if err != nil {
			return nil, err
		}
		addFacts(&rows[i], f, off)
		addSummary(ctx, t, &recs[i], &rows[i], f)
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.SystemsListResult{Systems: rows, NextCursor: call.Next(next), Meta: meta}, nil
}

// snapshotTable is the snapshot table of the facts, nil when the repository has none to read (the rows are then
// served without facts) or reading it failed (logged; the list stays usable).
func snapshotTable(ctx context.Context, call *kit.Call, r kit.Repo, snap *store.Snapshot) *snapTable {
	t, err := systemFactsCache.tableOf(ctx, call, r, snap)
	if err != nil {
		if !errors.Is(err, errNoIndexFile) && call.Log != nil {
			call.Log.WarnContext(ctx, "lists: system facts", "err", err)
		}
		return nil
	}
	return t
}

// addFacts sets the list's facts of a row.
// off is checks.off: findings of a check the user turned off are not counted.
func addFacts(row *gen.SystemRow, f *systemFacts, off []string) {
	row.Documents = int64(len(f.members))
	row.Freshness = f.band
	row.OpenFindings = int64(f.openCount(off))
	row.Changed7d = int64(f.changed7d)
	row.SourceOfTruthState = f.sot.state()
	if f.sot != nil {
		row.SourceOfTruthDocUID = f.sot.doc.Doc.String()
		row.SourceOfTruthPath = f.sot.doc.Path.String()
		row.Competing = int64(len(f.sot.competing))
	}
}

func systemRow(s *store.SubsystemRecord) gen.SystemRow {
	return gen.SystemRow{
		Key: s.Key, Title: s.Title, TitleBasis: s.TitleBasis, Kind: s.Kind, Status: s.Status, Coverage: s.Coverage,
		RootPaths: append([]string{}, s.RootPaths...), SourceFiles: int64(s.SourceFiles), SourceLines: int64(s.SourceLines),
		ParentKey: s.ParentKey, CanonicalDocUID: s.CanonicalDoc,
		DerivationRule: s.Derivation.Rule, DerivationReasons: append([]string{}, s.Derivation.Reasons...),
	}
}

// addSummary sets the one-line summary of a row: the first sentence of its source-of-truth document's opening
// paragraph, the same paragraph systems.get quotes. It stays empty when the system has no source of truth or the
// document has no paragraph, or the shared rule isn't sure the paragraph describes the system (systems.get says
// why in summary_note).
func addSummary(ctx context.Context, t *snapTable, rec *store.SubsystemRecord, row *gen.SystemRow, f *systemFacts) {
	if f.sot == nil || t.readers == nil {
		return
	}
	c, err := t.readers.Contents.Content(ctx, f.sot.doc.Content)
	if err != nil {
		return
	}
	if ok, _ := decideSummary(sureSystemOf(rec), sureDocOf(f.sot.doc), c.FirstParagraph); !ok {
		return
	}
	if s := firstSentence(c.FirstParagraph); s != "" {
		row.Summary, row.SummaryDocUID = s, docUID(f.sot.doc)
	}
}
