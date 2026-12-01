// Package curation is the corrections file, .plumb/curation.json: what a person (or an AI they approved) said is
// the right answer where Plumb's own guess was wrong or unsure. The file lives in the repository and travels
// through git like .plumb/annotations.json. It is plain JSON, one entry per correction, each on its own line, in a
// stable order, so two people's edits merge and the diff shows exactly the corrections that changed.
//
// An entry overrides Plumb's guess for its subject. Deleting the entry (by hand, or Remove) returns to the guess.
// This package reads, writes and watches the file; the matching engines that consult it are separate (ac-06).
package curation

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// Path is the file's repository-relative path.
const Path = ".plumb/curation.json"

// Version is the format version Encode writes and Parse reads.
const Version = 1

// The kinds of correction. Subject and Answer say what each one means.
const (
	// KindMembership: Subject is a document or code path, Answer is the system it belongs to ("none" = no system).
	KindMembership = "membership"
	// KindSourceOfTruth: Subject is a system, Answer is the document that is its source of truth.
	KindSourceOfTruth = "source_of_truth"
	// KindSummary: Subject is a system, Answer is its summary text, or "none" for no summary.
	KindSummary = "summary"
	// KindDocKind: Subject is a document, Answer is what kind of document it is.
	KindDocKind = "doc_kind"
	// KindClaimTarget: Subject is a claim (document path and claim), Answer is what it points at.
	KindClaimTarget = "claim_target"
	// KindThingOwner: Subject is a decision, idea or finding, Answer is the document it belongs to.
	KindThingOwner = "thing_owner"
)

// None is the Answer that means "nothing belongs here": no summary, no system.
const None = "none"

var kinds = []string{KindMembership, KindSourceOfTruth, KindSummary, KindDocKind, KindClaimTarget, KindThingOwner}

// Entry is one correction.
type Entry struct {
	// Kind says what is corrected (the Kind constants).
	Kind string `json:"kind"`
	// Subject is the thing corrected (a path, a system, a claim).
	Subject string `json:"subject"`
	// Answer is the right answer; None for "nothing".
	Answer string `json:"answer"`
	// Evidence is what the answer rests on: quoted lines, file paths.
	Evidence []string `json:"evidence,omitzero"`
	// Who accepted it: a person's name or "person" when not known.
	Who string `json:"who"`
	// AI names the AI that suggested it when Who approved its suggestion; "" when a person made it alone.
	AI string `json:"ai,omitzero"`
	// When is the time it was accepted, RFC 3339 UTC.
	When string `json:"when"`
}

// Key identifies what an entry corrects: one entry per kind and subject.
type Key struct{ Kind, Subject string }

// Key returns the entry's key.
func (e *Entry) Key() Key { return Key{e.Kind, e.Subject} }

// File is the corrections file.
type File struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Validate says why e is not a usable correction, or nil.
func (e *Entry) Validate() error {
	switch {
	case !slices.Contains(kinds, e.Kind):
		return fmt.Errorf("unknown kind %q", e.Kind)
	case strings.TrimSpace(e.Subject) == "":
		return errors.New("no subject")
	case strings.TrimSpace(e.Answer) == "":
		return errors.New("no answer (use \"none\" for nothing)")
	case strings.TrimSpace(e.Who) == "":
		return errors.New("no one is named as accepting it")
	}
	if _, err := time.Parse(time.RFC3339Nano, e.When); err != nil {
		return fmt.Errorf("time %q is not RFC 3339", e.When)
	}
	return nil
}

// Now formats t as the file writes times: UTC, whole seconds.
func Now(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Set returns f with e added, replacing an earlier entry of the same kind and subject.
func (f *File) Set(e Entry) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("curation: %w", err)
	}
	f.Remove(e.Key())
	f.Entries = append(f.Entries, e)
	return nil
}

// Remove deletes the entry for k, which returns that subject to Plumb's guess; it says whether there was one.
func (f *File) Remove(k Key) bool {
	n := len(f.Entries)
	f.Entries = slices.DeleteFunc(f.Entries, func(e Entry) bool { return e.Key() == k })
	return len(f.Entries) != n
}

// Lookup returns the correction for k, if there is one.
func (f *File) Lookup(k Key) (Entry, bool) {
	for _, e := range f.Entries {
		if e.Key() == k {
			return e, true
		}
	}
	return Entry{}, false
}

// Encode writes f in its one canonical form: entries sorted by kind, subject, one per line with sorted keys. The
// same corrections always give the same bytes.
func Encode(f *File) ([]byte, error) {
	type line struct {
		k    Key
		text []byte
	}
	lines := make([]line, 0, len(f.Entries))
	for i := range f.Entries {
		e := &f.Entries[i]
		if err := e.Validate(); err != nil {
			return nil, fmt.Errorf("curation: %s %q: %w", e.Kind, e.Subject, err)
		}
		b, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		v := jsontext.Value(b)
		if err := v.Canonicalize(); err != nil {
			return nil, err
		}
		lines = append(lines, line{e.Key(), v})
	}
	slices.SortStableFunc(lines, func(a, b line) int {
		return cmp.Or(strings.Compare(a.k.Kind, b.k.Kind), strings.Compare(a.k.Subject, b.k.Subject), bytes.Compare(a.text, b.text))
	})
	lines = slices.CompactFunc(lines, func(a, b line) bool { return a.k == b.k })
	var b bytes.Buffer
	b.WriteString("{\n  \"entries\": ")
	if len(lines) == 0 {
		b.WriteString("[]")
	} else {
		b.WriteString("[\n")
		for i, l := range lines {
			b.WriteString("    ")
			b.Write(l.text)
			if i < len(lines)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString("  ]")
	}
	b.WriteString(",\n  \"version\": " + strconv.Itoa(Version) + "\n}\n")
	return b.Bytes(), nil
}

// ErrVersion means the file is of a format version this Plumb does not read.
var ErrVersion = errors.New("curation: unsupported file version")

// Parsed is a file Parse read, with how many entries it left out.
type Parsed struct {
	File
	// Skipped counts entries that are not valid corrections: they are left out, the rest of the file still counts.
	Skipped int
}

// Parse reads a corrections file. JSON that does not parse, or another format version, is an error; an entry that
// is not valid is left out and counted. When two entries correct the same thing (a bad merge) the later When wins.
func Parse(data []byte) (*Parsed, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("curation: %s is not valid JSON: %w", Path, err)
	}
	if f.Version != Version {
		return nil, fmt.Errorf("%w: %d (this Plumb reads version %d)", ErrVersion, f.Version, Version)
	}
	p := &Parsed{File: File{Version: f.Version, Entries: []Entry{}}}
	at := map[Key]int{}
	for _, e := range f.Entries {
		if e.Validate() != nil {
			p.Skipped++
			continue
		}
		if i, dup := at[e.Key()]; dup {
			if e.When > p.Entries[i].When {
				p.Entries[i] = e
			}
			continue
		}
		at[e.Key()] = len(p.Entries)
		p.Entries = append(p.Entries, e)
	}
	return p, nil
}

// Read returns the file in the main worktree (or plain folder) of the repository src reads. ok is false when there
// is none, or it cannot be read without fetching it (offline volume, sparse checkout, dataless file).
func Read(ctx context.Context, src repo.Source) (data []byte, ok bool, err error) {
	if src == nil {
		return nil, false, nil
	}
	facts, err := src.Facts(ctx)
	if err != nil {
		return nil, false, err
	}
	rp, err := core.ParseRepoPath(Path)
	if err != nil {
		return nil, false, err
	}
	data, avail, err := src.ReadFile(ctx, facts.WorktreeRoot, rp)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case avail != "" && avail != repo.Present:
		return nil, false, nil
	}
	return data, true, nil
}

// Load reads and parses the file under root; a missing file is an empty one.
func Load(root string) (*Parsed, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(Path)))
	if errors.Is(err, fs.ErrNotExist) {
		return &Parsed{File: File{Version: Version, Entries: []Entry{}}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("curation: read %s: %w", Path, err)
	}
	return Parse(data)
}

// Stamp is a short fingerprint of the file's bytes under root ("" when there is no file). A watcher compares it
// with the last one it saw: a different stamp means the corrections changed (by hand, by git, or by Plumb).
func Stamp(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(Path)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("curation: read %s: %w", Path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8]), nil
}

// WatchPath is the folder-relative path a file watcher should watch for changes to the corrections.
func WatchPath() string { return Path }

// Save writes f to Path under root atomically (a temp file in .plumb/, synced, then renamed over the file),
// creating .plumb/ when needed. It never writes outside root: a .plumb that links out of the folder is refused.
func Save(root string, f *File) error {
	data, err := Encode(f)
	if err != nil {
		return err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("curation: open %s: %w", root, err)
	}
	defer func() { _ = r.Close() }()
	dir := filepath.Dir(filepath.FromSlash(Path))
	if err := r.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("curation: create %s: %w", dir, err)
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	tmp := filepath.Join(dir, ".curation.json.tmp-"+hex.EncodeToString(b[:]))
	tf, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("curation: write %s: %w", Path, err)
	}
	_, werr := tf.Write(data)
	serr := tf.Sync()
	cerr := tf.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		_ = r.Remove(tmp)
		return fmt.Errorf("curation: write %s: %w", Path, err)
	}
	if err := r.Rename(tmp, filepath.FromSlash(Path)); err != nil {
		_ = r.Remove(tmp)
		return fmt.Errorf("curation: write %s: %w", Path, err)
	}
	return nil
}
