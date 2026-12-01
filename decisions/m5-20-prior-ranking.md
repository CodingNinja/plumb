# m5-20: prior-rejection ranking

Context: §10.10 asks for BM25 ranking with a 0.72 normalised threshold; AM1 S2 forbids reading fts tables.

Decision: engines/prior ranks in memory (BM25, k1=1.2, b=0.75). Corpus statistics (idf = ln(1+(N-n+.5)/(n+.5)), avg length) come from the whole bounded corpus (store.PriorCorpus, at most 500 + 500). Normalised score = BM25 sum over the query's unique terms / the score of an ideal document (each term once, length equal to the query), capped at 1. Query terms missing from the corpus count against the score, so one shared word never passes. Path terms (file name and parent dir) add to the numerator only. Tokens: lowercase, camel/snake split, stop words dropped, naive suffix strip (-ing, -ed, plural s) on both sides. Title counts twice. Ties break by key. Top 3 with score >= 0.72, or any tripwire hit. Semantic part is 0 in M5 (no RRF yet; it is added with embeddings in M9). Candidate filter by subsystem is not needed: a document sharing no term scores 0.

Why: deterministic, no extra dependency, explainable.

Revisit if: the threshold gives too many misses on long proposals (the ideal-document denominator grows with query length) or tripwire activation arrives (query.checkPrior passes no tripwires today).
