package findings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// listOp is findings.list: the findings of a scope's snapshot (or of one document), filtered by effective state and
// severity (and, with held_by_quiet_start, to the ones the quiet start holds back from Today), most severe first, with
// the counts by state of the whole scope. Each row says whether the quiet start holds it; held_count is how many in the
// chosen states and severities it holds.
func listOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.FindingsListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	offset, err := strconv.Atoi(string(page.Cursor))
	if page.Cursor != "" && (err != nil || offset < 0) {
		return nil, fmt.Errorf("%w: cursor", store.ErrInvalidCursor)
	}
	fr, err := findingReader(r)
	if err != nil {
		return nil, err
	}
	v, err := loadView(ctx, call.Runtime, r, fr, snap.Key)
	if err != nil {
		return nil, err
	}
	var filter store.FindingFilter
	if p.DocUID != "" {
		filter.SubjectKind, filter.SubjectID = engine.NodeDoc, p.DocUID
	}
	states := p.States
	if len(states) == 0 {
		states = []gen.FindingState{gen.FindingStateConfirmed, gen.FindingStateSuspected}
	}
	held, err := heldByQuietStart(ctx, fr, snap.Key)
	if err != nil {
		return nil, err
	}
	res := &gen.FindingsListResult{Findings: []gen.FindingRow{}, Counts: gen.FindingCounts{NotComputed: []string{"resolved"}}}
	id := r.ID().String()
	seen := 0
	err = eachFinding(ctx, fr, snap.Key, filter, func(rec *store.FindingRecord) error {
		if p.Path != "" && !aboutFile(rec, p.Path) {
			return nil
		}
		if v.turnedOff(rec) {
			return nil // its check is turned off in Settings: not raised, so not listed or counted
		}
		e := v.effectiveOf(rec)
		count(&res.Counts, e.State)
		if !slices.Contains(states, e.State) || (len(p.Severities) > 0 && !slices.Contains(p.Severities, severity(rec.Severity))) {
			return nil
		}
		isHeld := held[rec.Fingerprint]
		if isHeld {
			res.HeldCount++
		}
		if p.HeldByQuietStart && !isHeld {
			return nil
		}
		seen++
		switch {
		case seen <= offset:
		case len(res.Findings) < int(min(int64(call.Limits.Max), int64(page.Limit))):
			row := v.row(id, rec, &e)
			row.HeldByQuietStart = isHeld
			res.Findings = append(res.Findings, row)
		case res.NextCursor == "":
			res.NextCursor = call.Next(store.Cursor(strconv.Itoa(offset + len(res.Findings))))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return res, nil
}

// aboutFile reports whether the finding is about the file: its subject is the file, or one of its evidence rows names it
// (the file page's "what needs attention"). A path ending in "/" is a folder: the finding is about anything under it,
// a document included (the folder page's "what needs attention").
func aboutFile(rec *store.FindingRecord, path string) bool {
	if strings.HasSuffix(path, "/") {
		under := func(p string) bool { return strings.HasPrefix(p, path) }
		return under(rec.Subject.Path) || (rec.Subject.Kind == engine.NodeFile && under(rec.Subject.ID)) ||
			slices.ContainsFunc(rec.Evidence, func(e engine.Evidence) bool { return under(e.Path) })
	}
	if rec.Subject.Kind == engine.NodeFile && (rec.Subject.Path == path || rec.Subject.ID == path) {
		return true
	}
	return slices.ContainsFunc(rec.Evidence, func(e engine.Evidence) bool { return e.Path == path })
}

// count adds one finding in state s to the counts.
func count(c *gen.FindingCounts, s gen.FindingState) {
	switch s {
	case gen.FindingStateConfirmed:
		c.Confirmed++
	case gen.FindingStateSuspected:
		c.Suspected++
	case gen.FindingStateHistorical:
		c.Historical++
	case gen.FindingStateIntentionalException:
		c.IntentionalException++
	case gen.FindingStateDismissed:
		c.Dismissed++
	case gen.FindingStateVerifiedCorrect:
		c.VerifiedCorrect++
	case gen.FindingStateResolved:
		c.Resolved++
	case gen.FindingStateSuppressed:
		c.Suppressed++
	}
}

// located is a finding found by its opaque id.
type located struct {
	r    kit.Repo
	snap store.Snapshot
	fr   store.FindingReader
	rec  store.FindingRecord
}

// locate finds the finding of an opaque id: in its repository's default snapshot, else in any other snapshot that
// holds it (a finding of a branch or worktree only).
func locate(ctx context.Context, rt kit.Runtime, id string) (*located, error) {
	repoID, fp, err := splitID("finding_id", id)
	if err != nil {
		return nil, err
	}
	r, err := rt.Repo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	fr, err := findingReader(r)
	if err != nil {
		return nil, err
	}
	def, err := defaultSnapshot(ctx, r)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if err == nil {
		rec, err := fr.Finding(ctx, def.Key, fp)
		if err == nil {
			return &located{r: r, snap: def, fr: fr, rec: rec}, nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		snaps, next, err := r.Index().Snapshots(ctx, page)
		if err != nil {
			return nil, err
		}
		for i := range snaps {
			if snaps[i].State == store.SnapshotEvicted || snaps[i].Key == def.Key {
				continue
			}
			rec, err := fr.Finding(ctx, snaps[i].Key, fp)
			if err == nil {
				return &located{r: r, snap: snaps[i], fr: fr, rec: rec}, nil
			}
			if !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
		}
		if next == "" {
			return nil, fmt.Errorf("%w: finding %s", store.ErrNotFound, id)
		}
		page.Cursor = next
	}
}

// getOp is findings.get.
func getOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.FindingsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	l, err := locate(ctx, call.Runtime, p.FindingID)
	if err != nil {
		return nil, err
	}
	v, err := loadView(ctx, call.Runtime, l.r, l.fr, l.snap.Key)
	if err != nil {
		return nil, err
	}
	e := v.effectiveOf(&l.rec)
	d := v.detail(l.r.ID().String(), &l.rec, &e)
	if d.Meta, err = kit.MetaOf(ctx, l.r, &l.snap); err != nil {
		return nil, err
	}
	return d, nil
}
