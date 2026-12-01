package derive

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"sync"

	"plumb.app/backend/internal/store"
)

// Staged findings (decisions/b2-46-settled.md). During an L2 pass the engines write the findings family (findings,
// suppression matches, fingerprint aliases, attention items) to a findingStage in memory instead of to the store.
// The engines that read those rows in the same pass (suppress, attention) read them back from the stage. When the
// snapshot's checks have finished the runner swaps the stage into the store in one transaction
// (store.AtomicFindingWriter), so a reader sees the previous findings until the new ones are complete, never a
// partial set, and an engine that fails leaves the previous rows of its table. A pass that errors or is cancelled
// swaps nothing.

// FindingsSwap is what the swap of a snapshot's staged findings did. Added, Removed and Changed compare the swapped
// findings with the ones they replaced by fingerprint (changed: severity or evidence differ).
type FindingsSwap struct {
	Swapped                 bool
	Added, Removed, Changed int
}

type findingStage struct {
	base store.FindingStore
	key  store.SnapshotKey

	mu       sync.Mutex
	findings []store.FindingRecord
	matches  []store.SuppressionMatch
	aliases  []store.FingerprintAlias
	items    []store.AttentionItem
	has      struct{ findings, matches, aliases, items bool }
}

var _ store.FindingStore = (*findingStage)(nil)

func newFindingStage(base store.FindingStore, key store.SnapshotKey) *findingStage {
	return &findingStage{base: base, key: key}
}

// Update runs fn against a recorder: the Replace calls of fn are kept in the stage when fn returns nil, and
// nothing reaches the store.
func (s *findingStage) Update(_ context.Context, fn func(store.FindingTx) error) error {
	rec := &stageTx{key: s.key}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.has.findings {
		s.findings, s.has.findings = rec.findings, true
	}
	if rec.has.matches {
		s.matches, s.has.matches = rec.matches, true
	}
	if rec.has.aliases {
		s.aliases, s.has.aliases = rec.aliases, true
	}
	if rec.has.items {
		s.items, s.has.items = rec.items, true
	}
	return nil
}

// stageTx collects one Update's Replace calls. Like the store it refuses a finding without evidence and a repeated
// natural key, so the engine that wrote them is the one that fails.
type stageTx struct {
	key      store.SnapshotKey
	err      error
	findings []store.FindingRecord
	matches  []store.SuppressionMatch
	aliases  []store.FingerprintAlias
	items    []store.AttentionItem
	has      struct{ findings, matches, aliases, items bool }
}

func (t *stageTx) check(key store.SnapshotKey) error {
	if key != t.key {
		return fmt.Errorf("derive: staged findings of %s were asked for %s", t.key.ViewID(), key.ViewID())
	}
	return nil
}

func (t *stageTx) fail(err error) error {
	if t.err == nil {
		t.err = err
	}
	return err
}

func (t *stageTx) ReplaceFindings(key store.SnapshotKey, findings iter.Seq[store.FindingRecord]) error {
	if err := t.check(key); err != nil {
		return t.fail(err)
	}
	recs := slices.Collect(findings)
	seen := make(map[string]bool, len(recs))
	for i := range recs {
		switch {
		case len(recs[i].Evidence) == 0:
			return t.fail(fmt.Errorf("%w: finding %s", store.ErrNoEvidence, recs[i].Fingerprint))
		case seen[recs[i].Fingerprint]:
			return t.fail(fmt.Errorf("derive: finding %s appears twice", recs[i].Fingerprint))
		}
		seen[recs[i].Fingerprint] = true
	}
	t.findings, t.has.findings = recs, true
	return nil
}

func (t *stageTx) ReplaceSuppressionMatches(key store.SnapshotKey, matches iter.Seq[store.SuppressionMatch]) error {
	if err := t.check(key); err != nil {
		return t.fail(err)
	}
	t.matches, t.has.matches = slices.Collect(matches), true
	return nil
}

func (t *stageTx) ReplaceFingerprintAliases(key store.SnapshotKey, aliases iter.Seq[store.FingerprintAlias]) error {
	if err := t.check(key); err != nil {
		return t.fail(err)
	}
	t.aliases, t.has.aliases = slices.Collect(aliases), true
	return nil
}

func (t *stageTx) ReplaceAttentionItems(key store.SnapshotKey, items iter.Seq[store.AttentionItem]) error {
	if err := t.check(key); err != nil {
		return t.fail(err)
	}
	t.items, t.has.items = slices.Collect(items), true
	return nil
}

// severityRank orders severities most severe first, as the store lists them.
func severityRank(s string) int {
	switch s {
	case "critical":
		return 0
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	}
	return 4
}

func matchesFilter(r *store.FindingRecord, f *store.FindingFilter) bool {
	switch {
	case len(f.Rules) > 0 && !slices.Contains(f.Rules, r.Rule.String()):
		return false
	case len(f.Categories) > 0 && !slices.Contains(f.Categories, r.Category):
		return false
	case len(f.Severities) > 0 && !slices.Contains(f.Severities, r.Severity):
		return false
	case len(f.Bases) > 0 && !slices.Contains(f.Bases, r.Basis):
		return false
	case f.SubjectKind != "" && (r.Subject.Kind != f.SubjectKind || r.Subject.ID != f.SubjectID):
		return false
	}
	return true
}

// slicePage returns the page of rows the cursor (a row offset) and limit select.
func slicePage[T any](rows []T, p store.Page) ([]T, store.Cursor, error) {
	p = p.Normalize()
	from := 0
	if p.Cursor != "" {
		n, err := strconv.Atoi(string(p.Cursor))
		if err != nil || n < 0 {
			return nil, "", store.ErrInvalidCursor
		}
		from = min(n, len(rows))
	}
	to := min(from+p.Limit, len(rows))
	next := store.Cursor("")
	if to < len(rows) {
		next = store.Cursor(strconv.Itoa(to))
	}
	return slices.Clone(rows[from:to]), next, nil
}

// Findings serves the staged findings once an engine has written them, the store's otherwise (the previous run's).
func (s *findingStage) Findings(ctx context.Context, key store.SnapshotKey, f store.FindingFilter, p store.Page) ([]store.FindingRecord, store.Cursor, error) {
	s.mu.Lock()
	staged, rows := s.has.findings && key == s.key, []store.FindingRecord(nil)
	if staged {
		for i := range s.findings {
			if matchesFilter(&s.findings[i], &f) {
				rows = append(rows, s.findings[i])
			}
		}
	}
	s.mu.Unlock()
	if !staged {
		return s.base.Findings(ctx, key, f, p)
	}
	slices.SortStableFunc(rows, func(a, b store.FindingRecord) int {
		return cmp.Or(cmp.Compare(severityRank(string(a.Severity)), severityRank(string(b.Severity))), cmp.Compare(a.Fingerprint, b.Fingerprint))
	})
	return slicePage(rows, p)
}

func (s *findingStage) Finding(ctx context.Context, key store.SnapshotKey, fingerprint string) (store.FindingRecord, error) {
	s.mu.Lock()
	staged, found := s.has.findings && key == s.key, store.FindingRecord{}
	ok := false
	if staged {
		if i := slices.IndexFunc(s.findings, func(r store.FindingRecord) bool { return r.Fingerprint == fingerprint }); i >= 0 {
			found, ok = s.findings[i], true
		}
	}
	s.mu.Unlock()
	switch {
	case !staged:
		return s.base.Finding(ctx, key, fingerprint)
	case !ok:
		return store.FindingRecord{}, store.ErrNotFound
	}
	return found, nil
}

// Previous is always the store's: the findings of the run before the one being staged.
func (s *findingStage) Previous(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.PreviousFinding, store.Cursor, error) {
	return s.base.Previous(ctx, key, p)
}

func (s *findingStage) SuppressionMatches(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
	s.mu.Lock()
	staged, rows := s.has.matches && key == s.key, slices.Clone(s.matches)
	s.mu.Unlock()
	if !staged {
		return s.base.SuppressionMatches(ctx, key, p)
	}
	slices.SortFunc(rows, func(a, b store.SuppressionMatch) int {
		return cmp.Or(cmp.Compare(a.Fingerprint, b.Fingerprint), cmp.Compare(a.SuppressionID, b.SuppressionID))
	})
	return slicePage(rows, p)
}

func (s *findingStage) Aliases(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.FingerprintAlias, store.Cursor, error) {
	s.mu.Lock()
	staged, rows := s.has.aliases && key == s.key, slices.Clone(s.aliases)
	s.mu.Unlock()
	if !staged {
		return s.base.Aliases(ctx, key, p)
	}
	slices.SortFunc(rows, func(a, b store.FingerprintAlias) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	return slicePage(rows, p)
}

func (s *findingStage) AttentionItems(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.AttentionItem, store.Cursor, error) {
	s.mu.Lock()
	staged, rows := s.has.items && key == s.key, slices.Clone(s.items)
	s.mu.Unlock()
	if !staged {
		return s.base.AttentionItems(ctx, key, p)
	}
	slices.SortFunc(rows, func(a, b store.AttentionItem) int {
		return cmp.Or(-cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.ItemKey, b.ItemKey))
	})
	return slicePage(rows, p)
}

// WithoutEvidence is the store's: staged findings are checked when they are staged.
func (s *findingStage) WithoutEvidence(ctx context.Context, key store.SnapshotKey) (int, error) {
	return s.base.WithoutEvidence(ctx, key)
}

// swap writes what was staged to the store in one transaction and says how the findings changed. Nothing staged
// swaps nothing. before, when set, runs just before the write (the pipeline marks the snapshot as no longer settling
// there, so a reader woken by the swap's feed rows sees the finished state).
func (s *findingStage) swap(ctx context.Context, before func()) (FindingsSwap, error) {
	var st struct {
		findings []store.FindingRecord
		matches  []store.SuppressionMatch
		aliases  []store.FingerprintAlias
		items    []store.AttentionItem
		has      struct{ findings, matches, aliases, items bool }
	}
	s.mu.Lock()
	st.findings, st.matches, st.aliases, st.items, st.has = s.findings, s.matches, s.aliases, s.items, s.has
	s.mu.Unlock()
	var out FindingsSwap
	if !st.has.findings && !st.has.matches && !st.has.aliases && !st.has.items {
		return out, nil
	}
	if st.has.findings {
		prev, err := pageAll(func(p store.Page) ([]store.PreviousFinding, store.Cursor, error) {
			return s.base.Previous(ctx, s.key, p)
		})
		if err != nil {
			return out, fmt.Errorf("derive: findings before the swap: %w", err)
		}
		out.Added, out.Removed, out.Changed = diffFindings(prev, st.findings)
	}
	if before != nil {
		before()
	}
	write := func(tx store.FindingTx) error {
		if st.has.findings {
			if err := tx.ReplaceFindings(s.key, slices.Values(st.findings)); err != nil {
				return err
			}
		}
		if st.has.aliases {
			if err := tx.ReplaceFingerprintAliases(s.key, slices.Values(st.aliases)); err != nil {
				return err
			}
		}
		if st.has.matches {
			if err := tx.ReplaceSuppressionMatches(s.key, slices.Values(st.matches)); err != nil {
				return err
			}
		}
		if st.has.items {
			return tx.ReplaceAttentionItems(s.key, slices.Values(st.items))
		}
		return nil
	}
	var err error
	if a, ok := s.base.(store.AtomicFindingWriter); ok {
		err = a.UpdateAtomic(ctx, write)
	} else {
		err = s.base.Update(ctx, write)
	}
	if err != nil {
		return FindingsSwap{}, fmt.Errorf("derive: swap findings: %w", err)
	}
	out.Swapped = true
	return out, nil
}

// diffFindings counts the findings added, removed and changed (severity or evidence hash) between prev and now.
func diffFindings(prev []store.PreviousFinding, now []store.FindingRecord) (added, removed, changed int) {
	old := make(map[string]*store.PreviousFinding, len(prev))
	for i := range prev {
		old[prev[i].Fingerprint] = &prev[i]
	}
	for i := range now {
		o, ok := old[now[i].Fingerprint]
		switch {
		case !ok:
			added++
		case o.Severity != now[i].Severity || o.EvidenceHash != now[i].EvidenceHash:
			changed++
		}
		delete(old, now[i].Fingerprint)
	}
	return added, len(old), changed
}
