package judge_test

import (
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service"
	"plumb.app/backend/internal/service/judge"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const fixture = "entropy-small/telltale"

type harness struct {
	t    *testing.T
	env  *daemontest.Env
	cat  *kit.Catalogue
	js   store.JudgmentStore
	user gen.Principal
	docs []core.DocUID
	n    int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, fixture)
	var contribs []kit.Contribution
	for _, f := range judge.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	js, ok := kit.As[store.JudgmentStore](env.Daemon.Ledger())
	if !ok {
		t.Fatal("the daemon's ledger is not a JudgmentStore")
	}
	user, _ := server.LocalOwner("tester")
	h := &harness{t: t, env: env, cat: cat, js: js, user: user}
	h.docs = h.defaultDocs()
	if len(h.docs) < 7 {
		t.Fatalf("fixture has %d documents, the tests need 7", len(h.docs))
	}
	return h
}

// defaultDocs lists the documents of the default snapshot.
func (h *harness) defaultDocs() []core.DocUID {
	h.t.Helper()
	rd := h.env.Repo.Readers()
	var key store.SnapshotKey
	for page := (store.Page{}).Normalize(); ; {
		snaps, next, err := rd.Index.Snapshots(h.t.Context(), page)
		if err != nil {
			h.t.Fatal(err)
		}
		for i := range snaps {
			if snaps[i].Default {
				key = snaps[i].Key
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var out []core.DocUID
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := rd.Documents.SnapshotDocuments(h.t.Context(), key, page)
		if err != nil {
			h.t.Fatal(err)
		}
		for i := range rows {
			out = append(out, rows[i].Doc)
		}
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

// key returns a fresh idempotency key.
func (h *harness) key() string {
	h.n++
	return fmt.Sprintf("key-%d", h.n)
}

// call runs method as p with params (an _meta with a fresh idempotency key is added unless params has one).
func (h *harness) call(p *gen.Principal, method string, params map[string]any) (*gen.JudgmentResult, error) {
	h.t.Helper()
	if _, ok := params["_meta"]; !ok {
		params["_meta"] = map[string]any{"idempotency_key": h.key()}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return nil, err
	}
	return res.(*gen.JudgmentResult), nil
}

func (h *harness) mustCall(method string, params map[string]any) *gen.JudgmentResult {
	h.t.Helper()
	res, err := h.call(&h.user, method, params)
	if err != nil {
		h.t.Fatalf("%s: %v", method, err)
	}
	if res.JudgmentID == "" || len(res.Applied) == 0 {
		h.t.Fatalf("%s: result %+v has no judgment id or applied entry", method, res)
	}
	return res
}

func (h *harness) annotate(doc core.DocUID, params map[string]any) *gen.JudgmentResult {
	h.t.Helper()
	params["doc_uid"] = doc.String()
	return h.mustCall(gen.MethodDocumentsAnnotate, params)
}

func (h *harness) undo(id string) (*gen.JudgmentResult, error) {
	return h.call(&h.user, gen.MethodJudgmentsUndo, map[string]any{"judgment_id": id})
}

func (h *harness) override(doc core.DocUID) (store.DocOverride, error) {
	return h.js.DocOverride(h.t.Context(), h.env.Repo.ID(), doc)
}

func (h *harness) refutations() []store.Refutation {
	h.t.Helper()
	out, _, err := h.js.Refutations(h.t.Context(), h.env.Repo.ID(), store.Page{}.Normalize())
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

func plumbCode(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	return ""
}

func TestUserRecordsAndUndoesEachKind(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	repoID := h.env.Repo.ID().String()
	type annotation struct {
		params map[string]any
		check  func(store.DocOverride) bool
	}
	annotations := []annotation{
		{map[string]any{"action": "keep_classification", "intent": "readme"}, func(o store.DocOverride) bool { return o.Intent == "readme" }},
		{map[string]any{"action": "mark_authority", "authority": "source_of_truth"}, func(o store.DocOverride) bool { return o.AuthorityPin == store.PinSourceOfTruth }},
		{map[string]any{"action": "mark_superseded_by", "superseded_by": h.docs[6].String()}, func(o store.DocOverride) bool {
			return o.SupersededBy == h.docs[6] && o.AuthorityPin == store.PinNotAuthoritative
		}},
		{map[string]any{"action": "archive_candidate", "reason": "session artifact"}, func(o store.DocOverride) bool {
			return o.Lifecycle == "archived" && o.Note == "session artifact"
		}},
		{map[string]any{"action": "mark_lifecycle", "lifecycle": "completed"}, func(o store.DocOverride) bool { return o.Lifecycle == "completed" }},
	}
	var judged []string
	for i, a := range annotations {
		res := h.annotate(h.docs[i], a.params)
		o, err := h.override(h.docs[i])
		if err != nil || !a.check(o) {
			t.Fatalf("%v: override %+v, err %v", a.params["action"], o, err)
		}
		if res.Applied[0].TargetKind != gen.JudgmentTargetDocument || res.Applied[0].TargetID != h.docs[i].String() {
			t.Fatalf("applied %+v", res.Applied)
		}
		judged = append(judged, res.JudgmentID)
	}
	ref := h.mustCall(gen.MethodRefutationsRecord, map[string]any{
		"repo_id": repoID, "subject": "plumb", "predicate": "uses", "object": "redis", "reason": "it does not", "claim_id": "c_1",
	})
	if r := h.refutations(); len(r) != 1 || r[0].ID.String() != ref.JudgmentID || r[0].ClaimID != "c_1" {
		t.Fatalf("refutations %+v, want one with id %s", r, ref.JudgmentID)
	}
	judged = append(judged, ref.JudgmentID)

	// The other kinds the store records (written through it: their ops are findings.setState, today.ack and
	// documents.verify, which need M4 data) undo through the same op.
	who := actor.Actor{Org: actor.OrgID(h.user.OrgID), Subject: actor.SubjectID(h.user.SubjectID), Kind: actor.Human}
	rid := h.env.Repo.ID()
	var fs, att, ver store.JudgmentID
	err := h.js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		var err error
		if fs, err = tx.SetFindingStates(rid, []store.FindingStateWrite{{Fingerprint: "fp-1", State: store.FindingConfirmed, EvidenceHash: "e1"}}); err != nil {
			return err
		}
		if att, err = tx.MarkAttention(rid, []string{"item-1"}, store.MarkAcknowledged, time.Time{}); err != nil {
			return err
		}
		ver, err = tx.RecordVerification(rid, &store.VerificationWrite{Doc: h.docs[5], CommitOID: "abc", DocContentOID: "def"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	wantKinds := map[string]gen.JudgmentTarget{
		fs.String(): gen.JudgmentTargetFinding, att.String(): gen.JudgmentTargetTodayItem, ver.String(): gen.JudgmentTargetVerification,
		judged[0]: gen.JudgmentTargetDocument, ref.JudgmentID: gen.JudgmentTargetRefutation,
	}
	for _, id := range append(judged, fs.String(), att.String(), ver.String()) {
		res, err := h.undo(id)
		if err != nil {
			t.Fatalf("undo %s: %v", id, err)
		}
		if res.JudgmentID != id || res.Applied[0].Effect != "undone" {
			t.Fatalf("undo %s: result %+v", id, res)
		}
		if want, ok := wantKinds[id]; ok && res.Applied[0].TargetKind != want {
			t.Fatalf("undo %s: target kind %s, want %s", id, res.Applied[0].TargetKind, want)
		}
		if j, err := h.js.Judgment(ctx, mustID(t, id)); err != nil || !j.Undone {
			t.Fatalf("judgment %s after undo: %+v, %v", id, j, err)
		}
	}
	for i := range annotations {
		if _, err := h.override(h.docs[i]); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("override of doc %d after undo: %v, want not found", i, err)
		}
	}
	if r := h.refutations(); len(r) != 0 {
		t.Fatalf("refutations after undo: %+v", r)
	}
}

func TestAnnotateMergesIntoTheStoredOverride(t *testing.T) {
	h := newHarness(t)
	h.annotate(h.docs[0], map[string]any{"action": "mark_authority", "authority": "working_notes"})
	h.annotate(h.docs[0], map[string]any{"action": "mark_lifecycle", "lifecycle": "active", "reason": "in use"})
	o, err := h.override(h.docs[0])
	if err != nil || o.AuthorityPin != store.PinWorkingNotes || o.Lifecycle != "active" || o.Note != "in use" {
		t.Fatalf("override %+v, err %v: the second action must keep the first one's pin", o, err)
	}
}

func TestParamsAreValidated(t *testing.T) {
	h := newHarness(t)
	meta := map[string]any{"idempotency_key": "k"}
	for name, c := range map[string]struct {
		method string
		params map[string]any
		code   gen.PlumbCode
		is     error
	}{
		"missing key":          {gen.MethodJudgmentsUndo, map[string]any{"judgment_id": "x", "_meta": map[string]any{}}, "", gen.ErrInvalidParams},
		"unknown action":       {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": h.docs[0].String(), "action": "bogus", "_meta": meta}, "", gen.ErrInvalidParams},
		"intent missing":       {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": h.docs[0].String(), "action": "keep_classification", "_meta": meta}, "", gen.ErrInvalidParams},
		"authority missing":    {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": h.docs[0].String(), "action": "mark_authority", "_meta": meta}, "", gen.ErrInvalidParams},
		"lifecycle missing":    {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": h.docs[0].String(), "action": "mark_lifecycle", "_meta": meta}, "", gen.ErrInvalidParams},
		"successor missing":    {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": h.docs[0].String(), "action": "mark_superseded_by", "_meta": meta}, "", gen.ErrInvalidParams},
		"supersedes itself":    {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": h.docs[0].String(), "action": "mark_superseded_by", "superseded_by": h.docs[0].String(), "_meta": meta}, "", gen.ErrInvalidParams},
		"malformed doc":        {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": "nope", "action": "keep_classification", "intent": "readme", "_meta": meta}, "", gen.ErrInvalidParams},
		"unknown doc":          {gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": "d_aaaaaaaaaaaaaaaaaaaa", "action": "archive_candidate", "_meta": meta}, "", nil},
		"unknown judgment":     {gen.MethodJudgmentsUndo, map[string]any{"judgment_id": newID().String(), "_meta": meta}, gen.PlumbCodeNotFound, nil},
		"malformed judgment":   {gen.MethodJudgmentsUndo, map[string]any{"judgment_id": "nope", "_meta": meta}, "", gen.ErrInvalidParams},
		"unregistered repo":    {gen.MethodRefutationsRecord, map[string]any{"repo_id": "nope", "subject": "a", "predicate": "b", "object": "c", "reason": "r", "_meta": meta}, gen.PlumbCodeRepoMissing, nil},
		"refutation no reason": {gen.MethodRefutationsRecord, map[string]any{"repo_id": h.env.Repo.ID().String(), "subject": "a", "predicate": "b", "object": "c", "_meta": meta}, "", gen.ErrInvalidParams},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.call(&h.user, c.method, c.params)
			switch {
			case err == nil:
				t.Fatal("no error")
			case c.is != nil && !errors.Is(err, c.is):
				t.Fatalf("error %v, want %v", err, c.is)
			case c.code != "" && plumbCode(err) != c.code:
				t.Fatalf("error %v, want plumb_code %s", err, c.code)
			}
		})
	}
	if len(h.refutations()) != 0 {
		t.Fatal("a refused request wrote a refutation")
	}
}

func TestAgentCannotJudge(t *testing.T) {
	h := newHarness(t)
	agent := h.user
	agent.Kind = gen.PrincipalKindAgent
	agent.ActingFor = h.user.SubjectID
	annotate := map[string]any{"doc_uid": h.docs[0].String(), "action": "mark_lifecycle", "lifecycle": "active", "_meta": map[string]any{"idempotency_key": "a1"}}
	refute := map[string]any{"repo_id": h.env.Repo.ID().String(), "subject": "a", "predicate": "b", "object": "c", "reason": "r", "_meta": map[string]any{"idempotency_key": "a2"}}
	undo := map[string]any{"judgment_id": newID().String(), "_meta": map[string]any{"idempotency_key": "a3"}}
	calls := map[string]map[string]any{gen.MethodDocumentsAnnotate: annotate, gen.MethodRefutationsRecord: refute, gen.MethodJudgmentsUndo: undo}

	// The dispatcher refuses before the handler runs.
	cfg := service.SessionConfig(&session.Config{}, h.cat)
	d := dispatch.New(nil, server.LocalAuthorizer(), slog.New(slog.DiscardHandler))
	for m, op := range cfg.Ops {
		d.Override(m, op)
	}
	for method, params := range calls {
		raw, _ := json.Marshal(params)
		if _, rpcErr := d.Call(t.Context(), &agent, method, jsontext.Value(raw)); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeForbidden {
			t.Fatalf("%s through the dispatcher as an agent: %+v, want forbidden", method, rpcErr)
		}
	}
	// Called directly, the handler refuses too.
	for method, params := range calls {
		if _, err := h.call(&agent, method, params); !errors.Is(err, dispatch.ErrForbidden) {
			t.Fatalf("%s as an agent, called directly: %v, want forbidden", method, err)
		}
	}
	if _, err := h.override(h.docs[0]); !errors.Is(err, store.ErrNotFound) || len(h.refutations()) != 0 {
		t.Fatal("an agent's request wrote a judgment")
	}
	// The store refuses a judged row from a non-human actor, whatever the caller checked.
	rid := h.env.Repo.ID()
	for _, kind := range []actor.Kind{actor.Agent, actor.Companion} {
		who := actor.Actor{Org: actor.OrgID(h.user.OrgID), Subject: actor.SubjectID(agent.SubjectID), Kind: kind}
		err := h.js.UpdateJudgments(t.Context(), who, func(tx store.JudgmentTx) error {
			_, err := tx.OverrideDoc(rid, h.docs[0], &store.DocOverride{Lifecycle: "active"})
			return err
		})
		if !errors.Is(err, store.ErrActorNotAllowed) {
			t.Fatalf("store, OverrideDoc as %s: %v, want ErrActorNotAllowed", kind, err)
		}
		err = h.js.UpdateJudgments(t.Context(), who, func(tx store.JudgmentTx) error {
			_, err := tx.RecordRefutation(rid, &store.RefutationWrite{Subject: "a", Predicate: "b", Object: "c", Reason: "r"})
			return err
		})
		if !errors.Is(err, store.ErrActorNotAllowed) {
			t.Fatalf("store, RecordRefutation as %s: %v, want ErrActorNotAllowed", kind, err)
		}
	}
}

func TestRepeatedKeyReturnsTheFirstResult(t *testing.T) {
	h := newHarness(t)
	params := func() map[string]any {
		return map[string]any{
			"repo_id": h.env.Repo.ID().String(), "subject": "a", "predicate": "b", "object": "c", "reason": "r",
			"_meta": map[string]any{"idempotency_key": "same"},
		}
	}
	first := h.mustCall(gen.MethodRefutationsRecord, params())
	again := h.mustCall(gen.MethodRefutationsRecord, params())
	if again.JudgmentID != first.JudgmentID {
		t.Fatalf("repeat got judgment %s, want the first, %s", again.JudgmentID, first.JudgmentID)
	}
	if r := h.refutations(); len(r) != 1 {
		t.Fatalf("%d refutations after a repeated key, want 1", len(r))
	}
	// An undo repeated with its key returns the first result instead of a conflict.
	u := map[string]any{"judgment_id": first.JudgmentID, "_meta": map[string]any{"idempotency_key": "undo-1"}}
	if _, err := h.call(&h.user, gen.MethodJudgmentsUndo, u); err != nil {
		t.Fatal(err)
	}
	if _, err := h.call(&h.user, gen.MethodJudgmentsUndo, u); err != nil {
		t.Fatalf("repeated undo with the same key: %v", err)
	}
	// A new key for the same, already undone judgment is a conflict.
	if _, err := h.undo(first.JudgmentID); plumbCode(err) != gen.PlumbCodeConflict {
		t.Fatalf("second undo: %v, want conflict", err)
	}
}

func TestUndoAfterALaterJudgmentConflicts(t *testing.T) {
	h := newHarness(t)
	first := h.annotate(h.docs[0], map[string]any{"action": "mark_lifecycle", "lifecycle": "draft"})
	second := h.annotate(h.docs[0], map[string]any{"action": "mark_lifecycle", "lifecycle": "active"})
	if _, err := h.undo(first.JudgmentID); plumbCode(err) != gen.PlumbCodeConflict {
		t.Fatalf("undo of the earlier judgment: %v, want conflict", err)
	}
	if o, err := h.override(h.docs[0]); err != nil || o.Lifecycle != "active" {
		t.Fatalf("a refused undo changed the override: %+v, %v", o, err)
	}
	if _, err := h.undo(second.JudgmentID); err != nil {
		t.Fatalf("undo of the later judgment: %v", err)
	}
	if _, err := h.undo(first.JudgmentID); err != nil {
		t.Fatalf("undo of the earlier judgment once the later one is undone: %v", err)
	}
	if _, err := h.override(h.docs[0]); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("override after both undos: %v, want not found", err)
	}
}

func TestWriteQueuesAnL2Refresh(t *testing.T) {
	h := newHarness(t)
	rt := h.env.Repo
	before := rt.Counters()
	h.annotate(h.docs[0], map[string]any{"action": "archive_candidate"})
	daemontest.WaitIdle(t, rt)
	after := rt.Counters()
	if got, was := after.Reattached+after.ReattachSkipped, before.Reattached+before.ReattachSkipped; got <= was {
		t.Fatalf("reattach runs %d after the write, %d before: the write did not queue an L2 refresh", got, was)
	}
}

func newID() ids.ID { return ids.NewV7(clock.System{}, rand.Reader).New() }

func mustID(t *testing.T, s string) ids.ID {
	t.Helper()
	id, err := ids.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConcurrentAnnotationsKeepBothFields(t *testing.T) {
	h := newHarness(t)
	doc := h.docs[0].String()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, params := range []map[string]any{
		{"action": "mark_authority", "authority": "working_notes", "doc_uid": doc, "_meta": map[string]any{"idempotency_key": "conc-a"}},
		{"action": "mark_lifecycle", "lifecycle": "active", "doc_uid": doc, "_meta": map[string]any{"idempotency_key": "conc-b"}},
	} {
		wg.Go(func() {
			_, errs[i] = h.call(&h.user, gen.MethodDocumentsAnnotate, params)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("annotate: %v", err)
		}
	}
	o, err := h.override(h.docs[0])
	if err != nil || o.AuthorityPin != store.PinWorkingNotes || o.Lifecycle != "active" {
		t.Fatalf("override %+v, err %v: both concurrent annotations must survive", o, err)
	}
}
