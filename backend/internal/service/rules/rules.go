// Package rules serves rules.catalog: the packs of checks Plumb has installed, each with every rule, in plain words
// (design/architecture-seams.md 51 and 52). It reads the one registry the findings engine reads
// (derive.FindingRules) and keeps no list of its own, so a rule that is registered is listed and a rule that is not
// is not.
package rules

import (
	"context"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodRulesCatalog, Handler: catalogOp}
		},
	}
}

func catalogOp(_ context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.RulesCatalogParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	return Catalog(call.Runtime.Clock().Now()), nil
}

// packInfo is what a pack says about itself. A pack not listed here is shown under its id with no summary line of
// its own; when packs ship as data they carry these two strings and this table goes away.
type packInfo struct{ title, summary string }

var packs = map[string]packInfo{
	engine.PackCore: {
		title:   "Plumb's own checks",
		summary: "The checks that come with Plumb. They look for broken links, out-of-date or conflicting documents and risky instructions for AI agents.",
	},
}

// Catalog is rules.catalog's answer: every registered finding rule, grouped by pack.
func Catalog(now time.Time) *gen.RulesCatalogResult {
	return Build(derive.FindingRules(), now)
}

// Build groups rules by pack. Plumb's own pack comes first, the others by title; within a pack the rules are
// ordered by category and then by label.
func Build(rules []engine.Rule, now time.Time) *gen.RulesCatalogResult {
	byPack := map[string]*gen.RulePack{}
	var order []string
	for i := range rules {
		r := &rules[i]
		id := r.Pack
		if id == "" {
			id = engine.PackCore
		}
		p := byPack[id]
		if p == nil {
			info, known := packs[id]
			if !known {
				info = packInfo{title: id, summary: "A set of checks added to Plumb."}
			}
			p = &gen.RulePack{ID: id, Title: info.title, Summary: info.summary, Rules: []gen.CatalogRule{}}
			byPack[id] = p
			order = append(order, id)
		}
		p.Rules = append(p.Rules, entry(r))
	}
	out := &gen.RulesCatalogResult{
		Packs: make([]gen.RulePack, 0, len(order)),
		Meta:  gen.ResultMeta{SnapshotID: "rules@" + gen.CatalogueVersion, IndexedAt: now.UTC()},
	}
	for _, id := range order {
		p := byPack[id]
		slices.SortStableFunc(p.Rules, func(a, b gen.CatalogRule) int {
			if c := strings.Compare(string(a.Category), string(b.Category)); c != 0 {
				return c
			}
			if c := strings.Compare(a.Label, b.Label); c != 0 {
				return c
			}
			return strings.Compare(a.RuleID, b.RuleID)
		})
		out.Packs = append(out.Packs, *p)
	}
	slices.SortStableFunc(out.Packs, func(a, b gen.RulePack) int {
		switch {
		case a.ID == b.ID:
			return 0
		case a.ID == engine.PackCore:
			return -1
		case b.ID == engine.PackCore:
			return 1
		}
		return strings.Compare(a.Title, b.Title)
	})
	return out
}

// noDescription is shown for a rule whose pack gave it no words, so the list never has a blank line.
const noDescription = "This check has no description yet."

func entry(r *engine.Rule) gen.CatalogRule {
	label, desc := r.Label, r.Description
	if label == "" {
		label = strings.NewReplacer("_", " ", ".", " ").Replace(r.ID.Name())
	}
	if desc == "" {
		desc = noDescription
	}
	return gen.CatalogRule{
		RuleID: r.ID.Name(), RuleVersion: int64(r.ID.Version()), Label: label, Description: desc,
		Category: gen.FindingCategory(r.Category), DefaultSeverity: gen.Severity(r.DefaultSeverity),
		Basis: gen.Basis(r.Basis), Languages: slices.Clone(r.Languages),
	}
}
