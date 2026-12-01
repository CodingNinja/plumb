package lists

import (
	"context"
	"sync"

	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/rules"
	"plumb.app/backend/internal/store"
)

// UnderstandCounts are the numbers knowledge.understand reads back for documents and findings: the facts the Systems
// list already shows, read from the same snapshot table (decisions/pp-09-readback.md).
type UnderstandCounts struct {
	Documents    int
	Stale        int
	OpenFindings int
	// Scored is false before the first scoring pass: stale and findings are then not known, not zero.
	Scored bool
}

var repoCounts struct {
	sync.Mutex
	list []repoCountsEntry
}

type repoCountsEntry struct {
	t *snapTable
	c UnderstandCounts
}

// CountsOf returns the counts of one system (rec set) or of the whole repository (rec nil) in snap. ok is false when
// the repository has no facts to read (the caller then says nothing about them).
func CountsOf(ctx context.Context, call *kit.Call, r kit.Repo, snap *store.Snapshot, rec *store.SubsystemRecord) (c UnderstandCounts, ok bool) {
	t := snapshotTable(ctx, call, r, snap)
	if t == nil {
		return c, false
	}
	c.Scored = t.scored
	off := rules.ChecksOff(ctx, call.Runtime)
	if rec == nil {
		c = t.repoWide()
		c.OpenFindings = openCount(t.findingPtrs(), off) // the table is cached; the checks.off switch is applied per request
		return c, true
	}
	sr, err := subsystemReader(r)
	if err != nil {
		return c, false
	}
	f, err := t.factsOf(ctx, sr, rec)
	if err != nil {
		return c, false
	}
	c.Documents, c.OpenFindings = len(f.members), f.openCount(off)
	for _, d := range f.members {
		if s := t.scores[d.Doc.String()]; s != nil && s.Band == store.BandStale {
			c.Stale++
		}
	}
	return c, true
}

// findingPtrs are the table's open findings as pointers.
func (t *snapTable) findingPtrs() []*store.FindingRecord {
	out := make([]*store.FindingRecord, len(t.findings))
	for i := range t.findings {
		out[i] = &t.findings[i]
	}
	return out
}

// repoWide counts the whole snapshot once per table (the tables are kept per snapshot generation and scoring run).
func (t *snapTable) repoWide() UnderstandCounts {
	repoCounts.Lock()
	defer repoCounts.Unlock()
	for _, e := range repoCounts.list {
		if e.t == t {
			return e.c
		}
	}
	c := UnderstandCounts{Documents: len(t.docs), Scored: t.scored}
	for _, s := range t.scores {
		if s.Band == store.BandStale {
			c.Stale++
		}
	}
	repoCounts.list = append(repoCounts.list, repoCountsEntry{t, c})
	if len(repoCounts.list) > factsCached*2 {
		repoCounts.list = repoCounts.list[len(repoCounts.list)-factsCached*2:]
	}
	return c
}
