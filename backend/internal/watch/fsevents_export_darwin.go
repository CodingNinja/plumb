//go:build darwin && cgo

package watch

/*
#include <stddef.h>
#include <stdint.h>
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"
)

// plumbWatchDeliver is called by the C FSEvents callback on the stream's dispatch queue. paths == NULL means the C
// side could not allocate its arrays, which is reported as dropped events.
//
//export plumbWatchDeliver
func plumbWatchDeliver(handle C.uintptr_t, n C.size_t, paths **C.char, flags *C.uint32_t, ids, inodes *C.uint64_t) {
	s, ok := cgo.Handle(handle).Value().(*fseventsSource)
	if !ok {
		return
	}
	if paths == nil {
		s.dropped()
		return
	}
	count := int(n)
	ps := unsafe.Slice(paths, count)
	fs := unsafe.Slice(flags, count)
	is := unsafe.Slice(ids, count)
	ns := unsafe.Slice(inodes, count)
	evs := make([]Event, 0, count)
	for i := range count {
		e := fseventsEvent(C.GoString(ps[i]), uint32(fs[i]), uint64(is[i]), uint64(ns[i]))
		if e.Path == "" && !e.Flags.Any(NeedsReconcile|HistoryDone) {
			continue
		}
		evs = append(evs, e)
	}
	s.deliver(evs)
}
