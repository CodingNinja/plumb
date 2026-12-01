package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/protocol/gen"
)

// readCmd builds a command that is a thin wrapper over one knowledge.* read op: it resolves the repository,
// asks plumbd, then prints JSON (--json) or the text from show.
func (a *app) readCmd(use, short, method string, args cobra.PositionalArgs, flags func(*cobra.Command),
	params func(args []string, p map[string]any) error, res func() any, show func(any)) *cobra.Command {
	var repo string
	c := &cobra.Command{Use: use, Short: short, Args: args}
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	if flags != nil {
		flags(c)
	}
	c.RunE = func(cmd *cobra.Command, argv []string) error {
		dir, err := a.repoPath(repo)
		if err != nil {
			return err
		}
		p := map[string]any{"repo_path": dir}
		if err := params(argv, p); err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		if !d.Ops()[method] {
			return &ExitError{Code: ExitUnavailable, Msg: "The running Plumb is too old for this command. Update the Plumb app, then try again."}
		}
		out := res()
		if err := a.call(cmd.Context(), d, method, p, out); err != nil {
			return a.hintNoRepo(err, dir)
		}
		if a.asJSON {
			return a.printJSON(out)
		}
		show(out)
		return nil
	}
	return c
}

// hintNoRepo adds the next step when plumbd says it does not know the folder.
func (a *app) hintNoRepo(err error, dir string) error {
	var ee *ExitError
	if asExit(err, &ee) && strings.Contains(strings.ToLower(ee.Msg), "repositor") && !strings.Contains(ee.Msg, "plumb add") {
		return &ExitError{Code: ee.Code, Msg: ee.Msg + " If " + dir + " isn't added yet, run `plumb add " + dir + "`."}
	}
	return err
}

func asExit(err error, target **ExitError) bool {
	e, ok := err.(*ExitError)
	if ok {
		*target = e
	}
	return ok
}

func setIf(p map[string]any, k string, v any, ok bool) {
	if ok {
		p[k] = v
	}
}

func (a *app) contextCmd() *cobra.Command {
	var budget int
	return a.readCmd("context <subsystem|path|words>", "Print a briefing to read before changing one area", "knowledge.getContext", cobra.MinimumNArgs(1),
		func(c *cobra.Command) {
			c.Flags().IntVar(&budget, "budget", 1500, "about how many tokens the briefing may use (300 to 8000)")
		},
		func(args []string, p map[string]any) error {
			p["budget_tokens"] = budget
			w := strings.Join(args, " ")
			if len(args) == 1 && looksLikePath(w) {
				p["paths"] = []string{w}
			} else {
				p["topic"] = w
			}
			return nil
		},
		func() any { return &gen.KnowledgeContextResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeContextResult)
			fmt.Fprintf(a.Out, "%s\n(about %d tokens)\n", strings.TrimSpace(r.Content), r.TokenEstimate)
		})
}

func (a *app) authoritativeCmd() *cobra.Command {
	var limit int
	return a.readCmd("authoritative <topic|path>", "Show the document to trust for a topic or file", "knowledge.getAuthoritative", cobra.MinimumNArgs(1),
		func(c *cobra.Command) { c.Flags().IntVar(&limit, "limit", 5, "most candidates to show") },
		func(args []string, p map[string]any) error {
			w := strings.Join(args, " ")
			if len(args) == 1 && looksLikePath(w) {
				p["path"] = w
			} else {
				p["topic"] = w
			}
			p["limit"] = limit
			return nil
		},
		func() any { return &gen.KnowledgeAuthoritativeResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeAuthoritativeResult)
			fmt.Fprintln(a.Out, clean(r.Message, 300))
			for _, c := range r.Candidates {
				fmt.Fprintf(a.Out, "  trust: %s\n    %s\n", clean(c.Doc.Path, 200), clean(c.Why, 200))
			}
			for _, x := range r.Avoid {
				fmt.Fprintf(a.Out, "  don't rely on: %s\n    %s\n", clean(x.Doc.Path, 200), clean(x.Reason, 200))
			}
		})
}

func (a *app) docsForCmd() *cobra.Command {
	var limit int
	return a.readCmd("docs-for <path|symbol>...", "Show the documents that describe a file or name", "knowledge.docsForPaths", cobra.MinimumNArgs(1),
		func(c *cobra.Command) { c.Flags().IntVar(&limit, "limit", 20, "most documents per file") },
		func(args []string, p map[string]any) error {
			var paths, syms []string
			for _, x := range args {
				if looksLikePath(x) {
					paths = append(paths, x)
				} else {
					syms = append(syms, x)
				}
			}
			setIf(p, "paths", paths, len(paths) > 0)
			setIf(p, "symbols", syms, len(syms) > 0)
			p["limit"] = limit
			return nil
		},
		func() any { return &gen.KnowledgeDocsForPathsResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeDocsForPathsResult)
			for _, it := range r.Items {
				fmt.Fprintf(a.Out, "%s\n", clean(it.Target, 160))
				if len(it.Docs) == 0 {
					fmt.Fprintln(a.Out, "  no document mentions this")
				}
				for _, d := range it.Docs {
					line := "  " + clean(d.Doc.Path, 200)
					if t := clean(d.Doc.Title, 100); t != "" {
						line += "  (" + t + ")"
					}
					for _, m := range d.Mentions {
						line += fmt.Sprintf(" line %d", m.Line)
					}
					fmt.Fprintln(a.Out, line)
				}
			}
			if len(r.Undocumented) > 0 {
				fmt.Fprintf(a.Out, "No documentation found for: %s\n", clean(strings.Join(r.Undocumented, ", "), 300))
			}
		})
}

func (a *app) impactCmd() *cobra.Command {
	var rng string
	var limit int
	return a.readCmd("impact [path...]", "Show which documents your change touches", "knowledge.impactOfChanges", cobra.ArbitraryArgs,
		func(c *cobra.Command) {
			c.Flags().StringVar(&rng, "range", "", "a commit range such as main..HEAD (default: your uncommitted changes)")
			c.Flags().IntVar(&limit, "limit", 30, "most documents to show")
		},
		func(args []string, p map[string]any) error {
			setIf(p, "paths", args, len(args) > 0)
			setIf(p, "range", rng, rng != "")
			p["limit"] = limit
			return nil
		},
		func() any { return &gen.KnowledgeImpactResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeImpactResult)
			if len(r.Impacted) == 0 {
				fmt.Fprintf(a.Out, "No documents are affected by %d changed file(s).\n", len(r.Changed.Source)+len(r.Changed.Docs))
				return
			}
			fmt.Fprintf(a.Out, "%d document(s) may need a look:\n", len(r.Impacted))
			for _, d := range r.Impacted {
				line := "  " + clean(d.Doc.Path, 200)
				if d.UpdatedInChange {
					line += "  (already updated in this change)"
				}
				fmt.Fprintf(a.Out, "%s\n    %s\n", line, clean(d.Via, 200))
			}
		})
}

func (a *app) historyCmd() *cobra.Command {
	var limit int
	return a.readCmd("history <doc path>", "Show how a document changed, newest first", "knowledge.getHistory", cobra.ExactArgs(1),
		func(c *cobra.Command) { c.Flags().IntVar(&limit, "limit", 20, "most changes to show") },
		func(args []string, p map[string]any) error { p["path"], p["limit"] = args[0], limit; return nil },
		func() any { return &gen.KnowledgeHistoryResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeHistoryResult)
			fmt.Fprintln(a.Out, clean(r.Doc.Path, 200))
			if len(r.Events) == 0 {
				fmt.Fprintln(a.Out, "No changes found for it.")
			}
			for _, e := range r.Events {
				who := clean(e.Actor.Name, 80)
				if e.Agent != "" {
					who = clean(e.Agent, 40) + " (an AI agent)"
				}
				fmt.Fprintf(a.Out, "%s  %s  %s by %s  +%d -%d  %s\n", e.Short, e.At.Format("2006-01-02"), e.Change, who, e.LinesAdded, e.LinesRemoved, clean(e.Summary, 160))
			}
			if r.More {
				fmt.Fprintln(a.Out, "Older changes exist. Use --limit to see more.")
			}
		})
}

func (a *app) freshnessCmd() *cobra.Command {
	var limit int
	return a.readCmd("freshness [doc path...]", "Show whether documents are up to date (default: the least fresh)", "knowledge.checkFreshness", cobra.ArbitraryArgs,
		func(c *cobra.Command) {
			c.Flags().IntVar(&limit, "limit", 20, "most documents to show when none are named")
		},
		func(args []string, p map[string]any) error {
			setIf(p, "paths", args, len(args) > 0)
			p["limit"] = limit
			return nil
		},
		func() any { return &gen.KnowledgeFreshnessResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeFreshnessResult)
			if r.NotScored {
				fmt.Fprintln(a.Out, "Plumb hasn't judged how fresh documents are yet. Try again once it has finished reading.")
			}
			for _, it := range r.Items {
				fmt.Fprintf(a.Out, "%s: %s. %s\n", clean(it.Doc.Path, 200), clean(string(it.Band), 20), clean(it.Reason, 200))
			}
			if len(r.Items) == 0 && !r.NotScored {
				fmt.Fprintln(a.Out, "No documents to report.")
			}
			if len(r.Unknown) > 0 {
				fmt.Fprintf(a.Out, "Plumb doesn't know these as documents: %s\n", clean(strings.Join(r.Unknown, ", "), 300))
			}
		})
}

func (a *app) instructionsCmd() *cobra.Command {
	var agent string
	return a.readCmd("instructions <path>", "Show which instructions AI agents follow for a file or folder", "knowledge.getAgentInstructions", cobra.ExactArgs(1),
		func(c *cobra.Command) {
			c.Flags().StringVar(&agent, "agent", "", "only this agent, for example claude")
		},
		func(args []string, p map[string]any) error {
			p["path"] = args[0]
			setIf(p, "agent", agent, agent != "")
			return nil
		},
		func() any { return &gen.KnowledgeAgentInstructionsResult{} },
		func(v any) {
			r := v.(*gen.KnowledgeAgentInstructionsResult)
			if len(r.Stacks) == 0 {
				fmt.Fprintln(a.Out, "No agent instruction files apply here.")
			}
			for _, s := range r.Stacks {
				var files []string
				for _, f := range s.Files {
					files = append(files, clean(f.Doc.Path, 160))
				}
				fmt.Fprintf(a.Out, "%s reads: %s\n", clean(s.Agent, 40), strings.Join(files, ", "))
			}
			for _, d := range r.Directives {
				fmt.Fprintf(a.Out, "  [%s] %s  (%s:%d)\n", clean(d.Modality, 20), clean(d.Text, 200), clean(d.Source.Path, 160), d.Source.Line)
			}
			for _, c := range r.Conflicts {
				fmt.Fprintf(a.Out, "These instructions disagree: %s\n", clean(c.Why, 300))
			}
			for _, s := range r.StaleRefs {
				fmt.Fprintf(a.Out, "A file it points to is missing: %s\n", clean(s, 200))
			}
		})
}

var fileName = regexp.MustCompile(`^[\w-]+\.[a-z0-9]{1,5}$`)

// looksLikePath tells a file (a/b.go, main.go) from a name or topic (pkg.Func, "release process").
func looksLikePath(x string) bool { return strings.Contains(x, "/") || fileName.MatchString(x) }
