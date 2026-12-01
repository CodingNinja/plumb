package engine

import (
	"slices"
	"strings"
)

// The tables Validate treats specially.
const (
	// EvidenceTable and RelationshipsTable are the shared graph tables: several engines write their columns, each
	// owning only the rows that carry one of its rule ids and its layer (§8.6).
	EvidenceTable      = "evidence"
	RelationshipsTable = "relationships"
	// LedgerTable is the virtual table of the ledger snapshot (§10.0 LedgerSnapshot): an L2 engine that reads
	// ledger rows declares "ledger.<row kind>" (for example "ledger.finding_states"). Only L2 engines may read it
	// and no engine writes it.
	LedgerTable = "ledger"
)

// Shared reports whether c is a column of a shared graph table (evidence, relationships).
func (c Column) Shared() bool {
	t := c.Table()
	return t == EvidenceTable || t == RelationshipsTable
}

// ColumnSet is a set of columns.
type ColumnSet map[Column]struct{}

// NewColumnSet returns the set of cols.
func NewColumnSet(cols ...Column) ColumnSet {
	s := make(ColumnSet, len(cols))
	for _, c := range cols {
		s[c] = struct{}{}
	}
	return s
}

// Has reports whether c is in s.
func (s ColumnSet) Has(c Column) bool {
	_, ok := s[c]
	return ok
}

// Sorted returns the columns of s in ascending order.
func (s ColumnSet) Sorted() []Column {
	out := make([]Column, 0, len(s))
	for c := range s {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// inputColumns are the index.sqlite columns the M3b passes fill before derivation (S1-S5): every engine may read
// them without an earlier writer, and no engine may write them (relationships rows are owned per rule: M3b writes
// the lineage rule's rows, engines their own). Excluded on purpose (decisions/m4-03-dag-validation.md): the
// diagnostic columns that the rebuild-identity hash skips (parsed_at, parse_ms, indexed_at, last_used_at,
// last_reconciled_at), the bookkeeping counters and watcher state (generation, fsevents_*), and the
// snapshot_documents columns that M4's own engines write (intent, stance, lifecycle_*, authority_*). The schema
// test checks that every column listed here exists in index.sql and is not [L2].
var inputColumns = [...]string{
	"repositories: id root_path git_common_dir object_format default_ref root_commit_oid remote_url_hash " +
		"is_shallow was_shallow is_partial_clone promisor_remotes is_sparse volume_kind watch_mode",
	"worktrees: id repo_id path is_main head_ref head_oid is_locked is_prunable",
	"refs: repo_id name oid kind upstream",
	"commits: id repo_id oid parent_oids tree_oid author_name author_email author_time committer_time subject body " +
		"trailers agent_kind agent_rule touches_knowledge is_reachable",
	"commit_files: commit_id path old_path status blob_oid old_blob_oid lines_added lines_deleted file_kind",
	"snapshots: id repo_id kind ref_name worktree_id tip_commit_id base_snapshot_id merge_base_commit_id " +
		"includes_uncommitted is_default is_merged_into_default ahead behind state",
	"snapshot_files: snapshot_id path content_oid status file_kind language adapter_id byte_size " +
		"is_ignored_untracked availability",
	"contents: id content_oid adapter_id adapter_version byte_size line_count word_count title title_source " +
		"first_paragraph frontmatter frontmatter_error normalized_sha256 minhash simhash tasks_total tasks_checked " +
		"has_mermaid has_math structure_features hedge_density source_encoding line_endings doc_language " +
		"is_generated generated_reason is_lfs_pointer parse_status",
	"sections: id content_id ordinal parent_ordinal level heading anchor section_path start_line end_line " +
		"start_byte end_byte word_count body_sha256 simhash",
	"simhash_bands: band value section_id",
	"minhash_bands: band bucket content_id",
	"documents: id repo_id origin_commit_id origin_path adapter_id lineage_basis created_time created_by_agent",
	"document_paths: doc_id path from_commit_id to_commit_id via similarity",
	"snapshot_documents: snapshot_id doc_id path content_id status last_changed_commit_id diverges_from_default",
	"doc_bursts: id repo_id started_time ended_time agent_kind branch doc_count",
	"revisions: id doc_id commit_id path old_path change content_oid prev_content_oid lines_added lines_deleted " +
		"sections_added sections_modified sections_removed tasks_completed burst_id",
	"links: id content_id section_ordinal kind raw target_path target_anchor is_external context_supersedes line " +
		"col start_byte end_byte",
	"link_resolutions: snapshot_id link_id status target_doc_id target_file_path target_symbol_key candidates " +
		"renamed_to",
	"source_parses: content_oid language extractor symbol_count",
	"code_symbols: id content_oid name qualified_name kind container start_line end_line signature " +
		"signature_hash body_hash doc_comment is_exported",
	"facts: snapshot_id key value source_path source_line rule_id",
	"relationships: id snapshot_id src_kind src_id type dst_kind dst_id tier confidence rule_id layer",
}

// InputColumns returns the columns the M3b passes fill (a fresh set each call).
func InputColumns() ColumnSet {
	return NewColumnSet(expandColumns(inputColumns[:])...)
}

// l2Tables are the wholly [L2] tables of index.sql: the header's list plus the tables whose CREATE line is tagged
// [L2]. Every column of them is L2 except those in l1ColumnsOfL2Tables.
var l2Tables = [...]string{
	"alignment_items", "attention_items", "briefings", "capsules", "claim_refutations", "claim_states",
	"commit_attribution", "decision_effective", "doc_scores", "finding_evidence", "findings", "fingerprint_aliases",
	"graph_components", "health_reports", "islands", "suppression_matches", "system_graphs", "topic_cluster_members", "topic_clusters",
	"decision_watches",
}

// l1ColumnsOfL2Tables are the L1 columns of otherwise [L2] tables ("doc_scores (except completion)").
var l1ColumnsOfL2Tables = [...]Column{"doc_scores.completion"}

// l2Columns are the columns tagged [L2] in tables that are otherwise L1.
var l2Columns = [...]Column{
	"doc_bursts.ledger_session_id",
	"snapshot_documents.authority_contested",
	"snapshot_documents.authority_label",
	"snapshot_documents.is_session_artifact",
	"snapshot_documents.lifecycle_final",
	"snapshot_documents.lifecycle_final_basis",
	"snapshot_documents.lifecycle_judged",
	"subsystems.coverage",
}

// IsL2 reports whether c is an [L2] column of index.sql (recomputed whenever ledger_hash or as_of changes). The
// virtual candidates and ledger columns are not index columns: Validate handles them separately.
func IsL2(c Column) bool {
	if slices.Contains(l2Columns[:], c) {
		return true
	}
	return slices.Contains(l2Tables[:], c.Table()) && !slices.Contains(l1ColumnsOfL2Tables[:], c)
}

// expandColumns turns "table: col col ..." lines into columns.
func expandColumns(lines []string) []Column {
	var out []Column
	for _, l := range lines {
		table, cols, _ := strings.Cut(l, ":")
		for c := range strings.FieldsSeq(cols) {
			out = append(out, Column(table+"."+c))
		}
	}
	return out
}
