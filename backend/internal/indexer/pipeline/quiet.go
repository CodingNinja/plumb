package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"

	"plumb.app/backend/internal/curation"
	"plumb.app/backend/internal/store"
)

// QUIET PERIODIC CHECK (read this before changing it).
//
// Every 10 minutes the watcher asks for a safety check that catches file changes it may have missed. Before this,
// that check ran the whole pipeline (documents, links, findings, publish) even when nothing had changed, so the app
// showed "indexing" and "Findings for <branch> are ready" for several minutes of every ten, forever.
//
// Now a periodic check ends here, silently, when ALL of these hold: the last run completed, no snapshot's files or
// documents differ from what that run saw, the snapshots' tips and states are the same, the as-of day has not
// rolled over (findings that age only change at local midnight, LocalDayBoundaryAsOf), and the indexing versions
// are the same, and the corrections file (.plumb/curation.json) is the same: a correction changes what the matching
// engines answer, even when git or the scan does not see the file (ignored, or not yet committed). Anything else runs the full pipeline as before. Jobs that are not periodic (file changes, settings
// changes, wake, mount, launch) are never skipped.

// runMark is what a completed run saw.
type runMark struct {
	asOf     int64
	versions Versions
	snaps    map[store.SnapshotKey]string // key to state and tip
	curation string                       // the corrections file's fingerprint (curationMark)
}

func (p *Pipeline) snapMarks(snaps []store.Snapshot) map[store.SnapshotKey]string {
	out := make(map[store.SnapshotKey]string, len(snaps))
	for i := range snaps {
		out[snaps[i].Key] = fmt.Sprintf("%v|%v", snaps[i].State, snaps[i].Tip)
	}
	return out
}

// quietCheck syncs the snapshot rows and reports whether nothing changed since the last completed run. It returns
// the before-state it captured, so a run that is not quiet carries on with it.
func (p *Pipeline) quietCheck(ctx context.Context, st *passes, j *Job, pl plan) (bool, map[store.SnapshotKey]*snapState, error) {
	before, err := p.captureBefore(ctx, st, j, pl)
	if err != nil {
		return false, nil, err
	}
	if err := p.sync(ctx, st, j, pl); err != nil {
		return false, nil, err
	}
	last := p.lastRun
	if last == nil || last.asOf != p.d.AsOf() || !last.versions.Equal(j.Versions) {
		return false, before, nil
	}
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return false, nil, err
	}
	if !maps.Equal(last.snaps, p.snapMarks(snaps)) || last.curation != p.curationMark(ctx) {
		return false, before, nil
	}
	for k, b := range before {
		after, err := capture(ctx, st, k)
		if err != nil {
			return false, nil, err
		}
		if after == nil || !maps.Equal(b.files, after.files) || !maps.Equal(b.docs, after.docs) {
			return false, before, nil
		}
	}
	p.log.DebugContext(ctx, "pipeline: periodic check found nothing new; nothing re-derived")
	return true, before, nil
}

// rememberRun records what a completed run saw. The caller holds p.mu.
func (p *Pipeline) rememberRun(ctx context.Context, st *passes, j *Job) {
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		p.lastRun = nil
		return
	}
	p.lastRun = &runMark{asOf: p.d.AsOf(), versions: j.Versions, snaps: p.snapMarks(snaps), curation: p.curationMark(ctx)}
}

// curationMark is a fingerprint of the corrections file: "" when there is none, "unreadable" when it cannot be read.
func (p *Pipeline) curationMark(ctx context.Context) string {
	data, ok, err := curation.Read(ctx, p.d.Source)
	switch {
	case err != nil:
		return "unreadable"
	case !ok:
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}
