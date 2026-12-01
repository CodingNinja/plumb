package curator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// FileStore keeps each repository's suggestions in one JSON file under Dir (plumbd's state directory, not the
// repository: suggestions are not corrections until a person accepts them, and only then is the curation file
// written). Save replaces the file atomically.
type FileStore struct {
	Dir string
}

// suggestionsFile is the file's shape.
type suggestionsFile struct {
	RepoID      string       `json:"repo_id"`
	UpdatedAt   time.Time    `json:"updated_at"`
	Suggestions []Suggestion `json:"suggestions"`
}

// ErrNoDir is returned when the store has no directory.
var ErrNoDir = errors.New("curator: the suggestions store has no directory")

func (s FileStore) path(repoID string) (string, error) {
	if s.Dir == "" {
		return "", ErrNoDir
	}
	sum := sha256.Sum256([]byte(repoID))
	return filepath.Join(s.Dir, "curator-"+hex.EncodeToString(sum[:8])+".json"), nil
}

// Save implements Store.
func (s FileStore) Save(_ context.Context, repoID string, list []Suggestion) error {
	p, err := s.path(repoID)
	if err != nil {
		return err
	}
	if list == nil {
		list = []Suggestion{}
	}
	b, err := json.MarshalIndent(suggestionsFile{RepoID: repoID, UpdatedAt: time.Now().UTC(), Suggestions: list}, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, ".curator-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// Load returns a repository's stored suggestions (none when nothing was saved yet).
func (s FileStore) Load(_ context.Context, repoID string) ([]Suggestion, error) {
	p, err := s.path(repoID)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f suggestionsFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return f.Suggestions, nil
}
