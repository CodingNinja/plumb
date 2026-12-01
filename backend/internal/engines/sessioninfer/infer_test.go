package sessioninfer_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/engines/sessioninfer"
)

const (
	t0     = int64(1_764_000_000_000) // a fixed start, ms
	sec    = int64(1000)
	minute = 60 * sec
	hour   = 60 * minute
)

// trailer is a commit whose trailer names Claude Code.
func trailer(oid string, at int64) sessioninfer.Commit {
	return sessioninfer.Commit{
		OID: oid, Parent: oid + "-parent", At: at, Agent: agentkind.ClaudeCode,
		Files: []sessioninfer.File{{Path: "src/" + oid + ".go"}},
	}
}

// human is a commit with no agent evidence.
func human(oid string, at int64, branch string) sessioninfer.Commit {
	return sessioninfer.Commit{OID: oid, Parent: oid + "-parent", At: at, Branch: branch, Files: []sessioninfer.File{{Path: "src/" + oid + ".go"}}}
}

// burst is n files saved one every step, starting at from, in a working copy on branch.
func burst(n int, from, step int64, branch string) []sessioninfer.Write {
	var out []sessioninfer.Write
	for i := range n {
		out = append(out, sessioninfer.Write{At: from + int64(i)*step, Path: fmt.Sprintf("src/f%02d.go", i), Branch: branch, Worktree: "/work/copy"})
	}
	return out
}

// notes are n new agent-style Markdown files saved at at.
func notes(n int, at int64, branch string) []sessioninfer.Write {
	names := []string{"IMPLEMENTATION_PLAN.md", "docs/API_SUMMARY.md", "TRIM_ANALYSIS.md"}
	var out []sessioninfer.Write
	for i := range n {
		out = append(out, sessioninfer.Write{At: at + int64(i)*sec, Path: names[i], New: true, Doc: true, Branch: branch, Worktree: "/work/copy"})
	}
	return out
}

func cat[T any](parts ...[]T) []T { return slices.Concat(parts...) }

func TestInferCombineIsOneMinusProduct(t *testing.T) {
	for _, tc := range []struct {
		w    []float64
		want float64
	}{
		{nil, 0},
		{[]float64{0.9}, 0.9},
		{[]float64{0.4, 0.5}, 0.7},
		{[]float64{0.4, 0.3}, 0.58},
		{[]float64{0.5, 0.3}, 0.65},
		{[]float64{0.9, 0.4, 0.5, 0.3}, 0.98},
	} {
		if got := sessioninfer.Combine(tc.w...); got != tc.want {
			t.Errorf("Combine(%v) = %v, want %v", tc.w, got, tc.want)
		}
	}
}

func TestInferSignalsAndThreshold(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      sessioninfer.Input
		want    float64 // 0 = no session
		signals []sessioninfer.Signal
		agent   agentkind.Kind
		reason  []string // phrases the plain-words reason must hold
	}{
		{
			name: "a trailer alone opens a session (0.9)",
			in:   sessioninfer.Input{Commits: []sessioninfer.Commit{trailer("c1", t0)}},
			want: 0.9, signals: []sessioninfer.Signal{sessioninfer.SignalCommit}, agent: agentkind.ClaudeCode,
			reason: []string{"Plumb thinks Claude Code did this work", "a commit says it was made with Claude Code", "best guess"},
		},
		{
			name: "an agent branch alone is not enough (0.4)",
			in:   sessioninfer.Input{Commits: []sessioninfer.Commit{human("c1", t0, "claude/fix-trim")}},
		},
		{
			name: "a write burst alone is not enough (0.5)",
			in:   sessioninfer.Input{Writes: burst(8, t0, 5*sec, "main")},
		},
		{
			name: "agent-style notes alone are not enough (0.3)",
			in:   sessioninfer.Input{Writes: notes(3, t0, "main")},
		},
		{
			name: "branch and burst together open one (0.7)",
			in:   sessioninfer.Input{Writes: burst(8, t0, 5*sec, "codex/speed-up")},
			want: 0.7, signals: []sessioninfer.Signal{sessioninfer.SignalBurst, sessioninfer.SignalBranch}, agent: agentkind.Codex,
			reason: []string{"Plumb thinks Codex did this work", "8 files were saved within one minute", "the branch codex/speed-up, a name Codex gives its branches"},
		},
		{
			name: "branch and notes stay under the bar (0.58)",
			in:   sessioninfer.Input{Writes: notes(2, t0, "cursor/notes")},
		},
		{
			name: "burst and notes together open one with an unknown agent (0.65)",
			in:   sessioninfer.Input{Writes: cat(burst(8, t0, 5*sec, "main"), notes(2, t0+50*sec, "main"))},
			want: 0.65, signals: []sessioninfer.Signal{sessioninfer.SignalBurst, sessioninfer.SignalNames}, agent: agentkind.Unknown,
			reason: []string{"Plumb thinks a coding agent did this work", "2 new notes have the names agents give their write-ups (IMPLEMENTATION_PLAN.md, API_SUMMARY.md)"},
		},
		{
			name: "every signal: 0.98",
			in: sessioninfer.Input{
				Commits: []sessioninfer.Commit{trailer("c1", t0+2*minute), trailer("c2", t0+3*minute)},
				Writes:  cat(burst(9, t0, 2*sec, "claude/fix-trim"), notes(2, t0+30*sec, "claude/fix-trim")),
			},
			want: 0.98, signals: []sessioninfer.Signal{sessioninfer.SignalCommit, sessioninfer.SignalBurst, sessioninfer.SignalBranch, sessioninfer.SignalNames},
			agent:  agentkind.ClaudeCode,
			reason: []string{"2 commits say they were made with Claude Code", "11 files were saved within one minute", "and 2 new notes"},
		},
		{
			name: "7 files in a minute are not a burst",
			in:   sessioninfer.Input{Writes: burst(7, t0, 5*sec, "claude/x")},
		},
		{
			name: "8 files over more than 60 seconds are not a burst",
			in:   sessioninfer.Input{Writes: burst(8, t0, 9*sec, "claude/x")}, // 63 s first to last
		},
		{
			name: "the same file saved 8 times is not a burst",
			in: sessioninfer.Input{Writes: func() []sessioninfer.Write {
				w := burst(8, t0, 2*sec, "claude/x")
				for i := range w {
					w[i].Path = "src/one.go"
				}
				return w
			}()},
		},
		{
			name: "one agent-style note is not a burst of them",
			in:   sessioninfer.Input{Writes: cat(burst(8, t0, sec, "main"), notes(1, t0, "main"))},
		},
		{
			name: "notes must be new: an edited IMPLEMENTATION_PLAN.md does not count",
			in: sessioninfer.Input{Writes: func() []sessioninfer.Write {
				w := cat(burst(8, t0, sec, "main"), notes(2, t0, "main"))
				for i := range w {
					w[i].New = false
				}
				return w
			}()},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sessioninfer.Infer(&tc.in)
			if tc.want == 0 {
				if len(got) != 0 {
					t.Fatalf("Infer = %+v, want no session", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("Infer = %d sessions %+v, want 1", len(got), got)
			}
			s := got[0]
			if s.Confidence != tc.want || !slices.Equal(s.Signals, tc.signals) || s.Agent != tc.agent {
				t.Fatalf("session = conf %v signals %v agent %q; want %v %v %q", s.Confidence, s.Signals, s.Agent, tc.want, tc.signals, tc.agent)
			}
			for _, p := range tc.reason {
				if !strings.Contains(s.Reason, p) {
					t.Errorf("reason %q lacks %q", s.Reason, p)
				}
			}
			for _, sig := range s.Signals {
				if strings.Contains(s.Reason, string(sig)) {
					t.Errorf("reason %q shows the signal id %q, not plain words", s.Reason, sig)
				}
			}
			if !strings.HasPrefix(s.Rule, string(tc.signals[0])) || strings.Count(s.Rule, "+") != len(tc.signals)-1 {
				t.Errorf("rule = %q", s.Rule)
			}
		})
	}
}

func TestInferIdleGapsSplitSessions(t *testing.T) {
	for _, tc := range []struct {
		name string
		gap  int64
		want int
	}{
		{"14 minutes apart: one session", 14 * minute, 1},
		{"exactly 15 minutes apart: one session", 15 * minute, 1},
		{"15 minutes and a second apart: two sessions", 15*minute + sec, 2},
		{"an hour apart: two sessions", 60 * minute, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := sessioninfer.Input{Commits: []sessioninfer.Commit{trailer("a", t0), trailer("b", t0+tc.gap)}}
			got := sessioninfer.Infer(&in)
			if len(got) != tc.want {
				t.Fatalf("Infer = %d sessions, want %d: %+v", len(got), tc.want, got)
			}
			if tc.want == 1 {
				s := got[0]
				if s.Start != t0 || s.End != t0+tc.gap || !slices.Equal(s.Commits, []string{"a", "b"}) || s.HeadBefore != "a-parent" || s.HeadAfter != "b" {
					t.Fatalf("session = %+v", s)
				}
			} else if got[0].End != t0 || got[1].Start != t0+tc.gap {
				t.Fatalf("sessions = %+v", got)
			}
		})
	}
	// A gap splits the signals too: a burst and the branch it is on count only in their own stretch.
	in := sessioninfer.Input{Writes: cat(burst(8, t0, sec, "main"), []sessioninfer.Write{{At: t0 + 30*minute, Path: "x.go", Branch: "claude/later"}})}
	if got := sessioninfer.Infer(&in); len(got) != 0 {
		t.Fatalf("a burst on main and a later save on claude/later combined across a gap: %+v", got)
	}
}

func TestInferHookedSessionAbsorbsEventsInItsWindow(t *testing.T) {
	hooked := sessioninfer.Window{ID: "hook-1", Start: t0, End: t0 + 10*minute}
	for _, tc := range []struct {
		name  string
		in    sessioninfer.Input
		want  int
		check func(t *testing.T, s []sessioninfer.Session)
	}{
		{
			name: "a trailer commit inside the hooked window belongs to the hooked session",
			in:   sessioninfer.Input{Commits: []sessioninfer.Commit{trailer("c1", t0+5*minute)}, Known: []sessioninfer.Window{hooked}},
		},
		{
			name: "the window's ends are inside it",
			in:   sessioninfer.Input{Commits: []sessioninfer.Commit{trailer("c1", t0), trailer("c2", t0+10*minute)}, Known: []sessioninfer.Window{hooked}},
		},
		{
			name: "a running MCP session (no end) absorbs everything after its start",
			in:   sessioninfer.Input{Commits: []sessioninfer.Commit{trailer("c1", t0+5*hour)}, Known: []sessioninfer.Window{{ID: "mcp_1", Start: t0}}},
		},
		{
			name: "a commit after the window still makes its own inferred session, without the absorbed files",
			in: sessioninfer.Input{
				Commits: []sessioninfer.Commit{trailer("c1", t0+5*minute), trailer("c2", t0+12*minute)},
				Known:   []sessioninfer.Window{hooked},
			},
			want: 1,
			check: func(t *testing.T, s []sessioninfer.Session) {
				if !slices.Equal(s[0].Commits, []string{"c2"}) || s[0].Start != t0+12*minute || len(s[0].Touches) != 1 || s[0].Touches[0].Path != "src/c2.go" {
					t.Fatalf("session = %+v", s[0])
				}
			},
		},
		{
			name: "a burst half inside the window loses the absorbed half and with it the signal",
			in: sessioninfer.Input{
				Writes: burst(10, t0+10*minute-20*sec, 5*sec, "claude/x"), // 5 at or before the end, 5 after
				Known:  []sessioninfer.Window{hooked},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sessioninfer.Infer(&tc.in)
			if len(got) != tc.want {
				t.Fatalf("Infer = %d sessions %+v, want %d", len(got), got, tc.want)
			}
			if tc.check != nil {
				tc.check(t, got)
			}
		})
	}
}

func TestInferSessionDetails(t *testing.T) {
	in := sessioninfer.Input{
		Commits: []sessioninfer.Commit{
			{OID: "c1", Parent: "p0", At: t0 + 2*minute, Branch: "feature", Agent: agentkind.Codex, Files: []sessioninfer.File{{Path: "docs/NEW_SUMMARY.md", New: true, Doc: true}}},
			{OID: "c2", Parent: "c1", At: t0 + 3*minute, Branch: "feature", Agent: agentkind.ClaudeCode},
			{OID: "c3", Parent: "c2", At: t0 + 4*minute, Branch: "feature", Agent: agentkind.ClaudeCode},
		},
		Writes: []sessioninfer.Write{{At: t0, Path: "docs/NEW_SUMMARY.md", New: true, Doc: true, Branch: "feature", Worktree: "/w"}},
		Now:    t0 + 10*minute,
	}
	got := sessioninfer.Infer(&in)
	if len(got) != 1 {
		t.Fatalf("Infer = %+v", got)
	}
	s := got[0]
	if s.Agent != agentkind.ClaudeCode || s.Branch != "feature" || s.Worktree != "/w" || !s.Live || s.HeadBefore != "p0" || s.HeadAfter != "c3" {
		t.Fatalf("session = %+v", s)
	}
	if len(s.Touches) != 1 || s.Touches[0] != (sessioninfer.Touch{Path: "docs/NEW_SUMMARY.md", New: true, Doc: true, At: t0}) {
		t.Fatalf("touches = %+v", s.Touches)
	}
	if !strings.Contains(s.Reason, "2 commits say they were made with Claude Code") {
		t.Fatalf("reason = %q", s.Reason)
	}
	in.Now = t0 + 4*minute + 15*minute + sec
	if got := sessioninfer.Infer(&in); got[0].Live {
		t.Fatal("a session quiet for more than 15 minutes is still live")
	}
}

func TestInferAgentStyleNamesAndBranchPrefixes(t *testing.T) {
	for p, want := range map[string]bool{
		"IMPLEMENTATION_PLAN.md": true, "docs/REFACTOR_SUMMARY.md": true, "PERF_ANALYSIS.md": true,
		"implementation_plan.md": false, "SUMMARY.md": false, "_SUMMARY.md": false, "IMPLEMENTATION_.md": false,
		"IMPLEMENTATION_PLAN.txt": false, "notes/summary.md": false, "README.md": false,
	} {
		if got := sessioninfer.AgentStyleName(p); got != want {
			t.Errorf("AgentStyleName(%q) = %v, want %v", p, got, want)
		}
	}
	for b, want := range map[string]agentkind.Kind{
		"claude/fix": agentkind.ClaudeCode, "codex/x": agentkind.Codex, "cursor/y": agentkind.Cursor, "copilot/z": agentkind.Copilot,
		"claude/": "", "main": "", "feature/claude/x": "", "claude-fix": "",
	} {
		if got := sessioninfer.BranchAgent(b); got != want {
			t.Errorf("BranchAgent(%q) = %q, want %q", b, got, want)
		}
	}
}
