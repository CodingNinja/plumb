//go:build linux

package watch

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Compile-time checks that the translator's mask bits match the kernel's: each index is out of range unless equal.
var (
	_ = [1]struct{}{}[inModify^unix.IN_MODIFY]
	_ = [1]struct{}{}[inAttrib^unix.IN_ATTRIB]
	_ = [1]struct{}{}[inCloseWrite^unix.IN_CLOSE_WRITE]
	_ = [1]struct{}{}[inMovedFrom^unix.IN_MOVED_FROM]
	_ = [1]struct{}{}[inMovedTo^unix.IN_MOVED_TO]
	_ = [1]struct{}{}[inCreate^unix.IN_CREATE]
	_ = [1]struct{}{}[inDelete^unix.IN_DELETE]
	_ = [1]struct{}{}[inDeleteSelf^unix.IN_DELETE_SELF]
	_ = [1]struct{}{}[inMoveSelf^unix.IN_MOVE_SELF]
	_ = [1]struct{}{}[inUnmount^unix.IN_UNMOUNT]
	_ = [1]struct{}{}[inQOverflow^unix.IN_Q_OVERFLOW]
	_ = [1]struct{}{}[inIgnored^unix.IN_IGNORED]
	_ = [1]struct{}{}[inOnlyDir^unix.IN_ONLYDIR]
	_ = [1]struct{}{}[inDontFollow^unix.IN_DONT_FOLLOW]
	_ = [1]struct{}{}[inExclUnlink^unix.IN_EXCL_UNLINK]
	_ = [1]struct{}{}[inIsDir^unix.IN_ISDIR]
	_ = [1]struct{}{}[inotifyHeader-unix.SizeofInotifyEvent]
)

func newDefault() Backend { return inotifyBackend{} }

type inotifyBackend struct{}

func (inotifyBackend) Name() string { return "inotify" }

func (inotifyBackend) Available() error { return nil }

// Capabilities: no replay (a full reconcile replaces it), no inodes, and symlinks are reported as files.
func (inotifyBackend) Capabilities() Capabilities {
	return Capabilities{PerFileEdit: true}
}

func (inotifyBackend) Watch(ctx context.Context, opts Options) (*Stream, error) {
	opts, err := normalize(opts)
	if err != nil {
		return nil, err
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("watch: inotify_init1: %w", err)
	}
	// A non-blocking fd makes os.File pollable, so Close unblocks the reader.
	f := os.NewFile(uintptr(fd), "inotify")
	rc, err := f.SyscallConn()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("watch: inotify SyscallConn: %w", err)
	}
	// Control holds a reference on the fd and fails once f is closed, so a late call can never reach a reused fd number.
	add := func(dir string) (int32, error) {
		var wd int
		var aerr error
		if cerr := rc.Control(func(fd uintptr) { wd, aerr = unix.InotifyAddWatch(int(fd), dir, inotifyMask) }); cerr != nil {
			return 0, fmt.Errorf("watch: inotify_add_watch %s: %w", dir, cerr)
		}
		err := aerr
		if err != nil {
			return 0, fmt.Errorf("watch: inotify_add_watch %s: %w", dir, err)
		}
		return int32(wd), nil //nolint:gosec // G115: watch descriptors are small non-negative ints
	}
	tree := newInotifyTree(opts.Roots, opts.Exclusions)
	var first []Event
	if opts.Since != nil {
		first = replayUnavailable(opts.Roots)
	}
	for _, r := range opts.Roots {
		evs := tree.watchTree(r, true, add)
		for _, e := range evs {
			if e.Flags.Any(RootChanged) && e.Path == r {
				_ = f.Close()
				return nil, fmt.Errorf("watch: cannot watch root %s", r)
			}
		}
		first = append(first, evs...)
	}

	b := newBatcher(opts.Latency, opts.Roots, 0)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		b.push(first)
		buf := make([]byte, 64<<10)
		for {
			n, err := f.Read(buf)
			if err != nil {
				if !errors.Is(err, os.ErrClosed) {
					b.push(rootsEvents(opts.Roots, MustScanSubDirs|KernelDropped))
				}
				return
			}
			recs, perr := parseInotify(buf[:n])
			evs, gone := tree.translate(recs, add)
			if perr != nil {
				evs = append(evs, rootsEvents(opts.Roots, MustScanSubDirs|KernelDropped)...)
			}
			for _, wd := range gone {
				_ = rc.Control(func(fd uintptr) {
					_, _ = unix.InotifyRmWatch(int(fd), uint32(wd)) //nolint:gosec // G115: wd came from inotify_add_watch
				})
			}
			if !b.push(evs) {
				return
			}
		}
	}()
	stop := func() {
		_ = f.Close()
		<-loopDone
	}
	return newStream(ctx, b, make([]string, len(opts.Roots)), stop), nil
}
