//go:build windows

package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/windows"
)

// Compile-time checks that the translator's action values match winnt.h.
var (
	_ = [1]struct{}{}[fileActionAdded^windows.FILE_ACTION_ADDED]
	_ = [1]struct{}{}[fileActionRemoved^windows.FILE_ACTION_REMOVED]
	_ = [1]struct{}{}[fileActionModified^windows.FILE_ACTION_MODIFIED]
	_ = [1]struct{}{}[fileActionRenamedOld^windows.FILE_ACTION_RENAMED_OLD_NAME]
	_ = [1]struct{}{}[fileActionRenamedNew^windows.FILE_ACTION_RENAMED_NEW_NAME]
)

// rdcwBufferSize is the documented maximum for network shares; using it everywhere keeps behaviour uniform.
const rdcwBufferSize = 64 << 10

const rdcwFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_ATTRIBUTES | windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE |
	windows.FILE_NOTIFY_CHANGE_CREATION | windows.FILE_NOTIFY_CHANGE_SECURITY

func newDefault() Backend { return rdcwBackend{} }

type rdcwBackend struct{}

func (rdcwBackend) Name() string { return "rdcw" }

func (rdcwBackend) Available() error { return nil }

// Capabilities: no replay (a full reconcile replaces it; the USN journal is a later option), no inodes, and removed
// items have no type. Exclusions are applied by us after the fact.
func (rdcwBackend) Capabilities() Capabilities { return Capabilities{PerFileEdit: true} }

type rdcwRoot struct {
	t    rdcwTranslator
	dir  windows.Handle
	done windows.Handle // signalled by the read's completion
	buf  []byte         // heap buffers owned for the root's lifetime; the kernel writes them while a read is pending
	ov   *windows.Overlapped
}

func (rdcwBackend) Watch(ctx context.Context, opts Options) (*Stream, error) {
	opts, err := normalize(opts)
	if err != nil {
		return nil, err
	}
	stopEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("watch: CreateEvent: %w", err)
	}
	roots := make([]*rdcwRoot, 0, len(opts.Roots))
	cleanup := func() {
		for _, r := range roots {
			_ = windows.CloseHandle(r.dir)
			_ = windows.CloseHandle(r.done)
		}
		_ = windows.CloseHandle(stopEv)
	}
	for _, root := range opts.Roots {
		r, err := openRDCWRoot(root, opts.Exclusions)
		if err != nil {
			cleanup()
			return nil, err
		}
		roots = append(roots, r)
	}

	b := newBatcher(opts.Latency, opts.Roots, 0)
	if opts.Since != nil {
		b.push(replayUnavailable(opts.Roots))
	}
	var wg sync.WaitGroup
	for _, r := range roots {
		wg.Go(func() { r.loop(b, stopEv) })
	}
	stop := func() {
		_ = windows.SetEvent(stopEv)
		wg.Wait()
		cleanup()
	}
	return newStream(ctx, b, make([]string, len(opts.Roots)), stop), nil
}

func openRDCWRoot(root string, exclusions []string) (*rdcwRoot, error) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil, fmt.Errorf("watch: root %q: %w", root, err)
	}
	dir, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, fmt.Errorf("watch: open root %s: %w", root, err)
	}
	done, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(dir)
		return nil, fmt.Errorf("watch: CreateEvent: %w", err)
	}
	return &rdcwRoot{t: rdcwTranslator{root: root, exclusions: exclusions}, dir: dir, done: done, buf: make([]byte, rdcwBufferSize), ov: new(windows.Overlapped)}, nil
}

// loop issues one overlapped ReadDirectoryChangesW at a time until stopEv is signalled or the root goes away.
func (r *rdcwRoot) loop(b *batcher, stopEv windows.Handle) {
	buf, ov := r.buf, r.ov // heap fields owned by the root: the kernel writes them asynchronously, so they must not live on a movable goroutine stack
	for {
		*ov = windows.Overlapped{HEvent: r.done}
		_ = windows.ResetEvent(r.done)
		if err := windows.ReadDirectoryChanges(r.dir, &buf[0], uint32(len(buf)), true, rdcwFilter, nil, ov, 0); err != nil {
			b.push([]Event{{Path: r.t.root, Flags: RootChanged}})
			return
		}
		which, err := windows.WaitForMultipleObjects([]windows.Handle{r.done, stopEv}, false, windows.INFINITE)
		if err != nil || which != windows.WAIT_OBJECT_0 {
			var n uint32
			_ = windows.CancelIoEx(r.dir, ov)
			_ = windows.GetOverlappedResult(r.dir, ov, &n, true)
			return
		}
		var n uint32
		err = windows.GetOverlappedResult(r.dir, ov, &n, false)
		switch {
		case errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) || (err == nil && n == 0):
			b.push(r.t.overflow())
		case err != nil:
			b.push([]Event{{Path: r.t.root, Flags: RootChanged}})
			return
		default:
			recs, perr := parseRDCW(buf[:n])
			evs := r.t.translate(recs)
			if perr != nil {
				evs = append(evs, r.t.overflow()...)
			}
			for i := range evs {
				if !evs[i].Flags.Any(ItemRemoved) {
					if fi, err := os.Lstat(evs[i].Path); err == nil {
						evs[i].Flags |= typeFlags(fi.Mode())
					}
				}
			}
			if !b.push(evs) {
				return
			}
		}
	}
}
