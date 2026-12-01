package index

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Dumper implements store.IndexDumper on one index.sqlite: the L1 derived dump of invariants #7 (incremental equals
// cold) and #1 (rebuildable) of APP_DESIGN §15.3. It reads through the read-only pool in one read transaction, so
// a concurrent write never tears a dump.
type Dumper struct {
	db *infra.DB
}

var _ store.IndexDumper = (*Dumper)(nil)

// NewDumper returns the dumper of db, which must be an opened index database.
func NewDumper(db *infra.DB) (*Dumper, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: the dumper needs an open index database")
	}
	return &Dumper{db: db}, nil
}

// DumpFormat is the version of the dump layout; it is the first line of every dump.
const DumpFormat = 1

// dumpTable is one dumped table. The query yields the dumped columns under their output names: rowids are already
// replaced by natural keys in SQL (commit oid, content oid, section ordinal, link ordinal, burst key, snapshot
// view), and diagnostic or operational columns are simply not selected.
type dumpTable struct {
	name  string
	query string
	// docCols name the output columns that hold a document uid, which dumpPlaceholders normalises when it is p_.
	docCols []string
	// fix adjusts a scanned row (relationships carry a uid in a column whose meaning depends on its kind).
	fix func(row map[string]any, n *normaliser)
}

// view is the snapshot's natural id (store.SnapshotKey.ViewID): "branch:<ref>", "worktree:<path>" or "primary" for
// the folder snapshot. The worktree path is made relative to the repository root when the row is written.
func view(s, w string) string {
	return `CASE ` + s + `.kind WHEN 'branch' THEN 'branch:' || ` + s + `.ref_name
		WHEN 'worktree' THEN 'worktree:' || ` + w + `.path ELSE 'primary' END`
}

// snapJoin joins the snapshot of alias a's snapshot_id, leaving out commit snapshots (an on-demand cache).
func snapJoin(a string) string {
	return ` JOIN snapshots s ON s.id = ` + a + `.snapshot_id AND s.kind <> 'commit' LEFT JOIN worktrees w ON w.id = s.worktree_id`
}

// evidenceRef is the canonical encoding of the evidence row whose rowid is in col: a JSON object of its stored
// fields with the snapshot as its view, so two indexes built in different orders encode the same evidence alike.
func evidenceRef(col string) string {
	return `(SELECT json_object('view', CASE WHEN es.id IS NULL THEN NULL ELSE ` + view("es", "ew") + ` END, 'rule_id', ev.rule_id,
		'kind', ev.kind, 'path', ev.path, 'content_oid', ev.content_oid, 'commit_oid', ev.commit_oid, 'symbol_key', ev.symbol_key,
		'start_line', ev.start_line, 'end_line', ev.end_line, 'excerpt', ev.excerpt, 'detail', ev.detail)
		FROM evidence ev LEFT JOIN snapshots es ON es.id = ev.snapshot_id LEFT JOIN worktrees ew ON ew.id = es.worktree_id
		WHERE ev.id = ` + col + `)`
}

// evidenceRefIn is evidenceRef with the evidence's view given (viewSQL) instead of read from its snapshot.
func evidenceRefIn(col, viewSQL string) string {
	return `(SELECT json_object('view', ` + viewSQL + `, 'rule_id', ev.rule_id,
		'kind', ev.kind, 'path', ev.path, 'content_oid', ev.content_oid, 'commit_oid', ev.commit_oid, 'symbol_key', ev.symbol_key,
		'start_line', ev.start_line, 'end_line', ev.end_line, 'excerpt', ev.excerpt, 'detail', ev.detail)
		FROM evidence ev WHERE ev.id = ` + col + `)`
}

// allEffectiveClaimEvidence is the claim_evidence rows every snapshot shows: its own, then an overlay's inherited L1
// rows (effectiveClaimEvidence for every claim).
const allEffectiveClaimEvidence = `(SELECT claim_id, snapshot_id, evidence_id, stance, tier, confidence FROM claim_evidence
	UNION ALL
	SELECT b.claim_id, m.snapshot_id, b.evidence_id, b.stance, b.tier, b.confidence FROM claim_evidence_inherited m
		JOIN snapshots o ON o.id = m.snapshot_id
		JOIN claim_evidence b ON b.snapshot_id = o.base_snapshot_id AND b.claim_id = m.claim_id
		JOIN evidence be ON be.id = b.evidence_id AND be.layer = 'L1')`

func commitOID(col string) string { return `(SELECT oid FROM commits WHERE id = ` + col + `)` }

// reachableOIDs is the content a cold index holds: content referenced by a dumped snapshot (files or documents) or by
// the revision of a reachable commit. Content only a commit snapshot or an unreachable commit refers to is an
// incremental artefact and stays out of every content-keyed table.
const reachableOIDs = `(SELECT f.content_oid FROM snapshot_files f JOIN snapshots s ON s.id = f.snapshot_id AND s.kind <> 'commit'
	UNION SELECT c2.content_oid FROM snapshot_documents d JOIN snapshots s ON s.id = d.snapshot_id AND s.kind <> 'commit'
		JOIN contents c2 ON c2.id = d.content_id
	UNION SELECT r.content_oid FROM revisions r JOIN commits rc ON rc.id = r.commit_id AND rc.is_reachable = 1
	UNION SELECT r.prev_content_oid FROM revisions r JOIN commits rc ON rc.id = r.commit_id AND rc.is_reachable = 1)`

// contentJoin joins the reachable content of the given content_id column as alias c.
func contentJoin(col string) string {
	return ` JOIN contents c ON c.id = ` + col + ` AND c.content_oid IN ` + reachableOIDs
}

const (
	// claimRanked numbers the claims of one content with the same claim_key by position, the claim's natural key.
	claimRanked = `(SELECT c.*, row_number() OVER (PARTITION BY c.content_id, c.claim_key ORDER BY c.start_byte, c.end_byte, c.id) AS ordinal FROM claims c)`
	linkRanked  = `(SELECT l.*, row_number() OVER (PARTITION BY l.content_id ORDER BY l.id) AS ordinal FROM links l)`
)

// dumpTables is the fixed table order of the L1 dump. Every table of the schema is either here or in
// dumpExcluded (checked by a test), so a later milestone cannot add a table and forget the dump.
var dumpTables = []dumpTable{
	{name: "repositories", query: `SELECT id, git_common_dir, object_format, default_ref, root_commit_oid, remote_url_hash,
		is_shallow, was_shallow, is_partial_clone, promisor_remotes, is_sparse, volume_kind, watch_mode FROM repositories`},
	{name: "worktrees", query: `SELECT path, is_main, head_ref, head_oid, is_locked, is_prunable, agent_hint FROM worktrees`},
	{name: "refs", query: `SELECT name, oid, kind, upstream, is_tracked, last_walked_oid FROM refs`},
	{name: "commits", query: `SELECT oid, parent_oids, tree_oid, author_name, author_email, author_time, committer_time, subject,
		body, trailers, agent_kind, agent_rule, touches_knowledge FROM commits WHERE is_reachable = 1`},
	{name: "commit_files", query: `SELECT c.oid AS commit_oid, f.path, f.old_path, f.status, f.blob_oid, f.old_blob_oid,
		f.lines_added, f.lines_deleted, f.file_kind FROM commit_files f JOIN commits c ON c.id = f.commit_id
		WHERE c.is_reachable = 1`},
	{name: "snapshots", query: `SELECT ` + view("s", "w") + ` AS view, s.kind, s.ref_name, ` + commitOID("s.tip_commit_id") + ` AS tip_oid,
		(SELECT ` + view("b", "bw") + ` FROM snapshots b LEFT JOIN worktrees bw ON bw.id = b.worktree_id WHERE b.id = s.base_snapshot_id) AS base_view,
		` + commitOID("s.merge_base_commit_id") + ` AS merge_base_oid, s.includes_uncommitted, s.is_default,
		s.is_merged_into_default, s.ahead, s.behind, s.state
		FROM snapshots s LEFT JOIN worktrees w ON w.id = s.worktree_id WHERE s.kind <> 'commit'`},
	{name: "snapshot_files", query: `SELECT ` + view("s", "w") + ` AS view, f.path, f.content_oid, f.status, f.file_kind, f.language,
		f.adapter_id, f.byte_size, f.is_ignored_untracked, f.availability FROM snapshot_files f` + snapJoin("f")},
	{name: "contents", query: `SELECT content_oid, adapter_id, adapter_version, byte_size, line_count, word_count, title, title_source,
		first_paragraph, frontmatter, frontmatter_error, normalized_sha256, hex(minhash) AS minhash, simhash, tasks_total,
		tasks_checked, has_mermaid, has_math, structure_features, hedge_density, source_encoding, line_endings, doc_language,
		is_generated, generated_reason, is_lfs_pointer, parse_status FROM contents WHERE content_oid IN ` + reachableOIDs},
	{name: "sections", query: `SELECT c.content_oid, s.ordinal, s.parent_ordinal, s.level, s.heading, s.anchor, s.section_path,
		s.start_line, s.end_line, s.start_byte, s.end_byte, s.word_count, s.body_sha256, s.simhash
		FROM sections s` + contentJoin("s.content_id")},
	{name: "simhash_bands", query: `SELECT c.content_oid, s.ordinal AS section_ordinal, b.band, b.value FROM simhash_bands b
		JOIN sections s ON s.id = b.section_id` + contentJoin("s.content_id")},
	{name: "minhash_bands", query: `SELECT c.content_oid, b.band, b.bucket FROM minhash_bands b` + contentJoin("b.content_id")},
	{name: "links", query: `SELECT c.content_oid, l.ordinal, l.section_ordinal, l.kind, l.raw, l.target_path, l.target_anchor,
		l.is_external, l.context_supersedes, l.line, l.col, l.start_byte, l.end_byte FROM ` + linkRanked + ` l` + contentJoin("l.content_id")},
	{name: "link_resolutions", docCols: []string{"target_doc_id"}, query: `SELECT ` + view("s", "w") + ` AS view, c.content_oid,
		l.ordinal AS link_ordinal, r.status, r.target_doc_id, r.target_file_path, r.target_symbol_key, r.candidates, r.renamed_to
		FROM link_resolutions r` + snapJoin("r") + ` JOIN ` + linkRanked + ` l ON l.id = r.link_id` + contentJoin("l.content_id")},
	{name: "source_parses", query: `SELECT content_oid, language, extractor, symbol_count FROM source_parses WHERE content_oid IN ` + reachableOIDs},
	{name: "code_symbols", query: `SELECT content_oid, name, qualified_name, kind, container, start_line, end_line, signature,
		signature_hash, body_hash, doc_comment, is_exported FROM code_symbols WHERE content_oid IN ` + reachableOIDs},
	{name: "facts", query: `SELECT ` + view("s", "w") + ` AS view, f.key, f.value, f.source_path, f.source_line, f.rule_id
		FROM facts f` + snapJoin("f")},
	{name: "documents", docCols: []string{"id"}, query: `SELECT d.id, ` + commitOID("d.origin_commit_id") + ` AS origin_commit_oid,
		d.origin_path, d.adapter_id, d.lineage_basis, d.created_time, d.created_by_agent FROM documents d`},
	{name: "document_paths", docCols: []string{"doc_id"}, query: `SELECT p.doc_id, p.path, ` + commitOID("p.from_commit_id") + ` AS from_commit_oid,
		` + commitOID("p.to_commit_id") + ` AS to_commit_oid, p.via, p.similarity FROM document_paths p`},
	// The [L2] columns of snapshot_documents (lifecycle_judged, lifecycle_final, lifecycle_final_basis,
	// authority_label, authority_contested, is_session_artifact) belong to the L2 dump.
	{name: "snapshot_documents", docCols: []string{"doc_id"}, query: `SELECT ` + view("s", "w") + ` AS view, d.doc_id, d.path,
		(SELECT content_oid FROM contents WHERE id = d.content_id) AS content_oid, d.status,
		` + commitOID("d.last_changed_commit_id") + ` AS last_changed_commit_oid, d.intent, d.intent_confidence, d.intent_basis,
		d.stance, d.lifecycle_base, d.lifecycle_base_basis, d.diverges_from_default FROM snapshot_documents d` + snapJoin("d")},
	// doc_bursts.ledger_session_id is an [L2] column. A burst's natural key is (branch, started_time, agent_kind).
	{name: "doc_bursts", query: `SELECT branch, started_time, ended_time, agent_kind, doc_count FROM doc_bursts`},
	{name: "revisions", docCols: []string{"doc_id"}, query: `SELECT r.doc_id, c.oid AS commit_oid, r.path, r.old_path, r.change,
		r.content_oid, r.prev_content_oid, r.lines_added, r.lines_deleted, r.sections_added, r.sections_modified,
		r.sections_removed, r.claims_changed, r.tasks_completed, b.branch AS burst_branch, b.started_time AS burst_started_time,
		b.agent_kind AS burst_agent_kind FROM revisions r JOIN commits c ON c.id = r.commit_id
		LEFT JOIN doc_bursts b ON b.id = r.burst_id WHERE c.is_reachable = 1`},
	// The L1 evidence rows (the L2 ones are reached through the findings summary). The snapshot is its view, and a row
	// has no id: the evidence a relationship cites is encoded by evidenceRef.
	{name: "evidence", query: `SELECT CASE WHEN s.id IS NULL THEN NULL ELSE ` + view("s", "w") + ` END AS view, e.rule_id, e.kind, e.path,
		e.content_oid, e.commit_oid, e.symbol_key, e.start_line, e.end_line, e.excerpt, e.detail FROM evidence e
		LEFT JOIN snapshots s ON s.id = e.snapshot_id LEFT JOIN worktrees w ON w.id = s.worktree_id
		WHERE e.layer = 'L1' AND (e.snapshot_id IS NULL OR s.kind <> 'commit')`},
	// relationships.evidence_id is a rowid; evidence_ref is the canonical encoding of the evidence row it names. The L2
	// edges (layer = 'L2') are not dumped.
	{
		name: "relationships", query: `SELECT ` + view("s", "w") + ` AS view, r.src_kind, r.src_id, r.type, r.dst_kind, r.dst_id, r.tier,
		r.confidence, r.rule_id, r.ai_cache_key, ` + evidenceRef("r.evidence_id") + ` AS evidence_ref
		FROM relationships r` + snapJoin("r") + ` WHERE r.layer = 'L1'`,
		fix: func(row map[string]any, n *normaliser) {
			if row["src_kind"] == "doc" {
				row["src_id"] = n.norm(row["src_id"])
			}
			if row["dst_kind"] == "doc" {
				row["dst_id"] = n.norm(row["dst_id"])
			}
		},
	},
	// M5's L1 tables (m5-33). Rowids become natural keys: claims (content oid, claim_key, ordinal), decisions
	// (key, source content oid), subsystems (view, key), entity_members owners by their keys. repo_id columns are not
	// dumped (an index file holds one repository, as for repositories.id). Claims, directives and decisions of content
	// no dumped snapshot or reachable commit refers to stay out, like every content-keyed table.
	{name: "claims", docCols: []string{"doc_id"}, query: `SELECT c.content_oid, cl.doc_id, cl.section_ordinal, cl.claim_key, cl.ordinal,
		cl.value_signature, cl.text, cl.checkable_tokens, cl.assertion, cl.hedge_cues, cl.start_byte, cl.end_byte, cl.quote_prefix,
		cl.quote_suffix, cl.assertion_source, cl.epistemic_label, cl.subject_norm, cl.predicate_norm, cl.object_norm, cl.pattern_key,
		cl.extractor, cl.basis FROM ` + claimRanked + ` cl` + contentJoin("cl.content_id")},
	{name: "epistemic_vocab", query: `SELECT label, maps_to, occurrences, doc_count, adopted, examples FROM epistemic_vocab`},
	// claim_evidence is dumped as each snapshot shows it: an overlay's inherited L1 rows (claims_overlay.go) under
	// the overlay's view, so storing only what differs dumps the same as storing in full. An own row's evidence is
	// always of the row's snapshot, so the evidence ref names the row's view. Only L1 rows: the L2
	// claims.verification@1 rows come from the ledger, and L1 must not depend on it (§15.3 #1, fp-27c).
	{name: "claim_evidence", query: `SELECT c.content_oid, cl.claim_key, cl.ordinal, ` + view("s", "w") + ` AS view,
		` + evidenceRefIn("ce.evidence_id", view("s", "w")) + ` AS evidence_ref, ce.stance, ce.tier, ce.confidence
		FROM ` + allEffectiveClaimEvidence + ` ce JOIN ` + claimRanked + ` cl ON cl.id = ce.claim_id` + contentJoin("cl.content_id") + `
		JOIN evidence ev ON ev.id = ce.evidence_id AND ev.layer = 'L1'
		JOIN snapshots s ON s.id = ce.snapshot_id AND s.kind <> 'commit' LEFT JOIN worktrees w ON w.id = s.worktree_id`},
	{name: "directives", docCols: []string{"doc_id"}, query: `SELECT c.content_oid, d.doc_id, d.directive_key, d.text, d.line, d.modality,
		d.subject, d.subject_tokens, d.scope_glob, d.agents, d.is_absolute, d.origin, d.origin_commit_oid, d.origin_time, d.rule_id
		FROM directives d` + contentJoin("d.content_id")},
	{
		name: "instruction_stacks", query: `SELECT ` + view("s", "w") + ` AS view, k.agent, k.directory, k.stack, k.tokens_est
		FROM instruction_stacks k` + snapJoin("k"),
		fix: func(row map[string]any, n *normaliser) {
			if s, ok := row["stack"].(string); ok {
				row["stack"] = n.text(s)
			}
		},
	},
	// subsystems.coverage and canonical_doc_id are filled after the subsystem engine (coverage is an [L2] placeholder at
	// L1), so they belong to the L2 comparison and are not selected.
	{name: "subsystems", query: `SELECT ` + view("s", "w") + ` AS view, b.key, b.title, b.title_basis, b.kind, b.status, b.root_paths,
		b.manifest_path, b.parent_key, b.source_files, b.source_lines, b.derivation FROM subsystems b` + snapJoin("b")},
	{name: "entity_members", docCols: []string{"member_id"}, query: `SELECT ` + view("s", "w") + ` AS view, m.owner_kind,
		CASE m.owner_kind WHEN 'subsystem' THEN (SELECT key FROM subsystems WHERE id = m.owner_id)
			ELSE (SELECT cluster_key FROM topic_clusters WHERE id = m.owner_id) END AS owner_key,
		m.member_kind, m.member_id, m.weight, m.tier, m.reason FROM entity_members m` + snapJoin("m")},
	{name: "decisions", docCols: []string{"source_doc_id"}, query: `SELECT d.key, c.content_oid AS source_content_oid, d.title, d.question,
		d.status, d.decided_time, d.decided_commit_oid, d.source_kind, d.source_doc_id, d.source_anchor, d.source_path, d.source_line,
		d.context, d.decision_text, d.consequences, d.rationale_quote, d.assumptions, d.superseded_by_key, d.subsystem_key, d.basis,
		d.ai_cache_key FROM decisions d LEFT JOIN contents c ON c.id = d.source_content_id
		WHERE d.source_content_id IS NULL OR c.content_oid IN ` + reachableOIDs},
	{name: "decision_options", query: `SELECT d.key AS decision_key, c.content_oid AS source_content_oid, o.ordinal, o.title, o.outcome,
		o.pros, o.cons, o.reason, o.subject_tokens FROM decision_options o JOIN decisions d ON d.id = o.decision_id
		LEFT JOIN contents c ON c.id = d.source_content_id
		WHERE d.source_content_id IS NULL OR c.content_oid IN ` + reachableOIDs},
	{name: "ideas", docCols: []string{"source_doc_id"}, query: `SELECT i.key, c.content_oid AS source_content_oid, i.title, i.summary,
		i.status, i.source_doc_id, i.source_anchor, i.source_line, i.source_commit_oid, i.reasoning, i.why_not, i.revisit_condition,
		i.related_decision_key, i.subsystem_key, i.related_paths, i.extractor, i.basis, i.ai_cache_key
		FROM ideas i LEFT JOIN contents c ON c.id = i.source_content_id
		WHERE i.source_content_id IS NULL OR c.content_oid IN ` + reachableOIDs},
	{name: "knowledge_visibility", query: `SELECT ` + view("s", "w") + ` AS view, v.entity_kind,
		CASE v.entity_kind WHEN 'decision' THEN (SELECT d.key || '@' || COALESCE((SELECT content_oid FROM contents WHERE id = d.source_content_id), '')
				FROM decisions d WHERE d.id = v.entity_id)
			ELSE (SELECT i.key || '@' || COALESCE((SELECT content_oid FROM contents WHERE id = i.source_content_id), '')
				FROM ideas i WHERE i.id = v.entity_id) END AS entity_key
		FROM knowledge_visibility v` + snapJoin("v")},
	{name: "change_reports", query: `SELECT old_content_oid, new_content_oid, rule_version, report, rewrite_ratio FROM change_reports`},
	{name: "cochange_stats", docCols: []string{"doc_id"}, query: `SELECT doc_id, scope_kind, scope_id, scope_changes, co_updates,
		missed_since_doc_change, p_update, lift, through_commit_oid FROM cochange_stats`},
}

// dumpExcluded lists every table of the index schema that the L1 dump leaves out, with the reason. A table of the
// schema that is in neither this map nor dumpTables fails TestDumpCoversSchema; so does a name here that the schema
// no longer has. The fts_* virtual tables are matched together with their shadow tables.
var dumpExcluded = map[string]string{
	"schema_migrations": "bookkeeping of the migrator, not index content",
	"meta":              "operational key/value store (epoch, versions), not derived data",
	"change_feed":       "the companion's feed, a projection of the index (S4); seq and at are operational",
	"fs_observations":   "plain-folder observations with wall-clock times: an input the clock supplies, not a derived row",
	"section_text":      "projection for full-text search (S2/S3), rebuilt from the sections' bytes",
	"fts_sections":      "full-text projection (S2/S3)",
	"fts_paths":         "full-text projection (S2/S3)",
	"fts_symbols":       "full-text projection (S2/S3)",
	"fts_commits":       "full-text projection (S2/S3)",
	"fts_knowledge":     "full-text projection (S2/S3)",
	"fts_history":       "full-text projection (S2/S3)",

	"commit_attribution": "L2 table: ledger session windows",
	"alignment_items":    "L2 table: docs and code pairs, filled from M4",
	"diagram_assets":     "pre-rendered Mermaid images made on the Mac, not derived by the core",
	"map_layouts":        "v1.1 focused Map layouts, not derived data",

	"claim_evidence_inherited": "how an overlay stores its claim evidence; claim_evidence is dumped as each snapshot shows it",
}

// dumpSummarised lists the L2 tables M4 fills. They are not dumped row by row: Layers L2 writes the findings summary
// (findingsSummary), and these tables are compared through it, so an L2 change that no finding shows is not a byte
// difference. The L1 dump never contains them.
var dumpSummarised = map[string]string{
	"findings":              "the findings summary lists one row per finding: fingerprint, rule, severity, default state",
	"overlay_recomputed":    "the findings summary lists what each snapshot shows, an overlay's inherited findings included",
	"finding_evidence":      "the findings summary lists each finding's evidence refs (kind, ref, path, line)",
	"doc_scores":            "scores reach the comparison through the findings they cause; not encoded for byte equality (PO 2026-11-26, v1 lean)",
	"attention_items":       "Today queue candidates are findings and marks; not encoded for byte equality (PO 2026-11-26)",
	"topic_clusters":        "clusters reach the comparison through the duplicate and family findings; not encoded for byte equality (PO 2026-11-26)",
	"topic_cluster_members": "see topic_clusters",
	"graph_components":      "components reach the comparison through the island findings; not encoded for byte equality (PO 2026-11-26)",
	"islands":               "see graph_components",
	"claim_states":          "M5 L2: state per claim and snapshot; reaches the comparison through the claim findings (PO 2026-11-26)",
	"claim_refutations":     "M5 L2: ledger refutation patterns; compared through refuted_restated findings and ledger_hash",
	"decision_effective":    "M5 L2: accepted registrations; compared through the decision findings and ledger_hash",
	"capsules":              "M5 L2: own golden tests (m5-27); not dumped row by row",
	"briefings":             "M5 L2: own golden tests (m5-28); not dumped row by row",
	"health_reports":        "M5 L2: empty seam until M13 #6; not dumped",
	"system_graphs":         "L2: connections between systems and decision counts; own tests (sys-map-backend), not dumped row by row",
	"decision_watches":      "L2: suggested watches per decision; own tests (dw-01), compared through the tripwire findings and ledger_hash",
	"suppression_matches":   "ledger suppressions: their effect is the ledger_hash of the summary and the findings' state",
	"fingerprint_aliases":   "ledger fingerprints: covered by the ledger_hash of the summary",
}

// DumpDerived implements store.IndexDumper. Layers L1 (the default) dumps the L1 tables row by row; L2 adds the
// findings summary; both give both, L1 first. An unknown layer fails with store.ErrDumpLayer.
func (d *Dumper) DumpDerived(ctx context.Context, w io.Writer, opts store.DumpOptions) (string, error) {
	var l1, l2 bool
	for _, l := range opts.Layers {
		switch l {
		case store.DumpL1:
			l1 = true
		case store.DumpL2:
			l2 = true
		default:
			return "", fmt.Errorf("%w: %q", store.ErrDumpLayer, l)
		}
	}
	if !l1 && !l2 {
		l1 = true
	}
	tx, err := d.db.Readers().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", fmt.Errorf("index: dump: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	n, err := loadNormaliser(ctx, tx)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	out := io.MultiWriter(w, sum)
	layers := `"l1"`
	switch {
	case l1 && l2:
		layers = `"l1","l2"`
	case l2:
		layers = `"l2"`
	}
	if _, err := fmt.Fprintf(out, "{\"dump\":\"plumb-derived\",\"format\":%d,\"layers\":[%s]}\n", DumpFormat, layers); err != nil {
		return "", err
	}
	if l1 {
		for _, t := range dumpTables {
			lines, err := t.lines(ctx, tx, n)
			if err != nil {
				return "", fmt.Errorf("index: dump %s: %w", t.name, err)
			}
			for _, l := range lines {
				if _, err := out.Write(l); err != nil {
					return "", err
				}
			}
		}
	}
	if l2 {
		lines, err := findingsSummary(ctx, tx, n)
		if err != nil {
			return "", fmt.Errorf("index: dump findings summary: %w", err)
		}
		for _, l := range lines {
			if _, err := out.Write(l); err != nil {
				return "", err
			}
		}
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// lines returns the table's rows as sorted JSON lines (each ends in a newline).
func (t dumpTable) lines(ctx context.Context, tx *sql.Tx, n *normaliser) ([][]byte, error) {
	rows, err := tx.QueryContext(ctx, t.query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var lines [][]byte
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			row[c] = vals[i]
		}
		for _, c := range t.docCols {
			row[c] = n.norm(row[c])
		}
		if t.fix != nil {
			t.fix(row, n)
		}
		n.relativise(t.name, row)
		line, err := json.Marshal(map[string]any{"table": t.name, "row": row}, json.Deterministic(true))
		if err != nil {
			return nil, err
		}
		lines = append(lines, append(line, '\n'))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(lines, bytes.Compare)
	return lines, nil
}

// normaliser holds what turns environment-bound values into stable ones: the repository root (paths become
// relative) and the placeholders of provisional document uids.
type normaliser struct {
	root         string
	placeholders map[string]string
}

// loadNormaliser reads the repository root and gives every provisional (p_) document a placeholder derived from its
// origin path. A p_ uid is a hash of the instant a path was first seen, an input that differs between an
// incremental and a cold run (decisions/m3b-20-dump.md); the path does not. The repository id is not an input: an
// index file holds one repository, and the id is allocated at registration (dumpRepoID).
func loadNormaliser(ctx context.Context, tx *sql.Tx) (*normaliser, error) {
	n := &normaliser{placeholders: map[string]string{}}
	switch err := tx.QueryRowContext(ctx, `SELECT root_path FROM repositories LIMIT 1`).Scan(&n.root); {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, fmt.Errorf("index: dump: %w", err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, origin_path FROM documents WHERE id LIKE 'p\_%' ESCAPE '\'`)
	if err != nil {
		return nil, fmt.Errorf("index: dump: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var uid, path string
		if err := rows.Scan(&uid, &path); err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(path))
		n.placeholders[uid] = "p_" + hex.EncodeToString(sum[:])[:20]
	}
	return n, rows.Err()
}

// norm returns the placeholder of a provisional uid, and any other value unchanged.
func (n *normaliser) norm(v any) any {
	if s, ok := v.(string); ok {
		if p, ok := n.placeholders[s]; ok {
			return p
		}
	}
	return v
}

// text replaces every provisional uid inside a JSON text (an instruction stack names documents) by its placeholder.
func (n *normaliser) text(s string) string {
	for uid, p := range n.placeholders {
		s = strings.ReplaceAll(s, uid, p)
	}
	return s
}

// rel makes an absolute path under the repository root relative to it ("." for the root itself).
func (n *normaliser) rel(p string) string {
	if n.root == "" || !filepath.IsAbs(p) {
		return p
	}
	r, err := filepath.Rel(n.root, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return p
	}
	return filepath.ToSlash(r)
}

// relativise rewrites the absolute paths a row carries: a worktree's path, a snapshot's "worktree:<path>" view and
// the common git directory. The repository root itself is never dumped.
func (n *normaliser) relativise(table string, row map[string]any) {
	if s, ok := row["evidence_ref"].(string); ok {
		row["evidence_ref"] = n.relEvidence(s)
	}
	for _, c := range []string{"view", "base_view"} {
		if s, ok := row[c].(string); ok {
			if p, ok := strings.CutPrefix(s, "worktree:"); ok {
				row[c] = "worktree:" + n.rel(p)
			}
		}
	}
	switch table {
	case "worktrees":
		if s, ok := row["path"].(string); ok {
			row["path"] = n.rel(s)
		}
	case "repositories":
		if s, ok := row["git_common_dir"].(string); ok {
			row["git_common_dir"] = n.rel(s)
		}
		row["id"] = dumpRepoID // allocated at registration, not derived from the repository
	}
}

// relView makes the path of a "worktree:<path>" snapshot view relative to the repository root.
func (n *normaliser) relView(v string) string {
	if p, ok := strings.CutPrefix(v, "worktree:"); ok {
		return "worktree:" + n.rel(p)
	}
	return v
}

// dumpRepoID is what the dump writes for the repository's id.
const dumpRepoID = "repo"

// relEvidence makes the "worktree:<path>" view inside an encoded evidence reference relative to the repository root
// (the same rewrite the view columns get), so an index of the same repository at another path dumps the same.
func (n *normaliser) relEvidence(ref string) string {
	if n.root == "" {
		return ref
	}
	const prefix = `"view":"worktree:`
	i := strings.Index(ref, prefix)
	if i < 0 {
		return ref
	}
	start := i + len(prefix)
	end := strings.IndexByte(ref[start:], '"')
	if end < 0 {
		return ref
	}
	return ref[:start] + n.rel(ref[start:start+end]) + ref[start+end:]
}
