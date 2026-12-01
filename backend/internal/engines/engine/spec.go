package engine

import (
	"strconv"
	"strings"
)

// Layer is the derivation layer an engine runs in (§10.0). L1 depends on the repository, git and versions only;
// L2 also depends on the ledger snapshot and as_of.
type Layer string

// The layers.
const (
	L1 Layer = "L1"
	L2 Layer = "L2"
)

// Valid reports whether l is a known layer.
func (l Layer) Valid() bool { return l == L1 || l == L2 }

// CandidatesTable is the virtual table of finding candidates: a rule engine writes the column
// "candidates.<rule id>" for each rule it emits, and only the findings engine reads them (§8.6, plan notes).
const CandidatesTable = "candidates"

// Column names one column an engine reads or writes, as "table.column" (the index schema's names), or the virtual
// column "candidates.<rule id>" for a rule's finding candidates.
type Column string

// CandidatesColumn returns the virtual column holding rule's finding candidates.
func CandidatesColumn(rule RuleID) Column { return Column(CandidatesTable + "." + rule.String()) }

// Table returns the part before the first dot ("" when there is none).
func (c Column) Table() string {
	t, _, ok := strings.Cut(string(c), ".")
	if !ok {
		return ""
	}
	return t
}

// Name returns the part after the first dot: the column name, or the rule id of a candidates column.
func (c Column) Name() string {
	_, n, _ := strings.Cut(string(c), ".")
	return n
}

// Valid reports whether c is "table.column" with lower-case identifier parts, or a candidates column whose name is
// a valid rule id.
func (c Column) Valid() bool {
	t, n, ok := strings.Cut(string(c), ".")
	if !ok || !isIdent(t) {
		return false
	}
	if t == CandidatesTable {
		_, err := ParseRuleID(n)
		return err == nil
	}
	return isIdent(n)
}

// Spec is the static declaration of one engine (§8.6 EngineSpec): what it reads and writes, which layer it runs in
// and which rules it owns. The runner orders engines by it and asserts that no column is read before its writer
// has run in the pass and that no column has two writers (evidence and relationships rows are owned per rule_id
// and layer instead). Reads and Writes are sets: order carries no meaning.
type Spec struct {
	// Name is the engine's name (the derive package files it as eng_<name>.go), unique in the catalogue across
	// every pack.
	Name string
	// Pack is the contribution the engine comes from (design/architecture-seams.md §G): a lower-case identifier,
	// PackCore for every v1 engine.
	Pack string
	// Version is bumped whenever the engine's output for the same input changes.
	Version int
	Layer   Layer
	Reads   []Column
	Writes  []Column
	// SharedReads are the rules whose rows of the shared tables (evidence, relationships) this engine reads: a
	// shared column in Reads says which column, SharedReads says whose rows, so the engine depends on the owners of
	// those rules only and a chain of engines that each read earlier edges and write their own is no cycle (§8.6:
	// ownership is per rule id and layer). Required exactly when Reads names a shared column. An L1 engine may name
	// L1 rules only; a rule no engine owns is an input (M3b's) and only valid when the column is one.
	SharedReads []RuleID
	// Rules are the rule ids whose rows (edges, evidence, findings) this engine owns.
	Rules []RuleID
}

// PackCore is the pack every v1 engine and rule belongs to.
const PackCore = "core"

// ValidPack reports whether p is a pack name: a non-empty lower-case identifier ([a-z][a-z0-9_]*).
func ValidPack(p string) bool { return isIdent(p) }

// String returns "name@version".
func (s Spec) String() string { return s.Name + "@" + strconv.Itoa(s.Version) }

// isIdent reports whether s is a lower-case identifier: [a-z][a-z0-9_]*.
func isIdent(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}
