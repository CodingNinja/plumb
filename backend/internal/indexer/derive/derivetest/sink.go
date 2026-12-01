package derivetest

import (
	"fmt"
	"slices"
	"sync"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

// Sink is a capturing derive.CandidateSink: it keeps what engines emit, in emission order.
type Sink struct {
	mu  sync.Mutex
	got []engine.Candidate
}

var _ derive.CandidateSink = (*Sink)(nil)

// Emit implements derive.CandidateSink; any rule is accepted (EnvFor adds the ownership check).
func (s *Sink) Emit(c engine.Candidate) error { //nolint:gocritic // hugeParam: the signature is the store interface's.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, c)
	return nil
}

// All implements derive.CandidateSink.
func (s *Sink) All() []engine.Candidate {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

// Reset forgets every candidate, for a test that runs an engine twice.
func (s *Sink) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = nil
}

// owned is the sink of one engine: it refuses a candidate of a rule the engine's Spec does not own, as the
// runner's sink does.
type owned struct {
	*Sink
	spec  engine.Spec
	rules map[engine.RuleID]bool
}

func (o *owned) Emit(c engine.Candidate) error { //nolint:gocritic // hugeParam: the signature is the store interface's.
	if !o.rules[c.Rule] {
		return fmt.Errorf("derivetest: engine %s does not own rule %s", o.spec, c.Rule)
	}
	return o.Sink.Emit(c)
}
