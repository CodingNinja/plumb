// Package index holds the v1 schema of index.sqlite: APP_DESIGN section 9.2 copied verbatim from the spec (index.sql),
// the AM1 deviations marked in it, and the S42 column classes (index.classes).
//
// index.sqlite is derived and epoch-based (section 9.1): when meta.schema_epoch differs from Epoch the index is rebuilt
// into a fresh file. 0001_init never changes; later steps are small forward-only additions (0002_links_content, 0003_link_resolutions_target, 0004_content_fk_indexes, 0005_fk_child_indexes, 0006_overlay_recomputed,
// 0007_claim_evidence_inherited, 0008_system_graphs, 0009_decision_watches, 0010_section_text_fts_sync). The change_feed table is the S4
// outbox; the FTS5 tables are S2/S3 projections (see the comments in index.sql).
package index

import (
	"embed"
	"fmt"

	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

// Epoch is the schema epoch this build writes to meta.schema_epoch. A different value in an existing index means
// rebuild into index.sqlite.building and swap, not migrate. Epoch 2: links.target_path holds the target as written,
// not resolved against the document's directory (decisions/m3b-27-path-independent-content.md), so an epoch-1 index
// is rebuilt rather than read with the new meaning. Epoch 3: decisions_visible and ideas_visible also cover source
// files and overlay snapshots (decisions/b2-07-knowledge-screens.md), so decisions and ideas found in source comments
// show; the views live in 0001_init, so an epoch-2 index is rebuilt rather than migrated (the index is derived).
const Epoch = 3

// SchemaVersion is the logical schema version (S13): the number of migrations Migrations returns.
const SchemaVersion = 10

//go:embed index.sql index.classes
var files embed.FS

// Migrations returns the ordered migrations for index.sqlite. v1 creates the section 9.2 schema and records
// meta.schema_epoch.
func Migrations() []migrate.Migration {
	b, err := files.ReadFile("index.sql")
	if err != nil {
		panic(err) // embedded at build time: cannot fail
	}
	return []migrate.Migration{{
		Name: "0001_init",
		SQL:  string(b) + fmt.Sprintf("\nINSERT INTO meta(key, value) VALUES ('schema_epoch', '%d');\n", Epoch),
	}, {
		// Every per-content link read and the delete of a re-extraction go through links.content_id, which section
		// 9.2 does not index (decisions/m3b-03-content-store.md).
		Name: "0002_links_content",
		SQL:  "CREATE INDEX IF NOT EXISTS links_content ON links(content_id);\n",
	}, {
		// Reverse invalidation ("which documents link to this path") reads the resolved target of each snapshot,
		// case-insensitively so that a case_mismatch resolution is found from the path as written
		// (decisions/m3b-27-path-independent-content.md).
		Name: "0003_link_resolutions_target",
		SQL: "CREATE INDEX IF NOT EXISTS link_resolutions_target ON " +
			"link_resolutions(snapshot_id, target_file_path COLLATE NOCASE);\n",
	}, {
		// Every child row that cascades from contents (or from sections and links) gets an index on its parent
		// key, so deleting a content (re-extraction, DropUnreferenced) never scans those tables in full
		// (decisions/m3b-27-path-independent-content.md, decisions/lead-20-generated-docs-hang.md).
		Name: "0004_content_fk_indexes",
		SQL: "CREATE INDEX IF NOT EXISTS minhash_bands_content ON minhash_bands(content_id);\n" +
			"CREATE INDEX IF NOT EXISTS simhash_bands_section ON simhash_bands(section_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshot_documents_content ON snapshot_documents(content_id);\n" +
			"CREATE INDEX IF NOT EXISTS link_resolutions_link ON link_resolutions(link_id);\n" +
			"CREATE INDEX IF NOT EXISTS claims_content ON claims(content_id);\n" +
			"CREATE INDEX IF NOT EXISTS directives_content ON directives(content_id);\n" +
			"CREATE INDEX IF NOT EXISTS decisions_source_content ON decisions(source_content_id);\n" +
			"CREATE INDEX IF NOT EXISTS ideas_source_content ON ideas(source_content_id);\n",
	}, {
		// Every foreign key's child columns lead an index, so deleting or re-keying a parent row (evidence, snapshots,
		// documents, claims, commits) never scans the child table in full: with foreign_keys=ON each DELETE FROM
		// evidence otherwise scanned finding_evidence and relationships, quadratic in the rows indexed
		// (decisions/lead-76-fk-child-indexes.md; TestEveryForeignKeyChildIsIndexed keeps it so).
		Name: "0005_fk_child_indexes",
		SQL: "CREATE INDEX IF NOT EXISTS finding_evidence_evidence_id ON finding_evidence(evidence_id);\n" +
			"CREATE INDEX IF NOT EXISTS relationships_evidence_id ON relationships(evidence_id);\n" +
			"CREATE INDEX IF NOT EXISTS claim_evidence_evidence_id ON claim_evidence(evidence_id);\n" +
			"CREATE INDEX IF NOT EXISTS claim_evidence_snapshot_id ON claim_evidence(snapshot_id);\n" +
			"CREATE INDEX IF NOT EXISTS alignment_items_evidence_id ON alignment_items(evidence_id);\n" +
			"CREATE INDEX IF NOT EXISTS alignment_items_claim_id ON alignment_items(claim_id);\n" +
			"CREATE INDEX IF NOT EXISTS claim_refutations_claim_id ON claim_refutations(claim_id);\n" +
			"CREATE INDEX IF NOT EXISTS claim_states_snapshot_id ON claim_states(snapshot_id);\n" +
			"CREATE INDEX IF NOT EXISTS evidence_snapshot_id ON evidence(snapshot_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshot_documents_doc_id ON snapshot_documents(doc_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshot_documents_last_changed_commit_id ON snapshot_documents(last_changed_commit_id);\n" +
			"CREATE INDEX IF NOT EXISTS doc_scores_doc_id ON doc_scores(doc_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshots_repo_id ON snapshots(repo_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshots_worktree_id ON snapshots(worktree_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshots_base_snapshot_id ON snapshots(base_snapshot_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshots_tip_commit_id ON snapshots(tip_commit_id);\n" +
			"CREATE INDEX IF NOT EXISTS snapshots_merge_base_commit_id ON snapshots(merge_base_commit_id);\n" +
			"CREATE INDEX IF NOT EXISTS documents_repo_id ON documents(repo_id);\n" +
			"CREATE INDEX IF NOT EXISTS documents_origin_commit_id ON documents(origin_commit_id);\n" +
			"CREATE INDEX IF NOT EXISTS document_paths_from_commit_id ON document_paths(from_commit_id);\n" +
			"CREATE INDEX IF NOT EXISTS document_paths_to_commit_id ON document_paths(to_commit_id);\n" +
			"CREATE INDEX IF NOT EXISTS revisions_burst_id ON revisions(burst_id);\n",
	}, {
		// An overlay snapshot stores only the findings that differ from its base's and reads the rest through
		// (§10.2: inherited by fingerprint). overlay_recomputed names the subjects whose findings the overlay holds
		// itself, so readers hide the base's findings about them (decisions/lead-77-overlay-derive-reuse.md).
		// Subject kinds are TEXT checked by the Go store (lessons rule 14); the primary key leads with snapshot_id,
		// so the foreign key is indexed.
		Name: "0006_overlay_recomputed",
		SQL: "CREATE TABLE IF NOT EXISTS overlay_recomputed (\n" +
			"  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,\n" +
			"  subject_kind TEXT NOT NULL,\n" +
			"  subject_id TEXT NOT NULL,\n" +
			"  PRIMARY KEY (snapshot_id, subject_kind, subject_id)\n" +
			") STRICT, WITHOUT ROWID;\n",
	}, {
		// An overlay snapshot whose L1 evidence for a claim equals its base's stores no evidence rows for it, only a
		// claim_evidence_inherited row, and reads the base's rows (decisions/b2-15-claim-evidence-cold.md). A base
		// that changes such rows first copies them into the overlay, so an overlay always shows what was last
		// written for it. Existing overlays have no inherited rows: they read their own rows, as before. Both foreign
		// keys lead an index.
		Name: "0007_claim_evidence_inherited",
		SQL: "CREATE TABLE IF NOT EXISTS claim_evidence_inherited (\n" +
			"  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,\n" +
			"  claim_id INTEGER NOT NULL REFERENCES claims(id) ON DELETE CASCADE,\n" +
			"  PRIMARY KEY (snapshot_id, claim_id)\n" +
			") STRICT, WITHOUT ROWID;\n" +
			"CREATE INDEX IF NOT EXISTS claim_evidence_inherited_claim_id ON claim_evidence_inherited(claim_id);\n",
	}, {
		// The connections between a snapshot's systems and the decision count of each system, computed while deriving
		// (L2, one row per snapshot; decisions/sys-map-backend.md). No row means "not computed yet", a row with no
		// connections means "none found". The primary key leads with snapshot_id, so the foreign key is indexed.
		Name: "0008_system_graphs",
		SQL: "CREATE TABLE IF NOT EXISTS system_graphs (\n" +
			"  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,\n" +
			"  graph TEXT NOT NULL,\n" +
			"  decision_counts TEXT NOT NULL,\n" +
			"  built_at INTEGER NOT NULL,\n" +
			"  PRIMARY KEY (snapshot_id)\n" +
			") STRICT, WITHOUT ROWID;\n",
	}, {
		// The watches Plumb suggests for each decision, derived while deriving (L2, from the decision's rejected and
		// deferred options; decisions/dw-01-watches.md). The effective set (these, minus what a person switched off,
		// plus what a person added) is made when read, from the ledger. The primary key leads with snapshot_id, so
		// the foreign key is indexed.
		Name: "0009_decision_watches",
		SQL: "CREATE TABLE IF NOT EXISTS decision_watches (\n" +
			"  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,\n" +
			"  decision_key TEXT NOT NULL,\n" +
			"  watch_id TEXT NOT NULL,\n" +
			"  ordinal INTEGER NOT NULL,\n" +
			"  kind TEXT NOT NULL,\n" +
			"  pattern TEXT NOT NULL,\n" +
			"  text TEXT NOT NULL,\n" +
			"  PRIMARY KEY (snapshot_id, decision_key, watch_id)\n" +
			") STRICT, WITHOUT ROWID;\n",
	}, {
		// fts_sections is an external-content FTS5 table over section_text, so it must be told every row that
		// leaves section_text. Re-extracting or dropping a content deletes its sections, and the delete cascades to
		// section_text behind the projection's back: the FTS entries stayed, and any query that read one (snippet)
		// failed with SQLITE_CORRUPT_VTAB, "database disk image is malformed" (decisions/search-fts-orphans.md).
		// The trigger forgets each row as it goes, cascade or not; the rebuild repairs indexes that already hold
		// such entries, and fts_paths loses the rows of contents that are gone.
		Name: "0010_section_text_fts_sync",
		SQL: "CREATE TRIGGER IF NOT EXISTS section_text_fts_delete AFTER DELETE ON section_text BEGIN\n" +
			"  INSERT INTO fts_sections(fts_sections, rowid, title, heading, body, path)\n" +
			"    VALUES ('delete', OLD.section_id, OLD.title, OLD.heading, OLD.body, OLD.path);\n" +
			"END;\n" +
			"INSERT INTO fts_sections(fts_sections) VALUES ('rebuild');\n" +
			"DELETE FROM fts_paths WHERE rowid NOT IN (SELECT id FROM contents);\n",
	}}
}

// Classes returns the S42 class of every column of the migrated schema, including schema_migrations.
func Classes() (classify.Tags, error) { return classify.Parse(files, "index.classes") }
