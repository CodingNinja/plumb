// Package qos runs indexing work at a lower OS priority than the work that serves the app's reads (ticket pf-03).
// On macOS the indexer's threads go to the utility QoS class while the request threads stay in the default class, so
// when the machine is busy the OS gives the reads the CPU and the disk first. Utility, not background, is the class
// Apple gives work the user waits on with a progress indicator (an index run shows one); background would keep a
// repository's first index off the performance cores and throttle its disk hard.
//
// Elsewhere (and in a build without cgo) there is no equivalent and the work keeps the default priority.
package qos

import "runtime"

// RunLowered runs fn on an OS thread of its own in the lower class and returns when fn returns. The thread is locked
// to a fresh goroutine that ends locked, so the Go runtime destroys the thread instead of handing a lowered thread to
// other work. Goroutines fn starts run at the default class (use LowerThread in them). If the class cannot be changed,
// fn still runs, at the default class, and RunLowered returns the reason; errors.ErrUnsupported means the platform
// has no such class.
func RunLowered(fn func()) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with this goroutine
		err := lowerThread()
		defer func() { done <- err }()
		fn()
	}()
	return <-done
}

// LowerThread locks the calling goroutine to its OS thread for good and puts the thread in the lower class. Call it
// first thing in a goroutine that does indexing work and then ends: the goroutine must never call
// runtime.UnlockOSThread, so the lowered thread dies with it. The error is as for RunLowered.
func LowerThread() error {
	runtime.LockOSThread()
	return lowerThread()
}
