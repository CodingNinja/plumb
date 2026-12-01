package annrules_test

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/annrules"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type harness struct {
	t    *testing.T
	env  *daemontest.Env
	cat  *kit.Catalogue
	js   store.JudgmentStore
	user *gen.Principal
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, "entropy-small/telltale")
	var contribs []kit.Contribution
	for _, f := range annrules.Contributions() {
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
	return &harness{t: t, env: env, cat: cat, js: js, user: &user}
}

func (h *harness) call(p *gen.Principal, method string, params map[string]any, out any) error {
	raw, _ := json.Marshal(params)
	res, err := h.cat.Ops()[method](h.t.Context(), p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil || out == nil {
		return err
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

func (h *harness) refute(subject string) string {
	h.t.Helper()
	who := actor.Actor{Org: actor.OrgID(h.user.OrgID), Subject: actor.SubjectID(h.user.SubjectID), Kind: actor.Human}
	var id store.JudgmentID
	err := h.js.UpdateJudgments(h.t.Context(), who, func(tx store.JudgmentTx) error {
		var err error
		id, err = tx.RecordRefutation(h.env.Repo.ID(), &store.RefutationWrite{Subject: subject, Predicate: "uses", Object: "Redis", Reason: "we dropped it"})
		return err
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return id.String()
}

func (h *harness) list() gen.AnnotationsListResult {
	h.t.Helper()
	var out gen.AnnotationsListResult
	if err := h.call(h.user, gen.MethodAnnotationsList, map[string]any{"repo_id": h.env.Repo.ID().String()}, &out); err != nil {
		h.t.Fatal(err)
	}
	if err := out.Validate(); err != nil {
		h.t.Fatal(err)
	}
	return out
}

// TestListRefutationAndRevoke: a recorded refutation is listed, revoking it removes it from the list, a second
// revoke is not_found, an agent cannot revoke, and judgments.undo of the revoke would bring it back is covered in
// the ledger tests.
func TestListRefutationAndRevoke(t *testing.T) {
	h := newHarness(t)
	id := h.refute("the cache")
	got := h.list()
	if len(got.Refutations) != 1 || got.Refutations[0].ID != id || got.Refutations[0].Subject != "the cache" || got.Rules == nil {
		t.Fatalf("list = %+v", got)
	}
	agent := *h.user
	agent.Kind = gen.PrincipalKindAgent
	params := map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "refutation", "id": id, "_meta": map[string]any{"idempotency_key": "k1"}}
	if err := h.call(&agent, gen.MethodAnnotationsRevoke, params, nil); !errors.Is(err, dispatch.ErrForbidden) {
		t.Fatalf("agent revoke: %v", err)
	}
	if err := h.call(h.user, gen.MethodAnnotationsRevoke, params, nil); err != nil {
		t.Fatal(err)
	}
	if got := h.list(); len(got.Refutations) != 0 {
		t.Fatalf("revoked refutation still listed: %+v", got.Refutations)
	}
	params["_meta"] = map[string]any{"idempotency_key": "k2"}
	if err := h.call(h.user, gen.MethodAnnotationsRevoke, params, nil); !isNotFound(err) {
		t.Fatalf("second revoke: %v", err)
	}
	params["kind"], params["id"] = "rule", "no-such-rule"
	params["_meta"] = map[string]any{"idempotency_key": "k3"}
	if err := h.call(h.user, gen.MethodAnnotationsRevoke, params, nil); !isNotFound(err) {
		t.Fatalf("unknown rule: %v", err)
	}
}

func isNotFound(err error) bool {
	return err != nil && (errors.Is(err, store.ErrNotFound) || strings.Contains(err.Error(), "not_found"))
}
