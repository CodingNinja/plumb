package volumes

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
)

func target(t *testing.T) change.Target {
	t.Helper()
	root := t.TempDir()
	return change.Target{Repo: ids.ID{}, Roots: []string{root}}
}

func recv(ch <-chan change.Job) (change.Job, bool) {
	select {
	case j, ok := <-ch:
		return j, ok
	default:
		return change.Job{}, false
	}
}

func TestPollingCadence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := &PollingSource{Clock: clock.System{}}
		sub, err := src.Watch(context.Background(), target(t))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = sub.Close() }()

		time.Sleep(change.PollInterval - time.Second)
		synctest.Wait()
		if _, ok := recv(sub.Jobs()); ok {
			t.Fatal("job before the first interval")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		j, ok := recv(sub.Jobs())
		if !ok || j.Kind != change.Fast || j.Lane != change.P2 || len(j.Paths) != 0 || j.Worktree != "" {
			t.Fatalf("first job = %+v, %v; want a whole-repository fast job", j, ok)
		}
		if _, ok := recv(sub.Jobs()); ok {
			t.Fatal("two jobs in one interval")
		}
		time.Sleep(change.PollInterval)
		synctest.Wait()
		if _, ok := recv(sub.Jobs()); !ok {
			t.Fatal("no job after the second interval")
		}
	})
}

func TestPollingCoalescesWhenConsumerIsSlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sub, err := (&PollingSource{Clock: clock.System{}, Interval: time.Second}).Watch(context.Background(), target(t))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Second)
		synctest.Wait()
		n := 0
		for {
			if _, ok := recv(sub.Jobs()); !ok {
				break
			}
			n++
		}
		if n != jobBuffer {
			t.Errorf("buffered %d jobs, want %d", n, jobBuffer)
		}
		_ = sub.Close()
	})
}

func TestPollingTriggersAndClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sub, err := (&PollingSource{Clock: clock.System{}}).Watch(context.Background(), target(t))
		if err != nil {
			t.Fatal(err)
		}
		sub.Trigger(change.Wake)
		sub.Trigger(change.Daily)
		sub.Trigger(change.Trigger("bogus"))
		if j, _ := recv(sub.Jobs()); j.Kind != change.Fast {
			t.Errorf("wake job = %q", j.Kind)
		}
		if j, _ := recv(sub.Jobs()); j.Kind != change.Deep {
			t.Errorf("daily job = %q", j.Kind)
		}
		if _, ok := recv(sub.Jobs()); ok {
			t.Error("unknown trigger produced a job")
		}
		if cp := sub.Checkpoint(); cp.EventID != 0 || cp.Volumes != nil {
			t.Error("polling has no checkpoint")
		}
		if err := sub.Close(); err != nil {
			t.Fatal(err)
		}
		if err := sub.Close(); err != nil {
			t.Fatal("second Close:", err)
		}
		sub.Trigger(change.Wake) // after Close: must not panic
		if _, open := <-sub.Jobs(); open {
			t.Error("Jobs not closed after Close")
		}
		time.Sleep(10 * change.PollInterval)
	})
}

func TestPollingStopsWithContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		sub, err := (&PollingSource{Clock: clock.System{}}).Watch(ctx, target(t))
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		synctest.Wait()
		if _, open := <-sub.Jobs(); open {
			t.Error("Jobs not closed after the context ended")
		}
	})
}

func TestPollingRejectsBadTargets(t *testing.T) {
	src := &PollingSource{Clock: clock.System{}}
	ctx := context.Background()
	if _, err := src.Watch(ctx, change.Target{}); err == nil {
		t.Error("no roots: want an error")
	}
	if _, err := src.Watch(ctx, change.Target{Roots: []string{"rel/path"}}); err == nil {
		t.Error("relative root: want an error")
	}
	tgt := target(t)
	tgt.Exclusions = make([]string, change.MaxExclusions+1)
	if _, err := src.Watch(ctx, tgt); err == nil {
		t.Error("too many exclusions: want an error")
	}
	if _, err := (&PollingSource{}).Watch(ctx, target(t)); err == nil {
		t.Error("no clock: want an error")
	}
}
