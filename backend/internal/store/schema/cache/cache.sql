CREATE TABLE ai_analyses (
  cache_key TEXT PRIMARY KEY,                       -- sha256(task|prompt_version|provider_model_id|model_generation|input_hash|audience)
  task_id TEXT NOT NULL,                            -- see §11.4
  prompt_version INTEGER NOT NULL, output_schema_version INTEGER NOT NULL,
  provider TEXT NOT NULL,                           -- apple.foundation-models | replay | (v1.x) anthropic
  model_id TEXT NOT NULL, model_generation TEXT NOT NULL,   -- e.g. "fm-26.4"
  input_hash TEXT NOT NULL, audience TEXT NOT NULL DEFAULT 'developer',
  input_manifest TEXT NOT NULL,                     -- JSON: exactly what was given (content oids, byte ranges, evidence ids)
  evidence_ids TEXT,                                -- JSON manifest ids the output may cite
  output TEXT,                                      -- JSON of the @Generable struct
  basis TEXT NOT NULL CHECK (basis IN ('hypothesis')),
  citations_valid INTEGER,                          -- validator result (1 = evidence-backed hypothesis)
  status TEXT NOT NULL CHECK (status IN ('ok','refused','failed','context_overflow','guardrail','unavailable','skipped')),
  skip_reason TEXT,
  tokens_in INTEGER, tokens_out INTEGER, duration_ms INTEGER,
  left_device INTEGER NOT NULL DEFAULT 0, consent_id TEXT,
  superseded_by_version INTEGER,
  created_at INTEGER NOT NULL, last_hit_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ai_task_input ON ai_analyses(task_id, input_hash);

CREATE TABLE ai_jobs (
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, task_id TEXT NOT NULL, input_hash TEXT NOT NULL,
  subject_kind TEXT NOT NULL, subject_id TEXT NOT NULL,
  priority INTEGER NOT NULL,                        -- 0 interactive … 5 speculative
  enqueued_at INTEGER NOT NULL, not_before INTEGER, attempts INTEGER NOT NULL DEFAULT 0,
  UNIQUE (task_id, input_hash)
) STRICT;

-- S5: vectors are keyed by embedder_id, so a new embedder adds rows beside the old ones.
CREATE TABLE embeddings (
  owner_kind TEXT NOT NULL CHECK (owner_kind IN ('section','doc','claim','decision','option','idea','directive')),
  owner_key TEXT NOT NULL,                          -- content-addressed: '<content_oid>#<ordinal>' etc.
  embedder_id TEXT NOT NULL,                        -- 'nl.sentence.en@<rev>' | 'nl.contextual.latin@<rev>'
  dim INTEGER NOT NULL,
  vector BLOB NOT NULL,                             -- Float16, L2-normalised
  input_sha256 TEXT NOT NULL, created_at INTEGER NOT NULL,
  PRIMARY KEY (owner_kind, owner_key, embedder_id)
) STRICT, WITHOUT ROWID;
