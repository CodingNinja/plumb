// Package adr is the "adr" adapter (APP_DESIGN §10.4, §10.10): it recognises
// Architecture Decision Records (Nygard and MADR layouts), reads them as
// Markdown through the markdown adapter and adds the decision entity: title,
// status, date, context, decision, consequences, the considered options with
// their outcomes and the SUPERSEDES edges. Decisions in
// decisions/m3a-18-adr-adapter.md.
package adr

import (
	"context"
	"regexp"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// Version is bumped whenever the Output for some Input can change: a change
// to this package or to an embedded extractor (the markdown adapter).
const Version = 3

// Match scores: a path in an ADR directory outbids a file whose name and
// leading headings say ADR, which outbids a file directly in a root-level
// decisions/ folder; all three outbid the markdown adapter (10).
const (
	DirScore  = 30
	NameScore = 25
	RootScore = 20
)

// Rule ids.
const (
	RuleDecision   = "adr.decision@1"
	RuleSupersedes = "adr.supersedes@1"
	keyPrefix      = "adr:"
)

// Adapter is the ADR adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.ADR.
func (Adapter) ID() contract.ID { return contract.ADR }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Embedded lists the extractors folded into this adapter's version.
func (Adapter) Embedded() []contract.Ref {
	return []contract.Ref{{Name: string(contract.Markdown), Version: markdown.Version}}
}

// adrDirs are the directories, at any depth, whose Markdown files are ADRs.
var adrDirs = []string{"/docs/adr/", "/docs/decisions/", "/architecture/decisions/", "/adr/"}

var (
	nameADR = regexp.MustCompile(`(?i)^(?:adr[-_]?\d+|\d{4}-)`)
	// headADR is a leading heading that says ADR: "# ADR-0001: …", "# 1. …"
	// (Nygard), or a "## Status" heading or "Status:" line.
	headADR = regexp.MustCompile(`(?im)^(?:#\s+(?:ADR[-\s_]*\d+|\d+\.\s)|#{2}\s+Status\s*$|\s*\**status\**\s*:)`)
)

// Match claims Markdown files in an ADR directory, files named like an ADR
// whose sniff has an ADR heading, and Markdown files directly in a root-level
// decisions/ folder (not its subfolders, such as decisions/verify/).
func (Adapter) Match(path core.RepoPath, sniff contract.Sniff) (int, bool) {
	p := path.String()
	switch strings.ToLower(path.Ext()) {
	case ".md", ".markdown":
	default:
		return 0, false
	}
	slashed := "/" + strings.ToLower(p)
	for _, d := range adrDirs {
		if strings.Contains(slashed, d) {
			return DirScore, true
		}
	}
	if nameADR.MatchString(path.Base()) && headADR.Match(sniff) {
		return NameScore, true
	}
	if rest, ok := strings.CutPrefix(strings.ToLower(p), "decisions/"); ok && !strings.Contains(rest, "/") {
		return RootScore, true
	}
	return 0, false
}

// Extract reads one ADR: the markdown Output plus its decision and edges. A
// README, index or template, or a file with neither a number nor a decision's
// shape (a Decision, Context or Status), gets the markdown Output only.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	out, err := markdown.Adapter{}.Extract(ctx, in)
	if err != nil {
		return contract.Output{}, err
	}
	if out.Content.ParseStatus == doc.ParseSourceOnly {
		return out, nil
	}
	rec, ok := decisionOf(&in, &out)
	if !ok {
		return out, nil
	}
	out.Decisions = append(out.Decisions, rec.DecisionRecord)
	self := contract.NodeRef{Kind: contract.NodeDecision, ID: rec.Key}
	for _, old := range rec.supersedes {
		out.Edges = append(out.Edges, supersedes(self, contract.NodeRef{Kind: contract.NodeDecision, ID: old}))
	}
	if rec.SupersededByKey != "" {
		out.Edges = append(out.Edges, supersedes(contract.NodeRef{Kind: contract.NodeDecision, ID: rec.SupersededByKey}, self))
	}
	return out, nil
}

// supersedes is the edge newer SUPERSEDES older.
func supersedes(newer, older contract.NodeRef) contract.Edge {
	return contract.Edge{
		Src: newer, Type: contract.EdgeSupersedes, Dst: older,
		Tier: contract.TierStructural, Confidence: 1, RuleID: RuleSupersedes,
	}
}
