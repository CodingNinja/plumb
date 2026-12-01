package subsystems

// MemberDoc is a member document of a subsystem as coverage sees it: its member tier and its freshness band.
type MemberDoc struct {
	Tier string
	// Band is the document's freshness band ("fresh", "drifting", "stale", "unknown", "exempt").
	Band string
}

// The coverage values (store.Coverage*).
const (
	Documented = "documented"
	Thin       = "thin"
	Missing    = "missing"
)

// Coverage grades one subsystem from its member documents: documented when at least one member has a direct edge
// and a freshness band other than stale, thin when members exist but none qualifies (structural only, or all
// stale), missing when there are none.
func Coverage(members []MemberDoc) string {
	if len(members) == 0 {
		return Missing
	}
	for _, m := range members {
		if m.Tier == TierDirect && m.Band != "stale" {
			return Documented
		}
	}
	return Thin
}
