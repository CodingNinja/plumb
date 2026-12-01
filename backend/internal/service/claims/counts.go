package claims

import (
	"context"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// tabCounts is the kit.DetailEnricher of the claim and implementation tab counts of documents.get. A count stays
// in the not-computed form until an engine has produced what it counts.
type tabCounts struct{ kit.Provider }

// EnrichDetail implements kit.DetailEnricher.
func (tabCounts) EnrichDetail(ctx context.Context, r kit.Repo, snap store.Snapshot, d *gen.DocumentDetail) error { //nolint:gocritic // hugeParam: kit.DetailEnricher passes the snapshot by value.
	uid, err := core.ParseDocUID(d.DocUID)
	if err != nil {
		return nil //nolint:nilerr // a detail without a document uid has nothing to count
	}
	content, err := core.ParseContentOID(d.ContentOid)
	if err != nil {
		return nil //nolint:nilerr // no content: an empty or unreadable document
	}
	done := func(names ...string) {
		d.TabCounts.NotComputed = slices.DeleteFunc(d.TabCounts.NotComputed, func(n string) bool { return slices.Contains(names, n) })
	}
	cr, err := claimReader(r)
	if err != nil {
		return err
	}
	recs, err := claimsOf(ctx, cr, content, uid)
	if err != nil {
		return err
	}
	// A document with no claim row is "not computed" rather than 0: the store cannot tell a document the claims
	// engine found nothing in from one it has not reached yet.
	if len(recs) > 0 {
		d.TabCounts.Claims = int64(len(recs))
		done("claims")
		st, err := loadStates(ctx, cr, snap.Key, uid)
		if err != nil {
			return err
		}
		if st.computed {
			var n int64
			for i := range recs {
				if s, _ := st.statusOf(&recs[i]); s == gen.ClaimStatusSupported {
					n++
				}
			}
			d.TabCounts.ClaimsSupported = n
			done("claims_supported")
		}
	}
	rec := store.SnapshotDocumentRecord{Doc: uid, Path: mustPath(d.Path), Content: content}
	if rec.Path.IsZero() {
		return nil
	}
	items, known, err := implementationOf(ctx, r, &snap, &rec, "", false)
	if err != nil {
		return err
	}
	if known {
		d.TabCounts.Implementation = int64(len(items))
		done("implementation")
	}
	return nil
}

func mustPath(s string) core.RepoPath {
	p, err := core.ParseRepoPath(s)
	if err != nil {
		return core.RepoPath{}
	}
	return p
}

// systemsCounter is the kit.SummaryCounter of the sidebar's Systems, Decisions and Ideas counts. A store with no
// rows in the snapshot has either never been derived or has nothing to show; both keep the not-computed form.
type systemsCounter struct{ kit.Provider }

// CountSummary implements kit.SummaryCounter.
func (systemsCounter) CountSummary(ctx context.Context, r kit.Repo, snap store.Snapshot, s *gen.ReposSummary) error { //nolint:gocritic // hugeParam: kit.SummaryCounter passes the snapshot by value.
	set := func(n int64, into *int64, name string) {
		if n == 0 {
			return
		}
		*into = n
		s.Counts.NotComputed = slices.DeleteFunc(s.Counts.NotComputed, func(x string) bool { return x == name })
	}
	sr, err := subsystemReader(r)
	if err != nil {
		return err
	}
	subs, err := allPages(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return sr.Subsystems(ctx, snap.Key, p)
	})
	if err != nil {
		return err
	}
	var systems int64
	for i := range subs {
		if subs[i].Status != store.SubsystemRemoved {
			systems++
		}
	}
	set(systems, &s.Counts.Systems, "systems")
	dr, err := decisionReader(r)
	if err != nil {
		return err
	}
	decs, err := allPages(func(p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
		return dr.Visible(ctx, snap.Key, store.DecisionFilter{}, p)
	})
	if err != nil {
		return err
	}
	set(int64(len(decs)), &s.Counts.Decisions, "decisions")
	ideas, err := allPages(func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
		return dr.Ideas(ctx, snap.Key, store.IdeaFilter{}, p)
	})
	if err != nil {
		return err
	}
	set(int64(len(ideas)), &s.Counts.Ideas, "ideas")
	return nil
}

// CountRow implements kit.SummaryCounter: the repository rows carry none of these counts.
func (systemsCounter) CountRow(context.Context, kit.Repo, *gen.RepoRow) error { return nil }
