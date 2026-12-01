package main

import (
	"encoding/json/v2"
	"fmt"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

const sessionGap = 6 * time.Hour

func openFindings(fs []world.Finding, docID string) int {
	n := 0
	for i := range fs {
		f := &fs[i]
		if f.SubjectID == docID && (f.State == world.StateSuspected || f.State == world.StateConfirmed) && !f.Attested {
			n++
		}
	}
	return n
}

func (rc *repoCtx) sessionDoc(dc *docCtx, change, fact string, artifact bool) world.SessionDoc {
	sd := world.SessionDoc{DocID: dc.d.ID, Change: change, Intent: dc.d.Intent.Value, Lifecycle: dc.d.Lifecycle.Final, Artifact: artifact, ChangeFact: fact}
	if t := dc.d.Lifecycle.Tasks; t != nil {
		sd.Progress = fmt.Sprintf("%d/%d tasks done", t.Done, t.Total)
	}
	return sd
}

// buildSessions makes sessions from Co-Authored-By commits (inferred), the Claude Code transcript (exact) and
// one designed live session on the worktree branch.
func (rc *repoCtx) buildSessions(b *builder, fs []world.Finding) []world.Session {
	var out []world.Session
	// Commits with an agent trailer, oldest first, grouped when they are close in time.
	var agent []*commit
	for i := len(rc.src.commits) - 1; i >= 0; i-- {
		if c := &rc.src.commits[i]; c.Agent != "" {
			agent = append(agent, c)
		}
	}
	var groups [][]*commit
	for _, c := range agent {
		if n := len(groups); n > 0 && c.Author == groups[n-1][0].Author && c.At.Sub(groups[n-1][len(groups[n-1])-1].At) <= sessionGap {
			groups[n-1] = append(groups[n-1], c)
		} else {
			groups = append(groups, []*commit{c})
		}
	}
	for _, g := range groups {
		first, last := g[0], g[len(g)-1]
		s := world.Session{
			ID: "a_" + hashHex(12, rc.id, first.Hash), RepoID: rc.id, Agent: first.Agent, Branch: rc.src.commitBranch[first.Hash],
			Start: first.At, End: last.At, Exact: false, Source: "commit_trailers", Rule: "Co-Authored-By trailer; commits within 6 hours are one session",
			Commits: []string{}, Docs: []world.SessionDoc{}, Reads: []world.SessionRead{}, Reviewed: true,
		}
		seen := map[string]bool{}
		for _, c := range g {
			s.Commits = append(s.Commits, c.Hash)
			for _, ch := range c.Changes {
				dc := rc.byPath[ch.Path]
				if dc == nil || seen[ch.Path] || !isDocPath(ch.Path) {
					continue
				}
				seen[ch.Path] = true
				change := map[string]string{"A": "NEW", "M": "CHG", "D": "DEL", "R": "CHG"}[ch.Status]
				s.Docs = append(s.Docs, rc.sessionDoc(dc, change, c.Subject, rc.cl.burst[ch.Path]))
			}
		}
		sort.SliceStable(s.Docs, func(i, j int) bool { return s.Docs[i].DocID < s.Docs[j].DocID })
		if len(s.Docs) == 0 {
			continue
		}
		out = append(out, s)
	}
	if ts, ok := rc.transcriptSession(b, fs); ok {
		out = append(out, ts)
	}
	if live, ok := rc.liveSession(b, fs); ok {
		out = append(out, live)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

type toolUse struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Input struct {
		FilePath string `json:"file_path"`
	} `json:"input"`
}

func (rc *repoCtx) transcriptSession(b *builder, fs []world.Finding) (world.Session, bool) {
	rows := b.fx.transcript
	if len(rows) == 0 {
		return world.Session{}, false
	}
	s := world.Session{
		ID: "a_" + hashHex(12, rc.id, rows[0].Session), RepoID: rc.id, Agent: "Claude Code", Branch: rows[0].Branch, Exact: true, Source: "transcript",
		Commits: []string{}, Docs: []world.SessionDoc{}, Reads: []world.SessionRead{}, Turns: len(rows), TranscriptPath: "transcripts/transcriptBeliefTrace.jsonl",
		CouldntVerify: []string{"our binnacle is S12X: the only evidence read was a hedged nearest-relative note", "FOCUS.md was relevant but never read"},
	}
	read := map[string]bool{}
	for i, r := range rows {
		at, err := time.Parse(time.RFC3339, r.Timestamp)
		if err != nil {
			continue
		}
		if i == 0 {
			s.Start = at.UTC()
		}
		s.End = at.UTC()
		if r.Message.Model != "" {
			s.Model = r.Message.Model
		}
		var uses []toolUse
		if json.Unmarshal(r.Message.Content, &uses) != nil {
			continue
		}
		for _, u := range uses {
			p := strings.TrimPrefix(u.Input.FilePath, "/work/telltale/")
			if u.Name != "Read" || read[p] || rc.byPath[p] == nil {
				continue
			}
			read[p] = true
			dc := rc.byPath[p]
			n := openFindings(fs, dc.d.ID)
			note := "read while it had no open findings"
			if n > 0 {
				note = fmt.Sprintf("read while it had %d open findings", n)
			}
			s.Reads = append(s.Reads, world.SessionRead{DocID: dc.d.ID, At: at.UTC(), Findings: n, Note: note})
		}
	}
	s.Gate = "pass"
	return s, true
}

// liveSession is the designed live Claude Code session on the worktree branch, touching its dirty docs.
func (rc *repoCtx) liveSession(b *builder, fs []world.Finding) (world.Session, bool) {
	if len(rc.src.worktrees) == 0 || len(rc.src.worktrees[0].DirtyDocs) == 0 {
		return world.Session{}, false
	}
	wt := rc.src.worktrees[0]
	s := world.Session{
		ID: "a_" + hashHex(12, rc.id, "live", wt.Name), RepoID: rc.id, Agent: "Claude Code", Model: "claude-opus-4-1", Branch: wt.Branch,
		Start: b.asOf.Add(-42 * time.Minute), Live: true, Exact: true, Source: "hook", Commits: []string{}, Docs: []world.SessionDoc{}, Reads: []world.SessionRead{},
		Gate: "pending",
	}
	for i, p := range wt.DirtyDocs {
		dc := rc.byPath[p]
		if dc == nil {
			continue
		}
		change, fact := "CHG", "uncommitted edit in the worktree "+wt.Name
		if dc.raw.Status == "untracked" {
			change, fact = "NEW", "new file in the worktree "+wt.Name
		}
		s.Docs = append(s.Docs, rc.sessionDoc(dc, change, fact, dc.raw.Status == "untracked"))
		if i == 0 {
			n := openFindings(fs, dc.d.ID)
			s.Reads = append(s.Reads, world.SessionRead{
				DocID: dc.d.ID, At: s.Start.Add(4 * time.Minute), Findings: n,
				Note: "read before coding; it had open findings",
			})
		}
	}
	sort.SliceStable(s.Docs, func(i, j int) bool { return s.Docs[i].DocID < s.Docs[j].DocID })
	return s, len(s.Docs) > 0
}
