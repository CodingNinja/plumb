package conformance

import (
	"context"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// TestDemoHostTranscripts replays testdata/demo_host_transcripts against a demo host with one test area: the
// session seams and the host's wrappers, independent of the reader and shell areas.
func TestDemoHostTranscripts(t *testing.T) {
	runDemoTranscripts(t, "demo_host_transcripts", func() []host.Area { return []host.Area{&hostCheckArea{}} })
}

// hostCheckArea binds system.ping (an echo, so the wrappers show) and serves system.ticks from the bus: every
// demo timer step publishes one tick stamped with the demo clock.
type hostCheckArea struct{ h *host.Host }

func (*hostCheckArea) Name() string { return "hostcheck" }

func (a *hostCheckArea) Register(r *host.Registry) error {
	a.h = r.Host()
	r.Handle(gen.MethodSystemPing, func(_ context.Context, _ *gen.Principal, decode func(any) error) (any, error) {
		p := new(gen.SystemPingParams)
		if err := decode(p); err != nil {
			return nil, err
		}
		return &gen.SystemPingResult{Nonce: "demo:" + p.Nonce}, nil
	})
	r.Topic(gen.TopicSystemTicks, r.Host().Bus().Source(gen.TopicSystemTicks, host.BusTopic{
		Key: func(*session.TopicRequest) (string, error) { return "", nil },
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			return &gen.SystemTicksSnapshot{Tick: 0}, nil
		},
	}))
	return nil
}

func (a *hostCheckArea) Step(_ context.Context, n int64) {
	a.h.Bus().Publish(gen.TopicSystemTicks, "", gen.EventKindSystemTickV1, &gen.SystemTick{Tick: n, At: a.h.Clock().Now()})
}
