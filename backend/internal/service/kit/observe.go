package kit

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log/slog"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// AgentCallObserver is implemented by a runtime that wants to know about every successful call an agent principal
// (the MCP bridge) makes: the daemon uses it to detect agent sessions from MCP use when there are no hooks (as-04).
// params is the call's raw params object, with its _meta. The observer must not fail the call and must be quick.
type AgentCallObserver interface {
	ObserveAgentCall(ctx context.Context, p *gen.Principal, method string, params jsontext.Value)
}

// SlowRequest is the duration over which an op is logged at INFO as "slow request" (pf-01).
const SlowRequest = 100 * time.Millisecond

// observeRequest logs one finished op: Debug with method, duration and result size; the same fields at INFO as
// "slow request" when it took over SlowRequest. The result is measured (marshalled) only when a line is written,
// so a fast op with Debug off costs two level checks and no allocation.
func observeRequest(ctx context.Context, log *slog.Logger, method string, took time.Duration, result any, err error) {
	slow := took > SlowRequest
	if !slow && !log.Enabled(ctx, slog.LevelDebug) {
		return
	}
	size := -1
	if err == nil && result != nil {
		if b, mErr := json.Marshal(result); mErr == nil {
			size = len(b)
		}
	}
	attrs := []slog.Attr{slog.String("method", method), slog.Duration("took", took), slog.Int("result_bytes", size), slog.Bool("ok", err == nil)}
	if slow {
		log.LogAttrs(ctx, slog.LevelInfo, "slow request", attrs...)
		return
	}
	log.LogAttrs(ctx, slog.LevelDebug, "service op", attrs...)
}
