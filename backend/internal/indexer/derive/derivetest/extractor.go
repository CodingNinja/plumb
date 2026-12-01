package derivetest

import (
	"context"
	"sync"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/derive"
)

// Extractor is a canned derive.Extractor: adapter outputs and bytes by path. A path it has nothing for is reported
// as repo.BlobUnavailable, which is how the real extractor reports a content the source cannot read.
type Extractor struct {
	mu        sync.Mutex
	outputs   map[string]adapter.Output
	bytes     map[string][]byte
	outCalls  int
	byteCalls int
}

var _ derive.Extractor = (*Extractor)(nil)

// Output implements derive.Extractor.
func (e *Extractor) Output(_ context.Context, _ core.ContentOID, path core.RepoPath) (adapter.Output, repo.Availability, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.outCalls++
	o, ok := e.outputs[path.String()]
	if !ok {
		return adapter.Output{}, repo.BlobUnavailable, nil
	}
	return o, repo.Present, nil
}

// Bytes implements derive.Extractor.
func (e *Extractor) Bytes(_ context.Context, _ core.ContentOID, path core.RepoPath) ([]byte, repo.Availability, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.byteCalls++
	b, ok := e.bytes[path.String()]
	if !ok {
		return nil, repo.BlobUnavailable, nil
	}
	return append([]byte(nil), b...), repo.Present, nil
}

// Calls returns how many times Output and Bytes were called, so a test can assert an engine did not re-extract.
func (e *Extractor) Calls() (outputs, bytes int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.outCalls, e.byteCalls
}

func (e *Extractor) setBytes(path string, b []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.bytes[path] = b
}
