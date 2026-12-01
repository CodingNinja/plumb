package judge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/engines/orphans"
)

// DocTypePromptVersion is part of the content hash: raising it asks the model again for every document.
const DocTypePromptVersion = "doctype-1"

// DocTyping is what a model says about one document.
type DocTyping struct {
	Hash      string    `json:"hash"`
	Type      string    `json:"type"`    // one of orphans.DocTypes
	Summary   string    `json:"summary"` // one line, plain words
	Model     string    `json:"model"`
	TypedAt   time.Time `json:"typed_at"`
	OnDevice  bool      `json:"on_device"`
	PromptVer string    `json:"prompt_version"`
}

// DocTyper is the model that types a document (an adapter over the intelligence router).
type DocTyper interface {
	ID() string
	OnDevice() bool
	// TypeDoc answers the type and a one-line summary for the text of the document at path.
	TypeDoc(ctx context.Context, path, text string) (typ, summary string, err error)
}

// DocTypeStore keeps typings by content hash.
type DocTypeStore interface {
	Get(ctx context.Context, hash string) (DocTyping, bool, error)
	Put(ctx context.Context, t DocTyping) error
}

// DocTypeHash is the content hash a typing is stored under: the same text is typed once, wherever it lives.
func DocTypeHash(text string) string {
	h := sha256.Sum256([]byte(DocTypePromptVersion + "\x00" + text))
	return hex.EncodeToString(h[:])
}

// MemDocTypeStore is an in-memory DocTypeStore.
type MemDocTypeStore struct {
	mu sync.Mutex
	m  map[string]DocTyping
}

// Get returns the typing stored under hash.
func (s *MemDocTypeStore) Get(_ context.Context, hash string) (DocTyping, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.m[hash]
	return t, ok, nil
}

// Put stores t under t.Hash.
func (s *MemDocTypeStore) Put(_ context.Context, t DocTyping) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]DocTyping{}
	}
	s.m[t.Hash] = t
	return nil
}

// FileDocTypeStore keeps one JSON file per typing under Dir, so typings outlive a restart and an index rebuild.
type FileDocTypeStore struct{ Dir string }

func (s FileDocTypeStore) path(hash string) (string, error) {
	if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
		return "", errors.New("judge: a typing needs a sha256 hex content hash")
	}
	return filepath.Join(s.Dir, hash[:2], hash+".json"), nil
}

// Get reads the typing under hash; a missing file is not found.
func (s FileDocTypeStore) Get(_ context.Context, hash string) (DocTyping, bool, error) {
	p, err := s.path(hash)
	if err != nil {
		return DocTyping{}, false, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return DocTyping{}, false, nil
	}
	if err != nil {
		return DocTyping{}, false, err
	}
	var t DocTyping
	if err := json.Unmarshal(b, &t); err != nil {
		return DocTyping{}, false, err
	}
	return t, true, nil
}

// Put writes t under t.Hash, atomically.
func (s FileDocTypeStore) Put(_ context.Context, t DocTyping) error {
	p, err := s.path(t.Hash)
	if err != nil {
		return err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".typing-*")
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
	return os.Rename(tmp.Name(), p)
}

// TypeDocument returns the stored typing for text, or asks the model once and stores the answer. With no model, or
// when the model fails or answers with an unknown type, it returns ok=false and stores nothing: the document stays
// untyped and the rules treat it as before. A hosted model is never used unless hosted is true.
func TypeDocument(ctx context.Context, st DocTypeStore, m DocTyper, hosted bool, path, text string, now time.Time) (DocTyping, bool) {
	hash := DocTypeHash(text)
	if t, ok, err := st.Get(ctx, hash); err == nil && ok {
		return t, true
	}
	if m == nil || (!m.OnDevice() && !hosted) {
		return DocTyping{}, false
	}
	typ, summary, err := m.TypeDoc(ctx, path, text)
	typ = strings.ToLower(strings.TrimSpace(typ))
	if err != nil || !slices.Contains(orphans.DocTypes, typ) {
		return DocTyping{}, false
	}
	summary = strings.TrimSpace(strings.SplitN(strings.TrimSpace(summary), "\n", 2)[0])
	t := DocTyping{Hash: hash, Type: typ, Summary: summary, Model: m.ID(), TypedAt: now, OnDevice: m.OnDevice(), PromptVer: DocTypePromptVersion}
	if err := st.Put(ctx, t); err != nil {
		return t, true
	}
	return t, true
}
