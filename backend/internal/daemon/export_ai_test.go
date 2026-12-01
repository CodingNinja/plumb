package daemon

import "time"

// SetAIFeedForTest shortens the index-time AI debounce and observes every pass (what it queued); it restores both
// when the returned func runs.
func SetAIFeedForTest(debounce time.Duration, hook func(AIPass)) (restore func()) {
	oldD, oldH := aiDebounceFor, aiPassHook
	aiDebounceFor, aiPassHook = debounce, hook
	return func() { aiDebounceFor, aiPassHook = oldD, oldH }
}
