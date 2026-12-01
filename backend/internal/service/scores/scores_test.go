package scores_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/docs"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/links"
	"plumb.app/backend/internal/service/scores"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

const fixture = "entropy-small/telltale"

type harness struct {
	t      *testing.T
	env    *daemontest.Env
	cat    *kit.Catalogue
	user   gen.Principal
	snap   store.SnapshotKey
	docs   []store.SnapshotDocumentRecord
	scores *recindex.Scores
	graph  *recindex.Graph
	n      int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, fixture)
	var contribs []kit.Contribution
	for _, set := range [][]func() kit.Contribution{docs.Contributions(), links.Contributions(), scores.Contributions()} {
		for _, f := range set {
			contribs = append(contribs, f())
		}
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := server.LocalOwner("tester")
	h := &harness{t: t, env: env, cat: cat, user: user}
	db, id := env.Repo.IndexFile().DB(), env.Repo.ID().String()
	if h.scores, err = recindex.NewScores(db, id); err != nil {
		t.Fatal(err)
	}
	if h.graph, err = recindex.NewGraph(db, id); err != nil {
		t.Fatal(err)
	}
	rd := env.Repo.Readers()
	snaps, _, err := rd.Index.Snapshots(t.Context(), store.Page{}.Normalize())
	if err != nil {
		t.Fatal(err)
	}
	for i := range snaps {
		if snaps[i].Default {
			h.snap = snaps[i].Key
		}
	}
	h.docs, _, err = rd.Documents.SnapshotDocuments(t.Context(), h.snap, store.Page{}.Normalize())
	if err != nil || len(h.docs) < 4 {
		t.Fatalf("fixture has %d documents (err %v), the tests need 4", len(h.docs), err)
	}
	return h
}

func (h *harness) call(p *gen.Principal, method string, params map[string]any, out any) error {
	h.t.Helper()
	if _, ok := params["scope"]; !ok && method != gen.MethodDocumentsVerify {
		params["scope"] = map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "default"}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		h.t.Fatalf("%s result: %v", method, err)
	}
	return nil
}

func (h *harness) verify(p *gen.Principal, doc core.DocUID, commit string, deps []string) (gen.VerifyResult, error) {
	h.n++
	var res gen.VerifyResult
	err := h.call(p, gen.MethodDocumentsVerify, map[string]any{
		"doc_uid": doc.String(), "commit": commit, "dependency_ids": deps,
		"_meta": map[string]any{"idempotency_key": fmt.Sprintf("k-%d", h.n), "repo_id": h.env.Repo.ID().String()},
	}, &res)
	return res, err
}

func seq[T any](v ...T) iter.Seq[T] { return slices.Values(v) }

func (h *harness) get(doc core.DocUID) gen.DocumentDetail {
	h.t.Helper()
	var d gen.DocumentDetail
	if err := h.call(&h.user, gen.MethodDocumentsGet, map[string]any{"doc_uid": doc.String()}, &d); err != nil {
		h.t.Fatalf("documents.get: %v", err)
	}
	return d
}

// seedL2 stores one L2 pass: doc 0 is stale, doc 1 is superseded by doc 2 (a graph edge) and finally superseded,
// doc 3 is the source of truth.
func (h *harness) seedL2() {
	h.t.Helper()
	ctx := h.t.Context()
	d := func(i int) core.DocUID { return h.docs[i].Doc }
	stale := 12
	err := h.scores.Update(ctx, func(tx store.ScoreTx) error {
		if err := tx.BeginL2(h.snap, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), "ledger-1"); err != nil {
			return err
		}
		if err := tx.SetFreshness(h.snap, seq(store.FreshnessScore{
			Doc: d(0), AgeDays: 300, BaselineKind: store.BaselineLastChange, Freshness: &stale, Band: store.BandStale,
		})); err != nil {
			return err
		}
		if err := tx.SetAuthorityLabels(h.snap, seq(
			store.AuthorityLabel{Doc: d(1), Label: store.LabelSuperseded},
			store.AuthorityLabel{Doc: d(3), Label: store.LabelSourceOfTruth, Contested: true},
		)); err != nil {
			return err
		}
		return tx.SetLifecycleL2(h.snap, seq(store.LifecycleL2{Doc: d(1), Judged: "superseded", Final: store.FinalSuperseded, FinalBasis: "derived"}))
	})
	if err != nil {
		h.t.Fatal(err)
	}
	supersedes := engine.Edge{
		Src:  engine.Node{Kind: engine.NodeDoc, ID: d(2).String()},
		Type: engine.EdgeSupersedes,
		Dst:  engine.Node{Kind: engine.NodeDoc, ID: d(1).String()},
		Tier: engine.Structural, Confidence: 1,
	}
	edge := store.EdgeRecord{Edge: supersedes, Rule: "lifecycle.supersedes@1", Layer: engine.L2}
	if err := h.graph.Update(ctx, func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.snap, edge.Rule, engine.L2, seq(edge))
	}); err != nil {
		h.t.Fatal(err)
	}
}

func TestDetailAndRowsCarryTheStoredScores(t *testing.T) {
	h := newHarness(t)
	before := h.get(h.docs[0].Doc)
	if before.Clocks.Freshness.Band == gen.FreshnessBandStale {
		t.Fatalf("a document with no L2 pass is already stale: %+v", before.Clocks.Freshness)
	}
	h.seedL2()

	stale := h.get(h.docs[0].Doc)
	if stale.Clocks.Freshness.Band != gen.FreshnessBandStale {
		t.Fatalf("freshness band %q, want stale", stale.Clocks.Freshness.Band)
	}
	if err := stale.Validate(); err != nil {
		t.Fatalf("documents.get does not validate: %v", err)
	}

	old := h.get(h.docs[1].Doc)
	if old.Header.Authority.Label != gen.AuthorityLabelSuperseded || old.Header.Lifecycle.Lifecycle != gen.LifecycleSuperseded {
		t.Fatalf("authority %q, lifecycle %q; want superseded for both", old.Header.Authority.Label, old.Header.Lifecycle.Lifecycle)
	}
	if len(old.Banners) != 1 || old.Banners[0].Kind != gen.BannerKindSuperseded || old.Banners[0].Successor == nil ||
		old.Banners[0].Successor.DocUID != h.docs[2].Doc.String() {
		t.Fatalf("banners %+v, want one superseded banner naming document 2", old.Banners)
	}
	truth := h.get(h.docs[3].Doc)
	if truth.Header.Authority.Label != gen.AuthorityLabelSourceOfTruth || !truth.Header.Authority.Contested {
		t.Fatalf("authority %+v, want contested source_of_truth", truth.Header.Authority)
	}
	if untouched := h.get(h.docs[2].Doc); untouched.Header.Authority.Label == gen.AuthorityLabelSuperseded {
		t.Fatalf("an unlabelled document reads %q", untouched.Header.Authority.Label)
	}

	var list gen.DocumentsListResult
	if err := h.call(&h.user, gen.MethodDocumentsList, map[string]any{"limit": 200}, &list); err != nil {
		t.Fatal(err)
	}
	byDoc := map[string]gen.DocumentRow{}
	for _, r := range list.Items {
		byDoc[r.DocUID] = r
	}
	if r := byDoc[h.docs[0].Doc.String()]; r.Freshness != gen.FreshnessBandStale {
		t.Fatalf("row freshness %q, want stale", r.Freshness)
	}
	if r := byDoc[h.docs[1].Doc.String()]; r.Authority != gen.AuthorityLabelSuperseded {
		t.Fatalf("row authority %q, want superseded", r.Authority)
	}
}

func TestGraphConnectionsServeEveryEdgeKindAsAString(t *testing.T) {
	h := newHarness(t)
	h.seedL2()
	var res gen.ConnectionsResult
	if err := h.call(&h.user, gen.MethodDocumentsConnections, map[string]any{"doc_uid": h.docs[1].Doc.String(), "limit": 200, "direction": "both"}, &res); err != nil {
		t.Fatal(err)
	}
	var found *gen.Connection
	for i := range res.Edges {
		if res.Edges[i].Label == string(engine.EdgeSupersedes) {
			found = &res.Edges[i]
		}
	}
	if found == nil || found.Direction != gen.EdgeDirectionIn || found.Kind != gen.ConnectionKindSupersedes ||
		found.Doc == nil || found.Doc.DocUID != h.docs[2].Doc.String() {
		t.Fatalf("connections %+v, want an inbound supersedes edge from document 2", res.Edges)
	}
}

func TestVerifyLocksDependenciesAndShowsVerifiedWithNoChanges(t *testing.T) {
	h := newHarness(t)
	h.seedL2()
	doc := h.docs[0].Doc
	files, _, err := h.env.Repo.Readers().Index.SnapshotFiles(t.Context(), h.snap, store.Page{}.Normalize())
	if err != nil {
		t.Fatal(err)
	}
	var target store.SnapshotFile
	for i := range files {
		if files[i].Kind == store.FileSource && !files[i].Content.IsZero() {
			target = files[i]
			break
		}
	}
	if target.Path.IsZero() {
		t.Skip("the fixture has no code file to depend on")
	}
	refs := engine.Edge{
		Src:  engine.Node{Kind: engine.NodeDoc, ID: doc.String()},
		Type: engine.EdgeReferences,
		Dst:  engine.Node{Kind: engine.NodeFile, ID: target.Path.String()},
		Tier: engine.Direct, Confidence: 1,
	}
	edge := store.EdgeRecord{Edge: refs, Rule: "links@1", Layer: engine.L1}
	if err := h.graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.snap, edge.Rule, engine.L1, seq(edge))
	}); err != nil {
		t.Fatal(err)
	}

	var info gen.VerificationInfo
	if err := h.call(&h.user, gen.MethodDocumentsVerification, map[string]any{"doc_uid": doc.String()}, &info); err != nil {
		t.Fatal(err)
	}
	if info.Lockfile != nil || info.Validity.State == gen.ValidityStateVerifiedCurrent {
		t.Fatalf("an unverified document shows %+v", info)
	}
	// The file the document references is offered, checked. The proposal may also offer optional suggestions (a glob
	// of the same kind of files, tier structural): they must never be checked for the person.
	var dep string
	for _, d := range info.Proposal.Dependencies {
		switch {
		case d.Tier == gen.RelationshipTierDirect && d.Path == target.Path.String() && d.DefaultChecked:
			if dep != "" {
				t.Fatalf("proposal %+v offers the referenced file twice", info.Proposal.Dependencies)
			}
			dep = d.DependencyID
		case d.DefaultChecked:
			t.Fatalf("proposal %+v checks %s, which the document does not reference", info.Proposal.Dependencies, d.DependencyID)
		}
	}
	if dep == "" {
		t.Fatalf("proposal %+v, want the file the document references, checked", info.Proposal.Dependencies)
	}

	agent := gen.Principal{Kind: gen.PrincipalKindAgent, SubjectID: "agent-1"}
	if _, err := h.verify(&agent, doc, info.Proposal.HeadCommit, []string{dep}); !errors.Is(err, dispatch.ErrForbidden) {
		t.Fatalf("an agent verifying: %v, want forbidden", err)
	}
	if _, err := h.verify(&h.user, doc, info.Proposal.HeadCommit, []string{"file:not/offered.go"}); !errors.Is(err, gen.ErrInvalidParams) {
		t.Fatalf("an unoffered dependency: %v, want invalid_params", err)
	}
	if _, err := h.verify(&h.user, doc, "0000000000000000000000000000000000000000", []string{dep}); err == nil {
		t.Fatal("verifying against a commit that is not the head succeeded")
	}

	res, err := h.verify(&h.user, doc, info.Proposal.HeadCommit, []string{dep})
	if err != nil {
		t.Fatal(err)
	}
	if res.Validity.State != gen.ValidityStateVerifiedCurrent || len(res.Lockfile.Entries) != 1 || res.Lockfile.Commit != info.Proposal.HeadCommit {
		t.Fatalf("verify result %+v", res)
	}
	again, err := h.verify(&h.user, doc, info.Proposal.HeadCommit, []string{dep})
	if err != nil || again.JudgmentID != res.JudgmentID {
		t.Fatalf("verifying twice: judgment %q then %q, err %v; want the same one", res.JudgmentID, again.JudgmentID, err)
	}

	if err := h.call(&h.user, gen.MethodDocumentsVerification, map[string]any{"doc_uid": doc.String()}, &info); err != nil {
		t.Fatal(err)
	}
	if info.Lockfile == nil || info.Validity.State != gen.ValidityStateVerifiedCurrent || info.Validity.Diverged != 0 ||
		slices.ContainsFunc(info.Lockfile.Entries, func(e gen.LockEntry) bool { return e.Diverged }) {
		t.Fatalf("after verify: %+v", info)
	}
	if err := info.Validate(); err != nil {
		t.Fatalf("documents.verification does not validate: %v", err)
	}

	var diff gen.SectionDiff
	if err := h.call(&h.user, gen.MethodDocumentsSectionDiff, map[string]any{"doc_uid": doc.String(), "base": "verified"}, &diff); err != nil {
		t.Fatal(err)
	}
	if diff.Base != gen.DiffBaseVerified || diff.FellBack {
		t.Fatalf("diff base %q (fell back %v), want verified", diff.Base, diff.FellBack)
	}
	if len(diff.Sections) != 0 {
		t.Fatalf("a document just verified shows %d changed sections since verification", len(diff.Sections))
	}
}
