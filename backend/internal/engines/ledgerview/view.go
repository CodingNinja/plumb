package ledgerview

import (
	"slices"
	"strings"
)

// Human returns the derivation view of the snapshot (§10.0 line 4262): only rows a person judged. It drops
// companion finding states and attention marks, agent finding states, agent verifications (and their lockfile
// entries) and every other row whose actor is not human; validity, freshness, authority, lifecycle, subsystem
// overrides, suppression and refutation matching read this view and nothing else (§8.6, D-COMP). Rows that carry
// no actor kind (accepted registrations, anchors, aliases) are kept. Agent session rows are dropped: agent rows never
// feed another engine (§10.0 line 4262), so an inferred session cannot change this view's hash; L2 attribution reads
// them from the full snapshot through AgentSessions. The view has its own hash, over the rows it kept.
func (s *Snapshot) Human() *Snapshot {
	r := clone(&s.rows)
	r.FindingStates = slices.DeleteFunc(r.FindingStates, func(f FindingState) bool {
		return f.ActorKind != Human || f.Attested
	})
	r.Verifications = slices.DeleteFunc(r.Verifications, func(v Verification) bool { return v.ActorKind != Human })
	kept := make(map[string]bool, len(r.Verifications))
	for i := range r.Verifications {
		kept[r.Verifications[i].ID] = true
	}
	r.VerificationDependencies = slices.DeleteFunc(r.VerificationDependencies, func(d VerificationDependency) bool {
		return !kept[d.VerificationID]
	})
	// A verification that a dropped (agent) row superseded or was promoted from keeps no dangling reference.
	for i := range r.Verifications {
		if r.Verifications[i].SupersededBy != "" && !kept[r.Verifications[i].SupersededBy] {
			r.Verifications[i].SupersededBy = ""
		}
		if r.Verifications[i].PromotedFrom != "" && !kept[r.Verifications[i].PromotedFrom] {
			r.Verifications[i].PromotedFrom = ""
		}
	}
	r.DocOverrides = slices.DeleteFunc(r.DocOverrides, func(v DocOverride) bool { return v.ActorKind != Human })
	r.SubsystemOverrides = slices.DeleteFunc(r.SubsystemOverrides, func(v SubsystemOverride) bool { return v.ActorKind != Human })
	r.Suppressions = slices.DeleteFunc(r.Suppressions, func(v Suppression) bool { return v.ActorKind != Human })
	r.Refutations = slices.DeleteFunc(r.Refutations, func(v Refutation) bool { return v.ActorKind != Human })
	r.AttentionMarks = slices.DeleteFunc(r.AttentionMarks, func(v AttentionMark) bool { return v.ActorKind != Human })
	r.AlignmentMarks = slices.DeleteFunc(r.AlignmentMarks, func(v AlignmentMark) bool { return v.ActorKind != Human })
	r.AgentSessions = nil
	return mustFinish(s.repoID, &r)
}

// AgentSessions returns the agent session windows of the full snapshot, the explicit accessor for L2 attribution
// (Human() carries none). The slice is a copy.
func (s *Snapshot) AgentSessions() []AgentSession { return slices.Clone(s.rows.AgentSessions) }

// EffectiveState is the state of a finding as triage shows it (attention only, never derivation): the newer of the
// human and the companion row, and a tie goes to the human row, so either device can reverse the other. Agent rows
// are never effective (see AgentSays). ok is false when neither a human nor a companion row exists.
func (s *Snapshot) EffectiveState(fingerprint string) (state FindingState, ok bool) {
	for _, f := range s.rows.FindingStates {
		if f.Fingerprint != fingerprint || f.Attested {
			continue
		}
		switch f.ActorKind {
		case Human:
			if !ok || f.At >= state.At {
				state, ok = f, true
			}
		case Companion:
			if !ok || f.At > state.At {
				state, ok = f, true
			}
		case Agent:
			// Agent rows are only "Agent says" (AgentSays).
		}
	}
	return state, ok
}

// AgentSays returns the agent's attested row for a finding ("Agent says"), if any. It is display only: it is never
// the effective state until a human promotes it.
func (s *Snapshot) AgentSays(fingerprint string) (state FindingState, ok bool) {
	for _, f := range s.rows.FindingStates {
		if f.Fingerprint == fingerprint && f.ActorKind == Agent {
			return f, true
		}
	}
	return FindingState{}, false
}

// Canonical resolves a doc id through doc_aliases, one hop: an alias returns its canonical id, anything else
// returns itself (§9.1.2: the writer collapses chains, so one hop is enough).
func (s *Snapshot) Canonical(docID string) string {
	if i, ok := slices.BinarySearchFunc(s.rows.DocAliases, docID, func(a DocAlias, id string) int {
		return compareString(a.AliasDocID, id)
	}); ok {
		return s.rows.DocAliases[i].CanonicalDocID
	}
	return docID
}

// AsOf returns the snapshot as it stood at instant ms (Unix ms UTC, "as of a date", §10.0 line 4263): rows written
// after ms are dropped, a revocation or end after ms is undone, and a verification superseded only after ms is
// current again. The ledger keeps one row per doc override and one per finding actor kind, so a row later
// overwritten cannot be recovered: as-of sees the surviving row or none.
func (s *Snapshot) AsOf(ms int64) *Snapshot {
	r := clone(&s.rows)
	r.Verifications = keepAt(r.Verifications, ms, func(v Verification) int64 { return v.At })
	at := make(map[string]int64, len(s.rows.Verifications))
	for i := range s.rows.Verifications {
		at[s.rows.Verifications[i].ID] = s.rows.Verifications[i].At
	}
	kept := make(map[string]bool, len(r.Verifications))
	for i := range r.Verifications {
		v := &r.Verifications[i]
		kept[v.ID] = true
		if v.SupersededBy != "" && at[v.SupersededBy] > ms {
			v.SupersededBy = ""
		}
	}
	for i := range r.Verifications {
		if p := r.Verifications[i].PromotedFrom; p != "" && !kept[p] {
			r.Verifications[i].PromotedFrom = ""
		}
	}
	r.VerificationDependencies = slices.DeleteFunc(r.VerificationDependencies, func(d VerificationDependency) bool {
		return !kept[d.VerificationID]
	})
	r.FindingStates = keepAt(r.FindingStates, ms, func(v FindingState) int64 { return v.At })
	r.DocOverrides = keepAt(r.DocOverrides, ms, func(v DocOverride) int64 { return v.At })
	r.SubsystemOverrides = keepAt(r.SubsystemOverrides, ms, func(v SubsystemOverride) int64 { return v.At })
	r.Suppressions = keepAt(r.Suppressions, ms, func(v Suppression) int64 { return v.At })
	r.Refutations = keepAt(r.Refutations, ms, func(v Refutation) int64 { return v.At })
	for i := range r.Refutations {
		if r.Refutations[i].RevokedAt > ms {
			r.Refutations[i].RevokedAt = 0
		}
	}
	r.AcceptedRegistrations = keepAt(r.AcceptedRegistrations, ms, func(v AcceptedRegistration) int64 { return v.At })
	r.AgentSessions = keepAt(r.AgentSessions, ms, func(v AgentSession) int64 { return v.StartedAt })
	for i := range r.AgentSessions {
		if r.AgentSessions[i].EndedAt > ms {
			r.AgentSessions[i].EndedAt = 0
		}
	}
	r.AttentionMarks = keepAt(r.AttentionMarks, ms, func(v AttentionMark) int64 { return v.At })
	r.AlignmentMarks = keepAt(r.AlignmentMarks, ms, func(v AlignmentMark) int64 { return v.At })
	for i := range r.AlignmentMarks {
		if r.AlignmentMarks[i].RevokedAt > ms {
			r.AlignmentMarks[i].RevokedAt = 0
		}
	}
	r.DocAnchors = keepAt(r.DocAnchors, ms, func(v DocAnchor) int64 { return v.CapturedAt })
	r.DocAliases = keepAt(r.DocAliases, ms, func(v DocAlias) int64 { return v.At })
	r.InboxMarks = keepAt(r.InboxMarks, ms, func(v InboxMark) int64 { return v.At })
	r.DecisionTripwires = keepAt(r.DecisionTripwires, ms, func(v DecisionTripwire) int64 { return v.At })
	r.DirectiveConfirmations = keepAt(r.DirectiveConfirmations, ms, func(v DirectiveConfirmation) int64 { return v.ConfirmedAt })
	return mustFinish(s.repoID, &r)
}

// keepAt drops the rows whose instant is after ms.
func keepAt[T any](rows []T, ms int64, at func(T) int64) []T {
	return slices.DeleteFunc(rows, func(v T) bool { return at(v) > ms })
}

// mustFinish encodes rows that are a subset of an already validated, already encoded snapshot, which cannot fail.
func mustFinish(repoID string, r *Rows) *Snapshot {
	s, err := finish(repoID, r)
	if err != nil {
		panic("ledgerview: a view of a valid snapshot failed to encode: " + err.Error())
	}
	return s
}

func compareString(a, b string) int { return strings.Compare(a, b) }
