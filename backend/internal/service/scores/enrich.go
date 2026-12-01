package scores

import (
	"context"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// intentFamily groups the intent taxonomy for the header (§4.5.9); an intent not listed is "other".
var intentFamily = map[gen.Intent]gen.IntentFamily{
	gen.IntentReadme: gen.IntentFamilyReference, gen.IntentArchitecture: gen.IntentFamilyReference,
	gen.IntentSpecification: gen.IntentFamilyReference, gen.IntentAPIReference: gen.IntentFamilyReference,
	gen.IntentGeneratedReference: gen.IntentFamilyReference, gen.IntentTestDocs: gen.IntentFamilyReference,
	gen.IntentPolicy: gen.IntentFamilyReference, gen.IntentGuideSetup: gen.IntentFamilyGuide,
	gen.IntentDecision: gen.IntentFamilyDecision, gen.IntentDesignProposal: gen.IntentFamilyExploration,
	gen.IntentInvestigation: gen.IntentFamilyExploration, gen.IntentResearch: gen.IntentFamilyExploration,
	gen.IntentPlan: gen.IntentFamilyPlan, gen.IntentTodo: gen.IntentFamilyPlan,
	gen.IntentSessionNotes: gen.IntentFamilyRecord, gen.IntentChangelog: gen.IntentFamilyRecord,
	gen.IntentMeetingNotes: gen.IntentFamilyRecord, gen.IntentAgentInstructions: gen.IntentFamilyAgent,
}

// intentBasis is how an intent source is known: frontmatter is stated, path and structure are inferred, an AI
// label is a hypothesis and a user's choice is a judgment.
var intentBasis = map[gen.IntentBasis]gen.Basis{
	gen.IntentBasisFrontmatter: gen.BasisObserved, gen.IntentBasisPath: gen.BasisInferred,
	gen.IntentBasisStructure: gen.BasisInferred, gen.IntentBasisAiHypothesis: gen.BasisHypothesis,
	gen.IntentBasisUser: gen.BasisJudged,
}

// unclassified is the lifecycle basis of a row no derive step has classified yet (decisions/m4-09-unclassified-rows).
const unclassified = "unclassified"

// intentOf builds the header's intent from the document's L1 classification; a row no engine has classified yet
// stays unknown.
func intentOf(rec *store.SnapshotDocumentRecord) (gen.IntentInfo, bool) {
	in := gen.Intent(rec.Intent)
	if rec.LifecycleBaseBasis == unclassified || !in.Known() || in == gen.IntentUnknown {
		return gen.IntentInfo{}, false
	}
	fam, ok := intentFamily[in]
	if !ok {
		fam = gen.IntentFamilyOther
	}
	src := gen.IntentBasis(rec.IntentBasis)
	if !src.Known() {
		src = gen.IntentBasisUnknown
	}
	basis, ok := intentBasis[src]
	if !ok {
		basis = gen.BasisUnknown
	}
	return gen.IntentInfo{Intent: in, Family: fam, Basis: basis, Source: src, Confidence: min(1, max(0, rec.IntentConfidence))}, true
}

// bannerOf is the reader banner a label gives (§10.7): superseded, historical, working notes and proposal documents
// say so before the text.
var bannerOf = map[store.AuthorityLabelKind]gen.BannerKind{
	store.LabelSuperseded: gen.BannerKindSuperseded, store.LabelHistorical: gen.BannerKindHistorical,
	store.LabelWorkingNotes: gen.BannerKindWorkingNotes, store.LabelProposal: gen.BannerKindProposal,
}

// reads is what an enricher needs to read one snapshot: the score table, the label reader and the graph.
type reads struct {
	r     kit.Repo
	snap  *store.Snapshot
	table *table
	label labelReader
	graph store.GraphReader
}

// readsOf opens the reads of snap, or ok false when no L2 pass has run on it.
func readsOf(ctx context.Context, c *cache, r kit.Repo, snap *store.Snapshot) (*reads, bool, error) {
	t, ok, err := c.tableOf(ctx, r, snap)
	if err != nil || !ok {
		return nil, false, err
	}
	rd := &reads{r: r, snap: snap, table: t}
	if ss, ok := scoreStoreOf(r); ok {
		rd.label, _ = kit.As[labelReader](ss)
	}
	rd.graph, _ = graphStoreOf(r)
	return rd, true, nil
}

// authorityOf reads the document's authority label; ok is false when the topics engine has not labelled it.
func (rd *reads) authorityOf(ctx context.Context, doc core.DocUID) (store.AuthorityLabel, bool, error) {
	if rd.label == nil {
		return store.AuthorityLabel{}, false, nil
	}
	return rd.label.AuthorityLabelOf(ctx, rd.snap.Key, doc)
}

// detailEnricher fills the engine-backed members of documents.get.
type detailEnricher struct {
	kit.Provider
	c   *cache
	cat *kit.Catalogue
}

func newDetailEnricher(c *cache) *detailEnricher {
	e := &detailEnricher{c: c}
	e.Provider = kit.Provider{Pack: kit.CorePack, Version: version, Kind: kit.KindDetailEnricher, ID: "core/scores"}
	return e
}

// Bind keeps the catalogue, whose runtime gives the ledger.
func (e *detailEnricher) Bind(c *kit.Catalogue) { e.cat = c }

// EnrichDetail fills intent from the classification, and, when an L2 pass has run, freshness, validity, authority,
// lifecycle and the label banner from the stored rows.
func (e *detailEnricher) EnrichDetail(ctx context.Context, r kit.Repo, snap store.Snapshot, d *gen.DocumentDetail) error { //nolint:gocritic // hugeParam: the kit.DetailEnricher signature
	uid, err := core.ParseDocUID(d.DocUID)
	if err != nil {
		return fmt.Errorf("document uid %q: %w", d.DocUID, err)
	}
	path, err := core.ParseRepoPath(d.Path)
	if err != nil {
		return fmt.Errorf("document path %q: %w", d.Path, err)
	}
	rec, err := r.Readers().Documents.DocumentAt(ctx, snap.Key, path)
	if err != nil {
		return err
	}
	if in, ok := intentOf(&rec); ok {
		d.Header.Intent = in
	}
	rd, ok, err := readsOf(ctx, e.c, r, &snap)
	if err != nil || !ok {
		return err
	}
	if row := rd.table.rows[uid]; row != nil {
		ex := parseExplanation(row.Explanation)
		d.Clocks.Freshness = freshnessOf(row, ex.Freshness)
		d.Clocks.Validity = validityOf(row, ex.Validity)
		if v := ex.Validity; v != nil && v.Verification != nil {
			d.Clocks.Validity.Verified = e.stampOf(ctx, v.Verification.ID, v.Verification.Commit, v.Verification.AtMs)
		}
		d.Header.Authority.Why = whyOf(ex.Authority)
	}
	if err := e.labels(ctx, rd, uid, d); err != nil {
		return err
	}
	return nil
}

// labels fills the authority label, the final lifecycle and the label banner.
func (e *detailEnricher) labels(ctx context.Context, rd *reads, uid core.DocUID, d *gen.DocumentDetail) error {
	l, ok, err := rd.authorityOf(ctx, uid)
	if err != nil {
		return err
	}
	if ok {
		d.Header.Authority.Label, d.Header.Authority.Contested = gen.AuthorityLabel(l.Label), l.Contested
		d.Header.Authority.Basis = gen.BasisInferred
		if kind, has := bannerOf[l.Label]; has {
			b := gen.Banner{Kind: kind}
			if kind == gen.BannerKindSuperseded {
				if b.Successor, err = rd.successor(ctx, uid); err != nil {
					return err
				}
			}
			d.Banners = append(d.Banners, b)
		}
	}
	if rd.label == nil {
		return nil
	}
	fin, ok, err := rd.label.LifecycleL2(ctx, rd.snap.Key, uid)
	if err != nil || !ok {
		return err
	}
	d.Header.Lifecycle.Lifecycle, d.Header.Lifecycle.Basis = gen.Lifecycle(fin.Final), gen.BasisInferred
	if fin.FinalBasis == "override" {
		d.Header.Lifecycle.Basis = gen.BasisJudged
	}
	return nil
}

// successor is the document that supersedes uid in the graph, if one does.
func (rd *reads) successor(ctx context.Context, uid core.DocUID) (*gen.DocRef, error) {
	if rd.graph == nil {
		return nil, nil //nolint:nilnil // no graph, no successor
	}
	edges, _, err := rd.graph.Edges(ctx, rd.snap.Key, store.EdgeFilter{
		Dst: &engine.Node{Kind: engine.NodeDoc, ID: uid.String()}, Types: []engine.EdgeType{engine.EdgeSupersedes},
	}, store.Page{Limit: 1})
	if err != nil || len(edges) == 0 || edges[0].Edge.Src.Kind != engine.NodeDoc {
		return nil, err
	}
	succ, err := core.ParseDocUID(edges[0].Edge.Src.ID)
	if err != nil {
		return nil, nil //nolint:nilnil // an edge from a node that is not a document uid names no successor
	}
	ref, err := docRef(ctx, rd.r, succ, rd.snap)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil //nolint:nilnil // the successor is not in this snapshot
	}
	return &ref, err
}

// stampOf is the stamp of the verification the seal rests on: its commit and time are in the explanation, and who
// made it is in the ledger. An unreadable ledger gives "unknown" rather than losing the stamp.
func (e *detailEnricher) stampOf(ctx context.Context, id, commit string, atMs int64) *gen.VerificationStamp {
	by := gen.ActorInfo{Kind: gen.ActorKindHuman, Name: "unknown"}
	if js, ok := e.judgments(); ok {
		if jid, err := ids.Parse(id); err == nil {
			if j, err := js.Judgment(ctx, jid); err == nil && j.Actor.Subject != "" {
				by.Name = string(j.Actor.Subject)
			}
		}
	}
	return &gen.VerificationStamp{Commit: commit, VerifiedAt: time.UnixMilli(atMs).UTC(), By: by}
}

func (e *detailEnricher) judgments() (store.JudgmentStore, bool) {
	if e.cat == nil {
		return nil, false
	}
	return kit.As[store.JudgmentStore](e.cat.Runtime().Ledger())
}

// rowEnricher fills the engine-backed columns of documents.list rows.
type rowEnricher struct {
	kit.Provider
	c *cache
}

func newRowEnricher(c *cache) *rowEnricher {
	e := &rowEnricher{c: c}
	e.Provider = kit.Provider{Pack: kit.CorePack, Version: version, Kind: kit.KindRowEnricher, ID: "core/scores"}
	return e
}

// EnrichRows fills intent, authority label, freshness band and validity state of rows from the stored columns.
func (e *rowEnricher) EnrichRows(ctx context.Context, r kit.Repo, snap store.Snapshot, rows []gen.DocumentRow) error { //nolint:gocritic // hugeParam: the kit.RowEnricher signature
	rd, ok, err := readsOf(ctx, e.c, r, &snap)
	if err != nil || !ok {
		return err
	}
	for i := range rows {
		row := &rows[i]
		uid, err := core.ParseDocUID(row.DocUID)
		if err != nil {
			return fmt.Errorf("document uid %q: %w", row.DocUID, err)
		}
		if path, err := core.ParseRepoPath(row.Path); err == nil {
			rec, err := r.Readers().Documents.DocumentAt(ctx, snap.Key, path)
			switch {
			case errors.Is(err, store.ErrNotFound):
			case err != nil:
				return err
			default:
				if in, ok := intentOf(&rec); ok {
					row.Intent = in.Intent
				}
			}
		}
		if s := rd.table.rows[uid]; s != nil {
			row.Freshness, row.Validity = gen.FreshnessBand(s.Band), gen.ValidityState(s.Validity)
		}
		l, ok, err := rd.authorityOf(ctx, uid)
		if err != nil {
			return err
		}
		if ok {
			row.Authority = gen.AuthorityLabel(l.Label)
		}
	}
	return nil
}
