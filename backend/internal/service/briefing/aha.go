package briefing

import (
	"context"
	"fmt"
	"strings"

	eng "plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/factcheck"
	"plumb.app/backend/internal/engines/instrules"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/engines/topics"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	// ahaMaxPages bounds how many pages of findings the chooser reads.
	ahaMaxPages = 20
	// ahaExamples is how many concrete examples the card shows.
	ahaExamples = 3
)

// ahaTemplate is one wording of the first-scan card. Templates are tried in rank order; the first whose rules
// found anything wins, so the card is deterministic and always true. Agent-file templates come first.
type ahaTemplate struct {
	name  string
	rules []engine.RuleID
	// scope is the name Today's filters understand, so [Show me] opens exactly these findings.
	scope string
	// headline and detail take the count of findings.
	headline func(n int) string
	detail   string
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf("%d %s", n, many)
}

var ahaTemplates = []ahaTemplate{
	{
		name: "stale_references", scope: "agent_instructions",
		rules: []engine.RuleID{instrules.RuleDeadReference},
		headline: func(n int) string {
			return fmt.Sprintf("Your agent instruction files reference %s that no longer exist%s.", plural(n, "1 thing", "things"), map[bool]string{true: "s", false: ""}[n == 1])
		},
		detail: "Every AI assistant that reads these files may follow instructions that no longer match the code. Open them to fix or remove each one.",
	},
	{
		name: "instruction_conflicts", scope: "agent_instructions",
		rules: []engine.RuleID{instrules.RuleConflict},
		headline: func(n int) string {
			return fmt.Sprintf("Your agent instruction files contradict each other in %s.", plural(n, "1 place", "places"))
		},
		detail: "An AI assistant has to guess which instruction to follow. Open them to decide which one is right.",
	},
	{
		name: "command_mismatch", scope: "agent_instructions",
		rules: []engine.RuleID{factcheck.RuleCommandMismatch},
		headline: func(n int) string {
			return fmt.Sprintf("Your agent instruction files tell assistants to run %s this project does not use.", plural(n, "1 command", "commands"))
		},
		detail: "Assistants will try these commands and fail. Open them to correct each one.",
	},
	{
		name: "competing_descriptions", scope: "source_of_truth",
		rules: []engine.RuleID{topics.RuleCompeting},
		headline: func(n int) string {
			return fmt.Sprintf("%s describe the same thing and disagree about which one is right.", plural(n, "1 group of documents", "groups of documents"))
		},
		detail: "People and AI assistants cannot tell which to trust. Open them to pick the one that counts.",
	},
	{
		name: "toolchain_mismatch", scope: "setup_conflicts",
		rules: []engine.RuleID{factcheck.RuleToolchainMismatch},
		headline: func(n int) string {
			return fmt.Sprintf("Your setup guides disagree about the tools to install in %s.", plural(n, "1 place", "places"))
		},
		detail: "Someone following the wrong guide will end up with a setup that does not work. Open them to see which to trust.",
	},
	{
		name: "broken_references", scope: "broken_references",
		rules: []engine.RuleID{integrity.RuleMissingReference, integrity.RuleBrokenLink},
		headline: func(n int) string {
			return fmt.Sprintf("Your documents point to %s that no longer exist.", plural(n, "1 file", "files"))
		},
		detail: "Readers who follow these links reach nothing. Open them to fix or remove each one.",
	},
	{
		name: "duplicate_documents", scope: "duplicates",
		rules: []engine.RuleID{dups.RuleExact},
		headline: func(n int) string {
			if n == 1 {
				return "One document is an exact copy of another."
			}
			return fmt.Sprintf("%d pairs of documents are exact copies of each other.", n)
		},
		detail: "When copies drift apart nobody knows which is right. Open them to keep one.",
	},
}

// ahaChooser picks the card from the findings the index already holds. It reads, never derives.
type ahaChooser struct{}

func init() { DefaultChooser = ahaChooser{} }

func (ahaChooser) Choose(ctx context.Context, r kit.Repo, snap *store.Snapshot, _ *eng.Briefing) *gen.RepoBriefingAha {
	fr, ok := kit.As[store.FindingReader](r.Index())
	if !ok {
		return nil
	}
	for i := range ahaTemplates {
		t := &ahaTemplates[i]
		n, examples := ahaCount(ctx, fr, snap, t.rules)
		if n == 0 {
			continue
		}
		return &gen.RepoBriefingAha{
			Template: t.name, Headline: t.headline(n), Detail: t.detail, Examples: examples, FindingScope: t.scope,
		}
	}
	return nil
}

// ahaCount returns how many findings the rules hold and the first few as examples.
func ahaCount(ctx context.Context, fr store.FindingReader, snap *store.Snapshot, rules []engine.RuleID) (int, []string) {
	ids := make([]string, len(rules))
	for i, r := range rules {
		ids[i] = r.String()
	}
	n := 0
	examples := []string{}
	for page, p := (store.Page{Limit: store.MaxLimit}), 0; p < ahaMaxPages; p++ {
		recs, next, err := fr.Findings(ctx, snap.Key, store.FindingFilter{Rules: ids}, page)
		if err != nil {
			break
		}
		for i := range recs {
			n++
			if len(examples) < ahaExamples {
				examples = append(examples, ahaExample(&recs[i]))
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return n, examples
}

// ahaExample is one concrete place, such as "CLAUDE.md:22 src/legacy/auth.ts".
func ahaExample(f *store.FindingRecord) string {
	where := f.Subject.Path
	if where != "" && f.Subject.Line > 0 {
		where = fmt.Sprintf("%s:%d", where, f.Subject.Line)
	}
	what := ""
	for i := range f.Evidence {
		if p := f.Evidence[i].Path; p != "" && p != f.Subject.Path {
			what = p
			break
		}
	}
	if what == "" {
		what = strings.TrimSpace(f.Title)
	}
	return strings.TrimSpace(where + " " + what)
}
