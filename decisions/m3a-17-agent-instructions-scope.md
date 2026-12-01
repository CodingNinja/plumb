# m3a-17: agent-instructions adapter choices

## Context
APP_DESIGN 4.5.10 and 10.8 give discovery patterns, `.mdc` front matter scope and per-tool stacks, all "verify". The adapter contract (m3a-01) gives an Output with no DocUID, so directive keys and directive-sourced edges cannot be built here.

## Decision
- `AgentConventions.json` (go:embed) lists seven tools; each file entry has `verify: true` (a test and the loader enforce it) and a `layer` of the tool's `stack` (lowest precedence first). Stacks are data and surface as facts (`instructions.stack:<agent>`, `instructions.layer:<agent>`); the engine that merges them is M5. A SHA-256 pin in the tests forces a `Version` bump when the data changes.
- Patterns are exactly the spec's: `CLAUDE.md`/`AGENTS.md` at any depth, others at the root only (`.cursor/rules/**/*.mdc`, `.github/instructions/**/*.instructions.md` below their folder). `.clinerules` directories and nested `.cursor/rules` are not guessed; add them to the data after verification. AGENTS.md is listed for codex only.
- Match score 20 beats markdown (10). The adapter runs the markdown adapter, then parses the bytes once more for the directive text blocks (the markdown Output does not expose them).
- Scope per directive (`ScopeGlob`): `dir` entries give `<dir>/**` (`**` at the root); root entries `**`; front matter entries the `globs` (Cursor) or `applyTo` (Copilot) list joined by `,`, `**` when `alwaysApply: true`, and "" when the file names no scope (manual or model-attached rule). Agents are all tools whose patterns match, sorted. When several tools match one path, the first tool in the data decides scope.
- Cursor writes `globs: **/*.ts` unquoted, which YAML rejects as an alias; a lenient line scan of the front matter is used when the parse gives none.
- INSTRUCTS edges: one per scope glob, `doc(self) -> file(<glob>)`, structural, confidence 1, rule `instructions.scope@1`. The destination id is the glob, expanded against the tree by M3b; directive nodes need a DocUID, so directive-level edges are the caller's. A glob containing a comma would split wrongly (brace sets are not supported).
- `@import`: only for entries with `imports: true` (Claude). Link kind `import`, Destination the raw target, TargetPath empty (resolution is M3b). Skipped in front matter, fenced code and inline code spans. A target with none of `/ . ~` counts only when alone on its line (`@README`), so prose like "ask @alice" is not an import. The markdown adapter still also emits its own `path_mention` for `@a/b.md`; that is its behaviour, untouched.
- User-global files are never read. An intent hint `agent_instructions` (weight 6, decisive) is emitted for M4.

## Why
Keeps data out of code (spec), keeps resolution and stack merging in the milestones that own them, and stays deterministic.

## Revisit if
A tool's documented conventions differ from the data (the verify pass), or M3b wants edges per directive.
