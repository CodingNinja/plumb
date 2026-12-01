package main

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"plumb.app/backend/internal/demo/world"
)

const (
	budgetHeld  = 12 // items held by the attention budget in telltale
	quietDay    = 2  // helm-ios: quiet start day 2 of 7
	quietLength = 7
)

type todayBuilder struct {
	b      *builder
	rc     *repoCtx
	fs     []world.Finding
	ss     []world.Session
	items  []world.Item
	used   map[string]bool // finding ids already shown
	errors []error
}

func (t *todayBuilder) find(rule, p string) *world.Finding {
	for i := range t.fs {
		f := &t.fs[i]
		if f.Rule == rule && (p == "" || f.SubjectPath == p) {
			return f
		}
	}
	t.errors = append(t.errors, fmt.Errorf("today: no finding %s on %q in %s", rule, p, t.rc.spec.name))
	return nil
}

func strongest(ev []world.Evidence) world.Evidence {
	best := ev[0]
	for _, e := range ev[1:] {
		if basisRank(e.Basis) > basisRank(best.Basis) || basisRank(e.Basis) == basisRank(best.Basis) && e.Weight > best.Weight {
			best = e
		}
	}
	return best
}

func (t *todayBuilder) base(kind, section, title string, dc *docCtx, ev []world.Evidence, at time.Time) world.Item {
	if len(ev) == 0 {
		t.errors = append(t.errors, fmt.Errorf("today: item %q has no evidence", title))
		ev = []world.Evidence{{}}
	}
	sorted := append([]world.Evidence(nil), ev...)
	sort.SliceStable(sorted, func(i, j int) bool { return basisRank(sorted[i].Basis) > basisRank(sorted[j].Basis) })
	return world.Item{
		ID: "i_" + hashHex(12, t.rc.id, kind, dc.d.ID, title), RepoID: t.rc.id, Kind: kind, Section: section, Title: title,
		SubjectKind: "doc", SubjectID: dc.d.ID, SubjectPath: dc.raw.Path, Strongest: strongest(sorted), Evidence: sorted, CreatedAt: at,
	}
}

func (t *todayBuilder) fromFinding(kind string, f *world.Finding, hoursAgo int) *world.Item {
	if f == nil {
		return nil
	}
	dc := t.rc.byPath[f.SubjectPath]
	it := t.base(kind, world.SectionNeedsYou, f.Title, dc, f.Evidence, t.b.asOf.Add(-time.Duration(hoursAgo)*time.Hour))
	it.FindingID, it.Suggestion, it.AI, it.AIPending = f.ID, f.Suggestion, f.AI, f.AIPending
	it.Actions = []string{"C", "V", "E", "X"}
	t.used[f.ID] = true
	t.items = append(t.items, it)
	return &t.items[len(t.items)-1]
}

func (t *todayBuilder) designed(kind, title, path string, ev []world.Evidence, hoursAgo int, actions ...string) *world.Item {
	dc := t.rc.byPath[path]
	if dc == nil {
		t.errors = append(t.errors, fmt.Errorf("today: designed item %q needs doc %s", title, path))
		return nil
	}
	it := t.base(kind, world.SectionNeedsYou, title, dc, ev, t.b.asOf.Add(-time.Duration(hoursAgo)*time.Hour))
	it.Actions = actions
	t.items = append(t.items, it)
	return &t.items[len(t.items)-1]
}

func obsEv(text, p string, line int) world.Evidence {
	return world.Evidence{Text: text, Basis: world.BasisObserved, Weight: weightObserved, Kind: "file", Path: p, Line: line}
}

// telltaleToday builds the full Today of the telltale repo: needs-you items of every kind, items held by the
// attention budget, and what resolved this week.
func (b *builder) telltaleToday(rc *repoCtx, fs []world.Finding, ss []world.Session) ([]world.Item, error) {
	t := &todayBuilder{b: b, rc: rc, fs: fs, ss: ss, used: map[string]bool{}}
	var live, transcript *world.Session
	for i := range ss {
		switch {
		case ss[i].Live:
			live = &ss[i]
		case ss[i].Source == "transcript":
			transcript = &ss[i]
		}
	}
	if live != nil {
		first := live.Docs[0]
		it := t.designed(world.ItemSessionReceipt, "Claude Code is working on "+live.Branch, rc.pathOf(first.DocID),
			[]world.Evidence{{Text: fmt.Sprintf("live session: %d docs touched, started %s", len(live.Docs), live.Start.Format("15:04")), Basis: world.BasisObserved, Weight: weightObserved, Kind: "session"}},
			1, "Mark session reviewed")
		if it != nil {
			it.SessionID = live.ID
		}
	}
	if transcript != nil && len(transcript.Reads) > 0 {
		it := t.designed(world.ItemSessionReceipt, "Claude Code session · read 6 docs, 3 with open findings", rc.pathOf(transcript.Reads[0].DocID),
			[]world.Evidence{
				{Text: "agent read FIRMWARE_INVENTORY.md (a hedged claim) before it summarised without the hedge", Basis: world.BasisObserved, Weight: weightObserved, Kind: "session"},
				{Text: "Couldn't verify: " + transcript.CouldntVerify[0], Basis: world.BasisObserved, Weight: 70, Kind: "session"},
			},
			96, "Mark session reviewed")
		if it != nil {
			it.SessionID = transcript.ID
		}
	}
	if live != nil {
		for _, sd := range live.Docs {
			if sd.Change == "NEW" {
				dc := rc.docByID(sd.DocID)
				it := t.designed(world.ItemNewDocument, "NEW "+pathBase(dc.raw.Path)+" · Working notes · session artifact", dc.raw.Path,
					[]world.Evidence{{Text: "created by Claude Code in the worktree " + rc.src.worktrees[0].Name + ", not linked from any doc", Basis: world.BasisObserved, Weight: weightObserved, Kind: "session"}},
					1, "Keep", "Mark Working notes", "Mark superseded by…", "Archive candidate")
				if it != nil {
					it.SessionID = live.ID
					it.AI = b.aiLine("Reads as bring-up notes: hypotheses about the decoder timeout, not guidance.", dc.raw.Path, 30)
				}
			}
		}
	}
	if c := rc.mostChangedRecently(); c != nil {
		t.designed(world.ItemSignificantChange, fmt.Sprintf("CHG %s · %d changes in 14 days", pathBase(c.raw.Path), c.recent), c.raw.Path,
			[]world.Evidence{{Text: fmt.Sprintf("last change %s: %s", shortHash(c.d.LastChange.Commit), c.d.LastChange.Subject), Basis: world.BasisObserved, Weight: weightObserved, Kind: "commit", Commit: shortHash(c.d.LastChange.Commit)}},
			30, "Review change")
	}
	t.fromFinding(world.ItemFinding, t.find("instructions.dead_reference@2", "CLAUDE.md"), 20)
	t.fromFinding(world.ItemFinding, t.find("integrity.missing_reference@1", "docs/architecture.md"), 21)
	if f := t.find("instructions.conflict@1", ".cursor/rules/architecture.mdc"); f != nil {
		it := t.fromFinding(world.ItemInstructionConflict, f, 22)
		it.AI = b.aiLine("CLAUDE.md bans Combine while the Cursor rule requires it; an agent will follow whichever file it read last.", f.Fingerprint, 55)
	}
	t.fromFinding(world.ItemConflict, t.find("consistency.claim_value_conflict@1", "docs/can/rates.md"), 23)
	if f := t.find("integrity.broken_anchor@1", "docs/telemetry-pipeline.md"); f != nil {
		it := t.fromFinding(world.ItemFlaggedFromPhone, f, 6)
		it.FromDevice, it.AIPending = "Theo's iPhone", true
		it.Title = "Flagged from iPhone: " + f.Title
	}
	t.phoneConfirm()
	t.dejaVu()
	if f := t.find("provenance.refuted_restated@1", "reports/CAPTURE_SUMMARY.md"); f != nil {
		it := t.fromFinding(world.ItemRefutationRederived, f, 5)
		it.Title = "Refutation re-derived: CAPTURE_SUMMARY.md restates \"our binnacle is S12X\""
	}
	if proposal := t.designed(world.ItemProposal, "Proposal from Codex · update can-gateway.md §Sampling", "docs/can-gateway.md",
		[]world.Evidence{{Text: "Codex called propose_change: replace the sampling rate sentence and drop the reference to parse_packet_v1()", Basis: world.BasisObserved, Weight: weightObserved, Kind: "agent"}},
		14, "Accept", "Reject", "Edit…"); proposal != nil {
		proposal.Suggestion = "Plumb never writes to the repo: copy the proposed edit and apply it yourself."
	}
	needs := len(t.items)
	t.held(telltaleHeld(b), world.HeldBudget, 0)
	t.resolved()
	if len(t.errors) > 0 {
		return nil, t.errors[0]
	}
	for i := range t.items[:needs] {
		t.items[i].Section = world.SectionNeedsYou
	}
	return t.items, nil
}

func telltaleHeld(*builder) int { return budgetHeld }

func (t *todayBuilder) phoneConfirm() {
	for i := range t.fs {
		f := &t.fs[i]
		if f.State == world.StateHistorical && f.StateBy == world.ByPhone && f.SubjectPath == "docs/legacy-telemetry/overview.md" {
			dc := t.rc.byPath[f.SubjectPath]
			it := t.base(world.ItemConfirmFromPhone, world.SectionNeedsYou, "Mark "+pathBase(f.SubjectPath)+" Historical?", dc,
				[]world.Evidence{{Text: "You marked its finding Historical on Theo's iPhone. That changes nothing on the Mac until you confirm.", Basis: world.BasisObserved, Weight: weightObserved, Kind: "ledger"}},
				f.StateAt)
			it.FindingID, it.FromDevice, it.Actions = f.ID, "Theo's iPhone", []string{"Mark Historical", "Finding only"}
			t.items = append(t.items, it)
			t.used[f.ID] = true
			return
		}
	}
	t.errors = append(t.errors, errors.New("today: no finding judged Historical on the phone"))
}

func (t *todayBuilder) dejaVu() {
	const adr = "docs/decisions/0007-use-redis-for-rate-limiting.md"
	it := t.designed(world.ItemDejaVu, "Déjà vu: an agent proposed Redis again", adr,
		[]world.Evidence{
			obsEv("ADR-0007 rejected Redis: single-box deploy, no ops budget", adr, 3),
			{Text: "Claude Code's plan (session today) adds the ioredis client for rate limiting", Basis: world.BasisObserved, Weight: 80, Kind: "agent"},
		},
		9, "Reject again", "Reopen the decision")
	if it != nil {
		it.AI = t.b.aiLine("The proposal restates option 1 of ADR-0007 with a different library name.", adr, 70)
	}
}

// held adds items held back by a rule (attention budget or quiet start) from the open findings not yet shown.
func (t *todayBuilder) held(n int, reason string, skip int) {
	var open []*world.Finding
	for i := range t.fs {
		f := &t.fs[i]
		if t.used[f.ID] || f.Attested || (f.State != world.StateSuspected && f.State != world.StateConfirmed) {
			continue
		}
		if reason == world.HeldBudget && (f.Severity == world.SevCritical || f.Severity == world.SevHigh) {
			continue
		}
		open = append(open, f)
	}
	sort.SliceStable(open, func(i, j int) bool { return open[i].Fingerprint < open[j].Fingerprint })
	if skip > len(open) {
		skip = len(open)
	}
	open = open[skip:]
	if n > 0 && len(open) > n {
		open = open[:n]
	}
	for i, f := range open {
		dc := t.rc.byPath[f.SubjectPath]
		it := t.base(world.ItemFinding, world.SectionLater, f.Title, dc, f.Evidence, t.b.asOf.Add(-time.Duration(2+i*2)*time.Hour))
		it.FindingID, it.HeldReason, it.Suggestion, it.AI, it.Actions = f.ID, reason, f.Suggestion, f.AI, []string{"C", "V", "E", "X"}
		if i == 1 && f.Basis == world.BasisInferred {
			it.AIPending = true
		}
		t.items = append(t.items, it)
		t.used[f.ID] = true
	}
}

func (t *todayBuilder) resolved() {
	cutoff := t.b.asOf.Add(-weekHours * time.Hour)
	for i := range t.fs {
		f := &t.fs[i]
		if f.StateAt.Before(cutoff) || f.StateAt.After(t.b.asOf) {
			continue
		}
		var by string
		switch f.State {
		case world.StateResolved:
			by = "auto"
		case world.StateVerified, world.StateDismissed, world.StateIntentional:
			by = "user"
		default:
			continue
		}
		dc := t.rc.byPath[f.SubjectPath]
		it := t.base(world.ItemFinding, world.SectionResolved, f.Title, dc, f.Evidence, f.DetectedAt)
		it.FindingID, it.ResolvedAt, it.ResolvedBy, it.Actions = f.ID, f.StateAt, by, []string{}
		t.items = append(t.items, it)
	}
}

func pathBase(p string) string { return path1(p) }

// helmToday builds the Today of a repo in quiet start: only observed High and Critical findings are shown;
// everything else waits in Findings and counts toward the banner.
func (b *builder) quietToday(rc *repoCtx, fs []world.Finding) ([]world.Item, int, error) {
	t := &todayBuilder{b: b, rc: rc, fs: fs, used: map[string]bool{}}
	held := 0
	for i := range fs {
		f := &fs[i]
		if f.State != world.StateSuspected && f.State != world.StateConfirmed {
			continue
		}
		if f.Basis == world.BasisObserved && (f.Severity == world.SevCritical || f.Severity == world.SevHigh) {
			it := t.fromFinding(world.ItemFinding, f, 3+len(t.items))
			if f.Rule == "instructions.conflict@1" {
				it.Kind = world.ItemInstructionConflict
			}
			continue
		}
		held++
	}
	t.held(0, world.HeldQuietStart, 0)
	if len(t.errors) > 0 {
		return nil, 0, t.errors[0]
	}
	return t.items, held, nil
}

func headline(needs int, drifting bool) string {
	switch {
	case drifting:
		if needs == 1 {
			return "1 key document mentions code that was deleted."
		}
		return fmt.Sprintf("%d key documents mention code that was deleted.", needs)
	case needs == 0:
		return "Nothing needs you today."
	case needs == 1:
		return "1 thing needs your judgment."
	}
	return fmt.Sprintf("%d things need your judgment.", needs)
}

func countSection(items []world.Item, repo, section string) int {
	n := 0
	for i := range items {
		if (repo == "" || items[i].RepoID == repo) && items[i].Section == section {
			n++
		}
	}
	return n
}

func countAuto(items []world.Item, repo string) int {
	n := 0
	for i := range items {
		if (repo == "" || items[i].RepoID == repo) && items[i].Section == world.SectionResolved && items[i].ResolvedBy == "auto" {
			n++
		}
	}
	return n
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
