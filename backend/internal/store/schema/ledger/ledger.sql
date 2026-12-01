-- ledger.sqlite schema, migration v1 (0001_ledger_v1): the SQL block of APP_DESIGN §9.4, extracted with sed, plus
-- the SQLite fixes marked DEVIATION and the AM1 additions marked "-- AM1 §6.2", "-- AM1 §9" or "-- AM1 §12 S4"
-- (decisions/m2-go-03-am1-columns.md).
-- The ledger is migrated forever and never destructively (§9.1). NEVER edit this file: v1's SHA-256 is pinned by
-- TestV1ChecksumPinned and recorded in every ledger's schema_migrations. Every later change is a NEW, additive
-- migration appended to Migrations() in ledger.go.
-- TEXT `id` primary keys are UUIDv7 from internal/core/ids (AM1 §12 S8), except agent_sessions.id, whose format the
-- column comment gives. INTEGER ids (finding_state_history, gate_results, change_feed.seq) never leave the database.
-- org_id is the principal's organisation and actor_id its opaque subject_id (locally 'local' and 'user:local').

CREATE TABLE ledger_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
-- keys: schema_version, created_at, mac_identity_fingerprint (detects "this Mac was replaced", §6.10),
--       mac_tag (non-secret Away zone-name prefix for this Mac, §7.4; lets a replacement Mac find and clean only its predecessor's zones)

CREATE TABLE repositories (
  id TEXT PRIMARY KEY, display_name TEXT NOT NULL, root_path TEXT NOT NULL,
  org_id TEXT NOT NULL,                             -- AM1 §6.2
  locator BLOB,                                     -- AM1 §9: platform locator (macOS security-scoped bookmark, file id) — relocation resilience
  locator_kind TEXT CHECK (locator_kind IN ('bookmark','bookmark_scoped','file_id','path_only')),   -- AM1 §9: = internal/core/repo.LocatorKind
  is_confidential INTEGER NOT NULL DEFAULT 0,
  added_at INTEGER NOT NULL, last_opened_at INTEGER,
  quiet_start_until INTEGER NOT NULL,               -- added_at + 7 days
  settings TEXT NOT NULL DEFAULT '{}'               -- JSON: tracked branches, exclusions, lens, agent access, hook prefs
) STRICT;

CREATE TABLE consents (
  id TEXT PRIMARY KEY, repo_id TEXT,
  kind TEXT NOT NULL CHECK (kind IN ('external_link_check','remote_images','companion_sync','icloud_relay',
        'share_annotations','user_global_instructions','transcript_linking','remote_ai_provider')),
  scope TEXT NOT NULL, granted_at INTEGER NOT NULL, revoked_at INTEGER,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL      -- AM1 §6.2
) STRICT;

CREATE TABLE doc_aliases (
  repo_id TEXT NOT NULL, alias_doc_id TEXT NOT NULL, canonical_doc_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason IN ('provisional_committed','squash_merge','rebase','unshallow','history_rewrite',
        'user_merge_lineage','user_split_lineage','user_reattach')),
  method TEXT NOT NULL CHECK (method IN ('exact','path','lineage','user')),
  at INTEGER NOT NULL,
  org_id TEXT NOT NULL, actor_id TEXT,              -- AM1 §6.2: actor_id is set exactly when a person decided (method 'user')
  CHECK ((method = 'user') = (actor_id IS NOT NULL)),   -- AM1 §6.2
  PRIMARY KEY (repo_id, alias_doc_id)
) STRICT;

CREATE TABLE doc_anchors (                          -- how a ledger-referenced doc looked when it was judged (§9.1.2)
  repo_id TEXT NOT NULL, doc_id TEXT NOT NULL,
  path TEXT NOT NULL, content_oid TEXT NOT NULL, normalized_sha256 TEXT NOT NULL,
  minhash_sig BLOB NOT NULL,                        -- 16 × UInt32
  captured_at INTEGER NOT NULL,
  PRIMARY KEY (repo_id, doc_id, captured_at)
) STRICT;

CREATE TABLE doc_overrides (                        -- human judgments on documents
  repo_id TEXT NOT NULL, doc_id TEXT NOT NULL,
  intent TEXT, lifecycle TEXT,
  authority_pin TEXT CHECK (authority_pin IN ('source_of_truth','not_authoritative','working_notes','historical')),
  supersedes_doc_id TEXT, superseded_by_doc_id TEXT,
  note TEXT, actor_kind TEXT NOT NULL CHECK (actor_kind = 'human'), actor_id TEXT NOT NULL, at INTEGER NOT NULL,   -- AM1 §6.2: actor_id NOT NULL
  org_id TEXT NOT NULL,                             -- AM1 §6.2
  PRIMARY KEY (repo_id, doc_id)                     -- human at the Mac only: companions and agents can never pin authority
) STRICT;

CREATE TABLE subsystem_overrides (
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL,
  op TEXT NOT NULL CHECK (op IN ('rename','merge','split','not_a_system')),
  subsystem_key TEXT NOT NULL, value TEXT,          -- new title | target key | JSON split spec
  actor_kind TEXT NOT NULL CHECK (actor_kind = 'human'), actor_id TEXT NOT NULL,   -- humans at the Mac only (P12, D-COMP); -- AM1 §6.2: actor_id NOT NULL
  at INTEGER NOT NULL,
  org_id TEXT NOT NULL                              -- AM1 §6.2
) STRICT;

CREATE TABLE finding_states (                       -- one row per (finding, actor kind): writers never overwrite each other
  repo_id TEXT NOT NULL, fingerprint TEXT NOT NULL,
  actor_kind TEXT NOT NULL CHECK (actor_kind IN ('human','companion','agent')), actor_id TEXT NOT NULL,   -- AM1 §6.2: actor_id NOT NULL
  state TEXT NOT NULL CHECK (state IN ('confirmed','suspected','historical','intentional_exception','dismissed','verified_correct')),
  reason TEXT, evidence_hash TEXT NOT NULL,
  reopen_on_change INTEGER NOT NULL DEFAULT 1,
  attested INTEGER NOT NULL DEFAULT 0,              -- 1 ⇒ "Agent says"; never effective until a human promotes it
  -- DEVIATION (decisions/m2-04-sqlite-column-order.md): moved above the table CHECK constraints; SQLite requires every column definition before the first table constraint
  at INTEGER NOT NULL,
  org_id TEXT NOT NULL,                             -- AM1 §6.2: judgments are shared per org; the key stays (repo_id, fingerprint, actor_kind)
  CHECK (attested = (actor_kind = 'agent')),
  CHECK (actor_kind <> 'companion' OR state <> 'verified_correct' OR reopen_on_change = 1),  -- phone V = "Fine as is"
  CHECK (actor_kind <> 'companion' OR state NOT IN ('intentional_exception','dismissed') OR reason IS NOT NULL),
  PRIMARY KEY (repo_id, fingerprint, actor_kind)
) STRICT;
-- Precedence: the displayed state is the newer of the human and companion rows (a tie goes to the human row), so
-- either device can reverse the other; agent rows are only ever "Agent says". L2 derivation reads human rows only:
-- a companion 'historical' or 'intentional_exception' never makes freshness Exempt or moves authority (§8.6, D-COMP).

CREATE TABLE finding_state_history (                -- audit trail incl. companion device provenance
  id INTEGER PRIMARY KEY, repo_id TEXT NOT NULL, fingerprint TEXT NOT NULL,
  from_state TEXT, to_state TEXT NOT NULL, reason TEXT, actor_kind TEXT NOT NULL, actor_id TEXT NOT NULL, at INTEGER NOT NULL,   -- AM1 §6.2: actor_id NOT NULL
  org_id TEXT NOT NULL                              -- AM1 §6.2
) STRICT;

CREATE TABLE suppressions (                         -- scope rules (⌥E / ⇧⌥E)
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL,
  rule_id TEXT, category TEXT,                      -- NULL rule_id ⇒ category
  doc_id TEXT, path_glob TEXT, intent TEXT,         -- "docs like this" = intent and/or glob
  reason TEXT NOT NULL, actor_kind TEXT NOT NULL CHECK (actor_kind = 'human'), at INTEGER NOT NULL, expires_at INTEGER,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL      -- AM1 §6.2
) STRICT;

CREATE TABLE verifications (
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, doc_id TEXT NOT NULL,
  claim_key TEXT, section_anchor TEXT,              -- NULL ⇒ whole document
  verified_commit_oid TEXT NOT NULL, doc_content_oid TEXT NOT NULL,
  worktree_dirty INTEGER NOT NULL,
  method TEXT NOT NULL CHECK (method IN ('human_review','agent_attested','audit_accepted')),
  basis TEXT NOT NULL CHECK (basis IN ('judged','attested')),
  actor_kind TEXT NOT NULL CHECK (actor_kind IN ('human','agent')), actor_id TEXT NOT NULL, note TEXT, at INTEGER NOT NULL,   -- AM1 §6.2: actor_id NOT NULL
  -- DEVIATION (decisions/m2-04-sqlite-column-order.md): moved above the table CHECK constraints; SQLite requires every column definition before the first table constraint
  superseded_by TEXT REFERENCES verifications(id),
  promoted_from TEXT REFERENCES verifications(id),  -- attested → judged promotion by a human
  org_id TEXT NOT NULL,                             -- AM1 §6.2
  CHECK ((basis = 'judged') = (actor_kind = 'human'))    -- agents attest, humans judge; companions never verify
) STRICT;

CREATE TABLE verification_dependencies (            -- ★ the documentation dependency LOCKFILE
  verification_id TEXT NOT NULL REFERENCES verifications(id) ON DELETE CASCADE,
  ordinal INTEGER NOT NULL,
  dep_kind TEXT NOT NULL CHECK (dep_kind IN ('file','symbol','doc','literal','config_key','api_op','dependency','fact')),
  path TEXT, symbol_key TEXT, literal TEXT, fact_key TEXT,
  content_oid TEXT, symbol_signature_hash TEXT, symbol_body_hash TEXT, fact_value TEXT,
  tier TEXT NOT NULL,
  PRIMARY KEY (verification_id, ordinal)
) STRICT;

CREATE TABLE directive_confirmations (              -- "this refusal was correct" / "rule still true"
  repo_id TEXT NOT NULL, directive_key TEXT NOT NULL, confirmed_at INTEGER NOT NULL, note TEXT,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL,     -- AM1 §6.2
  PRIMARY KEY (repo_id, directive_key)
) STRICT;

CREATE TABLE decision_tripwires (
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, decision_key TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('package','import','keyword','path_glob')),
  pattern TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1, at INTEGER NOT NULL,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL      -- AM1 §6.2
) STRICT;

CREATE TABLE attention_marks (                      -- Today item states
  repo_id TEXT NOT NULL, item_key TEXT NOT NULL,
  mark TEXT NOT NULL CHECK (mark IN ('acknowledged','snoozed','flagged_for_mac','session_reviewed','kept','done')),
  until INTEGER, note TEXT, seen_content_oid TEXT,
  actor_kind TEXT NOT NULL, actor_id TEXT NOT NULL, at INTEGER NOT NULL,   -- AM1 §6.2: personal state, keyed by subject
  PRIMARY KEY (repo_id, actor_id, item_key, mark)  -- AM1 §6.2: one person's mark never hides an item from a teammate
) STRICT;

CREATE TABLE attention_budget (                     -- per repo per day counters
  repo_id TEXT NOT NULL, day TEXT NOT NULL,          -- 'YYYY-MM-DD' local
  shown_noncritical INTEGER NOT NULL DEFAULT 0, realtime_notifications INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (repo_id, day)
) STRICT;

CREATE TABLE refutations (                          -- refutation tombstones: "this inference is refuted; don't re-derive it" (§10.19)
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL,
  subject_text TEXT NOT NULL, predicate_text TEXT NOT NULL, object_text TEXT NOT NULL,
  pattern_key TEXT NOT NULL,                        -- §9.1.1: sha256 of 0x1F-separated norm(subject), norm(predicate), norm(object)
  subject_key TEXT NOT NULL,                        -- sha256(norm(subject)) for subject+object near matches
  reason TEXT NOT NULL,                             -- "nearest-relative image is not identity evidence"
  correct_statement TEXT,                           -- optional: "binnacle MCU: UNKNOWN"
  source_claim_key TEXT, source_doc_id TEXT,        -- where it was recorded from (anchored via doc_anchors)
  origin TEXT NOT NULL CHECK (origin IN ('claim','refusal_report','session_review','manual')),
  actor_kind TEXT NOT NULL CHECK (actor_kind = 'human'), actor_id TEXT NOT NULL,   -- AM1 §6.2: actor_id NOT NULL
  at INTEGER NOT NULL, revoked_at INTEGER,
  org_id TEXT NOT NULL                              -- AM1 §6.2
) STRICT;
CREATE INDEX refutations_pattern ON refutations(repo_id, pattern_key);

CREATE TABLE accepted_registrations (               -- human acceptance of agent register_decision / register_idea
  repo_id TEXT NOT NULL, key TEXT NOT NULL, proposal_id TEXT NOT NULL,
  accepted_status TEXT NOT NULL, actor_id TEXT NOT NULL, at INTEGER NOT NULL,   -- AM1 §6.2: actor_id NOT NULL
  org_id TEXT NOT NULL,                             -- AM1 §6.2
  PRIMARY KEY (repo_id, key)                        -- L2 turns these into decision_effective.effective_basis = 'judged'
) STRICT;

CREATE TABLE instruction_tests (                    -- RESERVED for v1.1 ("asked to add a migration → should comply")
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('behaviour','belief')),
  prompt TEXT NOT NULL, expected TEXT NOT NULL,     -- 'comply' | 'refuse' | belief answer ("unknown / not X")
  origin TEXT NOT NULL,                             -- refusal_report:<id> | session_review:<id> | manual
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','retired')),
  last_run_at INTEGER, last_result TEXT, created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE agent_sessions (                       -- one row per session: the receipt (events live in activity.sqlite)
  id TEXT PRIMARY KEY,                              -- hook session_id | 'mcp_'||uuid | 'inf_'||uuid
  repo_id TEXT NOT NULL, worktree_path TEXT, branch TEXT,
  agent TEXT NOT NULL,                              -- claude-code | codex | cursor | copilot | gemini | unknown
  detection TEXT NOT NULL CHECK (detection IN ('hooked','mcp','inferred')),
  confidence REAL NOT NULL DEFAULT 1.0, detection_rule TEXT,
  parent_session_id TEXT, model TEXT, client_name TEXT,
  started_at INTEGER NOT NULL, ended_at INTEGER,
  head_before_oid TEXT, head_after_oid TEXT, end_reason TEXT,
  receipt TEXT                                      -- JSON reconciliation: created/updated/deleted docs, said-vs-git, gate
) STRICT;

CREATE TABLE gate_results (
  id INTEGER PRIMARY KEY, repo_id TEXT NOT NULL, session_id TEXT, range_spec TEXT,
  at INTEGER NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('pass','info','warn','acknowledged','blocked_once')),
  source_changed INTEGER NOT NULL, docs_changed INTEGER NOT NULL,
  impacted_docs TEXT NOT NULL,                      -- JSON [{doc_id, via_paths:[...]}]
  ack_reason TEXT
) STRICT;

CREATE TABLE proposals (                            -- the documentation contract (agent writes + Plumb alignment drafts)
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, session_id TEXT, client_name TEXT,
  origin TEXT NOT NULL DEFAULT 'agent' CHECK (origin IN ('agent','alignment')),   -- 'alignment': drafted by Plumb (§10.20); applied only by the human, like any proposal
  kind TEXT NOT NULL CHECK (kind IN ('change','decision','idea','supersede','verification','session_report')),
  target_doc_id TEXT, target_path TEXT, base_blob TEXT,
  payload TEXT NOT NULL, payload_sha256 TEXT NOT NULL,
  prior_matches TEXT,                               -- JSON prior rejected/deferred matches returned to the agent
  authority_warnings TEXT,
  status TEXT NOT NULL CHECK (status IN ('pending','applied','accepted','rejected','deferred','outdated','observed_in_git','expired')),
  decided_at INTEGER, decided_by TEXT, decision_reason TEXT,
  applied_pre_image_sha256 TEXT,                    -- undo support for Apply to working tree
  reconciled_commit_oid TEXT,
  idempotency_key TEXT UNIQUE,
  created_at INTEGER NOT NULL,
  org_id TEXT NOT NULL                              -- AM1 §6.2: decided_by stays the deciding actor's subject_id
) STRICT;

CREATE TABLE alignment_marks (                      -- "this difference is intentional" for items without a finding (§4.5.25)
  repo_id TEXT NOT NULL, item_key TEXT NOT NULL,
  reason TEXT NOT NULL, evidence_hash TEXT NOT NULL, -- reopens when either side's evidence changes
  actor_kind TEXT NOT NULL CHECK (actor_kind = 'human'), actor_id TEXT NOT NULL,   -- humans at the Mac only (P12); -- AM1 §6.2: actor_id NOT NULL
  at INTEGER NOT NULL, revoked_at INTEGER,
  org_id TEXT NOT NULL,                             -- AM1 §6.2
  PRIMARY KEY (repo_id, item_key)
) STRICT;

CREATE TABLE refusal_reports (
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, agent TEXT, path_context TEXT,
  pasted_text_sha256 TEXT NOT NULL,                 -- hash of the original paste
  pasted_text_redacted TEXT NOT NULL,               -- after the §13.4 scanner; the raw paste is never stored
  redactions INTEGER NOT NULL DEFAULT 0,
  refused_action TEXT, stated_reason TEXT,
  basis TEXT CHECK (basis IN ('directive','premise','policy','harness','session','unsourced')),
  premise_text TEXT, premise_subject TEXT, premise_predicate TEXT, premise_object TEXT,
  premise_pattern_key TEXT,                         -- matches refutations.pattern_key
  refutation_id TEXT REFERENCES refutations(id),    -- set when the user records a refutation from this report
  root_cause TEXT CHECK (root_cause IN ('stale_directive','over_broad','conflicting','premise','non_instruction','session',
        'persistent_memory','harness_config','model_policy','unsourced')),
  outcome TEXT CHECK (outcome IN ('fixed','correct','dismissed','open')),
  created_at INTEGER NOT NULL,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL      -- AM1 §6.2: the person who filed the report and judges its outcome
) STRICT;
CREATE TABLE refusal_attributions (
  report_id TEXT NOT NULL REFERENCES refusal_reports(id) ON DELETE CASCADE, rank INTEGER NOT NULL,
  source_kind TEXT NOT NULL CHECK (source_kind IN ('directive','doc_section','claim','refutation','none')),
  directive_key TEXT, doc_id TEXT, path TEXT, line INTEGER,
  tier TEXT NOT NULL CHECK (tier IN ('direct_quote','paraphrase','subject_match','inferred','none')),
  score REAL NOT NULL, basis TEXT NOT NULL,
  PRIMARY KEY (report_id, rank)
) STRICT;

CREATE TABLE inbox_marks (                          -- last seen content per doc for "new / significant change"
  repo_id TEXT NOT NULL, doc_id TEXT NOT NULL, seen_content_oid TEXT NOT NULL, at INTEGER NOT NULL,
  actor_id TEXT NOT NULL,                           -- AM1 §6.2: personal state, keyed by subject
  PRIMARY KEY (repo_id, actor_id, doc_id)           -- AM1 §6.2
) STRICT;

CREATE TABLE api_clients (
  id TEXT PRIMARY KEY, name TEXT NOT NULL,
  token_sha256 BLOB NOT NULL UNIQUE,                -- plaintext shown once, never stored
  scopes TEXT NOT NULL,                             -- 'read,annotate,verify,agent'
  issued_via TEXT NOT NULL CHECK (issued_via IN ('ui','cli')),
  confirmed_in_app_at INTEGER,                      -- required (NOT NULL) when scopes include annotate or verify
  -- DEVIATION (decisions/m2-04-sqlite-column-order.md): moved above the table CHECK constraints; SQLite requires every column definition before the first table constraint
  created_at INTEGER NOT NULL, last_used_at INTEGER, revoked_at INTEGER,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL,     -- AM1 §6.2: the person who issued the token; it acts as them
  CHECK ((instr(scopes,'annotate') = 0 AND instr(scopes,'verify') = 0) OR confirmed_in_app_at IS NOT NULL)
) STRICT;

CREATE TABLE paired_devices (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, platform TEXT NOT NULL, model TEXT,
  cert_sha256 BLOB NOT NULL UNIQUE, away_public_key BLOB NOT NULL,
  signing_public_key BLOB NOT NULL,                 -- dedicated P-256 signing key (Secure Enclave) sent in PairRequest; never the TLS key; verifies Away command signatures
  current_key_epochs TEXT NOT NULL DEFAULT '{}',    -- JSON {repo_id: epoch}; current or immediately previous epoch (issued before the rotation) accepted, older → staleEpoch
  needs_repair INTEGER NOT NULL DEFAULT 0,          -- Mac identity changed (§6.10)
  allowed_repo_ids TEXT NOT NULL,                   -- JSON
  away_grants TEXT NOT NULL DEFAULT '[]',           -- JSON [{repo_id, key_epoch}]
  notification_prefs TEXT NOT NULL DEFAULT '{}',
  paired_at INTEGER NOT NULL, last_seen_at INTEGER, last_channel TEXT, revoked_at INTEGER,
  org_id TEXT NOT NULL, actor_id TEXT NOT NULL      -- AM1 §6.2: the person who paired the device; its judgments are theirs
) STRICT;

CREATE TABLE command_replay (                      -- Away/LAN command ids seen (30-day window, §7.4); pruned after 30 days.
  device_id TEXT NOT NULL, command_id TEXT NOT NULL, issued_at INTEGER NOT NULL,   -- kept here, not in activity.sqlite,
  PRIMARY KEY (device_id, command_id)              -- so deleting telemetry can never re-open replay
) STRICT, WITHOUT ROWID;

CREATE TABLE away_key_epochs (
  repo_id TEXT NOT NULL, epoch INTEGER NOT NULL, created_at INTEGER NOT NULL, retired_at INTEGER,
  PRIMARY KEY (repo_id, epoch)                      -- key material itself lives in the Keychain
) STRICT;

CREATE TABLE egress_log (
  id TEXT PRIMARY KEY, at INTEGER NOT NULL, repo_id TEXT,
  destination TEXT NOT NULL,                        -- e.g. sparkle appcast host, external link host, iCloud (CloudKit), (v1.x) api.anthropic.com
  purpose TEXT NOT NULL,                            -- update_check | link_check | icloud_mirror | hosted_ai
  consent_id TEXT, bytes_sent INTEGER NOT NULL, payload_sha256 TEXT,   -- the payload copy itself lives in activity.egress_payloads
  redactions INTEGER, status TEXT
) STRICT;

CREATE TABLE health_snapshots (                     -- trend storage that survives index rebuilds
  repo_id TEXT NOT NULL, day TEXT NOT NULL, metrics TEXT NOT NULL, counts TEXT NOT NULL,
  PRIMARY KEY (repo_id, day)
) STRICT;

CREATE TABLE change_feed (                          -- AM1 §12 S4: the ledger outbox; every ledger mutation appends here in the same transaction
  seq INTEGER PRIMARY KEY AUTOINCREMENT,            -- AM1 §5.5: the durable cursor position; AUTOINCREMENT never reuses one
  org_id TEXT NOT NULL, repo_id TEXT,               -- repo_id NULL for rows outside any repository (consents, devices, tokens)
  entity_kind TEXT NOT NULL, entity_id TEXT NOT NULL,   -- the ledger table and the row's key
  op TEXT NOT NULL CHECK (op IN ('upsert','delete')),
  actor_id TEXT, at INTEGER NOT NULL                -- actor_id NULL for system writes (re-attachment, receipts)
) STRICT;                                           -- AM1 §12 S4
CREATE INDEX change_feed_repo ON change_feed(repo_id, seq);   -- AM1 §12 S4

INSERT INTO ledger_meta(key, value) VALUES ('schema_version', '1');   -- created_at is written from the injected clock by Migrate
