package main

import (
	"path"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

// stateSpec is one designed judgment: which state, by whom, and how long ago.
type stateSpec struct {
	state    string
	by       string
	reason   string
	recent   bool // within the 7 days before as_of ("Resolved this week")
	reopened bool
	attested bool
}

const (
	resolvedAutoCount = 17
	resolvedUserCount = 4
	weekHours         = 7 * 24
)

// statePlan is the designed spread of states over the deterministic extras (sorted by fingerprint).
func statePlan() []stateSpec {
	var plan []stateSpec
	for range resolvedAutoCount {
		plan = append(plan, stateSpec{state: world.StateResolved, by: world.BySystem, recent: true})
	}
	plan = append(plan,
		stateSpec{state: world.StateVerified, by: world.ByMac, recent: true, reason: "Checked against the code; still true."},
		stateSpec{state: world.StateVerified, by: world.ByPhone, recent: true, reason: "Fine as is (looked at on iPhone)."},
		stateSpec{state: world.StateDismissed, by: world.ByMac, recent: true, reason: "Noise: the doc is a scratch file."},
		stateSpec{state: world.StateIntentional, by: world.ByMac, recent: true, reason: "Deliberate: kept for the offline bench laptop."},
	)
	add := func(n int, s stateSpec) {
		for range n {
			plan = append(plan, s)
		}
	}
	add(8, stateSpec{state: world.StateVerified, by: world.ByMac, reason: "Verified against the code on the bench day."})
	add(3, stateSpec{state: world.StateVerified, by: world.ByPhone, reason: "Fine as is (looked at on iPhone)."})
	add(5, stateSpec{state: world.StateHistorical, by: world.ByMac, reason: "Describes how the first prototype worked."})
	add(5, stateSpec{state: world.StateIntentional, by: world.ByMac, reason: "Deliberate: the duplicate is for offline use."})
	add(3, stateSpec{state: world.StateIntentional, by: world.ByPhone, reason: "Deliberate: the owner asked for this wording (reason required from the phone)."})
	add(5, stateSpec{state: world.StateDismissed, by: world.ByMac, reason: "Not a real problem for this repo."})
	add(3, stateSpec{state: world.StateDismissed, by: world.ByPhone, reason: "Noise: auto-generated heading (reason required from the phone)."})
	add(2, stateSpec{reopened: true, by: world.ByMac, reason: "Evidence changed since you marked it Verified correct."})
	add(2, stateSpec{attested: true, by: world.ByAgent, reason: "Agent says: intentional"})
	return plan
}

func (b *builder) commitBefore(rc *repoCtx, t time.Time) string {
	for i := range rc.src.commits {
		if !rc.src.commits[i].At.After(t) && rc.src.commitBranch[rc.src.commits[i].Hash] == rc.src.defaultName {
			return rc.src.commits[i].Hash
		}
	}
	return rc.src.head
}

// assignStates applies scopes, designed judgments and the cyclic spread. It only runs for the full repo.
func (b *builder) assignStates(rc *repoCtx, fs []world.Finding) []world.Scope {
	idx := map[string][]int{}
	for i := range fs {
		idx[fs[i].Rule] = append(idx[fs[i].Rule], i)
	}
	scopes := b.makeScopes(rc, fs, idx)
	used := map[int]bool{}
	for si := range scopes {
		sc := &scopes[si]
		if sc.Revoked || !sc.Expires.IsZero() {
			continue
		}
		for i := range fs {
			f := &fs[i]
			if f.Rule != sc.Rule || used[i] {
				continue
			}
			match := sc.DocID != "" && f.SubjectID == sc.DocID
			if sc.Glob != "" {
				ok, _ := path.Match(sc.Glob, f.SubjectPath)
				match = ok
			}
			if match {
				f.State, f.StateBy, f.StateAt, f.StateReason, f.ScopeID = world.StateSuppressed, world.ByMac, sc.CreatedAt, "Covered by a scope: "+sc.Reason, sc.ID
				used[i] = true
			}
		}
	}
	// Designed: the iPhone "Historical" judgment that raises the Mac's "Mark the doc Historical?" item.
	phoneDoc := "docs/legacy-telemetry/overview.md"
	for i := range fs {
		f := &fs[i]
		if f.SubjectPath == phoneDoc && !used[i] {
			f.State, f.StateBy, f.StateAt = world.StateHistorical, world.ByPhone, b.asOf.Add(-5*time.Hour)
			f.StateReason = "Marked Historical on Theo's iPhone (finding only; no authority effect)."
			used[i] = true
			break
		}
	}
	extras := []int{}
	for i := range fs {
		if !used[i] && strings.HasPrefix(fs[i].Scenario, "demo:") {
			extras = append(extras, i)
		}
	}
	sort.SliceStable(extras, func(i, j int) bool { return fs[extras[i]].Fingerprint < fs[extras[j]].Fingerprint })
	plan := statePlan()
	recentN, oldN := 0, 0
	for n, i := range extras {
		if n >= len(plan) {
			break
		}
		spec, f := plan[n], &fs[i]
		var at time.Time
		if spec.recent {
			at = b.asOf.Add(-time.Duration(3+recentN*7%(weekHours-6)) * time.Hour)
			recentN++
		} else {
			at = b.asOf.Add(-time.Duration(8*24+oldN*31) * time.Hour)
			oldN++
		}
		f.StateBy, f.StateAt, f.StateReason = spec.by, at, spec.reason
		switch {
		case spec.attested:
			f.Attested, f.StateBy = true, world.ByAgent
		case spec.reopened:
			f.State, f.Reopened = world.StateSuspected, true
		case spec.state == world.StateResolved:
			f.State, f.ResolvedBy = world.StateResolved, b.commitBefore(rc, at)
			f.StateReason = "resolved by " + shortHash(f.ResolvedBy)
		default:
			f.State = spec.state
		}
		used[i] = true
	}
	return scopes
}

func (b *builder) makeScopes(rc *repoCtx, fs []world.Finding, idx map[string][]int) []world.Scope {
	var out []world.Scope
	mara := world.Actor{Kind: "human", Name: "Mara Lindqvist"}
	priya := world.Actor{Kind: "human", Name: "Priya Raman"}
	// A: the directory with the most orphan findings becomes a "rule for docs like this" scope.
	counts := map[string]int{}
	for _, i := range idx["orphan.no_inbound@1"] {
		counts[path.Dir(fs[i].SubjectPath)]++
	}
	delete(counts, ".") // a root-level glob would cover every root doc
	dirs := sortedKeys(counts)
	sort.SliceStable(dirs, func(i, j int) bool { return counts[dirs[i]] > counts[dirs[j]] })
	if len(dirs) > 0 {
		glob := dirs[0] + "/*"
		out = append(out, world.Scope{
			ID: "s_" + hashHex(12, rc.id, "A", glob), RepoID: rc.id, Kind: "rule_for_docs_like_this", Rule: "orphan.no_inbound@1",
			Glob: glob, Reason: "Notes in " + dirs[0] + " are filed by date, not linked.", CreatedBy: mara, CreatedAt: b.asOf.Add(-40 * 24 * time.Hour),
		})
	}
	// B: one doc with a long-unchanged finding gets a whole-doc scope (⌥E).
	if l := idx["staleness.long_unchanged@1"]; len(l) > 0 {
		f := fs[l[0]]
		out = append(out, world.Scope{
			ID: "s_" + hashHex(12, rc.id, "B", f.SubjectID), RepoID: rc.id, Kind: "doc", Rule: f.Rule, DocID: f.SubjectID,
			Reason: "Kept for the 2025 hardware; it is not meant to change.", CreatedBy: priya, CreatedAt: b.asOf.Add(-25 * 24 * time.Hour),
		})
	}
	// C: a revoked scope (its findings are back); D: an expired scope.
	out = append(out, world.Scope{
		ID: "s_" + hashHex(12, rc.id, "C"), RepoID: rc.id, Kind: "rule_for_docs_like_this", Rule: "quality.thin_document@1", Glob: "docs/notes/*",
		Reason: "Stubs are fine while the notes are being written.", CreatedBy: mara, CreatedAt: b.asOf.Add(-60 * 24 * time.Hour), Revoked: true,
	}, world.Scope{
		ID: "s_" + hashHex(12, rc.id, "D"), RepoID: rc.id, Kind: "rule_for_docs_like_this", Rule: "staleness.long_unchanged@1", Glob: "docs/field-notes/*",
		Reason: "Field notes are frozen after each trip; revisit after the autumn trip.", CreatedBy: priya, CreatedAt: b.asOf.Add(-90 * 24 * time.Hour),
		Expires: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
