-- DEVIATION (decisions/b2-33-fuzzy-search.md): search learning. One row per repository, typed query prefix and
-- opened hit: knowledge.recordPick adds one to count for every prefix of the query, and knowledge.search boosts the
-- hits picked for the query typed so far (frecency of count and last_at). Losing it only forgets the learning.
CREATE TABLE search_picks (
  repo_id TEXT NOT NULL,
  query_prefix TEXT NOT NULL,                       -- lower-cased, spaces folded
  item_id TEXT NOT NULL,                            -- the hit id knowledge.search returned
  kind TEXT NOT NULL,
  count INTEGER NOT NULL,
  last_at INTEGER NOT NULL,                         -- unix ms
  PRIMARY KEY (repo_id, query_prefix, item_id)
) STRICT;
