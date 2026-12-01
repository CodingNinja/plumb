package intelligence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/store/infra"
)

// ResultStatus is a stored analysis's outcome (cache.ai_analyses.status).
type ResultStatus string

// The analysis outcomes.
const (
	StatusOK              ResultStatus = "ok"
	StatusRefused         ResultStatus = "refused"
	StatusFailed          ResultStatus = "failed"
	StatusContextOverflow ResultStatus = "context_overflow"
	StatusGuardrail       ResultStatus = "guardrail"
	StatusUnavailable     ResultStatus = "unavailable"
	StatusSkipped         ResultStatus = "skipped"
)

// Known reports whether s is one of the outcomes.
func (s ResultStatus) Known() bool {
	switch s {
	case StatusOK, StatusRefused, StatusFailed, StatusContextOverflow, StatusGuardrail, StatusUnavailable, StatusSkipped:
		return true
	}
	return false
}

// CacheKey is the cache identity of one analysis (§11.1): provider model and model generation are part of it, so a
// new OS model never serves an old answer as its own.
type CacheKey struct {
	Task            TaskID
	PromptVersion   int
	ProviderModelID string
	ModelGeneration string
	InputHash       string
	Audience        Audience
}

// Digest is sha256 of the fields joined with 0x1F.
func (k CacheKey) Digest() string {
	aud := k.Audience
	if aud == "" {
		aud = DefaultAudience
	}
	s := strings.Join([]string{string(k.Task), strconv.Itoa(k.PromptVersion), k.ProviderModelID, k.ModelGeneration, k.InputHash, string(aud)}, "\x1f")
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Result is one stored analysis.
type Result struct {
	CacheKey            string
	Task                TaskID
	PromptVersion       int
	OutputSchemaVersion int
	Provider            string
	ModelID             string
	ModelGeneration     string
	InputHash           string
	Audience            Audience
	// Evidence is the manifest the output was checked against (evidence refs, in order).
	Evidence []string
	// Output is the validated output; empty unless Status is ok.
	Output     json.RawMessage
	Status     ResultStatus
	SkipReason string
	// Dropped and Notes are what the validator removed and why.
	Dropped              int
	Notes                []string
	TokensIn, TokensOut  int64
	DurationMS           int64
	OnDevice             bool
	CreatedAt, LastHitAt time.Time
	// Superseded is true once a newer model generation registered: the result keeps showing, marked refreshing,
	// until the new generation recomputes it (§11.2).
	Superseded bool
	// Input is what the worker was given, kept so a superseded result can be recomputed without the index; nil for
	// results stored before it was kept.
	Input *Input
}

// Provenance is the route line shown in Why? ("on-device · fm-26.4 · prompt v1").
func (r *Result) Provenance() string {
	where := "on-device"
	if !r.OnDevice {
		where = "off-device"
	}
	if r.Provider == ReplayProvider {
		where = "replay"
	}
	return fmt.Sprintf("%s · %s · prompt v%d", where, r.ModelGeneration, r.PromptVersion)
}

// JobState is a queued job's state.
type JobState string

// The job states.
const (
	JobQueued  JobState = "queued"
	JobClaimed JobState = "claimed"
)

// Job is one queued unit of AI work (cache.ai_jobs).
type Job struct {
	ID         string
	Input      Input
	InputHash  string
	Priority   Priority
	EnqueuedAt time.Time
	NotBefore  time.Time
	Attempts   int
	State      JobState
	WorkerID   string
	LeaseUntil time.Time
}

// RouteKind is how a subject's latest input was answered (§11.1 Route).
type RouteKind string

// The routes.
const (
	RouteCache    RouteKind = "cache"
	RouteProvider RouteKind = "provider"
	RouteQueued   RouteKind = "queued"
	RouteSkipped  RouteKind = "skipped"
)

// SubjectResult maps a repository's subject to the analysis of its latest input.
type SubjectResult struct {
	RepoID     string
	Task       TaskID
	Subject    Subject
	Audience   Audience
	InputHash  string
	CacheKey   string
	Route      RouteKind
	SkipReason string
	UpdatedAt  time.Time
}

// Activity is one router_activity row (Settings › Intelligence › Router activity).
type Activity struct {
	At              time.Time
	RepoID          string
	Task            TaskID
	Tier            Tier
	Route           string // "apple.fm" | "replay" | "cache" | "queued" | "skipped:<reason>"
	ModelGeneration string
	Outcome         string
	DurationMS      int64
	PrincipalID     string
}

// Store keeps the queue, the results and the activity: cache.sqlite (ai_jobs, ai_analyses, ai_subject_results)
// and activity.sqlite (router_activity). Activity may be nil (then nothing is logged).
type Store struct {
	cache, activity *infra.DB
}

// NewStore returns the store over the daemon's cache and activity databases.
func NewStore(cache, activity *infra.DB) (*Store, error) {
	if cache == nil {
		return nil, errors.New("intelligence: no cache database")
	}
	return &Store{cache: cache, activity: activity}, nil
}

func ms(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixMilli()
}

func fromMS(v sql.NullInt64) time.Time {
	if !v.Valid {
		return time.Time{}
	}
	return time.UnixMilli(v.Int64)
}

type manifest struct {
	Evidence []string `json:"evidence"`
	Dropped  int      `json:"dropped,omitempty"`
	Notes    []string `json:"notes,omitempty"`
	Input    *Input   `json:"input,omitempty"`
}

// PutResult stores r under its cache key, replacing an earlier row of the same key.
func (s *Store) PutResult(ctx context.Context, r *Result) error {
	man, _ := json.Marshal(manifest{Evidence: r.Evidence, Dropped: r.Dropped, Notes: r.Notes, Input: r.Input})
	ev, _ := json.Marshal(r.Evidence)
	var out any
	if len(r.Output) > 0 {
		out = string(r.Output)
	}
	valid := 0
	if r.Status == StatusOK {
		valid = 1
	}
	left := 1
	if r.OnDevice {
		left = 0
	}
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO ai_analyses (cache_key, task_id, prompt_version, output_schema_version, provider,
			model_id, model_generation, input_hash, audience, input_manifest, evidence_ids, output, basis, citations_valid, status,
			skip_reason, tokens_in, tokens_out, duration_ms, left_device, created_at, last_hit_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,'hypothesis',?,?,?,?,?,?,?,?,?)`,
			r.CacheKey, string(r.Task), r.PromptVersion, r.OutputSchemaVersion, r.Provider, r.ModelID, r.ModelGeneration,
			r.InputHash, string(r.audience()), string(man), string(ev), out, valid, string(r.Status), nullStr(r.SkipReason),
			r.TokensIn, r.TokensOut, r.DurationMS, left, r.CreatedAt.UnixMilli(), r.CreatedAt.UnixMilli())
		return err
	})
}

func (r *Result) audience() Audience {
	if r.Audience == "" {
		return DefaultAudience
	}
	return r.Audience
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const resultCols = `cache_key, task_id, prompt_version, output_schema_version, provider, model_id, model_generation, input_hash,
	audience, input_manifest, output, status, skip_reason, tokens_in, tokens_out, duration_ms, left_device, created_at, last_hit_at,
	superseded_by_version IS NOT NULL`

func scanResult(sc interface{ Scan(...any) error }) (*Result, error) {
	var r Result
	var task, aud, man, status string
	var out, skip sql.NullString
	var tin, tout, dur sql.NullInt64
	var left int
	var created, hit int64
	if err := sc.Scan(&r.CacheKey, &task, &r.PromptVersion, &r.OutputSchemaVersion, &r.Provider, &r.ModelID, &r.ModelGeneration,
		&r.InputHash, &aud, &man, &out, &status, &skip, &tin, &tout, &dur, &left, &created, &hit, &r.Superseded); err != nil {
		return nil, err
	}
	var m manifest
	_ = json.Unmarshal([]byte(man), &m)
	r.Task, r.Audience, r.Status, r.SkipReason = TaskID(task), Audience(aud), ResultStatus(status), skip.String
	r.Evidence, r.Dropped, r.Notes, r.Input = m.Evidence, m.Dropped, m.Notes, m.Input
	if out.Valid {
		r.Output = json.RawMessage(out.String)
	}
	r.TokensIn, r.TokensOut, r.DurationMS, r.OnDevice = tin.Int64, tout.Int64, dur.Int64, left == 0
	r.CreatedAt, r.LastHitAt = time.UnixMilli(created), time.UnixMilli(hit)
	return &r, nil
}

// Result returns the analysis stored under key; ok is false when there is none.
func (s *Store) Result(ctx context.Context, key string) (*Result, bool, error) {
	r, err := scanResult(s.cache.Readers().QueryRowContext(ctx, `SELECT `+resultCols+` FROM ai_analyses WHERE cache_key = ?`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return r, err == nil, err
}

// CachedResult returns the newest usable analysis of the input under the task's current prompt version, from any
// provider generation (a result of an older generation keeps showing until the new one recomputes it, §11.2).
func (s *Store) CachedResult(ctx context.Context, task TaskID, promptVersion int, inputHash string, aud Audience) (*Result, bool, error) {
	if aud == "" {
		aud = DefaultAudience
	}
	r, err := scanResult(s.cache.Readers().QueryRowContext(ctx, `SELECT `+resultCols+` FROM ai_analyses
		WHERE task_id = ? AND input_hash = ? AND prompt_version = ? AND audience = ? AND status = 'ok' AND superseded_by_version IS NULL
		ORDER BY created_at DESC LIMIT 1`, string(task), inputHash, promptVersion, string(aud)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return r, err == nil, err
}

// SupersededResult returns the newest ok analysis of the input under the task's current prompt version that a newer
// model generation superseded: what keeps showing, marked refreshing, while the recompute is queued.
func (s *Store) SupersededResult(ctx context.Context, task TaskID, promptVersion int, inputHash string, aud Audience) (*Result, bool, error) {
	if aud == "" {
		aud = DefaultAudience
	}
	r, err := scanResult(s.cache.Readers().QueryRowContext(ctx, `SELECT `+resultCols+` FROM ai_analyses
		WHERE task_id = ? AND input_hash = ? AND prompt_version = ? AND audience = ? AND status = 'ok' AND superseded_by_version IS NOT NULL
		ORDER BY created_at DESC LIMIT 1`, string(task), inputHash, promptVersion, string(aud)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return r, err == nil, err
}

// Supersede marks every ok analysis of provider computed by another model generation as superseded (§11.2: a
// generation change keeps the old results showing and recomputes them lazily). superseded_by_version holds the
// row's own prompt version: the recompute runs that prompt on the new generation. It returns how many rows it
// marked.
func (s *Store) Supersede(ctx context.Context, provider, generation string) (n int64, err error) {
	err = s.cache.Update(ctx, func(tx *infra.Tx) error {
		res, err := tx.Exec(`UPDATE ai_analyses SET superseded_by_version = prompt_version
			WHERE provider = ? AND model_generation != ? AND status = 'ok' AND superseded_by_version IS NULL`, provider, generation)
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return n, err
}

// TouchResult records a cache hit.
func (s *Store) TouchResult(ctx context.Context, key string, at time.Time) error {
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`UPDATE ai_analyses SET last_hit_at = ? WHERE cache_key = ?`, at.UnixMilli(), key)
		return err
	})
}

// PutJob adds j unless a job of the same task and input is queued already; added is false then (the queue is
// deduplicated on task and input hash, §11.5). A duplicate keeps the more urgent priority.
func (s *Store) PutJob(ctx context.Context, j *Job) (added bool, err error) {
	in, err := json.Marshal(&j.Input)
	if err != nil {
		return false, err
	}
	err = s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO ai_jobs (id, repo_id, task_id, input_hash, subject_kind, subject_id, priority, enqueued_at,
			not_before, attempts, input, state) VALUES (?,?,?,?,?,?,?,?,?,0,?,'queued')
			ON CONFLICT (task_id, input_hash) DO UPDATE SET priority = MIN(priority, excluded.priority)`,
			j.ID, j.Input.RepoID, string(j.Input.Task), j.InputHash, j.Input.Subject.Kind, j.Input.Subject.ID, int(j.Priority),
			j.EnqueuedAt.UnixMilli(), ms(j.NotBefore), string(in))
		if err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(`SELECT id FROM ai_jobs WHERE task_id = ? AND input_hash = ?`, string(j.Input.Task), j.InputHash).Scan(&id); err != nil {
			return err
		}
		added = id == j.ID
		return nil
	})
	return added, err
}

const jobCols = `id, input, input_hash, priority, enqueued_at, not_before, attempts, state, worker_id, lease_until`

func scanJob(sc interface{ Scan(...any) error }) (*Job, error) {
	var j Job
	var in, state string
	var prio int
	var enq int64
	var nb, lease sql.NullInt64
	var worker sql.NullString
	if err := sc.Scan(&j.ID, &in, &j.InputHash, &prio, &enq, &nb, &j.Attempts, &state, &worker, &lease); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(in), &j.Input); err != nil {
		return nil, fmt.Errorf("intelligence: job %s: unreadable input: %w", j.ID, err)
	}
	j.Priority, j.State, j.WorkerID = Priority(prio), JobState(state), worker.String
	j.EnqueuedAt, j.NotBefore, j.LeaseUntil = time.UnixMilli(enq), fromMS(nb), fromMS(lease)
	return &j, nil
}

// Job returns one job; ok is false when it is gone.
func (s *Store) Job(ctx context.Context, id string) (*Job, bool, error) {
	j, err := scanJob(s.cache.Readers().QueryRowContext(ctx, `SELECT `+jobCols+` FROM ai_jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return j, err == nil, err
}

// Runnable lists up to limit jobs that a worker may take at now: queued (or claimed with an expired lease) and past
// not_before, most urgent first, then oldest.
func (s *Store) Runnable(ctx context.Context, now time.Time, limit int) ([]*Job, error) {
	t := now.UnixMilli()
	rows, err := s.cache.Readers().QueryContext(ctx, `SELECT `+jobCols+` FROM ai_jobs
		WHERE (state = 'queued' OR lease_until < ?) AND (not_before IS NULL OR not_before <= ?)
		ORDER BY priority, enqueued_at LIMIT ?`, t, t, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ErrNotClaimable means the job is gone or another worker holds it.
var ErrNotClaimable = errors.New("intelligence: the job is no longer available")

// ClaimJob gives the job to worker until lease, if it is queued or its last lease ran out.
func (s *Store) ClaimJob(ctx context.Context, id, worker string, now, lease time.Time) (*Job, error) {
	var j *Job
	err := s.cache.Update(ctx, func(tx *infra.Tx) error {
		res, err := tx.Exec(`UPDATE ai_jobs SET state = 'claimed', worker_id = ?, lease_until = ?, attempts = attempts + 1
			WHERE id = ? AND (state = 'queued' OR lease_until < ? OR worker_id = ?)`, worker, lease.UnixMilli(), id, now.UnixMilli(), worker)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotClaimable
		}
		j, err = scanJob(tx.QueryRow(`SELECT `+jobCols+` FROM ai_jobs WHERE id = ?`, id))
		return err
	})
	return j, err
}

// ExtendLease moves a claimed job's lease, if worker still holds it.
func (s *Store) ExtendLease(ctx context.Context, id, worker string, lease time.Time) error {
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		res, err := tx.Exec(`UPDATE ai_jobs SET lease_until = ? WHERE id = ? AND state = 'claimed' AND worker_id = ?`, lease.UnixMilli(), id, worker)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotClaimable
		}
		return nil
	})
}

// ReleaseJob returns a claimed job to the queue (its worker left, or interactive work pre-empted it), not before nb.
func (s *Store) ReleaseJob(ctx context.Context, id string, nb time.Time) error {
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`UPDATE ai_jobs SET state = 'queued', worker_id = NULL, lease_until = NULL, not_before = ? WHERE id = ?`, ms(nb), id)
		return err
	})
}

// ReleaseWorker returns every job worker holds to the queue.
func (s *Store) ReleaseWorker(ctx context.Context, worker string) error {
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`UPDATE ai_jobs SET state = 'queued', worker_id = NULL, lease_until = NULL WHERE worker_id = ?`, worker)
		return err
	})
}

// DeleteJob removes a finished job.
func (s *Store) DeleteJob(ctx context.Context, id string) error {
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`DELETE FROM ai_jobs WHERE id = ?`, id)
		return err
	})
}

// QueueCounts counts the queued and claimed jobs of a repository ("" = every repository).
func (s *Store) QueueCounts(ctx context.Context, repoID string) (queued, running int, err error) {
	err = s.cache.Readers().QueryRowContext(ctx, `SELECT COALESCE(SUM(state = 'queued'), 0), COALESCE(SUM(state = 'claimed'), 0)
		FROM ai_jobs WHERE ? = '' OR repo_id = ?`, repoID, repoID).Scan(&queued, &running)
	return queued, running, err
}

// BindSubject records the latest input of a subject and how it was answered.
func (s *Store) BindSubject(ctx context.Context, b *SubjectResult) error {
	aud := b.Audience
	if aud == "" {
		aud = DefaultAudience
	}
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO ai_subject_results (repo_id, task_id, subject_kind, subject_id, audience, input_hash,
			cache_key, route, skip_reason, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			b.RepoID, string(b.Task), b.Subject.Kind, b.Subject.ID, string(aud), b.InputHash, nullStr(b.CacheKey), string(b.Route),
			nullStr(b.SkipReason), b.UpdatedAt.UnixMilli())
		return err
	})
}

// SettleSubjects points every subject waiting on (task, input hash, audience) at its finished analysis.
func (s *Store) SettleSubjects(ctx context.Context, task TaskID, inputHash string, aud Audience, key string, route RouteKind, skip string, at time.Time) error {
	if aud == "" {
		aud = DefaultAudience
	}
	return s.cache.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`UPDATE ai_subject_results SET cache_key = ?, route = ?, skip_reason = ?, updated_at = ?
			WHERE task_id = ? AND input_hash = ? AND audience = ?`, nullStr(key), string(route), nullStr(skip), at.UnixMilli(),
			string(task), inputHash, string(aud))
		return err
	})
}

// SubjectResults lists a subject's bindings, one per task and audience, sorted by task.
func (s *Store) SubjectResults(ctx context.Context, repoID string, subj Subject) ([]SubjectResult, error) {
	rows, err := s.cache.Readers().QueryContext(ctx, `SELECT task_id, audience, input_hash, cache_key, route, skip_reason, updated_at
		FROM ai_subject_results WHERE repo_id = ? AND subject_kind = ? AND subject_id = ? ORDER BY task_id, audience`, repoID, subj.Kind, subj.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SubjectResult
	for rows.Next() {
		b := SubjectResult{RepoID: repoID, Subject: subj}
		var task, aud, route string
		var key, skip sql.NullString
		var at int64
		if err := rows.Scan(&task, &aud, &b.InputHash, &key, &route, &skip, &at); err != nil {
			return nil, err
		}
		b.Task, b.Audience, b.CacheKey, b.Route, b.SkipReason, b.UpdatedAt = TaskID(task), Audience(aud), key.String, RouteKind(route), skip.String, time.UnixMilli(at)
		out = append(out, b)
	}
	return out, rows.Err()
}

// AppendActivity logs one router decision. bytes_sent is always 0 in v1: nothing leaves the Mac.
func (s *Store) AppendActivity(ctx context.Context, a *Activity) error {
	if s.activity == nil {
		return nil
	}
	return s.activity.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO router_activity (at, repo_id, task_id, tier, route, model_generation, bytes_sent, outcome,
			duration_ms, principal_id) VALUES (?,?,?,?,?,?,0,?,?,?)`, a.At.UnixMilli(), nullStr(a.RepoID), string(a.Task), string(a.Tier),
			a.Route, nullStr(a.ModelGeneration), a.Outcome, a.DurationMS, nullStr(a.PrincipalID))
		return err
	})
}

// Activities lists the newest router decisions of a repository ("" = all), newest first.
func (s *Store) Activities(ctx context.Context, repoID string, limit int) ([]Activity, error) {
	if s.activity == nil {
		return nil, nil
	}
	rows, err := s.activity.Readers().QueryContext(ctx, `SELECT at, COALESCE(repo_id,''), task_id, tier, route, COALESCE(model_generation,''),
		outcome, COALESCE(duration_ms,0), COALESCE(principal_id,'') FROM router_activity WHERE ? = '' OR repo_id = ? ORDER BY at DESC, id DESC LIMIT ?`,
		repoID, repoID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Activity
	for rows.Next() {
		var a Activity
		var at int64
		var task, tier string
		if err := rows.Scan(&at, &a.RepoID, &task, &tier, &a.Route, &a.ModelGeneration, &a.Outcome, &a.DurationMS, &a.PrincipalID); err != nil {
			return nil, err
		}
		a.At, a.Task, a.Tier = time.UnixMilli(at), TaskID(task), Tier(tier)
		out = append(out, a)
	}
	return out, rows.Err()
}
