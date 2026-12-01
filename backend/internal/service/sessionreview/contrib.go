// Package sessionreview serves Session review (APP_DESIGN 4.5.22): importing a Claude Code session file
// (sessions.import), the repository's imported transcripts (sessions.transcripts) and the session files Claude Code
// keeps for it (sessions.discover). A transcript is read only when the person imports one; discovery lists files
// only while the repository's agents.discover_transcripts setting is on.
package sessionreview

import (
	"context"
	"path/filepath"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/records/activity"
	"plumb.app/backend/internal/transcripts"
)

const version = "1"

// Host is what a runtime offers for Session review (the daemon does). A runtime without it answers
// unavailable for imports and empty lists otherwise.
type Host interface {
	// TranscriptLog is the activity store transcripts are kept in.
	TranscriptLog() *activity.Log
	// DataDir is the service's data folder; kept copies go in its transcripts/ folder.
	DataDir() string
	Settings(ctx context.Context, scope cs.Scope, repoID string) (cs.View, error)
}

// projectsDirer lets a runtime (a test) say where Claude Code's session files are.
type projectsDirer interface {
	ClaudeProjectsDir() string
}

// contributions are this package's ops. A later file of the package (sessions.review and sessions.why) adds its
// own in an init: contributions = append(contributions, op(gen.MethodSessionsReview, reviewOp)).
var contributions = []func() kit.Contribution{
	op(gen.MethodSessionsImport, importOp),
	op(gen.MethodSessionsTranscripts, transcriptsOp),
	op(gen.MethodSessionsDiscover, discoverOp),
}

func op(method string, h kit.Handler) func() kit.Contribution {
	return func() kit.Contribution {
		return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
	}
}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution { return contributions }

// env resolves the repository (an unknown id fails repo_missing) and the host; ok is false when the runtime keeps
// no transcripts.
func env(ctx context.Context, call *kit.Call, repoID string) (*Env, Host, bool, error) {
	r, err := call.Runtime.Repo(ctx, repoID)
	if err != nil {
		return nil, nil, false, err
	}
	h, ok := kit.As[Host](call.Runtime)
	if !ok || h.TranscriptLog() == nil {
		return &Env{RepoID: repoID, Clock: call.Runtime.Clock()}, nil, false, nil
	}
	root := r.Record().RootPath
	folders := []string{root}
	if wts, err := (transcripts.Git{Dir: root}).Worktrees(ctx); err == nil {
		folders = append(folders, wts...)
	}
	return &Env{
		RepoID: repoID, Root: root, Folders: folders, Log: h.TranscriptLog(),
		CopiesDir: filepath.Join(h.DataDir(), "transcripts"), Clock: call.Runtime.Clock(),
	}, h, true, nil
}

func importOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SessionsImportParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	e, _, ok, err := env(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "the service could not answer", true, nil)
	}
	return Import(ctx, e, &p)
}

func transcriptsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SessionsTranscriptsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	e, _, ok, err := env(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &gen.SessionsTranscriptsResult{Transcripts: []gen.TranscriptSummary{}, Meta: meta(e, 0)}, nil
	}
	return Transcripts(ctx, e)
}

func discoverOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SessionsDiscoverParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	e, h, ok, err := env(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return Discover(ctx, e, false, "")
	}
	view, err := h.Settings(ctx, cs.ScopeRepo, p.RepoID)
	if err != nil {
		return nil, err
	}
	enabled, _ := cs.Map(view.Values)[cs.AgentsDiscoverTranscripts].(bool)
	dir := transcripts.ProjectsDir()
	if pd, ok := kit.As[projectsDirer](call.Runtime); ok {
		dir = pd.ClaudeProjectsDir()
	}
	return Discover(ctx, e, enabled, dir)
}
