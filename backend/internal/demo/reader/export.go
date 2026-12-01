package reader

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// Documents the export and the tests name: the one an agent edits on the timer, and the first one that drifts.
const (
	TelltaleDoc = "docs/telemetry-pipeline.md" // document.content_changed.v1 on the timer
	DriftDoc    = "LEDGER_DESIGN.md"           // document.updated.v1 with validity drifted, at the fifth timer step
	VerifyDoc   = "TRIM_CONTROL.md"            // Verify, then a change of a file it locked
	RefuteDoc   = "src/trim/README.md"         // Record as refuted
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// preview is a throwaway area on its own host: ExportSpec reads page cursors and dependency ids from it.
func preview(w *world.World) (*Area, error) {
	a := New()
	if _, err := host.New(&host.Config{World: w}, a); err != nil {
		return nil, err
	}
	return a, nil
}

// ExportSpec declares what the reader exports to fixtures-demo/responses/reader and fixtures-demo/events/reader
// (decisions/m6a-03-export-format.md): the answers of every reader call the fixture-backed reader needs, and the
// documents.detail event scripts. Swift's FixtureReaderBackend replays them.
func ExportSpec(w *world.World) (*host.ExportSpec, error) {
	ctx := context.Background()
	a, err := preview(w)
	if err != nil {
		return nil, err
	}
	spec := &host.ExportSpec{Area: AreaName}
	add := func(method string, params any, name string) {
		spec.Calls = append(spec.Calls, host.Call{Method: method, Params: params, Name: name})
	}
	var lost *world.Doc
	for i := range w.Docs {
		d := &w.Docs[i]
		if r, _ := w.Repo(d.RepoID); r != nil && r.Access == world.AccessLost && lost == nil {
			lost = d
		}
		if !d.ReaderSet {
			continue
		}
		sc, n := scopeOf(d), slug(d.Path)
		add(gen.MethodDocumentsGet, &gen.DocumentsGetParams{Scope: sc, DocUID: d.ID}, n)
		if !d.SourceOnly {
			cursor, page := "", 0
			for {
				pg, err := a.DocumentsRender(ctx, nil, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID, Cursor: cursor})
				if err != nil {
					return nil, err
				}
				add(gen.MethodDocumentsRender, &gen.DocumentsRenderParams{Scope: sc, DocUID: d.ID, Cursor: cursor}, pageName(n, page))
				if cursor = pg.NextCursor; cursor == "" {
					break
				}
				page++
			}
		}
		cursor, page := "", 0
		for {
			pg, err := a.DocumentsSource(ctx, nil, &gen.DocumentsSourceParams{Scope: sc, DocUID: d.ID, Cursor: cursor})
			if err != nil {
				return nil, err
			}
			add(gen.MethodDocumentsSource, &gen.DocumentsSourceParams{Scope: sc, DocUID: d.ID, Cursor: cursor}, pageName(n, page))
			if cursor = pg.NextCursor; cursor == "" {
				break
			}
			page++
		}
		add(gen.MethodDocumentsOverlays, &gen.DocumentsOverlaysParams{Scope: sc, DocUID: d.ID}, n)
		add(gen.MethodDocumentsSectionDiff, &gen.DocumentsSectionDiffParams{Scope: sc, DocUID: d.ID, Base: gen.DiffBaseVerified}, n+"-verified")
		add(gen.MethodDocumentsSectionDiff, &gen.DocumentsSectionDiffParams{Scope: sc, DocUID: d.ID, Base: gen.DiffBasePreviousCommit}, n+"-previous-commit")
		add(gen.MethodDocumentsConnections, &gen.DocumentsConnectionsParams{Scope: sc, DocUID: d.ID, Direction: gen.ConnectionDirectionBoth}, n)
		add(gen.MethodDocumentsHistory, &gen.DocumentsHistoryParams{Scope: sc, DocUID: d.ID}, n)
		add(gen.MethodDocumentsVerification, &gen.DocumentsVerificationParams{Scope: sc, DocUID: d.ID}, n)
		add(gen.MethodDocumentsImplementation, &gen.DocumentsImplementationParams{Scope: sc, DocUID: d.ID}, n)
	}
	for i := range w.Claims {
		c := &w.Claims[i]
		if d, _ := w.Doc(c.DocID); d != nil && d.ReaderSet {
			add(gen.MethodClaimsGet, &gen.ClaimsGetParams{ClaimID: c.ID}, c.ID)
		}
	}
	tt := repoDoc(w, "r_9776797959db", VerifyDoc)
	for _, p := range []*gen.CodePeekParams{
		{Scope: scopeOf(tt), Path: "Sources/EngineTrim/TrimGovernor.swift"},
		{Scope: scopeOf(tt), Path: "src/trim/trim_rate.h"},
		{Scope: scopeOf(tt), Path: "Sources/EngineTrim/TrimLimits.swift", LineRange: &gen.LineRange{Start: 1, End: 6}},
		{Scope: scopeOf(tt), Symbol: "kRateHz"},
		{Scope: scopeOf(tt), Path: "src/gateway/engine_gateway.cpp"}, // blob_unavailable
	} {
		add(gen.MethodCodePeek, p, slug(p.Path+p.Symbol)+rangeSuffix(p))
	}
	// the error answers a reader must handle
	srcOnly := repoDoc(w, tt.RepoID, "docs/reference/api.md")
	noText := repoDoc(w, tt.RepoID, "LEDGER_DESIGN.md")
	add(gen.MethodDocumentsGet, &gen.DocumentsGetParams{Scope: scopeOf(tt), DocUID: "d_000000000000"}, "not-found")
	add(gen.MethodDocumentsRender, &gen.DocumentsRenderParams{Scope: scopeOf(srcOnly), DocUID: srcOnly.ID}, "source-only")
	add(gen.MethodDocumentsRender, &gen.DocumentsRenderParams{Scope: scopeOf(noText), DocUID: noText.ID}, "blob-unavailable")
	if lost != nil {
		add(gen.MethodDocumentsGet, &gen.DocumentsGetParams{Scope: scopeOf(lost), DocUID: lost.ID}, "repo-missing-stale")
		add(gen.MethodDocumentsRender, &gen.DocumentsRenderParams{Scope: scopeOf(lost), DocUID: lost.ID}, "repo-missing")
		add(gen.MethodDocumentsSource, &gen.DocumentsSourceParams{Scope: scopeOf(lost), DocUID: lost.ID}, "repo-missing")
	}

	// the documents.detail event script
	telltale := repoDoc(w, tt.RepoID, TelltaleDoc)
	drift := repoDoc(w, tt.RepoID, DriftDoc)
	refute := repoDoc(w, tt.RepoID, RefuteDoc)
	topic := func(d *world.Doc) gen.TopicParams {
		return &gen.DocumentDetailTopicParams{Scope: scopeOf(d), DocUID: d.ID}
	}
	spec.Events = append(spec.Events,
		host.EventRun{Name: "content-changed", Topic: gen.TopicDocumentsDetail, Params: topic(telltale), Events: 2},
		host.EventRun{Name: "drifted-on-the-timer", Topic: gen.TopicDocumentsDetail, Params: topic(drift), Events: 1},
	)
	vf, err := a.DocumentsVerification(ctx, nil, &gen.DocumentsVerificationParams{Scope: scopeOf(tt), DocUID: tt.ID})
	if err != nil {
		return nil, err
	}
	var deps []string
	var locked string
	for i := range vf.Proposal.Dependencies {
		dep := &vf.Proposal.Dependencies[i]
		if dep.DefaultChecked {
			deps = append(deps, dep.DependencyID)
			if locked == "" && dep.Path != "" {
				locked = dep.Path
			}
		}
	}
	spec.Events = append(spec.Events, host.EventRun{
		Name: "verify-then-change-file", Topic: gen.TopicDocumentsDetail, Params: topic(tt), Events: 3,
		Calls: []host.Call{
			{Method: gen.MethodDocumentsVerify, Params: &gen.DocumentsVerifyParams{DocUID: tt.ID, Commit: vf.Proposal.HeadCommit, DependencyIds: deps, Note: "Checked against the code", Meta: gen.WriteMeta{IdempotencyKey: "export-verify"}}},
			{Method: gen.MethodDemoChangeFile, Params: &gen.DemoChangeFileParams{RepoID: tt.RepoID, Path: locked, Meta: gen.WriteMeta{IdempotencyKey: "export-change"}}},
		},
	})
	var claim *world.Claim
	for _, c := range a.claimsOf(refute.ID) {
		if c.Status == world.ClaimUnsupport {
			claim = c
			break
		}
	}
	if claim != nil {
		spec.Events = append(spec.Events, host.EventRun{
			Name: "record-as-refuted", Topic: gen.TopicDocumentsDetail, Params: topic(refute), Events: 1,
			Calls: []host.Call{{Method: gen.MethodRefutationsRecord, Params: &gen.RefutationsRecordParams{
				RepoID: refute.RepoID, Subject: claim.Subject, Predicate: claim.Predicate, Object: claim.Object, ClaimID: claim.ID,
				Reason: "The sentence states a limit the code does not have.", CorrectStatement: "The limit is configurable.", Meta: gen.WriteMeta{IdempotencyKey: "export-refute"},
			}}},
		})
	}
	return spec, nil
}

func repoDoc(w *world.World, repoID, path string) *world.Doc {
	d, ok := w.DocByPath(repoID, path)
	if !ok {
		panic("reader export: no document " + path)
	}
	return d
}

func pageName(base string, page int) string {
	return fmt.Sprintf("%s-p%02d", base, page)
}

func rangeSuffix(p *gen.CodePeekParams) string {
	if p.LineRange == nil {
		return ""
	}
	return "-lines"
}
