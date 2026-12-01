package findings

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/agents"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func init() { RegisterTodaySource("fp-45a-session-receipts", receiptEntries) }

// receiptEntries is Today's session receipts: one card for each agent session that has ended in the last 14
// days and changed documents. A session still going has none until it ends. A card the person has marked
// reviewed (today.ack) does not come back; a snoozed one waits under later.
func receiptEntries(ctx context.Context, rt kit.Runtime, id repo.RepoID) ([]entry, error) {
	all, err := agents.Receipts(ctx, rt, id.String())
	if err != nil || len(all) == 0 {
		return nil, err
	}
	now := rt.Clock().Now().UTC()
	var due []*gen.AgentSessionReceipt
	for i := range all {
		rc := &all[i]
		ended, finished := agents.Finished(rc)
		created, updated, deleted := changedDocs(rc)
		if !finished || now.Sub(ended) > receiptWindow || len(created)+len(updated)+len(deleted) == 0 {
			continue
		}
		due = append(due, rc)
	}
	if len(due) == 0 {
		return nil, nil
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
	docs, err := todayDocs(ctx, r)
	if err != nil {
		return nil, err
	}
	name := cmp.Or(r.Record().DisplayName, id.String())
	var out []entry
	for _, rc := range due {
		item := receiptItem(rc, id.String(), name, docs)
		mark := marks[receiptKeyPrefix+rc.SessionID]
		section, markedAt := sectionOf(&mark, now, "")
		if section == gen.TodaySectionResolved {
			continue // reviewed or done: it does not come back
		}
		out = append(out, entry{item: item, priority: 0.5, section: section, chip: chipOf(item.Kind), markedAt: markedAt})
	}
	return out, nil
}

// todayDocs is the stable id and Today item of each document that has one, by path. A repository that is not
// indexed yet has none.
func todayDocs(ctx context.Context, r kit.Repo) (map[string]receiptDoc, error) {
	out := map[string]receiptDoc{}
	snap, err := defaultSnapshot(ctx, r)
	if errors.Is(err, store.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	fr, err := findingReader(r)
	if err != nil {
		return nil, err
	}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		items, next, err := fr.AttentionItems(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		for i := range items {
			if items[i].Kind == attention.KindSession {
				continue
			}
			var p payload
			_ = json.Unmarshal([]byte(items[i].Payload), &p)
			if p.Path == "" {
				continue
			}
			if _, seen := out[p.Path]; !seen {
				out[p.Path] = receiptDoc{uid: cmp.Or(p.DocID, p.Doc), itemKey: items[i].ItemKey}
			}
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}
