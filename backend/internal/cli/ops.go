package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/protocol/gen"
)

// holds reports whether dir is root or inside it, as written or with symbolic links resolved on both sides: a folder
// reached through a link (on a Mac, anything under /tmp) is the same folder.
func holds(root, dir string) bool {
	in := func(root, dir string) bool {
		return dir == root || strings.HasPrefix(dir, strings.TrimRight(root, "/")+"/")
	}
	if in(root, dir) {
		return true
	}
	rr, err1 := filepath.EvalSymlinks(root)
	rd, err2 := filepath.EvalSymlinks(dir)
	return err1 == nil && err2 == nil && in(rr, rd)
}

// repoFor finds the registered repository whose folder holds dir.
func (a *app) repoFor(ctx context.Context, d Daemon, dir string) (*gen.RepoRow, error) {
	var res gen.ReposListResult
	if err := a.call(ctx, d, "repos.list", map[string]any{"limit": 200}, &res); err != nil {
		return nil, err
	}
	var best *gen.RepoRow
	for i := range res.Repos {
		r := &res.Repos[i]
		if r.LocalRoot == "" {
			continue
		}
		if holds(r.LocalRoot, dir) {
			if best == nil || len(r.LocalRoot) > len(best.LocalRoot) {
				best = r
			}
		}
	}
	if best == nil {
		return nil, &ExitError{Code: ExitUnavailable, Msg: "Plumb doesn't know " + dir + " yet. Run `plumb add " + dir + "` to add it."}
	}
	return best, nil
}

var stateWords = map[gen.RepoState]string{
	gen.RepoStateReady:    "up to date",
	gen.RepoStateIndexing: "still reading this repository",
	gen.RepoStateStale:    "out of date; Plumb will catch up",
	gen.RepoStateMissing:  "the folder can't be found",
	gen.RepoStatePaused:   "paused",
	gen.RepoStateEmpty:    "nothing to read yet",
}

func (a *app) statusCmd() *cobra.Command {
	var repo string
	c := &cobra.Command{Use: "status", Short: "Show what Plumb knows about the repository you're in", Args: cobra.NoArgs}
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		dir, err := a.repoPath(repo)
		if err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		r, err := a.repoFor(cmd.Context(), d, dir)
		if err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(r)
		}
		state := stateWords[r.State]
		if state == "" {
			state = string(r.State)
		}
		fmt.Fprintf(a.Out, "%s: %s\n", clean(r.Name, 80), state)
		switch {
		case r.NeedsYouCount > 0:
			fmt.Fprintf(a.Out, "%d item(s) need your attention. Open the Plumb app to see them.\n", r.NeedsYouCount)
		case r.State == gen.RepoStateReady:
			fmt.Fprintln(a.Out, "Nothing needs you right now.")
		}
		if !r.LastIndexedAt.IsZero() {
			fmt.Fprintf(a.Out, "Last read %s.\n", r.LastIndexedAt.Local().Format(time.RFC1123))
		}
		for _, n := range r.NotComputed {
			fmt.Fprintf(a.Out, "Not worked out yet: %s\n", clean(n, 80))
		}
		return nil
	}
	return c
}

func (a *app) addCmd() *cobra.Command {
	return &cobra.Command{
		Use: "add <path>", Short: "Add a repository or folder so Plumb reads it", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			d, err := a.dial(cmd.Context())
			if err != nil {
				return err
			}
			defer d.Close()
			if !d.Ops()["repos.add"] {
				return &ExitError{Code: ExitUnavailable, Msg: "The running Plumb is too old to add repositories from the command line. Update the Plumb app."}
			}
			var res gen.RepoAddResult
			if err := a.call(cmd.Context(), d, "repos.add", map[string]any{"path": p, "_meta": writeMeta()}, &res); err != nil {
				return err
			}
			if a.asJSON {
				return a.printJSON(res)
			}
			if res.AlreadyAdded {
				fmt.Fprintf(a.Out, "%s was already added. Nothing changed.\n", res.RootPath)
			} else {
				fmt.Fprintf(a.Out, "Added %s. Plumb is reading it now; `plumb status` shows how far it has got.\n", res.RootPath)
			}
			return nil
		},
	}
}

func (a *app) searchCmd() *cobra.Command {
	var kinds []string
	var repo string
	var limit int
	c := &cobra.Command{Use: "search <words>", Short: "Search the repository's documents, decisions and systems", Args: cobra.MinimumNArgs(1)}
	c.Flags().StringSliceVar(&kinds, "kinds", nil, "only these kinds of result")
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	c.Flags().IntVar(&limit, "limit", 10, "most results to show")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		dir, err := a.repoPath(repo)
		if err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		params := map[string]any{"query": strings.Join(args, " "), "repo_path": dir, "limit": limit}
		if len(kinds) > 0 {
			params["kinds"] = kinds
		}
		var res gen.KnowledgeSearchResult
		if err := a.call(cmd.Context(), d, "knowledge.search", params, &res); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(res)
		}
		if len(res.Results) == 0 {
			fmt.Fprintln(a.Out, "Nothing matches that. Try fewer or different words.")
			return nil
		}
		for _, h := range res.Results {
			where, title := "", clean(h.Heading, 100)
			if h.Doc != nil {
				where = clean(h.Doc.Path, 160)
				if h.Line > 0 {
					where += fmt.Sprintf(":%d", h.Line)
				}
				if title == "" {
					title = clean(h.Doc.Title, 100)
				}
			}
			fmt.Fprintf(a.Out, "%s\n  %s\n", where, title)
			if s := clean(h.Snippet, 200); s != "" {
				fmt.Fprintf(a.Out, "  %s\n", s)
			}
		}
		return nil
	}
	return c
}

func (a *app) docCmd() *cobra.Command {
	var repo, section string
	var full bool
	c := &cobra.Command{Use: "doc <path|doc id>", Short: "Show a document's outline, a section, or all of it", Args: cobra.ExactArgs(1)}
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	c.Flags().StringVar(&section, "section", "", "show this section (an anchor from the outline)")
	c.Flags().BoolVar(&full, "full", false, "show the whole document")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		dir, err := a.repoPath(repo)
		if err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		params := map[string]any{"repo_path": dir}
		if strings.ContainsAny(args[0], "/.") {
			params["path"] = args[0]
		} else {
			params["doc"] = args[0]
		}
		switch {
		case section != "":
			params["part"], params["section"] = "section", section
		case full:
			params["part"] = "full"
		}
		var res gen.KnowledgeDocumentResult
		if err := a.call(cmd.Context(), d, "knowledge.getDocument", params, &res); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(res)
		}
		fmt.Fprintf(a.Out, "%s  (%s)\n", clean(res.Doc.Path, 200), clean(res.Doc.Title, 100))
		for _, o := range res.Outline {
			fmt.Fprintf(a.Out, "  %d: %s  #%s\n", o.Line, clean(o.Title, 100), clean(o.Anchor, 80))
		}
		if res.Content != "" {
			fmt.Fprintf(a.Out, "\n%s\n", res.Content)
		}
		return nil
	}
	return c
}

func (a *app) decisionsCmd() *cobra.Command {
	var repo, status string
	var limit int
	c := &cobra.Command{Use: "decisions [words]", Short: "List the repository's decision documents", Args: cobra.ArbitraryArgs}
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	c.Flags().StringVar(&status, "status", "", "only decisions with this status, for example rejected")
	c.Flags().IntVar(&limit, "limit", 30, "most decisions to show")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		dir, err := a.repoPath(repo)
		if err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		params := map[string]any{"repo_path": dir, "limit": limit}
		if len(args) > 0 {
			params["query"] = strings.Join(args, " ")
		}
		if status != "" {
			params["status"] = status
		}
		var res gen.KnowledgeDecisionDocsResult
		if err := a.call(cmd.Context(), d, "knowledge.decisionDocs", params, &res); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(res)
		}
		if len(res.Decisions) == 0 {
			fmt.Fprintln(a.Out, "No decisions found.")
			return nil
		}
		for _, x := range res.Decisions {
			fmt.Fprintf(a.Out, "%-10s %-12s %s  %s\n", clean(x.Date, 10), clean(x.Status, 12), clean(x.Title, 100), clean(x.Path, 160))
		}
		if int(res.Total) > len(res.Decisions) {
			fmt.Fprintf(a.Out, "... %d more. Use --limit to see more.\n", int(res.Total)-len(res.Decisions))
		}
		return nil
	}
	return c
}
