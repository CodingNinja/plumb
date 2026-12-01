package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/protocol/gen"
)

func (a *app) annotationsCmd() *cobra.Command {
	root := &cobra.Command{Use: "annotations", Short: "Share your judgments with the repository's .plumb/annotations.json"}
	root.AddCommand(a.annotationsExportCmd(), a.annotationsImportCmd())
	return root
}

func (a *app) annotationsExportCmd() *cobra.Command {
	var repo string
	var yes bool
	c := &cobra.Command{Use: "export", Short: "Write your judgments to .plumb/annotations.json so teammates get them", Args: cobra.NoArgs}
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	c.Flags().BoolVar(&yes, "yes", false, "write the file without asking")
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
		var pv gen.AnnotationsExportPreview
		if err := a.call(cmd.Context(), d, "annotations.exportPreview", map[string]any{"repo_id": r.RepoID}, &pv); err != nil {
			return err
		}
		if pv.Unchanged {
			if a.asJSON {
				return a.printJSON(map[string]any{"path": pv.Path, "written": false, "unchanged": true})
			}
			fmt.Fprintf(a.Out, "%s already holds all your judgments. Nothing to write.\n", clean(pv.Path, 200))
			return nil
		}
		if !a.asJSON {
			fmt.Fprintf(a.Out, "This is what changes in %s:\n", clean(pv.Path, 200))
			for _, l := range pv.Lines {
				switch l.Op {
				case gen.ExportLineOpAdd:
					fmt.Fprintf(a.Out, "+ %s\n", clean(l.Text, 300))
				case gen.ExportLineOpRemove:
					fmt.Fprintf(a.Out, "- %s\n", clean(l.Text, 300))
				}
			}
		}
		if !yes {
			if !a.Interactive {
				return usageErr("Nothing was written. Run it again with --yes to write the file, or run it in a terminal to be asked.")
			}
			if !a.confirm(false, "Write this file?") {
				fmt.Fprintln(a.Out, "Nothing was written.")
				return nil
			}
		}
		var res gen.AnnotationsExportResult
		params := map[string]any{"repo_id": r.RepoID, "proposed_sha256": pv.ProposedSha256, "_meta": writeMeta()}
		if err := a.call(cmd.Context(), d, "annotations.export", params, &res); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(res)
		}
		fmt.Fprintf(a.Out, "Wrote %s (%d bytes). Commit it so your teammates get your judgments.\n", clean(res.Path, 200), res.Bytes)
		return nil
	}
	return c
}

func (a *app) annotationsImportCmd() *cobra.Command {
	var repo string
	c := &cobra.Command{Use: "import", Short: "Show what Plumb reads from the repository's .plumb/annotations.json", Args: cobra.NoArgs}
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
		var st gen.AnnotationsStatusResult
		if err := a.call(cmd.Context(), d, "annotations.status", map[string]any{"repo_id": r.RepoID}, &st); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(st)
		}
		f := st.RepoFile
		fmt.Fprintln(a.Out, "There is nothing to import by hand: Plumb reads .plumb/annotations.json by itself, and your own judgments always win over it.")
		if !f.Exists {
			fmt.Fprintf(a.Out, "%s doesn't exist yet. `plumb annotations export` creates it.\n", clean(f.Path, 200))
			return nil
		}
		use := "is not being used"
		if f.InUse {
			use = "is in use"
		}
		fmt.Fprintf(a.Out, "%s holds %d judgment(s) and %s.\n", clean(f.Path, 200), f.Entries, use)
		fmt.Fprintf(a.Out, "%d of them are overridden by your own judgment.\n", f.OverriddenByLedger)
		return nil
	}
	return c
}

func (a *app) ledgerCmd() *cobra.Command {
	root := &cobra.Command{Use: "ledger", Short: "Move your judgments to another Mac"}
	root.AddCommand(a.ledgerExportCmd(), a.ledgerImportCmd())
	return root
}

func (a *app) ledgerExportCmd() *cobra.Command {
	var force bool
	c := &cobra.Command{Use: "export <file.jsonl>", Short: "Save all your judgments to a file", Args: cobra.ExactArgs(1)}
	c.Flags().BoolVar(&force, "force", false, "replace the file if it already exists")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		p, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		if _, err := os.Stat(p); err == nil && !force {
			return usageErr("%s already exists. Choose another name, or add --force to replace it.", p)
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		var res gen.LedgerExportResult
		params := map[string]any{"path": p, "overwrite": force, "_meta": writeMeta()}
		if err := a.call(cmd.Context(), d, "ledger.export", params, &res); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(res)
		}
		fmt.Fprintf(a.Out, "Saved %d judgment(s) from %d repositor%s to %s. Copy it to the other Mac, then run `plumb ledger import`.\n",
			res.Rows, res.Repos, map[bool]string{true: "y", false: "ies"}[res.Repos == 1], clean(res.Path, 200))
		return nil
	}
	return c
}

func (a *app) ledgerImportCmd() *cobra.Command {
	var dry bool
	c := &cobra.Command{Use: "import <file.jsonl>", Short: "Bring in judgments saved by `plumb ledger export`", Args: cobra.ExactArgs(1)}
	c.Flags().BoolVar(&dry, "dry-run", false, "show what would happen without changing anything")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		p, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		d, err := a.dial(cmd.Context())
		if err != nil {
			return err
		}
		defer d.Close()
		var res gen.LedgerImportResult
		params := map[string]any{"path": p, "dry_run": dry, "_meta": writeMeta()}
		if err := a.call(cmd.Context(), d, "ledger.import", params, &res); err != nil {
			return err
		}
		if a.asJSON {
			return a.printJSON(res)
		}
		verb := "Imported"
		if dry {
			verb = "Would import"
			fmt.Fprintln(a.Out, "Dry run: nothing was changed.")
		}
		fmt.Fprintf(a.Out, "%s %d judgment(s); %d were already here.\n", verb, res.Imported, res.Unchanged)
		if res.Waiting > 0 {
			fmt.Fprintf(a.Out, "%d are waiting for their document to be found; they attach by themselves when it is.\n", res.Waiting)
		}
		for _, c := range res.Conflicts {
			where := clean(c.DocPath, 160)
			if where == "" {
				where = "(whole repository)"
			}
			kept := "kept yours"
			if c.Kept == gen.LedgerConflictKeptImported {
				kept = "used the file's"
			}
			fmt.Fprintf(a.Out, "Both Macs judged %s (%s): %s. %s\n", where, clean(c.Kind, 40), kept, clean(c.Reason, 200))
		}
		if len(res.UnmatchedRepos) > 0 {
			fmt.Fprintf(a.Out, "Not added to Plumb on this Mac, so skipped: %s\nRun `plumb add <folder>` for each, then import again.\n", clean(strings.Join(res.UnmatchedRepos, ", "), 400))
		}
		return nil
	}
	return c
}
