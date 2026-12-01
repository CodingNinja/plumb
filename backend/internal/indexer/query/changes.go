package query

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/changereport"
	"plumb.app/backend/internal/markdown/fingerprint"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/index"
)

// ErrContentUnavailable is returned by ChangeReport when a version cannot be read (for example a partial clone
// without the blob); nothing is cached then.
var ErrContentUnavailable = errors.New("query: content unavailable")

// OutputSource gives the adapter output of a content; derive.Extractor satisfies it. The caller passes the
// pipeline's extractor (the service holds no adapter selector).
type OutputSource interface {
	Output(ctx context.Context, oid core.ContentOID, path core.RepoPath) (adapter.Output, repo.Availability, error)
}

// ChangeReportRequest names the two versions of one document. Path is where the document lives (it selects the
// adapter); both versions are read as at Path.
type ChangeReportRequest struct {
	Old, New core.ContentOID
	Path     core.RepoPath
	Outputs  OutputSource
}

// ChangeReportResult is the report and its stored JSON.
type ChangeReportResult struct {
	Report changereport.Report
	// JSON is the stored deterministic form; Cached says it came from change_reports.
	JSON   []byte
	Cached bool
}

// ChangeReport answers what changed between two contents of a document. It reads change_reports first (L1,
// content-addressed: the key is the two content oids and the rule version) and computes and stores on a miss.
// Line-level diffs are never stored (on demand only).
func (s *Service) ChangeReport(ctx context.Context, req *ChangeReportRequest) (ChangeReportResult, error) {
	if req.Outputs == nil || req.Old.IsZero() || req.New.IsZero() {
		return ChangeReportResult{}, errors.New("query: change report needs both content oids and an output source")
	}
	x, err := s.d.Files.Index(ctx, s.d.RepoID)
	if err != nil {
		return ChangeReportResult{}, fmt.Errorf("query: open index: %w", err)
	}
	views, err := index.NewViews(x.DB(), s.d.RepoID.String())
	if err != nil {
		return ChangeReportResult{}, err
	}
	oldS, newS := req.Old.String(), req.New.String()
	rec, err := views.ChangeReport(ctx, oldS, newS, changereport.RuleVersion)
	switch {
	case err == nil:
		var r changereport.Report
		if err := json.Unmarshal(rec.Report, &r); err != nil {
			return ChangeReportResult{}, fmt.Errorf("query: stored change report: %w", err)
		}
		return ChangeReportResult{Report: r, JSON: rec.Report, Cached: true}, nil
	case !errors.Is(err, store.ErrNotFound):
		return ChangeReportResult{}, err
	}

	ov, err := versionOf(ctx, req.Outputs, req.Old, req.Path)
	if err != nil {
		return ChangeReportResult{}, err
	}
	nv, err := versionOf(ctx, req.Outputs, req.New, req.Path)
	if err != nil {
		return ChangeReportResult{}, err
	}
	r := changereport.Build(ov, nv)
	raw, err := r.JSON()
	if err != nil {
		return ChangeReportResult{}, fmt.Errorf("query: encode change report: %w", err)
	}
	put := store.ChangeReportRecord{OldContentOID: oldS, NewContentOID: newS,
		RuleVersion: changereport.RuleVersion, Report: raw, RewriteRatio: r.RewriteRatio}
	if err := views.Update(ctx, func(tx store.ViewTx) error {
		return tx.PutChangeReports(func(yield func(store.ChangeReportRecord) bool) { yield(put) })
	}); err != nil {
		return ChangeReportResult{}, fmt.Errorf("query: store change report: %w", err)
	}
	return ChangeReportResult{Report: r, JSON: raw}, nil
}

func versionOf(ctx context.Context, src OutputSource, oid core.ContentOID, path core.RepoPath) (*changereport.Version, error) {
	out, avail, err := src.Output(ctx, oid, path)
	if err != nil {
		return nil, fmt.Errorf("query: read %s: %w", oid, err)
	}
	if avail != repo.Present {
		return nil, fmt.Errorf("%w: %s", ErrContentUnavailable, oid)
	}
	return versionFromOutput(&out), nil
}

// versionFromOutput maps an adapter output to the engine's plain input.
func versionFromOutput(out *adapter.Output) *changereport.Version {
	v := &changereport.Version{}
	for i := range out.Sections {
		sc := &out.Sections[i]
		v.Sections = append(v.Sections, changereport.Section{
			Ordinal: sc.Ordinal, Level: sc.Level, Heading: sc.Heading, Anchor: sc.Anchor, Path: sc.Path,
			WordCount: sc.WordCount, BodySHA256: sc.BodySHA256, SimHash: sc.SimHash,
			HasSimHash:   sc.SimHash != 0 && sc.WordCount >= fingerprint.SimHashMinWords,
			TasksTotal:   sc.Tasks.Total,
			TasksChecked: sc.Tasks.Checked,
		})
	}
	for i := range out.Claims {
		c := &out.Claims[i]
		sum := sha256.Sum256([]byte(c.MaskedText))
		v.Claims = append(v.Claims, changereport.Claim{Key: hex.EncodeToString(sum[:]), Sig: c.ValueSignature, Text: c.Text})
	}
	for i := range out.Links {
		l := &out.Links[i]
		target := l.TargetPath
		if target == "" {
			target = l.Destination
		}
		v.Links = append(v.Links, string(l.Kind)+"|"+target+"#"+l.TargetAnchor)
	}
	for i := range out.Decisions {
		d := &out.Decisions[i]
		v.Decisions = append(v.Decisions, changereport.Status{Key: d.Key, Title: d.Title, Status: string(d.Status)})
	}
	for i := range out.Ideas {
		d := &out.Ideas[i]
		v.Ideas = append(v.Ideas, changereport.Status{Key: d.Key, Title: d.Title, Status: string(d.Status)})
	}
	return v
}
