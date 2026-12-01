package reader

import (
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo's Agent Context (b2-26): the rules the three agent instruction files of a demo repository give, and what each
// agent loads. The lines match the planted instruction findings of the world (command mismatch, dead reference, conflict,
// absolute unscoped, agent-written) so every element of the Agent Context screen has data. A repository without the
// files answers an empty page.

// demoDirective is one planted rule: where it is, what it says and what kind of rule it is.
type demoDirective struct {
	path, text, modality, subject, glob, origin string
	line                                        int64
	agents                                      []string
	absolute                                    bool
}

var demoDirectives = []demoDirective{
	{path: "CLAUDE.md", line: 8, text: "Run `npm test` before every commit.", modality: "must", subject: "npm test", origin: "human", agents: []string{"claude-code"}},
	{path: "CLAUDE.md", line: 12, text: "Use src/legacy/auth.ts for session handling.", modality: "must", subject: "src/legacy/auth.ts", glob: "src/**", origin: "human", agents: []string{"claude-code"}},
	{path: "CLAUDE.md", line: 14, text: "Use Observation for state; Combine is banned.", modality: "must_not", subject: "Combine", origin: "human", agents: []string{"claude-code"}},
	{path: "CLAUDE.md", line: 22, text: "Prefer small, focused commits.", modality: "prefer", subject: "small commits", origin: "human", agents: []string{"claude-code"}},
	{path: "CLAUDE.md", line: 27, text: "Avoid adding dependencies without discussing them first.", modality: "avoid", subject: "new dependencies", origin: "human", agents: []string{"claude-code"}},
	{path: "CLAUDE.md", line: 32, text: "Use flat files for local storage.", modality: "must", subject: "flat files", origin: "human", agents: []string{"claude-code"}},
	{path: "CLAUDE.md", line: 36, text: "Never add database migrations without asking.", modality: "must_not", subject: "database migrations", origin: "agent", agents: []string{"claude-code"}, absolute: true},
	{path: "AGENTS.md", line: 7, text: "Run `make lint` before opening a pull request.", modality: "must", subject: "make lint", origin: "human", agents: []string{"codex"}},
	{path: "AGENTS.md", line: 10, text: "Use 4 spaces for indentation.", modality: "must", subject: "indentation", glob: "**/*.swift", origin: "human", agents: []string{"codex"}},
	{path: "AGENTS.md", line: 14, text: "Prefer Swift Testing over XCTest.", modality: "prefer", subject: "Swift Testing", glob: "Tests/**", origin: "human", agents: []string{"codex"}},
	{path: ".cursor/rules/architecture.mdc", line: 9, text: "Use Combine for state.", modality: "must", subject: "Combine", glob: "src/**/*.swift", origin: "human", agents: []string{"cursor"}},
	{path: ".cursor/rules/architecture.mdc", line: 12, text: "Keep views free of networking code.", modality: "must_not", subject: "networking in views", glob: "src/**/*View.swift", origin: "unknown", agents: []string{"cursor"}},
}

// demoStack is what one agent loads at the repository root: its files in the order it reads them.
type demoStack struct {
	agent   string
	files   []string
	imports map[string][]string
	broken  map[string][]string
}

var demoStacks = []demoStack{
	{
		agent: "claude-code", files: []string{"CLAUDE.md"},
		imports: map[string][]string{"CLAUDE.md": {"docs/architecture.md", "docs/legacy/auth-notes.md"}},
		broken:  map[string][]string{"CLAUDE.md": {"docs/legacy/auth-notes.md"}},
	},
	{agent: "codex", files: []string{"AGENTS.md"}},
	{agent: "cursor", files: []string{".cursor/rules/architecture.mdc"}},
}

// repoAgentDocs is the repository's instruction files by path.
func (a *Area) repoAgentDocs(repoID string) map[string]*world.Doc {
	out := map[string]*world.Doc{}
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID != repoID || d.Deleted || d.Intent.Value != "agent_instructions" {
			continue
		}
		out[d.Path] = d
	}
	return out
}

// tokens is the estimate the daemon makes: bytes over 3.6.
func tokens(d *world.Doc) int64 { return d.Bytes * 10 / 36 }

func (a *Area) demoDirectiveRows(repoID string) []gen.DirectiveRow {
	docs := a.repoAgentDocs(repoID)
	rows := []gen.DirectiveRow{}
	for _, p := range demoDirectives {
		d, ok := docs[p.path]
		if !ok {
			continue
		}
		rows = append(rows, gen.DirectiveRow{
			Key: "dv_" + strings.ReplaceAll(strings.ReplaceAll(p.path, "/", "_"), ".", "_") + "_" + itoa(p.line), DocUID: d.ID, SourcePath: p.path,
			Line: p.line, Text: p.text, Modality: p.modality, Subject: p.subject, ScopeGlob: p.glob, Agents: p.agents,
			IsAbsolute: p.absolute, Origin: p.origin, RuleID: "directives.cue@1",
		})
	}
	return rows
}

func (a *Area) demoStackRows(repoID, agent string) []gen.StackRow {
	docs := a.repoAgentDocs(repoID)
	rows := []gen.StackRow{}
	for _, s := range demoStacks {
		if agent != "" && s.agent != agent {
			continue
		}
		row := gen.StackRow{Agent: s.agent, Directory: "", Entries: []gen.StackEntry{}}
		for _, path := range s.files {
			d, ok := docs[path]
			if !ok {
				continue
			}
			e := gen.StackEntry{DocUID: d.ID, Path: path, TokensEst: tokens(d), Imports: []string{}, BrokenImports: []string{}}
			e.Imports = append(e.Imports, s.imports[path]...)
			e.BrokenImports = append(e.BrokenImports, s.broken[path]...)
			row.TokensEst += e.TokensEst
			row.Entries = append(row.Entries, e)
		}
		if len(row.Entries) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
