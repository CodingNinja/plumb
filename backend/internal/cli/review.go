package cli

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/protocol/gen"
)

// reviewCmd is `plumb review-session <file.jsonl>`: import the session file, print it turn by turn, then the belief
// trace (sessions.why) for each agent turn that went wrong.
func (a *app) reviewCmd() *cobra.Command {
	var repo string
	var turn int64
	var keep, quiet bool
	c := &cobra.Command{Use: "review-session <file.jsonl>", Short: "Read an agent's session turn by turn and show why it said what it said", Args: cobra.ExactArgs(1)}
	c.Flags().StringVar(&repo, "repo", "", "the repository the session worked in (default: the working directory)")
	c.Flags().Int64Var(&turn, "turn", 0, "explain only this turn (default: every turn that went wrong)")
	c.Flags().BoolVar(&keep, "keep-copy", false, "keep a copy of the session file in Plumb (default: only the turns and reads are kept)")
	c.Flags().BoolVar(&quiet, "no-transcript", false, "skip the turn-by-turn listing; show only the turns that went wrong")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		file, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		dir, err := a.repoPath(repo)
		if err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		ctx := cmd.Context()
		r, err := a.repoFor(ctx, d, dir)
		if err != nil {
			return err
		}
		var imp gen.SessionsImportResult
		if err := a.call(ctx, d, "sessions.import", map[string]any{"repo_id": r.RepoID, "path": file, "keep_copy": keep, "_meta": writeMeta()}, &imp); err != nil {
			return err
		}
		var rev gen.SessionsReviewResult
		if err := a.call(ctx, d, "sessions.review", map[string]any{"transcript_id": imp.TranscriptID}, &rev); err != nil {
			return err
		}
		type traced struct {
			Turn int64                 `json:"turn"`
			Why  gen.SessionsWhyResult `json:"why"`
		}
		var flagged []traced
		var unchecked []int64 // turns Plumb could not explain (the daemon failed); never reported as sound
		for _, t := range rev.Turns {
			if t.Role != "assistant" || strings.TrimSpace(t.Text) == "" || (turn != 0 && t.N != turn) {
				continue
			}
			var w gen.SessionsWhyResult
			if err := a.call(ctx, d, "sessions.why", map[string]any{"transcript_id": imp.TranscriptID, "turn": t.N}, &w); err != nil {
				if turn == 0 {
					unchecked = append(unchecked, t.N)
					continue
				}
				return err
			}
			if w.Fault != gen.SessionFaultNone || turn != 0 {
				flagged = append(flagged, traced{t.N, w})
			}
		}
		if turn != 0 && len(flagged) == 0 {
			return usageErr("Turn %d is not one of the agent's turns in this session. Check the turn numbers in the listing.", turn)
		}
		if a.asJSON {
			return a.printJSON(map[string]any{"transcript_id": imp.TranscriptID, "already_imported": imp.AlreadyImported, "header": rev.Header, "turns": rev.Turns, "flagged": flagged, "unchecked": unchecked})
		}
		a.printSession(&imp, &rev, quiet)
		if len(flagged) == 0 && len(unchecked) == 0 {
			fmt.Fprintln(a.Out, "\nNo turn went wrong that Plumb could trace: every claim the agent made rests on something it read and that is still current.")
			if !rev.Header.ReadsKnown {
				fmt.Fprintln(a.Out, "This session file doesn't say which files the agent read, so Plumb can't rule out a claim made without reading.")
			}
			return nil
		}
		if len(flagged) > 0 {
			fmt.Fprintf(a.Out, "\n%d turn(s) went wrong. For each, what the agent relied on and how to fix the documents:\n", len(flagged))
			for _, f := range flagged {
				a.printWhy(f.Turn, &f.Why)
			}
		}
		if len(unchecked) > 0 {
			nums := make([]string, len(unchecked))
			for i, n := range unchecked {
				nums[i] = strconv.FormatInt(n, 10)
			}
			fmt.Fprintf(a.Out, "\nPlumb could not check %d turn(s) (turn %s). Try again; until then, don't take those turns as sound.\n", len(unchecked), strings.Join(nums, ", "))
		}
		return nil
	}
	return c
}

func (a *app) printSession(imp *gen.SessionsImportResult, rev *gen.SessionsReviewResult, quiet bool) {
	h := rev.Header
	if imp.AlreadyImported {
		fmt.Fprintln(a.Out, "You had already reviewed this file, so Plumb used what it kept.")
	}
	fmt.Fprintf(a.Out, "Session with %s, %d turn(s), %d file read(s)", clean(h.Agent, 60), h.Turns, imp.Reads)
	if h.Branch != "" {
		fmt.Fprintf(a.Out, ", branch %s", clean(h.Branch, 80))
	}
	fmt.Fprintln(a.Out, ".")
	if imp.Redactions > 0 {
		fmt.Fprintf(a.Out, "%d secret(s) in the file were replaced before anything was kept.\n", imp.Redactions)
	}
	if quiet {
		return
	}
	fmt.Fprintln(a.Out)
	for _, t := range rev.Turns {
		who := "You"
		if t.Role == "assistant" {
			who = "Agent"
		} else if t.Role != "user" {
			who = clean(t.Role, 20)
		}
		text := clean(t.Text, 240)
		if text == "" && len(t.Tools) == 0 {
			continue
		}
		fmt.Fprintf(a.Out, "%4d  %-5s %s\n", t.N, who, text)
		for _, tc := range t.Tools {
			line := "      read " + clean(tc.Path, 200)
			if tc.Name != "Read" && tc.Path == "" {
				line = "      used " + clean(tc.Name, 60)
			}
			if tc.LineStart > 0 {
				line += fmt.Sprintf(" (lines %d-%d)", tc.LineStart, tc.LineEnd)
			}
			if tc.OutOfDate {
				line += " - the file has changed since"
			}
			fmt.Fprintln(a.Out, line)
		}
	}
}

var faultWords = map[gen.SessionFault]string{
	gen.SessionFaultStaleDoc:       "The agent relied on a document that was out of date.",
	gen.SessionFaultMisread:        "The agent had the right document but read it wrongly.",
	gen.SessionFaultMissingDoc:     "No document the agent read answered this, and it never read the one that does.",
	gen.SessionFaultProxyInference: "The agent guessed from something nearby instead of reading what settles it.",
	gen.SessionFaultNone:           "Nothing went wrong in this turn.",
}

func (a *app) printWhy(turn int64, w *gen.SessionsWhyResult) {
	fmt.Fprintf(a.Out, "\nTurn %d: %s\n", turn, faultWords[w.Fault])
	if len(w.Premises) > 0 {
		fmt.Fprintln(a.Out, "  What it relied on (weakest first):")
		for _, p := range w.Premises {
			fmt.Fprintf(a.Out, "   - %s [%s] %s\n", clean(p.Text, 200), p.Strength, clean(p.Basis, 240))
			if p.Source != nil {
				s := p.Source
				fmt.Fprintf(a.Out, "       from %s lines %d-%d, read in turn %d", clean(s.Path, 200), s.LineStart, s.LineEnd, p.EnteredTurn)
				if s.OutOfDate {
					fmt.Fprint(a.Out, " (the file has changed since)")
				}
				fmt.Fprintln(a.Out)
			}
		}
	}
	if len(w.NeverRead) > 0 {
		fmt.Fprintln(a.Out, "  Documents it never read but should have:")
		for _, n := range w.NeverRead {
			fmt.Fprintf(a.Out, "   - %s: %s\n", clean(n.Path, 200), clean(n.Why, 240))
		}
	}
	if len(w.Fixes) > 0 {
		fmt.Fprintln(a.Out, "  How to fix it (nothing is changed for you):")
		for i, f := range w.Fixes {
			fmt.Fprintf(a.Out, "   %d. %s", i+1, clean(f.Text, 300))
			if f.Path != "" {
				fmt.Fprintf(a.Out, " (%s)", clean(f.Path, 200))
			}
			fmt.Fprintln(a.Out)
		}
	}
}
