package host

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"slices"
	"strings"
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

// wrap puts handler behind the host's wrappers, in this order: trace logging (S50, trace_id from _meta), then
// -demo-latency, then -demo-fail, then for idempotent ops the first-result replay per idempotency key (AM1 §5.4).
func (h *Host) wrap(spec *gen.OpSpec, handler gen.Handler[*gen.Principal]) gen.Handler[*gen.Principal] {
	method, idempotent := spec.Method, spec.Idempotent
	failCode, fail := h.cfg.Fail[method]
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
		log := h.cfg.Logger.With(slog.String("method", method), slog.String("trace_id", meta.TraceID))
		begin := h.cfg.Clock.Now()
		result, err := h.call(ctx, p, raw, &meta, handler, decode, idempotent, failCode, fail)
		log.DebugContext(ctx, "demo op", slog.Duration("took", h.cfg.Clock.Now().Sub(begin)), slog.Bool("ok", err == nil))
		return result, err
	}
}

func (h *Host) call(ctx context.Context, p *gen.Principal, raw jsontext.Value, meta *gen.RequestMeta,
	handler gen.Handler[*gen.Principal], decode func(any) error, idempotent bool, failCode gen.PlumbCode, fail bool,
) (any, error) {
	if h.cfg.Latency > 0 {
		t := time.NewTimer(h.cfg.Latency)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
	}
	if fail {
		return nil, gen.NewApplicationError(failCode, "error."+string(failCode),
			"demo fault injected by -demo-fail", retryable(failCode), map[string]string{"injected": "demo-fail"})
	}
	if !idempotent || meta.IdempotencyKey == "" {
		// Without a key the handler's own params check answers (WriteMeta requires one).
		return handler(ctx, p, decode)
	}
	canon, err := CanonicalParams(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	key := idemKey{subject: p.SubjectID, org: meta.OrgID, key: meta.IdempotencyKey}
	return h.idem.do(ctx, key, string(canon), func() (any, error) { return handler(ctx, p, decode) })
}

// retryable is what a client may assume of an injected error.
func retryable(code gen.PlumbCode) bool {
	switch code {
	case gen.PlumbCodeUnavailable, gen.PlumbCodeRateLimited, gen.PlumbCodeDeadlineExceeded, gen.PlumbCodeBlobUnavailable:
		return true
	case gen.PlumbCodeNotFound, gen.PlumbCodeForbidden, gen.PlumbCodeConflict, gen.PlumbCodeStaleSnapshot,
		gen.PlumbCodeRepoMissing, gen.PlumbCodeInvalidParams, gen.PlumbCodeRepoNotRegistered, gen.PlumbCodeAmbiguousRepo,
		gen.PlumbCodeAnchorNotFound:
		return false
	}
	return false
}

// CanonicalParams is params without _meta, canonicalised (RFC 8785: sorted members, no insignificant space). Two
// requests mean the same write, and the exporter files the same answer, when their canonical params are equal.
func CanonicalParams(params jsontext.Value) (jsontext.Value, error) {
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

// idempotency keeps the first result of each write per key for IdempotencyRetention.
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

// ParseFail reads -demo-fail: "method=plumb_code[,method=plumb_code…]" (empty: none).
func ParseFail(spec string) (map[string]gen.PlumbCode, error) {
	out := map[string]gen.PlumbCode{}
	if strings.TrimSpace(spec) == "" {
		return out, nil
	}
	for item := range strings.SplitSeq(spec, ",") {
		method, code, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || method == "" || code == "" {
			return nil, fmt.Errorf("-demo-fail %q: want method=plumb_code", item)
		}
		if _, dup := out[method]; dup {
			return nil, fmt.Errorf("-demo-fail: %s is listed twice", method)
		}
		out[method] = gen.PlumbCode(code)
	}
	return out, nil
}
