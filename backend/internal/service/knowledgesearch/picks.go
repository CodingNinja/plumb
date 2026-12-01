package knowledgesearch

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	reccache "plumb.app/backend/internal/store/records/cache"
)

// pickHalfLife is how fast a pick fades: its weight halves every two weeks (frecency, as Alfred's knowledge).
const pickHalfLife = 14 * 24 * time.Hour

var pickStores sync.Map // *infra.DB -> store.SearchPicks

// picksOf is the daemon's pick store: the cache database of the runtime's data directory, when it has one.
func picksOf(rt kit.Runtime) store.SearchPicks {
	if p, ok := kit.As[store.SearchPicks](rt); ok {
		return p
	}
	f, ok := kit.As[interface{ Files() *files.Files }](rt)
	if !ok || f.Files() == nil || f.Files().Cache() == nil {
		return nil
	}
	db := f.Files().Cache()
	if v, ok := pickStores.Load(db); ok {
		return v.(store.SearchPicks)
	}
	p, err := reccache.NewPicks(db)
	if err != nil {
		return nil
	}
	v, _ := pickStores.LoadOrStore(db, store.SearchPicks(p))
	return v.(store.SearchPicks)
}

// picksFor returns the frecency of each item picked for query in the repository: count halved per pickHalfLife of
// age. A pick store that is missing or fails means no boost; the search still answers.
func picksFor(ctx context.Context, call *kit.Call, repoID, query string) map[string]float64 {
	ps := picksOf(call.Runtime)
	if ps == nil {
		return nil
	}
	rows, err := ps.Picks(ctx, repoID, query)
	if err != nil {
		call.Log.WarnContext(ctx, "knowledge.search: picks unreadable", "err", err)
		return nil
	}
	now := call.Runtime.Clock().Now()
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		age := max(0, now.Sub(r.LastAt))
		out[r.ItemID] = float64(r.Count) * math.Exp2(-float64(age)/float64(pickHalfLife))
	}
	return out
}

func recordPickOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeRecordPickParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if store.PickQuery(p.Query) == "" {
		return nil, fmt.Errorf("%w: query needs at least one character", gen.ErrInvalidParams)
	}
	t, err := knowledge.Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	ps := picksOf(call.Runtime)
	if ps == nil {
		return &gen.KnowledgeRecordPickResult{Recorded: false}, nil
	}
	err = ps.RecordPick(ctx, store.SearchPick{
		RepoID: t.Repo.ID().String(), Query: p.Query, ItemID: p.ID, Kind: string(p.Kind), LastAt: call.Runtime.Clock().Now(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.KnowledgeRecordPickResult{Recorded: true}, nil
}
