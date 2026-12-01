package lists

import (
	"strconv"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// The row mappers, for the external test package.
var (
	SystemRowOf    = systemRow
	DecisionRowOf  = decisionRow
	IdeaRowOf      = ideaRow
	DirectiveRowOf = directiveRow
	StackRowOf     = stackRow
	AssumptionsOf  = assumptions
	OptionsOf      = decisionOptions
)

// IsOpen is whether a finding with no ledger row, this default state and this suppression match is open in the
// systems table.
func IsOpen(rec *store.FindingRecord, suppressed bool) bool {
	return (&snapTable{}).open(rec, suppressed, rec.Fingerprint)
}

// OpenCountOf is the count of open findings with checks.off applied.
var OpenCountOf = openCount

// RowOfFacts is the list row of cached facts holding these open findings, read with checks.off set to off.
func RowOfFacts(hits []*store.FindingRecord, off []string) gen.SystemRow {
	var row gen.SystemRow
	addFacts(&row, &systemFacts{hits: hits}, off)
	return row
}

// FirstSentence is the one-line summary cutter of systems.list.
var FirstSentence = firstSentence

// CappedInts is capped over a list of n ints, paged by store.MaxLimit.
func CappedInts(limit, n int) (int, error) {
	out, err := capped(limit, func(p store.Page) ([]int, store.Cursor, error) {
		start := 0
		if p.Cursor != "" {
			start, _ = strconv.Atoi(string(p.Cursor))
		}
		end := min(start+p.Limit, n)
		var next store.Cursor
		if end < n {
			next = store.Cursor(strconv.Itoa(end))
		}
		return make([]int, end-start), next, nil
	})
	return len(out), err
}

// FactsFindings is the findings read limit.
const FactsFindings = factsFindings
