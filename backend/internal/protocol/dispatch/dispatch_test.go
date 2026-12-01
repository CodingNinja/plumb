package dispatch

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

type stubHandlers struct{ pingErr error }

func (stubHandlers) SessionHello(context.Context, *gen.Principal, *gen.SessionHelloParams) (*gen.SessionWelcome, error) {
	return &gen.SessionWelcome{}, nil
}

func (h stubHandlers) SystemPing(_ context.Context, _ *gen.Principal, p *gen.SystemPingParams) (*gen.SystemPingResult, error) {
	if h.pingErr != nil {
		return nil, h.pingErr
	}
	return &gen.SystemPingResult{Nonce: p.Nonce}, nil
}

func (stubHandlers) AccountGet(context.Context, *gen.Principal, *gen.AccountGetParams) (*gen.Account, error) {
	return &gen.Account{}, nil
}

func (stubHandlers) Subscribe(context.Context, *gen.Principal, *gen.SubscribeParams) (*gen.SubscribeResult, error) {
	return &gen.SubscribeResult{Sub: "s", Topic: gen.TopicSystemTicks, Cursor: "0", Snapshot: &gen.SystemTicksSnapshot{}}, nil
}

func (stubHandlers) Unsubscribe(context.Context, *gen.Principal, *gen.UnsubscribeParams) (*gen.UnsubscribeResult, error) {
	return &gen.UnsubscribeResult{}, nil
}

// recorder authorises everything and records what it was asked.
type recorder struct{ asked []gen.Permission }

func (r *recorder) Authorize(_ context.Context, _ *gen.Principal, perm gen.Permission, _ Target) error {
	r.asked = append(r.asked, perm)
	return nil
}

var (
	owner = &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, OrgID: "local"}
	local = LocalOwner{SubjectID: "user:local", OrgID: "local"}
)

func newDispatcher(h gen.Handlers[*gen.Principal], a Authorizer) *Dispatcher {
	return New(h, a, slog.New(slog.DiscardHandler))
}

func TestCallRunsTheHandler(t *testing.T) {
	d := newDispatcher(stubHandlers{}, local)
	res, rpcErr := d.Call(t.Context(), owner, gen.MethodSystemPing, []byte(`{"nonce":"n"}`))
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if r, ok := res.(*gen.SystemPingResult); !ok || r.Nonce != "n" {
		t.Fatalf("result %#v", res)
	}
	if _, rpcErr := d.Call(t.Context(), owner, gen.MethodAccountGet, nil); rpcErr != nil {
		t.Fatalf("absent params: %v", rpcErr)
	}
}

func TestCallRefusesWhatIsNotARequest(t *testing.T) {
	d := newDispatcher(stubHandlers{}, local)
	for _, m := range []string{"nope", gen.MethodSessionHello, gen.MethodCancel, gen.MethodSubEvent, gen.MethodSubReset} {
		if _, rpcErr := d.Call(t.Context(), owner, m, nil); rpcErr == nil || rpcErr.Code != int64(gen.ErrorCodeMethodNotFound) {
			t.Errorf("%s: %v", m, rpcErr)
		}
	}
}

func TestCallMapsErrors(t *testing.T) {
	cases := []struct {
		name   string
		h      stubHandlers
		params string
		code   gen.ErrorCode
		plumb  gen.PlumbCode
	}{
		{"params not an object", stubHandlers{}, `[1]`, gen.ErrorCodeInvalidParams, gen.PlumbCodeInvalidParams},
		{"wrong member type", stubHandlers{}, `{"nonce":5}`, gen.ErrorCodeInvalidParams, gen.PlumbCodeInvalidParams},
		{"application error", stubHandlers{pingErr: gen.NewApplicationError(gen.PlumbCodeConflict, "k", "m", false, nil)}, `{}`, gen.ErrorCodeApplicationError, gen.PlumbCodeConflict},
		{"deadline", stubHandlers{pingErr: context.DeadlineExceeded}, `{}`, gen.ErrorCodeApplicationError, gen.PlumbCodeDeadlineExceeded},
		{"plain error hides details", stubHandlers{pingErr: errors.New("disk on fire")}, `{}`, gen.ErrorCodeInternalError, ""},
	}
	for _, c := range cases {
		d := newDispatcher(c.h, local)
		_, rpcErr := d.Call(t.Context(), owner, gen.MethodSystemPing, []byte(c.params))
		if rpcErr == nil || rpcErr.Code != int64(c.code) {
			t.Errorf("%s: %v", c.name, rpcErr)
			continue
		}
		var got gen.PlumbCode
		if rpcErr.Data != nil {
			got = rpcErr.Data.PlumbCode
		}
		if got != c.plumb {
			t.Errorf("%s: plumb_code %q, want %q", c.name, got, c.plumb)
		}
		if c.code == gen.ErrorCodeInternalError && rpcErr.Message != "internal error" {
			t.Errorf("%s: message %q leaks the cause", c.name, rpcErr.Message)
		}
	}
}

func TestLocalOwnerRefusesOthers(t *testing.T) {
	d := newDispatcher(stubHandlers{}, local)
	stranger := &gen.Principal{SubjectID: "user:someone", Kind: gen.PrincipalKindUser}
	if _, rpcErr := d.Call(t.Context(), stranger, gen.MethodSystemPing, nil); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeForbidden {
		t.Errorf("stranger: %v", rpcErr)
	}
	if ops := d.Allowed(t.Context(), stranger); len(ops) != 0 {
		t.Errorf("stranger may call %v", ops)
	}
	want := []string{gen.MethodSystemPing, gen.MethodAccountGet, gen.MethodSubscribe, gen.MethodUnsubscribe}
	if ops := d.Allowed(t.Context(), owner); !slices.Equal(ops, want) {
		t.Errorf("owner may call %v, want %v", ops, want)
	}
	if _, rpcErr := d.Call(t.Context(), owner, gen.MethodSystemPing, []byte(`{"_meta":{"org_id":"other"}}`)); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeForbidden {
		t.Errorf("another org: %v", rpcErr)
	}
}

func TestSubscribeAuthorisesTheTopic(t *testing.T) {
	r := &recorder{}
	d := newDispatcher(stubHandlers{}, r)
	if _, rpcErr := d.Call(t.Context(), owner, gen.MethodSubscribe, []byte(`{"topic":"system.ticks","params":{}}`)); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	topic, _ := gen.LookupTopic(gen.TopicSystemTicks)
	if want := []gen.Permission{gen.PermissionPrincipal, topic.Permission}; !slices.Equal(r.asked, want) {
		t.Errorf("asked %v, want %v (op, then topic)", r.asked, want)
	}
}

func TestHumanOnlyRefusesAgentsAndDevices(t *testing.T) {
	d := newDispatcher(stubHandlers{}, &recorder{})
	for _, kind := range []gen.PrincipalKind{gen.PrincipalKindAgent, gen.PrincipalKindDevice, gen.PrincipalKindService} {
		p := *owner
		p.Kind = kind
		if err := d.check(t.Context(), &p, gen.PermissionRepoTriage, true, Target{}); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s passed a human-only check: %v", kind, err)
		}
	}
	if err := d.check(t.Context(), owner, gen.PermissionRepoTriage, true, Target{}); err != nil {
		t.Errorf("a user failed a human-only check: %v", err)
	}
}

func TestInvalidParamsMessage(t *testing.T) {
	e := InvalidParams(&gen.ValidationError{Path: "a.b", Reason: "is required"})
	if e.Message != "a.b: is required" || e.Data.Details["path"] != "a.b" {
		t.Errorf("%+v %+v", e, e.Data)
	}
}

// readerStub serves documents.get; the other reader methods come from the embedded (nil) interface and are never
// called here.
type readerStub struct {
	gen.ReaderHandlers[*gen.Principal]
}

func (readerStub) DocumentsGet(context.Context, *gen.Principal, *gen.DocumentsGetParams) (*gen.DocumentDetail, error) {
	return &gen.DocumentDetail{DocUID: "d1"}, nil
}

// TestUnboundCatalogueOpsAreNotOffered: a catalogue method without a bound handler is not in welcome ops[] and
// answers method-not-found, never a fake success; binding an area's handler through Override offers it.
func TestUnboundCatalogueOpsAreNotOffered(t *testing.T) {
	d := newDispatcher(stubHandlers{}, local)
	core := d.Allowed(t.Context(), owner)
	for _, op := range gen.Ops() {
		if op.Area == gen.AreaSession || op.Area == gen.AreaSystem || op.Area == gen.AreaAccount {
			continue
		}
		if slices.Contains(core, op.Method) {
			t.Errorf("%s is offered without a handler", op.Method)
		}
		if _, rpcErr := d.Call(t.Context(), owner, op.Method, nil); rpcErr == nil || rpcErr.Code != int64(gen.ErrorCodeMethodNotFound) {
			t.Errorf("%s without a handler: %v, want method not found", op.Method, rpcErr)
		}
	}
	reader := gen.BindReader[*gen.Principal](readerStub{})
	d.Override(gen.MethodDocumentsGet, reader[gen.MethodDocumentsGet])
	if ops := d.Allowed(t.Context(), owner); !slices.Contains(ops, gen.MethodDocumentsGet) || len(ops) != len(core)+1 {
		t.Errorf("after Override: %v", ops)
	}
	res, rpcErr := d.Call(t.Context(), owner, gen.MethodDocumentsGet, []byte(`{"scope":{"repo_id":"r1","kind":"default"},"doc_uid":"d1"}`))
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if r, ok := res.(*gen.DocumentDetail); !ok || r.DocUID != "d1" {
		t.Fatalf("result %#v", res)
	}
	// A human-only write bound the same way still refuses an agent before its handler runs (rule 5).
	d.Override(gen.MethodDocumentsVerify, func(context.Context, *gen.Principal, func(any) error) (any, error) {
		t.Error("the handler ran for an agent")
		return &gen.VerifyResult{}, nil
	})
	agent := &gen.Principal{SubjectID: "agent:1", Kind: gen.PrincipalKindAgent, OrgID: "local"}
	if _, rpcErr := d.Call(t.Context(), agent, gen.MethodDocumentsVerify, []byte(`{"doc_uid":"d1","commit":"c","dependency_ids":[],"_meta":{"idempotency_key":"k"}}`)); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeForbidden {
		t.Errorf("agent verify: %v", rpcErr)
	}
}

// shellStub serves documents.annotate (repo:triage, human-only); it fails the test if a call reaches it.
type shellStub struct {
	gen.ShellHandlers[*gen.Principal]
	t *testing.T
}

func (s shellStub) DocumentsAnnotate(context.Context, *gen.Principal, *gen.DocumentsAnnotateParams) (*gen.JudgmentResult, error) {
	s.t.Error("documents.annotate reached its handler for an agent")
	return &gen.JudgmentResult{}, nil
}

// TestLocalOwnerAgentActingForTheOwner: an agent principal acting for the local owner holds exactly its scopes
// plus principal, never repo:triage, and only for the owner's org (AM1 §6.1, §6.3; APP_DESIGN 15.3 #10).
func TestLocalOwnerAgentActingForTheOwner(t *testing.T) {
	agent := &gen.Principal{
		SubjectID: "agent:plumb-mcp", Kind: gen.PrincipalKindAgent, OrgID: "local", ActingFor: "user:local",
		Scopes: []string{string(gen.PermissionRepoRead)},
	}
	for perm, want := range map[gen.Permission]error{
		gen.PermissionPrincipal: nil, gen.PermissionRepoRead: nil,
		gen.PermissionRepoTriage: ErrForbidden, gen.PermissionRepoMaintain: ErrForbidden, gen.PermissionRepoAdmin: ErrForbidden,
		gen.PermissionOrgRead: ErrForbidden, gen.PermissionOrgAdmin: ErrForbidden,
	} {
		if err := local.Authorize(t.Context(), agent, perm, Target{}); !errors.Is(err, want) || (want == nil && err != nil) {
			t.Errorf("agent %s: %v, want %v", perm, err, want)
		}
	}
	triager := *agent
	triager.Scopes = []string{string(gen.PermissionRepoRead), string(gen.PermissionRepoTriage)}
	if err := local.Authorize(t.Context(), &triager, gen.PermissionRepoTriage, Target{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("an agent passed repo:triage through its scopes: %v", err)
	}
	for name, p := range map[string]gen.Principal{
		"acting for someone else": {SubjectID: agent.SubjectID, Kind: gen.PrincipalKindAgent, OrgID: "local", ActingFor: "user:other", Scopes: agent.Scopes},
		"another org":             {SubjectID: agent.SubjectID, Kind: gen.PrincipalKindAgent, OrgID: "other", ActingFor: "user:local", Scopes: agent.Scopes},
		"a device":                {SubjectID: "device:x", Kind: gen.PrincipalKindDevice, OrgID: "local", ActingFor: "user:local", Scopes: agent.Scopes},
		"an agent named owner":    {SubjectID: "user:local", Kind: gen.PrincipalKindAgent, OrgID: "local", Scopes: agent.Scopes},
	} {
		if err := local.Authorize(t.Context(), &p, gen.PermissionRepoRead, Target{}); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: %v, want forbidden", name, err)
		}
	}
	if err := local.Authorize(t.Context(), agent, gen.PermissionRepoRead, Target{OrgID: "other"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("agent on another org's target: %v", err)
	}

	d := newDispatcher(stubHandlers{}, local)
	reader := gen.BindReader[*gen.Principal](readerStub{})
	d.Override(gen.MethodDocumentsGet, reader[gen.MethodDocumentsGet])
	d.Override(gen.MethodDocumentsAnnotate, gen.BindShell[*gen.Principal](shellStub{t: t})[gen.MethodDocumentsAnnotate])
	ops := d.Allowed(t.Context(), agent)
	if !slices.Contains(ops, gen.MethodDocumentsGet) || !slices.Contains(ops, gen.MethodSystemPing) || slices.Contains(ops, gen.MethodDocumentsAnnotate) {
		t.Errorf("agent may call %v", ops)
	}
	if !slices.Contains(d.Allowed(t.Context(), owner), gen.MethodDocumentsAnnotate) {
		t.Error("the owner lost documents.annotate")
	}
	_, rpcErr := d.Call(t.Context(), agent, gen.MethodDocumentsAnnotate,
		[]byte(`{"doc_uid":"d1","action":"mark_superseded_by","superseded_by":"d2","_meta":{"idempotency_key":"k"}}`))
	if rpcErr == nil || rpcErr.Data == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeForbidden {
		t.Errorf("agent documents.annotate: %v, want forbidden", rpcErr)
	}
}
