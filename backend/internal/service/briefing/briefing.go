package briefing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	eng "plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

const (
	version = "1"
	// maxPages bounds how many pages of documents or files one answer reads.
	maxPages = 100
	// wordsPerMinute is a typical silent reading speed; a document takes at least a minute.
	wordsPerMinute = 200
	// bytesPerWord is the average English word with its space.
	bytesPerWord = 6
)

// Chooser picks the "aha" card: the one surprising, true finding shown first. fp-42b provides the real one; until
// then Choose returns nil and the card is absent.
type Chooser interface {
	Choose(ctx context.Context, r kit.Repo, snap *store.Snapshot, b *eng.Briefing) *gen.RepoBriefingAha
}

type noChooser struct{}

func (noChooser) Choose(context.Context, kit.Repo, *store.Snapshot, *eng.Briefing) *gen.RepoBriefingAha {
	return nil
}

// DefaultChooser is the chooser the op uses; fp-42b replaces it.
var DefaultChooser Chooser = noChooser{}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{func() kit.Contribution {
		return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodReposBriefing, Handler: briefingOp,
			Limits: kit.Limits{Default: 1, Max: 1}}
	}}
}

type indexFiler interface{ IndexFile() *files.IndexFile }

func briefingOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposBriefingParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	return Assemble(ctx, r)
}

// Assemble builds the briefing of repository r's default snapshot.
func Assemble(ctx context.Context, r kit.Repo) (*gen.RepoBriefing, error) {
	res := &gen.RepoBriefing{
		State: gen.RepoBriefingStateScanning, AsOf: time.Now().UTC(),
		Strata: []gen.RepoBriefingStratum{}, Systems: []gen.RepoBriefingSystem{}, ReadFirst: []gen.RepoBriefingReadFirst{},
		ActiveWork: []gen.RepoBriefingLine{}, ThinSpots: []gen.RepoBriefingLine{},
		Abandoned:   gen.RepoBriefingAbandoned{Sample: []string{}},
		EntryPoints: []string{}, Notes: []string{},
	}
	snap, err := kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if errors.Is(err, store.ErrNotFound) {
		// Nothing is indexed yet: the first read is still under way.
		res.Meta = gen.ResultMeta{IndexedAt: res.AsOf}
		if rec, rerr := r.Index().Repository(ctx); rerr == nil {
			st := r.Status()
			res.Meta = kit.ResultMeta(&rec, &store.Snapshot{}, &st)
		}
		res.Notes = append(res.Notes, "Plumb is still reading this repository. This page fills in as it goes.")
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	res.Meta = meta
	res.AsOf = meta.IndexedAt
	res.Snapshot = strings.TrimPrefix(string(snap.Key.Name), "refs/heads/")

	docs, err := snapshotDocs(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	res.DocsFound = int64(len(docs))
	scanning := meta.Indexing != nil

	f, ok := kit.As[indexFiler](r)
	var b eng.Briefing
	have := false
	if ok && f.IndexFile() != nil {
		if v, verr := recindex.NewViews(f.IndexFile().DB(), r.ID().String()); verr == nil {
			if rec, berr := v.Briefing(ctx, snap.Key, store.BriefingDeterministic); berr == nil && json.Unmarshal(rec.JSON, &b) == nil {
				have = true
			}
		}
	}

	switch {
	case have:
		fill(ctx, r, res, &b, docs, &snap)
		res.State = gen.RepoBriefingStateReady
		if scanning {
			res.State = gen.RepoBriefingStateScanning
			res.Notes = append(res.Notes, "Plumb is still reading this repository. What you see is true so far and will fill in.")
		}
		if b.Dropped > 0 {
			res.State = gen.RepoBriefingStatePartial
			res.Notes = append(res.Notes, fmt.Sprintf("%d documents have unusual file names and were left out.", b.Dropped))
		}
		res.Aha = DefaultChooser.Choose(ctx, r, &snap, &b)
	case scanning:
		res.Notes = append(res.Notes, "Plumb is still reading this repository. This page fills in as it goes.")
	case len(docs) == 0:
		res.State = gen.RepoBriefingStateEmpty
		res.Notes = append(res.Notes, "This repository has no documents yet, so there is nothing to brief on.")
	default:
		res.State = gen.RepoBriefingStatePartial
		fillFromDocs(res, docs)
		res.Notes = append(res.Notes, "The first look is not ready yet; this is a count of what was found.")
	}
	return res, nil
}

func snapshotDocs(ctx context.Context, r kit.Repo, snap *store.Snapshot) ([]store.SnapshotDocumentRecord, error) {
	dr, ok := kit.As[store.DocumentReader](r.Index())
	if !ok {
		return nil, nil
	}
	var out []store.SnapshotDocumentRecord
	for page, n := (store.Page{Limit: store.MaxLimit}), 0; n < maxPages; n++ {
		recs, next, err := dr.SnapshotDocuments(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		out = append(out, recs...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return out, nil
}

// fileSizes returns the size of each wanted path.
func fileSizes(ctx context.Context, r kit.Repo, snap *store.Snapshot, want map[string]bool) map[string]int64 {
	out := map[string]int64{}
	ir, ok := kit.As[interface {
		SnapshotFiles(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.SnapshotFile, store.Cursor, error)
	}](r.Index())
	if !ok || len(want) == 0 {
		return out
	}
	for page, n := (store.Page{Limit: store.MaxLimit}), 0; n < maxPages; n++ {
		recs, next, err := ir.SnapshotFiles(ctx, snap.Key, page)
		if err != nil {
			return out
		}
		for i := range recs {
			if p := recs[i].Path.String(); want[p] && recs[i].Size != nil {
				out[p] = *recs[i].Size
			}
		}
		if next == "" || len(out) == len(want) {
			break
		}
		page.Cursor = next
	}
	return out
}

func minutes(size int64) int64 {
	m := size / bytesPerWord / wordsPerMinute
	if m < 1 {
		return 1
	}
	return m
}

func fill(ctx context.Context, r kit.Repo, res *gen.RepoBriefing, b *eng.Briefing, docs []store.SnapshotDocumentRecord, snap *store.Snapshot) {
	for _, ic := range b.Intents {
		res.Strata = append(res.Strata, gen.RepoBriefingStratum{Intent: intentWords(ic.Intent), Count: int64(ic.Docs)})
	}
	sort.SliceStable(res.Strata, func(i, j int) bool { return res.Strata[i].Count > res.Strata[j].Count })

	// Documents by system root, with how many of them are still current.
	for _, s := range b.Systems {
		var n, current int64
		prefix := strings.TrimSuffix(s.Root, "/") + "/"
		for i := range docs {
			if strings.HasPrefix(docs[i].Path.String(), prefix) {
				n++
				if docs[i].LifecycleBase == eng.LifecycleActive {
					current++
				}
			}
		}
		res.Systems = append(res.Systems, gen.RepoBriefingSystem{
			Name: s.Root, Docs: n, Code: int64(s.SourceFiles), SourceOfTruth: s.CanonicalDoc, Freshness: freshness(n, current),
		})
	}

	want := map[string]bool{}
	for _, p := range b.ReadFirst {
		want[p] = true
	}
	sizes := fileSizes(ctx, r, snap, want)
	for i, p := range b.ReadFirst {
		res.ReadFirst = append(res.ReadFirst, gen.RepoBriefingReadFirst{Path: p, Reason: readReason(p, i, docs), Minutes: minutes(sizes[p])})
	}

	res.Decisions = decisionCounts(ctx, r, snap, b)
	for _, p := range b.Active {
		res.ActiveWork = append(res.ActiveWork, gen.RepoBriefingLine{Title: p, Detail: "Being worked on now."})
	}
	for _, p := range b.Thin {
		res.ThinSpots = append(res.ThinSpots, gen.RepoBriefingLine{Title: p, Detail: "Has code but little or no documentation."})
	}
	res.Abandoned.Count = int64(len(b.Abandoned))
	res.Abandoned.Sample = append(res.Abandoned.Sample, b.Abandoned[:min(len(b.Abandoned), 5)]...)
	res.EntryPoints = append(res.EntryPoints, b.Entries...)
	if len(b.NotBuilt) > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("The documents describe %d parts that are not built yet.", len(b.NotBuilt)+b.NotBuiltMore))
	}
}

func fillFromDocs(res *gen.RepoBriefing, docs []store.SnapshotDocumentRecord) {
	by := map[string]int64{}
	for i := range docs {
		by[docs[i].Intent]++
	}
	for in, n := range by {
		res.Strata = append(res.Strata, gen.RepoBriefingStratum{Intent: intentWords(in), Count: n})
	}
	sort.Slice(res.Strata, func(i, j int) bool {
		if res.Strata[i].Count != res.Strata[j].Count {
			return res.Strata[i].Count > res.Strata[j].Count
		}
		return res.Strata[i].Intent < res.Strata[j].Intent
	})
}

func decisionCounts(ctx context.Context, r kit.Repo, snap *store.Snapshot, b *eng.Briefing) gen.RepoBriefingDecisions {
	d := gen.RepoBriefingDecisions{Total: int64(len(b.Decisions))}
	dr, ok := kit.As[store.DecisionReader](r.Index())
	if !ok {
		return d
	}
	var total int64
	d = gen.RepoBriefingDecisions{}
	for page, n := (store.Page{Limit: store.MaxLimit}), 0; n < maxPages; n++ {
		recs, next, err := dr.Visible(ctx, snap.Key, store.DecisionFilter{}, page)
		if err != nil {
			return gen.RepoBriefingDecisions{Total: int64(len(b.Decisions))}
		}
		for i := range recs {
			total++
			switch recs[i].SourceKind {
			case store.SourceADR:
				d.Adrs++
			case store.SourceCommitTrailer:
				d.Trailers++
			case store.SourceAgent:
				d.AgentRegistered++
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	d.Total = total
	return d
}

func freshness(n, current int64) string {
	switch {
	case n == 0:
		return "no documents yet"
	case current*10 >= n*7:
		return "mostly current"
	case current*10 <= n*3:
		return "mostly out of date"
	default:
		return "partly out of date"
	}
}

func readReason(path string, i int, docs []store.SnapshotDocumentRecord) string {
	for k := range docs {
		if docs[k].Path.String() == path {
			switch docs[k].Intent {
			case eng.IntentReadme:
				return "The front page: what this is and how to start."
			case eng.IntentArchitecture:
				return "Explains how the parts fit together."
			case eng.IntentAgentInstructions:
				return "The rules AI assistants follow here."
			case eng.IntentDecision:
				return "A decision the team made, and why."
			case eng.IntentPlan:
				return "What is planned."
			}
		}
	}
	if i == 0 {
		return "The best place to start."
	}
	return "Linked to from many other documents."
}

func intentWords(in string) string {
	switch in {
	case eng.IntentAgentInstructions:
		return "instructions for AI assistants"
	case eng.IntentReadme:
		return "introductions"
	case eng.IntentArchitecture:
		return "how it fits together"
	case eng.IntentDecision:
		return "decisions"
	case eng.IntentPlan:
		return "plans"
	case eng.IntentTodo:
		return "to-do lists"
	case eng.IntentInvestigation:
		return "investigations"
	case eng.IntentDesignProposal:
		return "design proposals"
	case eng.IntentSessionNotes:
		return "session notes"
	case "":
		return "other documents"
	}
	return strings.ReplaceAll(in, "_", " ")
}
