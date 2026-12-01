// Package datadir writes the files Plumb keeps under its own data directory for out-of-process readers: the
// pre-rendered SessionStart briefings of run/briefing/ (APP_DESIGN §12.7, §8.6 S7). It is one of the three packages
// the repowrite analyzer lets write files, and it never writes a repository: every path is opened through os.Root
// rooted at the data directory, so a name cannot escape it. Files are written to a temporary name and renamed, mode
// 0600 (directories 0700).
package datadir

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	// BriefingDir is the directory of the briefing files, relative to the data directory.
	BriefingDir = "run/briefing"
	// IndexName is the hook's lookup file inside BriefingDir: {realpath of a worktree root -> briefing file name}.
	IndexName = "index.json"

	fileMode = 0o600
	dirMode  = 0o700
)

// ErrName is returned for a repository id, snapshot view or file name that is not a plain token.
var ErrName = errors.New("datadir: not a plain name")

var (
	token    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,120}$`)
	fileName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,120}@[A-Za-z0-9._-]{1,120}\.txt$`)
)

// BriefingFileName returns "<repo>@<snapshot>.txt"; both parts must be plain tokens (letters, digits, '.', '_', '-')
// and must not be "." or "..".
func BriefingFileName(repoID, snapshot string) (string, error) {
	if !plain(repoID) || !plain(snapshot) {
		return "", fmt.Errorf("%w: repo %q snapshot %q", ErrName, repoID, snapshot)
	}
	return repoID + "@" + snapshot + ".txt", nil
}

func plain(s string) bool { return token.MatchString(s) && s != "." && s != ".." }

// WriteBriefing atomically writes text as run/briefing/<repo>@<snapshot>.txt under root and returns the file name.
func WriteBriefing(root, repoID, snapshot, text string) (string, error) {
	name, err := BriefingFileName(repoID, snapshot)
	if err != nil {
		return "", err
	}
	return name, writeAtomic(root, name, []byte(text))
}

// UpdateIndex atomically replaces run/briefing/index.json with entries (realpath of a worktree root -> the briefing
// file name that serves it). Every file name must be a plain "<repo>@<snapshot>.txt" name; paths are data and are
// not checked here (the hook compares them with realpath(cwd)).
func UpdateIndex(root string, entries map[string]string) error {
	for p, n := range entries {
		if p == "" || !fileName.MatchString(n) {
			return fmt.Errorf("%w: index entry %q -> %q", ErrName, p, n)
		}
	}
	if entries == nil {
		entries = map[string]string{}
	}
	b, err := json.Marshal(entries, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("datadir: index: %w", err)
	}
	return writeAtomic(root, IndexName, b)
}

// indexMu serialises the read-modify-write of index.json: several repositories' briefing engines publish at once.
var indexMu sync.Mutex

// ReplaceRepoIndex replaces the index entries of one repository and keeps every other repository's. An entry belongs
// to the repository when its file name starts with "<repoID>@". entries has the same shape as in UpdateIndex. The
// index is rewritten only when it changes, so a briefing that is rewritten for the same worktrees costs one read.
func ReplaceRepoIndex(root, repoID string, entries map[string]string) error {
	if !plain(repoID) {
		return fmt.Errorf("%w: repo %q", ErrName, repoID)
	}
	for p, n := range entries {
		if p == "" || !fileName.MatchString(n) || !strings.HasPrefix(n, repoID+"@") {
			return fmt.Errorf("%w: index entry %q -> %q", ErrName, p, n)
		}
	}
	indexMu.Lock()
	defer indexMu.Unlock()
	merged := map[string]string{}
	if r, err := openBriefingRoot(root); err == nil {
		old, rerr := r.ReadFile(IndexName)
		_ = r.Close()
		if rerr == nil {
			var cur map[string]string
			if json.Unmarshal(old, &cur) == nil {
				for p, n := range cur {
					if !strings.HasPrefix(n, repoID+"@") {
						merged[p] = n
					}
				}
			}
			var same map[string]string
			if json.Unmarshal(old, &same) == nil && sameEntries(same, entries, merged) {
				return nil
			}
		}
	}
	for p, n := range entries {
		merged[p] = n
	}
	return UpdateIndex(root, merged)
}

// sameEntries reports whether cur is exactly keep plus entries.
func sameEntries(cur, entries, keep map[string]string) bool {
	if len(cur) != len(entries)+len(keep) {
		return false
	}
	for p, n := range cur {
		if e, ok := entries[p]; ok {
			if e != n {
				return false
			}
		} else if k, ok := keep[p]; !ok || k != n {
			return false
		}
	}
	return true
}

// HasBriefing reports whether the briefing file name exists under root.
func HasBriefing(root, name string) bool {
	if !fileName.MatchString(name) {
		return false
	}
	r, err := openBriefingRoot(root)
	if err != nil {
		return false
	}
	defer r.Close()
	_, err = r.Stat(name)
	return err == nil
}

// RemoveBriefing deletes a briefing file; a missing file is not an error.
func RemoveBriefing(root, repoID, snapshot string) error {
	name, err := BriefingFileName(repoID, snapshot)
	if err != nil {
		return err
	}
	r, err := openBriefingRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("datadir: remove %s: %w", name, err)
	}
	return nil
}

// openBriefingRoot opens an os.Root on the data directory, creates run/briefing in it, and returns an os.Root on
// that directory; the data directory itself must already exist.
func openBriefingRoot(root string) (*os.Root, error) {
	if root == "" {
		return nil, errors.New("datadir: no data directory")
	}
	base, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("datadir: open data directory: %w", err)
	}
	defer base.Close()
	if err := base.MkdirAll(BriefingDir, dirMode); err != nil {
		return nil, fmt.Errorf("datadir: create %s: %w", BriefingDir, err)
	}
	r, err := base.OpenRoot(BriefingDir)
	if err != nil {
		return nil, fmt.Errorf("datadir: open %s: %w", BriefingDir, err)
	}
	return r, nil
}

func writeAtomic(root, name string, data []byte) error {
	r, err := openBriefingRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	return writeIn(r, name, data)
}

// SettingsName is the service's stored settings (the user layer of the service scope, design/plans/daemon-settings.md),
// at the top of the data directory. PolicyName is the organisation policy layer next to it: Plumb only reads it.
const (
	SettingsName = "settings.json"
	PolicyName   = "policy.json"
)

// WriteSettings atomically replaces <data>/settings.json with data.
func WriteSettings(root string, data []byte) error {
	if root == "" {
		return errors.New("datadir: no data directory")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("datadir: open data directory: %w", err)
	}
	defer r.Close()
	return writeIn(r, SettingsName, data)
}

func writeIn(r *os.Root, name string, data []byte) error {
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return fmt.Errorf("datadir: %w", err)
	}
	tmp := "." + name + "." + hex.EncodeToString(rnd[:]) + ".tmp"
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return fmt.Errorf("datadir: create %s: %w", tmp, err)
	}
	fail := func(err error) error {
		_ = f.Close()
		_ = r.Remove(tmp)
		return fmt.Errorf("datadir: write %s: %w", name, err)
	}
	if _, err := f.Write(data); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		_ = r.Remove(tmp)
		return fmt.Errorf("datadir: close %s: %w", name, err)
	}
	if err := r.Rename(tmp, name); err != nil {
		_ = r.Remove(tmp)
		return fmt.Errorf("datadir: rename %s: %w", name, err)
	}
	return nil
}

// RemoveSpool deletes one spool file (a plain "<date>.jsonl" name) from <root>/spool; a missing file is not an error.
func RemoveSpool(root, name string) error {
	if name != filepath.Base(name) || !strings.HasSuffix(name, ".jsonl") || strings.HasPrefix(name, ".") {
		return fmt.Errorf("%w: spool file %q", ErrName, name)
	}
	base, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("datadir: open data directory: %w", err)
	}
	defer base.Close()
	if err := base.Remove("spool/" + name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("datadir: remove spool/%s: %w", name, err)
	}
	return nil
}

// ReposName is the hook's list of folders it may record, relative to the data directory: a JSON array of the realpath
// of every registered repository root and every worktree root (fp-01). plumb-hook reads it on every event, so it is a
// plain file and never a database.
const ReposName = "run/repos.json"

// reposMu serialises the compare-and-write of repos.json.
var reposMu sync.Mutex

// WriteRepos atomically replaces <data>/run/repos.json with roots (sorted, without duplicates or empty entries) and
// reports whether the file changed. An unchanged list is not rewritten, so the daemon can call this on every pass.
// An empty list is written as [] (the daemon knows no repository: the hook records nothing).
func WriteRepos(root string, roots []string) (bool, error) {
	if root == "" {
		return false, errors.New("datadir: no data directory")
	}
	list := make([]string, 0, len(roots))
	for _, p := range roots {
		if p != "" {
			list = append(list, filepath.Clean(p))
		}
	}
	slices.Sort(list)
	list = slices.Compact(list)
	b, err := json.Marshal(list)
	if err != nil {
		return false, fmt.Errorf("datadir: repos: %w", err)
	}
	reposMu.Lock()
	defer reposMu.Unlock()
	base, err := os.OpenRoot(root)
	if err != nil {
		return false, fmt.Errorf("datadir: open data directory: %w", err)
	}
	defer base.Close()
	dir, name := filepath.Split(ReposName)
	dir = filepath.Clean(dir)
	if err := base.MkdirAll(dir, dirMode); err != nil {
		return false, fmt.Errorf("datadir: create %s: %w", dir, err)
	}
	r, err := base.OpenRoot(dir)
	if err != nil {
		return false, fmt.Errorf("datadir: open %s: %w", dir, err)
	}
	defer r.Close()
	if old, err := r.ReadFile(name); err == nil && bytes.Equal(old, b) {
		return false, nil
	}
	if err := writeIn(r, name, b); err != nil {
		return false, err
	}
	return true, nil
}
