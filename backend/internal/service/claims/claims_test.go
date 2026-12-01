package claims_test

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/claims"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type harness struct {
	t    *testing.T
	env  *daemontest.Env
	cat  *kit.Catalogue
	user gen.Principal
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, "entropy-small/telltale")
	var contribs []kit.Contribution
	for _, f := range claims.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := server.LocalOwner("tester")
	return &harness{t: t, env: env, cat: cat, user: user}
}

func (h *harness) call(method string, params, out any) error {
	h.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), &h.user, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	return json.Unmarshal(b, out)
}

func (h *harness) scope() map[string]any {
	return map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "default"}
}

// docs lists the default snapshot's documents.
func (h *harness) docs() []store.SnapshotDocumentRecord {
	h.t.Helper()
	snap, err := kit.ResolveScope(h.t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		h.t.Fatal(err)
	}
	var out []store.SnapshotDocumentRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := h.env.Repo.Readers().Documents.SnapshotDocuments(h.t.Context(), snap.Key, page)
		if err != nil {
			h.t.Fatal(err)
		}
		out = append(out, rows...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

func TestClaimPinsAndEvidenceCard(t *testing.T) {
	h := newHarness(t)
	pinned := 0
	for _, d := range h.docs() {
		var res gen.DocumentOverlays
		if err := h.call(gen.MethodDocumentsOverlays, map[string]any{"scope": h.scope(), "doc_uid": d.Doc.String()}, &res); err != nil {
			t.Fatalf("documents.overlays %s: %v", d.Path, err)
		}
		if err := res.Validate(); err != nil {
			t.Fatalf("documents.overlays %s: %v", d.Path, err)
		}
		for i := range res.Overlays {
			o := &res.Overlays[i]
			if o.OverlayKind != gen.OverlayKindClaim {
				continue
			}
			pinned++
			if pinned > 5 {
				continue
			}
			var detail gen.ClaimDetail
			if err := h.call(gen.MethodClaimsGet, map[string]any{"claim_id": o.ClaimID}, &detail); err != nil {
				t.Fatalf("claims.get %s: %v", o.ClaimID, err)
			}
			if err := detail.Validate(); err != nil {
				t.Fatalf("claims.get %s: %v", o.ClaimID, err)
			}
			if detail.Status != o.ClaimStatus || detail.BlockID != o.BlockID || detail.DocUID != d.Doc.String() {
				t.Errorf("card %+v disagrees with its pin %+v", detail, o)
			}
		}
	}
	if pinned == 0 {
		t.Fatal("no claim pin in any document of the fixture")
	}
}

func TestImplementationAndSidebarCounts(t *testing.T) {
	h := newHarness(t)
	items := 0
	for _, d := range h.docs() {
		var res gen.ImplementationResult
		if err := h.call(gen.MethodDocumentsImplementation, map[string]any{"scope": h.scope(), "doc_uid": d.Doc.String()}, &res); err != nil {
			t.Fatalf("documents.implementation %s: %v", d.Path, err)
		}
		if err := res.Validate(); err != nil {
			t.Fatalf("documents.implementation %s: %v", d.Path, err)
		}
		items += len(res.Items)
	}
	t.Logf("%d implementation items over the fixture", items)
	snap, err := kit.ResolveScope(t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	s := &gen.ReposSummary{Counts: gen.SidebarCounts{NotComputed: []string{"systems", "decisions", "ideas", "today"}}}
	for _, c := range kit.All[kit.SummaryCounter](h.cat) {
		if err := c.CountSummary(t.Context(), h.env.Repo, snap, s); err != nil {
			t.Fatal(err)
		}
	}
	// A count that is computed leaves the not-computed list; one that is not, keeps its place and stays 0.
	for name, n := range map[string]int64{"systems": s.Counts.Systems, "decisions": s.Counts.Decisions, "ideas": s.Counts.Ideas} {
		if computed := !slices.Contains(s.Counts.NotComputed, name); computed != (n > 0) {
			t.Errorf("%s = %d with not_computed %v", name, n, s.Counts.NotComputed)
		}
	}
	if !slices.Contains(s.Counts.NotComputed, "today") {
		t.Error("the counter removed a name it does not own")
	}
}
