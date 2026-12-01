// Command attribution-audit lists every attribution Plumb makes in one repository's index, with the evidence it used,
// so an AI or a person can mark each one right or wrong (design/attribution-audit.md).
//
// It is read only: it opens a private copy of the index database and never writes the data directory.
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	_ "modernc.org/sqlite"
)

// Row is one attribution: Plumb said Subject belongs to / is / points at AttributedTo.
type Row struct {
	Kind         string         `json:"kind"`
	Subject      string         `json:"subject"`
	SubjectPath  string         `json:"subject_path,omitempty"`
	AttributedTo string         `json:"attributed_to"`
	Score        *float64       `json:"score,omitempty"`
	Margin       *float64       `json:"margin,omitempty"`
	Inputs       map[string]any `json:"inputs,omitempty"`
}

// Audit is the whole result written to audit.json.
type Audit struct {
	Repo      string         `json:"repo"`
	Snapshot  int64          `json:"snapshot"`
	Generated string         `json:"generated"`
	Counts    map[string]int `json:"counts"`
	Rows      []Row          `json:"rows"`
}

// spec is one kind of attribution: a query over one snapshot (the only parameter, ?1) whose first five columns are
// subject, subject_path, attributed_to, score, margin; every later column becomes an input named after the column.
type spec struct {
	kind  string
	query string
	post  func(*Row)
	// custom, when set, builds the rows itself (for attributions Plumb works out when it is asked, not when it indexes).
	custom func(d *sql.DB, snap int64) ([]Row, error)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "attribution-audit:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("attribution-audit", flag.ContinueOnError)
	data := fs.String("data", "", "Plumb data directory (read only; a private copy of the index is opened)")
	repo := fs.String("repo", "", "repository id (needed when the data directory holds more than one)")
	db := fs.String("db", "", "an index.sqlite file instead of -data/-repo")
	snap := fs.Int64("snapshot", 0, "snapshot id (default: the repository's default branch)")
	outPath := fs.String("out", "audit.json", "where to write the audit")
	sample := fs.Int("sample", 0, "also write <out>.sample.json with this many evenly spaced rows per kind")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src := *db
	if src == "" {
		var err error
		if src, err = findIndex(*data, *repo); err != nil {
			return err
		}
	}
	a, err := audit(src, *snap)
	if err != nil {
		return err
	}
	if err := writeJSON(*outPath, a); err != nil {
		return err
	}
	if *sample > 0 {
		s := *a
		s.Rows = sampleRows(a.Rows, *sample)
		if err := writeJSON(strings.TrimSuffix(*outPath, ".json")+".sample.json", &s); err != nil {
			return err
		}
	}
	printCounts(out, a, *outPath)
	return nil
}

// findIndex returns the index.sqlite of the one repository in a data directory.
func findIndex(data, repo string) (string, error) {
	if data == "" {
		return "", fmt.Errorf("give -data <data directory> or -db <index.sqlite>")
	}
	if repo != "" {
		return filepath.Join(data, "Repos", repo, "index.sqlite"), nil
	}
	found, _ := filepath.Glob(filepath.Join(data, "Repos", "*", "index.sqlite"))
	if len(found) != 1 {
		return "", fmt.Errorf("%d repositories in %s: choose one with -repo <id>", len(found), data)
	}
	return found[0], nil
}

// copyIndex copies the database (and its write-ahead log, which holds the newest rows) so the original is never opened.
func copyIndex(src string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "attribution-audit-")
	if err != nil {
		return "", nil, err
	}
	dst := filepath.Join(dir, "index.sqlite")
	for _, suffix := range []string{"", "-wal"} {
		b, err := os.ReadFile(src + suffix)
		if err != nil {
			if suffix != "" && os.IsNotExist(err) {
				continue
			}
			os.RemoveAll(dir)
			return "", nil, err
		}
		if err := os.WriteFile(dst+suffix, b, 0o600); err != nil {
			os.RemoveAll(dir)
			return "", nil, err
		}
	}
	return dst, func() { os.RemoveAll(dir) }, nil
}

func audit(src string, snapshot int64) (*Audit, error) {
	path, cleanup, err := copyIndex(src)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	d, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	a := &Audit{Counts: map[string]int{}, Generated: time.Now().UTC().Format(time.RFC3339)}
	q := `SELECT s.id, r.root_path FROM snapshots s JOIN repositories r ON r.id = s.repo_id WHERE s.id = ?1`
	if snapshot == 0 {
		q = `SELECT s.id, r.root_path FROM snapshots s JOIN repositories r ON r.id = s.repo_id WHERE s.is_default = 1`
	}
	if err := d.QueryRow(q, snapshot).Scan(&a.Snapshot, &a.Repo); err != nil {
		return nil, fmt.Errorf("no snapshot to audit: %w", err)
	}
	for _, sp := range specs {
		rows, err := collect(d, a.Snapshot, sp)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sp.kind, err)
		}
		a.Counts[sp.kind] = len(rows)
		a.Rows = append(a.Rows, rows...)
	}
	return a, nil
}

func collect(d *sql.DB, snap int64, sp spec) ([]Row, error) {
	if sp.custom != nil {
		return sp.custom(d, snap)
	}
	rs, err := d.Query(sp.query, snap)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	var out []Row
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{Kind: sp.kind, Subject: str(vals[0]), SubjectPath: str(vals[1]), AttributedTo: str(vals[2]),
			Score: num(vals[3]), Margin: num(vals[4]), Inputs: map[string]any{}}
		for i := 5; i < len(cols); i++ {
			if vals[i] != nil {
				if b, ok := vals[i].([]byte); ok {
					vals[i] = string(b)
				}
				r.Inputs[cols[i]] = vals[i]
			}
		}
		if sp.post != nil {
			sp.post(&r)
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func num(v any) *float64 {
	var f float64
	switch x := v.(type) {
	case int64:
		f = float64(x)
	case float64:
		f = x
	default:
		return nil
	}
	return &f
}

// sampleRows keeps n evenly spaced rows of each kind (all of them when there are fewer).
func sampleRows(rows []Row, n int) []Row {
	by := map[string][]Row{}
	var kinds []string
	for _, r := range rows {
		if _, ok := by[r.Kind]; !ok {
			kinds = append(kinds, r.Kind)
		}
		by[r.Kind] = append(by[r.Kind], r)
	}
	var out []Row
	for _, k := range kinds {
		rs := by[k]
		if len(rs) <= n {
			out = append(out, rs...)
			continue
		}
		for i := 0; i < n; i++ {
			out = append(out, rs[i*len(rs)/n])
		}
	}
	return out
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func printCounts(w io.Writer, a *Audit, outPath string) {
	fmt.Fprintf(w, "Repository %s, snapshot %d\n", a.Repo, a.Snapshot)
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "KIND\tROWS")
	kinds := make([]string, 0, len(a.Counts))
	for k := range a.Counts {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		fmt.Fprintf(tw, "%s\t%d\n", k, a.Counts[k])
	}
	tw.Flush()
	fmt.Fprintf(w, "Written to %s (%d rows)\n", outPath, len(a.Rows))
}

// descriptive matches a paragraph that talks about the document itself ("This document lists...").
var descriptive = regexp.MustCompile(`(?i)^\s*(this|the)\s+(document|doc|file|page|readme|section|note)\b`)

// rootFlags records whether path sits under one of the system's folders (the JSON list in the system_folders input).
func rootFlags(r *Row, path string) {
	rootsKey := "system_folders"
	var roots []string
	if s, ok := r.Inputs[rootsKey].(string); ok {
		_ = json.Unmarshal([]byte(s), &roots)
	}
	under := false
	for _, root := range roots {
		if root == "." || root == "" || strings.HasPrefix(path, strings.TrimSuffix(root, "/")+"/") {
			under = true
		}
	}
	r.Inputs["document_under_system_folder"] = under
}

var specs = []spec{
	{kind: "system_source_of_truth", custom: func(d *sql.DB, snap int64) ([]Row, error) { return sourceRows(d, snap, false) }},
	{kind: "system_summary", custom: func(d *sql.DB, snap int64) ([]Row, error) { return sourceRows(d, snap, true) }},
	{kind: "doc_to_system", query: `
SELECT sd.path, sd.path, s.key, em.weight,
  em.weight - COALESCE((SELECT max(e2.weight) FROM entity_members e2 WHERE e2.snapshot_id = em.snapshot_id
    AND e2.owner_kind = 'subsystem' AND e2.member_kind = 'doc' AND e2.member_id = em.member_id AND e2.owner_id <> em.owner_id), 0),
  em.tier AS tier, em.reason AS reason, s.title AS system_title, s.root_paths AS system_folders,
  sd.intent AS doc_kind, (SELECT count(*) FROM entity_members e3 WHERE e3.snapshot_id = em.snapshot_id
    AND e3.owner_kind = 'subsystem' AND e3.member_kind = 'doc' AND e3.member_id = em.member_id) AS systems_claiming_it
FROM entity_members em
JOIN subsystems s ON s.id = em.owner_id AND s.snapshot_id = em.snapshot_id
JOIN snapshot_documents sd ON sd.snapshot_id = em.snapshot_id AND sd.doc_id = em.member_id
WHERE em.snapshot_id = ?1 AND em.owner_kind = 'subsystem' AND em.member_kind = 'doc' ORDER BY sd.path, s.key`,
		post: func(r *Row) { rootFlags(r, r.SubjectPath) }},
	{kind: "doc_kind", query: `
SELECT sd.path, sd.path, sd.intent, sd.intent_confidence, NULL,
  sd.intent_basis AS basis, sd.stance AS stance, c.title AS title, c.title_source AS title_source,
  substr(c.first_paragraph, 1, 200) AS opening
FROM snapshot_documents sd JOIN contents c ON c.id = sd.content_id
WHERE sd.snapshot_id = ?1 ORDER BY sd.path`},
	{kind: "claim_to_code", query: `
SELECT substr(c.text, 1, 240), ai.doc_path, COALESCE(ai.code_path, '') || COALESCE('#' || ai.symbol_key, ''), NULL, NULL,
  ai.kind AS match_kind, ai.basis AS basis, ai.rule_id AS rule, ai.doc_value AS doc_value, ai.code_value AS code_value,
  c.checkable_tokens AS checkable_tokens, c.assertion AS assertion, ai.code_start_line AS code_line
FROM alignment_items ai LEFT JOIN claims c ON c.id = ai.claim_id
WHERE ai.snapshot_id = ?1 AND ai.claim_id IS NOT NULL ORDER BY ai.doc_path, ai.id`},
	{kind: "code_without_doc", query: `
SELECT COALESCE(ai.symbol_key, ai.code_path), ai.code_path, 'no document describes it', NULL, NULL,
  ai.basis AS basis, ai.rule_id AS rule, ai.code_start_line AS code_line
FROM alignment_items ai WHERE ai.snapshot_id = ?1 AND ai.claim_id IS NULL ORDER BY ai.code_path, ai.id`},
	{kind: "doc_to_code", query: `
SELECT sd.path, sd.path, rel.dst_kind || ' ' || rel.dst_id, rel.confidence, NULL,
  rel.type AS relation, rel.tier AS tier, rel.rule_id AS rule, e.kind AS evidence_kind, e.excerpt AS evidence, e.start_line AS line
FROM relationships rel
JOIN snapshot_documents sd ON sd.snapshot_id = rel.snapshot_id AND sd.doc_id = rel.src_id
LEFT JOIN evidence e ON e.id = rel.evidence_id
WHERE rel.snapshot_id = ?1 AND rel.src_kind = 'doc' AND rel.dst_kind IN ('file','symbol','api_op','config_key','test')
ORDER BY sd.path, rel.id`},
	{kind: "mention_to_target", query: `
SELECT l.raw, sd.path, COALESCE(lr.target_file_path, lr.target_symbol_key, lr.target_doc_id, ''), NULL, NULL,
  l.kind AS link_kind, lr.status AS status, lr.candidates AS other_candidates, l.line AS line
FROM link_resolutions lr
JOIN links l ON l.id = lr.link_id
JOIN snapshot_documents sd ON sd.snapshot_id = lr.snapshot_id AND sd.content_id = l.content_id
WHERE lr.snapshot_id = ?1 AND l.is_external = 0
  AND l.kind IN ('path_mention','symbol_mention','command_mention','wikilink','import')
ORDER BY sd.path, l.id`},
	{kind: "finding_to_target", query: `
SELECT f.title, COALESCE(f.subject_path, ''), f.subject_kind || ' ' || f.subject_id, NULL, NULL,
  f.rule_id AS rule, f.category AS category, f.severity AS severity, f.basis AS basis, f.subject_line AS line,
  (SELECT group_concat(COALESCE(e.path, '') || ': ' || COALESCE(e.excerpt, e.kind), ' | ') FROM finding_evidence fe
    JOIN evidence e ON e.id = fe.evidence_id WHERE fe.finding_id = f.id) AS evidence
FROM findings f
WHERE f.snapshot_id = ?1 ORDER BY f.subject_path, f.id`},
	{kind: "decision_to_system", query: `
SELECT d.title, COALESCE(d.source_path, ''), d.subsystem_key, NULL, NULL,
  d.status AS status, d.source_kind AS source_kind, d.basis AS basis, d.source_doc_id AS source_doc_id,
  substr(COALESCE(d.decision_text, d.context, ''), 1, 240) AS text
FROM decisions d JOIN repositories r ON r.id = d.repo_id JOIN snapshots s ON s.repo_id = r.id AND s.id = ?1
WHERE d.subsystem_key IS NOT NULL AND (d.source_doc_id IS NULL OR EXISTS (SELECT 1 FROM snapshot_documents sd
  WHERE sd.snapshot_id = s.id AND sd.doc_id = d.source_doc_id)) ORDER BY d.key`},
	{kind: "decision_to_doc", query: `
SELECT d.title, sd.path, sd.path, NULL, NULL,
  d.status AS status, d.source_kind AS source_kind, d.basis AS basis, d.source_anchor AS anchor,
  substr(COALESCE(d.decision_text, d.context, ''), 1, 240) AS text
FROM decisions d JOIN snapshot_documents sd ON sd.snapshot_id = ?1 AND sd.doc_id = d.source_doc_id ORDER BY d.key`},
	{kind: "idea_to_system", query: `
SELECT i.title, '', i.subsystem_key, NULL, NULL,
  i.status AS status, i.extractor AS extractor, i.basis AS basis, i.related_paths AS related_paths,
  substr(COALESCE(i.summary, i.reasoning, ''), 1, 240) AS text
FROM ideas i JOIN snapshots s ON s.repo_id = i.repo_id AND s.id = ?1
WHERE i.subsystem_key IS NOT NULL AND (i.source_doc_id IS NULL OR EXISTS (SELECT 1 FROM snapshot_documents sd
  WHERE sd.snapshot_id = s.id AND sd.doc_id = i.source_doc_id)) ORDER BY i.key`},
	{kind: "idea_to_doc", query: `
SELECT i.title, sd.path, sd.path, NULL, NULL,
  i.status AS status, i.extractor AS extractor, i.basis AS basis, i.source_anchor AS anchor,
  substr(COALESCE(i.summary, i.reasoning, ''), 1, 240) AS text
FROM ideas i JOIN snapshot_documents sd ON sd.snapshot_id = ?1 AND sd.doc_id = i.source_doc_id ORDER BY i.key`},
	{kind: "code_file_to_system", query: `
SELECT em.member_id, em.member_id, s.key, em.weight,
  em.weight - COALESCE((SELECT max(e2.weight) FROM entity_members e2 WHERE e2.snapshot_id = em.snapshot_id
    AND e2.owner_kind = 'subsystem' AND e2.member_kind = 'file' AND e2.member_id = em.member_id AND e2.owner_id <> em.owner_id), 0),
  em.tier AS tier, em.reason AS reason, s.title AS system_title, s.root_paths AS system_folders
FROM entity_members em JOIN subsystems s ON s.id = em.owner_id AND s.snapshot_id = em.snapshot_id
WHERE em.snapshot_id = ?1 AND em.owner_kind = 'subsystem' AND em.member_kind = 'file' ORDER BY em.member_id, s.key`,
		post: func(r *Row) { rootFlags(r, r.SubjectPath) }},
	{kind: "doc_authority", query: `
SELECT sd.path, sd.path, sd.authority_label || '/' || COALESCE(sd.lifecycle_final, sd.lifecycle_base), ds.authority, NULL,
  sd.authority_contested AS contested, sd.lifecycle_base AS lifecycle_base, sd.lifecycle_base_basis AS lifecycle_basis,
  sd.lifecycle_final_basis AS final_basis, sd.stance AS stance, sd.intent AS doc_kind, ds.authority_rank AS authority_rank,
  ds.freshness_band AS freshness
FROM snapshot_documents sd LEFT JOIN doc_scores ds ON ds.snapshot_id = sd.snapshot_id AND ds.doc_id = sd.doc_id
WHERE sd.snapshot_id = ?1 AND sd.authority_label IS NOT NULL ORDER BY sd.path`},
	{kind: "doc_supersedes", query: `
SELECT a.path, a.path, b.path, rel.confidence, NULL,
  rel.type AS relation, rel.tier AS tier, rel.rule_id AS rule, e.excerpt AS evidence, e.path AS evidence_path
FROM relationships rel
JOIN snapshot_documents a ON a.snapshot_id = rel.snapshot_id AND a.doc_id = rel.src_id
JOIN snapshot_documents b ON b.snapshot_id = rel.snapshot_id AND b.doc_id = rel.dst_id
LEFT JOIN evidence e ON e.id = rel.evidence_id
WHERE rel.snapshot_id = ?1 AND rel.src_kind = 'doc' AND rel.dst_kind = 'doc' AND rel.type IN ('SUPERSEDES','DUPLICATES')
ORDER BY a.path, b.path`},
	{kind: "doc_same_as", query: `
SELECT a.path, a.path, b.path, m.similarity, NULL,
  tc.kind AS cluster_kind, m.role AS role, tc.label AS cluster_label, tc.authority_gap AS authority_gap
FROM topic_cluster_members m
JOIN topic_clusters tc ON tc.id = m.cluster_id
JOIN snapshot_documents a ON a.snapshot_id = tc.snapshot_id AND a.doc_id = m.doc_id
JOIN snapshot_documents b ON b.snapshot_id = tc.snapshot_id AND b.doc_id = tc.canonical_doc_id
WHERE tc.snapshot_id = ?1 AND m.doc_id <> tc.canonical_doc_id ORDER BY a.path`},
	{kind: "last_changed", query: `
SELECT sd.path, sd.path, substr(cm.oid, 1, 10) || ' ' || cm.subject, NULL, NULL,
  sd.status AS status, cm.author_name AS author, cm.committer_time AS committed_at, cm.agent_kind AS agent_kind,
  ds.baseline_kind AS freshness_baseline, ds.freshness_band AS freshness, ds.age_days AS age_days
FROM snapshot_documents sd JOIN commits cm ON cm.id = sd.last_changed_commit_id
LEFT JOIN doc_scores ds ON ds.snapshot_id = sd.snapshot_id AND ds.doc_id = sd.doc_id
WHERE sd.snapshot_id = ?1 ORDER BY sd.path`},
}
