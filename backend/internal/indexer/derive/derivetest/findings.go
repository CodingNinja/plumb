package derivetest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// Findings is the in-memory store.FindingStore. It keeps the semantics of store/findings.go: each Replace call
// makes one table exactly its input, a finding without evidence fails with store.ErrNoEvidence, and reads are
// sorted. BeginL2 on the Scores fake leaves them (as the real store does).
type Findings struct{ w *world }

var _ store.FindingStore = (*Findings)(nil)

// Update implements store.FindingWriter.
func (f *Findings) Update(ctx context.Context, fn func(store.FindingTx) error) error {
	tx := &findingTx{}
	if err := fn(tx); err != nil {
		return err
	}
	if tx.err != nil {
		return tx.err
	}
	return f.w.apply(ctx, tx.ops)
}

type findingTx struct {
	ops []op
	err error
}

func (t *findingTx) reject(err error) error {
	if t.err == nil {
		t.err = err
	}
	return err
}

var severityOrder = []engine.Severity{engine.Critical, engine.High, engine.Medium, engine.Low, engine.Info}

func checkFinding(f *store.FindingRecord) error {
	switch {
	case len(f.Evidence) == 0:
		return fmt.Errorf("%w: finding %q", store.ErrNoEvidence, f.Fingerprint)
	case len(f.Evidence) > store.MaxFindingEvidence:
		return fmt.Errorf("derivetest: finding %q has %d evidence rows (at most %d)", f.Fingerprint, len(f.Evidence), store.MaxFindingEvidence)
	case f.Fingerprint == "" || f.Rule.IsZero():
		return errors.New("derivetest: finding needs a fingerprint and a rule")
	case !f.Severity.Valid() || !f.Category.Valid() || !f.Basis.Valid():
		return fmt.Errorf("derivetest: finding %q has an invalid severity, category or basis", f.Fingerprint)
	case f.DefaultState != "confirmed" && f.DefaultState != "suspected":
		return fmt.Errorf("derivetest: finding %q has default state %q", f.Fingerprint, f.DefaultState)
	}
	for i := range f.Evidence {
		if !f.Evidence[i].Kind.Valid() {
			return fmt.Errorf("derivetest: finding %q evidence %d has invalid kind %q", f.Fingerprint, i, f.Evidence[i].Kind)
		}
	}
	return nil
}

func (t *findingTx) ReplaceFindings(key store.SnapshotKey, findings iter.Seq[store.FindingRecord]) error {
	recs := slices.Collect(findings)
	seen := map[string]bool{}
	for i := range recs {
		if err := checkFinding(&recs[i]); err != nil {
			return t.reject(err)
		}
		if seen[recs[i].Fingerprint] {
			return t.reject(fmt.Errorf("derivetest: duplicate fingerprint %q", recs[i].Fingerprint))
		}
		seen[recs[i].Fingerprint] = true
		recs[i].Evidence = slices.Clone(recs[i].Evidence)
	}
	slices.SortFunc(recs, func(a, b store.FindingRecord) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	t.ops = append(t.ops, op{key, func(c *ctxState) error { c.st.findings = recs; return nil }})
	return nil
}

func (t *findingTx) ReplaceSuppressionMatches(key store.SnapshotKey, matches iter.Seq[store.SuppressionMatch]) error {
	recs := slices.Collect(matches)
	seen := map[store.SuppressionMatch]bool{}
	for _, m := range recs {
		if m.Fingerprint == "" || m.SuppressionID == "" || seen[m] {
			return t.reject(fmt.Errorf("derivetest: suppression match %+v is empty or duplicated", m))
		}
		seen[m] = true
	}
	slices.SortFunc(recs, func(a, b store.SuppressionMatch) int {
		return cmp.Or(cmp.Compare(a.Fingerprint, b.Fingerprint), cmp.Compare(a.SuppressionID, b.SuppressionID))
	})
	t.ops = append(t.ops, op{key, func(c *ctxState) error { c.st.matches = recs; return nil }})
	return nil
}

func (t *findingTx) ReplaceFingerprintAliases(key store.SnapshotKey, aliases iter.Seq[store.FingerprintAlias]) error {
	recs := slices.Collect(aliases)
	seen := map[string]bool{}
	for _, a := range recs {
		if a.Fingerprint == "" || a.LedgerFingerprint == "" || seen[a.Fingerprint] {
			return t.reject(fmt.Errorf("derivetest: fingerprint alias %+v is empty or duplicated", a))
		}
		seen[a.Fingerprint] = true
	}
	slices.SortFunc(recs, func(a, b store.FingerprintAlias) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	t.ops = append(t.ops, op{key, func(c *ctxState) error { c.st.aliases = recs; return nil }})
	return nil
}

func (t *findingTx) ReplaceAttentionItems(key store.SnapshotKey, items iter.Seq[store.AttentionItem]) error {
	recs := slices.Collect(items)
	seen := map[string]bool{}
	for i := range recs {
		a := &recs[i]
		if a.ItemKey == "" || a.Kind == "" || seen[a.ItemKey] || (a.Severity != "" && !a.Severity.Valid()) {
			return t.reject(fmt.Errorf("derivetest: attention item %q is empty, duplicated or has an invalid severity", a.ItemKey))
		}
		seen[a.ItemKey] = true
	}
	slices.SortFunc(recs, func(a, b store.AttentionItem) int {
		return cmp.Or(cmp.Compare(b.Priority, a.Priority), cmp.Compare(a.ItemKey, b.ItemKey))
	})
	t.ops = append(t.ops, op{key, func(c *ctxState) error { c.st.attention = recs; return nil }})
	return nil
}

func (f *Findings) list(ctx context.Context, key store.SnapshotKey, get func(*snapState) []store.FindingRecord) ([]store.FindingRecord, error) {
	var out []store.FindingRecord
	err := f.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		out = get(st)
		return nil
	})
	for i := range out {
		out[i].Evidence = slices.Clone(out[i].Evidence)
	}
	return out, err
}

func matchFinding(f *store.FindingFilter, r *store.FindingRecord) bool {
	return inList(f.Rules, r.Rule.String()) && inList(f.Categories, r.Category) && inList(f.Severities, r.Severity) &&
		inList(f.Bases, r.Basis) &&
		(f.SubjectKind == "" || (r.Subject.Kind == f.SubjectKind && r.Subject.ID == f.SubjectID))
}

// Findings implements store.FindingReader.
func (f *Findings) Findings(ctx context.Context, key store.SnapshotKey, flt store.FindingFilter, page store.Page) ([]store.FindingRecord, store.Cursor, error) { //nolint:gocritic // hugeParam: the signature is the store interface's.
	all, err := f.list(ctx, key, func(st *snapState) []store.FindingRecord { return slices.Clone(st.findings) })
	if err != nil {
		return nil, "", err
	}
	all = slices.DeleteFunc(all, func(r store.FindingRecord) bool { return !matchFinding(&flt, &r) })
	slices.SortFunc(all, func(a, b store.FindingRecord) int {
		return cmp.Or(cmp.Compare(slices.Index(severityOrder, a.Severity), slices.Index(severityOrder, b.Severity)),
			cmp.Compare(a.Fingerprint, b.Fingerprint))
	})
	return pageOf(all, page)
}

// Finding implements store.FindingReader.
func (f *Findings) Finding(ctx context.Context, key store.SnapshotKey, fingerprint string) (store.FindingRecord, error) {
	all, err := f.list(ctx, key, func(st *snapState) []store.FindingRecord { return slices.Clone(st.findings) })
	if err != nil {
		return store.FindingRecord{}, err
	}
	i := slices.IndexFunc(all, func(r store.FindingRecord) bool { return r.Fingerprint == fingerprint })
	if i < 0 {
		return store.FindingRecord{}, fmt.Errorf("%w: finding %q", store.ErrNotFound, fingerprint)
	}
	return all[i], nil
}

// Previous implements store.FindingReader.
func (f *Findings) Previous(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.PreviousFinding, store.Cursor, error) {
	all, err := f.list(ctx, key, func(st *snapState) []store.FindingRecord { return slices.Clone(st.findings) })
	if err != nil {
		return nil, "", err
	}
	out := make([]store.PreviousFinding, len(all))
	for i := range all {
		out[i] = store.PreviousFinding{
			Fingerprint: all[i].Fingerprint, Rule: all[i].Rule, Severity: all[i].Severity, SubjectPath: all[i].Subject.Path,
			EvidenceHash: all[i].EvidenceHash,
		}
	}
	slices.SortFunc(out, func(a, b store.PreviousFinding) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	return pageOf(out, page)
}

// SuppressionMatches implements store.FindingReader.
func (f *Findings) SuppressionMatches(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
	var out []store.SuppressionMatch
	err := f.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		out = slices.Clone(st.matches)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return pageOf(out, page)
}

// Aliases implements store.FindingReader.
func (f *Findings) Aliases(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.FingerprintAlias, store.Cursor, error) {
	var out []store.FingerprintAlias
	err := f.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		out = slices.Clone(st.aliases)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return pageOf(out, page)
}

// AttentionItems implements store.FindingReader.
func (f *Findings) AttentionItems(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.AttentionItem, store.Cursor, error) {
	var out []store.AttentionItem
	err := f.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		out = slices.Clone(st.attention)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return pageOf(out, page)
}

// WithoutEvidence implements store.FindingReader. The fake rejects a finding without evidence on write, so it is 0
// after every successful write.
func (f *Findings) WithoutEvidence(ctx context.Context, key store.SnapshotKey) (int, error) {
	n := 0
	err := f.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		for i := range st.findings {
			if len(st.findings[i].Evidence) == 0 {
				n++
			}
		}
		return nil
	})
	return n, err
}
