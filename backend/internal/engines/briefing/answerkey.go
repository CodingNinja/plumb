package briefing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"plumb.app/backend/internal/engines/judged"
)

// The answer key (Evals/finding-key) says, per rule, how many of the findings it produced were real. This file
// reads it, measures precision and recall, and says which rules must go judge-only. It only warns: nothing here
// fails a build over a number (timing and quality drift are reported, not enforced).

type keyFinding struct {
	Key    string `json:"key"`
	RuleID string `json:"rule_id"`
	Path   string `json:"path"`
}

type keyLabel struct {
	Label string `json:"label"`
}

// Found is one problem a plain "model reviews the repo" pass found (Evals/finding-key/<repo>.review.json).
type Found struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
	// Kind is a short plain name for the kind of problem ("missing file"); it names the candidate rule.
	Kind string `json:"kind"`
}

// KeyReport is the result of one answer-key run.
type KeyReport struct {
	Precision map[string]judged.Precision
	// JudgeOnly lists the rules under 90% precision (or not measured enough): they reach users only through a verdict.
	JudgeOnly []string
	// Recall is how many of the model's problems Plumb also raised; Missed are the rest.
	Found, Matched int
	Missed         []Found
	// CandidateRules is a plain line per missed problem kind: a rule Plumb could gain.
	CandidateRules []string
	// Warnings are drops against the baseline and anything else worth a glance; they never fail anything.
	Warnings []string
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// RunKey measures the answer key. findingsPath and labelsPath are the files `finding_key.py export` and the labels
// wrote; reviewPath (optional, "" to skip) is the model-review pass; baseline (optional) is the previous precision
// by rule, used to warn on a drop.
func RunKey(findingsPath, labelsPath, reviewPath string, baseline map[string]judged.Precision) (*KeyReport, error) {
	var fs struct {
		Findings []keyFinding `json:"findings"`
	}
	var ls struct {
		Labels map[string]keyLabel `json:"labels"`
	}
	if err := readJSON(findingsPath, &fs); err != nil {
		return nil, err
	}
	if err := readJSON(labelsPath, &ls); err != nil {
		return nil, err
	}
	r := &KeyReport{Precision: map[string]judged.Precision{}}
	paths := map[string]bool{}
	for _, f := range fs.Findings {
		l, ok := ls.Labels[f.Key]
		if !ok {
			continue
		}
		name := judged.RuleName(f.RuleID)
		p := r.Precision[name]
		p.Total++
		if l.Label == "real" {
			p.Real++
			paths[f.Path] = true
		}
		r.Precision[name] = p
	}
	for name, p := range r.Precision {
		if !p.Trusted() {
			r.JudgeOnly = append(r.JudgeOnly, name)
		}
		if b, ok := baseline[name]; ok && b.Total > 0 && p.Total > 0 &&
			float64(p.Real)/float64(p.Total) < float64(b.Real)/float64(b.Total) {
			r.Warnings = append(r.Warnings, fmt.Sprintf("precision of %s fell from %d of %d to %d of %d",
				name, b.Real, b.Total, p.Real, p.Total))
		}
	}
	sort.Strings(r.JudgeOnly)
	sort.Strings(r.Warnings)
	if reviewPath != "" {
		var rv struct {
			Found []Found `json:"found"`
		}
		if err := readJSON(reviewPath, &rv); err != nil {
			return nil, err
		}
		kinds := map[string]bool{}
		for _, f := range rv.Found {
			r.Found++
			if paths[f.Path] {
				r.Matched++
				continue
			}
			r.Missed = append(r.Missed, f)
			if !kinds[f.Kind] {
				kinds[f.Kind] = true
				r.CandidateRules = append(r.CandidateRules,
					fmt.Sprintf("Candidate rule: %s (the model found this in %s; Plumb did not raise it)", f.Kind, f.Path))
			}
		}
	}
	return r, nil
}

// Text is the plain report.
func (r *KeyReport) Text() string {
	var b strings.Builder
	names := make([]string, 0, len(r.Precision))
	for n := range r.Precision {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := r.Precision[n]
		fmt.Fprintf(&b, "precision %-40s %d of %d real\n", n, p.Real, p.Total)
	}
	fmt.Fprintf(&b, "judge-only (under 90%% precision): %s\n", strings.Join(r.JudgeOnly, ", "))
	fmt.Fprintf(&b, "recall: Plumb raised %d of the %d problems the model found\n", r.Matched, r.Found)
	for _, c := range r.CandidateRules {
		b.WriteString(c + "\n")
	}
	for _, w := range r.Warnings {
		b.WriteString("WARN " + w + "\n")
	}
	return b.String()
}

// Apply makes the measured precision the answer key the judge stage uses: every rule under 90% (or measured on too
// few findings) becomes judge-only, so it reaches users only through a verdict.
func (r *KeyReport) Apply() { judged.UseAnswerKey(r.Precision) }

// ReviewCommand runs the plain model-review pass: sh -c cmd with the repository as the working directory. The
// command reads the repository and prints {"found":[{path,kind,problem}]} on stdout, with no Plumb output as input.
// The result is written to reviewPath so RunKey can compare against it.
func ReviewCommand(ctx context.Context, repoDir, cmd, reviewPath string) error {
	c := exec.CommandContext(ctx, "sh", "-c", cmd)
	c.Dir = repoDir
	out, err := c.Output()
	if err != nil {
		return fmt.Errorf("review pass: %w", err)
	}
	var rv struct {
		Found []Found `json:"found"`
	}
	if err := json.Unmarshal(out, &rv); err != nil {
		return fmt.Errorf("review pass printed something that is not the found list: %w", err)
	}
	return os.WriteFile(reviewPath, out, 0o644)
}
