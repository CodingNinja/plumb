package judge

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Store keeps verdicts keyed by candidate content hash (Candidate.Hash).
type Store interface {
	Get(ctx context.Context, hash string) (Verdict, bool, error)
	Put(ctx context.Context, v Verdict) error
}

// MemStore is an in-memory Store (tests, and a process that does not keep verdicts).
type MemStore struct {
	mu sync.Mutex
	m  map[string]Verdict
}

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore { return &MemStore{m: map[string]Verdict{}} }

// Get returns the verdict stored under hash.
func (s *MemStore) Get(_ context.Context, hash string) (Verdict, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[hash]
	return v, ok, nil
}

// Put stores v under v.Hash.
func (s *MemStore) Put(_ context.Context, v Verdict) error {
	if !validHash(v.Hash) {
		return errBadHash
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[v.Hash] = v
	return nil
}

// FileStore keeps one JSON file per verdict under Dir (Dir/ab/abcd….json): verdicts outlive a restart and an index
// rebuild, because the hash is of content, not of index rows. Writes are atomic (temp file, then rename).
type FileStore struct {
	Dir string
}

var errBadHash = errors.New("judge: a verdict needs a sha256 hex content hash")

func validHash(h string) bool {
	if len(h) != 64 {
		return false
	}
	for _, r := range h {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func (s FileStore) path(hash string) string { return filepath.Join(s.Dir, hash[:2], hash+".json") }

// Get reads the verdict stored under hash; a missing file is not found.
func (s FileStore) Get(_ context.Context, hash string) (Verdict, bool, error) {
	if !validHash(hash) {
		return Verdict{}, false, errBadHash
	}
	b, err := os.ReadFile(s.path(hash))
	if errors.Is(err, fs.ErrNotExist) {
		return Verdict{}, false, nil
	}
	if err != nil {
		return Verdict{}, false, err
	}
	var v Verdict
	if err := json.Unmarshal(b, &v); err != nil {
		// A truncated or corrupt file is treated as not found: the candidate is judged again and the next Put
		// replaces the file. Returning an error here would fail every run for good.
		os.Remove(s.path(hash))
		return Verdict{}, false, nil
	}
	return v, true, nil
}

// Put writes v under v.Hash.
func (s FileStore) Put(_ context.Context, v Verdict) error {
	if !validHash(v.Hash) {
		return errBadHash
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dst := s.path(v.Hash)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".verdict-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
