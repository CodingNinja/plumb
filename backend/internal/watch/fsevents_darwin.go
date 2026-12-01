//go:build darwin && cgo

package watch

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdint.h>
#include <stdlib.h>

extern void plumbWatchDeliver(uintptr_t handle, size_t n, char **paths, uint32_t *flags, uint64_t *ids, uint64_t *inodes);

static void plumb_fsevents_cb(ConstFSEventStreamRef ref, void *info, size_t n, void *eventPaths,
                              const FSEventStreamEventFlags flags[], const FSEventStreamEventId ids[]) {
	(void)ref;
	CFArrayRef arr = (CFArrayRef)eventPaths;
	char **paths = calloc(n ? n : 1, sizeof(char *));
	uint32_t *fl = calloc(n ? n : 1, sizeof(uint32_t));
	uint64_t *id = calloc(n ? n : 1, sizeof(uint64_t));
	uint64_t *ino = calloc(n ? n : 1, sizeof(uint64_t));
	if (paths == NULL || fl == NULL || id == NULL || ino == NULL) {
		free(paths); free(fl); free(id); free(ino);
		plumbWatchDeliver((uintptr_t)info, 0, NULL, NULL, NULL, NULL);
		return;
	}
	for (size_t i = 0; i < n; i++) {
		fl[i] = (uint32_t)flags[i];
		id[i] = (uint64_t)ids[i];
		CFDictionaryRef d = (CFDictionaryRef)CFArrayGetValueAtIndex(arr, (CFIndex)i);
		CFStringRef p = (CFStringRef)CFDictionaryGetValue(d, kFSEventStreamEventExtendedDataPathKey);
		CFNumberRef f = (CFNumberRef)CFDictionaryGetValue(d, kFSEventStreamEventExtendedFileIDKey);
		if (p != NULL) {
			CFIndex len = CFStringGetMaximumSizeOfFileSystemRepresentation(p);
			char *buf = malloc((size_t)len);
			if (buf != NULL && CFStringGetFileSystemRepresentation(p, buf, len)) {
				paths[i] = buf;
			} else {
				free(buf);
				fl[i] |= kFSEventStreamEventFlagUserDropped;
			}
		}
		if (f != NULL) {
			int64_t v = 0;
			if (CFNumberGetValue(f, kCFNumberSInt64Type, &v)) {
				ino[i] = (uint64_t)v;
			}
		}
	}
	plumbWatchDeliver((uintptr_t)info, n, paths, fl, id, ino);
	for (size_t i = 0; i < n; i++) {
		free(paths[i]);
	}
	free(paths); free(fl); free(id); free(ino);
}

typedef struct {
	FSEventStreamRef stream;
	dispatch_queue_t queue;
	int rc;
} plumb_stream;

static CFArrayRef plumb_paths(char **p, int n) {
	CFMutableArrayRef arr = CFArrayCreateMutable(NULL, n, &kCFTypeArrayCallBacks);
	if (arr == NULL) {
		return NULL;
	}
	for (int i = 0; i < n; i++) {
		CFStringRef s = CFStringCreateWithFileSystemRepresentation(NULL, p[i]);
		if (s == NULL) {
			CFRelease(arr);
			return NULL;
		}
		CFArrayAppendValue(arr, s);
		CFRelease(s);
	}
	return arr;
}

// rc is 0 on success, 1 for bad paths, 2 when the stream cannot be created, 3 for bad exclusions, 4 when the
// stream does not start.
static plumb_stream plumb_fsevents_start(uintptr_t handle, char **roots, int nroots, char **excl, int nexcl,
                                         uint64_t since, double latency) {
	plumb_stream out = {NULL, NULL, 0};
	CFArrayRef paths = plumb_paths(roots, nroots);
	if (paths == NULL) {
		out.rc = 1;
		return out;
	}
	FSEventStreamContext ctx = {0, (void *)handle, NULL, NULL, NULL};
	FSEventStreamCreateFlags flags = kFSEventStreamCreateFlagFileEvents | kFSEventStreamCreateFlagWatchRoot |
	                                 kFSEventStreamCreateFlagUseCFTypes | kFSEventStreamCreateFlagUseExtendedData;
	FSEventStreamRef s = FSEventStreamCreate(NULL, plumb_fsevents_cb, &ctx, paths, (FSEventStreamEventId)since,
	                                         (CFTimeInterval)latency, flags);
	CFRelease(paths);
	if (s == NULL) {
		out.rc = 2;
		return out;
	}
	if (nexcl > 0) {
		CFArrayRef ex = plumb_paths(excl, nexcl);
		Boolean ok = ex != NULL && FSEventStreamSetExclusionPaths(s, ex);
		if (ex != NULL) {
			CFRelease(ex);
		}
		if (!ok) {
			FSEventStreamRelease(s);
			out.rc = 3;
			return out;
		}
	}
	dispatch_queue_t q = dispatch_queue_create("app.plumb.watch.fsevents", DISPATCH_QUEUE_SERIAL);
	FSEventStreamSetDispatchQueue(s, q);
	if (!FSEventStreamStart(s)) {
		FSEventStreamInvalidate(s);
		FSEventStreamRelease(s);
		dispatch_release(q);
		out.rc = 4;
		return out;
	}
	out.stream = s;
	out.queue = q;
	return out;
}

static void plumb_noop(void *ctx) { (void)ctx; }

// After this returns no callback is running or will run.
static void plumb_fsevents_stop(plumb_stream p) {
	FSEventStreamStop(p.stream);
	FSEventStreamInvalidate(p.stream);
	dispatch_sync_f(p.queue, NULL, plumb_noop);
	FSEventStreamRelease(p.stream);
	dispatch_release(p.queue);
}

// Writes the volume UUID of dev into buf; returns 0 on success.
static int plumb_volume_uuid(dev_t dev, char *buf, CFIndex n) {
	CFUUIDRef u = FSEventsCopyUUIDForDevice(dev);
	if (u == NULL) {
		return 1;
	}
	CFStringRef s = CFUUIDCreateString(NULL, u);
	CFRelease(u);
	if (s == NULL) {
		return 2;
	}
	Boolean ok = CFStringGetCString(s, buf, n, kCFStringEncodingUTF8);
	CFRelease(s);
	return ok ? 0 : 3;
}
*/
import "C"

import (
	"context"
	"fmt"
	"runtime/cgo"
	"syscall"
	"unsafe"
)

// Compile-time checks that our Flags share FSEvents' bit values: each index is out of range unless they match.
var (
	_ = [1]struct{}{}[MustScanSubDirs^C.kFSEventStreamEventFlagMustScanSubDirs]
	_ = [1]struct{}{}[UserDropped^C.kFSEventStreamEventFlagUserDropped]
	_ = [1]struct{}{}[KernelDropped^C.kFSEventStreamEventFlagKernelDropped]
	_ = [1]struct{}{}[EventIDsWrapped^C.kFSEventStreamEventFlagEventIdsWrapped]
	_ = [1]struct{}{}[HistoryDone^C.kFSEventStreamEventFlagHistoryDone]
	_ = [1]struct{}{}[RootChanged^C.kFSEventStreamEventFlagRootChanged]
	_ = [1]struct{}{}[Mount^C.kFSEventStreamEventFlagMount]
	_ = [1]struct{}{}[Unmount^C.kFSEventStreamEventFlagUnmount]
	_ = [1]struct{}{}[ItemCreated^C.kFSEventStreamEventFlagItemCreated]
	_ = [1]struct{}{}[ItemRemoved^C.kFSEventStreamEventFlagItemRemoved]
	_ = [1]struct{}{}[ItemInodeMetaMod^C.kFSEventStreamEventFlagItemInodeMetaMod]
	_ = [1]struct{}{}[ItemRenamed^C.kFSEventStreamEventFlagItemRenamed]
	_ = [1]struct{}{}[ItemModified^C.kFSEventStreamEventFlagItemModified]
	_ = [1]struct{}{}[ItemFinderInfoMod^C.kFSEventStreamEventFlagItemFinderInfoMod]
	_ = [1]struct{}{}[ItemChangeOwner^C.kFSEventStreamEventFlagItemChangeOwner]
	_ = [1]struct{}{}[ItemXattrMod^C.kFSEventStreamEventFlagItemXattrMod]
	_ = [1]struct{}{}[ItemIsFile^C.kFSEventStreamEventFlagItemIsFile]
	_ = [1]struct{}{}[ItemIsDir^C.kFSEventStreamEventFlagItemIsDir]
	_ = [1]struct{}{}[ItemIsSymlink^C.kFSEventStreamEventFlagItemIsSymlink]
	_ = [1]struct{}{}[OwnEvent^C.kFSEventStreamEventFlagOwnEvent]
	_ = [1]struct{}{}[ItemIsHardlink^C.kFSEventStreamEventFlagItemIsHardlink]
	_ = [1]struct{}{}[ItemIsLastHardlnk^C.kFSEventStreamEventFlagItemIsLastHardlink]
	_ = [1]struct{}{}[ItemCloned^C.kFSEventStreamEventFlagItemCloned]
)

func newDefault() Backend { return fseventsBackend{} }

type fseventsBackend struct{}

func (fseventsBackend) Name() string { return "fsevents" }

func (fseventsBackend) Available() error { return nil }

func (fseventsBackend) Capabilities() Capabilities {
	return Capabilities{Replay: true, FileIDs: true, KnowsType: true, Exclusions: true, PerFileEdit: true}
}

// fseventsSource is the Go side of one FSEventStream; the C callback reaches it through a cgo.Handle.
type fseventsSource struct {
	b     *batcher
	roots []string
}

func (s *fseventsSource) deliver(evs []Event) { s.b.push(evs) }

func (s *fseventsSource) dropped() { s.b.push(rootsEvents(s.roots, MustScanSubDirs|UserDropped)) }

// sinceNow is kFSEventStreamEventIdSinceNow.
const sinceNow = uint64(C.kFSEventStreamEventIdSinceNow)

func (fseventsBackend) Watch(ctx context.Context, opts Options) (*Stream, error) {
	opts, err := normalize(opts)
	if err != nil {
		return nil, err
	}
	volumes := make([]string, len(opts.Roots))
	for i, r := range opts.Roots {
		v, err := volumeUUID(r)
		if err != nil {
			return nil, err
		}
		volumes[i] = v
	}
	since := sinceNow
	startID := uint64(C.FSEventsGetCurrentEventId())
	replay := replayable(opts.Since, volumes)
	if replay {
		since = opts.Since.EventID
		startID = since
	}

	// FSEvents already holds each batch for the latency, so our batcher delivers at once.
	b := newBatcher(0, opts.Roots, startID)
	if opts.Since != nil && !replay {
		// Pushed before the stream starts, so it is the first event the consumer sees.
		b.push(replayUnavailable(opts.Roots))
	}
	src := &fseventsSource{b: b, roots: opts.Roots}
	h := cgo.NewHandle(src)

	roots := cStrings(opts.Roots)
	excl := cStrings(opts.Exclusions)
	defer freeCStrings(roots)
	defer freeCStrings(excl)
	st := C.plumb_fsevents_start(C.uintptr_t(h), cArray(roots), C.int(len(roots)), cArray(excl), C.int(len(excl)),
		C.uint64_t(since), C.double(opts.Latency.Seconds()))
	if rc := st.rc; rc != 0 {
		b.close()
		h.Delete()
		return nil, fmt.Errorf("watch: FSEventStream start failed (code %d) for %v", int(rc), opts.Roots)
	}
	stop := func() {
		C.plumb_fsevents_stop(st)
		h.Delete()
	}
	return newStream(ctx, b, volumes, stop), nil
}

// volumeUUID returns the FSEvents UUID of the volume holding path; event ids are only valid against it.
func volumeUUID(path string) (string, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return "", fmt.Errorf("watch: stat root: %w", err)
	}
	var buf [64]C.char
	if rc := C.plumb_volume_uuid(C.dev_t(st.Dev), &buf[0], C.CFIndex(len(buf))); rc != 0 {
		// No UUID (for example some network volumes): the stream works but cannot replay.
		return "", nil
	}
	return C.GoString(&buf[0]), nil
}

func cStrings(ss []string) []*C.char {
	out := make([]*C.char, len(ss))
	for i, s := range ss {
		out[i] = C.CString(s)
	}
	return out
}

func freeCStrings(cs []*C.char) {
	for _, c := range cs {
		C.free(unsafe.Pointer(c))
	}
}

func cArray(cs []*C.char) **C.char {
	if len(cs) == 0 {
		return nil
	}
	return &cs[0]
}
