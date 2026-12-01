//go:build darwin && cgo

package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/testsupport/perfwarn"
)

// realTempDir resolves /var -> /private/var: FSEvents reports real paths.
func realTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func startFSEvents(t *testing.T, opts Options) *Stream {
	t.Helper()
	s, err := Default().Watch(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	// FSEvents only reports changes made after the stream is running; give it a moment to arm.
	time.Sleep(200 * time.Millisecond)
	return s
}

// waitFor collects events until match returns true for one of them, failing after 10 s.
func waitFor(t *testing.T, s *Stream, what string, match func(Event) bool) ([]Event, Event) {
	t.Helper()
	var seen []Event
	deadline := time.After(10 * time.Second)
	for {
		select {
		case batch, ok := <-s.Events():
			if !ok {
				t.Fatalf("stream closed before %s; saw %v", what, seen)
			}
			for _, e := range batch {
				seen = append(seen, e)
				if match(e) {
					return seen, e
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s; saw %v", what, seen)
		}
	}
}

func writeFile(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFSEventsBackendInfo(t *testing.T) {
	b := Default()
	if b.Name() != "fsevents" || b.Available() != nil || !b.Capabilities().Replay {
		t.Fatalf("got %s %v %+v", b.Name(), b.Available(), b.Capabilities())
	}
}

func TestFSEventsFileEventsFlagsAndLatency(t *testing.T) {
	root := realTempDir(t)
	s := startFSEvents(t, Options{Roots: []string{root}})
	p := filepath.Join(root, "a.md")
	start := time.Now()
	writeFile(t, p)
	_, e := waitFor(t, s, "create a.md", func(e Event) bool { return e.Path == p })
	elapsed := time.Since(start)
	if !e.Flags.Has(ItemCreated|ItemIsFile) || e.ID == 0 || e.FileID == 0 {
		t.Fatalf("event %+v (%v): want Created|IsFile with an id and an inode", e, e.Flags)
	}
	t.Logf("create delivered after %v (latency %v), inode %d", elapsed, DefaultLatency, e.FileID)
	perfwarn.Check(t, "fsevents.create-delivery", elapsed, 2*time.Second)
	if got := s.Resume(); got.EventID < e.ID || len(got.Volumes) != 1 || got.Volumes[0] == "" {
		t.Fatalf("resume %+v after event id %d", got, e.ID)
	}
}

func TestFSEventsRenamePairsByInode(t *testing.T) {
	root := realTempDir(t)
	from := filepath.Join(root, "old.md")
	to := filepath.Join(root, "new.md")
	writeFile(t, from)
	s := startFSEvents(t, Options{Roots: []string{root}})
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	seen, e := waitFor(t, s, "rename to new.md", func(e Event) bool { return e.Path == to && e.Flags.Any(ItemRenamed) })
	var old *Event
	for i := range seen {
		if seen[i].Path == from && seen[i].Flags.Any(ItemRenamed) {
			old = &seen[i]
		}
	}
	if old == nil {
		_, o := waitFor(t, s, "rename from old.md", func(e Event) bool { return e.Path == from })
		old = &o
	}
	if e.RenameKey == 0 || old.RenameKey != e.RenameKey {
		t.Fatalf("rename halves not paired: from %+v to %+v", *old, e)
	}
}

func TestFSEventsExclusions(t *testing.T) {
	root := realTempDir(t)
	ex := filepath.Join(root, "node_modules")
	if err := os.Mkdir(ex, 0o700); err != nil {
		t.Fatal(err)
	}
	s := startFSEvents(t, Options{Roots: []string{root}, Exclusions: []string{ex}})
	writeFile(t, filepath.Join(ex, "big.js"))
	sentinel := filepath.Join(root, "sentinel.md")
	writeFile(t, sentinel)
	seen, _ := waitFor(t, s, "sentinel", func(e Event) bool { return e.Path == sentinel })
	for _, e := range seen {
		if under(e.Path, ex) && e.Path != ex {
			t.Fatalf("event inside an exclusion: %+v", e)
		}
	}
}

func TestFSEventsReplaySinceLastID(t *testing.T) {
	root := realTempDir(t)
	s := startFSEvents(t, Options{Roots: []string{root}})
	first := filepath.Join(root, "first.md")
	writeFile(t, first)
	waitFor(t, s, "first.md", func(e Event) bool { return e.Path == first })
	resume := s.Resume()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Changes while nobody watches.
	missed := filepath.Join(root, "missed.md")
	writeFile(t, missed)
	time.Sleep(300 * time.Millisecond)

	s2, err := Default().Watch(t.Context(), Options{Roots: []string{root}, Since: &resume})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s2.Close() })
	seen, _ := waitFor(t, s2, "HistoryDone", func(e Event) bool { return e.Flags.Any(HistoryDone) })
	var got bool
	for _, e := range seen {
		if e.Flags.Any(ReplayUnavailable) {
			t.Fatalf("replay refused: %+v", e)
		}
		if e.Path == missed && e.Flags.Has(ItemCreated) {
			got = true
		}
		if e.ID != 0 && e.ID < resume.EventID && !e.Flags.Any(HistoryDone) {
			t.Fatalf("replayed an event from before the resume id %d: %+v", resume.EventID, e)
		}
	}
	if !got {
		t.Fatalf("missed.md not replayed; saw %v", seen)
	}
}

func TestFSEventsReplayRefusedOnOtherVolume(t *testing.T) {
	root := realTempDir(t)
	since := Resume{EventID: 42, Volumes: []string{"00000000-0000-0000-0000-000000000000"}}
	s, err := Default().Watch(t.Context(), Options{Roots: []string{root}, Since: &since})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	_, e := waitFor(t, s, "ReplayUnavailable", func(e Event) bool { return e.Flags.Any(ReplayUnavailable) })
	if e.Path != root || !e.Flags.Has(MustScanSubDirs) {
		t.Fatalf("got %+v", e)
	}
}

func TestFSEventsRootChanged(t *testing.T) {
	parent := realTempDir(t)
	root := filepath.Join(parent, "repo")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	s := startFSEvents(t, Options{Roots: []string{root}})
	if err := os.Rename(root, filepath.Join(parent, "moved")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, "RootChanged", func(e Event) bool { return e.Flags.Any(RootChanged) })
}

func TestFSEventsCloseIsIdempotentAndClosesEvents(t *testing.T) {
	root := realTempDir(t)
	s := startFSEvents(t, Options{Roots: []string{root}})
	writeFile(t, filepath.Join(root, "unread.md"))
	time.Sleep(300 * time.Millisecond) // a batch is now pending and nobody reads it
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for range s.Events() {
		t.Fatal("batch delivered after Close")
	}
}

// TestFSEventsBatchSpacingFollowsLatency is the evidence for the 0.1 s stream latency: writes 30 ms apart arrive in
// batches spaced by about the latency, not one per write and not one second apart.
func TestFSEventsBatchSpacingFollowsLatency(t *testing.T) {
	root := realTempDir(t)
	s := startFSEvents(t, Options{Roots: []string{root}})
	go func() {
		for i := range 10 {
			_ = os.WriteFile(filepath.Join(root, "f"+string(rune('a'+i))+".md"), []byte("x"), 0o600)
			time.Sleep(30 * time.Millisecond)
		}
	}()
	var stamps []time.Time
	seen := map[string]bool{}
	deadline := time.After(10 * time.Second)
	for len(seen) < 10 {
		select {
		case batch, ok := <-s.Events():
			if !ok {
				t.Fatal("stream closed early")
			}
			stamps = append(stamps, time.Now())
			for _, e := range batch {
				seen[e.Path] = true
			}
		case <-deadline:
			t.Fatalf("saw %d of 10 files in %d batches", len(seen), len(stamps))
		}
	}
	if len(stamps) >= 10 {
		t.Fatalf("%d batches for 10 writes: no batching", len(stamps))
	}
	// Receive-side timestamps jitter on a loaded machine (a late batch is followed by a quick one), so the
	// spacing is only a recorded PERF-WARN, never a failure.
	for i := 2; i < len(stamps); i++ {
		gap := stamps[i].Sub(stamps[i-1])
		t.Logf("batch %d after %v", i, gap)
		perfwarn.Within(t, "fsevents.batch-gap", gap, 70*time.Millisecond, time.Second)
	}
	if len(stamps) > 2 {
		mean := stamps[len(stamps)-1].Sub(stamps[1]) / time.Duration(len(stamps)-2)
		perfwarn.Within(t, "fsevents.mean-batch-spacing", mean, DefaultLatency/2, 2*time.Second)
	}
}
