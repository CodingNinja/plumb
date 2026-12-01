// Package planner turns watch event batches into reconcile jobs (APP_DESIGN §10.1, AM1 §12 S28). It is pure logic:
// an ignore-trie prefilter, a debouncer, storm mode, git metadata signals, rename pairing and the reconcile trigger
// table. It owns no goroutine, timer or backend. The owner calls Push with each batch, calls Poll when
// NextDeadline passes, and schedules the wake-up itself; time comes from an injected clock.Clock, so tests run under
// testing/synctest.
package planner
