package sessionreview

import (
	"context"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/transcripts"
)

// Transcripts answers sessions.transcripts: the repository's imported transcripts, newest session first.
func Transcripts(ctx context.Context, env *Env) (*gen.SessionsTranscriptsResult, error) {
	rows, err := env.Log.Transcripts(ctx, env.RepoID)
	if err != nil {
		return nil, err
	}
	res := &gen.SessionsTranscriptsResult{Transcripts: make([]gen.TranscriptSummary, 0, len(rows)), Meta: meta(env, len(rows))}
	for i := range rows {
		r := &rows[i]
		started, ended := fromMS(r.StartedAt, r.ImportedAt), fromMS(r.EndedAt, r.ImportedAt)
		res.Transcripts = append(res.Transcripts, gen.TranscriptSummary{
			TranscriptID: r.ID, Agent: r.Agent, StartedAt: started, EndedAt: ended, Turns: int64(r.Turns),
			Branch: r.Branch, SessionID: r.SessionID,
		})
	}
	return res, nil
}

// Discover answers sessions.discover. With the repository's agents.discover_transcripts off it looks at nothing and
// says so (enabled false). On, it lists the session files Claude Code filed for the repository's folders, newest
// first, reading none of them; a file counts as imported when it was imported from that path and has not changed
// since.
func Discover(ctx context.Context, env *Env, enabled bool, projectsDir string) (*gen.SessionsDiscoverResult, error) {
	res := &gen.SessionsDiscoverResult{Enabled: enabled, Files: []gen.DiscoveredTranscript{}, Meta: meta(env, 0)}
	if !enabled {
		return res, nil
	}
	rows, err := env.Log.Transcripts(ctx, env.RepoID)
	if err != nil {
		return nil, err
	}
	importedAt := map[string]int64{}
	for i := range rows {
		if p := rows[i].SourcePath; p != "" && rows[i].ImportedAt > importedAt[p] {
			importedAt[p] = rows[i].ImportedAt
		}
	}
	for _, f := range transcripts.Discover(projectsDir, env.Folders, transcripts.DiscoverLimit) {
		at, ok := importedAt[f.Path]
		res.Files = append(res.Files, gen.DiscoveredTranscript{
			Path: f.Path, ModifiedAt: f.ModifiedAt, Size: f.Size, Imported: ok && f.ModifiedAt.UnixMilli() <= at,
		})
	}
	res.Meta.Generation = int64(len(res.Files))
	return res, nil
}

// meta is the freshness of an answer read from the activity store now (it has no index snapshot).
func meta(env *Env, n int) gen.ResultMeta {
	now := env.Clock.Now().UTC().Truncate(time.Second)
	return gen.ResultMeta{SnapshotID: "transcripts@" + now.Format(time.RFC3339), Generation: int64(n), IndexedAt: now}
}

func fromMS(v, fallback int64) time.Time {
	if v == 0 {
		v = fallback
	}
	return time.UnixMilli(v).UTC()
}
