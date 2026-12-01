package sessionreview_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/sessionreview"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/records/activity"
	schema "plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/transcripts"
)

const plantedKey = "sk-ant-api03-PLANTEDsecretKEY0123456789abcdefXYZ"

func newEnv(t *testing.T, root string) (*sessionreview.Env, *infra.DB) {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "activity.sqlite"), infra.KindActivity, infra.OpenOptions{
		Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond},
	})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	log, err := activity.New(db, clk)
	storetest.NoErr(t, err, "New")
	return &sessionreview.Env{RepoID: "repo-1", Root: root, Folders: []string{root}, Log: log,
		CopiesDir: filepath.Join(t.TempDir(), "transcripts"), Clock: clk}, db
}

func fixtures(t *testing.T) (repo, session string) {
	t.Helper()
	return testsupport.Fixture(t, "small", "telltale"), testsupport.Fixture(t, "small", "transcripts/transcriptBeliefTrace.jsonl")
}

func importParams(path string, keep bool) *gen.SessionsImportParams {
	return &gen.SessionsImportParams{RepoID: "repo-1", Path: path, KeepCopy: keep, Meta: gen.WriteMeta{IdempotencyKey: "k"}}
}

// The fixture imports with 62 turns and 19 reads; each read is resolved to the revision at read time; importing it
// again stores nothing and answers already_imported with the same transcript.
func TestImportFixtureOnce(t *testing.T) {
	t.Parallel()
	repo, session := fixtures(t)
	env, _ := newEnv(t, repo)
	ctx := t.Context()
	res, err := sessionreview.Import(ctx, env, importParams(session, false))
	if err != nil {
		t.Fatal(err)
	}
	if res.AlreadyImported || res.Turns != 62 || res.Reads != 19 || res.Redactions != 0 || !strings.HasPrefix(res.TranscriptID, "tr_") {
		t.Fatalf("import = %+v", res)
	}
	again, err := sessionreview.Import(ctx, env, importParams(session, false))
	if err != nil {
		t.Fatal(err)
	}
	if !again.AlreadyImported || again.TranscriptID != res.TranscriptID || again.Turns != 62 || again.Reads != 19 {
		t.Errorf("second import = %+v, want already_imported %s", again, res.TranscriptID)
	}

	reads, err := env.Log.ContextReads(ctx, res.TranscriptID)
	storetest.NoErr(t, err, "ContextReads")
	var t9 *activity.ContextRead
	for i := range reads {
		if reads[i].EventIdx == 9 {
			t9 = &reads[i]
		}
	}
	// expectations.json context_ledger:t6 (jsonl line 9): lines 45-52, resolved commit 8a6bcf3, blob b6150c9.
	if t9 == nil || t9.Path != "reports/FIRMWARE_INVENTORY.md" || t9.LineStart != 45 || t9.LineEnd != 52 ||
		t9.RevisionCommitOID != "8a6bcf3fca6fa5811e94cb7f66da227973ed2307" || t9.ContentOID != "b6150c9742ce904aa7e6f638da0306f0dcc6fab0" ||
		t9.Resolution != transcripts.ResolutionRevList || t9.TokensEst == 0 {
		t.Errorf("read at turn 9 = %+v", t9)
	}
	evs, err := env.Log.TranscriptEvents(ctx, res.TranscriptID)
	storetest.NoErr(t, err, "TranscriptEvents")
	if len(evs) != 62 || evs[8].Tool != "Read" || len(evs[8].Paths) != 1 || evs[8].Paths[0] != (activity.PathRange{Path: "reports/FIRMWARE_INVENTORY.md", LineStart: 45, LineEnd: 52}) {
		t.Errorf("event 9 = %+v", evs[8])
	}

	list, err := sessionreview.Transcripts(ctx, env)
	storetest.NoErr(t, err, "Transcripts")
	if len(list.Transcripts) != 1 {
		t.Fatalf("transcripts = %+v", list.Transcripts)
	}
	if s := list.Transcripts[0]; s.TranscriptID != res.TranscriptID || s.Turns != 62 || s.Branch != "main" ||
		s.SessionID != "58d9743d-05b0-8791-876a-fcbe50605230" || s.Agent != "Claude Code" ||
		!s.StartedAt.Equal(time.Date(2026, 10, 19, 10, 49, 4, 0, time.UTC)) || !s.EndedAt.Equal(time.Date(2026, 10, 19, 11, 34, 49, 0, time.UTC)) {
		t.Errorf("summary = %+v", s)
	}
}

// plantedSession is the fixture plus two lines that hold the same API key: a prompt and a Bash call.
func plantedSession(t *testing.T, session string) string {
	t.Helper()
	b, err := os.ReadFile(session)
	if err != nil {
		t.Fatal(err)
	}
	extra := []map[string]any{
		{"type": "user", "sessionId": "58d9743d-05b0-8791-876a-fcbe50605230", "timestamp": "2026-10-19T11:35:00Z",
			"message": map[string]any{"role": "user", "content": "Use this key: " + plantedKey}},
		{"type": "assistant", "sessionId": "58d9743d-05b0-8791-876a-fcbe50605230", "timestamp": "2026-10-19T11:35:30Z",
			"message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": "toolu_x", "name": "Bash",
				"input": map[string]any{"command": "ANTHROPIC_API_KEY=" + plantedKey + " ./flash.sh"}}}}},
	}
	for _, e := range extra {
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, line...)
		b = append(b, '\n')
	}
	p := filepath.Join(t.TempDir(), "planted.jsonl")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// A planted API key is replaced before anything is stored, in the rows and in the kept copy, and counted once.
func TestImportRedactsPlantedKey(t *testing.T) {
	t.Parallel()
	repo, session := fixtures(t)
	env, db := newEnv(t, repo)
	ctx := t.Context()
	path := plantedSession(t, session)
	res, err := sessionreview.Import(ctx, env, importParams(path, true))
	if err != nil {
		t.Fatal(err)
	}
	if res.Redactions != 1 || res.Turns != 64 {
		t.Fatalf("import = %+v, want 1 redaction, 64 turns", res)
	}
	evs, err := env.Log.TranscriptEvents(ctx, res.TranscriptID)
	storetest.NoErr(t, err, "TranscriptEvents")
	if evs[62].Text != "Use this key: ⟦REDACTED:anthropic#1⟧" || evs[63].Text != "$ ANTHROPIC_API_KEY=⟦REDACTED:anthropic#1⟧ ./flash.sh" {
		t.Errorf("events 63-64 = %q / %q", evs[62].Text, evs[63].Text)
	}
	// Nowhere in activity.sqlite.
	var n int
	storetest.NoErr(t, db.Readers().QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM transcript_events WHERE text_redacted LIKE '%PLANTED%') +
 (SELECT count(*) FROM transcripts WHERE redactions = 1 AND kept_copy = 1)`).Scan(&n), "query")
	if n != 1 {
		t.Errorf("planted key stored, or transcript row wrong (%d)", n)
	}
	// The kept copy: every line still JSON, the key replaced.
	f, err := os.Open(filepath.Join(env.CopiesDir, res.TranscriptID+".jsonl"))
	if err != nil {
		t.Fatalf("kept copy: %v", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	lines := 0
	for sc.Scan() {
		lines++
		if strings.Contains(sc.Text(), "PLANTED") || !json.Valid(sc.Bytes()) {
			t.Errorf("kept copy line %d: %.120s", lines, sc.Text())
		}
	}
	if lines != 64 {
		t.Errorf("kept copy has %d lines, want 64", lines)
	}
	if info, err := os.Stat(f.Name()); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("kept copy mode = %v %v", info.Mode(), err)
	}
}

// Without "Keep a copy" nothing but the rows is written.
func TestImportWithoutCopy(t *testing.T) {
	t.Parallel()
	repo, session := fixtures(t)
	env, _ := newEnv(t, repo)
	res, err := sessionreview.Import(t.Context(), env, importParams(plantedSession(t, session), false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.CopiesDir, res.TranscriptID+".jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("copy written without keep_copy: %v", err)
	}
	s, _, _ := env.Log.Transcript(t.Context(), res.TranscriptID)
	if s.KeptCopy || s.SourcePath == "" {
		t.Errorf("transcript = %+v", s)
	}
}

// A hooked session's Read hook recorded the content it saw: that exact OID wins over the commit before the read.
func TestImportHookedReadsUseHookOID(t *testing.T) {
	t.Parallel()
	repo, session := fixtures(t)
	env, db := newEnv(t, repo)
	ctx := t.Context()
	err := db.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO session_file_touches(session_id, path, change, is_doc, first_at, last_at, content_oid_at_first, content_oid_at_last)
 VALUES ('58d9743d-05b0-8791-876a-fcbe50605230', 'reports/cross-check.md', 'read', 1, 1, 2, 'hookoid1', 'hookoid1')`)
		return err
	})
	storetest.NoErr(t, err, "seed")
	res, err := sessionreview.Import(ctx, env, importParams(session, false))
	if err != nil {
		t.Fatal(err)
	}
	reads, err := env.Log.ContextReads(ctx, res.TranscriptID)
	storetest.NoErr(t, err, "ContextReads")
	hooked, other := 0, 0
	for _, r := range reads {
		switch {
		case r.Path == "reports/cross-check.md" && r.ContentOID == "hookoid1" && r.Resolution == transcripts.ResolutionHookOID:
			hooked++
		case r.Path != "reports/cross-check.md" && r.Resolution == transcripts.ResolutionRevList:
			other++
		default:
			t.Errorf("read = %+v", r)
		}
	}
	if hooked == 0 || hooked+other != 19 {
		t.Errorf("hooked %d, others %d", hooked, other)
	}
}

func messageKey(err error) string {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.MessageKey
	}
	return ""
}

func TestImportErrors(t *testing.T) {
	t.Parallel()
	env, _ := newEnv(t, t.TempDir())
	ctx := t.Context()
	notes := filepath.Join(t.TempDir(), "notes.jsonl")
	if err := os.WriteFile(notes, []byte("Meeting notes, not a session\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionreview.Import(ctx, env, importParams("relative.jsonl", false)); !errors.Is(err, gen.ErrInvalidParams) {
		t.Errorf("relative path: %v", err)
	}
	if _, err := sessionreview.Import(ctx, env, importParams(filepath.Join(t.TempDir(), "gone.jsonl"), false)); messageKey(err) != "error.sessions.file_missing" {
		t.Errorf("missing file: %v", err)
	}
	if _, err := sessionreview.Import(ctx, env, importParams(notes, false)); messageKey(err) != "error.sessions.unknown_format" {
		t.Errorf("not a session: %v", err)
	}
	if _, err := sessionreview.Import(ctx, env, importParams(t.TempDir(), false)); messageKey(err) != "error.sessions.unknown_format" {
		t.Errorf("a folder: %v", err)
	}
	list, err := sessionreview.Transcripts(ctx, env)
	if err != nil || len(list.Transcripts) != 0 {
		t.Errorf("nothing stored after failures: %+v %v", list, err)
	}
}

// The three ops are contributed to the catalogue and valid there.
func TestImportOpsContributed(t *testing.T) {
	t.Parallel()
	got := map[string]bool{}
	for _, c := range sessionreview.Contributions() {
		op, ok := c().(kit.Op)
		if !ok {
			t.Fatalf("contribution %T", c())
		}
		if err := op.Validate(); err != nil {
			t.Errorf("%s: %v", op.Method, err)
		}
		got[op.Method] = true
	}
	for _, m := range []string{gen.MethodSessionsImport, gen.MethodSessionsTranscripts, gen.MethodSessionsDiscover} {
		if !got[m] {
			t.Errorf("%s not contributed", m)
		}
	}
}
