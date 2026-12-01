package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

const (
	fullDesign = "full"
)

func telltaleSpecs() []repoSpec {
	underAny := func(prefixes ...string) func(string) bool {
		return func(p string) bool {
			if strings.HasPrefix(p, "demo/") {
				return false
			}
			for _, pre := range prefixes {
				if strings.HasPrefix(p, pre) {
					return true
				}
			}
			return false
		}
	}
	return []repoSpec{
		{
			name: "telltale", dir: "telltale", design: fullDesign, findings: true, ledger: true,
			desc: "The full telltale fixture: boat telemetry, 148 docs and about 420 commits.",
		},
		{
			name: "helm-ios", dir: "telltale", design: "subset", findings: true, total: 44, indexed: 28,
			desc:     "A labelled subset of telltale's documents under its own repo id: the first index is still running.",
			pick:     underAny("docs/guides/", "docs/runbooks/", "docs/reference/"),
			required: []string{"CLAUDE.md", "AGENTS.md", ".cursor/rules/architecture.mdc", "README.md"},
		},
		{
			name: "edge-proxy", dir: "telltale", design: "lost_access",
			desc: "A small repo that Plumb can no longer reach: the snapshot is two days old.",
			pick: underAny("docs/runbooks/", "docs/release-"),
		},
		{name: "empty-notes", design: "empty", desc: "A repository with no documents yet: every empty state."},
		{
			name: "telltale-shallow", dir: "telltale-shallow", design: "shallow",
			desc: "A depth-20 clone of telltale: its history is partial.",
		},
	}
}

// derive runs the whole derivation and returns the files to write, keyed by path below fixtures-demo.
func derive(ctx context.Context, fixturesDir string) (map[string][]byte, error) {
	fixtures, err := os.OpenRoot(fixturesDir)
	if err != nil {
		return nil, err
	}
	defer discard(fixtures)
	fx, err := readFixtureFiles(fixtures)
	if err != nil {
		return nil, err
	}
	b := &builder{ctx: ctx, fixtures: fixtures, fx: fx, sources: map[string]*source{}, cl: newClusters(&fx.exp)}
	b.w.sources = map[string][]byte{}
	tt, err := b.source("telltale")
	if err != nil {
		return nil, err
	}
	head := tt.byHash[tt.head].At
	// as_of is 09:00 UTC on the day after the fixture HEAD commit: an explicit instant, never the wall clock (S14).
	b.asOf = time.Date(head.Year(), head.Month(), head.Day()+1, 9, 0, 0, 0, time.UTC)
	specs := telltaleSpecs()
	for i := range specs {
		spec := &specs[i]
		rc, err := b.buildRepo(spec)
		if err != nil {
			return nil, fmt.Errorf("repo %s: %w", spec.name, err)
		}
		b.repos = append(b.repos, rc)
	}
	if err := b.loadLedger(); err != nil {
		return nil, err
	}
	for _, rc := range b.repos {
		for _, dc := range rc.docs {
			rc.score(b, dc)
		}
	}
	main := b.repoByName("telltale")
	if err := b.attachSources(main); err != nil {
		return nil, err
	}
	for _, rc := range b.repos {
		if err := b.finishRepo(rc); err != nil {
			return nil, fmt.Errorf("repo %s: %w", rc.spec.name, err)
		}
	}
	b.summarise()
	return b.encode(tt)
}

// finishRepo builds the per-repo findings, claims, sessions, scopes and Today.
func (b *builder) finishRepo(rc *repoCtx) error {
	for _, dc := range rc.docs {
		b.w.docs = append(b.w.docs, dc.d)
	}
	b.w.links = append(b.w.links, rc.links...)
	b.w.history.Commits = append(b.w.history.Commits, rc.commits...)
	b.w.history.Changes = append(b.w.history.Changes, rc.changes...)
	r := &rc.repo
	r.LastSnapshot = b.asOf.Add(-2 * time.Minute)
	switch rc.spec.name {
	case "telltale":
		fs := rc.buildFindings(b)
		scopes := b.assignStates(rc, fs)
		b.attachAI(fs)
		sessions := rc.buildSessions(b, fs)
		items, err := b.telltaleToday(rc, fs, sessions)
		if err != nil {
			return err
		}
		b.w.findings = append(b.w.findings, fs...)
		b.w.scopes = append(b.w.scopes, scopes...)
		b.w.sessions = append(b.w.sessions, sessions...)
		b.w.claims = append(b.w.claims, rc.buildClaims(b, fs)...)
		b.w.items = append(b.w.items, items...)
		r.QuietStart = &world.QuietStart{Day: quietLength, Of: quietLength, Over: true, Transition: true}
		needs := countSection(items, rc.id, world.SectionNeedsYou)
		line, detail := "All quiet", ""
		for i := range sessions {
			if s := &sessions[i]; s.Live {
				line = fmt.Sprintf("Claude Code live · %s touched", plural(len(s.Docs), "doc", "docs"))
			}
		}
		for i := range items {
			if items[i].Section == world.SectionNeedsYou && items[i].FindingID != "" {
				detail = items[i].Title
				break
			}
		}
		r.Menu = world.MenuBarRepo{State: world.MenuNeedsYou, NeedsYou: needs, Line: line, Detail: detail}
	case "helm-ios":
		fs := rc.buildFindings(b)
		b.attachAI(fs)
		items, held, err := b.quietToday(rc, fs)
		if err != nil {
			return err
		}
		b.w.findings = append(b.w.findings, fs...)
		b.w.items = append(b.w.items, items...)
		r.QuietStart = &world.QuietStart{Day: quietDay, Of: quietLength, Held: held, Dismissable: true}
		line := "Drifting"
		for i := range fs {
			if fs[i].Rule == "instructions.conflict@1" {
				line = "⇄ CLAUDE.md vs .cursor/rules conflict"
			}
		}
		r.Menu = world.MenuBarRepo{State: world.MenuDrifting, NeedsYou: countSection(items, rc.id, world.SectionNeedsYou), Line: line}
		r.StateCopy = []string{fmt.Sprintf("Indexing %d/%d", r.Indexing.Done, r.Indexing.Total)}
	case "edge-proxy":
		r.Access, r.IndexState, r.ResultsStale = world.AccessLost, world.IndexStale, true
		r.LastSnapshot = b.asOf.Add(-48 * time.Hour)
		r.QuietStart = &world.QuietStart{Day: quietLength, Of: quietLength, Over: true, Transition: true}
		r.Menu = world.MenuBarRepo{State: world.MenuLost, Line: "Lost access to edge-proxy [Locate…]"}
		r.StateCopy = []string{"edge-proxy moved or Plumb lost access. [Locate…] [Remove]", "Snapshot from 2 days ago", "Results are stale: they were computed before access was lost."}
	case "empty-notes":
		r.LastSnapshot = time.Time{}
		r.QuietStart = &world.QuietStart{Day: 1, Of: quietLength, Dismissable: true}
		r.Menu = world.MenuBarRepo{State: world.MenuQuiet, Line: "No documents yet"}
		r.StateCopy = []string{
			"Nothing needs your judgment. Plumb will let you know.", "No documents yet. Plumb indexes Markdown files as soon as the repository has some.",
			"No findings, no claims and no sessions yet.",
		}
	case "telltale-shallow":
		r.QuietStart = &world.QuietStart{Day: quietLength, Of: quietLength, Over: true, Transition: true}
		r.Menu = world.MenuBarRepo{State: world.MenuQuiet, Line: "All quiet"}
		r.StateCopy = []string{r.Shallow.Message}
	}
	if r.Menu.Line == "" {
		r.Menu.Line = "All quiet"
	}
	if rc.spec.design == fullDesign {
		r.DemoLabel = "Demo repository derived from the Entropy telltale fixture"
	} else {
		r.DemoLabel = "Demo repository: documents are labelled copies of telltale's"
	}
	return nil
}

// attachAI adds the AI hypothesis lines of hypothesis-basis findings and marks a few inferred ones pending.
func (b *builder) attachAI(fs []world.Finding) {
	pending := 0
	for i := range fs {
		f := &fs[i]
		switch {
		case f.Basis == world.BasisHypothesis:
			f.AI = b.aiLine(f.Summary, f.Fingerprint, 120+i%45)
		case f.Basis == world.BasisInferred && f.State == world.StateSuspected && pending < 4 && i%7 == 0 && f.Rule != "instructions.conflict@1" && f.Rule != "provenance.refuted_restated@1":
			f.AIPending = true
			pending++
		}
	}
}

func (b *builder) summarise() {
	for _, rc := range b.repos {
		r := &rc.repo
		needs := countSection(b.w.items, rc.id, world.SectionNeedsYou)
		held := countSection(b.w.items, rc.id, world.SectionLater)
		s := world.TodaySummary{
			RepoID: rc.id, Headline: headline(needs, false), NeedsYou: needs, Held: held,
			Resolved: countSection(b.w.items, rc.id, world.SectionResolved), ResolvedAuto: countAuto(b.w.items, rc.id),
		}
		if rc.spec.design == "lost_access" {
			s.Headline = "Nothing needs you today."
		}
		if needs == 0 {
			s.Empty = true
			s.EmptyCopy = "Nothing needs your judgment. Plumb will let you know."
		}
		switch {
		case r.QuietStart != nil && !r.QuietStart.Over:
			s.QuietBanner = fmt.Sprintf("Quiet start · day %d of %d · %s are waiting in Findings and will arrive here gradually.  [Review now]",
				r.QuietStart.Day, r.QuietStart.Of, plural(r.QuietStart.Held, "finding", "findings"))
		case r.QuietStart != nil && r.QuietStart.Transition && rc.spec.design == fullDesign:
			s.QuietBanner = fmt.Sprintf("Quiet start is over for %s: up to 5 new items a day will appear here", r.Name)
		}
		b.w.summaries = append(b.w.summaries, s)
	}
	all := world.TodaySummary{
		Headline: headline(countSection(b.w.items, "", world.SectionNeedsYou), false),
		NeedsYou: countSection(b.w.items, "", world.SectionNeedsYou), Held: countSection(b.w.items, "", world.SectionLater),
		Resolved: countSection(b.w.items, "", world.SectionResolved), ResolvedAuto: countAuto(b.w.items, ""),
		AIOffNote: "AI hypotheses off: Apple Intelligence is unavailable on this Mac [Why?]",
	}
	b.w.summaries = append([]world.TodaySummary{all}, b.w.summaries...)
	b.notify()
}

// notify builds the three real-time categories of APP_DESIGN 4.12 plus the daily summary, within the caps.
func (b *builder) notify() {
	tt, helm := b.repoByName("telltale"), b.repoByName("helm-ios")
	itemFor := func(rc *repoCtx, rule, p string) (*world.Item, *world.Finding) {
		for i := range b.w.findings {
			f := &b.w.findings[i]
			if f.RepoID == rc.id && f.Rule == rule && f.SubjectPath == p {
				for j := range b.w.items {
					if b.w.items[j].FindingID == f.ID {
						return &b.w.items[j], f
					}
				}
				return nil, f
			}
		}
		return nil, nil
	}
	add := func(rc *repoCtx, cat, title, body string, ago time.Duration, level, itemID, rule string) {
		b.w.notifications = append(b.w.notifications, world.Notification{
			ID: "n_" + hashHex(12, rc.id, cat, title), RepoID: rc.id, Category: cat,
			Title: title, Body: body, At: b.asOf.Add(-ago), Level: level, ItemID: itemID, RuleKey: rule,
		})
	}
	if it, f := itemFor(tt, "instructions.dead_reference@2", "CLAUDE.md"); f != nil {
		id := ""
		if it != nil {
			id = it.ID
		}
		add(tt, world.NoteSourceOfTruth, "telltale · CLAUDE.md points at deleted code", f.Summary+" (observed)", 20*time.Hour, "active", id, f.Rule)
	}
	add(tt, world.NoteDocDebt, "telltale · an agent session ended with doc debt",
		"9 files in Sources/EngineTrim changed; TRIM_CONTROL.md, which references 5 of them, did not (gate: warn).", 30*time.Hour, "passive", "", "agent.source_without_docs@1")
	for i := range b.w.items {
		if it := &b.w.items[i]; it.Kind == world.ItemDejaVu && it.RepoID == tt.id {
			add(tt, world.NoteDejaVu, "telltale · déjà vu: an agent proposed Redis again", "ADR-0007 rejected it: single-box deploy, no ops budget.", 9*time.Hour, "passive", it.ID, "")
		}
	}
	if it, f := itemFor(helm, "instructions.dead_reference@2", "CLAUDE.md"); f != nil {
		id := ""
		if it != nil {
			id = it.ID
		}
		add(helm, world.NoteSourceOfTruth, "helm-ios · CLAUDE.md points at deleted code", f.Summary+" (observed; allowed during quiet start)", 16*time.Hour, "active", id, f.Rule)
	}
	b.w.notifications = append(b.w.notifications, world.Notification{
		ID: "n_" + hashHex(12, "daily", b.asOf.Format(time.RFC3339)), Category: world.NoteDailySummary,
		Title: "Plumb · daily summary", Body: b.dailySummary(), At: b.asOf, Level: "passive",
	})
	sort.SliceStable(b.w.notifications, func(i, j int) bool { return b.w.notifications[i].At.Before(b.w.notifications[j].At) })
}

// dailySummary is deterministic text from counts: "telltale, helm-ios · 6 docs changed, 2 agent sessions, ...".
func (b *builder) dailySummary() string {
	since := b.asOf.Add(-24 * time.Hour)
	docs := map[string]bool{}
	for _, c := range b.w.history.Changes {
		if cm := b.commitAt(c.Commit); cm != nil && cm.After(since) && !cm.After(b.asOf) {
			docs[c.DocID] = true
		}
	}
	sessions, conflicts, resolved, needs := 0, 0, 0, 0
	for i := range b.w.sessions {
		if b.w.sessions[i].Start.After(since) {
			sessions++
		}
	}
	for i := range b.w.items {
		it := &b.w.items[i]
		switch {
		case it.Section == world.SectionNeedsYou:
			needs++
			if (it.Kind == world.ItemConflict || it.Kind == world.ItemInstructionConflict) && it.CreatedAt.After(since) {
				conflicts++
			}
		case it.Section == world.SectionResolved && it.ResolvedAt.After(since):
			resolved++
		}
	}
	var parts []string
	if n := len(docs); n > 0 {
		parts = append(parts, plural(n, "doc changed", "docs changed"))
	}
	if sessions > 0 {
		parts = append(parts, plural(sessions, "agent session", "agent sessions"))
	}
	if conflicts > 0 {
		parts = append(parts, plural(conflicts, "new conflict", "new conflicts"))
	}
	parts = append(parts, fmt.Sprintf("%d resolved", resolved))
	return fmt.Sprintf("telltale, helm-ios · %s. %d need you.", strings.Join(parts, ", "), needs)
}

func (b *builder) commitAt(hash string) *time.Time {
	for _, rc := range b.repos {
		if c := rc.src.byHash[hash]; c != nil {
			return &c.At
		}
	}
	return nil
}

// encode sorts every collection and marshals the output files.
func (b *builder) encode(tt *source) (map[string][]byte, error) {
	files := map[string][]byte{}
	put := func(name string, v any) error {
		data, err := json.Marshal(v, json.Deterministic(true), jsontext.WithIndent("  "))
		if err != nil {
			return fmt.Errorf("encode %s: %w", name, err)
		}
		files[name] = append(data, '\n')
		return nil
	}
	repoOrder := map[string]int{}
	for i, rc := range b.repos {
		repoOrder[rc.id] = i
	}
	w := &b.w
	sort.SliceStable(w.links, func(i, j int) bool {
		x, y := w.links[i], w.links[j]
		if x.RepoID != y.RepoID {
			return repoOrder[x.RepoID] < repoOrder[y.RepoID]
		}
		if x.FromPath != y.FromPath {
			return x.FromPath < y.FromPath
		}
		if x.Line != y.Line {
			return x.Line < y.Line
		}
		return x.ID < y.ID
	})
	sort.SliceStable(w.history.Commits, func(i, j int) bool {
		x, y := w.history.Commits[i], w.history.Commits[j]
		if x.RepoID != y.RepoID {
			return repoOrder[x.RepoID] < repoOrder[y.RepoID]
		}
		if !x.At.Equal(y.At) {
			return x.At.Before(y.At)
		}
		return x.Hash < y.Hash
	})
	sort.SliceStable(w.history.Changes, func(i, j int) bool {
		x, y := w.history.Changes[i], w.history.Changes[j]
		if x.RepoID != y.RepoID {
			return repoOrder[x.RepoID] < repoOrder[y.RepoID]
		}
		return x.DocID < y.DocID
	})
	for _, rc := range b.repos {
		w.repos = append(w.repos, rc.repo)
	}
	sort.SliceStable(w.sessions, func(i, j int) bool { return w.sessions[i].Start.After(w.sessions[j].Start) })
	for _, s := range []struct {
		name string
		v    any
	}{
		{world.ReposFile, w.repos},
		{world.DocsFile, w.docs},
		{world.LinksFile, w.links},
		{world.HistoryFile, w.history},
		{world.FindingsFile, w.findings},
		{world.ClaimsFile, w.claims},
		{world.SessionsFile, w.sessions},
		{world.ScopesFile, w.scopes},
		{world.JudgmentsFile, w.judgments},
		{world.TodayFile, world.Today{Items: w.items, Summaries: w.summaries}},
		{world.NotesFile, w.notifications},
	} {
		if err := put(path.Join(world.WorldDir, s.name), s.v); err != nil {
			return nil, err
		}
	}
	manifest := world.Manifest{
		Kind: world.ManifestKind, WorldVersion: world.SupportedVersion, AsOf: b.asOf,
		GeneratedFrom: world.GeneratedFrom{Profile: b.fx.exp.Profile, Seed: b.fx.exp.Seed, GeneratorVersion: b.fx.exp.GeneratorVersion, HeadCommit: tt.head},
	}
	if err := put(world.ManifestFile, manifest); err != nil {
		return nil, err
	}
	for p, data := range w.sources {
		files[path.Join(world.WorldDir, world.DocsDir, p)] = data
	}
	return files, nil
}
