package world_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/demo/world"
)

// requirement is one state the demo must be able to show. Each check returns true when the world covers it, so a
// failing row names the missing state.
type requirement struct {
	name  string
	check func(w *world.World) bool
}

func repoNamed(w *world.World, name string) *world.Repo {
	r, _ := w.RepoByName(name)
	return r
}

func countDocs(w *world.World, f func(*world.Doc) bool) int {
	n := 0
	for i := range w.Docs {
		if f(&w.Docs[i]) {
			n++
		}
	}
	return n
}

func anyFinding(w *world.World, f func(*world.Finding) bool) bool {
	for i := range w.Findings {
		if f(&w.Findings[i]) {
			return true
		}
	}
	return false
}

func anyItem(w *world.World, f func(*world.Item) bool) bool {
	for i := range w.Items {
		if f(&w.Items[i]) {
			return true
		}
	}
	return false
}

func anyClaim(w *world.World, status string) bool {
	for i := range w.Claims {
		if w.Claims[i].Status == status {
			return true
		}
	}
	return false
}

func hasBanner(w *world.World, kind string) bool {
	return countDocs(w, func(d *world.Doc) bool {
		for _, b := range d.Banners {
			if b.Kind == kind {
				return true
			}
		}
		return false
	}) > 0
}

func stateBy(state, by string) requirement {
	return requirement{"finding state " + state + " set by " + by, func(w *world.World) bool {
		return anyFinding(w, func(f *world.Finding) bool { return f.State == state && f.StateBy == by })
	}}
}

func itemKind(kind string) requirement {
	return requirement{"Today item kind " + kind, func(w *world.World) bool {
		return anyItem(w, func(i *world.Item) bool { return i.Kind == kind && i.Section == world.SectionNeedsYou })
	}}
}

func coverage() []requirement {
	reqs := []requirement{
		// Repositories with designed UI states.
		{"repo telltale: full fixture (148+ docs, ~420 commits)", func(w *world.World) bool {
			r := repoNamed(w, "telltale")
			return r != nil && r.Design == "full" && r.DocCount >= 148 && r.CommitCount >= 400 && r.CommitCount <= 450
		}},
		{"repo telltale: branch main plus an unmerged and a merged branch", func(w *world.World) bool {
			r := repoNamed(w, "telltale")
			var merged, unmerged bool
			for _, b := range r.Branches {
				merged = merged || b.Merged
				unmerged = unmerged || (!b.Merged && !b.Default)
			}
			return r.DefaultBranch == "main" && merged && unmerged
		}},
		{"repo telltale: worktree telltale-wt-can with 3 dirty docs", func(w *world.World) bool {
			r := repoNamed(w, "telltale")
			return len(r.Worktrees) == 1 && r.Worktrees[0].Name == "telltale-wt-can" && len(r.Worktrees[0].DirtyDocs) == 3
		}},
		{"repo telltale: quiet start over, transition announced", func(w *world.World) bool {
			q := repoNamed(w, "telltale").QuietStart
			return q != nil && q.Over && q.Transition
		}},
		{"repo helm-ios: first index in progress with done/total counts", func(w *world.World) bool {
			r := repoNamed(w, "helm-ios")
			return r.IndexState == world.IndexIndexing && r.Indexing != nil && r.Indexing.Done > 0 && r.Indexing.Done < r.Indexing.Total && r.DocCount == r.Indexing.Done
		}},
		{"repo helm-ios: quiet start day 2 of 7 with a held count", func(w *world.World) bool {
			q := repoNamed(w, "helm-ios").QuietStart
			return q != nil && q.Day == 2 && q.Of == 7 && q.Held > 0 && !q.Over
		}},
		{"repo edge-proxy: lost access, snapshot 2 days old, results stale", func(w *world.World) bool {
			r := repoNamed(w, "edge-proxy")
			return r.Access == world.AccessLost && r.ResultsStale && w.Manifest.AsOf.Sub(r.LastSnapshot) == 48*time.Hour && r.Menu.State == world.MenuLost
		}},
		{"repo edge-proxy: all quiet (no open Today items)", func(w *world.World) bool {
			r := repoNamed(w, "edge-proxy")
			return !anyItem(w, func(i *world.Item) bool { return i.RepoID == r.ID && i.Section != world.SectionResolved })
		}},
		{"repo empty-notes: no documents", func(w *world.World) bool {
			r := repoNamed(w, "empty-notes")
			return r.IndexState == world.IndexEmpty && r.DocCount == 0 && countDocs(w, func(d *world.Doc) bool { return d.RepoID == r.ID }) == 0
		}},
		{"repo empty-notes: inbox zero copy", func(w *world.World) bool {
			r := repoNamed(w, "empty-notes")
			for _, s := range w.Summaries {
				if s.RepoID == r.ID {
					return s.Empty && s.EmptyCopy == "Nothing needs your judgment. Plumb will let you know."
				}
			}
			return false
		}},
		{"repo telltale-shallow: History starts … (shallow clone)", func(w *world.World) bool {
			r := repoNamed(w, "telltale-shallow")
			return r.Shallow != nil && strings.HasPrefix(r.Shallow.Message, "History starts ") && r.CommitCount == r.Shallow.Depth
		}},
		// Today.
		itemKind(world.ItemSessionReceipt), itemKind(world.ItemNewDocument), itemKind(world.ItemSignificantChange), itemKind(world.ItemFinding),
		itemKind(world.ItemConflict), itemKind(world.ItemProposal), itemKind(world.ItemFlaggedFromPhone), itemKind(world.ItemConfirmFromPhone),
		itemKind(world.ItemDejaVu), itemKind(world.ItemInstructionConflict), itemKind(world.ItemRefutationRederived),
		{"Today: items held by the attention budget", func(w *world.World) bool {
			return anyItem(w, func(i *world.Item) bool { return i.Section == world.SectionLater && i.HeldReason == world.HeldBudget })
		}},
		{"Today: items held by quiet start", func(w *world.World) bool {
			return anyItem(w, func(i *world.Item) bool {
				return i.Section == world.SectionLater && i.HeldReason == world.HeldQuietStart
			})
		}},
		{"Today: resolved this week, 21 of them 17 automatically", func(w *world.World) bool {
			tt := repoNamed(w, "telltale")
			for _, s := range w.Summaries {
				if s.RepoID == tt.ID {
					return s.Resolved == 21 && s.ResolvedAuto == 17
				}
			}
			return false
		}},
		{"Today: a live Claude Code session", func(w *world.World) bool {
			for i := range w.Sessions {
				if w.Sessions[i].Live && w.Sessions[i].Agent == "Claude Code" {
					return true
				}
			}
			return false
		}},
		{"Today: AI hypothesis lines on some items", func(w *world.World) bool { return anyItem(w, func(i *world.Item) bool { return i.AI != nil }) }},
		{"Today: items with ai_pending", func(w *world.World) bool { return anyItem(w, func(i *world.Item) bool { return i.AIPending }) }},
		{"Today: the AI-off footnote", func(w *world.World) bool {
			for _, s := range w.Summaries {
				if strings.HasPrefix(s.AIOffNote, "AI hypotheses off:") {
					return true
				}
			}
			return false
		}},
		// Documents.
		{"docs: at least 100 so lists page (S9)", func(w *world.World) bool { return len(w.Docs) >= 100 }},
		{"doc: unreadable (permission denied) by flag", func(w *world.World) bool { return countDocs(w, func(d *world.Doc) bool { return d.Unreadable }) == 1 }},
		{"doc: over 2 MB, source only, by flag", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.SourceOnly && d.Bytes > 2*1024*1024 }) == 1
		}},
		{"doc: empty file", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Empty && d.Bytes == 0 }) >= 1
		}},
		{"doc: deleted", func(w *world.World) bool { return countDocs(w, func(d *world.Doc) bool { return d.Deleted }) >= 1 }},
		{"doc: uncommitted (untracked) in the worktree", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Status == "untracked" }) >= 1
		}},
		{"doc: on another branch only", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Branch == "feature/can-decoder" }) >= 2
		}},
		{"doc: contested authority", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Authority.Contested }) >= 2
		}},
		{"doc: plan with task progress", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Lifecycle.Tasks != nil }) >= 1
		}},
		{"doc: reader set of about 12 docs with raw markdown", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.ReaderSet && d.Source != "" }) >= 12
		}},
		{"doc: demo fixtures labelled in their frontmatter", func(w *world.World) bool {
			tt := repoNamed(w, "telltale")
			for _, p := range []string{"demo/READER_ELEMENTS.md", "demo/LONG_DOC.md"} {
				d, ok := w.DocByPath(tt.ID, p)
				if !ok || !d.Demo || d.Frontmatter["demo_fixture"] != "true" {
					return false
				}
			}
			return true
		}},
		{"doc: history rows for a doc (git log)", func(w *world.World) bool { return len(w.History.Changes) > len(w.Docs) }},
		{"doc: link statuses ok, missing_file, missing_anchor, case_mismatch, renamed_to", func(w *world.World) bool {
			seen := map[string]bool{}
			for i := range w.Links {
				seen[w.Links[i].Status] = true
			}
			return seen[world.LinkOK] && seen[world.LinkMissingFile] && seen[world.LinkMissingAnchor] && seen[world.LinkCaseMismatch] && seen[world.LinkRenamed] && seen[world.LinkExternal]
		}},
		{"doc: validity verified (from the ledger seed)", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool {
				return d.Validity.State == world.ValidityVerified && d.Validity.VerifiedCommit != ""
			}) >= 1
		}},
		{"doc: validity evidence_broken", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Validity.State == world.ValidityEvidenceBroken }) >= 1
		}},
		{"doc: validity unverified", func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Validity.State == world.ValidityUnverified }) >= 1
		}},
	}
	for _, kind := range []string{world.BannerSuperseded, world.BannerHistorical, world.BannerWorkingNote, world.BannerProposal, world.BannerDeleted, world.BannerOtherBranch} {
		reqs = append(reqs, requirement{"banner " + kind, func(w *world.World) bool { return hasBanner(w, kind) }})
	}
	for _, label := range []string{world.AuthSourceOfTruth, world.AuthCurrent, world.AuthProposal, world.AuthWorkingNotes, world.AuthHistorical, world.AuthSuperseded} {
		reqs = append(reqs, requirement{"authority label " + label, func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Authority.Label == label }) > 0
		}})
	}
	for _, life := range []string{world.LifeActive, world.LifeCompleted, world.LifeSuperseded, world.LifeHistorical, world.LifeDraft, world.LifeArchived} {
		reqs = append(reqs, requirement{"lifecycle " + life, func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Lifecycle.Final == life }) > 0
		}})
	}
	for _, band := range []string{world.BandFresh, world.BandDrifting, world.BandUnknown, world.BandExempt} {
		reqs = append(reqs, requirement{"freshness band " + band, func(w *world.World) bool {
			return countDocs(w, func(d *world.Doc) bool { return d.Freshness.Band == band }) > 0
		}})
	}
	// Findings.
	reqs = append(reqs, requirement{"findings: at least 250 in telltale", func(w *world.World) bool {
		tt := repoNamed(w, "telltale")
		n := 0
		for i := range w.Findings {
			if w.Findings[i].RepoID == tt.ID {
				n++
			}
		}
		return n >= 250
	}})
	for _, st := range []string{world.StateSuspected, world.StateConfirmed, world.StateResolved, world.StateSuppressed} {
		reqs = append(reqs, requirement{"finding state " + st, func(w *world.World) bool {
			return anyFinding(w, func(f *world.Finding) bool { return f.State == st })
		}})
	}
	for _, st := range []string{world.StateVerified, world.StateHistorical, world.StateIntentional, world.StateDismissed} {
		reqs = append(reqs, stateBy(st, world.ByMac), stateBy(st, world.ByPhone))
	}
	reqs = append(reqs,
		stateBy(world.StateResolved, world.BySystem),
		requirement{"finding state reopened (evidence changed)", func(w *world.World) bool { return anyFinding(w, func(f *world.Finding) bool { return f.Reopened }) }},
		requirement{"finding state attested (Agent says: intentional)", func(w *world.World) bool { return anyFinding(w, func(f *world.Finding) bool { return f.Attested }) }},
		requirement{"finding with ai_pending", func(w *world.World) bool { return anyFinding(w, func(f *world.Finding) bool { return f.AIPending }) }},
	)
	for _, sev := range []string{world.SevCritical, world.SevHigh, world.SevMedium, world.SevLow, world.SevInfo} {
		reqs = append(reqs, requirement{"finding severity " + sev, func(w *world.World) bool {
			return anyFinding(w, func(f *world.Finding) bool { return f.Severity == sev })
		}})
	}
	for _, basis := range []string{world.BasisObserved, world.BasisInferred, world.BasisHypothesis} {
		reqs = append(reqs, requirement{"finding basis " + basis, func(w *world.World) bool {
			return anyFinding(w, func(f *world.Finding) bool { return f.Basis == basis })
		}})
	}
	reqs = append(reqs, requirement{"finding AI hypothesis line (model, prompt version, input hash, date)", func(w *world.World) bool {
		return anyFinding(w, func(f *world.Finding) bool {
			return f.AI != nil && f.AI.Model != "" && f.AI.PromptVersion != "" && f.AI.InputHash != "" && !f.AI.At.IsZero()
		})
	}})
	// Claims, scopes, judgments, notifications.
	for _, st := range []string{world.ClaimSupported, world.ClaimChanged, world.ClaimContradict, world.ClaimUnsupport, world.ClaimAIUnchk, world.ClaimRefuted} {
		reqs = append(reqs, requirement{"claim status " + st, func(w *world.World) bool { return anyClaim(w, st) }})
	}
	reqs = append(reqs,
		requirement{"scopes: a doc scope, a rule scope, a revoked and an expired one", func(w *world.World) bool {
			var doc, rule, revoked, expired bool
			for i := range w.Scopes {
				s := &w.Scopes[i]
				doc = doc || s.Kind == "doc"
				rule = rule || s.Kind == "rule_for_docs_like_this"
				revoked = revoked || s.Revoked
				expired = expired || (!s.Expires.IsZero() && s.Expires.Before(w.Manifest.AsOf))
			}
			return doc && rule && revoked && expired
		}},
		requirement{"sessions: exact (hooked) and inferred (trailers)", func(w *world.World) bool {
			var exact, inferred bool
			for i := range w.Sessions {
				s := &w.Sessions[i]
				exact = exact || s.Exact
				inferred = inferred || (!s.Exact && s.Rule != "")
			}
			return exact && inferred
		}},
		requirement{"sessions: a session artifact burst", func(w *world.World) bool {
			for i := range w.Sessions {
				s := &w.Sessions[i]
				n := 0
				for _, d := range s.Docs {
					if d.Artifact {
						n++
					}
				}
				if n >= 5 {
					return true
				}
			}
			return false
		}},
	)
	for _, kind := range []string{"finding_state", "verification", "doc_override", "refutation"} {
		reqs = append(reqs, requirement{"judgment kind " + kind, func(w *world.World) bool {
			for i := range w.Judgments {
				if w.Judgments[i].Kind == kind {
					return true
				}
			}
			return false
		}})
	}
	for _, cat := range []string{world.NoteSourceOfTruth, world.NoteDocDebt, world.NoteDejaVu, world.NoteDailySummary} {
		reqs = append(reqs, requirement{"notification " + cat, func(w *world.World) bool {
			for i := range w.Notifications {
				if w.Notifications[i].Category == cat {
					return true
				}
			}
			return false
		}})
	}
	return reqs
}

func TestStateCoverage(t *testing.T) {
	w := loadWorld(t)
	for _, r := range coverage() {
		t.Run(r.name, func(t *testing.T) {
			if !r.check(w) {
				t.Errorf("the demo world is missing: %s", r.name)
			}
		})
	}
}

func TestReaderSet(t *testing.T) {
	w := loadWorld(t)
	tt := repoNamed(w, "telltale")
	elements := []string{
		"###### ", "- [x] ", "| :--", "> [!NOTE]", "> [!tip]-", "```mermaid", "$$", "[^watchdog]", "<details>", "<kbd>", "<sup>", "<sub>", "<br>",
		"<script>", "![", "https://example.com/telltale/trim-chart.png", "[[TRIM_CONTROL]]", "{#custom-id}", "```swift", "```python", "```typescript", "```c\n", "```json",
	}
	d, _ := w.DocByPath(tt.ID, "demo/READER_ELEMENTS.md")
	src, err := w.Source(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range elements {
		if !strings.Contains(string(src), e) {
			t.Errorf("READER_ELEMENTS.md lacks the element %q", e)
		}
	}
	long, _ := w.DocByPath(tt.ID, "demo/LONG_DOC.md")
	lsrc, err := w.Source(long.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(lsrc), "\n"); n < 5000 {
		t.Errorf("LONG_DOC.md has %d lines, want at least 5000", n)
	}
	empty, _ := w.DocByPath(tt.ID, "demo/EMPTY.md")
	if esrc, err := w.Source(empty.ID); err != nil || len(esrc) != 0 {
		t.Errorf("EMPTY.md = %d bytes, %v; want an empty file", len(esrc), err)
	}
	var other *world.Doc
	for i := range w.Docs {
		if !w.Docs[i].ReaderSet && w.Docs[i].RepoID == tt.ID {
			other = &w.Docs[i]
			break
		}
	}
	if _, err := w.Source(other.ID); err == nil {
		t.Errorf("Source(%s) succeeded for a doc outside the reader set", other.Path)
	}
}

func TestSizeBudget(t *testing.T) {
	var total int64
	err := walk("../../../../fixtures-demo", func(size int64) { total += size })
	if err != nil {
		t.Fatal(err)
	}
	if total >= 6<<20 {
		t.Errorf("fixtures-demo is %d bytes, want under 6 MB", total)
	}
}

func walk(dir string, f func(int64)) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() {
			if err := walk(dir+"/"+e.Name(), f); err != nil {
				return err
			}
			continue
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		f(info.Size())
	}
	return nil
}
