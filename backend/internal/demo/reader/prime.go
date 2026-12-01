package reader

import (
	"time"

	"github.com/dlclark/regexp2/v2"
)

// PrimeForSynctest keeps regexp2's background clock running for the life of the process. chroma compiles its lexer
// rules with a match timeout, and regexp2 starts a goroutine that sleeps in a loop to serve timeouts the first
// time such a rule matches. When that first match happens inside a testing/synctest bubble the goroutine belongs to
// the bubble, and the bubble cannot end ("main bubble goroutine has exited but blocked goroutines remain"). A test
// package that runs the reader area inside a bubble calls this from an init function, outside any bubble, so the
// clock already runs and no match starts one. It does nothing a daemon needs and is never called outside tests.
func PrimeForSynctest() {
	re := regexp2.MustCompile(`a`)
	re.MatchTimeout = 10 * 365 * 24 * time.Hour
	_, _ = re.MatchString("a")
}
