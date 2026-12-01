package changesource_test

import (
	"context"
	"crypto/rand"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/watch"
	"plumb.app/backend/internal/watch/changesource"
)

// fakeBackend counts Watch calls and fails them (or reports itself unavailable).
type fakeBackend struct {
	unavailable bool
	watchCalls  int
}

func (f *fakeBackend) Name() string { return "fake" }
func (f *fakeBackend) Available() error {
	if f.unavailable {
		return watch.ErrUnavailable
	}
	return nil
}
func (f *fakeBackend) Capabilities() watch.Capabilities { return watch.Capabilities{} }
func (f *fakeBackend) Watch(context.Context, watch.Options) (*watch.Stream, error) {
	f.watchCalls++
	return nil, errors.New("fake backend failure")
}

// pollsAfterInterval checks that sub emits one fast P2 job per change.PollInterval of the (synctest) clock.
func pollsAfterInterval(t *testing.T, sub change.Subscription) {
	t.Helper()
	synctest.Wait()
	select {
	case j := <-sub.Jobs():
		t.Fatalf("job before the interval: %+v", j)
	default:
	}
	time.Sleep(change.PollInterval)
	synctest.Wait()
	select {
	case j := <-sub.Jobs():
		if j.Kind != change.Fast || j.Lane != change.P2 || j.Repo != testRepo {
			t.Errorf("job = %+v", j)
		}
	default:
		t.Fatal("no polling job after the interval")
	}
}

func TestFallsBackToPolling(t *testing.T) {
	root := t.TempDir()
	cases := map[string]struct {
		backend *fakeBackend
		volume  repo.VolumeKind
		started bool // whether the native backend is expected to be asked
	}{
		"network volume":      {&fakeBackend{}, repo.VolumeNetwork, false},
		"backend unavailable": {&fakeBackend{unavailable: true}, repo.VolumeLocal, false},
		"backend error":       {&fakeBackend{}, repo.VolumeLocal, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				src := &changesource.Source{Clock: clock.System{}, Backend: c.backend}
				sub, err := src.Watch(t.Context(), change.Target{Repo: testRepo, Roots: []string{root}, Volume: c.volume})
				if err != nil {
					t.Fatal(err)
				}
				if (c.backend.watchCalls > 0) != c.started {
					t.Errorf("backend Watch calls = %d, started = %v", c.backend.watchCalls, c.started)
				}
				pollsAfterInterval(t, sub)
				if err := sub.Close(); err != nil {
					t.Fatal(err)
				}
				if _, ok := <-sub.Jobs(); ok {
					t.Error("jobs not closed")
				}
			})
		})
	}
}

func TestNetworkVolumeLeaksNoGoroutine(t *testing.T) {
	root := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		src := &changesource.Source{Clock: clock.System{}, Backend: &fakeBackend{}}
		sub, err := src.Watch(t.Context(), change.Target{Repo: testRepo, Roots: []string{root}, Volume: repo.VolumeNetwork})
		if err != nil {
			t.Fatal(err)
		}
		_ = sub.Close()
		// synctest.Test fails if a goroutine of the bubble is still alive when the function returns.
		_ = runtime.NumGoroutine()
	})
}

var testRepo = ids.NewV7(clock.System{}, rand.Reader).New()
