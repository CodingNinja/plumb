package query

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/secrets"
	"plumb.app/backend/internal/store"
)

// ErrNoSubsystem is returned by Capsule when the subsystem, paths or topic match no subsystem of the snapshot.
var ErrNoSubsystem = errors.New("query: no subsystem matches")

// CapsuleRequest names what a capsule is about: exactly one of Subsystem (a key), Paths (the subsystem of the first
// path that has one) or Topic (a case-insensitive match on a subsystem key or title).
type CapsuleRequest struct {
	// Snapshot is the snapshot to read; the zero value means the service's default.
	Snapshot  store.SnapshotKey
	Subsystem string
	Paths     []string
	Topic     string
	// BudgetTokens is clamped to 300-8000; zero means 1500.
	BudgetTokens int
	// Label is the header's snapshot label ("main a83f21d"); empty uses the snapshot name.
	Label string
	// Ledger gives refutations, verifications and finding states; nil means none of them.
	Ledger *ledgerview.Snapshot
}

// CapsuleResult is the capsule and the subsystem it describes.
type CapsuleResult struct {
	Subsystem string
	Capsule   capsule.Capsule
}

// Capsule builds the memory capsule of one subsystem from the same inputs the capsule engine stores, at the
// requested budget. It is deterministic for a given snapshot, ledger and as_of (the service clock's day is the
// header time).
func (s *Service) Capsule(ctx context.Context, req *CapsuleRequest) (CapsuleResult, error) {
	key := req.Snapshot
	if key == (store.SnapshotKey{}) {
		key = s.d.Default
	}
	x, err := s.d.Files.Index(ctx, s.d.RepoID)
	if err != nil {
		return CapsuleResult{}, fmt.Errorf("query: open index: %w", err)
	}
	r, err := OpenCapsuleReaders(x.DB(), s.d.RepoID)
	if err != nil {
		return CapsuleResult{}, err
	}
	sub, err := resolveSubsystem(ctx, r, key, req)
	if err != nil {
		return CapsuleResult{}, err
	}
	label := req.Label
	if label == "" {
		label = key.Name
	}
	corpus, err := LoadCapsuleCorpus(ctx, r, key, CapsuleMeta{Snapshot: label, AsOf: s.d.Clock.Now().Truncate(time.Minute), Ledger: req.Ledger})
	if err != nil {
		return CapsuleResult{}, err
	}
	in, err := corpus.InputsFor(ctx, &sub, req.Paths)
	if err != nil {
		return CapsuleResult{}, err
	}
	MaskCapsuleInputs(&in)
	return CapsuleResult{Subsystem: sub.Key, Capsule: capsule.Build(&in, req.BudgetTokens)}, nil
}

// MaskCapsuleInputs replaces every secret the scanner flags in the text of a capsule's inputs (intents, claims,
// rules, decisions, findings, questions, refutations) with its placeholder ⟦REDACTED:<rule>#n⟧ (APP_DESIGN §13.4):
// a capsule goes to an agent, so it is masked before it is built, and its hash is over the masked text. Numbering
// is per capsule: the same value gets the same number in every section.
func MaskCapsuleInputs(in *capsule.Inputs) {
	m := newMasker()
	m.all(&in.Identity.Name)
	for i := range in.Sources {
		d := &in.Sources[i]
		m.all(&d.Intent, &d.Basis, &d.Distrust)
	}
	for i := range in.Refutations {
		r := &in.Refutations[i]
		m.all(&r.Subject, &r.Predicate, &r.Object, &r.Reason, &r.Correct)
	}
	for i := range in.Constraints {
		c := &in.Constraints[i]
		m.all(&c.Text, &c.EvidenceLoc)
	}
	for i := range in.Decisions {
		d := &in.Decisions[i]
		m.all(&d.Title, &d.Reason, &d.Revisit)
	}
	for i := range in.Directives {
		m.all(&in.Directives[i].Text)
	}
	for i := range in.Findings {
		f := &in.Findings[i]
		m.all(&f.Title, &f.Basis, &f.Reason)
	}
	for i := range in.Questions {
		q := &in.Questions[i]
		m.all(&q.Text, &q.Basis, &q.Revisit)
	}
}

// masker numbers secrets across the strings of one answer, so a value keeps its number wherever it appears.
type masker struct{ seen map[string]map[string]int }

func newMasker() *masker { return &masker{seen: map[string]map[string]int{}} }

// all masks each string in place.
func (m *masker) all(ps ...*string) {
	for _, p := range ps {
		*p = m.mask(*p)
	}
}

func (m *masker) mask(s string) string {
	hits := secrets.Scan(s)
	if len(hits) == 0 {
		return s
	}
	var b strings.Builder
	cur := 0
	for _, h := range hits {
		byValue := m.seen[h.Rule]
		if byValue == nil {
			byValue = map[string]int{}
			m.seen[h.Rule] = byValue
		}
		n, ok := byValue[s[h.Start:h.End]]
		if !ok {
			n = len(byValue) + 1
			byValue[s[h.Start:h.End]] = n
		}
		b.WriteString(s[cur:h.Start])
		b.WriteString(secrets.Placeholder(h.Rule, n))
		cur = h.End
	}
	b.WriteString(s[cur:])
	return b.String()
}

func resolveSubsystem(ctx context.Context, r *CapsuleReaders, key store.SnapshotKey, req *CapsuleRequest) (store.SubsystemRecord, error) {
	switch {
	case req.Subsystem != "":
		subs, _, err := r.Subsystems.Subsystems(ctx, key, store.Page{Limit: store.MaxLimit})
		if err != nil {
			return store.SubsystemRecord{}, fmt.Errorf("query: subsystems: %w", err)
		}
		for i := range subs {
			if subs[i].Key == req.Subsystem {
				return subs[i], nil
			}
		}
	case len(req.Paths) > 0:
		for _, p := range req.Paths {
			rec, ok, err := r.Subsystems.SubsystemOf(ctx, key, p)
			if err != nil {
				return store.SubsystemRecord{}, fmt.Errorf("query: subsystem of %q: %w", p, err)
			}
			if ok {
				return rec, nil
			}
		}
	case req.Topic != "":
		want := strings.ToLower(strings.TrimSpace(req.Topic))
		page := store.Page{Limit: store.MaxLimit}
		for {
			subs, next, err := r.Subsystems.Subsystems(ctx, key, page)
			if err != nil {
				return store.SubsystemRecord{}, fmt.Errorf("query: subsystems: %w", err)
			}
			for i := range subs {
				if subs[i].Status != store.SubsystemRemoved && (strings.Contains(strings.ToLower(subs[i].Key), want) || strings.Contains(strings.ToLower(subs[i].Title), want)) {
					return subs[i], nil
				}
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
	}
	return store.SubsystemRecord{}, ErrNoSubsystem
}
