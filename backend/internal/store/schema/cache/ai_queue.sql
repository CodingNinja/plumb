-- DEVIATION (decisions/m89-01-ai-queue.md): the persisted AI job queue and the per-subject result map (APP_DESIGN
-- §11.5, AM1 §5.7). ai_jobs keeps each job's input so the queue survives a restart; ai_subject_results says which
-- cached analysis is the latest one for a repository's subject (ai_analyses is keyed by content only, so two
-- documents with the same text share one result). Losing either only re-runs on-device work.
ALTER TABLE ai_jobs ADD COLUMN input TEXT NOT NULL DEFAULT '{}';      -- JSON intelligence.Input (untrusted repo text)
ALTER TABLE ai_jobs ADD COLUMN state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','claimed'));
ALTER TABLE ai_jobs ADD COLUMN worker_id TEXT;                        -- the worker holding the claim
ALTER TABLE ai_jobs ADD COLUMN lease_until INTEGER;                   -- unix ms; an expired claim is queued again
CREATE INDEX ai_jobs_order ON ai_jobs(state, priority, enqueued_at);

CREATE TABLE ai_subject_results (
  repo_id TEXT NOT NULL, task_id TEXT NOT NULL,
  subject_kind TEXT NOT NULL, subject_id TEXT NOT NULL,
  audience TEXT NOT NULL DEFAULT 'developer',
  input_hash TEXT NOT NULL,                         -- the subject's latest input
  cache_key TEXT,                                   -- ai_analyses row for it; NULL while queued or skipped
  route TEXT NOT NULL,                              -- 'cache' | 'provider' | 'queued' | 'skipped'
  skip_reason TEXT,
  updated_at INTEGER NOT NULL,                      -- unix ms
  PRIMARY KEY (repo_id, subject_kind, subject_id, task_id, audience)
) STRICT, WITHOUT ROWID;
