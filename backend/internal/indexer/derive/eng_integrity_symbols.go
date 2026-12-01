package derive

import (
	"context"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/store"
)

// Symbol history for integrity.missing_reference (b2-05, decisions/b2-05-symbol-history.md): the index keeps code
// symbols for live blobs only, so whether a function a document names was deleted is read from the first-parent
// history integrity already walks for deleted paths. A commit deleted a symbol when one of its source or test file
// changes had a definition of it on the old side and none on the new side. Only the names documents mention and the
// tip lacks are searched, newest commit first, and the walk stops when every name has its commit; blob reads go
// through env.Extractor (one cat-file session, no process per commit) and are bounded per run.
const (
	// symbolHistoryMaxNames bounds how many distinct mentioned names one run searches history for.
	symbolHistoryMaxNames = 256
	// symbolHistoryMaxBytes bounds the blob bytes one run reads; past it every open name has no deletion. Measured
	// (b2-05, busy laptop): telltale's whole first-parent line (1,173 commits) has 4,998 old source blobs, 240 MiB,
	// read and scanned in 2.1-3.0 s; 64 MiB is about 0.7 s whatever the repository's size, and the reExtractor's
	// cache size, so one run churns it at most once.
	symbolHistoryMaxBytes = 64 << 20
	// symbolHistoryMaxParses bounds the adapter runs that confirm a definition (a common name hits often).
	symbolHistoryMaxParses = 512
	// symbolHistoryTips is how many tips a SymbolHistory remembers.
	symbolHistoryTips = 16
)

// SymbolHistory remembers what integrity's symbol history walk answered at each tip commit, so a run at the same
// tip reads no blob again and a run at a newer tip stops reading where its walk reaches a remembered commit (a
// commit id fixes all history behind it). The pipeline keeps one per index database; a nil one remembers nothing.
type SymbolHistory struct {
	mu   sync.Mutex
	tips map[core.ObjectID]map[string]symbolAnswer
}

// NewSymbolHistory returns an empty SymbolHistory.
func NewSymbolHistory() *SymbolHistory {
	return &SymbolHistory{tips: map[core.ObjectID]map[string]symbolAnswer{}}
}

// symbolAnswer is what history says about one name: its deletion, or ok false for none within the bounds.
type symbolAnswer struct {
	del integrity.Deletion
	ok  bool
}

func (h *SymbolHistory) at(tip core.ObjectID) map[string]symbolAnswer {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tips[tip]
}

func (h *SymbolHistory) remember(tip core.ObjectID, answers map[string]symbolAnswer) {
	if h == nil || tip.IsZero() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.tips[tip]; !ok && len(h.tips) >= symbolHistoryTips {
		for k := range h.tips { // drop any one: the newest tip is what the next run asks for
			delete(h.tips, k)
			break
		}
	}
	merged := map[string]symbolAnswer{}
	for k, v := range h.tips[tip] {
		merged[k] = v
	}
	for k, v := range answers {
		merged[k] = v
	}
	h.tips[tip] = merged
}

// symbolScan is one run's search for deleted symbols along the walk.
type symbolScan struct {
	env     *Env
	asked   map[string]struct{}
	open    map[string]struct{}
	answers map[string]symbolAnswer
	budget  int64
	parses  int
	stopped bool // a bound was hit or a read failed: the open names get no deletion
}

// newSymbolScan collects the names the documents' missing symbol mentions are looked up by.
func newSymbolScan(env *Env, docs []integrity.Doc) *symbolScan {
	s := &symbolScan{env: env, asked: map[string]struct{}{}, open: map[string]struct{}{}, answers: map[string]symbolAnswer{}, budget: symbolHistoryMaxBytes}
	for i := range docs {
		for j := range docs[i].Links {
			for _, n := range integrity.WantedSymbols(&docs[i].Links[j]) {
				if !isIdentifier(n) || len(s.asked) >= symbolHistoryMaxNames {
					continue
				}
				s.asked[n] = struct{}{}
				s.open[n] = struct{}{}
			}
		}
	}
	if env.Extractor == nil {
		s.stopped = true
	}
	return s
}

func (s *symbolScan) done() bool { return s.stopped || len(s.open) == 0 }

// reach takes what the SymbolHistory remembers at oid (history from oid back) for the names still open.
func (s *symbolScan) reach(oid core.ObjectID) {
	if len(s.open) == 0 {
		return
	}
	for n, a := range s.env.SymbolHistory.at(oid) {
		if _, open := s.open[n]; open {
			s.answers[n] = a
			delete(s.open, n)
		}
	}
}

// commit looks for the open names among the definitions c's source and test changes removed.
func (s *symbolScan) commit(ctx context.Context, c *store.StoredCommit, files []store.CommitFile) error {
	for i := range files {
		if s.done() {
			return nil
		}
		f := &files[i]
		if f.Kind != store.FileSource && f.Kind != store.FileTest || f.OldBlob.IsZero() {
			continue
		}
		oldPath := f.Path
		switch f.Status { //nolint:exhaustive // only changes that can remove a line of an existing file
		case repo.Modified, repo.Deleted:
		case repo.Renamed:
			oldPath = f.OldPath
		default:
			continue
		}
		if f.LinesDeleted != nil && *f.LinesDeleted == 0 {
			continue // nothing removed, nothing deleted
		}
		hits, err := s.mentioned(ctx, f.OldBlob, oldPath, s.open)
		if err != nil {
			return err
		}
		if len(hits) == 0 {
			continue
		}
		if !f.Blob.IsZero() && f.Status != repo.Deleted {
			still, err := s.mentioned(ctx, f.Blob, f.Path, hits)
			if err != nil {
				return err
			}
			if len(still) > 0 { // named on the new side too: deleted only if no longer defined there
				defined, ok, err := s.defined(ctx, f.Blob, f.Path, still)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				for n := range defined {
					delete(hits, n)
				}
			}
		}
		if len(hits) == 0 {
			continue
		}
		defined, ok, err := s.defined(ctx, f.OldBlob, oldPath, hits)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		for n := range defined {
			s.answers[n] = symbolAnswer{ok: true, del: integrity.Deletion{
				Commit: c.Commit.OID.String(), At: c.Commit.CommittedAt.UnixMilli(), Date: c.Commit.CommittedAt.UTC().Format("2006-01-02"),
			}}
			delete(s.open, n)
		}
	}
	return nil
}

// mentioned returns the names of want that occur as an identifier in the blob oid. A blob the source cannot read, a
// failed read (logged) or a spent byte budget stops the search where precision allows: nothing is reported.
func (s *symbolScan) mentioned(ctx context.Context, oid core.ContentOID, path core.RepoPath, want map[string]struct{}) (map[string]struct{}, error) {
	if s.budget <= 0 {
		s.stopped = true
		return nil, nil
	}
	b, avail, err := s.env.Extractor.Bytes(ctx, oid, path)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.stop("read", path, err)
		return nil, nil
	}
	if avail != repo.Present {
		return nil, nil
	}
	s.budget -= int64(len(b))
	return identifiersIn(b, want), nil
}

// defined returns the names of want the adapter output of the blob defines; ok is false when the blob could not be
// parsed (the change is then skipped).
func (s *symbolScan) defined(ctx context.Context, oid core.ContentOID, path core.RepoPath, want map[string]struct{}) (map[string]struct{}, bool, error) {
	if s.parses >= symbolHistoryMaxParses {
		s.stopped = true
		return nil, false, nil
	}
	s.parses++
	out, avail, err := s.env.Extractor.Output(ctx, oid, path)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		s.stop("parse", path, err)
		return nil, false, nil
	}
	if avail != repo.Present {
		return nil, false, nil
	}
	got := map[string]struct{}{}
	for i := range out.Symbols {
		if _, w := want[out.Symbols[i].Name]; w {
			got[out.Symbols[i].Name] = struct{}{}
		}
	}
	return got, true, nil
}

func (s *symbolScan) stop(what string, path core.RepoPath, err error) {
	s.stopped = true
	if s.env.Logger != nil {
		s.env.Logger.Warn("integrity: symbol history stopped", "step", what, "path", path.String(), "err", err)
	}
}

// finish returns the deletions found and remembers the answers of every asked name at tip (none when ok is false).
func (s *symbolScan) finish(tip core.ObjectID, ok bool) map[string]integrity.Deletion {
	out := map[string]integrity.Deletion{}
	for n := range s.asked {
		a, has := s.answers[n]
		if !has {
			a = symbolAnswer{}
			s.answers[n] = a
		}
		if a.ok {
			out[n] = a.del
		}
	}
	if ok {
		s.env.SymbolHistory.remember(tip, s.answers)
	}
	return out
}

// identifiersIn returns the names of want that occur in b as a whole identifier ([A-Za-z_$][A-Za-z0-9_$]*).
func identifiersIn(b []byte, want map[string]struct{}) map[string]struct{} {
	got := map[string]struct{}{}
	for i := 0; i < len(b); {
		if !identStart(b[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(b) && (identStart(b[j]) || b[j] >= '0' && b[j] <= '9') {
			j++
		}
		if _, w := want[string(b[i:j])]; w {
			got[string(b[i:j])] = struct{}{}
		}
		i = j
	}
	return got
}

func identStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIdentifier(s string) bool {
	if s == "" || !identStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !identStart(c) && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
