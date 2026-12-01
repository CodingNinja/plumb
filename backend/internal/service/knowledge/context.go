package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// omittedLine is how the capsule engine ends a cut section (engines/capsule build.go).
var omittedLine = regexp.MustCompile(`… (\d+) more \(get_context section=([A-Za-z0-9_.-]+)\)`)

func getContextOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeGetContextParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	sub, topic := strings.TrimSpace(p.Subsystem), strings.TrimSpace(p.Topic)
	if sub == "" && topic == "" && len(p.Paths) == 0 {
		return nil, fmt.Errorf("%w: give a subsystem, paths or a topic", gen.ErrInvalidParams)
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	f, ok := kit.As[indexFiler](t.Repo)
	if !ok {
		return nil, notBuilt("memory capsules")
	}
	readers, err := query.OpenCapsuleReaders(f.IndexFile().DB(), t.Repo.ID())
	if err != nil {
		return nil, err
	}
	var ledger *ledgerview.Snapshot
	if lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger()); ok {
		if ledger, err = lr.Snapshot(ctx, t.Repo.ID()); err != nil {
			return nil, err
		}
	}
	asOf := call.Runtime.Clock().Now().UTC().Truncate(time.Minute)
	ask := func(snap *store.Snapshot) (query.CapsuleResult, error) {
		label := snap.Key.Name
		if tip := snap.Tip.String(); !snap.Tip.IsZero() {
			label += " " + tip[:min(len(tip), 7)]
		}
		req := &query.CapsuleRequest{
			Snapshot: snap.Key, Subsystem: sub, Topic: topic, BudgetTokens: int(p.BudgetTokens), Label: label, Ledger: ledger,
		}
		if len(p.Paths) > 0 {
			req.Paths = cleanPaths(p.Paths, t.WorktreeRoot) // the subsystem wins, then the paths, then the topic
		}
		return query.CapsuleOver(ctx, readers, asOf, req)
	}
	out, err := ask(&t.Snapshot)
	if errors.Is(err, query.ErrNoSubsystem) {
		// The open worktree's own snapshot has no subsystems (they are derived for the default branch's snapshot, and
		// the worktree only differs by its edits): the default branch's snapshot answers, as target() does for a clean
		// worktree. Found by nd-01's end-to-end test: without this, get_context in the main checkout never found one.
		if def, ok := defaultSnapshotOf(ctx, &t); ok {
			if out2, err2 := ask(&def); err2 == nil {
				t.Snapshot, out, err = def, out2, nil
			}
		}
	}
	if errors.Is(err, query.ErrNoSubsystem) {
		return nil, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.no_subsystem",
			"No part of this repository matches that. Try a folder path in paths, or a word from a subsystem's name.", false, nil)
	}
	if err != nil {
		return nil, err
	}
	if len(p.Sections) > 0 {
		out.Capsule = onlySections(out.Capsule, p.Sections)
	}
	res := &gen.KnowledgeContextResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, CapsuleID: out.Subsystem + "@" + t.Snapshot.Key.Name, CapsuleHash: out.Capsule.Hash,
		Subsystem: out.Subsystem, AsOf: asOf, TokenEstimate: int64(out.Capsule.TokenEstimate), Format: gen.KnowledgeCapsuleFormatMarkdown,
		Content: out.Capsule.Markdown, Omitted: []gen.KnowledgeOmittedSection{},
	}
	if p.Format == gen.KnowledgeCapsuleFormatJson {
		res.Format, res.Content = gen.KnowledgeCapsuleFormatJson, string(out.Capsule.JSON)
	}
	for _, m := range omittedLine.FindAllStringSubmatch(out.Capsule.Markdown, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			res.Omitted = append(res.Omitted, gen.KnowledgeOmittedSection{Section: m[2], Count: int64(n)})
		}
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// sectionTitles are the headings the capsule prints over the sections that have one; the other sections' lines say
// what they are themselves.
var sectionTitles = map[string]string{
	capsule.SecNonFacts: "Known non-facts:", capsule.SecConstraints: "Constraints:", capsule.SecDecisions: "Decisions:",
}

// onlySections keeps the capsule's header and the sections asked for (get_context sections, APP_DESIGN 12.2.1), in
// both forms, from the JSON form the engine already built. A section with nothing to show is simply absent.
func onlySections(c capsule.Capsule, want []gen.KnowledgeContextSection) capsule.Capsule {
	var js capsule.JSONCapsule
	if err := json.Unmarshal(c.JSON, &js); err != nil {
		return c
	}
	keep := func(id string) bool {
		if id == capsule.SecIdentity {
			return true
		}
		return slices.Contains(want, gen.KnowledgeContextSection(id))
	}
	js.Sections = slices.DeleteFunc(js.Sections, func(s capsule.JSONSection) bool { return !keep(s.ID) })
	var b strings.Builder
	for _, s := range js.Sections {
		if title := sectionTitles[s.ID]; title != "" {
			b.WriteString(title + "\n")
		}
		for _, l := range s.Lines {
			b.WriteString(l + "\n")
		}
		if s.Truncated > 0 {
			b.WriteString("… " + strconv.Itoa(s.Truncated) + " more (get_context section=" + s.ID + ")\n")
		}
	}
	md := b.String()
	js.TokenEstimate = capsule.Tokens(utf8.RuneCountInString(md))
	jb, err := json.Marshal(js)
	if err != nil {
		return c
	}
	c.Markdown, c.JSON, c.TokenEstimate = md, jb, js.TokenEstimate
	return c
}

const (
	// instructionScanCap bounds the stacks and directives one get_agent_instructions call reads.
	instructionScanCap = 10 * store.MaxLimit
	conflictMost       = 20
)

func getAgentInstructionsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeGetAgentInstructionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	dr, ok := directivesOf(t.Repo)
	if !ok {
		return nil, notBuilt("instruction files")
	}
	rel := strings.Trim(cleanPaths([]string{p.Path}, t.WorktreeRoot)[0], "/")
	if rel == "." {
		rel = ""
	}
	dir := rel
	if path.Ext(rel) != "" || isDocAt(ctx, &t, rel) {
		dir = path.Dir(rel)
	}
	if dir == "." {
		dir = ""
	}
	res := &gen.KnowledgeAgentInstructionsResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, Path: rel, Stacks: []gen.KnowledgeAgentStack{},
		Directives: []gen.KnowledgeDirective{}, Conflicts: []gen.KnowledgeDirectiveConflict{}, StaleRefs: []string{},
	}
	// The effective stack of each agent is the one of the deepest directory that contains dir.
	best := map[string]*store.StackRecord{}
	var order []string
	page, read := store.Page{Limit: store.MaxLimit}, 0
	for {
		stacks, next, err := dr.Stacks(ctx, t.Snapshot.Key, p.Agent, "", page)
		if err != nil {
			return nil, err
		}
		for i := range stacks {
			s := &stacks[i]
			if s.Directory != "" && dir != s.Directory && !strings.HasPrefix(dir, s.Directory+"/") {
				continue
			}
			cur, ok := best[s.Agent]
			if !ok {
				order = append(order, s.Agent)
			}
			if !ok || len(s.Directory) > len(cur.Directory) {
				best[s.Agent] = s
			}
		}
		read += len(stacks)
		if next == "" {
			break
		}
		if read >= instructionScanCap {
			res.Truncated = true
			break
		}
		page.Cursor = next
	}
	slices.Sort(order)
	inStack := map[string]string{} // doc uid -> path
	for _, a := range order {
		s := best[a]
		ks := gen.KnowledgeAgentStack{Agent: s.Agent, Directory: s.Directory, TokensEst: int64(s.TokensEst), Files: []gen.KnowledgeStackFile{}}
		for i := range s.Entries {
			e := &s.Entries[i]
			inStack[e.Doc.String()] = e.Path
			file := gen.KnowledgeStackFile{Doc: docRef(ctx, &t, e.Doc.String(), e.Path), TokensEst: int64(e.TokensEst), BrokenImports: []string{}}
			for _, imp := range e.BrokenImports {
				file.BrokenImports = append(file.BrokenImports, Clean(imp))
				if ref := e.Path + ": " + Clean(imp); !slices.Contains(res.StaleRefs, ref) {
					res.StaleRefs = append(res.StaleRefs, ref)
				}
			}
			ks.Files = append(ks.Files, file)
		}
		res.Stacks = append(res.Stacks, ks)
	}
	var recs []store.DirectiveRecord
	page, read = store.Page{Limit: store.MaxLimit}, 0
	for len(inStack) > 0 {
		ds, next, err := dr.Directives(ctx, t.Snapshot.Key, store.DirectiveFilter{Agent: p.Agent}, page)
		if err != nil {
			return nil, err
		}
		for i := range ds {
			if _, ok := inStack[ds[i].Doc.String()]; ok && scopeMatches(ds[i].ScopeGlob, rel) {
				recs = append(recs, ds[i])
			}
		}
		read += len(ds)
		if next == "" {
			break
		}
		if read >= instructionScanCap {
			res.Truncated = true
			break
		}
		page.Cursor = next
	}
	for i := range recs {
		res.Directives = append(res.Directives, directiveOf(&recs[i], inStack[recs[i].Doc.String()]))
	}
	res.Conflicts = conflictsOf(res.Directives)
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// scopeMatches says whether a directive scoped to glob applies to p: no scope applies everywhere; a glob is
// matched against the path (a trailing /** covers a whole folder); a plain folder covers what is under it.
func scopeMatches(glob, p string) bool {
	glob = strings.Trim(glob, "/")
	switch {
	case glob == "" || p == "":
		return true
	case strings.HasSuffix(glob, "/**"):
		root := strings.TrimSuffix(glob, "/**")
		return p == root || strings.HasPrefix(p, root+"/")
	case strings.ContainsAny(glob, "*?["):
		if ok, _ := path.Match(glob, p); ok {
			return true
		}
		ok, _ := path.Match(glob, path.Base(p))
		return ok && !strings.Contains(glob, "/")
	}
	return p == glob || strings.HasPrefix(p, glob+"/")
}

func directiveOf(d *store.DirectiveRecord, docPath string) gen.KnowledgeDirective {
	src := gen.KnowledgeSource{Line: int64(d.Line)}
	if SafePath(docPath) {
		src.Path = docPath
	}
	return gen.KnowledgeDirective{
		Text: Clean(d.Text), Modality: d.Modality, Subject: Clean(d.Subject), Agents: append([]string{}, d.Agents...),
		ScopeGlob: Clean(d.ScopeGlob), Source: src,
	}
}

// polarity is +1 for an instruction to do something, -1 for one not to, 0 for information.
func polarity(modality string) int {
	switch modality {
	case store.ModalityMust, store.ModalityShould, store.ModalityPrefer:
		return 1
	case store.ModalityMustNot, store.ModalityAvoid:
		return -1
	}
	return 0
}

// conflictsOf pairs instructions on the same subject that point opposite ways for a common agent. Deterministic:
// it compares the engine's normalised subject and modality, no AI.
func conflictsOf(ds []gen.KnowledgeDirective) []gen.KnowledgeDirectiveConflict {
	out := []gen.KnowledgeDirectiveConflict{}
	for i := range ds {
		for j := i + 1; j < len(ds) && len(out) < conflictMost; j++ {
			a, b := &ds[i], &ds[j]
			if a.Subject == "" || !strings.EqualFold(a.Subject, b.Subject) || polarity(a.Modality)*polarity(b.Modality) != -1 || !shareAgent(a.Agents, b.Agents) {
				continue
			}
			out = append(out, gen.KnowledgeDirectiveConflict{
				Subject: a.Subject, A: *a, B: *b,
				Why: "One says " + strings.ReplaceAll(a.Modality, "_", " ") + ", the other " + strings.ReplaceAll(b.Modality, "_", " ") +
					", about " + a.Subject + ". Ask which one still holds, and remove the other.",
			})
		}
	}
	return out
}

func shareAgent(a, b []string) bool {
	if slices.Contains(a, store.AnyAgent) || slices.Contains(b, store.AnyAgent) {
		return true
	}
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}
