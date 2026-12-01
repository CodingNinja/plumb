package briefing

import (
	"path"
	"plumb.app/backend/internal/intelligence/judge"
	"slices"
	"sort"
	"strings"

	"plumb.app/backend/internal/engines/sanitize"
)

// Limits (named constants; every list in the briefing is bounded, S10).
const (
	// MaxTokens is the SessionStart text budget (§12.7). Tokens are estimated as ceil(bytes/4), a safe over-count for
	// the ASCII-only text this package renders.
	MaxTokens = 300
	// TopN bounds each list of the briefing.
	TopN = 8
	// ReadFirstN bounds the read-first ranking.
	ReadFirstN = 6
)

// Intent and lifecycle values the briefing reads (the strings of engines/intent and engines/lifecycle).
const (
	IntentAgentInstructions = "agent_instructions"
	IntentReadme            = "readme"
	IntentArchitecture      = "architecture"
	IntentDecision          = "decision"
	IntentPlan              = "plan"
	IntentTodo              = "todo"
	IntentInvestigation     = "investigation"
	IntentDesignProposal    = "design_proposal"
	IntentSessionNotes      = "session_notes"

	LifecycleActive = "active"
)

// File is one file of the snapshot.
type File struct {
	Path     string
	Kind     string // knowledge, source, config, manifest, test, asset, other
	Language string
	Bytes    int64
}

// Doc is one document of the snapshot.
type Doc struct {
	Path      string
	Intent    string
	Lifecycle string // lifecycle base: active, superseded, archived, historical ...
	InLinks   int    // documents resolved to this one by links
	// Problems is the number of open findings on an agent file (dead references and the like), 0 elsewhere.
	Problems int
}

// Subsystem is one candidate system.
type Subsystem struct {
	Root         string
	SourceFiles  int
	SourceLines  int
	CanonicalDoc string // "" when no document describes it
	// Planned is true for a system the documents name that has no files yet (status planned): it is listed as not
	// built yet, never as a system or a thin spot.
	Planned bool
}

// Input is everything Brief needs.
type Input struct {
	RepoName string // sanitised on output
	Snapshot string // short hash or branch token, sanitised on output
	Files    []File
	Docs     []Doc
	Systems  []Subsystem
	// Findings are the judged findings of the run; Brief rolls them up into Briefing.Findings.
	Findings []judge.Item
}

// Language is one language's share.
type Language struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// IntentCount is the number of documents of one intent.
type IntentCount struct {
	Intent string `json:"intent"`
	Docs   int    `json:"docs"`
}

// AgentFile is an agent instruction file and its open problem count.
type AgentFile struct {
	Path     string `json:"path"`
	Problems int    `json:"problems"`
}

// System is a candidate system in the briefing.
type System struct {
	Root         string `json:"root"`
	SourceFiles  int    `json:"source_files"`
	SourceLines  int    `json:"source_lines"`
	CanonicalDoc string `json:"canonical_doc,omitempty"`
}

// Briefing is the deterministic (stratum 0) briefing. Paths hold repository-controlled text, so every path in it is
// either valid for the sanitiser or counted in Dropped.
type Briefing struct {
	Repo       string        `json:"repo"`
	Snapshot   string        `json:"snapshot"`
	Languages  []Language    `json:"languages"`
	Manifests  []string      `json:"manifests"`
	Entries    []string      `json:"entry_points"`
	Structure  []string      `json:"structure"`
	DocCount   int           `json:"doc_count"`
	Intents    []IntentCount `json:"doc_inventory"`
	MostLinked []string      `json:"most_linked"`
	Agents     []AgentFile   `json:"agent_files"`
	Systems    []System      `json:"systems"`
	NotBuilt   []string      `json:"not_built_yet"`
	// NotBuiltMore counts the not-built-yet items left out because the list is cut at TopN.
	NotBuiltMore int      `json:"not_built_more,omitempty"`
	ReadFirst    []string `json:"read_first"`
	Decisions    []string `json:"decisions"`
	Active       []string `json:"active_work"`
	Thin         []string `json:"thin_spots"`
	Abandoned    []string `json:"probably_abandoned"`
	// Dropped counts the paths that failed the sanitiser (the "+N docs with unusual names" line).
	Dropped int `json:"dropped"`
	// Findings are the problems worth a look, ranked by judged consequence, one card per cause.
	Findings []Card `json:"findings,omitempty"`
}

var entryNames = map[string]bool{
	"main.go": true, "main.py": true, "main.rs": true, "main.c": true, "main.swift": true, "main.ts": true,
	"main.js": true, "index.ts": true, "index.js": true, "app.py": true, "manage.py": true, "server.js": true,
	"Main.java": true, "Program.cs": true,
}

// Brief builds the deterministic briefing. It is pure and its lists are sorted with total orders, so equal inputs
// give equal bytes.
func Brief(in *Input) Briefing {
	b := Briefing{DocCount: len(in.Docs)}
	b.Repo = sanitize.Name(in.RepoName, sanitize.RepositoryFallback)
	b.Snapshot = sanitize.Name(in.Snapshot, "unknown")

	// Languages: by file count then name; only source-ish kinds.
	langs := map[string]*Language{}
	structure := map[string]bool{}
	for i := range in.Files {
		f := &in.Files[i]
		if f.Kind == "source" || f.Kind == "test" {
			if f.Language != "" {
				l := langs[f.Language]
				if l == nil {
					l = &Language{Name: f.Language}
					langs[f.Language] = l
				}
				l.Files++
				l.Bytes += f.Bytes
			}
		}
		if f.Kind == "manifest" {
			b.Manifests = append(b.Manifests, f.Path)
		}
		if f.Kind == "source" && isEntry(f.Path) {
			b.Entries = append(b.Entries, f.Path)
		}
		if f.Kind == "source" || f.Kind == "test" {
			if top, _, found := strings.Cut(f.Path, "/"); found {
				structure[top] = true
			}
		}
	}
	for _, l := range langs {
		if !sanitize.Valid(l.Name) {
			l.Name = "other"
		}
		b.Languages = append(b.Languages, *l)
	}
	sort.Slice(b.Languages, func(i, j int) bool {
		x, y := b.Languages[i], b.Languages[j]
		if x.Files != y.Files {
			return x.Files > y.Files
		}
		return x.Name < y.Name
	})
	b.Languages = capN(b.Languages, TopN)
	slices.Sort(b.Manifests)
	slices.Sort(b.Entries)
	for s := range structure {
		b.Structure = append(b.Structure, s)
	}
	slices.Sort(b.Structure)

	// Documents.
	counts := map[string]int{}
	docs := slices.Clone(in.Docs)
	sort.Slice(docs, func(i, j int) bool { return docs[i].Path < docs[j].Path })
	var linked, readFirst []Doc
	for _, d := range docs {
		counts[d.Intent]++
		switch {
		case d.Intent == IntentAgentInstructions:
			b.Agents = append(b.Agents, AgentFile{Path: d.Path, Problems: d.Problems})
		case d.Intent == IntentDecision && d.Lifecycle == LifecycleActive:
			b.Decisions = append(b.Decisions, d.Path)
		case (d.Intent == IntentPlan || d.Intent == IntentTodo || d.Intent == IntentDesignProposal || d.Intent == IntentInvestigation) &&
			d.Lifecycle == LifecycleActive:
			b.Active = append(b.Active, d.Path)
		case (d.Intent == IntentPlan || d.Intent == IntentInvestigation || d.Intent == IntentDesignProposal) &&
			d.Lifecycle != LifecycleActive && d.Lifecycle != "":
			b.Abandoned = append(b.Abandoned, d.Path)
		}
		if d.InLinks > 0 {
			linked = append(linked, d)
		}
		if d.Lifecycle == LifecycleActive || d.Lifecycle == "" {
			readFirst = append(readFirst, d)
		}
	}
	for k, n := range counts {
		b.Intents = append(b.Intents, IntentCount{Intent: k, Docs: n})
	}
	sort.Slice(b.Intents, func(i, j int) bool {
		x, y := b.Intents[i], b.Intents[j]
		if x.Docs != y.Docs {
			return x.Docs > y.Docs
		}
		return x.Intent < y.Intent
	})
	sort.SliceStable(linked, func(i, j int) bool { return linked[i].InLinks > linked[j].InLinks })
	for _, d := range linked {
		b.MostLinked = append(b.MostLinked, d.Path)
	}
	b.MostLinked = capN(b.MostLinked, TopN)
	sort.SliceStable(readFirst, func(i, j int) bool {
		ri, rj := readRank(readFirst[i]), readRank(readFirst[j])
		if ri != rj {
			return ri > rj
		}
		return readFirst[i].InLinks > readFirst[j].InLinks
	})
	for _, d := range readFirst {
		if readRank(d) == 0 {
			break
		}
		b.ReadFirst = append(b.ReadFirst, d.Path)
	}
	b.ReadFirst = capN(b.ReadFirst, ReadFirstN)

	// Systems and thin spots (a system with source and no canonical document).
	sys := slices.Clone(in.Systems)
	sort.Slice(sys, func(i, j int) bool {
		if sys[i].SourceLines != sys[j].SourceLines {
			return sys[i].SourceLines > sys[j].SourceLines
		}
		return sys[i].Root < sys[j].Root
	})
	for _, s := range sys {
		if s.Planned {
			b.NotBuilt = append(b.NotBuilt, s.Root)
			continue
		}
		b.Systems = append(b.Systems, System{Root: s.Root, SourceFiles: s.SourceFiles, SourceLines: s.SourceLines, CanonicalDoc: s.CanonicalDoc})
		if s.CanonicalDoc == "" && s.SourceFiles > 0 {
			b.Thin = append(b.Thin, s.Root)
		}
	}
	b.Systems = capN(b.Systems, TopN)
	slices.Sort(b.NotBuilt)
	if len(b.NotBuilt) > TopN {
		b.NotBuiltMore = len(b.NotBuilt) - TopN
	}
	b.NotBuilt = capN(b.NotBuilt, TopN)

	// Bounds.
	b.Manifests = capN(b.Manifests, TopN)
	b.Entries = capN(b.Entries, TopN)
	b.Structure = capN(b.Structure, TopN)
	b.Decisions = capN(b.Decisions, TopN)
	b.Active = capN(b.Active, TopN)
	b.Thin = capN(b.Thin, TopN)
	b.Abandoned = capN(b.Abandoned, TopN)
	b.Agents = capN(b.Agents, TopN)

	b.Findings = capN(Rollup(in.Findings), TopN)
	b.sanitise(sanitize.Valid)
	return b
}

func isEntry(p string) bool {
	base := path.Base(p)
	return entryNames[base] && strings.Count(p, "/") <= 3
}

// readRank orders documents for "read first": agent files, readme, architecture, then decisions; 0 = not listed.
func readRank(d Doc) int {
	switch d.Intent {
	case IntentReadme:
		return 4
	case IntentArchitecture:
		return 3
	case IntentAgentInstructions:
		return 2
	case IntentDecision:
		return 1
	}
	return 0
}

func capN[T any](s []T, n int) []T {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// sanitise drops every path that fails ok from the lists, counting the drops, and replaces a failing name.
func (b *Briefing) sanitise(ok func(string) bool) {
	keep := func(in []string) []string {
		out := in[:0:0]
		for _, p := range in {
			if ok(p) {
				out = append(out, p)
			} else {
				b.Dropped++
			}
		}
		return out
	}
	b.Manifests = keep(b.Manifests)
	b.Entries = keep(b.Entries)
	b.Structure = keep(b.Structure)
	b.MostLinked = keep(b.MostLinked)
	b.ReadFirst = keep(b.ReadFirst)
	b.Decisions = keep(b.Decisions)
	b.Active = keep(b.Active)
	b.Thin = keep(b.Thin)
	b.NotBuilt = keep(b.NotBuilt)
	b.Abandoned = keep(b.Abandoned)
	agents := b.Agents[:0:0]
	for _, a := range b.Agents {
		if ok(a.Path) {
			agents = append(agents, a)
		} else {
			b.Dropped++
		}
	}
	b.Agents = agents
	systems := b.Systems[:0:0]
	for _, s := range b.Systems {
		if !ok(s.Root) {
			b.Dropped++
			continue
		}
		if s.CanonicalDoc != "" && !ok(s.CanonicalDoc) {
			s.CanonicalDoc = ""
		}
		systems = append(systems, s)
	}
	b.Systems = systems
	cards := b.Findings[:0:0]
	for _, c := range b.Findings {
		places := c.Places[:0:0]
		for _, pl := range c.Places {
			if ok(pl.Path) {
				places = append(places, pl)
			} else {
				b.Dropped++
			}
		}
		if len(places) > 0 {
			c.Places = places
			cards = append(cards, c)
		}
	}
	b.Findings = cards
}
