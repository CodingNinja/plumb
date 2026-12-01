package daemon

import (
	"context"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/intelligence"
)

// aiState is the daemon's AI job queue (AM1 §5.7, m89-01): the router over cache.sqlite and activity.sqlite, and
// the ticker that re-offers jobs whose offer or lease ran out.
type aiState struct {
	router *intelligence.Router
	// off is the service setting ai.enabled turned off (applyService keeps it current).
	off atomic.Bool
	// tasksOff, queueSkip and onDeviceOff are the service's AI task switches and fallback (ai_policy.go).
	tasksOff  atomic.Pointer[map[intelligence.TaskID]bool]
	queueSkip atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
}

// aiTick is how often expired offers, leases and retry back-offs are re-offered.
const aiTick = 15 * time.Second

// startAI opens the router. A failure leaves AI off (every caller works without it), logged once.
func (d *Daemon) startAI(ctx context.Context) {
	if d.cfg.AIOff {
		return
	}
	st, err := intelligence.NewStore(d.files.Cache(), d.files.Activity())
	if err != nil {
		d.log.WarnContext(ctx, "daemon: AI queue unavailable; AI stays off", "err", err)
		return
	}
	d.ai.router = intelligence.NewRouter(st, d.clk, d.aiPolicy, d.log)
	tctx, cancel := context.WithCancel(context.Background())
	d.ai.cancel, d.ai.done = cancel, make(chan struct{})
	go func() {
		defer close(d.ai.done)
		d.ai.router.Tick(tctx, aiTick)
	}()
}

func (d *Daemon) stopAI() {
	if d.ai.cancel != nil {
		d.ai.cancel()
		<-d.ai.done
	}
}

// AIRouter implements service/ai.Host: nil when AI is off.
func (d *Daemon) AIRouter() *intelligence.Router { return d.ai.router }
