package docs_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// plumbCode is the plumb_code of err, or "".
func plumbCode(err error) gen.PlumbCode {
	if errors.Is(err, gen.ErrInvalidParams) {
		return gen.PlumbCodeInvalidParams
	}
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	return ""
}

// list pages documents.list to its end with the given page size and extra params.
func (h *harness) list(limit int, extra map[string]any) (rows []gen.DocumentRow, pages int) {
	h.t.Helper()
	cursor := ""
	for {
		params := map[string]any{"limit": limit}
		maps.Copy(params, extra)
		if cursor != "" {
			params["cursor"] = cursor
		}
		var res gen.DocumentsListResult
		if err := h.call(gen.MethodDocumentsList, params, &res); err != nil {
			h.t.Fatalf("documents.list: %v", err)
		}
		if err := res.Validate(); err != nil {
			h.t.Fatalf("documents.list does not validate: %v", err)
		}
		if len(res.Items) > limit {
			h.t.Fatalf("page of %d rows, limit %d", len(res.Items), limit)
		}
		rows = append(rows, res.Items...)
		pages++
		if res.NextCursor == "" {
			return rows, pages
		}
		cursor = res.NextCursor
	}
}

func TestEverySnapshotDocumentListsOnce(t *testing.T) {
	h := newHarness(t)
	want := h.snapshotDocs()
	rows, pages := h.list(7, nil)
	if pages < 2 {
		t.Fatalf("%d pages for %d documents: the test must cross a page boundary", pages, len(want))
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, the snapshot holds %d documents", len(rows), len(want))
	}
	for i := range rows {
		if rows[i].DocUID != want[i].Doc.String() || rows[i].Path != want[i].Path.String() {
			t.Fatalf("row %d is %s %s, want %s %s (rows are paged by path)", i, rows[i].DocUID, rows[i].Path, want[i].Doc, want[i].Path)
		}
		if rows[i].Intent != "" || rows[i].Authority != "" || rows[i].Freshness != "" || rows[i].Validity != "" {
			t.Fatalf("row %s has engine columns without an enricher: %+v", rows[i].Path, rows[i])
		}
		if rows[i].Title == "" || rows[i].Kind == "" {
			t.Fatalf("row %+v lacks a title or kind", rows[i])
		}
	}
	// One big page gives the same rows.
	all, _ := h.list(200, nil)
	if len(all) != len(rows) || !slices.EqualFunc(all, rows, func(a, b gen.DocumentRow) bool { return a.DocUID == b.DocUID }) {
		t.Fatalf("a page of 200 lists %d rows, pages of 7 list %d", len(all), len(rows))
	}
}

func TestListFilters(t *testing.T) {
	h := newHarness(t)
	all, _ := h.list(200, nil)
	dir := ""
	for i := range all {
		if before, _, ok := strings.Cut(all[i].Path, "/"); ok {
			dir = before + "/"
			break
		}
	}
	if dir == "" {
		t.Skip("the fixture has no document in a directory")
	}
	var want []string
	for i := range all {
		if strings.HasPrefix(all[i].Path, dir) {
			want = append(want, all[i].DocUID)
		}
	}
	got, _ := h.list(3, map[string]any{"path_prefix": dir})
	var gotUIDs []string
	for i := range got {
		gotUIDs = append(gotUIDs, got[i].DocUID)
	}
	if !slices.Equal(gotUIDs, want) {
		t.Fatalf("path_prefix %q lists %d rows, want %d", dir, len(gotUIDs), len(want))
	}
	none, _ := h.list(10, map[string]any{"kinds": []string{"notebook"}})
	for i := range none {
		if none[i].Kind != "notebook" {
			t.Fatalf("kind filter let %+v through", none[i])
		}
	}
	md, _ := h.list(5, map[string]any{"kinds": []string{"markdown"}})
	for i := range md {
		if md[i].Kind != "markdown" {
			t.Fatalf("kind filter let %+v through", md[i])
		}
	}
	var res gen.DocumentsListResult
	if err := h.call(gen.MethodDocumentsList, map[string]any{"cursor": "garbage"}, &res); plumbCode(err) != gen.PlumbCodeInvalidParams {
		t.Fatalf("bad cursor: %v, want invalid_params", err)
	}
}

func TestReadmeDetailValidates(t *testing.T) {
	h := newHarness(t)
	d := h.get(map[string]any{"path": "README.md"})
	if d.Path != "README.md" || d.Header.Title == "" || d.ContentOid == "" || d.SizeBytes <= 0 || d.Empty {
		t.Fatalf("README detail: %+v", d)
	}
	if d.Header.Words <= 0 || d.Header.ReadingMinutes <= 0 {
		t.Fatalf("README words %d minutes %d", d.Header.Words, d.Header.ReadingMinutes)
	}
	if d.Clocks.Age.ChangedAt.IsZero() || d.Clocks.Age.ChangedCommit == "" || d.Clocks.Age.CreatedAt.IsZero() {
		t.Fatalf("README age clock: %+v", d.Clocks.Age)
	}
	if d.Clocks.Age.CreatedAt.After(d.Clocks.Age.ChangedAt) {
		t.Fatalf("created %s after last changed %s", d.Clocks.Age.CreatedAt, d.Clocks.Age.ChangedAt)
	}
	if d.Provenance.CreatedBy == nil || d.Provenance.CreatedCommit == "" {
		t.Fatalf("README provenance: %+v", d.Provenance)
	}
	if d.TabCounts.History < 1 {
		t.Fatalf("README history count %d", d.TabCounts.History)
	}
	// Engine fields are in their not-computed form, and the counts say so.
	h2 := d.Header
	if h2.Intent.Intent != gen.IntentUnknown || h2.Authority.Label != gen.AuthorityLabelUnknown || h2.Lifecycle.Lifecycle != gen.LifecycleUnknown ||
		d.Clocks.Freshness.Band != gen.FreshnessBandUnknown || d.Clocks.Validity.State != gen.ValidityStateUnknown {
		t.Fatalf("engine fields not unknown: %+v %+v", h2, d.Clocks)
	}
	for _, name := range []string{"findings", "lock", "claims", "claims_supported", "implementation"} {
		if !slices.Contains(d.TabCounts.NotComputed, name) {
			t.Fatalf("tab count %s not listed in not_computed %v", name, d.TabCounts.NotComputed)
		}
	}
	// By uid gives the same document; the path of the uid is the path.
	byUID := h.get(map[string]any{"doc_uid": d.DocUID})
	if byUID.Path != d.Path || byUID.ContentOid != d.ContentOid {
		t.Fatalf("by uid: %s %s, by path: %s %s", byUID.Path, byUID.ContentOid, d.Path, d.ContentOid)
	}
}

func TestEveryDocumentDetailValidates(t *testing.T) {
	h := newHarness(t)
	for _, rec := range h.snapshotDocs() {
		d := h.get(map[string]any{"doc_uid": rec.Doc.String()})
		if d.Path != rec.Path.String() {
			t.Fatalf("%s: detail path %s", rec.Path, d.Path)
		}
	}
}

func TestGetRefusesBadRequests(t *testing.T) {
	h := newHarness(t)
	var d gen.DocumentDetail
	cases := []struct {
		name   string
		params map[string]any
		want   gen.PlumbCode
	}{
		{"neither", map[string]any{}, gen.PlumbCodeInvalidParams},
		{"both", map[string]any{"doc_uid": "d_x", "path": "README.md"}, gen.PlumbCodeInvalidParams},
		{"bad uid", map[string]any{"doc_uid": "nope"}, gen.PlumbCodeInvalidParams},
		{"bad path", map[string]any{"path": "../escape.md"}, gen.PlumbCodeInvalidParams},
		{"no such path", map[string]any{"path": "no/such/file.md"}, gen.PlumbCodeNotFound},
	}
	for _, c := range cases {
		if err := h.call(gen.MethodDocumentsGet, c.params, &d); plumbCode(err) != c.want {
			t.Errorf("%s: %v, want %s", c.name, err, c.want)
		}
	}
}

// enricher fills the engine fields of details and rows.
type enricher struct{ kit.Provider }

func (enricher) EnrichDetail(_ context.Context, _ kit.Repo, _ store.Snapshot, d *gen.DocumentDetail) error { //nolint:gocritic // hugeParam: the kit.DetailEnricher signature
	d.Header.Intent.Intent = gen.IntentReadme
	d.Clocks.Freshness.Band = gen.FreshnessBandFresh
	d.TabCounts.Findings = 4
	d.TabCounts.NotComputed = slices.DeleteFunc(d.TabCounts.NotComputed, func(s string) bool { return s == "findings" })
	return nil
}

type rowEnricher struct{ kit.Provider }

func (rowEnricher) EnrichRows(_ context.Context, _ kit.Repo, _ store.Snapshot, rows []gen.DocumentRow) error { //nolint:gocritic // hugeParam: the kit.RowEnricher signature
	for i := range rows {
		rows[i].Freshness = gen.FreshnessBandDrifting
	}
	return nil
}

func TestEnrichersFillEngineFields(t *testing.T) {
	h := newHarness(t,
		enricher{kit.Provider{Pack: kit.CorePack, Version: "1", Kind: kit.KindDetailEnricher, ID: "test/detail"}},
		rowEnricher{kit.Provider{Pack: kit.CorePack, Version: "1", Kind: kit.KindRowEnricher, ID: "test/rows"}})
	d := h.get(map[string]any{"path": "README.md"})
	if d.Header.Intent.Intent != gen.IntentReadme || d.Clocks.Freshness.Band != gen.FreshnessBandFresh || d.TabCounts.Findings != 4 {
		t.Fatalf("detail enricher not applied: %+v", d.Header.Intent)
	}
	if slices.Contains(d.TabCounts.NotComputed, "findings") || !slices.Contains(d.TabCounts.NotComputed, "lock") {
		t.Fatalf("not_computed %v", d.TabCounts.NotComputed)
	}
	rows, _ := h.list(200, nil)
	for i := range rows {
		if rows[i].Freshness != gen.FreshnessBandDrifting {
			t.Fatalf("row enricher not applied to %s", rows[i].Path)
		}
	}
}

// binder is a provider that records the catalogue it is bound to.
type binder struct {
	kit.Provider
	bound **kit.Catalogue
}

func (b binder) Bind(c *kit.Catalogue) { *b.bound = c }

func TestBindSeesTheFinishedCatalogue(t *testing.T) {
	env := daemontest.Open(t, fixture)
	var viaTopic, viaProvider *kit.Catalogue
	topic := kit.Topic{
		Pack: kit.CorePack, Version: "1", Topic: gen.TopicDocumentsList,
		Source: func(kit.Runtime) session.TopicSource {
			if viaTopic != nil {
				t.Error("OnBind ran before the topic source was made")
			}
			return session.TopicSourceFunc(func(context.Context, *session.TopicRequest) (*session.TopicStream, error) {
				return nil, errors.New("not used")
			})
		},
		OnBind: func(c *kit.Catalogue) { viaTopic = c },
	}
	prov := binder{kit.Provider{Pack: kit.CorePack, Version: "1", Kind: kit.KindRowEnricher, ID: "test/binder"}, &viaProvider}
	op := kit.Op{Pack: kit.CorePack, Version: "1", Method: gen.MethodDocumentsGet, Handler: func(context.Context, *kit.Call, func(any) error) (any, error) { return nil, nil }}
	cat, err := kit.NewCatalogue(env.Daemon, topic, prov, op)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]*kit.Catalogue{"topic": viaTopic, "provider": viaProvider} {
		if got != cat {
			t.Fatalf("%s was bound to %p, want the finished catalogue %p", name, got, cat)
		}
		if n := len(kit.All[kit.Op](got)); n != 1 {
			t.Fatalf("%s sees %d ops, want the finished catalogue's 1", name, n)
		}
	}
}

// TestListRefusesAPageLargerThanTheMaximum (lead-147): documents.list answers at most 200 rows a page, and a client that
// asks for more (the folder tree once asked for 500, so its folder showed "Can't show this folder") is told
// invalid_params, naming the limit, not given a silently shorter page. The maximum itself, and no limit, are fine.
func TestListRefusesAPageLargerThanTheMaximum(t *testing.T) {
	h := newHarness(t)
	for _, limit := range []int{201, 500, 100000, -1} {
		var res gen.DocumentsListResult
		err := h.call(gen.MethodDocumentsList, map[string]any{"limit": limit}, &res)
		if plumbCode(err) != gen.PlumbCodeInvalidParams {
			t.Errorf("limit %d: %v, want invalid_params", limit, err)
		} else if !strings.Contains(err.Error(), "limit") {
			t.Errorf("limit %d: the refusal %q does not name the limit", limit, err)
		}
	}
	for _, params := range []map[string]any{{"limit": 200}, {"limit": 1}, {}} {
		var res gen.DocumentsListResult
		if err := h.call(gen.MethodDocumentsList, params, &res); err != nil {
			t.Errorf("params %v: %v", params, err)
		} else if len(res.Items) > 200 {
			t.Errorf("params %v: %d rows", params, len(res.Items))
		}
	}
}
