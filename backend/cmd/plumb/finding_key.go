package main

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/engines/briefing"
)

// findingKeyCmd runs the answer key: precision per rule, which rules are judge-only, recall against a plain model
// review, and the candidate rules that review suggests. It loads the last saved run as the baseline (a drop in
// precision warns) and saves this run as the new measured key, which plumbd is built with. It only warns; it never
// fails over a number. The land gate runs it with --no-save on every change.
func findingKeyCmd() *cobra.Command {
	var dir, repoName, repoDir, reviewWith, keyPath string
	var noSave bool
	cmd := &cobra.Command{
		Use:   "finding-key",
		Short: "Measure the finding answer key and list the rules that must be checked by a model first",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			p := func(suffix string) string { return filepath.Join(dir, repoName+suffix) }
			review := p(".review.json")
			if reviewWith != "" {
				if err := briefing.ReviewCommand(cmd.Context(), repoDir, reviewWith, review); err != nil {
					return err
				}
			}
			baseline, err := briefing.LoadKey(keyPath)
			if err != nil {
				fmt.Fprintf(out, "WARN the saved key %s could not be read, so there is nothing to compare with: %v\n", keyPath, err)
			}
			rep, err := briefing.RunKey(p(".findings.json"), p(".labels.json"), review, baseline)
			if err != nil {
				return err
			}
			rep.Apply()
			if _, err := fmt.Fprint(out, rep.Text()); err != nil {
				return err
			}
			switch {
			case noSave && !briefing.SameKey(baseline, rep.Precision):
				fmt.Fprintf(out, "WARN %s is out of date: run plumb finding-key to save this run, so plumbd judges with it\n", keyPath)
			case !noSave:
				if err := briefing.SaveKey(keyPath, repoName, rep.Precision); err != nil {
					return err
				}
				fmt.Fprintf(out, "saved this run to %s: the next run compares with it, and plumbd is built with it\n", keyPath)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "../Evals/finding-key", "folder with <repo>.findings.json and <repo>.labels.json")
	cmd.Flags().StringVar(&repoName, "repo", "fish-mfd", "name of the repository the key was made on")
	cmd.Flags().StringVar(&repoDir, "repo-dir", ".", "the repository the model review reads")
	cmd.Flags().StringVar(&reviewWith, "review-with", "", "shell command that makes a plain model read the repository and print {\"found\":[...]}; empty uses the saved review")
	cmd.Flags().StringVar(&keyPath, "key", briefing.KeyFile, "the saved measured key: read as the baseline, then replaced by this run")
	cmd.Flags().BoolVar(&noSave, "no-save", false, "compare with the saved key and warn, but do not replace it (the land gate uses this)")
	return cmd
}
