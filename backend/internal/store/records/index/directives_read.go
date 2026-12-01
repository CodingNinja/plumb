package index

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

const (
	listDirectivesOfDoc = "directives_of_doc"
	listDirectives      = "directives"
	listStacks          = "instruction_stacks"
)

// readSnapshotID resolves a snapshot for a reader, or fails with ErrNotFound.
func readSnapshotID(ctx context.Context, db *sql.DB, repo string, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return db.QueryRowContext(ctx, q, a...) }, repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	return s.id, nil
}

const directiveColumns = `d.doc_id, d.directive_key, d.text, d.line, d.modality, d.subject, d.subject_tokens, d.scope_glob,
	d.agents, d.is_absolute, d.origin, d.origin_commit_oid, d.origin_time, d.rule_id, c.content_oid`

func scanDirective(rows *sql.Rows) (store.DirectiveRecord, error) {
	var (
		d                                    store.DirectiveRecord
		doc, oid                             string
		subject, scope, origin, originCommit sql.NullString
		tokens, agents                       string
		abs                                  int
		originTime                           sql.NullInt64
	)
	if err := rows.Scan(&doc, &d.Key, &d.Text, &d.Line, &d.Modality, &subject, &tokens, &scope, &agents, &abs, &origin,
		&originCommit, &originTime, &d.RuleID, &oid); err != nil {
		return d, err
	}
	var err error
	if d.Doc, err = core.ParseDocUID(doc); err != nil {
		return d, err
	}
	if d.ContentOID, err = core.ParseContentOID(oid); err != nil {
		return d, err
	}
	if err = json.Unmarshal([]byte(tokens), &d.SubjectTokens); err != nil {
		return d, err
	}
	if err = json.Unmarshal([]byte(agents), &d.Agents); err != nil {
		return d, err
	}
	d.Subject, d.ScopeGlob, d.Origin, d.IsAbsolute = subject.String, scope.String, origin.String, abs == 1
	if originCommit.Valid {
		if d.OriginCommit, err = core.ParseObjectID(originCommit.String); err != nil {
			return d, err
		}
	}
	if originTime.Valid {
		d.OriginTime = millis(originTime.Int64)
	}
	return d, nil
}

// DirectivesOfDoc implements store.DirectiveReader.
func (d *Directives) DirectivesOfDoc(ctx context.Context, oid core.ContentOID, doc core.DocUID, p store.Page) ([]store.DirectiveRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listDirectivesOfDoc, 2)
	if err != nil {
		return nil, "", err
	}
	var n int
	if err := d.db.Readers().QueryRowContext(ctx, `SELECT count(*) FROM contents WHERE content_oid = ?`, oid.String()).Scan(&n); err != nil {
		return nil, "", err
	}
	if n == 0 {
		return nil, "", notFound("content " + oid.String())
	}
	q := `SELECT ` + directiveColumns + ` FROM directives d JOIN contents c ON c.id = d.content_id
		WHERE c.content_oid = ? AND d.doc_id = ?`
	args := []any{oid.String(), doc.String()}
	if after != nil {
		line, err := cursorInt(after[0], p.Cursor)
		if err != nil {
			return nil, "", err
		}
		q += ` AND (d.line, d.directive_key) > (?, ?)`
		args = append(args, line, after[1])
	}
	q += ` ORDER BY d.line, d.directive_key LIMIT ?`
	return pageOn(ctx, d.db.Readers(), p, q, args, func(r *sql.Rows) (store.DirectiveRecord, []string, error) {
		rec, err := scanDirective(r)
		return rec, []string{strconv.Itoa(rec.Line), rec.Key}, err
	}, func(last []string) store.Cursor { return encodeCursor(listDirectivesOfDoc, last...) })
}

// Directives implements store.DirectiveReader.
//
//nolint:gocritic // hugeParam: the signature is store.DirectiveReader's.
func (d *Directives) Directives(ctx context.Context, key store.SnapshotKey, f store.DirectiveFilter, p store.Page) ([]store.DirectiveRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listDirectives, 3)
	if err != nil {
		return nil, "", err
	}
	snap, err := readSnapshotID(ctx, d.db.Readers(), d.repo, key)
	if err != nil {
		return nil, "", err
	}
	var sb strings.Builder
	sb.WriteString(`SELECT ` + directiveColumns + ` FROM snapshot_documents sd
		JOIN directives d ON d.content_id = sd.content_id AND d.doc_id = sd.doc_id
		JOIN contents c ON c.id = d.content_id WHERE sd.snapshot_id = ?`)
	args := []any{snap}
	if f.Agent != "" {
		sb.WriteString(` AND EXISTS (SELECT 1 FROM json_each(d.agents) a WHERE a.value IN (?, ?))`)
		args = append(args, f.Agent, store.AnyAgent)
	}
	if f.Scope != nil {
		if *f.Scope == "" {
			sb.WriteString(` AND d.scope_glob IS NULL`)
		} else {
			sb.WriteString(` AND d.scope_glob = ?`)
			args = append(args, *f.Scope)
		}
	}
	if after != nil {
		line, err := cursorInt(after[1], p.Cursor)
		if err != nil {
			return nil, "", err
		}
		sb.WriteString(` AND (d.doc_id, d.line, d.directive_key) > (?, ?, ?)`)
		args = append(args, after[0], line, after[2])
	}
	sb.WriteString(` ORDER BY d.doc_id, d.line, d.directive_key LIMIT ?`)
	return pageOn(ctx, d.db.Readers(), p, sb.String(), args, func(r *sql.Rows) (store.DirectiveRecord, []string, error) {
		rec, err := scanDirective(r)
		return rec, []string{rec.Doc.String(), strconv.Itoa(rec.Line), rec.Key}, err
	}, func(last []string) store.Cursor { return encodeCursor(listDirectives, last...) })
}

// Stacks implements store.DirectiveReader.
func (d *Directives) Stacks(ctx context.Context, key store.SnapshotKey, agent, dir string, p store.Page) ([]store.StackRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listStacks, 2)
	if err != nil {
		return nil, "", err
	}
	snap, err := readSnapshotID(ctx, d.db.Readers(), d.repo, key)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT agent, directory, stack, tokens_est FROM instruction_stacks WHERE snapshot_id = ?`
	args := []any{snap}
	if agent != "" {
		q += ` AND agent = ?`
		args = append(args, agent)
	}
	if dir != "" {
		q += ` AND directory = ?`
		args = append(args, dir)
	}
	if after != nil {
		q += ` AND (agent, directory) > (?, ?)`
		args = append(args, after[0], after[1])
	}
	q += ` ORDER BY agent, directory LIMIT ?`
	return pageOn(ctx, d.db.Readers(), p, q, args, func(r *sql.Rows) (store.StackRecord, []string, error) {
		var s store.StackRecord
		var stack string
		if err := r.Scan(&s.Agent, &s.Directory, &stack, &s.TokensEst); err != nil {
			return s, nil, err
		}
		var entries []stackJSON
		if err := json.Unmarshal([]byte(stack), &entries); err != nil {
			return s, nil, err
		}
		for i := range entries {
			uid, err := core.ParseDocUID(entries[i].DocID)
			if err != nil {
				return s, nil, fmt.Errorf("index: stack entry: %w", err)
			}
			s.Entries = append(s.Entries, store.StackEntry{Doc: uid, Path: entries[i].Path, TokensEst: entries[i].TokensEst,
				Imports: entries[i].Imports, BrokenImports: entries[i].BrokenImports})
		}
		return s, []string{s.Agent, s.Directory}, nil
	}, func(last []string) store.Cursor { return encodeCursor(listStacks, last...) })
}
