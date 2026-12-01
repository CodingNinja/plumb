package findings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// errNoEngineStores is what a handler answers when the repository's index handle or the ledger does not carry the
// engine stores (a daemon older than M4's wiring): the service answers unavailable, it never fakes an empty result.
var errNoEngineStores = errors.New("findings: the runtime does not serve engine stores")

// findingReader is the repository's FindingReader, reached on its index handle.
func findingReader(r kit.Repo) (store.FindingReader, error) {
	fr, ok := kit.As[store.FindingReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no FindingReader on the index of %s", errNoEngineStores, r.ID())
	}
	return fr, nil
}

// ledgerSnapshot reads the repository's ledger rows as one value.
func ledgerSnapshot(ctx context.Context, rt kit.Runtime, id repo.RepoID) (*ledgerview.Snapshot, error) {
	lr, ok := kit.As[store.LedgerSnapshotReader](rt.Ledger())
	if !ok {
		return nil, fmt.Errorf("%w: the ledger is not a LedgerSnapshotReader", errNoEngineStores)
	}
	return lr.Snapshot(ctx, id)
}

// view is what the states of one snapshot's findings are read through: the ledger, the fingerprint aliases (ledger
// states follow doc_aliases, 9.1.2), the suppression matches and the rule catalogue.
type view struct {
	led        *ledgerview.Snapshot
	aliases    map[string]string
	suppressed map[string]bool
	rules      map[string]engine.Rule
	off        []string // checks turned off (checks.off), see checksoff.go
	now        time.Time
}

// loadView reads the ledger and the snapshot's alias and suppression rows.
func loadView(ctx context.Context, rt kit.Runtime, r kit.Repo, fr store.FindingReader, key store.SnapshotKey) (*view, error) {
	led, err := ledgerSnapshot(ctx, rt, r.ID())
	if err != nil {
		return nil, err
	}
	v := &view{led: led, aliases: map[string]string{}, suppressed: map[string]bool{}, rules: ruleCatalogue(), off: checksOff(ctx, rt), now: rt.Clock().Now()}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := fr.Aliases(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for _, a := range rows {
			v.aliases[a.Fingerprint] = a.LedgerFingerprint
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := fr.SuppressionMatches(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for _, m := range rows {
			v.suppressed[m.Fingerprint] = true
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return v, nil
}

// ruleCatalogue is M4's rule catalogue by rule id string (name@version): the registered rules of every pack.
func ruleCatalogue() map[string]engine.Rule {
	rules := derive.FindingRules()
	out := make(map[string]engine.Rule, len(rules))
	for i := range rules {
		out[rules[i].ID.String()] = rules[i]
	}
	return out
}

// effective is a finding's displayed state.
type effective struct {
	State  gen.FindingState
	Actor  gen.StateActor // "" for a system default
	Reason string
	// Reopened is true when a closed state was set and the evidence changed since ('evidence changed' badge).
	Reopened bool
	// Attested is the agent's "Agent says" row, display only.
	Attested *gen.AttestedState
}

// ledgerKey is the fingerprint the ledger holds the finding's state under.
func (v *view) ledgerKey(fp string) string {
	if k, ok := v.aliases[fp]; ok && k != "" {
		return k
	}
	return fp
}

// effectiveOf is the findings_effective view of 9.4 for one finding: the newest human or companion ledger row wins
// over the default state unless it asked to reopen on change and the evidence changed; a suppression match shows the
// finding as suppressed when no ledger row applies.
func (v *view) effectiveOf(rec *store.FindingRecord) effective {
	fp := v.ledgerKey(rec.Fingerprint)
	e := effective{State: gen.FindingState(rec.DefaultState)}
	if row, ok := v.led.EffectiveState(fp); ok {
		if row.ReopenOnChange && row.EvidenceHash != "" && row.EvidenceHash != rec.EvidenceHash {
			e.Reopened = true
		} else {
			e.State, e.Reason = gen.FindingState(row.State), row.Reason
			e.Actor = gen.StateActorHuman
			if row.ActorKind == ledgerview.Companion {
				e.Actor = gen.StateActorCompanion
			}
		}
	}
	if e.Actor == "" && v.suppressed[rec.Fingerprint] {
		e.State = gen.FindingStateSuppressed
	}
	if v.turnedOff(rec) {
		e.State, e.Actor, e.Reason = gen.FindingStateSuppressed, "", ""
	}
	if a, ok := v.led.AgentSays(fp); ok {
		e.Attested = &gen.AttestedState{State: gen.FindingJudgment(a.State), Agent: a.ActorID, At: time.UnixMilli(a.At).UTC()}
	}
	return e
}

// open reports whether the state is one the user still has to judge.
func open(s gen.FindingState) bool {
	return s == gen.FindingStateConfirmed || s == gen.FindingStateSuspected
}

// defaultSnapshot is the repository's default snapshot.
func defaultSnapshot(ctx context.Context, r kit.Repo) (store.Snapshot, error) {
	return kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
}

// eachFinding calls fn for every finding of the snapshot that matches f, in the store's order (most severe first).
func eachFinding(ctx context.Context, fr store.FindingReader, key store.SnapshotKey, f store.FindingFilter, fn func(*store.FindingRecord) error) error { //nolint:gocritic // hugeParam: the filter is passed by value as in store.FindingReader.
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		recs, next, err := fr.Findings(ctx, key, f, page)
		if err != nil {
			return err
		}
		for i := range recs {
			if err := fn(&recs[i]); err != nil {
				return err
			}
		}
		if next == "" {
			return nil
		}
		page.Cursor = next
	}
}
