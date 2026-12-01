package intelligence

import "context"

// MaxPartial is the most text kept for a running job (16 KiB, the ai.job.progress limit).
const MaxPartial = 16 << 10

// streamState holds the text each running job has written so far (streaming, m89-02 decision 9). It lives in memory
// only: a partial is never stored, and the stored result replaces it when the job completes.
type streamState struct {
	partial map[string]string
}

// SetPartial records the text a worker has written so far for a job it holds, replacing the earlier partial. It
// returns ErrNotClaimable when the worker does not hold the job.
func (r *Router) SetPartial(workerID, jobID, text string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.workers[workerID]
	if !ok {
		return ErrUnknownWorker
	}
	if _, held := w.claimed[jobID]; !held {
		return ErrNotClaimable
	}
	if len(text) > MaxPartial {
		text = text[:MaxPartial]
	}
	if r.stream.partial == nil {
		r.stream.partial = map[string]string{}
	}
	r.stream.partial[jobID] = text
	return nil
}

// Partial is the text written so far for a running job, or "".
func (r *Router) Partial(jobID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stream.partial[jobID]
}

func (r *Router) clearPartial(jobID string) {
	r.mu.Lock()
	delete(r.stream.partial, jobID)
	r.mu.Unlock()
}

// RunningJob is a job a worker holds, with the text written so far.
type RunningJob struct {
	JobID   string
	Task    TaskID
	Partial string
}

// Running lists the jobs a worker holds now, each with its partial text.
func (r *Router) Running(ctx context.Context, workerID string) []RunningJob {
	r.mu.Lock()
	w, ok := r.workers[workerID]
	var ids []string
	if ok {
		for id := range w.claimed {
			ids = append(ids, id)
		}
	}
	r.mu.Unlock()
	var out []RunningJob
	for _, id := range ids {
		j, found, err := r.store.Job(ctx, id)
		if err != nil || !found {
			continue
		}
		out = append(out, RunningJob{JobID: id, Task: j.Input.Task, Partial: r.Partial(id)})
	}
	return out
}
