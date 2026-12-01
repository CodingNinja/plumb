package conformance

// The reader area's demo transcripts (testdata/demo_reader_transcripts): documents.get, render pages, source pages,
// Verify with its events and idempotent replay, Record as refuted, the documents.detail subscription, and
// repo_missing on a repository that lost access. They replay against a demo host with the reader area, through
// the same runner as the host's transcripts.
//
// The transcripts are recorded from the reader area itself: PLUMB_RECORD_DEMO=1 go test -run TestDemoReaderRecord
// rewrites them (the requests are written here, the answers are what the area says), and the review of a change to
// them is the review of the diff. Without the variable the recorder skips and TestDemoReaderTranscripts replays.

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/reader"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
)

const readerTranscripts = "demo_reader_transcripts"

// A bubble that converts a document must not start regexp2's clock inside itself (reader.PrimeForSynctest).
func init() { reader.PrimeForSynctest() }

func readerAreas() []host.Area { return []host.Area{reader.New()} }

func TestDemoReaderTranscripts(t *testing.T) {
	runDemoTranscripts(t, readerTranscripts, readerAreas)
}

// recStep is one step of a recording: send a request and record the next recv frames, or let time pass.
type recStep struct {
	note    string
	method  string
	params  any
	recv    int   // frames to record after the request
	timed   bool  // record at_ms on the frames
	sleepMS int64 // let time pass, then record recv frames
}

type recording struct {
	name  string
	demo  *demoOpen
	steps []recStep
}

func readerRecordings(t *testing.T, w *world.World) []recording {
	doc := func(repoID, p string) (*world.Doc, gen.Scope) {
		d, ok := w.DocByPath(repoID, p)
		if !ok {
			t.Fatalf("no document %s", p)
		}
		return d, gen.Scope{RepoID: d.RepoID, Kind: gen.ScopeKindDefault}
	}
	telltale := ""
	for i := range w.Repos {
		if w.Repos[i].Name == "telltale" {
			telltale = w.Repos[i].ID
		}
	}
	elements, sc := doc(telltale, "demo/READER_ELEMENTS.md")
	long, lsc := doc(telltale, "demo/LONG_DOC.md")
	trim, tsc := doc(telltale, "TRIM_CONTROL.md")
	readme, rsc := doc(telltale, "src/trim/README.md")
	pipeline, psc := doc(telltale, "docs/telemetry-pipeline.md")
	var lost *world.Doc
	for i := range w.Docs {
		if r, _ := w.Repo(w.Docs[i].RepoID); r != nil && r.Access == world.AccessLost && lost == nil {
			lost = &w.Docs[i]
		}
	}
	lsc2 := gen.Scope{RepoID: lost.RepoID, Kind: gen.ScopeKindDefault}
	sub := func(d *world.Doc, s gen.Scope) recStep {
		return recStep{method: gen.MethodSubscribe, params: &gen.SubscribeParams{Topic: gen.TopicDocumentsDetail, Params: &gen.DocumentDetailTopicParams{Scope: s, DocUID: d.ID}}, recv: 1}
	}
	var deps []string
	var head string
	{
		a := reader.New()
		if _, err := host.New(&host.Config{World: w}, a); err != nil {
			t.Fatal(err)
		}
		vf, err := a.DocumentsVerification(context.Background(), nil, &gen.DocumentsVerificationParams{Scope: tsc, DocUID: trim.ID})
		if err != nil {
			t.Fatal(err)
		}
		head = vf.Proposal.HeadCommit
		for i := range vf.Proposal.Dependencies {
			if d := &vf.Proposal.Dependencies[i]; d.DefaultChecked {
				deps = append(deps, d.DependencyID)
			}
		}
	}
	verify := func(key, note string) recStep {
		return recStep{method: gen.MethodDocumentsVerify, params: &gen.DocumentsVerifyParams{DocUID: trim.ID, Commit: head, DependencyIds: deps, Note: note, Meta: gen.WriteMeta{IdempotencyKey: key}}}
	}
	refute := func(key string) recStep {
		var c *world.Claim
		for i := range w.Claims {
			if w.Claims[i].DocID == readme.ID && w.Claims[i].Status == world.ClaimUnsupport {
				c = &w.Claims[i]
				break
			}
		}
		return recStep{method: gen.MethodRefutationsRecord, params: &gen.RefutationsRecordParams{
			RepoID: readme.RepoID, Subject: c.Subject, Predicate: c.Predicate, Object: c.Object, ClaimID: c.ID,
			Reason: "The sentence states a limit the code does not have.", CorrectStatement: "The limit is configurable.", Meta: gen.WriteMeta{IdempotencyKey: key},
		}}
	}
	return []recording{
		{name: "documents_get", steps: []recStep{
			{note: "documents.get: the header, the three clocks, banners, provenance, tab counts and size limits; _meta carries the snapshot", method: gen.MethodDocumentsGet, params: &gen.DocumentsGetParams{Scope: tsc, DocUID: trim.ID}, recv: 1},
			{note: "by path", method: gen.MethodDocumentsGet, params: &gen.DocumentsGetParams{Scope: tsc, Path: "TRIM_CONTROL.md"}, recv: 1},
			{note: "an unknown document is not_found", method: gen.MethodDocumentsGet, params: &gen.DocumentsGetParams{Scope: tsc, DocUID: "d_000000000000"}, recv: 1},
			{note: "exactly one of doc_uid and path", method: gen.MethodDocumentsGet, params: &gen.DocumentsGetParams{Scope: tsc}, recv: 1},
		}},
		{name: "render_pages", steps: []recStep{
			{note: "the first page of a render: frontmatter and every anchor come first, next_cursor is opaque", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: sc, DocUID: elements.ID, Limit: 6}, recv: 1},
			{note: "the second page: no frontmatter, no anchors", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: sc, DocUID: elements.ID, Limit: 6, Cursor: "6"}, recv: 1},
			{note: "a long document needs several pages; total_blocks is on every page", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: lsc, DocUID: long.ID, Limit: 1}, recv: 1},
			{note: "the last page has no next_cursor", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: lsc, DocUID: long.ID, Limit: 3, Cursor: strconv.Itoa(longBlocks(t, w, long) - 2)}, recv: 1},
			{note: "a cursor this server did not issue", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: sc, DocUID: elements.ID, Cursor: "abc"}, recv: 1},
			{note: "a content_oid that is no longer current is stale_snapshot", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: sc, DocUID: elements.ID, ContentOid: "0000000000000000000000000000000000000000"}, recv: 1},
		}},
		{name: "source_pages", steps: []recStep{
			{note: "documents.source pages the raw file by line", method: gen.MethodDocumentsSource, params: &gen.DocumentsSourceParams{Scope: sc, DocUID: elements.ID, Limit: 4}, recv: 1},
			{method: gen.MethodDocumentsSource, params: &gen.DocumentsSourceParams{Scope: sc, DocUID: elements.ID, Limit: 4, Cursor: "4"}, recv: 1},
		}},
		{name: "verify", steps: []recStep{
			{note: "subscribe to documents.detail: the snapshot is documents.get's result", method: gen.MethodSubscribe, params: &gen.SubscribeParams{Topic: gen.TopicDocumentsDetail, Params: &gen.DocumentDetailTopicParams{Scope: tsc, DocUID: trim.ID}}, recv: 1},
			{note: "Verify locks the dependencies, stamps the seal and resets the pins: the result, then document.updated.v1 and document.overlays_changed.v1", method: gen.MethodDocumentsVerify, params: verify("k-verify-1", "Checked against the code").params, recv: 3},
			{note: "the same key and params replay the first result and publish nothing", method: gen.MethodDocumentsVerify, params: verify("k-verify-1", "Checked against the code").params, recv: 1},
			{note: "the same key with other params is a conflict", method: gen.MethodDocumentsVerify, params: verify("k-verify-1", "Another note").params, recv: 1},
			{note: "a stale commit is a conflict", method: gen.MethodDocumentsVerify, params: &gen.DocumentsVerifyParams{DocUID: trim.ID, Commit: "0000000", DependencyIds: []string{}, Meta: gen.WriteMeta{IdempotencyKey: "k-verify-2"}}, recv: 1},
			{note: "the change hook: a file the document locked changes and it drifts (document.updated.v1)", method: gen.MethodDemoChangeFile, params: &gen.DemoChangeFileParams{RepoID: trim.RepoID, Path: "Sources/EngineTrim/TrimGovernor.swift", Meta: gen.WriteMeta{IdempotencyKey: "k-change-1"}}, recv: 2},
			{note: "the Lock tab shows the diverged entry", method: gen.MethodDocumentsVerification, params: &gen.DocumentsVerificationParams{Scope: tsc, DocUID: trim.ID}, recv: 1},
		}},
		{name: "refute", steps: []recStep{
			sub(readme, rsc),
			{note: "claims.get before: the evidence card and the refutation prefill", method: gen.MethodClaimsGet, params: &gen.ClaimsGetParams{ClaimID: refute("x").params.(*gen.RefutationsRecordParams).ClaimID}, recv: 1},
			{note: "Record as refuted: the claim's marker becomes refuted and document.overlays_changed.v1 follows", method: refute("k-refute-1").method, params: refute("k-refute-1").params, recv: 2},
			{note: "replay of the same key", method: refute("k-refute-1").method, params: refute("k-refute-1").params, recv: 1},
			{note: "claims.get after: status refuted, with the refutation", method: gen.MethodClaimsGet, params: &gen.ClaimsGetParams{ClaimID: refute("x").params.(*gen.RefutationsRecordParams).ClaimID}, recv: 1},
			{note: "refuting it again, with a new key, is a conflict", method: refute("k-refute-2").method, params: refute("k-refute-2").params, recv: 1},
			{note: "unknown claim", method: gen.MethodClaimsGet, params: &gen.ClaimsGetParams{ClaimID: "c_000000000000"}, recv: 1},
		}},
		{name: "detail_subscription", demo: &demoOpen{EventsMS: 2000}, steps: []recStep{
			sub(pipeline, psc),
			{note: "the demo timer: an agent edits this document, so document.content_changed.v1 arrives with the new content_oid (as_of + elapsed drives the clock, not the event)", sleepMS: 4000, recv: 1, timed: true},
			{sleepMS: 4000, recv: 1, timed: true},
			{note: "documents.get after the edits shows the content_oid of the last event", method: gen.MethodDocumentsGet, params: &gen.DocumentsGetParams{Scope: psc, DocUID: pipeline.ID}, recv: 1},
		}},
		{name: "browse", steps: []recStep{
			{note: "documents.list: a page of rows in path order; the engine columns come from the demo world, last_author and generated are optional", method: gen.MethodDocumentsList, params: &gen.DocumentsListParams{Scope: tsc, Limit: 4}, recv: 1},
			{note: "the next page continues from the opaque next_cursor", method: gen.MethodDocumentsList, params: &gen.DocumentsListParams{Scope: tsc, Limit: 4, Cursor: "4"}, recv: 1},
			{note: "filtered by path prefix and file kind", method: gen.MethodDocumentsList, params: &gen.DocumentsListParams{Scope: tsc, PathPrefix: "docs/", Kinds: []string{"markdown"}, Limit: 3}, recv: 1},
			{note: "a limit over 200 is invalid_params", method: gen.MethodDocumentsList, params: &gen.DocumentsListParams{Scope: tsc, Limit: 201}, recv: 1},
			{note: "subscribe to documents.list: the snapshot is the first page", method: gen.MethodSubscribe, params: &gen.SubscribeParams{Topic: gen.TopicDocumentsList, Params: &gen.DocumentsListTopicParams{Scope: tsc}}, recv: 1},
			{note: "timeline.list: newest first, the working tree on top when files are uncommitted; kind is an open string", method: gen.MethodTimelineList, params: &gen.TimelineListParams{Scope: tsc, Limit: 3}, recv: 1},
			{note: "the next page", method: gen.MethodTimelineList, params: &gen.TimelineListParams{Scope: tsc, Limit: 3, Cursor: "3"}, recv: 1},
			{note: "only the entries that touch one document", method: gen.MethodTimelineList, params: &gen.TimelineListParams{Scope: tsc, DocUID: trim.ID, Limit: 3}, recv: 1},
			{note: "an unknown document is not_found", method: gen.MethodTimelineList, params: &gen.TimelineListParams{Scope: tsc, DocUID: "d_000000000000"}, recv: 1},
			{note: "subscribe to repo.changes: the snapshot is the first page of timeline.list", method: gen.MethodSubscribe, params: &gen.SubscribeParams{Topic: gen.TopicRepoChanges, Params: &gen.TimelineTopicParams{Scope: tsc}}, recv: 1},
			{note: "a repository that lost access answers repo_missing", method: gen.MethodDocumentsList, params: &gen.DocumentsListParams{Scope: lsc2}, recv: 1},
		}},
		{name: "repo_missing", steps: []recStep{
			{note: "a repository that lost access: documents.get answers from the index, _meta.stale is true", method: gen.MethodDocumentsGet, params: &gen.DocumentsGetParams{Scope: lsc2, DocUID: lost.ID}, recv: 1},
			{note: "reads that need the repository answer repo_missing", method: gen.MethodDocumentsRender, params: &gen.DocumentsRenderParams{Scope: lsc2, DocUID: lost.ID}, recv: 1},
			{method: gen.MethodCodePeek, params: &gen.CodePeekParams{Scope: lsc2, Path: "src/main.c"}, recv: 1},
			{note: "and so do writes", method: gen.MethodDocumentsVerify, params: &gen.DocumentsVerifyParams{DocUID: lost.ID, Commit: "0000000", DependencyIds: []string{}, Meta: gen.WriteMeta{IdempotencyKey: "k-lost-1"}}, recv: 1},
		}},
	}
}

func longBlocks(t *testing.T, w *world.World, d *world.Doc) int {
	t.Helper()
	a := reader.New()
	if _, err := host.New(&host.Config{World: w}, a); err != nil {
		t.Fatal(err)
	}
	pg, err := a.DocumentsRender(context.Background(), nil, &gen.DocumentsRenderParams{Scope: gen.Scope{RepoID: d.RepoID, Kind: gen.ScopeKindDefault}, DocUID: d.ID, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	return int(pg.TotalBlocks)
}

// TestDemoReaderRecord rewrites the transcripts from the reader area (PLUMB_RECORD_DEMO=1).
func TestDemoReaderRecord(t *testing.T) {
	if os.Getenv("PLUMB_RECORD_DEMO") == "" {
		t.Skip("PLUMB_RECORD_DEMO is not set: the transcripts are replayed by TestDemoReaderTranscripts")
	}
	w := hosttest.World(t)
	dir := filepath.Join("testdata", readerTranscripts)
	if err := os.MkdirAll(dir, 0o750); err != nil { //plumblint:ignore repowrite the recorder writes the committed conformance transcripts in the source tree
		t.Fatal(err)
	}
	for _, rec := range readerRecordings(t, w) {
		t.Run(rec.name, func(t *testing.T) {
			var out []byte
			synctest.Test(t, func(t *testing.T) { out = record(t, w, &rec) })
			//plumblint:ignore repowrite the recorder writes the committed conformance transcripts in the source tree
			if err := os.WriteFile(filepath.Join(dir, rec.name+".jsonl"), out, 0o600); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type recLine struct {
	Demo *demoOpen      `json:"demo,omitzero"`
	Note string         `json:"note,omitzero"`
	Send jsontext.Value `json:"send,omitzero"`
	Recv jsontext.Value `json:"recv,omitzero"`
	AtMS *int64         `json:"at_ms,omitzero"`
}

func record(t *testing.T, w *world.World, rec *recording) []byte {
	cfg := host.Config{World: w}
	if rec.demo != nil {
		cfg.Events = time.Duration(rec.demo.EventsMS) * time.Millisecond
	}
	start := time.Now()
	h, err := host.New(&cfg, readerAreas()...)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stopHost := context.WithCancel(context.Background())
	hostDone := make(chan struct{})
	go func() {
		defer close(hostDone)
		h.Run(ctx)
	}()
	base := hosttest.Session()
	srv := server.New(&server.Config{PeerCheck: func(net.Conn) error { return nil }, Session: h.SessionConfig(&base)})
	l := newPipeListener()
	go func() { _ = srv.Serve(l) }()
	cl := dial(t, l, []string{gen.Subprotocol})
	t.Cleanup(func() {
		_ = cl.c.CloseNow()
		_ = srv.Shutdown(context.Background())
		_ = l.Close()
		stopHost()
		<-hostDone
		synctest.Wait()
	})
	var out []byte
	emit := func(l *recLine) {
		line, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		out = append(append(out, line...), '\n')
	}
	if rec.demo != nil {
		emit(&recLine{Demo: rec.demo})
	}
	id := 0
	send := func(note, method string, params any) {
		id++
		p, err := json.Marshal(params, json.Deterministic(true))
		if err != nil {
			t.Fatal(err)
		}
		frame, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": strconv.Itoa(id), "method": method, "params": jsontext.Value(p)}, json.Deterministic(true))
		emit(&recLine{Note: note, Send: frame})
		cl.write(t, method, websocket.MessageText, frame)
	}
	recvN := func(n int, timed bool) {
		for range n {
			r := cl.next(t, "recording")
			if r.err != nil {
				t.Fatalf("connection ended: %v", r.err)
			}
			l := recLine{Recv: jsontext.Value(r.data)}
			if timed {
				ms := time.Since(start).Milliseconds()
				l.AtMS = &ms
			}
			emit(&l)
		}
	}
	send("S25 demo reader: session.hello", gen.MethodSessionHello, helloParams())
	recvN(1, false)
	for _, s := range rec.steps {
		if s.sleepMS > 0 {
			if s.note != "" {
				emit(&recLine{Note: s.note})
			}
			time.Sleep(time.Duration(s.sleepMS) * time.Millisecond)
			synctest.Wait()
		} else {
			send(s.note, s.method, s.params)
		}
		recvN(s.recv, s.timed)
	}
	return out
}

func helloParams() map[string]any {
	return map[string]any{
		"client":       map[string]any{"name": "conformance", "version": "1.0", "platform": "test", "build": "1"},
		"auth":         map[string]any{"kind": "peer"},
		"want":         map[string]any{"ops_version": "plumb.v1.0", "features": []string{"demo"}},
		"capabilities": []string{"open_in_editor", "render_mermaid", "native_notifications"},
	}
}
