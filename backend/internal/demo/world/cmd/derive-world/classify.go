package main

import (
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

// verification is a ledger verification seen through the doc's path.
type verification struct {
	At      time.Time
	Commit  string
	By      string
	Method  string
	Note    string
	Literal string // a literal dependency, if the seed has one
	LitFile string
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func titleOf(dc *docCtx) string {
	if dc.p.Title != "" {
		return dc.p.Title
	}
	base := path.Base(dc.raw.Path)
	return strings.TrimSuffix(base, path.Ext(base))
}

// classify fills the identity, intent, authority and lifecycle of a doc.
func (rc *repoCtx) classify(b *builder, dc *docCtx) {
	raw := dc.raw
	d := &dc.d
	d.ID, d.RepoID, d.Path, d.Branch, d.Status = rc.docIDFor(raw.Path), rc.id, raw.Path, raw.Branch, raw.Status
	d.FirstPath = raw.Path
	if f, ok := rc.src.firstPath[raw.Path]; ok {
		d.FirstPath = f
	}
	d.Title = titleOf(dc)
	d.Intent = intentFor(raw.Path, dc.p, rc.cl)
	d.Words, d.ReadingMinutes, d.Bytes = dc.p.Words, readingMinutes(dc.p.Words), int64(len(raw.Content))
	d.Empty, d.Deleted = len(raw.Content) == 0, raw.Deleted
	d.Frontmatter = dc.p.Frontmatter
	d.Tags = docTags(raw.Path, dc.p, d.Intent.Value)
	d.Banners = []world.Banner{}
	d.Symbols = []string{}
	seen := map[string]bool{}
	for _, m := range dc.p.Mentions {
		if !seen[m.Text] {
			seen[m.Text] = true
			d.Symbols = append(d.Symbols, m.Text)
		}
	}
	sort.Strings(d.Symbols)
	d.Demo = raw.Demo
	rc.setHistoryFields(dc)
	rc.setLifecycleAuthority(b, dc)
}

func docTags(p string, pd *parsedDoc, intent string) []string {
	if v := pd.Frontmatter["tags"]; v != "" {
		return splitTags(v)
	}
	set := map[string]bool{strings.ReplaceAll(intent, "_", "-"): true}
	for seg := range strings.SplitSeq(path.Dir(p), "/") {
		switch seg {
		case ".", "docs", "src", "reference", ".cursor":
		default:
			set[strings.TrimSuffix(seg, "s")] = true
		}
	}
	return sortedKeys(set)
}

func (rc *repoCtx) setHistoryFields(dc *docCtx) {
	d := &dc.d
	if dc.raw.Demo {
		head := rc.src.byHash[rc.src.head]
		ch := world.Change{
			Commit: head.Hash, At: head.At, Actor: world.Actor{Kind: "system", Name: "Plumb demo fixture"},
			Subject: "authored for Plumb's demo; not part of the telltale repository",
		}
		d.CreatedBy, d.LastChange = ch, ch
		return
	}
	cs := rc.commitsOf(dc.raw.Path)
	if dc.raw.Deleted {
		if c := rc.src.byHash[dc.raw.DeletedIn]; c != nil {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		// An uncommitted doc: attribute it to the commit its branch or worktree stands on.
		tip := rc.src.byHash[rc.src.head]
		for _, br := range rc.src.branches {
			if br.Name == dc.raw.Branch {
				tip = rc.src.byHash[br.Head]
			}
		}
		for _, wt := range rc.src.worktrees {
			if wt.Branch == dc.raw.Branch {
				tip = rc.src.byHash[wt.Head]
			}
		}
		d.CreatedBy, d.LastChange = changeOf(tip), changeOf(tip)
		d.CreatedBy.Subject = "not committed yet (working tree of " + dc.raw.Branch + ")"
		d.LastChange.Subject = d.CreatedBy.Subject
		return
	}
	d.CreatedBy, d.LastChange = changeOf(cs[0]), changeOf(cs[len(cs)-1])
}

func (rc *repoCtx) setLifecycleAuthority(b *builder, dc *docCtx) {
	d := &dc.d
	p := dc.raw.Path
	asOf := b.asOf
	inbound := len(dc.inbound)
	// Authority signals: simple, listed, additive (the engine's 10.7 reads many more).
	sig := []world.Signal{}
	a := 0.0
	addSig := func(id string, pts float64, detail string) {
		if pts > 0 {
			sig = append(sig, world.Signal{ID: id, Points: pts, Detail: detail})
			a += pts
		}
	}
	addSig("linked_from", math.Min(30, float64(4*inbound)), fmt.Sprintf("linked from %d docs", inbound))
	switch d.Intent.Value {
	case "architecture", "specification", "readme", "decision":
		addSig("intent", 15, "its intent is "+d.Intent.Value)
	case "agent_instructions":
		addSig("intent", 10, "an agent instruction file")
	}
	if canon, ok := rc.cl.familyCanonical[p]; ok && canon == p {
		addSig("newest_in_family", 15, "newest of its version family")
	}
	if canon, ok := rc.cl.familyCanonical[p]; ok && canon == p && rc.mostLinkedIn(canon) {
		addSig("most_linked_in_family", 10, "more inbound links than any other member of its version family")
	}
	if int(asOf.Sub(d.LastChange.At).Hours()/24) <= 60 {
		addSig("recent", 10, "changed in the last 60 days")
	}
	if !strings.Contains(p, "/") {
		addSig("root", 5, "at the repository root")
	}
	dc.authorityA = int(a)
	au := world.Authority{
		Label: world.AuthCurrent, Basis: world.BasisInferred, Signals: sig,
		Reason: fmt.Sprintf("no stronger label applies; authority score %d", int(a)),
	}
	lc := world.Lifecycle{Final: world.LifeActive, Basis: world.BasisInferred, Reason: "no sign it is finished or replaced"}
	tasks := dc.p.Tasks
	if tasks.Total > 0 {
		lc.Tasks = &world.Progress{Done: tasks.Done, Total: tasks.Total}
	}
	days := int(asOf.Sub(d.LastChange.At).Hours() / 24)
	head := strings.Join(dc.p.Lines[:min(len(dc.p.Lines), 8)], "\n")
	switch {
	case dc.raw.Deleted:
		au.Label, au.Basis, au.Reason = world.AuthHistorical, world.BasisObserved, "deleted in "+shortHash(dc.raw.DeletedIn)
		lc = world.Lifecycle{Final: world.LifeArchived, Basis: world.BasisObserved, Reason: "the file is deleted from the default branch"}
	case adrSuperseded(head, p) != "":
		to := adrSuperseded(head, p)
		au = world.Authority{
			Label: world.AuthSuperseded, Basis: world.BasisObserved, Signals: sig, SupersedBy: to,
			Reason: "its Status line says it is superseded by " + to,
		}
		lc = world.Lifecycle{Final: world.LifeSuperseded, Basis: world.BasisObserved, Reason: "Status: Superseded by " + to}
	case rc.cl.familyCanonical[p] != "" && rc.cl.familyCanonical[p] != p:
		to := rc.cl.familyCanonical[p]
		au = world.Authority{
			Label: world.AuthSuperseded, Basis: world.BasisInferred, Signals: sig, SupersedBy: to,
			Reason: fmt.Sprintf("member of a version family; %s is newer and has more inbound links", to),
		}
		lc = world.Lifecycle{Final: world.LifeSuperseded, Basis: world.BasisInferred, Reason: "a newer sibling of the same stem replaces it"}
	case rc.cl.island[p]:
		au.Label, au.Reason = world.AuthHistorical, "part of an island of docs linked only to each other and untouched for months"
		lc = world.Lifecycle{Final: world.LifeHistorical, Basis: world.BasisInferred, Reason: "island: no inbound links from live docs"}
	case d.Intent.Value == "plan" && tasks.Total > 0 && float64(tasks.Done)/float64(tasks.Total) >= 0.9 && days >= 30:
		au.Label, au.Reason = world.AuthHistorical, fmt.Sprintf("%d of %d tasks are checked and the plan is untouched for %d days", tasks.Done, tasks.Total, days)
		lc = world.Lifecycle{Final: world.LifeCompleted, Basis: world.BasisInferred, Reason: au.Reason, Tasks: lc.Tasks}
	case d.Intent.Value == "session_notes" || d.Intent.Value == "investigation":
		au.Label, au.Reason = world.AuthWorkingNotes, "intent "+d.Intent.Value+": hypotheses and session output, not guidance"
	case d.Intent.Value == "design_proposal" || rc.cl.nearDup[p]:
		au.Label, au.Reason = world.AuthProposal, "describes intended behaviour rather than the code today"
	case dc.authorityA >= sourceOfTruthMinA && rc.gapOK(dc):
		au.Label, au.Reason = world.AuthSourceOfTruth, fmt.Sprintf("authority score %d >= %d with a gap of at least %d over its peers", dc.authorityA, sourceOfTruthMinA, sourceOfTruthMinGap)
	}
	au.Contested = rc.cl.contested[p]
	if au.Contested {
		au.Reason += "; contested: README.md and SETUP.md disagree on the Node version"
	}
	if dc.raw.Status == "untracked" {
		lc.Final, lc.Basis, lc.Reason = world.LifeDraft, world.BasisObserved, "uncommitted in the working tree"
	}
	d.Authority, d.Lifecycle = au, lc
}

// mostLinkedIn reports whether the canonical doc has the most inbound links of its version family.
func (rc *repoCtx) mostLinkedIn(canon string) bool {
	mine := len(rc.byPath[canon].inbound)
	for m, c := range rc.cl.familyCanonical {
		if c == canon && m != canon {
			if o := rc.byPath[m]; o != nil && len(o.inbound) >= mine {
				return false
			}
		}
	}
	return true
}

func (rc *repoCtx) gapOK(dc *docCtx) bool {
	canon, ok := rc.cl.familyCanonical[dc.raw.Path]
	if !ok {
		return true
	}
	best := 0
	for m, c := range rc.cl.familyCanonical {
		if c == canon && m != dc.raw.Path {
			if o := rc.byPath[m]; o != nil && o.authorityA > best {
				best = o.authorityA
			}
		}
	}
	return dc.authorityA-best >= sourceOfTruthMinGap
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

// adrSuperseded returns the path a "Status: Superseded by [..](..)" header points to, or "".
func adrSuperseded(head, from string) string {
	for l := range strings.SplitSeq(head, "\n") {
		if m := adrSupersededRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			if p, ok := resolveRelative(from, strings.SplitN(m[1], "#", 2)[0]); ok {
				return p
			}
		}
	}
	return ""
}

// score computes banners, freshness and validity once every doc's lifecycle is known.
func (rc *repoCtx) score(b *builder, dc *docCtx) {
	d := &dc.d
	if len(rc.docs) == 0 {
		return
	}
	rc.setBanners(dc)
	in := &freshnessInput{
		intent: d.Intent.Value, lifecycle: d.Lifecycle.Final, asOf: b.asOf, baseline: d.LastChange.At,
		baselineKind: "last_change", missingDirect: len(dc.missing), brokenLinks: dc.brokenLinks, brokenAnchors: dc.brokenAnchors,
		hasLinks: len(dc.outDocs) > 0 || len(dc.p.Links) > 0,
	}
	v := b.verifs[dc.raw.Path]
	if v != nil && rc.spec.ledger {
		if !v.At.IsZero() && v.At.After(d.CreatedBy.At) && v.At.Before(b.asOf) {
			in.baseline, in.baselineKind = v.At, "verification"
		}
	}
	for _, dp := range dc.deps {
		n := 0
		for _, h := range rc.src.fileCommits[dp.Path] {
			if rc.src.byHash[h].At.After(in.baseline) {
				n++
			}
		}
		switch {
		case dp.Symbol == "":
			in.directChurn = append(in.directChurn, math.Min(1, 0.75*float64(n)))
		case n == 0:
			in.directChurn = append(in.directChurn, 0)
		case n < 3:
			in.directChurn = append(in.directChurn, 0.5)
		default:
			in.directChurn = append(in.directChurn, 1)
		}
	}
	for _, o := range dc.outDocs {
		if t := rc.byPath[o]; t != nil && t.d.Lifecycle.Final == world.LifeSuperseded && d.Lifecycle.Final != world.LifeSuperseded {
			in.related++
		}
	}
	switch {
	case d.Demo:
		in.exempt = "exempt: a demo fixture is not part of the repository, so nothing is measured against the code"
	case d.Intent.Value == "changelog" || d.Intent.Value == "meeting_notes" || d.Intent.Value == "session_notes" || d.Intent.Value == "generated_reference":
		in.exempt = "exempt: " + d.Intent.Value + " docs describe a moment, not the current state"
	case d.Lifecycle.Final == world.LifeSuperseded || d.Lifecycle.Final == world.LifeArchived || d.Lifecycle.Final == world.LifeHistorical:
		in.exempt = "exempt: its lifecycle is " + d.Lifecycle.Final
	}
	for _, e := range b.fx.exp.Findings {
		if e.Path != dc.raw.Path {
			continue
		}
		switch e.Rule {
		case "staleness.freshness@4":
			in.missingDirect++ // the planted scenario moved a directory the doc still names
		case "instructions.command_mismatch@1":
			in.missingStruct++ // a command that no longer matches the manifest
		}
	}
	d.Freshness = computeFreshness(in)
	if d.Freshness.Contributions == nil {
		d.Freshness.Contributions = []world.Signal{}
	}
	d.Validity = rc.validity(dc, v)
}

func (rc *repoCtx) validity(dc *docCtx, v *verification) world.Validity {
	if v == nil || !rc.spec.ledger {
		return world.Validity{State: world.ValidityUnverified, Reason: "no one has verified this document yet"}
	}
	out := world.Validity{
		State: world.ValidityVerified, VerifiedCommit: v.Commit, VerifiedAt: v.At, VerifiedBy: v.By, Method: v.Method, Note: v.Note,
		Reason: "verified by " + v.By + " (" + methodPhrase(v.Method) + ")",
	}
	if v.Literal != "" {
		if !strings.Contains(rc.src.corpus[v.LitFile], v.Literal) {
			out.State = world.ValidityEvidenceBroken
			out.Reason = fmt.Sprintf("the literal %s it was verified against is no longer in %s", v.Literal, v.LitFile)
			return out
		}
	}
	if c := rc.src.byHash[v.Commit]; c != nil {
		if dc.d.LastChange.At.After(v.At) {
			out.State = world.ValidityChanged
			out.Reason = "the doc changed after it was verified"
		}
	}
	return out
}

func (rc *repoCtx) setBanners(dc *docCtx) {
	d := &dc.d
	date := func(t time.Time) string { return t.Format("2 Jan") }
	switch {
	case d.Deleted:
		d.Banners = append(d.Banners, world.Banner{
			Kind: world.BannerDeleted, Commit: shortHash(dc.raw.DeletedIn),
			Text: fmt.Sprintf("Deleted in %s — showing last version", shortHash(dc.raw.DeletedIn)),
		})
	case d.Authority.Label == world.AuthSuperseded:
		t := d.Authority.SupersedBy
		title := t
		if o := rc.byPath[t]; o != nil {
			title = path.Base(t)
		}
		d.Banners = append(d.Banners, world.Banner{
			Kind: world.BannerSuperseded, Target: t,
			Text: fmt.Sprintf("SUPERSEDED by %s since %s — you're reading history", title, date(d.LastChange.At)),
		})
	case d.Authority.Label == world.AuthHistorical:
		d.Banners = append(d.Banners, world.Banner{Kind: world.BannerHistorical, Text: "HISTORICAL — this describes the past, not the system today"})
	case d.Authority.Label == world.AuthWorkingNotes:
		d.Banners = append(d.Banners, world.Banner{Kind: world.BannerWorkingNote, Text: "WORKING NOTES — this is an investigation: hypotheses, not guidance"})
	case d.Authority.Label == world.AuthProposal:
		d.Banners = append(d.Banners, world.Banner{Kind: world.BannerProposal, Text: "PROPOSAL — describes intended behaviour"})
	}
	if d.Branch != rc.src.defaultName && !d.Deleted {
		d.Banners = append(d.Banners, world.Banner{
			Kind: world.BannerOtherBranch, Branch: d.Branch,
			Text: "Exists only on " + d.Branch,
		})
	}
}
