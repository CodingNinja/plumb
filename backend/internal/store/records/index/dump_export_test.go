package index

// DumpedTables returns the names of the dumped tables, for the coverage test.
func DumpedTables() map[string]struct{} {
	m := map[string]struct{}{}
	for _, t := range dumpTables {
		m[t.name] = struct{}{}
	}
	return m
}

// ExcludedTables returns the excluded tables with their reasons, for the coverage test.
func ExcludedTables() map[string]string { return dumpExcluded }

// SummarisedTables returns the L2 tables compared through the findings summary, with their reasons.
func SummarisedTables() map[string]string { return dumpSummarised }
