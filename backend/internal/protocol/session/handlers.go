package session

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// defaultTickInterval is system.ticks' interval when interval_ms is 0 or absent.
const defaultTickInterval = time.Second

// handlers implements the catalogue's requests for one session (gen.Handlers).
type handlers struct{ s *session }

var _ gen.Handlers[*gen.Principal] = handlers{}

func decodeParams(raw jsontext.Value, v interface{ Validate() error }) error {
	if len(raw) == 0 {
		raw = jsontext.Value("{}")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return err
	}
	return v.Validate()
}

func (h handlers) account() gen.Account {
	a := h.s.cfg.Account
	a.Features = maps.Clone(a.Features)
	if a.Features == nil {
		a.Features = map[string]bool{}
	}
	a.Limits = maps.Clone(a.Limits)
	if a.Limits == nil {
		a.Limits = map[string]int64{}
	}
	return a
}

// SessionHello builds session.welcome (AM1 §5.3 step 2). The session calls it directly: the dispatcher only serves
// requests after the handshake.
func (h handlers) SessionHello(ctx context.Context, p *gen.Principal, _ *gen.SessionHelloParams) (*gen.SessionWelcome, error) {
	cfg := h.s.cfg
	return &gen.SessionWelcome{
		SessionID: cfg.NewSessionID(),
		Server:    cfg.Server,
		Principal: *p,
		Account:   h.account(),
		Limits: gen.SessionLimits{
			MaxFrame:         gen.MaxTextFrameBytes,
			MaxInflight:      int64(cfg.MaxInflight),
			MaxSubscriptions: int64(cfg.MaxSubscriptions),
			RatePerSecond:    -1, // no rate limit on the local door
		},
		Features: append([]string{}, cfg.Features...),
		Ops:      h.s.disp.Allowed(ctx, p),
	}, nil
}

// SystemPing echoes the nonce.
func (handlers) SystemPing(_ context.Context, _ *gen.Principal, params *gen.SystemPingParams) (*gen.SystemPingResult, error) {
	return &gen.SystemPingResult{Nonce: params.Nonce}, nil
}

// AccountGet returns the session's Account.
func (h handlers) AccountGet(context.Context, *gen.Principal, *gen.AccountGetParams) (*gen.Account, error) {
	a := h.account()
	return &a, nil
}

// subscription is one live subscription of a session.
type subscription struct {
	id      string
	topic   gen.Topic
	run     func(ctx context.Context, sink *Sink) // nil: the topic sends no events
	release func()                                // the stream's Release, once
	started bool                                  // its producer runs; it calls release when Run returns
	cancel  context.CancelFunc                    // set when its producer starts
}

// end stops sub after it left s.subs: the producer, if it runs, is cancelled and releases the stream when it
// returns; otherwise the stream is released here. The caller holds s.mu.
func (sub *subscription) end() {
	if sub.started {
		sub.cancel()
		return
	}
	sub.release()
}

// Subscribe asks the topic's source for the snapshot and registers the subscription. The producer starts only
// after the result is queued (startSub), so no event can precede it. A catalogue topic that this mode does not
// serve answers unavailable.
func (h handlers) Subscribe(ctx context.Context, p *gen.Principal, params *gen.SubscribeParams) (*gen.SubscribeResult, error) {
	s := h.s
	s.mu.Lock()
	err := s.canSubscribeLocked()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	src, ok := s.sources[params.Topic]
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.topic_unavailable",
			"topic "+string(params.Topic)+" is not served in this mode", false,
			map[string]string{"topic": string(params.Topic)})
	}
	stream, err := src.Subscribe(ctx, &TopicRequest{
		Principal: p, Topic: params.Topic, Params: params.Params, Cursor: params.Cursor, Meta: params.Meta,
	})
	if err != nil {
		return nil, err
	}
	release := releaseOnce(stream.Release)
	if stream.Snapshot == nil || stream.Cursor == "" {
		release()
		return nil, fmt.Errorf("topic %s: the source returned no snapshot or cursor", params.Topic)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.canSubscribeLocked(); err != nil {
		release()
		return nil, err
	}
	s.nextSub++
	sub := &subscription{id: "sub-" + strconv.Itoa(s.nextSub), topic: params.Topic, run: stream.Run, release: release}
	s.subs[sub.id] = sub
	return &gen.SubscribeResult{Sub: sub.id, Topic: sub.topic, Cursor: stream.Cursor, Snapshot: stream.Snapshot}, nil
}

// canSubscribeLocked reports why no subscription may start now, or nil. The caller holds s.mu.
func (s *session) canSubscribeLocked() error {
	if s.stopped {
		return gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.session_closing",
			"the session is closing", true, nil)
	}
	if len(s.subs) >= s.cfg.MaxSubscriptions {
		return gen.NewApplicationError(gen.PlumbCodeRateLimited, "error.max_subscriptions",
			"too many subscriptions on this connection", false,
			map[string]string{"max_subscriptions": strconv.Itoa(s.cfg.MaxSubscriptions)})
	}
	return nil
}

// Unsubscribe ends a subscription; its queued events are dropped before the result is queued.
func (h handlers) Unsubscribe(_ context.Context, _ *gen.Principal, params *gen.UnsubscribeParams) (*gen.UnsubscribeResult, error) {
	s := h.s
	s.mu.Lock()
	sub, ok := s.subs[params.Sub]
	if ok {
		delete(s.subs, params.Sub)
		sub.end()
	}
	s.mu.Unlock()
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found.subscription",
			"no subscription "+params.Sub+" on this connection", false, nil)
	}
	s.q.dropSub(sub.id, nil)
	return &gen.UnsubscribeResult{}, nil
}

// startSub starts the producer of a subscription whose result was just queued.
func (s *session) startSub(ctx context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[id]
	if s.stopped || !ok || sub.run == nil {
		return // gone already, or a topic without events (account.changes)
	}
	ctx, cancel := context.WithCancel(ctx)
	sub.cancel = cancel
	sub.started = true
	s.work.Go(func() {
		defer sub.release()
		defer cancel()
		sub.run(ctx, &Sink{s: s, sub: sub})
	})
}

// publish queues an event of a live subscription. It reports false when the subscription ended, which includes the
// reset that a full queue causes (AM1 §5.5 back-pressure).
func (s *session) publish(ctx context.Context, sub *subscription, data []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs[sub.id] != sub {
		return false
	}
	if s.q.pushEvent(sub.id, data) {
		return true
	}
	s.resetLocked(ctx, sub, gen.SubResetReasonOverflow)
	return false
}

func (s *session) resetSub(ctx context.Context, sub *subscription, reason gen.SubResetReason) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs[sub.id] == sub {
		s.resetLocked(ctx, sub, reason)
	}
}

// resetLocked ends sub and replaces its queued events with sub.reset. The caller holds s.mu.
func (s *session) resetLocked(ctx context.Context, sub *subscription, reason gen.SubResetReason) {
	delete(s.subs, sub.id)
	sub.end()
	data, err := encodeNotification(gen.MethodSubReset, &gen.SubResetParams{Sub: sub.id, Reason: reason})
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "encode sub.reset", slog.Any("error", err))
		data = nil
	}
	s.q.dropSub(sub.id, data)
}
