// Package agentinstr is the "agent-instructions" adapter (APP_DESIGN §4.5.10,
// §10.4, §10.8): it recognises the instruction files of the agent tools
// listed in AgentConventions.json (embedded data, every entry flagged
// verify), reads them as Markdown through the markdown adapter and adds the
// records only these files carry: directives with their scope and agents,
// INSTRUCTS edges, Claude's @import links, the Cursor .mdc front matter
// scope and the per-tool stack as facts. The stack engine is M5; resolving
// imports against the tree is M3b. Decisions in decisions/m3a-17-*.md.
package agentinstr

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/directives"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
)

// Version is bumped whenever the Output for some Input can change: a change
// to AgentConventions.json, to this package or to an embedded extractor
// (the markdown adapter, the directive rules).
const Version = 2

// MatchScore outbids the markdown adapter (markdown.MatchScore) on the paths
// of AgentConventions.json.
const MatchScore = 20

// Rule ids and weights.
const (
	RuleDiscovery   = "instructions.discovery@1"
	RuleScope       = "instructions.scope@1"
	IntentAgent     = "agent_instructions"
	intentWeight    = 6
	FactAgent       = "instructions.agent"
	FactLayer       = "instructions.layer:"
	FactRole        = "instructions.role:"
	FactStack       = "instructions.stack:"
	FactScope       = "instructions.scope"
	instructsWeight = 1.0
)

// Adapter is the agent-instructions adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.AgentInstructions.
func (Adapter) ID() contract.ID { return contract.AgentInstructions }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Embedded lists the extractors folded into this adapter's version.
func (Adapter) Embedded() []contract.Ref {
	d, _ := contract.ParseRef(directives.RuleID)
	return []contract.Ref{{Name: string(contract.Markdown), Version: markdown.Version}, d}
}

// Match claims the paths that AgentConventions.json lists, with MatchScore.
// User-global files are outside the repository and never match.
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	c, err := Load()
	if err != nil {
		return 0, false
	}
	if len(c.Discover(path)) == 0 {
		return 0, false
	}
	return MatchScore, true
}

// Extract reads one instruction file.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	conv, err := Load()
	if err != nil {
		return contract.Output{}, err
	}
	out, err := markdown.Adapter{}.Extract(ctx, in)
	if err != nil {
		return contract.Output{}, err
	}
	matches := conv.Discover(in.Path)
	if len(matches) == 0 {
		return out, nil
	}
	first := matches[0]
	scope := scopeGlob(first.Entry, in.Path, newFrontmatterView(out.Content.Frontmatter, in.Bytes))
	agents := make([]string, len(matches))
	for i, m := range matches {
		agents[i] = m.Tool.ID
	}
	slices.Sort(agents)

	// A source-only or LFS-pointer content has no parse to read.
	if out.Content.ParseStatus != doc.ParseSourceOnly {
		res, err := parse.Parse(ctx, in.Bytes, parse.Options{Path: in.Path.String()})
		if err != nil {
			return contract.Output{}, err
		}
		ds := directives.Extract(res.Doc.TextBlocks)
		for i := range ds {
			ds[i].ScopeGlob, ds[i].Agents = scope, agents
		}
		out.Directives = append(out.Directives, ds...)
		if anyImports(matches) {
			out.Links = append(out.Links, importRecords(in.Bytes, out.Sections)...)
			slices.SortStableFunc(out.Links, func(a, b contract.LinkRecord) int {
				return cmp.Compare(a.Range.StartByte, b.Range.StartByte)
			})
		}
	}

	if scope != "" {
		for g := range strings.SplitSeq(scope, ",") {
			out.Edges = append(out.Edges, contract.Edge{
				Src:  contract.NodeRef{Kind: contract.NodeDoc, ID: contract.SelfID},
				Type: contract.EdgeInstructs,
				Dst:  contract.NodeRef{Kind: contract.NodeFile, ID: g},
				Tier: contract.TierStructural, Confidence: instructsWeight, RuleID: RuleScope,
			})
		}
		out.Facts = append(out.Facts, contract.Fact{Key: FactScope, Value: scope, RuleID: RuleDiscovery})
	}
	for i := range matches {
		m := &matches[i]
		id := m.Tool.ID
		out.Facts = append(out.Facts,
			contract.Fact{Key: FactAgent, Value: id, RuleID: RuleDiscovery},
			contract.Fact{Key: FactLayer + id, Value: m.Layer(in.Path), RuleID: RuleDiscovery},
			contract.Fact{Key: FactRole + id, Value: m.Entry.Role, RuleID: RuleDiscovery},
			contract.Fact{Key: FactStack + id, Value: strings.Join(m.Tool.Stack, ">"), RuleID: RuleDiscovery},
		)
	}
	out.IntentHints = append(out.IntentHints, contract.IntentHint{Intent: IntentAgent, Weight: intentWeight, RuleID: RuleDiscovery})
	if len(out.Directives) > 0 {
		d, _ := contract.ParseRef(directives.RuleID)
		out.Extractors = append(out.Extractors, d)
		slices.SortFunc(out.Extractors, contract.Ref.Compare)
		out.Extractors = slices.CompactFunc(out.Extractors, func(a, b contract.Ref) bool { return a.Compare(b) == 0 })
	}
	return out, nil
}

func anyImports(ms []Match) bool {
	return slices.ContainsFunc(ms, func(m Match) bool { return m.Entry.Imports })
}
