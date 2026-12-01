package engine

import (
	"errors"
	"fmt"
	"slices"
)

// ErrRule reports an invalid rule catalogue entry or a duplicate rule.
var ErrRule = errors.New("engine: invalid rule")

// ValidateRules checks a rule catalogue: every rule has a non-zero id whose category part is its Category (a
// finding rule always has one), a valid pack, default severity and basis, a non-empty language list or nil, and
// well-formed title and fix-prompt templates (both required); no rule name appears twice, at any version or in
// any pack. Every problem is reported, joined in catalogue order.
func ValidateRules(rules []Rule) error {
	var errs []error
	seen := map[string]string{} // rule name -> pack
	for k := range rules {
		r := &rules[k]
		bad := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("%w: %s: %s", ErrRule, r.ID, fmt.Sprintf(format, args...)))
		}
		if r.ID.IsZero() {
			bad("zero rule id")
			continue
		}
		if pack, dup := seen[r.ID.Name()]; dup {
			bad("rule %s is registered twice (packs %q and %q)", r.ID.Name(), pack, r.Pack)
		}
		seen[r.ID.Name()] = r.Pack
		if !ValidPack(r.Pack) {
			bad("pack %q is not a lower-case identifier", r.Pack)
		}
		if !r.Category.Valid() || string(r.Category) != r.ID.Category() {
			bad("category %q: want the id's category part, one of the 14 categories", r.Category)
		}
		if !r.DefaultSeverity.Valid() {
			bad("default severity %q", r.DefaultSeverity)
		}
		if !r.Basis.Valid() {
			bad("basis %q", r.Basis)
		}
		if r.Languages != nil {
			if len(r.Languages) == 0 {
				bad("empty language list (nil means every language)")
			}
			for i, l := range r.Languages {
				if l == "" || slices.Contains(r.Languages[:i], l) {
					bad("language %q is empty or repeated", l)
				}
			}
		}
		for _, t := range []struct{ what, tpl string }{
			{"title template", r.TitleTemplate}, {"fix prompt template", r.FixPromptTemplate},
		} {
			if t.tpl == "" {
				bad("empty %s", t.what)
			} else if err := CheckTemplate(t.tpl); err != nil {
				bad("%s: %v", t.what, err)
			}
		}
		if r.SummaryTemplate != "" {
			if err := CheckTemplate(r.SummaryTemplate); err != nil {
				bad("summary template: %v", err)
			} else if r.SummaryTemplate == r.TitleTemplate {
				bad("summary template repeats the title template (the body says where and why, the title only what)")
			}
		}
	}
	return errors.Join(errs...)
}

// RuleSet is a validated rule catalogue, looked up by rule id.
type RuleSet struct {
	rules map[RuleID]Rule
}

// NewRuleSet validates rules (ValidateRules) and indexes them. It copies each rule's language list.
func NewRuleSet(rules []Rule) (*RuleSet, error) {
	if err := ValidateRules(rules); err != nil {
		return nil, err
	}
	rs := &RuleSet{rules: make(map[RuleID]Rule, len(rules))}
	for k := range rules {
		r := rules[k]
		r.Languages = slices.Clone(r.Languages)
		rs.rules[r.ID] = r
	}
	return rs, nil
}

// Lookup returns the rule with exactly id (name and version). A nil set holds no rule.
func (rs *RuleSet) Lookup(id RuleID) (Rule, bool) {
	if rs == nil {
		return Rule{}, false
	}
	r, ok := rs.rules[id]
	if ok {
		r.Languages = slices.Clone(r.Languages)
	}
	return r, ok
}

// Rules returns the catalogue sorted by rule id.
func (rs *RuleSet) Rules() []Rule {
	if rs == nil {
		return nil
	}
	out := make([]Rule, 0, len(rs.rules))
	for id := range rs.rules {
		r := rs.rules[id]
		r.Languages = slices.Clone(r.Languages)
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Rule) int { return a.ID.Compare(b.ID) })
	return out
}
