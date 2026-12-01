-- ═══════════════════════════════════════════════════════════════════════════════
-- index.sqlite — DERIVED. Safe to delete. Rebuilt from repository + git + rule versions (L1)
-- and from L1 + ledger snapshot + frozen clock (L2). Tables/columns marked [L2] are recomputed
-- whenever ledger_hash or as_of changes; everything else is L1. Wholly [L2] tables: commit_attribution,
-- suppression_matches, fingerprint_aliases, claim_refutations, claim_states, decision_effective, doc_scores (except
-- completion), topic_clusters, topic_cluster_members, findings, finding_evidence, attention_items, capsules, briefings,
-- health_reports, graph_components, islands. Rows of shared tables carry `layer` (evidence, relationships). Every timestamp an L2 engine writes
-- (detected_at, created_at, built_at, computed_at, as_of) equals meta.as_of; diagnostic columns (parsed_at, parse_ms,
-- indexed_at, last_used_at, last_reconciled_at) are excluded from the rebuild-identity hash (§15.3 #1).
-- ═══════════════════════════════════════════════════════════════════════════════
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
-- keys: schema_epoch, index_epoch (UUID, new per rebuild), built_by (app version),
--       engine_versions (JSON {rule_id: version}), adapter_versions (JSON), sqlite_version,
--       as_of (UTC ms of the frozen clock the last L2 pass used; advances only on a day-boundary tick, §10.0; the ONLY clock engines see), ledger_hash (sha256 of the ledger rows L2 read),
--       l1_generation, l2_generation

CREATE TABLE repositories (
  id TEXT PRIMARY KEY,                              -- = ledger.repositories.id
  root_path TEXT NOT NULL,
  git_common_dir TEXT,                              -- NULL ⇒ plain folder (degraded mode)
  object_format TEXT CHECK (object_format IN ('sha1','sha256')),
  default_ref TEXT,                                 -- origin/HEAD target, else main|master|trunk
  root_commit_oid TEXT,                             -- companion repo identity
  remote_url_hash TEXT,
  generation INTEGER NOT NULL DEFAULT 0,            -- bumped per publish (ETag / feed)
  fsevents_last_id INTEGER, fsevents_device_uuid TEXT,
  last_reconciled_at INTEGER,
  is_shallow INTEGER NOT NULL DEFAULT 0, was_shallow INTEGER NOT NULL DEFAULT 0,  -- unshallow detection (§9.1.2)
  is_partial_clone INTEGER NOT NULL DEFAULT 0, promisor_remotes TEXT,          -- extensions.partialClone / remote.*.promisor
  is_sparse INTEGER NOT NULL DEFAULT 0,                                         -- core.sparseCheckout
  -- DEVIATION (AM1 §4.5, decisions/m2-go-02-am1-deviations.md): 'cloud_files' added to volume_kind; 'inotify' and 'rdcw' to watch_mode
  volume_kind TEXT NOT NULL DEFAULT 'local' CHECK (volume_kind IN ('local','network','external','icloud_drive','cloud_files')),
  watch_mode TEXT NOT NULL DEFAULT 'fsevents' CHECK (watch_mode IN ('fsevents','inotify','rdcw','polling'))
) STRICT;

-- ── Git topology ───────────────────────────────────────────────────────────────
CREATE TABLE worktrees (
  id INTEGER PRIMARY KEY,
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  path TEXT NOT NULL, is_main INTEGER NOT NULL,
  head_ref TEXT, head_oid TEXT,
  is_locked INTEGER NOT NULL DEFAULT 0, is_prunable INTEGER NOT NULL DEFAULT 0,
  agent_hint TEXT,
  UNIQUE (repo_id, path)
) STRICT;

CREATE TABLE refs (
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  name TEXT NOT NULL, oid TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('branch','remote','tag')),
  upstream TEXT, is_tracked INTEGER NOT NULL DEFAULT 0, last_walked_oid TEXT,
  PRIMARY KEY (repo_id, name)
) STRICT;

CREATE TABLE commits (
  id INTEGER PRIMARY KEY,
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  oid TEXT NOT NULL, parent_oids TEXT NOT NULL, tree_oid TEXT NOT NULL,
  author_name TEXT, author_email TEXT, author_time INTEGER,
  committer_time INTEGER NOT NULL,
  subject TEXT NOT NULL, body TEXT,
  trailers TEXT,                                    -- JSON {"Co-Authored-By":[...], "Decision":[...], "Docs-Not-Needed":[...]}
  agent_kind TEXT,                                  -- [L1] from trailers/signatures only; NULL ⇒ no L1 evidence
  agent_rule TEXT,                                  -- which L1 attribution rule matched; rule 1 (ledger session windows) lives in commit_attribution [L2]
  touches_knowledge INTEGER NOT NULL DEFAULT 0,
  is_reachable INTEGER NOT NULL DEFAULT 1,
  UNIQUE (repo_id, oid)
) STRICT;
CREATE INDEX commits_time ON commits(repo_id, committer_time);

CREATE TABLE commit_files (
  commit_id INTEGER NOT NULL REFERENCES commits(id) ON DELETE CASCADE,
  path TEXT NOT NULL, old_path TEXT,
  status TEXT NOT NULL CHECK (status IN ('A','M','D','R','C','T')),
  blob_oid TEXT, old_blob_oid TEXT,
  lines_added INTEGER, lines_deleted INTEGER,
  file_kind TEXT NOT NULL CHECK (file_kind IN ('knowledge','source','config','manifest','test','asset','other')),
  PRIMARY KEY (commit_id, path)
) STRICT, WITHOUT ROWID;
CREATE INDEX commit_files_path ON commit_files(path, commit_id);

-- ── Snapshots (branch / worktree / commit awareness) ───────────────────────────
CREATE TABLE snapshots (
  id INTEGER PRIMARY KEY,
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('branch','worktree','commit','folder')),
  ref_name TEXT,
  worktree_id INTEGER REFERENCES worktrees(id) ON DELETE CASCADE,
  tip_commit_id INTEGER REFERENCES commits(id),
  base_snapshot_id INTEGER REFERENCES snapshots(id),   -- overlay parent (default); NULL = full
  merge_base_commit_id INTEGER REFERENCES commits(id),
  includes_uncommitted INTEGER NOT NULL DEFAULT 0,
  is_default INTEGER NOT NULL DEFAULT 0,
  is_merged_into_default INTEGER NOT NULL DEFAULT 0,
  ahead INTEGER, behind INTEGER,
  state TEXT NOT NULL CHECK (state IN ('pending','indexing','ready','stale','evicted')),
  generation INTEGER NOT NULL DEFAULT 0,
  last_used_at INTEGER, indexed_at INTEGER
) STRICT;
CREATE UNIQUE INDEX snapshots_one_default ON snapshots(repo_id) WHERE is_default = 1;

CREATE TABLE snapshot_files (                       -- full rows for default; only differing paths for overlays
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  path TEXT NOT NULL,
  content_oid TEXT,                                 -- NULL ⇒ tombstone
  status TEXT NOT NULL CHECK (status IN ('clean','modified','untracked','tombstone')),
  file_kind TEXT NOT NULL, language TEXT, adapter_id TEXT, byte_size INTEGER,
  is_ignored_untracked INTEGER NOT NULL DEFAULT 0,  -- "knowledge at risk": exists only on disk, never committed
  availability TEXT NOT NULL DEFAULT 'present' CHECK (availability IN ('present','not_checked_out','dataless',
        'blob_unavailable','offline_volume')),        -- sparse cone, iCloud dataless, partial clone, unmounted (§10.17)
  PRIMARY KEY (snapshot_id, path)
) STRICT, WITHOUT ROWID;
CREATE INDEX snapshot_files_oid ON snapshot_files(content_oid);

-- ── Content (content-addressed) ────────────────────────────────────────────────
CREATE TABLE contents (
  id INTEGER PRIMARY KEY,
  content_oid TEXT NOT NULL UNIQUE,
  adapter_id TEXT NOT NULL, adapter_version INTEGER NOT NULL,
  byte_size INTEGER NOT NULL, line_count INTEGER NOT NULL, word_count INTEGER NOT NULL,
  title TEXT,
  title_source TEXT CHECK (title_source IN ('frontmatter','h1','setext','filename','adapter')),
  first_paragraph TEXT,                             -- ≤ 600 chars, the AI-off summary
  frontmatter TEXT, frontmatter_error TEXT,         -- JSON
  normalized_sha256 TEXT NOT NULL,                  -- exact-dup key
  minhash BLOB,                                     -- 128 × UInt32
  simhash INTEGER,
  tasks_total INTEGER NOT NULL DEFAULT 0, tasks_checked INTEGER NOT NULL DEFAULT 0,
  has_mermaid INTEGER NOT NULL DEFAULT 0, has_math INTEGER NOT NULL DEFAULT 0,
  structure_features TEXT NOT NULL,                 -- JSON feature vector for intent heuristics
  hedge_density REAL NOT NULL DEFAULT 0,            -- hedged sentences / sentences
  source_encoding TEXT NOT NULL DEFAULT 'utf-8',    -- detected: utf-8 | utf-8-bom | utf-16le | utf-16be | latin1 (§10.17)
  line_endings TEXT NOT NULL DEFAULT 'lf' CHECK (line_endings IN ('lf','crlf','mixed','cr')),
  doc_language TEXT,                                -- NLLanguageRecognizer dominant language (BCP 47) or NULL
  is_generated INTEGER NOT NULL DEFAULT 0, generated_reason TEXT,   -- linguist-generated | template-signature | marker
  is_lfs_pointer INTEGER NOT NULL DEFAULT 0,
  parse_status TEXT NOT NULL DEFAULT 'complete' CHECK (parse_status IN ('complete','partial_timeout','source_only')),
  parse_ms REAL, parsed_at INTEGER NOT NULL         -- parsed_at is diagnostic only; excluded from the rebuild hash
) STRICT;

CREATE TABLE sections (
  id INTEGER PRIMARY KEY,
  content_id INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  ordinal INTEGER NOT NULL, parent_ordinal INTEGER, level INTEGER NOT NULL,   -- 0 = preamble
  heading TEXT, anchor TEXT, section_path TEXT NOT NULL,
  start_line INTEGER NOT NULL, end_line INTEGER NOT NULL,
  start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL,
  word_count INTEGER NOT NULL, body_sha256 TEXT NOT NULL, simhash INTEGER,
  UNIQUE (content_id, ordinal)
) STRICT;
CREATE INDEX sections_anchor ON sections(content_id, anchor);

CREATE TABLE simhash_bands (band INTEGER NOT NULL, value INTEGER NOT NULL,
  section_id INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
  PRIMARY KEY (band, value, section_id)) STRICT, WITHOUT ROWID;
CREATE TABLE minhash_bands (band INTEGER NOT NULL, bucket INTEGER NOT NULL,
  content_id INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  PRIMARY KEY (band, bucket, content_id)) STRICT, WITHOUT ROWID;

-- ── Documents ──────────────────────────────────────────────────────────────────
CREATE TABLE documents (
  id TEXT PRIMARY KEY,                              -- doc_uid
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  origin_commit_id INTEGER REFERENCES commits(id),  -- NULL ⇒ provisional
  origin_path TEXT NOT NULL, adapter_id TEXT NOT NULL,
  lineage_basis TEXT NOT NULL DEFAULT 'git' CHECK (lineage_basis IN ('git','heuristic','user')),
  created_time INTEGER, created_by_agent TEXT       -- [L1] from trailers; session-based attribution is in commit_attribution [L2]
) STRICT;

CREATE TABLE document_paths (
  doc_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  path TEXT NOT NULL,
  from_commit_id INTEGER REFERENCES commits(id), to_commit_id INTEGER REFERENCES commits(id),
  via TEXT NOT NULL CHECK (via IN ('add','git_rename','lineage_heuristic','user_link')),
  similarity REAL,
  PRIMARY KEY (doc_id, path, from_commit_id)
) STRICT;

CREATE TABLE snapshot_documents (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  doc_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  path TEXT NOT NULL,
  content_id INTEGER NOT NULL REFERENCES contents(id),
  status TEXT NOT NULL CHECK (status IN ('clean','modified','untracked')),
  last_changed_commit_id INTEGER REFERENCES commits(id),
  intent TEXT NOT NULL CHECK (intent IN ('readme','architecture','design_proposal','decision','specification',
        'api_reference','guide_setup','plan','todo','investigation','session_notes','agent_instructions',
        'changelog','meeting_notes','test_docs','research','policy','generated_reference','lfs_pointer','other')),
  intent_confidence REAL NOT NULL,
  intent_basis TEXT NOT NULL CHECK (intent_basis IN ('frontmatter','path','structure','ai_hypothesis','user')),
  stance TEXT NOT NULL DEFAULT 'current' CHECK (stance IN ('current','future','past','mixed')),
  lifecycle_base TEXT NOT NULL CHECK (lifecycle_base IN ('active','completed','superseded','archived','historical')),  -- L1
  lifecycle_base_basis TEXT NOT NULL,
  lifecycle_judged TEXT CHECK (lifecycle_judged IN ('active','completed','superseded','archived','historical')),  -- [L2] human override, else lifecycle_base
  lifecycle_final TEXT CHECK (lifecycle_final IN ('draft','active','needs_review','completed','superseded','archived',
        'historical')),                             -- [L2] = lifecycle_judged + needs_review/draft (§8.6)
  lifecycle_final_basis TEXT,                       -- [L2]
  authority_label TEXT CHECK (authority_label IN ('source_of_truth','current','proposal','working_notes',
        'historical','superseded')),                -- [L2]
  authority_contested INTEGER NOT NULL DEFAULT 0,   -- [L2]
  is_session_artifact INTEGER NOT NULL DEFAULT 0,   -- [L2] (needs session windows from the ledger)
  diverges_from_default TEXT CHECK (diverges_from_default IN ('same','added','modified','missing')),
  PRIMARY KEY (snapshot_id, doc_id)
) STRICT;
CREATE UNIQUE INDEX snapshot_documents_path ON snapshot_documents(snapshot_id, path);

CREATE TABLE doc_bursts (
  id INTEGER PRIMARY KEY, repo_id TEXT NOT NULL, started_time INTEGER, ended_time INTEGER,
  agent_kind TEXT, branch TEXT, doc_count INTEGER NOT NULL, ledger_session_id TEXT   -- [L2] column (session windows)
) STRICT;

CREATE TABLE revisions (
  id INTEGER PRIMARY KEY,
  doc_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  commit_id INTEGER NOT NULL REFERENCES commits(id) ON DELETE CASCADE,
  path TEXT NOT NULL, old_path TEXT,
  change TEXT NOT NULL CHECK (change IN ('added','modified','renamed','deleted','restored')),
  content_oid TEXT, prev_content_oid TEXT,
  lines_added INTEGER, lines_deleted INTEGER,
  sections_added INTEGER, sections_modified INTEGER, sections_removed INTEGER,
  claims_changed INTEGER, tasks_completed INTEGER,  -- NULL until diffed (P3)
  burst_id INTEGER REFERENCES doc_bursts(id),
  UNIQUE (doc_id, commit_id)
) STRICT;
CREATE INDEX revisions_commit ON revisions(commit_id);

CREATE TABLE change_reports (                       -- deterministic ChangeReport per (old, new) content pair
  old_content_oid TEXT NOT NULL, new_content_oid TEXT NOT NULL,
  rule_version INTEGER NOT NULL,
  report TEXT NOT NULL,                             -- JSON: section alignment, claim value changes, refs added/removed, tasks
  rewrite_ratio REAL NOT NULL,
  PRIMARY KEY (old_content_oid, new_content_oid)
) STRICT, WITHOUT ROWID;

-- ── Links & mentions ───────────────────────────────────────────────────────────
CREATE TABLE links (
  id INTEGER PRIMARY KEY,
  content_id INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  section_ordinal INTEGER,
  kind TEXT NOT NULL CHECK (kind IN ('inline','reference','autolink','image','wikilink','html',
        'path_mention','symbol_mention','url_mention','command_mention','import')),
  raw TEXT NOT NULL, target_path TEXT, target_anchor TEXT,
  is_external INTEGER NOT NULL,
  context_supersedes INTEGER NOT NULL DEFAULT 0,    -- surrounding sentence matches supersed|replac|obsolet|deprecat|see instead
  line INTEGER NOT NULL, col INTEGER NOT NULL, start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL
) STRICT;
CREATE INDEX links_target ON links(target_path);

CREATE TABLE link_resolutions (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  link_id INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE,
  status TEXT NOT NULL CHECK (status IN ('ok','ok_not_checked_out','missing_file','missing_anchor','case_mismatch','ambiguous',
        'outside_repo','ignored_target','external_unchecked','external_ok','external_broken','missing_symbol','missing_command')),
  -- resolved against the snapshot TREE (ls-tree), never the disk: sparse-checkout / dataless targets are ok_not_checked_out
  target_doc_id TEXT, target_file_path TEXT, target_symbol_key TEXT,
  candidates TEXT, renamed_to TEXT,
  PRIMARY KEY (snapshot_id, link_id)
) STRICT, WITHOUT ROWID;

-- ── Source code & manifests ────────────────────────────────────────────────────
CREATE TABLE source_parses (
  content_oid TEXT PRIMARY KEY, language TEXT NOT NULL,
  extractor TEXT NOT NULL,                          -- 'ts:swift@3' | 'heuristic@1'
  symbol_count INTEGER NOT NULL, parse_ms REAL, parsed_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE code_symbols (
  id INTEGER PRIMARY KEY,
  content_oid TEXT NOT NULL REFERENCES source_parses(content_oid) ON DELETE CASCADE,
  name TEXT NOT NULL, qualified_name TEXT NOT NULL,
  kind TEXT NOT NULL,                               -- function|method|class|struct|enum|protocol|interface|type|const|
                                                    -- macro|field|test|endpoint|config_key|dependency|script|make_target
  container TEXT, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL,
  signature TEXT, signature_hash TEXT, body_hash TEXT,
  doc_comment TEXT, is_exported INTEGER
) STRICT;
CREATE INDEX code_symbols_name ON code_symbols(name);
CREATE INDEX code_symbols_oid ON code_symbols(content_oid);

CREATE TABLE facts (                                -- typed facts from manifests & config (ground truth for commands/versions)
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  key TEXT NOT NULL,                                -- 'package_manager', 'node.version', 'script:test', 'make:lint', 'swift.tools'
  value TEXT NOT NULL,
  source_path TEXT NOT NULL, source_line INTEGER,
  rule_id TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, key, source_path)
) STRICT, WITHOUT ROWID;

-- ── Generic graph ──────────────────────────────────────────────────────────────
CREATE TABLE evidence (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('link','path_mention','symbol_match','literal_match','frontmatter','commit_message',
        'blame','test','co_change','location','verification','fact','agent_event','ai_citation')),
  snapshot_id INTEGER REFERENCES snapshots(id) ON DELETE CASCADE,
  path TEXT, content_oid TEXT, commit_oid TEXT, symbol_key TEXT,
  start_line INTEGER, end_line INTEGER,
  excerpt TEXT,                                     -- ≤ 300 chars
  detail TEXT,                                      -- JSON
  layer TEXT NOT NULL DEFAULT 'L1' CHECK (layer IN ('L1','L2')),   -- 'verification' | 'agent_event' rows are L2
  rule_id TEXT NOT NULL                             -- owning engine (EngineSpec ownership, §8.6)
) STRICT;

CREATE TABLE relationships (
  id INTEGER PRIMARY KEY,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  src_kind TEXT NOT NULL, src_id TEXT NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('REFERENCES','DOCUMENTS','IMPLEMENTS','DESCRIBES','SUPERSEDES','DEPENDS_ON',
        'CONTRADICTS','DERIVED_FROM','VERIFIED_AGAINST','DUPLICATES','MENTIONS','MEMBER_OF','DECIDES','PROPOSES',
        'REJECTS','TESTS','CONFIGURES','INSTRUCTS','CO_CHANGES','RENAMED_FROM')),
  dst_kind TEXT NOT NULL, dst_id TEXT NOT NULL,
  -- node kinds: doc|file|symbol|subsystem|decision|idea|claim|directive|commit|api_op|config_key|dependency|test|agent_session
  tier TEXT NOT NULL CHECK (tier IN ('direct','structural','semantic')),
  confidence REAL NOT NULL CHECK (confidence BETWEEN 0 AND 1),
  rule_id TEXT NOT NULL,
  evidence_id INTEGER REFERENCES evidence(id),
  ai_cache_key TEXT,                                -- required when tier = 'semantic'
  layer TEXT NOT NULL DEFAULT 'L1' CHECK (layer IN ('L1','L2')),   -- VERIFIED_AGAINST and agent_session edges are L2
  CHECK (tier <> 'semantic' OR ai_cache_key IS NOT NULL),
  UNIQUE (snapshot_id, src_kind, src_id, type, dst_kind, dst_id, rule_id)
) STRICT;
CREATE INDEX rel_src ON relationships(snapshot_id, src_kind, src_id, type);
CREATE INDEX rel_dst ON relationships(snapshot_id, dst_kind, dst_id, type);

-- ── Claims & evidence (Knowledge Provenance) ───────────────────────────────────
CREATE TABLE claims (
  id INTEGER PRIMARY KEY,
  content_id INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  doc_id TEXT NOT NULL, section_ordinal INTEGER,
  claim_key TEXT NOT NULL, value_signature TEXT NOT NULL,
  text TEXT NOT NULL,
  checkable_tokens TEXT NOT NULL,                   -- JSON [{kind: identifier|path|number_unit|hex|endpoint|config_key|version|flag|command, value}]
  assertion TEXT NOT NULL CHECK (assertion IN ('asserted','hedged','speculative')),
  hedge_cues TEXT,                                  -- JSON ["nearest relative","probably"]
  start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL,
  quote_prefix TEXT, quote_suffix TEXT,
  assertion_source TEXT NOT NULL DEFAULT 'lexicon' CHECK (assertion_source IN ('lexicon','repo_vocabulary','section')),
  epistemic_label TEXT,                             -- the repo's own label when present: 'READ' | 'INFERRED' | 'PROXY' | …
  subject_norm TEXT, predicate_norm TEXT, object_norm TEXT,   -- copula split for refutation matching (§10.19); NULL if none
  pattern_key TEXT,                                 -- §9.1.1 pattern_key (0x1F-separated normalised S, P, O) when all three exist
  extractor TEXT NOT NULL,                          -- 'rule:checkable-sentence@1' | 'ai:claims.extract@N'
  basis TEXT NOT NULL CHECK (basis IN ('observed','hypothesis'))
) STRICT;
CREATE INDEX claims_key ON claims(doc_id, claim_key);
CREATE INDEX claims_pattern ON claims(pattern_key);

CREATE TABLE epistemic_vocab (                      -- repo's own epistemic labels, detected deterministically (§10.9)
  repo_id TEXT NOT NULL, label TEXT NOT NULL,       -- as written, e.g. 'INFERRED'
  maps_to TEXT NOT NULL CHECK (maps_to IN ('asserted','hedged','speculative','open_question')),
  occurrences INTEGER NOT NULL, doc_count INTEGER NOT NULL,
  adopted INTEGER NOT NULL,                         -- 1 when ≥ 5 occurrences in ≥ 2 docs
  examples TEXT NOT NULL,                           -- JSON [{path, line}] (≤ 3)
  PRIMARY KEY (repo_id, label)
) STRICT, WITHOUT ROWID;
CREATE INDEX claims_value ON claims(claim_key, value_signature);

CREATE TABLE claim_evidence (
  claim_id INTEGER NOT NULL REFERENCES claims(id) ON DELETE CASCADE,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
  stance TEXT NOT NULL CHECK (stance IN ('supports','contradicts','mentions')),
  tier TEXT NOT NULL CHECK (tier IN ('direct','structural','semantic')),
  confidence REAL NOT NULL,
  PRIMARY KEY (claim_id, snapshot_id, evidence_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE claim_states (
  claim_id INTEGER NOT NULL REFERENCES claims(id) ON DELETE CASCADE,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  state TEXT NOT NULL CHECK (state IN ('unevidenced','supported','drifted','contradicted','verified')),
  basis TEXT NOT NULL CHECK (basis IN ('observed','inferred','hypothesis','judged')),
  judgement_cache_key TEXT,
  PRIMARY KEY (claim_id, snapshot_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE alignment_items (                      -- [L2] docs ⇄ code pairs and undocumented surface items (§10.20)
  id INTEGER PRIMARY KEY,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('match','drifted','docs_only','code_only')),
  claim_id INTEGER REFERENCES claims(id) ON DELETE CASCADE,      -- NULL only for code_only
  doc_id TEXT, doc_path TEXT,
  code_path TEXT, symbol_key TEXT, code_start_line INTEGER, code_end_line INTEGER,
  doc_value TEXT, code_value TEXT,                  -- the differing checkable tokens (drifted); else NULL
  changed_commit_oid TEXT,                          -- the commit that made the pair drift or removed the code
  basis TEXT NOT NULL CHECK (basis IN ('observed','inferred')),  -- AI matches are joined at read time, never stored (P4)
  evidence_id INTEGER REFERENCES evidence(id),
  item_key TEXT NOT NULL, evidence_hash TEXT NOT NULL,
  finding_fingerprint TEXT,                         -- the existing claim finding for drifted/docs_only (shared triage)
  rule_id TEXT NOT NULL,
  CHECK ((kind = 'code_only') = (claim_id IS NULL))
) STRICT;
CREATE INDEX alignment_doc ON alignment_items(snapshot_id, doc_path);
CREATE INDEX alignment_code ON alignment_items(snapshot_id, code_path);

-- ── Agent instruction directives ───────────────────────────────────────────────
CREATE TABLE directives (
  id INTEGER PRIMARY KEY,
  content_id INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  doc_id TEXT NOT NULL,
  directive_key TEXT NOT NULL,
  text TEXT NOT NULL, line INTEGER NOT NULL,
  modality TEXT NOT NULL CHECK (modality IN ('must','must_not','should','prefer','avoid','info')),
  subject TEXT,                                     -- normalised noun phrase ("database migrations")
  subject_tokens TEXT NOT NULL,                     -- JSON lexicon hits: package managers, frameworks, commands, paths
  scope_glob TEXT,                                  -- from file directory or .mdc globs
  agents TEXT NOT NULL,                             -- JSON ["claude-code"] | ["*"]
  is_absolute INTEGER NOT NULL,                     -- never/always without scope/condition/expiry
  origin TEXT CHECK (origin IN ('human','agent','unknown')),   -- from blame + trailers
  origin_commit_oid TEXT, origin_time INTEGER,
  rule_id TEXT NOT NULL
) STRICT;
CREATE INDEX directives_doc ON directives(doc_id);

CREATE TABLE instruction_stacks (                   -- effective stack per (agent, directory)
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  agent TEXT NOT NULL, directory TEXT NOT NULL,
  stack TEXT NOT NULL,                              -- JSON [{doc_id, path, tokens_est, imports:[...], broken_imports:[...]}]
  tokens_est INTEGER NOT NULL,
  PRIMARY KEY (snapshot_id, agent, directory)
) STRICT, WITHOUT ROWID;

-- ── Knowledge-first entities ───────────────────────────────────────────────────
CREATE TABLE subsystems (
  id INTEGER PRIMARY KEY,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  key TEXT NOT NULL, title TEXT NOT NULL,
  title_basis TEXT NOT NULL CHECK (title_basis IN ('manifest','path','heading','ai_hypothesis','user')),
  kind TEXT NOT NULL CHECK (kind IN ('module','directory','other')),
  status TEXT NOT NULL CHECK (status IN ('implemented','planned','removed')),
  root_paths TEXT NOT NULL, manifest_path TEXT, parent_key TEXT,
  source_files INTEGER NOT NULL, source_lines INTEGER NOT NULL,
  coverage TEXT NOT NULL CHECK (coverage IN ('documented','thin','missing')),   -- [L2] 'missing' placeholder at L1
  canonical_doc_id TEXT,
  derivation TEXT NOT NULL,                         -- JSON: rule + reasons ("Why is this a system?")
  UNIQUE (snapshot_id, key)
) STRICT;

CREATE TABLE entity_members (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  owner_kind TEXT NOT NULL CHECK (owner_kind IN ('subsystem','topic_cluster')),
  owner_id INTEGER NOT NULL,
  member_kind TEXT NOT NULL CHECK (member_kind IN ('doc','file','symbol','decision','idea','test','api_op','directive')),
  member_id TEXT NOT NULL,
  weight REAL NOT NULL, tier TEXT NOT NULL, reason TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, owner_kind, owner_id, member_kind, member_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE decisions (
  id INTEGER PRIMARY KEY,
  repo_id TEXT NOT NULL, key TEXT NOT NULL,
  title TEXT NOT NULL, question TEXT,
  status TEXT NOT NULL CHECK (status IN ('proposed','accepted','rejected','deferred','superseded','reverted','unknown')),
  decided_time INTEGER, decided_commit_oid TEXT,
  source_kind TEXT NOT NULL CHECK (source_kind IN ('adr','doc_section','commit_trailer','commit_pattern','code_comment',
        'agent','ai_extracted')),
  source_content_id INTEGER REFERENCES contents(id) ON DELETE CASCADE,  -- visibility per snapshot via content
  source_doc_id TEXT, source_anchor TEXT, source_path TEXT, source_line INTEGER,
  context TEXT, decision_text TEXT, consequences TEXT, rationale_quote TEXT,
  assumptions TEXT,                                 -- JSON [{text, evidence_ids:[...], state: holds|changed|unknown}]
  superseded_by_key TEXT, subsystem_key TEXT,
  basis TEXT NOT NULL CHECK (basis IN ('observed','inferred','hypothesis','attested')),   -- never 'judged' here (L1);
                                                    -- accepted agent registrations surface as judged via decision_effective [L2]
  ai_cache_key TEXT
) STRICT;
-- The same ADR may exist in different versions on different branches. SQLite treats NULLs in a UNIQUE constraint as
-- distinct, so uniqueness is an expression index (commit- and ledger-sourced rows have source_content_id NULL):
CREATE UNIQUE INDEX decisions_key ON decisions(repo_id, key, coalesce(source_content_id, -1));

CREATE TABLE decision_options (
  decision_id INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE,
  ordinal INTEGER NOT NULL, title TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('chosen','rejected','deferred','considered')),
  pros TEXT, cons TEXT, reason TEXT,
  subject_tokens TEXT,                              -- JSON; seeds tripwire suggestions
  PRIMARY KEY (decision_id, ordinal)
) STRICT;

CREATE TABLE ideas (
  id INTEGER PRIMARY KEY,
  repo_id TEXT NOT NULL, key TEXT NOT NULL, title TEXT NOT NULL, summary TEXT,
  status TEXT NOT NULL CHECK (status IN ('proposed','exploring','deferred','rejected','abandoned','open_question','implemented')),
  source_content_id INTEGER REFERENCES contents(id) ON DELETE CASCADE,
  source_doc_id TEXT, source_anchor TEXT, source_line INTEGER, source_commit_oid TEXT,
  reasoning TEXT, why_not TEXT, revisit_condition TEXT,
  related_decision_key TEXT, subsystem_key TEXT, related_paths TEXT,
  extractor TEXT NOT NULL,                          -- 'rule:alternatives-section@1' | 'rule:madr-options@1' | 'rule:todo-comment@1' | 'agent' | 'ai:ideas.extract@N'
  basis TEXT NOT NULL CHECK (basis IN ('observed','inferred','hypothesis','attested')),   -- never 'judged' (see decisions)
  ai_cache_key TEXT
) STRICT;
CREATE UNIQUE INDEX ideas_key ON ideas(repo_id, key, coalesce(source_content_id, -1));

-- Per-snapshot visibility: a decision/idea is visible in a snapshot when its source content is part of that snapshot.
-- Rows without source content (commit trailers/patterns: reachable from the snapshot tip; agent registrations from
-- ledger proposals, written by the L2 ledger_overlay: every snapshot) get explicit rows in knowledge_visibility,
-- computed in Swift (reachability via the history walker), never by a blanket join.
CREATE TABLE knowledge_visibility (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  entity_kind TEXT NOT NULL CHECK (entity_kind IN ('decision','idea')), entity_id INTEGER NOT NULL,
  PRIMARY KEY (snapshot_id, entity_kind, entity_id)
) STRICT, WITHOUT ROWID;
-- DEVIATION (b2-07, schema epoch 3, decisions/b2-07-knowledge-screens.md): a decision or idea whose content is a SOURCE
-- file (a DECISION: or TODO comment) is visible through snapshot_files, not snapshot_documents, which lists documents
-- only. An overlay snapshot stores only the paths that differ from its base, so a path it does not name is read from
-- the base (the third arm; depth is 1) and a tombstone hides the base's path. The first arm stays for documents;
-- a document is in both arms, so readers select DISTINCT without the snapshot column.
CREATE VIEW decisions_visible AS
SELECT sd.snapshot_id, d.* FROM decisions d JOIN snapshot_documents sd ON sd.content_id = d.source_content_id
UNION ALL
SELECT sf.snapshot_id, d.* FROM decisions d JOIN contents c ON c.id = d.source_content_id
  JOIN snapshot_files sf ON sf.content_oid = c.content_oid AND sf.status != 'tombstone'
UNION ALL
SELECT s.id, d.* FROM snapshots s JOIN snapshot_files bf ON bf.snapshot_id = s.base_snapshot_id AND bf.status != 'tombstone'
  JOIN contents c ON c.content_oid = bf.content_oid JOIN decisions d ON d.source_content_id = c.id
  WHERE NOT EXISTS (SELECT 1 FROM snapshot_files o WHERE o.snapshot_id = s.id AND o.path = bf.path)
UNION ALL
SELECT kv.snapshot_id, d.* FROM decisions d
  JOIN knowledge_visibility kv ON kv.entity_kind = 'decision' AND kv.entity_id = d.id WHERE d.source_content_id IS NULL;
CREATE VIEW ideas_visible AS
SELECT sd.snapshot_id, i.* FROM ideas i JOIN snapshot_documents sd ON sd.content_id = i.source_content_id
UNION ALL
SELECT sf.snapshot_id, i.* FROM ideas i JOIN contents c ON c.id = i.source_content_id
  JOIN snapshot_files sf ON sf.content_oid = c.content_oid AND sf.status != 'tombstone'
UNION ALL
SELECT s.id, i.* FROM snapshots s JOIN snapshot_files bf ON bf.snapshot_id = s.base_snapshot_id AND bf.status != 'tombstone'
  JOIN contents c ON c.content_oid = bf.content_oid JOIN ideas i ON i.source_content_id = c.id
  WHERE NOT EXISTS (SELECT 1 FROM snapshot_files o WHERE o.snapshot_id = s.id AND o.path = bf.path)
UNION ALL
SELECT kv.snapshot_id, i.* FROM ideas i
  JOIN knowledge_visibility kv ON kv.entity_kind = 'idea' AND kv.entity_id = i.id WHERE i.source_content_id IS NULL;

CREATE TABLE decision_effective (                   -- [L2] basis after ledger accepted_registrations: observed|inferred|hypothesis|attested|judged
  repo_id TEXT NOT NULL, key TEXT NOT NULL, effective_basis TEXT NOT NULL, effective_status TEXT NOT NULL,
  accepted_at INTEGER, PRIMARY KEY (repo_id, key)
) STRICT, WITHOUT ROWID;

-- ── L2 overlays (materialised by the L2 pass; never written by L1 engines) ─────
CREATE TABLE commit_attribution (                   -- [L2] attribution rule (1): ledger session window ∋ commit
  repo_id TEXT NOT NULL, commit_oid TEXT NOT NULL, agent_kind TEXT NOT NULL, session_id TEXT NOT NULL,
  PRIMARY KEY (repo_id, commit_oid)
) STRICT, WITHOUT ROWID;
CREATE TABLE suppression_matches (                  -- [L2] computed in Swift (glob + intent + doc + rule/category + expiry vs as_of)
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  fingerprint TEXT NOT NULL, suppression_id TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, fingerprint, suppression_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE fingerprint_aliases (                  -- [L2] live finding fingerprint → fingerprint stored in the ledger (§9.1.2)
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  fingerprint TEXT NOT NULL, ledger_fingerprint TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, fingerprint)
) STRICT, WITHOUT ROWID;
CREATE TABLE claim_refutations (                    -- [L2] claims matching a ledger refutation pattern (§10.19)
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  claim_id INTEGER NOT NULL REFERENCES claims(id) ON DELETE CASCADE,
  refutation_id TEXT NOT NULL, match TEXT NOT NULL CHECK (match IN ('pattern_key','subject_object','paraphrase')),
  PRIMARY KEY (snapshot_id, claim_id, refutation_id)
) STRICT, WITHOUT ROWID;

-- ── Evaluations ────────────────────────────────────────────────────────────────
CREATE TABLE findings (
  id INTEGER PRIMARY KEY,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  fingerprint TEXT NOT NULL,                        -- joins ledger.finding_states
  rule_id TEXT NOT NULL, rule_version INTEGER NOT NULL,
  category TEXT NOT NULL CHECK (category IN ('integrity','staleness','duplication','orphan','authority','lifecycle',
        'consistency','coverage','provenance','agent','instructions','quality','decision','safety')),
  severity TEXT NOT NULL CHECK (severity IN ('critical','high','medium','low','info')),
  default_state TEXT NOT NULL CHECK (default_state IN ('confirmed','suspected')),
  subject_kind TEXT NOT NULL, subject_id TEXT NOT NULL,
  subject_path TEXT, subject_line INTEGER,
  title TEXT NOT NULL,                              -- template text for observed findings
  explanation TEXT NOT NULL,                        -- JSON {summary, signals[], suggestion, fix_prompt_template}
  evidence_hash TEXT NOT NULL,
  basis TEXT NOT NULL CHECK (basis IN ('observed','inferred','hypothesis')),
  ai_cache_key TEXT,
  first_seen_commit_oid TEXT, detected_at INTEGER NOT NULL,
  UNIQUE (snapshot_id, fingerprint)
) STRICT;
CREATE INDEX findings_subject ON findings(snapshot_id, subject_kind, subject_id);

CREATE TABLE finding_evidence (
  finding_id INTEGER NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
  evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
  PRIMARY KEY (finding_id, evidence_id)
) STRICT, WITHOUT ROWID;
-- Enforced in StoreWriter + verified by a deferred check at COMMIT (debug & test builds run
-- `SELECT f.id FROM findings f WHERE NOT EXISTS (SELECT 1 FROM finding_evidence e WHERE e.finding_id = f.id)`
-- and fail the transaction if any row is returned): no finding without evidence.

CREATE TABLE doc_scores (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  doc_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  age_days REAL NOT NULL,
  baseline_kind TEXT NOT NULL CHECK (baseline_kind IN ('verification','last_change','creation')),
  baseline_commit_oid TEXT,
  freshness INTEGER,                                -- NULL when exempt/unknown
  freshness_band TEXT NOT NULL CHECK (freshness_band IN ('fresh','drifting','stale','unknown','exempt')),
  validity TEXT NOT NULL CHECK (validity IN ('verified_current','drifted','evidence_broken','unknown','suspected_inaccurate')),
  authority INTEGER NOT NULL, authority_rank INTEGER, topic_cluster_id INTEGER,
  decay_sensitivity REAL, decay_risk REAL,
  completion REAL,                                  -- plans: tasks_checked / tasks_total
  explanation TEXT NOT NULL,                        -- JSON (§10.6)
  as_of INTEGER NOT NULL,                           -- [L2] the frozen clock used (= meta.as_of of the run)
  PRIMARY KEY (snapshot_id, doc_id)
) STRICT, WITHOUT ROWID;                            -- doc_scores is entirely [L2] except completion

CREATE TABLE topic_clusters (
  id INTEGER PRIMARY KEY,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  cluster_key TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('exact_duplicate','near_duplicate','version_family','same_topic','subsystem_topic')),
  label TEXT NOT NULL, canonical_doc_id TEXT,
  authority_gap INTEGER, is_contested INTEGER NOT NULL DEFAULT 0,
  explanation TEXT NOT NULL,
  UNIQUE (snapshot_id, cluster_key)
) STRICT;
CREATE TABLE topic_cluster_members (
  cluster_id INTEGER NOT NULL REFERENCES topic_clusters(id) ON DELETE CASCADE,
  doc_id TEXT NOT NULL, similarity REAL,
  role TEXT NOT NULL CHECK (role IN ('canonical','duplicate','superseded_candidate','member')),
  PRIMARY KEY (cluster_id, doc_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE graph_components (                      -- [L2] written by the islands engine
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  component_id INTEGER NOT NULL, node_kind TEXT NOT NULL, node_id TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, node_kind, node_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE islands (                               -- [L2]
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  component_id INTEGER NOT NULL, doc_count INTEGER NOT NULL, file_count INTEGER NOT NULL,
  newest_change_time INTEGER, oldest_change_time INTEGER, label TEXT, explanation TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, component_id)
) STRICT;

CREATE TABLE cochange_stats (
  repo_id TEXT NOT NULL, doc_id TEXT NOT NULL,
  scope_kind TEXT NOT NULL CHECK (scope_kind IN ('subsystem','file')), scope_id TEXT NOT NULL,
  scope_changes INTEGER NOT NULL, co_updates INTEGER NOT NULL, missed_since_doc_change INTEGER NOT NULL,
  p_update REAL NOT NULL, lift REAL NOT NULL, through_commit_oid TEXT NOT NULL,
  PRIMARY KEY (repo_id, doc_id, scope_kind, scope_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE attention_items (                      -- Today queue candidates (derived); state from ledger.attention_marks
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  item_key TEXT NOT NULL,                           -- 'finding:<fp>' | 'newdoc:<doc>@<oid>' | 'change:<doc>@<oid>' |
                                                    -- 'session:<id>' | 'proposal:<id>' | 'conflict:<cluster>' | 'dejavu:<id>' | 'flag:<id>'
  kind TEXT NOT NULL, priority REAL NOT NULL,       -- impact rank used by the attention budget
  severity TEXT, is_critical INTEGER NOT NULL DEFAULT 0,
  session_id TEXT, created_at INTEGER NOT NULL,
  payload TEXT NOT NULL,                            -- JSON for rendering
  PRIMARY KEY (snapshot_id, item_key)
) STRICT, WITHOUT ROWID;

CREATE TABLE capsules (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  subsystem_key TEXT NOT NULL, budget_tokens INTEGER NOT NULL,
  capsule_hash TEXT NOT NULL, token_estimate INTEGER NOT NULL,
  markdown TEXT NOT NULL, json TEXT NOT NULL, built_at INTEGER NOT NULL,
  PRIMARY KEY (snapshot_id, subsystem_key, budget_tokens)
) STRICT, WITHOUT ROWID;

CREATE TABLE briefings (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  stage TEXT NOT NULL CHECK (stage IN ('deterministic','on_device')),
  json TEXT NOT NULL, built_at INTEGER NOT NULL,
  PRIMARY KEY (snapshot_id, stage)
) STRICT, WITHOUT ROWID;

CREATE TABLE health_reports (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  computed_at INTEGER NOT NULL,
  metrics TEXT NOT NULL,                            -- JSON 7 metrics + explanations (no overall)
  counts TEXT NOT NULL,                             -- JSON docs, stale, broken, orphans, dup clusters, unreviewed
  headline TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, computed_at)
) STRICT, WITHOUT ROWID;

CREATE TABLE diagram_assets (                       -- Mermaid pre-rendered on the Mac (reader + companion)
  source_sha256 TEXT NOT NULL, theme TEXT NOT NULL CHECK (theme IN ('light','dark')), renderer_version TEXT NOT NULL,
  pdf_blob_sha256 TEXT, width REAL, height REAL, labels TEXT,   -- labels JSON → mentions
  error TEXT,
  PRIMARY KEY (source_sha256, theme, renderer_version)
) STRICT, WITHOUT ROWID;                            -- PDF bytes on disk: Repos/<uuid>/blobs/<sha256>.pdf

CREATE TABLE map_layouts (                         -- v1.1 (focused Map); created in v1 so the epoch needn't change
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  focus_kind TEXT NOT NULL, focus_id TEXT NOT NULL, hops INTEGER NOT NULL,
  layout TEXT NOT NULL,                             -- JSON {node: [x,y]}
  PRIMARY KEY (snapshot_id, focus_kind, focus_id, hops)
) STRICT, WITHOUT ROWID;

-- The change_feed is the S4 outbox: every IndexWriter mutation appends its rows here in the same transaction
-- (m2-go-11). Compaction (§7.3.4) drops rows older than 30 days or beyond 200k per repo.
CREATE TABLE change_feed (                          -- companion + CloudKit mirror source
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  repo_id TEXT NOT NULL, view_id TEXT NOT NULL,      -- 'primary' | 'branch:<n>' | 'worktree:<id>'
  entity_kind TEXT NOT NULL, entity_id TEXT NOT NULL,
  op TEXT NOT NULL CHECK (op IN ('upsert','delete')),
  content_hash TEXT, at INTEGER NOT NULL
) STRICT;
CREATE INDEX change_feed_view ON change_feed(repo_id, view_id, seq);

CREATE TABLE fs_observations (                      -- plain-folder mode only
  repo_id TEXT NOT NULL, path TEXT NOT NULL, observed_at INTEGER NOT NULL,
  change TEXT NOT NULL CHECK (change IN ('created','modified','deleted','renamed')), content_oid TEXT,
  PRIMARY KEY (repo_id, path, observed_at)
) STRICT, WITHOUT ROWID;

-- ── Full-text search ───────────────────────────────────────────────────────────
CREATE TABLE section_text (
  section_id INTEGER PRIMARY KEY REFERENCES sections(id) ON DELETE CASCADE,
  title TEXT, heading TEXT, body TEXT NOT NULL, path TEXT NOT NULL
) STRICT;
-- The FTS5 tables below are S2/S3 projections: no IndexWriter transaction writes them; a separate projection step does.
CREATE VIRTUAL TABLE fts_sections USING fts5(title, heading, body, path,
  content='section_text', content_rowid='section_id',
  tokenize="porter unicode61 remove_diacritics 2 tokenchars '_'");
CREATE VIRTUAL TABLE fts_paths USING fts5(path, title, tokenize='trigram');
CREATE VIRTUAL TABLE fts_symbols USING fts5(name, name_tokens, qualified_name, path UNINDEXED, kind UNINDEXED,
  tokenize="unicode61 tokenchars '_'");
CREATE VIRTUAL TABLE fts_commits USING fts5(subject, body, content='commits', content_rowid='id', tokenize="porter unicode61");
CREATE VIRTUAL TABLE fts_knowledge USING fts5(kind UNINDEXED, key UNINDEXED, title, text,
  tokenize="porter unicode61 remove_diacritics 2");   -- decisions, options, ideas, claims, directives
CREATE VIRTUAL TABLE fts_history USING fts5(doc_id UNINDEXED, commit_oid UNINDEXED, heading, body,
  tokenize="porter unicode61 remove_diacritics 2");   -- optional, P3 backfill
