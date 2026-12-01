package annotations

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/ledgerview"
)

// FileActor is the actor_id of the rows Overlay adds: judgments read from the shared file, made by a person on
// some Mac.
const FileActor = "annotations-file"

// Stats say what Overlay did with a file's entries.
type Stats struct {
	// Entries is the file's (valid) judgments; Added those it added to the ledger rows.
	Entries, Added int
	// Overridden counts entries the ledger holds a different judgment for (the ledger wins); entries the ledger
	// already holds as they are are neither added nor overridden.
	Overridden int
}

// keyed holds, per kind, the ledger's keys and the canonical form of what it would write for each key.
type keyed struct {
	have map[string]bool
	same map[string]map[string]bool // key -> the ledger's entries (labels stripped, canonical JSON)
}

func newKeyed() *keyed { return &keyed{have: map[string]bool{}, same: map[string]map[string]bool{}} }

func (k *keyed) add(key string, entry any) {
	k.have[key] = true
	if entry == nil {
		return
	}
	if k.same[key] == nil {
		k.same[key] = map[string]bool{}
	}
	k.same[key][canonical(entry)] = true
}

// decide reports whether the file's entry under key is added; when not, whether it counts as overridden.
func (k *keyed) decide(key string, entry any, st *Stats) bool {
	if !k.have[key] {
		st.Added++
		return true
	}
	if !k.same[key][canonical(entry)] {
		st.Overridden++
	}
	return false
}

func canonical(v any) string {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return ""
	}
	return string(b)
}

// rowID is the id of a row made from a file entry: stable for the same entry, so a rebuild gives the same rows.
func rowID(kind string, entry any) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + canonical(entry)))
	return "file-" + kind + "-" + hex.EncodeToString(sum[:12])
}

func suppressionKey(rule, category, uid, glob, intent string) string {
	return strings.Join([]string{rule, category, uid, glob, intent}, "\x00")
}

func tripwireKey(decision, kind, pattern string) string {
	return decision + "\x00" + kind + "\x00" + pattern
}

// Overlay returns the ledger rows of led with the judgments of f added where the ledger has none for the same
// thing: the ledger wins on conflict. "The same thing" is a finding (fingerprint), a document (its annotation), a
// document, claim or section (its verification), a scope rule (rule, category, document, glob, intent), a refuted
// statement (pattern key, revoked or not: a revocation is a judgment too) and a tripwire (decision, kind,
// pattern). Rows taken from the file are a person's (actor kind human, actor id FileActor), so every check reads
// them as it reads the ledger's: `plumb check` in CI honours the file.
func Overlay(led *ledgerview.Snapshot, f *File) (ledgerview.Rows, Stats) {
	rows := led.Rows()
	st := Stats{Entries: f.Entries()}
	canon := led.Canonical
	mine := Build(led, nil, "") // the ledger's own entries without labels, to tell overridden from the same

	fsK := newKeyed()
	for i := range rows.FindingStates {
		if s := &rows.FindingStates[i]; s.ActorKind == ledgerview.Human {
			fsK.add(s.Fingerprint, nil)
		}
	}
	for i := range mine.FindingStates {
		fsK.add(mine.FindingStates[i].Fingerprint, stripFinding(mine.FindingStates[i]))
	}
	seen := map[string]bool{}
	for _, e := range newestFirst(f.FindingStates, func(e *FindingState) (string, string) { return e.Fingerprint, e.At }) {
		if seen[e.Fingerprint] || !fsK.decide(e.Fingerprint, stripFinding(e), &st) {
			seen[e.Fingerprint] = true
			continue
		}
		seen[e.Fingerprint] = true
		at, _ := ParseAt(e.At)
		rows.FindingStates = append(rows.FindingStates, ledgerview.FindingState{
			Fingerprint: e.Fingerprint, ActorKind: ledgerview.Human, ActorID: FileActor, State: e.State, Reason: e.Reason,
			EvidenceHash: e.EvidenceHash, ReopenOnChange: e.ReopenOnChange, At: at,
		})
	}

	ovK := newKeyed()
	for i := range rows.DocOverrides {
		ovK.add(canon(rows.DocOverrides[i].DocID), nil)
	}
	for i := range mine.DocOverrides {
		ovK.add(mine.DocOverrides[i].DocUID, stripOverride(mine.DocOverrides[i]))
	}
	clear(seen)
	for _, e := range newestFirst(f.DocOverrides, func(e *DocOverride) (string, string) { return e.DocUID, e.At }) {
		if seen[e.DocUID] || !ovK.decide(e.DocUID, stripOverride(e), &st) {
			seen[e.DocUID] = true
			continue
		}
		seen[e.DocUID] = true
		at, _ := ParseAt(e.At)
		rows.DocOverrides = append(rows.DocOverrides, ledgerview.DocOverride{
			DocID: e.DocUID, Intent: e.Intent, Lifecycle: e.Lifecycle, AuthorityPin: e.AuthorityPin,
			SupersedesDocID: e.SupersedesDocUID, SupersededByDocID: e.SupersededByDocUID, Note: e.Note,
			ActorKind: ledgerview.Human, ActorID: FileActor, At: at,
		})
	}

	vK := newKeyed()
	for i := range rows.Verifications {
		if v := &rows.Verifications[i]; v.ActorKind == ledgerview.Human {
			vK.add(verificationKey(canon(v.DocID), v.ClaimKey, v.SectionAnchor), nil)
		}
	}
	for i := range mine.Verifications {
		v := stripVerification(mine.Verifications[i])
		vK.add(verificationKey(v.DocUID, v.ClaimKey, v.SectionAnchor), v)
	}
	ids := map[string]bool{}
	for _, e := range f.Verifications {
		v := stripVerification(e)
		k := verificationKey(v.DocUID, v.ClaimKey, v.SectionAnchor)
		id := rowID("v", v)
		if ids[id] {
			continue
		}
		ids[id] = true
		if !vK.decide(k, v, &st) {
			continue
		}
		at, _ := ParseAt(e.VerifiedAgainst.At)
		rows.Verifications = append(rows.Verifications, ledgerview.Verification{
			ID: id, DocID: e.DocUID, ClaimKey: e.ClaimKey, SectionAnchor: e.SectionAnchor,
			VerifiedCommitOID: e.VerifiedAgainst.Commit, DocContentOID: e.DocContentOID, WorktreeDirty: e.WorktreeDirty,
			Method: "human_review", Basis: "judged", ActorKind: ledgerview.Human, ActorID: FileActor, Note: e.Note, At: at,
		})
		for j := range e.VerifiedAgainst.Dependencies {
			d := &e.VerifiedAgainst.Dependencies[j]
			rows.VerificationDependencies = append(rows.VerificationDependencies, ledgerview.VerificationDependency{
				VerificationID: id, Ordinal: j, DepKind: d.Kind, Path: d.Path, SymbolKey: d.Key, Literal: d.Literal,
				FactKey: d.Fact, ContentOID: d.Hash, SymbolSignatureHash: d.Signature, SymbolBodyHash: d.Body,
				FactValue: d.Value, Tier: d.Tier,
			})
		}
	}

	sK := newKeyed()
	for i := range rows.Suppressions {
		s := &rows.Suppressions[i]
		uid := ""
		if s.DocID != "" {
			uid = canon(s.DocID)
		}
		sK.add(suppressionKey(s.RuleID, s.Category, uid, s.PathGlob, s.Intent), nil)
	}
	for i := range mine.Suppressions {
		s := stripSuppression(mine.Suppressions[i])
		sK.add(suppressionKey(s.Rule, s.Category, s.DocUID, s.PathGlob, s.Intent), s)
	}
	clear(ids)
	for _, e := range f.Suppressions {
		s := stripSuppression(e)
		id := rowID("s", s)
		if ids[id] {
			continue
		}
		ids[id] = true
		if !sK.decide(suppressionKey(s.Rule, s.Category, s.DocUID, s.PathGlob, s.Intent), s, &st) {
			continue
		}
		at, _ := ParseAt(e.At)
		exp, _ := ParseAt(e.ExpiresAt)
		rows.Suppressions = append(rows.Suppressions, ledgerview.Suppression{
			ID: id, RuleID: e.Rule, Category: e.Category, DocID: e.DocUID, PathGlob: e.PathGlob, Intent: e.Intent,
			Reason: e.Reason, ActorKind: ledgerview.Human, ActorID: FileActor, At: at, ExpiresAt: exp,
		})
	}

	rK := newKeyed()
	for i := range rows.Refutations {
		rK.add(rows.Refutations[i].PatternKey, nil)
	}
	for i := range mine.Refutations {
		r := mine.Refutations[i]
		r.At = ""
		rK.add(r.PatternKey, r)
	}
	clear(ids)
	for _, e := range f.Refutations {
		e.PatternKey = PatternKey(e.Subject, e.Predicate, e.Object) // the key is computed, never trusted from the file
		id := rowID("r", e)
		if ids[id] {
			continue
		}
		ids[id] = true
		cmpE := e
		cmpE.At = ""
		if !rK.decide(e.PatternKey, cmpE, &st) {
			continue
		}
		at, _ := ParseAt(e.At)
		origin := e.Origin
		if origin == "" {
			origin = "manual"
		}
		rows.Refutations = append(rows.Refutations, ledgerview.Refutation{
			ID: id, SubjectText: e.Subject, PredicateText: e.Predicate, ObjectText: e.Object, PatternKey: e.PatternKey,
			SubjectKey: keyOf(norm(e.Subject)), Reason: e.Reason, CorrectStatement: e.CorrectStatement, Origin: origin,
			ActorKind: ledgerview.Human, ActorID: FileActor, At: at,
		})
	}

	tK := newKeyed()
	for i := range rows.DecisionTripwires {
		t := &rows.DecisionTripwires[i]
		tK.add(tripwireKey(t.DecisionKey, t.Kind, t.Pattern), nil)
	}
	for i := range mine.Tripwires {
		t := mine.Tripwires[i]
		t.At = ""
		tK.add(tripwireKey(t.Decision, t.Kind, t.Pattern), t)
	}
	clear(seen)
	for _, e := range newestFirst(f.Tripwires, func(e *Tripwire) (string, string) {
		return tripwireKey(e.Decision, e.Kind, e.Pattern), e.At
	}) {
		k := tripwireKey(e.Decision, e.Kind, e.Pattern)
		t := e
		t.At = ""
		if seen[k] || !tK.decide(k, t, &st) {
			seen[k] = true
			continue
		}
		seen[k] = true
		at, _ := ParseAt(e.At)
		rows.DecisionTripwires = append(rows.DecisionTripwires, ledgerview.DecisionTripwire{
			ID: rowID("t", t), DecisionKey: e.Decision, Kind: e.Kind, Pattern: e.Pattern, Enabled: e.Enabled,
			ActorID: FileActor, At: at,
		})
	}
	return rows, st
}

// newestFirst orders entries by key, newest first, so the first of each key is the one a file with the same key
// twice means (a hand-merged file).
func newestFirst[T any](rows []T, key func(*T) (k, at string)) []T {
	type item struct {
		k, line string
		at      int64
		v       T
	}
	items := make([]item, len(rows))
	for i := range rows {
		k, a := key(&rows[i])
		at, _ := ParseAt(a)
		items[i] = item{k: k, at: at, line: canonical(rows[i]), v: rows[i]}
	}
	slices.SortStableFunc(items, func(a, b item) int {
		return cmp.Or(strings.Compare(a.k, b.k), cmp.Compare(b.at, a.at), strings.Compare(a.line, b.line))
	})
	out := make([]T, len(items))
	for i := range items {
		out[i] = items[i].v
	}
	return out
}

// The strip funcs drop the labels (current path, rule) and the time, which do not change what a judgment says.

func stripFinding(e FindingState) FindingState {
	e.Rule, e.Doc, e.DocUID, e.At = "", "", "", ""
	return e
}

func stripOverride(e DocOverride) DocOverride {
	e.Doc, e.At = "", ""
	return e
}

func stripVerification(e Verification) Verification {
	e.Doc = ""
	return e
}

func stripSuppression(e Suppression) Suppression {
	e.Doc, e.At = "", ""
	return e
}
