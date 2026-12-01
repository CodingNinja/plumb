package engine

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The errors Validate wraps. Each message names the engines and columns involved.
var (
	// ErrSpec reports a malformed spec: a bad name, version, pack, layer, column or rule id, or a duplicate entry.
	ErrSpec = errors.New("engine: invalid spec")
	// ErrDuplicateEngine reports two specs with one name (names are unique across packs).
	ErrDuplicateEngine = errors.New("engine: duplicate engine name")
	// ErrDuplicateRule reports a rule id declared by two specs (one engine per rule id).
	ErrDuplicateRule = errors.New("engine: rule declared by two engines")
	// ErrTwoWriters reports a column written by two engines, or an input column an engine writes.
	ErrTwoWriters = errors.New("engine: column has two writers")
	// ErrUnwritten reports a read of a column that no engine writes and that is not an input.
	ErrUnwritten = errors.New("engine: column read but never written")
	// ErrLayer reports an L1 engine depending on L2 (an L2 column, a column an L2 engine writes, the ledger or
	// finding candidates), a write to the ledger, or a candidates column owned by another engine.
	ErrLayer = errors.New("engine: layer violation")
	// ErrCycle reports a dependency cycle; the message prints it.
	ErrCycle = errors.New("engine: dependency cycle")
)

// Validate checks the engine DAG (§8.6, §15.3 #15) and returns the specs in run order: every L1 engine, then every
// L2 engine (L1 then L2, §8.6 S6), each layer in topological order with ties broken by Spec.Name, so the order is a
// function of the set of specs and never of the slice order. inputs are the columns filled before derivation
// (InputColumns in production).
//
// It refuses, naming the engines and columns: a malformed spec; two specs with one name, or declaring one rule; a
// column with two writers, or an input column an engine writes (the shared evidence and relationships tables are
// owned per rule id and layer instead: their writers must declare rules); a read of a column that no engine writes
// and that is not an input; an L1 engine that reads an L2 column, a column an L2 engine writes, the ledger or a
// candidates column, or that writes an L2 or candidates column; a write to the ledger; a candidates column written
// by an engine that does not declare its rule; and a dependency cycle (printed). Every problem is reported, joined
// in a deterministic order; the order is nil when there is any.
func Validate(specs []Spec, inputs ColumnSet) ([]Spec, error) {
	sorted := slices.Clone(specs)
	slices.SortStableFunc(sorted, func(a, b Spec) int { return strings.Compare(a.Name, b.Name) })

	var errs []error
	fail := func(err error) { errs = append(errs, err) }

	// Names, rules and the shape of each spec.
	byName := map[string]int{}
	ruleOwner := map[RuleID]string{}
	for i := range sorted {
		s := &sorted[i]
		for _, err := range checkSpec(s) {
			fail(err)
		}
		if _, dup := byName[s.Name]; dup {
			fail(fmt.Errorf("%w: %q is declared twice (packs %q and %q)", ErrDuplicateEngine, s.Name,
				sorted[byName[s.Name]].Pack, s.Pack))
			continue
		}
		byName[s.Name] = i
		for _, r := range s.Rules {
			if owner, dup := ruleOwner[r]; dup {
				fail(fmt.Errorf("%w: %s is declared by %s and %s", ErrDuplicateRule, r, owner, s.Name))
				continue
			}
			ruleOwner[r] = s.Name
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	// Writers of each column.
	writers := map[Column][]int{}
	for i := range sorted {
		for _, c := range sorted[i].Writes {
			writers[c] = append(writers[c], i)
		}
	}
	for _, c := range sortedKeys(writers) {
		ws := writers[c]
		switch {
		case c.Table() == LedgerTable:
			fail(fmt.Errorf("%w: %s writes %s: derivation never writes the ledger", ErrLayer, names(sorted, ws), c))
		case c.Shared():
			for _, i := range ws {
				if len(sorted[i].Rules) == 0 {
					fail(fmt.Errorf("%w: %s writes the shared column %s but declares no rule to own its rows",
						ErrSpec, sorted[i].Name, c))
				}
			}
		case inputs.Has(c):
			fail(fmt.Errorf("%w: %s is an input filled before derivation and is written by %s", ErrTwoWriters, c,
				names(sorted, ws)))
		case len(ws) > 1:
			fail(fmt.Errorf("%w: %s is written by %s", ErrTwoWriters, c, names(sorted, ws)))
		}
		if c.Table() == CandidatesTable {
			rule, _ := ParseRuleID(c.Name()) // Column.Valid checked it
			for _, i := range ws {
				if !slices.Contains(sorted[i].Rules, rule) {
					fail(fmt.Errorf("%w: %s writes %s but does not declare rule %s", ErrLayer, sorted[i].Name, c,
						rule))
				}
			}
		}
	}

	// Layers.
	for k := range sorted {
		s := &sorted[k]
		if s.Layer == L2 {
			// An L2 engine writes L2 columns, candidates and its own rows of the shared tables, never an L1 column:
			// L1 must not change when the ledger is deleted (§10.0, never-break rule 1).
			for _, c := range s.Writes {
				if !IsL2(c) && !c.Shared() && c.Table() != CandidatesTable && c.Table() != LedgerTable &&
					!inputs.Has(c) {
					fail(fmt.Errorf("%w: L2 engine %s writes %s, an L1 column: L1 must not depend on the ledger",
						ErrLayer, s.Name, c))
				}
			}
			continue
		}
		if s.Layer != L1 {
			continue
		}
		for _, r := range s.SharedReads {
			if w, ok := byName[ruleOwner[r]]; ok && sorted[w].Layer == L2 {
				fail(fmt.Errorf("%w: L1 engine %s reads rule %s, which the L2 engine %s owns", ErrLayer, s.Name, r,
					sorted[w].Name))
			}
		}
		for _, c := range s.Writes {
			if IsL2(c) || c.Table() == CandidatesTable {
				fail(fmt.Errorf("%w: L1 engine %s writes %s, an L2 column (findings are L2)", ErrLayer, s.Name, c))
			}
		}
		for _, c := range s.Reads {
			switch {
			case c.Table() == LedgerTable:
				fail(fmt.Errorf("%w: L1 engine %s reads %s: L1 never sees the ledger", ErrLayer, s.Name, c))
			case c.Table() == CandidatesTable:
				fail(fmt.Errorf("%w: L1 engine %s reads %s: only the L2 findings engine reads candidates", ErrLayer,
					s.Name, c))
			case IsL2(c):
				fail(fmt.Errorf("%w: L1 engine %s reads the L2 column %s", ErrLayer, s.Name, c))
			case c.Shared():
				// Checked per rule above: the L1 rows of a shared table are L1 whoever else writes L2 rows.
			default:
				for _, w := range writers[c] {
					if sorted[w].Layer == L2 {
						fail(fmt.Errorf("%w: L1 engine %s reads %s, which the L2 engine %s writes", ErrLayer,
							s.Name, c, sorted[w].Name))
					}
				}
			}
		}
	}

	// Dependencies: a reader depends on every writer of each plain column it reads, and on the owners of the rules
	// it names in SharedReads for the shared columns.
	deps := make([]map[int][]Column, len(sorted)) // deps[r][w] = columns r reads from w
	for r := range sorted {
		s := &sorted[r]
		deps[r] = map[int][]Column{}
		for _, c := range s.Reads {
			if c.Shared() {
				for _, rule := range s.SharedReads {
					w, owned := byName[ruleOwner[rule]]
					if owned && !slices.Contains(sorted[w].Writes, c) {
						owned = false
					}
					switch {
					case owned && w != r:
						deps[r][w] = append(deps[r][w], c)
					case !owned && !inputs.Has(c):
						fail(fmt.Errorf("%w: %s reads %s rows of rule %s, which no engine writes and which is not an input",
							ErrUnwritten, s.Name, c, rule))
					}
				}
				continue
			}
			ws := writers[c]
			if len(ws) == 0 && !inputs.Has(c) && c.Table() != LedgerTable {
				fail(fmt.Errorf("%w: %s reads %s, which no engine writes and which is not an input", ErrUnwritten,
					s.Name, c))
			}
			for _, w := range ws {
				deps[r][w] = append(deps[r][w], c)
			}
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	order, err := topoSort(sorted, deps)
	if err != nil {
		return nil, err
	}
	return order, nil
}

// checkSpec returns the problems of one spec on its own.
func checkSpec(s *Spec) []error {
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: %s: %s", ErrSpec, s.String(), fmt.Sprintf(format, args...)))
	}
	if !isIdent(s.Name) {
		bad("name %q is not a lower-case identifier", s.Name)
	}
	if s.Version < 1 {
		bad("version %d is not positive", s.Version)
	}
	if !ValidPack(s.Pack) {
		bad("pack %q is not a lower-case identifier", s.Pack)
	}
	if !s.Layer.Valid() {
		bad("layer %q is not L1 or L2", s.Layer)
	}
	for _, set := range []struct {
		what string
		cols []Column
	}{{"reads", s.Reads}, {"writes", s.Writes}} {
		seen := map[Column]bool{}
		for _, c := range set.cols {
			if !c.Valid() {
				bad("%s %q, which is not table.column", set.what, c)
			}
			if seen[c] {
				bad("%s %s twice", set.what, c)
			}
			seen[c] = true
		}
	}
	seen := map[RuleID]bool{}
	for _, r := range s.Rules {
		if r.IsZero() {
			bad("declares the zero rule id")
		}
		if seen[r] {
			bad("declares rule %s twice", r)
		}
		seen[r] = true
	}
	sharedRead := false
	for _, c := range s.Reads {
		sharedRead = sharedRead || (c.Valid() && c.Shared())
	}
	switch {
	case sharedRead && len(s.SharedReads) == 0:
		bad("reads a shared column but names no rule in SharedReads: whose rows it reads is ambiguous")
	case !sharedRead && len(s.SharedReads) > 0:
		bad("names SharedReads but reads no shared column")
	}
	seenRead := map[RuleID]bool{}
	for _, r := range s.SharedReads {
		if r.IsZero() {
			bad("SharedReads has the zero rule id")
		}
		if seenRead[r] {
			bad("SharedReads names rule %s twice", r)
		}
		seenRead[r] = true
	}
	return errs
}

// topoSort orders each layer by Kahn's algorithm, always taking the ready spec that sorts first by name (specs is
// sorted by name, so the lowest index). A spec of one layer never depends on a later layer (Validate checked that
// L1 reads nothing L2 writes), so running L1 first keeps every dependency.
func topoSort(specs []Spec, deps []map[int][]Column) ([]Spec, error) {
	order := make([]Spec, 0, len(specs))
	done := make([]bool, len(specs))
	for _, layer := range []Layer{L1, L2} {
		for {
			next := -1
			for i := range specs {
				if done[i] || specs[i].Layer != layer {
					continue
				}
				ready := true
				for w := range deps[i] {
					if !done[w] {
						ready = false
						break
					}
				}
				if ready {
					next = i
					break
				}
			}
			if next < 0 {
				break
			}
			done[next] = true
			order = append(order, specs[next])
		}
	}
	if len(order) == len(specs) {
		return order, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrCycle, findCycle(specs, deps, done))
}

// findCycle returns one cycle among the specs not done, as "a -> b -> a (b reads t.c from a; a reads t.d from
// b)", starting from the first such spec by name and following its first unfinished dependency by name.
func findCycle(specs []Spec, deps []map[int][]Column, done []bool) string {
	start := slices.Index(done, false)
	// Every unfinished spec has an unfinished dependency (else it would have been ready), so the walk repeats a
	// spec within len(specs) steps.
	pos := map[int]int{}
	var path []int
	for cur := start; ; {
		if p, seen := pos[cur]; seen {
			path = path[p:]
			break
		}
		pos[cur] = len(path)
		path = append(path, cur)
		next := -1
		for _, w := range sortedKeys(deps[cur]) {
			if !done[w] {
				next = w
				break
			}
		}
		cur = next
	}
	// path[i] reads from path[i+1]: print in run order, writer first.
	slices.Reverse(path)
	var chain, why []string
	for i, w := range path {
		r := path[(i+1)%len(path)]
		chain = append(chain, specs[w].Name)
		why = append(why, fmt.Sprintf("%s reads %s from %s", specs[r].Name, slices.Min(deps[r][w]), specs[w].Name))
	}
	chain = append(chain, specs[path[0]].Name)
	return strings.Join(chain, " -> ") + " (" + strings.Join(why, "; ") + ")"
}

// names returns the names of specs[i] for i in idx, joined with " and ".
func names(specs []Spec, idx []int) string {
	out := make([]string, len(idx))
	for k, i := range idx {
		out[k] = specs[i].Name
	}
	return strings.Join(out, " and ")
}

// sortedKeys returns the keys of m in ascending order.
func sortedKeys[K interface{ ~int | ~string }, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
