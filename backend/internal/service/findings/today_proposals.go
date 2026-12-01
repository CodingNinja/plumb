package findings

import (
	"cmp"
	"context"
	"time"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/proposals"
)

func init() { RegisterTodaySource("fp-43c-proposals", proposalEntries) }

// proposalKeyPrefix starts the item key of a proposal card ("proposal:<id>"), the key a mark on it is filed under.
const proposalKeyPrefix = "proposal:"

// proposalEntries is Today's proposal cards: one for each change an agent has suggested that still waits for a
// person, in every repository. The card says what is suggested and which document it is about.
func proposalEntries(ctx context.Context, rt kit.Runtime, id repo.RepoID) ([]entry, error) {
	items, err := proposals.PendingItems(ctx, rt, id.String())
	if err != nil || len(items) == 0 {
		return nil, err
	}
	r, err := rt.Repo(ctx, id.String())
	if err != nil {
		return nil, err
	}
	led, err := ledgerSnapshot(ctx, rt, id)
	if err != nil {
		return nil, err
	}
	marks := newestMarks(led.Human())
	now := rt.Clock().Now().UTC()
	name := cmp.Or(r.Record().DisplayName, id.String())
	var out []entry
	for i := range items {
		it := &items[i]
		key := proposalKeyPrefix + it.ID
		ti := gen.TodayItem{
			ItemID: makeID(id.String(), key), Kind: gen.TodayItemKindProposal, RepoID: id.String(), RepoName: name,
			Title: cmp.Or(it.Title, "A suggested change"), Severity: severity(""), CreatedAt: time.UnixMilli(it.CreatedAt).UTC(),
			Unread: true, Label: "Suggested", Evidence: []gen.EvidenceLine{}, Peeks: []gen.PeekExcerpt{},
			QuickActions: []gen.TodayAction{gen.TodayActionDone, gen.TodayActionSnooze},
		}
		if it.TargetPath != "" {
			ti.Subject = &gen.DocRef{DocUID: cmp.Or(it.TargetDoc, it.TargetPath), Path: it.TargetPath}
		}
		mark := marks[key]
		section, markedAt := sectionOf(&mark, now, "")
		out = append(out, entry{item: ti, priority: 0.6, section: section, chip: chipOf(ti.Kind), markedAt: markedAt})
	}
	return out, nil
}
