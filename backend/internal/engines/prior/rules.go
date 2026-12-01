package prior

// Named constants of the ranking.
const (
	// BM25K1 and BM25B are the usual BM25 saturation and length-normalisation parameters.
	BM25K1 = 1.2
	BM25B  = 0.75
	// Threshold is the least normalised score a match needs (§10.10), unless a tripwire hit lifts it.
	Threshold = 0.72
	// MaxMatches is how many matches are returned.
	MaxMatches = 3
	// MatchBasis is said on every match: the result is retrieval, never a verdict.
	MatchBasis = "lexical + semantic similarity (not an AI verdict)"
	// MinTokenLen is the shortest token kept.
	MinTokenLen = 2
)
