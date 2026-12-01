//go:build darwin && cgo

package qos

import (
	"runtime"
	"testing"
)

// Indexing work runs on a thread in the utility class, and the change never reaches the caller's thread.
func TestRunLoweredLowersOnlyTheWorkThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before, utility := threadClass()
	var inWork int
	if err := RunLowered(func() { inWork, _ = threadClass() }); err != nil {
		t.Fatal(err)
	}
	if inWork != utility {
		t.Errorf("the work ran in class 0x%x, want utility 0x%x", inWork, utility)
	}
	if after, _ := threadClass(); after != before {
		t.Errorf("the caller's thread changed class: 0x%x, was 0x%x", after, before)
	}
}
