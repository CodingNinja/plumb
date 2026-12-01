package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// TestEveryKindListed builds a tiny fixture index from the real schema and checks the audit lists one row of every
// kind of attribution named in design/ideas.ai-curator.md section 1.
func TestEveryKindListed(t *testing.T) {
	schema, err := os.ReadFile("../../backend/internal/store/schema/index/index.sql")
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "index.sqlite")
	d, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`INSERT INTO repositories (id, root_path, default_ref) VALUES ('r', '/fixture', 'main')`,
		`INSERT INTO snapshots (id, repo_id, kind, is_default, state) VALUES (1, 'r', 'branch', 1, 'ready')`,
		`INSERT INTO commits (id, repo_id, oid, parent_oids, tree_oid, author_name, committer_time, subject) VALUES (1, 'r', 'abcdef0123456789', '[]', 't', 'Ann', 1700000000, 'Edit weather doc')`,
		`INSERT INTO contents (id, content_oid, adapter_id, adapter_version, byte_size, line_count, word_count, title, first_paragraph, normalized_sha256, structure_features, parsed_at)
		   VALUES (1, 'c1', 'md', 1, 10, 1, 2, 'Weather', 'This document lists data sources.', 'n1', '{}', 0),
		          (2, 'c2', 'md', 1, 10, 1, 2, 'Old weather', 'Old.', 'n2', '{}', 0)`,
		`INSERT INTO documents (id, repo_id, origin_path, adapter_id) VALUES ('d1', 'r', 'weather/README.md', 'md'), ('d2', 'r', 'weather/old.md', 'md')`,
		`INSERT INTO snapshot_documents (snapshot_id, doc_id, path, content_id, status, last_changed_commit_id, intent, intent_confidence, intent_basis,
		    lifecycle_base, lifecycle_base_basis, authority_label) VALUES
		   (1, 'd1', 'weather/README.md', 1, 'clean', 1, 'readme', 0.9, 'path', 'active', 'path', 'source_of_truth'),
		   (1, 'd2', 'weather/old.md', 2, 'clean', 1, 'other', 0.4, 'structure', 'superseded', 'path', 'superseded')`,
		`INSERT INTO subsystems (id, snapshot_id, key, title, title_basis, kind, status, root_paths, source_files, source_lines, coverage, canonical_doc_id, derivation)
		   VALUES (1, 1, 'weather', 'Weather', 'path', 'directory', 'implemented', '["weather"]', 1, 10, 'thin', 'd1', '{"rule":"dir"}')`,
		`INSERT INTO entity_members (snapshot_id, owner_kind, owner_id, member_kind, member_id, weight, tier, reason) VALUES
		   (1, 'subsystem', 1, 'doc', 'd1', 0.9, 'structural', 'under folder'),
		   (1, 'subsystem', 1, 'file', 'weather/fetch.go', 0.8, 'structural', 'under folder')`,
		`INSERT INTO doc_scores (snapshot_id, doc_id, age_days, baseline_kind, freshness_band, validity, authority, explanation, as_of)
		   VALUES (1, 'd1', 1, 'last_change', 'fresh', 'unknown', 5, '{}', 0)`,
		`INSERT INTO claims (id, content_id, doc_id, claim_key, value_signature, text, checkable_tokens, assertion, start_byte, end_byte, extractor, basis)
		   VALUES (1, 1, 'd1', 'k', 'v', 'Fetch runs hourly', '[]', 'asserted', 0, 5, 'rule', 'observed')`,
		`INSERT INTO alignment_items (id, snapshot_id, kind, claim_id, doc_id, doc_path, code_path, basis, item_key, evidence_hash, rule_id)
		   VALUES (1, 1, 'match', 1, 'd1', 'weather/README.md', 'weather/fetch.go', 'observed', 'i1', 'h', 'r'),
		          (2, 1, 'code_only', NULL, NULL, NULL, 'weather/other.go', 'observed', 'i2', 'h', 'r')`,
		`INSERT INTO links (id, content_id, kind, raw, target_path, is_external, line, col, start_byte, end_byte) VALUES (1, 1, 'path_mention', 'weather/fetch.go', 'weather/fetch.go', 0, 1, 1, 0, 5)`,
		`INSERT INTO link_resolutions (snapshot_id, link_id, status, target_file_path) VALUES (1, 1, 'ok', 'weather/fetch.go')`,
		`INSERT INTO decisions (id, repo_id, key, title, status, source_kind, source_doc_id, subsystem_key, basis) VALUES (1, 'r', 'dec1', 'Use hourly fetch', 'accepted', 'adr', 'd1', 'weather', 'observed')`,
		`INSERT INTO ideas (id, repo_id, key, title, status, source_doc_id, subsystem_key, extractor, basis) VALUES (1, 'r', 'idea1', 'Cache it', 'open_question', 'd1', 'weather', 'rule', 'observed')`,
		`INSERT INTO evidence (id, kind, snapshot_id, path, excerpt, rule_id) VALUES (1, 'link', 1, 'weather/README.md', 'replaces old', 'rule')`,
		`INSERT INTO relationships (snapshot_id, src_kind, src_id, type, dst_kind, dst_id, tier, confidence, rule_id, evidence_id)
		   VALUES (1, 'doc', 'd1', 'SUPERSEDES', 'doc', 'd2', 'direct', 0.9, 'rule', 1),
		          (1, 'doc', 'd1', 'REFERENCES', 'file', 'weather/fetch.go', 'direct', 0.9, 'rule', 1)`,
		`INSERT INTO findings (id, snapshot_id, fingerprint, rule_id, rule_version, category, severity, default_state, subject_kind, subject_id, subject_path, subject_line, title, explanation, evidence_hash, basis, detected_at)
		   VALUES (1, 1, 'fp1', 'rule', 1, 'integrity', 'medium', 'confirmed', 'doc', 'd1', 'weather/README.md', 1, 'Link points at the wrong file', '{}', 'h', 'observed', 0)`,
		`INSERT INTO finding_evidence (finding_id, evidence_id) VALUES (1, 1)`,
		`INSERT INTO topic_clusters (id, snapshot_id, cluster_key, kind, label, canonical_doc_id, explanation) VALUES (1, 1, 'c', 'near_duplicate', 'Weather', 'd1', '{}')`,
		`INSERT INTO topic_cluster_members (cluster_id, doc_id, similarity, role) VALUES (1, 'd1', 1, 'canonical'), (1, 'd2', 0.8, 'duplicate')`,
	}
	for _, s := range stmts {
		if _, err := d.Exec(s); err != nil {
			t.Fatalf("%v\n%s", err, s)
		}
	}
	d.Close()
	a, err := audit(dbPath, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range specs {
		if a.Counts[sp.kind] == 0 {
			t.Errorf("no %s rows in the audit", sp.kind)
		}
	}
	for _, r := range a.Rows {
		if r.Kind == "system_summary" && r.Inputs["describes_the_document_not_the_system"] != true {
			t.Errorf("a paragraph beginning 'This document' should be flagged as describing the document")
		}
	}
}
