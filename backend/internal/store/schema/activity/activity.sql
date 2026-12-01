CREATE TABLE activity_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;   -- schema_version, retention_days

CREATE TABLE agent_events (
  id TEXT PRIMARY KEY,                              -- uuid from plumb-hook/CLI (idempotent spool ingestion)
  session_id TEXT NOT NULL,                         -- ledger.agent_sessions.id (no cross-file FK)
  at INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('session_start','tool_write','tool_read','tool_bash','subagent_start','subagent_stop',
        'pre_create_doc','stop','session_end','fs_burst','mcp_call')),
  path TEXT, tool TEXT,
  -- DEVIATION (AM1 §6.2, decisions/m2-go-02-am1-deviations.md): principal_id added
  principal_id TEXT,
  detail TEXT                                       -- JSON ≤ 16 KB, secret-scanned; Bash (opt-in) as hash + class only
) STRICT;
CREATE INDEX agent_events_session ON agent_events(session_id, at);

CREATE TABLE session_file_touches (                 -- includes reads: this is the context ledger for hooked sessions
  session_id TEXT NOT NULL, path TEXT NOT NULL,
  change TEXT NOT NULL CHECK (change IN ('created','modified','deleted','renamed','read')),
  is_doc INTEGER NOT NULL, first_at INTEGER NOT NULL, last_at INTEGER NOT NULL,
  content_oid_at_first TEXT,                        -- blob OID of the file when first read/written (revision at read time)
  content_oid_at_last TEXT,                         -- blob OID at the most recent read/write (re-reads after edits differ)
  line_start INTEGER, line_end INTEGER,             -- for Read with offset/limit
  PRIMARY KEY (session_id, path, change)
) STRICT;

CREATE TABLE transcripts (                          -- Session review imports (§4.5.22)
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, agent TEXT NOT NULL, agent_version TEXT,
  session_id TEXT, worktree_path TEXT, branch TEXT, started_at INTEGER, ended_at INTEGER,
  source_path TEXT, content_sha256 TEXT NOT NULL, adapter TEXT NOT NULL,   -- 'claude-code@1' | 'pasted@1'
  kept_copy INTEGER NOT NULL DEFAULT 0, redactions INTEGER NOT NULL DEFAULT 0, imported_at INTEGER NOT NULL
) STRICT;
CREATE TABLE transcript_events (
  transcript_id TEXT NOT NULL REFERENCES transcripts(id) ON DELETE CASCADE, idx INTEGER NOT NULL,
  at INTEGER, role TEXT NOT NULL, type TEXT NOT NULL CHECK (type IN ('message','tool_call','tool_result','compaction',
        'instruction_load','opaque')),
  tool TEXT, text_redacted TEXT, paths TEXT,        -- JSON [{path, line_start, line_end}]
  PRIMARY KEY (transcript_id, idx)
) STRICT, WITHOUT ROWID;
CREATE TABLE context_reads (                        -- resolved context ledger (deterministic)
  transcript_id TEXT NOT NULL, event_idx INTEGER NOT NULL, doc_id TEXT, path TEXT NOT NULL,
  revision_commit_oid TEXT, content_oid TEXT, line_start INTEGER, line_end INTEGER, tokens_est INTEGER,
  resolution TEXT NOT NULL CHECK (resolution IN ('hook_oid','rev_list_before','working_tree_unknown')),
  PRIMARY KEY (transcript_id, event_idx, path)
) STRICT, WITHOUT ROWID;
CREATE TABLE decisions_flagged (                    -- sentences the user asked "why did it decide this?" about
  transcript_id TEXT NOT NULL, event_idx INTEGER NOT NULL, span_start INTEGER NOT NULL, span_end INTEGER NOT NULL,
  premises TEXT, trace TEXT NOT NULL,               -- JSON belief trace (entered / mutated / used / never read / fault)
  fault TEXT, plan TEXT,                            -- JSON correction plan (copy-only steps)
  created_at INTEGER NOT NULL,
  PRIMARY KEY (transcript_id, event_idx, span_start)
) STRICT, WITHOUT ROWID;

CREATE TABLE device_commands (                      -- audit of companion commands (replay/idempotency is ledger.command_replay)
  command_id TEXT PRIMARY KEY, device_id TEXT NOT NULL,
  action TEXT NOT NULL, payload TEXT NOT NULL, result TEXT NOT NULL, signature_ok INTEGER,
  received_at INTEGER NOT NULL, channel TEXT NOT NULL,
  -- DEVIATION (AM1 §6.2, decisions/m2-go-02-am1-deviations.md): principal_id added
  principal_id TEXT
) STRICT;

CREATE TABLE egress_payloads (                      -- exact copies of sent payloads (v1.x hosted AI), 30 days
  -- DEVIATION (AM1 S6, decisions/m2-go-02-am1-deviations.md): payload BLOB NOT NULL becomes payload_key, a BlobStore content-hash key
  egress_id TEXT PRIMARY KEY, payload_key TEXT NOT NULL, at INTEGER NOT NULL
) STRICT;

CREATE TABLE router_activity (                      -- "Router activity" in Settings › Intelligence
  id INTEGER PRIMARY KEY, at INTEGER NOT NULL, repo_id TEXT, task_id TEXT NOT NULL, tier TEXT NOT NULL,
  route TEXT NOT NULL,                              -- 'apple.fm' | 'cache' | 'queued' | 'skipped:<reason>' | (v1.x) 'anthropic:<model>'
  model_generation TEXT, bytes_sent INTEGER NOT NULL DEFAULT 0, outcome TEXT NOT NULL, duration_ms INTEGER,
  -- DEVIATION (AM1 §6.2, decisions/m2-go-02-am1-deviations.md): principal_id added
  principal_id TEXT
) STRICT;
