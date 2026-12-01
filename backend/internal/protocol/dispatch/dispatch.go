// Package dispatch runs one plumb.v1 request: catalogue op, then authorisation, then the handler (AM1 §3, §5.4,
// §5.6). It owns the params codec, so it can read params._meta and a subscription's topic before the handler runs;
// handlers never see credentials or the transport.
package dispatch

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// ErrForbidden is what an Authorizer returns when the principal lacks the permission; the dispatcher answers it
// with plumb_code forbidden.
var ErrForbidden = errors.New("forbidden")

// Target is what a request acts on, from params._meta (AM1 §5.4). An empty OrgID means the principal's default
// org.
type Target struct {
	OrgID  string
	RepoID string
}

// Authorizer decides whether principal holds perm on target (AM1 §5.6, §6.1). It returns nil, ErrForbidden, or
// another error when it cannot decide.
type Authorizer interface {
	Authorize(ctx context.Context, principal *gen.Principal, perm gen.Permission, target Target) error
}

// LocalOwner is the v1 Authorizer of the local doors (AM1 §6.1): the implicit local owner (the daemon's own user,
// proven by the socket's peer uid) holds every permission on the local org; an agent principal acting for the
// owner holds exactly the permissions in its scopes plus principal, never repo:triage (AM1 §6.3, never-break rule
// 5); nobody else holds any. It is replaced by the identity package's Authorizer without changing the dispatcher.
type LocalOwner struct {
	SubjectID string
	OrgID     string
}

// Authorize implements Authorizer.
func (o LocalOwner) Authorize(_ context.Context, p *gen.Principal, perm gen.Permission, t Target) error {
	if t.OrgID != "" && t.OrgID != o.OrgID {
		return ErrForbidden
	}
	switch {
	case p.Kind == gen.PrincipalKindUser && p.SubjectID == o.SubjectID:
		return nil
	case p.Kind == gen.PrincipalKindAgent && p.ActingFor == o.SubjectID && p.OrgID == o.OrgID:
		if perm == gen.PermissionPrincipal || (perm != gen.PermissionRepoTriage && slices.Contains(p.Scopes, string(perm))) {
			return nil
		}
	}
	return ErrForbidden
}

// Dispatcher maps a method to its bound handler, after the checks the catalogue declares.
type Dispatcher struct {
	ops    map[string]gen.Handler[*gen.Principal]
	authz  Authorizer
	logger *slog.Logger
	access accessGate
}

// New binds h through the generated op table.
func New(h gen.Handlers[*gen.Principal], authz Authorizer, logger *slog.Logger) *Dispatcher {
	return &Dispatcher{ops: gen.Bind(h), authz: authz, logger: logger}
}

// Override replaces the handler of one catalogue method (for example to wrap it with instrumentation).
func (d *Dispatcher) Override(method string, h gen.Handler[*gen.Principal]) { d.ops[method] = h }

// callable reports the op spec of method if a client may call it as a request after the handshake.
func callable(method string) (gen.OpSpec, bool) {
	spec, ok := gen.LookupOp(method)
	if !ok || spec.Direction != gen.DirectionClient || spec.Notification || spec.Permission == gen.PermissionNone {
		return gen.OpSpec{}, false
	}
	return spec, true
}

// Allowed returns, in catalogue order, the requests principal may call (session.welcome ops[]).
func (d *Dispatcher) Allowed(ctx context.Context, p *gen.Principal) []string {
	ops := []string{}
	specs := gen.Ops()
	for i := range specs {
		spec := &specs[i]
		if _, ok := callable(spec.Method); !ok {
			continue
		}
		if _, bound := d.ops[spec.Method]; !bound || d.check(ctx, p, spec.Permission, spec.HumanOnly, Target{}) != nil {
			continue
		}
		ops = append(ops, spec.Method)
	}
	return ops
}

// envelope is the part of any params object the dispatcher reads before the handler: unknown members are ignored.
type envelope struct {
	Meta     *gen.RequestMeta `json:"_meta,omitzero"`
	Topic    gen.Topic        `json:"topic,omitzero"`
	RepoID   string           `json:"repo_id,omitzero"`
	RepoPath string           `json:"repo_path,omitzero"`
}

// Call runs method with params (a JSON object, or empty for none) on behalf of p. Exactly one of the results is
// non-nil, except for a handler that returns a nil result, which is an internal error.
func (d *Dispatcher) Call(ctx context.Context, p *gen.Principal, method string, params jsontext.Value) (any, *gen.RPCError) {
	spec, ok := callable(method)
	handler, bound := d.ops[method]
	if !ok || !bound {
		return nil, &gen.RPCError{Code: int64(gen.ErrorCodeMethodNotFound), Message: "method not found: " + method}
	}
	if len(params) == 0 {
		params = jsontext.Value("{}")
	}
	if params.Kind() != '{' {
		return nil, InvalidParams(errors.New("params must be an object"))
	}
	var env envelope
	if err := json.Unmarshal(params, &env); err != nil {
		return nil, InvalidParams(err)
	}
	var target Target
	if env.Meta != nil {
		target = Target{OrgID: env.Meta.OrgID, RepoID: env.Meta.RepoID}
	}
	if err := d.check(ctx, p, spec.Permission, spec.HumanOnly, target); err != nil {
		return nil, d.mapError(ctx, method, err)
	}
	if err := d.agentGate(ctx, p, &spec, &accessEnvelope{RepoID: env.RepoID, RepoPath: env.RepoPath}, target); err != nil {
		return nil, d.mapError(ctx, method, err)
	}
	if method == gen.MethodSubscribe {
		// The subscribe op only needs a principal; the topic declares its own permission (m0b-05 handoff).
		if topic, known := gen.LookupTopic(env.Topic); known {
			if err := d.check(ctx, p, topic.Permission, false, target); err != nil {
				return nil, d.mapError(ctx, method, err)
			}
		}
	}
	if env.Meta != nil && env.Meta.DeadlineMS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(env.Meta.DeadlineMS)*time.Millisecond)
		defer cancel()
	}
	decode := func(v any) error { return json.Unmarshal(params, v) }
	result, err := handler(ctx, p, decode)
	if err != nil {
		return nil, d.mapError(ctx, method, err)
	}
	if result == nil {
		d.logger.ErrorContext(ctx, "handler returned no result", slog.String("method", method))
		return nil, internalError()
	}
	return d.agentView(ctx, p, result), nil
}

// check enforces rule 5 before asking the Authorizer: a human-only op refuses every principal that is not a user.
func (d *Dispatcher) check(ctx context.Context, p *gen.Principal, perm gen.Permission, humanOnly bool, t Target) error {
	if humanOnly && p.Kind != gen.PrincipalKindUser {
		return ErrForbidden
	}
	if perm == gen.PermissionNone {
		return nil
	}
	return d.authz.Authorize(ctx, p, perm, t)
}

func (d *Dispatcher) mapError(ctx context.Context, method string, err error) *gen.RPCError {
	var rpcErr *gen.RPCError
	switch {
	case errors.As(err, &rpcErr):
		return rpcErr
	case errors.Is(err, gen.ErrInvalidParams):
		return InvalidParams(err)
	case errors.Is(err, ErrForbidden):
		return gen.NewApplicationError(gen.PlumbCodeForbidden, "error.forbidden",
			"the principal lacks the permission "+method+" needs", false, nil)
	case errors.Is(err, context.DeadlineExceeded):
		return gen.NewApplicationError(gen.PlumbCodeDeadlineExceeded, "error.deadline_exceeded",
			"the request's deadline passed", true, nil)
	case errors.Is(err, context.Canceled):
		return gen.NewApplicationError(gen.PlumbCodeDeadlineExceeded, "error.cancelled",
			"the request was cancelled", true, map[string]string{"reason": "cancelled"})
	}
	d.logger.ErrorContext(ctx, "handler failed", slog.String("method", method), slog.Any("error", err))
	return internalError()
}

// InvalidParams is the -32602 error for params that fail to decode or validate. Its message names the member and
// the rule without Go type names; details.path carries the member path when there is one.
func InvalidParams(err error) *gen.RPCError {
	msg, path := err.Error(), ""
	var verr *gen.ValidationError
	var serr *json.SemanticError
	switch {
	case errors.As(err, &verr):
		msg, path = verr.Error(), verr.Path
	case errors.Is(err, gen.ErrUnknownVariant) && errors.As(err, &serr) && serr.Err != nil:
		msg = serr.Err.Error() // for example: unknown variant: topic "x"
	case errors.As(err, &serr):
		path = strings.ReplaceAll(strings.TrimPrefix(string(serr.JSONPointer), "/"), "/", ".")
		msg = "params do not match the schema"
		if path != "" {
			msg = path + ": does not match the schema"
		}
	case errors.Is(err, gen.ErrInvalidParams):
		msg = "invalid params"
	}
	var details map[string]string
	if path != "" {
		details = map[string]string{"path": path}
	}
	return &gen.RPCError{
		Code:    int64(gen.ErrorCodeInvalidParams),
		Message: msg,
		Data:    &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.invalid_params", Details: details},
	}
}

func internalError() *gen.RPCError {
	return &gen.RPCError{Code: int64(gen.ErrorCodeInternalError), Message: "internal error"}
}
