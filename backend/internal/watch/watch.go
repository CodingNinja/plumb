package watch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"
)

// DefaultLatency is the §10.1 delivery latency: events are held this long after the first one of a batch.
const DefaultLatency = 100 * time.Millisecond

// MaxExclusions is the FSEventStreamSetExclusionPaths limit; every backend enforces it so behaviour matches.
const MaxExclusions = 8

// maxPending caps the events one undelivered batch holds; past it the batch collapses to one MustScanSubDirs per root.
const maxPending = 1 << 16

var (
	// ErrUnavailable: this backend cannot run in this build (for example FSEvents without cgo).
	ErrUnavailable = errors.New("watch: backend unavailable in this build")
	// ErrBadOptions: Options failed validation.
	ErrBadOptions = errors.New("watch: bad options")
)

// Event is one file-level change.
type Event struct {
	// Path is absolute and uses the OS separator. For stream-level flags it is the affected root or subtree.
	Path  string
	Flags Flags
	// ID is the FSEvents event id (0 on other backends).
	ID uint64
	// FileID is the inode reported by FSEvents extended data (0 when unknown).
	FileID uint64
	// RenameKey pairs the two halves of a rename inside one batch: both events carry ItemRenamed and the same
	// non-zero key. It is the inode on macOS, the inotify cookie on Linux and a per-stream counter on Windows.
	RenameKey uint64
}

// Resume is what the consumer persists (repositories.fsevents_last_id plus the volume identity) to replay on the
// next start.
type Resume struct {
	// EventID is the last event id delivered to the consumer (or the system id at start when nothing arrived).
	EventID uint64
	// Volumes holds the FSEvents volume UUID of each root, in Options.Roots order. A change means no replay.
	Volumes []string
}

// Options configure one stream.
type Options struct {
	// Roots are absolute directories: the main worktree, linked worktrees and the git common dir if outside them.
	Roots []string
	// Exclusions are absolute directories under a root that produce no events (at most MaxExclusions).
	Exclusions []string
	// Latency defaults to DefaultLatency.
	Latency time.Duration
	// Since, when non-nil, asks for a replay of events after Since.EventID. A backend that cannot replay delivers
	// ReplayUnavailable|MustScanSubDirs for each root first.
	Since *Resume
}

// Capabilities say what a backend can deliver, so callers can plan reconciles.
type Capabilities struct {
	Replay      bool // sinceWhen replay across restarts
	FileIDs     bool // Event.FileID is filled
	KnowsType   bool // every item event carries ItemIsFile, ItemIsDir or ItemIsSymlink
	Exclusions  bool // exclusions are applied by the OS (otherwise by us)
	PerFileEdit bool // edits are reported per file, not only per directory
}

// Backend is one OS notification mechanism.
type Backend interface {
	// Name is a short identifier: "fsevents", "inotify", "rdcw" or "none".
	Name() string
	// Available returns nil if Watch can work in this build, else an error wrapping ErrUnavailable.
	Available() error
	Capabilities() Capabilities
	// Watch starts a stream. Events arrive on Stream.Events until Close or until ctx is done.
	Watch(ctx context.Context, opts Options) (*Stream, error)
}

// Default returns the backend for this OS and build.
func Default() Backend { return newDefault() }

// Stream delivers batches of events. Batches are never empty.
type Stream struct {
	b       *batcher
	volumes []string
	stop    func()
	once    sync.Once
}

// Events delivers batches in order. The channel is closed after Close.
func (s *Stream) Events() <-chan []Event { return s.b.out }

// Resume reports what to persist for a replay on the next start.
func (s *Stream) Resume() Resume {
	return Resume{EventID: s.b.lastID.Load(), Volumes: append([]string(nil), s.volumes...)}
}

// Close stops the OS source, then the batcher. It is safe to call more than once and from any goroutine.
func (s *Stream) Close() error {
	s.once.Do(func() {
		s.stop()
		s.b.close()
	})
	return nil
}

// newStream wires a source to a batcher; stop must guarantee no push happens after it returns.
func newStream(ctx context.Context, b *batcher, volumes []string, stop func()) *Stream {
	s := &Stream{b: b, volumes: volumes, stop: stop}
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-b.done:
		}
	}()
	return s
}

// normalize validates opts and returns a copy with cleaned paths and the default latency.
func normalize(opts Options) (Options, error) {
	if len(opts.Roots) == 0 {
		return opts, fmt.Errorf("%w: no roots", ErrBadOptions)
	}
	if len(opts.Exclusions) > MaxExclusions {
		return opts, fmt.Errorf("%w: %d exclusions, at most %d", ErrBadOptions, len(opts.Exclusions), MaxExclusions)
	}
	out := opts
	out.Roots = make([]string, len(opts.Roots))
	for i, r := range opts.Roots {
		if !filepath.IsAbs(r) {
			return opts, fmt.Errorf("%w: root %q is not absolute", ErrBadOptions, r)
		}
		out.Roots[i] = filepath.Clean(r)
	}
	out.Exclusions = make([]string, len(opts.Exclusions))
	for i, e := range opts.Exclusions {
		if !filepath.IsAbs(e) {
			return opts, fmt.Errorf("%w: exclusion %q is not absolute", ErrBadOptions, e)
		}
		out.Exclusions[i] = filepath.Clean(e)
	}
	if out.Latency < 0 {
		return opts, fmt.Errorf("%w: negative latency", ErrBadOptions)
	}
	if out.Latency == 0 {
		out.Latency = DefaultLatency
	}
	return out, nil
}

// replayUnavailable is the first batch of a stream whose replay was asked for and cannot be given.
func replayUnavailable(roots []string) []Event {
	return rootsEvents(roots, ReplayUnavailable|MustScanSubDirs)
}

// rootsEvents is one event with flags f for each root.
func rootsEvents(roots []string, f Flags) []Event {
	evs := make([]Event, len(roots))
	for i, r := range roots {
		evs[i] = Event{Path: r, Flags: f}
	}
	return evs
}

// typeFlags classifies an Lstat result for backends whose events do not say what the item is.
func typeFlags(m fs.FileMode) Flags {
	switch {
	case m&fs.ModeSymlink != 0:
		return ItemIsSymlink
	case m.IsDir():
		return ItemIsDir
	default:
		return ItemIsFile
	}
}

// under reports whether p is dir or inside it.
func under(p, dir string) bool {
	if len(p) < len(dir) || p[:len(dir)] != dir {
		return false
	}
	return len(p) == len(dir) || p[len(dir)] == filepath.Separator || dir[len(dir)-1] == filepath.Separator
}

// excluded reports whether p is inside one of the exclusions.
func excluded(p string, exclusions []string) bool {
	for _, e := range exclusions {
		if under(p, e) {
			return true
		}
	}
	return false
}
