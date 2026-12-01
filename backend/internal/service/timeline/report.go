package timeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/changereport"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/markdown/fingerprint"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

type indexFiler interface{ IndexFile() *files.IndexFile }

// pair is the two versions of one document that a change report or line diff compares. A zero content id is the
// uncommitted working copy (read from the active worktree).
type pair struct {
	uid                core.DocUID
	oldOID, newOID     core.ContentOID
	oldPath, newPath   core.RepoPath
	fromCommit, toComm string
	ex                 derive.Extractor
}

// resolvePair maps the two commits of a request to the document's two contents (from its stored revisions) and
// opens the extractor that reads them.
func resolvePair(ctx context.Context, r kit.Repo, docUID, from, to string) (*pair, error) {
	uid, err := parseDoc(docUID)
	if err != nil {
		return nil, err
	}
	p := &pair{uid: uid, fromCommit: from, toComm: to}
	fromRev, err := revisionAtCommit(ctx, r, uid, from)
	if err != nil {
		return nil, err
	}
	p.oldOID, p.oldPath = fromRev.Content, fromRev.Path
	if to != "" {
		toRev, err := revisionAtCommit(ctx, r, uid, to)
		if err != nil {
			return nil, err
		}
		p.newOID, p.newPath = toRev.Content, toRev.Path
	} else {
		revs, _, err := r.Readers().Documents.Revisions(ctx, uid, store.Page{Limit: 1})
		if err != nil {
			return nil, err
		}
		p.newPath = fromRev.Path
		if len(revs) > 0 {
			p.newPath = revs[0].Path
		}
	}
	rec, err := r.Index().Repository(ctx)
	if err != nil {
		return nil, err
	}
	sel, err := pipeline.DefaultSelector()
	if err != nil {
		return nil, err
	}
	p.ex, err = derive.NewExtractor(&derive.ExtractorDeps{Source: r.Source(), Selector: sel, Worktree: kit.ActiveRoot(r, &rec)})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// revisionAtCommit is the document's revision at a commit: the one that commit made, else the latest one at or
// before the commit's time (a commit that did not touch the document leaves it as it was).
func revisionAtCommit(ctx context.Context, r kit.Repo, uid core.DocUID, commit string) (store.RevisionRecord, error) {
	oid, err := core.ParseObjectID(commit)
	if err != nil {
		return store.RevisionRecord{}, fmt.Errorf("%w: commit: %w", gen.ErrInvalidParams, err)
	}
	c, err := r.Readers().Index.Commit(ctx, oid)
	if err != nil {
		return store.RevisionRecord{}, err
	}
	at := c.Commit.CommittedAt.Truncate(1e9)
	for page := (store.Page{Limit: 50}); ; {
		revs, next, err := r.Readers().Documents.Revisions(ctx, uid, page)
		if err != nil {
			return store.RevisionRecord{}, err
		}
		for i := range revs {
			if revs[i].Commit == oid || !revs[i].CommitTime.Truncate(1e9).After(at) {
				if revs[i].Content.IsZero() {
					return store.RevisionRecord{}, fmt.Errorf("%w: the document did not exist at that version", store.ErrNotFound)
				}
				return revs[i], nil
			}
		}
		if next == "" {
			return store.RevisionRecord{}, fmt.Errorf("%w: the document did not exist at that version", store.ErrNotFound)
		}
		page.Cursor = next
	}
}

func reportOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsChangeReportParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	pr, err := resolvePair(ctx, r, p.DocUID, p.FromCommit, p.ToCommit)
	if err != nil {
		return nil, err
	}
	rep, newSections, err := cachedReport(ctx, r, pr)
	if err != nil {
		return nil, err
	}
	lines, err := lineDiffOf(ctx, pr)
	if err != nil {
		return nil, err
	}
	var added, removed int64
	for i := range lines {
		switch lines[i].Kind {
		case gen.LineChangeKindAdded:
			added++
		case gen.LineChangeKindRemoved:
			removed++
		case gen.LineChangeKindContext:
		}
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	c := rep.Counts
	facts := gen.ChangeReportFacts{
		SectionsAdded: int64(c.SectionsAdded), SectionsRemoved: int64(c.SectionsRemoved),
		SectionsModified: int64(c.SectionsModified + c.SectionsMoved), RewriteRatio: rep.RewriteRatio,
		LinesAdded: added, LinesRemoved: removed, TasksCompleted: int64(c.TasksCompleted),
		ClaimChanges: []gen.ChangeReportClaim{}, LinksAdded: plainLinks(rep.LinksAdded), LinksRemoved: plainLinks(rep.LinksRemoved),
	}
	for _, cc := range rep.ClaimChanges {
		key, o, n := describeClaimChange(cc.Old, cc.New)
		facts.ClaimChanges = append(facts.ClaimChanges, gen.ChangeReportClaim{Key: key, Old: o, New: n, Section: newSections[cc.Key]})
	}
	return &gen.ChangeReport{
		DocUID: pr.uid.String(), Path: pr.newPath.String(), FromCommit: p.FromCommit, ToCommit: p.ToCommit,
		Headline: rep.Headline, Facts: facts, Meta: meta,
	}, nil
}

// cachedReport answers from change_reports (content-addressed) and computes and stores on a miss; a working copy
// (zero content id) is never stored. newSections maps a claim key to the heading of the section it sits in.
func cachedReport(ctx context.Context, r kit.Repo, pr *pair) (changereport.Report, map[string]string, error) {
	var views *recindex.Views
	cacheable := !pr.oldOID.IsZero() && !pr.newOID.IsZero()
	if f, ok := r.(indexFiler); ok && f.IndexFile() != nil && cacheable {
		views, _ = recindex.NewViews(f.IndexFile().DB(), r.ID().String())
	}
	ov, _, err := versionOf(ctx, pr.ex, pr.oldOID, pr.oldPath)
	if err != nil {
		return changereport.Report{}, nil, err
	}
	nv, heads, err := versionOf(ctx, pr.ex, pr.newOID, pr.newPath)
	if err != nil {
		return changereport.Report{}, nil, err
	}
	if views != nil {
		if rec, err := views.ChangeReport(ctx, pr.oldOID.String(), pr.newOID.String(), changereport.RuleVersion); err == nil {
			var rep changereport.Report
			if json.Unmarshal(rec.Report, &rep) == nil {
				return rep, heads, nil
			}
		} else if !errors.Is(err, store.ErrNotFound) {
			return changereport.Report{}, nil, err
		}
	}
	rep := changereport.Build(ov, nv)
	if views != nil {
		if raw, err := rep.JSON(); err == nil {
			put := store.ChangeReportRecord{OldContentOID: pr.oldOID.String(), NewContentOID: pr.newOID.String(),
				RuleVersion: changereport.RuleVersion, Report: raw, RewriteRatio: rep.RewriteRatio}
			// Caching is best effort: the report is right either way.
			_ = views.Update(ctx, func(tx store.ViewTx) error {
				return tx.PutChangeReports(func(yield func(store.ChangeReportRecord) bool) { yield(put) })
			})
		}
	}
	return rep, heads, nil
}

// versionOf reads one version through the adapter and maps it to the engine's plain input; heads maps each claim
// key to its section heading.
func versionOf(ctx context.Context, ex derive.Extractor, oid core.ContentOID, path core.RepoPath) (*changereport.Version, map[string]string, error) {
	out, avail, err := ex.Output(ctx, oid, path)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	if avail != repo.Present {
		return nil, nil, fmt.Errorf("%w: that version of %s is not available on this Mac", store.ErrNotFound, path)
	}
	v := &changereport.Version{}
	heading := map[int]string{}
	for i := range out.Sections {
		sc := &out.Sections[i]
		heading[sc.Ordinal] = sc.Heading
		v.Sections = append(v.Sections, changereport.Section{
			Ordinal: sc.Ordinal, Level: sc.Level, Heading: sc.Heading, Anchor: sc.Anchor, Path: sc.Path,
			WordCount: sc.WordCount, BodySHA256: sc.BodySHA256, SimHash: sc.SimHash,
			HasSimHash: sc.SimHash != 0 && sc.WordCount >= fingerprint.SimHashMinWords,
			TasksTotal: sc.Tasks.Total, TasksChecked: sc.Tasks.Checked,
		})
	}
	heads := map[string]string{}
	for i := range out.Claims {
		c := &out.Claims[i]
		sum := sha256.Sum256([]byte(c.MaskedText))
		key := hex.EncodeToString(sum[:])
		v.Claims = append(v.Claims, changereport.Claim{Key: key, Sig: c.ValueSignature, Text: c.Text})
		if _, ok := heads[key]; !ok {
			heads[key] = heading[c.SectionOrdinal]
		}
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
	return v, heads, nil
}

// plainLinks turns "kind|target#anchor" into what a person reads: the target, with its heading when there is one.
func plainLinks(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, rest, ok := strings.Cut(s, "|"); ok {
			s = rest
		}
		out = append(out, strings.TrimSuffix(s, "#"))
	}
	return out
}

var linkWords = map[string]bool{"is": true, "are": true, "was": true, "were": true, "to": true, "of": true, "the": true,
	"at": true, "be": true, "set": true, "a": true, "an": true, "now": true, "by": true, "in": true, "as": true, "from": true}

// describeClaimChange says what a changed sentence is about and what the value was and became, in plain words:
// "The broadcast rate is 10 Hz." to "The broadcast rate is 20 Hz." gives ("broadcast rate", "10 Hz", "20 Hz").
func describeClaimChange(oldText, newText string) (key, oldV, newV string) {
	a, b := strings.Fields(oldText), strings.Fields(newText)
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	if pre == len(a) && pre == len(b) || pre == 0 && suf == 0 {
		return "statement", strings.TrimSpace(oldText), strings.TrimSpace(newText)
	}
	oldMid, newMid := a[pre:len(a)-suf], b[pre:len(b)-suf]
	// A short unit right after the value ("Hz.") belongs to the value.
	if suf > 0 {
		u := a[len(a)-suf]
		if bare := strings.Trim(u, ".,;:)"); len(bare) <= 4 && bare != "" && len(oldMid) > 0 && len(newMid) > 0 {
			oldMid, newMid = append(append([]string{}, oldMid...), u), append(append([]string{}, newMid...), u)
		}
	}
	words := a[:pre]
	for len(words) > 0 && linkWords[strings.ToLower(strings.Trim(words[len(words)-1], ",:"))] {
		words = words[:len(words)-1]
	}
	if len(words) > 3 {
		words = words[len(words)-3:]
	}
	for len(words) > 1 && linkWords[strings.ToLower(words[0])] {
		words = words[1:]
	}
	key = strings.ToLower(strings.Trim(strings.Join(words, " "), " ,:;"))
	if key == "" {
		key = "statement"
	}
	clean := func(m []string) string { return strings.TrimSpace(strings.Trim(strings.Join(m, " "), ",;:")) }
	return key, strings.TrimRight(clean(oldMid), "."), strings.TrimRight(clean(newMid), ".")
}
