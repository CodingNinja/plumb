package changereport

// RuleID is the rule id of the change report (S26).
const RuleID = "changereport.report@1"

// RuleVersion is the version stored with a cached report; a newer version recomputes.
const RuleVersion = 1

// The named thresholds.
const (
	// MaxHamming is the largest SimHash Hamming distance at which two leftover sections of the same level are the
	// same section moved or renamed.
	MaxHamming = 10
	// MaxSimPairs bounds the leftover pairs the SimHash pass compares (S10: nothing quadratic on a huge document);
	// beyond it the leftovers stay added and removed.
	MaxSimPairs = 250_000
	// MaxListed bounds each entity list of a report; the Counts keep the full numbers.
	MaxListed = 200
)

// Rules lists the rule catalogue of this engine.
func Rules() []string { return []string{RuleID} }
