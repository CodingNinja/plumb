package kit

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/gen"
)

// IdempotencyRetention is how long a write's first result is kept for repeats of its key (AM1 §5.4).
const IdempotencyRetention = 24 * time.Hour

// requestMeta is the part of any params object the wrappers read.
type requestMeta struct {
	Meta *gen.RequestMeta `json:"_meta,omitzero"`
}

// wrap puts handler behind the service wrappers, in this order: trace logging with trace_id from _meta (S50; the
// dispatcher already applied deadline_ms), then for idempotent ops the first-result replay per idempotency key (AM1 §5.4), and
// last the mapping of the handler's errors to catalogue plumb_codes (MapError), a not_found turned indexing while the
// repository the call resolved is still indexing (pendingAware).
func (c *Catalogue) wrap(spec *gen.OpSpec, handler Handler, lim Limits) gen.Handler[*gen.Principal] {
	method, idempotent := spec.Method, spec.Idempotent
	return func(ctx context.Context, p *gen.Principal, decode func(any) error) (any, error) {
		var raw jsontext.Value
		if err := decode(&raw); err != nil {
			return nil, fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
		}
		var env requestMeta
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
		}
		meta := gen.RequestMeta{}
		if env.Meta != nil {
			meta = *env.Meta
		}
		log := c.rt.Logger().With(slog.String("method", method), slog.String("trace_id", meta.TraceID))
		call := &Call{Method: method, Runtime: c.rt, Catalogue: c, Principal: p, Meta: meta, Limits: lim, Log: log}
		run := func() (any, error) {
			res, err := handler(ctx, call, decode)
			return res, call.pendingAware(MapError(ctx, log, err))
		}
		begin := c.rt.Clock().Now()
		var result any
		var err error
		if !idempotent || meta.IdempotencyKey == "" {
			// Without a key the handler's own params check answers (WriteMeta requires one).
			result, err = run()
		} else {
			result, err = c.replay(ctx, p, &meta, raw, run)
		}
		observeRequest(ctx, log, method, c.rt.Clock().Now().Sub(begin), result, err)
		if err == nil && p.Kind == gen.PrincipalKindAgent {
			if o, ok := As[AgentCallObserver](c.rt); ok {
				o.ObserveAgentCall(ctx, p, method, raw)
			}
		}
		return result, err
	}
}

func (c *Catalogue) replay(ctx context.Context, p *gen.Principal, meta *gen.RequestMeta, raw jsontext.Value, run func() (any, error)) (any, error) {
	canon, err := canonicalParams(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	key := idemKey{subject: p.SubjectID, org: meta.OrgID, key: meta.IdempotencyKey}
	return c.idem.do(ctx, key, string(canon), run)
}

// canonicalParams is params without _meta, canonicalised (RFC 8785): two requests are the same write when their
// canonical params are equal.
func canonicalParams(params jsontext.Value) (jsontext.Value, error) {
	if len(params) == 0 {
		params = jsontext.Value("{}")
	}
	var members map[string]jsontext.Value
	if err := json.Unmarshal(params, &members); err != nil {
		return nil, err
	}
	delete(members, "_meta")
	out, err := json.Marshal(members, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	v := jsontext.Value(out)
	if err := v.Canonicalize(); err != nil {
		return nil, err
	}
	return v, nil
}

// idempotency keeps the first result of each write per key for IdempotencyRetention, in memory.
type idempotency struct {
	clock clock.Clock

	mu      sync.Mutex
	entries map[idemKey]*idemEntry
	order   []idemKey // in insertion order, which is time order: pruning starts at the front
}

// idemKey scopes a key to the caller and its org: two principals never share results.
type idemKey struct{ subject, org, key string }

type idemEntry struct {
	params string
	at     time.Time
	done   chan struct{}
	result any
	err    error
}

func newIdempotency(c clock.Clock) *idempotency {
	return &idempotency{clock: c, entries: map[idemKey]*idemEntry{}}
}

// do runs write once per key: a repeat with the same params gets the first result (waiting for it if the first
// is still running); a repeat with other params is a conflict. A first attempt that failed is forgotten, so a
// retry runs again.
func (s *idempotency) do(ctx context.Context, k idemKey, params string, write func() (any, error)) (any, error) {
	now := s.clock.Now()
	s.mu.Lock()
	s.pruneLocked(now)
	if e, ok := s.entries[k]; ok {
		s.mu.Unlock()
		if e.params != params {
			return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.idempotency_key_reused",
				"the idempotency key was already used for a different request", false, nil)
		}
		select {
		case <-e.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return e.result, e.err
	}
	e := &idemEntry{params: params, at: now, done: make(chan struct{})}
	s.entries[k] = e
	s.order = append(s.order, k)
	s.mu.Unlock()

	e.result, e.err = write()
	if e.err != nil {
		s.mu.Lock()
		if s.entries[k] == e {
			delete(s.entries, k)
		}
		s.mu.Unlock()
	}
	close(e.done)
	return e.result, e.err
}

func (s *idempotency) pruneLocked(now time.Time) {
	n := 0
	for _, k := range s.order {
		e, ok := s.entries[k]
		if ok && now.Sub(e.at) < IdempotencyRetention {
			break
		}
		if ok {
			delete(s.entries, k)
		}
		n++
	}
	s.order = slices.Delete(s.order, 0, n)
}
