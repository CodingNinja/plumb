package activity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"plumb.app/backend/internal/store/infra"
)

// Session review imports (APP_DESIGN 4.5.22, 9.6): one transcripts row per imported file, its timeline in
// transcript_events and its resolved reads in context_reads. A file's content is stored once per repository: the
// same content_sha256 again is "already imported".

// TranscriptRow is one transcripts row. Times are Unix milliseconds; 0 is unknown (NULL).
type TranscriptRow struct {
	ID, RepoID, Agent, AgentVersion string
	SessionID, WorktreePath, Branch string
	StartedAt, EndedAt              int64
	SourcePath, ContentSHA256       string
	Adapter                         string
	KeptCopy                        bool
	Redactions                      int
	ImportedAt                      int64
}

// PathRange is one entry of transcript_events.paths.
type PathRange struct {
	Path      string `json:"path"`
	LineStart int    `json:"line_start,omitempty"`
	LineEnd   int    `json:"line_end,omitempty"`
}

// TranscriptEvent is one transcript_events row (text already redacted).
type TranscriptEvent struct {
	Idx        int
	At         int64
	Role, Type string
	Tool, Text string
	// ToolUseID links a tool call to its result; empty for other events and for rows imported before it was kept.
	ToolUseID string
	Paths     []PathRange
}

// ContextRead is one context_reads row.
type ContextRead struct {
	EventIdx                      int
	DocID, Path                   string
	RevisionCommitOID, ContentOID string
	LineStart, LineEnd, TokensEst int
	Resolution                    string
}

// TranscriptSummary is a stored transcript with its counts.
type TranscriptSummary struct {
	TranscriptRow
	Turns, Reads int
}

// insertEventsBatch bounds the rows of one INSERT (SQLite's variable limit; S10 bounded batches).
const insertEventsBatch = 100

// ImportTranscript stores a transcript, its events and reads in one write. When the repository already holds a
// transcript with the same content it stores nothing and returns that transcript's id with already true.
func (l *Log) ImportTranscript(ctx context.Context, tr *TranscriptRow, events []TranscriptEvent, reads []ContextRead) (id string, already bool, err error) {
	if tr.ID == "" || tr.RepoID == "" || tr.ContentSHA256 == "" || tr.Adapter == "" || tr.Agent == "" {
		return "", false, errors.New("activity: transcript needs id, repo, agent, adapter and content hash")
	}
	err = l.db.Update(ctx, func(tx *infra.Tx) error {
		var existing string
		switch qerr := tx.QueryRow(`SELECT id FROM transcripts WHERE repo_id = ? AND content_sha256 = ? ORDER BY imported_at LIMIT 1`,
			tr.RepoID, tr.ContentSHA256).Scan(&existing); {
		case qerr == nil:
			id, already = existing, true
			return nil
		case !errors.Is(qerr, sql.ErrNoRows):
			return qerr
		}
		if _, err := tx.Exec(`INSERT INTO transcripts(id, repo_id, agent, agent_version, session_id, worktree_path, branch,
 started_at, ended_at, source_path, content_sha256, adapter, kept_copy, redactions, imported_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tr.ID, tr.RepoID, tr.Agent, null(tr.AgentVersion), null(tr.SessionID), null(tr.WorktreePath), null(tr.Branch),
			nullInt(tr.StartedAt), nullInt(tr.EndedAt), null(tr.SourcePath), tr.ContentSHA256, tr.Adapter,
			boolInt(tr.KeptCopy), tr.Redactions, tr.ImportedAt); err != nil {
			return err
		}
		for start := 0; start < len(events); start += insertEventsBatch {
			batch := events[start:min(start+insertEventsBatch, len(events))]
			q := []byte(`INSERT INTO transcript_events(transcript_id, idx, at, role, type, tool, text_redacted, paths, tool_use_id) VALUES `)
			args := make([]any, 0, 9*len(batch))
			for i := range batch {
				e := &batch[i]
				if i > 0 {
					q = append(q, ',')
				}
				q = append(q, "(?, ?, ?, ?, ?, ?, ?, ?, ?)"...)
				var paths any
				if len(e.Paths) > 0 {
					b, err := json.Marshal(e.Paths)
					if err != nil {
						return err
					}
					paths = string(b)
				}
				args = append(args, tr.ID, e.Idx, nullInt(e.At), e.Role, e.Type, null(e.Tool), null(e.Text), paths, null(e.ToolUseID))
			}
			if _, err := tx.Exec(string(q), args...); err != nil {
				return err
			}
		}
		for start := 0; start < len(reads); start += insertEventsBatch {
			batch := reads[start:min(start+insertEventsBatch, len(reads))]
			q := []byte(`INSERT OR IGNORE INTO context_reads(transcript_id, event_idx, doc_id, path, revision_commit_oid, content_oid,
 line_start, line_end, tokens_est, resolution) VALUES `)
			args := make([]any, 0, 10*len(batch))
			for i := range batch {
				r := &batch[i]
				if i > 0 {
					q = append(q, ',')
				}
				q = append(q, "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"...)
				args = append(args, tr.ID, r.EventIdx, null(r.DocID), r.Path, null(r.RevisionCommitOID), null(r.ContentOID),
					nullInt(int64(r.LineStart)), nullInt(int64(r.LineEnd)), nullInt(int64(r.TokensEst)), r.Resolution)
			}
			if _, err := tx.Exec(string(q), args...); err != nil {
				return err
			}
		}
		id = tr.ID
		return nil
	})
	if err != nil {
		return "", false, fmt.Errorf("activity: import transcript: %w", err)
	}
	return id, already, nil
}

const summaryCols = `t.id, t.repo_id, t.agent, COALESCE(t.agent_version,''), COALESCE(t.session_id,''), COALESCE(t.worktree_path,''),
 COALESCE(t.branch,''), COALESCE(t.started_at,0), COALESCE(t.ended_at,0), COALESCE(t.source_path,''), t.content_sha256, t.adapter,
 t.kept_copy, t.redactions, t.imported_at,
 (SELECT count(*) FROM transcript_events WHERE transcript_id = t.id),
 (SELECT count(*) FROM context_reads WHERE transcript_id = t.id)`

func scanSummary(sc interface{ Scan(...any) error }) (TranscriptSummary, error) {
	var s TranscriptSummary
	var kept int
	err := sc.Scan(&s.ID, &s.RepoID, &s.Agent, &s.AgentVersion, &s.SessionID, &s.WorktreePath, &s.Branch, &s.StartedAt,
		&s.EndedAt, &s.SourcePath, &s.ContentSHA256, &s.Adapter, &kept, &s.Redactions, &s.ImportedAt, &s.Turns, &s.Reads)
	s.KeptCopy = kept != 0
	return s, err
}

// Transcript returns one stored transcript with its counts; ok is false when there is none with that id.
func (l *Log) Transcript(ctx context.Context, id string) (s TranscriptSummary, ok bool, err error) {
	s, err = scanSummary(l.db.Readers().QueryRowContext(ctx, `SELECT `+summaryCols+` FROM transcripts AS t WHERE t.id = ?`, id))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return s, false, nil
	case err != nil:
		return s, false, fmt.Errorf("activity: transcript: %w", err)
	}
	return s, true, nil
}

// Transcripts are the repository's stored transcripts, newest session first (then newest import).
func (l *Log) Transcripts(ctx context.Context, repoID string) ([]TranscriptSummary, error) {
	rs, err := l.db.Readers().QueryContext(ctx, `SELECT `+summaryCols+` FROM transcripts AS t WHERE t.repo_id = ?
 ORDER BY COALESCE(t.started_at, 0) DESC, t.imported_at DESC, t.id`, repoID)
	if err != nil {
		return nil, fmt.Errorf("activity: transcripts: %w", err)
	}
	defer rs.Close()
	out := []TranscriptSummary{}
	for rs.Next() {
		s, err := scanSummary(rs)
		if err != nil {
			return nil, fmt.Errorf("activity: transcripts: %w", err)
		}
		out = append(out, s)
	}
	return out, rs.Err()
}

// TranscriptEvents are a transcript's events in order.
func (l *Log) TranscriptEvents(ctx context.Context, id string) ([]TranscriptEvent, error) {
	rs, err := l.db.Readers().QueryContext(ctx, `SELECT idx, COALESCE(at,0), role, type, COALESCE(tool,''), COALESCE(text_redacted,''),
 COALESCE(paths,''), COALESCE(tool_use_id,'') FROM transcript_events WHERE transcript_id = ? ORDER BY idx`, id)
	if err != nil {
		return nil, fmt.Errorf("activity: transcript events: %w", err)
	}
	defer rs.Close()
	var out []TranscriptEvent
	for rs.Next() {
		var e TranscriptEvent
		var paths string
		if err := rs.Scan(&e.Idx, &e.At, &e.Role, &e.Type, &e.Tool, &e.Text, &paths, &e.ToolUseID); err != nil {
			return nil, fmt.Errorf("activity: transcript events: %w", err)
		}
		if paths != "" {
			if err := json.Unmarshal([]byte(paths), &e.Paths); err != nil {
				return nil, fmt.Errorf("activity: transcript events: paths of %d: %w", e.Idx, err)
			}
		}
		out = append(out, e)
	}
	return out, rs.Err()
}

// ContextReads are a transcript's reads in turn order.
func (l *Log) ContextReads(ctx context.Context, id string) ([]ContextRead, error) {
	rs, err := l.db.Readers().QueryContext(ctx, `SELECT event_idx, COALESCE(doc_id,''), path, COALESCE(revision_commit_oid,''),
 COALESCE(content_oid,''), COALESCE(line_start,0), COALESCE(line_end,0), COALESCE(tokens_est,0), resolution
 FROM context_reads WHERE transcript_id = ? ORDER BY event_idx, path`, id)
	if err != nil {
		return nil, fmt.Errorf("activity: context reads: %w", err)
	}
	defer rs.Close()
	var out []ContextRead
	for rs.Next() {
		var r ContextRead
		if err := rs.Scan(&r.EventIdx, &r.DocID, &r.Path, &r.RevisionCommitOID, &r.ContentOID, &r.LineStart, &r.LineEnd,
			&r.TokensEst, &r.Resolution); err != nil {
			return nil, fmt.Errorf("activity: context reads: %w", err)
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// HookReadOIDs are the content OIDs the PostToolUse Read hook recorded for a hooked session's reads, by path, when
// the file read the same every time in that session (first and last read agree), so the OID is exact for every
// read of it.
func (l *Log) HookReadOIDs(ctx context.Context, sessionID string) (map[string]string, error) {
	out := map[string]string{}
	if sessionID == "" {
		return out, nil
	}
	rs, err := l.db.Readers().QueryContext(ctx, `SELECT path, content_oid_at_first FROM session_file_touches
 WHERE session_id = ? AND change = 'read' AND content_oid_at_first IS NOT NULL AND content_oid_at_first = content_oid_at_last`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("activity: hook reads: %w", err)
	}
	defer rs.Close()
	for rs.Next() {
		var p, oid string
		if err := rs.Scan(&p, &oid); err != nil {
			return nil, fmt.Errorf("activity: hook reads: %w", err)
		}
		out[p] = oid
	}
	return out, rs.Err()
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
