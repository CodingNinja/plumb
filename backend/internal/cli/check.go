package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/protocol/gen"
)

var severityRank = map[gen.Severity]int{
	gen.SeverityInfo: 0, gen.SeverityLow: 1, gen.SeverityMedium: 2, gen.SeverityHigh: 3, gen.SeverityCritical: 4,
}

// failThreshold is the lowest rank that fails the check; never is above every rank.
func failThreshold(s string) (int, error) {
	switch s {
	case "never":
		return 99, nil
	case "critical", "high", "medium", "low":
		return severityRank[gen.Severity(s)], nil
	}
	return 0, usageErr("--fail-on must be critical, high, medium, low or never, not %q", s)
}

// ruleFilter applies +name / -name entries (rule id or category) in order.
func ruleFilter(spec string) func(gen.FindingRow) bool {
	var inc, exc []string
	for _, p := range strings.Split(spec, ",") {
		p = strings.TrimSpace(p)
		switch {
		case strings.HasPrefix(p, "+"):
			inc = append(inc, p[1:])
		case strings.HasPrefix(p, "-"):
			exc = append(exc, p[1:])
		}
	}
	match := func(f gen.FindingRow, names []string) bool {
		for _, n := range names {
			if f.RuleID == n || string(f.Category) == n {
				return true
			}
		}
		return false
	}
	return func(f gen.FindingRow) bool {
		if len(inc) > 0 && !match(f, inc) {
			return false
		}
		return !match(f, exc)
	}
}

func (a *app) checkCmd() *cobra.Command {
	var repo, failOn, rules, format, base, indexDir string
	var headless bool
	c := &cobra.Command{
		Use:   "check",
		Short: "List the open findings in this repository (for CI and git hooks)",
		Long: "Asks the running Plumb for the repository's open findings and exits 1 when any is at or above --fail-on.\n" +
			"Formats: text, json, sarif (code scanning), github (workflow annotations).\n" +
			"--base (only findings that are new since a base commit) and --headless (no app) are not built yet.",
		Args: cobra.NoArgs,
	}
	c.Flags().StringVar(&repo, "repo", "", "a repository folder (default: the working directory)")
	c.Flags().StringVar(&failOn, "fail-on", "high", "fail at this severity or above: critical, high, medium, low or never")
	c.Flags().StringVar(&rules, "rules", "", "limit by rule or category, for example +integrity,-orphan")
	c.Flags().StringVar(&format, "format", "text", "text, json, sarif or github")
	c.Flags().StringVar(&base, "base", "", "only findings new since this commit (not built yet)")
	c.Flags().BoolVar(&headless, "headless", false, "build a temporary index without the app (not built yet)")
	c.Flags().StringVar(&indexDir, "index-dir", "", "where --headless keeps its index (not built yet)")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		if base != "" || headless || indexDir != "" {
			return &ExitError{Code: ExitUnavailable, Msg: "plumb check --base, --headless and --index-dir are not built yet: they need a way to read a repository without the app, and no task builds that yet. Run `plumb check` with the Plumb app open to list what is open now."}
		}
		if a.asJSON {
			format = "json"
		}
		switch format {
		case "text", "json", "sarif", "github":
		default:
			return usageErr("--format must be text, json, sarif or github, not %q", format)
		}
		threshold, err := failThreshold(failOn)
		if err != nil {
			return err
		}
		keep := ruleFilter(rules)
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
		// check reports on the copy it is run in, uncommitted edits included, the way a linter does: an agent or a
		// hook edits, runs check, then commits. A copy Plumb has not read yet gets the default branch's list, and
		// is told so.
		scope, copyNote := checkScope(r, dir)
		all, err := a.openFindings(cmd.Context(), d, scope, keep)
		if err != nil && scope["kind"] != "default" {
			scope = map[string]any{"repo_id": r.RepoID, "kind": "default"}
			copyNote = "Plumb has not read this copy (" + dir + ") yet: these are the findings of the default branch, not of the files here."
			all, err = a.openFindings(cmd.Context(), d, scope, keep)
		}
		if err != nil {
			return err
		}
		// One problem is one row: a disagreement between two documents is reported on each of them (each document's
		// page shows its side), and check lists and counts it once.
		all, mirrors := collapseMirrors(all)
		failing := 0
		for _, f := range all {
			if severityRank[f.Severity] >= threshold {
				failing++
			}
		}
		age := a.indexAge(cmd.Context(), r, dir)
		age.mirrors = mirrors
		age.Scope = fmt.Sprint(scope["kind"])
		if copyNote != "" {
			age.Behind = true
			age.Note = strings.TrimSpace(copyNote + " " + age.Note)
		}
		if err := a.writeFindings(format, r, all, failing, failOn, age); err != nil {
			return err
		}
		if failing > 0 {
			return &ExitError{Code: ExitFindings}
		}
		return nil
	}
	return c
}

// checkScope is the scope of the copy dir is in: the main checkout's working copy, or the linked worktree whose
// folder holds dir (found by its .git entry, so a worktree kept inside the repository folder is not taken for the
// main checkout). A folder with no .git entry above it is the working copy of the registered root.
func checkScope(r *gen.RepoRow, dir string) (scope map[string]any, note string) {
	root := dir
	for {
		if _, err := os.Lstat(filepath.Join(root, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			root = ""
			break
		}
		root = parent
	}
	if root == "" || holds(root, r.LocalRoot) && holds(r.LocalRoot, root) {
		return map[string]any{"repo_id": r.RepoID, "kind": "working_tree"}, ""
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return map[string]any{"repo_id": r.RepoID, "kind": "worktree", "name": root}, ""
}

func (a *app) openFindings(ctx context.Context, d Daemon, scope map[string]any, keep func(gen.FindingRow) bool) ([]gen.FindingRow, error) {
	var out []gen.FindingRow
	cursor := ""
	for page := 0; page < 100; page++ {
		params := map[string]any{
			"scope":  scope,
			"states": []string{"suspected", "confirmed"},
			"limit":  200,
		}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var res gen.FindingsListResult
		if err := a.call(ctx, d, "findings.list", params, &res); err != nil {
			return nil, err
		}
		for _, f := range res.Findings {
			if keep(f) {
				out = append(out, f)
			}
		}
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	return out, nil
}

// rowPlace is the file and line a finding row names: its subject document, or, for a finding whose subject is not a
// document (a decision watch is about a decision, the words are in some other file), the first place its evidence
// points at. Every row says where it was found.
func rowPlace(f gen.FindingRow) (path string, line int64) {
	if f.Subject != nil && f.Subject.Path != "" {
		return clean(f.Subject.Path, 200), f.Line
	}
	for _, e := range f.StrongestEvidence.Evidence {
		if e.Path != "" {
			return clean(e.Path, 200), e.LineStart
		}
	}
	return "", 0
}

// indexAge is what check says about how current its answer is: when Plumb last read the repository, whether it is
// still reading, and whether the repository has a commit newer than that read. A list of findings with no age reads
// as "now", and a build must not fail (or pass) on files that changed since Plumb looked.
type indexAge struct {
	State    gen.RepoState `json:"state"`
	LastRead time.Time     `json:"last_read,omitzero"`
	// Behind is true when the checked-out commit is newer than the last read, or Plumb is still reading.
	Behind bool   `json:"behind"`
	Note   string `json:"note,omitzero"`
	// Scope says which copy the findings are about: working_tree (the main checkout, uncommitted edits included),
	// worktree (a linked worktree) or default (the default branch, when the copy has not been read).
	Scope string `json:"scope,omitzero"`
	// mirrors maps a listed finding to the ids of the findings that say the same thing from another document.
	mirrors map[string][]string
}

// places is the set of places a finding is about: its own subject line and every location of its evidence, sorted.
func places(f *gen.FindingRow) []string {
	var out []string
	add := func(p string, line int64) {
		if p != "" {
			out = append(out, fmt.Sprintf("%s:%d", p, line))
		}
	}
	if f.Subject != nil {
		add(f.Subject.Path, f.Line)
	}
	for _, e := range f.StrongestEvidence.Evidence {
		add(e.Path, e.LineStart)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// collapseMirrors drops a finding that says what an earlier one of the same rule says, seen from the other document:
// both are about the same set of places, in at least two files. The first stays, its title names the other files,
// and mirrors records what was dropped (kept finding id -> dropped ids).
func collapseMirrors(all []gen.FindingRow) ([]gen.FindingRow, map[string][]string) {
	mirrors := map[string][]string{}
	first := map[string]int{}
	out := make([]gen.FindingRow, 0, len(all))
	for i := range all {
		f := all[i]
		ps := places(&f)
		files := map[string]bool{}
		for _, p := range ps {
			files[p[:strings.LastIndexByte(p, ':')]] = true
		}
		if len(files) < 2 || f.Subject == nil {
			out = append(out, f)
			continue
		}
		key := f.RuleID + "\x00" + strings.Join(ps, "\x00")
		if j, ok := first[key]; ok {
			kept := &out[j]
			mirrors[kept.FindingID] = append(mirrors[kept.FindingID], f.FindingID)
			if note := " (also reported on " + f.Subject.Path + ")"; !strings.Contains(kept.Title, note) {
				kept.Title += note
			}
			continue
		}
		first[key] = len(out)
		out = append(out, f)
	}
	return out, mirrors
}

func (a *app) indexAge(ctx context.Context, r *gen.RepoRow, dir string) indexAge {
	age := indexAge{State: r.State, LastRead: r.LastIndexedAt}
	var notes []string
	switch r.State {
	case gen.RepoStateReady:
	case gen.RepoStateIndexing:
		age.Behind = true
		notes = append(notes, "Plumb is still reading this repository, so this list may be incomplete or out of date.")
	default:
		age.Behind = true
		state := stateWords[r.State]
		if state == "" {
			state = string(r.State)
		}
		notes = append(notes, "Plumb's reading of this repository is not current ("+state+"), so this list may be out of date.")
	}
	if !r.LastIndexedAt.IsZero() {
		// The newest commit of the copy check runs in, against the last read. git not being there is not an error.
		gctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		out, err := exec.CommandContext(gctx, "git", "-C", dir, "log", "-1", "--format=%ct").Output() //nolint:gosec // G204: fixed arguments; dir is the caller's own folder
		cancel()
		if secs, perr := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil && perr == nil {
			if head := time.Unix(secs, 0); head.After(r.LastIndexedAt) {
				age.Behind = true
				notes = append(notes, fmt.Sprintf("This repository has a commit from %s, after Plumb last read it (%s): findings may be about files that have since changed.",
					head.Local().Format("15:04 on 2 Jan"), r.LastIndexedAt.Local().Format("15:04 on 2 Jan")))
			}
		}
	}
	age.Note = strings.Join(notes, " ")
	return age
}

func (a *app) writeFindings(format string, r *gen.RepoRow, all []gen.FindingRow, failing int, failOn string, age indexAge) error {
	if age.Note != "" && format != "json" {
		fmt.Fprintln(a.Err, "plumb check: "+age.Note)
	}
	switch format {
	case "json":
		return a.printJSON(map[string]any{"repo": r.Name, "findings": all, "failing": failing, "fail_on": failOn, "index": age, "also_reported_as": age.mirrors})
	case "github":
		for _, f := range all {
			lvl := "warning"
			if severityRank[f.Severity] >= severityRank[gen.SeverityHigh] {
				lvl = "error"
			}
			props := ""
			if p, line := rowPlace(f); p != "" {
				props = " file=" + escProp(p)
				if line > 0 {
					props += fmt.Sprintf(",line=%d", line)
				}
			}
			fmt.Fprintf(a.Out, "::%s%s::%s\n", lvl, props, escData(clean(f.Title, 300)))
		}
		return nil
	case "sarif":
		return a.writeSARIF(all)
	}
	if len(all) == 0 {
		fmt.Fprintln(a.Out, "No open findings.")
		return nil
	}
	for _, f := range all {
		loc, line := rowPlace(f)
		if loc != "" && line > 0 {
			loc += fmt.Sprintf(":%d", line)
		}
		fmt.Fprintf(a.Out, "%-8s %s  %s\n", f.Severity, loc, clean(f.Title, 200))
	}
	fmt.Fprintf(a.Out, "\n%d open finding(s); %d at %s or above.\n", len(all), failing, failOn)
	if !age.LastRead.IsZero() {
		fmt.Fprintf(a.Out, "As Plumb last read the repository, %s.\n", age.LastRead.Local().Format("15:04 on 2 Jan 2006"))
	}
	return nil
}

func escData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escProp(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}

func (a *app) writeSARIF(all []gen.FindingRow) error {
	level := func(s gen.Severity) string {
		switch {
		case severityRank[s] >= severityRank[gen.SeverityHigh]:
			return "error"
		case severityRank[s] >= severityRank[gen.SeverityMedium]:
			return "warning"
		}
		return "note"
	}
	seen := map[string]bool{}
	var rules, results []any
	for _, f := range all {
		if !seen[f.RuleID] {
			seen[f.RuleID] = true
			rules = append(rules, map[string]any{"id": f.RuleID, "shortDescription": map[string]string{"text": string(f.Category)}})
		}
		res := map[string]any{"ruleId": f.RuleID, "level": level(f.Severity), "message": map[string]string{"text": clean(f.Title, 300)}}
		if p, line := rowPlace(f); p != "" {
			phys := map[string]any{"artifactLocation": map[string]string{"uri": p}}
			if line > 0 {
				phys["region"] = map[string]int64{"startLine": line}
			}
			res["locations"] = []any{map[string]any{"physicalLocation": phys}}
		}
		results = append(results, res)
	}
	doc := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json", "version": "2.1.0",
		"runs": []any{map[string]any{
			"tool":    map[string]any{"driver": map[string]any{"name": "Plumb", "version": a.Version, "rules": rules}},
			"results": results,
		}},
	}
	enc := json.NewEncoder(a.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}
