package annotations

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store"
)

// Labels give an entry its human-readable labels. Either func may be nil (no labels): the judgments are the same.
type Labels struct {
	// DocPath is the current path of a document ("" when unknown).
	DocPath func(docUID string) string
	// Finding is the rule and subject document of a finding ("" when the index does not have it).
	Finding func(fingerprint string) (rule, docUID string)
}

func (l *Labels) path(uid string) string {
	if l == nil || l.DocPath == nil || uid == "" {
		return ""
	}
	return l.DocPath(uid)
}

func (l *Labels) finding(fp string) (rule, uid string) {
	if l == nil || l.Finding == nil {
		return "", ""
	}
	return l.Finding(fp)
}

// Build turns the ledger snapshot of one repository into the shared file: the judgments a person made at the Mac
// (actor kind human, never attested), with document ids mapped to their canonical id (doc aliases). Only the newest
// verification per document (and claim or section) is kept, since that is the one the checks use; refutations a
// person revoked stay out; tripwires keep their on/off switch, which is the judgment itself.
// generatedBy names the writer ("Plumb 1.0 (412)").
func Build(led *ledgerview.Snapshot, l *Labels, generatedBy string) *File {
	rows := led.Rows()
	f := &File{Version: Version, GeneratedBy: generatedBy}
	canon := led.Canonical
	for i := range rows.FindingStates {
		s := &rows.FindingStates[i]
		if s.ActorKind != ledgerview.Human || s.Attested {
			continue
		}
		rule, uid := l.finding(s.Fingerprint)
		if uid != "" {
			uid = canon(uid)
		}
		f.FindingStates = append(f.FindingStates, FindingState{
			Fingerprint: s.Fingerprint, Rule: rule, Doc: l.path(uid), DocUID: uid, State: s.State, Reason: s.Reason,
			EvidenceHash: s.EvidenceHash, ReopenOnChange: s.ReopenOnChange, At: FormatAt(s.At),
		})
	}
	for i := range rows.Suppressions {
		s := &rows.Suppressions[i]
		if s.ActorKind != ledgerview.Human {
			continue
		}
		uid := ""
		if s.DocID != "" {
			uid = canon(s.DocID)
		}
		f.Suppressions = append(f.Suppressions, Suppression{
			Rule: s.RuleID, Category: s.Category, Doc: l.path(uid), DocUID: uid, PathGlob: s.PathGlob, Intent: s.Intent,
			Reason: s.Reason, At: FormatAt(s.At), ExpiresAt: FormatAt(s.ExpiresAt),
		})
	}
	for i := range rows.DocOverrides {
		o := &rows.DocOverrides[i]
		if o.ActorKind != ledgerview.Human {
			continue
		}
		uid := canon(o.DocID)
		e := DocOverride{
			Doc: l.path(uid), DocUID: uid, Intent: o.Intent, Lifecycle: o.Lifecycle, AuthorityPin: o.AuthorityPin,
			Note: o.Note, At: FormatAt(o.At),
		}
		if o.SupersedesDocID != "" {
			e.SupersedesDocUID = canon(o.SupersedesDocID)
		}
		if o.SupersededByDocID != "" {
			e.SupersededByDocUID = canon(o.SupersededByDocID)
		}
		f.DocOverrides = append(f.DocOverrides, e)
	}
	f.Verifications = verifications(&rows, canon, l)
	for i := range rows.DecisionTripwires {
		t := &rows.DecisionTripwires[i]
		f.Tripwires = append(f.Tripwires, Tripwire{
			Decision: t.DecisionKey, Kind: t.Kind, Pattern: t.Pattern, Enabled: t.Enabled, At: FormatAt(t.At),
		})
	}
	for i := range rows.Refutations {
		r := &rows.Refutations[i]
		if r.ActorKind != ledgerview.Human || r.RevokedAt != 0 {
			continue
		}
		f.Refutations = append(f.Refutations, Refutation{
			Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText, PatternKey: r.PatternKey,
			Reason: r.Reason, CorrectStatement: r.CorrectStatement, Origin: r.Origin, At: FormatAt(r.At),
		})
	}
	return f
}

// verificationKey is what one verification covers: a document, or one claim or section of it.
func verificationKey(uid, claim, section string) string {
	return uid + "\x00" + claim + "\x00" + section
}

// verifications are the newest human verification of each document (claim, section), with its lockfile.
func verifications(rows *ledgerview.Rows, canon func(string) string, l *Labels) []Verification {
	newest := map[string]*ledgerview.Verification{}
	for i := range rows.Verifications {
		v := &rows.Verifications[i]
		if v.ActorKind != ledgerview.Human || v.Basis != "judged" || v.SupersededBy != "" {
			continue
		}
		k := verificationKey(canon(v.DocID), v.ClaimKey, v.SectionAnchor)
		if old, ok := newest[k]; !ok || cmp.Or(cmp.Compare(v.At, old.At), strings.Compare(v.ID, old.ID)) > 0 {
			newest[k] = v
		}
	}
	deps := map[string][]ledgerview.VerificationDependency{}
	for i := range rows.VerificationDependencies {
		d := &rows.VerificationDependencies[i]
		deps[d.VerificationID] = append(deps[d.VerificationID], *d)
	}
	out := make([]Verification, 0, len(newest))
	for _, k := range slices.Sorted(maps.Keys(newest)) {
		v := newest[k]
		uid := canon(v.DocID)
		e := Verification{
			Doc: l.path(uid), DocUID: uid, ClaimKey: v.ClaimKey, SectionAnchor: v.SectionAnchor,
			DocContentOID: v.DocContentOID, WorktreeDirty: v.WorktreeDirty, Note: v.Note,
			VerifiedAgainst: VerifiedAgainst{Commit: v.VerifiedCommitOID, At: FormatAt(v.At), By: "human"},
		}
		ds := deps[v.ID]
		slices.SortFunc(ds, func(a, b ledgerview.VerificationDependency) int { return cmp.Compare(a.Ordinal, b.Ordinal) })
		for j := range ds {
			d := &ds[j]
			e.VerifiedAgainst.Dependencies = append(e.VerifiedAgainst.Dependencies, Dependency{
				Kind: d.DepKind, Path: d.Path, Key: d.SymbolKey, Literal: d.Literal, Fact: d.FactKey, Hash: d.ContentOID,
				Signature: d.SymbolSignatureHash, Body: d.SymbolBodyHash, Value: d.FactValue, Tier: d.Tier,
			})
		}
		out = append(out, e)
	}
	return out
}

// norm is the refutation text normalisation of the ledger (§9.1.1): lower case with single spaces.
func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// keyOf is the ledger's sha256 of normalised parts joined by 0x1F (records/ledger RecordRefutation).
func keyOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// PatternKey is the refutation pattern key of a subject, predicate and object, as the ledger computes it.
func PatternKey(subject, predicate, object string) string {
	return keyOf(norm(subject), norm(predicate), norm(object))
}

var (
	findingStates = []string{"confirmed", "suspected", "historical", "intentional_exception", "dismissed", "verified_correct"}
	authorityPins = []string{"", "source_of_truth", "not_authoritative", "working_notes", "historical"}
	tripwireKinds = []string{"package", "import", "keyword", "path_glob"}
	origins       = []string{"", "claim", "refusal_report", "session_review", "manual"}
)

func errIf(bad bool, format string, args ...any) error {
	if bad {
		return fmt.Errorf(format, args...)
	}
	return nil
}

func validAt(s string) error {
	_, err := ParseAt(s)
	return err
}

func validUID(s string, optional bool) error {
	if s == "" && optional {
		return nil
	}
	_, err := core.ParseDocUID(s)
	return err
}

func validFindingState(e *FindingState) error {
	return errors.Join(
		errIf(e.Fingerprint == "", "no fingerprint"),
		errIf(!slices.Contains(findingStates, e.State), "state %q", e.State),
		validAt(e.At),
	)
}

func validSuppression(e *Suppression) error {
	return errors.Join(
		errIf(strings.TrimSpace(e.Reason) == "", "no reason"),
		errIf(e.Rule == "" && e.Category == "" && e.DocUID == "" && e.PathGlob == "" && e.Intent == "", "matches nothing"),
		validUID(e.DocUID, true), validAt(e.At), validAt(e.ExpiresAt),
	)
}

func validDocOverride(e *DocOverride) error {
	return errors.Join(
		validUID(e.DocUID, false), validUID(e.SupersedesDocUID, true), validUID(e.SupersededByDocUID, true),
		errIf(!slices.Contains(authorityPins, e.AuthorityPin), "authority_pin %q", e.AuthorityPin),
		validAt(e.At),
	)
}

func validVerification(e *Verification) error {
	_, cerr := core.ParseObjectID(e.VerifiedAgainst.Commit)
	errs := []error{validUID(e.DocUID, false), cerr, errIf(e.DocContentOID == "", "no doc_content_oid"),
		errIf(e.VerifiedAgainst.By != "human", "by %q (only a person's verification is shared)", e.VerifiedAgainst.By),
		validAt(e.VerifiedAgainst.At)}
	for i := range e.VerifiedAgainst.Dependencies {
		d := &e.VerifiedAgainst.Dependencies[i]
		errs = append(errs, errIf(!slices.Contains(store.DependencyKinds, d.Kind) || d.Tier == "",
			"dependency %d: kind %q tier %q", i, d.Kind, d.Tier))
	}
	return errors.Join(errs...)
}

func validTripwire(e *Tripwire) error {
	return errors.Join(
		errIf(e.Decision == "" || e.Pattern == "", "no decision or pattern"),
		errIf(!slices.Contains(tripwireKinds, e.Kind), "kind %q", e.Kind),
		validAt(e.At),
	)
}

func validRefutation(e *Refutation) error {
	return errors.Join(
		errIf(norm(e.Subject) == "" || norm(e.Predicate) == "" || norm(e.Object) == "", "no statement"),
		errIf(strings.TrimSpace(e.Reason) == "", "no reason"),
		errIf(!slices.Contains(origins, e.Origin), "origin %q", e.Origin),
		validAt(e.At),
	)
}
