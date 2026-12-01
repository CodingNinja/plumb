package docs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// sourceOnlyBytes is the size above which a document is read as source only (markdown/text.SourceOnlyThreshold).
const sourceOnlyBytes = 2 << 20

// notComputedTabs are the tab counts only an engine can fill (decisions/mp-02-not-computed.md).
var notComputedTabs = []string{"findings", "lock", "claims", "claims_supported", "implementation"}

func getOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	rec, err := locate(ctx, r, &snap, p.DocUID, p.Path)
	if err != nil {
		return nil, err
	}
	d, err := buildDetail(ctx, call.Catalogue, r, &snap, &p.Scope, &rec)
	if err != nil {
		return nil, err
	}
	// Opening a document is reading it: the person's own read marks it seen (documents.detail's refreshes do not).
	markSeen(ctx, call, r, &p.Scope, &rec)
	return d, nil
}

// buildDetail assembles the documents.get result for the document rec of snap: the stored facts, then every
// registered kit.DetailEnricher in key order.
func buildDetail(ctx context.Context, cat *kit.Catalogue, r kit.Repo, snap *store.Snapshot, scope *gen.Scope, rec *store.SnapshotDocumentRecord) (*gen.DocumentDetail, error) {
	rd := newReader(r, snap)
	c, has, err := rd.content(ctx, rec)
	if err != nil {
		return nil, err
	}
	title, err := rd.title(ctx, rec, &c, has)
	if err != nil {
		return nil, err
	}
	chg, err := rd.lastChange(ctx, rec)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, snap)
	if err != nil {
		return nil, err
	}
	d := &gen.DocumentDetail{
		DocUID: rec.Doc.String(), Path: rec.Path.String(), Scope: *scope, ModeLimit: gen.ModeLimitFull, Meta: meta,
		Banners:   []gen.Banner{},
		Header:    header(title, &c),
		Clocks:    gen.DocumentClocks{Freshness: unknownFreshness(), Validity: unknownValidity()},
		TabCounts: gen.TabCounts{NotComputed: append([]string(nil), notComputedTabs...)},
	}
	d.Clocks.Age = gen.AgeClock{ChangedAt: chg.at, ChangedCommit: commitText(chg.commit)}
	if has {
		d.ContentOid = rec.Content.String()
		d.SizeBytes = int64(c.ByteSize)
		d.Empty = c.ByteSize == 0
		if c.ParseStatus == "source_only" || c.ByteSize > sourceOnlyBytes {
			d.ModeLimit = gen.ModeLimitSourceOnly
		}
	}
	if d.Provenance, d.Clocks.Age.CreatedAt, err = rd.provenance(ctx, rec); err != nil {
		return nil, err
	}
	d.ReadProblem = readProblem(rec, has, &c, chg.commit)
	d.Banners = banners(snap, rec)
	if d.TabCounts.Links, d.TabCounts.History, err = rd.tabCounts(ctx, cat, rec); err != nil {
		return nil, err
	}
	if cat != nil {
		for _, e := range kit.All[kit.DetailEnricher](cat) {
			if err := e.EnrichDetail(ctx, r, *snap, d); err != nil {
				return nil, fmt.Errorf("detail enricher %s: %w", e.Key().ID, err)
			}
		}
	}
	return d, nil
}

func commitText(oid core.ObjectID) string {
	if oid.IsZero() {
		return ""
	}
	return oid.String()
}

// header is the part of the header the content record gives; the engine-backed members are "unknown".
func header(title string, c *store.ContentRecord) gen.DocumentHeader {
	count, tags := frontmatter(c.Frontmatter)
	return gen.DocumentHeader{
		Title: title,
		Intent: gen.IntentInfo{
			Intent: gen.IntentUnknown, Family: gen.IntentFamilyUnknown, Basis: gen.BasisUnknown, Source: gen.IntentBasisUnknown,
		},
		Authority:        gen.AuthorityInfo{Label: gen.AuthorityLabelUnknown, Basis: gen.BasisUnknown, Why: []gen.EvidenceLine{}},
		Lifecycle:        gen.LifecycleInfo{Lifecycle: gen.LifecycleUnknown, Basis: gen.BasisUnknown},
		Words:            int64(c.WordCount),
		ReadingMinutes:   readingMinutes(c.WordCount),
		Tags:             tags,
		FrontmatterCount: count,
	}
}

func unknownFreshness() gen.FreshnessInfo {
	return gen.FreshnessInfo{
		Band: gen.FreshnessBandUnknown, Contributions: []gen.FreshnessContribution{}, Unscored: []gen.UnscoredSignal{},
		NotConsidered: []string{},
	}
}

func unknownValidity() gen.ValidityInfo {
	return gen.ValidityInfo{State: gen.ValidityStateUnknown, Basis: gen.BasisUnknown}
}

// provenance is who created the document and in which commit, and the creation time for the age clock (the oldest
// revision's origin; for an untracked file the moment it was first seen).
func (rd *reader) provenance(ctx context.Context, rec *store.SnapshotDocumentRecord) (gen.DocumentProvenance, time.Time, error) {
	p := gen.DocumentProvenance{
		InformedBy: []gen.DocRef{}, RecordsDecisions: []gen.DecisionRef{}, Supersedes: []gen.DocRef{},
	}
	doc, err := rd.r.Readers().Documents.Document(ctx, rec.Doc)
	if err != nil {
		return p, time.Time{}, err
	}
	created := doc.Created.UTC()
	if doc.Origin.IsZero() {
		if at, ok, err := rd.r.Readers().Documents.FirstSeen(ctx, rec.Path); err != nil {
			return p, time.Time{}, err
		} else if ok {
			created = at.UTC()
		}
	} else {
		p.CreatedCommit = doc.Origin.String()
	}
	p.CreatedAt = created
	by, err := rd.actor(ctx, doc.Origin)
	if err != nil {
		return p, time.Time{}, err
	}
	if by == nil && doc.CreatedByAgent.Valid() {
		by = &gen.ActorInfo{Kind: gen.ActorKindAgent, Name: doc.CreatedByAgent.String()}
	}
	p.CreatedBy = by
	return p, created, nil
}

// readProblem says why the document cannot be read as it is: deleted in an overlay, no content in the index, or a
// Git LFS pointer whose object is not here. The protocol has no banner for these (a banner is a status of the
// document, not a read failure), so they are read problems.
func readProblem(rec *store.SnapshotDocumentRecord, has bool, c *store.ContentRecord, last core.ObjectID) *gen.ReadProblem {
	switch {
	case rec.Status == store.FileTombstone:
		return &gen.ReadProblem{Kind: gen.ReadProblemKindDeleted, ShownFromCommit: commitText(last), MessageKey: "reader.problem.deleted"}
	case !has:
		return &gen.ReadProblem{Kind: gen.ReadProblemKindUnreadable, ShownFromCommit: commitText(last), MessageKey: "reader.problem.unreadable"}
	case c.IsLFSPointer:
		return &gen.ReadProblem{Kind: gen.ReadProblemKindBlobUnavailable, MessageKey: "reader.problem.blob_unavailable"}
	}
	return nil
}

// banners are the safety banners the stored facts decide: deleted in an overlay, and present only in a branch.
// Superseded, historical, working-notes and proposal banners come from engines (detail enrichers).
func banners(snap *store.Snapshot, rec *store.SnapshotDocumentRecord) []gen.Banner {
	out := []gen.Banner{}
	if rec.Status == store.FileTombstone {
		out = append(out, gen.Banner{Kind: gen.BannerKindDeleted})
	}
	if !snap.Default && snap.Key.Kind == store.SnapshotBranch && rec.Diverges == store.DivergeAdded {
		out = append(out, gen.Banner{Kind: gen.BannerKindOtherBranch, Branch: strings.TrimPrefix(snap.Key.Name, "refs/heads/")})
	}
	return out
}

// tabCounts counts the connections (every registered kit.ConnectionProvider, the same edges documents.connections
// pages) and the revisions of the document.
func (rd *reader) tabCounts(ctx context.Context, cat *kit.Catalogue, rec *store.SnapshotDocumentRecord) (links, history int64, err error) {
	if cat != nil {
		for _, p := range kit.All[kit.ConnectionProvider](cat) {
			for page := (store.Page{Limit: store.MaxLimit}); ; {
				es, next, err := p.Connections(ctx, rd.r, *rd.snap, rec.Doc, page)
				if err != nil {
					return 0, 0, fmt.Errorf("connection provider %s: %w", p.Key().ID, err)
				}
				links += int64(len(es))
				if next == "" {
					break
				}
				page.Cursor = next
			}
		}
	}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		revs, next, err := rd.r.Readers().Documents.Revisions(ctx, rec.Doc, page)
		if errors.Is(err, store.ErrNotFound) {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		history += int64(len(revs))
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return links, history, nil
}
