package daemon

import (
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// A thousand reports in ten seconds of (fake) time publish a few dozen events, not a thousand; the status always
// holds the latest counts, and every event carries honest counts.
func TestProgressEventsAreThrottledAndCarryCounts(t *testing.T) {
	t.Parallel()
	d := &Daemon{events: newEvents()}
	rt := &RepoRuntime{
		d: d, ctx: context.Background(), changed: make(chan struct{}),
		status: kit.Status{State: kit.StateIndexing, Phase: PhaseCold},
	}
	at := time.Unix(1000, 0)
	rt.gate.now = func() time.Time { return at }
	l := d.events.Listen(gen.TopicIndexProgress, rt.id.String())
	defer l.Close()

	const reports = 1000
	for i := 1; i <= reports; i++ {
		at = at.Add(10 * time.Millisecond)
		rt.onProgress(pipeline.Progress{Phase: pipeline.PhaseParse, Done: int64(i), Total: reports})
	}
	if st := rt.Status(); st.Done != reports || st.Total != reports || st.Phase != string(gen.IndexPhaseParse) {
		t.Fatalf("status = %+v, want the last report held (done %d of %d, phase parse)", st, reports, reports)
	}
	rt.onProgress(pipeline.Progress{Phase: pipeline.PhaseDerive})

	var got []*gen.IndexProgress
	for drained := false; !drained; {
		select {
		case ev := <-l.C():
			got = append(got, ev.Data.(*gen.IndexProgress))
		default:
			drained = true
		}
	}
	// Ten seconds at one event per 250 ms is 40 events, plus the first of the phase and the phase change.
	if len(got) < 10 || len(got) > 45 {
		t.Fatalf("%d events for %d reports over 10 s, want about 40", len(got), reports)
	}
	prev := int64(0)
	for _, p := range got[:len(got)-1] {
		if p.Phase != gen.IndexPhaseParse || p.Total != reports || p.Done < prev || p.Done > p.Total {
			t.Fatalf("event %+v after done=%d: want parse counts, climbing, within the total", p, prev)
		}
		prev = p.Done
	}
	if last := got[len(got)-1]; last.Phase != gen.IndexPhaseDerive {
		t.Fatalf("last event %+v: a phase change is published at once, even inside the interval", last)
	}
}

// Every pipeline phase is a protocol phase word, because the daemon sends them as they are.
func TestPipelinePhasesAreProtocolPhases(t *testing.T) {
	t.Parallel()
	for _, ph := range []pipeline.Phase{pipeline.PhaseIdentify, pipeline.PhaseParse, pipeline.PhaseDerive} {
		if !gen.IndexPhase(ph).Known() {
			t.Errorf("pipeline phase %q is not a protocol IndexPhase", ph)
		}
	}
}

// A report after the job ended (status idle) changes nothing and publishes nothing.
func TestLateProgressIsDropped(t *testing.T) {
	t.Parallel()
	d := &Daemon{events: newEvents()}
	rt := &RepoRuntime{d: d, ctx: context.Background(), changed: make(chan struct{}), status: kit.Status{State: kit.StateIdle}}
	l := d.events.Listen(gen.TopicIndexProgress, rt.id.String())
	defer l.Close()
	rt.onProgress(pipeline.Progress{Phase: pipeline.PhaseParse, Done: 3, Total: 9})
	select {
	case ev := <-l.C():
		t.Fatalf("an event after idle: %+v", ev)
	default:
	}
	if st := rt.Status(); st.Done != 0 || st.State != kit.StateIdle {
		t.Fatalf("status = %+v, want untouched", st)
	}
}
