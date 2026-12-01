package sessionreview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store/records/activity"
	"plumb.app/backend/internal/transcripts"
)

// Env is what Session review needs of one repository: where it is, the activity store, and where kept copies go.
type Env struct {
	RepoID string
	Root   string // the repository's folder
	// Folders are the repository's folder and its worktrees: the session folders discovery looks for.
	Folders []string
	Log     *activity.Log
	// CopiesDir is where "Keep a copy" puts the (redacted) file: <data dir>/transcripts.
	CopiesDir string
	Clock     clock.Clock
}

// Errors of the import, as the catalogue names them (as-01).
func errUnknownFormat() error {
	return gen.NewApplicationError(gen.PlumbCodeInvalidParams, "error.sessions.unknown_format",
		"This file isn't a Claude Code session file (supported: claude-code@1). Paste the text instead to review it without the read ledger.",
		false, nil)
}

func errFileMissing() error {
	return gen.NewApplicationError(gen.PlumbCodeNotFound, "error.sessions.file_missing",
		"Plumb can't find that session file. It may have been moved or deleted. Choose it again.", false, nil)
}

// TranscriptID is the id of a file's content in a repository: the same content imported again has the same id.
func TranscriptID(repoID, contentSHA string) string {
	sum := sha256.Sum256([]byte(repoID + "\x00" + contentSHA))
	return "tr_" + hex.EncodeToString(sum[:8])
}

// Import reads the session file once, replaces its secrets, resolves each read to the revision the agent saw, and
// stores the timeline and the reads (APP_DESIGN 4.5.22). The same content again stores nothing and answers
// already_imported with the earlier transcript.
func Import(ctx context.Context, env *Env, p *gen.SessionsImportParams) (*gen.SessionsImportResult, error) {
	if !filepath.IsAbs(p.Path) {
		return nil, fmt.Errorf("%w: path must be absolute", gen.ErrInvalidParams)
	}
	f, err := os.Open(p.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errFileMissing()
	case err != nil:
		return nil, fmt.Errorf("sessionreview: open: %w", err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errUnknownFormat()
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, fmt.Errorf("sessionreview: read: %w", err)
	}
	sha := hex.EncodeToString(h.Sum(nil))
	id := TranscriptID(env.RepoID, sha)
	if prev, ok, err := env.Log.Transcript(ctx, id); err != nil {
		return nil, err
	} else if ok {
		return &gen.SessionsImportResult{TranscriptID: prev.ID, AlreadyImported: true, Turns: int64(prev.Turns),
			Reads: int64(prev.Reads), Redactions: int64(prev.Redactions)}, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("sessionreview: read: %w", err)
	}
	tr, err := transcripts.Parse(f)
	if errors.Is(err, transcripts.ErrUnknownFormat) {
		return nil, errUnknownFormat()
	}
	if err != nil {
		return nil, err
	}
	red := transcripts.NewRedactor()
	red.Transcript(tr)
	reads, err := resolveReads(ctx, env, tr)
	if err != nil {
		return nil, err
	}
	kept := ""
	if p.KeepCopy {
		if kept, err = keepCopy(f, env.CopiesDir, id, red); err != nil {
			return nil, err
		}
	}
	row := &activity.TranscriptRow{
		ID: id, RepoID: env.RepoID, Agent: tr.Agent, AgentVersion: tr.AgentVersion, SessionID: tr.SessionID,
		WorktreePath: tr.CWD, Branch: tr.Branch, StartedAt: ms(tr.StartedAt()), EndedAt: ms(tr.EndedAt()),
		SourcePath: p.Path, ContentSHA256: sha, Adapter: tr.Adapter, KeptCopy: kept != "", Redactions: red.Count(),
		ImportedAt: env.Clock.Now().UnixMilli(),
	}
	gotID, already, err := env.Log.ImportTranscript(ctx, row, events(env, tr), reads)
	if err != nil {
		if kept != "" {
			_ = activity.RemoveTranscriptCopy(kept)
		}
		return nil, err
	}
	if already { // a concurrent import of the same content won
		prev, _, err := env.Log.Transcript(ctx, gotID)
		if err != nil {
			return nil, err
		}
		return &gen.SessionsImportResult{TranscriptID: gotID, AlreadyImported: true, Turns: int64(prev.Turns),
			Reads: int64(prev.Reads), Redactions: int64(prev.Redactions)}, nil
	}
	return &gen.SessionsImportResult{TranscriptID: gotID, Turns: int64(len(tr.Turns)), Reads: int64(len(reads)),
		Redactions: int64(red.Count())}, nil
}

// events are the transcript's turns as rows: the text already redacted, each tool's path relative to the
// repository when it is inside it.
func events(env *Env, tr *transcripts.Transcript) []activity.TranscriptEvent {
	out := make([]activity.TranscriptEvent, 0, len(tr.Turns))
	for i := range tr.Turns {
		tu := &tr.Turns[i]
		e := activity.TranscriptEvent{Idx: tu.N, At: ms(tu.At), Role: tu.Role, Type: tu.Type, Text: tu.Text, ToolUseID: tu.ToolUseID}
		if e.ToolUseID == "" && len(tu.Tools) > 0 {
			e.ToolUseID = tu.Tools[0].ID // a call's id (Claude Code writes one tool use per line)
		}
		for _, c := range tu.Tools {
			if e.Tool == "" {
				e.Tool = c.Name
			}
			if c.Path == "" {
				continue
			}
			e.Paths = append(e.Paths, activity.PathRange{Path: displayPath(c.Path, env.Root, tr.CWD), LineStart: c.LineStart, LineEnd: c.LineEnd})
		}
		out = append(out, e)
	}
	return out
}

// displayPath is p relative to the repository when it is inside it, else as the agent wrote it.
func displayPath(p, root, cwd string) string {
	if rel := transcripts.RelPath(p, root, cwd); rel != "" {
		return rel
	}
	return p
}

// resolveReads is the context ledger: each read with the revision it saw. A hooked session's own record of the
// content (exact) wins over the commit before the read.
func resolveReads(ctx context.Context, env *Env, tr *transcripts.Transcript) ([]activity.ContextRead, error) {
	reads := tr.Reads()
	rels := make([]transcripts.RelRead, len(reads))
	for i, r := range reads {
		rels[i] = transcripts.RelRead{Rel: transcripts.RelPath(r.Path, env.Root, tr.CWD), At: r.At}
	}
	revs, err := transcripts.Git{Dir: env.Root}.ResolveReads(ctx, tr.Branch, rels)
	if err != nil {
		return nil, err
	}
	hooked, err := env.Log.HookReadOIDs(ctx, tr.SessionID)
	if err != nil {
		return nil, err
	}
	out := make([]activity.ContextRead, 0, len(reads))
	seen := map[[2]string]bool{}
	for i, r := range reads {
		path := cmpOr(rels[i].Rel, r.Path)
		key := [2]string{fmt.Sprint(r.Turn), path}
		if seen[key] {
			continue // the same file twice in one turn is one ledger row
		}
		seen[key] = true
		cr := activity.ContextRead{EventIdx: r.Turn, Path: path, LineStart: r.LineStart, LineEnd: r.LineEnd,
			TokensEst: r.TokensEst, RevisionCommitOID: revs[i].Commit, ContentOID: revs[i].Blob, Resolution: revs[i].Resolution}
		if oid, ok := hooked[rels[i].Rel]; ok && rels[i].Rel != "" {
			cr.ContentOID, cr.Resolution = oid, transcripts.ResolutionHookOID
		}
		out = append(out, cr)
	}
	return out, nil
}

// keepCopy writes the file again, line by line with its secrets replaced, to dir/<id>.jsonl. It returns the
// copy's path.
func keepCopy(f *os.File, dir, id string, red *transcripts.Redactor) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("sessionreview: keep a copy: %w", err)
	}
	return activity.KeepTranscriptCopy(dir, id, f, red.Text)
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
