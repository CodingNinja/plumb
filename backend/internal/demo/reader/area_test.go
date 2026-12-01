package reader

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

var ctx = context.Background()

// newArea builds a reader area on a host over the committed world, with the demo timer off.
func newArea(t testing.TB) (*Area, *world.World) {
	t.Helper()
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	return a, h.World()
}

func readerSet(w *world.World) []*world.Doc {
	var out []*world.Doc
	for i := range w.Docs {
		if w.Docs[i].ReaderSet {
			out = append(out, &w.Docs[i])
		}
	}
	return out
}

type validator interface{ Validate() error }

func must(t testing.TB, what string, v validator, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if err := v.Validate(); err != nil {
		t.Fatalf("%s: result does not validate: %v", what, err)
	}
}

func TestEveryOpOnEveryReaderDoc(t *testing.T) {
	a, w := newArea(t)
	for _, d := range readerSet(w) {
		sc := scopeOf(d)
		det, err := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID})
		must(t, d.Path+" get", det, err)
		if d.SourceOnly {
			if det.ModeLimit != gen.ModeLimitSourceOnly {
				t.Errorf("%s: mode_limit %s", d.Path, det.ModeLimit)
			}
			if _, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID}); err == nil {
				t.Errorf("%s: render of a source-only document should fail", d.Path)
			}
		} else {
			cursor := ""
			for {
				pg, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID, Cursor: cursor})
				must(t, d.Path+" render", pg, err)
				if cursor = pg.NextCursor; cursor == "" {
					break
				}
			}
		}
		cursor := ""
		for {
			pg, err := a.DocumentsSource(ctx, nil, &gen.DocumentsSourceParams{Scope: sc, DocUID: d.ID, Cursor: cursor})
			must(t, d.Path+" source", pg, err)
			if cursor = pg.NextCursor; cursor == "" {
				break
			}
		}
		ov, err := a.DocumentsOverlays(ctx, nil, &gen.DocumentsOverlaysParams{Scope: sc, DocUID: d.ID})
		must(t, d.Path+" overlays", ov, err)
		for _, base := range []gen.DiffBase{gen.DiffBaseVerified, gen.DiffBasePreviousCommit} {
			sd, err := a.DocumentsSectionDiff(ctx, nil, &gen.DocumentsSectionDiffParams{Scope: sc, DocUID: d.ID, Base: base})
			must(t, d.Path+" sectionDiff "+string(base), sd, err)
		}
		for _, dir := range []gen.ConnectionDirection{gen.ConnectionDirectionIn, gen.ConnectionDirectionOut, gen.ConnectionDirectionBoth} {
			cn, err := a.DocumentsConnections(ctx, nil, &gen.DocumentsConnectionsParams{Scope: sc, DocUID: d.ID, Direction: dir})
			must(t, d.Path+" connections "+string(dir), cn, err)
		}
		hi, err := a.DocumentsHistory(ctx, nil, &gen.DocumentsHistoryParams{Scope: sc, DocUID: d.ID})
		must(t, d.Path+" history", hi, err)
		vf, err := a.DocumentsVerification(ctx, nil, &gen.DocumentsVerificationParams{Scope: sc, DocUID: d.ID})
		must(t, d.Path+" verification", vf, err)
		im, err := a.DocumentsImplementation(ctx, nil, &gen.DocumentsImplementationParams{Scope: sc, DocUID: d.ID})
		must(t, d.Path+" implementation", im, err)
	}
	for i := range w.Claims {
		c := &w.Claims[i]
		d, _ := w.Doc(c.DocID)
		if !d.ReaderSet {
			continue
		}
		cd, err := a.ClaimsGet(ctx, nil, &gen.ClaimsGetParams{ClaimID: c.ID})
		must(t, "claim "+c.ID, cd, err)
	}
}

func docAt(t testing.TB, w *world.World, path string) *world.Doc {
	t.Helper()
	d, ok := w.DocByPath("r_9776797959db", path)
	if !ok {
		t.Fatalf("no document %s", path)
	}
	return d
}

func TestPagingCoversEveryBlockOnce(t *testing.T) {
	a, w := newArea(t)
	for _, tc := range []struct {
		path  string
		limit int64
		pages int // at least
	}{{"demo/LONG_DOC.md", 0, 2}, {"demo/LONG_DOC.md", 97, 8}, {"demo/READER_ELEMENTS.md", 5, 4}, {"README.md", 0, 1}} {
		d := docAt(t, w, tc.path)
		tree, err := a.treeOf(d)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]int{}
		pages, cursor := 0, ""
		for {
			pg, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: scopeOf(d), DocUID: d.ID, Cursor: cursor, Limit: tc.limit})
			must(t, tc.path, pg, err)
			pages++
			if b, _ := json.Marshal(pg); len(b) > pageBytes {
				t.Errorf("%s page %d is %d bytes, over %d", tc.path, pages, len(b), pageBytes)
			}
			if (cursor == "") != (len(pg.Anchors) > 0 || pg.Frontmatter != nil || len(tree.tree.Anchors) == 0) {
				t.Errorf("%s: anchors and frontmatter belong on the first page only", tc.path)
			}
			if pg.TotalBlocks != int64(len(tree.tree.Blocks)) {
				t.Errorf("%s: total_blocks %d, want %d", tc.path, pg.TotalBlocks, len(tree.tree.Blocks))
			}
			for _, b := range pg.Blocks {
				seen[b.ID]++
			}
			if cursor = pg.NextCursor; cursor == "" {
				break
			}
		}
		if pages < tc.pages {
			t.Errorf("%s with limit %d took %d pages, want at least %d", tc.path, tc.limit, pages, tc.pages)
		}
		for _, b := range tree.tree.Blocks {
			if seen[b.ID] != 1 {
				t.Errorf("%s: block %s (%s) served %d times", tc.path, b.ID, b.Kind, seen[b.ID])
			}
		}
		if len(seen) != len(tree.tree.Blocks) {
			t.Errorf("%s: %d distinct blocks served, tree has %d", tc.path, len(seen), len(tree.tree.Blocks))
		}
	}
	long := docAt(t, w, "demo/LONG_DOC.md")
	tree, _ := a.treeOf(long)
	if len(tree.tree.Blocks) <= 400 {
		t.Errorf("LONG_DOC has %d blocks: it must need several default pages", len(tree.tree.Blocks))
	}
}

func TestRenderErrors(t *testing.T) {
	a, w := newArea(t)
	d := docAt(t, w, "README.md")
	for name, p := range map[string]*gen.DocumentsRenderParams{
		"stale content oid": {Scope: scopeOf(d), DocUID: d.ID, ContentOid: "0000"},
		"bad cursor":        {Scope: scopeOf(d), DocUID: d.ID, Cursor: "x"},
		"limit too big":     {Scope: scopeOf(d), DocUID: d.ID, Limit: 5000},
		"unknown doc":       {Scope: scopeOf(d), DocUID: "d_nope"},
	} {
		if _, err := a.DocumentsRender(ctx, nil, p); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: scopeOf(d), DocUID: "d_nope"}); err == nil || !isCode(err, gen.PlumbCodeNotFound) {
		t.Errorf("unknown doc: %v", err)
	}
	// a document the demo keeps no text for
	other := docAt(t, w, "LEDGER_DESIGN.md")
	if _, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: scopeOf(other), DocUID: other.ID}); err == nil || !isCode(err, gen.PlumbCodeBlobUnavailable) {
		t.Errorf("render of a doc without text: %v", err)
	}
}

func isCode(err error, code gen.PlumbCode) bool {
	var e *gen.RPCError
	return errors.As(err, &e) && e.Data != nil && e.Data.PlumbCode == code
}

func TestOverlaysReferenceExistingBlocks(t *testing.T) {
	a, w := newArea(t)
	total := 0
	for _, d := range readerSet(w) {
		if d.SourceOnly || d.Empty {
			continue
		}
		dt, err := a.treeOf(d)
		if err != nil {
			t.Fatal(err)
		}
		ids := map[string]gen.SourceRange{}
		walkBlocks(dt.tree.Blocks, func(b *gen.RenderBlock) { ids[b.ID] = b.Range })
		ov, err := a.DocumentsOverlays(ctx, nil, &gen.DocumentsOverlaysParams{Scope: scopeOf(d), DocUID: d.ID})
		must(t, d.Path, ov, err)
		for _, o := range ov.Overlays {
			r, ok := ids[o.BlockID]
			if !ok {
				t.Errorf("%s: overlay %s names block %s, which does not exist", d.Path, o.OverlayKind, o.BlockID)
				continue
			}
			if o.Range.StartOffset < r.StartOffset || o.Range.EndOffset > r.EndOffset {
				t.Errorf("%s: overlay %s range %d..%d is outside its block %d..%d", d.Path, o.OverlayKind, o.Range.StartOffset, o.Range.EndOffset, r.StartOffset, r.EndOffset)
			}
		}
		total += len(ov.Overlays)
	}
	if total == 0 {
		t.Error("no overlays at all")
	}
	// claims of src/trim/README.md pin to paragraph blocks
	d := docAt(t, w, "src/trim/README.md")
	ov, _ := a.DocumentsOverlays(ctx, nil, &gen.DocumentsOverlaysParams{Scope: scopeOf(d), DocUID: d.ID})
	claims := 0
	for _, o := range ov.Overlays {
		if o.OverlayKind == gen.OverlayKindClaim {
			claims++
		}
	}
	if claims != len(a.claimsOf(d.ID)) {
		t.Errorf("%d claim overlays, world has %d claims", claims, len(a.claimsOf(d.ID)))
	}
}

func TestVerifyAndUndo(t *testing.T) {
	a, w := newArea(t)
	d := docAt(t, w, "src/trim/README.md")
	sc := scopeOf(d)
	before, _ := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID})
	vf, err := a.DocumentsVerification(ctx, nil, &gen.DocumentsVerificationParams{Scope: sc, DocUID: d.ID})
	must(t, "verification", vf, err)
	var ids []string
	for _, dep := range vf.Proposal.Dependencies {
		if dep.DefaultChecked {
			ids = append(ids, dep.DependencyID)
		}
	}
	if len(ids) == 0 {
		t.Fatal("the Verify sheet offers no default dependency")
	}
	cursor := a.h.Bus().Cursor(gen.TopicDocumentsDetail)
	res, err := a.DocumentsVerify(ctx, nil, &gen.DocumentsVerifyParams{DocUID: d.ID, Commit: vf.Proposal.HeadCommit, DependencyIds: ids, Note: "checked", Meta: gen.WriteMeta{IdempotencyKey: "k1"}})
	must(t, "verify", res, err)
	if res.Validity.State != gen.ValidityStateVerifiedCurrent || len(res.Lockfile.Entries) != len(ids) {
		t.Fatalf("verify: %+v", res.Validity)
	}
	if got := waitEvents(a, cursor, 2); got != 2 {
		t.Errorf("verify published %d events, want document.updated.v1 and document.overlays_changed.v1", got)
	}
	after, _ := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID})
	if after.Clocks.Validity.State != gen.ValidityStateVerifiedCurrent || after.Clocks.Freshness.Band != gen.FreshnessBandFresh || after.TabCounts.Lock != int64(len(ids)) {
		t.Errorf("after verify: %+v %+v", after.Clocks.Validity.State, after.Clocks.Freshness.Band)
	}
	if after.TabCounts.ClaimsSupported != after.TabCounts.Claims-countStatus(a, d, gen.ClaimStatusAiUnchecked)-countStatus(a, d, gen.ClaimStatusRefuted) {
		t.Errorf("verify left pins: %d of %d supported", after.TabCounts.ClaimsSupported, after.TabCounts.Claims)
	}
	if before.TabCounts.ClaimsSupported >= after.TabCounts.ClaimsSupported {
		t.Errorf("verify did not reset pins: %d -> %d supported", before.TabCounts.ClaimsSupported, after.TabCounts.ClaimsSupported)
	}
	// changes since verified is empty right after Verify
	sd, _ := a.DocumentsSectionDiff(ctx, nil, &gen.DocumentsSectionDiffParams{Scope: sc, DocUID: d.ID, Base: gen.DiffBaseVerified})
	if len(sd.Sections) != 0 || sd.BaseCommit != vf.Proposal.HeadCommit || sd.FellBack {
		t.Errorf("section diff after verify: %+v", sd)
	}
	// the world's verified-at-head state flips to drifted when a locked file changes
	var locked string
	for _, e := range res.Lockfile.Entries {
		if e.Path != "" {
			locked = e.Path
		}
	}
	if locked == "" {
		t.Fatal("no locked file")
	}
	ch, err := a.changeFile(&gen.DemoChangeFileParams{RepoID: d.RepoID, Path: locked})
	must(t, "changeFile", ch, err)
	if !slices.Contains(ch.Affected, d.ID) {
		t.Errorf("changeFile affected %v, want %s", ch.Affected, d.ID)
	}
	drifted, _ := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID})
	if drifted.Clocks.Validity.State != gen.ValidityStateDrifted || drifted.Clocks.Validity.Diverged == 0 {
		t.Errorf("after changeFile: %+v", drifted.Clocks.Validity)
	}
	// undo restores the unverified document
	if _, err := a.h.Judgments().Undo(res.JudgmentID); err != nil {
		t.Fatal(err)
	}
	undone, _ := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID})
	if undone.Clocks.Validity.State != before.Clocks.Validity.State || undone.TabCounts.ClaimsSupported != before.TabCounts.ClaimsSupported {
		t.Errorf("undo: %+v, want %+v", undone.Clocks.Validity, before.Clocks.Validity)
	}
	if _, err := a.DocumentsVerify(ctx, nil, &gen.DocumentsVerifyParams{DocUID: d.ID, Commit: "deadbeef", DependencyIds: []string{}, Meta: gen.WriteMeta{IdempotencyKey: "k2"}}); !isCode(err, gen.PlumbCodeConflict) {
		t.Errorf("verify against a stale commit: %v", err)
	}
	if _, err := a.DocumentsVerify(ctx, nil, &gen.DocumentsVerifyParams{DocUID: d.ID, Commit: vf.Proposal.HeadCommit, DependencyIds: []string{"dep_nope"}, Meta: gen.WriteMeta{IdempotencyKey: "k3"}}); err == nil {
		t.Error("verify with an unknown dependency")
	}
}

// waitEvents is how many events the bus got since cursor, waiting up to two seconds for want of them: a write's
// events follow its result after eventLag.
func waitEvents(a *Area, since string, want int) int {
	from, _ := strconv.Atoi(since)
	for range 200 {
		got, _ := strconv.Atoi(a.h.Bus().Cursor(gen.TopicDocumentsDetail))
		if got-from >= want {
			time.Sleep(2 * eventLag) // anything more than expected would be here by now
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	got, _ := strconv.Atoi(a.h.Bus().Cursor(gen.TopicDocumentsDetail))
	return got - from
}

func countStatus(a *Area, d *world.Doc, st gen.ClaimStatus) int64 {
	n := int64(0)
	for _, c := range a.claimsOf(d.ID) {
		if a.claimStatus(c) == st {
			n++
		}
	}
	return n
}

func TestRecordRefutationAndUndo(t *testing.T) {
	a, w := newArea(t)
	d := docAt(t, w, "src/trim/README.md")
	var claim *world.Claim
	for _, c := range a.claimsOf(d.ID) {
		if c.Status == world.ClaimUnsupport {
			claim = c
			break
		}
	}
	if claim == nil {
		t.Fatal("no unsupported claim")
	}
	cd, err := a.ClaimsGet(ctx, nil, &gen.ClaimsGetParams{ClaimID: claim.ID})
	must(t, "claims.get", cd, err)
	if cd.RefutationPrefill.Subject != claim.Subject || cd.Refutation != nil {
		t.Fatalf("prefill %+v refutation %+v", cd.RefutationPrefill, cd.Refutation)
	}
	cursor := a.h.Bus().Cursor(gen.TopicDocumentsDetail)
	res, err := a.RefutationsRecord(ctx, nil, &gen.RefutationsRecordParams{RepoID: d.RepoID, Subject: claim.Subject, Predicate: claim.Predicate, Object: claim.Object, Reason: "wrong", CorrectStatement: "right", ClaimID: claim.ID, Meta: gen.WriteMeta{IdempotencyKey: "r1"}})
	must(t, "refutations.record", res, err)
	if got := waitEvents(a, cursor, 1); got != 1 {
		t.Errorf("record published %d events, want document.overlays_changed.v1", got)
	}
	cd, _ = a.ClaimsGet(ctx, nil, &gen.ClaimsGetParams{ClaimID: claim.ID})
	if cd.Status != gen.ClaimStatusRefuted || cd.Refutation == nil || cd.Refutation.Reason != "wrong" || cd.Refutation.CorrectStatement != "right" {
		t.Errorf("claim after record: %+v", cd.Status)
	}
	ov, _ := a.DocumentsOverlays(ctx, nil, &gen.DocumentsOverlaysParams{Scope: scopeOf(d), DocUID: d.ID})
	found := false
	for _, o := range ov.Overlays {
		if o.ClaimID == claim.ID && o.ClaimStatus == gen.ClaimStatusRefuted {
			found = true
		}
	}
	if !found {
		t.Error("the claim's pin is not refuted")
	}
	if _, err := a.RefutationsRecord(ctx, nil, &gen.RefutationsRecordParams{RepoID: d.RepoID, Subject: claim.Subject, Predicate: claim.Predicate, Object: claim.Object, Reason: "again", ClaimID: claim.ID, Meta: gen.WriteMeta{IdempotencyKey: "r2"}}); !isCode(err, gen.PlumbCodeConflict) {
		t.Errorf("refuting twice: %v", err)
	}
	if _, err := a.h.Judgments().Undo(res.JudgmentID); err != nil {
		t.Fatal(err)
	}
	cd, _ = a.ClaimsGet(ctx, nil, &gen.ClaimsGetParams{ClaimID: claim.ID})
	if cd.Status != gen.ClaimStatusUnsupported || cd.Refutation != nil {
		t.Errorf("claim after undo: %s", cd.Status)
	}
	// a claim the world already shows refuted
	ref := docAt(t, w, "reports/CAPTURE_SUMMARY.md")
	for _, c := range a.claimsOf(ref.ID) {
		if c.Status == world.ClaimRefuted {
			cd, err := a.ClaimsGet(ctx, nil, &gen.ClaimsGetParams{ClaimID: c.ID})
			must(t, "refuted claim", cd, err)
			if cd.Status != gen.ClaimStatusRefuted || cd.Refutation == nil || cd.Refutation.Reason == "" {
				t.Errorf("world-refuted claim: %+v", cd.Refutation)
			}
		}
	}
}

func TestLostRepositoryAnswersRepoMissing(t *testing.T) {
	a, w := newArea(t)
	var d *world.Doc
	for i := range w.Docs {
		if r, _ := w.Repo(w.Docs[i].RepoID); r.Access == world.AccessLost {
			d = &w.Docs[i]
			break
		}
	}
	if d == nil {
		t.Fatal("no document of a repository that lost access")
	}
	sc := scopeOf(d)
	det, err := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID})
	must(t, "get on a lost repository", det, err)
	if !det.Meta.Stale {
		t.Error("results of a repository that lost access must be stale")
	}
	if _, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID}); !isCode(err, gen.PlumbCodeRepoMissing) {
		t.Errorf("render: %v", err)
	}
	if _, err := a.DocumentsVerify(ctx, nil, &gen.DocumentsVerifyParams{DocUID: d.ID, Commit: "x", DependencyIds: []string{}, Meta: gen.WriteMeta{IdempotencyKey: "m1"}}); !isCode(err, gen.PlumbCodeRepoMissing) {
		t.Errorf("verify: %v", err)
	}
	if _, err := a.CodePeek(ctx, nil, &gen.CodePeekParams{Scope: sc, Path: "x.c"}); !isCode(err, gen.PlumbCodeRepoMissing) {
		t.Errorf("code.peek: %v", err)
	}
}

func TestDocumentStates(t *testing.T) {
	a, w := newArea(t)
	get := func(path string) *gen.DocumentDetail {
		d := docAt(t, w, path)
		det, err := a.DocumentsGet(ctx, nil, &gen.DocumentsGetParams{Scope: scopeOf(d), Path: path})
		must(t, path, det, err)
		return det
	}
	if det := get("docs/vendor-evaluation.md"); det.ReadProblem == nil || det.ReadProblem.Kind != gen.ReadProblemKindUnreadable || det.ReadProblem.ShownFromCommit == "" {
		t.Errorf("unreadable doc: %+v", det.ReadProblem)
	}
	if det := get("docs/reference/api.md"); det.ModeLimit != gen.ModeLimitSourceOnly || det.SizeBytes <= 2<<20 {
		t.Errorf("over 2 MB doc: %s %d", det.ModeLimit, det.SizeBytes)
	}
	if det := get("demo/EMPTY.md"); !det.Empty || det.SizeBytes != 0 {
		t.Errorf("empty doc: %+v", det.Empty)
	}
	if det := get("docs/architecture.md"); len(det.Banners) != 1 || det.Banners[0].Kind != gen.BannerKindSuperseded || det.Banners[0].Successor == nil {
		t.Errorf("superseded banner: %+v", det.Banners)
	}
	if det := get("docs/can/rates.md"); det.Clocks.Validity.State != gen.ValidityStateEvidenceBroken || det.Clocks.Validity.Diverged != 1 {
		t.Errorf("evidence broken doc: %+v", det.Clocks.Validity)
	}
	d := docAt(t, w, "docs/vendor-evaluation.md")
	if _, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: scopeOf(d), DocUID: d.ID}); err != nil {
		t.Errorf("the unreadable doc is shown from the last indexed commit: %v", err)
	}
}

func TestCodePeek(t *testing.T) {
	a, w := newArea(t)
	d := docAt(t, w, "TRIM_CONTROL.md")
	sc := scopeOf(d)
	pk, err := a.CodePeek(ctx, nil, &gen.CodePeekParams{Scope: sc, Path: "Sources/EngineTrim/TrimGovernor.swift"})
	must(t, "peek", pk, err)
	if len(pk.Lines.Lines) == 0 || pk.Lines.Language != "swift" {
		t.Errorf("peek lines %+v", pk.Lines)
	}
	pk, err = a.CodePeek(ctx, nil, &gen.CodePeekParams{Scope: sc, Symbol: "kRateHz"})
	must(t, "symbol peek", pk, err)
	if pk.Path != "src/trim/trim_rate.h" {
		t.Errorf("symbol peek found %s", pk.Path)
	}
	if _, err := a.CodePeek(ctx, nil, &gen.CodePeekParams{Scope: sc, Path: "src/gateway/engine_gateway.cpp"}); !isCode(err, gen.PlumbCodeBlobUnavailable) {
		t.Errorf("peek of a file the demo has no text for: %v", err)
	}
	if _, err := a.CodePeek(ctx, nil, &gen.CodePeekParams{Scope: sc}); err == nil {
		t.Error("peek without a path or a symbol")
	}
}

func TestAgentEditChangesContent(t *testing.T) {
	a, w := newArea(t)
	d := docAt(t, w, "docs/telemetry-pipeline.md")
	sc := scopeOf(d)
	pg, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID})
	must(t, "render", pg, err)
	a.Step(ctx, 2) // an agent edits the document
	if _, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID, ContentOid: pg.ContentOid}); !isCode(err, gen.PlumbCodeStaleSnapshot) {
		t.Errorf("render of the old content oid: %v", err)
	}
	pg2, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID})
	must(t, "render", pg2, err)
	if pg2.ContentOid == pg.ContentOid || pg2.TotalBlocks != pg.TotalBlocks+1 {
		t.Errorf("content %s -> %s, blocks %d -> %d", pg.ContentOid, pg2.ContentOid, pg.TotalBlocks, pg2.TotalBlocks)
	}
	sd, _ := a.DocumentsSectionDiff(ctx, nil, &gen.DocumentsSectionDiffParams{Scope: sc, DocUID: d.ID, Base: gen.DiffBasePreviousCommit})
	if sd.BaseCommit == "" || len(sd.Sections) == 0 {
		t.Errorf("section diff against the previous commit: %+v", sd)
	}
}

func TestTimerDriftsAVerifiedDocument(t *testing.T) {
	a, w := newArea(t)
	a.Step(ctx, 5)
	drifted := 0
	for i := range w.Docs {
		if a.validity(&w.Docs[i]).State == gen.ValidityStateDrifted {
			drifted++
		}
	}
	if drifted == 0 {
		t.Error("the timer drifted no document")
	}
}

func init() { PrimeForSynctest() }
