package findings

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// ErrInput reports an input the engine cannot work with.
var ErrInput = errors.New("findings: bad input")

// DocAlias is one ledger doc_aliases row: the alias doc id now stands for the canonical one (§9.1.2).
type DocAlias struct {
	Alias, Canonical string
}

// Previous is one finding of the previous run of the same snapshot.
type Previous struct {
	Fingerprint  string
	Rule         engine.RuleID
	Severity     engine.Severity
	SubjectPath  string
	EvidenceHash string
	// FirstSeen is the finding's first_seen_commit_oid ("" when unknown).
	FirstSeen string
}

// Input is everything Build reads.
type Input struct {
	Rules      *engine.RuleSet
	Candidates []engine.Candidate
	// InstructionDocs are the uids of documents whose findings get the +1 severity (intent agent_instructions);
	// InstructionPaths are their repository paths, for a candidate whose subject is not a document.
	InstructionDocs  map[string]bool
	InstructionPaths map[string]bool
	// Aliases are the ledger's doc_aliases; HasState reports whether the ledger holds a finding state for a
	// fingerprint (nil means none does).
	Aliases  []DocAlias
	HasState func(fingerprint string) bool
	// Previous is the snapshot's stored findings before this run (nil on a cold build).
	Previous []Previous
	// Tip is the oid of the commit the snapshot shows ("" for a folder snapshot).
	Tip string
	// AsOf is the injected clock's value (Unix ms): every finding's detected_at.
	AsOf int64
}

// Finding is one finding row to write.
type Finding struct {
	engine.Finding
	// FirstSeen is first_seen_commit_oid: from the previous run, else the candidate, else this run's tip.
	FirstSeen  string
	DetectedAt int64
	// Bumped reports that the +1 instruction-file severity was applied.
	Bumped bool
}

// Alias is one fingerprint_aliases row: the live fingerprint and the fingerprint the ledger stored its state under.
type Alias struct {
	Fingerprint, LedgerFingerprint string
}

// Resolved is a finding of the previous run that this run no longer has.
type Resolved struct {
	Fingerprint string
	Rule        engine.RuleID
	Severity    engine.Severity
	SubjectPath string
	// Commit is the resolving commit: this run's tip (the first commit whose snapshot lacks the finding).
	Commit string
}

// Diff is the findings diff against the previous run. It is operational: a cold rebuild has no previous run, so it
// is not part of the L2 findings summary (decisions/m4-28-findings-diff.md).
type Diff struct {
	New      []string
	Resolved []Resolved
	// Changed lists fingerprints present in both runs whose evidence hash or severity differs.
	Changed []string
}

// Result is the output of Build. Findings and Aliases are sorted by fingerprint.
type Result struct {
	Findings []Finding
	Aliases  []Alias
	Diff     Diff
	// Duplicates counts candidates dropped because another candidate had the same fingerprint.
	Duplicates int
}

// Build derives the findings of one run. It is a pure function of in, and independent of the candidates' order.
func Build(in *Input) (Result, error) {
	if in.Rules == nil {
		return Result{}, fmt.Errorf("%w: no rule catalogue", ErrInput)
	}
	byFP := make(map[string]Finding, len(in.Candidates))
	dups := 0
	for i := range in.Candidates {
		f, err := engine.NewFinding(&in.Candidates[i], in.Rules)
		if err != nil {
			return Result{}, err
		}
		out := Finding{Finding: f, DetectedAt: in.AsOf}
		if (f.Subject.Kind == engine.NodeDoc && in.InstructionDocs[f.Subject.ID]) ||
			(f.Subject.Path != "" && in.InstructionPaths[f.Subject.Path]) {
			out.Severity = engine.BumpForInstructionFile(out.Severity)
			out.Bumped = true
		}
		if old, ok := byFP[f.Fingerprint]; ok {
			dups++
			if !prefer(&out, &old) {
				continue
			}
		}
		byFP[f.Fingerprint] = out
	}

	prev := make(map[string]Previous, len(in.Previous))
	for _, p := range in.Previous {
		prev[p.Fingerprint] = p
	}
	res := Result{Duplicates: dups}
	for _, fp := range slices.Sorted(maps.Keys(byFP)) {
		f := byFP[fp]
		p, seen := prev[fp]
		switch {
		case seen && p.FirstSeen != "":
			f.FirstSeen = p.FirstSeen
		case f.FirstSeenCommit != "":
			f.FirstSeen = f.FirstSeenCommit
		default:
			f.FirstSeen = in.Tip
		}
		if !seen {
			res.Diff.New = append(res.Diff.New, fp)
		} else if p.EvidenceHash != f.EvidenceHash || p.Severity != f.Severity {
			res.Diff.Changed = append(res.Diff.Changed, fp)
		}
		res.Findings = append(res.Findings, f)
	}
	for _, p := range slices.SortedFunc(maps.Values(prev), func(a, b Previous) int {
		return cmp.Compare(a.Fingerprint, b.Fingerprint)
	}) {
		if _, ok := byFP[p.Fingerprint]; !ok {
			res.Diff.Resolved = append(res.Diff.Resolved, Resolved{
				Fingerprint: p.Fingerprint, Rule: p.Rule, Severity: p.Severity, SubjectPath: p.SubjectPath, Commit: in.Tip,
			})
		}
	}
	res.Aliases = aliases(in, res.Findings)
	return res, nil
}

// prefer reports whether a beats b when two candidates share a fingerprint: the higher severity, then the larger
// evidence hash, then the longer explanation bytes, so the choice does not depend on emission order.
func prefer(a, b *Finding) bool {
	if c := a.Severity.Compare(b.Severity); c != 0 {
		return c > 0
	}
	if c := strings.Compare(a.EvidenceHash, b.EvidenceHash); c != 0 {
		return c > 0
	}
	return bytes.Compare(a.ExplanationJSON, b.ExplanationJSON) > 0
}

// aliases returns the fingerprint aliases (§9.1.2). For a finding whose subject is the canonical doc of doc_aliases
// rows, the fingerprint is recomputed with each alias uid; when the ledger holds a state under that fingerprint
// and none under the live one, the live fingerprint maps to it. Several candidates: the smallest alias uid wins.
func aliases(in *Input, found []Finding) []Alias {
	if in.HasState == nil || len(in.Aliases) == 0 {
		return nil
	}
	byCanon := map[string][]string{}
	for _, a := range in.Aliases {
		if a.Alias != a.Canonical {
			byCanon[a.Canonical] = append(byCanon[a.Canonical], a.Alias)
		}
	}
	for _, l := range byCanon {
		slices.Sort(l)
	}
	var out []Alias
	for i := range found {
		f := &found[i]
		if f.Subject.Kind != engine.NodeDoc || in.HasState(f.Fingerprint) {
			continue
		}
		for _, alias := range byCanon[f.SubjectKey] {
			if afp := engine.Fingerprint(f.Rule, alias, f.EvidenceKey); in.HasState(afp) {
				out = append(out, Alias{Fingerprint: f.Fingerprint, LedgerFingerprint: afp})
				break
			}
		}
	}
	return out
}
