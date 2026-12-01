package sessioninfer

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/core/agentkind"
)

// Signal names one §12.8 sign of an agent at work. The values are stored in agent_sessions.detection_rule.
type Signal string

// The signals this engine scores.
const (
	SignalCommit Signal = "commit_names_agent" // a commit's trailer or signature names the agent (L1 attribution)
	SignalBranch Signal = "agent_branch"       // the work is on a branch named claude/, codex/, cursor/ or copilot/
	SignalBurst  Signal = "write_burst"        // BurstFiles or more files saved within BurstWindowMS
	SignalNames  Signal = "agent_note_names"   // NamesMin or more new Markdown files with agent-style names
)

// Weight is each signal's §12.8 weight.
var Weight = map[Signal]float64{SignalCommit: 0.9, SignalBranch: 0.4, SignalBurst: 0.5, SignalNames: 0.3}

// The §12.8 numbers (times are Unix milliseconds).
const (
	Threshold     = 0.6            // a stretch of work scoring at least this is an inferred session
	IdleGapMS     = 15 * 60 * 1000 // a pause longer than this ends a stretch of work
	BurstFiles    = 8              // a write burst is at least this many files ...
	BurstWindowMS = 60 * 1000      // ... saved within this long
	NamesMin      = 2              // a burst of agent-style notes is at least this many new files
)

// BranchPrefixes map the branch names agents create to the agent (§12.8).
var BranchPrefixes = []struct {
	Prefix string
	Agent  agentkind.Kind
}{{"claude/", agentkind.ClaudeCode}, {"codex/", agentkind.Codex}, {"cursor/", agentkind.Cursor}, {"copilot/", agentkind.Copilot}}

// File is one file a commit changed.
type File struct {
	Path string
	New  bool // the commit added it
	Doc  bool // a document (Markdown and the like)
}

// Commit is one commit in the time range looked at.
type Commit struct {
	OID    string
	Parent string // first parent; "" for a root commit
	At     int64
	Branch string         // short branch name the commit is on, "" when unknown
	Agent  agentkind.Kind // L1 attribution (engines/attribution); "" for no evidence
	Files  []File
}

// Write is one file saved in a working copy, at the time the file system says it was last saved.
type Write struct {
	At       int64
	Path     string
	New      bool // not in the last commit (untracked or added)
	Doc      bool
	Branch   string // the working copy's branch (short name)
	Worktree string // the working copy's absolute path
}

// Window is a hooked or MCP session. End 0 means it is still running.
type Window struct {
	ID         string
	Start, End int64
}

// Input is everything Infer reads.
type Input struct {
	Commits []Commit
	Writes  []Write
	Known   []Window
	Now     int64 // a session whose last event is within IdleGapMS of Now is still live
}

// Touch is one file the session changed: its earliest event.
type Touch struct {
	Path     string
	New, Doc bool
	At       int64
}

// Session is one inferred session.
type Session struct {
	Start, End            int64
	Live                  bool
	Agent                 agentkind.Kind
	Branch, Worktree      string
	Confidence            float64  // 1 − Π(1 − wᵢ), two decimals
	Signals               []Signal // strongest first
	Rule                  string   // the signals joined with "+", for agent_sessions.detection_rule
	Reason                string   // why Plumb thinks an agent did it, in plain words
	Commits               []string // oldest first
	HeadBefore, HeadAfter string   // first commit's parent and last commit; "" without commits
	Touches               []Touch  // by first event, then path
}

// Combine is 1 − Π(1 − wᵢ) rounded to two decimals.
func Combine(weights ...float64) float64 {
	p := 1.0
	for _, w := range weights {
		p *= 1 - w
	}
	return math.Round((1-p)*100) / 100
}

// AgentStyleName reports whether a file name is one agents give the notes they write (§12.8): *_ANALYSIS.md,
// *_SUMMARY.md and IMPLEMENTATION_*.md, in capitals as agents write them.
func AgentStyleName(p string) bool {
	base := path.Base(p)
	stem, ok := strings.CutSuffix(base, ".md")
	if !ok || stem == "" {
		return false
	}
	return strings.HasSuffix(stem, "_ANALYSIS") && stem != "_ANALYSIS" ||
		strings.HasSuffix(stem, "_SUMMARY") && stem != "_SUMMARY" ||
		strings.HasPrefix(stem, "IMPLEMENTATION_") && stem != "IMPLEMENTATION_"
}

// BranchAgent is the agent whose prefix the branch has, or "".
func BranchAgent(branch string) agentkind.Kind {
	for _, p := range BranchPrefixes {
		if strings.HasPrefix(branch, p.Prefix) && len(branch) > len(p.Prefix) {
			return p.Agent
		}
	}
	return ""
}

type event struct {
	at     int64
	commit *Commit
	write  *Write
}

// Infer returns the inferred sessions, oldest first.
func Infer(in *Input) []Session {
	var evs []event
	for i := range in.Commits {
		if c := &in.Commits[i]; !absorbed(c.At, in.Known) {
			evs = append(evs, event{at: c.At, commit: c})
		}
	}
	for i := range in.Writes {
		if w := &in.Writes[i]; !absorbed(w.At, in.Known) {
			evs = append(evs, event{at: w.At, write: w})
		}
	}
	slices.SortStableFunc(evs, func(a, b event) int {
		if c := cmp.Compare(a.at, b.at); c != 0 {
			return c
		}
		return strings.Compare(a.key(), b.key())
	})
	var out []Session
	for start := 0; start < len(evs); {
		end := start + 1
		for end < len(evs) && evs[end].at-evs[end-1].at <= IdleGapMS {
			end++
		}
		if s, ok := score(evs[start:end], in.Now); ok {
			out = append(out, s)
		}
		start = end
	}
	return out
}

func (e *event) key() string {
	if e.commit != nil {
		return "c" + e.commit.OID
	}
	return "w" + e.write.Path
}

// absorbed reports whether at falls in a hooked or MCP session's window: that session wins.
func absorbed(at int64, known []Window) bool {
	for _, w := range known {
		if at >= w.Start && (w.End == 0 || at <= w.End) {
			return true
		}
	}
	return false
}

// stretch is what one stretch of work shows.
type stretch struct {
	agents      map[agentkind.Kind]int
	agentOrder  []agentkind.Kind
	branch      string // the agent-style branch
	branches    map[string]int
	worktrees   map[string]int
	burst       int // the most files saved within BurstWindowMS
	notes       []string
	commits     []*Commit
	touches     map[string]*Touch
	touchOrder  []string
	branchOrder []string
	treeOrder   []string
}

func score(evs []event, now int64) (Session, bool) {
	st := gather(evs)
	var sig []Signal
	if len(st.agentOrder) > 0 {
		sig = append(sig, SignalCommit)
	}
	if st.burst >= BurstFiles {
		sig = append(sig, SignalBurst)
	}
	if st.branch != "" {
		sig = append(sig, SignalBranch)
	}
	if len(st.notes) >= NamesMin {
		sig = append(sig, SignalNames)
	}
	ws := make([]float64, len(sig))
	for i, s := range sig {
		ws[i] = Weight[s]
	}
	conf := Combine(ws...)
	if conf < Threshold {
		return Session{}, false
	}
	s := Session{Start: evs[0].at, End: evs[len(evs)-1].at, Confidence: conf, Signals: sig}
	s.Live = now > 0 && now-s.End <= IdleGapMS
	names := make([]string, len(sig))
	for i, x := range sig {
		names[i] = string(x)
	}
	s.Rule = strings.Join(names, "+")
	s.Agent = st.agent()
	s.Branch = cmp.Or(st.branch, most(st.branches, st.branchOrder))
	s.Worktree = most(st.worktrees, st.treeOrder)
	for i, c := range st.commits {
		s.Commits = append(s.Commits, c.OID)
		if i == 0 {
			s.HeadBefore = c.Parent
		}
		s.HeadAfter = c.OID
	}
	for _, p := range st.touchOrder {
		s.Touches = append(s.Touches, *st.touches[p])
	}
	slices.SortStableFunc(s.Touches, func(a, b Touch) int {
		if c := cmp.Compare(a.At, b.At); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	s.Reason = reason(&s, st)
	return s, true
}

func gather(evs []event) *stretch {
	st := &stretch{agents: map[agentkind.Kind]int{}, branches: map[string]int{}, worktrees: map[string]int{}, touches: map[string]*Touch{}}
	touch := func(p string, isNew, doc bool, at int64) {
		t, ok := st.touches[p]
		if !ok {
			t = &Touch{Path: p, At: at}
			st.touches[p] = t
			st.touchOrder = append(st.touchOrder, p)
		}
		t.New, t.Doc, t.At = t.New || isNew, t.Doc || doc, min(t.At, at)
		if isNew && AgentStyleName(p) && !slices.Contains(st.notes, p) {
			st.notes = append(st.notes, p)
		}
	}
	branch := func(b string) {
		if b == "" {
			return
		}
		if st.branch == "" && BranchAgent(b) != "" {
			st.branch = b
		}
		if st.branches[b] == 0 {
			st.branchOrder = append(st.branchOrder, b)
		}
		st.branches[b]++
	}
	var writes []*Write
	for i := range evs {
		e := &evs[i]
		if c := e.commit; c != nil {
			st.commits = append(st.commits, c)
			if c.Agent != "" {
				if st.agents[c.Agent] == 0 {
					st.agentOrder = append(st.agentOrder, c.Agent)
				}
				st.agents[c.Agent]++
			}
			branch(c.Branch)
			for _, f := range c.Files {
				touch(f.Path, f.New, f.Doc, c.At)
			}
			continue
		}
		w := e.write
		writes = append(writes, w)
		branch(w.Branch)
		if w.Worktree != "" {
			if st.worktrees[w.Worktree] == 0 {
				st.treeOrder = append(st.treeOrder, w.Worktree)
			}
			st.worktrees[w.Worktree]++
		}
		touch(w.Path, w.New, w.Doc, w.At)
	}
	st.burst = burst(writes)
	return st
}

// burst is the most distinct files saved within BurstWindowMS (writes are in time order).
func burst(writes []*Write) int {
	best := 0
	in := map[string]int{}
	lo := 0
	for _, w := range writes {
		in[w.Path]++
		for w.At-writes[lo].At > BurstWindowMS {
			if in[writes[lo].Path]--; in[writes[lo].Path] == 0 {
				delete(in, writes[lo].Path)
			}
			lo++
		}
		best = max(best, len(in))
	}
	return best
}

// agent is the agent the commits name most (the first named on a tie), else the branch's, else unknown.
func (st *stretch) agent() agentkind.Kind {
	var best agentkind.Kind
	for _, k := range st.agentOrder {
		if best == "" || st.agents[k] > st.agents[best] {
			best = k
		}
	}
	if best != "" {
		return best
	}
	if k := BranchAgent(st.branch); k != "" {
		return k
	}
	return agentkind.Unknown
}

func most(counts map[string]int, order []string) string {
	best := ""
	for _, k := range order {
		if best == "" || counts[k] > counts[best] {
			best = k
		}
	}
	return best
}

// DisplayName is the agent's name as people know it.
func DisplayName(k agentkind.Kind) string {
	switch k {
	case agentkind.ClaudeCode:
		return "Claude Code"
	case agentkind.Codex:
		return "Codex"
	case agentkind.Cursor:
		return "Cursor"
	case agentkind.Copilot:
		return "GitHub Copilot"
	case agentkind.Gemini:
		return "Gemini"
	case agentkind.Unknown:
	}
	return "A coding agent"
}

// reason says in plain words why Plumb thinks an agent did the work, strongest sign first, and that it is a guess.
func reason(s *Session, st *stretch) string {
	name := DisplayName(s.Agent)
	var parts []string
	for _, sig := range s.Signals { // already strongest first
		switch sig {
		case SignalCommit:
			n := st.agents[s.Agent]
			if n == 1 {
				parts = append(parts, "a commit says it was made with "+name)
			} else {
				parts = append(parts, fmt.Sprintf("%d commits say they were made with %s", n, name))
			}
		case SignalBurst:
			parts = append(parts, fmt.Sprintf("%d files were saved within one minute, faster than a person types", st.burst))
		case SignalBranch:
			parts = append(parts, fmt.Sprintf("the work is on the branch %s, a name %s gives its branches", st.branch, DisplayName(BranchAgent(st.branch))))
		case SignalNames:
			shown := make([]string, 0, 3)
			for _, p := range st.notes[:min(3, len(st.notes))] {
				shown = append(shown, path.Base(p))
			}
			parts = append(parts, fmt.Sprintf("%d new notes have the names agents give their write-ups (%s)", len(st.notes), strings.Join(shown, ", ")))
		}
	}
	who := name
	if s.Agent == agentkind.Unknown {
		who = "a coding agent"
	}
	return fmt.Sprintf("Plumb thinks %s did this work: %s. No agent reported it to Plumb, so this is a best guess.", who, joinAnd(parts))
}

func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}
